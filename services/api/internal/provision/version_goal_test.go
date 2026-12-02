package provision

import "testing"

func TestRuntimeBounds(t *testing.T) {
	for _, c := range []struct {
		observed, goal string
		ok             bool
	}{
		{"13.10", "13.2..14", true}, {"13.1", "13.2..14", false}, {"6.8.0-91-generic", "6.8.0-91-generic", true}, {"13.3", "..13.2", false}, {"13.2", "13.2..", true}, {"13.2-rc1", "13.2..", false}, {"13", "14..10", false},
	} {
		if matchesRuntimeGoal(c.observed, c.goal) != c.ok {
			t.Fatalf("%s vs %s", c.observed, c.goal)
		}
	}
}
