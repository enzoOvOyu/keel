package kickoff

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	c "keel/services/api/internal/kickoffclient"
)

// 别名字典只识别明确字段，不通过名称推断实际硬件、身份或连接事实。
var aliases = map[string]string{
	"endpoint_a_device": "endpoint_a_device", "endpoint_a_port": "endpoint_a_port", "endpoint_b_device": "endpoint_b_device", "endpoint_b_port": "endpoint_b_port",
	"relationship_action": "relationship_action", "关系操作": "relationship_action",
	"port_name": "port_name", "port_kind": "port_kind", "supported_speed_bps": "supported_speed_bps", "interface_kind": "interface_kind", "network_purpose": "network_purpose",
	"name": "display_name", "device_name": "display_name", "display_name": "display_name", "设备名称": "display_name", "设备名": "display_name", "hostname": "display_name",
	"asset_type": "asset_type", "设备类型": "asset_type", "类型": "asset_type",
	"model": "model_name", "型号": "model_name", "model_name": "model_name", "manufacturer": "manufacturer", "厂商": "manufacturer",
	"sn": "serial_number", "serial_number": "serial_number", "序列号": "serial_number", "asset_id": "asset_id",
	"rack_id": "rack_id", "mounting_face": "mounting_face", "安装面": "mounting_face",
	"rack": "rack_name", "机柜": "rack_name", "rack_name": "rack_name", "u_start": "u_start", "起始u位": "u_start", "u_height": "u_height", "高度u": "u_height",
	"interface": "interface_name", "接口": "interface_name", "interface_name": "interface_name", "mac": "mac", "ip": "address", "ip地址": "address", "address": "address", "cidr": "cidr", "network": "network_name",
	"endpoint_a": "endpoint_a", "endpoint_b": "endpoint_b", "a端": "endpoint_a", "b端": "endpoint_b", "cable_type": "cable_type", "length_mm": "length_mm",
	"component_type": "component_type", "parent_asset_id": "parent_asset_id", "slot": "slot_name", "slot_name": "slot_name",
	"os": "os_family", "os_family": "os_family", "image_digest": "image_digest", "firmware": "firmware_version",
	"power_w": "power_w", "feed": "power_feed", "power_feed": "power_feed",
}

func allowedField(s string) bool {
	for _, v := range aliases {
		if v == s {
			return true
		}
	}
	return false
}

type evidenceValue struct {
	ID         uuid.UUID
	Locator    map[string]any
	Raw        any
	Normalized any
}
type normalized struct {
	Content              map[string]any
	Evidence             []evidenceValue
	Issue, State, Intent string
	Headers              []map[string]any
}

