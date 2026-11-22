package kickoff

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
	"regexp"
	"strconv"
	"strings"
)

var engineeringTargets = map[string]string{
	"device.name": "display_name", "device.category": "asset_type", "device.model": "model_name", "device.manufacturer": "manufacturer", "device.serial_number": "serial_number",
	"location.rack": "rack_name", "location.u_start": "u_start", "location.u_height": "u_height", "location.mounting_face": "mounting_face",
	"endpoint_a.device": "endpoint_a_device", "endpoint_a.port": "endpoint_a_port", "endpoint_b.device": "endpoint_b_device", "endpoint_b.port": "endpoint_b_port",
	"endpoint_a.device_label": "endpoint_a_device", "endpoint_b.device_label": "endpoint_b_device",
	"cable.media": "cable_type", "cable.length": "length_mm",
	"interface.name": "interface_name", "interface.kind": "interface_kind", "interface.purpose": "network_purpose",
	"interface.port": "port_name", "interface.mac": "mac", "interface.address": "address",
}
var rackPosition = regexp.MustCompile(`(?i)^\s*(?:u\s*)?([0-9]+(?:\.[0-9]+)?)\s*u?-?\s*$`)
var cableLengthValue = regexp.MustCompile(`(?i)^([0-9]+(?:\.[0-9]+)?)\s*(mm|cm|m|毫米|厘米|米)?_*$`)

func cableLengthMillimetres(raw, declared string) (float64, string, bool) {
	match := cableLengthValue.FindStringSubmatch(strings.TrimSpace(raw))
	if match == nil {
		return 0, "", false
	}
	unit := declared
	if match[2] != "" {
		unit = strings.ToLower(match[2])
	}
	switch unit {
	case "米":
		unit = "m"
	case "厘米":
		unit = "cm"
	case "毫米":
		unit = "mm"
	}
	factor, supported := unitFactor(unit, "mm")
	length, err := strconv.ParseFloat(match[1], 64)
	return length * factor, unit, supported && err == nil && length > 0
}

// A semantic plan compiles into ordinary bulk extraction, not executable model code.
// Unbound CMDB fields remain in attributes.engineering with source evidence.
func extractEngineering(row ingestion.Row, id uuid.UUID, plan skill.EngineeringPlan, groups map[string]string) []normalized {
	if groups == nil {
		groups = map[string]string{}
	}
	plan, caption, reference := sourceRowPlan(row, plan, groups)
	return extractSourceRow(row, id, plan, groups, caption, reference, false)
}

func extractSourceRow(row ingestion.Row, id uuid.UUID, plan skill.EngineeringPlan, groups map[string]string, caption string, reference, mapped bool) []normalized {
	if !mapped {
		reason := auxiliarySourceReason(row, plan)
		if reason == "" && !reference && modelAuxiliaryRow(row, plan) {
			reason = "source_annotation"
		}
		if reason == "" && reference && repeatedSourceHeader(row, groups) {
			reason = "repeated_header"
		}
		if reason != "" {
			return []normalized{filteredSourceCandidate(row, id, reason)}
		}
	}
	if reference {
		record := sourceContextCandidate(row, id, caption)
		if caption == groups["source_connection_group"] {
			saveGroupProof(groups, "source_connection_group", caption, record)
		}
		return []normalized{record}
	}
	return extractEngineeringRegions(row, id, plan, groups)
}

func repeatedSourceHeader(row ingestion.Row, groups map[string]string) bool {
	values := make([]string, len(row.Cells))
	for i, cell := range row.Cells {
		values[i] = cell.Raw
	}
	key := strings.Join(values, "\x1f")
	return key != "" && (key == groups["workbook_headers"] || key == groups["source_headers"])
}

