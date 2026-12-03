package planning

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

// 校验最终双端记录和接入组身份，能捕捉总数正确但主机串组、串平面的回归。
func TestComputeAccessGroupPortPairs(t *testing.T) {
	modelIDs := map[string]uuid.UUID{
		"h100": uuid.MustParse("eb439d87-7169-4498-ae58-5515862b98db"),
		"h200": uuid.MustParse("2aa16539-7bf5-57ab-b5bc-947fb2c1fb08"),
		"b200": uuid.MustParse("05c56846-351f-44bc-a5c5-0ebfcdc01265"),
		"b300": dgxB300Model,
	}
	for _, platform := range []string{"h100", "h200", "b200", "b300"} {
		patterns := []string{"ib-rail-leaf-spine", "roce-rail-leaf-spine", "ethernet-dual-plane"}
		if platform == "b300" {
			patterns = []string{"ethernet-dual-plane"}
		}
		for _, pattern := range patterns {
			for _, size := range []int{32, 64} {
				name := fmt.Sprintf("%s/%s/%d", platform, pattern, size)
				t.Run(name, func(t *testing.T) {
					checkGroupPortPairs(t, platform, pattern, size, modelIDs[platform])
				})
			}
		}
	}
}

func accessInput(platform, pattern string, nodes int, modelID uuid.UUID) (c.KickoffInteractiveInput, map[uuid.UUID]cm.CmdbModelRevision) {
	kind, tech := "ethernet", "roce"
	if pattern == "ib-rail-leaf-spine" {
		kind, tech = "infiniband", "infiniband"
	}
	template := func(path string) cm.CmdbPortTemplate {
		return cm.CmdbPortTemplate{Name: path, TemplatePath: path, PortKind: kind, SupportedSpeedBps: []int{800_000_000_000}, BreakoutModes: ptr([]cm.CmdbBreakoutMode{{ModeName: "2x400G", ChildCount: 2, ChildSpeedBps: 400_000_000_000}})}
	}
	cages := 4
	if platform == "b300" {
		cages = 8
	}
	var ports, switchPorts []cm.CmdbPortTemplate
	for i := 1; i <= cages; i++ {
		ports = append(ports, template(fmt.Sprintf("cluster/OSFP%d", i)))
	}
	for i := 1; i <= 64; i++ {
		switchPorts = append(switchPorts, template(fmt.Sprintf("ports/%d", i)))
	}
	host, sw := uuid.New(), uuid.New()
	models := map[uuid.UUID]cm.CmdbModelRevision{
		host: {ModelRevisionId: host, ModelId: modelID, PortTemplates: &ports},
		sw:   {ModelRevisionId: sw, PortTemplates: &switchPorts},
	}
	req := c.KickoffSiteNetworkRequirement{Plane: "compute", NetworkGroup: "train", ComputeTechnology: ptr(c.KickoffSiteNetworkRequirementComputeTechnology(tech)), ComputePattern: ptr(c.KickoffSiteNetworkRequirementComputePattern(pattern))}
	input := c.KickoffInteractiveInput{NetworkTechnology: c.KickoffInteractiveInputNetworkTechnology(tech), SiteConstraints: &c.KickoffSitePlanningConstraints{NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{req})}, DeviceGroups: []c.KickoffInteractiveDeviceGroup{
		{AssetType: "server", GroupKey: "gpu", NetworkGroup: ptr("train"), Quantity: nodes, Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform(platform)), ModelRevisionId: &host},
		{AssetType: "switch", GroupKey: "fabric", NetworkGroup: ptr("train"), Quantity: 64, ModelRevisionId: &sw},
	}}
	return input, models
}

