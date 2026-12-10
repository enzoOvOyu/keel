package planning

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// 设备继承已确认的网络意图。整项目的试算回执只属于方案，否则摘要会包含自身。
func planningRequirementJSON(requirement c.KickoffSiteNetworkRequirement) string {
	if requirement.ConfirmedDesign != nil {
		design := *requirement.ConfirmedDesign
		design.Delivery = nil
		requirement.ConfirmedDesign = &design
	}
	b, _ := json.Marshal(requirement)
	return string(b)
}

// Spare switches remain in the approved device inventory without consuming
// rack space, power, ports or implementation connections in this generation.
func PlannedSpareRecords(in c.KickoffInteractiveInput, findings []c.KickoffPlanningIssue) []c.KickoffPlanningRecord {
	groups := make(map[string]c.KickoffInteractiveDeviceGroup, len(in.DeviceGroups))
	for _, group := range in.DeviceGroups {
		groups[group.GroupKey] = group
	}
	var out []c.KickoffPlanningRecord
	for _, finding := range findings {
		if finding.Code != "COMPUTE_SWITCH_SPARES" && finding.Code != "MANAGEMENT_SWITCH_SPARES" {
			continue
		}
		group := groups[finding.Subject]
		out = append(out, c.KickoffPlanningRecord{RecordKey: "05-demand:spare:" + group.GroupKey, Kind: "demand", Label: group.GroupKey,
			Status: "planned_spare", GroupKey: &group.GroupKey, AssetType: ptr("switch"), DeviceRole: group.Role,
			ModelLabel: &group.ModelDescription, ModelRevisionId: group.ModelRevisionId, Quantity: &finding.Count,
			PurchaseQuantity: &finding.Count, Procurement: ptr(c.KickoffPlanningRecordProcurement("purchase"))})
		for i := 0; i < finding.Count; i++ {
			name := fmt.Sprintf("%s-SPARE-%05d", group.GroupKey, i+1)
			attrs := map[string]any{"display_name": name, "asset_type": "switch", "device_role": value(group.Role),
				"engineering": map[string]string{"planning.inventory_role": "spare"}}
			out = append(out, c.KickoffPlanningRecord{RecordKey: "10-device:" + name, Kind: "device", Label: name,
				Status: "planned_spare", GroupKey: &group.GroupKey, AssetType: ptr("switch"), DeviceRole: group.Role,
				ModelLabel: &group.ModelDescription, ModelRevisionId: group.ModelRevisionId,
				Procurement: ptr(c.KickoffPlanningRecordProcurement("purchase")), Item: item("device:"+name, "device", attrs, group.ModelRevisionId)})
		}
	}
	return out
}

