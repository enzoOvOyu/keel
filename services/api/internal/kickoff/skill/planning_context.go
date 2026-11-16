package skill

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// The model selects architecture; it does not need every port instance, U interval,
// cable path or future placement. Full source snapshots stay pinned server-side.
func PlanningContext(input c.KickoffInteractiveInput, models map[string]any) map[string]any {
	summaries := map[string]any{}
	for id, raw := range models {
		m, ok := raw.(cm.CmdbModelRevision)
		if !ok {
			continue
		}
		ports := map[string]map[string]any{}
		if m.PortTemplates != nil {
			for _, p := range *m.PortTemplates {
				purpose := strings.SplitN(p.TemplatePath, "/", 2)[0]
				speeds := append([]int{}, p.SupportedSpeedBps...)
				sort.Ints(speeds)
				connector := ""
				if p.Connector != nil {
					connector = *p.Connector
				}
				modes, _ := json.Marshal(p.BreakoutModes)
				key := fmt.Sprintf("%s|%s|%s|%v|%s", purpose, p.PortKind, connector, speeds, modes)
				if ports[key] == nil {
					ports[key] = map[string]any{"purpose": purpose, "port_kind": p.PortKind, "connector": connector, "supported_speed_bps": speeds, "breakout_modes": p.BreakoutModes, "count": 0}
				}
				ports[key]["count"] = ports[key]["count"].(int) + 1
				if len(valuePlanningModes(p)) > 0 {
					paths, _ := ports[key]["template_paths"].([]string)
					ports[key]["template_paths"] = append(paths, p.TemplatePath)
				}
			}
		}
		label := ""
		if m.Specification.Extensions != nil {
			label, _ = (*m.Specification.Extensions)["manufacturer_part_number"].(string)
		}
		if label == "" && len(m.SourceEvidence) > 0 {
			label = strings.TrimSuffix(m.SourceEvidence[0].SourceTitle, " official exact reference facts")
		}

		category := ""
		if m.Specification.Infrastructure != nil {
			category = string(m.Specification.Infrastructure.Category)
		}
		summaries[id] = map[string]any{"model_revision_id": m.ModelRevisionId, "label": label, "category": category, "assembly_templates": m.AssemblyTemplates, "compute_platform": func() any {
			if m.Specification.Infrastructure != nil {
				return m.Specification.Infrastructure.ComputePlatform
			}
			return nil
		}(), "ports_by_capability": ports, "u_height": m.Specification.UHeight}
	}
	rooms := map[string]int{}
	for _, r := range input.Resources {
		site, room, row := "", "", ""
		if r.Site != nil {
			site = *r.Site
		}
		if r.Room != nil {
			room = *r.Room
		}
		if r.Row != nil {
			row = *r.Row
		}
		rooms[site+"/"+room+"/"+row]++
	}
	return map[string]any{"input": map[string]any{"display_name": input.DisplayName, "equipment_profiles": input.EquipmentProfiles, "device_groups": input.DeviceGroups, "network_technology": input.NetworkTechnology, "compute_pattern": input.ComputePattern, "cabling_method": input.CablingMethod, "include_oob": input.IncludeOob, "include_storage": input.IncludeStorage, "objectives": input.Objectives, "constraints": input.Constraints, "power_policy": input.Policy, "rack_count": len(input.Resources), "racks_by_room_row": rooms}, "matched_model_revisions": summaries}
}

func valuePlanningModes(p cm.CmdbPortTemplate) []cm.CmdbBreakoutMode {
	if p.BreakoutModes != nil {
		return *p.BreakoutModes
	}
	return nil
}
