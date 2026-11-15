package skill

import (
	"context"
	"encoding/json"
	"fmt"
	cm "keel/services/api/internal/cmdbclient"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
)

func TestInteractiveProposalUsesTypedCandidateEvidence(t *testing.T) {
	source, project, imp, pack, knowledge := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	p := c.KickoffEngineeringProposal{ReferenceId: "hgx-b300", PatternIds: []string{"roce-rail-leaf-spine", "oob-fanout"}, NetworkPlanes: []string{"compute", "oob"}, Rationale: "Use the supplied reference", Assumptions: []string{}, Warnings: []string{}, KnowledgeEvidenceRefs: []uuid.UUID{knowledge}}
	in := Input{SourceID: source, ProjectID: project, ImportID: imp, PackRevision: &pack, Authorized: true, AIAllowed: true, Context: map[string]any{"input": struct {
		Note string `json:"note"`
	}{"password=private"}}, Evidence: []Evidence{{ID: uuid.New(), SourceID: source, ProjectID: project, ImportID: imp, Kind: "project_input", Text: "64 B300 servers"}, {ID: knowledge, Kind: "knowledge_pack", PackRevision: pack, Approved: true, Text: "Approved reference extract"}}}
	calls := 0
	r := Runner{Gateway: gatewayFunc(func(_ context.Context, req Request) (Response, error) {
		calls++
		if req.Task != "interactive_engineering_plan" || strings.Contains(string(req.Context), "private") {
			t.Fatal("wrong task or unredacted context")
		}
		return Response{JSON: marshal(p)}, nil
	})}
	_, proposal, err := r.Propose(context.Background(), in, []string{"b300"})
	if err != nil || proposal == nil {
		t.Fatal(err)
	}
	p.KnowledgeEvidenceRefs = []uuid.UUID{uuid.New()}
	if _, _, err = r.Propose(context.Background(), in, []string{"b300"}); err == nil {
		t.Fatal("invented citation accepted")
	}
	if err = ValidateProposal(p, []string{"h100"}); err == nil {
		t.Fatal("wrong platform accepted")
	}
	p.KnowledgeEvidenceRefs = []uuid.UUID{knowledge}
	r.Gateway = gatewayFunc(func(_ context.Context, req Request) (Response, error) {
		var value map[string]any
		_ = json.Unmarshal(marshal(p), &value)
		value["cmdb_write"] = true
		return Response{JSON: marshal(value)}, nil
	})
	if _, _, err = r.Propose(context.Background(), in, []string{"b300"}); err == nil {
		t.Fatal("non-proposal field accepted")
	}
	in.AIAllowed = false
	if _, _, err = r.Propose(context.Background(), in, []string{"b300"}); err != ErrDisabled {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatal("unexpected retries", calls)
	}
}
func TestRailPlanningDeterministicScale(t *testing.T) {
	for _, devices := range []int{64, 128, 2500} {
		in := PatternCapacity{Devices: devices, EndpointsPerDevice: 8, Rails: 8, LeafDownlinks: 64, LeafUplinks: 4, SpinePorts: 64}
		a, err := ExpandRail(in)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := ExpandRail(in)
		if len(a.Pairs) != devices*8 || !reflect.DeepEqual(a, b) {
			t.Fatal("lost or nondeterministic endpoints")
		}
		seen := map[int]bool{}
		for _, pair := range a.Pairs {
			if seen[pair[0]] || pair[1] < 0 || pair[1] >= a.Leaves {
				t.Fatal("duplicate/invalid endpoint")
			}
			seen[pair[0]] = true
		}
	}
	if _, err := ExpandRail(PatternCapacity{Devices: 64}); err == nil {
		t.Fatal("missing capabilities invented")
	}
}
func TestFinitePatternDispatch(t *testing.T) {
	a, err := ExpandPattern("oob-fanout", PatternCapacity{Devices: 64, EndpointsPerDevice: 1, LeafDownlinks: 48})
	if err != nil || a.Connections != 64 || a.Leaves != 2 {
		t.Fatal(a, err)
	}
	b, err := ExpandPattern("ethernet-dual-plane", PatternCapacity{Devices: 64, EndpointsPerDevice: 2, LeafDownlinks: 48})
	if err != nil || b.Connections != 128 || b.Leaves != 4 {
		t.Fatal(b, err)
	}
	if _, err = ExpandPattern("nvlink-internal", PatternCapacity{Devices: 1}); err == nil {
		t.Fatal("invented internal domain")
	}
}
func TestMixedPlatformReferences(t *testing.T) {
	extra := []string{"hgx-b300"}
	p := c.KickoffEngineeringProposal{ReferenceId: "hgx-h100-h200-b200", ReferenceIds: &extra, PatternIds: []string{"roce-rail-leaf-spine"}, NetworkPlanes: []string{"compute"}}
	if err := ValidateProposal(p, []string{"h200", "b300"}); err != nil {
		t.Fatal(err)
	}
	if err := ValidateProposal(p, []string{"gb300", "b300"}); err == nil {
		t.Fatal("uncovered rack-scale platform accepted")
	}
}

func TestPlanningContextSummarizesCapabilitiesWithoutDroppingCounts(t *testing.T) {
	id := uuid.New()
	ports := []cm.CmdbPortTemplate{}
	for n := 0; n < 64; n++ {
		ports = append(ports, cm.CmdbPortTemplate{TemplatePath: fmt.Sprintf("ports/%d", n), Name: fmt.Sprintf("p%d", n), PortKind: "ethernet", Connector: ptrString("OSFP"), SupportedSpeedBps: []int{800000000000}})
	}
	model := cm.CmdbModelRevision{ModelRevisionId: id, PortTemplates: &ports}
	ctx := PlanningContext(c.KickoffInteractiveInput{DisplayName: "QA"}, map[string]any{id.String(): model})
	raw := marshal(ctx)
	if len(raw) > 1500 || strings.Contains(string(raw), "template_path") {
		t.Fatal("full templates leaked to planning model", len(raw))
	}
	summary := ctx["matched_model_revisions"].(map[string]any)[id.String()].(map[string]any)
	grouped := summary["ports_by_capability"].(map[string]map[string]any)
	if len(grouped) != 1 {
		t.Fatal(grouped)
	}
	for _, g := range grouped {
		if g["count"] != 64 {
			t.Fatal("port count lost", g)
		}
	}
}
func ptrString(s string) *string { return &s }