func normalize(row ingestion.Row, candidate uuid.UUID, mappings []c.KickoffMappingField, intent string) normalized {
	out := normalized{Content: map[string]any{}, State: "suggested", Issue: "normalized", Intent: intent, Headers: []map[string]any{}}
	attrs := map[string]any{}
	evidence := []map[string]any{}
	unresolved := []string{}
	warnings := []string{}
	ids := []map[string]any{}
	for i, cell := range row.Cells {
		source := fmt.Sprintf("column_%d", i+1)
		if i < len(row.Headers) {
			source = row.Headers[i]
		}
		target := aliases[strings.ToLower(strings.TrimSpace(source))]
		normalizer := "trim"
		switch target {
		case "u_start", "u_height":
			normalizer = "decimal"
		case "length_mm", "power_w":
			normalizer = "decimal"
		}
		var selected *c.KickoffMappingField
		for j := range mappings {
			if mappings[j].SourceColumn == source {
				selected = &mappings[j]
				target = selected.TargetFieldPath
				normalizer = string(selected.Normalizer)
			}
		}
		cell = mergedSourceCell(cell, target)
		out.Headers = append(out.Headers, map[string]any{"source_column": source, "target_field_path": target, "sample": cell.Raw})
		if sourceBindingValue(cell, target) == "" {
			if cell.Formula != "" && target != "" && target != "_ignore" && sourceCellValue(cell) == "" {
				unresolved = append(unresolved, source)
				warnings = append(warnings, "FORMULA_RESULT_REQUIRED")
			}
			continue
		}
		if target == "_ignore" {
			continue
		}
		if target == "" {
			unresolved = append(unresolved, source)
			continue
		}
		var value any = cell.Raw
		if normalizer != "identity" {
			value = strings.TrimSpace(cell.Raw)
		}
		if normalizer == "integer" || normalizer == "decimal" || normalizer == "unit" {
			n, e := strconv.ParseFloat(strings.TrimSpace(cell.Raw), 64)
			if e != nil || math.IsInf(n, 0) || math.IsNaN(n) {
				unresolved = append(unresolved, source)
				continue
			}
			if normalizer == "integer" && n != float64(int64(n)) {
				unresolved = append(unresolved, source)
				continue
			}
			if normalizer == "unit" {
				if selected == nil || selected.SourceUnit == nil || selected.TargetUnit == nil {
					unresolved = append(unresolved, source)
					continue
				}
				factor, ok := unitFactor(*selected.SourceUnit, *selected.TargetUnit)
				if !ok {
					unresolved = append(unresolved, source)
					continue
				}
				n *= factor
			}
			value = n
		}
		if normalizer == "enum" {
			if selected.EnumMap == nil {
				unresolved = append(unresolved, source)
				continue
			}
			v, ok := (*selected.EnumMap)[strings.TrimSpace(cell.Raw)]
			if !ok {
				unresolved = append(unresolved, source)
				continue
			}
			value = v
		}
		if cell.Formula != "" {
			if cell.FormulaResult != nil && cell.FormulaResult.Status == "local_exact_lookup" {
				warnings = append(warnings, "FORMULA_LOCAL_EXACT_LOOKUP")
			} else if cell.FormulaResult != nil {
				warnings = append(warnings, "FORMULA_LOCAL_REFERENCE")
			} else {
				warnings = append(warnings, "FORMULA_CACHED_VALUE")
			}
		}
		if cell.Hidden {
			warnings = append(warnings, "HIDDEN_SOURCE_CELL")
		}
		if target == "asset_type" {
			switch fmt.Sprint(value) {
			case "服务器":
				value = "server"
			case "交换机":
				value = "switch"
			case "机柜":
				value = "rack"
			}
		}
		if _, exists := attrs[target]; exists {
			warnings = append(warnings, "DUPLICATE_TARGET_FIELD")
			unresolved = append(unresolved, source)
			continue
		}
		if target == "supported_speed_bps" {
			var speeds []int
			if json.Unmarshal([]byte(fmt.Sprint(value)), &speeds) != nil {
				unresolved = append(unresolved, target)
			} else {
				value = speeds
			}
		}
		attrs[target] = value
		eid := uuid.NewSHA1(candidate, []byte(source+fmt.Sprint(i)))
		raw := originalCellEvidence(cell)
		out.Evidence = append(out.Evidence, evidenceValue{eid, cell.Locator, raw, value})
		evidence = append(evidence, map[string]any{"field_path": target, "source_kind": "project_file", "project_evidence_ref": eid, "knowledge_evidence_ref": nil, "resolved_locator": cell.Locator, "raw_value": raw, "normalized_value": value, "resolution_rule_ref": "kickoff-normalize-v1"})
	}
	// 未识别字段同样保存证据，避免人工映射前丢失原始数据。
	for i, cell := range row.Cells {
		source := fmt.Sprintf("column_%d", i+1)
		if i < len(row.Headers) {
			source = row.Headers[i]
		}
		eid := uuid.NewSHA1(candidate, []byte("raw:"+source+fmt.Sprint(i)))
		raw := originalCellEvidence(cell)
		out.Evidence = append(out.Evidence, evidenceValue{eid, cell.Locator, raw, nil})
		evidence = append(evidence, map[string]any{"field_path": "source." + source, "source_kind": "project_file", "project_evidence_ref": eid, "knowledge_evidence_ref": nil, "resolved_locator": cell.Locator, "raw_value": raw, "normalized_value": nil, "resolution_rule_ref": "kickoff-normalize-v1"})
	}
	// Paired columns are composed only when both values exist; identity resolution
	// still uses the project-scoped CMDB resolver, never name-derived hardware facts.
	for _, side := range []string{"a", "b"} {
		endpoint := "endpoint_" + side
		device, dok := attrs[endpoint+"_device"].(string)
		port, pok := attrs[endpoint+"_port"].(string)
		if dok || pok {
			if !dok || !pok || device == "" || port == "" {
				unresolved = append(unresolved, endpoint)
				continue
			}
			if existing, ok := attrs[endpoint]; ok && existing != device+"/"+port {
				unresolved = append(unresolved, endpoint)
				continue
			}
			attrs[endpoint] = device + "/" + port
			for _, ev := range append([]map[string]any(nil), evidence...) {
				if ev["field_path"] == endpoint+"_device" || ev["field_path"] == endpoint+"_port" {
					derived := map[string]any{}
					for k, v := range ev {
						derived[k] = v
					}
					derived["field_path"] = endpoint
					derived["normalized_value"] = attrs[endpoint]
					derived["resolution_rule_ref"] = "paired-endpoint-v1"
					evidence = append(evidence, derived)
				}
			}
		}
	}
	if out.Intent == "" {
		switch {
		case attrs["interface_name"] != nil && attrs["interface_kind"] != nil && attrs["network_purpose"] != nil && attrs["display_name"] != nil:
			out.Intent = "hardware_inventory"
		case attrs["address"] != nil || attrs["cidr"] != nil:
			out.Intent = "ip_plan"
		case attrs["endpoint_a"] != nil || attrs["endpoint_b"] != nil:
			out.Intent = "physical_connectivity"
		case attrs["u_start"] != nil:
			out.Intent = "rack_placement"
		case attrs["port_name"] != nil || attrs["interface_name"] != nil:
			out.Intent = "hardware_inventory"
		case attrs["component_type"] != nil:
			out.Intent = "hardware_inventory"
		case attrs["os_family"] != nil || attrs["image_digest"] != nil:
			out.Intent = "provisioning_target"
		case attrs["power_w"] != nil || attrs["power_feed"] != nil:
			out.Intent = "power_plan"
		case attrs["display_name"] != nil || attrs["serial_number"] != nil:
			out.Intent = "asset_inventory"
		}
	}
	if sn, ok := attrs["serial_number"]; ok {
		ids = append(ids, map[string]any{"identifier_type": "serial_number", "value": fmt.Sprint(sn)})
	}
	kind := map[string]string{"asset_inventory": "device", "rack_placement": "rack_placement", "physical_connectivity": "physical_connection", "ip_plan": "ip_assignment", "hardware_inventory": "component", "provisioning_target": "provisioning_target", "power_plan": "power_connection"}[out.Intent]
	if out.Intent == "hardware_inventory" {
		if attrs["interface_name"] != nil {
			kind = "interface"
		} else if attrs["port_name"] != nil {
			kind = "port"
		}
	}
	if kind == "" {
		kind = "unresolved"
		unresolved = append(unresolved, "document_intent")
	}
	if len(unresolved) > 0 {
		out.State = "needs_input"
		out.Issue = "unmapped_fields"
	}
	if len(warnings) > 0 {
		out.State = "needs_input"
		out.Issue = "source_review"
	}
	if !meaningfulSourceRow(row) {
		kind, out.State, out.Issue = "engineering_evidence", "needs_input", "SOURCE_CONTEXT_REFERENCE"
		attrs["source_context"] = true
		attrs["engineering"] = map[string]any{"source.record_kind": "non_engineering_source"}
		unresolved = []string{}
	}
	out.Content = map[string]any{"candidate_id": candidate, "entity_type": kind, "attributes": attrs, "identity_candidates": ids, "relationships": []any{}, "field_evidence": evidence, "knowledge_evidence_refs": []any{}, "unresolved_fields": unresolved, "warnings": warnings}
	return out
}

func originalCellEvidence(cell ingestion.Cell) any {
	if cell.Formula == "" {
		return cell.Raw
	}
	if result := cell.FormulaResult; result != nil {
		return map[string]any{"formula": cell.Formula, "cached_value": result.Cached,
			"resolved_value": result.Resolved, "formula_status": result.Status, "referenced_cells": result.References}
	}
	return map[string]any{"cached_value": cell.Raw, "formula": cell.Formula}
}
func unitFactor(from, to string) (float64, bool) {
	if from == to {
		return 1, true
	}
	factors := map[string]float64{"cm:mm": 10, "m:mm": 1000, "kW:W": 1000, "Gbps:bps": 1e9, "Mbps:bps": 1e6, "GiB:bytes": 1073741824, "GB:bytes": 1e9}
	v, ok := factors[from+":"+to]
	return v, ok
}
