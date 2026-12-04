package fabric

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

type deliveryFacts interface {
	CaptureFabricDeliveryRevision(context.Context, iam.Principal, uuid.UUID, uuid.UUID, time.Time) (c.CmdbRevisionManifest, error)
	ReadNetworkConfigurations(context.Context, iam.Principal, []cmdb.NetworkConfigurationRequest) (map[uuid.UUID]cmdb.NetworkConfigurationState, error)
}

const deliveryJSON = `to_jsonb(d)-ARRAY['tenant_id','workspace_id','request_key','request_hash','assurance']`

func (s *Service) createDelivery(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	p := *iam.Current(r)
	var in f.FabricDeliveryCreate
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if len(in.AssetIds) == 0 || len(in.ChangesetIds) == 0 || strings.TrimSpace(in.Reason) == "" {
		return iam.Invalid
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 200 {
		return iam.Invalid
	}
	facts, ok := s.CMDB.(deliveryFacts)
	if !ok {
		return iam.Unavailable
	}
	workspace, e := s.workspace(r.Context(), p)
	if e != nil {
		return e
	}
	plan, e := s.plan(r.Context(), workspace)
	if e != nil {
		return e
	}
	sort.Slice(in.AssetIds, func(i, j int) bool { return in.AssetIds[i].String() < in.AssetIds[j].String() })
	sort.Slice(in.ChangesetIds, func(i, j int) bool { return in.ChangesetIds[i].String() < in.ChangesetIds[j].String() })
	digest := sha256.Sum256(jsonBytes(in))
	hash := hex.EncodeToString(digest[:])
	namespace := p.UserID.String() + ":" + key
	if p.DeploymentID != nil {
		namespace = p.UserID.String() + ":" + p.DeploymentID.String() + ":" + key
	}
	id := uuid.NewSHA1(*p.ProjectID, []byte(namespace))
	var out f.FabricDelivery
	e = s.IAM.Transaction(r, "fabric.delivery.complete", id.String(), func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, id.String()); e != nil {
			return e
		}
		var raw []byte
		var previous string
		e := tx.QueryRow(r.Context(), `SELECT `+deliveryJSON+`,request_hash FROM fabric.delivery d WHERE delivery_id=$1 AND tenant_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4::uuid`, id, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&raw, &previous)
		if e == nil {
			if previous != hash {
				return iam.Conflict
			}
			return json.Unmarshal(raw, &out)
		}
		if e != pgx.ErrNoRows {
			return e
		}
		if workspace.Revision != int64(in.WorkspaceRevision) || plan.Revision != int64(in.PlanRevision) {
			return iam.Conflict
		}
		selected := map[uuid.UUID]bool{}
		covered := map[uuid.UUID]bool{}
		assurance := make([]frozenDeliveryAssurance, 0, len(in.AssetIds))
		for _, asset := range in.AssetIds {
			if selected[asset] {
				return iam.Invalid
			}
			selected[asset] = true
		}
		valid := time.Now().UTC()
		var currentSignatures map[uuid.UUID]string
		artifactSignatures := map[int]map[uuid.UUID]string{}
		for _, changeID := range in.ChangesetIds {
			change, e := s.changeSet(r.Context(), p, changeID)
			if e != nil {
				return e
			}
			if change.WorkspaceRevision != in.WorkspaceRevision {
				return taskError("DELIVERY_INPUT_CHANGED", "Selected configuration belongs to another input or plan revision")
			}
			if change.PlanRevision != in.PlanRevision {
				if plan.ScopePlans == nil {
					return taskError("DELIVERY_INPUT_CHANGED", "Selected configuration belongs to another input or plan revision")
				}
				if currentSignatures == nil {
					currentSignatures = planTargetSignatures(plan)
				}
				if _, loaded := artifactSignatures[change.PlanRevision]; !loaded {
					var prior f.FabricPlan
					err := tx.QueryRow(r.Context(), `SELECT payload FROM fabric.plan_revision WHERE workspace_id=$1 AND workspace_revision=$2 AND revision=$3`,
						workspace.WorkspaceId, workspace.Revision, change.PlanRevision).Scan(&raw)
					if err == pgx.ErrNoRows {
						return taskError("DELIVERY_INPUT_CHANGED", "The artifact's confirmed plan is unavailable")
					}
					if err != nil {
						return err
					}
					if err = json.Unmarshal(raw, &prior); err != nil {
						return err
					}
					artifactSignatures[change.PlanRevision] = planTargetSignatures(prior)
				}
			}
			requests := []cmdb.NetworkConfigurationRequest{}
			switchportAssets := []uuid.UUID{}
			targets := map[uuid.UUID]f.FabricConfigTarget{}
			for _, target := range change.Targets {
				// 预览包含整个配置范围，交付只采用该变更单实际提交的成员。
				if !selected[target.AssetId] || change.SubmittedAssetIds != nil && !slices.Contains(*change.SubmittedAssetIds, target.AssetId) {
					continue
				}
				if change.PlanRevision != in.PlanRevision {
					before := artifactSignatures[change.PlanRevision][target.AssetId]
					if before == "" || before != currentSignatures[target.AssetId] {
						return taskError("DELIVERY_INPUT_CHANGED", target.DisplayName+": 已确认的配置目标发生变化，请重新核对该设备")
					}
				}
				if target.ModuleIssues != nil && len(*target.ModuleIssues) > 0 {
					return taskError("DELIVERY_MODULES_INCOMPLETE", target.DisplayName+": 本次配置仍有未包含的模块，请完成相关规划和实施后再标记设备交付完成")
				}
				if target.Status != "applied" {
					return taskError("DELIVERY_TARGET_NOT_COMPLETE", target.DisplayName+": actual configuration and canonical writeback have not completed")
				}
				if target.OperationalChecks != nil {
					for _, check := range *target.OperationalChecks {
						if check.Status == "attention" {
							return taskError("DELIVERY_OPERATIONAL_CHECK_FAILED", target.DisplayName+": "+string(check.Code)+" reported a runtime mismatch")
						}
					}
				}
				requests = append(requests, cmdb.NetworkConfigurationRequest{AssetID: target.AssetId, Ports: configurationPorts(target.Configuration), VRF: configurationVRF(target.Configuration)})
				targets[target.AssetId] = target
				if hasSwitchport(target.Configuration) {
					switchportAssets = append(switchportAssets, target.AssetId)
				}
			}
			switchportReadbacks, e := s.latestSwitchportReadbacks(r.Context(), p, switchportAssets)
			if e != nil {
				return e
			}
			readbacks, e := s.deliveryRuntimeReferences(r.Context(), tx, changeID, targets)
			if e != nil {
				return e
			}
			// 以同一次批量读取的实际配置复核，避免逐台查询和用旧执行回执替代当前事实。
			for start := 0; start < len(requests); start += 200 {
				batch := requests[start:min(start+200, len(requests))]
				states, e := facts.ReadNetworkConfigurations(r.Context(), p, batch)
				if e != nil {
					return e
				}
				for _, request := range batch {
					target := targets[request.AssetID]
					state, exists := states[request.AssetID]
					actual, err := configurationWithSwitchports(state.Configuration, target.Configuration, switchportReadbacks[request.AssetID])
					if !exists || err != nil || !configurationMatches(actual, target.Configuration) {
						return taskError("DELIVERY_ACTUAL_CHANGED", target.DisplayName+": actual values differ from the completed target")
					}
					covered[request.AssetID] = true
					frozen := freezeDeliveryAssurance(target, changeID, valid)
					frozen.ConfigDiff = configurationDiff(actual, target.Configuration)
					if collection, ok := readbacks[target.AssetId]; ok && frozen.ObservedAt != nil && collection.ObservedAt.Equal(*frozen.ObservedAt) {
						frozen.ReadbackRef, frozen.RuntimeJob = &collection.EvidenceRef, &collection.ExecutionID
					}
					assurance = append(assurance, frozen)
				}
			}
		}
		for asset := range selected {
			if !covered[asset] {
				return taskError("DELIVERY_TARGET_NOT_IMPLEMENTED", "Each selected device needs applicable completed implementation and actual readback: "+asset.String())
			}
		}
		manifest, e := facts.CaptureFabricDeliveryRevision(r.Context(), p, id, workspace.KickoffReleaseId, valid)
		if e != nil {
			return e
		}
		// Owning Fabric completion + progress are atomic. Retrying snapshot persistence
		// reuses the CMDB receipt and never resubmits a device job.
		if _, e = tx.Exec(r.Context(), `INSERT INTO fabric.delivery(delivery_id,tenant_id,project_id,deployment_id,workspace_id,workspace_revision,plan_revision,planning_release_id,planning_cmdb_revision_id,cmdb_revision,changeset_ids,asset_ids,reason,created_by,request_key,request_hash,assurance)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`, id, p.TenantID, p.ProjectID, p.DeploymentID, workspace.WorkspaceId, in.WorkspaceRevision, in.PlanRevision, workspace.KickoffReleaseId, workspace.CmdbRevisionId, manifest.CmdbRevision, in.ChangesetIds, in.AssetIds, in.Reason, p.UserID, key, hash, jsonBytes(assurance)); e != nil {
			return e
		}
		for _, asset := range in.AssetIds {
			if _, e = tx.Exec(r.Context(), `INSERT INTO fabric.device_progress_record(record_id,tenant_id,project_id,deployment_id,asset_id,workspace_id,workspace_revision,plan_revision,state,evidence_ref,delivery_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'network_complete',$9,$10)`, uuid.New(), p.TenantID, p.ProjectID, p.DeploymentID, asset, workspace.WorkspaceId, in.WorkspaceRevision, in.PlanRevision, "keel://fabric/deliveries/"+id.String(), id); e != nil {
				return e
			}
		}
		if e = tx.QueryRow(r.Context(), `SELECT `+deliveryJSON+` FROM fabric.delivery d WHERE delivery_id=$1`, id).Scan(&raw); e != nil {
			return e
		}
		return json.Unmarshal(raw, &out)
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) listDeliveries(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	p := *iam.Current(r)
	after, limit, e := ztpPage(r)
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+deliveryJSON+` FROM fabric.delivery d WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND delivery_id>$4 ORDER BY delivery_id LIMIT $5`, p.TenantID, p.ProjectID, p.DeploymentID, after, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []f.FabricDelivery{}
	for rows.Next() {
		var v f.FabricDelivery
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		items = append(items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	more := len(items) > limit
	var next *string
	if more {
		items = items[:limit]
		cursor := ztpPageBinding(r) + "." + items[len(items)-1].DeliveryId.String()
		next = &cursor
	}
	iam.JSON(w, 200, map[string]any{"items": items, "has_more": more, "next_cursor": next})
	return nil
}

// Owning delivery application read; Topology already enforces its own project
// permission. Never require an implementation permission just to inspect facts.
func (s *Service) ReadTopologyDelivery(ctx context.Context, p iam.Principal, m c.CmdbRevisionManifest, id *uuid.UUID) (*f.FabricDelivery, error) {
	if p.ProjectID == nil || *p.ProjectID != m.ProjectId {
		return nil, iam.Denied
	}
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, m.ProjectId, m.DeploymentId, "topology.read", false); e != nil {
		return nil, e
	}
	var raw []byte
	e := s.IAM.Pool.QueryRow(ctx, `SELECT `+deliveryJSON+` FROM fabric.delivery d WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND ($4::uuid IS NULL OR delivery_id=$4) AND (planning_cmdb_revision_id=$5 OR cmdb_revision->>'revision_id'=$5::text)ORDER BY created_at DESC,delivery_id LIMIT 1`, p.TenantID, m.ProjectId, m.DeploymentId, id, m.CmdbRevision.RevisionId).Scan(&raw)
	if e == pgx.ErrNoRows {
		if id != nil {
			return nil, iam.Missing
		}
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var out f.FabricDelivery
	e = json.Unmarshal(raw, &out)
	return &out, e
}

// Provision consumes the fixed delivery scopes of its selected Network Input.
func (s *Service) ProvisionBootDeliveries(ctx context.Context, p iam.Principal, project uuid.UUID, deployment *uuid.UUID, release uuid.UUID, switches []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, deployment, "kickoff.scenario.read", false); err != nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON(member.id) member.id,(d.cmdb_revision->>'revision_id')::uuid
	FROM fabric.delivery d CROSS JOIN LATERAL unnest(d.asset_ids) member(id)
	WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid
	AND planning_release_id=$4 AND asset_ids && $5::uuid[] AND member.id=ANY($5)
	ORDER BY member.id,created_at DESC,delivery_id DESC`, p.TenantID, project, deployment, release, switches)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]uuid.UUID{}
	for rows.Next() {
		var id, revision uuid.UUID
		if err = rows.Scan(&id, &revision); err != nil {
			return nil, err
		}
		out[id] = revision
	}
	return out, rows.Err()
}
