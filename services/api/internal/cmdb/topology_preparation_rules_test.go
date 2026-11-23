package cmdb

import (
	"github.com/google/uuid"
	"testing"
)

func TestTopologyPreparationOnlyApplicableMissingFacts(t *testing.T) {
	id := uuid.New()
	yes := true
	for _, tc := range []struct {
		name, kind, role string
		model, placement *uuid.UUID
		rack             *uuid.UUID
		geometry         *bool
		views            []string
		want             string
		blocking         bool
		rackScale        bool
	}{
		{name: "located server needs no catalog or Pod", kind: "server", placement: &id, views: []string{"global", "rack_detail", "physical_cabling", "link_tracing"}},
		{name: "cabling does not need location or model", kind: "server", views: []string{"physical_cabling"}},
		{name: "reviewed rack locates a server in global", kind: "server", rack: &id, views: []string{"global"}},
		{name: "reviewed U still needs occupancy confirmation", kind: "server", rack: &id, views: []string{"rack_detail"}, want: "PLACEMENT_REQUIRED"},
		{name: "NVL72 system uses assembly rather than device U placement", kind: "rack_scale_system", rack: &id, views: []string{"rack_detail"}},
		{name: "global rack does not need model", kind: "rack", views: []string{"global"}},
		{name: "exact elevation needs rack configuration once", kind: "rack", views: []string{"rack_detail"}, want: "MODEL_REQUIRED"},
		{name: "NVL72 uses pinned system geometry", kind: "rack", rackScale: true, views: []string{"rack_detail"}},
		{name: "bound model missing height is local degradation", kind: "rack", model: &id, views: []string{"rack_detail"}, want: "RACK_GEOMETRY_REQUIRED"},
		{name: "cable is never a placed device", kind: "cable", views: []string{"global", "rack_detail", "physical_cabling", "link_tracing"}},
		{name: "captured height needs no new model", kind: "rack", geometry: &yes, views: []string{"rack_detail"}},
		{name: "known rack geometry complete", kind: "rack", model: &id, geometry: &yes, views: []string{"rack_detail"}},
		{name: "unplaced device remains visible", kind: "server", views: []string{"global"}, want: "PLACEMENT_REQUIRED"},
		{name: "no port facts do not block other planning", kind: "server", views: []string{"link_tracing"}},
		{name: "unknown role stays explicit", kind: "switch", views: []string{"network_architecture"}, want: "NETWORK_ROLE_UNKNOWN"},
		{name: "explicit role reused", kind: "switch", role: "leaf", views: []string{"network_architecture"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			views := map[string]bool{}
			for _, view := range tc.views {
				views[view] = true
			}
			var got []string
			appendTopologyPreparationGaps(id, tc.kind, tc.role, tc.model, tc.placement, tc.rack, nil, tc.geometry, tc.rackScale, views, func(_ uuid.UUID, _, code, _ string, blocking bool) {
				got = append(got, code)
				if blocking != tc.blocking {
					t.Errorf("blocking=%v want %v", blocking, tc.blocking)
				}
			})
			if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0] != tc.want) {
				t.Fatalf("gaps %v want %q", got, tc.want)
			}
		})
	}
}
