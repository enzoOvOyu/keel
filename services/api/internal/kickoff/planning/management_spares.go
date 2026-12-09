package planning

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// 按同一网络组的实际管理端口配对定容。交换机自身的带外接线不能成为带内实施需求。
func sizeManagementInventory(in c.KickoffInteractiveInput, proposal c.KickoffEngineeringProposal, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffPlanningIssue {
	if !slices.ContainsFunc(in.DeviceGroups, func(g c.KickoffInteractiveDeviceGroup) bool {
		return g.AssetType == "switch" && (value(g.Role) == ManagementSwitchRole || value(g.Role) == "oob_switch")
	}) {
		return nil
	}
	ds, _ := planningDevices(in, models, Policy(in))
	proposal.PatternIds = slices.DeleteFunc(slices.Clone(proposal.PatternIds), func(pattern string) bool { return pattern != "oob-fanout" && pattern != "host-management-fanout" })
	pairs, findings := networkWithSite(ds, proposal, in.SiteConstraints)
	protected := map[string]bool{}
	for _, link := range value(value(in.SiteConstraints).ExternalLinks) {
		protected[link.Local.Device] = true
		if link.Remote != nil {
			protected[link.Remote.Device] = true
		}
	}
	blocked := map[string]bool{}
	for _, f := range findings {
		if f.Detail != nil && f.Severity != "info" && f.Detail.Plane != nil {
			blocked[*f.Detail.Plane] = true
		}
		switch f.Code {
		case "HOST_MANAGEMENT_PORT_UNKNOWN":
			blocked["management"] = true
		case "OOB_MANAGEMENT_PORT_UNKNOWN", "ASSEMBLY_OOB_UPLINK_UNKNOWN", "OOB_UPLINK_CAPACITY_GAP":
			blocked["oob"] = true
		case "ENDPOINT_SPEED_UNKNOWN":
			if f.Detail == nil {
				return nil
			}
		}
	}
	var out []c.KickoffPlanningIssue
	spares := map[string]bool{}
	for _, plane := range []string{"management", "oob"} {
		if blocked[plane] {
			continue
		}
		active := map[string]bool{}
		for _, e := range pairs {
			if e.plane == plane && !spares[e.a] && !spares[e.b] {
				active[e.a], active[e.b] = true, true
			}
		}
		if len(active) == 0 {
			continue
		}
		role := ManagementSwitchRole
		if plane == "oob" {
			role = "oob_switch"
		}
		for i := range in.DeviceGroups {
			g := &in.DeviceGroups[i]
			if plane == "management" {
				req := networkRequirements(in.SiteConstraints)[networkRequirementKey{value(g.NetworkGroup), "compute"}]
				if req.ConfirmedDesign != nil && req.ConfirmedDesign.ProjectFabric != nil {
					continue
				}
			}
			if g.AssetType != "switch" || value(g.Role) != role || g.FixedRack != nil || g.FixedRow != nil || g.FixedUStart != nil || g.FixedUPositions != nil || models[value(g.ModelRevisionId)].ModelRevisionId == uuid.Nil {
				continue
			}
			selected := g.Quantity
			// 仅裁去尾部，避免重排外联、固定位置和方案中已使用的设备身份。
			for g.Quantity > 0 {
				key := fmt.Sprintf("%s-%05d", g.GroupKey, g.Quantity)
				if active[key] || protected[key] {
					break
				}
				spares[key] = true
				g.Quantity--
			}
			if g.Quantity == selected {
				continue
			}
			f := issue("network", "MANAGEMENT_SWITCH_SPARES", g.GroupKey, fmt.Sprintf("本期管理接入使用 %d 台，另 %d 台随方案入库为备件 / Management access uses %d switches; %d are planned spares", g.Quantity, selected-g.Quantity, g.Quantity, selected-g.Quantity), selected-g.Quantity)
			f.Severity = "info"
			f.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: g.NetworkGroup, Plane: ptr(plane), ModelRevisionId: g.ModelRevisionId, Required: ptr(g.Quantity), Available: ptr(selected)}
			out = append(out, f)
		}
	}
	return out
}
