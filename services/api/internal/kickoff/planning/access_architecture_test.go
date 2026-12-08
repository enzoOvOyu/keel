package planning

import (
	"slices"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestBOMAccessArchitectureGeneratesCPUAndIndependentStorage(t *testing.T) {
	port := func(path, connector, kind string, gbps int) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{TemplatePath: path, Name: path, Connector: ptr(connector), PortKind: kind, SupportedSpeedBps: []int{gbps * 1_000_000_000}}
	}
	input := c.KickoffInteractiveInput{NetworkTechnology: "recommend", IncludeStorage: ptr(false)}
	models := map[uuid.UUID]cm.CmdbModelRevision{}
	add := func(key, kind, role, group string, product uuid.UUID, quantity int, ports ...cm.CmdbPortTemplate) {
		revision := uuid.New()
		models[revision] = cm.CmdbModelRevision{ModelId: product, ModelRevisionId: revision, PortTemplates: &ports}
		input.DeviceGroups = append(input.DeviceGroups, c.KickoffInteractiveDeviceGroup{
			GroupKey: key, AssetType: kind, Role: &role, Quantity: quantity, NetworkGroup: &group, ModelRevisionId: &revision,
		})
	}
	add("cpu", "server", "cpu_compute", "pod", uuid.New(), 1,
		port("management/host/lom1", "RJ45", "ethernet", 1), port("management/host/lom2", "RJ45", "ethernet", 1),
		port("storage/data1", "QSFP112", "ethernet", 200), port("storage/data2", "QSFP112", "ethernet", 200),
		port("oob/bmc", "RJ45", "ethernet", 1))
	add("inband", "switch", "management_switch", "pod", uuid.New(), 2,
		port("ports/1", "RJ45", "ethernet", 1))
	add("storage", "storage", "storage_server", "pod", uuid.MustParse("8aed5313-2599-4add-ba77-52ac17a28fa8"), 1,
		port("storage/peer-a/data1", "OSFP", "ethernet", 400), port("storage/peer-b/data2", "OSFP", "ethernet", 400),
		port("oob/bmc", "RJ45", "ethernet", 1))
	add("storage-switch", "switch", "storage_switch", "pod", uuid.New(), 2,
		port("ports/1", "OSFP", "ethernet", 400), port("ports/2", "QSFP112", "ethernet", 200), port("ports/3", "OSFP", "ethernet", 400))
	proposal := c.KickoffEngineeringProposal{}
	effective, compute := ApplyReferenceRequirements(input, proposal, models)
	if len(compute) != 0 {
		t.Fatalf("CPU-only estate must not produce a GPU compute plane: %+v", compute)
	}
	storage := storagePlans(effective.SiteConstraints)["pod"]
	if storage.Intent == nil || storage.Intent.Solution != "ddn_ai400x3" || storage.Intent.Transport != "roce" ||
		value(storage.Intent.RoceVersion) != 2 || storage.Intent.LinkGbps != 400 || value(storage.Intent.HostLinkGbps) != 200 ||
		value(storage.MinimumMemberCount) != 2 {
		t.Fatalf("expected independent 400G appliance/200G host RoCEv2 storage: %+v / %+v", storage, storage.Intent)
	}
	preview := ArchitecturePreview(input, "pod", models)
	for _, link := range []c.KickoffNetworkLinkPreviewLink{"management_access", "storage_access", "storage_appliance_access"} {
		if !slices.ContainsFunc(preview, func(p c.KickoffNetworkLinkPreview) bool {
			return p.Link == link && p.State == "compatible"
		}) {
			t.Fatalf("expected a compatible %s preview: %+v", link, preview)
		}
	}
	output := Compute(effective, proposal, models, nil, nil)
	counts := map[string]int{}
	for _, record := range output.Records[engineeringSolutionKey] {
		if record.Kind == "connection" {
			counts[value(record.Plane)]++
		}
	}
	if counts["management"] != 2 || counts["storage"] != 5 || counts["compute"] != 0 {
		for _, record := range output.Records[engineeringSolutionKey] {
			if record.Kind == "connection" || record.Kind == "issue" {
				t.Logf("%s %s %s %s %s", value(record.Plane), value(record.EndpointA), value(record.EndpointB), record.Status, value(record.Message))
			}
		}
		t.Fatalf("generator must emit separate CPU and storage port pairs: %v", counts)
	}
	input.DeviceGroups = append(input.DeviceGroups[:3], c.KickoffInteractiveDeviceGroup{
		AssetType: "switch", GroupKey: "other-switch", NetworkGroup: ptr("other"), Role: ptr("storage_switch"), Quantity: 1,
	})
	withoutLocalSwitch := storagePlans(ResolveAccessArchitecture(input, models).SiteConstraints)["pod"]
	if withoutLocalSwitch.Mode != "dedicated" || withoutLocalSwitch.Intent != nil {
		t.Fatalf("storage in another group must not complete this group's recommendation: %+v", withoutLocalSwitch)
	}
	input.SiteConstraints = &c.KickoffSitePlanningConstraints{StorageGroups: ptr([]c.KickoffSiteStorageGroup{{NetworkGroup: "pod", Mode: "none"}})}
	if got := siteStorageModes(ResolveAccessArchitecture(input, models).SiteConstraints)["pod"]; got != "none" {
		t.Fatalf("explicit omission was overridden: %s", got)
	}
}

func TestBOMSharedAndInfiniBandStorageKeepTheirNetworkSemantics(t *testing.T) {
	for _, tc := range []struct {
		name, switchRole, transport, path, mode string
	}{
		{"shared Ethernet", "management_switch", "ethernet", "storage-inband/data1", "converged"},
		{"dedicated InfiniBand", "storage_switch", "infiniband", "storage/data1", "dedicated"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			models := map[uuid.UUID]cm.CmdbModelRevision{}
			groups := []c.KickoffInteractiveDeviceGroup{}
			for _, spec := range []struct{ key, asset, role, path string }{
				{"cpu", "server", "cpu_compute", tc.path},
				{"array", "storage", "storage_server", tc.path},
				{"switch", "switch", tc.switchRole, "ports/sw1"},
			} {
				id := uuid.New()
				models[id] = cm.CmdbModelRevision{ModelRevisionId: id, PortTemplates: ptr([]cm.CmdbPortTemplate{{
					TemplatePath: spec.path, Name: spec.path, Connector: ptr("QSFP112"), PortKind: tc.transport, SupportedSpeedBps: []int{200_000_000_000},
				}})}
				groups = append(groups, c.KickoffInteractiveDeviceGroup{
					GroupKey: spec.key, AssetType: spec.asset, Role: ptr(spec.role), Quantity: 1, ModelRevisionId: &id,
				})
			}
			in := c.KickoffInteractiveInput{DeviceGroups: groups}
			got := value(value(ResolveAccessArchitecture(in, models).SiteConstraints).StorageGroups)
			if len(got) != 1 || string(got[0].Mode) != tc.mode {
				t.Fatalf("expected %s: %+v", tc.mode, got)
			}
			if tc.transport == "infiniband" && (got[0].Intent == nil || got[0].Intent.Transport != "infiniband" || got[0].Intent.RoceVersion != nil) {
				t.Fatalf("InfiniBand must not use an Ethernet or RoCE profile: %+v", got[0].Intent)
			}
		})
	}
}
