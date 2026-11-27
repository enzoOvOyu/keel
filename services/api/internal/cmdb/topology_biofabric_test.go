package cmdb

import (
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestBioFabricDeviceRowsAndCableColumns(t *testing.T) {
	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	first, second, parallel, missing, ambiguous, unbound := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	groups := []bioFabricGroup{
		{Cable: &first, A: &a, B: &b, ALabel: "A", BLabel: "B", Count: 1, Complete: 1, Pairs: 1},
		{Cable: &second, A: &c, B: &b, ALabel: "C", BLabel: "B", Count: 1, Complete: 1, Pairs: 1},
		{Cable: &parallel, A: &b, B: &a, ALabel: "B", BLabel: "A", Count: 2, Complete: 2, Pairs: 1},
		{Cable: &missing, A: &d, ALabel: "D", Count: 1, KnownPorts: 1},
		{Cable: &ambiguous, A: &a, B: &d, Count: 2, Complete: 2, Pairs: 2},
		{Connection: &unbound, A: &d, B: &a, Count: 1, Complete: 1, Pairs: 1},
	}
	layout := buildBioFabric(groups)
	if len(layout.rows) != 4 || len(layout.columns) != 4 || len(layout.exceptions) != 3 || layout.included != 5 || layout.records != 8 {
		t.Fatalf("wrong scope counts: rows %d columns %d exceptions %d included %d total %d", len(layout.rows), len(layout.columns), len(layout.exceptions), layout.included, layout.records)
	}
	for row, id := range []uuid.UUID{b, a, c, d} {
		if layout.rows[row].DeviceId != id {
			t.Fatalf("expected stable degree/BFS order, wrong row %d", row)
		}
	}
	for _, id := range []uuid.UUID{first, parallel} {
		column := layout.columns[layout.columnByCable[id]]
		if column.FirstDeviceId != b || column.LastDeviceId == nil || *column.LastDeviceId != a {
			t.Fatalf("incorrect endpoints for parallel cable: %+v", column)
		}
	}
	stub := layout.columns[layout.columnByCable[missing]]
	if stub.LastDeviceId != nil || stub.Status != "incomplete" {
		t.Fatalf("invented endpoint for incomplete cable: %+v", stub)
	}
	slices.Reverse(groups)
	reversed := buildBioFabric(groups)
	for cable, column := range layout.columnByCable {
		if reversed.columnByCable[cable] != column {
			t.Fatalf("layout depends on query order for %v", cable)
		}
	}
}

func TestBioFabricRackAndPlaneEvidence(t *testing.T) {
	rack, remote := uuid.New(), uuid.New()
	host, secondHost, leafA, leafB, otherLeaf := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	rackLabel := "Rack A07"
	makeLink := func(host, sw uuid.UUID, onRack *uuid.UUID, role, plane, rail string) bioFabricGroup {
		cable := uuid.New()
		return bioFabricGroup{
			Cable: &cable, A: &host, B: &sw, Plane: &plane, Technology: "ethernet",
			Network: `planned:["ethernet","compute-east","` + plane + `","` + rail + `"]`,
			AFacts:  bioFabricEndpoint{Kind: "server", Rack: &rack, Port: uuid.New()},
			BFacts:  bioFabricEndpoint{Kind: "switch", Role: role, Rack: onRack, RackLabel: &rackLabel, Port: uuid.New()},
			Count:   1, Complete: 1, Pairs: 1,
		}
	}
	a := makeLink(host, leafA, &rack, "tor_a", "A", "r1")
	b := makeLink(host, leafB, &rack, "compute_leaf", "B", "r1")
	shared := makeLink(host, leafA, &rack, "tor_a", "B", "r2")
	one := makeLink(secondHost, otherLeaf, &remote, "leaf", "A", "r1")
	storage := makeLink(host, leafB, &rack, "compute_leaf", "storage", "")
	storage.Network = "purpose:storage_inband"
	_, _, planes := reviewBioFabricScope([]bioFabricGroup{a, b, shared, one, storage}, "ab", uuid.Nil)
	if len(planes) != 1 || planes[0].ACables != 2 || planes[0].BCables != 2 || planes[0].Both != 1 || planes[0].AOnly != 1 || planes[0].SharedSwitches != 1 || planes[0].PortCountMismatch != 1 || planes[0].RailCountMismatch != 1 {
		t.Fatalf("unexpected A/B scope reconciliation: %+v", planes)
	}
	tor, racks, _ := reviewBioFabricScope([]bioFabricGroup{a, b, shared, one, storage}, "tor", rack)
	if len(tor) != 4 || len(racks) != 1 || racks[0].Switches != 2 || racks[0].DualAccess != 1 || racks[0].InterswitchCables != 0 {
		t.Fatalf("unexpected ToR physical access: %d %+v", len(tor), racks)
	}
	if tor[0].BFacts.Access != "declared_tor" || tor[1].BFacts.Access != "rack_local_leaf" {
		t.Fatalf("ToR evidence basis was lost")
	}
	storageOnly, _, _ := reviewBioFabricScope([]bioFabricGroup{a, storage}, "storage", uuid.Nil)
	if len(storageOnly) != 1 || bioNetwork(storageOnly[0]).kind != "storage_shared" {
		t.Fatalf("shared storage was not kept separate: %+v", storageOnly)
	}
	peer := makeLink(leafA, leafB, &rack, "compute_leaf", "", "")
	peer.AFacts.Kind, peer.AFacts.Role = "switch", "tor_a"
	peer.Purpose = "mlag_peer"
	parallel := makeLink(leafB, leafA, &rack, "tor_a", "", "")
	parallel.AFacts.Kind, parallel.AFacts.Role = "switch", "compute_leaf"
	torWithPeer, rackWithPeer, _ := reviewBioFabricScope([]bioFabricGroup{a, b, peer, parallel}, "tor", rack)
	links := bioRackLinks(torWithPeer, rack)
	if len(links) != 1 || links[0].PeerCableCount != 1 || links[0].CableCount != 2 ||
		links[0].FocusCableId != *peer.Cable || rackWithPeer[0].InterswitchCables != 2 {
		t.Fatalf("physical peer evidence not reconciled: %+v", links)
	}

	other := makeLink(host, leafB, &rack, "compute_leaf", "B", "r1")
	other.Network = `planned:["ethernet","other-fabric","B","r1"]`
	_, separated, _ := reviewBioFabricScope([]bioFabricGroup{a, other}, "tor", rack)
	if separated[0].SingleAccess != 1 || separated[0].DualAccess != 0 {
		t.Fatalf("unrelated networks were counted as dual attachment: %+v", separated)
	}
}
