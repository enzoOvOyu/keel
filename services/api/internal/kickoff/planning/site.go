package planning

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func siteStorageModes(site *c.KickoffSitePlanningConstraints) map[string]string {
	out := map[string]string{}
	if site != nil {
		for _, group := range value(site.StorageGroups) {
			out[group.NetworkGroup] = string(group.Mode)
		}
	}
	return out
}

func storagePlans(site *c.KickoffSitePlanningConstraints) map[string]c.KickoffSiteStorageGroup {
	out := map[string]c.KickoffSiteStorageGroup{}
	if site != nil {
		for _, group := range value(site.StorageGroups) {
			if group.Mode == "dedicated" {
				out[group.NetworkGroup] = group
			}
		}
	}
	return out
}

func storageTechnology(intent *c.StorageNetworkIntent) string {
	if intent != nil {
		if intent.Transport == "infiniband" {
			return "infiniband"
		}
		return "ethernet"
	}
	return ""
}

func storageSideRate(intent *c.StorageNetworkIntent, appliance bool) int {
	if intent == nil {
		return 0
	}
	if !appliance && intent.HostLinkGbps != nil {
		return *intent.HostLinkGbps
	}
	return intent.LinkGbps
}

func storageAppliance(d device) bool {
	return d.kind == "storage" || d.kind == "storage_appliance" || d.role == "storage_server"
}

func storageBackendOnly(d device, clientPorts []cm.CmdbPortTemplate) bool {
	return len(clientPorts) == 0 && slices.ContainsFunc(value(d.model.PortTemplates), func(p cm.CmdbPortTemplate) bool {
		return skill.PlanningPortPurpose(p.TemplatePath, false) == "storage_backend"
	})
}

func dedicatedStorageTarget(d device, ports []cm.CmdbPortTemplate) bool {
	return storageAppliance(d) && !storageBackendOnly(d, ports) || usesGPUFabric(d.kind, d.role) || len(ports) > 0 || len(value(d.groupInput.StorageBondPorts)) > 0
}

// 组级缺省须适用于组内所有存储客户端。两条链路可以选择不同对端，
// 实际交换机分流和到存储的可达性仍按生成的端接核查。
func defaultStoragePeers(groups []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision, plan c.KickoffSiteStorageGroup) int {
	peers := 0
	for _, g := range groups {
		if value(g.NetworkGroup) != plan.NetworkGroup || g.Quantity < 1 ||
			(g.AssetType != "rack_scale_system" && !storagePlanningTarget(g.AssetType)) {
			continue
		}
		model := models[value(g.ModelRevisionId)]
		if model.ModelRevisionId == uuid.Nil {
			continue
		}
		model, _ = planningModel(g, model)
		devices, _ := expandAssemblyDevices([]device{{key: g.GroupKey, kind: g.AssetType, role: hostPlanningRole(g), model: model, groupInput: g}}, models)
		for _, d := range devices {
			if !storagePlanningTarget(d.kind) || storageAppliance(d) ||
				(d.parent != "" && !hasAssemblyPurpose(d.externalPurposes, "storage") &&
					(plan.Mode != "converged" || !hasAssemblyPurpose(d.externalPurposes, "management"))) {
				continue
			}
			ports := storageClientSlots(d, plan)
			if !dedicatedStorageTarget(d, ports) {
				continue
			}
			recommended := min(2, max(1, storageCompatiblePortCount(ports, plan)))
			if peers == 0 || recommended < peers {
				peers = recommended
			}
		}
	}
	return peers
}

func storageClientSlots(d device, plan c.KickoffSiteStorageGroup) []cm.CmdbPortTemplate {
	if plan.Mode == "converged" {
		return slices.DeleteFunc(trayAccessSlots(d, "management", "converged"), func(p cm.CmdbPortTemplate) bool {
			return !storageAccessSlot(p)
		})
	}
	return trayAccessSlots(d, "storage", "dedicated")
}

