package cmdb

import (
	k "keel/services/api/internal/kickoffclient"
	"testing"
)

func TestRegisteredPlanningSpaceRetainsHalfUAndUnionsFactLayers(t *testing.T) {
	intervals := []k.KickoffPlanningInterval{{Start: 1, Height: 2}, {Start: 1, Height: 2}, {Start: 4.5, Height: 1}}
	free := registeredPlanningSpace(6, &intervals)
	if len(free) != 2 || free[0].Start != 3 || free[0].Height != 1.5 || free[1].Start != 5.5 || free[1].Height != 1.5 {
		t.Fatalf("registered occupancy projected incorrectly: %+v", free)
	}
	if len(registeredPlanningSpace(6, nil)) != 1 {
		t.Fatal("empty registered occupancy lost the explicit planning range")
	}
}
