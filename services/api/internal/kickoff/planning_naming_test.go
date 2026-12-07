package kickoff

import (
	"testing"

	c "keel/services/api/internal/kickoffclient"
)

func TestPlanningDeviceNamesKeepReferenceKeys(t *testing.T) {
	ref := func(s string) *string { return &s }
	halfU := float32(5.5)
	item := func(kind c.KickoffInteractiveItemEntityType, key, name string) *c.KickoffInteractiveItem {
		i := &c.KickoffInteractiveItem{EntityType: kind, ItemKey: key}
		i.Attributes.DisplayName = ref(name)
		return i
	}
	conn := item("physical_connection", "cable:fixed", "")
	conn.Attributes.EndpointADevice, conn.Attributes.EndpointAPort = ref("compute-01"), ref("port/1")
	conn.Attributes.EndpointBDevice, conn.Attributes.EndpointBPort = ref("leaf-01"), ref("swp1")
	records := []c.KickoffPlanningRecord{
		{Kind: "resource", Label: "A03", RackKey: ref("rack"), Resource: &c.KickoffInteractiveRackResource{ResourceKey: "rack", DisplayName: ref("DC1-A03"), Room: ref("DC1")}},
		{Kind: "device", Label: "compute-01", RackKey: ref("rack"), AssetType: ref("server"), DeviceRole: ref("gpu_compute"), Item: item("device", "device:compute-01", "compute-01")},
		{Kind: "device", Label: "leaf-01", RackKey: ref("rack"), AssetType: ref("switch"), DeviceRole: ref("leaf"), GroupKey: ref("cpu"), Item: item("device", "device:leaf-01", "leaf-01")},
		{Kind: "placement", Label: "compute-01", UStart: &halfU, Item: item("rack_placement", "placement:compute-01", "compute-01")},
		{Kind: "port", Label: "compute-01/port/1", Item: item("port", "port:compute-01/port/1", "compute-01")},
		{Kind: "connection", Label: "compute-01/port/1 ↔ leaf-01/swp1", RecordKey: "40-fixed", Item: conn},
	}
	groups := []c.KickoffInteractiveDeviceGroup{{GroupKey: "cpu", Purpose: "cpu_compute"}}
	applyPlanningDeviceNames("kf1", records, map[string]int64{"device:compute-01": 17, "device:leaf-01": 26}, "", groups)
	server, leaf := "kf1-dc1-a03-u05h-srv-gpu-00017", "kf1-dc1-a03-unk-sw-clf-00026"
	if records[1].Label != server || records[2].Label != leaf || records[3].Label != server ||
		records[4].Label != server+"/port/1" || deref(records[5].EndpointA) != server+"/port/1" ||
		deref(records[5].Item.Attributes.EndpointBDevice) != leaf {
		t.Fatal("generated labels or endpoint references disagree", records)
	}
	restorePlanningDeviceKeys(records)
	if records[1].Label != "compute-01" || records[5].Label != "compute-01/port/1 ↔ leaf-01/swp1" ||
		records[5].RecordKey != "40-fixed" || records[5].Item.ItemKey != "cable:fixed" {
		t.Fatal("recalculation cannot recover the stable device references")
	}
}
