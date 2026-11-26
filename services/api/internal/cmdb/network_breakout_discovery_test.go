package cmdb

import (
	"testing"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
)

func TestCumulusBreakoutUsesObservedLanesAndPublishedCage(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	planned := []plannedBreakout{
		{id: first, name: "Port 1[2x400G:1]", cage: "1", template: "Port 1", mode: "2x400G", channels: 2},
		{id: second, name: "Port 1[2x400G:2]", cage: "1", template: "Port 1", mode: "2x400G", channels: 2},
	}
	physical := func(name string) NetworkDiscoveredEndpoint {
		return NetworkDiscoveredEndpoint{PhysicalPort: &c.CmdbPortRecord{Name: name, PortKind: "ethernet"}}
	}
	got := matchCumulusBreakouts([]NetworkDiscoveredEndpoint{physical("swp1s1"), physical("swp1s0")}, planned)
	if len(got) != 2 || got["swp1s0"] != first || got["swp1s1"] != second {
		t.Fatalf("unexpected breakout mapping %v", got)
	}
	for _, observed := range [][]NetworkDiscoveredEndpoint{
		{physical("swp1")}, {physical("swp1s0"), physical("swp2s1")},
		{physical("swp1s0"), physical("swp1s1"), physical("swp1s2"), physical("swp1s3")},
	} {
		if got := matchCumulusBreakouts(observed, planned); len(got) != 0 {
			t.Fatalf("different cage or mode matched %v", got)
		}
	}
}
