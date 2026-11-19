package planning

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func networkRole(role string) string {
	switch role {
	case "compute_leaf":
		return "leaf"
	case "compute_spine":
		return "spine"
	}
	return role
}
func networkPort(p cm.CmdbPortTemplate, technology string) bool {
	return p.PortKind != "infiniband" && technology != "infiniband" || p.PortKind != "ethernet" && technology == "infiniband"
}

// Existing project input selects one compute mode. Conflicting recommendations
// leave compute unresolved while independent planes can still be generated.
func planningPatterns(ids []string) ([]string, bool) {
	var patterns []string
	compute := ""
	conflict := false
	for _, id := range ids {
		switch id {
		case "roce-rail-leaf-spine", "ib-rail-leaf-spine", "ethernet-dual-plane":
			if compute != "" && compute != id {
				conflict = true
			}
			compute = id
		default:
			if !slices.Contains(patterns, id) {
				patterns = append(patterns, id)
			}
		}
	}
	if !conflict && compute != "" {
		patterns = append(patterns, compute)
	}
	sort.Strings(patterns)
	return patterns, conflict
}

const ManagementSwitchRole = skill.HostManagementRole

func isCopperAccess(p cm.CmdbPortTemplate) bool { return strings.EqualFold(value(p.Connector), "RJ45") }

func isManagementPlane(plane string) bool { return plane == "management" || plane == "oob" }

func oobEndpoint(kind, role string) bool {
	return kind != "rack_scale_system" && (kind != "switch" || role != "oob_switch")
}

