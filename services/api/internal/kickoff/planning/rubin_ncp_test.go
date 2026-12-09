package planning

import (
	"fmt"
	"strings"
	"testing"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestRubinNCPReferenceCapacity(t *testing.T) {
	tests := []struct {
		name                                  string
		units, hardware, uplinks, leaf, spine int
		shuffle                               bool
	}{
		{"single SU", 1, 0, 252, 32, 16, false},
		{"16 SU alternative", 16, 1, 256, 512, 256, false},
		{"before external uplink shuffle", 32, 1, 252, 1024, 504, false},
		{"external uplink shuffle", 33, 1, 252, 1056, 672, true},
		{"single ASIC maximum", 128, 0, 252, 4096, 2016, true},
		{"multi ASIC maximum", 128, 2, 252, 1024, 504, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := rubinNCPSizing(tc.units*14, rubinNCPImplementations[tc.hardware], tc.uplinks)
			if got.LeafCount != tc.leaf || got.SpineCount != tc.spine || got.UplinkShuffle != tc.shuffle ||
				got.Planes != 8 || got.Rails != 4 || got.UnitCount != tc.units {
				t.Fatalf("wrong switch or shuffle budget: %+v", got)
			}
		})
	}
}

func TestRubinSizingSeparatesRackDomainFromNetworkPortRates(t *testing.T) {
	sizing := rubinNCPSizing(14, rubinNCPImplementations[2], 252)
	domain, south := sizing.NvlinkDomain, sizing.Southbound
	if domain == nil || domain.Generation != 6 || domain.GpuPackages != 72 ||
		domain.ComputeTrays != 18 || domain.VeraCpus != 36 || domain.SwitchTrays != 9 || domain.NvswitchAsics != 36 {
		t.Fatalf("wrong NVLink reference domain: %+v", domain)
	}
	if south == nil || south.PortsPerTray != 2 || south.PortGbps != 400 ||
		sizing.AccessLaneGbps != 200 || value(sizing.NominalTrayAccessGbps) != 6400 || len(value(sizing.TrayLanes)) != 32 {
		t.Fatalf("wrong north–south or scale-out budget: %+v", sizing)
	}
}

func TestRubinTrayLaneCoordinates(t *testing.T) {
	references := []struct {
		plane, rail int
		want        rubinTrayLane
	}{
		{1, 1, rubinTrayLane{1, 1, 1, 1, 1}},
		{4, 2, rubinTrayLane{1, 2, 8, 2, 2}},
		{5, 1, rubinTrayLane{3, 3, 1, 3, 1}},
		{8, 4, rubinTrayLane{7, 8, 8, 8, 4}},
	}
	for _, tc := range references {
		if got := rubinNCPTrayLane(tc.plane, tc.rail); got != tc.want {
			t.Fatalf("plane %d rail %d: got %+v, want %+v", tc.plane, tc.rail, got, tc.want)
		}
	}
}

func TestRubinNCPQualifiesAllLaneAssignments(t *testing.T) {
	variant := rubinNCPImplementations[2]
	sizing := rubinNCPSizing(14, variant, 252)
	group := "rubin"
	input := c.KickoffInteractiveDeviceGroup{NetworkGroup: &group}
	model := cm.CmdbModelRevision{Specification: cm.CmdbModelSpecification{
		Extensions: ptr(map[string]any{"manufacturer_part_number": variant.partNumber}),
	}}
	devices := map[string]device{}
	routes := map[[4]string]c.KickoffOpticalShuffleRoute{}
	var links []pair
	add := func(a, b string, plane, rail int, optic bool) {
		id := fmt.Sprint(len(links))
		links = append(links, pair{a: a, b: b, pa: id, pb: id, group: group,
			planningPlane: fmt.Sprint(plane), rail: fmt.Sprint(rail), linkRateBPS: 200_000_000_000})
		if optic {
			routes[[4]string{a, id, b, id}] = c.KickoffOpticalShuffleRoute{SourceOptic: &c.KickoffOpticalShuffleOptic{}}
		}
	}
	for plane := 1; plane <= sizing.Planes; plane++ {
		chassisGroup := (plane - 1) / variant.planeSharing
		for spine := 1; spine <= 2; spine++ {
			key := fmt.Sprintf("spine-%d-%d", chassisGroup, spine)
			devices[key] = device{key: key, kind: "switch", role: "spine", groupInput: input, model: model}
		}
		for rail := 1; rail <= sizing.Rails; rail++ {
			leaf := fmt.Sprintf("leaf-%d-%d", chassisGroup, rail)
			devices[leaf] = device{key: leaf, kind: "switch", role: "leaf", groupInput: input, model: model}
			for rack := 1; rack <= sizing.Racks; rack++ {
				parent := fmt.Sprintf("rack-%02d", rack)
				devices[parent] = device{key: parent, kind: "rack_scale_system", groupInput: input}
				for tray := 1; tray <= 18; tray++ {
					key := fmt.Sprintf("%s-tray-%02d", parent, tray)
					devices[key] = device{key: key, parent: parent, kind: "compute_tray", role: "gpu_compute",
						groupInput: input, externalPurposes: []string{"compute"}}
					add(key, leaf, plane, rail, true)
				}
			}
			for lane := 0; lane < sizing.UplinksPerLeaf; lane++ {
				add(leaf, fmt.Sprintf("spine-%d-%d", chassisGroup, lane%2+1), plane, rail, false)
			}
		}
	}
	if err := qualifyRubinNCPSchedule(group, sizing, variant, devices, links, routes); err != nil {
		t.Fatal(err)
	}
	access := links[0]
	key := [4]string{access.a, access.pa, access.b, access.pb}
	direct := routes[key]
	withPanel := direct
	withPanel.Panels = []c.KickoffOpticalShuffleHop{{}}
	routes[key] = withPanel
	if err := qualifyRubinNCPSchedule(group, sizing, variant, devices, links, routes); err == nil || !strings.Contains(err.Error(), "external panel on the SN6800-LD direct path") {
		t.Fatalf("direct access with an external shuffle: %v", err)
	}
	delete(routes, key)
	if err := qualifyRubinNCPSchedule(group, sizing, variant, devices, links, routes); err == nil || !strings.Contains(err.Error(), "tray optic to port mapping") {
		t.Fatalf("missing tray optic on a direct path: %v", err)
	}
	routes[key] = direct
	links[len(links)-1].b = links[len(links)-2].b
	if err := qualifyRubinNCPSchedule(group, sizing, variant, devices, links, routes); err == nil || !strings.Contains(err.Error(), "uplink lanes") {
		t.Fatalf("unbalanced spine pairing must fail even with unchanged total lanes: %v", err)
	}
}
