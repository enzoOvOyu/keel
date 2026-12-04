package fabric

import (
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
)

const (
	planningCompute = "gpu_compute"
	planningInband  = "inband"
	planningStorage = "storage"
	planningOOB     = "oob"
	planningOther   = "other"
	planningUnknown = "unknown"
)

type planningNetworkMembership struct {
	purpose, role, planeName, technology string
	planeID, fabricID                    uuid.UUID
}

type planningDeviceNetwork struct {
	fact              cmdb.FabricPlanningDevice
	memberships       []planningNetworkMembership
	groupKeys         []string
	legacyComputeTier bool
	preparationOnly   bool
	roce, routing     bool
}

func (t planningTopology) roceApplicable(id uuid.UUID) bool {
	device := t.networkByDevice[id]
	return device != nil && device.roce
}

func (t planningTopology) routingApplicable(id uuid.UUID) bool {
	device := t.networkByDevice[id]
	return device != nil && device.routing
}

func (t planningTopology) hasNetworkPurpose(id uuid.UUID, purpose string) bool {
	device := t.networkByDevice[id]
	return device != nil && slices.ContainsFunc(device.memberships, func(m planningNetworkMembership) bool {
		return m.purpose == purpose
	})
}

func (t planningTopology) PurposeGroupKeys(id uuid.UUID) []string {
	if device := t.networkByDevice[id]; device != nil {
		return device.groupKeys
	}
	return nil
}

func planningNetworkTerm(value string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return r == '_' || r == '-' || r == ' '
	}), "_")
}

func planningNetworkPurpose(value string) string {
	if cmdb.IsFabricOutOfBand(value) {
		return planningOOB
	}
	switch planningNetworkTerm(value) {
	case "compute", "gpu_compute", "roce", "rocev2":
		return planningCompute
	case "cpu", "host_management", "management", "inband", "in_band", "inband_management", "in_band_management", "storage_inband":
		return planningInband
	case "storage", "storage_ethernet", "storage_infiniband", "storage_backend":
		return planningStorage
	case "bmc", "switch_management":
		return planningOOB
	case "other", "cluster_interconnect", "monitoring", "provisioning", "service", "tenant_access", "nvlink":
		return planningOther
	}
	return ""
}

func planningRolePurpose(role string) string {
	if cmdb.IsFabricOutOfBand(role) {
		return planningOOB
	}
	switch planningNetworkTerm(role) {
	case "compute_leaf", "gpu_leaf", "compute_spine", "gpu_spine", "gpu_compute", "gpu_server", "compute_server",
		"super_spine", "compute_super_spine", "compute_border", "gpu_border", "reserved_compute_leaf", "spare_compute_leaf":
		return planningCompute
	case "management_switch", "host_management_switch", "management_server", "cpu_server", "cpu_compute",
		"cpu_leaf", "cpu_spine", "inband_switch", "inband_leaf", "inband_spine", "inband_router", "inband_border":
		return planningInband
	case "storage", "storage_switch", "storage_backend_switch", "storage_server", "storage_leaf", "storage_spine", "storage_router", "storage_border":
		return planningStorage
	}
	return ""
}

func planningComputeTier(role string) string {
	switch planningNetworkTerm(role) {
	case "leaf", "compute_leaf", "gpu_leaf", "reserved_leaf", "spare_leaf", "standby_leaf", "reserved_compute_leaf", "spare_compute_leaf":
		return "leaf"
	case "spine", "compute_spine", "gpu_spine":
		return "spine"
	case "super_spine", "compute_super_spine":
		return "super_spine"
	}
	return ""
}

func planningReservedRole(role string) bool {
	switch planningNetworkTerm(role) {
	case "reserved", "reserve", "spare", "standby", "reserved_leaf", "spare_leaf", "standby_leaf", "reserved_compute_leaf", "spare_compute_leaf":
		return true
	}
	return false
}

func planningNetworkDeviceType(kind string) bool {
	switch kind {
	case "switch", "router", "network_device", "firewall", "load_balancer":
		return true
	}
	return false
}

func (d *planningDeviceNetwork) addMembership(m planningNetworkMembership) {
	for _, existing := range d.memberships {
		if existing == m || (m.planeID == uuid.Nil && existing.purpose == m.purpose) {
			return
		}
	}
	d.memberships = append(d.memberships, m)
}

func (d *planningDeviceNetwork) hasPurpose(purpose string) bool {
	return slices.ContainsFunc(d.memberships, func(m planningNetworkMembership) bool { return m.purpose == purpose })
}

