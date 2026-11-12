package kickoff

import "testing"

func TestReviewedRoleUsesExplicitEngineeringField(t *testing.T) {
	for _, tc := range []struct{ role, want string }{{"", "oob-leaf"}, {"spine", "spine"}} {
		v := reviewCandidate{Content: map[string]any{"entity_type": "device", "attributes": map[string]any{"device_role": tc.role, "engineering": map[string]any{"device.role": "oob-leaf"}}}}
		if got := reviewedImportDetails(v).DeviceRole; got != tc.want {
			t.Fatalf("role %q, want %q", got, tc.want)
		}
	}
}