func checkGroupPortPairs(t *testing.T, platform, pattern string, size int, modelID uuid.UUID) {
	t.Helper()
	const nodes = 65 // 完整组和一个仅有一台主机的尾组。
	input, models := accessInput(platform, pattern, nodes, modelID)
	(*input.SiteConstraints.NetworkRequirements)[0].AccessGroupNodes = ptr(c.KickoffSiteNetworkRequirementAccessGroupNodes(size))
	proposal := RecommendComputeProposal(input, models)
	input, networks := ApplyReferenceRequirements(input, proposal, models)
	if len(networks) != 1 || networks[0].PatternId != pattern {
		t.Fatalf("cannot select requested reference: %+v, %+v", proposal, networks)
	}
	input, modeIssues := ApplyProposalModes(input, proposal, models)
	if len(modeIssues) > 0 {
		t.Fatal(modeIssues)
	}
	input, _ = SizeSwitches(input, proposal, models)
	ds, _ := planningDevices(input, models, Policy(input))
	units := computeUnitAssignments(ds, proposal, input.SiteConstraints)
	pairs, findings, _ := networkWithSiteReservations(ds, proposal, input.SiteConstraints, nil)
	physicalBlock, peers, perLeaf := 32, 8, 1
	switch {
	case platform == "b300":
		physicalBlock = size
		if size == 32 {
			peers, perLeaf = 8, 2
		} else {
			peers = 16
		}
	case pattern == "roce-rail-leaf-spine":
		peers, perLeaf = 4, 2
	case pattern == "ethernet-dual-plane":
		physicalBlock = size
	}
	linksPerNode := 8
	if platform == "b300" {
		linksPerNode = 16
	}
	leaves := (nodes + physicalBlock - 1) / physicalBlock * peers
	reviews := computeAccessReview(units, ds, pairs, input.SiteConstraints)
	if reviews == nil || len(*reviews) != 1 {
		t.Fatal("missing review", proposal, findings)
	}
	r := (*reviews)[0]
	opt := r.Options[slices.IndexFunc(r.Options, func(o c.KickoffComputeAccessOption) bool { return o.GroupNodes == size })]
	if value(r.SelectedGroupNodes) != size || opt.LeafCount != leaves || opt.BlockNodes != physicalBlock || opt.LinksPerNode != linksPerNode || opt.LeavesPerNode != peers || r.PlannedNodes != nodes || r.ConnectedNodes != nodes || value(r.FullyConnectedNodes) != nodes || r.AccessLinks != nodes*linksPerNode || r.ConnectedLeaves != leaves || r.NodeLossGbps != perLeaf*400 || r.MaxAffectedNodes != physicalBlock {
		t.Fatalf("review %+v, wiring findings %+v", r, findings)
	}
	spent := map[[2]string]bool{}
	leafBlock := map[string]int{}
	leafPlane := map[string]string{}
	hostRails := map[string]map[string]bool{}
	leafRails := map[string]map[string]bool{}
	uplinks := 0
	for _, e := range pairs {
		for _, port := range [][2]string{{e.a, e.pa}, {e.b, e.pb}} {
			if spent[port] {
				t.Fatalf("reused port %v", port)
			}
			spent[port] = true
		}
		if e.plane != "compute" {
			continue
		}
		if _, ok := units[e.a]; !ok {
			uplinks++
			continue
		}
		member := units[e.a]
		expectedGroup := fmt.Sprintf("access-%d/%d", size, member.nodeOrdinal/size+1)
		if e.accessGroup != expectedGroup || member.accessGroup != expectedGroup || e.planningUnit != member.key {
			t.Fatalf("wrong SU or access membership for %s", e.a)
		}
		if block, ok := leafBlock[e.b]; ok && block != member.nodeOrdinal/physicalBlock {
			t.Fatalf("leaf %s crosses blocks", e.b)
		}
		leafBlock[e.b] = member.nodeOrdinal / physicalBlock
		if plane, ok := leafPlane[e.b]; ok && plane != e.planningPlane {
			t.Fatalf("leaf %s crosses planes", e.b)
		}
		leafPlane[e.b] = e.planningPlane
		if hostRails[e.a] == nil {
			hostRails[e.a] = map[string]bool{}
		}
		key := e.planningPlane + "/" + e.rail
		if hostRails[e.a][key] {
			t.Fatalf("duplicate rail %s on %s", key, e.a)
		}
		hostRails[e.a][key] = true
		if leafRails[e.b] == nil {
			leafRails[e.b] = map[string]bool{}
		}
		leafRails[e.b][e.rail] = true
	}
	for key, rails := range leafRails {
		if len(rails) != perLeaf {
			t.Fatalf("rail set for %s: %v", key, rails)
		}
		if perLeaf == 2 {
			for rail := range rails {
				n, _ := strconv.Atoi(rail)
				if !rails[strconv.Itoa((n+3)%8+1)] {
					t.Fatalf("wrong rail pair %v", rails)
				}
			}
		}
	}
	if uplinks < r.AccessLinks {
		t.Fatalf("insufficient Leaf uplinks: %d for %d access links", uplinks, r.AccessLinks)
	}
	if platform == "b300" && size == 32 {
		// 删除一个主机笼口和最后一台 Leaf。只统计仍有两端的连接。
		partial := slices.Clone(ds)
		for i := range partial {
			d := &partial[i]
			if member, ok := units[d.key]; ok && member.nodeOrdinal == 0 {
				available := slices.DeleteFunc(slices.Clone(value(d.model.PortTemplates)), func(p cm.CmdbPortTemplate) bool {
					return p.TemplatePath == "cluster/OSFP8" || strings.HasPrefix(p.TemplatePath, "cluster/OSFP8"+planningModePath)
				})
				d.model.PortTemplates = &available
			}
		}
		removed := ""
		for _, d := range ds {
			if networkRole(d.role) == "leaf" && d.key > removed {
				removed = d.key
			}
		}
		partial = slices.DeleteFunc(partial, func(d device) bool { return d.key == removed })
		remaining, gaps, _ := networkWithSiteReservations(partial, proposal, input.SiteConstraints, nil)
		actual := (*computeAccessReview(units, partial, remaining, input.SiteConstraints))[0]
		if value(actual.FullyConnectedNodes) != nodes-2 || actual.ConnectedNodes != nodes || actual.AccessLinks != r.AccessLinks-4 || actual.ConnectedLeaves != r.ConnectedLeaves-1 ||
			!slices.ContainsFunc(gaps, func(i c.KickoffPlanningIssue) bool { return i.Code == "REFERENCE_RAIL_PORT_UNMAPPED" && i.Count == 2 }) ||
			!slices.ContainsFunc(gaps, func(i c.KickoffPlanningIssue) bool { return i.Code == "ENDPOINT_CAPACITY_GAP" }) {
			t.Fatalf("incomplete inputs were not reflected in the actual connections: %+v, %+v", actual, gaps)
		}
	}
}

