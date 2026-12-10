package planning

import (
	"testing"

	c "keel/services/api/internal/kickoffclient"
)

func TestEquipmentNetworkIntentExcludesProjectDeliveryReceipt(t *testing.T) {
	r := c.KickoffSiteNetworkRequirement{ConfirmedDesign: &c.KickoffConfirmedNetworkDesign{DesignDigest: "project-design"}}
	want := planningRequirementJSON(r)
	r.ConfirmedDesign.Delivery = &c.KickoffDeliveryAssessment{PhysicalSegments: 1024}
	if got := planningRequirementJSON(r); got != want || r.ConfirmedDesign.Delivery == nil {
		t.Fatal("receipt changed the device intent or was removed from the confirmed design")
	}
	r.ConfirmedDesign.DesignDigest = "other-design"
	if planningRequirementJSON(r) == want {
		t.Fatal("lost identity of the selected design")
	}
}
