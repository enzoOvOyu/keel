package skill

import (
	"slices"
	"testing"

	"keel/services/api/internal/kickoff/knowledge"
)

func TestNetworkArchitectureKeepsOnlySupportedReferences(t *testing.T) {
	result := orderNetworkReferences([]string{"first", "second", "other-supported"}, []string{"invented", "second", "second"})
	if !slices.Equal(result, []string{"second", "first", "other-supported"}) {
		t.Fatal(result)
	}
}

func TestDDNScopedKnowledgeDoesNotCertifyAnotherPlatform(t *testing.T) {
	crossPlatform := knowledge.PlanningSource{
		Title: "DDN AI400X3 network options", URL: "https://www.ddn.com/products/ai400x3/",
	}
	gb200 := knowledge.PlanningSource{
		Title: "DDN AI400X3 reference architecture for GB200 NVL72", URL: "https://www.ddn.com/gb200/ai400x3/",
	}
	if !ddnStorageTargetMatches(storageKnowledgeTarget{}, crossPlatform) ||
		ddnStorageTargetMatches(storageKnowledgeTarget{}, gb200) ||
		!ddnStorageTargetMatches(storageKnowledgeTarget{gb200Scope: true}, gb200) {
		t.Fatal("the DDN source applicability must be tied to the storage product and BOM platform")
	}
}

func TestVASTArchitectureRequiresPlatformScope(t *testing.T) {
	src := knowledge.PlanningSource{URL: "https://www.vastdata.com/resources/forms/white-papers/ncp-high-performance-storage-reference-design-for-nvidia-gb200-and-gb300"}
	if vastStorageTargetMatches(storageKnowledgeTarget{}, src) || !vastStorageTargetMatches(storageKnowledgeTarget{gb300Scope: true}, src) {
		t.Fatal("VAST platform qualification escaped the selected compute group")
	}
}
func TestRubinFacilityOverviewCannotAuthorizeCompute(t *testing.T) {
	ref := previewHardwareReferences([]string{"vera-rubin-nvl72-ncp"})[0]
	item := Evidence{Approved: true, Locator: map[string]any{"canonical_url": "https://docs.nvidia.com/dsx/facilities-infra/reference-design-overview/"}}
	if EvidenceMatchesReference(ref, item) {
		t.Fatal("a reference directory cannot qualify the NCP cabling plan")
	}
}
