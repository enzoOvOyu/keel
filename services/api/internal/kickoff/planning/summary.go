package planning

import (
	"fmt"

	c "keel/services/api/internal/kickoffclient"
)

func summarizeCoverage(s *c.KickoffPlanningSolution, records []c.KickoffPlanningRecord, racks []*rack, policy c.KickoffPlanningPolicy) {
	missingPorts, missingCables, estimated, unrouted := 0, 0, 0, 0
	for _, i := range s.Issues {
		switch i.Code {
		case "ENDPOINT_CAPACITY_GAP", "REFERENCE_RAIL_PORT_UNMAPPED", "ENDPOINT_SPEED_UNKNOWN", "OOB_MANAGEMENT_PORT_UNKNOWN", "OOB_UPLINK_CAPACITY_GAP", "ASSEMBLY_OOB_UPLINK_UNKNOWN", "HOST_MANAGEMENT_PORT_UNKNOWN":
			missingPorts += i.Count
		}
	}
	for _, r := range records {
		if r.Kind != "connection" || r.ReferenceCircuit != nil {
			continue
		}
		if r.ModelRevisionId == nil && r.Status != "assembly_sku" {
			missingCables++
		}
		switch value(r.LengthBasis) {
		case "", "unknown":
			unrouted++
		case "u_placement_cabinet_exit_and_project_path_envelope", "documented_path_plus_internal_estimate":
		default:
			estimated++
		}
	}
	var peak *float32
	for _, r := range racks {
		if r.devices > 0 && r.unknown == 0 {
			if ceiling := planningPowerLimit(r.input, policy); ceiling != nil && *ceiling > 0 {
				v := max(value(peak), r.power / *ceiling)
				peak = &v
			}
		}
	}
	s.UnconnectedEndpoints, s.UnselectedCables = &missingPorts, &missingCables
	s.EstimatedRoutes, s.UnroutedConnections, s.PeakRackPowerRatio = &estimated, &unrouted, peak
	s.Objective = []float32{
		float32(s.UnplacedCount), float32(missingPorts), float32(unrouted),
		float32(s.CrossRowCount), float32(s.RackCount),
	}
}

func placeIssue(d device, racks []*rack, p c.KickoffPlanningPolicy) c.KickoffPlanningIssue {
	message, code := "找不到符合落位范围的可用柜位 / No available position matches the placement constraints", "PLACEMENT_GAP"
	var targets []string
	physicalFit, spaceFit, densityLimited, planeLimited := false, false, false, false
	for _, r := range racks {
		if r.assemblyReserved || !rackAllowed(d.groupInput, r.input) {
			continue
		}
		if len(targets) < 3 {
			targets = append(targets, r.input.ResourceKey)
		}
		if r.depthM > 0 && value(d.model.Specification.DepthMm) > 1000*r.depthM {
			continue
		}
		physicalFit = true
		if u, _ := bestSlot(r, d); u > 0 {
			if !rackHasGroupCapacity(r, d) {
				densityLimited = true
				continue
			}
			if r.conflictsWithSwitchPlane(d) {
				planeLimited = true
				continue
			}
			spaceFit = true
		}
	}
	switch {
	case d.height <= 0:
		code, message = "DEVICE_HEIGHT_UNKNOWN", "型号未登记设备高度，无法排 U 位 / Device model height is missing"
	case !physicalFit && len(targets) > 0:
		code, message = "DEVICE_DEPTH_EXCEEDS_RACK", "型号深度超出可选机柜深度 / Device depth exceeds candidate cabinet depth"
	case spaceFit:
		code, message = "PLACEMENT_SUPPLY_LIMIT", "存在连续 U 位，但机柜功率、回路或插座不足 / Available U space lacks sufficient power, feeds or outlets"
	case planeLimited:
		code, message = "PLACEMENT_COMPUTE_PLANE_RACK_CONFLICT", "不同平面的交换机需分柜，请调整固定落位或增加可用机柜 / Separate switches by plane by adjusting fixed placements or adding available racks"
	case densityLimited:
		code, message = "PLACEMENT_GROUP_DENSITY_LIMIT", "有空余 U 位的可选机柜已达到同组设备上限 / Candidate racks with free U positions reached the per-group device limit"
	case len(targets) > 0:
		code, message = "PLACEMENT_U_CAPACITY_GAP", fmt.Sprintf("缺少连续 %.1f U 或指定 U 位已占用 / Need %.1f contiguous U or the requested positions are occupied", d.height, d.height)
	}
	i := issue("placement", code, d.group, message, 1)
	i.Detail = &c.KickoffPlanningIssueDetail{GroupKeys: ptr([]string{d.group}), ModelRevisionId: d.groupInput.ModelRevisionId, RackKeys: &targets}
	return i
}
