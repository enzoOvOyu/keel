package kickoff

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	"keel/services/api/internal/platform/database"
)

var sourceConnectionSides = [2]string{"endpoint_a", "endpoint_b"}

func sourceValuePresent(value string) bool {
	switch engineeringName(value) {
	case "", "-", "—", "–", "n/a", "null":
		return false
	default:
		return true
	}
}

func sourceConnectionEndpoint(v reviewCandidate, side string) (owner, port string, candidate *uuid.UUID) {
	a := attributes(v)
	data, _ := a["engineering"].(map[string]any)
	owner, port = textField(a, side+"_device"), textField(a, side+"_port")
	reference := textField(a, side)
	if reference == "" || reference == owner+"/"+port {
		return owner, port, idField(data, side+".device_candidate_id")
	}
	// Human edits and mappings with a combined field use the edited reference.
	owner, port, _ = ports.SplitEndpoint(reference, owner)
	fields, _ := v.Content["field_evidence"].([]any)
	for i := len(fields) - 1; i >= 0; i-- {
		field, _ := fields[i].(map[string]any)
		path := textField(field, "field_path")
		rule := textField(field, "resolution_rule_ref")
		if path == side && rule == "human-review-v1" {
			break
		}
		if path == "engineering."+side+".device_candidate_id" && rule == "human-endpoint-owner-v1" {
			return owner, port, idField(data, side+".device_candidate_id")
		}
	}
	return owner, port, nil
}

type sourceConnectionOwner struct {
	id               uuid.UUID
	ciID, targetID   *uuid.UUID
	name             string
	aliases          [2]string
	ready, ambiguous bool
}

func planSourceConnection(v reviewCandidate) bool {
	a := attributes(v)
	action := textField(a, "relationship_action")
	return v.Generation == nil && textField(v.Content, "entity_type") == "physical_connection" &&
		(action == "" || action == "add") && !auxiliaryContext(v)
}

// Look up each distinct owner in the current import. Existing CI lookup and
// project authorization stay in the CMDB adapter.
func sourceConnectionOwners(ctx context.Context, db database.DBTX, vs []reviewCandidate) (map[uuid.UUID]sourceConnectionOwner, map[string]sourceConnectionOwner, error) {
	ids := map[uuid.UUID]bool{}
	names := map[string]bool{}
	for _, v := range vs {
		if !planSourceConnection(v) {
			continue
		}
		for _, side := range sourceConnectionSides {
			owner, port, id := sourceConnectionEndpoint(v, side)
			if !sourceValuePresent(port) {
				continue
			}
			if id != nil {
				ids[*id] = true
			} else if sourceValuePresent(owner) {
				names[engineeringName(owner)] = true
			}
		}
	}
	byID, byName := map[uuid.UUID]sourceConnectionOwner{}, map[string]sourceConnectionOwner{}
	if len(ids)+len(names) == 0 {
		return byID, byName, nil
	}
	wantedIDs, wantedNames := make([]uuid.UUID, 0, len(ids)), make([]string, 0, len(names))
	for id := range ids {
		wantedIDs = append(wantedIDs, id)
	}
	for name := range names {
		wantedNames = append(wantedNames, name)
	}
	rows, err := db.Query(ctx, `SELECT c.candidate_id,
 CASE WHEN c.committed_at IS NOT NULL THEN c.result_ci_id END,c.target_ci_id,
 coalesce(a->>'display_name',''),coalesce(a#>>'{engineering,device.alias}',''),coalesce(a#>>'{engineering,location.original_label}',''),
 (c.review_state='accepted' OR (c.review_state='suggested' AND c.change_kind IN('create','bind','enrich','update','no_change')))
 FROM kickoff.candidate c CROSS JOIN LATERAL (SELECT c.content->'attributes' a) d
 WHERE c.import_id=$1 AND c.content->>'entity_type'='device' AND c.review_state NOT IN('rejected','superseded')
 AND (c.candidate_id=ANY($2::uuid[]) OR lower(btrim(a->>'display_name'))=ANY($3::text[])
 OR lower(btrim(a#>>'{engineering,device.alias}'))=ANY($3::text[]) OR lower(btrim(a#>>'{engineering,location.original_label}'))=ANY($3::text[]))`, vs[0].ImportID, wantedIDs, wantedNames)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var owner sourceConnectionOwner
		if err = rows.Scan(&owner.id, &owner.ciID, &owner.targetID, &owner.name, &owner.aliases[0], &owner.aliases[1], &owner.ready); err != nil {
			return nil, nil, err
		}
		byID[owner.id] = owner
		for _, label := range []string{owner.name, owner.aliases[0], owner.aliases[1]} {
			key := engineeringName(label)
			if !names[key] {
				continue
			}
			if prior, exists := byName[key]; exists && prior.id != owner.id {
				if prior.ciID == nil || owner.ciID == nil || *prior.ciID != *owner.ciID {
					byName[key] = sourceConnectionOwner{ambiguous: true}
				}
				continue
			}
			byName[key] = owner
		}
	}
	return byID, byName, rows.Err()
}

