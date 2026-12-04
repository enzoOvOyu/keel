package provision

import (
	"net/netip"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
)

func TestComputeRoutingNumbersByPlaneAndRail(t *testing.T) {
	host := uuid.New()
	fixedIP := netip.MustParseAddr("192.0.2.9")
	fixedTable, fixedPriority := 100, 500
	intents := []cmdb.HostAddressIntent{
		{Asset: host, Attachment: uuid.New(), Purpose: "gpu_compute", Plane: "Plane A", Rail: "2"},
		{Asset: host, Attachment: uuid.New(), Purpose: "gpu_compute", Plane: "B", Rail: "Rail 2"},
		{Asset: uuid.New(), Attachment: uuid.New(), Purpose: "gpu_compute", Plane: "A", Rail: "2"},
		{Asset: host, Attachment: uuid.New(), Purpose: "inband"},
		{Asset: host, Attachment: uuid.New(), Purpose: "gpu_compute", Plane: "B", Rail: "3", FixedRouting: map[netip.Addr]cmdb.HostAddressRouting{
			fixedIP: {RouteTable: &fixedTable, RulePriority: &fixedPriority},
		}},
	}
	want := []int{1102, 1202, 1102, 0, 1203}
	byAttachment := map[uuid.UUID]int{}
	for i, intent := range intents {
		byAttachment[intent.Attachment] = want[i]
	}
	if err := deriveHostRouting(intents); err != nil {
		t.Fatal(err)
	}
	for _, i := range intents {
		expected := byAttachment[i.Attachment]
		if expected == 0 {
			if i.RouteTable != nil || i.RulePriority != nil {
				t.Fatal("management must use the main table by default")
			}
			continue
		}
		if i.RouteTable == nil || i.RulePriority == nil || *i.RouteTable != expected || *i.RulePriority != expected {
			t.Fatalf("%s/%s must use table and priority %d", i.Plane, i.Rail, expected)
		}
		if route, exists := i.FixedRouting[fixedIP]; exists && (*route.RouteTable != fixedTable || *route.RulePriority != fixedPriority) {
			t.Fatal("published routing changed")
		}
	}
}
