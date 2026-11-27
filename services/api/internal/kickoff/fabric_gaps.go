package kickoff

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/database"
)

type fabricGapFacts interface {
	FabricInputGapCounts(context.Context, database.DBTX, iam.Principal, uuid.UUID) (map[string]int, error)
	FabricSpareCandidates(context.Context, database.DBTX, iam.Principal, uuid.UUID) ([]k.KickoffFabricSpareCandidate, int, int, error)
	CaptureFabricSpares(context.Context, pgx.Tx, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, []uuid.UUID) (uuid.UUID, error)
}

func lockFabricPreparation(ctx context.Context, tx pgx.Tx, actor iam.Principal, project uuid.UUID, dep *uuid.UUID, committed uuid.UUID) (source, revision uuid.UUID, err error) {
	err = tx.QueryRow(ctx, `
SELECT import_id,coalesce((versions->>'fabric_input_cmdb_revision_id')::uuid,$4::uuid)
FROM kickoff.import_job
WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid
 AND versions->>'committed_cmdb_revision_id'=$4::uuid::text
FOR UPDATE`, actor.TenantID, project, dep, committed).Scan(&source, &revision)
	return
}

func fabricGapReport(ctx context.Context, tx pgx.Tx, facts fabricGapFacts, actor iam.Principal, revision, source uuid.UUID) (k.KickoffFabricGapReport, error) {
	out := k.KickoffFabricGapReport{CmdbRevisionId: revision, CalculatedAt: time.Now().UTC(), Items: []k.KickoffFabricGapItem{}}
	counts, err := facts.FabricInputGapCounts(ctx, tx, actor, revision)
	if err != nil {
		return out, err
	}
	candidates, total, confirmed, err := facts.FabricSpareCandidates(ctx, tx, actor, revision)
	if err != nil {
		return out, err
	}
	out.SpareCandidates, out.SpareCandidateCount, out.ConfirmedSpareCount = &candidates, &total, &confirmed
	var raw []byte
	err = tx.QueryRow(ctx, `
SELECT coalesce(solution.value->'issues','[]'::jsonb)
FROM kickoff.planning_run run
CROSS JOIN LATERAL jsonb_array_elements(run.solutions) solution(value)
WHERE run.generation_id=(
 SELECT planning_generation_id FROM kickoff.candidate WHERE import_id=$1
 ORDER BY issue_type,candidate_id LIMIT 1
) AND run.staging_import_id=$1 AND run.staging_state='succeeded'
 AND solution.value->>'solution_key'=run.staged_solution`, source).Scan(&raw)
	if err != nil && err != pgx.ErrNoRows {
		return out, err
	}
	if len(raw) != 0 {
		var findings []k.KickoffPlanningIssue
		if err = json.Unmarshal(raw, &findings); err != nil {
			return out, err
		}
		relevant := []k.KickoffPlanningIssue{}
		for _, finding := range findings {
			if finding.Severity == "info" {
				continue
			}
			switch finding.Code {
			case "ASSEMBLY_TEMPLATE_REQUIRED", "ASSEMBLY_OOB_UPLINK_UNKNOWN", "ASSEMBLY_RACK_GEOMETRY_UNKNOWN",
				"COMPUTE_PATTERN_CONFLICT", "COMPUTE_REFERENCE_SCOPE_CONFLICT", "REFERENCE_PORT_RULE_UNAVAILABLE",
				"COMPUTE_PLANE_UNWIRED", "SITE_REQUIREMENT_CROSS_SU_CAPACITY", "SITE_REQUIREMENT_COMPUTE_SURVIVAL",
				"SITE_REQUIREMENT_COMPUTE_DOMAINS", "SITE_REQUIREMENT_OOB_UPLINKS",
				"HOST_MANAGEMENT_PORT_UNKNOWN", "OOB_MANAGEMENT_PORT_UNKNOWN",
				"REFERENCE_IB_UFM_UNPLANNED", "REFERENCE_RAIL_PORT_UNMAPPED", "UPLINK_CAPACITY_GAP",
				"ENDPOINT_SPEED_UNKNOWN", "ENDPOINT_CAPACITY_GAP", "OOB_UPLINK_CAPACITY_GAP", "SITE_STORAGE_CAPACITY",
				"STORAGE_TECHNOLOGY_CONFLICT", "SITE_STORAGE_APPLIANCE_MISSING", "SITE_STORAGE_APPLIANCE_LINK_MISSING",
				"SITE_STORAGE_SWITCH_CAPABILITY", "SITE_STORAGE_CLUSTER_SIZE", "SITE_STORAGE_BACKEND_SCOPE",
				"SITE_STORAGE_CONCURRENT_CUT", "CABLE_COMPATIBILITY_UNAVAILABLE", "CABLE_QUALIFICATION_REQUIRED":
				relevant = append(relevant, finding)
			}
		}
		if len(relevant) != 0 {
			out.PlanningFindings = &relevant
		}
	}
	for _, code := range []string{"network_devices", "management_address", "loopback_address", "device_role", "model_revision", "interfaces", "ports", "interface_purpose", "connections", "connection_endpoints"} {
		if n := counts[code]; n > 0 {
			out.Items = append(out.Items, k.KickoffFabricGapItem{Code: k.KickoffFabricGapItemCode(code), Count: n})
		}
	}
	return out, nil
}