func (d *planningDeviceNetwork) primaryPurpose() string {
	purpose := ""
	for _, m := range d.memberships {
		if purpose != "" && m.purpose != purpose {
			return ""
		}
		purpose = m.purpose
	}
	if purpose == "" && d.legacyComputeTier {
		return planningCompute
	}
	return purpose
}

func (d *planningDeviceNetwork) isHost() bool {
	switch d.fact.AssetType {
	case "server", "compute_tray", "rack_scale_system":
		return true
	}
	return false
}

func (d *planningDeviceNetwork) active(role string) bool {
	return d.fact.LifecycleState != "retired" && d.fact.LifecycleState != "replaced" &&
		!planningReservedRole(d.fact.Role) && !planningReservedRole(role)
}

type planningWireEnd struct {
	device                   *planningDeviceNetwork
	portIntent               f.FabricPortIntent
	portID                   uuid.UUID
	purpose, declaredPurpose string
	roce, computeHost        bool
}

func wireEnd(endpoint cmdb.FabricPlanningEndpoint, device *planningDeviceNetwork, intent f.FabricPortIntent, planes map[uuid.UUID]f.FabricPlane) planningWireEnd {
	end := planningWireEnd{device: device, portID: endpoint.PortID, declaredPurpose: device.primaryPurpose()}
	if intent.AssetId == endpoint.AssetID {
		if plane, exists := planes[intent.PlaneId]; exists {
			end.portIntent = intent
			end.purpose = planningNetworkPurpose(string(plane.Purpose))
		}
	}
	seen := map[string]bool{}
	purposes := endpoint.Purposes
	if len(purposes) == 0 && endpoint.Purpose != "" {
		purposes = []string{endpoint.Purpose}
	}
	for _, value := range purposes {
		switch planningNetworkTerm(value) {
		case "roce", "rocev2":
			end.roce = true
		case "infiniband", "ib":
			// Kickoff uses this endpoint purpose for Compute over InfiniBand.
			// A dedicated storage membership still takes priority.
			if end.declaredPurpose == planningCompute {
				seen[planningCompute] = true
			}
		default:
			if purpose := planningNetworkPurpose(value); purpose != "" {
				seen[purpose] = true
			}
		}
	}
	// An identified BMC attachment wins over any plane intent for those ports.
	if seen[planningOOB] {
		end.purpose = planningOOB
		end.roce = false
	} else if len(seen) == 1 {
		for purpose := range seen {
			end.purpose = purpose
		}
	} else if len(seen) > 1 {
		end.purpose = planningUnknown
	}
	if end.portIntent.Purpose == "management" && end.purpose == planningCompute {
		end.purpose = planningUnknown
		end.roce = false
	}
	end.computeHost = device.isHost() && (end.declaredPurpose == planningCompute ||
		end.declaredPurpose == "" && (end.purpose == planningCompute || end.roce))
	return end
}

func planningWirePurpose(a, b planningWireEnd, captured string) string {
	if a.purpose == planningOOB || b.purpose == planningOOB ||
		a.purpose == "" && a.declaredPurpose == planningOOB ||
		b.purpose == "" && b.declaredPurpose == planningOOB {
		return planningOOB
	}
	if a.purpose != "" && b.purpose != "" && a.purpose != b.purpose {
		return planningUnknown
	}
	purpose := a.purpose
	if purpose == "" {
		purpose = b.purpose
	}
	if purpose != "" {
		return purpose
	}
	if captured != "" {
		return captured
	}
	aPurpose, bPurpose := a.declaredPurpose, b.declaredPurpose
	if aPurpose == bPurpose && aPurpose != "" {
		return aPurpose
	}
	if a.roce || b.roce {
		if aPurpose == planningStorage && bPurpose == "" || bPurpose == planningStorage && aPurpose == "" {
			return planningStorage
		}
		if (aPurpose == planningCompute || aPurpose == "") && (bPurpose == planningCompute || bPurpose == "") {
			return planningCompute
		}
	}
	return planningUnknown
}

func (end planningWireEnd) belongsTo(purpose string, peer planningWireEnd) bool {
	d := end.device
	if purpose == planningUnknown {
		return len(d.memberships) == 0
	}
	if d.hasPurpose(purpose) {
		return true
	}
	if purpose == planningOOB {
		// The compute switch's management port is an OOB connection endpoint.
		// The switch itself stays in its implementation network.
		return end.declaredPurpose == "" && (peer.device.isHost() ||
			planningNetworkDeviceType(peer.device.fact.AssetType) && peer.declaredPurpose != planningOOB && peer.declaredPurpose != "")
	}
	return true
}

