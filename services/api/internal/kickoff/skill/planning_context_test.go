package skill

import (
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"testing"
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
