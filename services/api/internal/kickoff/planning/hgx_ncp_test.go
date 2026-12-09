package planning

import (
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
		got := hgxNcpRules[tc.rule].size(tc.nodes)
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
