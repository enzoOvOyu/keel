package planning

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestPublishedTrayPortAssignments(t *testing.T) {
	ports := []cm.CmdbPortTemplate{
		{TemplatePath: "storage-inband/BF1-P1", Name: "p1", PortKind: "ethernet"},
		{TemplatePath: "storage-inband/BF1-P2", Name: "p2", PortKind: "ethernet"},
		{TemplatePath: "management/BMC", Name: "bmc", PortKind: "ethernet"},
	}
	tray := device{kind: "compute_tray", referenceModelID: uuid.MustParse("d37b6f83-8317-4e1b-b8ff-abeff468f980"), model: cm.CmdbModelRevision{PortTemplates: &ports}}
	check := func(mode, plane string, want ...string) {
		t.Helper()
		var names []string
		for _, p := range trayAccessSlots(tray, plane, mode) {
			names = append(names, p.Name)
		}
		if !slices.Equal(names, want) {
			t.Fatalf("%s/%s: got %v, want %v", mode, plane, names, want)
		}
	}
	check("dedicated", "management", "p1")
	check("dedicated", "storage", "p2")
	check("converged", "management", "p1", "p2")
	check("dedicated", "oob", "bmc")
	tray.referenceModelID = uuid.Nil
	check("dedicated", "management")
	check("dedicated", "storage", "p1", "p2")
}

func TestManagementInventorySeparatesServiceAndOwnOOB(t *testing.T) {
	port := func(path string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: path, TemplatePath: path, Connector: ptr("RJ45"), PortKind: "ethernet", SupportedSpeedBps: []int{1_000_000_000}}
	}
	host := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), PortTemplates: ptr([]cm.CmdbPortTemplate{port("inband/1"), port("management/bmc")})}
	sw := cm.CmdbModelRevision{ModelRevisionId: uuid.New(), PortTemplates: ptr([]cm.CmdbPortTemplate{port("ports/1"), port("ports/2"), port("management/bmc")})}
	models := map[uuid.UUID]cm.CmdbModelRevision{sw.ModelRevisionId: sw, host.ModelRevisionId: host}
	groups := []c.KickoffInteractiveDeviceGroup{
		{GroupKey: "hosts", AssetType: "server", Role: ptr("cpu_compute"), Quantity: 1, ModelRevisionId: &host.ModelRevisionId},
		{GroupKey: "mgmt", AssetType: "switch", Role: ptr(ManagementSwitchRole), Quantity: 2, ModelRevisionId: &sw.ModelRevisionId},
		{GroupKey: "oob", AssetType: "switch", Role: ptr("oob_switch"), Quantity: 3, ModelRevisionId: &sw.ModelRevisionId},
	}
	in := c.KickoffInteractiveInput{DeviceGroups: groups}
	proposal := c.KickoffEngineeringProposal{PatternIds: []string{"oob-fanout", "host-management-fanout"}}
	sized, findings := SizeSwitches(in, proposal, models)
	var spareCount int
	for _, r := range PlannedSpareRecords(in, findings) {
		if r.Kind == "device" {
			if value(r.Item.Attributes.Engineering)["planning.inventory_role"] != "spare" {
				t.Fatal(r)
			}
			spareCount++
		}
	}
	if spareCount == 0 {
		t.Fatal("expected spare inventory")
	}
	for _, g := range sized.DeviceGroups {
		if g.GroupKey == "mgmt" && g.Quantity != 1 {
			t.Fatalf("management quantity %d", g.Quantity)
		}
	}
	ds, _ := planningDevices(sized, models, Policy(sized))
	pairs, findings := network(ds, proposal)
	if len(pairs) != 3 {
		t.Fatalf("expected host management, host BMC and active switch management, got %d: %+v", len(pairs), findings)
	}
}