func matchingSourceConnection(v reviewCandidate, q *ports.ImportRelationQuery, byID map[uuid.UUID]sourceConnectionOwner, byName map[string]sourceConnectionOwner) [2]ports.SourceEndpoint {
	var proposed [2]ports.SourceEndpoint
	for i, side := range sourceConnectionSides {
		label, port, candidate := sourceConnectionEndpoint(v, side)
		ref := []*string{&q.EndpointA, &q.EndpointB}[i]
		if !sourceValuePresent(port) {
			if _, err := uuid.Parse(*ref); err != nil {
				*ref = ""
			}
			continue
		}
		owner := byName[engineeringName(label)]
		if candidate != nil {
			owner = byID[*candidate]
		}
		proposed[i] = ports.SourceEndpoint{Name: port, OwnerLabel: label}
		if owner.name != "" && label == "" {
			proposed[i].OwnerLabel = owner.name
		}
		if owner.ambiguous || candidate != nil || owner.id != uuid.Nil {
			// A source-bound owner takes precedence over the bare name in CMDB.
			*ref = ""
			q.SourceEndpointOwners[i] = ""
		}
		if owner.ciID != nil {
			*ref = owner.ciID.String() + "/" + port
		} else if owner.ready {
			id := owner.id
			proposed[i].AssetCandidateID = &id
			if owner.targetID != nil {
				*ref = owner.targetID.String() + "/" + port
			}
		}
	}
	return proposed
}

func combineSourceConnection(v reviewCandidate, plan ports.ImportRelationPlan, proposed [2]ports.SourceEndpoint) ports.ImportRelationPlan {
	if plan.Issue != "CONNECTION_ENDPOINTS_REQUIRED" || len(candidateEvidence(v)) == 0 {
		return plan
	}
	resolved := 0
	for i := range proposed {
		if i < len(plan.SourceEndpoints) && plan.SourceEndpoints[i].AssetID != uuid.Nil {
			plan.SourceEndpoints[i].OwnerLabel = proposed[i].OwnerLabel
			proposed[i] = plan.SourceEndpoints[i]
		}
		if proposed[i].AssetID != uuid.Nil || proposed[i].AssetCandidateID != nil {
			resolved++
		}
	}
	plan.SourceEndpoints = proposed[:]
	if resolved == len(proposed) {
		a, b := proposed[0], proposed[1]
		if a.AssetCandidateID != nil && b.AssetCandidateID != nil && *a.AssetCandidateID == *b.AssetCandidateID &&
			a.Name == b.Name && sourceEndpointScope(v, "endpoint_a") == sourceEndpointScope(v, "endpoint_b") {
			plan.Issue = "SOURCE_CONNECTION_SAME_ENDPOINT"
			plan.Summary = "Both sides refer to the same planned device and port"
			return plan
		}
		plan.Issue = ""
		plan.Summary = fmt.Sprintf("%s/%s ↔ %s/%s", a.OwnerLabel, a.Name, b.OwnerLabel, b.Name)
	} else {
		for _, ep := range proposed {
			if ep.AssetID == uuid.Nil && ep.AssetCandidateID == nil && sourceValuePresent(ep.OwnerLabel) {
				plan.Summary = "Endpoint owner requires confirmation: " + ep.OwnerLabel
				break
			}
		}
	}
	return plan
}

func hasSourceConnectionDependency(plan *ports.ImportRelationPlan) bool {
	if plan == nil {
		return false
	}
	for _, ep := range plan.SourceEndpoints {
		if ep.AssetCandidateID != nil {
			return true
		}
	}
	return false
}

