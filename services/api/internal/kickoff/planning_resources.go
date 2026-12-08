package kickoff

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	c "keel/services/api/internal/kickoffclient"
)

// Resource sheets use the existing streaming XLSX/CSV parser. Neither a new parser
// nor the source-import project mode is involved. Parsed rows stay in object storage.
type resourceTable struct {
	Section    string     `json:"section"`
	Headers    []string   `json:"headers"`
	Rows       [][]string `json:"rows"`
	RowNumbers []int      `json:"row_numbers,omitempty"`
}

func (s *Service) uploadPlanningResources(w http.ResponseWriter, r *http.Request) error {
	project, e := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if e != nil {
		return e
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	if e = r.ParseMultipartForm(8 << 20); e != nil {
		return e
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, e := r.FormFile("file")
	if e != nil {
		return e
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	purpose := r.FormValue("purpose")
	if purpose != "" && (purpose != "cvt_optical_schedule" || ext != ".xlsx") {
		return planningError("UNSUPPORTED_FORMAT", "选择 CVT XLSX 工作簿 / Choose a CVT XLSX workbook")
	}
	if ext != ".xlsx" && ext != ".csv" {
		return planningError("UNSUPPORTED_FORMAT", "请选择XLSX或CSV / XLSX or CSV required")
	}
	tmp, e := os.CreateTemp("", "keel-resource-*"+ext)
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash := sha256.New()
	size, e := io.Copy(io.MultiWriter(tmp, hash), file)
	if e != nil {
		return e
	}
	if s.Scanner == nil || s.Store == nil {
		return iam.Unavailable
	}
	if _, e = tmp.Seek(0, 0); e != nil {
		return e
	}
	if e = s.Scanner.Scan(r.Context(), tmp); e != nil {
		return planningError("RESOURCE_SCAN_FAILED", e.Error())
	}
	tables := map[string]*resourceTable{}
	e = ingestion.Parse(r.Context(), tmp.Name(), header.Filename, func(row ingestion.Row) error {
		if purpose == "cvt_optical_schedule" {
			switch strings.ToLower(strings.TrimSpace(row.Section)) {
			case "nodes", "links", "patch":
			default:
				return nil
			}
		}
		t := tables[row.Section]
		if t == nil {
			t = &resourceTable{Section: row.Section, Headers: row.Headers, Rows: [][]string{}}
			tables[row.Section] = t
		}
		values := []string{}
		for _, cell := range row.Cells {
			values = append(values, cell.Raw)
		}
		t.Rows = append(t.Rows, values)
		t.RowNumbers = append(t.RowNumbers, row.Number)
		return nil
	})
	if e != nil {
		return planningError("RESOURCE_PARSE_FAILED", ingestion.ErrorSummary(e))
	}
	var schedule []c.KickoffOpticalShuffleRoute
	if purpose == "cvt_optical_schedule" {
		workbook := make(map[string]*cvtTable, len(tables))
		for name, table := range tables {
			key := strings.ToLower(strings.TrimSpace(name))
			if workbook[key] != nil {
				return planningError("CVT_WORKBOOK_INVALID", "Duplicate worksheet: "+name)
			}
			workbook[key] = indexCVTTable(table)
		}
		materials, err := s.cvtMaterials(r, workbook)
		if err != nil {
			return err
		}
		schedule, err = normalizeCVT(workbook, materials)
		if err != nil {
			return planningError("CVT_WORKBOOK_INVALID", err.Error())
		}
	}
	source := uuid.New()
	key := "kickoff/" + iam.Current(r).TenantID.String() + "/" + project.String() + "/planning-resources/" + source.String()
	store, e := s.Store(r.Context())
	if e != nil {
		return e
	}
	if _, e = tmp.Seek(0, 0); e != nil {
		return e
	}
	if e = store.Put(r.Context(), key+ext, tmp, size, "application/octet-stream", base64.StdEncoding.EncodeToString(hash.Sum(nil))); e != nil {
		return e
	}
	ordered := []resourceTable{}
	for _, t := range tables {
		ordered = append(ordered, *t)
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Section < ordered[j].Section })
	parsed := marsh(ordered)
	digest := sha256.Sum256(parsed)
	if e = store.Put(r.Context(), key+".parsed.json", bytes.NewReader(parsed), int64(len(parsed)), "application/json", base64.StdEncoding.EncodeToString(digest[:])); e != nil {
		return e
	}
	summary := c.KickoffPlanningUpload{SourceDocumentId: source, Filename: filepath.Base(header.Filename), Sheets: []c.KickoffPlanningSheet{}}
	for _, t := range ordered {
		sample := t.Rows
		if len(sample) > 8 {
			sample = sample[:8]
		}
		summary.Sheets = append(summary.Sheets, c.KickoffPlanningSheet{Sheet: t.Section, Headers: t.Headers, Sample: sample, RowCount: len(t.Rows)})
	}
	tx, e := s.IAM.Pool.Begin(r.Context())
	if e != nil {
		return e
	}
	defer tx.Rollback(r.Context())
	_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.source_document(source_document_id,tenant_id,project_id,deployment_id,created_by,filename,mime_type,size_bytes,checksum,object_key,scan_state,parse_state) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'scan_passed','completed')`, source, iam.Current(r).TenantID, project, iam.Current(r).DeploymentID, iam.Current(r).UserID, summary.Filename, "application/octet-stream", size, hex.EncodeToString(hash.Sum(nil)), key+ext)
	if e != nil {
		return e
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO kickoff.planning_resource_file(source_document_id,parsed_object_key,summary) VALUES($1,$2,$3)`, source, key+".parsed.json", marsh(summary))
	if e != nil {
		return e
	}
	if e = tx.Commit(r.Context()); e != nil {
		return e
	}
	if len(schedule) > 0 {
		summary.OpticalSchedule = &schedule
	}
	iam.JSON(w, 201, summary)
	return nil
}
func (s *Service) planningResourceTables(r *http.Request, project, source uuid.UUID) ([]resourceTable, error) {
	var key string
	e := s.IAM.Pool.QueryRow(r.Context(), `SELECT p.parsed_object_key FROM kickoff.planning_resource_file p JOIN kickoff.source_document f USING(source_document_id) WHERE p.source_document_id=$1 AND f.tenant_id=$2 AND f.project_id=$3 AND f.deployment_id IS NOT DISTINCT FROM $4::uuid AND f.scan_state='scan_passed'`, source, iam.Current(r).TenantID, project, iam.Current(r).DeploymentID).Scan(&key)
	if e == pgx.ErrNoRows {
		return nil, iam.Missing
	}
	if e != nil {
		return nil, e
	}
	store, e := s.Store(r.Context())
	if e != nil {
		return nil, e
	}
	body, e := store.Get(r.Context(), key)
	if e != nil {
		return nil, e
	}
	defer body.Close()
	tables := []resourceTable{}
	if e = json.NewDecoder(body).Decode(&tables); e != nil {
		return nil, e
	}
	return tables, nil
}