func extractEngineeringRegions(row ingestion.Row, id uuid.UUID, plan skill.EngineeringPlan, groups map[string]string) []normalized {
	if !meaningfulSourceRow(row) {
		return []normalized{sourceContextCandidate(row, id, "")}
	}
	sourceHeaders := row.Headers
	if active := groups["source_headers"]; active != "" {
		sourceHeaders = strings.Split(active, "\x1f")
	}
	output := []normalized{}
	for index, region := range plan.Regions {
		if row.Number < region.Start || row.Number > region.End {
			continue
		}
		value := func(column int) string {
			if column < 1 || column > len(row.Cells) {
				return ""
			}
			return sourceCellValue(row.Cells[column-1])
		}
		present := 0
		for _, column := range region.Required {
			if v := value(column); v != "" && v != "-" {
				present++
			}
		}
		meaningful := false
		for _, binding := range region.Bindings {
			if sourceBindingValue(sourceEndpointCell(row, binding), binding.Path) != "" && !strings.HasPrefix(binding.Path, "source.") && !strings.HasSuffix(binding.Path, ".dedup_key") && !strings.HasSuffix(binding.Path, ".first_occurrence") {
				meaningful = true
				break
			}
		}
		candidateID := id
		if index > 0 {
			candidateID = uuid.NewSHA1(id, []byte(fmt.Sprintf("engineering-region:%d", index)))
		}
		if len(region.Required) > 0 && present == 0 && !meaningful {
			parts := []string{}
			for _, column := range region.Groups {
				if v := value(column); v != "" {
					parts = append(parts, v)
				}
			}
			if len(parts) > 0 {
				groups[region.Name] = strings.Join(parts, " ")
				delete(groups, region.Name+".proof")
				record := sourceContextCandidate(row, candidateID, groups[region.Name])
				saveGroupProof(groups, region.Name, groups[region.Name], record)
				output = append(output, record)
			}
			continue
		}
		if !meaningful {
			continue
		}
		mappings := []c.KickoffMappingField{}
		semantic := map[string]any{}
		units := map[string]any{}
		covered := map[int]bool{}
		positional := row
		positional.Cells = append([]ingestion.Cell(nil), row.Cells...)
		positional.Headers = make([]string, len(row.Cells))
		var lengthMM float64
		var lengthColumn int
		// A row may contain several independent side-by-side tables. Columns
		// bound by another active region are not missing fields of this one.
		for _, other := range plan.Regions {
			if row.Number < other.Start || (other.End > 0 && row.Number > other.End) {
				continue
			}
			for _, binding := range other.Bindings {
				covered[binding.Column] = true
			}
			for _, column := range other.Groups {
				covered[column] = true
			}
		}
		for _, binding := range region.Bindings {
			if binding.Column < 1 || binding.Column > len(row.Cells) {
				continue
			}
			covered[binding.Column] = true
			cell := sourceEndpointCell(row, binding)
			raw := sourceBindingValue(cell, binding.Path)
			if raw == "" {
				continue
			}
			positional.Cells[binding.Column-1] = cell
			if previous, exists := semantic[binding.Path]; exists && previous != raw {
				semantic[binding.Path+fmt.Sprintf(".column_%d", binding.Column)] = raw
			} else {
				semantic[binding.Path] = raw
			}
			if binding.Unit != "" {
				units[binding.Path] = binding.Unit
			}
			if binding.Path == "cable.length" {
				if mm, unit, ok := cableLengthMillimetres(raw, binding.Unit); ok && lengthColumn == 0 {
					lengthMM, lengthColumn = mm, binding.Column
					units[binding.Path] = unit
				}
			} else if target := engineeringTargets[binding.Path]; target != "" {
				column := fmt.Sprintf("column_%d", binding.Column)
				mappings = append(mappings, c.KickoffMappingField{SourceColumn: column, TargetFieldPath: target, Normalizer: "trim"})
			}
		}
		intent := map[string]string{"device": "asset_inventory", "physical_connection": "physical_connectivity", "rack_placement": "rack_placement", "component": "hardware_inventory", "interface": "hardware_inventory"}[region.Kind]
		// Model bindings refer to exact positions, including repeated column captions.
		for i := range row.Cells {
			positional.Headers[i] = fmt.Sprintf("column_%d", i+1)
			if !covered[i+1] && i < len(row.Headers) {
				positional.Headers[i] = row.Headers[i]
			}
		}
		n := normalize(positional, candidateID, mappings, intent)
		n.Content["entity_type"] = region.Kind
		attrs := n.Content["attributes"].(map[string]any)
		if region.Class != "" {
			attrs["engineering_class_proposal"] = region.Class
		}
		if lengthColumn != 0 {
			attrs["length_mm"] = lengthMM
		}
		attrs["engineering"] = semantic
		attrs["engineering_units"] = units
		attrs["source_region"] = region.Name
		if len(region.Knowledge) > 0 {
			attrs["region_knowledge"] = region.Knowledge
			refs := make([]uuid.UUID, 0, len(region.Knowledge))
			for _, source := range region.Knowledge {
				refs = append(refs, source.Ref)
			}
			n.Content["knowledge_evidence_refs"] = refs
		}
		groupKey := region.Name
		if region.Kind == "physical_connection" && groups["source_connection_group"] != "" {
			groupKey = "source_connection_group"
		}
		group := groups[groupKey]
		if group != "" {
			attrs["source_group"] = group
			semantic["source.group"] = group
		}
		for _, key := range []string{"u_start", "u_height"} {
			if raw, ok := attrs[key].(string); ok {
				if m := rackPosition.FindStringSubmatch(raw); len(m) > 1 {
					attrs[key], _ = strconv.ParseFloat(m[1], 64)
				}
			}
		}
		var categoryHeaderColumn int
		if region.Kind == "device" {
			classifyWorkbookDevice(attrs, semantic)
			if textField(attrs, "asset_type") == "" {
				headers := row.Headers
				if saved := groups["source_headers"]; saved != "" {
					headers = strings.Split(saved, "\x1f")
				}
				for _, binding := range region.Bindings {
					if binding.Path != "device.name" || binding.Column < 1 || binding.Column > len(headers) || sourceValue(row, binding.Column) == "" {
						continue
					}
					if category := sourceHeaderDeviceCategory(headers[binding.Column-1]); category != "" {
						attrs["asset_type"], categoryHeaderColumn = category, binding.Column
						break
					}
				}
			}
			// Anonymous stock or descriptive rows are source context. Rows with
			// a usable name and a genuinely ambiguous category stay reviewable.
			unnamedPlacement := textField(attrs, "model_name") != "" && textField(attrs, "rack_name") != "" && attrs["u_start"] != nil
			if textField(attrs, "display_name") == "" && textField(attrs, "asset_type") == "" && !unnamedPlacement {
				output = append(output, sourceContextCandidate(row, candidateID, ""))
				continue
			}
		}
		if region.Name == "rack_elevation" {
			workbookElevationEvidence(row, region.Bindings[0].Column, attrs, semantic, groups)
		}
		if region.Name == "rack_planning_scale" {
			var headers map[int]string
			_ = json.Unmarshal([]byte(groups["workbook_elevation"]), &headers)
			semantic["location.rack"] = headers[region.Bindings[0].Column+1]
		}
		if region.Kind == "engineering_evidence" || region.Kind == "material_summary" {
			attrs["source_context"] = true
			semantic["source.record_kind"] = region.Name
			if textField(semantic, "location.rack") != "" && textField(semantic, "location.grid_row") != "" &&
				textField(semantic, "location.grid_column") != "" {
				semantic["source.record_kind"] = "rack_grid"
			}
			if textField(semantic, "power.psu_slot") != "" && textField(semantic, "power.outlet") != "" {
				semantic["source.record_kind"] = "power_wiring"
			}
		}
		fields := n.Content["field_evidence"].([]map[string]any)
		// A host inventory can use the compute role as its explicit category.
		// Retain the original role and the actual model/serial fields separately.
		roleCategory := ""
		if region.Kind == "device" && textField(attrs, "asset_type") == "" && textField(attrs, "display_name") != "" &&
			textField(semantic, "device.customer_asset_id") != "" && textField(attrs, "serial_number") != "" && textField(attrs, "model_name") != "" {
			roleCategory = sourceConnectionCategory(textField(semantic, "device.role"))
			switch engineeringName(textField(semantic, "device.role")) {
			case "gpu", "cpu", "compute":
				for _, binding := range region.Bindings {
					if binding.Path == "device.name" && binding.Column <= len(sourceHeaders) {
						switch engineeringName(sourceHeaders[binding.Column-1]) {
						case "hostname", "主机名":
							roleCategory = "server"
						}
					}
				}
			}
			if roleCategory != "" {
				attrs["asset_type"] = roleCategory
			}
		}
		if mergedRange := textField(attrs, "layout_cell_range"); region.Name == "rack_elevation" && mergedRange != "" {
			column := region.Bindings[0].Column
			locator := map[string]any{"kind": "spreadsheet", "sheet": row.Section, "cell_range": mergedRange}
			raw := map[string]any{"merged_range": mergedRange, "top_u": sourceValue(row, column-1)}
			for _, path := range []string{"location.layout_u_min", "location.layout_u_span"} {
				ref := uuid.NewSHA1(candidateID, []byte("engineering:"+path))
				n.Evidence = append(n.Evidence, evidenceValue{ref, locator, raw, semantic[path]})
				fields = append(fields, map[string]any{
					"field_path": "engineering." + path, "source_kind": "project_file", "project_evidence_ref": ref,
					"resolved_locator": locator, "raw_value": raw, "normalized_value": semantic[path], "resolution_rule_ref": skill.Version,
				})
			}
		}
		for _, binding := range region.Bindings {
			if binding.Column < 1 || binding.Column > len(row.Cells) {
				continue
			}
			cell := sourceEndpointCell(row, binding)
			if cell.Raw == "" && cell.Formula == "" {
				continue
			}
			ref := uuid.NewSHA1(candidateID, []byte("engineering:"+binding.Path+fmt.Sprint(binding.Column)))
			raw := originalCellEvidence(cell)
			n.Evidence = append(n.Evidence, evidenceValue{ref, cell.Locator, raw, cell.Raw})
			fields = append(fields, map[string]any{"field_path": "engineering." + binding.Path, "source_kind": "project_file", "project_evidence_ref": ref, "resolved_locator": cell.Locator, "raw_value": raw, "normalized_value": cell.Raw, "resolution_rule_ref": skill.Version})
			if roleCategory != "" && binding.Path == "device.role" {
				fields = append(fields, map[string]any{"field_path": "asset_type", "source_kind": "project_file", "project_evidence_ref": ref, "resolved_locator": cell.Locator, "raw_value": raw, "normalized_value": roleCategory, "resolution_rule_ref": "kickoff.explicit-inventory-role-v1"})
			}
			if region.Kind == "physical_connection" && strings.HasSuffix(binding.Path, ".device") {
				var header string
				if binding.Column <= len(sourceHeaders) {
					header = strings.ToLower(sourceHeaders[binding.Column-1])
				}
				_, rank, _ := classifyEndpointHeader(header)
				if rank == 4 { // A qualified device-name column also gives the category.
					category := "server"
					if strings.Contains(header, "switch") || strings.Contains(header, "交换机") {
						category = "switch"
					}
					path := strings.TrimSuffix(binding.Path, ".device") + ".device_category"
					if semantic[path] == nil {
						semantic[path] = category
						fields = append(fields, map[string]any{"field_path": "engineering." + path, "source_kind": "project_file", "project_evidence_ref": ref, "resolved_locator": cell.Locator, "raw_value": raw, "normalized_value": category, "resolution_rule_ref": "kickoff.typed-endpoint-header-v1"})
					}
				}
			}
			if binding.Column == categoryHeaderColumn && binding.Path == "device.name" {
				fields = append(fields, map[string]any{"field_path": "asset_type", "source_kind": "project_file", "project_evidence_ref": ref, "resolved_locator": cell.Locator, "raw_value": raw, "normalized_value": attrs["asset_type"], "resolution_rule_ref": "kickoff.typed-device-header-v1"})
			}
			if binding.Path == "cable.length" && binding.Column == lengthColumn {
				fields = append(fields, map[string]any{"field_path": "length_mm", "source_kind": "project_file", "project_evidence_ref": ref, "resolved_locator": cell.Locator, "raw_value": raw, "normalized_value": lengthMM, "resolution_rule_ref": "kickoff.cable-length-mm-v1"})
			}
		}
		if region.Kind == "physical_connection" {
			fields = completePrintedEndpointPorts(attrs, semantic, fields)
		}
		n.Content["field_evidence"] = addGroupProof(fields, groups, groupKey, group)
		// Unbound annotations remain in raw evidence. Only a missing endpoint
		// makes an extracted connection incomplete here.
		unresolved := make([]string, 0)
		if region.Kind == "physical_connection" {
			for _, side := range []string{"endpoint_a", "endpoint_b"} {
				if attrs[side] == nil {
					unresolved = append(unresolved, side)
				}
			}
			if referenceConnectionUsage(textField(semantic, "source.connection_usage")) || !hasSourceEndpoint(attrs, semantic) {
				n.Content["entity_type"] = "engineering_evidence"
				attrs["source_context"] = true
				semantic["source.record_kind"] = "connection_reference"
				n.Content["unresolved_fields"] = []string{}
				n.State, n.Issue = "needs_input", "SOURCE_CONTEXT_REFERENCE"
				output = append(output, n)
				continue
			}
		}
		inferNamedLocation(&n, row, candidateID, region)
		n.Content["unresolved_fields"] = unresolved
		n.State, n.Issue = "suggested", "engineering_extracted"
		if len(unresolved) > 0 {
			n.State, n.Issue = "needs_input", "unmapped_fields"
		}
		output = append(output, n)
	}
	return output
}

