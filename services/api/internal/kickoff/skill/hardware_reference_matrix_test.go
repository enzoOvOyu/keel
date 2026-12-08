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

func TestNCPKnowledgeRequiresExactPartnerDocumentID(t *testing.T) {
	const spx = "https://partners.nvidia.com/DocumentDetails?DocID=1151654"
	const ib = "https://partners.nvidia.com/DocumentDetails?DocID=1154094"
	if sameReferenceDocument(spx, ib) || sameReferenceDocument(spx, "https://partners.nvidia.com/DocumentDetails") ||
		!sameReferenceDocument(spx, spx+"&locale=en") {
		t.Fatal("knowledge from a different NVOnline document must never qualify for the selected fabric")
	}
}
