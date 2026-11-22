package kickoff

import (
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/kickoff/ingestion"
	"keel/services/api/internal/kickoff/ports"
	"keel/services/api/internal/kickoff/skill"
)

func TestSourceConnectionPlansCandidateAndExistingOwner(t *testing.T) {
	device, existing := uuid.New(), uuid.New()
	v := reviewCandidate{Content: map[string]any{
		"entity_type": "physical_connection",
		"attributes": map[string]any{
			"endpoint_a": "node/cx8-1/1", "endpoint_a_device": "node", "endpoint_a_port": "cx8-1/1",
			"endpoint_b": "switch/swp1", "endpoint_b_device": "switch", "endpoint_b_port": "swp1",
			"engineering": map[string]any{"endpoint_a.device_candidate_id": device.String(), "endpoint_a.slot": "PCI2"},
		},
		"field_evidence": []any{map[string]any{"project_evidence_ref": uuid.New().String()}},
	}}
	q := ports.ImportRelationQuery{EndpointA: "node/cx8-1/1", EndpointB: "switch/swp1"}
	proposed := matchingSourceConnection(v, &q, map[uuid.UUID]sourceConnectionOwner{
		device: {id: device, name: "node", ready: true},
	}, nil)
	if q.EndpointA != "" || q.EndpointB != "switch/swp1" {
		t.Fatalf("uncommitted owner escaped into CMDB lookup: %+v", q)
	}
	base := ports.ImportRelationPlan{Issue: "CONNECTION_ENDPOINTS_REQUIRED", SourceEndpoints: []ports.SourceEndpoint{{}, {AssetID: existing, Name: "swp1"}}}
	plan := combineSourceConnection(v, base, proposed)
	if plan.Issue != "" || !hasSourceConnectionDependency(&plan) || *plan.SourceEndpoints[0].AssetCandidateID != device || plan.SourceEndpoints[0].Name != "cx8-1/1" || plan.SourceEndpoints[1].AssetID != existing {
		t.Fatalf("explicit dependency or scoped port lost: %+v", plan)
	}
	missing := combineSourceConnection(v, ports.ImportRelationPlan{Issue: "CONNECTION_ENDPOINTS_REQUIRED"}, proposed)
	if missing.Issue == "" || missing.SourceEndpoints[1].OwnerLabel != "switch" {
		t.Fatalf("missing owner falsely ready: %+v", missing)
	}
	base.Issue = "CONNECTION_ENDPOINT_AMBIGUOUS"
	if plan := combineSourceConnection(v, base, proposed); plan.Issue != base.Issue {
		t.Fatalf("real CMDB ambiguity was hidden: %+v", plan)
	}
}

func TestRepeatedHostInventoryHeaderReplacesPriorColumns(t *testing.T) {
	firstHeaders := []string{"资产编号", "设备角色", "设备名称", "设备类型", "品牌", "设备型号", "设备U数", "SN", "机柜编号"}
	nextHeaders := []string{"资产编号", "主机名", "角色", "型号", "厂商", "SN", "机房编号", "机柜编号", "机柜U数", "落位"}
	row := func(n int, values []string) ingestion.Row {
		out := ingestion.Row{Number: n, Headers: firstHeaders}
		for _, value := range values {
			out.Cells = append(out.Cells, ingestion.Cell{Raw: value})
		}
		return out
	}
	state := map[string]string{}
	if _, _, reference := sourceRowPlan(row(12, nextHeaders), skill.EngineeringPlan{}, state); !reference {
		t.Fatal("the second inventory header was treated as a record")
	}
	items := extractEngineering(row(13, []string{"A-001", "node-1", "GPU", "example-model", "vendor", "SN-001", "RM1", "A07", "U15", "RM1-A07-U15"}), uuid.New(), skill.EngineeringPlan{}, state)
	if len(items) != 1 || items[0].Content["entity_type"] != "device" {
		t.Fatalf("expected a host inventory row: %+v", items)
	}
	attrs := items[0].Content["attributes"].(map[string]any)
	if attrs["display_name"] != "node-1" || attrs["asset_type"] != "server" || attrs["model_name"] != "example-model" || attrs["serial_number"] != "SN-001" ||
		attrs["engineering"].(map[string]any)["location.original_label"] != "RM1-A07-U15" {
		t.Fatalf("inventory fields reused the previous section's columns: %+v", attrs)
	}
}

