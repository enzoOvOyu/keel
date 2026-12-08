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

func TestRubinNCPOOBUsesDocumentedToRAndTwo100GUplinks(t *testing.T) {
	root := "rubin"
	copper := cm.CmdbPortTemplate{Name: "local", TemplatePath: "ports/1", Connector: ptr("RJ45"), SupportedSpeedBps: []int{bitsPerGb}, PortKind: "ethernet"}
	makeSwitch := func(key, member string) device {
		return device{key: key, parent: root, assemblyPath: member, kind: "switch", role: "oob_switch",
			model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{copper})}}
	}
	a, b := makeSwitch("bf4-tor", ncpBF4ToR), makeSwitch("host-tor", ncpHostToR)
	bf4, host := copper, copper
	bf4.Name, bf4.TemplatePath = "BF4 BMC", "oob/bf4-bmc"
	host.Name, host.TemplatePath = "Host BMC", "oob/host-bmc"
	tray := device{key: "tray", parent: root, kind: "compute_tray",
		model: cm.CmdbModelRevision{PortTemplates: ptr([]cm.CmdbPortTemplate{host, bf4})}}
	ds := []device{b, a, tray}
	links, issues := connectRackOOB(ds, rackOOBAccessByAssembly(ds), map[string]bool{})
	if len(links) != 2 || len(issues) != 0 {
		t.Fatalf("expected both BMC links: %v, %v", links, issues)
	}
	for _, link := range links {
		if link.pa == bf4.Name && link.b != a.key || link.pa == host.Name && link.b != b.key {
			t.Fatalf("wrong management assignment: %+v", link)
		}
	}
	qsfp := func(name string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: name, TemplatePath: "ports/" + name, Connector: ptr("QSFP28"),
			SupportedSpeedBps: []int{100 * bitsPerGb}, PortKind: "ethernet"}
	}
	a.model.PortTemplates = ptr([]cm.CmdbPortTemplate{qsfp("1"), qsfp("2")})
	aggregation := device{key: "aggregation", model: a.model}
	used := map[string]bool{}
	asgn := connectOOBUplinks(nil, []device{a}, []device{aggregation}, func(_, _ device, from, to cm.CmdbPortTemplate) bool {
		if used["from/"+from.Name] || used["to/"+to.Name] {
			return false
		}
		used["from/"+from.Name], used["to/"+to.Name] = true, true
		return true
	}, 1)
	if len(used) != 4 || len(asgn) != 0 {
		t.Fatalf("expected two distinct compatible 100G port pairs: %v, %v", used, asgn)
	}
}
