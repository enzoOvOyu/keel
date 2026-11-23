package kickoff

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/ports"
	"keel/services/api/internal/kickoff/skill"
)

type workbookDatum struct {
	value    string
	evidence map[string]any
}

type workbookEvidence map[string]workbookDatum

func (index workbookEvidence) add(key, value string, evidence map[string]any) {
	if key == "" || value == "" || evidence == nil {
		return
	}
	if prior, exists := index[key]; exists {
		if prior.value != value {
			index[key] = workbookDatum{} // An ambiguous value stays unresolved.
		}
		return
	}
	index[key] = workbookDatum{value, evidence}
}

type workbookRecord struct {
	id, document uuid.UUID
	kind         string
	attrs        map[string]any
	data         map[string]any
	fields       []map[string]any
}

func (r workbookRecord) evidence(path string) map[string]any {
	for _, field := range r.fields {
		if field["field_path"] == "engineering."+path {
			return field
		}
	}
	return nil
}

func (r workbookRecord) value(path string) string {
	switch v := r.data[path].(type) {
	case string:
		return strings.TrimSpace(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return ""
	}
}

type workbookSources struct {
	identities                                                                                        sourceDeviceIndex
	lengths, heights, rackScales, position, positionStart, positionSpan, power, grids, equipmentPower workbookEvidence
	devicesAtSlot                                                                                     workbookEvidence
	namedDevices, devicesByNumber, unnamedAtSlot                                                      workbookEvidence
	metres                                                                                            workbookDatum
	scaleConflict                                                                                     bool
	rackScopes                                                                                        map[string]string
	ambiguousRacks                                                                                    map[string]bool
	rackAliases                                                                                       map[string]*workbookRackAliases
}

func newWorkbookSources() *workbookSources {
	return &workbookSources{
		identities: sourceDeviceIndex{},
		lengths:    workbookEvidence{}, heights: workbookEvidence{}, rackScales: workbookEvidence{}, position: workbookEvidence{},
		positionStart: workbookEvidence{}, positionSpan: workbookEvidence{}, power: workbookEvidence{}, grids: workbookEvidence{}, equipmentPower: workbookEvidence{},
		devicesAtSlot: workbookEvidence{},
		namedDevices:  workbookEvidence{}, devicesByNumber: workbookEvidence{}, unnamedAtSlot: workbookEvidence{},
		rackScopes: map[string]string{}, ambiguousRacks: map[string]bool{},
		rackAliases: map[string]*workbookRackAliases{},
	}
}

func workbookDeviceSlot(rack, unit string) string {
	rack = engineeringName(rack)
	match := rackPosition.FindStringSubmatch(unit)
	if len(match) == 0 {
		return ""
	}
	u, ok := workbookNumber(match[1])
	if rack == "" || !ok || !(u > 0) {
		return ""
	}
	return rack + "|" + strconv.FormatFloat(u, 'f', -1, 64)
}

func workbookNumber(raw string) (float64, bool) {
	value, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(raw), ",", ""), 64)
	return value, err == nil
}

func cableSpecKey(model, length string) string {
	n, ok := workbookNumber(length)
	if !ok || n <= 0 || strings.TrimSpace(model) == "" {
		return ""
	}
	return engineeringName(model) + "|" + strconv.FormatFloat(n, 'f', -1, 64)
}

func workbookRackKey(raw string) string {
	v := engineeringName(raw)
	at := strings.IndexFunc(v, unicode.IsDigit)
	if at < 1 {
		return v
	}
	n, err := strconv.ParseUint(strings.TrimRight(v[at:], " -"), 10, 32)
	if err != nil {
		return v
	}
	return strings.TrimRight(v[:at], " -") + "|" + strconv.FormatUint(n, 10)
}

func diagramLabel(raw string) string {
	label := engineeringName(raw)
	if details := strings.Index(label, " ("); details >= 0 && strings.HasSuffix(label, ")") {
		label = label[:details]
	}
	return strings.Join(strings.FieldsFunc(label, func(r rune) bool {
		return r == '-' || r == '_' || unicode.IsSpace(r)
	}), "-")
}

