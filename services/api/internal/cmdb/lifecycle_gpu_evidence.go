package cmdb

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/lifecycle/evidence"
	"keel/services/api/internal/platform/database"
)

func lifecycleGPUScope(out *evidence.Snapshot, components []lifecycleComponent) ([]uuid.UUID, map[uuid.UUID]uuid.UUID) {
	out.Coverage["gpu"] = evidence.Coverage{State: "present", Reason: "Only captured physical GPU identities, MIG generations and typed hardware relations are compared."}
	gpus := map[uuid.UUID]uuid.UUID{}
	var ids []uuid.UUID
	for _, part := range components {
		if part.kind == "gpu" {
			ids = append(ids, part.id)
			gpus[part.id] = part.asset
		}
	}
	if len(ids) == 0 {
		out.Coverage["gpu"] = evidence.Coverage{State: "not_observed", Reason: "No physical GPU was recorded within the selected scope."}
	}
	return ids, gpus
}

func readLifecycleGPU(ctx context.Context, db database.DBTX, out *evidence.Snapshot, assets map[uuid.UUID]lifecycleAsset, components []lifecycleComponent, tenant, revision uuid.UUID) error {
	ids, gpus := lifecycleGPUScope(out, components)
	if len(ids) == 0 {
		return nil
	}
	if err := readLifecycleGPUIdentities(ctx, db, out, assets, gpus, lifecycleGPUIdentitySQL, tenant, revision, ids); err != nil {
		return err
	}
	return readLifecycleGPURelations(ctx, db, out, assets, gpus, lifecycleGPURelationSQL, tenant, revision, ids)
}

const lifecycleGPUIdentitySQL = `
SELECT x.ci_id,x.external_ref_id,x.identifier_type,x.normalized_value,x.scope_ci_id,x.generation,x.provider,x.provider_instance,
 x.source_revision,x.evidence_ref,x.last_seen_at,x.recorded_from,NULL::jsonb
FROM cmdb.revision_member rm
JOIN cmdb.external_ref x ON x.tenant_id=rm.tenant_id AND x.external_ref_id=rm.external_refs_ref
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='external_refs' AND x.ci_id=ANY($3)
 AND x.verification_state='verified' AND x.identifier_type IN('gpu_uuid','pci_bdf','dcgm_entity_id')
UNION ALL
SELECT mig.parent_gpu_ci_id,mig.ci_id,'mig_'||mig.entity_family,mig.profile,mig.ci_id,mig.generation,
 'cmdb',NULL,NULL,NULL,p.valid_from,p.recorded_from,p.provenance
FROM cmdb.revision_member rm
JOIN cmdb.mig_resource_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.mig_resources_ref
JOIN cmdb.mig_resource mig ON mig.tenant_id=p.tenant_id AND mig.ci_id=p.ci_id
JOIN cmdb.revision_member cfg ON cfg.tenant_id=rm.tenant_id AND cfg.revision_id=rm.revision_id AND cfg.section='mig_configurations' AND cfg.object_id=mig.parent_gpu_ci_id
JOIN cmdb.mig_configuration_period g ON g.tenant_id=cfg.tenant_id AND g.period_id=cfg.mig_configurations_ref AND g.generation=mig.generation
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='mig_resources' AND mig.parent_gpu_ci_id=ANY($3)
ORDER BY 1,3,2`

func readLifecycleGPUIdentities(ctx context.Context, db database.DBTX, out *evidence.Snapshot, assets map[uuid.UUID]lifecycleAsset, gpus map[uuid.UUID]uuid.UUID, query string, args ...any) error {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, rowID uuid.UUID
		var scopeID, evidenceID *uuid.UUID
		var kind, value, provider string
		var generation, instance, revision *string
		var observed, received time.Time
		var raw []byte
		if err := rows.Scan(&id, &rowID, &kind, &value, &scopeID, &generation, &provider, &instance,
			&revision, &evidenceID, &observed, &received, &raw); err != nil {
			return err
		}
		subject := assets[gpus[id]].subject()
		subject.ComponentID = &id
		key := id.String() + ":" + kind
		evidenceValue := evidence.Value{Text: &value}
		ref := evidence.Reference{System: provider, Kind: "external_identity", ID: rowID,
			Provider: provider, ObservedAt: &observed, ReceivedAt: &received}
		if evidenceID != nil {
			ref.EvidenceRef = evidenceID.String()
		}
		if revision != nil {
			ref.SourceRevision = *revision
		}
		if kind != "gpu_uuid" {
			if scopeID != nil {
				key += ":" + scopeID.String()
			}
			if instance != nil {
				key += ":" + *instance
			}
			if generation != nil {
				key += ":" + *generation
			}
		}
		refs := []evidence.Reference{ref}
		if raw != nil {
			var provenance []c.CmdbProvenanceRef
			if err := json.Unmarshal(raw, &provenance); err != nil {
				return err
			}
			subject.ComponentID = &rowID
			refs = lifecycleRefs(out.Source, "mig_resource", rowID, provenance)
		}
		out.Records = append(out.Records, lifecycleRecord("gpu.identity", key, subject, evidenceValue, refs))
	}
	return rows.Err()
}

const lifecycleGPURelationSQL = `
SELECT p.relationship_id,p.from_ci_id,p.to_ci_id,p.relation_type,p.technology,p.direction,p.bandwidth_bps,p.provenance
FROM cmdb.revision_member rm
JOIN cmdb.hardware_relation_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.hardware_relations_ref
WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='hardware_relations' AND (p.from_ci_id=ANY($3) OR p.to_ci_id=ANY($3))
ORDER BY p.relationship_id`

func readLifecycleGPURelations(ctx context.Context, db database.DBTX, out *evidence.Snapshot, assets map[uuid.UUID]lifecycleAsset, gpus map[uuid.UUID]uuid.UUID, query string, args ...any) error {
	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, from, to uuid.UUID
		var relation, technology, direction string
		var bandwidth *int64
		var raw []byte
		if err := rows.Scan(&id, &from, &to, &relation, &technology, &direction, &bandwidth, &raw); err != nil {
			return err
		}
		var provenance []c.CmdbProvenanceRef
		if err := json.Unmarshal(raw, &provenance); err != nil {
			return err
		}
		gpu := from
		if _, present := gpus[gpu]; !present {
			gpu = to
		}
		subject := assets[gpus[gpu]].subject()
		subject.ComponentID, subject.RelationshipID = &gpu, &id
		value := evidence.Value{Text: &relation, IDs: []uuid.UUID{from, to}, Items: []string{technology, direction}}
		if bandwidth != nil {
			value.Number, value.Unit = lifecycleValue(float64(*bandwidth)), "bps"
		}
		key := id.String()
		if relation == "pcie_parent" {
			key = from.String() + ":pcie_parent"
		}
		out.Records = append(out.Records, lifecycleRecord("gpu.topology", key, subject, value, lifecycleRefs(out.Source, "hardware_relation", id, provenance)))
	}
	return rows.Err()
}