func storageCompatiblePortCount(ports []cm.CmdbPortTemplate, plan c.KickoffSiteStorageGroup) int {
	technology, rate := storageTechnology(plan.Intent), storageSideRate(plan.Intent, false)*1_000_000_000
	if plan.Mode == "converged" {
		technology, rate = "ethernet", 0
	}
	count := 0
	for _, port := range ports {
		if (technology == "" || networkPort(port, technology)) &&
			(rate > 0 && slices.Contains(port.SupportedSpeedBps, rate) || rate == 0 && speed(port) > 0) {
			count++
		}
	}
	return count
}

// Size the host side before using shared switch ports. Appliance uplinks and
// explicitly selected members are preserved independently of client minimums.
func dedicatedStorageLinkDemand(d device, plan c.KickoffSiteStorageGroup, ports []cm.CmdbPortTemplate) int {
	if storageAppliance(d) || len(value(d.groupInput.StorageBondPorts)) > 0 {
		return len(ports)
	}
	count := max(1, value(plan.MinimumMemberCount))
	if rate := storageSideRate(plan.Intent, false); rate > 0 {
		required := value(plan.MinimumHostGbps)
		for count < len(ports) && float32(count)*float32(rate) < required {
			count++
		}
	} else if value(plan.MinimumHostGbps) > 0 {
		// Legacy plans did not specify a uniform per-link rate.
		return len(ports)
	}
	return count
}

// Use catalog purpose and explicit member selection for both sizing and wiring.
func storageAccessSlot(port cm.CmdbPortTemplate) bool {
	return skill.PlanningPortPurpose(port.TemplatePath, false) == "storage_inband_capable"
}

func siteAccessSlots(management, storage []cm.CmdbPortTemplate, mode string) []cm.CmdbPortTemplate {
	if mode != "converged" {
		return management
	}
	ports := slices.Clone(management)
	for _, port := range storage {
		if storageAccessSlot(port) {
			ports = append(ports, port)
		}
	}
	return ports
}

func filteredStorageSlots(ports []cm.CmdbPortTemplate, bond []string) []cm.CmdbPortTemplate {
	if len(bond) == 0 {
		return ports
	}
	return slices.DeleteFunc(ports, func(p cm.CmdbPortTemplate) bool {
		return !slices.Contains(bond, p.TemplatePath)
	})
}

type sitePortReservation struct {
	Port        string   `json:"port"`
	Label       string   `json:"label"`
	Network     string   `json:"network"`
	MinimumGbps *float32 `json:"minimum_gbps,omitempty"`
	template    cm.CmdbPortTemplate
}

func siteExternalPairs(ds []device, site *c.KickoffSitePlanningConstraints, used map[string]bool, reservations map[string][]sitePortReservation) ([]pair, []c.KickoffPlanningIssue) {
	if site == nil || len(value(site.ExternalLinks)) == 0 {
		return nil, nil
	}
	storage := storagePlans(site)
	devices := map[string]device{}
	for _, d := range ds {
		devices[d.key] = d
	}
	endpoint := func(e c.KickoffSiteEndpoint) (device, cm.CmdbPortTemplate, bool) {
		d, ok := devices[e.Device]
		if !ok {
			return d, cm.CmdbPortTemplate{}, false
		}
		for _, p := range Slots(d.model, "all") {
			if p.TemplatePath == e.Port {
				return d, p, true
			}
		}
		return d, cm.CmdbPortTemplate{}, false
	}
	var pairs []pair
	var issues []c.KickoffPlanningIssue
	for _, link := range value(site.ExternalLinks) {
		a, ap, ok := endpoint(link.Local)
		ak := a.key + "/" + ap.Name
		group := value(a.groupInput.NetworkGroup)
		technology := "ethernet"
		if link.Network == "storage" {
			if intent := storage[group].Intent; intent != nil {
				technology = storageTechnology(intent)
			} else if ap.PortKind == "infiniband" {
				technology = "infiniband"
			}
		}
		if !ok || used[ak] || a.kind != "switch" || !networkPort(ap, technology) || float32(speed(ap)) < value(link.MinimumGbps)*1e9 {
			issues = append(issues, issue("network", "SITE_HANDOFF_LOCAL_PORT", link.Label, "请选择未占用且速率符合要求的本端交换机端口 / Select a free local switch port meeting the rate", 1))
			continue
		}
		used[ak] = true
		reserve := func() {
			if reservations != nil {
				reservations[a.key] = append(reservations[a.key], sitePortReservation{ap.Name, link.Label, string(link.Network), link.MinimumGbps, ap})
			}
		}
		if link.Remote == nil {
			reserve()
			issues = append(issues, issue("network", "SITE_HANDOFF_REMOTE", link.Label, "本端端口已预留，待确认对端后生成线缆和采购项 / Local port reserved; confirm the peer for cabling and procurement", 1))
			continue
		}
		b, bp, ok := endpoint(*link.Remote)
		bk := b.key + "/" + bp.Name
		if !ok || used[bk] || a.key == b.key || !networkPort(bp, technology) || !compatible(ap, bp) || float32(commonSpeed(ap, bp)) < value(link.MinimumGbps)*1e9 {
			reserve()
			issues = append(issues, issue("network", "SITE_HANDOFF_REMOTE_PORT", link.Label, "本端已预留，对端需核对设备、端口、速率或介质 / Local port reserved; verify peer identity, port, rate or media", 1))
			continue
		}
		used[bk] = true
		pairs = append(pairs, pair{a: a.key, b: b.key, pa: ap.Name, pb: bp.Name, ap: ap, bp: bp,
			plane: string(link.Network), purpose: "site_handoff", group: group, technology: technology})
	}
	return pairs, issues
}

