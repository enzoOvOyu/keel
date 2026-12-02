package provision

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ports"
	h "keel/services/api/internal/platform/httpapi"
)

type implementationSource struct {
	AdoptedRelease *uuid.UUID `json:"adopted_release_id,omitempty"`
	Release        uuid.UUID  `json:"release_id"`
	CMDB           uuid.UUID  `json:"cmdb_revision_id"`
	Parameters     *uuid.UUID `json:"parameter_revision_id,omitempty"`
}

func implementationNetworkPurpose(link h.ProvisionHostLink) string {
	return ports.ProvisionNetworkPurpose(value(link.FabricType), value(link.Plane), value(link.Purpose))
}

func hostAddressApplicable(link h.ProvisionHostLink, purpose string) bool {
	return link.Technology == "ethernet" && purpose != "oob" && purpose != "storage_backend"
}

func implementationInputs(targets map[uuid.UUID]implementationTarget) []h.ProvisionImplementationTargetInput {
	out := make([]h.ProvisionImplementationTargetInput, 0, len(targets))
	for _, id := range slices.SortedFunc(maps.Keys(targets), func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) }) {
		target := bindImplementationNICs(targets[id], nil)
		if target.bindings == nil {
			target.bindings = []h.ProvisionNICBinding{}
		}
		item := h.ProvisionImplementationTargetInput{TargetId: id, DiscoveredNics: target.nics, NicBindings: &target.bindings, SshAccess: target.access, Kind: target.kind, DiscoveredVolumes: target.volumes, Architecture: &target.architecture, ImageOs: &target.imageOS, Label: &target.label, AssetId: &target.asset, Role: &target.role, ModelRevisionId: target.model, HostLinks: &target.links, ReleaseId: &target.release, CmdbRevisionId: &target.revision, ParameterRevisionId: target.parameters, RuntimeRequirements: &target.requirements, Versions: target.versions, Settings: target.settings, Networks: []h.ProvisionImplementationNetworkInput{}}
		published := map[string][]string{}
		configuredBonds := map[string]bool{}
		for _, setting := range target.settings {
			if setting.Kind != "host_network" {
				continue
			}
			var spec implementationNetwork
			if json.Unmarshal([]byte(setting.Value), &spec) != nil {
				continue
			}
			var bondName string
			configuredBonds[setting.Name] = json.Unmarshal(spec.Policy["bond_name"], &bondName) == nil && bondName != ""
			var addresses []struct {
				CIDR string `json:"cidr"`
			}
			if json.Unmarshal(spec.Policy["addresses"], &addresses) != nil {
				continue
			}
			for _, a := range addresses {
				published[setting.Name] = append(published[setting.Name], a.CIDR)
			}
		}
		seenAttachments := map[uuid.UUID]bool{}
		for _, link := range target.links {
			purpose := implementationNetworkPurpose(link)
			key := link.ConnectionId
			isBond := link.BondId != nil && link.BondOwnerId != nil && *link.BondOwnerId == target.asset
			if isBond {
				key = *link.BondId
			}
			if seenAttachments[key] {
				continue
			}
			seenAttachments[key] = true
			technology := link.Technology
			if link.RoceVersion != nil && *link.RoceVersion == 2 {
				technology = "RoCEv2"
			}
			allowAddress := hostAddressApplicable(link, purpose) && (link.BondId == nil || isBond && configuredBonds[key.String()])
			// 既有工作台以 compute 和 management 作为分组键。
			switch purpose {
			case "gpu_compute":
				purpose = "compute"
			case "inband":
				purpose = "management"
			}
			item.Networks = append(item.Networks, h.ProvisionImplementationNetworkInput{ConnectionId: key, Purpose: purpose, Group: value(link.NetworkGroup), Technology: technology, PortName: link.LocalPortName, Rail: link.Rail, Plane: link.Plane, AllowAddress: allowAddress, PublishedCidrs: append([]string{}, published[key.String()]...)})
		}
		out = append(out, item)
	}
	return out
}

// 新方案持有编制时的逐机配置，旧方案使用其历史入口。SSH 就绪和成员归属按执行当时检查。
func (s *Service) effectiveImplementationNodes(r *http.Request, plan h.ProvisionImplementationPlan, targets map[uuid.UUID]implementationTarget) ([]h.ProvisionImplementationNode, error) {
	var nodes []h.ProvisionImplementationNode
	var sources map[uuid.UUID]implementationSource
	if err := s.IAM.Pool.QueryRow(r.Context(), `SELECT effective_nodes,source_revisions FROM provision.implementation_plan WHERE plan_id=$1`, plan.PlanId).Scan(&nodes, &sources); err != nil {
		return nil, err
	}
	if nodes == nil {
		nodes = implementationNodes(plan, targets)
	}
	selections := map[uuid.UUID][]h.ProvisionNICSelection{}
	for _, g := range plan.Groups {
		for _, v := range values(g.PortBindings) {
			selections[v.TargetId] = append(selections[v.TargetId], v)
		}
	}
	for i := range nodes {
		target, ok := targets[nodes[i].TargetId]
		if !ok || target.asset != nodes[i].AssetId {
			nodes[i].Blocked = append(nodes[i].Blocked, "设备已不属于当前实施范围")
			continue
		}
		if source, ok := sources[target.id]; ok {
			rel := source.Release
			if source.AdoptedRelease != nil {
				rel = *source.AdoptedRelease
			}
			if rel == target.release && source.CMDB == target.revision {
				resolveFrozenPorts(&nodes[i], target, selections[target.id])
			}
		}
		if target.state != "installed" || target.host == nil || target.serial == nil {
			nodes[i].Blocked = append(nodes[i].Blocked, "待装机首启回报或缺少 SSH 管理地址")
		}
	}
	return nodes, nil
}