// Each finite pattern creates a demand, not a wiring of every spare port. A rail
// uplink carries at least the sum of its planned downlink capabilities (1:1 pattern).
// These are planned pairings, never installed hardware or configured throughput.
func network(ds []device, p c.KickoffEngineeringProposal, routes ...placementRouting) ([]pair, []c.KickoffPlanningIssue) {
	out, issues := []pair{}, []c.KickoffPlanningIssue{}
	used := map[string]bool{}
	planned := map[string]bool{}
	patterns, conflict := planningPatterns(p.PatternIds)
	managementGroups := map[string]bool{}
	oobAssemblyUplinks := map[string]bool{}
	for _, d := range ds {
		if d.kind == "switch" && d.role == ManagementSwitchRole {
			managementGroups[value(d.groupInput.NetworkGroup)] = true
		}
		if d.kind == "switch" && d.parent != "" && hasAssemblyPurpose(d.externalPurposes, "oob") && len(Slots(d.model, "all")) > 0 {
			oobAssemblyUplinks[d.parent] = true
		}
	}
	if slices.Contains(patterns, "oob-fanout") {
		for _, d := range ds {
			if d.kind == "rack_scale_system" && !oobAssemblyUplinks[d.key] {
				issues = append(issues, issue("network", "ASSEMBLY_OOB_UPLINK_UNKNOWN", d.key, "整柜型号未登记带外管理交换机的外联端口，未生成整柜带外上联 / Rack-scale model has no declared external OOB switch port", 1))
			}
		}
	}
	if len(managementGroups) > 0 && !slices.Contains(patterns, skill.HostManagementPattern) {
		patterns = append(patterns, skill.HostManagementPattern)
	}
	p.PatternIds = patterns
	if conflict {
		issues = append(issues, issue("network", "COMPUTE_PATTERN_CONFLICT", "compute", "计算网候选架构冲突，请选择一种计算网模式；其他网络仍可生成 / Choose a compute pattern; independent networks remain available", 1))
	}
	oobReference := skill.ReferenceUplink(p)
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].key < ds[j].key })
	for _, id := range p.PatternIds {
		plane, technology, rail, dual := "compute", "ethernet", false, false
		switch id {
		case "roce-rail-leaf-spine":
			rail = true
		case "ib-rail-leaf-spine":
			rail = true
			technology = "infiniband"
		case "ethernet-dual-plane":
			dual = true
		case "oob-fanout":
			plane = "oob"
		case "storage-fanout":
			plane = "storage"
		case skill.HostManagementPattern:
			plane = "management"
		case "nvlink-internal":
			issues = append(issues, issue("contract", "NVL72_CONTRACT_GAP", "nvlink", "已展开整柜组成；尚无厂内 NVLink 精确端接模板，内部连接不计入现场线缆 / Assembly expanded; factory NVLink pairings are not field cable demands", 1))
			continue
		default:
			continue
		}
		if planned[plane] {
			issues = append(issues, issue("network", "OVERLAPPING_NETWORK_PATTERN", plane, "同一平面存在重叠模式，保留首个模式，未重复占用端口 / Overlapping pattern not expanded twice", 1))
			continue
		}
		planned[plane] = true
		groups := map[string]bool{}
		for _, d := range ds {
			if d.kind != "rack_scale_system" && (d.kind != "switch" || plane == "oob") {
				groups[value(d.groupInput.NetworkGroup)] = true
			}
		}
		groupKeys := []string{}
		for g := range groups {
			groupKeys = append(groupKeys, g)
		}
		sort.Strings(groupKeys)
		for _, group := range groupKeys {
			groupTechnology := technology
			if plane == "management" && !managementGroups[group] {
				continue
			}
			leaves, spines, endpoints := []device{}, []device{}, []device{}
			var oobAggregation []device
			var reference *skill.WiringProfile
			var referenceConflict bool
			var unmatchedPlatform bool
			ports := map[string][]cm.CmdbPortTemplate{}
			rails := 1
			for _, d := range ds {
				if value(d.groupInput.NetworkGroup) != group {
					continue
				}
				if d.parent != "" && d.kind != "rack_scale_system" && !hasAssemblyPurpose(d.externalPurposes, plane) {
					continue
				}
				role := networkRole(d.role)
				if plane == "oob" && role == OOBUplinkRole {
					oobAggregation = append(oobAggregation, d)
				}
				target := d.kind == "switch" && (plane == "compute" && role == "leaf" || plane == "oob" && role == "oob_switch" || plane == "storage" && role == "storage_switch" || plane == "management" && role == ManagementSwitchRole)
				if target {
					leaves = append(leaves, d)
					ports[d.key] = switchSlots(d.model, plane)
					if plane == "management" {
						ports[d.key] = slices.DeleteFunc(Slots(d.model, "all"), func(p cm.CmdbPortTemplate) bool {
							return isManagementPath(strings.ToLower(p.TemplatePath)) || p.PortKind == "infiniband"
						})
					}
					continue
				}
				if plane == "compute" && d.kind == "switch" && role == "spine" {
					spines = append(spines, d)
					ports[d.key] = switchSlots(d.model, plane)
					continue
				}
				if d.kind == "rack_scale_system" || plane == "oob" && !oobEndpoint(d.kind, role) {
					continue
				}
				// Network switches also need BMC/management connections; never connect an OOB switch to itself.
				if d.kind == "switch" && plane != "oob" {
					continue
				}
				if plane == "compute" && (d.role == "management_server" || d.role == "storage_server" || d.kind == "storage") {
					continue
				}
				endpoints = append(endpoints, d)
				ports[d.key] = endpointSlots(d.model, plane, d.kind == "switch")
				if plane == "compute" {
					rails = max(rails, len(ports[d.key]))
					platform := string(value(d.groupInput.Platform))
					rule := skill.ReferenceWiring(p, platform)
					switch {
					case rule == nil:
						unmatchedPlatform = unmatchedPlatform || platform != ""
					case reference != nil && reference != rule:
						referenceConflict = true
					default:
						reference = rule
					}
				}
			}
			if plane == "storage" {
				var ib, ethernet bool
				for _, leaf := range leaves {
					for _, port := range ports[leaf.key] {
						ib = ib || port.PortKind == "infiniband"
						ethernet = ethernet || port.PortKind == "ethernet"
					}
				}
				if ib && ethernet {
					issues = append(issues, issue("network", "STORAGE_TECHNOLOGY_CONFLICT", group, "存储组包含 Ethernet 和 InfiniBand 接入，请按技术拆分网络组 / Separate Ethernet and InfiniBand storage access into network groups", 1))
					continue
				}
				if ib {
					groupTechnology = "infiniband"
				}
			}
			if referenceConflict || reference != nil && unmatchedPlatform {
				issues = append(issues, issue("network", "COMPUTE_REFERENCE_SCOPE_CONFLICT", group, "计算设备组包含不同参考规则的设备，请按架构划分网络组 / Separate incompatible compute reference rules into network groups", 1))
				continue
			}
			structured := reference != nil
			planes, referenceNodes := 1, 0
			if dual {
				planes = 2
			}
			unitByDevice := map[string]int{}
			if structured {
				for _, switchDevice := range append(append([]device{}, leaves...), spines...) {
					ports[switchDevice.key] = referenceSwitchPorts(reference, switchDevice.model, ports[switchDevice.key])
				}
				for _, d := range endpoints {
					if reference.Supports(string(value(d.groupInput.Platform))) {
						if reference.SUSize > 0 {
							unitByDevice[d.key] = referenceNodes / reference.SUSize
						}
						referenceNodes++
					}
				}
			}
			if structured {
				refSize := false
				for _, size := range reference.ReferenceSizes {
					refSize = refSize || referenceNodes == size
				}
				if !refSize {
					issues = append(issues, issue("network", "REFERENCE_SCALE_ADAPTED", group, "当前规模按参考规则和实际端口容量重算 / Project scale sized from reference rules and available ports", referenceNodes))
				}
				if dual && len(reference.PortRails) > 0 {
					issues = append(issues, issue("network", "REFERENCE_DUAL_PLANE_ADAPTED", group, "每台服务器的 8 条独立计算链路按 4+4 分到两个平面 / Eight independent server links assigned 4+4 to separate planes", referenceNodes))
				}
				if reference.SUSize > 0 {
					issues = append(issues, issue("network", "REFERENCE_IB_UFM_UNPLANNED", group, "已规划计算端接和 SU 上联；UFM 连接需按实际管理节点另行确认 / Compute and SU uplinks planned; UFM needs its actual management endpoints", 1))
				}
			} else if plane == "compute" && p.ReferenceId != "" {
				issues = append(issues, issue("network", "REFERENCE_PORT_RULE_UNAVAILABLE", group, "当前参考未提供适用的逐端口规则；以下是按目录容量生成的项目规划 / No applicable reference wiring rules; project plan uses catalog capacity", 1))
			}
			if plane == "management" {
				hasEndpoints := slices.ContainsFunc(endpoints, func(d device) bool { return len(ports[d.key]) > 0 })
				if !hasEndpoints {
					issues = append(issues, issue("network", "HOST_MANAGEMENT_PORT_UNKNOWN", group, "当前网络组无已登记主机管理端口 / No declared host management ports in this network group", 1))
				}
			}
			missing := 0
			unmapped := 0
			leafLoad := map[string]int64{}
			availableBandwidth := make(map[string]int64, len(leaves))
			if (rail || dual) && len(spines) > 0 {
				for _, leaf := range leaves {
					for _, p := range ports[leaf.key] {
						if !used[leaf.key+"/"+p.Name] && networkPort(p, groupTechnology) {
							availableBandwidth[leaf.key] += int64(speed(p))
						}
					}
				}
			}
			leafStart := map[string]int{}
			portStart := map[string]int{}
			order := make([]int, len(leaves))
			for i := range order {
				order[i] = i
			}
			add := func(a, b device, ap, bp cm.CmdbPortTemplate) bool {
				ak, bk := a.key+"/"+ap.Name, b.key+"/"+bp.Name
				if used[ak] || used[bk] || !networkPort(ap, groupTechnology) || !networkPort(bp, groupTechnology) || !compatible(ap, bp) {
					return false
				}
				used[ak] = true
				used[bk] = true
				purpose := ""
				if id == "roce-rail-leaf-spine" {
					purpose = "roce"
				}
				out = append(out, pair{purpose: purpose, a: a.key, b: b.key, pa: ap.Name, pb: bp.Name, ap: ap, bp: bp, plane: plane, technology: groupTechnology, group: group})
				return true
			}
			for _, d := range endpoints {
				eps := ports[d.key]
				if len(eps) == 0 {
					if plane == "oob" {
						issues = append(issues, issue("network", "OOB_MANAGEMENT_PORT_UNKNOWN", d.key, "型号未登记可用于带外接入的管理口 / No OOB management port is registered in the model", 1))
					} else if plane != "management" {
						missing++
					}
					continue
				}
				if len(routes) > 0 {
					clear(leafStart)
					scores := make([][]float32, len(leaves))
					for i, leaf := range leaves {
						scores[i] = routes[0](d, leaf)
					}
					sort.Slice(order, func(i, j int) bool {
						a, b := order[i], order[j]
						if lexLess(scores[a], scores[b]) {
							return true
						}
						if lexLess(scores[b], scores[a]) {
							return false
						}
						return leaves[a].key < leaves[b].key
					})
				}
				for pn, ap := range eps {
					if speed(ap) == 0 {
						issues = append(issues, issue("network", "ENDPOINT_SPEED_UNKNOWN", d.key+"/"+ap.Name, "型号未登记端口速率，保留待配需求 / Model port speed is unknown; endpoint remains pending", 1))
						continue
					}
					if used[d.key+"/"+ap.Name] {
						continue
					}
					found := false
					slot := railAssignment{plane: pn % 2}
					if structured {
						var mapped bool
						slot, mapped = referenceRail(reference, ap, dual)
						if !mapped || !reference.Supports(string(value(d.groupInput.Platform))) {
							unmapped++
							continue
						}
					}
					bucket := pn % rails
					if structured {
						bucket = (unitByDevice[d.key]*len(reference.RailGroups)+slot.group)*planes + slot.plane
					}
					capacityKey := fmt.Sprintf("%d|%s|%v|%t", bucket, ap.PortKind, ap.SupportedSpeedBps, isCopperAccess(ap))
					for oi := leafStart[capacityKey]; oi < len(order); oi++ {
						li := order[oi]
						leaf := leaves[li]
						if rail && !structured && li%rails != pn%rails {
							continue
						}
						if dual && li%2 != slot.plane {
							continue
						}
						if structured {
							leafBucket := li
							if reference.SUSize == 0 {
								leafBucket %= len(reference.RailGroups) * planes
							}
							if leafBucket != bucket {
								continue
							}
						}
						portKey := capacityKey + "|" + leaf.key
						for pi := portStart[portKey]; pi < len(ports[leaf.key]); pi++ {
							bp := ports[leaf.key][pi]
							portStart[portKey] = pi
							if used[leaf.key+"/"+bp.Name] || !networkPort(bp, groupTechnology) || !compatible(ap, bp) ||
								isManagementPlane(plane) && isCopperAccess(ap) != isCopperAccess(bp) {
								continue
							}
							if (rail || dual) && len(spines) > 0 &&
								availableBandwidth[leaf.key]-int64(speed(bp)) < leafLoad[leaf.key]+int64(commonSpeed(ap, bp)) {
								continue
							}
							if add(d, leaf, ap, bp) {
								if structured {
									if dual {
										out[len(out)-1].planningPlane = planeLabel(slot.plane)
									}
									out[len(out)-1].rail = slot.label
									if reference.SUSize > 0 {
										out[len(out)-1].planningUnit = strconv.Itoa(unitByDevice[d.key] + 1)
									}
								}
								leafLoad[leaf.key] += int64(commonSpeed(ap, bp))
								availableBandwidth[leaf.key] -= int64(speed(bp))
								found = true
								break
							}
						}
						if found {
							leafStart[capacityKey] = oi
							break
						}
						// For this capability demand, used/reserved capacity only shrinks.
						leafStart[capacityKey] = oi + 1
					}
					if !found {
						missing++
					}
				}
			}
			if unmapped > 0 {
				issues = append(issues, issue("network", "REFERENCE_RAIL_PORT_UNMAPPED", group, "部分计算端口缺少参考 Rail 映射或 2×400G 模式；已保留可匹配端接 / Some compute ports lack a reference rail or compatible breakout", unmapped))
			}
			if plane == "oob" && oobReference != nil && len(leaves) > 0 && len(oobAggregation) > 0 {
				issues = append(issues, connectOOBUplinks(oobReference, leaves, oobAggregation, add)...)
			}
			if rail || dual {
				for li, leaf := range leaves {
					needed := leafLoad[leaf.key]
					if structured && reference.SUSize > 0 && li < ((referenceNodes+reference.SUSize-1)/reference.SUSize)*len(reference.RailGroups) {
						needed = int64(reference.SUSize) * int64(reference.LaneRateBps)
					}
					if needed == 0 {
						continue
					}
					// Reference wiring balances each leaf across same-plane peers before proximity.
					peerLinks := make(map[string]int)
					for n, ap := range ports[leaf.key] {
						if needed <= 0 {
							break
						}
						if used[leaf.key+"/"+ap.Name] {
							continue
						}
						connected := false
						order := make([]int, len(spines))
						for off := range order {
							order[off] = (li + n + off) % len(spines)
						}
						if structured || len(routes) > 0 {
							sort.SliceStable(order, func(i, j int) bool {
								if structured {
									a, b := peerLinks[spines[order[i]].key], peerLinks[spines[order[j]].key]
									if a != b {
										return a < b
									}
								}
								if len(routes) == 0 {
									return false
								}
								return lexLess(routes[0](leaf, spines[order[i]]), routes[0](leaf, spines[order[j]]))
							})
						}
						for _, si := range order {
							if dual && li%2 != si%2 {
								continue
							}
							spine := spines[si]
							for _, bp := range ports[spine.key] {
								if add(leaf, spine, ap, bp) {
									if structured {
										if dual {
											out[len(out)-1].planningPlane = planeLabel(li % 2)
										}
										if reference.SUSize > 0 {
											out[len(out)-1].planningUnit = strconv.Itoa(li/len(reference.RailGroups) + 1)
										}
										peerLinks[spine.key]++
									}
									needed -= int64(commonSpeed(ap, bp))
									connected = true
									break
								}
							}
							if connected {
								break
							}
						}
					}
					if needed > 0 {
						issues = append(issues, issue("network", "UPLINK_CAPACITY_GAP", leaf.key, "下联已保留；Spine上联容量不足 / Downlinks retained; uplink capacity incomplete", 1))
					}
				}
				if len(spines) == 0 && (rail || len(leaves) > 2) {
					issues = append(issues, issue("network", "SPINE_GROUP_REQUIRED", plane, "缺少Spine设备组，未伪造上联 / No spine group; no invented uplinks", 1))
				}
			}
			if dual {
				issues = append(issues, issue("network", "FAILURE_DOMAIN_UNEVALUATED", group, "规划端口已分配到不同交换机；未以序号冒充现场故障域 / Distinct switches do not assert field failure domains", 1))
			}
			if missing > 0 {
				issues = append(issues, issue("network", "ENDPOINT_CAPACITY_GAP", fmt.Sprintf("%s/%s", plane, group), "端点能力或交换机容量不足；有效配对已保留 / Valid pairs retained; endpoint capacity incomplete", missing))
			}
		}
	}
	return out, issues
}

// Management, data and storage endpoint scopes are catalog paths, not names
// guessed from the project. Sorting by the declared path keeps assignments stable.
func isManagementPath(path string) bool {
	return strings.HasPrefix(path, "management/") || strings.HasPrefix(path, "oob/")
}

// 端口编号按数字段排列，使p2在p10之前；仅改变展示/分配顺序，不解析资产身份。
func naturalPortLess(a, b string) bool {
	for len(a) > 0 && len(b) > 0 {
		if a[0] >= '0' && a[0] <= '9' && b[0] >= '0' && b[0] <= '9' {
			i, j := 0, 0
			for i < len(a) && a[i] >= '0' && a[i] <= '9' {
				i++
			}
			for j < len(b) && b[j] >= '0' && b[j] <= '9' {
				j++
			}
			x, y := strings.TrimLeft(a[:i], "0"), strings.TrimLeft(b[:j], "0")
			if len(x) != len(y) {
				return len(x) < len(y)
			}
			if x != y {
				return x < y
			}
			if i != j {
				return i < j
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}