func TestWorkbookEndpointOwnerProposalUsesTypedEvidenceOnce(t *testing.T) {
	importID, doc, chunk := uuid.New(), uuid.New(), uuid.New()
	makeRecord := func(a, b string, typed bool) workbookRecord {
		r := workbookRecord{id: uuid.New(), document: doc, kind: "physical_connection", attrs: map[string]any{"endpoint_a_device": "compute-1", "endpoint_a_port": a, "endpoint_b_device": "other-1", "endpoint_b_port": b}, data: map[string]any{}}
		r.fields = []map[string]any{{"field_path": "endpoint_a_device", "project_evidence_ref": uuid.New().String()}}
		if typed {
			r.data["endpoint_a.device_category"] = "server"
			r.fields = append(r.fields, map[string]any{"field_path": "engineering.endpoint_a.device_category", "project_evidence_ref": uuid.New().String()})
		}
		return r
	}
	rows := []workbookRecord{makeRecord("p1", "q1", true), makeRecord("p2", "q2", false)}
	patches, devices := prepareWorkbookConnectionPatches(importID, rows, []uuid.UUID{chunk, chunk}, map[uuid.UUID]*workbookSources{doc: newWorkbookSources()}, nil, nil, nil)
	if len(devices) != 1 || devices[0].Source != doc || devices[0].Chunk == chunk {
		t.Fatalf("expected one evidence-backed device in a device commit group: %+v", devices)
	}
	for _, p := range patches {
		if p.Engineering["endpoint_a.device_candidate_id"] != devices[0].ID.String() || p.Engineering["endpoint_b.device_candidate_id"] != nil {
			t.Fatalf("typed evidence was lost or manufactured an unknown device: %+v", p)
		}
	}
}

func TestWorkbookDeviceReferenceUsesIndependentOwner(t *testing.T) {
	field := func(path string) map[string]any {
		return map[string]any{"field_path": path, "project_evidence_ref": uuid.NewString()}
	}
	owner := workbookRecord{id: uuid.New(), attrs: map[string]any{"display_name": "edge-1", "asset_type": "switch"},
		data:   map[string]any{"device.customer_asset_id": "S-01", "network.management_ip": "192.0.2.1"},
		fields: []map[string]any{field("display_name"), field("engineering.device.customer_asset_id")}}
	address := field("engineering.network.loopback_ip")
	ref := workbookRecord{id: uuid.New(), attrs: map[string]any{"display_name": " Edge-1 "},
		data:   map[string]any{"network.loopback_ip": "192.0.2.10", "network.management_ip": "192.0.2.2"},
		fields: []map[string]any{field("engineering.device.name"), address, field("engineering.network.management_ip")}}
	editable := map[uuid.UUID]bool{owner.id: true, ref.id: true}
	links, patches := workbookDeviceReferences([]workbookRecord{ref, owner}, editable)
	if len(links) != 1 || links[ref.id].candidate != owner.id.String() || len(patches) != 1 ||
		patches[0].Engineering["network.loopback_ip"] != "192.0.2.10" || patches[0].Engineering["network.management_ip"] != nil ||
		patches[0].Evidence[0]["project_evidence_ref"] != address["project_evidence_ref"] {
		t.Fatal("network reference lost its owner or evidence, or overwrote existing facts", links, patches)
	}
	delete(editable, owner.id)
	if links, patches := workbookDeviceReferences([]workbookRecord{owner, ref}, editable); len(links) != 1 || len(patches) != 0 {
		t.Fatal("frozen device must retain its evidence and values", links, patches)
	}
	other := owner
	other.id = uuid.New()
	other.data = map[string]any{"device.customer_asset_id": "S-02"}
	if links, _ := workbookDeviceReferences([]workbookRecord{owner, ref, other}, editable); len(links) != 0 {
		t.Fatal("two independent same-name devices must remain ambiguous", links)
	}
	ref.data["device.customer_asset_id"] = "S-01"
	ref.fields = append(ref.fields, field("engineering.device.customer_asset_id"))
	if links, _ := workbookDeviceReferences([]workbookRecord{owner, ref, other}, editable); links[ref.id].candidate != owner.id.String() {
		t.Fatal("explicit asset number should resolve the shared name", links)
	}
}

func TestWorkbookEndpointResolvesEquivalentPlacementLabel(t *testing.T) {
	device := workbookRecord{id: uuid.New(), attrs: map[string]any{"display_name": "site_A-05-14U-3", "asset_type": "server"},
		data:   map[string]any{"location.rack": "Site_A-05", "location.u_start": "14U-"},
		fields: []map[string]any{{"field_path": "display_name"}, {"field_path": "engineering.location.rack"}, {"field_path": "engineering.location.u_start"}}}
	doc := uuid.New()
	sources := map[uuid.UUID]*workbookSources{doc: newWorkbookSources()}
	indexWorkbookDevicePlacement(sources[doc].identities, device)
	mk := func(unit string) workbookRecord {
		return workbookRecord{id: uuid.New(), document: doc, kind: "physical_connection",
			attrs: map[string]any{"endpoint_a_device": "SITE-A05-14U-3-", "endpoint_a_port": "eth0"},
			data:  map[string]any{"endpoint_a.rack": "SITE-A05", "endpoint_a.u_start": unit}}
	}
	patches, proposals := prepareWorkbookConnectionPatches(uuid.New(), []workbookRecord{mk("U14"), mk("15")}, nil, sources, nil, nil, nil)
	if len(proposals) != 0 || patches[0].Engineering["endpoint_a.device_candidate_id"] != device.id.String() ||
		patches[1].Engineering["endpoint_a.device_candidate_id"] != nil {
		t.Fatal("equivalent location labels require the same independently recorded rack and U", patches, proposals)
	}
}
