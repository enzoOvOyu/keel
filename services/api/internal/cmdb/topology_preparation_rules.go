package cmdb

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
)

// Preparation reads the captured member versions; later observations remain
// outside the requirements of a planned topology.
func (s *Service) CheckTopologyPreparation(ctx context.Context, p iam.Principal, revision uuid.UUID, targets []uuid.UUID, views []string) ([]k.KickoffRuleResult, error) {
	if _, e := s.ReadRevision(ctx, p, revision); e != nil {
		return nil, e
	}
	wanted := map[string]bool{}
	for _, v := range views {
		wanted[v] = true
	}
	out := []k.KickoffRuleResult{}
	add := func(id uuid.UUID, field, code, message string, block bool) {
		severity := k.KickoffRuleResultSeverity("warning")
		blocks := []k.KickoffScenarioKey{}
		if block {
			severity = "error"
			blocks = append(blocks, "topology")
		}
		out = append(out, k.KickoffRuleResult{ResultId: uuid.NewSHA1(revision, []byte(id.String()+code)), RuleId: code, RuleRevision: "topology-preparation-v7", EntityRef: id.String(), FieldPath: field, Status: "unknown", Severity: severity, Message: message, EvidenceRefs: []uuid.UUID{}, ConflictRefs: []uuid.UUID{}, BlocksScenarios: blocks})
	}
	if len(targets) == 0 {
		add(revision, "asset_ids", "EMPTY_SCOPE", "Select project assets for topology preparation", true)
		return out, nil
	}
	// 与冻结机柜消费相同：优先使用落位捕获的几何，不用新绑定覆盖历史安装。
	rows, e := s.IAM.Pool.Query(ctx, topologyCTE+`, rack_sources AS (
 SELECT p.*,coalesce(p.rack_height_u,h.rack_height_u) source_height
 FROM placements p LEFT JOIN cmdb.infrastructure_profile h ON h.model_revision_id=p.rack_model_revision_id AND h.category='rack'
), rack_geometry AS (
 SELECT a.ci_id,
 CASE WHEN count(p.placement_id)=0 OR (count(p.source_height)=0 AND count(p.rack_model_revision_id)=0) THEN ip.rack_height_u
 WHEN count(DISTINCT p.source_height)=1 THEN min(p.source_height) END height,
 count(DISTINCT p.source_height)>1 OR count(DISTINCT p.rack_model_revision_id)>1 OR
 coalesce(bool_or(p.rack_model_revision_id<>a.model_revision_id),false) conflict
 FROM assets a LEFT JOIN cmdb.infrastructure_profile ip ON ip.model_revision_id=a.model_revision_id AND ip.category='rack'
 LEFT JOIN rack_sources p ON p.rack_id=a.ci_id WHERE a.asset_type='rack'
 GROUP BY a.ci_id,a.model_revision_id,ip.rack_height_u
), rack_scale_racks AS (
 SELECT DISTINCT loc.rack_id
 FROM assets a JOIN cmdb.infrastructure_profile ip ON ip.model_revision_id=a.model_revision_id
 JOIN asset_locations loc ON loc.asset_id=a.ci_id
 WHERE a.asset_type='rack_scale_system' AND a.fact_state='planned' AND ip.compute_platform IN ('gb200','gb300') AND loc.rack_id IS NOT NULL
),
spares AS (
 SELECT DISTINCT a.ci_id FROM members m JOIN cmdb.project_ci_assignment a
 ON a.tenant_id=m.tenant_id AND a.assignment_id=m.assignments_ref AND a.revision=m.version_number
 WHERE m.section='assignments' AND a.assignment_role='spare'
), targets AS (
 SELECT a.ci_id,a.asset_type,a.source_role role,a.model_revision_id,a.parent_asset_id FROM assets a WHERE a.ci_id=ANY($6::uuid[])
 UNION ALL
 SELECT v.ci_id,v.asset_type,''::text,NULL::uuid,NULL::uuid FROM members m JOIN cmdb.asset_version v
 ON v.tenant_id=m.tenant_id AND v.ci_id=m.assets_ref AND v.revision=m.version_number
 WHERE m.section='assets' AND v.asset_type='cable' AND v.ci_id=ANY($6::uuid[])
) SELECT a.ci_id,a.asset_type,a.role,a.model_revision_id,loc.placement_id,loc.rack_id,g.height IS NOT NULL,coalesce(g.conflict,false),a.parent_asset_id,nv.rack_id IS NOT NULL,spares.ci_id IS NOT NULL
 FROM targets a LEFT JOIN asset_locations loc ON loc.asset_id=a.ci_id LEFT JOIN rack_geometry g ON g.ci_id=a.ci_id
 LEFT JOIN rack_scale_racks nv ON nv.rack_id=a.ci_id LEFT JOIN spares ON spares.ci_id=a.ci_id ORDER BY a.ci_id`, p.TenantID, revision, "planned", uuid.Nil, "", targets)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		var kind, role string
		var model, placement, rack, parent *uuid.UUID
		var geometry *bool
		var geometryConflict, rackScale, spare bool
		if e = rows.Scan(&id, &kind, &role, &model, &placement, &rack, &geometry, &geometryConflict, &parent, &rackScale, &spare); e != nil {
			return nil, e
		}
		seen[id] = true
		// 规划备件仅登记库存，拓扑准备不要求为它分配 U 位或网络角色。
		if spare {
			continue
		}
		appendTopologyPreparationGaps(id, kind, role, model, placement, rack, parent, geometry, rackScale, wanted, add)
		if wanted["rack_detail"] && kind == "rack" && !rackScale && geometryConflict {
			add(id, "placement.rack_model_revision_id", "RACK_GEOMETRY_CONFLICT", "Captured placements and the rack binding have different geometry versions; review the existing placement geometry without replacing it", false)
		}
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	for _, id := range targets {
		if !seen[id] {
			add(id, "asset_ids", "REVISION_MEMBER_MISSING", "Asset is absent from this authorized fixed revision", true)
		}
	}
	return out, nil
}