// 落位完成后统一输出机柜、设备与需求，保留待确认信息和稳定记录键。
func placementRecords(solution *c.KickoffPlanningSolution, ds []device, rs []*rack, policy c.KickoffPlanningPolicy, site ...*c.KickoffSitePlanningConstraints) []c.KickoffPlanningRecord {
	storageGroups := map[string]c.KickoffSiteStorageGroup{}
	var requirements map[networkRequirementKey]c.KickoffSiteNetworkRequirement
	if len(site) > 0 && site[0] != nil {
		requirements = networkRequirements(site[0])
		for _, group := range value(site[0].StorageGroups) {
			storageGroups[group.NetworkGroup] = group
		}
	}
	records := []c.KickoffPlanningRecord{}
	sameRackPlanes := map[string]computePlaneMask{}
	for _, d := range ds {
		if value(d.groupInput.SameRack) {
			sameRackPlanes[d.group] |= d.switchPlane
		}
	}
	sitePDUs := map[string]bool{}
	racksByKey := make(map[string]*rack, len(rs))
	facilityByRack := map[string][]c.KickoffSiteFacilityGroup{}
	if len(site) > 0 && site[0] != nil {
		for _, facility := range value(site[0].FacilityGroups) {
			for _, key := range facility.RackKeys {
				facilityByRack[key] = append(facilityByRack[key], facility)
			}
		}
	}
	for _, r := range rs {
		racksByKey[r.input.ResourceKey] = r
		label := rackLabel(r.input)
		attrs := map[string]interface{}{"display_name": label, "asset_type": "rack"}
		if r.input.RackCiId != nil {
			attrs["asset_id"] = r.input.RackCiId
		}
		eng := rackEngineering(r)
		if r.elevationBasis != "" {
			eng["location.planning_rack_height_basis"] = r.elevationBasis
		}
		eng["location.rack_resource_key"] = r.input.ResourceKey
		if policy.PowerReserveRatio != nil {
			eng["power.planning_reserve_ratio"] = fmt.Sprint(*policy.PowerReserveRatio)
		}
		eng["power.planning_n_minus_one"] = fmt.Sprint(policy.RequireNMinusOne)
		const load = "location.rack_power.planned_load"
		eng[load] = ""
		eng[load+"_basis"] = ""
		reserved := append([]c.KickoffPlanningInterval{}, value(r.input.ReservedU)...)
		if !r.assemblyReserved && policy.ReserveU > 0 && r.heightU > 0 {
			reserved = append(reserved, c.KickoffPlanningInterval{Start: max(1, 1+r.heightU-policy.ReserveU), Height: policy.ReserveU})
		}
		if encoded, err := json.Marshal(reserved); err == nil {
			eng["facility.reserved_u"] = string(encoded)
		}
		if r.devices > 0 && r.unknown == 0 {
			eng[load] = fmt.Sprint(r.power)
			basis := string(policy.PowerBasis)
			if r.referencePower {
				basis = referencePowerBasis
			}
			eng[load+"_basis"] = basis
			attrs["engineering_units"] = map[string]string{load: "W"}
		}
		metric := rackPowerMetric(r, policy)
		if r.devices > 0 {
			eng["power.planning_coverage"] = metric.PowerCoverage
			if len(metric.FeedLoads) > 0 {
				raw, _ := json.Marshal(metric.FeedLoads)
				eng["power.planned_feed_loads_w"] = string(raw)
			}
			if metric.FeedFailoverLoads != nil {
				raw, _ := json.Marshal(*metric.FeedFailoverLoads)
				eng["power.planned_feed_failover_loads_w"] = string(raw)
			}
		}
		if domain := value(r.input.FailureDomain); domain != "" {
			eng["location.failure_domain"] = domain
		}
		if zones := facilityByRack[r.input.ResourceKey]; len(zones) > 0 {
			for _, zone := range zones {
				prefix := "facility." + string(zone.Kind) + "." + zone.Label
				eng[prefix] = zone.Label
				// The capacity is shared across the named zone; it is not a per-rack allocation.
				if zone.AvailableW != nil {
					eng[prefix+".zone_capacity_w"] = fmt.Sprint(*zone.AvailableW)
				}
				if zone.AvailableAfterFailureW != nil {
					eng[prefix+".zone_failover_capacity_w"] = fmt.Sprint(*zone.AvailableAfterFailureW)
				}
			}
		}
		if len(eng) > 0 {
			attrs["engineering"] = eng
		}
		rec := c.KickoffPlanningRecord{RecordKey: "00-rack:" + r.input.ResourceKey, Kind: "resource", Resource: ptr(r.input), RackCapacityU: ptr(r.heightU), Label: label, RackKey: ptr(r.input.ResourceKey), Status: "planned", ModelRevisionId: r.input.ModelRevisionId}
		if r.heightU <= 0 {
			rec.RackCapacityU = nil
		}
		if !r.assemblyReserved && r.heightU <= 0 {
			finding := issue("model", "RACK_GEOMETRY_UNKNOWN", r.input.ResourceKey,
				"缺少机柜型号容量；只使用明确可用区间 / Using explicit available intervals", 1)
			finding.Detail = &c.KickoffPlanningIssueDetail{RackKeys: ptr([]string{r.input.ResourceKey}), ModelRevisionId: r.input.ModelRevisionId}
			solution.Issues = append(solution.Issues, finding)
		}
		width, depth := r.routeFootprint()
		if r.assemblyReserved && (r.heightU <= 0 || width <= 0 || depth <= 0) {
			missing := []string{}
			for _, field := range []struct {
				name string
				size float32
			}{{"柜高 U", r.heightU}, {"柜宽", width}, {"柜深", depth}} {
				if field.size <= 0 {
					missing = append(missing, field.name)
				}
			}
			finding := issue("model", "ASSEMBLY_RACK_GEOMETRY_UNKNOWN", r.input.ResourceKey, "整柜待补："+strings.Join(missing, "、")+" / Incomplete rack geometry", 1)
			finding.Detail = &c.KickoffPlanningIssueDetail{RackKeys: ptr([]string{r.input.ResourceKey}), ModelRevisionId: r.assemblyModelID}
			solution.Issues = append(solution.Issues, finding)
		}
		if r.room != nil {
			rec.RackLayout = ptr(r.room.drawing)
			rec.RoomLayoutId = ptr(r.room.layout.LayoutId)
			// Preserve declared planning geometry as reviewed source metadata;
			// it is not the frozen consumer's surveyed coordinate-frame object.
			eng["location.planning_layout_id"] = r.room.layout.LayoutId.String()
			eng["location.planning_coordinate_basis"] = "kickoff_room_layout"
			if r.slotEnvelope {
				eng["location.planning_coordinate_basis"] = "project_rack_slot_envelope"
			}
			if r.room.drawing.Facing != "unknown" {
				eng["location.planning_facing"] = string(r.room.drawing.Facing)
			}
			if r.room.drawing.XM != nil {
				eng["location.planning_x_m"] = fmt.Sprint(*r.room.drawing.XM)
			}
			if r.room.drawing.YM != nil {
				eng["location.planning_y_m"] = fmt.Sprint(*r.room.drawing.YM)
			}
			if r.room.drawing.WidthM != nil {
				eng["location.planning_width_m"] = fmt.Sprint(*r.room.drawing.WidthM)
			}
			if r.room.drawing.DepthM != nil {
				eng["location.planning_depth_m"] = fmt.Sprint(*r.room.drawing.DepthM)
			}
			attrs["engineering"] = eng
		}
		rec.Item = item("rack:"+r.input.ResourceKey, "device", attrs, r.input.ModelRevisionId)
		records = append(records, rec)
		// Explicit on-site PDU resources are real planning assets, not just
		// invisible outlet counters. A missing 0U placement stays unknown.
		for _, pdu := range value(r.input.Pdus) {
			name := r.input.ResourceKey + "/" + pdu.ResourceKey
			if sitePDUs[name] {
				continue
			}
			sitePDUs[name] = true
			pdAttrs := map[string]interface{}{"display_name": name, "asset_type": "pdu", "rack_name": label, "engineering": map[string]string{"power.feed_reference": pdu.FeedKey, "location.rack_resource_key": r.input.ResourceKey}}
			pduFacts := pdAttrs["engineering"].(map[string]string)
			if pdu.AvailableOutlets != nil {
				pduFacts["power.available_outlets"] = fmt.Sprint(*pdu.AvailableOutlets)
			}
			if pdu.ExistingLoadW != nil {
				pduFacts["power.existing_load_w"] = fmt.Sprint(*pdu.ExistingLoadW)
			}
			if r.input.RackCiId != nil {
				pdAttrs["rack_id"] = r.input.RackCiId
			}
			records = append(records, c.KickoffPlanningRecord{RecordKey: "10-device:pdu:" + name, Kind: "device", Label: name, AssetType: ptr("pdu"), GroupKey: ptr("site-pdu-resources"), RackKey: ptr(r.input.ResourceKey), ModelRevisionId: pdu.ModelRevisionId, Status: "planned", Item: item("pdu:"+name, "device", pdAttrs, pdu.ModelRevisionId)})
			solution.DeviceCount++
		}

		if r.devices == 0 {
			continue
		}
		solution.RackCount++
		solution.Racks = append(solution.Racks, metric)
		if r.singleFeedDevices > 0 {
			i := issue("power", "SINGLE_CONNECTED_PSU", label, "部分设备只接入单路，单路失效后无备用供电 / Some devices have no alternative feed", r.singleFeedDevices)
			i.Detail = &c.KickoffPlanningIssueDetail{RackKeys: ptr([]string{r.input.ResourceKey})}
			solution.Issues = append(solution.Issues, i)
		}
		if r.feedBaselineUnknown {
			solution.Issues = append(solution.Issues, issue("power", "FEED_BASELINE_UNKNOWN", r.input.ResourceKey, "Feed已有负载或预留未知，未声称完成供电/N-1核算 / Existing feed load/reservation unknown", 1))
		}
		if policy.RequireNMinusOne && len(r.failoverLimits) != 2 {
			i := issue("power", "REDUNDANCY_UNEVALUATED", r.input.ResourceKey, "两路供电未登记或共用已知故障域，未完成 N−1 核算 / Two feeds are missing or share a declared failure domain; N−1 is unverified", r.devices)
			i.Detail = &c.KickoffPlanningIssueDetail{RackKeys: ptr([]string{r.input.ResourceKey})}
			solution.Issues = append(solution.Issues, i)
		}
	}
	missingPower := "设备型号缺少可用于核算的功耗 / Device model has no usable power data"
	if policy.PowerBasis == "typical" {
		missingPower = "型号缺少典型功耗 / Model typical power is missing"
	}
	powerIssueByModel := map[string]int{}
	for _, d := range ds {
		if (d.parent == "" || d.kind == "rack_scale_system") && d.power == nil {
			label := d.groupInput.ModelDescription
			if label == "" {
				label = d.group
			}
			key := d.model.ModelRevisionId.String() + ":" + label
			if i, exists := powerIssueByModel[key]; exists {
				solution.Issues[i].Count++
				groups := solution.Issues[i].Detail.GroupKeys
				if !slices.Contains(*groups, d.group) {
					*groups = append(*groups, d.group)
				}
			} else {
				powerIssueByModel[key] = len(solution.Issues)
				finding := issue("power", "POWER_UNKNOWN", label, missingPower, 1)
				finding.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{d.group})}
				if d.model.ModelRevisionId != uuid.Nil {
					finding.Detail.ModelRevisionId = ptr(d.model.ModelRevisionId)
				}
				solution.Issues = append(solution.Issues, finding)
			}
		}
		attrs := map[string]interface{}{"display_name": d.key, "asset_type": d.kind, "model_name": d.groupInput.ModelDescription}
		var recordedRole *string
		if d.role != "" && d.role != "unassigned" {
			attrs["device_role"] = outputDeviceRole(d.role)
			recordedRole = ptr(d.role)
		}
		engineering := map[string]string{}
		if group := value(d.groupInput.NetworkGroup); group != "" {
			engineering["network.group"] = group
		}
		if d.kind == "switch" {
			if requirement, ok := requirements[networkRequirementKey{value(d.groupInput.NetworkGroup), rolePlane(d.role)}]; ok {
				engineering["network.planning_requirements"] = planningRequirementJSON(requirement)
			}
		}
		if storage, ok := storageGroups[value(d.groupInput.NetworkGroup)]; ok && d.kind == "switch" &&
			(networkRole(d.role) == "storage_switch" || storage.Mode == "converged" && networkRole(d.role) == ManagementSwitchRole) {
			// Keep the declared intent on the planned switch assets that serve it.
			raw, _ := json.Marshal(storage)
			engineering["network.storage_plan"] = string(raw)
		}
		if d.power != nil {
			engineering["power.planned_device_w"] = fmt.Sprint(*d.power)
			engineering["power.planned_device_basis"] = d.powerBasis
		}
		if usesGPUFabric(d.kind, d.role) && d.groupInput.Platform != nil {
			engineering["network.compute_platform"] = string(*d.groupInput.Platform)
			if count := plannedGPUCount(d.model); count > 0 {
				engineering["network.compute_gpu_count"] = fmt.Sprint(count)
			}
		}
		if d.kind == "rack_scale_system" && d.rack != "" {
			engineering["location.rack_resource_key"] = d.rack
			if r := racksByKey[d.rack]; r != nil && r.heightU > 0 {
				const heightKey = "location.planned_rack_height_u"
				engineering[heightKey] = fmt.Sprint(r.heightU)
				attrs["engineering_units"] = map[string]string{heightKey: "U"}
			}
		}
		if r := racksByKey[d.rack]; r != nil && (d.parent == "" || d.kind == "rack_scale_system") && len(value(d.groupInput.PsuFeeds)) > 0 {
			if _, declared, applicable := r.deviceSupply(d); declared && applicable {
				raw, _ := json.Marshal(value(d.groupInput.PsuFeeds))
				engineering["power.planned_psu_feeds"] = string(raw)
				engineering["location.rack_resource_key"] = d.rack
			}
		}
		if len(engineering) > 0 {
			attrs["engineering"] = engineering
		}

		parentName := d.parent
		parentRack := racksByKey[d.parent]
		if parentRack != nil {
			parentName = rackLabel(parentRack.input)
		}
		if d.parent != "" {
			attrs["parent_asset_name"] = parentName
			attrs["assembly_template_path"] = d.assemblyPath
		}
		model := d.groupInput.ModelRevisionId
		records = append(records, c.KickoffPlanningRecord{RecordKey: "10-device:" + d.key, Kind: "device", AssetType: ptr(d.kind), DeviceRole: recordedRole, ModelLabel: ptr(d.groupInput.ModelDescription), PlanningPowerW: d.power, PowerBasis: ptr(d.powerBasis), Label: d.key, GroupKey: ptr(d.group), RackKey: ptr(d.rack), Status: "planned", ModelRevisionId: model, Item: item("device:"+d.key, "device", attrs, model)})
		last := &records[len(records)-1]
		if d.groupInput.Procurement != nil && (d.parent == "" || d.kind == "rack_scale_system") {
			last.Procurement = ptr(c.KickoffPlanningRecordProcurement(*d.groupInput.Procurement))
		}
		if d.groupInput.Platform != nil {
			last.ComputePlatform = ptr(string(*d.groupInput.Platform))
		}
		if d.parent != "" {
			last.ParentLabel = ptr(parentName)
			last.AssemblyTemplatePath = ptr(d.assemblyPath)
			assembly := map[string]interface{}{"display_name": d.key, "parent_asset_name": parentName, "assembly_template_path": d.assemblyPath}
			if parentRack != nil {
				assembly["engineering"] = map[string]string{"location.rack_resource_key": parentRack.input.ResourceKey}
				if parentRack.input.RackCiId != nil {
					assembly["rack_id"] = parentRack.input.RackCiId
				}
			}
			records = append(records, c.KickoffPlanningRecord{RecordKey: "25-assembly:" + d.key, Kind: "assembly", Label: d.key, ParentLabel: ptr(parentName), AssemblyTemplatePath: ptr(d.assemblyPath), RackKey: ptr(d.rack), Status: "planned", Item: item("assembly:"+d.key, "asset_assembly", assembly, nil)})
		}
		solution.DeviceCount++
		if d.rack == "" {
			solution.UnplacedCount++
			if d.switchPlane != 0 && sameRackPlanes[d.group].multiple() {
				finding := issue("placement", "PLACEMENT_COMPUTE_PLANE_RACK_CONFLICT", d.group,
					"同组同柜与 不同平面交换机分柜要求冲突，请取消本组同柜限制 / Remove the same-rack constraint to separate this group's switches by plane", 1)
				finding.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{d.group})}
				solution.Issues = append(solution.Issues, finding)
				continue
			}
			r := racksByKey[value(d.groupInput.FixedRack)]
			if r != nil && !r.assemblyReserved && !r.conflictsWithSwitchPlane(d) && d.parent == "" &&
				d.kind != "rack_scale_system" && d.power != nil && rackAllowed(d.groupInput, r.input) {
				limit := planningPowerLimit(r.input, policy)
				if slot, _ := bestSlot(r, d); slot != 0 && limit != nil && r.power+*d.power > *limit {
					over := r.power + *d.power - *limit
					message := fmt.Sprintf("指定机柜 %s 有可用 U 位，但加入设备会超出预留后可用功率 %s kW / Rack %s has space, but adding the device exceeds the reserved power budget by %s kW", r.input.ResourceKey, demandKW(float64(over)), r.input.ResourceKey, demandKW(float64(over)))
					i := issue("power", "PLACEMENT_POWER_LIMIT", d.group, message, 1)
					i.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{d.group}), RackKeys: ptr([]string{r.input.ResourceKey}), ModelRevisionId: d.groupInput.ModelRevisionId}
					solution.Issues = append(solution.Issues, i)
					continue
				}
			}
			if d.parent == "" && d.kind != "rack_scale_system" {
				solution.Issues = append(solution.Issues, placeIssue(d, rs, policy))
			}
			continue
		}
		if d.kind == "rack_scale_system" || (d.parent != "" && (d.start <= 0 || d.height <= 0)) {
			continue
		}
		attrs = map[string]interface{}{"display_name": d.key, "rack_name": d.rack, "u_start": d.start, "u_height": d.height, "mounting_face": d.face}
		if r := racksByKey[d.rack]; r != nil {
			attrs["rack_name"] = rackLabel(r.input)
			geometry := map[string]string{"location.rack_resource_key": r.input.ResourceKey}
			if d.elevationBasis != "" {
				geometry["location.planning_placement_basis"] = d.elevationBasis
			}
			if d.elevation != nil && d.groupInput.FixedUStart == nil && d.suggestedSlot(r, d.start) {
				geometry["location.planning_placement_basis"] = fmt.Sprintf("reference_sample_p%d", d.elevation.Page)
			}
			attrs["engineering"] = geometry
			if r.input.RackCiId != nil {
				attrs["rack_id"] = r.input.RackCiId
			}
		}
		records = append(records, c.KickoffPlanningRecord{RecordKey: "20-placement:" + d.key, Kind: "placement", AssetType: ptr(d.kind), DeviceRole: recordedRole, ModelLabel: ptr(d.groupInput.ModelDescription), PlanningPowerW: d.power, PowerBasis: ptr(d.powerBasis), Label: d.key, GroupKey: ptr(d.group), RackKey: ptr(d.rack), UStart: ptr(d.start), UHeight: ptr(d.height), MountingFace: ptr(d.face), Status: "planned", Item: item("placement:"+d.key, "rack_placement", attrs, nil)})
	}
	return appendDemandRecords(records, solution, ds, len(sitePDUs))
}

