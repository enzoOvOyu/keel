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
