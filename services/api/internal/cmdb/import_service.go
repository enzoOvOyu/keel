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
	"keel/services/api/internal/kickoff/ports"
)

var _ ports.CMDBImports = (*Service)(nil)

// Internal domain calls share the authorization/audit context used by existing
// CMDB helpers; no HTTP dispatch, nested transaction, or private-table caller.
func importContext(ctx context.Context, p *iam.Principal) *http.Request {
	r, _ := http.NewRequestWithContext(iam.WithPrincipal(ctx, p), http.MethodPost, "http://internal.invalid/cmdb/import", nil)
	return r
}

func (s *Service) LookupImports(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, inputs []ports.ImportLookup) ([]ports.ImportMatch, error) {
	if len(inputs) == 0 || len(inputs) > 200 {
		return nil, iam.Invalid
	}
	if e := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, project, dep, "cmdb.assets.read", false); e != nil {
		return nil, e
	}
	r := importContext(ctx, &p)
	scope, e := s.scope(r, "cmdb.assets.read")
	if e != nil {
		return nil, e
	}
	raw, _ := json.Marshal(importModelLookupInputs(inputs))
	// One identity query for the entire chunk. Visibility is identical to CMDB reads;
	// name suggestions are restricted to this engineering context.
	rows, e := s.IAM.Pool.Query(ctx, `WITH input AS MATERIALIZED (
 SELECT * FROM jsonb_to_recordset($6::jsonb) AS i(item_id text,asset_id uuid,name text,asset_type text,serial text,manufacturer text,planning_key text,rack_resource_key text)
 ), project_assets AS MATERIALIZED (
 SELECT pa.ci_id FROM cmdb.project_ci_assignment pa WHERE pa.tenant_id=$1 AND pa.project_id=$7 AND ($8::uuid IS NULL OR pa.deployment_id=$8)
   AND pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> now()
 UNION SELECT pa.ci_id FROM cmdb.pending_asset_access pa WHERE pa.tenant_id=$1 AND pa.authorization_project_id=$7 AND pa.consumed_at IS NULL
 ), matches AS (
 SELECT i.item_id,i.asset_id ci_id FROM input i WHERE i.asset_id IS NOT NULL
 UNION SELECT i.item_id,x.ci_id FROM input i
 JOIN cmdb.external_ref x ON x.tenant_id=$1 AND x.identifier_type='serial_number' AND x.normalized_value=i.serial AND x.entity_family=i.asset_type
 JOIN cmdb.manufacturer m ON m.manufacturer_id=x.manufacturer_id AND lower(m.name)=lower(i.manufacturer)
 WHERE x.recorded_to IS NULL AND tstzrange(x.valid_from,x.valid_to,'[)') @> now()
 UNION SELECT i.item_id,c.ci_id FROM input i JOIN cmdb.ci c ON c.tenant_id=$1 AND c.display_name=i.name
 JOIN project_assets p ON p.ci_id=c.ci_id JOIN cmdb.asset a ON a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id AND a.asset_type=i.asset_type
 UNION SELECT i.item_id,a.ci_id FROM project_assets p JOIN cmdb.asset a ON a.tenant_id=$1 AND a.ci_id=p.ci_id
 JOIN input i ON i.planning_key=a.planned_asset_key
 UNION SELECT i.item_id,a.ci_id FROM project_assets p JOIN cmdb.asset a ON a.tenant_id=$1 AND a.ci_id=p.ci_id AND a.asset_type='rack'
 JOIN input i ON i.rack_resource_key=a.attributes#>>'{reviewed_import,engineering,location.rack_resource_key}'
 )
 SELECT i.item_id,`+assetJSON+`, EXISTS(SELECT 1 FROM cmdb.project_ci_assignment pa WHERE pa.tenant_id=c.tenant_id AND pa.ci_id=c.ci_id AND pa.project_id=$7 AND pa.deployment_id IS NOT DISTINCT FROM $8::uuid AND pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> now())
 FROM matches i JOIN cmdb.ci c ON c.tenant_id=$1 AND c.ci_id=i.ci_id JOIN cmdb.asset a ON a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id
 LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=c.tenant_id AND mb.asset_id=c.ci_id AND mb.recorded_to IS NULL AND tstzrange(mb.valid_from,mb.valid_to,'[)') @> now()
 LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id LEFT JOIN cmdb.product_model pm ON pm.model_id=mr.model_id
 WHERE `+directVisibleCI+` ORDER BY i.item_id,c.ci_id`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, raw, project, dep)
	if e != nil {
		return nil, e
	}
	assets := map[string][]c.CmdbAsset{}
	assigned := map[uuid.UUID]bool{}
	for rows.Next() {
		var key string
		var raw []byte
		var asset c.CmdbAsset
		var bound bool
		if e = rows.Scan(&key, &raw, &bound); e != nil {
			rows.Close()
			return nil, e
		}
		if e = json.Unmarshal(raw, &asset); e != nil {
			rows.Close()
			return nil, e
		}
		assets[key] = append(assets[key], asset)
		assigned[asset.CiId] = bound
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	canRead, e := s.tenantCatalogRead(r)
	if e != nil {
		return nil, e
	}
	rows, e = s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON (i.item_id,mr.variant_id) i.item_id,mr.model_revision_id,m.model_name||' · '||mv.name||' · '||mr.revision_label FROM jsonb_to_recordset($1::jsonb) AS i(item_id text,model_name text,model_revision_id uuid,asset_type text,asset_subtype text,manufacturer text,h3c_model_token text,h3c_ap boolean) JOIN cmdb.product_model m ON `+importModelCompatibilitySQL()+` JOIN cmdb.manufacturer mf ON mf.manufacturer_id=m.manufacturer_id JOIN cmdb.model_revision mr ON mr.model_id=m.model_id JOIN cmdb.model_variant mv ON mv.variant_id=mr.variant_id WHERE mr.state='published' AND (mr.tenant_id IS NULL OR (mr.tenant_id=$2 AND $3)) AND ((i.model_revision_id IS NOT NULL AND mr.model_revision_id=i.model_revision_id) OR(i.model_revision_id IS NULL AND (`+importModelNameMatchSQL+`) AND (i.manufacturer='' OR lower(mf.name)=lower(i.manufacturer)))) ORDER BY i.item_id,mr.variant_id,mr.published_at DESC,mr.created_at DESC,mr.model_revision_id`, raw, p.TenantID, canRead)
	if e != nil {
		return nil, e
	}
	models := map[string][]uuid.UUID{}
	labels := map[string]string{}
	for rows.Next() {
		var key string
		var id uuid.UUID
		var label string
		if e = rows.Scan(&key, &id, &label); e != nil {
			rows.Close()
			return nil, e
		}
		models[key] = append(models[key], id)
		labels[id.String()] = label
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}

	manufacturers := map[string]uuid.UUID{}
	rows, e = s.IAM.Pool.Query(ctx, `SELECT i.item_id,m.manufacturer_id FROM jsonb_to_recordset($1::jsonb) AS i(item_id text,manufacturer text) JOIN cmdb.manufacturer m ON lower(m.name)=lower(i.manufacturer)`, raw)
	if e != nil {
		return nil, e
	}
	for rows.Next() {
		var item string
		var id uuid.UUID
		if e = rows.Scan(&item, &id); e != nil {
			rows.Close()
			return nil, e
		}
		manufacturers[item] = id
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	out := make([]ports.ImportMatch, 0, len(inputs))
	for _, in := range inputs {
		v := ports.ImportMatch{ItemID: in.ItemID, Assets: []c.CmdbAsset{}, Models: models[in.ItemID], ModelNames: labels, Assigned: assigned}
		v.Assets = append(v.Assets, assets[in.ItemID]...)
		if id, ok := manufacturers[in.ItemID]; ok {
			v.ManufacturerID = &id
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) ApplyImport(ctx context.Context, tx pgx.Tx, p iam.Principal, evidence ports.ImportEvidence, in ports.ImportChange) (ports.ImportResult, error) {
	out := ports.ImportResult{}
	var effective time.Time
	if e := tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&effective); e != nil {
		return out, e
	}
	r := importContext(context.WithValue(ctx, importEvidenceKey{}, evidence), &p)
	if e := s.Projects.CheckEngineeringScope(ctx, tx, &p, in.ProjectID, in.DeploymentID, "cmdb.assets.update", true); e != nil {
		return out, e
	}
	if in.Asset != nil {
		result, e := s.CommitPlanning(ctx, tx, p, evidence, c.CmdbPlanningBatch{ProjectId: in.ProjectID, DeploymentId: in.DeploymentID, Items: []struct {
			Asset  c.CmdbAssetCreate `json:"asset"`
			ItemId string            `json:"item_id"`
		}{{ItemId: evidence.DecisionID.String(), Asset: *in.Asset}}})
		if e != nil {
			return out, e
		}
		out.CIID = *result.Result.Items[0].ResultRef
		out.Revision = 1
	} else {
		if in.TargetID == nil {
			return out, iam.Invalid
		}
		out.CIID = *in.TargetID
		if _, e := s.authorize(r, tx, out.CIID, "cmdb.assets.update"); e != nil {
			return out, e
		}
		if e := tx.QueryRow(ctx, `SELECT revision FROM cmdb.ci WHERE tenant_id=$1 AND ci_id=$2 FOR UPDATE`, p.TenantID, out.CIID).Scan(&out.Revision); e != nil {
			return out, e
		}
		if out.Revision != in.ExpectedRevision {
			var unchanged bool
			if in.ReuseUnchangedPlanningAsset && out.Revision > in.ExpectedRevision {
				// 同批端口写入会推进属主版本。只有资产内容和项目归属仍符合已确认方案才能续写。
				e := tx.QueryRow(ctx, `SELECT EXISTS (
 SELECT 1 FROM cmdb.asset_version prior JOIN cmdb.asset_version current USING(tenant_id,ci_id)
 WHERE prior.tenant_id=$1 AND prior.ci_id=$2 AND prior.revision=$3 AND current.revision=$4
 AND (to_jsonb(prior)-ARRAY['revision','updated_at'])=(to_jsonb(current)-ARRAY['revision','updated_at'])
 AND EXISTS (SELECT 1 FROM cmdb.project_ci_assignment a WHERE a.tenant_id=$1 AND a.ci_id=$2
 AND a.project_id=$5 AND a.deployment_id IS NOT DISTINCT FROM $6::uuid AND a.recorded_to IS NULL
 AND tstzrange(a.valid_from,a.valid_to,'[)') @> now()))`, p.TenantID, out.CIID, in.ExpectedRevision, out.Revision, in.ProjectID, in.DeploymentID).Scan(&unchanged)
				if e != nil {
					return out, e
				}
			}
			if !unchanged {
				return out, failure(412, "REVISION_MISMATCH", "Review the changed CMDB asset again")
			}
		}
	}
	if in.Assign {
		var assigned bool
		if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM cmdb.project_ci_assignment WHERE tenant_id=$1 AND ci_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> now())`, p.TenantID, out.CIID, in.ProjectID, in.DeploymentID).Scan(&assigned); e != nil {
			return out, e
		}
		if !assigned {
			reason := "Kickoff approved import " + evidence.DecisionID.String()
			role := "engineering"
			if in.PlanningSpare && in.Asset != nil {
				role = "spare"
				reason = "Kickoff approved planned spare " + evidence.DecisionID.String()
			}
			_, e := s.applyProjectAssignment(r, tx, out.CIID, out.Revision, c.CmdbProjectCIAssignmentCreate{ProjectId: in.ProjectID, DeploymentId: in.DeploymentID, ValidFrom: effective, Reason: &reason}, role)
			if e != nil {
				return out, e
			}
			out.Revision++
		}
	}

	if in.Patch != nil {
		if _, e := tx.Exec(ctx, `UPDATE cmdb.asset SET provenance=provenance||$3::jsonb WHERE tenant_id=$1 AND ci_id=$2`, p.TenantID, out.CIID, domainProvenance(r, time.Now().UTC(), evidence.EvidenceIDs[0].String())); e != nil {
			return out, e
		}
		if e := s.applyAssetPatch(r, tx, out.CIID, out.Revision, *in.Patch); e != nil {
			return out, e
		}
		out.Revision++
	}
	if in.ModelRevisionID != nil {
		canRead, e := s.tenantCatalogRead(r)
		if e != nil {
			return out, e
		}
		reason := "Kickoff approved import " + evidence.DecisionID.String()
		bound, e := s.applyOptionalImportModel(r, tx, out.CIID, out.Revision, c.CmdbModelBindingCreate{ModelRevisionId: *in.ModelRevisionID, Reason: &reason, EffectiveAt: &effective}, canRead)
		if e != nil {
			return out, e
		}
		if bound {
			out.Revision++
		} else {
			out.SkippedModelRevisionID = in.ModelRevisionID
		}
	}

	if in.Identity != nil {
		revision, e := s.applyImportIdentity(r, tx, evidence, out.CIID, *in.Identity)
		if e != nil {
			return out, e
		}
		out.Revision = revision
	}
	out.Revisions = map[string]int64{out.CIID.String(): out.Revision}
	return out, nil
}

// CaptureImportBaseline uses the same immutable revision writer as the public API.
func (s *Service) CaptureImportBaseline(ctx context.Context, tx pgx.Tx, p iam.Principal, project uuid.UUID, dep *uuid.UUID) (uuid.UUID, error) {
	result, err := s.applyRevisionCapture(importContext(ctx, &p), tx, c.CmdbRevisionCreate{ProjectId: project, DeploymentId: dep, ValidAt: time.Now().UTC(), SourceRevisionIds: []string{}})
	return result.ID, err
}
