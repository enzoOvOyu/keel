package planning

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

const fabricManagerRole = "fabric_manager"

func networkRole(role string) string {
	switch role {
	case "compute_leaf":
		return "leaf"
	case "compute_spine":
		return "spine"
	}
	return role
}

func usesGPUFabric(kind, role string) bool {
	if kind != "server" && kind != "compute_tray" && kind != "rack_scale_system" {
		return false
	}
	switch role {
	case "cpu_compute", "cpu_server", "management_server", "storage_server", fabricManagerRole:
		return false
	}
	return true
}

func hostPlanningRole(g c.KickoffInteractiveDeviceGroup) string {
	if role := value(g.Role); role != "" && role != "unassigned" {
		return role
	}
	if g.AssetType != "server" {
		return g.AssetType
	}
	switch g.Purpose {
	case "cpu_compute":
		return "cpu_compute"
	case "management":
		return "management_server"
	case "fabric_management":
		return fabricManagerRole
	case "storage":
		return "storage_server"
	default:
		return "gpu_compute"
	}
}

func switchGroupRole(g c.KickoffInteractiveDeviceGroup) string {
	role := networkRole(value(g.Role))
	if role != "" && role != "unassigned" {
		return role
	}
	switch strings.ToLower(g.Purpose) {
	case "oob":
		return "oob_switch"
	case "management":
		return ManagementSwitchRole
	case "storage":
		return "storage_switch"
	case "storage_backend":
		return "storage_backend_switch"
	default:
		return role
	}
}
func networkPort(p cm.CmdbPortTemplate, technology string) bool {
	return p.PortKind != "infiniband" && technology != "infiniband" || p.PortKind != "ethernet" && technology == "infiniband"
}

// Existing project input selects one compute mode. Conflicting recommendations
// leave compute unresolved while independent planes can still be generated.
const ManagementSwitchRole = skill.HostManagementRole

func planningSwitchSlots(model cm.CmdbModelRevision, plane string) []cm.CmdbPortTemplate {
	if plane == "management" || plane == "storage" || plane == "storage_backend" {
		return slices.DeleteFunc(Slots(model, "all"), func(p cm.CmdbPortTemplate) bool {
			return isManagementPath(strings.ToLower(p.TemplatePath)) ||
				(plane == "management" && p.PortKind == "infiniband")
		})
	}
	return switchSlots(model, plane)
}

func isCopperAccess(p cm.CmdbPortTemplate) bool { return strings.EqualFold(value(p.Connector), "RJ45") }

func isManagementPlane(plane string) bool { return plane == "management" || plane == "oob" }

func oobEndpoint(kind, role string) bool {
	return kind != "rack_scale_system" && (kind != "switch" || role != "oob_switch")
}

// Each finite pattern creates a demand, not a wiring of every spare port. A rail
// uplink carries at least the sum of its planned downlink capabilities (1:1 pattern).
// These are planned pairings, never installed hardware or configured throughput.
func network(ds []device, p c.KickoffEngineeringProposal, routes ...placementRouting) ([]pair, []c.KickoffPlanningIssue) {
	return networkWithSite(ds, p, nil, routes...)
}

func networkWithSite(ds []device, p c.KickoffEngineeringProposal, site *c.KickoffSitePlanningConstraints, routes ...placementRouting) ([]pair, []c.KickoffPlanningIssue) {
	pairs, issues, _ := networkWithSiteReservations(ds, p, site, nil, routes...)
	return pairs, issues
}

