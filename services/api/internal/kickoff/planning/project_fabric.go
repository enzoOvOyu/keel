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
			if s.used != 0 || isCopperAccess(s.port) != copper || !networkPort(s.port, "ethernet") {
				continue
			}
			lanes := 0
			if !useMode && slices.Contains(s.port.SupportedSpeedBps, rate) {
				lanes = 1
			}
			if useMode {
				for _, m := range value(s.port.BreakoutModes) {
					if m.ChildSpeedBps == rate && len(m.RequiresDisabledTemplatePaths) == 0 {
						if m.ChildCount > lanes {
							lanes = m.ChildCount
							s.mode = m
						}
					}
				}
			}
			if lanes > 0 {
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

type fabricPortNeed struct {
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
			switches = append(switches, fabricChassis{group: g.GroupKey, revision: m.ModelRevisionId, intended: plane, eligibleUpper: len(rule.UpperModels)+len(rule.UpperParts) == 0 || slices.Contains(rule.UpperModels, m.ModelId) || slices.ContainsFunc(rule.UpperParts, func(part string) bool { return strings.EqualFold(str(Ext(m), "manufacturer_part_number"), part) }), sockets: sockets})
			continue
		}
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
				service = skill.DeclaredConvergedService(g)
			}
			slots := trayAccessSlots(dev, purpose, "dedicated")
			if rule.NodesPerUnit > 0 && part == "compute_inband" && usesGPUFabric(dev.kind, dev.role) && purpose == "management" {
				slots = Slots(dev.model, "storage_inband_capable")
			}
			spec := attachments[service]
			if spec.LinksPerChassis > 0 {
				rate := spec.LinkGbps * 1_000_000_000
				slots = slices.DeleteFunc(slots, func(p cm.CmdbPortTemplate) bool {
					return !networkPort(p, "ethernet") || !slices.Contains(p.SupportedSpeedBps, rate)
				})
				if len(slots) != spec.LinksPerChassis {
					gaps[fmt.Sprintf("%s · CMX 参考机箱需 %d × %dG 前端口，所选配置匹配 %d 个（第 %d 页）", g.GroupKey, spec.LinksPerChassis, spec.LinkGbps, len(slots), spec.Page)] = true
					return
				}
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
				if bound, ok := accepted[fabricDemandKey{g.GroupKey, row.PortPath, rev}]; ok && (!serviceBound || bound.Service == row.Service && bound.Partition == row.Partition) {
					row.Partition, row.Service, row.EvidenceId = bound.Partition, bound.Service, bound.EvidenceId
				}
				needs = append(needs, fabricPortNeed{row: row, copper: isCopperAccess(p), appliance: appliance, floor: int64(r)})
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
				service := skill.DeclaredConvergedService(g)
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
		f.Gaps = []string{fmt.Sprintf("%d %s超出本参考的融合网适用范围（最多 %d %s）", referenceMembers, unitName, rule.Bands[len(rule.Bands)-1].Max*unitSize, unitName)}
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
		if storageTarget > min(client, front) && client > 0 && front > 0 {
			gaps[fmt.Sprintf("HPS · 项目要求 %.1f Gb/s，已登记两端最多 %.1f Gb/s", requested, float64(min(client, front))/1e9)] = true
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
	tree := fabricTree{trace: trace, models: switches, stock: stock, used: map[string]int{}, gaps: gaps}
	tree.build(band, f.Partitions, needs)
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
