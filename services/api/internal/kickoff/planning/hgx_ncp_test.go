package planning

import (
	"fmt"
	"keel/services/api/internal/kickoff/skill"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestHgxB300NcpDocumentDimensioning(t *testing.T) {
	for _, tc := range []struct {
		rule, nodes, leaves, spines, supers int
		shuffle                             bool
	}{
		{0, 128, 32, 16, 0, false},
		{0, 2048, 512, 256, 0, true},
		{1, 1024, 256, 128, 0, false},
		{2, 1024, 256, 128, 0, false},
		{3, 4096, 1024, 512, 0, true},
		{4, 8192, 2048, 2048, 1024, false},
		{4, 16384, 4096, 4096, 2048, false},
		{5, 8192, 2048, 2048, 1024, false},
	} {
		program := skill.ReviewedNodeProgram(cm.CmdbModelRevision{ModelId: uuid.MustParse("314de043-1fc8-4e8d-b375-2da513cc7d8c"), VariantId: uuid.MustParse("1ca69122-7d79-4c17-97ce-a6d678282e26")}, "beba7d82556c155be1662c3744b13691ecd5e5b80a6d10ee2b7c11841c7696ee")
		got := nodeFabricSize(program.Rules[tc.rule], tc.nodes)
		if got.LeafCount != tc.leaves || got.SpineCount != tc.spines || got.SuperSpineCount != tc.supers || got.UplinkShuffle != tc.shuffle {
			t.Errorf("rule %d, %d nodes: %+v", tc.rule, tc.nodes, got)
		}
	}
}

func TestHgxB300NcpRequiresExactCatalogVariant(t *testing.T) {
	id := uuid.New()
	host := c.KickoffInteractiveDeviceGroup{GroupKey: "compute", AssetType: "server", Purpose: "compute", Quantity: 128, ModelRevisionId: &id}
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{host}, NetworkTechnology: "recommend"}
	model := cm.CmdbModelRevision{ModelId: uuid.MustParse("314de043-1fc8-4e8d-b375-2da513cc7d8c"), VariantId: uuid.MustParse("1ca69122-7d79-4c17-97ce-a6d678282e26")}
	model.Specification.Extensions = ptr(map[string]any{"kickoff_node_program": skill.ReviewedNodeProgram(model, "beba7d82556c155be1662c3744b13691ecd5e5b80a6d10ee2b7c11841c7696ee")})
	models := map[uuid.UUID]cm.CmdbModelRevision{id: model}
	options := architectureOptions(in, "", models, true, []string{hgxNcpReference})
	if len(options) != 4 {
		t.Fatalf("expected four supported NCP designs, got %d", len(options))
	}
	for _, option := range options {
		if option.HgxNcpSizing == nil || option.Reference.ReferenceId != hgxNcpReference || option.Confirmation != nil {
			t.Fatalf("unexpected NCP candidate: %+v", option)
		}
	}
	model.VariantId = uuid.New()
	models[id] = model
	if targets := ArchitectureReferenceTargets(in, "", models); len(targets) != 0 {
		t.Fatalf("different variant must not inherit the NCP rules: %+v", targets)
	}
}