func (b *workbookSources) collect(r workbookRecord) {
	kind := r.value("source.record_kind")
	switch kind {
	case "cable_plan", "material_bill", "cable_workload":
		units, _ := r.attrs["engineering_units"].(map[string]any)
		if units["material.length"] == "m" {
			key := cableSpecKey(r.value("material.model"), r.value("material.length"))
			b.lengths.add(key, "m", r.evidence("material.length"))
		}
	case "equipment_dimensions":
		b.heights.add(engineeringName(r.value("device.model")), r.value("location.u_height"), r.evidence("location.u_height"))
	case "equipment_power":
		b.equipmentPower.add(engineeringName(r.value("device.model")), r.value("power.planned_unit_load"), r.evidence("power.planned_unit_load"))
	case "rack_planning_scale":
		b.rackScales.add(workbookRackKey(r.value("location.rack")), r.value("location.planned_rack_height_u"), r.evidence("location.planned_rack_height_u"))
	case "rack_elevation":
		rack := workbookRackKey(r.value("location.rack"))
		label := diagramLabel(r.value("location.layout_device_label"))
		if rack != "" && label != "" {
			key := rack + "|" + label
			b.position.add(key, r.value("location.layout_u_anchor"), r.evidence("location.layout_u_anchor"))
			b.positionStart.add(key, r.value("location.layout_u_min"), r.evidence("location.layout_u_min"))
			b.positionSpan.add(key, r.value("location.layout_u_span"), r.evidence("location.layout_u_span"))
		}
	case "rack_power":
		if key := workbookRackKey(r.value("location.rack")); key != "" {
			for _, path := range []string{"power.planned_load", "power.capacity", "power.headroom", "power.cooling_class"} {
				b.power.add(key+"|"+path, r.value(path), r.evidence(path))
			}
		}
	case "rack_grid":
		if key := workbookRackKey(r.value("location.rack")); key != "" {
			for _, path := range []string{"location.grid_row", "location.grid_column", "location.zone"} {
				b.grids.add(key+"|"+path, r.value(path), r.evidence(path))
			}
		}
	case "grid_parameter":
		if label := engineeringName(r.value("layout.parameter")); label == "每格米数" || label == "metres per cell" || label == "meters per cell" {
			v := r.value("layout.value")
			if b.metres.value != "" && b.metres.value != v {
				b.scaleConflict = true
			}
			b.metres = workbookDatum{v, r.evidence("layout.value")}
		}
	}
	if r.kind == "device" {
		slot := workbookDeviceSlot(r.value("location.rack"), r.value("location.u_start"))
		identity := workbookDeviceIdentity(r)
		name, nameEvidence := identity.name, identity.proof.evidence
		for _, kind := range sourceIdentityKinds {
			path := "device." + kind.device
			identified := identity
			if identified.proof.evidence == nil {
				identified.proof.evidence = r.evidence(path)
			}
			b.identities.add(kind.device, r.value(path), identified)
		}
		b.devicesAtSlot.add(slot, name, nameEvidence)
		b.namedDevices.add(engineeringName(name), name, nameEvidence)
		for _, label := range append([]string{name, r.value("device.source_number")}, identity.aliases...) {
			if label != "" {
				b.identities.add("name", engineeringName(label), identity)
				b.identities.add("scoped_name", sourceScopedName(label, identity.placement), identity)
			}
		}
		b.devicesByNumber.add(engineeringName(r.value("device.source_number")), name, nameEvidence)
		if name == "" && slot != "" && (r.value("device.model") != "" ||
			sourceConnectionCategory(r.value("device.category")) != "" && r.evidence("device.category") != nil) {
			b.unnamedAtSlot.add(slot, r.id.String(), r.evidence("location.u_start"))
		}
		rack := workbookRackKey(textField(r.attrs, "rack_name"))
		site, cage := engineeringName(r.value("location.site")), engineeringName(r.value("location.cage"))
		if rack != "" && (site != "" || cage != "") {
			parent := site + "|" + cage
			if old := b.rackScopes[rack]; old != "" && old != parent {
				b.ambiguousRacks[rack] = true
			}
			b.rackScopes[rack] = parent
		}
	}
}