func choosePlanningMembership(memberships []planningNetworkMembership, purpose string, local, peer planningWireEnd) (planningNetworkMembership, bool) {
	var chosen, shared, ungrouped planningNetworkMembership
	matches, sharedMatches, ungroupedMatches := 0, 0, 0
	for _, m := range memberships {
		if m.purpose != purpose {
			continue
		}
		if m.planeID != uuid.Nil && m.planeID == local.portIntent.PlaneId {
			return m, true
		}
		if m.planeID != uuid.Nil && (m.planeID == peer.portIntent.PlaneId || peer.device.hasPlane(m.planeID)) {
			shared, sharedMatches = m, sharedMatches+1
		}
		if m.planeID == uuid.Nil && m.planeName == "" {
			ungrouped, ungroupedMatches = m, ungroupedMatches+1
		}
		chosen = m
		matches++
	}
	if sharedMatches == 1 {
		return shared, true
	}
	if sharedMatches == 0 && ungroupedMatches == 1 {
		return ungrouped, true
	}
	return chosen, matches == 1
}

func (d *planningDeviceNetwork) hasPlane(id uuid.UUID) bool {
	return slices.ContainsFunc(d.memberships, func(m planningNetworkMembership) bool { return m.planeID == id })
}

type planningCoverage struct {
	connections, mismatches, uncertainHosts      []uuid.UUID
	ports                                        []planningCoveredPort
	uplink, downlink, computeHost, spineRequired bool
	ethernet, infiniband, roce                   bool
}

type planningCoveredPort struct{ linkID, portID uuid.UUID }

type planningScopedMembership struct {
	ports         []planningCoveredPort
	routing, roce bool
}

type planningScopedWire struct {
	link          cmdb.FabricPlanningLink
	a, b          planningWireEnd
	purpose       string
	spineRequired bool
	memberA       bool
	memberB       bool
}

