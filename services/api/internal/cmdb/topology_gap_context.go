package cmdb

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
)

// Context uses the same immutable member set as the gap rules. Templates are
// available inputs, not installed ports or observed hardware.
func (s *Service) TopologyPreparationContexts(ctx context.Context, p iam.Principal, revision uuid.UUID, targets []uuid.UUID) (map[uuid.UUID]map[string]any, error) {
	if _, e := s.ReadRevision(ctx, p, revision); e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, topologyCTE+`, registered AS MATERIALIZED (
 SELECT owner_asset_id,jsonb_agg(name ORDER BY name) names FROM ports GROUP BY owner_asset_id
), template_counts AS (
 SELECT model_revision_id,count(*) n FROM cmdb.port_template WHERE model_revision_id IN(SELECT model_revision_id FROM assets WHERE ci_id=ANY($6::uuid[])) GROUP BY model_revision_id
) SELECT a.ci_id,jsonb_build_object('source_details',av.attributes->'reviewed_import','display_name',a.display_name,'asset_type',a.asset_type,'model_revision_id',a.model_revision_id,'model_u_height',m.u_height,'expected_port_count',coalesce(tc.n,0),'registered_port_names',coalesce(pc.names,'[]'),'suggested_values',jsonb_strip_nulls(jsonb_build_object('u_height',m.u_height))) FROM assets a JOIN cmdb.asset_version av ON av.tenant_id=a.tenant_id AND av.ci_id=a.ci_id AND av.revision=a.asset_revision LEFT JOIN cmdb.model_revision m ON m.model_revision_id=a.model_revision_id LEFT JOIN registered pc ON pc.owner_asset_id=a.ci_id LEFT JOIN template_counts tc ON tc.model_revision_id=a.model_revision_id WHERE a.ci_id=ANY($6::uuid[])`, p.TenantID, revision, "planned", uuid.Nil, "", targets)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[uuid.UUID]map[string]any{}
	for rows.Next() {
		var id uuid.UUID
		var v map[string]any
		if e = rows.Scan(&id, &v); e != nil {
			return nil, e
		}
		out[id] = v
	}
	return out, rows.Err()
}

// 返回正式快照成员身份供Kickoff比较入库回执；不读取live对象或复制工程事实。
func (s *Service) TopologyPreparationMemberIDs(ctx context.Context, p iam.Principal, revision uuid.UUID) (map[uuid.UUID]bool, error) {
	if _, e := s.ReadRevision(ctx, p, revision); e != nil {
		return nil, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT object_id FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2 AND section IN('assets','connections','ports','interfaces','placements')`, p.TenantID, revision)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if e = rows.Scan(&id); e != nil {
			return nil, e
		}
		out[id] = true
	}
	return out, rows.Err()
}
