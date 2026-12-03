package planning

import (
	"fmt"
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

func checkGroupPortPairs(t *testing.T, platform, pattern string, size int, modelID uuid.UUID) {
	t.Helper()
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
	nodes := 65 // 完整组和一个仅有一台主机的尾组。
	req := c.KickoffSiteNetworkRequirement{Plane: "compute", NetworkGroup: "train", AccessGroupNodes: ptr(c.KickoffSiteNetworkRequirementAccessGroupNodes(size)), ComputeTechnology: ptr(c.KickoffSiteNetworkRequirementComputeTechnology(tech)), ComputePattern: ptr(c.KickoffSiteNetworkRequirementComputePattern(pattern))}
	input := c.KickoffInteractiveInput{NetworkTechnology: c.KickoffInteractiveInputNetworkTechnology(tech), SiteConstraints: &c.KickoffSitePlanningConstraints{NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{req})}, DeviceGroups: []c.KickoffInteractiveDeviceGroup{
		{AssetType: "server", GroupKey: "gpu", NetworkGroup: ptr("train"), Quantity: nodes, Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform(platform)), ModelRevisionId: &host},
		{AssetType: "switch", GroupKey: "fabric", NetworkGroup: ptr("train"), Quantity: 64, ModelRevisionId: &sw},
	}}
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
	leaves := (nodes + physicalBlock - 1) / physicalBlock * peers
	reviews := computeAccessReview(units, ds, pairs, input.SiteConstraints)
	if reviews == nil || len(*reviews) != 1 {
		t.Fatal("missing review", proposal, findings)
	}
	r := (*reviews)[0]
	opt := r.Options[slices.IndexFunc(r.Options, func(o c.KickoffComputeAccessOption) bool { return o.GroupNodes == size })]
	if value(r.SelectedGroupNodes) != size || opt.LeafCount != leaves || opt.BlockNodes != physicalBlock || opt.LinksPerNode != 2*cages || opt.LeavesPerNode != peers || r.PlannedNodes != nodes || r.ConnectedNodes != nodes || value(r.FullyConnectedNodes) != nodes || r.AccessLinks != nodes*2*cages || r.ConnectedLeaves != leaves || r.NodeLossGbps != perLeaf*400 || r.MaxAffectedNodes != physicalBlock {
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