func (t *planningTopology) populateNetworkScope(workspace uuid.UUID, ids []uuid.UUID, assets []cm.CmdbAsset, plan f.FabricPlan, facts cmdb.FabricPlanningFacts) {
	planes := make(map[uuid.UUID]f.FabricPlane, len(plan.Planes))
	for _, plane := range plan.Planes {
		planes[plane.PlaneId] = plane
	}
	devices := make(map[uuid.UUID]*planningDeviceNetwork, len(facts.Devices))
	for id, fact := range facts.Devices {
		devices[id] = &planningDeviceNetwork{fact: fact}
	}
	for _, asset := range assets {
		if devices[asset.CiId] == nil {
			inherited := inheritedPreparation(asset)
			devices[asset.CiId] = &planningDeviceNetwork{fact: cmdb.FabricPlanningDevice{
				AssetID: asset.CiId, AssetType: asset.AssetType, LifecycleState: string(asset.LifecycleState),
			}}
			if inherited.InheritedRole != nil {
				devices[asset.CiId].fact.Role = *inherited.InheritedRole
			}
			if inherited.InheritedPlane != nil {
				devices[asset.CiId].fact.PlaneName = *inherited.InheritedPlane
			}
		}
	}
	for _, intent := range plan.Devices {
		d, exists := devices[intent.AssetId]
		plane, found := planes[intent.PlaneId]
		if !exists || !found {
			continue
		}
		role := intent.Role
		if role == "" {
			role = d.fact.Role
		}
		purpose := planningNetworkPurpose(string(plane.Purpose))
		if purpose == "" {
			purpose = planningUnknown
		}
		d.addMembership(planningNetworkMembership{purpose: purpose, role: planningNetworkTerm(role), planeName: plane.Name, planeID: plane.PlaneId, technology: string(plane.Technology)})
	}
	computeSources := map[string]bool{}
	for _, d := range devices {
		if d.isHost() && d.fact.KickoffSourceRevision != "" && planningRolePurpose(d.fact.Role) == planningCompute {
			computeSources[d.fact.KickoffSourceRevision] = true
		}
	}
	for _, d := range devices {
		// 开局生成器把通用 Leaf/Spine 写为计算角色。相同来源版本中登记的 GPU 主机
		// 为未接线的旧角色提供范围依据，独立的通用 Clos 保持待归类。
		d.legacyComputeTier = planningComputeTier(d.fact.Role) != "" && computeSources[d.fact.KickoffSourceRevision]
		purpose := planningNetworkPurpose(d.fact.PlaneName)
		if purpose == "" && len(d.memberships) == 0 {
			purpose = planningRolePurpose(d.fact.Role)
		}
		if purpose != "" {
			d.addMembership(planningNetworkMembership{purpose: purpose, role: planningNetworkTerm(d.fact.Role), planeName: d.fact.PlaneName})
		}
		if len(d.memberships) == 0 {
			for _, registered := range facts.Purposes[d.fact.AssetID] {
				purpose := planningNetworkPurpose(registered)
				if purpose != "" && purpose != planningOOB {
					d.addMembership(planningNetworkMembership{purpose: purpose, role: planningNetworkTerm(d.fact.Role), planeName: d.fact.PlaneName})
				}
			}
		}
	}
	portIntents := map[uuid.UUID]f.FabricPortIntent{}
	if plan.PortIntents != nil {
		for _, intent := range *plan.PortIntents {
			portIntents[intent.PortId] = intent
		}
	}
	storageRoCE := make(map[string]bool, len(t.storageNetworks))
	for _, group := range t.storageNetworks {
		storageRoCE[group.NetworkGroup] = group.Intent != nil && group.Intent.Transport == "roce" && (group.Mode == nil || *group.Mode == "dedicated")
	}
	computeTech := map[string]string{}
	spineRequired := map[string]bool{}
	if t.confirmedPlan != nil && t.confirmedPlan.ComputeNetworks != nil {
		for _, network := range *t.confirmedPlan.ComputeNetworks {
			computeTech[network.NetworkGroup] = string(network.Technology)
			if network.SpineRequired != nil {
				spineRequired[network.NetworkGroup] = *network.SpineRequired
			}
		}
	}
	// 历史已确认方案有上联容量时，可据此核查同一组的上联。零容量不能证明设计要求直连。
	for _, unit := range t.computeUnits {
		for _, plane := range unit.Planes {
			if _, declared := spineRequired[unit.NetworkGroup]; !declared && plane.LeafUplinkGbps > 0 {
				spineRequired[unit.NetworkGroup] = true
			}
		}
	}
	t.rocePorts = map[planningCoveredPort]bool{}
	wires := make([]planningScopedWire, 0, len(facts.Links))
	managementOnly := map[uuid.UUID]bool{}
	nonManagement := map[uuid.UUID]bool{}
	for _, link := range facts.Links {
		a, b := devices[link.A.AssetID], devices[link.B.AssetID]
		if a == nil || b == nil {
			continue
		}
		endA := wireEnd(link.A, a, portIntents[link.A.PortID], planes)
		endB := wireEnd(link.B, b, portIntents[link.B.PortID], planes)
		captured := fixedLinkPurpose(link)
		purpose := planningWirePurpose(endA, endB, captured)
		if link.PlanningFabricID != uuid.Nil && captured != "" && purpose != planningOOB {
			purpose = captured
		}
		if captured != "" && captured == purpose {
			// 定义只来自固定端接。它可以补足独立 Interface 的用途，不等于 RoCE 已配置。
			for _, end := range []*planningWireEnd{&endA, &endB} {
				if end.purpose == "" {
					end.purpose = captured
					end.computeHost = captured == planningCompute && end.device.isHost()
				}
			}
		}
		switch purpose {
		case planningCompute:
			if len(computeTech) > 0 {
				technology := computeTech[link.PlanningNetworkGroup]
				endA.roce = technology == "roce" && link.Technology == "ethernet"
				endB.roce = endA.roce
			}
		case planningStorage:
			if len(storageRoCE) > 0 {
				roce := storageRoCE[link.PlanningNetworkGroup]
				endA.roce = roce && link.PlanningPlane != "storage_backend" && link.Technology == "ethernet"
				endB.roce = endA.roce
			}
		}
		if link.PlanningRoceVersion != nil && *link.PlanningRoceVersion == 2 && link.Technology == "ethernet" && purpose != planningOOB && link.PlanningPlane != "storage_backend" {
			endA.roce, endB.roce = true, true
		}
		wires = append(wires, planningScopedWire{link: link, a: endA, b: endB, purpose: purpose, spineRequired: spineRequired[link.PlanningNetworkGroup],
			memberA: endA.belongsTo(purpose, endB), memberB: endB.belongsTo(purpose, endA)})
		if purpose == planningInband && planningNetworkTerm(link.PlanningPurpose) == "storage_inband" {
			wires = append(wires, planningScopedWire{link: link, a: endA, b: endB, purpose: planningStorage, memberA: true, memberB: true})
		}
		for _, d := range []*planningDeviceNetwork{a, b} {
			if purpose == planningOOB {
				managementOnly[d.fact.AssetID] = true
			} else {
				nonManagement[d.fact.AssetID] = true
			}
		}
	}
	confirmedUngrouped := map[string]bool{}
	if plan.ScopePlans != nil {
		for _, saved := range *plan.ScopePlans {
			if saved.Scope != nil && saved.Scope.PlaneId == nil && !nonempty(saved.Scope.PlaneName) {
				confirmedUngrouped[string(saved.Scope.Purpose)] = true
			}
		}
	}
	useCapturedScope := func(wire planningScopedWire, end planningWireEnd) planningNetworkMembership {
		return capturedPlanningMembership(wire, end, confirmedUngrouped[wire.purpose])
	}
	// 先用声明和实际端点独立判定每条线，再添加成员，避免一条线的推断传播到其他连接。
	for _, wire := range wires {
		if wire.purpose == planningUnknown {
			continue
		}
		for _, end := range []struct {
			wireEnd planningWireEnd
			member  bool
		}{{wire.a, wire.memberA}, {wire.b, wire.memberB}} {
			if !end.member {
				continue
			}
			planned := useCapturedScope(wire, end.wireEnd)
			if planned.fabricID != uuid.Nil || planned.planeName != "" && end.wireEnd.portIntent.PlaneId == uuid.Nil &&
				!slices.ContainsFunc(end.wireEnd.device.memberships, func(m planningNetworkMembership) bool {
					return m.planeID != uuid.Nil && m.purpose == wire.purpose
				}) {
				if !slices.Contains(end.wireEnd.device.memberships, planned) {
					end.wireEnd.device.memberships = append(end.wireEnd.device.memberships, planned)
				}
				continue
			}
			end.wireEnd.device.addWiredMembership(wire.purpose)
		}
	}
	t.networkByDevice = make(map[uuid.UUID]*planningDeviceNetwork, len(ids))
	for _, id := range ids {
		d := devices[id]
		if d == nil {
			continue
		}
		// 旧版通用 Leaf/Spine 角色和带外端接仅足以支撑设备准备。
		// 已明确指定计算范围的待接线设备仍保留在该范围。
		if d.legacyComputeTier && managementOnly[id] && !nonManagement[id] &&
			planningRolePurpose(d.fact.Role) == "" && capturedPlanningPurpose(d.fact.PlaneName) == "" &&
			!slices.ContainsFunc(d.memberships, func(m planningNetworkMembership) bool { return m.planeID != uuid.Nil }) {
			d.preparationOnly = true
		}
		if len(d.memberships) == 0 {
			purpose := d.primaryPurpose()
			if purpose == "" {
				purpose = planningUnknown
			}
			d.addMembership(planningNetworkMembership{purpose: purpose, role: planningNetworkTerm(d.fact.Role), planeName: d.fact.PlaneName})
		}
		t.networkByDevice[id] = d
	}

	coverage := map[uuid.UUID]map[planningNetworkMembership]*planningCoverage{}
	unscopedSpeedConflicts := map[uuid.UUID][]uuid.UUID{}
	for _, wire := range wires {
		for _, pair := range [][2]planningWireEnd{{wire.a, wire.b}, {wire.b, wire.a}} {
			local, peer := pair[0], pair[1]
			id := local.device.fact.AssetID
			if t.networkByDevice[id] == nil {
				continue
			}
			value, ok := choosePlanningMembership(local.device.memberships, wire.purpose, local, peer)
			planned := useCapturedScope(wire, local)
			if (planned.fabricID != uuid.Nil || planned.planeName != "") && slices.Contains(local.device.memberships, planned) {
				value, ok = planned, true
			}
			if !ok {
				if wire.speedMismatch() {
					unscopedSpeedConflicts[id] = append(unscopedSpeedConflicts[id], wire.link.ID)
				}
				continue
			}
			if coverage[id] == nil {
				coverage[id] = map[planningNetworkMembership]*planningCoverage{}
			}
			c := coverage[id][value]
			if c == nil {
				c = &planningCoverage{}
				coverage[id][value] = c
			}
			c.record(value, wire, local, peer)
			if plannedRoCEPort(value, wire, local, peer) {
				t.rocePorts[planningCoveredPort{wire.link.ID, local.portID}] = true
			}
		}
	}
	t.finishNetworkScope(workspace, plan, coverage, unscopedSpeedConflicts)
}

