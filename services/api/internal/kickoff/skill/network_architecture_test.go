package skill

import (
	"slices"
	"testing"

	"keel/services/api/internal/kickoff/knowledge"
	c "keel/services/api/internal/kickoffclient"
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

func TestDesignCitationMustDescribeChosenSizing(t *testing.T) {
	page := 30
	b300 := c.KickoffComputeArchitectureChoice{HgxNcpSizing: &c.KickoffHgxNcpSizing{Page: 30}}
	rubin := c.KickoffComputeArchitectureChoice{ReferenceSizing: &c.KickoffComputeReferenceSizing{SourcePages: []int{30, 31}}}
	for _, candidate := range []c.KickoffComputeArchitectureChoice{b300, rubin} {
		if !matchesDesignPage(candidate, &page) || !matchesDesignPage(candidate, "30") || matchesDesignPage(candidate, 19) || matchesDesignPage(candidate, nil) {
			t.Fatal("accepted an unrelated chapter or rejected the published sizing page")
		}
	}
}
