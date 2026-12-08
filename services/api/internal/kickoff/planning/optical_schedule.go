package planning

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

type scheduledCompute struct {
	links    []pair
	groups   map[string]bool
	upstream map[string]bool
	used     map[string]bool
}

type scheduledPlane struct {
	leaves []string
	peers  map[string][]string
}

func (p *scheduledPlane) connected() bool {
	if len(p.leaves) < 2 {
		return true
	}
	queue := []string{p.leaves[0]}
	seen := map[string]bool{queue[0]: true}
	for i := 0; i < len(queue); i++ {
		for _, id := range p.peers[queue[i]] {
			if !seen[id] {
				seen[id] = true
				queue = append(queue, id)
			}
		}
	}
	return !slices.ContainsFunc(p.leaves, func(id string) bool { return !seen[id] })
}

func scheduledComputeGroups(in c.KickoffInteractiveInput) map[string]bool {
	groups := map[string]bool{}
	if in.SiteConstraints == nil || len(value(in.SiteConstraints.OpticalShuffleRoutes)) == 0 {
		return groups
	}
	byKey := make(map[string]string, len(in.DeviceGroups))
	for _, group := range in.DeviceGroups {
		byKey[group.GroupKey] = value(group.NetworkGroup)
	}
	for _, route := range value(in.SiteConstraints.OpticalShuffleRoutes) {
		if route.PlannedCompute == nil {
			continue
		}
		if group, ok := scheduledDeviceGroup(route.SourceDevice, byKey); ok {
			groups[group] = true
		}
	}
	return groups
}

func scheduledDeviceGroup(key string, groups map[string]string) (string, bool) {
	for key != "" {
		if i := strings.LastIndexByte(key, '-'); i > 0 {
			if group, ok := groups[key[:i]]; ok {
				if n, err := strconv.Atoi(key[i+1:]); err == nil && n > 0 {
					return group, true
				}
			}
		}
		if cut := strings.LastIndexByte(key, '/'); cut >= 0 {
			key = key[:cut]
		} else {
			break
		}
	}
	return "", false
}

func scheduledComputeDevice(g c.KickoffInteractiveDeviceGroup, groups map[string]bool) bool {
	return groups[value(g.NetworkGroup)] &&
		(computeSwitchGroup(g) || usesGPUFabric(g.AssetType, hostPlanningRole(g)))
}

