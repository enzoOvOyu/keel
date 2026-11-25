package cmdb

import (
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/lifecycle/evidence"
)

func TestLifecycleNeighborMatchesStableLocalPort(t *testing.T) {
	asset, port, plannedPeer, observedPeer := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	subject := evidence.Subject{AssetID: asset}
	planned, observed := lifecycleNeighbors{}, lifecycleNeighbors{}
	planned.add(subject, port, plannedPeer, []evidence.Reference{{Kind: "planned_connection", ID: uuid.New()}})
	for range 2 {
		observed.add(subject, port, observedPeer, []evidence.Reference{{Kind: "network_adjacency", ID: uuid.New()}})
	}
	left, right := planned[port], observed[port]
	if left.Key != right.Key || left.Rule != right.Rule || left.Value.IDs[0] == right.Value.IDs[0] ||
		left.Evidence[0].Kind == right.Evidence[0].Kind {
		t.Fatal("expected and observed peers must compare under one local port key with independent evidence")
	}
	if right.State != "present" || len(right.Value.IDs) != 1 || len(right.Evidence) != 2 {
		t.Fatal("duplicate evidence for the same peer should stay on a single present record")
	}
	observed.add(subject, port, uuid.New(), []evidence.Reference{{Kind: "network_adjacency", ID: uuid.New()}})
	if record := observed[port]; record.State != "conflict" || len(record.Value.IDs) != 2 || len(record.Evidence) != 3 {
		t.Fatal("distinct peer observations must retain every candidate for the local port")
	}
}
