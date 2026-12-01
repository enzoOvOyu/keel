package planning

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func checkDevicePower(in c.KickoffInteractiveInput, models map[uuid.UUID]cm.CmdbModelRevision, local func(string, string) string, report func(check, focus, subject string)) bool {
	policy := Policy(in)
	var supplied, needed float64
	racks := make([]*float32, len(in.Resources))
	unknownRacks, unknownDevices := 0, 0
	unknownGroups, oversizedGroups := []string{}, []string{}
	var missingModelGroups []string
	knownDevices, estimatedDevices := 0, 0
	geometry, _ := makeRacks(in, models, policy)
	capacityByGroup := map[string]int{}
	for i, rack := range in.Resources {
		if value(rack.AvailablePowerW) > 0 {
			racks[i] = planningPowerLimit(rack, policy)
			supplied += float64(*racks[i])
		} else {
			unknownRacks++
		}
	}
	supplied, shared := constrainDemandPower(in, policy, racks, supplied)
	for _, group := range in.DeviceGroups {
		if group.Quantity <= 0 {
			continue
		}
		name := group.ModelDescription
		if name == "" {
			name = group.GroupKey
		}
		power, basis := planningPower(models[value(group.ModelRevisionId)], policy)
		if power == nil {
			missingModelGroups = append(missingModelGroups, group.GroupKey)
			unknownDevices += group.Quantity
			if !slices.Contains(unknownGroups, name) {
				unknownGroups = append(unknownGroups, name)
			}
			continue
		}
		if basis == referencePowerBasis {
			estimatedDevices += group.Quantity
		}
		knownDevices += group.Quantity
		needed += float64(*power) * float64(group.Quantity)

		model := models[value(group.ModelRevisionId)]
		height := value(model.Specification.UHeight)
		if height > 0 && group.AssetType != "rack_scale_system" && len(geometry) > 0 &&
			!value(group.SameRack) && group.FixedUStart == nil && len(value(group.FixedUPositions)) == 0 {
			face := string(value(group.MountingFace))
			if face == "" {
				face = "both"
			}
			d := device{group: group.GroupKey, model: model, kind: group.AssetType, height: height, face: face, power: power, groupInput: group}
			capacity := 0
			for _, candidate := range geometry {
				if !rackAllowed(group, candidate.input) {
					continue
				}
				rack := candidate.copyOccupancy()
				rack.sharedPower = nil // 分区总容量在独立检查中核算。
				for capacity < group.Quantity {
					start, _ := feasible(rack, d, policy)
					if start == 0 {
						break
					}
					d.start = start
					occupy(rack, d)
					capacity++
					if value(group.SeparateRacks) {
						break
					}
				}
				if capacity == group.Quantity {
					break
				}
			}
			if capacity < group.Quantity {
				capacityByGroup[group.GroupKey] = capacity
			}
		}

		// A site-wide surplus can still leave no single eligible cabinet for a device.
		minimum := *power
		if value(group.SameRack) || value(group.FixedRack) != "" {
			minimum *= float32(group.Quantity)
		}
		eligible, fits := false, false
		for i, rack := range in.Resources {
			if !rackAllowed(group, rack) {
				continue
			}
			eligible = true
			if racks[i] == nil || minimum <= *racks[i] {
				fits = true
				break
			}
		}
		if eligible && !fits {
			oversizedGroups = append(oversizedGroups, group.GroupKey)
		}
	}

	add := func(check string) { report(check, "", "") }
	room := func(check string) { report(check, "room", "") }
	switch {
	case len(racks) == 0:
		room(local("电力：请先添加机柜并填写单柜可用功率。", "Power: add racks and enter their available power first."))
	case estimatedDevices > 0:
		summary := local(
			"电力估算：已知机柜扣除 %.1f%% 预留后可用 %s kW，已纳入核算的设备预计需要 %s kW（含 %d 台设备的规划估算功耗）。",
			"Power estimate: known racks with %.1f%% reserve have %s kW; devices included in the calculation are estimated to need %s kW (includes planning estimates for %d devices).")
		add(fmt.Sprintf(summary, float64(value(policy.PowerReserveRatio))*100, demandKW(supplied), demandKW(needed), estimatedDevices))
		if unknownRacks == 0 && needed > supplied {
			room(fmt.Sprintf(local(
				"估算超出 %s kW，请调整机柜数量或可用功率。",
				"Estimated shortfall is %s kW. Adjust rack count or available power."), demandKW(needed-supplied)))
		}
	case unknownRacks == 0 && knownDevices > 0 && needed > supplied:
		room(fmt.Sprintf(local(
			"电力不足：%d 个机柜扣除 %.1f%% 预留后可用 %s kW，已知设备需 %s kW，至少缺 %s kW。请调整机柜数量或可用功率。",
			"Power shortfall: %d racks with %.1f%% reserve have %s kW; known demand is %s kW, at least %s kW short. Adjust rack count or available power."),
			len(racks), float64(value(policy.PowerReserveRatio))*100, demandKW(supplied), demandKW(needed), demandKW(needed-supplied)))
	case unknownRacks == 0 && unknownDevices == 0 && knownDevices > 0:
		summary := local(
			"电力总容量：%d 个机柜扣除 %.1f%% 预留后可用 %s kW，设备需 %s kW。总量充足，单柜落位仍以规划为准。",
			"Total power: %d racks with %.1f%% reserve have %s kW; demand is %s kW. Aggregate capacity is sufficient; rack placement is checked during planning.")
		if len(oversizedGroups) > 0 {
			summary = local(
				"电力总容量：%d 个机柜扣除 %.1f%% 预留后可用 %s kW，设备需 %s kW。请先解决下方单柜缺口。",
				"Total power: %d racks with %.1f%% reserve have %s kW; demand is %s kW. Resolve the cabinet-level shortfall below.")
		}
		if shared && len(oversizedGroups) == 0 {
			summary = local(
				"电力容量上界：%d 个机柜按 %.1f%% 预留及已登记的共享供电核算，上界 %s kW，设备需 %s kW。各分区实际负载在落位时核对。",
				"Power upper bound: %d racks with %.1f%% reserve and declared shared supply have up to %s kW; demand is %s kW. Zone loads are checked during placement.")
		}
		add(fmt.Sprintf(summary,
			len(racks), float64(value(policy.PowerReserveRatio))*100, demandKW(supplied), demandKW(needed)))
	default:
		add(fmt.Sprintf(local(
			"电力核算未齐：已知机柜扣除 %.1f%% 预留后可用 %s kW，已知设备需 %s kW。",
			"Power check incomplete: known racks with %.1f%% reserve have %s kW; known demand is %s kW."),
			float64(value(policy.PowerReserveRatio))*100, demandKW(supplied), demandKW(needed)))
	}
	if unknownRacks > 0 {
		room(fmt.Sprintf(local("请补充 %d 个机柜的可用功率。", "Enter available power for %d racks."), unknownRacks))
	}
	if unknownDevices > 0 {
		check := fmt.Sprintf(local("%d 台设备缺少所用口径的型号功耗（%s）。", "%d devices lack model power for the selected basis (%s)."),
			unknownDevices, firstDemandGroups(unknownGroups, local))
		if len(missingModelGroups) == 1 {
			report(check, "model", missingModelGroups[0])
		} else {
			report(check, "devices", "")
		}
	}
	if len(oversizedGroups) > 0 {
		room(fmt.Sprintf(local("单柜电力不足：%s。请调整落位限制或增加符合要求的机柜。", "Cabinet power is insufficient for %s. Adjust placement constraints or add suitable racks."),
			firstDemandGroups(oversizedGroups, local)))
	}
	for _, group := range in.DeviceGroups {
		if capacity, short := capacityByGroup[group.GroupKey]; short {
			room(fmt.Sprintf(local("%s：按当前 U 位、每柜上限、回路和预留，单独落位最多 %d/%d 台；请核对单柜功率、可用柜位或限密。",
				"%s: current U space, density and power can fit at most %d/%d devices from this group. Review rack power, free rack space or density."), group.GroupKey, capacity, group.Quantity))
		}
	}
	if shared {
		add(local(
			"已计入机房共享供电；启用 N−1 时采用已填写的故障后上限。",
			"Shared room supply is included. When N−1 is enabled, recorded failover limits apply."))
	}
	return len(capacityByGroup) > 0 || len(oversizedGroups) > 0 || knownDevices > 0 && unknownRacks == 0 && needed > supplied
}

