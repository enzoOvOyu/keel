package kickoff

import (
	"testing"

	c "keel/services/api/internal/kickoffclient"
)

func TestDeliveryDigestDistinguishesSwappedPortsWithIdenticalTotals(t *testing.T) {
	input := c.KickoffInteractiveInput{}
	solution := c.KickoffPlanningSolution{ConnectionCount: 2}
	portA, portB := "leaf-a/1", "leaf-b/1"
	rows := []c.KickoffPlanningRecord{
		{Kind: "connection", Label: "gpu-1/cx8", EndpointB: &portA},
		{Kind: "connection", Label: "gpu-2/cx8", EndpointB: &portB},
	}
	digest := func() string { return deliveryAssessment(input, solution, rows, nil).OutputDigest }
	want := digest()
	rows[0], rows[1] = rows[1], rows[0]
	if digest() != want {
		t.Fatal("record ordering changed the engineering result")
	}
	rows[0].EndpointB, rows[1].EndpointB = rows[1].EndpointB, rows[0].EndpointB
	if digest() == want {
		t.Fatal("port swap with unchanged counts escaped comparison")
	}
}

func TestDeliveryRecommendationPrefersBuildableAndKeepsAlternatives(t *testing.T) {
	blocked, reference, buildable := "blocked", "reference", "buildable"
	options := []c.KickoffComputeArchitectureChoice{
		{ArchitectureId: &blocked},
		{ArchitectureId: &reference, Confirmation: &c.KickoffConfirmedNetworkDesign{Delivery: &c.KickoffDeliveryAssessment{ReferenceLanes: 8}}},
		{ArchitectureId: &buildable, Confirmation: &c.KickoffConfirmedNetworkDesign{Delivery: &c.KickoffDeliveryAssessment{PhysicalSegments: 8}}},
	}
	head := c.KickoffNetworkLinkPreview{ComputeArchitectures: &options}
	selectDeliveryRecommendation(&head)
	if deref(head.RecommendedArchitectureId) != buildable || len(*head.ComputeArchitectures) != 3 {
		t.Fatal("expected buildable recommendation and all alternatives")
	}
	options = options[:2]
	selectDeliveryRecommendation(&head)
	if deref(head.RecommendedArchitectureId) != reference {
		t.Fatal("expected qualified reference")
	}
	options = options[:1]
	selectDeliveryRecommendation(&head)
	if head.RecommendedArchitectureId != nil {
		t.Fatal("unconfirmed design was recommended")
	}
}
