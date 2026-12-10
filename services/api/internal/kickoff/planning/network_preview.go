package planning

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

type previewPool struct {
	models int
	ports  []cm.CmdbPortTemplate
}

func (p *previewPool) add(ports []cm.CmdbPortTemplate) {
	p.models++
	p.ports = append(p.ports, ports...)
}

// NetworkLinkPreview works on distinct model templates. Rates describe compatible
// endpoint capabilities, before any port reservation, placement or cable matching.
func NetworkLinkPreview(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffNetworkLinkPreview {
	out := networkLinkPreview(in, group, models, nil)
	choices := previewComputeArchitectures(in, group, models)
	if len(choices) > 0 {
		out[0].ComputeArchitectures = &choices
	}
	return out
}

// A source-supported logical plan can be selected before the project optical schedule exists.
func SelectableArchitecture(choice c.KickoffComputeArchitectureChoice) bool {
	return value(choice.Feasible) || selectableRubinReference(choice)
}

// ArchitecturePreview includes candidates and an independently calculated preview for each.
func ArchitecturePreview(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, supported ...[]string) []c.KickoffNetworkLinkPreview {
	out := networkLinkPreview(in, group, models, nil)
	// In a knowledge-backed request the baseline is a capability preview.
	// A compute recommendation comes only from a supported candidate below.
	if len(supported) > 0 {
		out[0].EffectiveCompute = nil
		out[0].EffectiveComputeRequirement = nil
	}
	choices := architectureOptions(in, group, models, true, supported...)
	if len(choices) > 0 {
		for i := range choices {
			choice := &choices[i]
			if (choice.ReferenceSizing == nil && choice.ReferenceLayout == nil) || choice.DeviceGroups == nil {
				continue
			}
			draft := setRubinDesignGroup(in, group, *choice)
			if choice.ReferenceSizing != nil {
				draft = applyRubinSwitchModes(draft, models, map[string]bool{group: true})
			}
			proposal := RecommendComputeProposal(draft, models)
			choice.Preview = ptr(networkLinkPreview(draft, group, models, &proposal))
		}
		out[0].ComputeArchitectures = &choices
		top := 0
		if len(supported) > 0 {
			rank := func(choice c.KickoffComputeArchitectureChoice) int {
				switch {
				case value(choice.Feasible):
					return 0
				case selectableRubinReference(choice):
					return 1
				default:
					return 3
				}
			}
			slices.SortStableFunc(choices, func(a, b c.KickoffComputeArchitectureChoice) int {
				if difference := rank(a) - rank(b); difference != 0 {
					return difference
				}
				return slices.Index(supported[0], a.Reference.ReferenceId) - slices.Index(supported[0], b.Reference.ReferenceId)
			})
			if rank(choices[0]) == 3 {
				top = -1
			}
		}
		if top >= 0 {
			out[0].RecommendedArchitectureId = choices[top].ArchitectureId
			if len(supported) > 0 {
				for _, link := range value(choices[top].Preview) {
					if link.Link == "compute_access" {
						out[0].EffectiveCompute = link.EffectiveCompute
						out[0].EffectiveComputeRequirement = link.EffectiveComputeRequirement
						break
					}
				}
			}
		}
	} else if slices.ContainsFunc(in.DeviceGroups, func(g c.KickoffInteractiveDeviceGroup) bool {
		return g.Quantity > 0 && value(g.NetworkGroup) == group && usesGPUFabric(g.AssetType, hostPlanningRole(g))
	}) && !scheduledComputeGroups(in)[group] {
		out[0].ArchitectureMissing = ptr("未匹配可执行参考，请核对已发布型号、技术和端口模式 / No executable reference matches the published model, transport and port modes")
		hosts, _ := architectureHosts(in, group)
		for _, host := range hosts {
			m := models[value(host.ModelRevisionId)]
			if skill.RequiresNodeProgram(m) && skill.NodeProgram(m) == nil {
				out[0].ArchitectureMissing = ptr(fmt.Sprintf("本草稿绑定的知识包未收录 %s 所选型号修订的接线规则。请在包含该修订的知识包下创建方案。 / The selected hardware revision has no wiring program in this draft’s knowledge pack.", host.ModelDescription))
				break
			}
		}
	}
	return out
}

func networkLinkPreview(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, selected *c.KickoffEngineeringProposal) []c.KickoffNetworkLinkPreview {
	var compute, leaves, spines, cores, managed, managementSwitches, storageHosts, storageSystems, storageSwitches, storageShared, bmc, oob, oobAccessUplinks, oobCore previewPool
	input, rule, networks := previewGroupInput(in, group, models, selected)
	modes := siteStorageModes(input.SiteConstraints)
	mode := modes[group]
	if len(modes) == 0 && value(in.IncludeStorage) {
		mode = "dedicated"
	}
	var rackAccessRates []int64
	var effectiveStorage *c.KickoffSiteStorageGroup
	for _, plan := range value(value(input.SiteConstraints).StorageGroups) {
		if plan.NetworkGroup == group {
			effectiveStorage = &plan
			break
		}
	}
	storage := storagePlans(input.SiteConstraints)
	storageIntent := storage[group].Intent
	storageDemand := storageFrontDemands(input.DeviceGroups, models, storage)[group]
	computeRequirement := networkRequirements(input.SiteConstraints)[networkRequirementKey{group, "compute"}]
	rubinNCP := value(computeRequirement.ComputeReference) == rubinNCPReference
	computeSwitchPorts := func(model cm.CmdbModelRevision) []cm.CmdbPortTemplate {
		ports := planningSwitchSlots(model, "compute")
		if rubinNCP && str(Ext(model), "manufacturer_part_number") == rubinNCPImplementations[2].partNumber {
			for _, cage := range value(model.PortTemplates) {
				if isRubinNativeCage(cage) {
					ports = append(ports, rubinNativePort(cage, 1))
					break
				}
			}
		}
		if rule != nil {
			return referenceSwitchPorts(rule, model, ports)
		}
		return ports
	}
	for _, g := range input.DeviceGroups {
		revision := models[value(g.ModelRevisionId)]
		if len(value(g.PortModes)) == 0 {
			if modes := selectedStorageSwitchModes(g, revision, storageIntent, storageDemand); len(modes) > 0 {
				g.PortModes = &modes
			}
		}
		model, _ := planningModel(g, revision)
		if g.AssetType == "switch" {
			role := switchGroupRole(g)
			switch role {
			case "leaf":
				leaves.add(computeSwitchPorts(model))
			case "spine":
				spines.add(computeSwitchPorts(model))
			case "super_spine":
				cores.add(planningSwitchSlots(model, "compute"))
			case ManagementSwitchRole:
				managementSwitches.add(planningSwitchSlots(model, "management"))
			case "storage_switch":
				storageSwitches.add(planningSwitchSlots(model, "storage"))
			case "oob_switch":
				oob.add(planningSwitchSlots(model, "oob"))
				oobAccessUplinks.add(oobUplinkSlots(model, false))
			case OOBUplinkRole:
				oobCore.add(oobUplinkSlots(model, false))
			}
			if oobEndpoint(g.AssetType, role) {
				bmc.add(endpointSlots(model, "oob", true))
			}
			continue
		}
		if !storagePlanningTarget(g.AssetType) && g.AssetType != "rack_scale_system" {
			continue
		}
		role := hostPlanningRole(g)
		if usesGPUFabric(g.AssetType, role) {
			compute.add(previewHostPorts(g, model, models, "compute", mode))
		}
		managed.add(previewHostPorts(g, model, models, "management", mode))
		storagePorts := previewHostPorts(g, model, models, "storage", mode)
		asset := device{kind: g.AssetType, role: role, model: model}
		if storageAppliance(asset) {
			if !storageBackendOnly(asset, storagePorts) {
				storageSystems.add(storagePorts)
				storageShared.add(siteAccessSlots(nil, storagePorts, "converged"))
			}
		} else {
			storageHosts.add(storagePorts)
			storageShared.add(siteAccessSlots(nil, storagePorts, "converged"))
		}
		if g.AssetType != "rack_scale_system" {
			bmc.add(append(previewHostPorts(g, model, models, "oob", mode), Slots(model, "shared_management_ipmi")...))
		} else {
			var internalHosts, internalSwitches previewPool
			for _, member := range value(model.AssemblyTemplates) {
				if member.Quantity <= 0 {
					continue
				}
				memberModel := assemblyMemberModel(model, member, models)
				if member.AssetType == "switch" && templateAllowsPurpose(member, "oob") {
					internalSwitches.add(switchSlots(memberModel, "oob"))
					oobAccessUplinks.add(oobUplinkSlots(memberModel, true))
					continue
				}
				ports := append(endpointSlots(memberModel, "oob", false), Slots(memberModel, "shared_management_ipmi")...)
				if len(ports) > 0 {
					internalHosts.add(ports)
				}
			}
			rackAccessRates = append(rackAccessRates, previewRates("oob_access", internalHosts, internalSwitches, "ethernet", true).SpeedsBps...)

		}
	}

	technology := string(input.NetworkTechnology)
	if value(input.ComputePattern) == "ib-rail-leaf-spine" {
		technology = "infiniband"
	}
	switch technology {
	case "", "recommend":
		technology = ""
	case "infiniband":
	default:
		technology = "ethernet"
	}
	out := []c.KickoffNetworkLinkPreview{
		previewRates("compute_access", compute, leaves, technology, false),
		previewRates("compute_uplink", leaves, spines, technology, false),
		previewRates("management_access", managed, managementSwitches, "ethernet", true),
	}
	if len(networks) > 0 {
		out[0].EffectiveCompute = &networks[0]
		if req, ok := networkRequirements(input.SiteConstraints)[networkRequirementKey{group, "compute"}]; ok {
			out[0].EffectiveComputeRequirement = &req
		}
	}

	if cores.models > 0 {
		out = append(out, previewRates("compute_core_uplink", spines, cores, technology, false))
	}
	switch mode {
	case "dedicated":
		out = append(out,
			previewStorageRates("storage_access", storageHosts, storageSwitches, storageIntent),
			previewStorageRates("storage_appliance_access", storageSystems, storageSwitches, storageIntent),
		)
	case "converged":
		out = append(out, previewRates("storage_converged", storageShared, managementSwitches, "ethernet", true))
	}
	if effectiveStorage != nil {
		for i := range out {
			switch out[i].Link {
			case "storage_access", "storage_appliance_access", "storage_converged":
				out[i].EffectiveStorageRequirement = effectiveStorage
			}
		}
	}
	if in.IncludeOob == nil || *in.IncludeOob {
		access := previewRates("oob_access", bmc, oob, "ethernet", true)
		if rows := assemblyWiringLines(input.DeviceGroups, models); len(rows) > 0 {
			access.AssemblyWiring = &rows
		}
		if len(rackAccessRates) > 0 && oob.models == 0 {
			slices.Sort(rackAccessRates)
			access.SpeedsBps, access.State = slices.Compact(rackAccessRates), "compatible"
		}
		out = append(out, access,
			previewRates("oob_uplink", oobAccessUplinks, oobCore, "ethernet", false),
		)
	}
	return out
}

func previewGroupInput(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision, selected *c.KickoffEngineeringProposal) (c.KickoffInteractiveInput, *skill.WiringProfile, []c.KickoffEffectiveComputeNetwork) {
	in.DeviceGroups = slices.DeleteFunc(slices.Clone(in.DeviceGroups), func(device c.KickoffInteractiveDeviceGroup) bool {
		return value(device.NetworkGroup) != group || device.Quantity < 1
	})
	proposal := RecommendComputeProposal(in, models)
	if selected != nil {
		proposal = *selected
	} else {
		design := ReferencePlans(in, proposal, models)[0]
		in, proposal = design.Input, design.Proposal
	}
	resolved, networks := ApplyReferenceRequirements(in, proposal, models)
	req := networkRequirements(in.SiteConstraints)[networkRequirementKey{group, "compute"}]
	if value(req.ComputeReference) == rubinNCPReference {
		resolved.NetworkTechnology = "roce"
		pattern := c.KickoffInteractiveInputComputePattern("roce-rail-leaf-spine")
		resolved.ComputePattern = &pattern
		return resolved, nil, []c.KickoffEffectiveComputeNetwork{{
			NetworkGroup: group, ReferenceId: rubinNCPReference, Technology: "roce", PatternId: string(pattern),
		}}
	}
	if len(networks) == 0 {
		if req.ComputeTechnology != nil {
			resolved.NetworkTechnology = c.KickoffInteractiveInputNetworkTechnology(*req.ComputeTechnology)
		}
		result, _ := ApplyProposalModes(resolved, proposal, models)
		return result, nil, nil
	}
	pattern := c.KickoffInteractiveInputComputePattern(networks[0].PatternId)
	resolved.ComputePattern = &pattern
	resolved.NetworkTechnology = c.KickoffInteractiveInputNetworkTechnology(networks[0].Technology)
	result, _ := ApplyProposalModes(resolved, proposal, models)
	rule, _ := referenceForGroups(proposal, result.DeviceGroups, models)
	return result, rule, networks
}

// Use the generator's exact host and switch matching when presenting alternatives.
// The current selection constrains generation, while this list allows replacing it.
func previewComputeArchitectures(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffComputeArchitectureChoice {
	var hosts []c.KickoffInteractiveDeviceGroup
	for _, device := range in.DeviceGroups {
		if value(device.NetworkGroup) == group && device.Quantity > 0 &&
			(device.AssetType == "server" || device.AssetType == "rack_scale_system") &&
			usesGPUFabric(device.AssetType, hostPlanningRole(device)) {
			hosts = append(hosts, device)
		}
	}
	if len(hosts) == 0 {
		return nil
	}
	in.NetworkTechnology, in.ComputePattern = "recommend", nil
	if in.SiteConstraints != nil {
		site := *in.SiteConstraints
		requirements := slices.Clone(value(site.NetworkRequirements))
		for i := range requirements {
			req := &requirements[i]
			if req.NetworkGroup == group && req.Plane == c.KickoffRequirementCompute {
				req.ComputeReference, req.ComputePattern, req.ComputeTechnology = nil, nil, nil
			}
		}
		site.NetworkRequirements = &requirements
		in.SiteConstraints = &site
	}
	var choices []c.KickoffComputeArchitectureChoice
	for _, ref := range exactSUReferences(in, models, group, hosts, skill.EngineeringCatalog()) {
		pattern := value(ref.RecommendedComputePattern)
		technology := c.KickoffComputeArchitectureChoiceTechnology("roce")
		if pattern == "ib-rail-leaf-spine" {
			technology = "infiniband"
		}
		choices = append(choices, c.KickoffComputeArchitectureChoice{
			Reference: ref, PatternId: pattern, Technology: technology,
		})
	}
	return choices
}

func previewStorageRates(link c.KickoffNetworkLinkPreviewLink, host, switches previewPool, intent *c.StorageNetworkIntent) c.KickoffNetworkLinkPreview {
	preview := previewRates(link, host, switches, storageTechnology(intent), false)
	if link == "storage_access" || link == "storage_appliance_access" {
		preview.CompatibleSpeedsBps = ptr(preview.SpeedsBps)
	}
	if intent != nil && preview.State == "compatible" {
		target := int64(storageSideRate(intent, link == "storage_appliance_access")) * 1_000_000_000
		if slices.Contains(preview.SpeedsBps, target) {
			preview.SpeedsBps = []int64{target}
		} else {
			preview.SpeedsBps = []int64{}
			preview.State = "incompatible"
		}
	}
	return preview
}

func previewHostPorts(g c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision, models map[uuid.UUID]cm.CmdbModelRevision, purpose, mode string) []cm.CmdbPortTemplate {
	if g.AssetType != "rack_scale_system" {
		return trayAccessSlots(device{kind: g.AssetType, model: model, groupInput: g}, purpose, mode)
	}
	var out []cm.CmdbPortTemplate
	for _, member := range value(model.AssemblyTemplates) {
		if !templateAllowsPurpose(member, purpose) && !(purpose == "management" && member.AssetType == "compute_tray") {
			continue
		}
		memberInput := g
		memberInput.StorageBondPorts = memberStorageBondPorts(g, member)
		memberModel := assemblyMemberModel(model, member, models)
		if purpose == "compute" && member.AssetType == "compute_tray" {
			memberModel = applyRubinTrayMode(memberModel)
		}
		d := device{referenceModelID: model.ModelId, kind: string(member.AssetType), model: memberModel, groupInput: memberInput}
		out = append(out, trayAccessSlots(d, purpose, mode)...)
	}
	return out
}

func previewRates(link c.KickoffNetworkLinkPreviewLink, a, b previewPool, technology string, checkMedia bool) c.KickoffNetworkLinkPreview {
	result := c.KickoffNetworkLinkPreview{Link: link, SpeedsBps: []int64{}}
	if a.models == 0 || b.models == 0 {
		result.State = "endpoint_missing"
		return result
	}
	type capability struct {
		rate       int64
		ib, copper bool
	}
	collect := func(ports []cm.CmdbPortTemplate) (int, map[capability]struct{}) {
		positive := 0
		rates := map[capability]struct{}{}
		for _, port := range ports {
			for _, bps := range port.SupportedSpeedBps {
				if bps <= 0 {
					continue
				}
				positive++
				for _, proto := range []string{"ethernet", "infiniband"} {
					if (technology == "" || technology == proto) && networkPort(port, proto) {
						rates[capability{rate: int64(bps), ib: proto == "infiniband", copper: checkMedia && isCopperAccess(port)}] = struct{}{}
					}
				}
			}
		}
		return positive, rates
	}
	nA, left := collect(a.ports)
	nB, right := collect(b.ports)
	if nA == 0 || nB == 0 {
		result.State = "rate_unknown"
		return result
	}
	shared := map[int64]bool{}
	for key := range left {
		if _, ok := right[key]; ok {
			shared[key.rate] = true
		}
	}
	for rate := range shared {
		result.SpeedsBps = append(result.SpeedsBps, rate)
	}
	slices.Sort(result.SpeedsBps)
	result.State = "compatible"
	if len(result.SpeedsBps) == 0 {
		result.State = "incompatible"
	}
	return result
}
