package cmdb

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/database"
)

// Read the captured assignment row so an existing Release keeps its membership
// even after a switch is designated as a spare in a later revision.
const fabricSnapshotSpareIDs = `SELECT member.object_id FROM cmdb.revision_member member
JOIN cmdb.project_ci_assignment assignment ON assignment.tenant_id=member.tenant_id
 AND assignment.assignment_id=member.assignments_ref AND assignment.revision=member.version_number
WHERE member.tenant_id=$1 AND member.revision_id=$2 AND member.section='assignments' AND assignment.assignment_role='spare'`

func (s *Service) FabricSpareCandidates(ctx context.Context, db database.DBTX, p iam.Principal, revision uuid.UUID) ([]k.KickoffFabricSpareCandidate, int, int, error) {
	var confirmed int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM (`+fabricSnapshotSpareIDs+`) spares`, p.TenantID, revision).Scan(&confirmed); err != nil {
		return nil, 0, 0, err
	}
	candidates, total, err := fabricSpareCandidates(ctx, db, p, revision, nil)
	return candidates, total, confirmed, err
}

func fabricSpareCandidates(ctx context.Context, db database.DBTX, p iam.Principal, revision uuid.UUID, ids []uuid.UUID) ([]k.KickoffFabricSpareCandidate, int, error) {
	rows, err := db.Query(ctx, `
WITH spares AS MATERIALIZED (`+fabricSnapshotSpareIDs+`), switches AS MATERIALIZED (
 SELECT v.ci_id,v.display_name,v.fact_state,v.lifecycle_state,v.parent_asset_id,
   coalesce(nullif(v.attributes->>'device_role',''),v.attributes#>>'{reviewed_import,device_role}','') AS role,
   coalesce(nullif(v.attributes#>>'{reviewed_import,engineering,network.site_handoffs}',''),'[]')<>'[]' AS has_site_handoff
 FROM cmdb.revision_member rm JOIN cmdb.asset_version v ON v.tenant_id=rm.tenant_id AND v.ci_id=rm.assets_ref AND v.revision=rm.version_number
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='assets' AND v.asset_type='switch'
), candidates AS MATERIALIZED (
 SELECT sw.* FROM switches sw
 WHERE sw.fact_state='planned' AND sw.lifecycle_state IN ('planned','ordered','received','inventoried')
   AND NOT sw.has_site_handoff
   AND sw.parent_asset_id IS NULL AND ($3::uuid[] IS NULL OR sw.ci_id=ANY($3))
   AND sw.ci_id NOT IN (SELECT object_id FROM spares)
   AND NOT EXISTS (SELECT 1 FROM cmdb.network_software_period p WHERE p.tenant_id=$1 AND p.asset_id=sw.ci_id
     AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> now())
), management_ports AS MATERIALIZED (
 SELECT DISTINCT i.owner_asset_id,i.port_id
 FROM cmdb.revision_member rm JOIN cmdb.network_interface_period i ON i.tenant_id=rm.tenant_id AND i.period_id=rm.interfaces_ref
 JOIN candidates sw ON sw.ci_id=i.owner_asset_id
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='interfaces' AND i.fact_state='planned'
   AND i.network_purpose IN ('oob','out_of_band','out_of_band_management')
), links AS (
 SELECT sides.asset,sides.peer,sides.port,cp.fact_state
 FROM cmdb.revision_member rm
 JOIN cmdb.connection_period cp ON cp.tenant_id=rm.tenant_id AND cp.period_id=rm.connections_ref
 JOIN cmdb.physical_connection c ON c.tenant_id=cp.tenant_id AND c.ci_id=cp.connection_id
 CROSS JOIN LATERAL (VALUES
   (cp.owner_asset_a_id,cp.owner_asset_b_id,c.physical_port_a_id),
   (cp.owner_asset_b_id,cp.owner_asset_a_id,c.physical_port_b_id)
 ) sides(asset,peer,port)
 JOIN candidates sw ON sw.ci_id=sides.asset
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='connections'
   AND sides.peer NOT IN (SELECT object_id FROM spares)
), incidence AS (
 SELECT l.asset,count(*) AS links,bool_and(
   l.fact_state='planned' AND mp.port_id IS NOT NULL
   AND replace(lower(btrim(coalesce(peer.role,''))),'-','_') ~ '^(oob(_|$)|out_of_band(_|$)|assembly_management_switch$)'
 ) AS own_management_only
 FROM links l LEFT JOIN switches peer ON peer.ci_id=l.peer
 LEFT JOIN management_ports mp ON mp.owner_asset_id=l.asset AND mp.port_id=l.port
 GROUP BY l.asset
)
SELECT sw.ci_id,sw.display_name,sw.role,coalesce(model.model_name,''),coalesce(i.links,0),count(*) OVER()
FROM candidates sw LEFT JOIN incidence i ON i.asset=sw.ci_id
LEFT JOIN cmdb.revision_member bm ON bm.tenant_id=$1 AND bm.revision_id=$2 AND bm.section='bindings' AND bm.object_id=sw.ci_id
LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=bm.tenant_id AND mb.period_id=bm.bindings_ref
LEFT JOIN cmdb.model_revision mr ON mr.model_revision_id=mb.model_revision_id
LEFT JOIN cmdb.product_model model ON model.model_id=mr.model_id
WHERE i.asset IS NULL OR i.own_management_only AND
 replace(lower(btrim(sw.role)),'-','_') !~ '^(oob(_|$)|out_of_band(_|$)|assembly_management_switch$)'
ORDER BY sw.display_name,sw.ci_id LIMIT 200`, p.TenantID, revision, ids)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []k.KickoffFabricSpareCandidate{}
	var total int
	for rows.Next() {
		var candidate k.KickoffFabricSpareCandidate
		if err = rows.Scan(&candidate.AssetId, &candidate.DisplayName, &candidate.DeviceRole, &candidate.ModelName, &candidate.ManagementConnections, &total); err != nil {
			return nil, 0, err
		}
		out = append(out, candidate)
	}
	return out, total, rows.Err()
}

func (s *Service) CaptureFabricSpares(ctx context.Context, tx pgx.Tx, p iam.Principal, project uuid.UUID, dep *uuid.UUID, revision uuid.UUID, ids []uuid.UUID) (uuid.UUID, error) {
	r := importContext(ctx, &p)
	base, err := s.revisionAccess(r, tx, revision, true)
	if err != nil {
		return uuid.Nil, err
	}
	if base.ProjectId != project || !sameID(base.DeploymentId, dep) {
		return uuid.Nil, iam.Missing
	}
	candidates, _, err := fabricSpareCandidates(ctx, tx, p, revision, ids)
	if err != nil {
		return uuid.Nil, err
	}
	if len(candidates) != len(ids) {
		return uuid.Nil, failure(422, "FABRIC_SPARE_NOT_ELIGIBLE", "所选设备中存在已承担业务端接或已变更的交换机，请重新计算并核对。")
	}
	var effective time.Time
	if err = tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&effective); err != nil {
		return uuid.Nil, err
	}
	type changedAsset struct {
		id       uuid.UUID
		revision int64
	}
	rows, err := tx.Query(ctx, `
UPDATE cmdb.ci ci SET revision=ci.revision+1,updated_at=$3
FROM cmdb.asset a
WHERE ci.tenant_id=$1 AND ci.ci_id=ANY($2) AND a.tenant_id=ci.tenant_id AND a.ci_id=ci.ci_id
  AND ci.lifecycle_state IN ('planned','ordered','received','inventoried') AND a.fact_state='planned'
  AND NOT EXISTS (SELECT 1 FROM cmdb.network_software_period p WHERE p.tenant_id=ci.tenant_id AND p.asset_id=ci.ci_id
    AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> $3::timestamptz)
RETURNING ci.ci_id,ci.revision`, p.TenantID, ids, effective)
	if err != nil {
		return uuid.Nil, err
	}
	changed, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (changedAsset, error) {
		var asset changedAsset
		err := row.Scan(&asset.id, &asset.revision)
		return asset, err
	})
	if err != nil {
		return uuid.Nil, err
	}
	if len(changed) != len(ids) {
		return uuid.Nil, failure(409, "FABRIC_SPARE_CHANGED", "所选交换机已进入实施或资产状态已变化，请重新核对。")
	}

	// 关闭原工程归属的有效区间，并保留当时已捕获的记录版本。
	tag, err := tx.Exec(ctx, `
WITH closed AS (
 UPDATE cmdb.project_ci_assignment SET recorded_to=$5
 WHERE tenant_id=$1 AND project_id=$2 AND ($3::uuid IS NULL OR deployment_id=$3)
   AND ci_id=ANY($4) AND assignment_role='engineering' AND recorded_to IS NULL
   AND valid_from<$5 AND tstzrange(valid_from,valid_to,'[)') @> $5::timestamptz
 RETURNING *
), history AS (
 INSERT INTO cmdb.project_ci_assignment(assignment_id,revision,tenant_id,ci_id,project_id,deployment_id,assignment_role,reason,valid_from,valid_to,recorded_from)
 SELECT assignment_id,revision+1,tenant_id,ci_id,project_id,deployment_id,assignment_role,reason,valid_from,$5,$5 FROM closed
)
INSERT INTO cmdb.project_ci_assignment(assignment_id,tenant_id,ci_id,project_id,deployment_id,assignment_role,reason,valid_from,valid_to,recorded_from)
SELECT gen_random_uuid(),tenant_id,ci_id,project_id,deployment_id,'spare','Kickoff confirmed project spare',$5,valid_to,$5 FROM closed`, p.TenantID, project, dep, ids, effective)
	if err != nil {
		return uuid.Nil, err
	}
	if tag.RowsAffected() != int64(len(ids)) {
		return uuid.Nil, failure(409, "FABRIC_SPARE_CHANGED", "项目归属已更新，请重新计算。")
	}
	for _, asset := range changed {
		if err = s.change(r, tx, asset.id, asset.revision, "ProjectSpareConfirmed", []string{"project_assignments"}); err != nil {
			return uuid.Nil, err
		}
	}

	members, err := tx.Query(ctx, `SELECT object_id FROM cmdb.revision_member WHERE tenant_id=$1 AND revision_id=$2 AND section='assets'`, p.TenantID, revision)
	if err != nil {
		return uuid.Nil, err
	}
	assetIDs, err := pgx.CollectRows(members, pgx.RowTo[uuid.UUID])
	if err != nil {
		return uuid.Nil, err
	}
	return s.CaptureKickoffInput(ctx, tx, p, c.CmdbRevisionCreate{
		ProjectId: project, DeploymentId: dep, AssetIds: &assetIDs, ValidAt: effective,
		SourceRevisionIds: append(slices.Clone(base.SourceRevisionIds), revision.String()),
	})
}
