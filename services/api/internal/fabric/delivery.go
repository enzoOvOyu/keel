package fabric

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net/http"
	"sort"
	"strings"
	"time"
)

type deliveryFacts interface {
	CaptureEngineeringRevision(context.Context, iam.Principal, string, c.CmdbRevisionCreate) (c.CmdbRevisionManifest, error)
}

const deliveryJSON = `to_jsonb(d)-ARRAY['tenant_id','workspace_id','request_key','request_hash']`

func (s *Service) createDelivery(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.deploy", true); e != nil {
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
		for _, asset := range in.AssetIds {
			if selected[asset] {
				return iam.Invalid
			}
			selected[asset] = true
		}
		valid := time.Now().UTC()
		for _, changeID := range in.ChangesetIds {
			change, e := s.changeSet(r.Context(), p, changeID)
			if e != nil {
				return e
			}
			if change.WorkspaceRevision != in.WorkspaceRevision || change.PlanRevision != in.PlanRevision {
				return taskError("DELIVERY_INPUT_CHANGED", "Selected configuration belongs to another input or plan revision")
			}
			for _, target := range change.Targets {
				if !selected[target.AssetId] {
					continue
				}
				if target.ModuleIssues != nil && len(*target.ModuleIssues) > 0 {
					return taskError("DELIVERY_MODULES_INCOMPLETE", target.DisplayName+": 本次配置仍有未包含的模块，请完成相关规划和实施后再标记设备交付完成")
				}
				if target.Status != "applied" {
					return taskError("DELIVERY_TARGET_NOT_COMPLETE", target.DisplayName+": actual configuration and canonical writeback have not completed")
				}
				// A newer actual change cannot be certified against an old successful artifact.
				var state cmdb.NetworkConfigurationState
				ports := []uuid.UUID{}
				if target.PortNames != nil {
					for port := range *target.PortNames {
						id, e := uuid.Parse(port)
						if e != nil {
							return e
						}
						ports = append(ports, id)
					}
				}
				vrf := "default"
				if target.Configuration.Routing != nil {
					vrf = target.Configuration.Routing.Vrf
				}
				state, e = s.CMDB.(configurationFacts).ReadNetworkConfiguration(r.Context(), p, target.AssetId, ports, vrf)
				if e != nil {
					return e
				}
				var actual f.FabricNetworkConfiguration
				_ = json.Unmarshal(jsonBytes(state.Configuration), &actual)
				if !configurationMatches(actual, target.Configuration) {
					return taskError("DELIVERY_ACTUAL_CHANGED", target.DisplayName+": actual values differ from the completed target")
				}

				covered[target.AssetId] = true
			}
		}
		for asset := range selected {
			if !covered[asset] {
				return taskError("DELIVERY_TARGET_NOT_IMPLEMENTED", "Each selected device needs applicable completed implementation and actual readback: "+asset.String())
			}
		}
		manifest, e := facts.CaptureEngineeringRevision(r.Context(), p, "fabric-delivery:"+id.String(), c.CmdbRevisionCreate{ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, ValidAt: valid, SourceRevisionIds: []string{"fabric-delivery:" + id.String(), "kickoff:" + workspace.KickoffReleaseId.String()}})
		if e != nil {
			return e
		}
		// Owning Fabric completion + progress are atomic. Retrying snapshot persistence
		// reuses the CMDB receipt and never resubmits a device job.
		if _, e = tx.Exec(r.Context(), `INSERT INTO fabric.delivery(delivery_id,tenant_id,project_id,deployment_id,workspace_id,workspace_revision,plan_revision,planning_release_id,planning_cmdb_revision_id,cmdb_revision,changeset_ids,asset_ids,reason,created_by,request_key,request_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, id, p.TenantID, p.ProjectID, p.DeploymentID, workspace.WorkspaceId, in.WorkspaceRevision, in.PlanRevision, workspace.KickoffReleaseId, workspace.CmdbRevisionId, manifest.CmdbRevision, in.ChangesetIds, in.AssetIds, in.Reason, p.UserID, key, hash); e != nil {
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