func networkWithSiteReservations(ds []device, p c.KickoffEngineeringProposal, site *c.KickoffSitePlanningConstraints, reservations map[string][]sitePortReservation, routes ...placementRouting) ([]pair, []c.KickoffPlanningIssue, map[string]bool) {
	spineRequired := map[string]bool{}
	var schedule scheduledCompute
	var scheduleError error
	if len(routes) > 0 && routes[0].opticalSchedule != nil {
		schedule = *routes[0].opticalSchedule
	} else {
		schedule, scheduleError = scheduleOpticalCompute(ds, site)
	}
	used := make(map[string]bool, len(schedule.used))
	for port := range schedule.used {
		used[port] = true
	}
	out, issues := siteExternalPairs(ds, site, used, reservations)
	if scheduleError == nil {
		out = append(out, schedule.links...)
		for group := range schedule.groups {
			spineRequired[group] = schedule.upstream[group]
		}
	} else {
		issues = append(issues, issue("network", "COMPUTE_SCHEDULE_INVALID", "compute", scheduleError.Error(), 1))
	}
	storageModes := siteStorageModes(site)
	dedicatedPlans := storagePlans(site)
	requirements := networkRequirements(site)
	storagePeers := map[string]int{}
	if site != nil {
		for _, storage := range value(site.StorageGroups) {
			storagePeers[storage.NetworkGroup] = value(storage.MinimumMemberCount)
		}
	}
	planned := map[string]bool{}
	patterns := slices.Clone(p.PatternIds)
	slices.Sort(patterns)
	patterns = slices.Compact(patterns)
	for _, storage := range dedicatedPlans {
		if storage.Intent != nil && storage.Intent.BackendLinkGbps != nil && value(storage.Source) == "project" {
			patterns = append(patterns, "storage-backend-fanout")
			break
		}
	}
	managementGroups := map[string]bool{}
	oobAccessGroups := map[string]bool{}
	oobAssemblyUplinks := map[string]bool{}
	for _, d := range ds {
		if d.kind == "switch" && d.role == ManagementSwitchRole || d.kind == "compute_tray" && len(trayAccessSlots(d, "management", storageModes[value(d.groupInput.NetworkGroup)])) > 0 {
			managementGroups[value(d.groupInput.NetworkGroup)] = true
		}
		if d.kind == "switch" && d.role == "oob_switch" && !rackOOBSwitch(d) {
			oobAccessGroups[value(d.groupInput.NetworkGroup)] = true
		}
		if rackOOBSwitch(d) && len(oobUplinkSlots(d.model, true)) > 0 {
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
	recipes := deviceComputeRecipes(p, ds, site)
	recipeGroups := make([]string, 0, len(recipes))
	for group := range recipes {
		recipeGroups = append(recipeGroups, group)
	}
	slices.Sort(recipeGroups)
	for _, group := range recipeGroups {
		if schedule.groups[group] || !recipes[group].conflict {
			continue
		}
		i := issue("network", "COMPUTE_PATTERN_CONFLICT", group,
			"该网络组的计算参考和模式不兼容或未唯一确定；请核对所选型号并按独立网络组拆分 / This compute group has incompatible or ambiguous references and patterns. Review its models or separate the network groups.", 1)
		if recipes[group].missingWiring {
			i = issue("network", "HARDWARE_REFERENCE_EVIDENCE_REQUIRED", group,
				"该整机已匹配参考架构。请在网络连接要求中导入适用的工程接线表以生成计算端接 / Import the applicable project circuit schedule in Network Requirements to generate compute connections for this reference", 1)
		}
		i.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: ptr(group)}
		issues = append(issues, i)
	}
	sort.SliceStable(ds, func(i, j int) bool { return ds[i].key < ds[j].key })
	var rackOOB map[string][]rackOOBAccess
	if slices.Contains(patterns, "oob-fanout") {
		rackOOB = rackOOBAccessByAssembly(ds)
		links, missing := connectRackOOB(ds, rackOOB, used)
		out, issues = append(out, links...), append(issues, missing...)
	}
	computeUnits := computeUnitAssignments(ds, p, site)
	if len(schedule.links) != 0 {
		unitsByLeaf := map[string]string{}
		for i := range out {
			link := &out[i]
			if value(requirements[networkRequirementKey{link.group, "compute"}].ComputeReference) != rubinNCPReference || link.plane != "compute" {
				continue
			}
			if unit, ok := computeUnits[link.a]; ok {
				link.planningUnit, unitsByLeaf[link.b] = unit.key, unit.key
			} else if unit, ok := computeUnits[link.b]; ok {
				link.planningUnit, unitsByLeaf[link.a] = unit.key, unit.key
			}
		}
		for i := range out {
			link := &out[i]
			if link.plane == "compute" && link.planningUnit == "" {
				link.planningUnit = unitsByLeaf[link.a]
				if link.planningUnit == "" {
					link.planningUnit = unitsByLeaf[link.b]
				}
			}
		}
	}
	byGroup := make(map[string][]device)
	for _, d := range ds {
		group := value(d.groupInput.NetworkGroup)
		byGroup[group] = append(byGroup[group], d)
	}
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
		case "storage-backend-fanout":
			plane = "storage_backend"
		case skill.HostManagementPattern:
			plane = "management"
		case "nvlink-internal":
			issues = append(issues, issue("contract", "NVL72_CONTRACT_GAP", "nvlink", "已展开整柜组成；尚无厂内 NVLink 精确端接模板，内部连接不计入现场线缆 / Assembly expanded; factory NVLink pairings are not field cable demands", 1))
			continue
		default:
			continue
		}
		if plane != "compute" && planned[plane] {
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
			if schedule.converged[group] && (plane == "management" || plane == "storage") {
				continue
			}
			recipe := recipes[group]
			if plane == "compute" && (schedule.groups[group] || recipe.conflict || recipe.pattern != id) {
				continue
			}
			scopedProposal := scopeComputeProposal(p, recipe)
			groupTechnology := technology
			mode := storageModes[group]
			storagePlan := dedicatedPlans[group]
			storageRate := 0
			if plane == "storage" && storagePlan.Intent != nil {
				groupTechnology = storageTechnology(storagePlan.Intent)
			}
			if plane == "storage_backend" {
				if mode != "dedicated" || storagePlan.Intent == nil || storagePlan.Intent.BackendLinkGbps == nil ||
					value(storagePlan.Source) != "project" {
					continue
				}
				groupTechnology = storageTechnology(storagePlan.Intent)
				storageRate = *storagePlan.Intent.BackendLinkGbps * 1_000_000_000
			}
			requirement := requirements[networkRequirementKey{group, plane}]
			if plane == "storage" && (mode == "converged" || mode == "none" || mode == "" && len(storageModes) > 0) {
				continue
			}
			if plane == "management" && !managementGroups[group] {
				continue
			}
			leaves, spines, endpoints := []device{}, []device{}, []device{}
			var cores, fabricManagers []device
			var oobAggregation []device
			var reference *skill.WiringProfile
			var referenceConflict bool
			var unmatchedPlatform bool
			ports := map[string][]cm.CmdbPortTemplate{}
			rails := 1
			for _, d := range byGroup[group] {
				if plane == "oob" && len(rackOOB[d.parent]) > 0 && !rackOOBSwitch(d) && !rowOOBShelf(d) {
					continue
				}
				if d.parent != "" && d.kind != "rack_scale_system" && !hasAssemblyPurpose(d.externalPurposes, plane) &&
					!(plane == "oob" && rowOOBShelf(d)) &&
					!(plane == "management" && d.kind == "compute_tray" && len(trayAccessSlots(d, plane, mode)) > 0) &&
					!(plane == "management" && mode == "converged" && hasAssemblyPurpose(d.externalPurposes, "storage")) {
					continue
				}
				role := networkRole(d.role)
				if plane == "oob" && role == OOBUplinkRole {
					oobAggregation = append(oobAggregation, d)
				}
				target := d.kind == "switch" && (plane == "compute" && role == "leaf" || plane == "oob" && role == "oob_switch" || plane == "storage" && role == "storage_switch" || plane == "storage_backend" && role == "storage_backend_switch" || plane == "management" && role == ManagementSwitchRole)
				if target {
					leaves = append(leaves, d)
					if plane != "oob" || !rackOOBSwitch(d) {
						ports[d.key] = planningSwitchSlots(d.model, plane)
					}
					if plane == "storage" {
						slices.SortStableFunc(ports[d.key], func(a, b cm.CmdbPortTemplate) int {
							switch {
							case isPlannedChannel(a) && !isPlannedChannel(b):
								return -1
							case !isPlannedChannel(a) && isPlannedChannel(b):
								return 1
							default:
								return 0
							}
						})
					}
					continue
				}
				if plane == "compute" && d.kind == "switch" && role == "super_spine" {
					cores = append(cores, d)
					ports[d.key] = switchSlots(d.model, plane)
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
				if plane == "storage" && !storagePlanningTarget(d.kind) {
					continue
				}
				if role == fabricManagerRole {
					if plane == "compute" && technology == "infiniband" {
						fabricManagers = append(fabricManagers, d)
					}
					if plane != "oob" {
						continue
					}
				}
				if plane == "compute" && !usesGPUFabric(d.kind, d.role) {
					continue
				}
				slots := trayAccessSlots(d, plane, mode)
				if plane == "oob" || plane == "management" && len(slots) == 0 {
					shared := Slots(d.model, "shared_management_ipmi")
					if plane == "oob" {
						slots = append(slots, shared...)
					} else if len(shared) != 0 {
						if slices.Contains(patterns, "oob-fanout") && oobAccessGroups[group] {
							continue
						}
						slots = shared
					}
					if plane == "management" && len(slots) == 0 &&
						(len(Slots(d.model, "oob_management")) > 0 || storageAppliance(d) && len(deviceEndpointSlots(d, "oob")) > 0) {
						continue
					}
				}
				if plane == "oob" && d.assemblyWiring != nil && !rackOOBSwitch(d) {
					slots = slices.DeleteFunc(slots, func(p cm.CmdbPortTemplate) bool {
						return !rowAccessPort(d.assemblyWiring, d.assemblyPath, p.TemplatePath)
					})
					if len(slots) == 0 {
						continue
					}
				}
				if plane == "storage_backend" && (!storageAppliance(d) || len(slots) == 0) {
					continue
				}
				if plane == "storage" && mode == "dedicated" && !dedicatedStorageTarget(d, slots) {
					continue
				}
				endpoints = append(endpoints, d)
				ports[d.key] = slots

				if plane == "compute" {
					rails = max(rails, len(ports[d.key]))
					platform := string(value(d.groupInput.Platform))
					modelID := d.model.ModelId
					if d.kind == "compute_tray" && d.referenceModelID != uuid.Nil {
						modelID = d.referenceModelID
					}
					rule := skill.ReferenceWiringForModel(scopedProposal, platform, modelID)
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
			if plane == "compute" && len(endpoints) == 0 {
				continue
			}
			if plane == "storage" && storagePlan.Intent == nil {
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
			if plane == "storage" && mode == "dedicated" {
				sort.SliceStable(endpoints, func(i, j int) bool {
					return storageAppliance(endpoints[i]) && !storageAppliance(endpoints[j])
				})
			}
			// The placement pass assigns the independent planes in this same tier order.
			// Repartitioning by declared site labels here can put opposite planes back in one rack.
			if dual && !value(requirement.IndependentFailureDomains) && len(routes) > 0 && routes[0].domain != nil {
				orderSwitchesByDomain(leaves, spines, cores, routes[0].domain)
			}
			if referenceConflict || reference != nil && unmatchedPlatform {
				issues = append(issues, issue("network", "COMPUTE_REFERENCE_SCOPE_CONFLICT", group, "计算设备组包含不同参考规则的设备，请按架构划分网络组 / Separate incompatible compute reference rules into network groups", 1))
				continue
			}
			if dual && value(requirement.IndependentFailureDomains) && len(routes) > 0 && routes[0].recordSwitchPlane != nil {
				// A reserved switch still takes part in the plane assignment.
				for _, tier := range [][]device{leaves, spines, cores} {
					for i, d := range tier {
						routes[0].recordSwitchPlane(d.key, 1<<uint(i%2))
					}
				}
			}
			structured := reference != nil
			access := rackAccessLayout(reference, dual, int(value(requirement.AccessGroupNodes)))
			localAccess := access.groupNodes != 0 && (reference.SUSize == 0 || requirement.AccessWiring != nil)
			basepod := plane == "compute" && value(requirement.AccessWiring) == basepodNDR
			if plane == "compute" && requirement.AccessGroupNodes != nil && access.groupNodes == 0 {
				finding := issue("network", "COMPUTE_PATTERN_CONFLICT", group, "当前服务器型号或计算网络没有所选接入分组的端口规则，请核对计算网参考或恢复按参考架构接入 / The selected access grouping has no wiring rule for this model and fabric. Review the compute reference or restore automatic access.", 1)
				finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: ptr(group), Plane: ptr("compute")}
				issues = append(issues, finding)
				continue
			}
			referenceNodes, leafCohorts := 0, 0
			wiringNodes := 0
			unitByDevice := map[string]int{}
			var plannedLayout dualReferenceLayout
			gb200SLG := false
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
				wiringNodes = referenceNodes
				if reference.NativeRailPorts && reference.NodesPerLeafCohort > 0 {
					racks := map[string]bool{}
					for _, d := range endpoints {
						if d.kind == "compute_tray" {
							racks[d.parent] = true
							unitByDevice[d.key] = computeUnits[d.key].nodeOrdinal / reference.NodesPerLeafCohort
						}
					}
					wiringNodes = len(racks)
				}
				// 历史接入组按当时的缩编端口预算重算。
				if access.groupNodes != 0 && reference.ReferenceID == "dgx-b300-spectrum" && referenceNodes < 32 && value(requirement.CompactReferenceSu) {
					access = accessLayout{}
					localAccess = false
				}
				if reference.SUSize > 0 && !dual {
					// 增配的 Leaf 继续按同一 SU/Rail 顺序接入，不形成空组。
					leafCohorts = ((referenceNodes + reference.SUSize - 1) / reference.SUSize) * len(reference.RailGroups)
				}
				if localAccess {
					leafCohorts = access.leafCount(referenceNodes)
					for _, d := range endpoints {
						if member, ok := computeUnits[d.key]; ok {
							unitByDevice[d.key] = member.nodeOrdinal / access.blockNodes
						}
					}
				} else if reference.SUSize == 0 {
					tranche := referenceNodes
					if reference.NativeRailPorts && reference.ReferenceID == "gb200-nvl72" {
						gb200SLG = true
						rackOrder := map[string]int{}
						for _, d := range endpoints {
							if _, exists := rackOrder[d.parent]; !exists {
								rackOrder[d.parent] = len(rackOrder)
							}
							unitByDevice[d.key] = rackOrder[d.parent]
						}
						wiringNodes = len(rackOrder)
						leafCohorts = ((wiringNodes + gb200ReferenceRacks - 1) / gb200ReferenceRacks) * 32
						if wiringNodes < gb200ReferenceRacks {
							leafCohorts = wiringNodes * 4
						}
					}
					if dual {
						nodes := referenceNodes
						rackOrder := map[string]int{}
						if reference.ReferenceID == "gb300-nvl72" {
							for _, d := range endpoints {
								if _, ok := rackOrder[d.parent]; !ok {
									rackOrder[d.parent] = len(rackOrder)
								}
							}
							nodes = len(rackOrder)
							wiringNodes = nodes
						}
						plannedLayout = referenceDualLayout(reference, nodes)
						if plannedLayout.nodesPerCohort > 0 {
							leafCohorts = plannedLayout.leafCount(reference, nodes)
							for _, d := range endpoints {
								unitByDevice[d.key] = computeUnits[d.key].ordinal
								if reference.ReferenceID == "gb300-nvl72" {
									unitByDevice[d.key] = rackOrder[d.parent] / plannedLayout.nodesPerCohort
								}
							}
						}
					}
					if leafCohorts == 0 {
						leafCohorts = referenceLeafCohortCount(reference, tranche, dual)
					}
				}
			}
			if structured {
				if len(reference.ReferenceSizes) > 0 && !slices.Contains(reference.ReferenceSizes, wiringNodes) {
					issues = append(issues, issue("network", "REFERENCE_SCALE_ADAPTED", group, "当前规模按参考规则和实际端口容量重算 / Project scale sized from reference rules and available ports", wiringNodes))
				}
				if dual && reference.ReferenceID != "dgx-b300-spectrum" && reference.ReferenceID != "gb300-nvl72" && len(reference.PortRails) > 0 {
					issues = append(issues, issue("network", "REFERENCE_DUAL_PLANE_ADAPTED", group, "每台服务器的 8 条独立计算链路按 4+4 分到两个平面 / Eight independent server links assigned 4+4 to separate planes", referenceNodes))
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
			gaps := map[string]*endpointGap{}
			gap := func(d device, plane, rail string, assigned bool) {
				if gaps[plane] == nil {
					gaps[plane] = &endpointGap{groups: map[string]bool{}, rails: map[string]bool{}}
				}
				g := gaps[plane]
				g.required++
				if assigned {
					g.available++
				} else {
					g.groups[d.group] = true
					if rail != "" {
						g.rails[rail] = true
					}
				}
			}
			unmapped := 0
			leafLoad := map[string]int64{}
			spineLoad := map[string]int64{}
			leafUnit := map[string]string{}
			usesLocalSpines := !basepod && (plannedLayout.nodesPerCohort == 0 || plannedLayout.usesLocalSpines)
			if access.groupNodes == 0 && dual && structured && reference.ReferenceID == "dgx-b300-spectrum" && referenceNodes < dgxB300ReferenceNodes {
				leafChannels := make([]int, 0, min(2, len(leaves)))
				for _, leaf := range leaves[:min(2, len(leaves))] {
					leafChannels = append(leafChannels, len(referenceSwitchPorts(reference, leaf.model, ports[leaf.key])))
				}
				usesLocalSpines = !compactB300Direct(reference, referenceNodes, leafChannels)
			}
			if plane == "compute" && (rail || dual) {
				spineRequired[group] = usesLocalSpines
			}
			availableBandwidth := make(map[string]int64, len(leaves))
			if (rail || dual) && usesLocalSpines && len(spines) > 0 {
				for _, leaf := range leaves {
					for _, p := range ports[leaf.key] {
						if !used[leaf.key+"/"+p.Name] && networkPort(p, groupTechnology) {
							availableBandwidth[leaf.key] += int64(speed(p))
						}
					}
				}
			}
			reservedUplink := make(map[string]int64, len(leaves))
			if structured {
				for i, leaf := range leaves {
					switch {
					case localAccess && i < leafCohorts:
						reservedUplink[leaf.key] = access.downlinks(referenceNodes, i) * int64(reference.LaneRateBps)
					case plannedLayout.usesLocalSpines && i < leafCohorts:
						reservedUplink[leaf.key] = plannedLayout.leafDownlinks(reference, wiringNodes, i) * int64(reference.LaneRateBps)
					case gb200SLG && i < leafCohorts:
						reservedUplink[leaf.key] = 18 * int64(reference.LaneRateBps)
					case reference.SUSize > 0 && referenceNodes >= dgxIBReferenceNodesWithUFM &&
						(dual && i < ((referenceNodes+reference.SUSize-1)/reference.SUSize)*len(reference.RailGroups) ||
							!dual && i < leafCohorts && i+leafCohorts >= len(leaves)):
						reservedUplink[leaf.key] = int64(reference.SUSize) * int64(reference.LaneRateBps)
					}
				}
			}
			leafStart := map[string]int{}
			portStart := map[string]int{}
			order := make([]int, len(leaves))
			for i := range order {
				order[i] = i
			}
			matchRate := func(a, b cm.CmdbPortTemplate) bool {
				if storageRate > 0 {
					return networkPort(a, groupTechnology) && networkPort(b, groupTechnology) &&
						slices.Contains(a.SupportedSpeedBps, storageRate) && slices.Contains(b.SupportedSpeedBps, storageRate)
				}
				return compatible(a, b)
			}
			add := func(a, b device, ap, bp cm.CmdbPortTemplate) bool {
				ak, bk := a.key+"/"+ap.Name, b.key+"/"+bp.Name
				if used[ak] || used[bk] || !networkPort(ap, groupTechnology) || !networkPort(bp, groupTechnology) || !matchRate(ap, bp) {
					return false
				}
				used[ak] = true
				used[bk] = true
				purpose := ""
				if id == "roce-rail-leaf-spine" && string(value(requirement.ComputeTechnology)) != "ethernet" {
					purpose = "roce"
				}
				out = append(out, pair{linkRateBPS: storageRate, purpose: purpose, a: a.key, b: b.key, pa: ap.Name, pb: bp.Name, ap: ap, bp: bp, plane: plane, technology: groupTechnology, group: group})
				return true
			}
			if plane == "compute" && groupTechnology == "infiniband" &&
				(len(fabricManagers) > 0 || structured && reference.SUSize > 0 && !basepod) {
				start := len(out)
				managerLeaves := leaves
				if structured && reference.SUSize > 0 {
					start := ufmLeafStart(referenceNodes, reference.SUSize, len(reference.RailGroups))
					if localAccess && referenceNodes > 0 {
						start = ((referenceNodes - 1) / access.blockNodes) * access.width()
					}
					if start < len(leaves) && start > 0 {
						managerLeaves = append(slices.Clone(leaves[start:]), leaves[:start]...)
					}
				}
				managerPorts := ports
				if reference != nil && reference.FabricManagementPorts {
					// XDR uses dedicated FNM ports. Leave missing FNM inventory visible
					// without consuming any of the 144 compute data channels.
					managerPorts = make(map[string][]cm.CmdbPortTemplate, len(managerLeaves))
					for _, leaf := range managerLeaves {
						for _, p := range Slots(leaf.model, "all") {
							if strings.HasPrefix(strings.ToLower(p.TemplatePath), "fnm/") {
								managerPorts[leaf.key] = append(managerPorts[leaf.key], p)
							}
						}
					}
				}
				issues = append(issues, connectInfiniBandManagers(group, fabricManagers, managerLeaves, managerPorts, add)...)
				for _, link := range out[start:] {
					if reference == nil || !reference.FabricManagementPorts {
						availableBandwidth[link.b] -= int64(speed(link.bp))
					}
				}
			}
			if plane == "storage" && mode == "dedicated" && storagePlan.Intent != nil {
				connectStorageFabric(leaves, ports, used,
					func(a, b cm.CmdbPortTemplate) int {
						if !networkPort(a, groupTechnology) || !networkPort(b, groupTechnology) ||
							value(a.Connector) == "" || value(b.Connector) == "" || isCopperAccess(a) != isCopperAccess(b) {
							return 0
						}
						return commonSpeed(a, b)
					},
					func(a, b device, ap, bp cm.CmdbPortTemplate, rate int) {
						storageRate = rate
						add(a, b, ap, bp)
					})
			}
			for _, d := range endpoints {
				if plane == "storage" {
					storageRate = storageSideRate(storagePlan.Intent, storageAppliance(d)) * 1_000_000_000
				}
				hostPeers, storageLinkPeers := map[string]bool{}, map[string]bool{}
				storagePeerByLane := map[string][2]string{}
				storageLaneByPeer := map[string]string{}
				storageLaneDemand := map[string]int{}
				eps := ports[d.key]
				groupedHost := access.groupNodes != 0 && usesGPUFabric(d.kind, d.role) && reference.Supports(string(value(d.groupInput.Platform)))
				var mappedRails [2]uint16
				if groupedHost {
					unmapped += access.planes * access.railsPerPlane
				}
				if plane == "storage" && storageAppliance(d) {
					for _, port := range eps {
						if lane := storagePeerLane(port.TemplatePath); lane != "" {
							storageLaneDemand[lane]++
						}
					}
				}
				hostPortCount := len(eps)
				linkLimit := len(eps)
				if plane == "storage" && mode == "dedicated" &&
					(storagePlan.Intent != nil || value(storagePlan.MinimumMemberCount) > 0) {
					linkLimit = dedicatedStorageLinkDemand(d, storagePlan, eps)
				}
				assigned := 0
				if plane == "management" && mode == "converged" {
					hostPortCount = len(deviceEndpointSlots(d, "management"))
				}
				if len(eps) == 0 {
					if plane == "oob" {
						issues = append(issues, issue("network", "OOB_MANAGEMENT_PORT_UNKNOWN", d.key, "型号未登记可用于带外接入的管理口 / No OOB management port is registered in the model", 1))
					} else {
						gap(d, plane, "", false)
					}
					continue
				}
				if len(routes) > 0 && routes[0].score != nil {
					clear(leafStart)
					scores := make([][]float32, len(leaves))
					for i, leaf := range leaves {
						scores[i] = routes[0].score(d, leaf)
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
					if assigned >= linkLimit {
						break
					}
					if storageRate > 0 && (!networkPort(ap, groupTechnology) || !slices.Contains(ap.SupportedSpeedBps, storageRate)) {
						continue
					}
					if speed(ap) == 0 {
						issues = append(issues, issue("network", "ENDPOINT_SPEED_UNKNOWN", d.key+"/"+ap.Name, "型号未登记端口速率，保留待配需求 / Model port speed is unknown; endpoint remains pending", 1))
						continue
					}
					if used[d.key+"/"+ap.Name] {
						continue
					}
					found := false
					slot, bucket, mapped := computeCohort(reference, ap, pn, rails, unitByDevice[d.key], dual)
					if !mapped {
						if !groupedHost {
							unmapped++
						}
						continue
					}
					if groupedHost {
						mask := uint16(1) << (slot.rail - 1)
						if mappedRails[slot.plane]&mask != 0 {
							continue
						}
						mappedRails[slot.plane] |= mask
						unmapped--
					}
					if localAccess {
						bucket = access.bucket(slot, unitByDevice[d.key])
						if basepod {
							// A BasePOD twin-port cable carries both children of the same OSFP to one switch.
							parent, _, _ := strings.Cut(ap.TemplatePath, planningModePath)
							bucket = slices.Index(reference.RailPortPaths, parent) % 2
						}
					}
					if leafCohorts > 0 {
						bucket %= leafCohorts
					}
					planeKey := plane
					if dual {
						planeKey = planeLabel(slot.plane)
					}
					capacityKey := fmt.Sprintf("%d|%s|%v|%t|%d", bucket, ap.PortKind, ap.SupportedSpeedBps, isCopperAccess(ap), storageRate)
					var repeatPeer device
					var repeatPort cm.CmdbPortTemplate
					var nativePeer device
					var nativePort cm.CmdbPortTemplate
					storageEndpoint := mode == "dedicated" && (plane == "storage" || plane == "storage_backend") ||
						mode == "converged" && plane == "management" && storageAccessSlot(ap)
					lane := ""
					if plane == "storage" && storageAppliance(d) {
						lane = storagePeerLane(ap.TemplatePath)
					}
					managementEndpoint := plane == "management" && !storageEndpoint
					peers := storageLinkPeers
					minimumPeers := storagePeers[group]
					trayPeer := d.kind == "compute_tray" && plane == "management" && (storageEndpoint || managementEndpoint)
					if trayPeer && storageEndpoint {
						minimumPeers = max(minimumPeers, 2)
					}
					if plane == "storage_backend" {
						minimumPeers = min(2, len(eps))
					}
					if managementEndpoint {
						peers = hostPeers
						minimumPeers = min(2, hostPortCount)
					}
					preferNewPeer := (storageEndpoint || managementEndpoint) && len(peers) < minimumPeers
					// QSFP112 存储端先消耗开通的 OSFP 拆分通道。原生笼口
					// 保留为回退，避免它抢占同速率且已有配线依据的拆分通道。
					preferSplit := plane == "storage" && lane == "" &&
						(storageRate == 200_000_000_000 || storageRate == 400_000_000_000) &&
						strings.EqualFold(value(ap.Connector), "QSFP112")
					commit := func(leaf device, bp cm.CmdbPortTemplate) bool {
						if !add(d, leaf, ap, bp) {
							return false
						}
						assigned++
						if dual {
							out[len(out)-1].planningPlane = planeKey
						}
						if plane == "compute" {
							member := computeUnits[d.key]
							unit := member.key
							if prior, exists := leafUnit[leaf.key]; !exists {
								leafUnit[leaf.key] = unit
							} else if prior != unit {
								leafUnit[leaf.key] = ""
							}
							out[len(out)-1].planningUnit = unit
							out[len(out)-1].accessGroup = member.accessGroup
						}
						if structured {
							out[len(out)-1].rail = slot.label
						}
						if storageEndpoint || managementEndpoint {
							peers[leaf.key] = true
						}
						if lane != "" {
							parent, _ := modeParent(bp)
							storagePeerByLane[lane], storageLaneByPeer[leaf.key] = [2]string{leaf.key, parent}, lane
						}
						leafLoad[leaf.key] += int64(commonSpeed(ap, bp))
						availableBandwidth[leaf.key] -= int64(speed(bp))
						return true
					}
					start := leafStart[capacityKey]
					if preferNewPeer || lane != "" {
						start = 0
					}
					for oi := start; oi < len(order); oi++ {
						li := order[oi]
						leaf := leaves[li]
						peer := storagePeerByLane[lane]
						if lane != "" && (peer[0] != "" && peer[0] != leaf.key ||
							storageLaneByPeer[leaf.key] != "" && storageLaneByPeer[leaf.key] != lane) {
							continue
						}
						if rail && !structured && li%rails != pn%rails {
							continue
						}
						if dual && li%2 != slot.plane {
							continue
						}
						if structured {
							leafBucket := li
							if leafCohorts > 0 {
								leafBucket %= leafCohorts
							}
							if leafBucket != bucket {
								continue
							}
						}
						portKey := capacityKey + "|" + leaf.key
						firstPort := portStart[portKey]
						if lane != "" {
							firstPort = 0
						}
						for pi := firstPort; pi < len(ports[leaf.key]); pi++ {
							bp := ports[leaf.key][pi]
							if used[leaf.key+"/"+bp.Name] || !networkPort(bp, groupTechnology) || !matchRate(ap, bp) ||
								isManagementPlane(plane) && isCopperAccess(ap) != isCopperAccess(bp) {
								if portStart[portKey] == pi {
									portStart[portKey] = pi + 1
								}
								continue
							}
							if lane != "" {
								parent, mode := modeParent(bp)
								if mode == "" && storageLaneDemand[lane] > 1 || peer[1] != "" && parent != peer[1] {
									continue
								}
								if peer[1] == "" {
									free := 0
									for _, channel := range ports[leaf.key][pi:] {
										channelParent, _ := modeParent(channel)
										if parent == channelParent && !used[leaf.key+"/"+channel.Name] && matchRate(ap, channel) {
											free++
										}
									}
									if free < storageLaneDemand[lane] {
										continue
									}
								}
							}
							if (rail || dual) && usesLocalSpines && len(spines) > 0 &&
								availableBandwidth[leaf.key]-int64(speed(bp)) < max(reservedUplink[leaf.key], leafLoad[leaf.key]+int64(commonSpeed(ap, bp))) {
								continue
							}
							if lane == "" && preferNewPeer && peers[leaf.key] {
								if repeatPeer.key == "" {
									repeatPeer, repeatPort = leaf, bp
								}
								break
							}
							if preferSplit && strings.EqualFold(value(bp.Connector), "OSFP") && !isPlannedChannel(bp) {
								if nativePeer.key == "" {
									nativePeer, nativePort = leaf, bp
								}
								continue
							}
							if found = commit(leaf, bp); found {
								break
							}
						}
						if found {
							if lane == "" {
								leafStart[capacityKey] = oi
							}
							break
						}
						// For this capability demand, used/reserved capacity only shrinks.
						if lane == "" && !preferNewPeer && !preferSplit {
							leafStart[capacityKey] = oi + 1
						}
					}
					if !found && nativePeer.key != "" {
						found = commit(nativePeer, nativePort)
					}
					if !found && repeatPeer.key != "" && !trayPeer && !(storageEndpoint && (plane == "storage" || plane == "storage_backend") && storagePlan.Intent != nil && preferNewPeer) {
						found = commit(repeatPeer, repeatPort)
					}
					if storageRate == 0 || found {
						gap(d, planeKey, slot.label, found)
						if isManagementPlane(plane) && !found && value(ap.Connector) != "" {
							g := gaps[planeKey]
							if g.missingAccess == nil {
								g.missingAccess = map[string]cm.CmdbPortTemplate{}
							}
							g.missingAccess[capacityKey] = ap
							g.missingKnown++
							if isCopperAccess(ap) {
								g.missingCopper++
							}
						}
					}
				}
				if storageRate > 0 {
					for missing := assigned; missing < linkLimit; missing++ {
						gap(d, plane, "", false)
					}
				}
			}

			if unmapped > 0 {
				issues = append(issues, issue("network", "REFERENCE_RAIL_PORT_UNMAPPED", group, "部分计算端口缺少参考 Rail 映射或 2×400G 模式；已保留可匹配端接 / Some compute ports lack a reference rail or compatible breakout", unmapped))
			}
			if plane == "oob" && len(oobAggregation) == 0 {
				for _, leaf := range leaves {
					if leaf.parent != "" {
						required := max(1, value(requirement.MinimumUplinkPeers))
						message := "整柜带外缺柜外上联。请在设备需求将柜外交换机设为带外管理，并选择管理汇聚角色 / For rack OOB uplinks, select the OOB management purpose and the management aggregation role for upstream switches in Device Demand"
						if leaf.assemblyPath == ncpBF4ToR || leaf.assemblyPath == ncpHostToR {
							required = max(required, 2)
							message = "Rubin NCP 带外 ToR 的 100 Gb/s 上联缺少柜外汇聚交换机 / Rubin NCP management ToR needs an aggregation switch for its 100 Gb/s uplinks"
						}
						i := issue("network", "OOB_UPLINK_CAPACITY_GAP", leaf.key, message, required)
						i.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{leaf.group}), NetworkGroup: &group, Plane: &plane, Required: &required, Available: ptr(0)}
						issues = append(issues, i)
					}
				}
			}
			if plane == "oob" {
				firstUplink := len(out)
				if len(leaves) > 0 && len(oobAggregation) > 0 {
					issues = append(issues, connectOOBUplinks(skill.ReferenceUplink(scopedProposal), leaves, oobAggregation, add, value(requirement.MinimumUplinkPeers))...)
				}
				if requirement.MinimumUplinkPeers != nil {
					issues = append(issues, oobRequirementIssue(requirement, leaves, oobAggregation, out[firstUplink:]))
				}
			}
			if basepod && len(leaves) == 2 {
				left, right := leaves[0], leaves[1]
				need := referenceNodes * 4
				remote := 0
				for _, ap := range ports[left.key] {
					if need == 0 {
						break
					}
					if used[left.key+"/"+ap.Name] {
						continue
					}
					for remote < len(ports[right.key]) {
						bp := ports[right.key][remote]
						remote++
						if add(left, right, ap, bp) {
							need--
							break
						}
					}
				}
				if need > 0 {
					issues = append(issues, issue("network", "UPLINK_CAPACITY_GAP", group, "QM9700 交换机互联通道不足 / Missing QM9700 inter-switch channels", need))
				}
			}
			if (rail || dual) && usesLocalSpines {
				// Build eligible peer lists once. Ports never scan other planes or SLGs.
				type spineDomain struct{ unit, rail, plane int }
				peerDomain := func(index int, leaf bool) spineDomain {
					if gb200SLG {
						if wiringNodes < gb200ReferenceRacks {
							return spineDomain{rail: index % 4}
						}
						if leaf {
							return spineDomain{unit: index / 32, rail: index % 4}
						}
						return spineDomain{unit: index / 24, rail: (index / 6) % 4}
					}
					if dual {
						return spineDomain{plane: index % 2}
					}
					return spineDomain{}
				}
				spinesByDomain := make(map[spineDomain][]int)
				spineRemaining := make(map[string]int64, len(spines))
				coreRatio := max(float64(1), float64(value(requirement.MaxInterSuOversubscription)))
				for si := range spines {
					key := peerDomain(si, false)
					spinesByDomain[key] = append(spinesByDomain[key], si)
					if len(cores) == 0 && !(dual && structured) {
						continue
					}
					spine := spines[si].key
					for _, port := range ports[spine] {
						if !used[spine+"/"+port.Name] && networkPort(port, groupTechnology) {
							spineRemaining[spine] += int64(speed(port))
						}
					}
				}
				demandByDomain := make(map[spineDomain]int64)
				if dual && structured {
					for li, leaf := range leaves {
						demandByDomain[peerDomain(li, true)] += max(leafLoad[leaf.key], reservedUplink[leaf.key])
					}
				}
				for li, leaf := range leaves {
					needed := max(leafLoad[leaf.key], reservedUplink[leaf.key])
					if needed == 0 {
						continue
					}
					// Reference wiring balances each leaf across same-plane peers before proximity.
					peerLinks := make(map[string]int)
					domain := peerDomain(li, true)
					eligible := spinesByDomain[domain]
					target := needed
					if dual && structured {
						var capacity int64
						for _, si := range eligible {
							spine := spines[si].key
							available := spineRemaining[spine]
							if len(cores) > 0 {
								available = int64(math.Floor((float64(available)*coreRatio - float64(spineLoad[spine])) / (1 + coreRatio)))
							}
							capacity += max(0, available) / int64(reference.LaneRateBps) * int64(reference.LaneRateBps)
						}
						lane := int64(reference.LaneRateBps)
						if remaining := demandByDomain[domain]; capacity < remaining {
							target = min(needed, int64(math.Ceil(float64(capacity)*float64(needed)/float64(remaining)/float64(lane)))*lane)
						}
						demandByDomain[domain] -= needed
					}
					order := make([]int, len(eligible))
					for n, ap := range ports[leaf.key] {
						if target <= 0 {
							break
						}
						if used[leaf.key+"/"+ap.Name] {
							continue
						}
						connected := false
						for off := range order {
							order[off] = eligible[(li+n+off)%len(eligible)]
						}
						hasRouteScore := len(routes) > 0 && routes[0].score != nil
						if structured || hasRouteScore {
							sort.SliceStable(order, func(i, j int) bool {
								if structured {
									a, b := peerLinks[spines[order[i]].key], peerLinks[spines[order[j]].key]
									if a != b {
										return a < b
									}
								}
								if !hasRouteScore {
									return false
								}
								return lexLess(routes[0].score(leaf, spines[order[i]]), routes[0].score(leaf, spines[order[j]]))
							})
						}
						for _, si := range order {
							spine := spines[si]
							for _, bp := range ports[spine.key] {
								bandwidth := int64(commonSpeed(ap, bp))
								if len(cores) > 0 {
									// A local downlink must leave a separate port budget for Core.
									required := int64(math.Ceil(float64(spineLoad[spine.key]+bandwidth) / coreRatio))
									if spineRemaining[spine.key]-int64(speed(bp)) < required {
										continue
									}
								}
								if add(leaf, spine, ap, bp) {
									if dual {
										out[len(out)-1].planningPlane = planeLabel(li % 2)
									}
									if structured {
										out[len(out)-1].planningUnit = leafUnit[leaf.key]
										peerLinks[spine.key]++
									}
									spineRemaining[spine.key] -= int64(speed(bp))
									spineLoad[spine.key] += bandwidth
									needed -= bandwidth
									target -= bandwidth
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
				issues = append(issues, connectComputeCore(spines, cores, dual, gb200SLG, spineLoad, requirement, ports, used, add, &out)...)
				if len(spines) == 0 && (rail || len(leaves) > 2) {
					issues = append(issues, issue("network", "SPINE_GROUP_REQUIRED", plane, "缺少Spine设备组，未伪造上联 / No spine group; no invented uplinks", 1))
				}
			}

			if dual && !value(requirement.IndependentFailureDomains) {
				issues = append(issues, planeDomainIssues(group, leaves, spines, routes, cores)...)
			}
			for _, key := range []string{plane, "A", "B"} {
				g := gaps[key]
				if g == nil || g.required == g.available {
					continue
				}
				rails := sortedStringKeys(g.rails)
				message := fmt.Sprintf("%s 平面已配 %d / %d 个端点 / %s plane has %d of %d required endpoints", key, g.available, g.required, key, g.available, g.required)
				if len(rails) > 0 {
					message += " · Rail " + strings.Join(rails, ", ")
				}
				i := issue("network", "ENDPOINT_CAPACITY_GAP", fmt.Sprintf("%s/%s", key, group), message, g.required-g.available)
				i.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr(sortedStringKeys(g.groups)),
					NetworkGroup: ptr(group), Plane: ptr(key), Rails: &rails, Required: ptr(g.required), Available: ptr(g.available)}
				if isManagementPlane(key) {
					i.Message = managementCapacityMessage(key, g, leaves, ports, (key == "oob" || mode != "converged") && !value(requirement.ExistingSwitchesOnly))
				}
				issues = append(issues, i)
			}
		}
	}
	issues = append(issues, checkSiteStorage(ds, site, out)...)
	issues = append(issues, checkStorageBonds(ds, storageModes, out)...)
	return out, issues, spineRequired
}

// 同一 peer 槽位的设备端口进入同一交换机，不同 peer 使用独立交换机。
func storagePeerLane(path string) string {
	_, path, found := strings.Cut(path, "storage/")
	if !found {
		return ""
	}
	lane, _, found := strings.Cut(path, "/")
	if found && strings.HasPrefix(lane, "peer-") {
		return lane
	}
	return ""
}

type endpointGap struct {
	required, available, missingCopper, missingKnown int
	groups, rails                                    map[string]bool
	missingAccess                                    map[string]cm.CmdbPortTemplate
}

// A suggested switch configuration must supply ports compatible with every
// remaining access profile. Mixed incompatible profiles retain their counts.
func managementCapacityMessage(plane string, g *endpointGap, leaves []device, ports map[string][]cm.CmdbPortTemplate, suggest bool) string {
	missing := g.required - g.available
	other := g.missingKnown - g.missingCopper
	unknown := missing - g.missingKnown
	label, english := "带内管理", "In-band management"
	if plane == "oob" {
		label, english = "带外管理", "Out-of-band management"
	}
	zh := label + fmt.Sprintf("已配 %d/%d 个端点，缺 %d 个接入端点（铜口 %d、其他 %d、介质待核 %d）", g.available, g.required, missing, g.missingCopper, other, unknown)
	en := english + fmt.Sprintf(" has %d of %d endpoints; %d are missing (%d copper, %d other, %d with unconfirmed media)", g.available, g.required, missing, g.missingCopper, other, unknown)
	var best device
	perSwitch := 0
	if suggest && unknown == 0 {
		checked := map[string]bool{}
		for _, leaf := range leaves {
			if checked[leaf.group] {
				continue
			}
			checked[leaf.group] = true
			count := 0
			for _, p := range ports[leaf.key] {
				fits := true
				for _, endpoint := range g.missingAccess {
					if isCopperAccess(p) != isCopperAccess(endpoint) || !compatible(p, endpoint) {
						fits = false
						break
					}
				}
				if fits {
					count++
				}
			}
			if count > perSwitch {
				best, perSwitch = leaf, count
			}
		}
	}
	if perSwitch > 0 {
		extra := (missing + perSwitch - 1) / perSwitch
		zh += fmt.Sprintf("。按每台 %d 个兼容口，建议在设备需求为 %s 增加 %d 台同配置交换机", perSwitch, best.group, extra)
		en += fmt.Sprintf(". With %d compatible ports per switch, add %d switches of the existing %s configuration in Device Demand", perSwitch, extra, best.group)
	} else {
		zh += "。在设备需求核对" + label + "交换机的端口介质、速率和数量"
		en += ". Review switch port media, speed and quantity in Device Demand"
	}
	return zh + " / " + en
}

func sortedStringKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return naturalPortLess(keys[i], keys[j]) })
	return keys
}

// 独立南北向平面按具体托盘配置分配共用能力的数据口；端口序号是规划分配。
// 保留发布模板的端口身份；融合网络的同一物理端接由 planning_usage 表达双用途。
func trayAccessSlots(d device, plane, mode string) []cm.CmdbPortTemplate {
	ports := deviceEndpointSlots(d, plane)
	if plane == "management" && mode == "converged" {
		return siteAccessSlots(ports, deviceEndpointSlots(d, "storage"), mode)
	}
	if d.kind != "compute_tray" || plane != "management" && mode != "dedicated" {
		return ports
	}
	paths := skill.DedicatedManagementPorts(d.referenceModelID, d.model.VariantId)
	if len(paths) == 0 {
		return ports
	}
	switch plane {
	case "management":
		for _, port := range Slots(d.model, "storage_inband_capable") {
			if slices.Contains(paths, port.TemplatePath) {
				ports = append(ports, port)
			}
		}
	case "storage":
		return slices.DeleteFunc(ports, func(p cm.CmdbPortTemplate) bool {
			return slices.Contains(paths, p.TemplatePath)
		})
	}
	return ports
}

func deviceEndpointSlots(d device, plane string) []cm.CmdbPortTemplate {
	ports := endpointSlots(d.model, plane, d.kind == "switch")
	if plane == "storage" && storagePlanningTarget(d.kind) {
		return filteredStorageSlots(ports, value(d.groupInput.StorageBondPorts))
	}
	return ports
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