func capturedPlanningPurpose(plane string) string {
	switch planningNetworkTerm(plane) {
	case "a", "b":
		return planningCompute
	default:
		return planningNetworkPurpose(plane)
	}
}

func fixedLinkPurpose(link cmdb.FabricPlanningLink) string {
	if purpose := capturedPlanningPurpose(link.PlanningFabricType); purpose != "" {
		return purpose
	}
	if purpose := capturedPlanningPurpose(link.PlanningPlane); purpose != "" {
		return purpose
	}
	return planningNetworkPurpose(link.PlanningPurpose)
}

func capturedPlanningMembership(wire planningScopedWire, end planningWireEnd, preserveUngrouped bool) planningNetworkMembership {
	plane, group := wire.link.PlanningPlane, wire.link.PlanningNetworkGroup
	captured := fixedLinkPurpose(wire.link)
	if wire.purpose == planningStorage && planningNetworkTerm(wire.link.PlanningPurpose) == "storage_inband" {
		captured = planningStorage
	}
	if wire.purpose == planningUnknown || (captured != "" && captured != wire.purpose) {
		return planningNetworkMembership{}
	}
	// 有稳定身份的固定端接不受同用途旧范围的确认记录影响。
	preserveUngrouped = preserveUngrouped && wire.link.PlanningFabricID == uuid.Nil && wire.link.PlanningPlaneID == uuid.Nil
	name := ""
	if plane == "storage_backend" {
		name = "Storage backend"
		if group != "" {
			name = group + " · " + name
		}
	} else if plane != "" && (!preserveUngrouped || wire.purpose == planningCompute) {
		name = "Plane " + plane
		if group != "" {
			name = group + " · " + name
		}
	} else if !preserveUngrouped {
		// 使用固定端接上的组名，避免按所选设备数量变化重新生成范围 ID。
		name = group
	}
	return planningNetworkMembership{
		purpose: wire.purpose, role: planningNetworkTerm(end.device.fact.Role), planeName: name,
		fabricID: wire.link.PlanningFabricID, planeID: wire.link.PlanningPlaneID,
	}
}

