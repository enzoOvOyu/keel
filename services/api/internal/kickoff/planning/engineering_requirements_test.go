package planning

import (
	"testing"

	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

func TestEngineeringDensityConstrainsAllSolutions(t *testing.T) {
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
	routing := placementRouting{domain: func(d device) string { return d.rack }}
	issues := computeRequirementIssues(input, devices, pairs, routing, []string{"ethernet-dual-plane"})
	if len(issues) != 2 || issues[0].Severity != "info" || value(issues[1].Detail.Available) != 400 {
		t.Fatalf("expected separate domains and 400 Gbps retained, got %+v", issues)
	}
	pairs[3] = link("leaf-b", "spine-a", "B")
	issues = computeRequirementIssues(input, devices, pairs, routing, []string{"ethernet-dual-plane"})
	if len(issues) != 2 || issues[0].Severity == "info" || value(issues[1].Detail.Available) != 0 {
		t.Fatalf("shared spine must fail both requirements, got %+v", issues)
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
		return pair{a: a, b: b, ap: port, bp: port, plane: "compute", planningPlane: plane}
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
