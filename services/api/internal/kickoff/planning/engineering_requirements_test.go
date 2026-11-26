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
