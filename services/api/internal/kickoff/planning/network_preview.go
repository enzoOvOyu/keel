package planning

import (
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
	var compute, leaves, spines, cores, managed, managementSwitches, storageHosts, storageSystems, storageSwitches, storageShared, bmc, oob, oobAccessUplinks, oobCore previewPool
	mode, exists := siteStorageModes(in.SiteConstraints)[group]
	if !exists && value(in.IncludeStorage) {
		mode = "dedicated"
	}
	storageIntent := storagePlans(in.SiteConstraints)[group].Intent
	input, rule := previewGroupInput(in, group, models)
	computeSwitchPorts := func(model cm.CmdbModelRevision) []cm.CmdbPortTemplate {
		ports := planningSwitchSlots(model, "compute")
		if rule != nil {
			return referenceSwitchPorts(rule, model, ports)
		}
		return ports
	}
	for _, g := range input.DeviceGroups {
		revision := models[value(g.ModelRevisionId)]
		if len(value(g.PortModes)) == 0 {
			if modes := selectedStorageSwitchModes(g, revision, storageIntent); len(modes) > 0 {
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
			if role != "oob_switch" && role != OOBUplinkRole {
				bmc.add(endpointSlots(model, "oob", true))
			}
			continue
		}
		if !storagePlanningTarget(g.AssetType) && g.AssetType != "rack_scale_system" {
			continue
		}
		role := hostPlanningRole(g)
		if usesGPUFabric(g.AssetType, role) {
			compute.add(previewHostPorts(g, model, models, "compute"))
		}
		managed.add(previewHostPorts(g, model, models, "management"))
		storagePorts := previewHostPorts(g, model, models, "storage")
		asset := device{kind: g.AssetType, role: role, model: model}
		if storageAppliance(asset) {
			if !storageBackendOnly(asset, storagePorts) {
				storageSystems.add(storagePorts)
			}
		} else {
			storageHosts.add(storagePorts)
			storageShared.add(siteAccessSlots(nil, storagePorts, "converged"))
		}
		if g.AssetType != "rack_scale_system" {
			bmc.add(previewHostPorts(g, model, models, "oob"))
		} else {
			for _, member := range value(model.AssemblyTemplates) {
				if member.AssetType == "switch" && templateAllowsPurpose(member, "oob") {
					oobAccessUplinks.add(oobUplinkSlots(assemblyMemberModel(model, member, models), true))
				}
			}
		}
	}

	technology := string(in.NetworkTechnology)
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
	if in.IncludeOob == nil || *in.IncludeOob {
		out = append(out,
			previewRates("oob_access", bmc, oob, "ethernet", true),
			previewRates("oob_uplink", oobAccessUplinks, oobCore, "ethernet", false),
		)
	}
	return out
}

func previewGroupInput(in c.KickoffInteractiveInput, group string, models map[uuid.UUID]cm.CmdbModelRevision) (c.KickoffInteractiveInput, *skill.WiringProfile) {
	in.DeviceGroups = slices.DeleteFunc(slices.Clone(in.DeviceGroups), func(device c.KickoffInteractiveDeviceGroup) bool {
		return value(device.NetworkGroup) != group || device.Quantity < 1
	})
	var reference string
	for _, device := range in.DeviceGroups {
		if !usesGPUFabric(device.AssetType, hostPlanningRole(device)) {
			continue
		}
		id := skill.PreferredReference(string(value(device.Platform)), models[value(device.ModelRevisionId)].ModelId)
		if id == "" || reference != "" && reference != id {
			return in, nil
		}
		reference = id
	}
	for _, ref := range skill.EngineeringCatalog().References {
		if ref.ReferenceId != reference {
			continue
		}
		for _, pattern := range ref.PatternIds {
			if pattern != "ib-rail-leaf-spine" && pattern != "ethernet-dual-plane" && pattern != "roce-rail-leaf-spine" {
				continue
			}
			if in.ComputePattern == nil {
				if in.NetworkTechnology == "infiniband" && pattern != "ib-rail-leaf-spine" ||
					(in.NetworkTechnology == "roce" || in.NetworkTechnology == "ethernet") && pattern == "ib-rail-leaf-spine" {
					return in, nil
				}
				mode := c.KickoffInteractiveInputComputePattern(pattern)
				in.ComputePattern = &mode
			}
			mode := string(*in.ComputePattern)
			proposal := c.KickoffEngineeringProposal{ReferenceId: reference, PatternIds: []string{mode}}
			result, _ := ApplyProposalModes(in, proposal, models)
			rule, _ := referenceForGroups(proposal, result.DeviceGroups, models)
			return result, rule
		}
	}
	return in, nil
}

func previewStorageRates(link c.KickoffNetworkLinkPreviewLink, host, switches previewPool, intent *c.StorageNetworkIntent) c.KickoffNetworkLinkPreview {
	preview := previewRates(link, host, switches, storageTechnology(intent), false)
	if intent != nil && preview.State == "compatible" {
		target := int64(intent.LinkGbps) * 1_000_000_000
		if slices.Contains(preview.SpeedsBps, target) {
			preview.SpeedsBps = []int64{target}
		} else {
			preview.SpeedsBps = []int64{}
			preview.State = "incompatible"
		}
	}
	return preview
}

func previewHostPorts(g c.KickoffInteractiveDeviceGroup, model cm.CmdbModelRevision, models map[uuid.UUID]cm.CmdbModelRevision, purpose string) []cm.CmdbPortTemplate {
	if g.AssetType != "rack_scale_system" {
		return deviceEndpointSlots(device{kind: g.AssetType, model: model, groupInput: g}, purpose)
	}
	var out []cm.CmdbPortTemplate
	for _, member := range value(model.AssemblyTemplates) {
		if !templateAllowsPurpose(member, purpose) {
			continue
		}
		ports := endpointSlots(assemblyMemberModel(model, member, models), purpose, member.AssetType == "switch")
		if purpose == "storage" {
			ports = filteredStorageSlots(ports, value(memberStorageBondPorts(g, member)))
		}
		out = append(out, ports...)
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