func addSourceConnectionDependencies(ctx context.Context, tx pgx.Tx, importID, taskID uuid.UUID, selected []uuid.UUID) error {
	tag, err := tx.Exec(ctx, `INSERT INTO kickoff.review_task_item(task_id,candidate_id,candidate_revision)
	 SELECT DISTINCT $2::uuid,owner.candidate_id,owner.revision
 FROM kickoff.review_task_item i JOIN kickoff.candidate c USING(candidate_id)
 CROSS JOIN LATERAL jsonb_array_elements(coalesce(c.domain_plan->'source_endpoints','[]')) ep
 JOIN kickoff.candidate owner ON owner.candidate_id=(ep->>'asset_candidate_id')::uuid AND owner.import_id=c.import_id
 WHERE c.import_id=$1 AND i.task_id=$2 AND ($3::uuid[] IS NULL OR c.candidate_id=ANY($3))
 AND c.review_state IN('suggested','accepted') AND owner.review_state IN('suggested','accepted') AND owner.committed_at IS NULL
 ON CONFLICT DO NOTHING`, importID, taskID, selected)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE kickoff.review_task SET total=total+$2 WHERE task_id=$1`, taskID, tag.RowsAffected())
	return err
}

// Substitute only the results of the frozen device candidates. Use the same
// CMDB planner again for the physical ports and the final domain write.
func (s *Service) materializeSourceConnections(ctx context.Context, tx pgx.Tx, p iam.Principal, project uuid.UUID, dep *uuid.UUID, vs []reviewCandidate) error {
	ids := []uuid.UUID{}
	for _, v := range vs {
		if v.Plan == nil {
			continue
		}
		for _, ep := range v.Plan.SourceEndpoints {
			if ep.AssetCandidateID != nil {
				ids = append(ids, *ep.AssetCandidateID)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT candidate_id,result_ci_id FROM kickoff.candidate
 WHERE import_id=$1 AND candidate_id=ANY($2::uuid[]) AND committed_at IS NOT NULL AND result_ci_id IS NOT NULL`, vs[0].ImportID, ids)
	if err != nil {
		return err
	}
	assets := map[uuid.UUID]uuid.UUID{}
	for rows.Next() {
		var candidate, asset uuid.UUID
		if err = rows.Scan(&candidate, &asset); err != nil {
			rows.Close()
			return err
		}
		assets[candidate] = asset
	}
	if err = rows.Err(); err != nil {
		return err
	}
	queries, positions := []ports.ImportRelationQuery{}, []int{}
	for i, v := range vs {
		if !hasSourceConnectionDependency(v.Plan) || v.Plan.Issue != "" {
			continue
		}
		q := ports.ImportRelationQuery{ItemID: v.ID.String(), Kind: "physical_connection", Action: v.Plan.Action}
		refs := [2]*string{&q.EndpointA, &q.EndpointB}
		scopes := [2]*ports.EndpointScope{&q.EndpointAScope, &q.EndpointBScope}
		for j, ep := range v.Plan.SourceEndpoints {
			if ep.PortID != nil {
				*refs[j] = ep.PortID.String()
				continue
			}
			asset := ep.AssetID
			if ep.AssetCandidateID != nil {
				asset = assets[*ep.AssetCandidateID]
			}
			if asset == uuid.Nil {
				break
			}
			_, port, _ := sourceConnectionEndpoint(v, sourceConnectionSides[j])
			*refs[j] = asset.String() + "/" + port
			*scopes[j] = sourceEndpointScope(v, sourceConnectionSides[j])
		}
		if q.EndpointA == "" || q.EndpointB == "" {
			invalid := *v.Plan
			invalid.Issue = "CONNECTION_ENDPOINTS_REQUIRED"
			vs[i].Plan = &invalid
			continue
		}
		queries, positions = append(queries, q), append(positions, i)
	}
	adapter, ok := s.CMDB.(ports.CMDBImportRelations)
	if !ok {
		return iam.Unavailable
	}
	for start := 0; start < len(queries); start += importResolutionBatchSize {
		end := min(start+importResolutionBatchSize, len(queries))
		plans, err := adapter.PlanImportRelations(ctx, p, project, dep, queries[start:end])
		if err != nil {
			return err
		}
		for i := start; i < end; i++ {
			plan := plans[queries[i].ItemID]
			vs[positions[i]].Plan = &plan
		}
	}
	return nil
}
