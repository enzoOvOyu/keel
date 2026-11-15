package kickoff

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	"testing"
)

type planningPortLookup struct {
	ports.CMDBImports
	owner, port uuid.UUID
	missing     bool
	conflict    bool
	calls       int
}

func (m *planningPortLookup) PlanImportRelations(_ context.Context, _ iam.Principal, _ uuid.UUID, _ *uuid.UUID, qs []ports.ImportRelationQuery) (map[string]ports.ImportRelationPlan, error) {
	m.calls++
	out := map[string]ports.ImportRelationPlan{}
	for _, q := range qs {
		if q.AssetID == nil || *q.AssetID != m.owner || q.EndpointA != m.owner.String()+"/p1" {
			panic("owner must be an exact resolved ID")
		}
		v := ports.ImportRelationPlan{NoChangeCIID: &m.owner, Revisions: map[string]int64{m.owner.String(): 4, m.port.String(): 2}}
		if m.missing {
			v = ports.ImportRelationPlan{Port: &cm.CmdbPortRecord{}}
		}
		if m.conflict {
			v = ports.ImportRelationPlan{Issue: "ENDPOINT_SPECIFICATION_CONFLICT", Summary: "Existing port differs"}
		}
		out[q.ItemID] = v
	}
	return out, nil
}
func (*planningPortLookup) ApplyImportRelation(context.Context, pgx.Tx, iam.Principal, ports.ImportEvidence, uuid.UUID, *uuid.UUID, ports.ImportRelationPlan) (ports.ImportResult, error) {
	panic("read-only planning must not write")
}
func TestPlanningInterfaceUsesExactPortIDAndNormalWriteDependency(t *testing.T) {
	owner, port, generation, candidate := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	lookup := &planningPortLookup{owner: owner, port: port}
	s := Service{CMDB: lookup}
	v := reviewCandidate{ID: candidate, Generation: &generation, Content: map[string]any{"entity_type": "interface", "attributes": map[string]any{"display_name": "any/server/label", "interface_name": "planned:compute:p1", "port_name": "p1", "port_kind": "ethernet", "supported_speed_bps": []any{float64(400000000000)}}, "field_evidence": []any{map[string]any{"project_evidence_ref": uuid.New().String()}}}}
	makePlans := func() map[string]ports.ImportRelationPlan {
		return map[string]ports.ImportRelationPlan{candidate.String(): {OwnerID: &owner, Interface: &cm.CmdbInterfaceRecord{Name: "planned:compute:p1", NetworkPurpose: "compute", InterfaceKind: "ethernet"}, Revisions: map[string]int64{owner.String(): 4}}}
	}
	plans := makePlans()
	if e := s.linkPlanningInterfaces(context.Background(), iam.Principal{}, uuid.New(), nil, []reviewCandidate{v}, plans); e != nil {
		t.Fatal(e)
	}
	actual := plans[candidate.String()]
	if actual.Interface.PortId == nil || *actual.Interface.PortId != port || actual.Revisions[port.String()] != 2 || lookup.calls != 1 {
		t.Fatal("exact stable port reference lost", actual)
	}
	lookup.missing = true
	plans = makePlans()
	if e := s.linkPlanningInterfaces(context.Background(), iam.Principal{}, uuid.New(), nil, []reviewCandidate{v}, plans); e != nil {
		t.Fatal(e)
	}
	lookup.conflict = true
	conflicting := makePlans()
	if e := s.linkPlanningInterfaces(context.Background(), iam.Principal{}, uuid.New(), nil, []reviewCandidate{v}, conflicting); e != nil {
		t.Fatal(e)
	}
	if conflicting[candidate.String()].Issue != "ENDPOINT_SPECIFICATION_CONFLICT" {
		t.Fatal("real port conflict was converted into a normal dependency")
	}
	v.State = "needs_input"
	v.Issue = plans[candidate.String()].Issue
	v.Rules = []map[string]any{{"rule_id": v.Issue}}
	if !adoptableCandidate(v) {
		t.Fatal("same-batch dependency became a user gate", v.Issue)
	}
	v.Rules = append(v.Rules, map[string]any{"rule_id": "REAL_CONFLICT"})
	if adoptableCandidate(v) {
		t.Fatal("real conflict was hidden")
	}
}
