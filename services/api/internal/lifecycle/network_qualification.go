package lifecycle

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

type networkQualificationOwner interface {
	ReadLifecycleQualificationPlanes(context.Context, iam.Principal, evidence.Source) ([]evidence.DeliveryNetworkPlane, error)
}

func professionalPhase(requested *h.LifecycleDeliveryPhase, b h.LifecycleDeliveryBaselines, workspace h.LifecycleProfessionalWorkspaceType) h.LifecycleDeliveryPhase {
	if requested != nil {
		return *requested
	}
	if workspace != "network" {
		return "installed"
	}
	// 旧版调用缺少阶段参数，沿用已经成形的网络交付。
	if b.Fabric != nil {
		return "network_implementation"
	}
	return "planning"
}

func professionalActualSource(b h.LifecycleDeliveryBaselines, phase h.LifecycleDeliveryPhase, workspace h.LifecycleProfessionalWorkspaceType) *h.LifecycleSource {
	if workspace != "network" {
		if phase == "installed" {
			return b.Provision
		}
		return nil
	}
	if phase == "planning" || phase == "installed" && b.Provision == nil {
		return nil
	}
	return b.Fabric
}

func professionalBaselines(b h.LifecycleDeliveryBaselines, scope h.LifecycleDeliveryScope, workspace h.LifecycleProfessionalWorkspaceType) h.LifecycleDeliveryBaselines {
	if workspace == "network" && scope.Type == "fabric_delivery" && b.FabricHistory != nil {
		for _, source := range *b.FabricHistory {
			if source.Id != nil && scope.Id != nil && *source.Id == *scope.Id {
				b.Fabric = &source
				break
			}
		}
	}
	return b
}

func (s *Service) professionalTargetsFor(ctx context.Context, p *iam.Principal, b h.LifecycleDeliveryBaselines,
	scope h.LifecycleDeliveryScope, phase h.LifecycleDeliveryPhase, workspace h.LifecycleProfessionalWorkspaceType) ([]evidence.DeliveryTarget, h.LifecycleDeliveryScope, error) {
	b = professionalBaselines(b, scope, workspace)
	targets, selected, err := s.deliveryTargets(ctx, p, b, scope)
	if err != nil {
		return nil, selected, err
	}
	if workspace != "network" {
		return targets, selected, nil
	}
	actual := professionalActualSource(b, phase, workspace)
	owner, available := s.Fabric.(networkQualificationOwner)
	if !available || actual == nil || actual.Id == nil || actual.RevisionId == nil || b.Planning == nil || b.Planning.RevisionId == nil {
		return nil, selected, nil
	}
	planes, err := owner.ReadLifecycleQualificationPlanes(ctx, *p, nativeSource(actual))
	if err != nil || len(planes) == 0 {
		return nil, selected, err
	}
	switchScope := scope.Type == "network_group" || scope.Type == "fabric_delivery"
	compute := map[uuid.UUID]evidence.DeliveryTarget{}
	selectedSwitches := map[uuid.UUID]bool{}
	for _, target := range targets {
		if target.Group == "compute" {
			compute[target.ID] = target
		} else if target.Group == "network" {
			selectedSwitches[target.ID] = true
		}
	}
	switchScope = switchScope || scope.Type == "asset" && len(compute) == 0
	if switchScope {
		all, _, err := s.deliveryTargets(ctx, p, b, h.LifecycleDeliveryScope{Type: "project"})
		if err != nil {
			return nil, selected, err
		}
		for _, target := range all {
			if target.Group == "compute" {
				compute[target.ID] = target
			}
		}
	}
	seen := map[uuid.UUID]bool{}
	var switches []uuid.UUID
	for _, plane := range planes {
		if plane.Transport == "" {
			continue
		}
		for _, id := range plane.Switches {
			if !seen[id] && (!switchScope || selectedSwitches[id]) {
				seen[id] = true
				switches = append(switches, id)
			}
		}
	}
	if len(switches) == 0 || len(compute) == 0 {
		return nil, selected, nil
	}
	observed, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
		Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *actual.RevisionId, Layer: "observed"},
		Scope:    evidence.Scope{AssetIDs: switches}, Domains: []string{"connectivity"},
	})
	if err != nil {
		return nil, selected, err
	}
	if len(observed.AssetIDs) == 0 {
		return nil, selected, nil
	}
	planned, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
		Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *b.Planning.RevisionId, Layer: "planned"},
		Scope:    evidence.Scope{AssetIDs: observed.AssetIDs}, Domains: []string{"connectivity"},
	})
	if err != nil {
		return nil, selected, err
	}
	paths := networkProfessionalPaths(planes, scope, observed, planned, compute)
	if len(paths) == 0 {
		return nil, selected, nil
	}
	ids := make([]uuid.UUID, 0, len(paths))
	for id := range paths {
		ids = append(ids, id)
	}
	fixed, err := s.CMDB.ReadLifecycleEvidence(ctx, *p, evidence.Request{
		Baseline: evidence.Baseline{Kind: "cmdb_revision", ID: *actual.RevisionId, Layer: "recorded"},
		Scope:    evidence.Scope{AssetIDs: ids}, Domains: []string{"scope"},
	})
	if err != nil {
		return nil, selected, err
	}
	eligible := make([]evidence.DeliveryTarget, 0, len(fixed.AssetIDs))
	for _, id := range fixed.AssetIDs {
		target := compute[id]
		target.NetworkPaths = paths[id]
		eligible = append(eligible, target)
	}
	slices.SortFunc(eligible, func(a, b evidence.DeliveryTarget) int { return slices.Compare(a.ID[:], b.ID[:]) })
	selected.MemberCount = pointer(len(eligible))
	return eligible, selected, nil
}