type workbookPatch struct {
	ID          uuid.UUID         `json:"id"`
	Attrs       map[string]any    `json:"attrs"`
	Engineering map[string]any    `json:"engineering"`
	Units       map[string]string `json:"units"`
	Evidence    []map[string]any  `json:"evidence"`
}

func (p *workbookPatch) link(field string, value any, source workbookDatum) {
	if source.evidence == nil {
		return
	}
	evidence := map[string]any{}
	for k, v := range source.evidence {
		evidence[k] = v
	}
	evidence["field_path"] = field
	evidence["normalized_value"] = value
	evidence["resolution_rule_ref"] = "kickoff.workbook-evidence-v1"
	p.Evidence = append(p.Evidence, evidence)
}

func (b *workbookSources) mergeDevicePosition(r workbookRecord, p *workbookPatch, rack string) {
	labels := []string{r.value("location.original_label"), textField(r.attrs, "display_name")}
	if r.attrs["u_start"] != nil {
		labels = append(labels, r.value("device.role"))
	}
	for _, label := range labels {
		key := rack + "|" + diagramLabel(label)
		anchor := b.position[key]
		if anchor.value == "" {
			continue
		}
		if r.value("location.layout_u_anchor") == "" {
			p.Engineering["location.layout_u_anchor"] = anchor.value
			p.link("engineering.location.layout_u_anchor", anchor.value, anchor)
		}
		bottom, span := b.positionStart[key], b.positionSpan[key]
		low, lowOK := workbookNumber(bottom.value)
		height, heightOK := workbookNumber(span.value)
		top, topOK := workbookNumber(anchor.value)
		if !lowOK || !heightOK || !topOK || low+height-1 != top {
			return
		}
		existingHeight := r.attrs["u_height"]
		if existingHeight == nil {
			existingHeight = p.Attrs["u_height"]
		}
		if existingHeight != nil && existingHeight != height {
			return
		}
		// 只有清单坐标等于立面顶部或底部时，才将它解释为已对账的落位。
		existingStart := r.attrs["u_start"]
		if existingStart != nil && existingStart != top && existingStart != low {
			return
		}
		if existingStart != low {
			p.Attrs["u_start"] = low
			p.Engineering["location.u_start"] = bottom.value
			p.link("u_start", low, bottom)
		}
		if existingHeight == nil {
			p.Attrs["u_height"] = height
			p.Engineering["location.u_height"] = span.value
			p.link("u_height", height, span)
		}
		return
	}
}

