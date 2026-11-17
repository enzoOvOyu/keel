package fabric

import (
	"encoding/json"
	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"testing"
)

func TestPlanningTargetMergePreservesExplicitDeviceValues(t *testing.T) {
	host := "leaf-a"
	empty := []string{}
	var base f.FabricNetworkConfiguration
	if err := json.Unmarshal([]byte(`{"baseline":{"timezone":"UTC","dns_servers":["192.0.2.53"],"ntp_servers":["192.0.2.123"]}}`), &base); err != nil {
		t.Fatal(err)
	}
	override := f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Hostname: &host, NtpServers: &empty}}
	got := mergeNetworkConfiguration(base, override)
	if got.Baseline.Hostname == nil || *got.Baseline.Hostname != host || got.Baseline.DnsServers == nil || len(*got.Baseline.DnsServers) != 1 || got.Baseline.NtpServers == nil || len(*got.Baseline.NtpServers) != 0 {
		t.Fatalf("lost device/group/clear semantics: %#v", got.Baseline)
	}
	commands, err := configurationCommands(got, nil)
	if err != nil || len(commands) != 5 {
		t.Fatalf("expected concrete hostname/timezone/DNS commands, got %#v %v", commands, err)
	}
	if commands[3][len(commands[3])-1] != "192.0.2.53" {
		t.Fatalf("IP union was not rendered as an address: %#v", commands)
	}
	if base.Baseline.Hostname != nil || len(*base.Baseline.NtpServers) != 1 {
		t.Fatal("merge mutated template")
	}
}
func TestPlanningExplicitPortsOverrideReusableDefaults(t *testing.T) {
	port := uuid.New()
	mtu, fallback := 9000, 1500
	ports := []f.FabricPortConfig{{PortId: port, Mtu: &mtu}}
	profile := f.FabricConfigProfile{PortDefaults: &f.FabricPortSettings{Mtu: &fallback}, Target: f.FabricNetworkConfiguration{Ports: &[]f.FabricPortConfig{}}}
	got, err := expandedConfiguration(profile, f.FabricConfigTargetInput{Configuration: &f.FabricNetworkConfiguration{Ports: &ports}})
	if err != nil || got.Ports == nil || len(*got.Ports) != 1 || *(*got.Ports)[0].Mtu != mtu {
		t.Fatalf("explicit port setting replaced: %#v %v", got, err)
	}
}
func TestPlanningAIProposalDoesNotInventSiteAddresses(t *testing.T) {
	var known, invented f.FabricNetworkConfiguration
	_ = json.Unmarshal([]byte(`{"baseline":{"dns_servers":["192.0.2.53"]}}`), &known)
	_ = json.Unmarshal([]byte(`{"baseline":{"dns_servers":["198.51.100.53"]}}`), &invented)
	profiles := []f.FabricConfigProfile{{Target: known}}
	if planningProposalSiteValues(profiles[0].Target, profiles, f.FabricPlan{}, "group") {
		t.Fatal("template example became a project DNS address")
	}
	explicit := f.FabricPlan{Implementation: &f.FabricImplementationPlan{Assignments: []f.FabricPlanAssignment{{DecisionKey: "group", Configuration: &known}}}}
	if !planningProposalSiteValues(known, profiles, explicit, "group") {
		t.Fatal("confirmed project DNS rejected")
	}
	if planningProposalSiteValues(invented, profiles, f.FabricPlan{}, "group") {
		t.Fatal("invented DNS accepted")
	}
}

func TestPlanningDeviceParameterChangeOnlyMarksItsOwnCI(t *testing.T) {
	first, second, profile := uuid.New(), uuid.New(), uuid.New()
	assignment := f.FabricPlanAssignment{DecisionKey: "baseline:group", Domain: "baseline", ProfileId: profile, ProfileRevision: 1, AssetIds: []uuid.UUID{first, second}}
	before := planTargetSignatures(f.FabricPlan{Implementation: &f.FabricImplementationPlan{Assignments: []f.FabricPlanAssignment{assignment}}})
	host := "leaf-a"
	assignment.DeviceTargets = &[]f.FabricPlanDeviceTarget{{AssetId: first, Configuration: &f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Hostname: &host}}}}
	after := planTargetSignatures(f.FabricPlan{Implementation: &f.FabricImplementationPlan{Assignments: []f.FabricPlanAssignment{assignment}}})
	if before[first] == after[first] || before[second] != after[second] {
		t.Fatal("parameter change was lost or affected another CI")
	}
}

