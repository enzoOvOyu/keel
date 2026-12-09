package planning

import (
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

const hgxNcpReference = "hgx-b300-ncp-spectrum"

type hgxNcpRule struct {
	page, nodesPerSU, tiers, planes, railsPerLeaf, laneGbps, maximumNodes int
}

// NVIS138-NCPRA-B300 v2, PDF pp. 13–17 and 51–53.
// Each layout has eight rails per plane. Switch ports are measured per plane.
var hgxNcpRules = []hgxNcpRule{
	{15, 64, 2, 4, 2, 200, 4096},
	{14, 32, 2, 2, 2, 400, 1024},
	{52, 64, 2, 2, 1, 400, 1024},
	{53, 128, 2, 4, 1, 200, 4096},
	{17, 64, 3, 4, 2, 200, 16384},
	{53, 128, 3, 4, 1, 200, 8192},
}

func (r hgxNcpRule) size(nodes int) c.KickoffHgxNcpSizing {
	units := (nodes + r.nodesPerSU - 1) / r.nodesPerSU
	perPlaneLeaves := units * 8 / r.railsPerLeaf
	radix := 51200 / r.laneGbps
	// The equal up/down bandwidth of every leaf occupies one spine port
	// per lane. Size from populated host ports when the last SU is partial.
	perPlaneSpines := (nodes*8 + radix - 1) / radix
	superSpines := 0
	if r.tiers == 3 {
		// Every rail group has its own spine-leaf group. Grouped and isolated
		// 4K variants have equal switch counts per populated 512-host group.
		railGroups := (nodes + 511) / 512
		perPlaneSpines = railGroups * 32
		superSpines = railGroups * 16 * r.planes
	}
	return c.KickoffHgxNcpSizing{
		DocumentId: "NVIS138-NCPRA-B300", Page: r.page, Nodes: nodes,
		NodesPerSu: r.nodesPerSU, SuCount: units, Tiers: r.tiers, Planes: r.planes,
		RailsPerLeaf: r.railsPerLeaf, LaneGbps: r.laneGbps, LeafCount: perPlaneLeaves * r.planes,
		SpineCount: perPlaneSpines * r.planes, SuperSpineCount: superSpines,
		AccessShuffle: r.planes == 4, UplinkShuffle: r.tiers == 2 && r.planes == 4 && nodes >= 2048,
	}
}

func hgxNcpOptions(in c.KickoffInteractiveInput, group string, nodes int, base c.KickoffComputeArchitectureChoice, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffComputeArchitectureChoice {
	var choices []c.KickoffComputeArchitectureChoice
	for _, rule := range hgxNcpRules {
		// The reference shows the three-tier design for scale beyond the
		// two-tier maximum, and the isolated alternative at full 4K boundaries.
		if nodes > rule.maximumNodes || rule.tiers == 3 && (nodes <= 4096 || nodes%512 != 0) {
			continue
		}
		sizing := rule.size(nodes)
		choice := base
		choice.Reference.ScalableUnitSize = sizing.NodesPerSu
		choice.HgxNcpSizing = &sizing
		choice.ArchitectureId = ptr(architectureID(group, base.Reference.ReferenceId, base.PatternId, "roce",
			fmt.Sprintf("%d-tier/%d-plane/%d-nodes-su", sizing.Tiers, sizing.Planes, sizing.NodesPerSu)))
		choice.Findings = ptr(hgxNcpInventoryFindings(in, group, sizing, models))
		choices = append(choices, choice)
	}
	return choices
}

func hgxNcpInventoryFindings(in c.KickoffInteractiveInput, group string, s c.KickoffHgxNcpSizing, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffPlanningIssue {
	var findings []c.KickoffPlanningIssue
	required := map[string]int{"leaf": s.LeafCount, "spine": s.SpineCount, "super_spine": s.SuperSpineCount}
	mode := fmt.Sprintf("%dx%dG", 800/s.LaneGbps, s.LaneGbps)
	available := map[string]int{}
	for _, device := range in.DeviceGroups {
		if value(device.NetworkGroup) != group || !computeSwitchGroup(device) || device.Quantity <= 0 {
			continue
		}
		model := models[value(device.ModelRevisionId)]
		part := str(Ext(model), "manufacturer_part_number")
		if part != "920-9N42F-00RI-7C0" && model.ModelId != uuid.MustParse("539c94cc-356b-5a09-958c-0b7ad1ca719f") {
			continue
		}
		rate := s.LaneGbps * bitsPerGb
		ports := 0
		for _, port := range value(model.PortTemplates) {
			if strings.EqualFold(value(port.Connector), "OSFP") {
				for _, split := range value(port.BreakoutModes) {
					if split.ModeName == mode && split.ChildSpeedBps == rate {
						ports += split.ChildCount
						break
					}
				}
			}
		}
		if ports < 51200/s.LaneGbps {
			continue
		}
		available[switchGroupRole(device)] += device.Quantity
	}
	flexible := available["unassigned"] + available[""]
	for _, role := range []string{"leaf", "spine", "super_spine"} {
		need := max(0, required[role]-available[role])
		use := min(flexible, need)
		flexible -= use
		if missing := need - use; missing > 0 {
			finding := issue("network", "HGX_NCP_SWITCH_CAPACITY", role, fmt.Sprintf(
				"%s 需要 %d 台支持 %s 的 SN5600／SN5610，当前仍缺 %d 台 / %s requires %d SN5600/SN5610 switches in %s mode; %d missing",
				role, required[role], mode, missing, role, required[role], mode, missing), missing)
			finding.Detail = &c.KickoffPlanningIssueDetail{NetworkGroup: &group, Plane: ptr("compute"), Required: ptr(required[role]), Available: ptr(required[role] - missing)}
			findings = append(findings, finding)
		}
	}
	return findings
}

func hgxNcpMatch(choices []c.KickoffComputeArchitectureChoice) (c.KickoffComputeArchitectureChoice, bool) {
	i := slices.IndexFunc(choices, func(choice c.KickoffComputeArchitectureChoice) bool {
		return choice.Reference.ReferenceId == hgxNcpReference
	})
	if i < 0 {
		return c.KickoffComputeArchitectureChoice{}, false
	}
	return choices[i], true
}