func recordComputeMembership(records []c.KickoffPlanningRecord, units map[string]computeUnit, site *c.KickoffSitePlanningConstraints) []c.KickoffPlanningRecord {
	requirements := networkRequirements(site)
	for i := range records {
		record := &records[i]
		unit, ok := units[record.Label]
		if record.Kind != "device" || record.Item == nil || !ok {
			continue
		}
		engineering := value(record.Item.Attributes.Engineering)
		if engineering == nil {
			engineering = map[string]string{}
		}
		engineering["network.compute_unit"] = unit.key
		if unit.accessGroup != "" {
			engineering["network.compute_access_group"] = unit.accessGroup
		}
		engineering["network.compute_reference"] = unit.reference.ReferenceId
		engineering["network.compute_reference_nodes"] = fmt.Sprint(unit.reference.ScalableUnitSize)
		requirement, constrained := requirements[networkRequirementKey{unit.group, "compute"}]
		if constrained {
			engineering["network.planning_requirements"] = planningRequirementJSON(requirement)
		}
		if cluster := strings.TrimSpace(value(requirement.ComputeCluster)); cluster != "" {
			engineering["network.compute_cluster"] = cluster
		}
		if pod := value(requirement.ComputePod); pod != "" {
			engineering["network.compute_pod"] = pod
		}
		record.Item.Attributes.Engineering = &engineering
	}
	return records
}

