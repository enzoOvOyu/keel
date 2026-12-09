package planning

import (
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"

	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func TestConvergedTierBudget(t *testing.T) {
	const rate = 400000000000
	socket := fabricSocket{port: cm.CmdbPortTemplate{PortKind: "ethernet", SupportedSpeedBps: []int{rate}}}
	for _, tiers := range []int{2, 3} {
		groups := 1
		top := "spine"
		if tiers == 3 {
			groups = 4
			top = "core"
		}
		model := fabricChassis{group: "optical", intended: "management", eligibleUpper: true}
		for range 12 {
			model.sockets = append(model.sockets, socket)
		}
		tree := fabricTree{peers: map[string][]c.KickoffFabricPeer{}, models: []fabricChassis{model}, stock: map[string]int{"optical": 2}, used: map[string]int{}, gaps: map[string]bool{}}
		needs := []fabricPortNeed{{row: c.KickoffFabricPortDemand{GroupKey: "trays", Partition: "compute_inband", SpeedBps: rate, Count: 24}, floor: rate}}
		tree.build(skill.ConvergedBand{Tiers: tiers, Groups: groups, Shared: top}, []string{"compute_inband"}, needs)
		if len(tree.gaps) != 0 || tree.used["optical"] <= tree.stock["optical"] {
			t.Fatalf("expected buildable sizing above stock: %v, %v", tree.gaps, tree.used)
		}
		peerPorts := 0
		for _, peer := range tree.peers["trays/"] {
			peerPorts += peer.Ports
			if peer.DeviceOrdinal < 1 {
				t.Fatal(peer)
			}
		}
		if peerPorts != 24 {
			t.Fatalf("leaf assignments %d", peerPorts)
		}
		counts := map[string]int{}
		in := map[string]int{}
		out := map[string]int{}
		domains := map[int]bool{}
		for _, s := range tree.placed {
			if s.access+s.uplinks > len(s.sockets) {
				t.Fatal("overbooked cage")
			}
			counts[s.tier]++
			in[s.tier] += s.access
			out[s.tier] += s.uplinks
			if s.partition == "shared" {
				domains[s.domain] = true
			} else if s.upBps < s.load {
				t.Fatal("unfunded upstream bandwidth")
			}
		}
		if in["leaf"] != 24 || out["leaf"] != in["spine"] || len(domains) != groups {
			t.Fatalf("tier mismatch %v %v %v", in, out, domains)
		}
		if tiers == 3 && out["spine"] != in["core"] {
			t.Fatal("missing or duplicate core circuit")
		}
	}
}
func TestConvergedFailedEndpointDoesNotReservePorts(t *testing.T) {
	const r = 400000000000
	p := fabricSocket{port: cm.CmdbPortTemplate{PortKind: "ethernet", SupportedSpeedBps: []int{r}}}
	s := fabricChassis{sockets: []fabricSocket{p, p}}
	req := fabricRequest{port: uplinkPort{rate: r}, load: r}
	if _, ok := reserveFabricEndpoint(&s, req, []fabricChassis{s}, 2, true); ok || s.sockets[0].used != 0 || s.access != 0 {
		t.Fatal("incomplete multigroup reservation modified the chassis")
	}
}

func TestRubinServiceAttachmentsFollowProjectUse(t *testing.T) {
	group := "su"
	rack, tray, node := uuid.New(), uuid.New(), uuid.New()
	ports := func(paths ...string) *[]cm.CmdbPortTemplate {
		var result []cm.CmdbPortTemplate
		for _, path := range paths {
			result = append(result, cm.CmdbPortTemplate{TemplatePath: path, Name: path, PortKind: "ethernet", SupportedSpeedBps: []int{400000000000}})
		}
		return &result
	}
	models := map[uuid.UUID]cm.CmdbModelRevision{
		rack: {ModelRevisionId: rack, ModelId: uuid.MustParse("8992dfd6-bcfa-436b-92df-4a45335ace43"), AssemblyTemplates: ptr([]cm.CmdbAssemblyTemplate{{AssetType: "compute_tray", TemplatePath: "tray", ModelRevisionId: &tray, Quantity: 18}})},
		tray: {ModelRevisionId: tray, VariantId: uuid.MustParse("6a1bc41b-055f-4848-8841-43ed105a34e0"), PortTemplates: ports("storage-inband/BF4-P1", "storage-inband/BF4-P2", "management/BMC")},
		node: {ModelRevisionId: node, PortTemplates: ports("storage/front", "inband/p1", "storage-backend/p1", "management/BMC")},
	}
	in := c.KickoffInteractiveInput{DeviceGroups: []c.KickoffInteractiveDeviceGroup{{GroupKey: "rack", AssetType: "rack_scale_system", ModelRevisionId: &rack, NetworkGroup: &group, Quantity: 14}}}
	doc := &skill.FabricInterpretation{Model: rack, Reference: rubinNCPReference, Rule: &skill.ConvergedRule{Page: 43, RacksPerUnit: 14, Partitions: []string{"compute_inband", "hps", "control"}, Bands: []skill.ConvergedBand{{Min: 1, Max: 4, Tiers: 2, Shared: "spine", Groups: 1}}}}
	expected := map[string]string{"hps": "hps", "cmx": "compute_inband", "data_lake": "control", "control": "control", "misc": "control"}
	for _, service := range []string{"hps", "cmx", "data_lake", "control", "misc", "unknown"} {
		g := c.KickoffInteractiveDeviceGroup{GroupKey: service, AssetType: "server", Quantity: 2, ModelRevisionId: &node, NetworkGroup: &group, Purpose: "management"}
		if service == "cmx" {
			id := uuid.New()
			models[id] = cm.CmdbModelRevision{ModelRevisionId: id, PortTemplates: ports("storage/1", "storage/2", "storage/3", "storage/4", "storage/5", "storage/6", "storage/7", "storage/8")}
			g.ModelRevisionId = &id
		}
		if service != "unknown" {
			g.ConvergedService = ptr(c.KickoffConvergedService(service))
		}
		in.DeviceGroups = append(in.DeviceGroups, g)
	}
	result := ProjectFabric(in, group, models, doc, nil)
	seen := map[string]int{}
	for _, r := range result.Demands {
		if r.GroupKey == "rack" {
			if r.Partition != "compute_inband" || r.Service != "compute_inband" || !strings.HasPrefix(r.PortPath, "tray/storage-inband/BF4-P") {
				t.Fatal(r)
			}
		} else if r.Service != r.GroupKey || expected[r.Service] != r.Partition || strings.Contains(r.PortPath, "backend") || strings.Contains(r.PortPath, "BMC") {
			t.Fatal(r)
		}
		seen[r.GroupKey] += r.Count
	}
	if seen["rack"] != 504 || seen["unknown"] != 0 {
		t.Fatal(seen)
	}
	for service := range expected {
		want := 2
		if service == "cmx" {
			want = 16
		}
		if seen[service] != want {
			t.Fatal(seen)
		}
	}
	if !slices.ContainsFunc(result.Gaps, func(g string) bool { return strings.Contains(g, "unknown") }) {
		t.Fatal(result.Gaps)
	}
	if value(result.CmxRequiredUsableTb) != 16128 || value(result.CmxRequiredIoGbps) != 32256 || result.CmxConfirmedIoGbps != nil {
		t.Fatal("CMX sizing:", result)
	}
	in.DeviceGroups = append(in.DeviceGroups, c.KickoffInteractiveDeviceGroup{
		GroupKey: "mixed", AssetType: "server", Quantity: 2, ModelRevisionId: &node, NetworkGroup: &group,
		ConvergedPorts: ptr([]c.KickoffConvergedPortBinding{{PortPath: "inband/p1", Service: "control", Accesses: ptr([]c.KickoffConvergedService{"hps"})}, {PortPath: "storage/front", Service: "data_lake"}}),
	})
	mixed := ProjectFabric(in, group, models, doc, nil)
	count := 0
	for _, d := range mixed.Demands {
		if d.GroupKey != "mixed" {
			continue
		}
		count += d.Count
		if d.PortPath == "inband/p1" && (d.Service != "control" || !slices.Contains(value(d.Accesses), "hps")) {
			t.Fatal(d)
		}
		if d.PortPath == "storage/front" && d.Service != "data_lake" {
			t.Fatal(d)
		}
	}
	if count != 4 {
		t.Fatalf("mixed group needs four physical sockets, got %d", count)
	}

}

func TestConfirmedHPSAccessAcrossSharedSpines(t *testing.T) {
	services := []c.KickoffConvergedService{"hps"}
	demands := []c.KickoffFabricPortDemand{
		{GroupKey: "tray", PortPath: "bf4", Accesses: &services},
		{GroupKey: "array", PortPath: "storage", Service: "hps"},
	}
	trace := fabricTrace{links: []fabricWire{
		{host: "tray/bf4", to: fabricEnd{key: "compute-leaf"}},
		{host: "array/storage", to: fabricEnd{key: "storage-leaf"}},
	}}
	for _, ends := range [][2]string{{"compute-leaf", "spine1"}, {"compute-leaf", "spine1"}, {"storage-leaf", "spine2"}, {"storage-leaf", "spine2"}} {
		trace.links = append(trace.links, fabricWire{from: fabricEnd{key: ends[0]}, to: fabricEnd{key: ends[1]}, rate: 400_000_000_000})
	}
	if got := trace.disconnectedHPS(demands); got != 1 {
		t.Fatalf("isolated client ports: got %d", got)
	}
	distributeUplinks(trace.links[2:])
	if got := trace.disconnectedHPS(demands); got != 0 {
		t.Fatalf("reachable client ports reported missing: %d", got)
	}
}
