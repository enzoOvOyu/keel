package skill

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// The model selects architecture; it does not need every port instance, U interval,
// cable path or future placement. Full source snapshots stay pinned server-side.
func PlanningContext(input c.KickoffInteractiveInput, models map[string]any, reviewed ...c.KickoffEffectiveComputeNetwork) map[string]any {
	referencesByGroup := make(map[string]string, len(reviewed))
	for _, network := range reviewed {
		if network.ReferenceId != "" {
			referencesByGroup[network.NetworkGroup] = network.ReferenceId
		}
	}
	selected := map[string]bool{}
	networkGroups := map[string]bool{}
	for _, group := range input.DeviceGroups {
		if group.ModelRevisionId != nil {
			selected[group.ModelRevisionId.String()] = true
		}
		name := ""
		if group.NetworkGroup != nil {
			name = *group.NetworkGroup
		}
		networkGroups[name] = true
	}
	multipleNetworks := len(networkGroups) > 1
	summaries := map[string]any{}
	documentRules := map[string]any{}
	for id, raw := range models {
		if multipleNetworks && !selected[id] {
			continue
		}
		m, ok := raw.(cm.CmdbModelRevision)
		if !ok {
			continue
		}
		category := ""
		if m.Specification.Infrastructure != nil {
			category = string(m.Specification.Infrastructure.Category)
		}
		ports := map[string]map[string]any{}
		if m.PortTemplates != nil {
			for _, p := range *m.PortTemplates {
				purpose := PlanningPortPurpose(p.TemplatePath, category == "switch")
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
				if selected[id] && len(valuePlanningModes(p)) > 0 {
					paths, _ := ports[key]["template_paths"].([]string)
					ports[key]["template_paths"] = append(paths, p.TemplatePath)
				}
			}
		}
		label := ""
		if m.Specification.Extensions != nil {
			label, _ = (*m.Specification.Extensions)["manufacturer_part_number"].(string)
			if ext := *m.Specification.Extensions; selected[id] && ext["kickoff_document_facts"] != nil {
				documentRules[id] = map[string]any{"source": ext["kickoff_document_source"], "rules": ext["kickoff_document_facts"], "physical_implementations": ext["kickoff_document_switches"], "assembly_wiring": ext["assembly_wiring"]}
			}
		}
		if label == "" && len(m.SourceEvidence) > 0 {
			label = strings.TrimSuffix(m.SourceEvidence[0].SourceTitle, " official exact reference facts")
		}

		summaries[id] = map[string]any{"model_revision_id": m.ModelRevisionId, "label": label, "category": category, "assembly_templates": m.AssemblyTemplates, "compute_platform": func() any {
			if m.Specification.Infrastructure != nil {
				return m.Specification.Infrastructure.ComputePlatform
			}
			return nil
		}(), "ports_by_capability": ports, "u_height": m.Specification.UHeight}
	}
	rooms := map[string]int{}
	rackLocations := map[string]map[string]string{}
	preferred := map[string]string{}
	platformsWithGenericModel := map[string]bool{}
	type scaleKey struct{ group, reference string }
	nodeCounts := map[scaleKey]int{}
	references := EngineeringCatalog().References
	for _, g := range input.DeviceGroups {
		if g.Platform == nil || g.ModelRevisionId == nil || (g.AssetType != "server" && g.AssetType != "rack_scale_system") ||
			g.Purpose == "cpu_compute" || g.Purpose == "management" || g.Purpose == "storage" {
			continue
		}
		platform := string(*g.Platform)
		m, _ := models[g.ModelRevisionId.String()].(cm.CmdbModelRevision)
		group := ""
		if g.NetworkGroup != nil {
			group = *g.NetworkGroup
		}
		if ref := referencesByGroup[group]; ref != "" {
			nodeCounts[scaleKey{group, ref}] += g.Quantity
		} else if ref := PreferredReference(platform, m.ModelId); ref != "" {
			preferred[platform] = ref
			nodeCounts[scaleKey{group, ref}] += g.Quantity
		} else {
			platformsWithGenericModel[platform] = true
			for _, ref := range references {
				if ref.FormFactor == g.AssetType && contains(ref.Platforms, platform) && ref.PreferredModelIds == nil {
					nodeCounts[scaleKey{group, ref.ReferenceId}] += g.Quantity
				}
			}
		}
	}
	for platform := range platformsWithGenericModel {
		delete(preferred, platform)
	}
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
		if len(input.Constraints) > 0 {
			rackLocations[r.ResourceKey] = map[string]string{"site": site, "room": room, "row": row, "row_ref": site + "/" + room + "/" + row}
			if r.DisplayName != nil {
				rackLocations[r.ResourceKey]["label"] = *r.DisplayName
			}
		}
	}
	siteScope := map[string]any{}
	if len(nodeCounts) > 0 {
		scaleReview := []map[string]any{}
		for k, nodes := range nodeCounts {
			if scale, ok := ArchitectureScale(k.reference); ok {
				scaleReview = append(scaleReview, map[string]any{
					"network_group": k.group, "reference_id": k.reference, "selected_nodes": nodes,
					"reference_scope": scale, "above_detailed_topology": nodes > scale.DetailedNodes,
					"above_published_count": nodes > scale.PublishedNodes,
				})
			}
		}
		sort.Slice(scaleReview, func(i, j int) bool {
			return fmt.Sprint(scaleReview[i]["network_group"], "/", scaleReview[i]["reference_id"]) <
				fmt.Sprint(scaleReview[j]["network_group"], "/", scaleReview[j]["reference_id"])
		})
		siteScope["reference_scale_review"] = scaleReview
	}
	if input.PathSegments != nil && len(*input.PathSegments) > 0 {
		siteScope["path_count"] = len(*input.PathSegments)
	}
	if site := input.SiteConstraints; site != nil {
		if site.ExternalLinks != nil {
			siteScope["external_handoff_count"] = len(*site.ExternalLinks)
		}
		if site.StorageGroups != nil {
			siteScope["storage_groups"] = *site.StorageGroups
		}

		if site.FacilityGroups != nil {
			siteScope["facility_group_count"] = len(*site.FacilityGroups)
		}
		if site.NetworkRequirements != nil {
			siteScope["network_requirements"] = *site.NetworkRequirements
		}
		if site.AllowedCableMedia != nil {
			siteScope["allowed_cable_media"] = *site.AllowedCableMedia
		}
		if site.PreferredCabling != nil {
			siteScope["preferred_cabling"] = *site.PreferredCabling
		}
	}
	var notes []string
	if input.CustomerNotes != nil {
		notes = *input.CustomerNotes
	}
	siteNotes := append(append([]string(nil), input.Constraints...), notes...)
	return map[string]any{"document_programs": documentRules, "input": map[string]any{"site_scope": siteScope, "display_name": input.DisplayName, "equipment_profiles": input.EquipmentProfiles, "device_groups": input.DeviceGroups, "network_technology": input.NetworkTechnology, "compute_pattern": input.ComputePattern, "cabling_method": input.CablingMethod, "include_oob": RequestedOOB(input), "include_host_management": HasHostAccessDemand(input.DeviceGroups), "include_storage": RequestedStorage(input), "objectives": input.Objectives, "constraints": input.Constraints, "site_notes": siteNotes, "power_policy": input.Policy, "rack_count": len(input.Resources), "racks_by_room_row": rooms, "rack_locations": rackLocations, "preferred_references": preferred, "multiple_network_groups": multipleNetworks}, "matched_model_revisions": summaries}
}