func (b *workbookSources) merge(r workbookRecord) (workbookPatch, bool) {
	p := workbookPatch{r.id, map[string]any{}, map[string]any{}, map[string]string{}, nil}
	if r.kind == "device" || r.kind == "rack_placement" {
		b.mergeRackAlias(r, &p)
	}
	if r.kind == "rack_placement" && textField(r.attrs, "display_name") == "" && r.evidence("device.serial_number") != nil {
		owner := b.identities[identityKey("serial_number", r.value("device.serial_number"))]
		if owner.name != "" {
			p.Attrs["display_name"] = owner.name
			p.link("display_name", owner.name, owner.proof)
		}
	}
	if r.kind == "physical_connection" {
		for _, side := range []string{"endpoint_a", "endpoint_b"} {
			port := textField(r.attrs, side+"_port")
			reference := r.value(side + ".device_reference")
			explicit := textField(r.attrs, side+"_device")
			owner, conflict := b.identities.owner(r, side)
			if owner.candidate == "" && !conflict && explicit != "" {
				owner, conflict = b.identities.namedOwner(r, side, explicit)
			}
			if conflict {
				p.Engineering[side+".identity_conflict"] = true
				continue
			}
			if owner.candidate != "" {
				path := side + ".device_candidate_id"
				p.Engineering[path] = owner.candidate
				p.link("engineering."+path, owner.candidate, owner.proof)
			}
			if port == "" || explicit != "" {
				continue
			}
			matched := owner.proof
			if owner.candidate == "" {
				if reference == "" {
					continue
				}
				match, conflict := b.identities.namedOwner(r, side, reference)
				number := b.devicesByNumber[engineeringName(reference)]
				if conflict || match.candidate != "" {
					if conflict {
						p.Engineering[side+".identity_conflict"] = true
						continue
					}
					matched = match.proof
					path := side + ".device_candidate_id"
					p.Engineering[path] = match.candidate
					p.link("engineering."+path, match.candidate, match.proof)
				} else {
					matched = number
				}
			}

			// A printed label can corroborate an existing inventory name, but
			// a concatenated cable label is never split into a guessed name.
			if owner.candidate == "" && matched.value == "" {
				for path, raw := range r.data {
					if path == side+".label" || strings.HasPrefix(path, side+".label.column_") {
						if label, ok := raw.(string); ok {
							candidate := b.namedDevices[engineeringName(label)]
							if matched.value != "" && candidate.value != "" && matched.value != candidate.value {
								matched = workbookDatum{}
								break
							}
							if candidate.value != "" {
								matched = candidate
							}
						}
					}
				}
			}
			rack := r.value(side + ".rack")
			if owner.candidate == "" && matched.value == "" && !b.ambiguousRacks[workbookRackKey(rack)] {
				slot := workbookDeviceSlot(rack, r.value(side+".u_start"))
				named, hasNamed := b.devicesAtSlot[slot]
				planned, hasPlanned := b.unnamedAtSlot[slot]
				switch {
				case hasNamed && !hasPlanned:
					matched = named
				case !hasNamed && planned.value != "":
					path := side + ".device_candidate_id"
					p.Engineering[path] = planned.value
					p.link("engineering."+path, planned.value, planned)
				}
			}
			if matched.value == "" {
				continue
			}
			if _, conflict := b.identities.namedOwner(r, side, matched.value); conflict && owner.candidate == "" {
				p.Engineering[side+".identity_conflict"] = true
				continue
			}
			p.Attrs[side+"_device"] = matched.value
			p.Attrs[side] = matched.value + "/" + port
			p.Engineering[side+".device"] = matched.value
			p.link(side+"_device", matched.value, matched)
			p.link(side, matched.value+"/"+port, matched)
		}
	}
	if r.kind == "physical_connection" && r.attrs["length_mm"] == nil {
		if m, ok := workbookNumber(r.value("cable.length")); ok && m > 0 {
			source := b.lengths[cableSpecKey(r.value("cable.model"), r.value("cable.length"))]
			if source.value == "m" {
				p.Attrs["length_mm"] = m * 1000
				p.Units["cable.length"] = "m"
				p.link("length_mm", m*1000, source)
			}
		}
	}
	if r.kind == "device" {
		key := engineeringName(textField(r.attrs, "model_name"))
		if height := b.heights[key]; r.attrs["u_height"] == nil && height.value != "" {
			if v, ok := workbookNumber(height.value); ok && v > 0 {
				p.Attrs["u_height"] = v
				p.link("u_height", v, height)
			}
		}
		group, _, _ := strings.Cut(key, "_")
		if power := b.equipmentPower[group]; power.value != "" && r.value("power.planned_unit_load") == "" {
			p.Engineering["power.planned_unit_load"] = power.value
			p.Units["power.planned_unit_load"] = "kW"
			p.link("engineering.power.planned_unit_load", power.value, power)
		}
		rack := workbookRackKey(textField(r.attrs, "rack_name"))
		if rack != "" && !b.ambiguousRacks[rack] {
			isRackScale := textField(r.attrs, "asset_type") == "rack_scale_system"
			if scale := b.rackScales[rack]; isRackScale && scale.value != "" && r.value("location.planned_rack_height_u") == "" {
				p.Engineering["location.planned_rack_height_u"] = scale.value
				p.Units["location.planned_rack_height_u"] = "U"
				p.link("engineering.location.planned_rack_height_u", scale.value, scale)
			}
			b.mergeDevicePosition(r, &p, rack)
			for _, index := range []workbookEvidence{b.power, b.grids} {
				for _, field := range []string{"power.planned_load", "power.capacity", "power.headroom", "power.cooling_class", "location.grid_row", "location.grid_column", "location.zone"} {
					if datum := index[rack+"|"+field]; datum.value != "" && r.value(field) == "" {
						path := field
						if strings.HasPrefix(path, "power.") {
							path = "location.rack_" + path
						}
						p.Engineering[path] = datum.value
						if isRackScale && (field == "power.planned_load" || field == "power.capacity" || field == "power.headroom") {
							p.Units[path] = "kW"
						}
						p.link("engineering."+path, datum.value, datum)
					}
				}
			}
			if len(p.Engineering) > 0 && !b.scaleConflict && b.metres.value != "" && b.grids[rack+"|location.grid_row"].value != "" {
				p.Engineering["location.grid_metres_per_cell"] = b.metres.value
				p.link("engineering.location.grid_metres_per_cell", b.metres.value, b.metres)
			}
		}
	}
	return p, len(p.Evidence) > 0
}

