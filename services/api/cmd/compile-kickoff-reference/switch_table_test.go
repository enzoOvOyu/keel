package main

import (
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	"testing"
)

func TestPerPlaneRadixUsesPublishedOneWayCapacity(t *testing.T) {
	for _, planes := range []int{1, 4} {
		capacity := planes * 102_400_000_000_000
		switchProfile := cm.CmdbModelRevision{}
		ext := map[string]any{"manufacturer_part_number": "catalog-part"}
		switchProfile.Specification.Extensions = &ext
		switchProfile.Specification.Infrastructure = &cm.CmdbInfrastructureProfile{SwitchCapacityBps: &capacity}
		sw := skill.DocumentSwitch{PlanesPerChassis: planes, LaneGbps: 200}
		if err := bindSwitchCapacity(&sw, switchProfile); err != nil || sw.Radix != 512 || sw.PartNumber != "catalog-part" {
			t.Fatalf("%d planes: %+v, %v", planes, sw, err)
		}
		sw.Radix = 1024
		if err := bindSwitchCapacity(&sw, switchProfile); err == nil {
			t.Fatal("double-counted chassis capacity")
		}
	}
}