// 保留已确定的本端端口和交接意图，对端未确定时不生成连接。
func appendSiteReservations(records []c.KickoffPlanningRecord, reservations map[string][]sitePortReservation) []c.KickoffPlanningRecord {
	for i := range records {
		r := &records[i]
		if r.Kind != "device" || value(r.AssetType) != "switch" || r.Item == nil {
			continue
		}
		ports := reservations[r.Label]
		fields := value(r.Item.Attributes.Engineering)
		fields = maps.Clone(fields)
		if fields == nil {
			fields = map[string]string{}
		}
		if ports == nil {
			ports = []sitePortReservation{}
		}
		raw, _ := json.Marshal(ports)
		fields["network.site_handoffs"] = string(raw)
		item := *r.Item
		item.Attributes.Engineering = &fields
		r.Item = &item
		for _, port := range ports {
			key := "port:" + r.Label + "/" + port.Port
			records = append(records, c.KickoffPlanningRecord{RecordKey: "30-" + key, Kind: "port", Label: port.Port,
				Status: "reserved", Item: portItem(key, r.Label, port.template.PortKind, port.Network, port.template)})
		}
	}
	return records
}

func storagePlanningTarget(kind string) bool {
	switch kind {
	case "server", "management_server", "compute_tray", "storage", "storage_appliance":
		return true
	}
	return false
}