func hasSourceEndpoint(attrs, semantic map[string]any) bool {
	for _, side := range []string{"endpoint_a", "endpoint_b"} {
		if sourceValuePresent(textField(attrs, side)) || sourceValuePresent(textField(attrs, side+"_device")) || sourceValuePresent(textField(attrs, side+"_port")) {
			return true
		}
		for _, field := range []string{"device_reference", "asset_number", "serial_number", "guid", "label"} {
			if sourceValuePresent(textField(semantic, side+"."+field)) {
				return true
			}
		}
	}
	return false
}

func referenceConnectionUsage(value string) bool {
	switch engineeringName(value) {
	case "spare", "spare cable", "alternative only", "reference only", "备线", "备用线", "仅供参考", "备选方案":
		return true
	}
	return false
}

func sourceContextCandidate(row ingestion.Row, id uuid.UUID, caption string) normalized {
	n := normalize(row, id, nil, "")
	n.Content["entity_type"] = "engineering_evidence"
	attrs := n.Content["attributes"].(map[string]any)
	attrs["source_context"] = true
	attrs["source_note"] = caption
	n.State, n.Issue = "needs_input", "SOURCE_CONTEXT_REFERENCE"
	return n
}

// A restored row can reuse an existing typed interpretation of its original
// parsed cells. Rows without one remain visible as source context for remapping.
func (s *Service) restoreSourceRow(ctx context.Context, tx pgx.Tx, v *reviewCandidate) (bool, error) {
	var parsedChunk uuid.UUID
	var key, hash string
	var plan skill.EngineeringPlan
	err := tx.QueryRow(ctx, `SELECT parsed.chunk_id,a.object_key,a.sha256,coalesce(sec.metadata->'engineering_plan','{}')
 FROM kickoff.chunk_run c JOIN kickoff.section sec USING(section_id)
 JOIN kickoff.chunk_run parsed ON parsed.chunk_id=CASE
 WHEN c.stage='commit' AND c.normalization_revision LIKE 'commit:%' THEN split_part(c.normalization_revision,':',2)::uuid ELSE c.chunk_id END
 JOIN kickoff.parsed_artifact a ON a.chunk_id=parsed.chunk_id WHERE c.chunk_id=$1`, v.ChunkID).Scan(&parsedChunk, &key, &hash, &plan)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rows, err := s.engineeringRows(ctx, key, hash)
	if err != nil {
		return false, err
	}
	for _, row := range rows {
		if uuid.NewSHA1(parsedChunk, []byte(strconv.Itoa(row.Number))) != v.ID {
			continue
		}
		groups := map[string]string{}
		rowPlan, _, _ := sourceRowPlan(row, plan, groups)
		var recovered []normalized
		for _, candidate := range extractEngineeringRegions(row, v.ID, rowPlan, groups) {
			if attrs, _ := candidate.Content["attributes"].(map[string]any); attrs["source_context"] != true {
				recovered = append(recovered, candidate)
			}
		}
		if len(recovered) != 1 {
			return false, nil
		}
		n := recovered[0]
		n.Content["candidate_id"] = v.ID
		evidence := make([]map[string]any, 0, len(n.Evidence))
		for _, ev := range n.Evidence {
			evidence = append(evidence, map[string]any{"evidence_id": ev.ID, "locator": ev.Locator, "raw_value": ev.Raw, "normalized_value": ev.Normalized})
		}
		if _, err = tx.Exec(ctx, `INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalized_value,normalization_rule_revision)
 SELECT evidence_id,$1,$2,locator,raw_value,normalized_value,$4 FROM jsonb_to_recordset($3::jsonb) x(evidence_id uuid,locator jsonb,raw_value jsonb,normalized_value jsonb)
 ON CONFLICT(evidence_id) DO NOTHING`, v.ImportID, v.SourceID, marsh(evidence), skill.Version); err != nil {
			return false, err
		}
		if err = json.Unmarshal(marsh(n.Content), &v.Content); err != nil {
			return false, err
		}
		v.State, v.Issue = n.State, n.Issue
		return true, nil
	}
	return false, nil
}