func networkProfessionalPaths(planes []evidence.DeliveryNetworkPlane, scope h.LifecycleDeliveryScope, observed, planned evidence.Snapshot,
	compute map[uuid.UUID]evidence.DeliveryTarget) map[uuid.UUID][]evidence.DeliveryNetworkPath {
	if len(planes) == 0 {
		return nil
	}
	byPlane := make(map[uuid.UUID]evidence.DeliveryNetworkPlane, len(planes))
	switchPlanes := map[uuid.UUID][]uuid.UUID{}
	for _, plane := range planes {
		byPlane[plane.ID] = plane
		for _, id := range plane.Switches {
			switchPlanes[id] = append(switchPlanes[id], plane.ID)
		}
	}
	observedSwitches := deliveryIDSet(observed.AssetIDs)
	neighbors := map[uuid.UUID]uuid.UUID{}
	for _, record := range observed.Records {
		if record.Rule == "connectivity.lldp" && record.State == "present" && record.Subject.InterfaceID != nil && len(record.Value.IDs) == 1 {
			neighbors[*record.Subject.InterfaceID] = record.Value.IDs[0]
		}
	}
	selectedPlane := uuid.Nil
	if scope.Type == "network_group" && scope.Id != nil && byPlane[*scope.Id].ID == *scope.Id {
		selectedPlane = *scope.Id
	}
	type match struct {
		host uuid.UUID
		path evidence.DeliveryNetworkPath
	}
	byPort := map[uuid.UUID]match{}
	conflicts := map[uuid.UUID]bool{}
	actualPorts := map[uuid.UUID]bool{}
	consider := func(record evidence.Record, exact bool) {
		if record.Rule != "connectivity.endpoints" || record.State != "present" || len(record.AssetMembers) != 2 ||
			len(record.PortMembers) != 2 || record.Value.Text == nil {
			return
		}
		host, device := record.AssetMembers[0], record.AssetMembers[1]
		local, remote := record.PortMembers[0], record.PortMembers[1]
		if !observedSwitches[device] {
			host, device, local, remote = device, host, remote, local
		}
		if _, allowed := compute[host]; !allowed || !observedSwitches[device] || local == uuid.Nil || remote == uuid.Nil {
			return
		}
		if exact {
			actualPorts[local] = true
		} else if actualPorts[local] || neighbors[remote] != local {
			// 只接受与实际 LLDP 同一双端 Port 身份的规划连接。
			return
		}
		planeID, explicit := planes[0].PortToPlane[remote]
		if !explicit && len(switchPlanes[device]) == 1 && byPlane[switchPlanes[device][0]].Transport == "ib" {
			planeID = switchPlanes[device][0]
		}
		plane := byPlane[planeID]
		if selectedPlane != uuid.Nil && selectedPlane != planeID {
			return
		}
		technology := *record.Value.Text
		if (plane.Transport != "roce" || technology != "ethernet") && (plane.Transport != "ib" || technology != "infiniband") {
			return
		}
		matched := match{host: host, path: evidence.DeliveryNetworkPath{
			PlaneID: planeID, PlaneName: plane.Label, Transport: plane.Transport, LocalPortID: local,
			RemoteAssetID: device, RemotePortID: remote, Observed: true,
		}}
		if previous, exists := byPort[local]; exists && previous != matched {
			conflicts[local] = true
		}
		byPort[local] = matched
	}
	for _, record := range observed.Records {
		consider(record, true)
	}
	for _, record := range planned.Records {
		consider(record, false)
	}
	out := map[uuid.UUID][]evidence.DeliveryNetworkPath{}
	for port, item := range byPort {
		if !conflicts[port] {
			out[item.host] = append(out[item.host], item.path)
		}
	}
	for _, paths := range out {
		slices.SortFunc(paths, func(a, b evidence.DeliveryNetworkPath) int {
			if v := slices.Compare(a.PlaneID[:], b.PlaneID[:]); v != 0 {
				return v
			}
			return slices.Compare(a.LocalPortID[:], b.LocalPortID[:])
		})
	}
	return out
}