func checkSiteStorage(ds []device, site *c.KickoffSitePlanningConstraints, pairs []pair) []c.KickoffPlanningIssue {
	if site == nil || len(value(site.StorageGroups)) == 0 {
		return nil
	}
	type coverage struct {
		gbps  float32
		peers map[string]int64
	}
	links := map[string]coverage{}
	confirmedClientPorts := map[string][]cm.CmdbPortTemplate{}
	type storageCapacity struct {
		fabric         fabricCapacity
		clients, array map[string]int64
	}
	capacity := map[string]*storageCapacity{}
	handoffs := map[string]bool{}
	externalSwitches := map[string]map[string]int64{}
	modes := siteStorageModes(site)
	devices := make(map[string]device, len(ds))
	for _, d := range ds {
		devices[d.key] = d
	}
	for _, e := range pairs {
		if e.purpose == "site_handoff" {
			if e.plane == "storage" || e.plane == "management" && modes[e.group] == "converged" {
				handoffs[e.group] = true
				if externalSwitches[e.group] == nil {
					externalSwitches[e.group] = map[string]int64{}
				}
				externalSwitches[e.group][e.a] += int64(pairRate(e))
			}
			continue
		}
		mode := modes[e.group]
		confirmedClient := slices.Contains(e.accesses, "hps")
		confirmedTransit := devices[e.a].kind == "switch" && devices[e.b].kind == "switch" && (e.planningPlane == "compute_inband" || e.planningPlane == "hps")
		storageLink := confirmedClient || confirmedTransit || mode == "dedicated" && e.plane == "storage" ||
			mode == "converged" && e.plane == "management"
		rate := int64(pairRate(e))
		if storageLink && rate > 0 {
			budget := capacity[e.group]
			if budget == nil {
				budget = &storageCapacity{fabricCapacity{}, map[string]int64{}, map[string]int64{}}
				capacity[e.group] = budget
			}
			aSwitch, bSwitch := devices[e.a].kind == "switch", devices[e.b].kind == "switch"
			if aSwitch && bSwitch {
				budget.fabric.connect(e.a, e.b, rate)
			}
		}
		for _, end := range []struct {
			key, peer string
			port      cm.CmdbPortTemplate
		}{{e.a, e.b, e.ap}, {e.b, e.a, e.bp}} {
			d := devices[end.key]
			mode := modes[value(d.groupInput.NetworkGroup)]
			if d.kind == "switch" || !confirmedClient && (mode != "dedicated" || e.plane != "storage") &&
				(mode != "converged" || e.plane != "management" || !storageAccessSlot(end.port)) {
				continue
			}
			if confirmedClient {
				confirmedClientPorts[end.key] = append(confirmedClientPorts[end.key], end.port)
			}
			entry := links[end.key]
			entry.gbps += float32(pairRate(e)) / 1e9
			if entry.peers == nil {
				entry.peers = map[string]int64{}
			}
			entry.peers[end.peer] += rate
			links[end.key] = entry
			if budget := capacity[e.group]; storageLink && budget != nil && devices[end.peer].kind == "switch" {
				if storageAppliance(d) {
					budget.array[end.peer] += rate
				} else {
					budget.clients[end.peer] += rate
				}
			}
		}
	}
	var issues []c.KickoffPlanningIssue
	for _, plan := range value(site.StorageGroups) {
		if plan.Mode == "none" {
			continue
		}
		if value(plan.Source) == "existing" && !handoffs[plan.NetworkGroup] {
			issues = append(issues, issue("network", "SITE_STORAGE_HANDOFF", plan.NetworkGroup, "请确认已有存储接入端接 / Confirm the existing storage handoff", 1))
		}
		plane := "storage"
		if plan.Mode != "dedicated" {
			plane = "management"
		}
		var reachable map[string]bool
		budget := capacity[plan.NetworkGroup]
		external := value(plan.Source) == "existing"
		if budget != nil {
			targets := budget.array
			if external {
				targets = externalSwitches[plan.NetworkGroup]
			}
			reachable = storageReachableSwitches(budget.fabric, targets)
		}
		checkPath := value(plan.Source) == "project" || external && handoffs[plan.NetworkGroup] ||
			!external && budget != nil && len(budget.array) != 0
		var disconnected, incompatible int
		minimumPeers := max(1, value(plan.MinimumMemberCount))
		fewestCompatiblePorts := minimumPeers
		var disconnectedGroups, incompatibleGroups []string
		missing, appliances, backend := 0, 0, 0
		for _, d := range ds {
			if value(d.groupInput.NetworkGroup) != plan.NetworkGroup || !storagePlanningTarget(d.kind) ||
				(d.parent != "" && len(confirmedClientPorts[d.key]) == 0 && !hasAssemblyPurpose(d.externalPurposes, plane) &&
					(plan.Mode != "converged" || !hasAssemblyPurpose(d.externalPurposes, "storage"))) {
				continue
			}
			link := links[d.key]
			if plan.Mode == "dedicated" {
				if storageAppliance(d) {
					if slices.ContainsFunc(value(d.model.PortTemplates), func(p cm.CmdbPortTemplate) bool {
						return skill.PlanningPortPurpose(p.TemplatePath, false) == "storage_backend"
					}) {
						backend++
					}
					if storageBackendOnly(d, deviceEndpointSlots(d, "storage")) {
						continue
					}
					appliances++
					if len(link.peers) == 0 {
						issues = append(issues, issue("network", "SITE_STORAGE_APPLIANCE_LINK_MISSING", d.group, "存储设备缺少可分配的存储上联，请核对所选型号配置的端口和线速 / Check the storage system model configuration, ports and link rate", 1))
					}
					continue
				}
				if len(confirmedClientPorts[d.key]) == 0 && !dedicatedStorageTarget(d, deviceEndpointSlots(d, "storage")) {
					continue
				}
			}
			if storageAppliance(d) {
				continue
			}
			if plan.Mode == "dedicated" && plan.Intent != nil {
				ports := confirmedClientPorts[d.key]
				if len(ports) == 0 {
					ports = storageClientSlots(d, plan)
				}
				compatiblePorts := storageCompatiblePortCount(ports, plan)
				if compatiblePorts < minimumPeers {
					fewestCompatiblePorts = min(fewestCompatiblePorts, compatiblePorts)
					incompatible++
					if !slices.Contains(incompatibleGroups, d.group) {
						incompatibleGroups = append(incompatibleGroups, d.group)
					}
				}
			}
			peerCount, reachableRate := len(link.peers), link.gbps
			if checkPath {
				peerCount, reachableRate = 0, 0
				for peer, rate := range link.peers {
					if reachable[peer] {
						peerCount++
						reachableRate += float32(rate) / 1e9
					}
				}
				if peerCount == 0 {
					disconnected++
					if !slices.Contains(disconnectedGroups, d.group) {
						disconnectedGroups = append(disconnectedGroups, d.group)
					}
				}
			}
			if reachableRate < value(plan.MinimumHostGbps) || peerCount < minimumPeers {
				missing++
			}
		}
		if plan.Mode == "dedicated" && plan.Intent != nil && value(plan.Source) == "project" {
			switch {
			case appliances == 0:
				issues = append(issues, issue("network", "SITE_STORAGE_APPLIANCE_MISSING", plan.NetworkGroup, "项目内存储缺客户端接入设备，请在设备需求选择实际存储型号配置 / Select the storage systems with client-facing ports in device requirements", 1))
			case plan.Intent.Solution == "dell_powerscale_f710" && appliances < 3:
				issues = append(issues, issue("network", "SITE_STORAGE_CLUSTER_SIZE", plan.NetworkGroup, "新建 PowerScale F710 集群至少需要 3 台同型号节点 / A new PowerScale F710 cluster needs at least 3 nodes of the same platform", 3-appliances))
			}
			if backend > 0 && plan.Intent.BackendLinkGbps == nil {
				notice := issue("network", "SITE_STORAGE_BACKEND_SCOPE", plan.NetworkGroup, "本方案包含存储后端接口，后端互联按厂商方案和实际交付范围独立确定 / Confirm internal storage links with the vendor and delivery scope", backend)
				notice.Severity = "info"
				issues = append(issues, notice)
			}
		}
		storageIssue := func(code, message string, groups []string, count int) *c.KickoffPlanningIssueDetail {
			finding := issue("network", code, plan.NetworkGroup, message, count)
			finding.Detail = &c.KickoffPlanningIssueDetail{
				NetworkGroup: ptr(plan.NetworkGroup), Plane: ptr("storage"), GroupKeys: &groups,
			}
			issues = append(issues, finding)
			return finding.Detail
		}
		if incompatible > 0 {
			rate := storageSideRate(plan.Intent, false)
			zh := fmt.Sprintf("组内主机的独立存储口最少为 %d 个（%d Gbps），要求 %d 个独立对端。", fewestCompatiblePorts, rate, minimumPeers)
			en := fmt.Sprintf("The least-equipped host has %d dedicated storage ports at %d Gbps for %d required independent peers.", fewestCompatiblePorts, rate, minimumPeers)
			if fewestCompatiblePorts > 0 {
				zh += " 若项目允许，可将对端下限改为 1。保留双路径要求时，选择支持两个存储口的接法并配置两个可达的交换机对端。"
				en += " Set the minimum to one only if the project allows a single path. For dual paths, select two supported storage ports and two distinct reachable switches."
			} else {
				zh += " 请核对所选型号的端口用途、传输技术和主机接入线速。"
				en += " Review the selected model's port assignments, transport and host link rate."
			}
			detail := storageIssue("SITE_STORAGE_HOST_PORT_MODE", zh+" / "+en, incompatibleGroups, incompatible)
			detail.Required, detail.Available = &minimumPeers, &fewestCompatiblePorts
		}
		if disconnected > 0 {
			storageIssue("SITE_STORAGE_HOST_UNREACHABLE",
				"部分主机无路径到存储阵列或确认的外联，请核对接入和存储交换机互联 / Some hosts cannot reach the array or confirmed handoff; review access and switch interconnects",
				disconnectedGroups, disconnected)
		}
		if plan.AggregateReadGbps != nil || plan.AggregateWriteGbps != nil {
			var providedGbps float64
			if budget != nil {
				providedGbps = float64(budget.fabric.capacityBetween(budget.clients, budget.array)) / bitsPerGb
			}
			for _, demand := range []struct {
				label, labelEn string
				rate           *float32
			}{{"读取", "read", plan.AggregateReadGbps}, {"写入", "write", plan.AggregateWriteGbps}} {
				if demand.rate == nil {
					continue
				}
				group := plan.NetworkGroup
				if value(plan.Source) != "project" || budget == nil || len(budget.array) == 0 {
					i := issue("network", "SITE_STORAGE_CONCURRENT_UNRESOLVED", group+"/"+demand.labelEn,
						fmt.Sprintf("聚合%s目标 %.2f Gbps，需确认存储侧接入容量 / Aggregate %s demand %.2f Gbps; storage-side connectivity needs confirmation", demand.label, *demand.rate, demand.labelEn, *demand.rate), 1)
					i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Required: ptr(int(math.Ceil(float64(*demand.rate))))}
					issues = append(issues, i)
					continue
				}
				i := issue("network", "SITE_STORAGE_CONCURRENT_CUT", group+"/"+demand.labelEn,
					fmt.Sprintf("聚合%s目标 %.2f Gbps，规划网络上界 %.2f Gbps / Aggregate %s demand %.2f Gbps, planned network limit %.2f Gbps",
						demand.label, *demand.rate, providedGbps, demand.labelEn, *demand.rate, providedGbps), 1)
				if float64(*demand.rate) <= providedGbps {
					if missing == 0 {
						i.Code, i.Severity = "SITE_STORAGE_CONCURRENT_CAPACITY", "info"
					} else {
						i.Code = "SITE_STORAGE_CONCURRENT_PARTIAL"
					}
				}
				i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Required: ptr(int(math.Ceil(float64(*demand.rate)))), Available: ptr(int(math.Floor(providedGbps)))}
				issues = append(issues, i)
			}
		}
		if missing > 0 {
			issues = append(issues, issue("network", "SITE_STORAGE_CAPACITY", plan.NetworkGroup, "主机侧已配链路未满足所需带宽或独立对端数 / Host links do not meet the required bandwidth or independent peer count", missing))
		}
	}
	return issues
}