func rackPowerMetric(r *rack, policy c.KickoffPlanningPolicy) c.KickoffPlanningMetric {
	m := c.KickoffPlanningMetric{RackKey: r.input.ResourceKey, DeviceCount: r.devices, UsedU: r.used,
		PlanningPowerW: ptr(r.power), PowerBasis: string(policy.PowerBasis), PowerCoverage: "rack_total_only", FeedLoads: map[string]float32{}}
	if r.referencePower {
		m.PowerBasis = referencePowerBasis
	}
	if r.unknown > 0 {
		m.PlanningPowerW, m.PowerCoverage = nil, "partial"
		return m
	}
	m.FeedLoads = r.feedLoads
	if len(r.failoverLoads) > 0 && r.singleFeedDevices == 0 {
		m.FeedFailoverLoads = &r.failoverLoads
	}
	switch {
	case r.feedBaselineUnknown:
		m.PowerCoverage = "baseline_unknown"
	case r.referencePower:
		m.PowerCoverage = referencePowerBasis
	case len(r.feedLimits) > 0 && r.feedEstimate:
		m.PowerCoverage = "feed_estimate"
	case len(r.feedLimits) > 0 && len(r.failoverLimits) == 2 && r.singleFeedDevices == 0:
		m.PowerCoverage = "n_minus_one_capacity_only"
	case len(r.feedLimits) > 0:
		m.PowerCoverage = "feed_loads"
	}
	return m
}

