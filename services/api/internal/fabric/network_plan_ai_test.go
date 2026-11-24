package fabric

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/aigateway"
)

type networkPlanGateway func(aigateway.Request) (aigateway.Response, error)

func (generate networkPlanGateway) GenerateStructured(_ context.Context, request aigateway.Request) (aigateway.Response, error) {
	return generate(request)
}

func TestNetworkPlanAdviceUsesReleaseArchitectureAndScopedFindings(t *testing.T) {
	tenant, leaf, spine := uuid.New(), uuid.New(), uuid.New()
	groups := []f.FabricReviewNetworkGroup{
		{GroupKey: "leaf", Purpose: "gpu_compute", AssetIds: []uuid.UUID{leaf}, ConnectionCount: 16},
		{GroupKey: "spine", Purpose: "gpu_compute", AssetIds: []uuid.UUID{spine}, ConnectionCount: 30},
	}
	port, routing := f.FabricPlanFindingDomain("port"), f.FabricPlanFindingDomain("routing")
	implementation := f.FabricImplementationPlan{ImplementationReview: &f.FabricImplementationReview{
		NetworkGroups: &groups,
		Checks: []f.FabricPlanFinding{
			{Code: "missing_compute_downlink", AssetIds: []uuid.UUID{leaf}, GroupKey: &groups[0].GroupKey, Domain: &port},
			{Code: "missing_routing_parameters", AssetIds: []uuid.UUID{spine}, Domain: &routing},
		},
	}}
	decisions := []f.FabricPlanDecision{
		{DecisionKey: "port:leaf", Domain: "port", AssetIds: []uuid.UUID{leaf}},
		{DecisionKey: "routing:spine", Domain: "routing", AssetIds: []uuid.UUID{spine}},
	}
	topology := planningTopology{
		DevicePeerModels:   map[uuid.UUID][]string{leaf: {"NVIDIA SN5610"}, spine: {"NVIDIA SN5610"}},
		ArchitectureModels: []string{"NVIDIA DGX B300 System", "NVIDIA SN5610"},
	}
	gateway := networkPlanGateway(func(request aigateway.Request) (aigateway.Response, error) {
		var input struct {
			Decisions []struct {
				ArchitectureReferences []string `json:"architecture_reference_ids"`
				ArchitectureMatch      string   `json:"architecture_match"`
				FindingCodes           []string `json:"finding_codes"`
			} `json:"decisions"`
		}
		if err := json.Unmarshal(request.Context, &input); err != nil {
			t.Fatal(err)
		}
		if request.SkillVersion != "fabric-network-plan.v7" || len(input.Decisions) != 2 {
			t.Fatalf("wrong skill request: %s", request.SkillVersion)
		}
		for _, decision := range input.Decisions {
			if decision.ArchitectureMatch != "release" || !slices.Equal(decision.ArchitectureReferences, []string{"dgx-b300-spectrum"}) {
				t.Fatalf("switch-only selection lost the fixed release architecture: %+v", decision)
			}
		}
		if !slices.Equal(input.Decisions[0].FindingCodes, []string{"missing_compute_downlink"}) ||
			!slices.Equal(input.Decisions[1].FindingCodes, []string{"missing_routing_parameters"}) {
			t.Fatalf("findings outside the decision were supplied: %+v", input.Decisions)
		}
		return aigateway.Response{JSON: json.RawMessage(`{"decisions":[
			{"decision_key":"port:leaf","applicability":"requires_input","profile_id":null,"profile_revision":null,
				"recommendation":"Confirm the host downlink","knowledge_chunk_ids":[],"finding_codes":["missing_compute_downlink","missing_routing_parameters"]},
			{"decision_key":"routing:spine","applicability":"requires_input","profile_id":null,"profile_revision":null,
				"recommendation":"Supply the site ASN and Router ID","knowledge_chunk_ids":[],"finding_codes":["missing_routing_parameters"]}
		]}`)}, nil
	})
	service := Service{Gateway: gateway}
	service.networkPlanAdvice(httptest.NewRequest("POST", "/", nil), iam.Principal{TenantID: &tenant}, f.FabricWorkspace{}, nil, &decisions, &implementation, "en", nil, topology)

	if implementation.AiStatus != "applied" || len(implementation.Advice) != 2 {
		t.Fatalf("valid recommendations were lost: %+v", implementation)
	}
	first := implementation.Advice[0].FindingCodes
	if first == nil || !slices.Equal(*first, []string{"missing_compute_downlink"}) {
		t.Fatalf("out-of-scope finding was retained: %v", first)
	}
}

func TestNetworkPlanArchitectureFollowsLocalPeerInMixedRelease(t *testing.T) {
	target := uuid.New()
	topology := planningTopology{
		DevicePeerModels:   map[uuid.UUID][]string{target: {"NVIDIA HGX B300"}},
		ArchitectureModels: []string{"NVIDIA DGX B300 System", "NVIDIA HGX B300", "NVIDIA GB300 NVL72"},
	}
	refs := planningArchitectureReferences(topology.ArchitectureModels)
	scope := networkPlanAdviceScope{purposes: []string{"gpu_compute"}, cumulus: true}
	planningDecisionArchitecture(&scope, []uuid.UUID{target}, topology, refs)
	compute := networkPlanKnowledgeTopic{purpose: "gpu_compute"}
	hgx := networkPlanCitation{referenceID: "hgx-b300", topics: []networkPlanKnowledgeTopic{compute}}
	dgx := networkPlanCitation{referenceID: "dgx-b300-spectrum", topics: []networkPlanKnowledgeTopic{compute}}
	oob := networkPlanCitation{referenceID: "hgx-b300", topics: []networkPlanKnowledgeTopic{{purpose: "oob"}}}
	roce := networkPlanCitation{domain: "roce"}
	if scope.architectureBy != "direct_peer" || !hgx.appliesTo("port", scope) || dgx.appliesTo("port", scope) || oob.appliesTo("port", scope) ||
		roce.appliesTo("port", scope) || !roce.appliesTo("roce", scope) {
		t.Fatalf("wrong peer, purpose or NOS scope for %+v", scope)
	}
	unbound := networkPlanAdviceScope{purposes: []string{"gpu_compute"}}
	planningDecisionArchitecture(&unbound, []uuid.UUID{uuid.New()}, topology, refs)
	if len(unbound.architecture) != 0 {
		t.Fatalf("mixed release implied an unregistered family: %+v", unbound)
	}
}
