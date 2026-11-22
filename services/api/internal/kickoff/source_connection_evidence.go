package kickoff

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/skill"
)

var explicitSlotLabel = regexp.MustCompile(`(?i)^([a-z][a-z0-9]*)-([a-z]+-?[0-9]+)-u([0-9]+(?:\.[0-9]+)?)$`)

// An explicit location alias can identify a device only when all three columns
// independently describe that location and the resulting slot has one owner.
func sourceLocationKey(room, rack, unit string) string {
	room = strings.Trim(engineeringName(room), "- ")
	if slot := workbookDeviceSlot(workbookRackKey(rack), unit); room != "" && strings.TrimSpace(rack) != "" && slot != "" {
		return room + "|" + slot
	}
	return ""
}

// A formatter can change separators in a full device label. Require the
// independently recorded rack and U to agree before using that label as an alias.
func sourcePlacementLabelKey(label, rack, unit string) string {
	match := rackPosition.FindStringSubmatch(unit)
	if len(match) == 0 {
		return ""
	}
	u, err := strconv.ParseFloat(match[1], 64)
	if err != nil || u <= 0 {
		return ""
	}
	normalize := func(value string) string {
		return strings.Join(strings.FieldsFunc(engineeringName(value), func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune("-_.", r)
		}), "")
	}
	label, rack = normalize(label), normalize(rack)
	if label == "" || rack == "" {
		return ""
	}
	return label + "\x00" + rack + "\x00" + strconv.FormatFloat(u, 'f', -1, 64)
}

func indexWorkbookDevicePlacement(index sourceDeviceIndex, r workbookRecord) {
	name := textField(r.attrs, "display_name")
	proof := workbookDeviceNameEvidence(r)
	if name == "" || proof == nil || textField(r.attrs, "asset_type") == "" {
		return
	}
	unit := r.value("location.u_start")
	unitEvidence := r.evidence("location.u_start")
	if unit == "" || unitEvidence == nil {
		unit = r.value("location.u_label")
		unitEvidence = r.evidence("location.u_label")
	}
	if unitEvidence == nil {
		return
	}
	for _, path := range []string{"location.rack", "location.rack_alias", "location.source_rack_identifier"} {
		if r.evidence(path) == nil {
			continue
		}
		if key := sourcePlacementLabelKey(name, r.value(path), unit); key != "" {
			index.add("placement_label", key, workbookDeviceIdentity(r))
		}
	}
}

func sourceConnectionCategory(raw string) string {
	switch engineeringName(raw) {
	case "server", "服务器", "gpu server", "cpu server":
		return "server"
	case "switch", "交换机", "ethernet switch", "ib switch":
		return "switch"
	case "router", "路由器":
		return "router"
	case "storage", "storage appliance", "存储设备":
		return "storage"
	case "management server", "管理服务器":
		return "management_server"
	case "patch panel", "配线架":
		return "patch_panel"
	case "firewall", "防火墙":
		return "firewall"
	case "network device", "network_device", "网络设备":
		return "network_device"
	default:
		return ""
	}
}

type sourceDeviceProposal struct {
	ID     uuid.UUID      `json:"id"`
	Source uuid.UUID      `json:"source"`
	Chunk  uuid.UUID      `json:"chunk"`
	Origin uuid.UUID      `json:"origin"`
	Data   map[string]any `json:"content"`
}

// Build the workbook-wide relation index once, before AI role interpretation.
// It is also reusable for previously recognized imports through reconcile.
func prepareSourceConnectionEvidence(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	return updateSourceConnectionEvidence(ctx, tx, id, nil, nil)
}

