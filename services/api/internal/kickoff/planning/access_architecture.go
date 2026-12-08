package planning

import (
	"maps"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// Published CMDB product identities. Individual revision port templates still
// determine the usable transport, rates and expected members.
var storageProductSolutions = map[uuid.UUID]c.StorageNetworkIntentSolution{
	uuid.MustParse("8aed5313-2599-4add-ba77-52ac17a28fa8"): "ddn_ai400x3",
	uuid.MustParse("697b7b11-a72a-4688-92c7-1e3c3f6363f0"): "dell_powerscale_f710",
	uuid.MustParse("fda1e4c5-67c2-4943-8ad7-e00beeccd024"): "vast_dase",
}

// ResolveAccessArchitecture turns selected inventory into the southbound
// storage intent used by both preview and generation. Explicit group settings
// always win. A storage appliance alone never authorizes a shared data fabric.
func ResolveAccessArchitecture(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision) c.KickoffInteractiveInput {
	site := value(in.SiteConstraints)
	plans := slices.Clone(value(site.StorageGroups))
	configured := siteStorageModes(in.SiteConstraints)
	groups := map[string][]c.KickoffInteractiveDeviceGroup{}
	for _, g := range in.DeviceGroups {
		group := value(g.NetworkGroup)
		if g.Quantity > 0 && configured[group] == "" {
			groups[group] = append(groups[group], g)
		}
	}
	for _, group := range slices.Sorted(maps.Keys(groups)) {
		devices := groups[group]
		if !hasNetworkRole(devices, "storage_switch") {
			// A CPU or management group can share storage only when its
			// selected NICs explicitly declare shared access.
			if !value(in.IncludeStorage) && hasNetworkRole(devices, ManagementSwitchRole) && sharedStorageIntent(devices, models) {
				plans = append(plans, c.KickoffSiteStorageGroup{NetworkGroup: group, Mode: "converged"})
				continue
			}
			if !slices.ContainsFunc(devices, func(g c.KickoffInteractiveDeviceGroup) bool {
				d := device{kind: g.AssetType, role: hostPlanningRole(g), model: models[value(g.ModelRevisionId)]}
				return storageAppliance(d) && !storageBackendOnly(d, Slots(d.model, "storage"))
			}) {
				continue
			}
		}
		plan := c.KickoffSiteStorageGroup{NetworkGroup: group, Mode: "dedicated", Source: ptr(c.KickoffSiteStorageGroupSourceProject)}
		plan.Intent = automaticStorageIntent(devices, models)
		plans = append(plans, plan)
	}
	if len(plans) != len(value(site.StorageGroups)) {
		site.StorageGroups = &plans
		in.SiteConstraints = &site
	}
	return in
}

func hasNetworkRole(devices []c.KickoffInteractiveDeviceGroup, role string) bool {
	return slices.ContainsFunc(devices, func(g c.KickoffInteractiveDeviceGroup) bool {
		return g.AssetType == "switch" && switchGroupRole(g) == role
	})
}

func sharedStorageIntent(devices []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) bool {
	var shared, management previewPool
	explicit := false
	for _, g := range devices {
		model, _ := planningModel(g, models[value(g.ModelRevisionId)])
		if g.AssetType == "switch" {
			if switchGroupRole(g) == ManagementSwitchRole {
				management.add(planningSwitchSlots(model, "management"))
			}
			continue
		}
		role := hostPlanningRole(g)
		appliance := storageAppliance(device{kind: g.AssetType, role: role})
		ports := previewHostPorts(g, model, models, "storage", "converged")
		if appliance && storageBackendOnly(device{model: model}, ports) {
			continue
		}
		if appliance {
			explicit = true
		}
		compatible := siteAccessSlots(nil, ports, "converged")
		if appliance && len(compatible) == 0 || !appliance && len(ports) > len(compatible) {
			return false
		}
		if len(compatible) > 0 {
			shared.add(compatible)
		}
	}
	return explicit && len(previewRates("storage_converged", shared, management, "ethernet", true).SpeedsBps) > 0
}

func automaticStorageIntent(devices []c.KickoffInteractiveDeviceGroup, models map[uuid.UUID]cm.CmdbModelRevision) *c.StorageNetworkIntent {
	var clientPools, appliancePools []previewPool
	var switches previewPool
	solution := c.StorageNetworkIntentSolutionCustom
	knownProducts := map[c.StorageNetworkIntentSolution]bool{}
	for _, g := range devices {
		model, _ := planningModel(g, models[value(g.ModelRevisionId)])
		if g.AssetType == "switch" {
			if switchGroupRole(g) == "storage_switch" {
				ports := planningSwitchSlots(model, "storage")
				if len(value(g.PortModes)) == 0 {
					var breakout []cm.CmdbPortTemplate
					for _, port := range ports {
						for _, mode := range value(port.BreakoutModes) {
							if mode.ChildCount > 1 && mode.ChildSpeedBps > 0 {
								child := port
								child.SupportedSpeedBps = []int{mode.ChildSpeedBps}
								breakout = append(breakout, child)
							}
						}
					}
					ports = append(ports, breakout...)
				}
				switches.add(ports)
			}
			continue
		}
		asset := device{kind: g.AssetType, role: hostPlanningRole(g), model: model}
		ports := previewHostPorts(g, model, models, "storage", "dedicated")
		pool := previewPool{models: 1, ports: ports}
		if storageAppliance(asset) {
			if storageBackendOnly(asset, ports) {
				continue
			}
			product := storageProductSolutions[model.ModelId]
			if product == "" {
				product = c.StorageNetworkIntentSolutionCustom
			}
			knownProducts[product] = true
			appliancePools = append(appliancePools, pool)
		} else if len(ports) > 0 {
			clientPools = append(clientPools, pool)
		}
	}
	if len(knownProducts) == 1 {
		for product := range knownProducts {
			solution = product
		}
	}
	best := func(pools []previewPool, transport string) int {
		var common []int64
		for i, pool := range pools {
			rates := previewRates("storage_access", pool, switches, transport, true).SpeedsBps
			if i == 0 {
				common = rates
			} else {
				common = slices.DeleteFunc(common, func(rate int64) bool { return !slices.Contains(rates, rate) })
			}
		}
		if len(common) == 0 {
			return 0
		}
		return int(common[len(common)-1] / 1_000_000_000)
	}
	for _, technology := range []string{"ethernet", "infiniband"} {
		host, appliance := best(clientPools, technology), best(appliancePools, technology)
		if len(clientPools) > 0 && host == 0 || len(appliancePools) > 0 && appliance == 0 || host == 0 && appliance == 0 {
			continue
		}
		intent := &c.StorageNetworkIntent{
			Solution: solution, Transport: c.StorageNetworkIntentTransport(technology), LinkGbps: appliance,
		}
		if appliance == 0 {
			intent.LinkGbps = host
		} else if host > 0 && host != appliance {
			intent.HostLinkGbps = &host
		}
		// The AI400X3 Ethernet reference is a RoCEv2 deployment. Generic
		// Ethernet and other appliances do not inherit its protocol.
		if technology == "ethernet" && solution == "ddn_ai400x3" {
			intent.Transport, intent.RoceVersion = "roce", ptr(2)
		}
		return intent
	}
	return nil
}
