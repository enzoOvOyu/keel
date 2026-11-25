package lifecycle

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

func TestLifecycleEvidenceAndRelationshipRules(t *testing.T) {
	id := uuid.New()
	makeRecord := func(rule, key, domain, value string) evidence.Record {
		return evidence.Record{Key: key, Rule: rule, Domain: domain, State: "present",
			Subject: evidence.Subject{AssetID: id, Label: "Fixture"}, Value: evidence.Value{Text: &value}}
	}
	l := evidence.Snapshot{Records: []evidence.Record{
		makeRecord("inventory.presence", id.String(), "inventory", "server"),
		makeRecord("hardware.composition", id.String()+":slot-a1", "hardware", "DDR5 64 GB"),
		makeRecord("connectivity.lldp", "port-ci", "connectivity", "peer-a"),
		makeRecord("gpu.identity", "gpu-ci", "gpu", "gpu-uuid-a"),
	}, Coverage: map[string]evidence.Coverage{}}
	r := evidence.Snapshot{Records: []evidence.Record{
		makeRecord("hardware.composition", id.String()+":slot-a1", "hardware", "DDR5 32 GB"),
		makeRecord("connectivity.lldp", "port-ci", "connectivity", "peer-b"),
		makeRecord("gpu.identity", "gpu-ci", "gpu", "gpu-uuid-b"),
	}, Coverage: map[string]evidence.Coverage{"inventory": {State: "source_unavailable"}}}
	for kind, quantity := range map[string]float64{"dimm": 16, "gpu": 8} {
		count := evidence.Record{Key: id.String() + ":" + kind, Rule: "hardware.count", Domain: "hardware", State: "present",
			Subject: evidence.Subject{AssetID: id, Label: "Fixture"}, Value: evidence.Value{Number: &quantity, Unit: "count"}}
		l.Records = append(l.Records, count)
		r.Records = append(r.Records, count)
	}
	result := compare(uuid.New(), time.Now(), h.LifecycleCreate{
		ComparisonType: "planned_observed", Domains: []h.LifecycleDomain{"inventory", "hardware", "connectivity", "gpu"},
	}, l, r)
	actual := map[string]h.LifecycleOutcome{}
	for _, row := range result.Rows {
		actual[row.Finding.Rule.Key] = row.Finding.Outcome
	}
	for rule, want := range map[string]h.LifecycleOutcome{
		"inventory.presence": "source_unavailable", "hardware.composition": "value_changed",
		"connectivity.lldp": "relationship_changed", "gpu.identity": "identity_conflict",
	} {
		if actual[rule] != want {
			t.Fatalf("%s: got %s, want %s", rule, actual[rule], want)
		}
	}
	if result.Coverage.Compared != 5 || result.Coverage.Passed != 2 || result.Coverage.Eligible != 6 || result.Coverage.MissingEvidence != 1 {
		t.Fatalf("unexpected coverage: %+v", result.Coverage)
	}
	lldp := newRule("connectivity.lldp", "connectivity", "relationship_match", "high", true, "Compare the evidence for one local port.")
	if got := outcome(lldp, true, "present", "source_unavailable", evidence.Value{}, evidence.Value{}, ""); got != "source_unavailable" {
		t.Fatalf("a failed LLDP source cannot establish a missing connection: %s", got)
	}
}

func TestLifecycleUnknownStateCannotPass(t *testing.T) {
	completeInventory := evidence.Coverage{State: "present", Complete: true}
	if got := sideState(evidence.Record{}, completeInventory, "inventory.model"); got != "not_observed" {
		t.Fatalf("complete membership cannot establish missing model data: %s", got)
	}
	rule := newRule("software.baseline", "software", "version_policy", "high", true, "Approved exact policy")
	value := evidence.Value{Text: pointer("v1")}
	for _, test := range []struct {
		left, right string
		native      string
		want        h.LifecycleOutcome
	}{
		{"unknown", "present", "matched", "evidence_insufficient"},
		{"present", "stale", "matched", "source_stale"},
		{"present", "not_applicable", "rule_not_found", "rule_not_found"},
		{"present", "explicit_clear", "", "version_mismatch"},
		{"explicit_clear", "explicit_clear", "", "matched"},
		{"missing", "missing", "", "matched"},
	} {
		if got := outcome(rule, true, test.left, test.right, value, value, test.native); got != test.want {
			t.Errorf("%s/%s with native %s: got %s, want %s", test.left, test.right, test.native, got, test.want)
		}
	}
}

func BenchmarkLifecycleLargeRecordedComparison(b *testing.B) {
	items := make([]evidence.Record, 10000)
	for i := range items {
		id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprint(i)))
		items[i] = evidence.Record{Key: id.String(), Rule: "inventory.presence", Domain: "inventory",
			Subject: evidence.Subject{AssetID: id, Label: "Fixture"}, Value: evidence.Value{Boolean: pointer(true)}, State: "present"}
	}
	input := h.LifecycleCreate{ComparisonType: "revision_as_of", Domains: []h.LifecycleDomain{"inventory"}}
	snapshot := evidence.Snapshot{Records: items}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		result := compare(uuid.Nil, time.Unix(0, 0), input, snapshot, snapshot)
		if result.Coverage.Passed != len(items) {
			b.Fatalf("comparison lost members: %+v", result.Coverage)
		}
	}
}