func TestHgxSelectedProgramPortSchedule(t *testing.T) {
	host := cm.CmdbModelRevision{ModelId: uuid.MustParse("314de043-1fc8-4e8d-b375-2da513cc7d8c"), VariantId: uuid.MustParse("1ca69122-7d79-4c17-97ce-a6d678282e26")}
	program := skill.ReviewedNodeProgram(host, "beba7d82556c155be1662c3744b13691ecd5e5b80a6d10ee2b7c11841c7696ee")
	var cages []cm.CmdbPortTemplate
	for i := 1; i <= 8; i++ {
		p := cm.CmdbPortTemplate{TemplatePath: fmt.Sprintf("cluster/OSFP%d", i), Name: fmt.Sprintf("CX-8 %d", i), PortKind: "ethernet", Connector: ptr("OSFP"), SupportedSpeedBps: []int{800 * bitsPerGb}}
		p.BreakoutModes = ptr([]cm.CmdbBreakoutMode{{ModeName: "4x200G", ChildCount: 4, ChildSpeedBps: 200 * bitsPerGb}, {ModeName: "2x400G", ChildCount: 2, ChildSpeedBps: 400 * bitsPerGb}})
		cages = append(cages, p)
	}
	host.PortTemplates = &cages
	for _, nodes := range []int{128, 157, 769, 2048} {
		rules := program.Rules[:4]
		if nodes == 2048 {
			rules = rules[:1]
		}
		for _, r := range rules {
			spec := nodeFabricSize(r, nodes)
			var switches []cm.CmdbPortTemplate
			for i := 0; i < 64; i++ {
				p := cages[0]
				p.TemplatePath = fmt.Sprintf("switch/OSFP%d", i)
				p.Name = p.TemplatePath
				for j := 1; j <= r.Planes; j++ {
					switches = append(switches, breakoutChild(p, cm.CmdbBreakoutMode{ModeName: fmt.Sprintf("%dx%dG", r.Planes, r.LaneGbps), ChildSpeedBps: r.LaneGbps * bitsPerGb}, j))
				}
			}
			var ds []device
			for i := 0; i < nodes; i++ {
				ds = append(ds, device{key: fmt.Sprintf("host-%05d", i), kind: "server", model: host})
			}
			for _, tier := range []struct {
				role  string
				count int
			}{{"leaf", spec.LeafCount}, {"spine", spec.SpineCount}} {
				for i := 0; i < tier.count; i++ {
					ds = append(ds, device{key: fmt.Sprintf("%s-%05d", tier.role, i), kind: "switch", role: tier.role, model: cm.CmdbModelRevision{PortTemplates: &switches}})
				}
			}
			links, err := nodeFabricPairs(ds, "", spec)
			if err != nil {
				t.Fatal(nodes, spec.Planes, err)
			}
			used := map[[2]string]bool{}
			mpo := map[[2]string]bool{}
			access := 0
			var shuffle []b300OpticalCircuit
			direct := map[b300MPO]b300MPO{}
			for _, l := range links {
				rate := pairRate(l)
				a, b := b300OpticalSocket(l.a, l.ap, rate), b300OpticalSocket(l.b, l.bp, rate)
				if l.shuffle {
					shuffle = append(shuffle, b300OpticalCircuit{l, a, b})
				} else {
					if a.lane != b.lane {
						t.Fatalf("%d hosts: direct MPO must preserve lanes: %v → %v", nodes, a, b)
					}
					a.lane, b.lane = 0, 0
					for _, ends := range [][2]b300MPO{{a, b}, {b, a}} {
						if previous, exists := direct[ends[0]]; exists && previous != ends[1] {
							t.Fatalf("%d hosts: direct MPO %v assigned multiple peers", nodes, ends[0])
						}
						direct[ends[0]] = ends[1]
					}
				}
				if l.rail != "" {
					access++
					mpo[[2]string{l.a, l.refSocketA}] = true
					if l.shuffle != spec.AccessShuffle {
						t.Fatal("access shuffle")
					}
				}
				for _, end := range [][2]string{{l.a, l.ap.TemplatePath}, {l.b, l.bp.TemplatePath}} {
					if used[end] {
						t.Fatal("duplicate endpoint", end)
					}
					used[end] = true
				}
			}
			if access != nodes*8*r.Planes || len(links) != 2*access || len(mpo) != nodes*16 {
				t.Fatal(nodes, spec, access, len(links), len(mpo))
			}
			blocks, err := b300ShuffleBlocks(shuffle)
			if err != nil {
				t.Fatal(nodes, spec, err)
			}
			if nodes == 128 && spec.AccessShuffle && len(blocks) != 1024 {
				t.Fatalf("128 hosts require 1024 2×2 blocks, got %d", len(blocks))
			}
			if nodes == 2048 && (!spec.UplinkShuffle || len(blocks) != 32768) {
				t.Fatalf("expected access and uplink shuffle at 2048 hosts, got %d blocks", len(blocks))
			}
		}
	}
}

func TestHgxRA11859PublishedScalePoints(t *testing.T) {
	host := cm.CmdbModelRevision{ModelId: uuid.MustParse("d37e237f-99de-4f5a-ab81-82d2ff650210"), VariantId: uuid.MustParse("40a4ba05-ee42-479f-978c-8406cccca9c0")}
	program := skill.ReviewedNodeProgram(host, "1f5e3478af521d83e1c4856380b13bf8c535c52116e72bd360b2e71f89c4619c")
	if program == nil || len(program.Rules) != 1 {
		t.Fatal("missing published rule")
	}
	for _, row := range []struct{ nodes, su, leaf, spine, core int }{{128, 4, 16, 16, 8}, {256, 8, 32, 32, 16}, {512, 16, 64, 64, 32}, {4096, 128, 512, 512, 256}} {
		got := nodeFabricSize(program.Rules[0], row.nodes)
		if got.DocumentId != node400Document || got.LaneGbps != 400 || got.AccessShuffle || got.UplinkShuffle || got.SuCount != row.su || got.LeafCount != row.leaf || got.SpineCount != row.spine || got.SuperSpineCount != row.core {
			t.Fatalf("%d hosts: %+v", row.nodes, got)
		}
	}
}
