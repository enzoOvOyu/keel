package cmdb

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

func (s *Service) catalogProjection(w http.ResponseWriter, r *http.Request) error {
	if err := s.catalogAccess(r, "", false); err != nil {
		return err
	}
	tenantRead, err := s.tenantCatalogRead(r)
	if err != nil {
		return err
	}
	p := iam.Current(r)
	q := r.URL.Query()
	catalog := q.Get("catalog_scope")
	state := q.Get("state")
	if catalog != "" && catalog != "global" && catalog != "tenant" {
		return iam.Invalid
	}
	if state != "" && state != "draft" && state != "candidate" && state != "pending_review" && state != "published" && state != "deprecated" {
		return iam.Invalid
	}
	resource := q.Get("model_type")
	if resource != "" && !contract.CmdbModelType(resource).Valid() {
		return iam.Invalid
	}
	var manufacturerID *uuid.UUID
	if raw := q.Get("manufacturer_id"); raw != "" {
		id, e := uuid.Parse(raw)
		if e != nil || id == uuid.Nil {
			return iam.Invalid
		}
		manufacturerID = &id
	}
	var modelID *uuid.UUID
	if raw := q.Get("model_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			return iam.Invalid
		}
		modelID = &id
	}
	scope := accessScope{Actor: p.UserID, Grants: []byte("[]"), Pending: []byte("[]")}
	var project, deployment *uuid.UUID
	countScope := contract.CmdbCatalogPageAssetCountScope("no_tenant_context")
	if p.TenantID != nil {
		scope, err = s.scope(r, "cmdb.assets.read")
		if err != nil {
			return err
		}
		project, deployment, err = s.IAM.SessionEngineering(r.Context(), p)
		if err != nil {
			return err
		}
		countScope = "authorized_tenant"
		if project != nil {
			countScope = "project"
		}
	}
	filter, _ := json.Marshal([]any{resource, manufacturerID, catalog, state, q.Get("q"), modelID, project, deployment, scope.TenantGrant, json.RawMessage(scope.Grants), json.RawMessage(scope.Pending)})
	cursor, binding, limit, err := catalogCursor(r, "catalog:"+string(filter))
	if err != nil {
		return err
	}
	// 整页一次读取，关联计数复用资产授权谓词；全局型号不产生跨租户统计。
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT m.model_name||' / '||m.model_id::text,coalesce(v.variant_id,m.model_id),
 jsonb_build_object('model',`+modelJSON+`,'manufacturer_name',mf.name,
 'variant',CASE WHEN v.variant_id IS NULL THEN NULL ELSE jsonb_strip_nulls(jsonb_build_object('variant_id',v.variant_id,'model_id',v.model_id,'name',v.name,'form_factor',v.form_factor,'configuration_key',v.configuration_key,'entity_scope',v.entity_scope)) END,
 'revision',CASE WHEN rev.model_revision_id IS NULL THEN NULL ELSE jsonb_build_object('model_revision_id',rev.model_revision_id,'revision_label',rev.revision_label,'state',rev.state,'specification',`+strings.ReplaceAll(modelSpecificationJSON, "m.", "rev.")+`,
 'source_count',(SELECT count(*) FROM cmdb.model_source_evidence WHERE model_revision_id=rev.model_revision_id),
 'source_title',(SELECT source_title FROM cmdb.model_source_evidence WHERE model_revision_id=rev.model_revision_id ORDER BY field_path,evidence_id LIMIT 1),
 'component_templates',(SELECT count(*) FROM cmdb.component_template WHERE model_revision_id=rev.model_revision_id),
 'slot_templates',(SELECT count(*) FROM cmdb.slot_template WHERE model_revision_id=rev.model_revision_id),
 'interface_templates',(SELECT count(*) FROM cmdb.interface_template WHERE model_revision_id=rev.model_revision_id),
 'port_templates',(SELECT count(*) FROM cmdb.port_template WHERE model_revision_id=rev.model_revision_id))
 ||jsonb_strip_nulls(jsonb_build_object('publication_number',`+strings.ReplaceAll(publicationNumberSQL, "m.", "rev.")+`)) END,
 'asset_count',CASE WHEN $1::uuid IS NULL THEN NULL ELSE (SELECT count(DISTINCT c.ci_id) FROM cmdb.ci c JOIN cmdb.model_binding_period bp ON bp.tenant_id=c.tenant_id AND bp.asset_id=c.ci_id JOIN cmdb.model_revision br ON br.model_revision_id=bp.model_revision_id
 WHERE c.tenant_id=$1 AND `+visibleCI+` AND br.variant_id=v.variant_id AND bp.recorded_to IS NULL AND tstzrange(bp.valid_from,bp.valid_to,'[)') @> now()
 AND (($13::uuid IS NULL OR EXISTS(SELECT 1 FROM cmdb.project_ci_assignment pa WHERE pa.tenant_id=c.tenant_id AND pa.ci_id=c.ci_id AND pa.project_id=$13 AND ($14::uuid IS NULL OR pa.deployment_id=$14) AND pa.recorded_to IS NULL AND tstzrange(pa.valid_from,pa.valid_to,'[)') @> now())
 OR EXISTS(SELECT 1 FROM cmdb.pending_asset_access pa WHERE pa.ci_id=c.ci_id AND pa.creator_id=$2 AND pa.consumed_at IS NULL AND pa.authorization_project_id=$13 AND ($14::uuid IS NULL OR pa.authorization_deployment_id=$14))))) END)
 FROM cmdb.product_model m JOIN cmdb.manufacturer mf ON mf.manufacturer_id=m.manufacturer_id LEFT JOIN cmdb.product_family f USING(family_id) LEFT JOIN cmdb.model_variant v ON v.model_id=m.model_id
 LEFT JOIN LATERAL(SELECT * FROM cmdb.model_revision WHERE model_id=m.model_id AND variant_id=v.variant_id AND ($9<>'published' OR state='published')
 ORDER BY CASE WHEN $9='published' THEN published_at END DESC NULLS LAST,created_at DESC,model_revision_id DESC LIMIT 1) rev ON true
 WHERE (m.tenant_id IS NULL OR(m.tenant_id=$1 AND $6)) AND ($7='' OR m.catalog_scope=$7) AND ($8='' OR m.model_name ILIKE '%'||$8||'%' OR mf.name ILIKE '%'||$8||'%' OR f.name ILIKE '%'||$8||'%' OR v.name ILIKE '%'||$8||'%')
 AND ($16='' OR m.model_type=$16) AND ($17::uuid IS NULL OR m.manufacturer_id=$17) AND ($9='' OR rev.state=$9) AND ($10::uuid IS NULL OR m.model_id=$10)
 AND (m.model_name||' / '||m.model_id::text,coalesce(v.variant_id,m.model_id))>($11,$12::uuid)
 ORDER BY m.model_name||' / '||m.model_id::text,coalesce(v.variant_id,m.model_id) LIMIT $15`, p.TenantID, p.UserID, scope.TenantGrant, scope.Grants, scope.Pending, tenantRead, catalog, q.Get("q"), state, modelID, cursor.Key, cursor.ID, project, deployment, limit+1, resource, manufacturerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := contract.CmdbCatalogPage{Items: []contract.CmdbCatalogEntry{}, AssetCountScope: countScope}
	lastKey := ""
	lastID := uuid.Nil
	for rows.Next() {
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var raw []byte
		var item contract.CmdbCatalogEntry
		if err = rows.Scan(&lastKey, &lastID, &raw); err != nil {
			return err
		}
		if err = json.Unmarshal(raw, &item); err != nil {
			return err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, lastKey, lastID)
	}
	iam.JSON(w, 200, out)
	return nil
}
