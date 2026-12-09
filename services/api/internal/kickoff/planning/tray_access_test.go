package planning

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestStoragePeerDefaultUsesSelectedHostPorts(t *testing.T) {
	const gigabit = 1_000_000_000
	port := func(path, name string, rate int) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{TemplatePath: path, Name: name, PortKind: "ethernet", Connector: ptr("QSFP112"), SupportedSpeedBps: []int{rate * gigabit}}
	}
	rack := func(id uuid.UUID, ports []cm.CmdbPortTemplate) cm.CmdbModelRevision {
		return cm.CmdbModelRevision{
			ModelId: id, ModelRevisionId: uuid.New(), PortTemplates: &ports,
			AssemblyTemplates: ptr([]cm.CmdbAssemblyTemplate{{
				TemplatePath: "compute-trays", AssetType: "compute_tray", Quantity: 2, PortTemplatePrefix: ptr("compute-tray"),
				ExternalNetworkPurposes: ptr([]cm.CmdbAssemblyTemplateExternalNetworkPurposes{"management", "storage"}),
			}}),
		}
	}
	gb300 := rack(uuid.MustParse("d37b6f83-8317-4e1b-b8ff-abeff468f980"), []cm.CmdbPortTemplate{
		port("compute-tray/storage-inband/BF1-P1", "BF1-P1", 400),
		port("compute-tray/storage-inband/BF1-P2", "BF1-P2", 400),
	})
	gb200 := rack(uuid.MustParse("e1225982-5eda-52e5-853b-8b6e37320a63"), []cm.CmdbPortTemplate{
		port("compute-tray/inband/M1", "M1", 200),
		port("compute-tray/inband/M2", "M2", 200),
		port("compute-tray/storage/S1", "S1", 200),
		port("compute-tray/storage/S2", "S2", 200),
	})
	eightGPU := cm.CmdbModelRevision{
		ModelId: uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193"), ModelRevisionId: uuid.New(),
		PortTemplates: ptr([]cm.CmdbPortTemplate{
			port("storage/fast", "fast", 400), port("storage/slow", "slow", 200),
		}),
	}
	switches := cm.CmdbModelRevision{
		ModelRevisionId: uuid.New(),
		PortTemplates: ptr([]cm.CmdbPortTemplate{
			port("ports/a", "a", 400), port("ports/b", "b", 400),
			port("ports/c", "c", 200), port("ports/d", "d", 200),
			port("ports/e", "e", 400), port("ports/f", "f", 400),
		}),
	}
	models := map[uuid.UUID]cm.CmdbModelRevision{}
	for _, model := range []cm.CmdbModelRevision{gb300, gb200, eightGPU, switches} {
		models[model.ModelRevisionId] = model
	}
	for _, tc := range []struct {
		name, kind      string
		mode            c.KickoffSiteStorageGroupMode
		revision        uuid.UUID
		rate            int
		explicit        *int
		wantPeers       int
		wantStorage     []string
		wantManagement  []string
		wantPortFinding bool
	}{
		{"GB300 dedicated", "rack_scale_system", "dedicated", gb300.ModelRevisionId, 400, nil, 1, []string{"BF1-P2"}, []string{"BF1-P1"}, false},
		{"GB300 preserves two requested peers", "rack_scale_system", "dedicated", gb300.ModelRevisionId, 400, ptr(2), 2, []string{"BF1-P2"}, []string{"BF1-P1"}, true},
		{"GB300 accepts one explicit peer", "rack_scale_system", "dedicated", gb300.ModelRevisionId, 400, ptr(1), 1, []string{"BF1-P2"}, []string{"BF1-P1"}, false},
		{"GB300 converged", "rack_scale_system", "converged", gb300.ModelRevisionId, 400, nil, 2, []string{"BF1-P1", "BF1-P2"}, nil, false},
		{"GB200 dedicated", "rack_scale_system", "dedicated", gb200.ModelRevisionId, 200, nil, 2, []string{"S1", "S2"}, []string{"M1", "M2"}, false},
		{"8 GPU needs matching line rates", "server", "dedicated", eightGPU.ModelRevisionId, 400, nil, 1, []string{"fast"}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := c.KickoffInteractiveInput{
				IncludeOob: ptr(false),
				DeviceGroups: []c.KickoffInteractiveDeviceGroup{
					{GroupKey: "host", AssetType: tc.kind, Quantity: 1, ModelRevisionId: &tc.revision},
					{GroupKey: "stor", AssetType: "switch", Role: ptr("storage_switch"), Quantity: 2, ModelRevisionId: &switches.ModelRevisionId},
					{GroupKey: "mgmt", AssetType: "switch", Role: ptr(ManagementSwitchRole), Quantity: 2, ModelRevisionId: &switches.ModelRevisionId},
				},
				SiteConstraints: &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{
					Mode: tc.mode, MinimumMemberCount: tc.explicit,
				}})},
			}
			if tc.mode == "dedicated" {
				(*in.SiteConstraints.StorageGroups)[0].Intent = &c.StorageNetworkIntent{Transport: "roce", Solution: "ddn_ai400x3", LinkGbps: tc.rate}
			}
			review := DeviceDemandReview(in, models, "en")
			proposal := c.KickoffEngineeringProposal{PatternIds: []string{"storage-fanout", "host-management-fanout"}}
			effective, _ := ApplyReferenceRequirements(in, proposal, models)
			if got := value((*review.EffectiveStorageRequirements)[0].MinimumMemberCount); got != tc.wantPeers {
				t.Fatalf("input review derived %d peers, want %d", got, tc.wantPeers)
			}
			out := Compute(effective, proposal, models, nil, nil)
			if got := value((*out.Solutions[0].EffectiveStorageRequirements)[0].MinimumMemberCount); got != tc.wantPeers {
				t.Fatalf("generation derived %d peers, want %d", got, tc.wantPeers)
			}
			if (*in.SiteConstraints.StorageGroups)[0].MinimumMemberCount != tc.explicit {
				t.Fatal("effective storage requirement changed the draft")
			}
			found := slices.ContainsFunc(out.Solutions[0].Issues, func(i c.KickoffPlanningIssue) bool {
				return i.Code == "SITE_STORAGE_HOST_PORT_MODE" && i.Detail != nil &&
					value(i.Detail.Available) == 1 && value(i.Detail.Required) == 2
			})
			if found != tc.wantPortFinding {
				t.Fatalf("unexpected host-port finding: %t", found)
			}
			reviewFinding := slices.ContainsFunc(value(review.Actions), func(a c.KickoffDeviceDemandAction) bool {
				return value(a.Subject) == "network_requirements:storage:" && strings.Contains(a.Check, "least-equipped host")
			})
			if reviewFinding != tc.wantPortFinding {
				t.Fatalf("unexpected device-demand action: %+v", review.Actions)
			}
			ds, _ := planningDevices(effective, models, Policy(effective))
			pairs, _ := networkWithSite(ds, proposal, effective.SiteConstraints)
			checked := 0
			for _, host := range ds {
				if host.group != "host" || host.kind == "rack_scale_system" {
					continue
				}
				checked++
				var storage, management []string
				peers := map[string]bool{}
				for _, link := range pairs {
					if link.a != host.key {
						continue
					}
					if link.plane == "storage" || tc.mode == "converged" && storageAccessSlot(link.ap) {
						storage = append(storage, link.ap.Name)
						peers[link.b] = true
					} else if link.plane == "management" {
						management = append(management, link.ap.Name)
					}
				}
				slices.Sort(storage)
				slices.Sort(management)
				if !slices.Equal(storage, tc.wantStorage) || !slices.Equal(management, tc.wantManagement) ||
					len(peers) != len(tc.wantStorage) {
					t.Fatalf("%s: storage %v, management %v, distinct peers %v", host.key, storage, management, peers)
				}
			}
			if checked == 0 {
				t.Fatal("no hosts checked")
			}
			if tc.revision == gb300.ModelRevisionId && tc.mode == "dedicated" {
				preview := NetworkLinkPreview(in, "", models)
				for _, link := range []c.KickoffNetworkLinkPreviewLink{"management_access", "storage_access"} {
					if !slices.ContainsFunc(preview, func(p c.KickoffNetworkLinkPreview) bool {
						return p.Link == link && slices.Contains(p.SpeedsBps, int64(tc.rate)*gigabit)
					}) {
						t.Fatalf("%s rate absent from preview: %+v", link, preview)
					}
				}
			}
		})
	}
}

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
	tray.referenceModelID = uuid.MustParse("8992dfd6-bcfa-436b-92df-4a45335ace43")
	tray.model.VariantId = uuid.MustParse("6a1bc41b-055f-4848-8841-43ed105a34e0")
	ports[0].TemplatePath, ports[1].TemplatePath = "storage-inband/BF4-P1", "storage-inband/BF4-P2"
	check("dedicated", "management", "p1", "p2")
	check("dedicated", "storage")
	check("converged", "management", "p1", "p2")
	check("none", "management", "p1", "p2")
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