func TestPlanningLegacyUnchangedTargetStillDisplaysItsCommands(t *testing.T) {
	zone := "UTC"
	target := f.FabricConfigTarget{Status: "unchanged", Configuration: f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Timezone: &zone}}, Commands: [][]string{}}
	restoreUnchangedTargetCommands(&target)
	if target.Status != "unchanged" || len(target.Commands) != 1 || target.Commands[0][len(target.Commands[0])-1] != zone {
		t.Fatal("no-op target lost its reviewable configuration")
	}
}

func TestPlanningExplicitParametersExcludeTemplateSamples(t *testing.T) {
	var sample f.FabricNetworkConfiguration
	_ = json.Unmarshal([]byte(`{"baseline":{"timezone":"UTC","dns_servers":["192.0.2.53"]}}`), &sample)
	inherit := false
	host := "leaf-01"
	a := f.FabricPlanAssignment{InheritProfileParameters: &inherit, Configuration: &f.FabricNetworkConfiguration{Baseline: &f.FabricBaselineConfig{Hostname: &host}}}
	target := planningTargetBase(a, f.FabricConfigProfile{Target: sample})
	if target.Baseline.Hostname == nil || target.Baseline.DnsServers != nil || target.Baseline.Timezone != nil {
		t.Fatal("sample values leaked into explicit project target", target)
	}
	a.InheritProfileParameters = nil
	if planningTargetBase(a, f.FabricConfigProfile{Target: sample}).Baseline.Timezone == nil {
		t.Fatal("legacy semantics changed")
	}
}
func TestPlanningDomainScopeAndNonApplicableAssignments(t *testing.T) {
	id := uuid.New()
	empty := map[string][]uuid.UUID{"roce": {}}
	plan := f.FabricImplementationPlan{TargetAssetIds: []uuid.UUID{id}, DomainScopes: &empty}
	if len(planningDomainScope(&plan, "roce")) != 0 || len(planningDomainScope(&plan, "baseline")) != 1 {
		t.Fatal("not applicable confused with missing")
	}
	profile := uuid.New()
	rev := 1
	no := f.FabricPlanDecisionApplicability("not_applicable")
	if len(planAssignments([]f.FabricPlanDecision{{SelectedProfileId: &profile, SelectedProfileRevision: &rev, Applicability: &no, Options: []f.FabricConfigProfile{{ProfileId: profile, Revision: rev}}}})) != 0 {
		t.Fatal("not-applicable domain became executable")
	}
}

func TestPlanningLosslessProposalBecomesReviewableTarget(t *testing.T) {
	var config f.FabricNetworkConfiguration
	_ = json.Unmarshal([]byte(`{"roce":{"mode":"lossless","pfc_priorities":[3],"ecn_enabled":true}}`), &config)
	pending := f.FabricPlanAdviceApplicability("requires_input")
	plan := f.FabricImplementationPlan{AiStatus: "applied", Assignments: []f.FabricPlanAssignment{{DecisionKey: "roce:compute", Domain: "roce"}, {DecisionKey: "routing:compute", Domain: "routing"}}, Advice: []f.FabricPlanAdvice{{DecisionKey: "roce:compute", Applicability: &pending, ConfigurationSuggestion: &config}, {DecisionKey: "routing:compute", Applicability: &pending, Recommendation: "需要现场ASN与Router ID"}}}
	stagePlanningParameters(&plan)
	if plan.Assignments[0].Configuration == nil {
		t.Fatal("valid lossless proposal remained text only")
	}
	commands, e := configurationCommands(*plan.Assignments[0].Configuration, nil)
	if plan.Assignments[0].Configuration.Roce.EcnEnabled != nil || plan.Assignments[0].Configuration.Roce.PfcPriorities != nil {
		t.Fatal("readback examples became explicit executable targets")
	}
	if e != nil || len(commands) != 1 || commands[0][len(commands[0])-1] != "lossless" {
		t.Fatal("no lossless command", commands, e)
	}
	if plan.Assignments[1].Configuration != nil {
		t.Fatal("missing route parameters were invented")
	}
	explicit := f.FabricNetworkConfiguration{Roce: &f.FabricRoCEConfig{Mode: "lossy"}}
	plan.Assignments[0].Configuration = &explicit
	stagePlanningParameters(&plan)
	if plan.Assignments[0].Configuration.Roce.Mode != "lossy" {
		t.Fatal("confirmed project parameter overwritten")
	}
}
