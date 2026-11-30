package planning

import (
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
	"strings"
	"testing"
)

func TestRackScalePositionsMembersAndExternalDemand(t *testing.T) {
	in, models := fixture(2, 3)
	rootID := *in.DeviceGroups[0].ModelRevisionId
	g := &in.DeviceGroups[0]
	g.AssetType = "rack_scale_system"
	g.Purpose = "compute"
	g.Platform = ptr(c.KickoffInteractiveDeviceGroupPlatform("gb300"))
	m := models[rootID]
	m.Specification.UHeight = nil
	m.Specification.Infrastructure = &cm.CmdbInfrastructureProfile{Category: "rack_scale_system", MaximumPowerW: ptr(float32(100000)), RackHeightU: ptr(48)}
	m.AssemblyTemplates = &[]cm.CmdbAssemblyTemplate{{ExternalNetworkPurposes: ptr([]cm.CmdbAssemblyTemplateExternalNetworkPurposes{"compute"}), TemplatePath: "compute", AssetType: "compute_tray", Quantity: 2, PortTemplatePrefix: ptr("compute-tray"), UHeight: ptr(float32(1))}, {TemplatePath: "fabric", AssetType: "switch_tray", Quantity: 1}, {TemplatePath: "power", AssetType: "power_shelf", Quantity: 1}}
	m.PortTemplates = &[]cm.CmdbPortTemplate{{TemplatePath: "compute-tray/cluster/p1", Name: "p1", PortKind: "ethernet", SupportedSpeedBps: []int{800000000000}}}
	models[rootID] = m
	leafID := uuid.New()
	ps := []cm.CmdbPortTemplate{}
	for n := 0; n < 8; n++ {
		name := string(rune('a' + n))
		ps = append(ps, cm.CmdbPortTemplate{TemplatePath: "data/" + name, Name: name, PortKind: "ethernet", SupportedSpeedBps: []int{800000000000}})
	}
	models[leafID] = cm.CmdbModelRevision{ModelRevisionId: leafID, Specification: cm.CmdbModelSpecification{UHeight: ptr(float32(1)), Infrastructure: &cm.CmdbInfrastructureProfile{Category: "switch", MaximumPowerW: ptr(float32(1000))}}, PortTemplates: &ps}
	in.DeviceGroups = append(in.DeviceGroups, c.KickoffInteractiveDeviceGroup{GroupKey: "LEAF", AssetType: "switch", Role: ptr("leaf"), Quantity: 1, ModelRevisionId: &leafID, Purpose: "compute"})
	for i := range in.Resources {
		in.Resources[i].AvailablePowerW = ptr(float32(200000))
	}
	in.Resources[0].AvailablePowerW = ptr(float32(50000))
	out := Compute(in, c.KickoffEngineeringProposal{PatternIds: []string{"roce-rail-leaf-spine"}}, models, nil, nil)
	if len(out.Solutions) == 0 {
		t.Fatal("no solution")
	}
	replan := RecalculateCables(in, models, nil, out.Solutions[0], out.Records[out.Solutions[0].SolutionKey], nil)
	for _, s := range replan.Solutions {
		n := 0
		for _, r := range replan.Records[s.SolutionKey] {
			if r.Kind == "assembly" {
				n++
			}
		}
		if n != 10 {
			t.Fatalf("cable-only recomputation lost assembly intents: %d", n)
		}
	}
	for _, solution := range out.Solutions {
		if solution.RackCount < 3 {
			t.Fatalf("reserved rack positions lost during optimization: %d", solution.RackCount)
		}
		if solution.ConnectionCount != 4 {
			t.Fatalf("per-member external demand lost: %d", solution.ConnectionCount)
		}
		systems, members, membership, rootDemand := 0, 0, 0, 0
		records := out.Records[solution.SolutionKey]
		for _, r := range records {
			if r.Kind == "device" && r.AssetType != nil && *r.AssetType == "rack_scale_system" {
				systems++
				const field = "location.planned_rack_height_u"
				if value(r.Item.Attributes.Engineering)[field] != "48" || value(r.Item.Attributes.EngineeringUnits)[field] != "U" {
					t.Fatalf("integrated rack has no confirmed height: %+v", r.Item.Attributes)
				}
				if value(r.RackKey) == in.Resources[0].ResourceKey {
					t.Fatal("rack-scale system placed beyond declared site power")
				}
			}
			if r.Kind == "device" && r.ParentLabel != nil && r.AssetType != nil && *r.AssetType != "rack_scale_system" {
				members++
				if r.ModelRevisionId != nil {
					t.Fatal("root model bound onto child")
				}
			}
			if r.Kind == "assembly" {
				membership++
			}
			if r.Kind == "placement" && strings.HasPrefix(r.Label, "GPU-") {
				t.Fatal("rack-scale system or unknown child position allocated as a normal server")
			}
			if r.Kind == "demand" && r.AssetType != nil && *r.AssetType == "rack_scale_system" {
				rootDemand = value(r.Quantity)
			}
		}
		if systems != 2 || members != 8 || membership != 10 || rootDemand != 2 {
			t.Fatalf("invalid assembly quantities: systems=%d members=%d links=%d demand=%d", systems, members, membership, rootDemand)
		}
	}
}

