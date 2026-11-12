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
		out = append(out, k.KickoffRuleResult{ResultId: uuid.NewSHA1(revision, []byte(id.String()+code)), RuleId: code, RuleRevision: "topology-preparation-v4", EntityRef: id.String(), FieldPath: field, Status: "unknown", Severity: severity, Message: message, EvidenceRefs: []uuid.UUID{}, ConflictRefs: []uuid.UUID{}, BlocksScenarios: blocks})
	}
	if len(targets) == 0 {
		add(revision, "asset_ids", "EMPTY_SCOPE", "Select project assets for topology preparation", true)
		return out, nil
	}
	rows, e := s.IAM.Pool.Query(ctx, topologyCTE+`, port_counts AS (
 SELECT p.owner_asset_id,count(*) total
 FROM members r JOIN cmdb.network_port_period p ON p.tenant_id=r.tenant_id AND p.period_id=r.ports_ref
 WHERE r.section='ports' AND p.fact_state=$3 GROUP BY p.owner_asset_id
) SELECT a.ci_id,a.asset_type,a.role,a.model_revision_id,p.placement_id,
 coalesce(pc.total,0),
 (SELECT rack_height_u IS NOT NULL FROM cmdb.infrastructure_profile WHERE model_revision_id=a.model_revision_id)
 FROM assets a LEFT JOIN placements p ON p.asset_id=a.ci_id LEFT JOIN port_counts pc ON pc.owner_asset_id=a.ci_id WHERE a.ci_id=ANY($6::uuid[]) ORDER BY a.ci_id`, p.TenantID, revision, "planned", uuid.Nil, "", targets)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		var kind, role string
		var model, placement *uuid.UUID
		var count int
		var geometry *bool
		if e = rows.Scan(&id, &kind, &role, &model, &placement, &count, &geometry); e != nil {
			return nil, e
		}
		seen[id] = true
		appendTopologyPreparationGaps(id, kind, role, model, placement, count, geometry, wanted, add)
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
// The placement identity alone establishes rack location; Pod ancestry is separate.
func appendTopologyPreparationGaps(id uuid.UUID, kind, role string, model, placement *uuid.UUID, count int, geometry *bool, wanted map[string]bool, add func(uuid.UUID, string, string, string, bool)) {
	// Cable inventory is consumed by connection edges, not device placement/model gates.
	if kind == "cable" {
		return
	}
	if wanted["rack_detail"] && kind == "rack" && model == nil {
		add(id, "model_revision_id", "MODEL_REQUIRED", "R01: associate a reviewed rack model for an exact elevation; the rack directory and other planning views remain available", false)
	}
	if (wanted["rack_detail"] || wanted["global"]) && kind != "rack" && placement == nil {
		add(id, "placement", "PLACEMENT_REQUIRED", "G02/R02: no planned rack placement is recorded; retain the device in the unplaced directory", false)
	}
	if wanted["rack_detail"] && kind == "rack" && model != nil && (geometry == nil || !*geometry) {
		add(id, "model.specification.infrastructure.rack_height_u", "RACK_GEOMETRY_REQUIRED", "R01/R04: rack height is unavailable in the bound model; exact elevation and capacity remain unavailable, other planning views remain available", false)
	}
	if wanted["network_architecture"] && kind == "switch" && role == "" {
		add(id, "device_role", "NETWORK_ROLE_UNKNOWN", "Network role is unknown; retain this device in the unclassified group", false)
	}
	// C07: 型号能力保持 expected；端口技术/速率及模板到实例映射由实施证据补充，
	// 不作为规划拓扑的人工补录差额。已有来源字段与端接完整性仍按原规则保留。
	if (wanted["physical_cabling"] || wanted["link_tracing"]) && (kind == "switch" || kind == "server") && count == 0 {
		add(id, "ports", "PORTS_REQUIRED", "No physical ports are recorded; expected templates are shown separately", true)
	}
}
