package planning

import (
	"fmt"
	"testing"

	cm "keel/services/api/internal/cmdbclient"
)

func TestRubinReferencePairsKeepEachChannelUnique(t *testing.T) {
	variant := rubinNCPImplementations[2]
	sizing := rubinNCPSizing(14, variant, 252)
	var trayPorts, cages []cm.CmdbPortTemplate
	for _, lane := range value(sizing.TrayLanes) {
		path := rubinNCPTrayLane(lane.Plane, lane.Rail).templatePath()
		trayPorts = append(trayPorts, cm.CmdbPortTemplate{TemplatePath: path, Name: path, SupportedSpeedBps: []int{rubinLaneRate}})
	}
	for i := 1; i <= 512; i++ {
		path := fmt.Sprintf("cpo/connectors/%d", i)
		cages = append(cages, cm.CmdbPortTemplate{TemplatePath: path, Name: path, Connector: ptr("MMC-16")})
	}
	var devices []device
	for r := 0; r < sizing.Racks; r++ {
		key := fmt.Sprintf("rack-%02d", r)
		devices = append(devices, device{key: key, kind: "rack_scale_system"})
		for i := 0; i < rubinTraysPerRack; i++ {
			devices = append(devices, device{key: fmt.Sprintf("%s/tray-%02d", key, i), parent: key,
				kind: "compute_tray", externalPurposes: []string{"compute"}, model: cm.CmdbModelRevision{PortTemplates: &trayPorts}})
		}
	}
	for _, tier := range []struct {
		role  string
		count int
	}{{"leaf", sizing.LeafCount}, {"spine", sizing.SpineCount}} {
		for i := 0; i < tier.count; i++ {
			devices = append(devices, device{key: fmt.Sprintf("%s-%02d", tier.role, i),
				kind: "switch", role: tier.role, model: cm.CmdbModelRevision{PortTemplates: &cages}})
		}
	}
	links, err := rubinReferencePairs("compute", devices, sizing)
	if err != nil {
		t.Fatal(err)
	}
	if len(links) != 16128 {
		t.Fatalf("got %d reference lanes, want 8064 access plus 8064 uplink", len(links))
	}
	occupied := map[[2]string]bool{}
	for _, link := range links {
		if !link.referenceOnly || pairRate(link) != rubinLaneRate || link.planningPlane == "" || link.rail == "" {
			t.Fatalf("invalid planned lane: %+v", link)
		}
		for _, port := range [][2]string{{link.a, link.ap.TemplatePath}, {link.b, link.bp.TemplatePath}} {
			if occupied[port] {
				t.Fatalf("reused channel %v", port)
			}
			occupied[port] = true
		}
	}
}
