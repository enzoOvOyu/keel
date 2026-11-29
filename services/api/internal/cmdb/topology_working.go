package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	api "keel/services/api/internal/platform/httpapi"
)

type topologyWorkingRevision struct {
	Planning uuid.UUID
	Network  int
	Install  int
}

func (v topologyWorkingRevision) count(stage string) int {
	switch stage {
	case "network_implementation":
		return v.Network
	case "installed":
		return v.Install
	default:
		return 0
	}
}

func topologyWorkingRecord(ctx context.Context, db database.DBTX, tenant, id uuid.UUID) (*topologyWorkingRevision, error) {
	var v topologyWorkingRevision
	err := db.QueryRow(ctx, `SELECT planning_revision_id,network_assets,installed_assets
 FROM cmdb.topology_working_revision WHERE tenant_id=$1 AND revision_id=$2`, tenant, id).Scan(&v.Planning, &v.Network, &v.Install)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return &v, err
}

// 只用项目固定范围内已经接受的实施／装机观测开放阶段。重新计算读切面时
// 将同范围的资产及实际布线变更纳入检查点，回采重试不会产生可见交付版本。
const topologyWorkingFactsSQL = `WITH members AS MATERIALIZED (
 SELECT object_id FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2 AND section='assets'
), evidence AS (
 SELECT p.source_system,member.object_id,max(o.received_at) as received_at
 FROM cmdb.observation_producer p
 JOIN cmdb.observation_batch b USING(tenant_id,producer_id)
 JOIN cmdb.fact_observation o USING(tenant_id,batch_id)
 JOIN members member ON member.object_id::text=CASE
  WHEN p.source_system='provision' THEN coalesce(b.source_object_id,o.ci_id::text) ELSE o.ci_id::text END
 WHERE p.tenant_id=$1 AND p.project_id=$3 AND p.deployment_id IS NOT DISTINCT FROM $4::uuid
 AND p.source_system IN ('fabric','provision')
 AND o.status='accepted' AND o.fact_state IN ('observed','verified') AND o.received_at<=transaction_timestamp()
 AND (p.source_system='provision' OR o.field_path LIKE 'network.%' OR o.field_path='identity.external_ref')
 GROUP BY p.source_system,member.object_id
) SELECT count(*) FILTER(WHERE source_system='fabric'),count(*) FILTER(WHERE source_system='provision'),max(received_at)
FROM evidence`

func topologyWorkingFacts(ctx context.Context, db database.DBTX, m c.CmdbRevisionManifest, planning uuid.UUID) (v topologyWorkingRevision, latest *time.Time, err error) {
	v.Planning = planning
	err = db.QueryRow(ctx, topologyWorkingFactsSQL, m.TenantId, planning, m.ProjectId, m.DeploymentId).Scan(&v.Network, &v.Install, &latest)
	return
}

