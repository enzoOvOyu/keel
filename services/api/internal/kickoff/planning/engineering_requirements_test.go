package planning

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

func TestReferenceRequirementsKeepExplicitValuesAndUsePerGroupProfiles(t *testing.T) {
	b300, gb300, gb200 := uuid.New(), uuid.New(), uuid.New()
	models := map[uuid.UUID]cm.CmdbModelRevision{
		b300:  {ModelId: uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193")},
		gb300: {ModelId: uuid.MustParse("d37b6f83-8317-4e1b-b8ff-abeff468f980")},
		gb200: {ModelId: uuid.MustParse("e1225982-5eda-52e5-853b-8b6e37320a63")},
	}
	group := func(key, platform string, model uuid.UUID, kind string) c.KickoffInteractiveDeviceGroup {
		return c.KickoffInteractiveDeviceGroup{GroupKey: key, NetworkGroup: ptr(key), AssetType: kind, Purpose: "compute",
			Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform(platform)), ModelRevisionId: &model}
	}
	in := c.KickoffInteractiveInput{NetworkTechnology: "recommend", DeviceGroups: []c.KickoffInteractiveDeviceGroup{
		group("b300", "b300", b300, "server"), group("gb300", "gb300", gb300, "rack_scale_system"),
		group("gb200", "gb200", gb200, "rack_scale_system"),
	}, SiteConstraints: &c.KickoffSitePlanningConstraints{NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{
		{NetworkGroup: "gb300", Plane: c.KickoffRequirementCompute, IndependentFailureDomains: ptr(false)},
	})}}
	proposal := c.KickoffEngineeringProposal{ReferenceId: "dgx-b300-spectrum", ReferenceIds: ptr([]string{"gb300-nvl72", "gb200-nvl72"})}
	actual, networks := ApplyReferenceRequirements(in, proposal, models)
	requirements := networkRequirements(actual.SiteConstraints)
	br := requirements[networkRequirementKey{"b300", "compute"}]
	gr := requirements[networkRequirementKey{"gb300", "compute"}]
	ir := requirements[networkRequirementKey{"gb200", "compute"}]
	if len(networks) != 3 || networks[0].Technology != "roce" || networks[1].Technology != "infiniband" || networks[2].Technology != "roce" ||
		value(networks[0].RoceVersion) != 2 || networks[1].RoceVersion != nil || value(networks[2].RoceVersion) != 2 ||
		value(networks[0].RoceMode) != "lossless" || networks[1].RoceMode != nil || value(networks[2].RoceMode) != "lossless" ||
		!value(br.IndependentFailureDomains) || value(br.MinimumSurvivingGbps) != 3200 || value(gr.MinimumSurvivingGbps) != 1600 ||
		gr.IndependentFailureDomains == nil || *gr.IndependentFailureDomains || ir.MinimumSurvivingGbps != nil ||
		value(ir.ComputeTechnology) != c.KickoffGroupInfiniBand || value(ir.ComputePattern) != c.KickoffGroupIBRail ||
		value(ir.ComputeReference) != "gb200-nvl72" || value(br.ComputeTechnology) != c.KickoffGroupRoCE ||
		len(value(in.SiteConstraints.NetworkRequirements)) != 1 {
		t.Fatal("unexpected default or overwritten input", networks, requirements)
	}
}

