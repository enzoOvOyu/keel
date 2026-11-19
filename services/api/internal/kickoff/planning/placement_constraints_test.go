package planning

import (
	"encoding/json"
	"testing"

	c "keel/services/api/internal/kickoffclient"
)

func TestTextPlacementIsAppliedToGeneratedDraft(t *testing.T) {
	input, models := fixture(2, 2)
	input.Resources[0].Row = ptr("A")
	input.Resources[1].Row = ptr("B")
	input.Constraints = []string{"GPU 全部指定在 R01 的 U1 和 U25"}
	var proposal c.KickoffEngineeringProposal
	if err := json.Unmarshal([]byte(`{"placement_constraints":[{"group_key":"GPU","source_index":0,"fixed_rack":"R01","fixed_u_positions":[1,25],"excluded_rows":["A"]}]}`), &proposal); err != nil {
		t.Fatal(err)
	}
	matched, issues := ApplyPlacementConstraints(input, proposal)
	if len(issues) != 1 || issues[0].Code != "PLACEMENT_TEXT_APPLIED" || input.DeviceGroups[0].FixedRack != nil {
		t.Fatalf("draft constraint or input history incorrect: %+v", issues)
	}
	result := Compute(matched, proposal, models, nil, nil)
	for _, s := range result.Solutions {
		want := map[string]float32{"GPU-00001": 1, "GPU-00002": 25}
		for _, r := range result.Records[s.SolutionKey] {
			if r.Kind == "placement" {
				if value(r.RackKey) != "R01" || value(r.UStart) != want[r.Label] {
					t.Fatal(r)
				}
				delete(want, r.Label)
			}
		}
		if len(want) > 0 {
			t.Fatal(want)
		}
	}
	input.DeviceGroups[0].FixedRack = ptr("R00")
	matched, issues = ApplyPlacementConstraints(input, proposal)
	if len(issues) != 1 || issues[0].Code != "PLACEMENT_CONSTRAINT_CONFLICT" || value(matched.DeviceGroups[0].FixedRack) != "R00" {
		t.Fatalf("explicit placement was not retained: %+v", issues)
	}
}