func TestWiringAlternativesRespectEachComputeGroup(t *testing.T) {
	input, models := accessInput("b300", "ethernet-dual-plane", 64, dgxB300Model)
	for i, family := range []struct{ platform, id string }{
		{"h100", "eb439d87-7169-4498-ae58-5515862b98db"},
		{"h200", "2aa16539-7bf5-57ab-b5bc-947fb2c1fb08"},
		{"b200", "05c56846-351f-44bc-a5c5-0ebfcdc01265"},
	} {
		next, catalog := accessInput(family.platform, "ib-rail-leaf-spine", 63, uuid.MustParse(family.id))
		maps.Copy(models, catalog)
		g := next.DeviceGroups[0]
		g.GroupKey, g.NetworkGroup = fmt.Sprintf("host-%d", i), ptr(family.platform)
		input.DeviceGroups = append(input.DeviceGroups, g)
		req := (*next.SiteConstraints.NetworkRequirements)[0]
		req.NetworkGroup = family.platform
		*input.SiteConstraints.NetworkRequirements = append(*input.SiteConstraints.NetworkRequirements, req)
	}
	// 独立的存储网不能继承接入组。混合计算组也只生成两份，避免笛卡尔组合。
	*input.SiteConstraints.NetworkRequirements = append(*input.SiteConstraints.NetworkRequirements, c.KickoffSiteNetworkRequirement{Plane: "storage", NetworkGroup: "train"})
	proposal := RecommendComputeProposal(input, models)
	input, _ = ApplyReferenceRequirements(input, proposal, models)
	site := officialAccessGroups(input, proposal, models)
	for _, req := range *site.NetworkRequirements {
		want := 32
		if req.NetworkGroup == "train" {
			want = 64
		}
		if req.Plane != "compute" {
			want = 0
		}
		if int(value(req.AccessGroupNodes)) != want {
			t.Fatalf("unexpected %s/%s grouping: %+v", req.NetworkGroup, req.Plane, req.AccessGroupNodes)
		}
	}
}