func appendDemandRecords(records []c.KickoffPlanningRecord, solution *c.KickoffPlanningSolution, ds []device, pduCount int) []c.KickoffPlanningRecord {
	demands := map[string]*c.KickoffPlanningRecord{}
	for _, d := range ds {
		if d.kind != "rack_scale_system" && d.parent != "" {
			continue
		}
		if demands[d.group] == nil {
			demands[d.group] = &c.KickoffPlanningRecord{RecordKey: "05-demand:" + d.group, Kind: "demand", Label: d.group, GroupKey: ptr(d.group), AssetType: ptr(d.kind), DeviceRole: ptr(d.role), ModelLabel: ptr(d.groupInput.ModelDescription), Purpose: ptr(d.groupInput.Purpose), ModelRevisionId: d.groupInput.ModelRevisionId, Quantity: ptr(0), PlacedQuantity: ptr(0), UnplacedQuantity: ptr(0), Status: "planned"}
		}
		demand := demands[d.group]
		*demand.Quantity++
		if d.groupInput.Procurement != nil {
			demand.Procurement = ptr(c.KickoffPlanningRecordProcurement(*d.groupInput.Procurement))
			if demand.PurchaseQuantity == nil {
				demand.PurchaseQuantity = ptr(0)
			}
			if *d.groupInput.Procurement == "purchase" {
				*demand.PurchaseQuantity++
			}
		}
		if d.rack != "" {
			*demand.PlacedQuantity++
		} else {
			*demand.UnplacedQuantity++
			demand.Status = "partially_placed"
		}
	}
	if pduCount > 0 {
		records = append(records, c.KickoffPlanningRecord{RecordKey: "05-demand:site-pdu-resources", Kind: "demand", Label: "Site PDU resources", GroupKey: ptr("site-pdu-resources"), AssetType: ptr("pdu"), Quantity: ptr(pduCount), Status: "planned"})
		solution.Issues = append(solution.Issues, issue("input", "PDU_PLACEMENT_NOT_PROVIDED", "PDU resources", "已保留PDU及机柜引用；资料未提供准确落位，不自动占用U位 / PDU assets retained; no invented U placement", pduCount))
	}

	for _, demand := range demands {
		records = append(records, *demand)
	}
	return records
}

