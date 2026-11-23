package kickoff

import "strings"

type workbookRackAliases struct {
	primary, alternate workbookDatum
	fixedLabel         string
	scope              [3]string
	conflict           bool
}

func workbookRackAliasKey(label string) string {
	return strings.TrimSuffix(engineeringName(label), "-")
}

func workbookRackNameProof(r workbookRecord, name string) map[string]any {
	var source map[string]any
	for _, f := range r.fields {
		switch f["field_path"] {
		case "rack_name", "engineering.location.rack":
			if f["resolution_rule_ref"] == "human-review-v1" {
				return nil
			}
			if textField(f, "normalized_value") == name && f["source_kind"] == "project_file" {
				source = f
			}
		}
	}
	return source
}

func (b *workbookSources) collectRackAliases(r workbookRecord) {
	name := textField(r.attrs, "rack_name")
	key := workbookRackAliasKey(name)
	if !sourceValuePresent(key) {
		return
	}
	group := b.rackAliases[key]
	if group == nil {
		group = &workbookRackAliases{}
		b.rackAliases[key] = group
	}
	for i, path := range [...]string{"location.site", "location.cage", "location.room_code"} {
		if v := engineeringName(r.value(path)); sourceValuePresent(v) {
			group.conflict = group.conflict || group.scope[i] != "" && group.scope[i] != v
			group.scope[i] = v
		}
	}
	// 保留已有装配引用的柜名，别名只补充同柜的其他来源记录。
	if r.attrs["source_nvl72_member"] == true || textField(r.attrs, "asset_type") == "rack_scale_system" {
		group.conflict = group.conflict || group.fixedLabel != "" && group.fixedLabel != name
		group.fixedLabel = name
	}
	if idField(r.attrs, "rack_id") != nil {
		group.conflict = true
	}
	proof := workbookRackNameProof(r, name)
	if proof == nil {
		return
	}
	choose := func(dst *workbookDatum, label string, evidence map[string]any) {
		if !strings.HasSuffix(label, "-") && (dst.value == "" || label < dst.value) {
			*dst = workbookDatum{label, evidence}
		}
	}
	choose(&group.primary, name, proof)
	for _, f := range r.fields {
		path := textField(f, "field_path")
		other := textField(f, "normalized_value")
		if (path != "engineering.location.rack" && !strings.HasPrefix(path, "engineering.location.rack.column_")) ||
			f["source_kind"] != "project_file" || f["resolution_rule_ref"] == "kickoff.workbook-evidence-v1" ||
			!sourceValuePresent(other) || other == name {
			continue
		}
		// 只有同一原表记录的两个柜号能互证时才建立别名。
		if workbookRackAliasKey(other) != key {
			group.conflict = true
			continue
		}
		choose(&group.alternate, other, f)
		choose(&group.alternate, name, proof)
	}
}

func (b *workbookSources) mergeRackAlias(r workbookRecord, patch *workbookPatch) {
	name := textField(r.attrs, "rack_name")
	group := b.rackAliases[workbookRackAliasKey(name)]
	if group == nil || group.conflict || group.alternate.value == "" || workbookRackNameProof(r, name) == nil {
		return
	}
	target := group.alternate
	if group.primary.value != "" {
		target = group.primary
	}
	if group.fixedLabel != "" {
		target.value = group.fixedLabel
	}
	if name == target.value {
		return
	}
	patch.Attrs["rack_name"] = target.value
	patch.Engineering["location.rack"] = target.value
	patch.link("rack_name", target.value, target)
	patch.link("engineering.location.rack", target.value, target)
}