func (d *planningDeviceNetwork) addWiredMembership(purpose string) {
	name := d.fact.PlaneName
	if declared := planningNetworkPurpose(name); declared != "" && declared != purpose {
		name = ""
	}
	d.addMembership(planningNetworkMembership{purpose: purpose, role: planningNetworkTerm(d.fact.Role), planeName: name})
}

func (wire planningScopedWire) speedMismatch() bool {
	// 只比较同一事实层的登记配置速率，保留型号能力、意图与运行速率的边界。
	a, b := wire.link.A, wire.link.B
	return a.ConfiguredSpeedBPS > 0 && b.ConfiguredSpeedBPS > 0 && a.ConfiguredSpeedBPS != b.ConfiguredSpeedBPS && a.PortFactState == b.PortFactState
}

func plannedRoCEPort(m planningNetworkMembership, wire planningScopedWire, local, peer planningWireEnd) bool {
	return (m.purpose == planningStorage || m.purpose == planningCompute && local.onComputeSide() && peer.onComputeSide()) &&
		wire.link.Technology == "ethernet" && (local.roce || peer.roce) && samePlanningPlane(m, peer)
}

func (c *planningCoverage) record(m planningNetworkMembership, wire planningScopedWire, local, peer planningWireEnd) {
	samePlane := samePlanningPlane(m, peer)
	if samePlane || m.planeID != uuid.Nil && local.portIntent.PlaneId == m.planeID {
		c.spineRequired = c.spineRequired || wire.spineRequired
		c.connections = append(c.connections, wire.link.ID)
		c.ports = append(c.ports, planningCoveredPort{wire.link.ID, local.portID})
		c.ethernet = c.ethernet || wire.link.Technology == "ethernet"
		c.infiniband = c.infiniband || wire.link.Technology == "infiniband"
	}
	if plannedRoCEPort(m, wire, local, peer) {
		c.roce = true
	}
	if wire.speedMismatch() {
		c.mismatches = append(c.mismatches, wire.link.ID)
	}
	if m.purpose != planningCompute || !samePlane {
		return
	}
	switch planningComputeTier(m.role) {
	case "leaf":
		c.uplink = c.uplink || peer.isComputeTier("spine")
		if peer.computeHost {
			c.computeHost = true
		} else if local.portIntent.Purpose == "server_downlink" || peer.device.isHost() && (local.purpose == planningCompute || local.roce) {
			c.uncertainHosts = append(c.uncertainHosts, wire.link.ID)
		}
	case "spine":
		c.downlink = c.downlink || peer.isComputeTier("leaf")
	}

}