// 这里只输出已声明/确定的工程结果。预留策略、求解参数、模板路径和映射仍在Kickoff快照。
func rackEngineering(r *rack) map[string]string {
	out := map[string]string{}
	put := func(key string, v any) {
		raw, _ := json.Marshal(v)
		if string(raw) != "null" {
			switch n := v.(type) {
			case *string:
				out[key] = *n
			default:
				out[key] = strings.Trim(string(raw), "\"")
			}
		}
	}
	put("location.site", r.input.Site)
	put("location.room", r.input.Room)
	put("location.row", r.input.Row)
	put("location.row_order", r.input.RowOrder)
	put("location.cable_exit", r.input.CableExit)
	put("location.path_node", r.input.PathNode)
	if !r.assemblyReserved {
		put("facility.available_u", r.input.AvailableU)
	}
	put("facility.occupied_u", append([]c.KickoffPlanningInterval{}, value(r.input.OccupiedU)...))
	put("power.available_power_w", r.input.AvailablePowerW)
	put("power.existing_load_w", r.input.ExistingLoadW)
	put("power.reserved_power_w", r.input.ReservedPowerW)
	put("power.supply_type", r.input.PowerSupplyType)
	put("power.input_voltage_v", r.input.InputVoltageV)
	put("power.dual_feed_declared", r.input.DualFeed)
	put("power.failure_domain", r.input.FailureDomain)
	put("power.declared_feeds", r.input.Feeds)
	if r.room != nil {
		l := r.room.layout
		put("location.room_width_m", l.RoomWidthM)
		put("location.room_depth_m", l.RoomDepthM)
		put("location.cold_aisle_m", l.ColdAisleM)
		put("location.hot_aisle_m", l.HotAisleM)
		put("location.rack_gap_m", l.RackGapM)
		put("location.service_aisle_m", l.ServiceAisleM)
	}
	return out
}
func outputDeviceRole(role string) string {
	if role == "oob_switch" {
		return "oob-switch"
	}
	return role
}

