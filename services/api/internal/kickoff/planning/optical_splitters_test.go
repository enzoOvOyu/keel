package planning

import (
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestOpticalSplitterKeepsOneOpticAndOneCablePerMPOExit(t *testing.T) {
	makeModel := func(fields map[string]interface{}) cm.CmdbModelRevision {
		return cm.CmdbModelRevision{ModelRevisionId: uuid.New(), Specification: cm.CmdbModelSpecification{Extensions: &fields}}
	}
	const rate = 200_000_000_000
	source := makeModel(map[string]interface{}{
		"electrical_connector": "OSFP", "optical_connector": "2x MPO-12/APC", "optical_port_count": 2,
		"per_optical_port_speed_bps": 2 * rate, "fiber_mode": "single_mode", "protocols": []string{"Ethernet"},
	})
	peer := makeModel(map[string]interface{}{
		"electrical_connector": "QSFP112", "optical_connector": "MPO-12/APC",
		"fiber_mode": "single_mode", "protocols": []string{"Ethernet"},
	})
	makeFiber := func(length float32) cm.CmdbModelRevision {
		return makeModel(map[string]interface{}{
			"cable_topology": "splitter", "cable_construction": "passive_fiber", "fiber_mode": "single_mode",
			"connector_a": "MPO-12/APC", "connector_b": "2x MPO-12/APC", "length_m": length,
			"branch_count": 2, "branch_speed_bps": rate, "optical_splitter_profile": opticalSplitterProfile{source.ModelRevisionId, peer.ModelRevisionId, 50},
		})
	}
	short, long := makeFiber(5), makeFiber(10)
	catalog := []cm.CmdbModelRevision{source, peer, short, long}
	index := makeCableIndex(catalog, ModelKinds{source.ModelRevisionId: "optic", peer.ModelRevisionId: "optic", short.ModelRevisionId: "cable", long.ModelRevisionId: "cable"})
	mode := cm.CmdbBreakoutMode{ChildCount: 4, ChildSpeedBps: rate}
	var pairs []pair
	for i, n := range []string{"1", "2", "3", "4"} {
		port := cm.CmdbPortTemplate{Name: "OSFP[4x200:" + n + "]", TemplatePath: "osfp" + planningModePath + "4x200/" + n, Connector: ptr("OSFP"), SupportedSpeedBps: []int{rate}, BreakoutModes: &[]cm.CmdbBreakoutMode{mode}}
		other := cm.CmdbPortTemplate{Name: "data", TemplatePath: "data", Connector: ptr("QSFP112"), SupportedSpeedBps: []int{rate}}
		row := pair{a: "leaf", b: "peer-" + n, pa: port.Name, pb: other.Name, ap: port, bp: other, technology: "ethernet", plane: "storage"}
		if i%2 == 1 {
			row.a, row.b, row.pa, row.pb, row.ap, row.bp = row.b, row.a, row.pb, row.pa, row.bp, row.ap
		}
		pairs = append(pairs, row)
	}
	// 在同一个已确认对端交换机上，两根分支线可按机柜重排；主机口和预算不能改变。
	converged := append([]pair(nil), pairs...)
	hosts := []device{{key: "leaf"}}
	for i := range converged {
		e := &converged[i]
		leaf, host, leafPort, hostPort := splitterPorts(*e)
		e.a, e.b, e.ap, e.bp, e.pa, e.pb = host, leaf, hostPort, leafPort, hostPort.Name, leafPort.Name
		e.service = "compute_inband"
		hosts = append(hosts, device{key: host, rack: []string{"R1", "R2"}[i%2]})
	}
	groupConvergedFanouts(converged, hosts, map[string]*ConfirmedFabric{"": {}}, index, c.KickoffInteractiveInput{})
	for i, want := range []string{"1", "3", "2", "4"} {
		if converged[i].bp.TemplatePath != "osfp"+planningModePath+"4x200/"+want || converged[i].b != "leaf" || converged[i].pa != "data" {
			t.Fatalf("unexpected rack-aware assignment: %+v", converged[i])
		}
	}
	var records []c.KickoffPlanningRecord
	for _, e := range pairs {
		records = append(records, c.KickoffPlanningRecord{RecordKey: "40-" + plannedConnectionKey(e), Kind: "connection", Status: "assembly_required", Item: connectionItem(plannedConnectionKey(e), e, map[string]string{})})
	}
	rows, seen := map[uuid.UUID]*opticBOM{}, map[string]uuid.UUID{}
	route := func(e pair, _ string) (float32, float32, string) {
		_, b, _, _ := splitterPorts(e)
		if b == "peer-3" {
			return 6, 7, "route"
		}
		return 3, 4, "route"
	}
	bom, selected, meters, _ := selectOpticalSplitters(pairs, records, index, c.KickoffInteractiveInput{}, nil, rows, seen, catalog, route)
	if selected != 4 || len(bom) != 2 || meters != 15 || rows[source.ModelRevisionId].count != 1 || rows[peer.ModelRevisionId].count != 4 {
		t.Fatalf("unexpected material allocation: links=%d, cables=%d, meters=%v, optic rows=%+v", selected, len(bom), meters, rows)
	}
	for i, r := range records {
		fields := value(r.Item.Attributes.Engineering)
		want, length := "leaf/OSFP/mpo-1", "5000"
		if i >= 2 {
			want, length = "leaf/OSFP/mpo-2", "10000"
		}
		if fields["expected.cable_assembly.key"] != want || fields["expected.cable_assembly.length_mm"] != length {
			t.Fatalf("incorrect physical assembly for branch %d: %v", i+1, fields)
		}
	}
	for i := range records {
		records[i].Status = "assembly_required"
	}
	racks := map[string]device{"peer-1": {rack: "R1"}, "peer-2": {rack: "R2"}, "peer-3": {rack: "R3"}, "peer-4": {rack: "R3"}}
	if _, n, _, _ := selectOpticalSplitters(pairs, records, index, c.KickoffInteractiveInput{}, racks, rows, seen, catalog, route); n != 2 || records[0].Status != "assembly_required" || records[1].Status != "assembly_required" {
		t.Fatal("only the cross-rack exit should remain unresolved")
	}
	for i := range records {
		records[i].Status = "assembly_required"
	}
	Ext(short)["manufacturer_part_number"] = "MFP7E20-N005"
	Ext(long)["manufacturer_part_number"] = "MFP7E20-N010"
	if cables, n, length, _ := selectOpticalSplitters(pairs, records, index, c.KickoffInteractiveInput{}, racks, rows, seen, catalog, route); n != 4 || len(cables) != 2 || length != 15 {
		t.Fatalf("source-end split must reach both racks and allocate one cable per exit: links=%d cables=%d length=%v", n, len(cables), length)
	}
	records[0].Status = "catalog_sku"
	for i := 1; i < len(records); i++ {
		records[i].Status = "assembly_required"
	}
	if _, n, _, _ := selectOpticalSplitters(pairs, records, index, c.KickoffInteractiveInput{}, nil, rows, seen, catalog, route); n != 0 {
		t.Fatal("a cage with an existing incompatible cable must not be partially converted")
	}
}
