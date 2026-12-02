package fabric

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	k "keel/services/api/internal/kickoffclient"
)

func TestFixedSpeedStaysOnNativeOrChildPortAndRespectsExplicitTargets(t *testing.T) {
	asset, native, explicit, channel := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	admin := f.FabricPortSettingsAdminState("up")
	oldSpeed := f.FabricPortConfigSpeed("100G")
	existing := []f.FabricPortConfig{{PortId: explicit, Speed: &oldSpeed}, {PortId: native}, {PortId: channel}}
	assignment := f.FabricPlanAssignment{AssetIds: []uuid.UUID{asset}, Domain: "port",
		PortDefaults:  &f.FabricPortSettings{AdminState: &admin},
		DeviceTargets: &[]f.FabricPlanDeviceTarget{{AssetId: asset, Configuration: &f.FabricNetworkConfiguration{Ports: &existing}}}}
	topology := planningTopology{}
	fixed := cmdb.FabricPlanningEndpoint{FabricPlanningDevice: cmdb.FabricPlanningDevice{AssetID: asset}}
	var links []cmdb.FabricPlanningLink
	for _, port := range []uuid.UUID{native, explicit, channel} {
		end := fixed
		end.PortID = port
		end.PlannedTopology = &cm.CmdbPlannedPortTopology{TemplatePath: "ports/1"}
		if port == channel {
			end.PlannedTopology.ChannelPath = textPointer("ports/1/planning-mode/2x400G/1")
		}
		links = append(links, cmdb.FabricPlanningLink{ID: uuid.New(), A: end, PlanningLineRateBPS: 400_000_000_000})
	}
	topology.summarizePlanningLinks([]uuid.UUID{asset}, nil, f.FabricPlan{}, links, nil)
	applyFixedPortLineRates(&assignment, f.FabricConfigProfile{}, topology)
	got := *(*assignment.DeviceTargets)[0].Configuration.Ports
	if got[0].Speed == nil || *got[0].Speed != "100G" || got[1].Speed == nil || *got[1].Speed != "400G" || got[2].Speed == nil || *got[2].Speed != "400G" {
		t.Fatalf("incorrect native or split-channel target: %#v", got)
	}
}

func TestReleasedStorageMTUUsesOnlyApplicableEthernetLinks(t *testing.T) {
	leaf, host := scopeDevice("switch", "storage_leaf", ""), scopeDevice("server", "gpu_server", "")
	mtu := 9000
	top := planningTopology{Ports: map[uuid.UUID][]uuid.UUID{}, confirmedPlan: &k.KickoffPlanningSolution{
		ImplementationParameters: &k.KickoffImplementationParameters{HostNetworks: &[]k.KickoffHostNetwork{{Purpose: "storage", NetworkGroup: "g", Mtu: &mtu}}}}}
	for _, c := range []struct{ family, plane, purpose, group, tech string }{
		{"management", "inband", "storage_inband", "g", "ethernet"},
		{"storage", "storage_backend", "storage", "g", "ethernet"},
		{"storage", "storage", "storage", "other", "ethernet"},
		{"storage", "storage", "storage", "g", "infiniband"},
		{"management", "inband", "host_management", "g", "ethernet"},
	} {
		link := scopeWire(leaf, host, c.purpose, c.purpose, c.tech)
		link.PlanningFabricType, link.PlanningPlane, link.PlanningPurpose, link.PlanningNetworkGroup = c.family, c.plane, c.purpose, c.group
		top.connectionFacts = append(top.connectionFacts, link)
		top.Ports[leaf.AssetID] = append(top.Ports[leaf.AssetID], link.A.PortID)
	}
	a := f.FabricPlanAssignment{Domain: "port", AssetIds: []uuid.UUID{leaf.AssetID}, PortDefaults: &f.FabricPortSettings{}}
	applyFixedPortLineRates(&a, f.FabricConfigProfile{}, top)
	if a.DeviceTargets == nil {
		t.Fatal("missing storage uplink MTU")
	}
	for i, port := range *(*a.DeviceTargets)[0].Configuration.Ports {
		if i == 0 && (port.Mtu == nil || *port.Mtu != mtu) || i > 0 && port.Mtu != nil {
			t.Fatalf("port %d has unexpected MTU: %+v", i, port)
		}
	}
}

func TestFixedBreakoutTargetsKeepChannelsAndModesOnTheirCage(t *testing.T) {
	asset, revision := uuid.New(), uuid.New()
	peer := cmdb.FabricPlanningEndpoint{PortID: uuid.New()}
	var links []cmdb.FabricPlanningLink
	for i, mode := range []string{"8x100G", "2x400G"} {
		path := []string{"1/1", "1/2"}[i]
		local := cmdb.FabricPlanningEndpoint{
			FabricPlanningDevice: cmdb.FabricPlanningDevice{AssetID: asset},
			PortID:               uuid.New(), PlannedTopology: &cm.CmdbPlannedPortTopology{
				TemplatePath: "ports/1", ParentPortName: textPointer("swp1"),
				ChannelPath: &path, PortMode: &mode,
			},
		}
		links = append(links, cmdb.FabricPlanningLink{ID: uuid.New(), A: peer, B: local, PlanningLineRateBPS: 100_000_000_000})
	}
	targets := fixedBreakoutTargets([]cm.CmdbAsset{{CiId: asset, ModelRevisionId: &revision}}, links)
	if len(targets) != 1 || targets[0].ParentPortName != "swp1" || *targets[0].ModelRevisionId != revision ||
		len(targets[0].Modes) != 2 || len(targets[0].Members) != 2 {
		t.Fatalf("expected conflicting modes on one fixed parent: %#v", targets)
	}
	member := targets[0].Members[0]
	if member.PortId != links[0].B.PortID || member.PeerPortId != peer.PortID ||
		member.ConnectionId != links[0].ID || member.LineRateBps == nil || *member.LineRateBps != 100_000_000_000 {
		t.Fatalf("changed planned breakout channel identity or rate: %#v", member)
	}
}