type sitePowerBudget struct{ limit, load float32 }

func bindSitePower(site *c.KickoffSitePlanningConstraints, racks []*rack, nMinusOne bool) {
	if site == nil {
		return
	}
	lookup := map[string]*rack{}
	for _, rack := range racks {
		lookup[rack.input.ResourceKey] = rack
	}
	for _, group := range value(site.FacilityGroups) {
		if group.Kind != "power" || group.AvailableW == nil {
			continue
		}
		limit := *group.AvailableW
		if nMinusOne && group.AvailableAfterFailureW != nil {
			limit = min(limit, *group.AvailableAfterFailureW)
		}
		budget := &sitePowerBudget{limit: limit}
		for _, key := range group.RackKeys {
			if rack := lookup[key]; rack != nil {
				rack.sharedPower = append(rack.sharedPower, budget)
			}
		}
	}
}

func siteFacilityIssues(in c.KickoffInteractiveInput, ds []device) []c.KickoffPlanningIssue {
	var groups []c.KickoffSiteFacilityGroup
	if in.SiteConstraints != nil {
		groups = value(in.SiteConstraints.FacilityGroups)
	}
	byRack := map[string][]device{}
	policy := Policy(in)
	for _, d := range ds {
		if d.rack != "" && (d.parent == "" || d.kind == "rack_scale_system") {
			byRack[d.rack] = append(byRack[d.rack], d)
		}
	}
	cooling := map[string]bool{}
	power := map[string]bool{}
	var issues []c.KickoffPlanningIssue
	for _, group := range groups {
		unknown, load := 0, float32(0)
		for _, key := range group.RackKeys {
			if group.Kind == "liquid_cooling" {
				cooling[key] = true
			}
			if group.Kind == "power" {
				power[key] = true
			}
			for _, d := range byRack[key] {
				if d.power == nil {
					unknown++
				}
				load += value(d.power)
			}
		}
		capacityMissing := group.AvailableW == nil ||
			(group.Kind == "power" && policy.RequireNMinusOne && group.AvailableAfterFailureW == nil)
		if capacityMissing {
			message := "请补充分区可用容量 / Enter the available zone capacity"
			if group.AvailableW != nil {
				message = "请补充供电分区单路失效后的可用容量 / Enter the power zone capacity after a feed failure"
			}
			issues = append(issues, issue("power", "SITE_FACILITY_CAPACITY_UNKNOWN", group.Label, message, 1))
			continue
		}
		// 缺功耗由设备型号缺项统一呈现，同一设备可能同时处于供电和液冷分区。
		if unknown > 0 {
			continue
		}
		if group.Kind == "liquid_cooling" && load > *group.AvailableW {
			issues = append(issues, issue("power", "SITE_COOLING_HEAT_SPLIT_REQUIRED", group.Label, "整柜电功率上界超过冷却容量，需确认液冷与风冷分担 / IT power envelope exceeds cooling capacity; confirm the liquid and air heat split", 1))
		}
	}
	uncovered := 0
	for key := range byRack {
		if !power[key] {
			uncovered++
		}
	}
	if uncovered > 0 {
		message := fmt.Sprintf("%d 个已落位机柜的供电分区总容量待确认 / Zone supply capacity is unconfirmed for %d occupied racks", uncovered, uncovered)
		i := issue("power", "SITE_POWER_ZONE_UNCONFIRMED", "", message, uncovered)
		i.Severity = "info"
		issues = append(issues, i)
	}
	for _, d := range ds {
		if len(cooling) > 0 && d.kind == "rack_scale_system" && d.rack != "" && !cooling[d.rack] &&
			(string(value(d.groupInput.Platform)) == "gb200" || string(value(d.groupInput.Platform)) == "gb300") {
			issues = append(issues, issue("placement", "SITE_COOLING_ZONE_REQUIRED", d.rack, "请确认整柜的液冷接入分区 / Confirm the rack-scale system cooling zone", 1))
		}
	}
	return issues
}