func TestOfficialSUNoDuplicatePlans(t *testing.T) {
	for _, test := range []struct {
		platform, id, pattern string
		size                  int
	}{
		{"h100", "eb439d87-7169-4498-ae58-5515862b98db", "ib-rail-leaf-spine", 32},
		{"h200", "2aa16539-7bf5-57ab-b5bc-947fb2c1fb08", "ib-rail-leaf-spine", 32},
		{"b200", "05c56846-351f-44bc-a5c5-0ebfcdc01265", "ib-rail-leaf-spine", 32},
		{"b300", dgxB300Model.String(), "ethernet-dual-plane", 64},
	} {
		for _, nodes := range []int{4, 32, 64} {
			in, models := accessInput(test.platform, test.pattern, nodes, uuid.MustParse(test.id))
			(*in.SiteConstraints.NetworkRequirements)[0].AccessGroupNodes = ptr(c.KickoffAccess32)
			proposal := RecommendComputeProposal(in, models)
			(*in.SiteConstraints.NetworkRequirements)[0].ComputeReference = ptr(proposal.ReferenceId)
			choices := ReferencePlans(in, proposal, models)
			if len(choices) != 1 {
				t.Fatalf("%s %d: %d plans", test.platform, nodes, len(choices))
			}
			if (*in.SiteConstraints.NetworkRequirements)[0].AccessGroupNodes == nil {
				t.Fatal("changed saved input")
			}
			in, networks := ApplyReferenceRequirements(choices[0].Input, choices[0].Proposal, models)
			if len(networks) != 1 || networks[0].SourceUrl == nil {
				t.Fatalf("missing official reference: %+v", networks)
			}
			in, _ = ApplyProposalModes(in, choices[0].Proposal, models)
			in, _ = SizeSwitches(in, choices[0].Proposal, models)
			ds, _ := planningDevices(in, models, Policy(in))
			site := officialAccessGroups(in, choices[0].Proposal, models)
			units := computeUnitAssignments(ds, choices[0].Proposal, site)
			for _, u := range units {
				if u.reference.ScalableUnitSize != test.size {
					t.Fatal("wrong reference SU", u.reference)
				}
			}
			pairs, _, _ := networkWithSiteReservations(ds, choices[0].Proposal, site, nil)
			review := computeAccessReview(units, ds, pairs, site)
			if review == nil || len(*review) != 1 || value((*review)[0].FullyConnectedNodes) != nodes || len((*review)[0].Options) > 1 {
				t.Fatalf("%s %d: incomplete reference wiring: %+v", test.platform, nodes, review)
			}
		}
	}
}

