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
		out = append(out, k.KickoffRuleResult{ResultId: uuid.NewSHA1(revision, []byte(id.String()+code)), RuleId: code, RuleRevision: "topology-preparation-v2", EntityRef: id.String(), FieldPath: field, Status: "unknown", Severity: severity, Message: message, EvidenceRefs: []uuid.UUID{}, ConflictRefs: []uuid.UUID{}, BlocksScenarios: blocks})
	}
	if len(targets) == 0 {
		add(revision, "asset_ids", "EMPTY_SCOPE", "Select project assets for topology preparation", true)
		return out, nil
	}
	rows, e := s.IAM.Pool.Query(ctx, topologyCTE+` SELECT a.ci_id,a.asset_type,a.role,a.model_revision_id,p.placement_id,
 (SELECT count(*) FROM ports WHERE owner_asset_id=a.ci_id),
 (SELECT count(*) FROM ports WHERE owner_asset_id=a.ci_id AND (body->>'port_kind'='unknown' OR body->'supported_speed_bps'='[]'::jsonb)),
 (SELECT rack_height_u IS NOT NULL FROM cmdb.infrastructure_profile WHERE model_revision_id=a.model_revision_id)
 FROM assets a LEFT JOIN placements p ON p.asset_id=a.ci_id WHERE a.ci_id=ANY($6::uuid[]) ORDER BY a.ci_id`, p.TenantID, revision, "planned", uuid.Nil, "", targets)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		var kind, role string
		var model, placement *uuid.UUID
		var count, unknownSpecs int
		var geometry *bool
		if e = rows.Scan(&id, &kind, &role, &model, &placement, &count, &unknownSpecs, &geometry); e != nil {
			return nil, e
		}
		seen[id] = true
		if model == nil {
			add(id, "model_revision_id", "MODEL_REQUIRED", "Optional model enrichment: reuse catalog specifications when available; missing catalog models do not block adoption", false)
		}
		if (wanted["rack_detail"] || wanted["global"]) && kind != "rack" && placement == nil {
			add(id, "placement", "PLACEMENT_REQUIRED", "Rack and U position are not recorded", true)
		}
		if wanted["rack_detail"] && kind == "rack" && (geometry == nil || !*geometry) {
			add(id, "model.specification.infrastructure.rack_height_u", "RACK_GEOMETRY_REQUIRED", "Rack geometry must come from a reviewed model configuration", true)
		}
		if wanted["network_architecture"] && kind == "switch" && role == "" {
			add(id, "device_role", "NETWORK_ROLE_UNKNOWN", "Network role is unknown; retain this device in the unclassified group", false)
		}
		if unknownSpecs > 0 && (wanted["physical_cabling"] || wanted["link_tracing"] || wanted["network_architecture"]) {
			add(id, "ports.specification", "PORT_SPECIFICATIONS_UNKNOWN", "Source endpoints and planned connections are recorded; port technology or supported capabilities remain unknown", false)
		}
		if (wanted["physical_cabling"] || wanted["link_tracing"]) && (kind == "switch" || kind == "server") && count == 0 {
			add(id, "ports", "PORTS_REQUIRED", "No physical ports are recorded; expected templates are shown separately", true)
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
