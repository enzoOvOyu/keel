package planning

import (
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
		tree := fabricTree{models: []fabricChassis{model}, stock: map[string]int{"optical": 2}, used: map[string]int{}, gaps: map[string]bool{}}
		needs := []fabricPortNeed{{row: c.KickoffFabricPortDemand{GroupKey: "trays", Partition: "compute_inband", SpeedBps: rate, Count: 24}, floor: rate}}
		tree.build(skill.ConvergedBand{Tiers: tiers, Groups: groups, Shared: top}, []string{"compute_inband"}, needs)
		if len(tree.gaps) != 0 || tree.used["optical"] <= tree.stock["optical"] {
			t.Fatalf("expected buildable sizing above stock: %v, %v", tree.gaps, tree.used)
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
