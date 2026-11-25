package cmdb

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

func (s *Service) readLifecycleAsOf(ctx context.Context, actor iam.Principal, req evidence.Request) (evidence.Snapshot, error) {
	out := evidence.Snapshot{Coverage: map[string]evidence.Coverage{}, Records: []evidence.Record{}}
	valid, known := lifecycleAt(req.Baseline.ValidAt), lifecycleAt(req.Baseline.KnownAt)
	if valid.IsZero() || known.IsZero() {
		return out, iam.Invalid
	}
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &actor, *actor.ProjectID, actor.DeploymentID, "cmdb.assets.read", false); err != nil {
		return out, err
	}
	if req.Baseline.ID != uuid.Nil {
		return out, iam.Invalid
	}
	tx, err := s.IAM.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	r := importContext(ctx, &actor)
	access, err := s.scopeWithDB(r, tx, "cmdb.assets.read")
	if err != nil {
		return out, err
	}
	if req.Scope.RackID != nil {
		if _, err := s.authorize(r, tx, *req.Scope.RackID, "cmdb.assets.read"); err != nil {
			return out, err
		}
	}
	inputKey := revisionHash([]any{actor.TenantID, actor.ProjectID, actor.DeploymentID, valid, known})
	out.Source = evidence.Source{
		Kind: "as_of", ID: uuid.NewSHA1(*actor.ProjectID, []byte(inputKey)), ValidAt: &valid, KnownAt: &known,
		CapturedAt: known, Label: valid.Format(time.RFC3339) + " / " + known.Format(time.RFC3339),
	}
	const query = `
WITH assigned AS MATERIALIZED (
 SELECT DISTINCT a.ci_id FROM cmdb.project_ci_assignment a
 WHERE a.tenant_id=$1 AND a.project_id=$8 AND ($9::uuid IS NULL OR a.deployment_id=$9)
 AND tstzrange(a.valid_from,a.valid_to,'[)') @> $6::timestamptz
 AND tstzrange(a.recorded_from,a.recorded_to,'[)') @> $7::timestamptz
)
SELECT v.ci_id,v.display_name,v.asset_type,v.fact_state,v.lifecycle_state,
 coalesce(nullif(v.attributes->>'device_role',''),nullif(v.attributes#>>'{reviewed_import,engineering,device.role}','')),
 mb.model_revision_id,v.provenance
FROM assigned a JOIN cmdb.ci c ON c.tenant_id=$1 AND c.ci_id=a.ci_id
JOIN LATERAL(
 SELECT * FROM cmdb.asset_version v WHERE v.tenant_id=c.tenant_id AND v.ci_id=c.ci_id
 AND v.updated_at<=$7 AND v.created_at<=$6 ORDER BY v.revision DESC LIMIT 1
) v ON true
LEFT JOIN cmdb.model_binding_period mb ON mb.tenant_id=c.tenant_id AND mb.asset_id=c.ci_id
 AND tstzrange(mb.valid_from,mb.valid_to,'[)') @> $6::timestamptz
 AND tstzrange(mb.recorded_from,mb.recorded_to,'[)') @> $7::timestamptz
WHERE ` + directVisibleCI + ` AND v.asset_type<>'cable'
 AND (coalesce(cardinality($10::uuid[]),0)=0 OR a.ci_id=ANY($10))
 AND (coalesce(cardinality($11::text[]),0)=0 OR v.asset_type=ANY($11))
 AND ($12::uuid IS NULL OR (v.ci_id=$12 OR v.parent_asset_id=$12 OR EXISTS(
  SELECT 1 FROM cmdb.rack_placement_period p WHERE p.tenant_id=$1 AND p.rack_id=$12 AND (p.asset_id=c.ci_id OR p.asset_id=v.parent_asset_id)
  AND tstzrange(p.valid_from,p.valid_to,'[)') @> $6::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $7::timestamptz)))
 AND (coalesce(cardinality($13::uuid[]),0)=0 OR EXISTS(
  SELECT 1 FROM cmdb.hardware_component_period p WHERE p.tenant_id=$1 AND p.root_asset_id=c.ci_id AND p.ci_id=ANY($13)
  AND tstzrange(p.valid_from,p.valid_to,'[)') @> $6::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $7::timestamptz))
ORDER BY c.ci_id`
	rows, err := tx.Query(ctx, query, access.Tenant, access.Actor, access.TenantGrant, access.Grants, access.Pending,
		valid, known, actor.ProjectID, actor.DeploymentID, req.Scope.AssetIDs, req.Scope.AssetTypes, req.Scope.RackID, req.Scope.ComponentIDs)
	if err != nil {
		return out, err
	}
	assets, err := pgx.CollectRows(rows, scanLifecycleAsset)
	if err != nil {
		return out, err
	}
	if lifecycleWant(req, "inventory") && req.Baseline.Layer != "planned" && req.Baseline.Layer != "expected" {
		if err := readLifecyclePresence(ctx, tx, uuid.Nil, access.Tenant, *actor.ProjectID, actor.DeploymentID, assets, valid, known); err != nil {
			return out, err
		}
	}
	lifecycleAssetRecords(&out, req, assets)
	ids, index := lifecycleAssetIndex(assets)
	out.AssetIDs = ids
	historicalScope := func(selected []uuid.UUID) []any {
		return []any{access.Tenant, access.Actor, access.TenantGrant, access.Grants, access.Pending, selected, valid, known, actor.ProjectID, actor.DeploymentID}
	}
	if lifecycleWant(req, "hardware") || lifecycleWant(req, "gpu") {
		if req.Baseline.Layer == "expected" || req.Baseline.Layer == "planned" {
			for _, domain := range []string{"hardware", "gpu"} {
				if lifecycleWant(req, domain) {
					out.Coverage[domain] = evidence.Coverage{State: "source_unavailable", Reason: "Use a fixed CMDB revision to read captured model expectations for a historical baseline."}
				}
			}
		} else {
			const components = `
SELECT p.root_asset_id,p.ci_id,p.period_id,h.component_type,p.model_revision_id,hs.slot_name,1,p.provenance
FROM cmdb.hardware_component_period p
JOIN cmdb.hardware_component h ON h.tenant_id=p.tenant_id AND h.ci_id=p.ci_id
LEFT JOIN cmdb.hardware_slot hs ON hs.tenant_id=p.tenant_id AND hs.ci_id=p.slot_id AND hs.parent_ci_id=p.root_asset_id AND hs.created_at<=$3 AND hs.created_at<=$4
WHERE p.tenant_id=$1 AND p.root_asset_id=ANY($2)
 AND (coalesce(cardinality($5::uuid[]),0)=0 OR p.ci_id=ANY($5))` + revisionTime + ` ORDER BY p.root_asset_id,h.component_type,p.ci_id`
			parts, err := queryLifecycleComponents(ctx, tx, components, access.Tenant, ids, valid, known, req.Scope.ComponentIDs)
			if err != nil {
				return out, err
			}
			if lifecycleWant(req, "hardware") {
				appendLifecycleComponents(&out, index, parts, false)
				out.Coverage["hardware"] = evidence.Coverage{State: "present", Reason: "Physical component records effective and known at the selected times."}
			}
			if lifecycleWant(req, "gpu") {
				gpuIDs, gpus := lifecycleGPUScope(&out, parts)
				if len(gpuIDs) > 0 {
					if err := readLifecycleGPUIdentities(ctx, tx, &out, index, gpus, lifecycleHistoricalGPUIdentitySQL, access.Tenant, gpuIDs, valid, known); err != nil {
						return out, err
					}
					if err := readLifecycleGPURelations(ctx, tx, &out, index, gpus, lifecycleHistoricalGPURelationSQL, historicalScope(gpuIDs)...); err != nil {
						return out, err
					}
				}
			}
		}
	}
	if lifecycleWant(req, "placement") {
		const placements = `
SELECT p.asset_id,p.rack_id,p.placement_id,p.fact_state,p.u_start::double precision,p.u_height::double precision,p.mounting_face,p.provenance
FROM cmdb.rack_placement_period p
JOIN cmdb.ci c ON c.tenant_id=p.tenant_id AND c.ci_id=p.rack_id
WHERE p.tenant_id=$1 AND p.asset_id=ANY($6)
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $7::timestamptz
 AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $8::timestamptz AND ` + directVisibleCI +
			` ORDER BY p.asset_id,p.fact_state,p.placement_id`
		if err := queryLifecyclePlacement(ctx, tx, &out, req, index, placements, access.Tenant, access.Actor,
			access.TenantGrant, access.Grants, access.Pending, ids, valid, known); err != nil {
			return out, err
		}
		out.Coverage["placement"] = evidence.Coverage{State: "present", Reason: "Only scoped placements effective and known at the selected times."}
	}
	if lifecycleWant(req, "connectivity") {
		args := historicalScope(ids)
		if err := queryLifecycleConnections(ctx, tx, &out, req, index, lifecycleHistoricalConnectionSQL, args...); err != nil {
			return out, err
		}
		switch req.Baseline.Layer {
		case "observed", "recorded", "":
			if err := readLifecycleLLDP(ctx, tx, &out, index, lifecycleHistoricalLLDPSQL, args...); err != nil {
				return out, err
			}
		}
		out.Coverage["connectivity"] = evidence.Coverage{State: "present", Reason: "Authorized physical connections and LLDP observations effective and known at both selected times."}
	}
	if lifecycleWant(req, "ipam") {
		if err := queryLifecycleAddressing(ctx, tx, &out, index, lifecycleHistoricalAddressingSQL, access.Tenant, ids, valid, known); err != nil {
			return out, err
		}
	}
	if lifecycleWant(req, "evidence") {
		out.Coverage["evidence"] = evidence.Coverage{State: "present", Reason: "Computed from canonical version and period records valid and known at the specified time."}
	}
	sortLifecycleRecords(out.Records)
	out.Source.Hash = revisionHash([]any{inputKey, out.Coverage, out.Records})
	return out, tx.Commit(ctx)
}
