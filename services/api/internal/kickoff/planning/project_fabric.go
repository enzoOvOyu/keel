package planning

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// Each chassis and each physical cage is consumed at most once. Breakouts on
// an unconfigured cage are alternatives, never additional native sockets.
type fabricSocket struct {
	port        cm.CmdbPortTemplate
	rate, lanes int
	used        int
	disabled    bool
	mode        cm.CmdbBreakoutMode
}
type fabricChassis struct {
	group                     string
	ordinal                   int
	last, down                cm.CmdbPortTemplate
	upSlots                   []cm.CmdbPortTemplate
	capture                   bool
	revision                  uuid.UUID
	intended, partition, tier string
	sockets                   []fabricSocket
	eligibleUpper             bool
	leafPartitions            []string
	domain                    int
	upBps, downBps, load      int64
	access, uplinks           int
}

func (sw *fabricChassis) allocate(rate int, copper bool, breakout bool) bool {
	if rate <= 0 {
		return false
	}
	for i := range sw.sockets {
		s := &sw.sockets[i]
		if breakout && s.used > 0 && s.rate == rate && s.used < s.lanes && isCopperAccess(s.port) == copper {
			s.used++
			if sw.capture {
				sw.last = breakoutChild(s.port, s.mode, s.used)
			}
			return true
		}
	}
	// A documented channelized mode may serve multiple equal-rate endpoints on one cage.
	for _, useMode := range []bool{true, false} {
		if useMode && !breakout {
			continue
		}
		for i := range sw.sockets {
			s := &sw.sockets[i]
			if s.disabled || s.used != 0 || isCopperAccess(s.port) != copper || !networkPort(s.port, "ethernet") {
				continue
			}
			lanes := 0
			if !useMode && slices.Contains(s.port.SupportedSpeedBps, rate) {
				lanes = 1
			}
			if useMode {
				for _, m := range value(s.port.BreakoutModes) {
					if m.ChildSpeedBps == rate && m.ChildCount > lanes && sw.canDisable(m.RequiresDisabledTemplatePaths) {
						lanes = m.ChildCount
						s.mode = m
					}
				}
			}
			if lanes > 0 {
				if useMode {
					for j := range sw.sockets {
						if slices.Contains(s.mode.RequiresDisabledTemplatePaths, sw.sockets[j].port.TemplatePath) {
							sw.sockets[j].disabled = true
						}
					}
				}
				s.rate, s.lanes, s.used = rate, lanes, 1
				if sw.capture {
					sw.last = s.port
					if useMode {
						sw.last = breakoutChild(s.port, s.mode, 1)
					}
				}
				return true
			}
		}
	}
	return false
}

// A partner removed by an earlier reservation is unavailable for this breakout.
func (sw *fabricChassis) canDisable(paths []string) bool {
	for _, path := range paths {
		if !slices.ContainsFunc(sw.sockets, func(s fabricSocket) bool {
			return s.port.TemplatePath == path && s.used == 0 && !s.disabled
		}) {
			return false
		}
	}
	return true
}

type fabricPortNeed struct {
	accessSide        int
	row               c.KickoffFabricPortDemand
	copper, appliance bool
	floor             int64
}

func ProjectFabric(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, doc *skill.FabricInterpretation, bindings []skill.PartitionBinding) *c.KickoffProjectFabric {
	return projectFabric(in, group, models, doc, bindings, nil, nil)
}