func updateSourceConnectionEvidence(ctx context.Context, tx pgx.Tx, id uuid.UUID, readIDs, updateIDs []uuid.UUID) (bool, error) {
	rows, err := tx.Query(ctx, `SELECT c.candidate_id,c.source_document_id,c.chunk_id,c.content->>'entity_type',
 (c.content->'attributes')-'engineering',coalesce(c.content#>'{attributes,engineering}','{}'),
 jsonb_path_query_array(c.content,'$.field_evidence[*] ? (@.field_path == "display_name" || @.field_path == "asset_type" || @.field_path starts with "engineering.device." || @.field_path starts with "engineering.location." || @.field_path starts with "engineering.network." || @.field_path starts with "engineering.cable." || @.field_path starts with "engineering.endpoint_" || @.field_path starts with "endpoint_" || @.field_path == "length_mm")'),
 (c.committed_at IS NULL AND c.decision_id IS NULL AND c.review_state IN('suggested','needs_input')
  AND c.resolution='{}' AND NOT jsonb_path_exists(c.content,'$.field_evidence[*] ? (@.resolution_rule_ref == "human-review-v1")'))
 FROM kickoff.candidate c WHERE c.import_id=$1 AND c.planning_generation_id IS NULL AND c.review_state NOT IN('superseded','rejected')
 AND c.content->>'entity_type' IN('device','physical_connection')
 AND ($2::uuid[] IS NULL OR c.content->>'entity_type'='device' OR c.candidate_id=ANY($2)) ORDER BY c.candidate_id`, id, readIDs)
	if err != nil {
		return false, err
	}
	sources := map[uuid.UUID]*workbookSources{}
	slots := sourceDeviceIndex{}
	var devices, connections []workbookRecord
	var chunks []uuid.UUID
	editableDevices := map[uuid.UUID]bool{}
	knownDevices := map[string]bool{}
	for rows.Next() {
		var r workbookRecord
		var chunk uuid.UUID
		var editable bool
		if err = rows.Scan(&r.id, &r.document, &chunk, &r.kind, &r.attrs, &r.data, &r.fields, &editable); err != nil {
			rows.Close()
			return false, err
		}
		if sources[r.document] == nil {
			sources[r.document] = newWorkbookSources()
		}
		if r.kind == "physical_connection" {
			connections, chunks = append(connections, r), append(chunks, chunk)
			continue
		}
		devices = append(devices, r)
		editableDevices[r.id] = editable
	}
	if err = rows.Err(); err != nil {
		return false, err
	}
	links, devicePatches := workbookDeviceReferences(devices, editableDevices)
	if readIDs == nil {
		if err = persistWorkbookDeviceReferences(ctx, tx, id, links, devicePatches); err != nil {
			return false, err
		}
	}
	for _, r := range devices {
		if _, linked := links[r.id]; linked {
			continue
		}
		sources[r.document].collect(r)
		indexWorkbookDevicePlacement(sources[r.document].identities, r)
		name := textField(r.attrs, "display_name")
		for _, label := range workbookDeviceLabels(r) {
			if sourceValuePresent(label) {
				knownDevices[r.document.String()+"\x00"+engineeringName(label)] = true
			}
		}
		room := r.value("location.room_code")
		unit := r.value("location.u_label")
		if !strings.HasPrefix(engineeringName(unit), "u") {
			unit = r.value("location.u_start")
		}
		if key := sourceLocationKey(room, r.value("location.rack"), unit); key != "" && name != "" {
			proof := r.evidence("device.name")
			if proof == nil {
				proof = r.evidence("location.room_code")
			}
			owner := workbookDeviceIdentity(r)
			owner.proof = workbookDatum{name, proof}
			slots.add("position", key, owner)
		}
	}
	if len(connections) == 0 {
		return len(links) > 0, nil
	}
	patches, proposals := prepareWorkbookConnectionPatches(id, connections, chunks, sources, slots, knownDevices, links)
	if updateIDs != nil {
		wanted := make(map[uuid.UUID]bool, len(updateIDs))
		for _, candidate := range updateIDs {
			wanted[candidate] = true
		}
		patches = slices.DeleteFunc(patches, func(p workbookPatch) bool { return !wanted[p.ID] })
	}
	if len(proposals) > 0 {
		if _, err = tx.Exec(ctx, `INSERT INTO kickoff.chunk_run(chunk_id,import_id,source_document_id,section_id,stage,state,normalization_revision,row_start,row_count)
 SELECT x.chunk,k.import_id,k.source_document_id,k.section_id,'commit','succeeded','source-connection-owners:'||k.chunk_id::text,k.row_start,count(*)
 FROM jsonb_to_recordset($1::jsonb) x(chunk uuid,origin uuid) JOIN kickoff.chunk_run k ON k.chunk_id=x.origin
 GROUP BY x.chunk,k.chunk_id ON CONFLICT(chunk_id) DO NOTHING`, marsh(proposals)); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,content,review_state,issue_type)
 SELECT x.id,$1,x.source,x.chunk,x.content,'suggested','engineering_extracted'
 FROM jsonb_to_recordset($2::jsonb) x(id uuid,source uuid,chunk uuid,content jsonb) ON CONFLICT(candidate_id) DO NOTHING`, id, marsh(proposals)); err != nil {
			return false, err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE kickoff.candidate c
 SET content=jsonb_set(jsonb_set(c.content,'{attributes}',(c.content->'attributes')||x.attrs||jsonb_build_object(
    'engineering',(coalesce(c.content#>'{attributes,engineering}','{}')-ARRAY['connection.validation','connection.conflict_members','connection.conflict_subject','connection.conflict_ports','connection.duplicate_of','connection.repeated_sources','connection.pair_key'])||x.engineering)
    ||CASE WHEN coalesce(x.units,'{}')<>'{}' AND x.units<>'null' THEN jsonb_build_object('engineering_units',coalesce(c.content#>'{attributes,engineering_units}','{}')||x.units) ELSE '{}' END,true),
    '{field_evidence}',coalesce(c.content->'field_evidence','[]')||x.evidence,true),revision=c.revision+1
 FROM jsonb_to_recordset($2::jsonb) x(id uuid,attrs jsonb,engineering jsonb,evidence jsonb,units jsonb)
 WHERE c.import_id=$1 AND c.candidate_id=x.id AND c.committed_at IS NULL AND c.review_state IN('suggested','needs_input')
 AND (c.decision_id IS NULL OR $3::uuid[] IS NOT NULL)
 AND (x.attrs<>'{}' OR x.evidence<>'[]' OR coalesce(c.content#>'{attributes,engineering}','{}') IS DISTINCT FROM
    (coalesce(c.content#>'{attributes,engineering}','{}')-ARRAY['connection.validation','connection.conflict_members','connection.conflict_subject','connection.conflict_ports','connection.duplicate_of','connection.repeated_sources','connection.pair_key'])||x.engineering)`, id, marsh(patches), updateIDs)
	return len(links)+len(proposals) > 0 || tag.RowsAffected() > 0, err
}