// Only missing facts for the requested planning display become user tasks.
// A captured rack reference is sufficient for grouping. Formal occupancy belongs to the rack detail.
func appendTopologyPreparationGaps(id uuid.UUID, kind, role string, model, placement, rack, assemblyParent *uuid.UUID, geometry *bool, rackScale bool, wanted map[string]bool, add func(uuid.UUID, string, string, string, bool)) {
	// Cable inventory is consumed by connection edges, not device placement/model gates.
	if kind == "cable" {
		return
	}
	// NVL72 uses the captured system model for the cabinet and leaves unknown
	// internal geometry to the assembly view.
	if wanted["rack_detail"] && kind == "rack" && !rackScale && model == nil && (geometry == nil || !*geometry) {
		add(id, "model_revision_id", "MODEL_REQUIRED", "R01: associate a reviewed rack model for an exact elevation; the rack directory and other planning views remain available", false)
	}
	if kind != "rack" && kind != "rack_scale_system" && placement == nil && assemblyParent == nil && (wanted["rack_detail"] || (wanted["global"] && rack == nil)) {
		field := "placement"
		if rack != nil {
			field = "placement.occupancy"
		}
		add(id, field, "PLACEMENT_REQUIRED", "Confirm planned placement using recorded rack and U positions, and complete the remaining values", false)
	}
	if wanted["rack_detail"] && kind == "rack" && !rackScale && model != nil && (geometry == nil || !*geometry) {
		add(id, "model.specification.infrastructure.rack_height_u", "RACK_GEOMETRY_REQUIRED", "R01/R04: rack height is unavailable in the bound model; exact elevation and capacity remain unavailable, other planning views remain available", false)
	}
	if wanted["network_architecture"] && kind == "switch" && role == "" {
		add(id, "device_role", "NETWORK_ROLE_UNKNOWN", "Network role is unknown; retain this device in the unclassified group", false)
	}
	// 零端口不代表资料漏项；只有已确认来源中明确存在、快照中缺失的端点才由差额比较生成任务。
}