func (end planningWireEnd) isComputeTier(tier string) bool {
	return end.onComputeSide() && (planningComputeTier(end.device.fact.Role) == tier ||
		slices.ContainsFunc(end.device.memberships, func(peer planningNetworkMembership) bool {
			return peer.purpose == planningCompute && planningComputeTier(peer.role) == tier
		}))
}

func samePlanningPlane(m planningNetworkMembership, peer planningWireEnd) bool {
	if m.planeID == uuid.Nil {
		return true
	}
	if peer.portIntent.PlaneId != uuid.Nil {
		return peer.portIntent.PlaneId == m.planeID
	}
	hasPlane := slices.ContainsFunc(peer.device.memberships, func(candidate planningNetworkMembership) bool {
		return candidate.purpose == m.purpose && candidate.planeID != uuid.Nil
	})
	return !hasPlane || peer.device.hasPlane(m.planeID)
}

func (end planningWireEnd) onComputeSide() bool {
	return end.computeHost || planningNetworkDeviceType(end.device.fact.AssetType) &&
		(end.purpose == planningCompute || end.declaredPurpose == planningCompute || end.roce)
}

func (t *planningTopology) finishNetworkScope(workspace uuid.UUID, plan f.FabricPlan, coverage map[uuid.UUID]map[planningNetworkMembership]*planningCoverage, unscopedSpeedConflicts map[uuid.UUID][]uuid.UUID) {
	type networkGroup struct {
		group f.FabricReviewNetworkGroup
		wires map[uuid.UUID]bool
	}
	type findingKey struct {
		code  f.FabricPlanFindingCode
		group string
	}
	type findingMembers struct {
		assets, wires map[uuid.UUID]bool
	}
	groups := map[string]*networkGroup{}
	t.groupMemberships = map[string]map[uuid.UUID]planningScopedMembership{}
	findings := map[findingKey]*findingMembers{}
	add := func(code f.FabricPlanFindingCode, group string, id uuid.UUID, wires []uuid.UUID) {
		key := findingKey{code: code, group: group}
		if findings[key] == nil {
			findings[key] = &findingMembers{assets: map[uuid.UUID]bool{}, wires: map[uuid.UUID]bool{}}
		}
		findings[key].assets[id] = true
		for _, wire := range wires {
			findings[key].wires[wire] = true
		}
	}
	for id, wires := range unscopedSpeedConflicts {
		add("link_speed_mismatch", "", id, wires)
	}
	for id, d := range t.networkByDevice {
		if d.preparationOnly {
			continue
		}
		for _, m := range d.memberships {
			if m.fabricID == uuid.Nil && m.planeName == "" && m.planeID == uuid.Nil && coverage[id][m] == nil &&
				slices.ContainsFunc(d.memberships, func(candidate planningNetworkMembership) bool {
					return candidate.purpose == m.purpose && (candidate.fabricID != uuid.Nil || candidate.planeID != uuid.Nil || candidate.planeName != "") && coverage[id][candidate] != nil
				}) {
				continue
			}
			identity := []any{m.purpose, m.role, m.planeID, m.planeName}
			if m.fabricID != uuid.Nil {
				segment := m.planeName
				if m.planeID != uuid.Nil {
					segment = ""
				}
				identity = []any{m.fabricID, m.purpose, m.role, m.planeID, segment}
			}
			key := uuid.NewSHA1(workspace, jsonBytes(identity)).String()
			g := groups[key]
			if g == nil {
				group := f.FabricReviewNetworkGroup{
					GroupKey: key, Purpose: f.FabricReviewNetworkGroupPurpose(m.purpose), Role: textPointer(m.role), PlaneName: textPointer(m.planeName),
				}
				if m.planeID != uuid.Nil {
					plane := m.planeID
					group.PlaneId = &plane
				}
				if m.fabricID != uuid.Nil {
					fabricID := m.fabricID
					group.FabricId = &fabricID
				}
				g = &networkGroup{group: group, wires: map[uuid.UUID]bool{}}
				groups[key] = g
				t.groupMemberships[key] = map[uuid.UUID]planningScopedMembership{}
			}
			g.group.AssetIds = append(g.group.AssetIds, id)
			d.groupKeys = append(d.groupKeys, key)
			c := coverage[id][m]
			if c == nil {
				c = &planningCoverage{}
			}
			membership := planningScopedMembership{ports: c.ports}
			if d.active(m.role) {
				membership.roce = c.roce
				membership.routing = networkRoutingApplies(d, m, c, t.confirmedPlan == nil)
			}
			t.groupMemberships[key][id] = membership
			for _, wire := range c.connections {
				g.wires[wire] = true
			}
			if len(c.mismatches) > 0 {
				add("link_speed_mismatch", key, id, c.mismatches)
			}
			if !d.active(m.role) {
				continue
			}
			d.roce = d.roce || membership.roce
			d.routing = d.routing || membership.routing
			if m.purpose != planningCompute {
				continue
			}
			switch planningComputeTier(m.role) {
			case "leaf":
				if !c.uplink && (c.spineRequired || t.confirmedPlan == nil) {
					add("missing_compute_uplink", key, id, nil)
				}
				if !c.computeHost {
					add("missing_compute_host_link", key, id, c.uncertainHosts)
				}
			case "spine":
				if !c.downlink {
					add("missing_compute_downlink", key, id, nil)
				}
			}
		}
		slices.Sort(d.groupKeys)
	}
	for id := range routingIntentAssets(plan.Implementation) {
		if d := t.networkByDevice[id]; d != nil && d.active(d.fact.Role) {
			d.routing = true
		}
	}
	t.NetworkGroups = make([]f.FabricReviewNetworkGroup, 0, len(groups))
	for _, group := range groups {
		group.group.ConnectionCount = len(group.wires)
		sortPlanningAssetIDs(group.group.AssetIds)
		t.NetworkGroups = append(t.NetworkGroups, group.group)
	}
	sort.Slice(t.NetworkGroups, func(i, j int) bool { return t.NetworkGroups[i].GroupKey < t.NetworkGroups[j].GroupKey })
	t.NetworkFindings = make([]f.FabricPlanFinding, 0, len(findings))
	port := f.FabricPlanFindingDomainPort
	for key, members := range findings {
		finding := f.FabricPlanFinding{Code: key.code, GroupKey: textPointer(key.group), Domain: &port}
		for id := range members.assets {
			finding.AssetIds = append(finding.AssetIds, id)
		}
		sortPlanningAssetIDs(finding.AssetIds)
		if len(members.wires) > 0 {
			wires := make([]uuid.UUID, 0, len(members.wires))
			for id := range members.wires {
				wires = append(wires, id)
			}
			sortPlanningAssetIDs(wires)
			finding.ConnectionIds = &wires
		}
		t.NetworkFindings = append(t.NetworkFindings, finding)
	}
	sort.Slice(t.NetworkFindings, func(i, j int) bool {
		a, b := t.NetworkFindings[i], t.NetworkFindings[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.GroupKey == nil || b.GroupKey == nil {
			return a.GroupKey == nil && b.GroupKey != nil
		}
		return *a.GroupKey < *b.GroupKey
	})
}

func networkRoutingApplies(d *planningDeviceNetwork, m planningNetworkMembership, c *planningCoverage, legacy bool) bool {
	routingRole := false
	switch m.role {
	case "router", "border", "border_leaf", "gateway", "l3_gateway", "compute_border", "gpu_border",
		"inband_router", "inband_border", "storage_router", "storage_border", "oob_router", "oob_border",
		"management_router", "management_border":
		routingRole = true
	}
	if m.purpose == planningOOB {
		return routingRole || d.fact.AssetType == "router" && c.ethernet
	}
	if m.technology == "infiniband" || c.infiniband && !c.ethernet {
		return false
	}
	if routingRole || d.fact.AssetType == "router" {
		return true
	}
	if m.purpose != planningCompute || !c.ethernet || planningComputeTier(m.role) == "" {
		return false
	}
	// 多层 RoCE 计算网的同平面上下联允许编制路由。ASN 和邻居仍由已确认的实施方案提供。
	return legacy || c.roce && c.spineRequired && (c.uplink || c.downlink)
}

func sortPlanningAssetIDs(ids []uuid.UUID) {
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
}