type workbookMaterialCatalog interface {
	ImportMaterialModels(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, []ports.ImportMaterialSpec) (map[ports.ImportMaterialSpec]uuid.UUID, error)
}

var workbookMaterialFields = []struct{ source, kind string }{
	{"cable.model", "cable"}, {"endpoint_a.module.model", "optic"}, {"endpoint_b.module.model", "optic"},
}

func workbookMaterials(r workbookRecord, p workbookPatch) map[string]ports.ImportMaterialSpec {
	if r.kind != "physical_connection" {
		return nil
	}
	fields := map[string]ports.ImportMaterialSpec{}
	length, _ := r.attrs["length_mm"].(float64)
	if length == 0 {
		length, _ = p.Attrs["length_mm"].(float64)
	}
	for _, lookup := range workbookMaterialFields {
		name := r.value(lookup.source)
		target := strings.TrimSuffix(lookup.source, ".model") + ".model_revision_id"
		if name == "" || r.value(target) != "" {
			continue
		}
		spec := ports.ImportMaterialSpec{Kind: lookup.kind, Model: engineeringName(name)}
		if lookup.kind == "cable" {
			spec.LengthMM = length
		}
		fields[target] = spec
	}
	return fields
}

// Join facts within each original document. The catalog and CMDB resolver run
// afterwards, so sourced fields remain authoritative over catalog defaults.
func (s *Service) mergeWorkbookEvidence(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	generation, _, err := s.engineeringRevision(ctx, id)
	if err != nil {
		return err
	}
	var done bool
	var actor uuid.UUID
	var deployment *uuid.UUID
	var profiles []string
	err = s.IAM.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='workbook_evidence' AND subject_id=$1 AND state='succeeded'),created_by,deployment_id,equipment_profiles FROM kickoff.import_job WHERE import_id=$1`, id, generation, skill.Version).Scan(&done, &actor, &deployment, &profiles)
	if err != nil || done {
		return err
	}
	if err = s.applySourceRackCategories(ctx, j, id); err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT candidate_id,source_document_id,content->>'entity_type',
 (content->'attributes')-'engineering'-'inference_proposals',content->'attributes'->'engineering',
 CASE content->>'entity_type'
 WHEN 'device' THEN (SELECT COALESCE(jsonb_agg(f),'[]'::jsonb) FROM jsonb_array_elements(content->'field_evidence') f
   WHERE f->>'field_path' IN ('engineering.device.name','engineering.location.u_start','engineering.device.customer_asset_id','engineering.device.serial_number','engineering.device.guid','rack_name','engineering.location.rack')
      OR starts_with(f->>'field_path','engineering.location.rack.column_'))
 WHEN 'rack_placement' THEN jsonb_path_query_array(content,'$.field_evidence[*] ? (@.field_path == "rack_name" || @.field_path == "engineering.location.rack" || @.field_path starts with "engineering.location.rack.column_")')
 WHEN 'physical_connection' THEN '[]'::jsonb
 ELSE content->'field_evidence' END
 FROM kickoff.candidate WHERE import_id=$1 AND review_state IN('suggested','needs_input') AND decision_id IS NULL
 AND content->>'entity_type' IN('device','rack_placement','physical_connection','engineering_evidence','material_summary') ORDER BY source_document_id,candidate_id`, id)
	if err != nil {
		return err
	}
	records := []workbookRecord{}
	sources := map[uuid.UUID]*workbookSources{}
	for rows.Next() {
		var r workbookRecord
		if err = rows.Scan(&r.id, &r.document, &r.kind, &r.attrs, &r.data, &r.fields); err != nil {
			rows.Close()
			return err
		}
		if sources[r.document] == nil {
			sources[r.document] = newWorkbookSources()
		}
		if r.kind != "rack_placement" {
			sources[r.document].collect(r)
		}
		if r.kind == "device" || r.kind == "rack_placement" {
			sources[r.document].collectRackAliases(r)
		}
		if r.kind == "device" || r.kind == "physical_connection" || r.kind == "rack_placement" {
			records = append(records, r)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	patches := make([]workbookPatch, 0, len(records))
	requests := map[ports.ImportMaterialSpec]struct{}{}
	for _, r := range records {
		patch, _ := sources[r.document].merge(r)
		if r.kind == "device" && len(profiles) > 0 {
			if profile := sourceGPUProfile(r.value("device.model")); profile != "" && !slices.Contains(profiles, profile) {
				patch.Engineering["device.profile_difference"] = map[string]any{"source_profile": profile, "selected_profiles": profiles}
			}
		}
		for _, spec := range workbookMaterials(r, patch) {
			requests[spec] = struct{}{}
		}
		patches = append(patches, patch)
	}
	models := map[ports.ImportMaterialSpec]uuid.UUID{}
	if catalogue, ok := s.CMDB.(workbookMaterialCatalog); ok && len(requests) > 0 {
		specs := make([]ports.ImportMaterialSpec, 0, len(requests))
		for spec := range requests {
			specs = append(specs, spec)
		}
		models, err = catalogue.ImportMaterialModels(ctx, iam.Principal{UserID: actor, TenantID: &j.TenantID, ProjectID: &j.ProjectID, DeploymentID: deployment}, j.ProjectID, deployment, specs)
		if err != nil {
			return err
		}
	}
	persisted := patches[:0]
	for i, r := range records {
		p := patches[i]
		for field, spec := range workbookMaterials(r, p) {
			if id := models[spec]; id != uuid.Nil {
				p.Engineering[field] = id.String()
			}
		}
		if len(p.Attrs)+len(p.Engineering) > 0 {
			if p.Evidence == nil {
				p.Evidence = []map[string]any{}
			}
			persisted = append(persisted, p)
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
	_, err = tx.Exec(ctx, `UPDATE kickoff.candidate c
 SET content=jsonb_set(jsonb_set(c.content,'{attributes}',
   (c.content->'attributes')||x.attrs||jsonb_build_object(
     'engineering',COALESCE(c.content#>'{attributes,engineering}','{}')||x.engineering,
     'engineering_units',COALESCE(c.content#>'{attributes,engineering_units}','{}')||x.units),true),
   '{field_evidence}',COALESCE(c.content->'field_evidence','[]')||x.evidence,true),revision=c.revision+1
 FROM jsonb_to_recordset($2::jsonb) x(id uuid,attrs jsonb,engineering jsonb,units jsonb,evidence jsonb)
 WHERE c.import_id=$1 AND c.candidate_id=x.id AND c.committed_at IS NULL AND c.decision_id IS NULL`, id, marsh(persisted))
	if err != nil {
		return err
	}
	if err = engineeringCheckpoint(ctx, tx, j, id, generation, "workbook_evidence", id, "succeeded", map[string]int{"enriched": len(persisted)}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