func TestDemandPreviewAndGenerationUseTheSameReviewedNetwork(t *testing.T) {
	input, models := fixture(2, 2)
	id := *input.DeviceGroups[0].ModelRevisionId
	model := models[id]
	model.ModelId = uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193")
	model.ModelRevisionId = id
	models[id] = model
	input.NetworkTechnology = "recommend"
	input.DeviceGroups[0].Platform = ptr(c.KickoffInteractiveDeviceGroupPlatform("b300"))
	input.DeviceGroups[0].NetworkGroup = ptr("compute-a")
	input.DeviceGroups[0].Purpose = "compute"
	input.SiteConstraints = &c.KickoffSitePlanningConstraints{
		NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{
			{NetworkGroup: "compute-a", Plane: "compute", MinimumNodeAccessGbps: ptr(7000)},
		}),
	}
	for i := range input.Resources {
		input.Resources[i].AvailablePowerW = nil
	}
	review := DeviceDemandReview(input, models, "en")
	proposal, planned, complete := ResolveReviewedCompute(input, models)
	reviewed := value(review.ComputeNetworks)
	if !complete || len(reviewed) != 1 || len(planned) != 1 ||
		reviewed[0].ReferenceId != planned[0].ReferenceId ||
		reviewed[0].PatternId != planned[0].PatternId ||
		proposal.ReferenceId != "dgx-b300-spectrum" {
		t.Fatalf("review and generation disagree: %+v, %+v", reviewed, planned)
	}
	requirements := value(review.EffectiveNetworkRequirements)
	if len(requirements) != 1 || value(requirements[0].MinimumNodeAccessGbps) != 7000 ||
		value(requirements[0].MinimumSurvivingGbps) != 3200 ||
		!value(requirements[0].IndependentFailureDomains) {
		t.Fatalf("explicit target or architecture defaults were lost: %+v", requirements)
	}
	if !slices.ContainsFunc(value(review.Actions), func(action c.KickoffDeviceDemandAction) bool {
		return action.Focus == "room"
	}) {
		t.Fatalf("missing power did not link to room resources: %+v", review.Actions)
	}
}

func TestPlacementPrefersDisjointDeclaredComputeDomains(t *testing.T) {
	input, models := fixture(1, 2)
	input.Resources[0].FailureDomain = ptr("feed-1")
	input.Resources[1].FailureDomain = ptr("feed-2")
	input.SiteConstraints = &c.KickoffSitePlanningConstraints{NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{
		{NetworkGroup: "compute", Plane: c.KickoffRequirementCompute, IndependentFailureDomains: ptr(true)},
	})}
	policy := Policy(input)
	racks, _ := makeRacks(input, models, policy)
	switchInput := c.KickoffInteractiveDeviceGroup{NetworkGroup: ptr("compute")}
	ds := []device{
		{key: "leaf-a", group: "leaf", role: "leaf", kind: "switch", height: 1, groupInput: switchInput},
		{key: "leaf-b", group: "leaf", role: "leaf", kind: "switch", height: 1, groupInput: switchInput},
		{key: "spine-a", group: "spine", role: "spine", kind: "switch", height: 1, groupInput: switchInput},
		{key: "spine-b", group: "spine", role: "spine", kind: "switch", height: 1, groupInput: switchInput},
	}
	pairs := []pair{
		{a: "leaf-a", b: "spine-a", plane: "compute", planningPlane: "A"},
		{a: "leaf-b", b: "spine-b", plane: "compute", planningPlane: "B"},
	}
	allocate(ds, racks, pairs, policy, input, map[string]computePlaneMask{
		"leaf-a": 1, "leaf-b": 2, "spine-a": 1, "spine-b": 2,
	})
	if ds[0].rack == "" || ds[1].rack == "" || ds[0].rack == ds[1].rack ||
		ds[0].rack != ds[2].rack || ds[1].rack != ds[3].rack {
		t.Fatalf("placed A and B together or separated switches on one plane: %+v", ds)
	}
}

func TestComputePlaneRackIsolationWithoutDeclaredDomains(t *testing.T) {
	for _, tc := range []struct {
		name       string
		racks      int
		fixedRack  bool
		wantPlaced bool
	}{
		{name: "separate cabinets", racks: 2, wantPlaced: true},
		{name: "one cabinet", racks: 1},
		{name: "conflicting fixed rack", racks: 2, fixedRack: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in, models := fixture(1, tc.racks)
			p := Policy(in)
			racks, _ := makeRacks(in, models, p)
			ds := []device{
				{key: "a", kind: "switch", height: 1},
				{key: "b", kind: "switch", height: 1},
			}
			if tc.fixedRack {
				for i := range ds {
					ds[i].groupInput.FixedRack = &in.Resources[0].ResourceKey
				}
			}
			allocate(ds, racks, nil, p, in, map[string]computePlaneMask{"a": 1, "b": 2})
			racks = repairPlacement(ds, racks, in, models, p)
			if ds[0].rack == "" || (ds[1].rack != "") != tc.wantPlaced || ds[0].rack == ds[1].rack {
				t.Fatalf("unexpected placement of A and B: %q / %q", ds[0].rack, ds[1].rack)
			}
			if !tc.wantPlaced {
				if issue := placeIssue(ds[1], racks, p); issue.Code != "PLACEMENT_COMPUTE_PLANE_RACK_CONFLICT" {
					t.Fatalf("wrong obstacle: %+v", issue)
				}
			}
		})
	}
}