func TestFixedBondReviewIncludesOnlyTheSelectedBondAndOwner(t *testing.T) {
	owner, bond := uuid.New(), uuid.New()
	member := func(asset uuid.UUID) cmdb.FabricPlanningLink {
		return cmdb.FabricPlanningLink{
			ID: uuid.New(), BondID: bond, BondOwnerID: asset, BondMemberCount: 2,
			A: cmdb.FabricPlanningEndpoint{FabricPlanningDevice: cmdb.FabricPlanningDevice{AssetID: asset}, PortID: uuid.New()},
			B: cmdb.FabricPlanningEndpoint{FabricPlanningDevice: cmdb.FabricPlanningDevice{AssetID: uuid.New()}, PortID: uuid.New()},
		}
	}
	first, second, unrelated := member(owner), member(owner), member(uuid.New())
	got := planningBonds([]cmdb.FabricPlanningLink{first}, []cmdb.FabricPlanningLink{first, second, unrelated})
	if len(got) != 1 || got[0].OwnerAssetId != owner || len(got[0].Members) != 2 {
		t.Fatalf("expected both authorized members of the selected Bond only: %#v", got)
	}
}

func TestComputeCapacityPreservesMatchingPlaneAndZeroReach(t *testing.T) {
	zeroGbps := float32(0)
	zeroPeers := 0
	segments := []f.FabricComputeSegment{{NetworkGroup: textPointer("B300"), Plane: textPointer("A")}}
	units := []k.KickoffComputeUnitPlan{
		{NetworkGroup: "B300", UnitKey: "SU-2", PlannedNodes: 1, ReferenceNodes: 64,
			Planes: []k.KickoffComputeUnitPlane{{Plane: "A", AccessGbps: 1600, CrossSuUpperBoundGbps: &zeroGbps, ReachableUnits: &zeroPeers},
				{Plane: "B", AccessGbps: 3200}}},
		{NetworkGroup: "H200", UnitKey: "SU-2", Planes: []k.KickoffComputeUnitPlane{{Plane: "A", AccessGbps: 400}}},
	}
	applied := scopedComputeCapacity(segments, units)
	if len(applied) != 1 || applied[0].NetworkGroup != "B300" || applied[0].Plane != "A" ||
		applied[0].ReferenceNodes != 64 || applied[0].PlannedNodes != 1 ||
		applied[0].CrossSuUpperBoundGbps == nil || *applied[0].CrossSuUpperBoundGbps != 0 || applied[0].ReachableUnits == nil {
		t.Fatalf("capacity was lost or leaked outside its fixed group and plane: %#v", applied)
	}
}

func TestDefaultGroupCapacityMatchesFixedUnitAndPlane(t *testing.T) {
	segments := []f.FabricComputeSegment{{Unit: textPointer("SU-1"), Plane: textPointer("A")}}
	units := []k.KickoffComputeUnitPlan{
		{UnitKey: "SU-1", Planes: []k.KickoffComputeUnitPlane{{Plane: "A", AccessGbps: 1600}, {Plane: "B"}}},
		{UnitKey: "SU-2", Planes: []k.KickoffComputeUnitPlane{{Plane: "A"}}},
		{NetworkGroup: "other", UnitKey: "SU-1", Planes: []k.KickoffComputeUnitPlane{{Plane: "A"}}},
	}
	got := scopedComputeCapacity(segments, units)
	if len(got) != 1 || got[0].Unit != "SU-1" || got[0].AccessGbps != 1600 {
		t.Fatalf("incorrect default-group capacity: %#v", got)
	}
}

func TestFixedOOBUplinksCountDistinctAggregationPeersNotBMCPorts(t *testing.T) {
	switchRole := "oob-switch"
	source := map[string]string{"network.planning_requirements": `{"network_group":"rack-group","plane":"oob","minimum_uplink_peers":2}`}
	access := cm.CmdbAsset{CiId: uuid.New(), AssetType: "switch", DeviceRole: &switchRole,
		SourceDetails: &cm.CmdbReviewedImportDetails{Engineering: &source}}
	top := cmdb.FabricPlanningEndpoint{FabricPlanningDevice: cmdb.FabricPlanningDevice{AssetID: access.CiId}}
	aggregation := cmdb.FabricPlanningEndpoint{FabricPlanningDevice: cmdb.FabricPlanningDevice{AssetID: uuid.New(), Role: "oob_aggregation"}}
	bmc := cmdb.FabricPlanningEndpoint{FabricPlanningDevice: cmdb.FabricPlanningDevice{AssetID: uuid.New(), Role: "gpu_compute"}}
	rows := fixedOOBUplinks([]cm.CmdbAsset{access}, []cmdb.FabricPlanningLink{
		{ID: uuid.New(), A: top, B: aggregation, PlanningFabricType: "oob", PlanningNetworkGroup: "rack-group"},
		{ID: uuid.New(), A: aggregation, B: top, PlanningFabricType: "oob", PlanningNetworkGroup: "rack-group"},
		{ID: uuid.New(), A: top, B: bmc, PlanningFabricType: "oob", PlanningNetworkGroup: "rack-group"},
	})
	if len(rows) != 1 || rows[0].MinimumPeers != 2 || len(rows[0].PeerAssetIds) != 1 || len(rows[0].ConnectionIds) != 2 {
		t.Fatalf("incorrect OOB peer coverage: %#v", rows)
	}
}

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
	restoreUnchangedTargetCommands(cumulusAdapter, &target)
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
