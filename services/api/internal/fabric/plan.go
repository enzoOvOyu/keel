package fabric

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ingestion"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Service) diffPlan(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.read", false); err != nil {
		return err
	}
	workspace, err := s.workspace(r.Context(), *iam.Current(r))
	if err != nil {
		return err
	}
	from, err := strconv.ParseInt(r.URL.Query().Get("from_revision"), 10, 64)
	if err != nil || from < 0 {
		return iam.Invalid
	}
	to, err := strconv.ParseInt(r.URL.Query().Get("to_revision"), 10, 64)
	if err != nil || to < 1 {
		return iam.Invalid
	}
	read := func(n int64) (v f.FabricPlan, e error) {
		if n == 0 {
			return v, nil
		}
		var raw []byte
		e = s.IAM.Pool.QueryRow(r.Context(), `SELECT payload FROM fabric.plan_revision WHERE workspace_id=$1 AND revision=$2`, workspace.WorkspaceId, n).Scan(&raw)
		if e == nil {
			e = json.Unmarshal(raw, &v)
		}
		return
	}
	a, err := read(from)
	if err != nil {
		return err
	}
	b, err := read(to)
	if err != nil {
		return err
	}
	out := f.FabricPlanDiff{FromRevision: from, ToRevision: to, Changes: []f.FabricPlanChange{}}
	for _, kind := range []string{"plane", "device", "group", "port"} {
		before, after := intentObjects(a, kind), intentObjects(b, kind)
		keys := map[string]bool{}
		for k := range before {
			keys[k] = true
		}
		for k := range after {
			keys[k] = true
		}
		ordered := []string{}
		for k := range keys {
			ordered = append(ordered, k)
		}
		sort.Strings(ordered)
		for _, key := range ordered {
			if !reflect.DeepEqual(before[key], after[key]) {
				out.Changes = append(out.Changes, f.FabricPlanChange{ObjectType: f.FabricPlanChangeObjectType(kind), ObjectId: key, Field: "intent", Before: before[key], After: after[key]})
			}
		}
	}
	iam.JSON(w, 200, out)
	return nil
}
func intentObjects(p f.FabricPlan, kind string) map[string]any {
	out := map[string]any{}
	switch kind {
	case "plane":
		for _, v := range p.Planes {
			out[v.PlaneId.String()] = v
		}
	case "device":
		for _, v := range p.Devices {
			out[v.AssetId.String()+":"+v.PlaneId.String()] = v
		}
	case "group":
		if p.Groups != nil {
			for _, v := range *p.Groups {
				out[v.GroupId.String()] = v
			}
		}
	case "port":
		if p.PortIntents != nil {
			for _, v := range *p.PortIntents {
				out[v.PortId.String()] = v
			}
		}
	}
	return out
}
func (s *Service) importPlan(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.blueprint.write", true); err != nil {
		return err
	}
	workspace, err := s.workspace(r.Context(), *iam.Current(r))
	if err != nil {
		return err
	}
	if s.Store == nil || s.Scanner == nil {
		return iam.Unavailable
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<20)
	if err = r.ParseMultipartForm(8 << 20); err != nil {
		return iam.Invalid
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("file")
	if err != nil {
		return iam.Invalid
	}
	defer file.Close()
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".csv" && ext != ".xlsx" {
		return taskError("UNSUPPORTED_PLAN_FORMAT", "Upload XLSX or CSV")
	}
	tmp, err := os.CreateTemp("", "fabric-plan-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hash), file)
	if err != nil {
		return err
	}
	if _, err = tmp.Seek(0, 0); err != nil {
		return err
	}
	if err = s.Scanner.Scan(r.Context(), tmp); err != nil {
		return err
	}
	out := f.FabricImport{ImportId: uuid.New(), WorkspaceRevision: workspace.Revision, Filename: filepath.Base(header.Filename), Sha256: fmt.Sprintf("%x", hash.Sum(nil)), CreatedAt: time.Now().UTC(), Headers: []string{}, Samples: []map[string]string{}}
	var parsed bytes.Buffer
	err = ingestion.Parse(r.Context(), tmp.Name(), header.Filename, func(row ingestion.Row) error {
		if len(row.Headers) == 0 {
			return nil
		}
		values := map[string]string{}
		for i, key := range row.Headers {
			if i < len(row.Cells) {
				values[key] = row.Cells[i].Raw
			}
		}
		if len(out.Headers) == 0 {
			out.Headers = row.Headers
		}
		out.RowCount++
		if len(out.Samples) < 12 {
			out.Samples = append(out.Samples, values)
		}
		return json.NewEncoder(&parsed).Encode(struct {
			Row    int
			Values map[string]string
		}{row.Number, values})
	})
	if err != nil {
		return err
	}
	store, err := s.Store(r.Context())
	if err != nil {
		return err
	}
	prefix := "fabric/" + workspace.ProjectId.String() + "/imports/" + out.ImportId.String()
	if _, err = tmp.Seek(0, 0); err != nil {
		return err
	}
	if err = store.Put(r.Context(), prefix+"/source", tmp, size, "application/octet-stream", base64.StdEncoding.EncodeToString(hash.Sum(nil))); err != nil {
		return err
	}
	sum := sha256.Sum256(parsed.Bytes())
	if err = store.Put(r.Context(), prefix+"/rows.jsonl", bytes.NewReader(parsed.Bytes()), int64(parsed.Len()), "application/x-ndjson", base64.StdEncoding.EncodeToString(sum[:])); err != nil {
		return err
	}
	err = s.IAM.Transaction(r, "fabric.plan.import", out.ImportId.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `INSERT INTO fabric.plan_import(import_id,workspace_id,workspace_revision,filename,sha256,source_key,rows_key,row_count,headers,preview,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, out.ImportId, workspace.WorkspaceId, workspace.Revision, out.Filename, out.Sha256, prefix+"/source", prefix+"/rows.jsonl", out.RowCount, out.Headers, jsonBytes(out.Samples), iam.Current(r).UserID)
		return e
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) applyPlanImport(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.scope(r, "fabric.blueprint.write", true); err != nil {
		return err
	}
	id, err := iam.ID(r, "import_id")
	if err != nil {
		return err
	}
	var in f.FabricImportMapping
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	workspace, err := s.workspace(r.Context(), *iam.Current(r))
	if err != nil {
		return err
	}
	var key string
	var revision int64
	if err = s.IAM.Pool.QueryRow(r.Context(), `SELECT rows_key,workspace_revision FROM fabric.plan_import WHERE import_id=$1 AND workspace_id=$2`, id, workspace.WorkspaceId).Scan(&key, &revision); err != nil {
		return err
	}
	if revision != workspace.Revision {
		return iam.Conflict
	}
	plan, err := s.plan(r.Context(), workspace)
	if err != nil {
		return err
	}
	if plan.Revision != in.ExpectedPlanRevision {
		return iam.Conflict
	}
	if s.Store == nil {
		return iam.Unavailable
	}
	store, err := s.Store(r.Context())
	if err != nil {
		return err
	}
	body, err := store.Get(r.Context(), key)
	if err != nil {
		return err
	}
	defer body.Close()
	ids, err := s.CMDB.FabricDeviceIDs(r.Context(), *iam.Current(r), workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
	if err != nil {
		return err
	}
	allowed := map[uuid.UUID]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	planes := map[string]f.FabricPlane{}
	for _, v := range plan.Planes {
		planes[v.Name] = v
	}
	devices := intentObjects(plan, "device")
	groups := intentObjects(plan, "group")
	ports := intentObjects(plan, "port")
	out := f.FabricImportResult{}
	out.Issues = []struct {
		Message string `json:"message"`
		Row     int    `json:"row"`
	}{}
	issue := func(row int, message string) {
		out.UnresolvedRows++
		if len(out.Issues) < 100 {
			out.Issues = append(out.Issues, struct {
				Message string `json:"message"`
				Row     int    `json:"row"`
			}{message, row})
		} else {
			out.IssuesTruncated = true
		}
	}
	scan := bufio.NewScanner(body)
	scan.Buffer(make([]byte, 4096), 4<<20)
	for scan.Scan() {
		var row struct {
			Row    int
			Values map[string]string
		}
		if err = json.Unmarshal(scan.Bytes(), &row); err != nil {
			return err
		}
		value := func(column string) string { return strings.TrimSpace(row.Values[column]) }
		optional := func(column *string) string {
			if column == nil {
				return ""
			}
			return value(*column)
		}
		asset, e := uuid.Parse(value(in.AssetIdColumn))
		if e != nil || !allowed[asset] {
			issue(row.Row, "Asset ID is not a device in this fixed input")
			continue
		}
		name, purpose, technology, role := value(in.PlaneColumn), f.FabricPlanePurpose(value(in.PurposeColumn)), f.FabricPlaneTechnology(value(in.TechnologyColumn)), value(in.RoleColumn)
		if name == "" || !purpose.Valid() || !technology.Valid() || role == "" {
			issue(row.Row, "Plane, purpose, technology and role must be explicit supported values")
			continue
		}
		plane, ok := planes[name]
		if !ok {
			plane = f.FabricPlane{PlaneId: uuid.NewSHA1(workspace.WorkspaceId, []byte("plane:"+name)), Name: name, Purpose: purpose, Technology: technology}
		}
		if plane.Purpose != purpose || plane.Technology != technology {
			issue(row.Row, "Plane purpose/technology conflicts with existing intent")
			continue
		}
		device := f.FabricDeviceIntent{AssetId: asset, PlaneId: plane.PlaneId, Role: role}
		if tier := optional(in.TierColumn); tier != "" {
			device.Tier = &tier
		}
		var group *f.FabricGroup
		if name := optional(in.GroupColumn); name != "" {
			v := f.FabricGroup{GroupId: uuid.NewSHA1(plane.PlaneId, []byte(name)), PlaneId: plane.PlaneId, Name: name}
			device.GroupId = &v.GroupId
			group = &v
		}
		var portIntent *f.FabricPortIntent
		if raw := optional(in.PortIdColumn); raw != "" {
			port, e := uuid.Parse(raw)
			purpose := f.FabricPortIntentPurpose(optional(in.PortPurposeColumn))
			if e != nil || !purpose.Valid() {
				issue(row.Row, "Port ID and purpose are invalid")
				continue
			}
			v := f.FabricPortIntent{PortId: port, AssetId: asset, PlaneId: plane.PlaneId, Purpose: purpose}
			portIntent = &v
		}
		planes[name] = plane
		devices[asset.String()+":"+plane.PlaneId.String()] = device
		if group != nil {
			groups[group.GroupId.String()] = *group
		}
		if portIntent != nil {
			ports[portIntent.PortId.String()] = *portIntent
		}
		out.AppliedRows++
	}
	if err = scan.Err(); err != nil {
		return err
	}
	write := f.FabricPlanWrite{WorkspaceRevision: workspace.Revision, ExpectedRevision: plan.Revision, ChangeNote: "Imported network intent", Planes: []f.FabricPlane{}, Devices: []f.FabricDeviceIntent{}}
	gs := []f.FabricGroup{}
	ps := []f.FabricPortIntent{}
	for _, v := range planes {
		write.Planes = append(write.Planes, v)
	}
	for _, v := range devices {
		write.Devices = append(write.Devices, v.(f.FabricDeviceIntent))
	}
	for _, v := range groups {
		gs = append(gs, v.(f.FabricGroup))
	}
	for _, v := range ports {
		ps = append(ps, v.(f.FabricPortIntent))
	}
	sort.Slice(write.Planes, func(i, j int) bool { return write.Planes[i].PlaneId.String() < write.Planes[j].PlaneId.String() })
	sort.Slice(write.Devices, func(i, j int) bool {
		return write.Devices[i].AssetId.String()+write.Devices[i].PlaneId.String() < write.Devices[j].AssetId.String()+write.Devices[j].PlaneId.String()
	})
	write.Groups = &gs
	write.PortIntents = &ps
	if out.AppliedRows == 0 {
		out.Plan = plan
	} else {
		out.Plan, err = s.writePlan(r, write)
		if err != nil {
			return err
		}
	}
	iam.JSON(w, 200, out)
	return nil
}