func TestEngineeringDensityConstrainsPlacement(t *testing.T) {
	input, models := fixture(3, 2)
	input.DeviceGroups[0].MaxDevicesPerRack = ptr(1)
	result := Compute(input, c.KickoffEngineeringProposal{}, models, nil, nil)
	for _, solution := range result.Solutions {
		if solution.UnplacedCount != 1 {
			t.Fatalf("%s: got %d unplaced, want 1", solution.SolutionKey, solution.UnplacedCount)
		}
		counts := map[string]int{}
		for _, record := range result.Records[solution.SolutionKey] {
			if record.Kind == "placement" && record.RackKey != nil {
				counts[*record.RackKey]++
			}
		}
		if len(counts) != 2 || counts["R00"] != 1 || counts["R01"] != 1 {
			t.Fatalf("%s: expected one device per rack, got %v", solution.SolutionKey, counts)
		}
	}
}

func TestComputeRequirementsCountLossOfASharedSpine(t *testing.T) {
	requirements := []c.KickoffSiteNetworkRequirement{{Plane: c.KickoffRequirementCompute, IndependentFailureDomains: ptr(true), MinimumSurvivingGbps: ptr(400)}}
	input := c.KickoffInteractiveInput{SiteConstraints: &c.KickoffSitePlanningConstraints{NetworkRequirements: &requirements}}
	devices := []device{
		{key: "host", kind: "server", role: "gpu_server", rack: "host-rack"},
		{key: "leaf-a", kind: "switch", role: "leaf", rack: "A"},
		{key: "leaf-b", kind: "switch", role: "leaf", rack: "B"},
		{key: "spine-a", kind: "switch", role: "spine", rack: "A"},
		{key: "spine-b", kind: "switch", role: "spine", rack: "B"},
	}
	port := cm.CmdbPortTemplate{SupportedSpeedBps: []int{400_000_000_000}}
	link := func(a, b, plane string) pair {
		return pair{a: a, b: b, ap: port, bp: port, plane: "compute", planningPlane: plane}
	}
	pairs := []pair{link("host", "leaf-a", "A"), link("host", "leaf-b", "B"), link("leaf-a", "spine-a", "A"), link("leaf-b", "spine-b", "B")}
	issues := computeRequirementIssues(input, devices, pairs, []string{"ethernet-dual-plane"})
	if len(issues) != 2 || issues[0].Severity != "info" || value(issues[1].Detail.Available) != 400 {
		t.Fatalf("expected separate domains and 400 Gbps retained, got %+v", issues)
	}
	pairs[3] = link("leaf-b", "spine-a", "B")
	issues = computeRequirementIssues(input, devices, pairs, []string{"ethernet-dual-plane"})
	if len(issues) != 2 || issues[0].Severity == "info" || value(issues[1].Detail.Available) != 0 {
		t.Fatalf("shared spine must fail both requirements, got %+v", issues)
	}
}