func valuePlanningModes(p cm.CmdbPortTemplate) []cm.CmdbBreakoutMode {
	if p.BreakoutModes != nil {
		return *p.BreakoutModes
	}
	return nil
}

// PlanningPortPurpose classifies catalog paths shared by the Skill and solver.
// A connector indicates physical compatibility, never which network owns it.
func PlanningPortPurpose(path string, isSwitch bool) string {
	path = strings.ToLower(path)
	parts := strings.Split(path, "/")
	// Assembly templates prefix the member path before its local port path.
	for i, part := range parts {
		switch part {
		case "cluster", "compute":
			return "compute"
		case "storage":
			return "storage"
		case "storage-backend":
			return "storage_backend"
		case "storage-inband":
			return "storage_inband_capable"
		case "oob":
			if i+1 < len(parts) && parts[i+1] == "management" {
				return "oob_management"
			}
			return "oob"
		case "shared-management-ipmi":
			return "shared_management_ipmi"
		case "management":
			if i+1 < len(parts) {
				switch parts[i+1] {
				case "bmc":
					return "oob"
				case "mgt":
					if isSwitch {
						return "oob"
					}
				case "eth0":
					if isSwitch {
						return "oob"
					}
					return "management"
				case "host", "lan":
					return "management"
				}
			}
			return "management_unspecified"
		case "inband", "in-band-management", "inband-management":
			return "management"
		}
	}
	return "unassigned"
}

// A CPU or management BOM can request access architecture before its switch BOM arrives.
func HasHostAccessDemand(groups []c.KickoffInteractiveDeviceGroup) bool {
	return HasManagementSwitch(groups) || slices.ContainsFunc(groups, func(g c.KickoffInteractiveDeviceGroup) bool {
		if g.Quantity < 1 || g.AssetType == "switch" {
			return false
		}
		if g.AssetType == "management_server" {
			return true
		}
		if g.Role != nil && *g.Role != "" && *g.Role != "unassigned" {
			return *g.Role == "cpu_compute" || *g.Role == "cpu_server" || *g.Role == "management_server"
		}
		return g.Purpose == "cpu_compute" || g.Purpose == "management"
	})
}

func HasManagementSwitch(groups []c.KickoffInteractiveDeviceGroup) bool {
	return hasPlanningSwitch(groups, "management", HostManagementRole)
}

func hasPlanningSwitch(groups []c.KickoffInteractiveDeviceGroup, purpose, role string) bool {
	return slices.ContainsFunc(groups, func(g c.KickoffInteractiveDeviceGroup) bool {
		return g.AssetType == "switch" && g.Quantity > 0 &&
			(g.Role != nil && *g.Role == role || (g.Role == nil || *g.Role == "" || *g.Role == "unassigned") && g.Purpose == purpose)
	})
}

func RequestedOOB(in c.KickoffInteractiveInput) bool {
	if in.IncludeOob != nil {
		return *in.IncludeOob
	}
	return hasPlanningSwitch(in.DeviceGroups, "oob", "oob_switch") || in.SiteConstraints != nil && in.SiteConstraints.NetworkRequirements != nil &&
		slices.ContainsFunc(*in.SiteConstraints.NetworkRequirements, func(req c.KickoffSiteNetworkRequirement) bool {
			return req.Plane == c.KickoffRequirementOOB && req.MinimumUplinkPeers != nil
		})
}

func RequestedStorage(in c.KickoffInteractiveInput) bool {
	if in.SiteConstraints != nil && in.SiteConstraints.StorageGroups != nil && len(*in.SiteConstraints.StorageGroups) > 0 {
		return slices.ContainsFunc(*in.SiteConstraints.StorageGroups, func(g c.KickoffSiteStorageGroup) bool { return g.Mode == "dedicated" })
	}
	return in.IncludeStorage != nil && *in.IncludeStorage
}
