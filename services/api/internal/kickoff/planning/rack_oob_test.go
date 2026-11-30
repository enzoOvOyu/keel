package planning

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestRackOOBUsesSameAssemblyAndKeepsExternalUplinksSeparate(t *testing.T) {
	port := func(name, path, connector string, rate int) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: name, TemplatePath: path, Connector: ptr(connector), SupportedSpeedBps: []int{rate}, PortKind: "ethernet"}
	}
	switchID := uuid.New()
	oob := []cm.CmdbAssemblyTemplateExternalNetworkPurposes{"oob"}
	models := map[uuid.UUID]cm.CmdbModelRevision{
		switchID: {PortTemplates: ptr([]cm.CmdbPortTemplate{
			port("local1", "ports/1", "RJ45", bitsPerGb),
			port("local2", "ports/2", "RJ45", bitsPerGb),
		})},
	}
	rackModel := cm.CmdbModelRevision{
		AssemblyTemplates: ptr([]cm.CmdbAssemblyTemplate{
			{AssetType: "switch", Quantity: 1, TemplatePath: "tor", PortTemplatePrefix: ptr("tor"), ModelRevisionId: &switchID, ExternalNetworkPurposes: &oob},
			{AssetType: "compute_tray", Quantity: 1, TemplatePath: "tray", PortTemplatePrefix: ptr("tray")},
			{AssetType: "switch_tray", Quantity: 1, TemplatePath: "nvlink", PortTemplatePrefix: ptr("nvlink")},
			{AssetType: "power_shelf", Quantity: 1, TemplatePath: "power", PortTemplatePrefix: ptr("power")},
		}),
		PortTemplates: ptr([]cm.CmdbPortTemplate{
			port("uplink", "tor/oob/uplink", "QSFP28", 100*bitsPerGb),
			port("BMC", "tray/management/bmc", "RJ45", bitsPerGb),
			port("COMe", "nvlink/oob/come", "RJ45", bitsPerGb),
			{Name: "power BMC", TemplatePath: "power/oob/bmc", PortKind: "ethernet"},
		}),
	}
	roots := []device{
		{key: "rack-a", kind: "rack_scale_system", model: rackModel},
		{key: "rack-b", kind: "rack_scale_system", model: rackModel},
		{key: "site-agg", kind: "switch", role: OOBUplinkRole, model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{
			port("down1", "ports/1", "QSFP28", 100*bitsPerGb), port("down2", "ports/2", "QSFP28", 100*bitsPerGb),
		})}},
	}
	devices, expansion := expandAssemblyDevices(roots, models)
	if len(expansion) != 0 {
		t.Fatal(expansion)
	}
	proposal := c.KickoffEngineeringProposal{PatternIds: []string{"oob-fanout"}}
	links, problems := network(devices, proposal)
	powerGaps := slices.DeleteFunc(slices.Clone(problems), func(i c.KickoffPlanningIssue) bool { return i.Code != "ENDPOINT_SPEED_UNKNOWN" })
	if len(links) != 6 || len(powerGaps) != 2 || !slices.ContainsFunc(powerGaps, func(i c.KickoffPlanningIssue) bool {
		return i.Code == "ENDPOINT_SPEED_UNKNOWN" && i.Subject == "rack-b/power-001/power BMC"
	}) {
		t.Fatalf("expected four local pairs, two uplinks and two unknown power ports, got %d links, %+v", len(links), problems)
	}
	members := map[string]string{}
	for _, d := range devices {
		members[d.key] = d.parent
	}
	for _, e := range links {
		if e.b == "site-agg" {
			if e.pa != "uplink" || pairRate(e) != 100*bitsPerGb {
				t.Fatalf("uplink used a local access port: %+v", e)
			}
		} else if members[e.a] == "" || members[e.a] != members[e.b] || pairRate(e) != bitsPerGb {
			t.Fatalf("rack-local link escaped its assembly: %+v", e)
		}
	}
}
