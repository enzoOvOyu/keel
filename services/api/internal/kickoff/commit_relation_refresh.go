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

// refreshCommitRelationPlans re-resolves accepted relations from their frozen
// inputs. Previously known dependencies may advance through this import's
// receipts. Equivalent reuse may add dependencies for newly resolved CI IDs.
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
		if fresh.Plan == nil || fresh.Plan.Issue != "" {
			return relationCommitConflict(fresh, "端接或设备依赖已变更")
		}
		same := sameRelationPlanIntent(*frozen, *fresh.Plan) && sameRevisionKeys(frozen.Revisions, fresh.Plan.Revisions)
		if !same && !equivalentPlanningRelationReuse(fresh, *frozen, *fresh.Plan) {
			return relationCommitConflict(fresh, "重新解析结果与已确认的工程关系不一致")
		}
		if verifiedExistingPlanningEndpoint(fresh) {
			continue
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
			if verifiedExistingPlanningEndpoint(fresh) {
				continue
			}
			frozen := candidates[positions[i]].Plan
			for ci, previous := range frozen.Revisions {
				revision := fresh.Plan.Revisions[ci]
				if previous == revision {
					continue
				}
				if !receiptTrailCovers(previous, revision, receipts[ci]) {
					return failure("RELATION_DEPENDENCY_CHANGED")
				}
			}
		}
	}
	for i, fresh := range selected {
		candidates[positions[i]].Plan = fresh.Plan
		candidates[positions[i]].Kind = fresh.Kind
	}
	return nil
}

// 这三种复用已由 CMDB 按同名端口的规格、接口绑口或连接两端核过，
// 上方还验证了冻结身份。属主写入其他端口不会改变这个已存在的关系。
func verifiedExistingPlanningEndpoint(v reviewCandidate) bool {
	if v.Generation == nil || v.Plan == nil || v.Plan.NoChangeCIID == nil || v.Plan.Action != "" && v.Plan.Action != "add" {
		return false
	}
	switch textField(v.Content, "entity_type") {
	case "port", "interface", "physical_connection":
		return true
	}
	return false
}

func relationCommitConflict(candidate reviewCandidate, message string) error {
	if label := planningDependencyLabel(candidate); label != "" {
		message += " · " + label
	}
	if candidate.Plan != nil && candidate.Plan.Summary != "" {
		message += " · " + candidate.Plan.Summary
	}
	return &iam.Failure{Status: 409, Code: "RELATION_PLAN_CHANGED", Message: message}
}

func planningDependencyLabel(v reviewCandidate) string {
	a := attributes(v)
	device := textField(a, "display_name")
	switch textField(v.Content, "entity_type") {
	case "physical_connection":
		return textField(a, "endpoint_a") + " ↔ " + textField(a, "endpoint_b")
	case "interface":
		return device + " / " + textField(a, "interface_name")
	case "port":
		return device + " / " + textField(a, "port_name")
	case "rack_placement":
		return device + " → " + textField(a, "rack_name")
	}
	return device
}

func changedRelationRevisionIDs(frozen, current map[string]int64) []string {
	ids := make([]string, 0)
	for id, revision := range frozen {
		if current[id] != revision {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// 生成批次冻结的是端口规格和端接两端。CMDB 重新解析同一候选时已核对端口规格和项目范围。
// 已存在的规划端口可复用；待创建的规划端口落库后，同一双端可由暂存引用解析为正式 ID。
func equivalentPlanningRelationReuse(candidate reviewCandidate, frozen, fresh ports.ImportRelationPlan) bool {
	if candidate.Generation == nil || frozen.NoChangeCIID != nil ||
		frozen.Action != fresh.Action || (fresh.Action != "" && fresh.Action != "add") {
		return false
	}
	for ci := range frozen.Revisions {
		if _, ok := fresh.Revisions[ci]; !ok {
			return false
		}
	}
	switch textField(candidate.Content, "entity_type") {
	case "port":
		if fresh.EnrichPortID != nil && frozen.Port != nil && fresh.Port != nil && frozen.OwnerID != nil && fresh.OwnerID != nil && *frozen.OwnerID == *fresh.OwnerID {
			return (frozen.EnrichPortID == nil || *frozen.EnrichPortID == *fresh.EnrichPortID) &&
				frozen.Port.Name == fresh.Port.Name && frozen.Port.PortKind == fresh.Port.PortKind &&
				reflect.DeepEqual(frozen.Port.SupportedSpeedBps, fresh.Port.SupportedSpeedBps) && reflect.DeepEqual(frozen.PortPlanning, fresh.PortPlanning)
		}
		return fresh.NoChangeCIID != nil && frozen.Port != nil && frozen.OwnerID != nil && *fresh.NoChangeCIID == *frozen.OwnerID && fresh.Port == nil
	case "physical_connection":
		if fresh.Connection == nil || fresh.Connection.FactState != "planned" || fresh.Connection.ConnectionType != "physical" {
			return false
		}
		if frozen.Connection != nil {
			if fresh.NoChangeCIID == nil {
				return false
			}
			frozen.NoChangeCIID = fresh.NoChangeCIID
			return sameRelationPlanIntent(frozen, fresh)
		}
		if len(frozen.SourceEndpoints) != 2 {
			return false
		}
		ids := [2]uuid.UUID{fresh.Connection.ATerminationPointCiId, fresh.Connection.ZTerminationPointCiId}
		for i, endpoint := range frozen.SourceEndpoints {
			owner, name, _ := sourceConnectionEndpoint(candidate, sourceConnectionSides[i])
			if owner == "" || endpoint.AssetID == uuid.Nil || fresh.EndpointOwners[i] != endpoint.AssetID || fresh.Revisions[endpoint.AssetID.String()] == 0 {
				return false
			}
			if endpoint.PortID != nil {
				if *endpoint.PortID != ids[i] {
					return false
				}
			} else if name != endpoint.Name {
				return false
			}
		}
		return true
	}
	return false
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
	a.EndpointOwners, b.EndpointOwners = [2]uuid.UUID{}, [2]uuid.UUID{}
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
	rows, err := tx.Query(ctx, `WITH receipts AS MATERIALIZED (
 SELECT item FROM kickoff.change_set cs
 CROSS JOIN LATERAL jsonb_array_elements(cs.results) AS result(item)
 WHERE cs.import_id=$1
 )
 SELECT item->>'ci_id',(item->>'revision')::bigint FROM receipts
 WHERE item->>'ci_id'=ANY($2::text[]) AND coalesce(item->>'change_kind','')<>'no_change'
 UNION
 SELECT dependency.key,dependency.value::bigint FROM receipts
 CROSS JOIN LATERAL jsonb_each_text(item->'dependency_revisions') dependency
 WHERE dependency.key=ANY($2::text[])`, importID, ciIDs)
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