func TestB300OfficialEthernetAndXDRUseDistinctEquipment(t *testing.T) {
	in, models := accessInput("b300", "ethernet-dual-plane", 72, dgxB300Model)
	in.NetworkTechnology = "recommend"
	in.SiteConstraints = nil
	host := models[*in.DeviceGroups[0].ModelRevisionId]
	hp := slices.Clone(*host.PortTemplates)
	for i := range hp {
		hp[i].PortKind = "physical"
	}
	host.PortTemplates = &hp
	models[host.ModelRevisionId] = host
	eth := models[*in.DeviceGroups[1].ModelRevisionId]
	eth.Specification.Infrastructure = &cm.CmdbInfrastructureProfile{Category: "switch", SwitchAsic: ptr("NVIDIA Spectrum-4")}
	models[eth.ModelRevisionId] = eth
	ib := eth
	ib.ModelRevisionId = uuid.New()
	ib.ModelId = uuid.New()
	ib.Specification.Extensions = ptr(map[string]interface{}{"manufacturer_part_number": "920-9B36F-00RX-8S0"})
	ib.Specification.Infrastructure = &cm.CmdbInfrastructureProfile{Category: "switch", SwitchAsic: ptr("NVIDIA Quantum-3")}
	ports := make([]cm.CmdbPortTemplate, 72)
	for i := range ports {
		path := fmt.Sprintf("ports/%d", i+1)
		ports[i] = cm.CmdbPortTemplate{Name: path, TemplatePath: path, PortKind: "physical", SupportedSpeedBps: []int{1600000000000}, BreakoutModes: ptr([]cm.CmdbBreakoutMode{{ModeName: "2x800G", ChildCount: 2, ChildSpeedBps: 800000000000}})}
	}
	ib.PortTemplates = &ports
	models[ib.ModelRevisionId] = ib
	stock := in.DeviceGroups[1]
	stock.GroupKey = "quantum"
	stock.ModelRevisionId = &ib.ModelRevisionId
	stock.Quantity = 12
	in.DeviceGroups = append(in.DeviceGroups, stock)
	proposal := RecommendComputeProposal(in, models)
	designs := ReferencePlans(in, proposal, models)
	if len(designs) != 3 {
		t.Fatalf("expected both official references and a physically distinct Spectrum-X wiring option, got %d", len(designs))
	}
	for _, d := range designs {
		v, nets := ApplyReferenceRequirements(d.Input, d.Proposal, models)
		if len(nets) != 1 || nets[0].ReferenceId == "" || len(d.Spares) != 1 {
			t.Fatalf("invalid project choice: %+v", d)
		}
		v, _ = ApplyProposalModes(v, d.Proposal, models)
		v = ApplyWiringLayout(v, d.Proposal, models)
		v, _ = SizeSwitches(v, d.Proposal, models)
		ds, _ := planningDevices(v, models, Policy(v))
		site := officialAccessGroups(v, d.Proposal, models)
		units := computeUnitAssignments(ds, d.Proposal, site)
		pairs, findings, _ := networkWithSiteReservations(ds, d.Proposal, site, nil)
		r := (*computeAccessReview(units, ds, pairs, site))[0]
		links, size := 16, 64
		if nets[0].ReferenceId == "dgx-b300-xdr" {
			links, size = 8, 72
		}
		if r.AccessLinks != links*72 || value(r.FullyConnectedNodes) != 72 {
			t.Fatalf("%s %+v issues %+v", d.Key, r, findings)
		}
		for _, u := range units {
			if u.reference.ScalableUnitSize != size {
				t.Fatal("wrong SU", d.Key, u)
			}
		}
	}
}

