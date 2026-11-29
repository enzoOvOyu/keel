package cmdb

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

func (s *Service) listCMDBRevisions(w http.ResponseWriter, r *http.Request) error {
	page, err := s.revisionListPage(r)
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, page)
	return nil
}

func (s *Service) revisionListPage(r *http.Request) (out contract.CmdbRevisionListResponse, err error) {
	project, err := queryUUID(r, "project_id")
	if err != nil || project == uuid.Nil {
		return out, iam.Invalid
	}
	deployment, err := queryUUID(r, "deployment_id")
	if err != nil {
		return out, err
	}
	var dep *uuid.UUID
	if deployment != uuid.Nil {
		dep = &deployment
	}
	if err = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, iam.Current(r), project, dep, "cmdb.assets.read", false); err != nil {
		return out, err
	}
	scope, err := s.scope(r, "cmdb.assets.read")
	if err != nil {
		return out, err
	}
	cursor, binding, limit, err := catalogCursor(r, "revision-list:"+revisionHash([]any{project, dep, scope.TenantGrant, json.RawMessage(scope.Grants), json.RawMessage(scope.Pending)}))
	if err != nil {
		return out, err
	}
	var after *time.Time
	if cursor.Key != "" {
		t, err := time.Parse(time.RFC3339Nano, cursor.Key)
		if err != nil {
			return out, iam.Invalid
		}
		after = &t
	}
	// 只读当前项目的清单摘要，不加载工程成员内容；可见性与精确快照读取相同。
	// 权限裁剪在分页前执行，不能列出用户实际无权打开的快照。
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT jsonb_build_object(
 'cmdb_revision',rev.manifest->'cmdb_revision','project_id',rev.project_id,'deployment_id',rev.deployment_id,
 'valid_at',rev.valid_at,'known_at',rev.known_at,
 'asset_count',(SELECT (v->>'count')::integer FROM jsonb_array_elements(rev.manifest->'sections') v WHERE v->>'section'='assets'))
 FROM cmdb.revision rev WHERE rev.tenant_id=$1 AND rev.project_id=$6 AND rev.deployment_id IS NOT DISTINCT FROM $7::uuid
 AND NOT EXISTS(SELECT 1 FROM cmdb.topology_working_revision working WHERE working.tenant_id=rev.tenant_id AND working.revision_id=rev.revision_id)
 AND ($8::timestamptz IS NULL OR (rev.created_at,rev.revision_id)<($8,$9::uuid))
 AND NOT EXISTS(SELECT 1 FROM cmdb.revision_member rm JOIN cmdb.ci c ON c.tenant_id=rm.tenant_id AND c.ci_id=rm.object_id
 WHERE rm.tenant_id=rev.tenant_id AND rm.revision_id=rev.revision_id AND rm.section='assets' AND NOT `+directVisibleCI+`)
 ORDER BY rev.created_at DESC,rev.revision_id DESC LIMIT $10`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, project, dep, after, cursor.ID, limit+1)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Items = []contract.CmdbRevisionSummary{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return out, err
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbRevisionSummary
		if err = json.Unmarshal(raw, &item); err != nil {
			return out, err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	if out.HasMore {
		last := out.Items[len(out.Items)-1].CmdbRevision
		out.NextCursor = nextCatalogCursor(binding, last.CreatedAt.Format(time.RFC3339Nano), last.RevisionId)
	}
	return out, nil
}