func (s *Service) calculateFabricGaps(w http.ResponseWriter, r *http.Request) error {
	project, deployment, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, project, deployment, "kickoff.scenario.prepare"); err != nil {
		return err
	}
	var in scenarioInputSelection
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	committed, err := s.completedScenarioInput(r, project, deployment, in)
	if err != nil {
		return err
	}
	facts, ok := s.CMDB.(fabricGapFacts)
	if !ok {
		return iam.Unavailable
	}
	ctx, actor := r.Context(), *iam.Current(r)
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	source, revision, err := lockFabricPreparation(ctx, tx, actor, project, deployment, committed)
	if err != nil {
		return err
	}
	out, err := fabricGapReport(ctx, tx, facts, actor, revision, source)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE kickoff.import_job SET versions=jsonb_set(versions,'{fabric_gap_report}',$2::jsonb) WHERE import_id=$1`, source, marsh(out)); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, out)
	return nil
}

func (s *Service) confirmFabricSpares(w http.ResponseWriter, r *http.Request) error {
	project, dep, err := queryScope(r)
	if err != nil {
		return err
	}
	if err = s.scope(r, s.IAM.Pool, project, dep, "kickoff.scenario.prepare"); err != nil {
		return err
	}
	var in k.KickoffFabricSpareConfirmation
	if iam.Decode(r, &in) != nil || in.CmdbRevisionId == uuid.Nil || len(in.AssetIds) == 0 || len(in.AssetIds) > 200 {
		return iam.Invalid
	}
	ids := make(map[uuid.UUID]bool, len(in.AssetIds))
	for _, id := range in.AssetIds {
		if id == uuid.Nil || ids[id] {
			return iam.Invalid
		}
		ids[id] = true
	}
	committed, err := s.completedScenarioInput(r, project, dep, scenarioInputSelection{ImportID: in.ImportId, GenerationID: in.GenerationId})
	if err != nil {
		return err
	}
	facts, ok := s.CMDB.(fabricGapFacts)
	if !ok {
		return iam.Unavailable
	}
	ctx, actor := r.Context(), *iam.Current(r)
	_, raw, err := s.writeResponse(r, "fabric_confirm_spares", map[string]any{"project": project, "deployment": dep, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		source, revision, err := lockFabricPreparation(ctx, tx, actor, project, dep, committed)
		if err != nil {
			return uuid.Nil, nil, err
		}
		if in.CmdbRevisionId != revision {
			return uuid.Nil, nil, &iam.Failure{Status: 409, Code: "FABRIC_PREPARATION_CHANGED", Message: "网络准备版本已更新，请重新计算。"}
		}
		next, err := facts.CaptureFabricSpares(ctx, tx, actor, project, dep, revision, in.AssetIds)
		if err != nil {
			return uuid.Nil, nil, err
		}
		report, err := fabricGapReport(ctx, tx, facts, actor, next, source)
		if err != nil {
			return uuid.Nil, nil, err
		}
		body := marsh(report)
		if _, err = tx.Exec(ctx, `UPDATE kickoff.import_job SET versions=versions||jsonb_build_object(
 'fabric_input_cmdb_revision_id',$2::uuid,'fabric_gap_report',$3::jsonb) WHERE import_id=$1`, source, next, body); err != nil {
			return uuid.Nil, nil, err
		}
		iam.Audit(r, nil, map[string]any{"asset_ids": in.AssetIds, "cmdb_revision_id": next})
		return next, body, nil
	})
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, raw)
	return nil
}