func TestComputeSwitchRackFindingUsesPlacement(t *testing.T) {
	req := c.KickoffSiteNetworkRequirement{Plane: c.KickoffRequirementCompute}
	switches := map[string]map[string]bool{"leaf-a": {"A": true}, "leaf-b": {"B": true}}
	nodes := map[string]device{"leaf-a": {rack: "R1"}, "leaf-b": {rack: "R2"}}
	if got := computeSwitchRackFinding(req, switches, nodes, nil, 0); got.Severity != "info" {
		t.Fatalf("different racks must pass: %+v", got)
	}
	numeric := map[string]map[string]bool{"leaf-a": {"1": true}, "leaf-b": {"2": true}}
	if got := computeSwitchRackFinding(req, numeric, nodes, nil, 2); got.Severity != "info" {
		t.Fatalf("separate numbered planes must pass: %+v", got)
	}
	if got := computeSwitchRackFinding(req, numeric, nodes, nil, 4); got.Code != "SITE_REQUIREMENT_COMPUTE_PLANE_MISSING" {
		t.Fatalf("missing numbered planes must be reported: %+v", got)
	}
	nodes["leaf-b"] = device{rack: "R1"}
	if got := computeSwitchRackFinding(req, switches, nodes, nil, 0); got.Severity == "info" ||
		!slices.Equal(value(got.Detail.RackKeys), []string{"R1"}) || !strings.Contains(got.Message, "R1 [leaf-a (A), leaf-b (B)]") {
		t.Fatalf("co-location must identify the conflicting rack: %+v", got)
	}
	nodes["leaf-b"] = device{}
	if got := computeSwitchRackFinding(req, switches, nodes, nil, 0); got.Severity == "info" ||
		!strings.Contains(got.Message, "leaf-b (B)") {
		t.Fatalf("unplaced switch must identify the device and plane: %+v", got)
	}
	delete(switches, "leaf-b")
	if got := computeSwitchRackFinding(req, switches, nodes, nil, 0); got.Code != "SITE_REQUIREMENT_COMPUTE_PLANE_MISSING" ||
		!strings.Contains(got.Message, "B 平面") {
		t.Fatalf("absent plane must be identified: %+v", got)
	}
}

func TestOOBUplinkRequirementCountsPeersNotCables(t *testing.T) {
	req := c.KickoffSiteNetworkRequirement{Plane: c.KickoffRequirementOOB, MinimumUplinkPeers: ptr(2)}
	access := []device{{key: "access"}}
	upstream := []device{{key: "aggregation-a"}, {key: "aggregation-b"}}
	links := []pair{{a: "access", b: "aggregation-a", plane: "oob"}, {a: "access", b: "aggregation-a", plane: "oob"}}
	got := oobRequirementIssue(req, access, upstream, links)
	if value(got.Detail.Available) != 1 || got.Severity == "info" {
		t.Fatalf("two cables to one switch are a single peer: %+v", got)
	}
	links[1].b = "aggregation-b"
	got = oobRequirementIssue(req, access, upstream, links)
	if value(got.Detail.Available) != 2 || got.Severity != "info" {
		t.Fatalf("two distinct switches should satisfy the requirement: %+v", got)
	}
}

func TestComputeUnitCapacityKeepsPlaneMembershipSeparate(t *testing.T) {
	port := cm.CmdbPortTemplate{SupportedSpeedBps: []int{400_000_000_000}}
	link := func(a, b, plane string) pair {
		return pair{a: a, b: b, ap: port, bp: port, plane: "compute", group: "compute", planningPlane: plane}
	}
	devices := []device{
		{key: "host-1", rack: "rack-1"}, {key: "host-2", rack: "rack-2"},
		{key: "leaf-1a", role: "leaf"}, {key: "leaf-1b", role: "leaf"},
		{key: "leaf-2a", role: "leaf"}, {key: "leaf-2b", role: "leaf"},
		{key: "spine-1a", role: "spine"}, {key: "spine-1b", role: "spine"},
		{key: "spine-2a", role: "spine"}, {key: "spine-2b", role: "spine"},
		{key: "core", role: "super_spine"},
	}
	links := []pair{
		link("host-1", "leaf-1a", "A"), link("host-1", "leaf-1b", "B"),
		link("host-2", "leaf-2a", "A"), link("host-2", "leaf-2b", "B"),
		link("leaf-1a", "spine-1a", "A"), link("leaf-1b", "spine-1b", "B"),
		link("leaf-2a", "spine-2a", "A"), link("leaf-2b", "spine-2b", "B"),
		link("spine-1a", "core", "A"), link("spine-2a", "core", "A"),
		link("spine-1b", "core", "B"),
	}
	reference := c.KickoffEngineeringReference{ReferenceId: "dgx-b300-spectrum", ScalableUnitSize: 64}
	units, issues := computeUnitAssessment(c.KickoffInteractiveInput{}, devices, links, map[string]computeUnit{
		"host-1": {key: "SU-1", group: "compute", reference: reference},
		"host-2": {key: "SU-2", group: "compute", reference: reference},
	})
	if len(units) != 2 || len(issues) != 2 {
		t.Fatalf("two SUs and a plane B issue for each expected, got %+v / %+v", units, issues)
	}
	for _, unit := range units {
		if len(unit.Planes) != 2 || value(unit.Planes[0].CrossSuUpperBoundGbps) != 400 ||
			value(unit.Planes[0].ReachableUnits) != 1 || value(unit.Planes[1].ReachableUnits) != 0 ||
			value(unit.Planes[1].CrossSuUpperBoundGbps) != 0 || len(value(unit.RackKeys)) != 1 {
			t.Fatalf("only A should reach the other SU, with its own rack assignment: %+v", unit)
		}
	}
}