func projectFabric(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, doc *skill.FabricInterpretation, bindings []skill.PartitionBinding, accepted map[fabricDemandKey]c.KickoffFabricPortDemand, trace *fabricTrace) *c.KickoffProjectFabric {
	if doc == nil {
		return nil
	}
	rule := doc.Rule
	attachments := doc.ServiceAttachments()
	serviceBound := len(attachments) > 0
	f := &c.KickoffProjectFabric{ReferenceId: doc.Reference, SourceRevisionId: doc.Source, Page: rule.Page, Partitions: slices.Clone(rule.Partitions), Status: "ready", Pools: []c.KickoffFabricPortPool{}, Demands: []c.KickoffFabricPortDemand{}, Gaps: []string{}}
	if serviceBound {
		// 文档已经给出接入规则；项目用途由 BOM 或工程输入确定。
		bindings = nil
	}
	gaps := map[string]bool{}
	var referenceMembers int
	unitSize, unitName := rule.RacksPerUnit, "柜"
	if rule.NodesPerUnit > 0 {
		unitSize, unitName = rule.NodesPerUnit, "台"
	}
	var needs []fabricPortNeed
	cmxCount := 0
	cmxCapacity, cmxIO := float64(0), float64(0)
	cmxCapacityKnown, cmxIOKnown := true, true
	var switches []fabricChassis
	stock := map[string]int{}
	plans := storagePlans(in.SiteConstraints)
	storage := plans[group]
	product := storage.Intent
	storageActive := storage.Mode != "none" && (product != nil || value(in.IncludeStorage) || slices.ContainsFunc(in.DeviceGroups, func(g c.KickoffInteractiveDeviceGroup) bool {
		return value(g.NetworkGroup) == group && g.Quantity > 0 && (g.Purpose == "storage" || g.AssetType == "storage")
	}))
	if !serviceBound && !storageActive {
		f.Partitions = slices.DeleteFunc(f.Partitions, func(part string) bool { return part == "hps" })
	}
	for _, g := range in.DeviceGroups {
		if value(g.NetworkGroup) != group || g.Quantity < 1 {
			continue
		}
		m := models[value(g.ModelRevisionId)]
		m, _ = planningModel(g, m)
		if g.AssetType == "switch" {
			role := switchGroupRole(g)
			if role != "storage_switch" && role != ManagementSwitchRole {
				continue
			}
			plane := "management"
			if role == "storage_switch" {
				plane = "storage"
			}
			ports := planningSwitchSlots(m, plane)
			var sockets []fabricSocket
			for _, p := range ports {
				if networkPort(p, "ethernet") && speed(p) > 0 {
					sockets = append(sockets, fabricSocket{port: p})
				}
			}
			stock[g.GroupKey] += g.Quantity
			chassis := fabricChassis{group: g.GroupKey, revision: m.ModelRevisionId, intended: plane, eligibleUpper: len(rule.UpperModels)+len(rule.UpperParts) == 0 || slices.Contains(rule.UpperModels, m.ModelId) || slices.ContainsFunc(rule.UpperParts, func(part string) bool { return strings.EqualFold(str(Ext(m), "manufacturer_part_number"), part) }), sockets: sockets}
			if parts := doc.AccessSwitchParts(); parts != nil && !chassis.eligibleUpper {
				chassis.leafPartitions = []string{}
				if allowed, ok := parts[strings.ToUpper(str(Ext(m), "manufacturer_part_number"))]; ok {
					chassis.leafPartitions = allowed
				}
			}
			switches = append(switches, chassis)
			continue
		}
		var selectedPaths map[string]c.KickoffConvergedPortBinding
		providedService := skill.DeclaredConvergedService(g)
		add := func(rev uuid.UUID, prefix string, dev device, count int, purpose, part string, required bool) {
			service := part
			evidence := doc.Evidence
			for _, b := range bindings {
				if b.Group == g.GroupKey && b.Purpose == purpose {
					part, service, evidence = b.Partition, b.Service, b.Evidence
					break
				}
			}
			if serviceBound && dev.kind != "compute_tray" {
				service = providedService
			}
			slots := trayAccessSlots(dev, purpose, "dedicated")
			if rule.NodesPerUnit > 0 && part == "compute_inband" && usesGPUFabric(dev.kind, dev.role) && purpose == "management" {
				slots = Slots(dev.model, "storage_inband_capable")
			}
			if selectedPaths != nil {
				slots = slices.DeleteFunc(slots, func(p cm.CmdbPortTemplate) bool { _, ok := selectedPaths[p.TemplatePath]; return !ok })
				for path := range selectedPaths {
					if !slices.ContainsFunc(slots, func(p cm.CmdbPortTemplate) bool { return p.TemplatePath == path }) {
						gaps[fmt.Sprintf("%s · %s 不在型号的 %s 端口范围", g.GroupKey, path, purpose)] = true
					}
				}
			}
			dual := rule.DualHomedNodeGbps > 0 && purpose == "management" && (part == "compute_inband" || part == "control")
			spec := attachments[service]
			if dual {
				spec.LinkGbps, spec.LinksPerChassis, spec.Page = rule.DualHomedNodeGbps, 2, rule.Page
				// A management node may have separate LOM ports alongside its high-speed DPU.
				if !usesGPUFabric(dev.kind, dev.role) && selectedPaths == nil {
					slots = append(slices.Clone(slots), Slots(dev.model, "storage_inband_capable")...)
					seen := map[string]bool{}
					slots = slices.DeleteFunc(slots, func(p cm.CmdbPortTemplate) bool {
						duplicate := seen[p.TemplatePath]
						seen[p.TemplatePath] = true
						return duplicate
					})
				}
			}
			if service == "cmx" && spec.GPUPerRack > 0 {
				cmxCount += count
			}
			if spec.LinksPerChassis > 0 {
				rate := spec.LinkGbps * 1_000_000_000
				slots = slices.DeleteFunc(slots, func(p cm.CmdbPortTemplate) bool {
					return !networkPort(p, "ethernet") || !slices.Contains(p.SupportedSpeedBps, rate)
				})
				if len(slots) != spec.LinksPerChassis {
					if service == "cmx" {
						cmxCapacityKnown = false
						cmxIOKnown = false
					}
					gaps[fmt.Sprintf("%s · %s 参考机箱需 %d × %dG 前端口，所选配置匹配 %d 个（第 %d 页）", g.GroupKey, service, spec.LinksPerChassis, spec.LinkGbps, len(slots), spec.Page)] = true
					return
				}
			}
			if service == "cmx" && spec.GPUPerRack > 0 {
				tb, io := number(Ext(dev.model), "cmx_usable_tb"), number(Ext(dev.model), "cmx_sustained_io_gbps")
				cmxCapacityKnown = cmxCapacityKnown && tb > 0
				cmxIOKnown = cmxIOKnown && io > 0
				cmxCapacity += float64(tb) * float64(count)
				cmxIO += float64(io) * float64(count)
			}
			added := 0
			appliance := storageAppliance(dev) || (serviceBound && service == "hps")
			for _, p := range slots {
				if !networkPort(p, "ethernet") {
					continue
				}
				r := speed(p)
				if spec.LinkGbps > 0 {
					r = spec.LinkGbps * 1_000_000_000
				}
				if purpose == "storage" && part == "hps" && product != nil {
					if v := storageSideRate(product, appliance); v > 0 {
						r = v * 1000000000
						if !slices.Contains(p.SupportedSpeedBps, r) {
							gaps[fmt.Sprintf("%s · %s %dG 超出型号端口能力", g.GroupKey, p.TemplatePath, v)] = true
							continue
						}
					}
				}
				if r < 1 {
					gaps[fmt.Sprintf("%s · %s 端口速率未登记", g.GroupKey, p.TemplatePath)] = true
					continue
				}
				row := c.KickoffFabricPortDemand{Service: service, EvidenceId: &evidence, GroupKey: g.GroupKey, ModelRevisionId: rev, Partition: part, PortPath: prefix + p.TemplatePath, Count: count, SpeedBps: int64(r)}
				if binding, ok := selectedPaths[p.TemplatePath]; ok {
					row.Accesses = binding.Accesses
				}
				if bound, ok := accepted[fabricDemandKey{g.GroupKey, row.PortPath, rev}]; ok && (!serviceBound || bound.Service == row.Service && bound.Partition == row.Partition) {
					row.Partition, row.Service, row.EvidenceId = bound.Partition, bound.Service, bound.EvidenceId
				}
				side := 0
				if dual {
					side = added
				}
				needs = append(needs, fabricPortNeed{accessSide: side, row: row, copper: isCopperAccess(p), appliance: appliance, floor: int64(r)})
				added++
			}
			if required && added == 0 {
				gaps[fmt.Sprintf("%s · %s 缺少适用的 %s 接口", g.GroupKey, prefix, purpose)] = true
			}
		}
		if g.AssetType == "rack_scale_system" {
			matches := doc.Model == m.ModelRevisionId || slices.ContainsFunc(skill.MatchingHardwareReferences(m.ModelId, m.VariantId, g.AssetType, 1, "roce"), func(reference c.KickoffComputeArchitectureChoice) bool {
				return reference.Reference.ReferenceId == doc.Reference
			})
			if !matches {
				continue
			}
			referenceMembers += g.Quantity
			for _, a := range value(m.AssemblyTemplates) {
				if a.AssetType != "compute_tray" || a.Quantity < 1 {
					continue
				}
				member := assemblyMemberModel(m, a, models)
				mg := g
				mg.StorageBondPorts = memberStorageBondPorts(g, a)
				d := device{kind: string(a.AssetType), referenceModelID: m.ModelId, model: member, groupInput: mg}
				add(member.ModelRevisionId, a.TemplatePath+"/", d, g.Quantity*a.Quantity, "management", "compute_inband", true)
				if !serviceBound && storageActive {
					add(member.ModelRevisionId, a.TemplatePath+"/", d, g.Quantity*a.Quantity, "storage", "hps", true)
				}
			}
		} else {
			d := device{kind: g.AssetType, role: hostPlanningRole(g), model: m, groupInput: g}
			if rule.NodesPerUnit > 0 && usesGPUFabric(d.kind, d.role) {
				if !slices.ContainsFunc(skill.MatchingHardwareReferences(m.ModelId, m.VariantId, g.AssetType, 1, "roce"), func(choice c.KickoffComputeArchitectureChoice) bool {
					return choice.Reference.ReferenceId == doc.Reference
				}) {
					continue
				}
				referenceMembers += g.Quantity
				// The two BF3 ports are shared north–south exits. HPS uses
				// the existing upper layer, not a duplicate server port.
				add(m.ModelRevisionId, "", d, g.Quantity, "management", "compute_inband", true)
				continue
			}
			if serviceBound {
				if g.AssetType != "server" && !storageAppliance(d) && g.AssetType != "management_server" {
					continue
				}
				if storageBackendOnly(d, trayAccessSlots(d, "storage", "dedicated")) {
					continue
				}
				if len(value(g.ConvergedPorts)) > 0 {
					byService := map[string]map[string]c.KickoffConvergedPortBinding{}
					seen := map[string]bool{}
					for _, binding := range value(g.ConvergedPorts) {
						key := string(binding.Service)
						if seen[binding.PortPath] {
							gaps[fmt.Sprintf("%s · %s 有重复物理接入", g.GroupKey, binding.PortPath)] = true
							continue
						}
						seen[binding.PortPath] = true
						if _, ok := attachments[key]; !ok {
							gaps[fmt.Sprintf("%s · 未匹配服务 %s", g.GroupKey, key)] = true
							continue
						}
						if byService[key] == nil {
							byService[key] = map[string]c.KickoffConvergedPortBinding{}
						}
						byService[key][binding.PortPath] = binding
					}
					for _, key := range slices.Sorted(maps.Keys(byService)) {
						providedService, selectedPaths = key, byService[key]
						a := attachments[key]
						add(m.ModelRevisionId, "", d, g.Quantity, a.Purpose, a.Partition, true)
					}
					continue
				}
				service := providedService
				if service == "" {
					gaps[fmt.Sprintf("%s · 请在设备需求确认融合网用途", g.GroupKey)] = true
					continue
				}
				attachment, ok := attachments[service]
				if !ok {
					gaps[fmt.Sprintf("%s · 文档没有该用途的接入规则：%s", g.GroupKey, service)] = true
					continue
				}
				add(m.ModelRevisionId, "", d, g.Quantity, attachment.Purpose, attachment.Partition, true)
				continue
			}
			if storageAppliance(d) {
				if storageActive && !storageBackendOnly(d, trayAccessSlots(d, "storage", "dedicated")) {
					add(m.ModelRevisionId, "", d, g.Quantity, "storage", "hps", true)
				}
			} else {
				part := "compute_inband"
				if g.Purpose == "management" {
					part = "control"
				}
				add(m.ModelRevisionId, "", d, g.Quantity, "management", part, true)
				if product != nil {
					add(m.ModelRevisionId, "", d, g.Quantity, "storage", "hps", false)
				}
			}
		}
	}
	if referenceMembers == 0 {
		return nil
	}
	f.Units = (referenceMembers + unitSize - 1) / unitSize
	if cmxCount > 0 {
		spec := attachments["cmx"]
		if spec.MaxChassisPerUnit > 0 && cmxCount > f.Units*spec.MaxChassisPerUnit {
			gaps[fmt.Sprintf("CMX · %d 个机箱超出 %d SU 可容纳的 %d 个机箱", cmxCount, f.Units, f.Units*spec.MaxChassisPerUnit)] = true
		}
		gpu := int64(referenceMembers) * int64(spec.GPUPerRack)
		f.CmxRequiredUsableTb = ptr(gpu * int64(spec.UsableTBPerGPU))
		f.CmxRequiredIoGbps = ptr(gpu * int64(spec.SustainedGbpsPerGPU))
		if cmxCapacityKnown {
			f.CmxConfirmedUsableTb = &cmxCapacity
		}
		if cmxIOKnown {
			f.CmxConfirmedIoGbps = &cmxIO
		}
		if !cmxCapacityKnown || !cmxIOKnown {
			gaps["CMX · 所选型号缺可用容量或持续 I/O 的规格，不能用以太网线速代替"] = true
		}
		if cmxCapacityKnown && cmxCapacity < float64(*f.CmxRequiredUsableTb) {
			gaps["CMX · 总可用容量低于项目 GPU 数对应的需求"] = true
		}
		if cmxIOKnown && cmxIO < float64(*f.CmxRequiredIoGbps) {
			gaps["CMX · 总持续 I/O 低于项目 GPU 数对应的需求"] = true
		}
	}
	activeServices := map[string]bool{}
	for _, n := range needs {
		activeServices[n.row.Service] = true
	}
	for i := range needs {
		n := &needs[i]
		if (serviceBound || rule.NodesPerUnit > 0) && n.row.Service == "compute_inband" {
			var accesses []c.KickoffConvergedService
			if serviceBound && activeServices["cmx"] {
				accesses = append(accesses, c.KickoffConvergedService("cmx"))
			}
			// HGX DPU 接入是到 HPS 的客户端路径，即使阵列在独立的 HPS Leaf 上。
			if activeServices["hps"] {
				accesses = append(accesses, c.KickoffConvergedService("hps"))
			}
			if len(accesses) > 0 {
				n.row.Accesses = &accesses
			}
		}
	}
	for _, n := range needs {
		f.Demands = append(f.Demands, n.row)
	}
	if serviceBound {
		f.Partitions = slices.DeleteFunc(f.Partitions, func(part string) bool {
			return !slices.ContainsFunc(f.Demands, func(row c.KickoffFabricPortDemand) bool { return row.Partition == part })
		})
	}
	i := slices.IndexFunc(rule.Bands, func(b skill.ConvergedBand) bool {
		return (rule.NodesPerUnit > 0 || referenceMembers >= unitSize) && f.Units >= b.Min && f.Units <= b.Max
	})
	if i < 0 {
		f.Status = "outside_reference"
		gaps[fmt.Sprintf("%d %s不在融合网参考范围 %d–%d %s 内", referenceMembers, unitName, rule.Bands[0].Min*unitSize, rule.Bands[len(rule.Bands)-1].Max*unitSize, unitName)] = true
		f.Gaps = slices.Sorted(maps.Keys(gaps))
		return f
	}
	band := rule.Bands[i]
	f.TierCount, f.TopGroups, f.SharedTier = band.Tiers, band.Groups, band.Shared
	// The storage fabric connects clients to the appliance front end. Its
	// aggregate one-way demand is bounded by the smaller side, or by the
	// explicitly requested read/write target. Back-end replication is separate.
	var client, front int64
	for _, n := range needs {
		if (rule.NodesPerUnit > 0 || serviceBound) && n.row.Service == "compute_inband" {
			client += n.row.SpeedBps * int64(n.row.Count)
		}
		if n.row.Partition != "hps" && slices.Contains(value(n.row.Accesses), c.KickoffConvergedService("hps")) && n.row.Service != "compute_inband" {
			client += n.row.SpeedBps * int64(n.row.Count)
		}
		if n.row.Partition == "hps" {
			if n.appliance {
				front += n.row.SpeedBps * int64(n.row.Count)
			} else {
				client += n.row.SpeedBps * int64(n.row.Count)
			}
		}
	}
	storageTarget := min(client, front)
	if requested := max(value(storage.AggregateReadGbps), value(storage.AggregateWriteGbps)); requested > 0 {
		storageTarget = int64(float64(requested) * 1e9)
		if storageTarget > min(client, front) {
			gaps[fmt.Sprintf("HPS · 项目要求 %.1f Gb/s，已登记两端最多 %.1f Gb/s", requested, float64(min(client, front))/1e9)] = true
		}
	}

	// A BF4 carries several services on the same physical attachment. Compare the sum of
	// explicit sustained requirements to those shared ports, once per direction.
	explicitStorage := float64(max(value(storage.AggregateReadGbps), value(storage.AggregateWriteGbps)))
	if serviceBound && cmxCount > 0 && f.CmxRequiredIoGbps != nil {
		shared := int64(0)
		for _, n := range needs {
			if n.row.Service == "compute_inband" {
				shared += n.row.SpeedBps * int64(n.row.Count)
			}
		}
		required := float64(*f.CmxRequiredIoGbps) + explicitStorage
		if required > float64(shared)/1e9 {
			gaps[fmt.Sprintf("计算带内 · CMX 与 HPS 单向需求 %.1f Gb/s，BF4 接入口合计 %.1f Gb/s", required, float64(shared)/1e9)] = true
		}
	}
	for i := range needs {
		n := &needs[i]
		if n.row.Partition == "hps" && storageTarget > 0 {
			total := client
			if n.appliance {
				total = front
			}
			if total > storageTarget {
				n.floor = int64(math.Ceil(float64(n.row.SpeedBps) * float64(storageTarget) / float64(total)))
			}
		}
	}
	if trace == nil && serviceBound {
		trace = &fabricTrace{pending: map[fabricCircuit][]fabricTail{}}
	}
	tree := fabricTree{trace: trace, models: switches, stock: stock, used: map[string]int{}, gaps: gaps}
	if serviceBound {
		tree.peers = map[string][]c.KickoffFabricPeer{}
		tree.reserved = map[string]map[string]bool{}
		for _, handoff := range value(value(in.SiteConstraints).ExternalLinks) {
			for _, end := range []c.KickoffSiteEndpoint{handoff.Local, value(handoff.Remote)} {
				if end.Device == "" || end.Port == "" {
					continue
				}
				if tree.reserved[end.Device] == nil {
					tree.reserved[end.Device] = map[string]bool{}
				}
				tree.reserved[end.Device][end.Port] = true
			}
		}
	}
	tree.build(band, f.Partitions, needs)
	if trace != nil {
		if missing := trace.disconnectedHPS(f.Demands); missing > 0 {
			gaps[fmt.Sprintf("有 %d 个已分配的客户端口没有经过融合网交换机到达本项目 HPS 端点", missing)] = true
		}
	}
	for i := range f.Demands {
		row := &f.Demands[i]
		if peers := tree.peers[row.GroupKey+"/"+row.PortPath]; len(peers) > 0 {
			row.Peers = &peers
		}
	}
	remaining := maps.Clone(stock)
	for _, s := range tree.placed {
		i := slices.IndexFunc(f.Pools, func(p c.KickoffFabricPortPool) bool {
			return p.GroupKey == s.group && p.Partition == s.partition && p.Tier == s.tier && value(p.CoreGroup) == s.domain
		})
		if i < 0 {
			i = len(f.Pools)
			pool := c.KickoffFabricPortPool{GroupKey: s.group, ModelRevisionId: s.revision, Partition: s.partition, Tier: s.tier}
			if s.domain > 0 {
				pool.CoreGroup = ptr(s.domain)
			}
			f.Pools = append(f.Pools, pool)
		}
		p := &f.Pools[i]
		p.Switches++
		p.AccessPorts += s.access
		p.Uplinks += s.uplinks
		p.DownlinkBps += s.downBps
		p.UplinkBps += s.upBps
		if remaining[s.group] > 0 {
			remaining[s.group]--
		} else {
			p.AdditionalSwitches++
		}
	}
	incompatible := len(gaps) > 0
	for key, n := range tree.used {
		if n > stock[key] {
			gaps[fmt.Sprintf("%s · 本期 BOM %d 台，端口与上联预算需 %d 台，差 %d 台", key, stock[key], n, n-stock[key])] = true
		}
	}
	if len(gaps) > 0 {
		f.Gaps = slices.Sorted(maps.Keys(gaps))
		f.Status = "additional_equipment"
		if incompatible || slices.ContainsFunc(value(value(in.SiteConstraints).NetworkRequirements), func(req c.KickoffSiteNetworkRequirement) bool {
			return req.NetworkGroup == group && (req.Plane == "management" || req.Plane == "storage") && value(req.ExistingSwitchesOnly)
		}) {
			f.Status = "insufficient"
		}
	}
	return f
}