func (s *Service) applyEngineeringPlans(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	generation, revision, err := s.engineeringRevision(ctx, id)
	if err != nil {
		return err
	}
	var chunk, section, source uuid.UUID
	var key, hash, planHash string
	var plan skill.EngineeringPlan
	var groups map[string]string
	var layoutRanges []string
	var mapped bool
	err = s.IAM.Pool.QueryRow(ctx, `SELECT cr.chunk_id,cr.section_id,cr.source_document_id,a.object_key,a.sha256,CASE WHEN understood.subject_id IS NULL THEN '{}'::jsonb ELSE COALESCE(sec.metadata->'engineering_plan','{}') END,COALESCE(sec.metadata->'engineering_groups','{}'),COALESCE(md5((sec.metadata->'engineering_plan')::text),''),COALESCE((sec.metadata->>'mapping_applied')::boolean,false),
 COALESCE(sec.metadata->'engineering_layout_ranges',
  (SELECT jsonb_agg(DISTINCT span ORDER BY span) FROM jsonb_each(sec.metadata->'engineering_structure') idx
   CROSS JOIN LATERAL jsonb_array_elements(idx.value#>'{bounds,layout_ranges}') span),
  '[]'::jsonb)
 FROM kickoff.chunk_run cr JOIN kickoff.parsed_artifact a USING(chunk_id) JOIN kickoff.section sec USING(section_id)
 LEFT JOIN kickoff.engineering_checkpoint understood ON understood.import_id=cr.import_id AND understood.subject_id=sec.section_id AND understood.step='understand' AND understood.state IN ('succeeded','partial') AND understood.normalization_generation=$2 AND understood.skill_version=$4
 WHERE cr.import_id=$1 AND cr.normalization_revision=$3 AND NOT EXISTS(SELECT 1 FROM kickoff.engineering_checkpoint done WHERE done.import_id=$1 AND done.normalization_generation=$2 AND done.skill_version=$4 AND done.step='extract' AND done.subject_id=cr.chunk_id AND done.result->>'plan_hash'=COALESCE(md5((sec.metadata->'engineering_plan')::text),''))
 ORDER BY cr.source_document_id,sec.name,cr.row_start LIMIT 1`, id, generation, revision, skill.Version).Scan(&chunk, &section, &source, &key, &hash, &plan, &groups, &planHash, &mapped, &layoutRanges)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	rows, err := s.engineeringRows(ctx, key, hash)
	if err != nil {
		return err
	}
	candidates := []map[string]any{}
	evidence := []map[string]any{}
	supersededIDs := []uuid.UUID{}
	if groups == nil {
		groups = map[string]string{}
	}
	coveredRows, uncoveredCells, contextRows := 0, 0, 0
	grids := sourceLayoutGrids(layoutRanges)
	for _, row := range rows {
		rowPlan, caption, reference := plan, "", false
		if !mapped {
			rowPlan, caption, reference = sourceRowPlan(row, plan, groups)
			if !reference {
				rowPlan = appendLayoutRegions(rowPlan, row, grids)
			}
		}
		covered, missing := engineeringRowCoverage(row, rowPlan)
		if reference {
			covered, missing = true, 0
			contextRows++
		}
		if covered {
			coveredRows++
		}
		uncoveredCells += missing
		candidate := uuid.NewSHA1(chunk, []byte(fmt.Sprint(row.Number)))
		results := extractSourceRow(row, candidate, rowPlan, groups, caption, reference, mapped)
		if len(results) == 0 {
			// An interpreted range is not proof that every meaningful source row
			// was handled. Keep the original candidate available for inspection.
			continue
		}
		usesOriginal := false
		for _, n := range results {
			if n.Content["candidate_id"] == candidate {
				usesOriginal = true
			}
			candidates = append(candidates, map[string]any{"candidate_id": n.Content["candidate_id"], "content": n.Content, "review_state": n.State, "issue_type": n.Issue})
			for _, ev := range n.Evidence {
				evidence = append(evidence, map[string]any{"evidence_id": ev.ID, "locator": ev.Locator, "raw_value": ev.Raw, "normalized_value": ev.Normalized})
			}
		}
		// Only a derived region may cover this row. Retire its original placeholder.
		if !usesOriginal {
			supersededIDs = append(supersededIDs, candidate)
		}
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO kickoff.evidence(evidence_id,import_id,source_document_id,locator,raw_value,normalized_value,normalization_rule_revision)
 SELECT evidence_id,$1,$2,locator,raw_value,normalized_value,$4 FROM jsonb_to_recordset($3::jsonb) AS x(evidence_id uuid,locator jsonb,raw_value jsonb,normalized_value jsonb) ON CONFLICT(evidence_id) DO NOTHING`, id, source, marsh(evidence), skill.Version)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO kickoff.candidate(candidate_id,import_id,source_document_id,chunk_id,content,review_state,issue_type)
 SELECT candidate_id,$1,$2,$3,content,review_state,issue_type FROM jsonb_to_recordset($4::jsonb) AS x(candidate_id uuid,content jsonb,review_state text,issue_type text)
 ON CONFLICT(candidate_id) DO UPDATE SET chunk_id=EXCLUDED.chunk_id,content=EXCLUDED.content,review_state=EXCLUDED.review_state,issue_type=EXCLUDED.issue_type,revision=kickoff.candidate.revision+1
 WHERE kickoff.candidate.committed_at IS NULL AND kickoff.candidate.decision_id IS NULL`, id, source, chunk, marsh(candidates))
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE kickoff.candidate SET review_state='superseded',issue_type='source_context',revision=revision+1 WHERE candidate_id=ANY($1) AND committed_at IS NULL AND decision_id IS NULL`, supersededIDs); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE kickoff.section SET metadata=metadata||jsonb_build_object(
 'engineering_groups',$2::jsonb,'engineering_layout_ranges',COALESCE(NULLIF($3::jsonb,'null'::jsonb),'[]'::jsonb))
 WHERE section_id=$1`, section, marsh(groups), marsh(layoutRanges)); err != nil {
		return err
	}
	if err = engineeringCheckpoint(ctx, tx, j, id, generation, "extract", chunk, "succeeded", map[string]any{"plan_hash": planHash, "candidates": len(candidates), "context_rows": contextRows, "source_rows": len(rows), "covered_rows": coveredRows, "uncovered_rows": len(rows) - coveredRows, "uncovered_cells": uncoveredCells, "uncovered_action": "original_candidates_and_evidence_retained"}); err != nil {
		return err
	}
	// A resumed region can add owners or endpoints. Rebuild only the shared
	// index derived from the old extraction, preserving successful role groups.
	if _, err = tx.Exec(ctx, `DELETE FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3
 AND step IN ('workbook_evidence','source_connection_index','graph','summary')`, id, generation, skill.Version); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE kickoff.import_job SET resolved_generation=-1,active_stage='normalizing' WHERE import_id=$1`, id); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return jobs.ErrYield
}

func engineeringRowCoverage(row ingestion.Row, plan skill.EngineeringPlan) (bool, int) {
	columns := map[int]bool{}
	active := false
	for _, region := range plan.Regions {
		if row.Number < region.Start || row.Number > region.End {
			continue
		}
		active = true
		for _, binding := range region.Bindings {
			columns[binding.Column] = true
		}
		for _, col := range region.Groups {
			columns[col] = true
		}
	}
	missing := 0
	for i, cell := range row.Cells {
		if sourceCellValue(cell) != "" && !columns[i+1] {
			missing++
		}
	}
	return active, missing
}