func TestComputeBandwidthCountsOneDirectionAndOnlyComputePorts(t *testing.T) {
	var templates []cm.CmdbPortTemplate
	d := device{key: "host", kind: "server", role: "gpu_compute", group: "gpu"}
	var links []pair
	for n := 0; n < 8; n++ {
		name := fmt.Sprintf("nic%d", n)
		port := cm.CmdbPortTemplate{Name: name, TemplatePath: "cluster/" + name, PortKind: "ethernet", SupportedSpeedBps: []int{400_000_000_000}}
		templates = append(templates, port)
		links = append(links, pair{a: d.key, pa: name, b: "leaf", plane: "compute",
			planningPlane: planeLabel(n % 2), ap: port, bp: port})
	}
	templates = append(templates, cm.CmdbPortTemplate{Name: "storage", TemplatePath: "storage/data", SupportedSpeedBps: []int{400_000_000_000}})
	d.model.PortTemplates = &templates
	proposal := c.KickoffEngineeringProposal{PatternIds: []string{"ethernet-dual-plane"}}
	findings := computeNodeBandwidthFindings(proposal, []device{d}, append(links, links[0]), false)
	if len(findings) != 3 {
		t.Fatalf("expected per-plane and combined budgets, got %+v", findings)
	}
	want := map[string]int{"A": 1600, "B": 1600, "total": 3200}
	for _, finding := range findings {
		if value(finding.Detail.Available) != want[value(finding.Detail.Plane)] || finding.Code != "COMPUTE_NODE_LINK_BUDGET" {
			t.Fatalf("duplicate or storage port counted: %+v", finding)
		}
	}
	site := &c.KickoffSitePlanningConstraints{NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{
		{Plane: c.KickoffRequirementCompute, MinimumNodeAccessGbps: ptr(4000)},
	})}
	findings = computeNodeBandwidthFindings(proposal, []device{d}, links, false, site)
	if !slices.ContainsFunc(findings, func(f c.KickoffPlanningIssue) bool {
		return f.Code == "SITE_REQUIREMENT_COMPUTE_ACCESS" && value(f.Detail.Available) == 3200 && value(f.Detail.Required) == 4000 && f.Severity != "info"
	}) {
		t.Fatalf("expected a 4000 Gbps minimum to fail on a 3200 Gbps node: %+v", findings)
	}
	// Each plane has the same four ports, but one switch port can only negotiate 200G.
	links[0].bp.SupportedSpeedBps = []int{200_000_000_000}
	links[0].ap.SupportedSpeedBps = []int{400_000_000_000, 200_000_000_000}
	findings = computeNodeBandwidthFindings(proposal, []device{d}, links, false)
	for _, finding := range findings {
		if value(finding.Detail.Plane) == "A" && (value(finding.Detail.Available) != 1400 || finding.Code != "COMPUTE_NODE_LINK_DEFICIT") {
			t.Fatalf("lower switch rate should reduce the 1.6T plane to 1.4T: %+v", finding)
		}
	}
}