// Sum disjoint shared zones with their actual limits. For overlapping zones an
// individual zone still bounds the total; avoid counting the same deficit twice.
func constrainDemandPower(in c.KickoffInteractiveInput, policy c.KickoffPlanningPolicy, limits []*float32, supplied float64) (float64, bool) {
	if in.SiteConstraints == nil || len(value(in.SiteConstraints.FacilityGroups)) == 0 {
		return supplied, false
	}
	racks := make([]*rack, 0, len(in.Resources))
	for _, input := range in.Resources {
		racks = append(racks, &rack{input: input})
	}
	bindSitePower(in.SiteConstraints, racks, policy.RequireNMinusOne)
	total, shared, overlap := float64(0), false, false
	zones := map[*sitePowerBudget]float64{}
	for i, rack := range racks {
		shared = shared || len(rack.sharedPower) > 0
		overlap = overlap || len(rack.sharedPower) > 1
		if limits[i] == nil {
			continue
		}
		capacity := *limits[i]
		for _, budget := range rack.sharedPower {
			capacity = min(capacity, budget.limit)
		}
		limits[i] = &capacity
		total += float64(capacity)
		for _, budget := range rack.sharedPower {
			zones[budget] += float64(capacity)
		}
	}
	bound := total
	for budget, available := range zones {
		shortfall := max(0, available-float64(budget.limit))
		if overlap {
			bound = min(bound, total-shortfall)
		} else {
			bound -= shortfall
		}
	}
	return bound, shared
}

func demandKW(watts float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.3f", watts/1000), "0"), ".")
}

func firstDemandGroups(groups []string, local func(string, string) string) string {
	if len(groups) <= 3 {
		return strings.Join(groups, "、")
	}
	return fmt.Sprintf(local("%s，另有 %d 项", "%s and %d more"), strings.Join(groups[:3], "、"), len(groups)-3)
}