// Use the same medium and shortest distances as cable selection. Only a
// unique documented route contributes confirmed segment demand.
func sitePathIssues(in c.KickoffInteractiveInput, ds []device, pairs []pair, records []c.KickoffPlanningRecord, catalog []cm.CmdbModelRevision) []c.KickoffPlanningIssue {
	paths := value(in.PathSegments)
	if !slices.ContainsFunc(paths, func(p c.KickoffPlanningPath) bool {
		return p.AvailableCables != nil || p.IdentifiedPassiveLossDb != nil
	}) {
		return nil
	}
	devices, rackNodes := map[string]string{}, map[string]string{}
	for _, r := range in.Resources {
		rackNodes[r.ResourceKey] = value(r.PathNode)
	}
	for _, d := range ds {
		devices[d.key] = rackNodes[d.rack]
	}
	selected := map[string]cm.CmdbModelRevision{}
	catalogByID := make(map[string]cm.CmdbModelRevision, len(catalog))
	for _, m := range catalog {
		catalogByID[m.ModelRevisionId.String()] = m
	}
	for _, r := range records {
		if r.Kind == "connection" && r.Item != nil && r.ModelRevisionId != nil {
			selected[r.Item.ItemKey] = catalogByID[r.ModelRevisionId.String()]
		}
	}
	type step struct {
		node string
		path c.KickoffPlanningPath
	}
	graphs := map[string]map[string][]pathEdge{}
	adjacent := map[string]map[string][]step{}
	cache := map[string]map[string]map[string]float32{}
	loads := map[string]int{}
	type routeKey struct{ medium, a, b string }
	type route struct {
		segments []c.KickoffPlanningPath
		exact    bool
	}
	routes := map[routeKey]route{}
	countedAssemblies := map[string]bool{}
	unclear, optical := 0, 0
	for _, e := range pairs {
		a, b := devices[e.a], devices[e.b]
		m, ok := selected[plannedConnectionKey(e)]
		if a == "" || b == "" || a == b || !ok {
			continue
		}
		if e.passive != nil {
			key := e.passive.assemblyKey
			if countedAssemblies[key] {
				continue
			}
			countedAssemblies[key] = true
		}
		medium := cableMedium(str(Ext(m), "cable_construction"))
		if graphs[medium] == nil {
			graphs[medium] = mediumGraph(in, medium)
			adjacent[medium] = map[string][]step{}
			cache[medium] = map[string]map[string]float32{}
			for _, segment := range paths {
				if !pathAllowsMedium(segment, medium) {
					continue
				}
				adjacent[medium][segment.FromNode] = append(adjacent[medium][segment.FromNode], step{segment.ToNode, segment})
				adjacent[medium][segment.ToNode] = append(adjacent[medium][segment.ToNode], step{segment.FromNode, segment})
			}
		}
		key := routeKey{medium, a, b}
		r, cached := routes[key]
		if !cached {
			dist := cache[medium][b]
			if dist == nil {
				dist = distances(graphs[medium], b, "")
				cache[medium][b] = dist
			}
			_, r.exact = dist[a]
			for at := a; at != b && r.exact; {
				var matching []step
				for _, next := range adjacent[medium][at] {
					if d, exists := dist[next.node]; exists && d < dist[at] &&
						abs32(dist[at]-d-next.path.LengthM) < .0001 {
						matching = append(matching, next)
					}
				}
				if len(matching) != 1 {
					r.exact = false
					break
				}
				at = matching[0].node
				r.segments = append(r.segments, matching[0].path)
			}
			routes[key] = r
		}
		if !r.exact {
			unclear++
			continue
		}
		hasPassiveLoss := false
		for _, segment := range r.segments {
			loads[segment.SegmentKey]++
			hasPassiveLoss = hasPassiveLoss || value(segment.IdentifiedPassiveLossDb) > 0
		}
		if medium == "fiber" && hasPassiveLoss {
			optical++
		}
	}
	var issues []c.KickoffPlanningIssue
	for _, p := range paths {
		if p.AvailableCables != nil && loads[p.SegmentKey] > *p.AvailableCables {
			count := loads[p.SegmentKey] - *p.AvailableCables
			issues = append(issues, issue("cable", "SITE_PATH_CAPACITY", p.SegmentKey, "规划连接已超过该段申报容量，请调整布线路径 / Routed connections exceed the segment capacity; revise the path", count))
		}
	}
	if unclear > 0 {
		issues = append(issues, issue("cable", "SITE_PATH_UNCONFIRMED", "routing", "部分连接没有唯一登记路径，路径容量待确认 / Some connections have no unique documented route", unclear))
	}
	if optical > 0 {
		issues = append(issues, issue("cable", "SITE_OPTICAL_LOSS_REVIEW", "optical", "光路存在中间连接损耗，请核对所选模块的端到端光功率预算 / Confirm end-to-end optical power budget for paths with passive loss", optical))
	}
	return issues
}

func abs32(v float32) float32 {
	return max(v, -v)
}

func connectionIntent(eng map[string]string) string {
	if eng["network.site_handoff"] == "true" {
		return "site_handoff"
	}
	return eng["network.purpose"]
}