func TestBasePODUsesTwoRealSwitchesAndTheirISLs(t *testing.T) {
	for _, family := range []struct{ platform, model string }{
		{"h100", "eb439d87-7169-4498-ae58-5515862b98db"},
		{"h200", "2aa16539-7bf5-57ab-b5bc-947fb2c1fb08"},
		{"b200", "05c56846-351f-44bc-a5c5-0ebfcdc01265"},
	} {
		t.Run(family.platform, func(t *testing.T) {
			in, models := accessInput(family.platform, "ib-rail-leaf-spine", 4, uuid.MustParse(family.model))
			sw := models[*in.DeviceGroups[1].ModelRevisionId]
			sw.Specification.Extensions = ptr(map[string]any{"manufacturer_part_number": "920-9B210-00FN-0M0"})
			sw.PortTemplates = ptr((*sw.PortTemplates)[:32])
			models[sw.ModelRevisionId] = sw
			proposal := RecommendComputeProposal(in, models)
			options := ReferencePlans(in, proposal, models)
			if len(options) != 2 {
				t.Fatalf("expected SuperPOD and BasePOD compute wiring, got %d", len(options))
			}
			d := options[1]
			v, nets := ApplyReferenceRequirements(d.Input, d.Proposal, models)
			if !strings.Contains(value(nets[0].SourceUrl), "dgx-basepod") {
				t.Fatalf("wrong source: %+v", nets)
			}
			v, _ = ApplyProposalModes(v, d.Proposal, models)
			v = ApplyWiringLayout(v, d.Proposal, models)
			v, sizing := SizeSwitches(v, d.Proposal, models)
			ds, _ := planningDevices(v, models, Policy(v))
			pairs, issues, spines := networkWithSiteReservations(ds, d.Proposal, v.SiteConstraints, nil)
			units := computeUnitAssignments(ds, d.Proposal, v.SiteConstraints)
			r := (*computeAccessReview(units, ds, pairs, v.SiteConstraints))[0]
			f := (*r.LeafFailures)[0]
			if r.PlannedNodes != 4 || value(r.FullyConnectedNodes) != 4 || r.ConnectedLeaves != 2 || r.AccessLinks != 32 || f.DisconnectedNodes != 0 || f.DegradedNodes != 4 || f.Losses[0].LostGbps != 1600 || f.Losses[0].RemainingGbps != 1600 || spines["train"] {
				t.Fatalf("incorrect failure or placement %+v; %+v; %+v", r, sizing, issues)
			}
			isl := 0
			cages := map[[2]string]string{}
			used := map[[2]string]bool{}
			for _, p := range pairs {
				if p.plane != "compute" {
					continue
				}
				for _, end := range [][2]string{{p.a, p.pa}, {p.b, p.pb}} {
					if used[end] {
						t.Fatal("double-booked port", end)
					}
					used[end] = true
				}
				if _, ok := units[p.a]; !ok {
					isl++
					continue
				}
				parent, _ := modeParent(p.ap)
				k := [2]string{p.a, parent}
				if prev := cages[k]; prev != "" && prev != p.b {
					t.Fatal("split twin-port cable", k)
				}
				cages[k] = p.b
			}
			if isl != 16 || len(cages) != 16 {
				t.Fatalf("ISLs %d, host cages %d", isl, len(cages))
			}
			for _, i := range append(issues, sizing...) {
				if i.Code == "UPLINK_CAPACITY_GAP" || i.Code == "REFERENCE_IB_UFM_UNPLANNED" || i.Code == "SWITCH_QUANTITY_RECOMMENDED" && strings.HasSuffix(i.Subject, "/spine") {
					t.Fatalf("false deficiency %+v", i)
				}
			}
		})
	}
}

func TestLeafFailuresRetainJointDistribution(t *testing.T) {
	review := c.KickoffComputeAccessReview{}
	addFailureCases(map[string]*c.KickoffComputeAccessReview{"g": &review}, map[string]string{"leaf1": "g", "leaf2": "g"},
		map[string]map[string]int64{"leaf1": {"a": 400e9, "b": 400e9}, "leaf2": {"a": 800e9}},
		map[string]int64{"a": 1200e9, "b": 400e9}, nil)
	fs := value(review.LeafFailures)
	if len(fs) != 2 || fs[0].LeafKeys[0] != "leaf1" || fs[0].DisconnectedNodes != 1 || fs[0].DegradedNodes != 1 || len(fs[0].Losses) != 2 || fs[1].Losses[0].LostGbps != 800 || fs[1].Losses[0].RemainingGbps != 400 {
		t.Fatalf("mixed independent failure cases: %+v", fs)
	}
}