func TestSharedLeafCannotPromiseMoreThanItsPeerAccess(t *testing.T) {
	link := func(a, b string, rate int) pair {
		return pair{a: a, b: b, plane: "compute", planningPlane: "A", linkRateBPS: rate * bitsPerGb}
	}
	devices := []device{{key: "host-1"}, {key: "host-2"}, {key: "leaf", role: "leaf"}, {key: "spine", role: "spine"}}
	units, findings := computeUnitAssessment(c.KickoffInteractiveInput{}, devices,
		[]pair{link("host-1", "leaf", 800), link("host-2", "leaf", 100), link("leaf", "spine", 800)},
		map[string]computeUnit{"host-1": {key: "SU-1"}, "host-2": {key: "SU-2"}}, "ethernet-dual-plane")
	if len(units) != 2 || len(units[0].Planes) != 2 || value(units[0].Planes[0].CrossSuUpperBoundGbps) != 100 ||
		units[0].Planes[1].AccessGbps != 0 {
		t.Fatalf("local peer cannot accept the 800G source budget: %+v", units)
	}
	var absent int
	for _, f := range findings {
		if f.Code == "COMPUTE_PLANE_UNWIRED" {
			absent++
		}
	}
	if absent != 2 {
		t.Fatalf("unwired B plane must be visible on both SUs: %+v", findings)
	}
}

func TestComputeTechnologyOverridesKeepIndependentNetworkGroups(t *testing.T) {
	b300, h200 := uuid.New(), uuid.New()
	models := map[uuid.UUID]cm.CmdbModelRevision{
		b300: {ModelId: uuid.MustParse("22d2d008-7f9a-53a9-be9d-9c204bb69193")},
		h200: {ModelId: uuid.MustParse("9926982d-ddc0-558b-b28b-823f40b4aa41")},
	}
	for _, reference := range skill.EngineeringCatalog().References {
		if reference.ReferenceId == "dgx-h200-superpod-ib" && len(value(reference.PreferredModelIds)) != 0 {
			model := models[h200]
			model.ModelId = (*reference.PreferredModelIds)[0]
			models[h200] = model
		}
	}
	group := func(key string, id uuid.UUID) c.KickoffInteractiveDeviceGroup {
		return c.KickoffInteractiveDeviceGroup{
			GroupKey: key, NetworkGroup: &key, AssetType: "server", Purpose: "compute",
			ModelRevisionId: &id, Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform(key)),
		}
	}
	in := c.KickoffInteractiveInput{
		NetworkTechnology: "ethernet",
		DeviceGroups:      []c.KickoffInteractiveDeviceGroup{group("b300", b300), group("h200", h200)},
		SiteConstraints: &c.KickoffSitePlanningConstraints{NetworkRequirements: ptr([]c.KickoffSiteNetworkRequirement{
			{NetworkGroup: "b300", Plane: "compute", ComputeTechnology: ptr(c.KickoffGroupRoCE)},
			{NetworkGroup: "h200", Plane: "compute", ComputeTechnology: ptr(c.KickoffGroupInfiniBand), ComputeReference: ptr("dgx-h200-superpod-ib")},
		})},
	}
	_, networks := ApplyReferenceRequirements(in, c.KickoffEngineeringProposal{
		ReferenceId: "dgx-b300-spectrum", PatternIds: []string{"ethernet-dual-plane"},
	}, models)
	if len(networks) != 2 || networks[0].Technology != "roce" || networks[1].Technology != "infiniband" {
		t.Fatalf("group settings changed or disappeared: %+v", networks)
	}
}

