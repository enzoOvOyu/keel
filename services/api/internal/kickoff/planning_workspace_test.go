package kickoff

import (
	"testing"

	c "keel/services/api/internal/kickoffclient"
)

func TestPlanningProposalReuseFollowsEngineeringInputs(t *testing.T) {
	prior := c.KickoffInteractiveInput{Objectives: []string{"64 compute servers"}}

	revised := prior
	revised.Objectives = []string{"32 compute servers"}
	if sameArchitecture(prior, revised) {
		t.Fatal("engineering objective changes must invalidate the saved proposal")
	}

	revised = prior
	revised.MaterialDemands = &[]c.KickoffPlanningMaterialDemand{{MaterialType: "optic", Quantity: 20}}
	if !sameArchitecture(prior, revised) {
		t.Fatal("updating optics stock discarded the architecture")
	}
	revised.DisplayName = "Renamed draft"
	if !sameArchitecture(prior, revised) {
		t.Fatal("renaming a draft should preserve the saved proposal")
	}
}