// 网络用途保持冻结消费者的平面词汇，设备组另存，不拼接到用途中冒充新Fabric。
func interfacePurpose(plane, technology, intent string) string {
	if plane != "compute" {
		return plane
	}
	if technology == "infiniband" {
		return "infiniband"
	}
	if intent == "roce" {
		return "roce"
	}
	return technology
}

// 最终模块选型是Expected配置，不是已安装Physical Component，也不复制算法/模板映射。
func retainOpticSelections(devices, connections []c.KickoffPlanningRecord) {
	by := map[string]*c.KickoffInteractiveItem{}
	for _, d := range devices {
		if d.Kind == "device" && d.Item != nil {
			by[d.Label] = d.Item
			if d.Item.Attributes.Engineering != nil {
				for key := range *d.Item.Attributes.Engineering {
					if strings.HasPrefix(key, "expected.optic.") {
						delete(*d.Item.Attributes.Engineering, key)
					}
				}
			}
		}
	}
	seen := map[string]bool{}
	for _, r := range connections {
		if r.Kind != "connection" || r.Item == nil {
			continue
		}
		attrs := r.Item.Attributes
		eng := value(attrs.Engineering)
		for _, side := range []struct{ key, owner, port string }{{"a", value(attrs.EndpointADevice), value(attrs.EndpointAPort)}, {"b", value(attrs.EndpointBDevice), value(attrs.EndpointBPort)}} {
			revision := eng["optics."+side.key+".model_revision_id"]
			if revision == "" || by[side.owner] == nil {
				continue
			}
			parent := eng["optics."+side.key+".port_name"]
			if parent == "" {
				parent = side.port
			}
			key := side.owner + "/" + parent
			if seen[key] {
				continue
			}
			seen[key] = true
			item := by[side.owner]
			if item.Attributes.Engineering == nil {
				item.Attributes.Engineering = &map[string]string{}
			}
			(*item.Attributes.Engineering)[fmt.Sprintf("expected.optic.%s.model_revision_id", parent)] = revision
		}
	}
}

// SKU合并/替换后整组选型属性一起更新，不能保留旧规格的长度、接口或速率。
func selectedCableFacts(eng map[string]string, selected cm.CmdbModelRevision, label string) {
	ext := Ext(selected)
	eng["cable.type"] = str(ext, "cable_construction")
	eng["cable.model_revision_id"] = selected.ModelRevisionId.String()
	eng["cable.model"] = label
	eng["cable.length"] = fmt.Sprint(number(ext, "length_m")) + "m"
	eng["cable.media_type"] = cableMedium(str(ext, "cable_construction"))
	delete(eng, "cable.speed")
	if rate := int64Number(ext, "aggregate_speed_bps"); rate > 0 {
		eng["cable.speed"] = fmt.Sprint(rate) + "bps"
	}
	eng["cable.connector_a_type"] = str(ext, "connector_a")
	eng["cable.connector_b_type"] = str(ext, "connector_b")
}