func (s *Service) topologyOpenWorkingRevision(w http.ResponseWriter, r *http.Request) error {
	var in api.TopologyWorkingRevisionRequest
	if iam.Decode(r, &in) != nil || in.PlanningRevisionId == uuid.Nil || (in.Stage != "network_implementation" && in.Stage != "installed") {
		return iam.Invalid
	}
	ctx := r.Context()
	actor := iam.Current(r)
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	m, err := s.revisionAccess(r, tx, in.PlanningRevisionId, false)
	if err != nil {
		return err
	}
	if err = s.Projects.CheckEngineeringScope(ctx, tx, actor, m.ProjectId, m.DeploymentId, "topology.read", false); err != nil {
		return err
	}
	if record, err := topologyWorkingRecord(ctx, tx, m.TenantId, in.PlanningRevisionId); err != nil {
		return err
	} else if record != nil {
		return iam.Invalid
	}
	scope, err := s.scopeWithDB(r, tx, "cmdb.assets.read")
	if err != nil {
		return err
	}
	visibility := revisionHash([]any{scope.Actor, scope.TenantGrant, json.RawMessage(scope.Grants), json.RawMessage(scope.Pending)})
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "topology-working:"+in.PlanningRevisionId.String()+":"+visibility); err != nil {
		return err
	}
	facts, latest, err := topologyWorkingFacts(ctx, tx, m, in.PlanningRevisionId)
	if err != nil {
		return err
	}
	if facts.count(string(in.Stage)) == 0 {
		return failure(422, "STAGE_UNAVAILABLE", "No accepted observations are recorded in this working scope")
	}
	var changed *time.Time
	err = tx.QueryRow(ctx, `WITH members AS MATERIALIZED (
 SELECT object_id FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2 AND section='assets'
) SELECT greatest(
 (SELECT max(ci.updated_at) FROM members m JOIN cmdb.ci ci ON ci.tenant_id=$1 AND ci.ci_id=m.object_id WHERE ci.updated_at<=transaction_timestamp()),
 (SELECT max(p.recorded_from) FROM members m JOIN cmdb.connection_period p ON p.tenant_id=$1 AND p.owner_asset_a_id=m.object_id
  WHERE p.fact_state='observed' AND p.recorded_from<=transaction_timestamp())
)`, m.TenantId, facts.Planning).Scan(&changed)
	if err != nil {
		return err
	}
	key := revisionHash([]any{visibility, facts.Network, facts.Install, latest, changed})
	var id uuid.UUID
	err = tx.QueryRow(ctx, `SELECT revision_id FROM cmdb.topology_working_revision
 WHERE tenant_id=$1 AND planning_revision_id=$2 AND checkpoint=$3`, m.TenantId, facts.Planning, key).Scan(&id)
	if err == pgx.ErrNoRows {
		captured, err := s.captureRevision(r, tx, c.CmdbRevisionCreate{
			ProjectId: m.ProjectId, DeploymentId: m.DeploymentId, ValidAt: time.Now().UTC(),
			SourceRevisionIds: []string{"topology-working:" + facts.Planning.String()},
		}, "topology.read", "cmdb.assets.read", false, false)
		if err != nil {
			return err
		}
		id = captured.ID
		if _, err = tx.Exec(ctx, `INSERT INTO cmdb.topology_working_revision
 (tenant_id,revision_id,planning_revision_id,checkpoint,network_assets,installed_assets) VALUES($1,$2,$3,$4,$5,$6)`,
			m.TenantId, id, facts.Planning, key, facts.Network, facts.Install); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if _, err = s.revisionAccess(r, tx, id, false); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, api.TopologyWorkingRevisionResponse{CmdbRevisionId: id})
	return nil
}

func setTopologyWorkingContext(t *topologyRead, v topologyWorkingRevision, stage string) {
	t.Context.WorkingView = &api.TopologyWorkingView{PlanningRevisionId: v.Planning, ObservedAssetCount: v.count(stage)}
	// The stage shows accepted observations; delivery_state remains preparation.
	current := api.TopologyContextStage(stage)
	t.Context.Stage = &current
	if stage == "installed" {
		t.Context.Installed = "partial"
	} else {
		t.Context.NetworkImplementation = "partial"
	}
	for i := range *t.Context.StageAvailability {
		item := &(*t.Context.StageAvailability)[i]
		if item.Stage == "planning" {
			item.Sources = []api.TopologyStageSource{{Producer: "kickoff", CmdbRevisionId: v.Planning, SourceRevisionIds: []string{}, EvidenceRefs: []string{}}}
		}
		if string(item.Stage) == stage {
			item.State, item.Reason = "partial", nil
		}
	}
}

func (s *Service) topologyWorkingAvailability(r *http.Request, t *topologyRead) error {
	planning := t.Manifest.CmdbRevision.RevisionId
	if t.Context.WorkingView != nil {
		planning = t.Context.WorkingView.PlanningRevisionId
	} else if t.Context.ProvisionDelivery != nil {
		planning = t.Context.ProvisionDelivery.PlanningRevisionId
	} else if t.Context.FabricDelivery != nil {
		planning = t.Context.FabricDelivery.PlanningCmdbRevisionId
	}
	facts, _, err := topologyWorkingFacts(r.Context(), s.IAM.Pool, t.Manifest, planning)
	if err != nil {
		return err
	}
	hasActual := false
	for i := range *t.Context.StageAvailability {
		item := &(*t.Context.StageAvailability)[i]
		count := facts.count(string(item.Stage))
		if count > 0 {
			item.WorkingAssetCount = &count
			hasActual = true
			if item.State == "unavailable" {
				item.State, item.Reason = "partial", nil
			}
		}
	}
	if hasActual && t.Context.Gaps != nil {
		gaps := *t.Context.Gaps
		keep := gaps[:0]
		for _, gap := range gaps {
			if gap.AffectedCapability != "actual_lifecycle" {
				keep = append(keep, gap)
			}
		}
		t.Context.Gaps = &keep
	}
	return nil
}
