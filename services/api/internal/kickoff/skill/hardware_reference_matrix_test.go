package skill

import (
	c "keel/services/api/internal/kickoffclient"
	"slices"
	"testing"
)

func TestHardwareMatrixKeepsDocumentAndExecutableReferencesSeparate(t *testing.T) {
	executable := EngineeringCatalog().References
	for _, ref := range executable {
		if ref.HardwareFamily == nil || ref.ReferenceTrack == nil || ref.ScalableUnitSize < 1 || len(ref.SourceUrls) == 0 {
			t.Errorf("%s must retain its matrix family, reference track and sourced SU", ref.ReferenceId)
		}
	}
	refs := previewHardwareReferences([]string{"dgx-rubin-nvl8-xdr", "vera-rubin-nvl72-ncp", "rtx-pro-enterprise"})
	if len(refs) != 3 {
		t.Fatalf("expected three independently scoped documentation profiles, got %d", len(refs))
	}
	for _, ref := range refs {
		if slices.ContainsFunc(executable, func(r c.KickoffEngineeringReference) bool { return r.ReferenceId == ref.ReferenceId }) {
			t.Errorf("documentation profile %s may not be used to generate real links", ref.ReferenceId)
		}
	}
}
