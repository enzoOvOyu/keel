package kickoff

import "testing"

func TestRackSummaryPreservesMissingAndConflictingPlacements(t *testing.T) {
	for _, field := range []string{"location.device_u_assignments", "location.original_label"} {
		t.Run(field, func(t *testing.T) {
			engineering := map[string]any{field: "server-a: U01–U10\nserver-b：U11-U20", "location.planned_device_count": "2"}
			attrs := map[string]any{"rack_name": "A01", "engineering": engineering}
			members := rackSummaryPlacements(attrs)
			if len(members) != 2 || members[0] != (summaryPlacement{"server-a", "A01", 1, 10, ""}) || members[1] != (summaryPlacement{"server-b", "A01", 11, 10, ""}) {
				t.Fatalf("unexpected summary members: %v", members)
			}
			matched, conflict := members[0], members[0]
			matched.face = "front"
			conflict.start = 2
			if !coveredSummaryPlacement(members[0], []summaryPlacement{matched}) ||
				coveredSummaryPlacement(members[1], nil) ||
				coveredSummaryPlacement(members[0], []summaryPlacement{matched, conflict}) {
				t.Fatal("summary coverage concealed a missing or conflicting placement")
			}
			engineering[field] = "server-a: U01–U10\nunknown format"
			if got := rackSummaryPlacements(attrs); len(got) != 0 {
				t.Fatal("unsupported content became a partial schedule", got)
			}
			engineering[field] = "server-a: U01–U10\nserver-b: U11–U20"
			attrs["display_name"] = "server-a"
			if got := rackSummaryPlacements(attrs); len(got) != 0 {
				t.Fatal("an explicitly individual placement became a summary", got)
			}
		})
	}
}