func TestEffectiveComputeNetworkWithoutMatchedReference(t *testing.T) {
	model := uuid.New()
	in := c.KickoffInteractiveInput{
		NetworkTechnology: "infiniband",
		DeviceGroups: []c.KickoffInteractiveDeviceGroup{{
			GroupKey: "oem", NetworkGroup: ptr("oem"), AssetType: "rack_scale_system",
			Purpose: "compute", Platform: ptr(c.KickoffInteractiveDeviceGroupPlatform("gb200")),
			ModelRevisionId: &model,
		}},
	}
	proposal := c.KickoffEngineeringProposal{
		ReferenceId: "gb200-nvl72", PatternIds: []string{"ib-rail-leaf-spine"},
	}
	actual, networks := ApplyReferenceRequirements(in, proposal, map[uuid.UUID]cm.CmdbModelRevision{
		model: {ModelId: uuid.New()},
	})
	if len(networks) != 1 || networks[0].ReferenceId != "" || networks[0].Technology != "infiniband" ||
		networks[0].PatternId != "ib-rail-leaf-spine" {
		t.Fatalf("expected only the effective network selection: %+v", networks)
	}
	req := networkRequirements(actual.SiteConstraints)[networkRequirementKey{"oem", "compute"}]
	if value(req.ComputeTechnology) != c.KickoffGroupInfiniBand || value(req.ComputePattern) != "ib-rail-leaf-spine" ||
		req.ComputeReference != nil || req.MaxInterSuOversubscription != nil || req.MinimumSurvivingGbps != nil {
		t.Fatalf("expected resolved settings without reference targets: %+v", req)
	}
}

func TestCrossSURemoteCoreAndConcurrentCapacityAreLimitedBySharedLinks(t *testing.T) {
	t.Run("default plane", func(t *testing.T) { checkSharedSUCapacity(t, "") })
	t.Run("eighth plane", func(t *testing.T) { checkSharedSUCapacity(t, "P8") })
}

func checkSharedSUCapacity(t *testing.T, planningPlane string) {
	t.Helper()
	const rate = 400_000_000_000
	port := cm.CmdbPortTemplate{SupportedSpeedBps: []int{rate}}
	unitRef := c.KickoffEngineeringReference{ReferenceId: "gb200-nvl72", ScalableUnitSize: 8}
	var devices []device
	var pairs []pair
	add := func(a, b string) {
		pairs = append(pairs, pair{a: a, b: b, ap: port, bp: port, plane: "compute", group: "IB", planningPlane: planningPlane})
	}
	units := map[string]computeUnit{}
	for _, n := range []string{"1", "2", "3", "4"} {
		host, leaf := "host-"+n, "leaf-"+n
		devices = append(devices, device{key: host}, device{key: leaf, role: "leaf"})
		units[host] = computeUnit{key: "SU-" + n, group: "IB", reference: unitRef}
		add(host, leaf)
	}
	for _, d := range []device{{key: "spine-near", role: "spine"}, {key: "spine-far", role: "spine"}, {key: "core", role: "super_spine"}} {
		devices = append(devices, d)
	}
	add("leaf-1", "spine-near")
	add("leaf-2", "spine-near")
	add("leaf-3", "spine-far")
	add("leaf-4", "spine-far")
	add("spine-near", "core")
	add("spine-far", "core")
	got, issues := computeUnitAssessment(c.KickoffInteractiveInput{}, devices, pairs, units)
	for _, unit := range got {
		if plane := unit.Planes[0]; value(plane.CrossSuUpperBoundGbps) != 400 || value(plane.ReachableUnits) != 3 {
			t.Fatalf("individual SU should reach all peers at 400G: %+v", plane)
		}
	}
	if len(issues) != 1 || issues[0].Code != "SITE_REQUIREMENT_SHARED_SU_CAPACITY" {
		t.Fatalf("two near SUs share one 400G path to the far side, got %+v", issues)
	}
}

func TestClosCapacityDoesNotUseLeafAsTransitBetweenSpines(t *testing.T) {
	fabric := fabricCapacity{}
	fabric.connectTier("leaf-a", "spine-a", 400)
	fabric.connectTier("leaf-middle", "spine-a", 400)
	fabric.connectTier("leaf-middle", "spine-b", 400)
	fabric.connectTier("leaf-b", "spine-b", 400)
	if got := fabric.closCapacityBetween(map[string]int64{"leaf-a": 400}, map[string]int64{"leaf-b": 400}); got != 0 {
		t.Fatalf("intermediate Leaf does not relay Clos traffic: %d", got)
	}
}
