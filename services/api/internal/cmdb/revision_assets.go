package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

const provisionTargetScope = ` AND rm.object_id NOT IN (` + fabricSnapshotSpareIDs + `) AND EXISTS (SELECT 1 FROM cmdb.asset_version target
   WHERE target.tenant_id=rm.tenant_id AND target.ci_id=rm.assets_ref AND target.revision=rm.version_number
    AND target.asset_type IN ('server','management_server','storage','storage_appliance','compute_tray'))`

const provisionSearchScope = ` AND EXISTS(SELECT 1 FROM cmdb.asset_version v
     LEFT JOIN cmdb.revision_member b ON b.tenant_id=v.tenant_id AND b.revision_id=rm.revision_id AND b.section='bindings' AND b.object_id=v.ci_id
     LEFT JOIN cmdb.model_binding_period mb ON mb.period_id=b.bindings_ref AND mb.tenant_id=b.tenant_id
     LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id
     LEFT JOIN cmdb.product_model m ON m.model_id=mr.model_id
     WHERE v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
     AND ($5='' OR strpos(lower(concat_ws(' ',v.display_name,v.ci_id,m.model_name,v.assembly_template_path,v.parent_asset_id,v.attributes#>>'{reviewed_import,rack_name}')),lower($5))>0 OR EXISTS(
      SELECT 1 FROM cmdb.revision_member er JOIN cmdb.external_ref x ON x.tenant_id=er.tenant_id AND x.external_ref_id=er.external_refs_ref
      WHERE er.tenant_id=rm.tenant_id AND er.revision_id=rm.revision_id AND er.section='external_refs' AND er.object_id=rm.object_id AND x.identifier_type='serial_number' AND strpos(lower(x.raw_value),lower($5))>0))
     AND ($6='' OR $6=CASE WHEN v.asset_type='compute_tray' THEN 'computeTray'
       WHEN v.asset_type='storage_appliance' THEN 'storageAppliance'
       WHEN v.asset_type='storage' OR ` + capturedDeviceRole + `='storage_server' THEN 'storageServer'
       WHEN v.asset_type='management_server' OR ` + capturedDeviceRole + `='management_server' THEN 'managementServer'
       WHEN ` + capturedDeviceRole + `='gpu_compute' OR EXISTS(SELECT 1 FROM cmdb.component_template ct WHERE ct.model_revision_id=mb.model_revision_id AND ct.component_type='gpu' AND ct.quantity>0) THEN 'gpuServer'
       WHEN ` + capturedDeviceRole + `='cpu_compute' THEN 'cpuServer' ELSE 'server' END))`

// FilterProvisionMembers intersects a released CI set with its fixed planning revision.
func (s *Service) FilterProvisionMembers(ctx context.Context, p iam.Principal, revision uuid.UUID, ids []uuid.UUID, search, kind string) (map[uuid.UUID]bool, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT rm.object_id FROM cmdb.revision_member rm WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND rm.object_id=ANY($3::uuid[])`+strings.NewReplacer("$5", "$4", "$6", "$5").Replace(provisionSearchScope), p.TenantID, revision, ids, search, kind)
	if err != nil {
		return nil, err
	}
	members, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	out := make(map[uuid.UUID]bool, len(members))
	for _, id := range members {
		out[id] = true
	}
	return out, err
}

func (s *Service) revisionAssets(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "revisionId")
	if e != nil {
		return e
	}
	manifest, e := s.revisionAccess(r, s.IAM.Pool, id, false)
	if e != nil {
		return e
	}
	filter := ""
	expectation, joins := "", ""
	key := "revision-assets:" + id.String() + ":" + manifest.CmdbRevision.SnapshotHash
	switch r.URL.Query().Get("provision_targets") {
	case "", "false":
	case "true":
		key += ":provision-targets"
		filter = provisionTargetScope
		expectation = "||" + provisionExpectationJSON
		joins = provisionExpectationJoins
	default:
		return iam.Invalid
	}
	search := strings.TrimSpace(r.URL.Query().Get("target_search"))
	kind := r.URL.Query().Get("target_kind")
	extraArgs := []any{}
	if search != "" || kind != "" {
		if filter == "" {
			return iam.Invalid
		}
		key += ":" + search + ":" + kind
		// 过滤先于游标分页；无筛选的首屏沿用成员索引。
		filter += provisionSearchScope
		extraArgs = []any{search, kind}
	}
	cursor, binding, limit, e := catalogCursor(r, key)
	if e != nil {
		return e
	}
	// 用固定版本成员索引先截取当前页。型号、归属和装机预期只展开这一页。
	rows, e := s.IAM.Pool.Query(r.Context(), `WITH page AS MATERIALIZED (
 SELECT rm.* FROM cmdb.revision_member rm
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND rm.object_id>$3`+filter+`
 ORDER BY rm.object_id LIMIT $4
 )
 SELECT to_jsonb(v)||jsonb_build_object('asset_id',v.ci_id,
 'source_details',v.attributes->'reviewed_import','device_role',`+capturedDeviceRole+`,'model_revision_id',mb.model_revision_id,'manufacturer_id',m.manufacturer_id,'model_name',m.model_name,
 'project_assignments',(SELECT coalesce(jsonb_agg(am.version_ref ORDER BY am.version_ref),'[]'::jsonb) FROM cmdb.revision_member am WHERE am.tenant_id=$1 AND am.revision_id=$2 AND am.section='assignments' AND am.object_id=v.ci_id))`+expectation+`
 FROM page rm JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
 LEFT JOIN cmdb.revision_member bm ON bm.tenant_id=rm.tenant_id AND bm.revision_id=rm.revision_id AND bm.section='bindings' AND bm.object_id=rm.object_id
 LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=bm.tenant_id AND mb.period_id=bm.bindings_ref
 LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id LEFT JOIN cmdb.product_model m ON m.model_id=mr.model_id
 `+joins+`
 ORDER BY rm.object_id`, append([]any{iam.Current(r).TenantID, id, cursor.ID, limit + 1}, extraArgs...)...)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbRevisionAssetPage{CmdbRevision: manifest.CmdbRevision, Items: []contract.CmdbAsset{}}
	var last uuid.UUID
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var a contract.CmdbAsset
		if e = json.Unmarshal(raw, &a); e != nil {
			return e
		}
		out.Items = append(out.Items, a)
		last = a.AssetId
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, "", last)
	}
	w.Header().Set("ETag", `"`+manifest.CmdbRevision.SnapshotHash+`"`)
	iam.JSON(w, 200, out)
	return nil
}
