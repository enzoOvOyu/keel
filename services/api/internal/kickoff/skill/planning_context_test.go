package skill

import (
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestPlanningContextCarriesRealConnectionIntent(t *testing.T) {
	mode := cm.CmdbBreakoutMode{ModeName: "2x400G", ChildCount: 2, ChildSpeedBps: 400000000000}
	modes := []cm.CmdbBreakoutMode{mode}
	ports := []cm.CmdbPortTemplate{{TemplatePath: "cluster/a", Name: "a", SupportedSpeedBps: []int{800000000000}, BreakoutModes: &modes}, {TemplatePath: "cluster/b", Name: "b", SupportedSpeedBps: []int{800000000000}}}
	model := cm.CmdbModelRevision{PortTemplates: &ports}
	pattern := c.EthernetDualPlane
	input := c.KickoffInteractiveInput{ComputePattern: &pattern, DeviceGroups: []c.KickoffInteractiveDeviceGroup{{GroupKey: "gpu", PortModes: &[]c.KickoffPlanningPortMode{{TemplatePath: "cluster/a", ModeName: "2x400G"}}}}}
	context := PlanningContext(input, map[string]any{"exact": model})
	in := context["input"].(map[string]any)
	if in["compute_pattern"] != input.ComputePattern {
		t.Fatal("network intent lost before Skill")
	}
	summaries := context["matched_model_revisions"].(map[string]any)
	summary := summaries["exact"].(map[string]any)
	if len(summary["ports_by_capability"].(map[string]map[string]any)) != 2 {
		t.Fatal("different channel capabilities merged")
	}
	groups := in["device_groups"].([]c.KickoffInteractiveDeviceGroup)
	if groups[0].PortModes == nil || (*groups[0].PortModes)[0].ModeName != "2x400G" {
		t.Fatal("selected group mode lost")
	}
}

func TestMixedPlanningContextRetainsOnlySelectedModelRevisions(t *testing.T) {
	groupA, groupB := "IB", "RoCE"
	selected, other := uuid.New(), uuid.New()
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{
		{NetworkGroup: &groupA, ModelRevisionId: &selected},
		{NetworkGroup: &groupB},
	}}
	ctx := PlanningContext(in, map[string]any{selected.String(): cm.CmdbModelRevision{}, other.String(): cm.CmdbModelRevision{}})
	if ctx["input"].(map[string]any)["multiple_network_groups"] != true {
		t.Fatal("multi-network scope was not passed to the model")
	}
	models := ctx["matched_model_revisions"].(map[string]any)
	if len(models) != 1 || models[selected.String()] == nil {
		t.Fatal("a project-wide switch candidate could override the separate network groups")
	}
}

func TestPlanningContextSeparatesSameConnectorWithDifferentPurposes(t *testing.T) {
	connector := "RJ45"
	model := cm.CmdbModelRevision{PortTemplates: &[]cm.CmdbPortTemplate{
		{TemplatePath: "management/BMC", PortKind: "ethernet", Connector: &connector, SupportedSpeedBps: []int{1000000000}},
		{TemplatePath: "management/host", PortKind: "ethernet", Connector: &connector, SupportedSpeedBps: []int{1000000000}},
	}}
	ctx := PlanningContext(c.KickoffInteractiveInput{}, map[string]any{"server": model})
	summary := ctx["matched_model_revisions"].(map[string]any)["server"].(map[string]any)
	counts := map[string]int{}
	for _, g := range summary["ports_by_capability"].(map[string]map[string]any) {
		counts[g["purpose"].(string)] = g["count"].(int)
	}
	if counts["oob"] != 1 || counts["management"] != 1 {
		t.Fatal(counts)
	}
}

func TestProposalPlanesFollowPatternsAndHostManagementInput(t *testing.T) {
	p := c.KickoffEngineeringProposal{ReferenceId: "hgx-b300", PatternIds: []string{"ethernet-dual-plane", "oob-fanout"}, NetworkPlanes: []string{"compute", "oob", "host_management"}}
	p = SetProposalPlanes(p, true)
	if err := ValidateProposal(p, []string{"b300"}); err != nil || !contains(p.NetworkPlanes, "management") || !contains(p.PatternIds, HostManagementPattern) {
		t.Fatalf("explicit host management lost: %+v %v", p, err)
	}
	p = SetProposalPlanes(p, false)
	if contains(p.PatternIds, HostManagementPattern) || contains(p.NetworkPlanes, "management") {
		t.Fatal(p)
	}
}
