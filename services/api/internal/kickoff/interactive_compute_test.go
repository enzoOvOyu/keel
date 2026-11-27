package kickoff

import (
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestComputePlatformsArePerGroupAndClearServerOnlyConstraints(t *testing.T) {
	p1, p2 := c.KickoffInteractiveDeviceGroupPlatform("gb300"), c.KickoffInteractiveDeviceGroupPlatform("h200")
	u := float32(10)
	same := true
	prior := c.KickoffInteractiveDeviceGroupPlatform("b300")
	in := c.KickoffInteractiveInput{
		EquipmentProfiles: []c.KickoffInteractiveInputEquipmentProfiles{"b300"},
		DeviceGroups: []c.KickoffInteractiveDeviceGroup{
			{GroupKey: "nvl", Platform: &p1, AssetType: "server", FixedUStart: &u, SameRack: &same},
			{GroupKey: "h", Platform: &p2, AssetType: "server", Purpose: "compute"},
			{GroupKey: "mgmt", Platform: &prior, AssetType: "server", Purpose: "management"},
		},
	}
	normalizeComputeGroups(&in)
	if len(in.EquipmentProfiles) != 2 || in.EquipmentProfiles[0] != "gb300" || in.EquipmentProfiles[1] != "h200" {
		t.Fatal("legacy default survived or mixed groups were excluded", in.EquipmentProfiles)
	}
	if in.DeviceGroups[0].AssetType != "rack_scale_system" || in.DeviceGroups[0].FixedUStart != nil || in.DeviceGroups[0].SameRack != nil {
		t.Fatal("rack system retained server placement semantics")
	}
	if in.DeviceGroups[1].AssetType != "server" || in.DeviceGroups[2].Purpose != "management" || in.DeviceGroups[2].Platform != nil {
		t.Fatal("unrelated group changed")
	}
}

func TestPlanningModelProfileDeterminesLegacyGroupPlatform(t *testing.T) {
	id := uuid.New()
	platform := cm.CmdbInfrastructureProfileComputePlatform("h200")
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{
		{GroupKey: "compute", Purpose: "compute", AssetType: "server", ModelRevisionId: &id},
		{GroupKey: "management", Purpose: "management", AssetType: "server"},
	}}
	models := map[uuid.UUID]cm.CmdbModelRevision{
		id: {Specification: cm.CmdbModelSpecification{
			Infrastructure: &cm.CmdbInfrastructureProfile{Category: "server", ComputePlatform: &platform},
		}},
	}
	if err := applyPlanningModelProfiles(&in, models); err != nil {
		t.Fatal(err)
	}
	if len(in.EquipmentProfiles) != 1 || in.EquipmentProfiles[0] != "h200" || deref(in.DeviceGroups[0].Platform) != "h200" || in.DeviceGroups[1].Platform != nil {
		t.Fatalf("expected model-backed group technology inputs, got %+v", in)
	}
}
