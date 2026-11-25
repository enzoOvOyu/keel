package kickoff

import (
	"context"
	"reflect"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

// refreshCommitRelationPlans refreshes only the dependency revisions of an
// accepted relation plan when its reviewed intent is unchanged. A revision
// advance is trusted only when the immutable receipts from earlier chunks of
// this same import account for every increment from the frozen plan to the
// current plan. Any semantic or external change stays blocked for review.
func (s *Service) refreshCommitRelationPlans(ctx context.Context, tx pgx.Tx, p iam.Principal, project uuid.UUID, dep *uuid.UUID, importID uuid.UUID, candidates []reviewCandidate) error {
	selected := make([]reviewCandidate, 0, len(candidates))
	positions := make([]int, 0, len(candidates))
	for i, candidate := range candidates {
		if candidate.Plan == nil || candidate.Plan.Issue != "" || !relationCandidate(candidate) {
			continue
		}
		selected = append(selected, candidate)
		positions = append(positions, i)
	}
	if len(selected) == 0 {
		return nil
	}

	if err := s.resolveCandidates(ctx, p, project, dep, selected); err != nil {
		return err
	}
	changed := make(map[string]struct{})
	for i, fresh := range selected {
		frozen := candidates[positions[i]].Plan
		if frozen == nil || fresh.Plan == nil || fresh.Plan.Issue != "" || !sameRelationPlanIntent(*frozen, *fresh.Plan) {
			return failure("RELATION_PLAN_CHANGED")
		}
		if !sameRevisionKeys(frozen.Revisions, fresh.Plan.Revisions) {
			return failure("RELATION_PLAN_CHANGED")
		}
		for _, ci := range changedRelationRevisionIDs(frozen.Revisions, fresh.Plan.Revisions) {
			changed[ci] = struct{}{}
		}
	}
	// Stable dependencies are the common case for large imports. Avoid scanning
	// immutable change-set JSON unless there is a revision advance to explain.
	if len(changed) > 0 {
		ids := make([]string, 0, len(changed))
		for id := range changed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		receipts, err := importRevisionReceipts(ctx, tx, importID, ids)
		if err != nil {
			return err
		}
		for i, fresh := range selected {
			frozen := candidates[positions[i]].Plan
			for ci, revision := range fresh.Plan.Revisions {
				if frozen.Revisions[ci] == revision {
					continue
				}
				if !receiptTrailCovers(frozen.Revisions[ci], revision, receipts[ci]) {
					return failure("RELATION_DEPENDENCY_CHANGED")
				}
			}
		}
	}
	for i, fresh := range selected {
		candidates[positions[i]].Plan = fresh.Plan
	}
	return nil
}

func changedRelationRevisionIDs(frozen, current map[string]int64) []string {
	ids := make([]string, 0)
	for id, revision := range current {
		if frozen[id] != revision {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func relationCandidate(candidate reviewCandidate) bool {
	switch textField(candidate.Content, "entity_type") {
	case "asset_assembly", "rack_placement", "physical_connection", "port", "interface":
		return true
	default:
		return false
	}
}

func sameRelationPlanIntent(a, b ports.ImportRelationPlan) bool {
	a.Revisions, b.Revisions = nil, nil
	// These strings are review presentation only. Stable IDs and relation
	// geometry below carry the topology semantics.
	a.Summary, b.Summary = "", ""
	a.Previous, b.Previous = "", ""
	a.EndPlacementRevision, b.EndPlacementRevision = 0, 0
	a.EndConnectionRevision, b.EndConnectionRevision = 0, 0
	return reflect.DeepEqual(a, b)
}

func sameRevisionKeys(a, b map[string]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for id := range a {
		if _, ok := b[id]; !ok {
			return false
		}
	}
	return true
}

func placementReplacementPhases(plan ports.ImportRelationPlan) (closePlan, createPlan ports.ImportRelationPlan, ok bool) {
	if plan.Action != "replace" || plan.EndPlacementID == nil || plan.Placement == nil {
		return ports.ImportRelationPlan{}, ports.ImportRelationPlan{}, false
	}
	closePlan = plan
	closePlan.Action = "remove"
	closePlan.Placement = nil
	createPlan = plan
	createPlan.Action = "add"
	createPlan.EndPlacementID = nil
	createPlan.EndPlacementRevision = 0
	return closePlan, createPlan, true
}

// importRevisionReceipts reads immutable per-candidate revisions from prior
// successful chunks. No live CMDB rows are queried from Kickoff.
func importRevisionReceipts(ctx context.Context, tx pgx.Tx, importID uuid.UUID, ciIDs []string) (map[string][]int64, error) {
	rows, err := tx.Query(ctx, `SELECT item->>'ci_id',(item->>'revision')::bigint
FROM kickoff.change_set cs
CROSS JOIN LATERAL jsonb_array_elements(cs.results) WITH ORDINALITY AS result(item,position)
WHERE cs.import_id=$1 AND item->>'ci_id'=ANY($2::text[]) AND coalesce(item->>'change_kind','')<>'no_change'
ORDER BY cs.created_at,cs.chunk_id,result.position`, importID, ciIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	receipts := map[string][]int64{}
	for rows.Next() {
		var id string
		var revision int64
		if err = rows.Scan(&id, &revision); err != nil {
			return nil, err
		}
		receipts[id] = append(receipts[id], revision)
	}
	return receipts, rows.Err()
}

func receiptTrailCovers(frozen, current int64, trail []int64) bool {
	if len(trail) == 0 || current < frozen {
		return false
	}
	ordered := append([]int64(nil), trail...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	revision := frozen
	for _, recorded := range ordered {
		if recorded < frozen {
			continue
		}
		if recorded > revision+1 {
			return false
		}
		if recorded == revision+1 {
			revision = recorded
		}
	}
	return revision == current
}