func (s *Service) mapPlanningResources(w http.ResponseWriter, r *http.Request) error {
	project, e := s.interactiveScope(r, s.IAM.Pool, "kickoff.import.create")
	if e != nil {
		return e
	}
	var in c.KickoffPlanningMapRequest
	if e = iam.Decode(r, &in); e != nil {
		return e
	}
	tables, e := s.planningResourceTables(r, project, in.SourceDocumentId)
	if e != nil {
		return e
	}
	out := c.KickoffPlanningMapped{SourceDocumentId: in.SourceDocumentId, Resources: []c.KickoffInteractiveRackResource{}, DeviceGroups: []c.KickoffInteractiveDeviceGroup{}, PathSegments: []c.KickoffPlanningPath{}, Issues: []c.KickoffPlanningIssue{}}
	byRack := map[string]*c.KickoffInteractiveRackResource{}
	// Rack rows first, then Feed/PDU/occupancy joins, independent of workbook sheet order.
	sort.SliceStable(in.Mappings, func(i, j int) bool { return in.Mappings[i].Dataset == "racks" && in.Mappings[j].Dataset != "racks" })
	for _, mapping := range in.Mappings {
		for _, table := range tables {
			if table.Section != mapping.Sheet {
				continue
			}
			index := map[string]int{}
			for n, k := range table.Headers {
				index[k] = n
			}
			for n, row := range table.Rows {
				data := map[string]any{}
				for target, column := range mapping.Columns {
					if col, ok := index[column]; ok && col < len(row) && strings.TrimSpace(row[col]) != "" {
						data[target] = strings.TrimSpace(row[col])
					}
				}
				if len(data) == 0 {
					continue
				}
				subject := fmt.Sprintf("%s:%d", table.Section, n+2)
				numeric := func(name string) float32 {
					v, _ := data[name].(string)
					if v == "" {
						return 0
					}
					f, e := strconv.ParseFloat(v, 32)
					if e != nil {
						out.Issues = append(out.Issues, resourceIssue("NUMBER_INVALID", subject, name+": "+v))
					}
					return float32(f)
				}
				text := func(name string) string { v, _ := data[name].(string); return v }
				list := func(name string) *[]string {
					values := strings.FieldsFunc(text(name), func(r rune) bool { return r == ',' || r == '，' })
					for i := range values {
						values[i] = strings.TrimSpace(values[i])
					}
					if len(values) == 0 {
						return nil
					}
					return &values
				}
				uid := func(name string) *uuid.UUID {
					v := text(name)
					if v == "" {
						return nil
					}
					id, e := uuid.Parse(v)
					if e != nil {
						out.Issues = append(out.Issues, resourceIssue("ID_INVALID", subject, name))
						return nil
					}
					return &id
				}
				switch mapping.Dataset {
				case "racks":
					k := text("resource_key")
					if k == "" {
						out.Issues = append(out.Issues, resourceIssue("RACK_REQUIRED", subject, "Rack编号不能为空 / Rack number required"))
						continue
					}
					if byRack[k] != nil {
						out.Issues = append(out.Issues, resourceIssue("DUPLICATE_RACK", subject, k))
						continue
					}
					v := c.KickoffInteractiveRackResource{ResourceKey: k, RackCiId: uid("rack_ci_id"), ModelRevisionId: uid("model_revision_id"), AvailableU: []struct {
						Height float32 `json:"height"`
						Start  float32 `json:"start"`
					}{}}
					if x := text("room"); x != "" {
						v.Room = &x
					}
					if x := text("row"); x != "" {
						v.Row = &x
					}
					if x := text("site"); x != "" {
						v.Site = &x
					}
					if x := text("path_node"); x != "" {
						v.PathNode = &x
					}
					if x := text("display_name"); x != "" {
						v.DisplayName = &x
					}
					if x := text("failure_domain"); x != "" {
						v.FailureDomain = &x
					}
					if x := c.KickoffInteractiveRackResourceCableExit(text("cable_exit")); x.Valid() {
						v.CableExit = &x
					}
					if text("row_order") != "" {
						x := int(numeric("row_order"))
						v.RowOrder = &x
					}
					if text("available_power_w") != "" {
						x := numeric("available_power_w")
						v.AvailablePowerW = &x
					}
					// Field mapping defines numeric columns; no model-derived capacity is copied into site facts.
					if text("u_start") != "" && text("u_end") != "" {
						start := numeric("u_start")
						end := numeric("u_end")
						v.AvailableU = append(v.AvailableU, struct {
							Height float32 `json:"height"`
							Start  float32 `json:"start"`
						}{end - start + 1, start})
					}
					byRack[k] = &v
					out.Resources = append(out.Resources, v)
				case "rooms":
					if strings.TrimSpace(text("room")) == "" {
						out.Issues = append(out.Issues, resourceIssue("ROOM_REQUIRED", subject, "机房名称不能为空 / Room name required"))
						continue
					}
					counts := []int{}
					if raw := text("row_counts"); raw != "" {
						valid := true
						for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '，' || r == ';' || r == '；' }) {
							n, e := strconv.Atoi(strings.TrimSpace(part))
							if e != nil || n < 1 {
								valid = false
								break
							}
							counts = append(counts, n)
						}
						if !valid {
							counts = nil
						}
					} else {
						n, e1 := strconv.Atoi(text("row_count"))
						per, e2 := strconv.Atoi(text("racks_per_row"))
						if e1 == nil && e2 == nil && n > 0 && per > 0 && n <= 2000 {
							for row := 0; row < n; row++ {
								counts = append(counts, per)
							}
						}
					}
					if len(counts) == 0 {
						out.Issues = append(out.Issues, resourceIssue("ROOM_COUNTS_REQUIRED", subject, "填写排数与每排柜数，或各排柜数 / Row counts required"))
						continue
					}
					optional := func(k string) *float32 {
						v := planningOptionalNumber(text(k))
						if text(k) != "" && v == nil {
							out.Issues = append(out.Issues, resourceIssue("NUMBER_INVALID", subject, k+": "+text(k)))
						}
						return v
					}
					layout := c.KickoffRoomLayoutSpecification{LayoutId: uuid.New(), Room: text("room"), ModelRevisionId: uid("model_revision_id"), RowCounts: counts, Alternating: true, FirstRowFacing: "positive_y", RackGapM: optional("rack_gap_m"), ColdAisleM: optional("cold_aisle_m"), HotAisleM: optional("hot_aisle_m"), ServiceAisleM: optional("service_aisle_m"), RoomWidthM: optional("room_width_m"), RoomDepthM: optional("room_depth_m"), RoutingOffsetM: optional("routing_offset_m")}
					if site := text("site"); site != "" {
						layout.Site = &site
					}
					switch text("arrangement") {
					case "hot_first":
						layout.FirstRowFacing = "negative_y"
					case "same_facing":
						layout.Alternating = false
					}
					if v := c.KickoffRoomLayoutSpecificationRoutingKind(text("routing_kind")); v != "" && v.Valid() {
						layout.RoutingKind = &v
					}
					if v := c.KickoffRoomLayoutSpecificationCrossRowAt(text("cross_row_at")); v != "" && v.Valid() {
						layout.CrossRowAt = &v
					}
					layouts := deref(out.RoomLayouts)
					layouts = append(layouts, layout)
					out.RoomLayouts = &layouts
				case "devices":
					q := int(numeric("quantity"))
					kind := text("asset_type")
					if kind == "" {
						kind = "server"
					}
					g := c.KickoffInteractiveDeviceGroup{GroupKey: text("group_key"), AssetType: kind, ModelDescription: text("model_description"), ModelRevisionId: uid("model_revision_id"), Quantity: q, Purpose: text("purpose")}
					if g.GroupKey == "" || q < 1 {
						out.Issues = append(out.Issues, resourceIssue("GROUP_INVALID", subject, "设备组和数量必填 / Group and quantity required"))
						continue
					}
					if role := text("role"); role != "" {
						g.Role = &role
					}
					if x := text("network_group"); x != "" {
						g.NetworkGroup = &x
					}
					if x := c.KickoffInteractiveDeviceGroupProcurement(text("procurement")); x.Valid() {
						g.Procurement = &x
					}
					g.PsuFeeds = list("psu_feeds")
					g.StorageBondPorts = list("storage_bond_ports")
					out.DeviceGroups = append(out.DeviceGroups, g)
				case "paths":
					segment := c.KickoffPlanningPath{SegmentKey: text("segment_key"), FromNode: text("from_node"), ToNode: text("to_node"), LengthM: numeric("length_m"), Media: list("media")}
					if x := text("kind"); x != "" {
						segment.Kind = &x
					}
					segment.IdentifiedPassiveLossDb = planningOptionalNumber(text("identified_passive_loss_db"))
					if v := planningOptionalNumber(text("available_cables")); v != nil && *v >= 0 && *v == float32(int(*v)) {
						count := int(*v)
						segment.AvailableCables = &count
					}
					out.PathSegments = append(out.PathSegments, segment)
				case "feeds", "pdus", "occupancy":
					key := text("resource_key")
					rack := byRack[key]
					if rack == nil {
						if key == "" {
							out.Issues = append(out.Issues, resourceIssue("RACK_REFERENCE_MISSING", subject, key))
							continue
						}
						rack = &c.KickoffInteractiveRackResource{ResourceKey: key, AvailableU: []struct {
							Height float32 `json:"height"`
							Start  float32 `json:"start"`
						}{}}
						byRack[key] = rack
						out.Resources = append(out.Resources, *rack)
					}
					if mapping.Dataset == "feeds" {
						feeds := deref(rack.Feeds)
						feed := c.KickoffPlanningFeed{FeedKey: text("feed_key"), CapacityW: numeric("capacity_w"), ExistingLoadW: planningOptionalNumber(text("existing_load_w")), ReservedW: planningOptionalNumber(text("reserved_w"))}
						if x := text("failure_domain"); x != "" {
							feed.FailureDomain = &x
						}
						feeds = append(feeds, feed)
						rack.Feeds = &feeds
					}
					if mapping.Dataset == "pdus" {
						pdus := deref(rack.Pdus)
						pdu := c.KickoffPlanningPDU{ResourceKey: text("pdu_key"), FeedKey: text("feed_key"), ModelRevisionId: uid("model_revision_id")}
						if text("available_outlets") != "" {
							x := int(numeric("available_outlets"))
							pdu.AvailableOutlets = &x
						}
						pdus = append(pdus, pdu)
						rack.Pdus = &pdus
					}
					if mapping.Dataset == "occupancy" {
						v := c.KickoffPlanningInterval{Start: numeric("u_start"), Height: numeric("u_height")}
						if x := c.KickoffPlanningIntervalFace(text("face")); x.Valid() {
							v.Face = &x
						}
						if text("state") == "reserved" {
							a := deref(rack.ReservedU)
							a = append(a, v)
							rack.ReservedU = &a
						} else {
							a := deref(rack.OccupiedU)
							a = append(a, v)
							rack.OccupiedU = &a
						}
					}
				}
			}
		}
	}
	for n, r := range out.Resources {
		if v := byRack[r.ResourceKey]; v != nil {
			out.Resources[n] = *v
		}
	}
	iam.JSON(w, 200, out)
	return nil
}
func resourceIssue(code, subject, message string) c.KickoffPlanningIssue {
	return c.KickoffPlanningIssue{Code: code, Subject: subject, Message: message, Count: 1, Severity: "warning", Scope: "input"}
}

func planningOptionalNumber(raw string) *float32 {
	if raw == "" {
		return nil
	}
	n, e := strconv.ParseFloat(raw, 32)
	if e != nil {
		return nil
	}
	v := float32(n)
	return &v
}
