package planning

import (
	"fmt"
	"sort"
	"strings"

	cm "keel/services/api/internal/cmdbclient"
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

// Each finite pattern creates a demand, not a wiring of every spare port. A rail
// uplink carries at least the sum of its planned downlink capabilities (1:1 pattern).
// These are planned pairings, never installed hardware or configured throughput.
func network(ds []device, p c.KickoffEngineeringProposal, routes ...placementRouting) ([]pair, []c.KickoffPlanningIssue) {
	out, issues := []pair{}, []c.KickoffPlanningIssue{}
	used := map[string]bool{}
	planned := map[string]bool{}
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
			if d.kind != "switch" && d.kind != "rack_scale_system" {
				groups[value(d.groupInput.NetworkGroup)] = true
			}
		}
		groupKeys := []string{}
		for g := range groups {
			groupKeys = append(groupKeys, g)
		}
		sort.Strings(groupKeys)
		for _, group := range groupKeys {
			leaves, spines, endpoints := []device{}, []device{}, []device{}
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
				target := d.kind == "switch" && (plane == "compute" && role == "leaf" || plane == "oob" && role == "oob_switch" || plane == "storage" && role == "storage_switch")
				if target {
					leaves = append(leaves, d)
					ports[d.key] = switchSlots(d.model, plane)
					continue
				}
				if plane == "compute" && d.kind == "switch" && role == "spine" {
					spines = append(spines, d)
					ports[d.key] = switchSlots(d.model, plane)
					continue
				}
				if d.kind == "rack_scale_system" {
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
				ports[d.key] = Slots(d.model, plane)
				if plane == "compute" {
					rails = max(rails, len(ports[d.key]))
				}
			}
			missing := 0
			leafLoad := map[string]int64{}
			leafStart := map[string]int{}
			portStart := map[string]int{}
			orders := map[string][]int{}
			leafIndices := func(d device, key string) []int {
				if order, ok := orders[key]; ok {
					return order
				}
				order := make([]int, len(leaves))
				for n := range order {
					order[n] = n
				}
				if len(routes) > 0 {
					sort.SliceStable(order, func(i, j int) bool {
						a, b := routes[0](d, leaves[order[i]]), routes[0](d, leaves[order[j]])
						if lexLess(a, b) {
							return true
						}
						if lexLess(b, a) {
							return false
						}
						return leaves[order[i]].key < leaves[order[j]].key
					})
				}
				orders[key] = order
				return order
			}
			add := func(a, b device, ap, bp cm.CmdbPortTemplate) bool {
				ak, bk := a.key+"/"+ap.Name, b.key+"/"+bp.Name
				if used[ak] || used[bk] || !networkPort(ap, technology) || !networkPort(bp, technology) || !compatible(ap, bp) {
					return false
				}
				used[ak] = true
				used[bk] = true
				out = append(out, pair{a: a.key, b: b.key, pa: ap.Name, pb: bp.Name, ap: ap, bp: bp, plane: plane, technology: technology, group: group})
				return true
			}
			for _, d := range endpoints {
				eps := ports[d.key]
				if len(eps) == 0 {
					missing++
					continue
				}
				for pn, ap := range eps {
					if used[d.key+"/"+ap.Name] {
						continue
					}
					found := false
					capacityKey := fmt.Sprintf("%d|%s|%v", pn%rails, ap.PortKind, ap.SupportedSpeedBps)
					if len(routes) > 0 {
						capacityKey += "|" + d.rack
					}
					order := leafIndices(d, capacityKey)
					for oi := leafStart[capacityKey]; oi < len(order); oi++ {
						li := order[oi]
						leaf := leaves[li]
						if rail && li%rails != pn%rails {
							continue
						}
						if dual && li%2 != pn%2 {
							continue
						}
						portKey := capacityKey + "|" + leaf.key
						for pi := portStart[portKey]; pi < len(ports[leaf.key]); pi++ {
							bp := ports[leaf.key][pi]
							portStart[portKey] = pi
							if used[leaf.key+"/"+bp.Name] || !compatible(ap, bp) {
								continue
							}
							if (rail || dual) && len(spines) > 0 {
								reserve := int64(0)
								for _, up := range ports[leaf.key] {
									if up.Name != bp.Name && !used[leaf.key+"/"+up.Name] && networkPort(up, technology) {
										reserve += int64(speed(up))
									}
								}
								if reserve < leafLoad[leaf.key]+int64(commonSpeed(ap, bp)) {
									continue
								}
							}
							if add(d, leaf, ap, bp) {
								leafLoad[leaf.key] += int64(commonSpeed(ap, bp))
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
			if rail || dual {
				for li, leaf := range leaves {
					needed := leafLoad[leaf.key]
					if needed == 0 {
						continue
					}
					// Spread actual uplinks across registered spine candidates, retaining stable ordering.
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
						if len(routes) > 0 {
							sort.SliceStable(order, func(i, j int) bool {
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
