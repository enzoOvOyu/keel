package planning

import (
	"fmt"
	"keel/services/api/internal/kickoff/skill"
	"reflect"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

const node400Document = "RA-11859-001"

const hgxNcpReference = "hgx-b300-ncp-spectrum"

func nodeFabricSize(r skill.NodeFabricRule, nodes int) c.KickoffHgxNcpSizing {
	units := (nodes + r.NodesPerSU - 1) / r.NodesPerSU
	perPlaneLeaves := units * 8 / r.RailsPerLeaf
	radix := 51200 / r.LaneGbps
	// The equal up/down bandwidth of every leaf occupies one spine port
	// per lane. Size from populated host ports when the last SU is partial.
	perPlaneSpines := (nodes*8 + radix - 1) / radix
	superSpines := 0
	document := "NVIS138-NCPRA-B300"
	if r.Planes == 1 && r.Tiers == 3 {
		// RA-11859 Fig. 7: four rail pairs per SU and four core groups.
		document = node400Document
		perPlaneSpines = units * (8 / r.RailsPerLeaf)
		superSpines = ((units + 1) / 2) * 4
	} else if r.Tiers == 3 {
		// Every rail group has its own spine-leaf group. Grouped and isolated
		// 4K variants have equal switch counts per populated 512-host group.
		railGroups := (nodes + 511) / 512
		perPlaneSpines = railGroups * 32
		superSpines = railGroups * 16 * r.Planes
	}
	return c.KickoffHgxNcpSizing{
		DocumentId: document, Page: r.Page, Nodes: nodes,
		NodesPerSu: r.NodesPerSU, SuCount: units, Tiers: r.Tiers, Planes: r.Planes,
		RailsPerLeaf: r.RailsPerLeaf, LaneGbps: r.LaneGbps, LeafCount: perPlaneLeaves * r.Planes,
		SpineCount: perPlaneSpines * r.Planes, SuperSpineCount: superSpines,
		AccessShuffle: r.Planes == 4, UplinkShuffle: r.UplinkShuffleFrom > 0 && nodes >= r.UplinkShuffleFrom,
	}
}

func hgxNcpOptions(in c.KickoffInteractiveInput, group string, nodes int, base c.KickoffComputeArchitectureChoice, models map[uuid.UUID]cm.CmdbModelRevision) []c.KickoffComputeArchitectureChoice {
	var choices []c.KickoffComputeArchitectureChoice
	hosts, _ := architectureHosts(in, group)
	program := skill.NodeProgram(models[value(hosts[0].ModelRevisionId)])
	if program == nil {
		return nil
	}
	for _, host := range hosts[1:] {
		other := skill.NodeProgram(models[value(host.ModelRevisionId)])
		if other == nil || !reflect.DeepEqual(program, other) {
			return nil
		}
	}
	for _, rule := range program.Rules {
		// The reference shows the three-tier design for scale beyond the
		// two-tier maximum, and the isolated alternative at full 4K boundaries.
		if nodes > rule.MaximumNodes || rule.Planes > 1 && rule.Tiers == 3 && (nodes <= 4096 || nodes%512 != 0) {
			continue
		}
		sizing := nodeFabricSize(rule, nodes)
		sizing.DocumentRevision = &program.Revision
		sizing.SourceTable = &rule.Table
		sizing.PublishedScalePoint = ptr(slices.Contains(rule.PublishedNodes, nodes))
		choice := base
		choice.Reference.ScalableUnitSize = sizing.NodesPerSu
		choice.HgxNcpSizing = &sizing
		choice.ArchitectureId = ptr(architectureID(group, base.Reference.ReferenceId, base.PatternId, "roce",
			fmt.Sprintf("%d-tier/%d-plane/%d-nodes-su", sizing.Tiers, sizing.Planes, sizing.NodesPerSu)))
		groups, findings := hgxInventory(in, group, sizing, models)
		choice.DeviceGroups = &groups
		choice.Feasible = ptr(len(findings) == 0)
		choice.Findings = &findings
		choices = append(choices, choice)
	}
	return choices
}

func hgxNcpMatch(choices []c.KickoffComputeArchitectureChoice) (c.KickoffComputeArchitectureChoice, bool) {
	i := slices.IndexFunc(choices, func(choice c.KickoffComputeArchitectureChoice) bool {
		return skill.IsNodeFabricReference(choice.Reference.ReferenceId)
	})
	if i < 0 {
		return c.KickoffComputeArchitectureChoice{}, false
	}
	return choices[i], true
}
