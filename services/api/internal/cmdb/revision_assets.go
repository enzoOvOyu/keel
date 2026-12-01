package cmdb

import (
	"encoding/json"
	"net/http"

	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

const provisionTargetScope = ` AND rm.object_id NOT IN (` + fabricSnapshotSpareIDs + `) AND EXISTS (SELECT 1 FROM cmdb.asset_version target
   WHERE target.tenant_id=rm.tenant_id AND target.ci_id=rm.assets_ref AND target.revision=rm.version_number
    AND target.asset_type IN ('server','management_server','storage','storage_appliance','compute_tray'))`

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
 ORDER BY rm.object_id`, iam.Current(r).TenantID, id, cursor.ID, limit+1)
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
