package fabric

import (
	"sort"
	"strconv"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
)

func planningImplementationReview(w f.FabricWorkspace, impl f.FabricImplementationPlan, assets []cm.CmdbAsset, preps []f.FabricDevicePreparation, profiles map[string]f.FabricConfigProfile, topology planningTopology) *f.FabricImplementationReview {
	review := &f.FabricImplementationReview{
		KickoffReleaseId: w.KickoffReleaseId, CmdbRevisionId: w.CmdbRevisionId, Connections: topology.Connections,
		Checks: []f.FabricPlanFinding{},
	}
	findings := map[f.FabricPlanFindingCode][]uuid.UUID{}
	add := func(code f.FabricPlanFindingCode, id uuid.UUID) { findings[code] = append(findings[code], id) }
	for _, ports := range topology.Ports {
		review.ConnectedPorts += len(ports)
	}
	planes := map[uuid.UUID]bool{}
	if impl.NetworkContext != nil {
		for _, group := range impl.NetworkContext.Groups {
			if nonempty(group.PlaneName) {
				for _, id := range group.AssetIds {
					planes[id] = true
				}
			}
		}
	}
	for _, asset := range assets {
		if !planes[asset.CiId] && len(topology.Purposes[asset.CiId]) == 0 {
			add("network_plane_unknown", asset.CiId)
		}
	}
	for _, v := range preps {
		hasManagement := nonempty(v.ManagementHost)
		if v.Addressing != nil {
			for _, address := range *v.Addressing {
				hasManagement = hasManagement || address.Purpose == "management"
			}
		}
		if !hasManagement {
			add("missing_management_address", v.AssetId)
		}
	}
	type scopeKey struct {
		device uuid.UUID
		domain string
	}
	covered := map[scopeKey]bool{}
	for _, a := range impl.Assignments {
		domain := string(a.Domain)
		profile := profiles[a.ProfileId.String()+":"+strconv.Itoa(a.ProfileRevision)]
		for _, id := range a.AssetIds {
			covered[scopeKey{id, domain}] = true
			switch domain {
			case "port":
				config, _, issue := assignmentDeviceConfiguration(a, profile, id, topology.Ports[id])
				if issue != "" || config.Ports == nil || len(*config.Ports) == 0 {
					add("missing_confirmed_ports", id)
				}
			case "routing":
				config, _, issue := assignmentDeviceConfiguration(a, profile, id, nil)
				if issue != "" || config.Routing == nil {
					add("missing_routing_parameters", id)
				} else if len(config.Routing.Peers) == 0 {
					add("missing_routing_peers", id)
				}
			}
		}
	}
	codes := map[string]f.FabricPlanFindingCode{"baseline": "no_baseline_profile", "port": "no_port_policy", "routing": "no_routing_profile", "roce": "no_roce_profile"}
	for _, domain := range impl.Domains {
		for _, id := range planningDomainScope(&impl, string(domain)) {
			if !covered[scopeKey{id, string(domain)}] {
				add(codes[string(domain)], id)
			}
		}
	}
	for code, ids := range findings {
		sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
		review.Checks = append(review.Checks, f.FabricPlanFinding{Code: code, AssetIds: ids})
	}
	sort.Slice(review.Checks, func(i, j int) bool { return review.Checks[i].Code < review.Checks[j].Code })
	return review
}