func scheduleOpticalCompute(ds []device, site *c.KickoffSitePlanningConstraints) (scheduledCompute, error) {
	schedule := scheduledCompute{groups: map[string]bool{}, upstream: map[string]bool{}, used: map[string]bool{}}
	if site == nil || len(value(site.OpticalShuffleRoutes)) == 0 {
		return schedule, nil
	}
	devices := make(map[string]device, len(ds))
	for _, d := range ds {
		devices[d.key] = d
	}
	// Define the physical circuit from explicitly selected model ports; names are accepted
	// only if unique within the effective model. Qualify once per effective port list.
	ports := map[*[]cm.CmdbPortTemplate]map[string]cm.CmdbPortTemplate{}
	find := func(d device, port string) cm.CmdbPortTemplate {
		if d.model.PortTemplates == nil {
			return cm.CmdbPortTemplate{}
		}
		if ports[d.model.PortTemplates] == nil {
			byPath, byName := map[string]cm.CmdbPortTemplate{}, map[string]cm.CmdbPortTemplate{}
			candidates := Slots(d.model, "compute")
			if d.kind == "switch" {
				candidates = switchSlots(d.model, "compute")
			}
			for _, candidate := range candidates {
				if d.kind == "switch" && candidate.PortKind == "physical" &&
					strings.EqualFold(value(candidate.Connector), "MMC-16") &&
					strings.HasPrefix(candidate.TemplatePath, "cpo/connectors/") &&
					str(Ext(d.model), "manufacturer_part_number") == rubinNCPImplementations[2].partNumber {
					for channel := 1; channel <= 4; channel++ {
						port := rubinNativePort(candidate, channel)
						byPath[port.TemplatePath] = port
					}
				}
				byPath[candidate.TemplatePath] = candidate
				if _, exists := byName[candidate.Name]; exists {
					byName[candidate.Name] = cm.CmdbPortTemplate{}
				} else {
					byName[candidate.Name] = candidate
				}
			}
			for name, candidate := range byName {
				if _, exists := byPath[name]; !exists {
					byPath[name] = candidate
				}
			}
			ports[d.model.PortTemplates] = byPath
		}
		return ports[d.model.PortTemplates][port]
	}
	access := map[string]bool{}
	requirements := networkRequirements(site)
	type planeKey struct{ group, plane string }
	planes := map[planeKey]*scheduledPlane{}
	var planeOrder []planeKey
	for _, route := range value(site.OpticalShuffleRoutes) {
		assignment := route.PlannedCompute
		if assignment == nil {
			continue
		}
		location := opticalRouteReference(route)
		a, b := devices[route.SourceDevice], devices[route.DestinationDevice]
		plane, rail := strings.TrimSpace(assignment.Plane), strings.TrimSpace(value(assignment.Rail))
		rate := int(assignment.LineRateBps)
		group := value(a.groupInput.NetworkGroup)
		req := requirements[networkRequirementKey{group, "compute"}]
		aTier, aHost := scheduledComputeRole(a)
		bTier, bHost := scheduledComputeRole(b)
		if a.key == "" || b.key == "" || a.key == b.key || group != value(b.groupInput.NetworkGroup) ||
			plane == "" || len(plane) > 32 || len(rail) > 32 || rate <= 0 ||
			string(value(req.ComputeTechnology)) == "infiniband" ||
			aTier < 0 || bTier < 0 || aTier == bTier || (aHost || bHost) && (aTier+bTier != 1 || rail == "") {
			return schedule, fmt.Errorf("%sinvalid compute circuit %s/%s to %s/%s: check the group, tiers, plane, rail and line rate", location, route.SourceDevice, route.SourcePort, route.DestinationDevice, route.DestinationPort)
		}
		ap, bp := find(a, route.SourcePort), find(b, route.DestinationPort)
		for _, endpoint := range []struct {
			d device
			p cm.CmdbPortTemplate
		}{{a, ap}, {b, bp}} {
			key := endpoint.d.key + "/" + endpoint.p.Name
			if endpoint.p.PortKind != "ethernet" || !slices.Contains(endpoint.p.SupportedSpeedBps, rate) || schedule.used[key] {
				return schedule, fmt.Errorf("%scompute circuit %s/%s to %s/%s requires distinct published Ethernet ports at %d bps", location, route.SourceDevice, route.SourcePort, route.DestinationDevice, route.DestinationPort, rate)
			}
			schedule.used[key] = true
		}
		key := planeKey{group, plane}
		fabric := planes[key]
		if fabric == nil {
			fabric = &scheduledPlane{peers: map[string][]string{}}
			planes[key] = fabric
			planeOrder = append(planeOrder, key)
		}
		switch {
		case aHost:
			access[a.key] = true
			fabric.leaves = append(fabric.leaves, b.key)
		case bHost:
			access[b.key] = true
			fabric.leaves = append(fabric.leaves, a.key)
		default:
			fabric.peers[a.key] = append(fabric.peers[a.key], b.key)
			fabric.peers[b.key] = append(fabric.peers[b.key], a.key)
			schedule.upstream[group] = true
		}
		schedule.groups[group] = true
		schedule.links = append(schedule.links, pair{a: a.key, b: b.key, pa: ap.Name, pb: bp.Name, ap: ap, bp: bp,
			plane: "compute", technology: "ethernet", group: group, planningPlane: plane, rail: rail, linkRateBPS: rate})
	}
	for _, d := range ds {
		_, host := scheduledComputeRole(d)
		if host && schedule.groups[value(d.groupInput.NetworkGroup)] && !access[d.key] {
			return schedule, fmt.Errorf("compute wiring schedule has no access circuit for %s", d.key)
		}
	}
	for _, key := range planeOrder {
		if !planes[key].connected() {
			return schedule, fmt.Errorf("compute wiring schedule %q plane %s leaves some access switches disconnected", key.group, key.plane)
		}
	}
	return schedule, nil
}

func scheduledComputeRole(d device) (int, bool) {
	if d.kind == "server" || d.kind == "compute_tray" && hasAssemblyPurpose(d.externalPurposes, "compute") {
		if usesGPUFabric(d.kind, d.role) {
			return 0, true
		}
	}
	if d.kind == "switch" {
		switch networkRole(d.role) {
		case "leaf":
			return 1, false
		case "spine":
			return 2, false
		case "super_spine", "core":
			return 3, false
		}
	}
	return -1, false
}