func TestRackScaleReportsInsufficientPowerForEligiblePosition(t *testing.T) {
	in, models := fixture(1, 1)
	in.Resources[0].AvailablePowerW = ptr(float32(150000))
	rs, _ := makeRacks(in, models, Policy(in))
	ds := []device{{key: "NVL-00001", kind: "rack_scale_system", power: ptr(float32(120000))}}
	issues := reserveAssemblies(ds, rs, Policy(in))
	if len(issues) != 1 || issues[0].Code != "ASSEMBLY_POWER_EXCEEDS_SITE" || ds[0].rack != "" {
		t.Fatalf("expected a rack power diagnosis, got %v with rack %q", issues, ds[0].rack)
	}
	in.Resources[0].AvailablePowerW = ptr(float32(200000))
	rs, _ = makeRacks(in, models, Policy(in))
	if issues := reserveAssemblies(ds, rs, Policy(in)); len(issues) != 0 || ds[0].rack == "" {
		t.Fatalf("expected the adequately supplied position to be used, got %v", issues)
	}
}

func TestRackScaleCapacityReadsPublishedMemberPorts(t *testing.T) {
	memberID := uuid.New()
	ports := []cm.CmdbPortTemplate{{Name: "OSFP 1", TemplatePath: "cluster/OSFP1", PortKind: "ethernet", SupportedSpeedBps: []int{800_000_000_000}}}
	models := map[uuid.UUID]cm.CmdbModelRevision{memberID: {ModelRevisionId: memberID, PortTemplates: &ports}}
	root := cm.CmdbModelRevision{AssemblyTemplates: ptr([]cm.CmdbAssemblyTemplate{{
		AssetType: "compute_tray", TemplatePath: "tray", Quantity: 2, ModelRevisionId: &memberID,
		PortTemplatePrefix: ptr("tray"), ExternalNetworkPurposes: ptr([]cm.CmdbAssemblyTemplateExternalNetworkPurposes{"compute"}),
	}})}
	group := c.KickoffInteractiveDeviceGroup{AssetType: "rack_scale_system", GroupKey: "NVL"}
	ds, _ := expandAssemblyDevices([]device{{key: "NVL-00001", kind: group.AssetType, group: group.GroupKey, model: root, groupInput: group}}, models)
	if len(ds) != 3 || len(demandSlots(group, root, models, "compute")) != 2 || demandRails(group, root, models) != 1 {
		t.Fatalf("rack and exact member port demand diverged: %+v", ds)
	}
	for _, member := range ds[1:] {
		if member.model.ModelRevisionId != memberID || len(deviceEndpointSlots(member, "compute")) != 1 {
			t.Fatalf("member lost its published capability: %+v", member)
		}
	}
}

func TestRackScaleKeepsMemberIdentityAcrossNonContiguousPositions(t *testing.T) {
	modelID := uuid.New()
	root := device{key: "NVL", kind: "rack_scale_system", model: cm.CmdbModelRevision{
		ModelRevisionId: modelID,
		Specification: cm.CmdbModelSpecification{
			Infrastructure: &cm.CmdbInfrastructureProfile{RackHeightU: ptr(48)},
		},
		AssemblyTemplates: ptr([]cm.CmdbAssemblyTemplate{{
			TemplatePath: "compute-trays", AssetType: "compute_tray", Quantity: 3,
			UHeight: ptr(float32(1)), UPositions: ptr([]float32{17, 18, 28}),
		}}),
	}}
	members, issues := expandAssemblyDevices([]device{root}, nil)
	if len(issues) != 0 || len(members) != 4 || members[2].start != 18 ||
		members[3].start != 28 || members[3].assemblyPath != "compute-trays/3" {
		t.Fatalf("member positions or identities changed: %+v, %+v", members, issues)
	}
}