func selectNetworkTestPaths(targets []evidence.DeliveryTarget, cfg professionalConfiguration, plane *uuid.UUID, ports *map[string]uuid.UUID) (map[string]evidence.DeliveryNetworkPath, error) {
	if ports != nil {
		for asset, port := range *ports {
			if port == uuid.Nil || !slices.ContainsFunc(targets, func(target evidence.DeliveryTarget) bool { return target.ID.String() == asset }) {
				return nil, failure(422, "PROFESSIONAL_NETWORK_PORT_OUTSIDE_SCOPE", "Choose a registered port for each selected endpoint.")
			}
		}
	}
	pathByAsset := make(map[string][]evidence.DeliveryNetworkPath, len(targets))
	membersByPlane := map[uuid.UUID]int{}
	for _, target := range targets {
		id := target.ID.String()
		var port uuid.UUID
		if ports != nil {
			port = (*ports)[id]
		}
		localPlanes := map[uuid.UUID]bool{}
		for _, path := range target.NetworkPaths {
			if plane != nil && *plane != path.PlaneID || port != uuid.Nil && port != path.LocalPortID ||
				cfg.Transport != "" && cfg.Transport != "rdma" && cfg.Transport != path.Transport {
				continue
			}
			localPlanes[path.PlaneID] = true
			pathByAsset[id] = append(pathByAsset[id], path)
		}
		for id := range localPlanes {
			membersByPlane[id]++
		}
	}
	var id uuid.UUID
	for plane, count := range membersByPlane {
		if count != len(targets) {
			continue
		}
		if id != uuid.Nil {
			return nil, failure(422, "PROFESSIONAL_NETWORK_PLANE_AMBIGUOUS", "Choose the same registered network plane for both endpoints.")
		}
		id = plane
	}
	if id == uuid.Nil {
		return nil, failure(422, "PROFESSIONAL_NETWORK_PLANE_REQUIRED", "Choose two measured endpoints on one delivered RDMA network plane.")
	}
	out := make(map[string]evidence.DeliveryNetworkPath, len(targets))
	for asset, paths := range pathByAsset {
		selected := slices.DeleteFunc(paths, func(p evidence.DeliveryNetworkPath) bool { return p.PlaneID != id })
		if len(selected) != 1 {
			return nil, failure(422, "PROFESSIONAL_NETWORK_PORT_AMBIGUOUS", "Choose one measured port on the selected network plane for each host.")
		}
		out[asset] = selected[0]
	}
	return out, nil
}

func selectNetworkFailoverPaths(targets []evidence.DeliveryTarget, cfg professionalConfiguration, plane *uuid.UUID,
	primaries, backups *map[string]uuid.UUID) (map[string]evidence.DeliveryNetworkPath, map[string]evidence.DeliveryNetworkPath, error) {
	available := map[uuid.UUID]map[string][]evidence.DeliveryNetworkPath{}
	for _, target := range targets {
		for _, path := range target.NetworkPaths {
			if plane != nil && *plane != path.PlaneID || cfg.Transport != "" && cfg.Transport != "rdma" && cfg.Transport != path.Transport {
				continue
			}
			if available[path.PlaneID] == nil {
				available[path.PlaneID] = map[string][]evidence.DeliveryNetworkPath{}
			}
			key := target.ID.String()
			available[path.PlaneID][key] = append(available[path.PlaneID][key], path)
		}
	}
	var selected map[string][]evidence.DeliveryNetworkPath
	for _, paths := range available {
		if len(paths) != len(targets) {
			continue
		}
		all := true
		for _, target := range targets {
			all = all && len(paths[target.ID.String()]) >= 2
		}
		if !all {
			continue
		}
		if selected != nil {
			return nil, nil, failure(422, "PROFESSIONAL_NETWORK_PLANE_AMBIGUOUS", "Choose one registered redundant network plane.")
		}
		selected = paths
	}
	if selected == nil {
		return nil, nil, failure(422, "PROFESSIONAL_REDUNDANCY_PATH_MISSING", "Both hosts require two verified physical paths in one delivered network plane.")
	}
	primary, backup := map[string]evidence.DeliveryNetworkPath{}, map[string]evidence.DeliveryNetworkPath{}
	for key, paths := range selected {
		a, z := uuid.Nil, uuid.Nil
		if primaries != nil {
			a = (*primaries)[key]
		}
		if backups != nil {
			z = (*backups)[key]
		}
		slices.SortFunc(paths, func(a, b evidence.DeliveryNetworkPath) int { return slices.Compare(a.LocalPortID[:], b.LocalPortID[:]) })
		var paired int
		for _, local := range paths {
			if a != uuid.Nil && local.LocalPortID != a || a == uuid.Nil && z == uuid.Nil && len(paths) == 2 && local != paths[0] {
				continue
			}
			for _, standby := range paths {
				if local.LocalPortID == standby.LocalPortID || local.RemotePortID == standby.RemotePortID ||
					z != uuid.Nil && standby.LocalPortID != z {
					continue
				}
				primary[key], backup[key] = local, standby
				paired++
			}
		}
		if paired != 1 {
			return nil, nil, failure(422, "PROFESSIONAL_NETWORK_PORT_AMBIGUOUS", "Choose exact primary and standby ports for both targets.")
		}
	}
	return primary, backup, nil
}
