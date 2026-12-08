package planning

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func switchRolePending(group c.KickoffInteractiveDeviceGroup) bool {
	role := value(group.Role)
	return group.AssetType == "switch" && (role == "" || role == "unassigned")
}

func switchRolePendingMessage(quantity int, language string) string {
	if language == "en" {
		return fmt.Sprintf("%d switches have no assigned role and remain outside compute wiring. In Device Demand, adjust this group's quantity or split it and assign Leaf or Spine.", quantity)
	}
	return fmt.Sprintf("%d 台交换机未分配角色，保留为设备，暂不分配计算网端接。请在设备需求中调整该组数量，或拆分设备组并指定 Leaf / Spine。", quantity)
}

// DeviceDemand checks a draft with the selected revisions and the same finite
// network rules used by generation. Findings remain independent of AI advice.
func DeviceDemand(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, language string) []c.KickoffDeviceDemandSection {
	return value(DeviceDemandReview(in, models, language).Sections)
}

func DeviceDemandReview(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, language string) c.KickoffDeviceDemandCheck {
	return ReviewDeviceDemandWithMaterials(in, models, language, nil, nil)
}

func ReviewDeviceDemandWithMaterials(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, language string, materials []cm.CmdbModelRevision, kinds ModelKinds) c.KickoffDeviceDemandCheck {
	in = ResolveAccessArchitecture(in, models)
	in = WithoutDraftAccessGrouping(in)
	result := c.KickoffDeviceDemandCheck{}
	local := func(zh, en string) string {
		if language == "en" {
			return en
		}
		return zh
	}
	findings := map[string][]string{}
	add := func(area, message string) {
		if !slices.Contains(findings[area], message) {
			findings[area] = append(findings[area], message)
		}
	}
	var actions []c.KickoffDeviceDemandAction
	action := func(area, message string, focus c.KickoffDeviceDemandActionFocus, subject string) {
		add(area, message)
		if slices.ContainsFunc(actions, func(previous c.KickoffDeviceDemandAction) bool {
			return previous.Check == message
		}) {
			return
		}
		entry := c.KickoffDeviceDemandAction{Check: message, Focus: focus}
		if subject != "" {
			entry.Subject = &subject
		}
		actions = append(actions, entry)
	}
	type scope struct {
		gpu, hosts, accessHosts, oobClients, storageTarget, incomplete bool
		switches                                                       map[string]int
	}
	scopes := map[string]*scope{}
	var keys []string
	for _, group := range in.DeviceGroups {
		key := value(group.NetworkGroup)
		demand := scopes[key]
		if demand == nil {
			demand = &scope{switches: map[string]int{}}
			scopes[key] = demand
			keys = append(keys, key)
		}
		model := models[value(group.ModelRevisionId)]
		if model.ModelRevisionId == uuid.Nil || group.Quantity <= 0 {
			demand.incomplete = true
			action("equipment", fmt.Sprintf(local("%s：请核对已发布型号及设备数量。", "%s: select a published model and verify the quantity."), group.GroupKey), "model", group.GroupKey)
		}
		role := hostPlanningRole(group)
		if group.AssetType == "switch" {
			role = switchGroupRole(group)
			demand.switches[role] += group.Quantity
			demand.oobClients = demand.oobClients || oobEndpoint(group.AssetType, role)
			continue
		}
		if storagePlanningTarget(group.AssetType) || group.AssetType == "rack_scale_system" {
			demand.hosts, demand.oobClients = true, true
		}
		demand.gpu = demand.gpu || usesGPUFabric(group.AssetType, role)
		demand.accessHosts = demand.accessHosts || role == "cpu_compute" || role == "cpu_server" || role == "management_server" || role == "storage_server"
		demand.storageTarget = demand.storageTarget || role == "storage_server" || group.AssetType == "storage" || group.AssetType == "storage_appliance"
	}
	if len(keys) == 0 {
		action("equipment", local("先添加设备并选择型号。", "Add devices and select their models first."), "devices", "")
	}
	storageModes := siteStorageModes(in.SiteConstraints)
	storageSources := map[string]string{}
	handoffPlanes := map[string]string{}
	if site := in.SiteConstraints; site != nil {
		for _, storage := range value(site.StorageGroups) {
			storageSources[storage.NetworkGroup] = string(value(storage.Source))
		}
		for _, link := range value(site.ExternalLinks) {
			handoffPlanes[link.Label] = string(link.Network)
		}
	}
	for _, key := range keys {
		demand := scopes[key]
		label := key
		if label == "" {
			label = local("默认网络组", "Default network group")
		}
		report := func(area, zh, en string) { action(area, label+" · "+local(zh, en), "devices", "") }
		sw := demand.switches
		switch {
		case !demand.gpu:
		case sw["leaf"]+sw[""]+sw["unassigned"] == 0:
			report("compute", "缺计算接入交换机，请在设备需求选择计算网型号和数量。", "Add a compute access switch model and quantity in Device Demand.")
		}
		mode, specified := storageModes[key]
		if !specified && len(storageModes) == 0 && value(in.IncludeStorage) {
			mode = "dedicated"
		}
		if demand.hosts && mode == "dedicated" && sw["storage_switch"] == 0 {
			report("access", "已选独立存储网，设备需求缺存储交换机。", "Dedicated storage selected; add a storage switch in Device Demand.")
		}
		if sw[ManagementSwitchRole] == 0 && (demand.accessHosts || demand.hosts && mode == "converged") {
			report("access", "带内或存储共网缺接入交换机，请核对设备需求中的主机管理用途。", "In-band or converged storage needs a host-management switch. Check the switch purpose in Device Demand.")
		}
		if mode != "" && mode != "none" && storageSources[key] == "project" && !demand.storageTarget {
			report("access", "已选项目内存储，设备需求缺存储服务器或存储设备。", "Project storage selected; add a storage server or appliance in Device Demand.")
		}
		if skill.RequestedOOB(in) && demand.oobClients && sw["oob_switch"] == 0 {
			report("oob", "带外接入缺交换机。带外汇聚设备不能替代 BMC 接入交换机。", "Add an OOB access switch. An aggregation switch does not replace BMC access.")
		}
	}
	result.PowerEstimates = planningPowerEstimates(in, models, Policy(in))
	checkDevicePower(in, models, local, func(check, focus, subject string) {
		if focus == "" {
			add("power", check)
		} else {
			action("power", check, c.KickoffDeviceDemandActionFocus(focus), subject)
		}
	})

	// A missing switch or appliance affects sizing, but the selected GPU
	// revisions are enough to recommend their compute reference.
	primary := ReferencePlans(in, RecommendComputeProposal(in, models), models)[0]
	current, networks := ApplyReferenceRequirements(primary.Input, primary.Proposal, models)
	if len(networks) > 0 {
		result.ComputeNetworks = &networks
	}
	if current.SiteConstraints != nil {
		result.EffectiveNetworkRequirements = current.SiteConstraints.NetworkRequirements
		result.EffectiveStorageRequirements = current.SiteConstraints.StorageGroups
	}
	// A model missing in one group must not hide findings for other groups.
	draft := in
	draft.DeviceGroups = slices.DeleteFunc(slices.Clone(in.DeviceGroups), func(g c.KickoffInteractiveDeviceGroup) bool {
		return scopes[value(g.NetworkGroup)].incomplete
	})
	if len(draft.DeviceGroups) > 0 {
		if len(draft.DeviceGroups) != len(in.DeviceGroups) && draft.SiteConstraints != nil {
			site := *draft.SiteConstraints
			site.ExternalLinks = nil // The local or remote may be in an unresolved group.
			storage := slices.DeleteFunc(slices.Clone(value(site.StorageGroups)), func(g c.KickoffSiteStorageGroup) bool {
				return scopes[g.NetworkGroup] == nil || scopes[g.NetworkGroup].incomplete
			})
			site.StorageGroups = &storage
			draft.SiteConstraints = &site
		}
		catalog := skill.EngineeringCatalog()
		design := primary
		if len(draft.DeviceGroups) != len(in.DeviceGroups) {
			design = ReferencePlans(draft, RecommendComputeProposal(draft, models), models)[0]
		}
		proposal := design.Proposal
		draft, scopedNetworks := ApplyReferenceRequirements(design.Input, proposal, models)
		for _, key := range keys {
			if !scopes[key].gpu || scopes[key].incomplete || slices.ContainsFunc(networks, func(n c.KickoffEffectiveComputeNetwork) bool {
				return n.NetworkGroup == key && n.ReferenceId != ""
			}) {
				continue
			}
			label := key
			if label == "" {
				label = local("默认网络组", "Default network group")
			}
			action("compute", label+" · "+local(
				"当前型号与组网要求没有得出唯一适用的参考。请核对计算网技术、架构及设备组。",
				"The selected hardware and network requirements do not resolve to a single applicable reference. Review compute technology, architecture and device groups."),
				"site", "network_requirements:compute:"+key)
		}
		sized, modeIssues := ApplyProposalModes(draft, proposal, models)
		sized = ApplyWiringLayout(sized, proposal, models)
		sized, suggestions := SizeSwitches(sized, proposal, models)
		requirements := networkRequirements(draft.SiteConstraints)
		for _, network := range scopedNetworks {
			label := network.NetworkGroup
			if label == "" {
				label = local("默认网络组", "Default network group")
			}
			technology := map[string]string{"roce": "RoCE", "ethernet": "Ethernet", "infiniband": "InfiniBand"}[string(network.Technology)]
			pattern := local("Rail 优化 Leaf–Spine", "Rail-optimized Leaf–Spine")
			if network.PatternId == "ethernet-dual-plane" {
				pattern = local("A/B 双平面", "A/B dual plane")
			}
			add("compute", fmt.Sprintf(local("%s · 核算方案 %s · %s", "%s · Sizing basis %s · %s"), label, technology, pattern))
			index := slices.IndexFunc(catalog.References, func(ref c.KickoffEngineeringReference) bool {
				return ref.ReferenceId == network.ReferenceId
			})
			if index < 0 {
				continue
			}
			var quantity int
			var kind string
			var platform string
			var model uuid.UUID
			for _, g := range draft.DeviceGroups {
				if value(g.NetworkGroup) == network.NetworkGroup && (g.AssetType == "server" || g.AssetType == "rack_scale_system") && usesGPUFabric(g.AssetType, hostPlanningRole(g)) {
					quantity += g.Quantity
					kind = g.AssetType
					platform = string(value(g.Platform))
					model = models[value(g.ModelRevisionId)].ModelId
				}
			}
			ref := catalog.References[index]
			if network.ReferenceId == "gb300-nvl72" && quantity > 0 {
				scoped := c.KickoffEngineeringProposal{ReferenceId: ref.ReferenceId, PatternIds: []string{network.PatternId}}
				if rule := skill.ReferenceWiringForModel(scoped, "gb300", model); rule != nil {
					layout := referenceDualLayout(rule, quantity)
					if !layout.usesLocalSpines || layout.minimumSpines > 0 {
						add("compute", fmt.Sprintf(local("%s · %d 柜，A/B 各保留四条 Rail，计算网至少需要 %d 台 Leaf、%d 台 Spine。", "%s · %d racks, four rails per plane, at least %d Leaf and %d Spine switches for compute."), label, quantity, layout.leafCount(rule, quantity), layout.minimumSpines))
					}
				}
				if scale, ok := skill.ArchitectureScale(ref.ReferenceId); ok && quantity > scale.DetailedNodes {
					add("compute", fmt.Sprintf(local("%s · %d 柜超过此参考的 %d 柜详细布线范围，请单独核对跨柜容量和上联层。", "%s · %d racks exceed the %d-rack detailed reference. Review inter-rack capacity and uplink tiers separately."), label, quantity, scale.DetailedNodes))
				}
				continue
			}
			if network.ReferenceId == "dgx-h200-superpod-ib" && quantity == dgxIBReferenceNodesWithUFM {
				add("compute", label+" · "+local("UFM 首档为 31 台计算主机，网络按 32 节点 SU 定容。", "The first UFM-equipped tier has 31 compute hosts and network capacity sized for a 32-node SU."))
			}
			accessSize := requirements[networkRequirementKey{network.NetworkGroup, "compute"}].AccessGroupNodes
			var access accessLayout
			if accessSize != nil {
				scoped := c.KickoffEngineeringProposal{ReferenceId: ref.ReferenceId, PatternIds: []string{network.PatternId}}
				access = rackAccessLayout(skill.ReferenceWiringForModel(scoped, platform, model), network.PatternId == "ethernet-dual-plane", int(*accessSize))
			}
			if access.groupNodes > 0 && network.PatternId != "ib-rail-leaf-spine" {
				option := access.option(quantity)
				add("compute", fmt.Sprintf(local("%s · %d 台服务器按每组 %d 台接入，参考接入预算为 %d 台 Leaf，每台主机 %d 条链路。", "%s · %d servers in groups of %d. Reference budget: %d Leaf switches and %d links per server."), label, quantity, option.GroupNodes, option.LeafCount, option.LinksPerNode))
			} else if finding := computeScaleShortfall(ref, quantity, kind, network.NetworkGroup, ref.ReferenceId); finding != nil {
				suggestions = append(suggestions, *finding)
			} else if quantity > 0 {
				unit := local("台 GPU 服务器", "GPU servers")
				if kind == "rack_scale_system" {
					unit = local("个 NVL72 整柜", "NVL72 racks")
				}
				scale, known := skill.ArchitectureScale(ref.ReferenceId)
				if known && quantity > scale.DetailedNodes {
					add("compute", fmt.Sprintf(local("%s · %d %s，详细布线覆盖 %d，公开规模表覆盖 %d；本期上联按实际端口核算。", "%s · %d %s; detailed wiring covers %d and the published component table covers %d. Uplinks are sized from actual ports."), label, quantity, unit, scale.DetailedNodes, scale.PublishedNodes))
				} else {
					add("compute", fmt.Sprintf(local("%s · %d %s，满足所选参考规模。", "%s · %d %s meet the selected reference size."), label, quantity, unit))
				}
			}
		}
		if in.ComputePattern != nil {
			for _, group := range sized.DeviceGroups {
				if scopes[value(group.NetworkGroup)].gpu && switchRolePending(group) {
					action("compute", group.GroupKey+" · "+switchRolePendingMessage(group.Quantity, language), "devices", group.GroupKey)
				}
			}
		}
		devices, _ := planningDevices(sized, models, Policy(sized))
		planes := map[string]computePlaneMask{}
		draftPairs, networkIssues := networkWithSite(devices, proposal, sized.SiteConstraints, placementRouting{recordSwitchPlane: func(key string, plane computePlaneMask) {
			planes[key] = plane
		}})
		if materials != nil {
			profiles := reviewOptics(sized, devices, draftPairs, makeCableIndex(materials, kinds), local, action)
			if len(profiles) > 0 {
				result.OpticProfiles = &profiles
			}
		}
		checkPlacement := len(sized.Resources) > 0 && len(draft.DeviceGroups) == len(in.DeviceGroups)
		if checkPlacement {
			policy := Policy(sized)
			racks, _ := makeRacks(sized, models, policy)
			reserveAssemblies(devices, racks, policy)
			refreshAssemblyGeometry(sized, racks, models)
			allocate(devices, racks, draftPairs, policy, sized, planes)
			racks = repairPlacement(devices, racks, sized, models, policy)
			if finding := rackExpansionFinding(devices, racks, sized, models, policy); finding != nil {
				zh, en, _ := strings.Cut(finding.Message, " / ")
				action("power", local(zh, en), "room", "")
			} else {
				unplaced := map[string]int{}
				var groups []string
				for _, d := range devices {
					if d.rack == "" && d.parent == "" {
						if unplaced[d.group] == 0 {
							groups = append(groups, d.group)
						}
						unplaced[d.group]++
					}
				}
				slices.Sort(groups)
				for _, group := range groups {
					action("power", fmt.Sprintf(local("%s · %d 台未找到可用柜位，请核对机房资源和落位限制。", "%s · %d devices have no available rack position; review room capacity and placement constraints."), group, unplaced[group]), "room", "")
				}
			}
		}
		for _, check := range computeNodeBandwidthFindings(proposal, devices, draftPairs, checkPlacement, sized.SiteConstraints) {
			if check.Code == "SITE_REQUIREMENT_COMPUTE_ACCESS" {
				networkIssues = append(networkIssues, check)
			}
		}
		deviceGroups := make(map[string]string, len(devices))
		for _, d := range devices {
			deviceGroups[d.key] = d.group
		}
		var relevant []c.KickoffPlanningIssue
		for _, item := range append(append(modeIssues, suggestions...), networkIssues...) {
			switch item.Code {
			case "REFERENCE_SCALE_ADAPTED", "REFERENCE_DUAL_PLANE_ADAPTED":
				continue
			case "OOB_MANAGEMENT_PORT_UNKNOWN", "ASSEMBLY_OOB_UPLINK_UNKNOWN", "OOB_UPLINK_CAPACITY_GAP", "UPLINK_CAPACITY_GAP":
				if group := deviceGroups[item.Subject]; group != "" {
					item.Subject = group
				}
			}
			relevant = append(relevant, item)
		}
		for _, item := range groupIssues(relevant) {
			area := "compute"
			plane := ""
			if item.Detail != nil {
				plane = value(item.Detail.Plane)
			}
			switch {
			case plane == "oob" || strings.Contains(item.Code, "OOB") || strings.HasSuffix(item.Subject, "oob_switch") ||
				strings.HasPrefix(item.Code, "SITE_HANDOFF_") && handoffPlanes[item.Subject] == "oob":
				area = "oob"
			case plane == "storage" || plane == "management" || strings.HasPrefix(item.Code, "SITE_") && plane != "compute" ||
				strings.HasPrefix(item.Code, "HOST_MANAGEMENT") || strings.Contains(item.Code, "STORAGE") ||
				strings.HasSuffix(item.Subject, ManagementSwitchRole) || strings.HasSuffix(item.Subject, "storage_switch"):
				area = "access"
			case strings.Contains(item.Code, "PORT_MODE"):
				area = "equipment"
			}
			message, en, ok := strings.Cut(item.Message, " / ")
			if language == "en" && ok {
				message = en
			}
			subject := item.Subject
			if subject == "" {
				subject = local("默认网络组", "Default network group")
			}
			if item.Count > 1 && item.Code != "SWITCH_QUANTITY_RECOMMENDED" && item.Code != "COMPUTE_SU_DEVICE_SHORTFALL" && item.Code != "COMPUTE_SWITCH_SPARES" {
				message = fmt.Sprintf("%s (%d)", message, item.Count)
			}
			check := subject + " · " + message
			if item.Severity == "info" {
				add(area, check)
				continue
			}
			switch {
			case item.Detail != nil && item.Detail.NetworkGroup != nil && plane != "" && strings.HasPrefix(item.Code, "SITE_REQUIREMENT_"):
				action(area, check, "site", "network_requirements:"+plane+":"+*item.Detail.NetworkGroup)
			case item.Detail != nil && item.Detail.NetworkGroup != nil && strings.HasPrefix(item.Code, "SITE_STORAGE_"):
				action(area, check, "site", "network_requirements:storage:"+*item.Detail.NetworkGroup)
			case strings.HasPrefix(item.Code, "SITE_HANDOFF_"):
				target := "external_links"
				if area == "oob" {
					target = "external_links_oob"
				}
				action(area, check, "site", target)
			case area == "equipment" || strings.Contains(item.Code, "PORT_UNKNOWN"):
				if item.Detail != nil && len(value(item.Detail.GroupKeys)) == 1 {
					action(area, check, "model", (*item.Detail.GroupKeys)[0])
				} else {
					action(area, check, "devices", "")
				}
			default:
				action(area, check, "devices", deviceGroups[item.Subject])
			}
		}
	}
	var sections []c.KickoffDeviceDemandSection
	for _, area := range []string{"equipment", "compute", "access", "oob", "power"} {
		if checks := findings[area]; len(checks) > 0 {
			sections = append(sections, c.KickoffDeviceDemandSection{Area: c.KickoffDeviceDemandSectionArea(area), Checks: checks})
		}
	}
	result.Checks, result.Sections = FlattenDeviceDemand(sections), &sections
	if len(actions) > 0 {
		result.Actions = &actions
	}
	return result
}

// CheckDeviceDemand preserves the flat findings used by older clients.
func CheckDeviceDemand(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, language string) []string {
	return FlattenDeviceDemand(DeviceDemand(in, models, language))
}

func FlattenDeviceDemand(sections []c.KickoffDeviceDemandSection) []string {
	checks := []string{}
	for _, section := range sections {
		checks = append(checks, section.Checks...)
	}
	return checks
}