func prepareWorkbookConnectionPatches(id uuid.UUID, records []workbookRecord, chunks []uuid.UUID, sources map[uuid.UUID]*workbookSources, slots sourceDeviceIndex, knownDevices map[string]bool, links map[uuid.UUID]sourceIdentity) ([]workbookPatch, []sourceDeviceProposal) {
	type deviceEvidence struct {
		record, side int
		category     string
	}
	qualified := map[string]deviceEvidence{}
	patches := make([]workbookPatch, len(records))
	for i, r := range records {
		patches[i] = workbookPatch{ID: r.id, Attrs: map[string]any{}, Engineering: map[string]any{}, Evidence: []map[string]any{}}
		if r.attrs["source_context"] == true || referenceConnectionUsage(r.value("source.connection_usage")) || textField(r.attrs, "relationship_action") == "remove" {
			continue
		}
		for j, side := range sourceConnectionSides {
			if r.humanEndpoint(side) {
				continue
			}
			name := textField(r.attrs, side+"_device")
			if !sourceValuePresent(name) || !sourceValuePresent(textField(r.attrs, side+"_port")) {
				continue
			}
			path := side + ".device_candidate_id"
			if previous := r.value(path); previous == "" {
				match, conflict := sources[r.document].identities.owner(r, side)
				if conflict {
					patches[i].Engineering[side+".identity_conflict"] = true
					continue
				}
				if match.candidate == "" {
					match, conflict = sources[r.document].identities.namedOwner(r, side, name)
					if conflict {
						patches[i].Engineering[side+".identity_conflict"] = true
						continue
					}
				}
				if match.candidate == "" {
					key := sourcePlacementLabelKey(name, r.value(side+".rack"), r.value(side+".u_start"))
					match = sources[r.document].identities[identityKey("placement_label", key)]
				}
				if match.candidate == "" {
					if parts := explicitSlotLabel.FindStringSubmatch(name); len(parts) == 4 {
						match = slots[identityKey("position", sourceLocationKey(parts[1], parts[2], parts[3]))]
					}
				}
				if match.candidate != "" {
					if match.contradicts(r, side) {
						patches[i].Engineering[side+".identity_conflict"] = true
						continue
					}
					if r.data[side+".identity_conflict"] == true {
						patches[i].Engineering[side+".identity_conflict"] = false
					}
					patches[i].Engineering[path] = match.candidate
					patches[i].link("engineering."+path, match.candidate, match.proof)
					continue
				}
			} else {
				if ref, e := uuid.Parse(previous); e == nil {
					if match, linked := links[ref]; linked {
						patches[i].Engineering[path] = match.candidate
						patches[i].link("engineering."+path, match.candidate, match.proof)
					}
				}
				continue
			}
			key := sourceEndpointKey(r, side)
			if knownDevices[r.document.String()+"\x00"+engineeringName(name)] || r.data[side+".identity_conflict"] == true {
				continue
			}
			category := sourceConnectionCategory(r.value(side + ".device_category"))
			if category == "" || r.evidence(side+".device_category") == nil || sourceNameEvidence(r, side) == nil {
				continue
			}
			if previous, found := qualified[key]; !found {
				qualified[key] = deviceEvidence{i, j, category}
			} else if previous.category != category {
				qualified[key] = deviceEvidence{}
			}
		}
	}
	proposals := []sourceDeviceProposal{}
	for name, source := range qualified {
		if source.category == "" {
			continue
		}
		r, side := records[source.record], sourceConnectionSides[source.side]
		candidate := uuid.NewSHA1(id, []byte("source-endpoint-device:"+name))
		label := textField(r.attrs, side+"_device")
		proof := workbookPatch{}
		proof.link("display_name", label, workbookDatum{label, sourceNameEvidence(r, side)})
		proof.link("asset_type", source.category, workbookDatum{source.category, r.evidence(side + ".device_category")})
		origin := chunks[source.record]
		chunk := uuid.NewSHA1(origin, []byte("source-connection-owners"))
		proposals = append(proposals, sourceDeviceProposal{candidate, r.document, chunk, origin, map[string]any{
			"candidate_id": candidate, "entity_type": "device", "attributes": map[string]any{"display_name": label, "asset_type": source.category},
			"field_evidence": proof.Evidence, "unresolved_fields": []string{}, "warnings": []string{},
		}})
	}
	for i, r := range records {
		if r.attrs["source_context"] == true || referenceConnectionUsage(r.value("source.connection_usage")) || textField(r.attrs, "relationship_action") == "remove" {
			continue
		}
		for _, side := range sourceConnectionSides {
			key := sourceEndpointKey(r, side)
			path := side + ".device_candidate_id"
			// Do not replace an explicit or cross-sheet owner with a derived one.
			if qualified[key].category != "" && r.value(path) == "" && patches[i].Engineering[path] == nil && r.data[side+".identity_conflict"] != true && patches[i].Engineering[side+".identity_conflict"] != true {
				owner := uuid.NewSHA1(id, []byte("source-endpoint-device:"+key)).String()
				patches[i].Engineering[path] = owner
				patches[i].link("engineering."+path, owner, workbookDatum{textField(r.attrs, side+"_device"), sourceNameEvidence(r, side)})
			}
		}
	}
	reconcileWorkbookConnections(records, patches, sources)
	return patches, proposals
}

func sourceNameEvidence(r workbookRecord, side string) map[string]any {
	for _, field := range r.fields {
		if field["field_path"] == side+"_device" {
			return field
		}
	}
	return nil
}

func (s *Service) indexSourceConnections(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	const step = "source_connection_index"
	generation, _, err := s.engineeringRevision(ctx, id)
	if err != nil {
		return err
	}
	var done bool
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kickoff.engineering_checkpoint
 WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step=$4 AND subject_id=$1 AND state='succeeded')`, id, generation, skill.Version, step).Scan(&done); err != nil || done {
		return err
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	if _, err = prepareSourceConnectionEvidence(ctx, tx, id); err != nil {
		return err
	}
	if err = engineeringCheckpoint(ctx, tx, j, id, generation, step, id, "succeeded", map[string]any{}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
