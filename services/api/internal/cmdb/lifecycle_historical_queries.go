package cmdb

// 当前授权和历史项目归属都必须成立，历史关系的对端不能借本端权限泄漏。
const lifecycleHistoricalMembers = `
WITH authorized_members AS MATERIALIZED (
 SELECT DISTINCT p.ci_id FROM cmdb.project_ci_assignment p
 JOIN cmdb.ci c ON c.tenant_id=p.tenant_id AND c.ci_id=p.ci_id
 WHERE p.tenant_id=$1 AND p.project_id=$9 AND ($10::uuid IS NULL OR p.deployment_id=$10)
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $7::timestamptz
 AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $8::timestamptz
 AND ` + directVisibleCI + `
)
`

const lifecycleHistoricalTime = `
 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $7::timestamptz
 AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $8::timestamptz`

const lifecycleHistoricalConnectionSQL = lifecycleHistoricalMembers + `
SELECT p.owner_asset_a_id,p.owner_asset_b_id,c.ci_id,c.endpoint_a_id,c.endpoint_b_id,c.cable_id,c.technology,p.fact_state,p.provenance,c.physical_port_a_id,c.physical_port_b_id
FROM cmdb.connection_period p
JOIN cmdb.physical_connection c ON c.tenant_id=p.tenant_id AND c.ci_id=p.connection_id
JOIN authorized_members a ON a.ci_id=p.owner_asset_a_id
JOIN authorized_members b ON b.ci_id=p.owner_asset_b_id
WHERE p.tenant_id=$1 AND (p.owner_asset_a_id=ANY($6) OR p.owner_asset_b_id=ANY($6))
 AND (c.cable_id IS NULL OR c.cable_id IN(SELECT ci_id FROM authorized_members))` + lifecycleHistoricalTime + `
ORDER BY c.ci_id`

const lifecycleHistoricalLLDPSQL = lifecycleHistoricalMembers + `
SELECT lo.owner_asset_id,p.period_id,p.local_port_id,p.remote_port_id,p.provenance
FROM cmdb.network_adjacency_period p
JOIN cmdb.network_port_period lo ON lo.tenant_id=p.tenant_id AND lo.ci_id=p.local_port_id AND lo.fact_state='observed'
 AND tstzrange(lo.valid_from,lo.valid_to,'[)') @> $7::timestamptz
 AND tstzrange(lo.recorded_from,lo.recorded_to,'[)') @> $8::timestamptz
JOIN cmdb.network_port_period re ON re.tenant_id=p.tenant_id AND re.ci_id=p.remote_port_id AND re.fact_state='observed'
 AND tstzrange(re.valid_from,re.valid_to,'[)') @> $7::timestamptz
 AND tstzrange(re.recorded_from,re.recorded_to,'[)') @> $8::timestamptz
JOIN authorized_members a ON a.ci_id=lo.owner_asset_id
JOIN authorized_members b ON b.ci_id=re.owner_asset_id
WHERE p.tenant_id=$1 AND p.protocol='lldp' AND lo.owner_asset_id=ANY($6)` + lifecycleHistoricalTime + `
ORDER BY p.local_port_id,p.remote_port_id,p.period_id`

const lifecycleHistoricalGPUIdentitySQL = `
SELECT x.ci_id,x.external_ref_id,x.identifier_type,x.normalized_value,x.scope_ci_id,x.generation,x.provider,x.provider_instance,
 x.source_revision,x.evidence_ref,x.first_seen_at,x.recorded_from,NULL::jsonb
FROM cmdb.external_ref x
WHERE x.tenant_id=$1 AND x.ci_id=ANY($2)
 AND x.verification_state='verified' AND x.identifier_type IN('gpu_uuid','pci_bdf','dcgm_entity_id')
 AND tstzrange(x.valid_from,x.valid_to,'[)') @> $3::timestamptz
 AND tstzrange(x.recorded_from,x.recorded_to,'[)') @> $4::timestamptz
UNION ALL
SELECT mig.parent_gpu_ci_id,mig.ci_id,'mig_'||mig.entity_family,mig.profile,mig.ci_id,mig.generation,
 'cmdb',NULL,NULL,NULL,p.valid_from,p.recorded_from,p.provenance
FROM cmdb.mig_resource_period p
JOIN cmdb.mig_resource mig ON mig.tenant_id=p.tenant_id AND mig.ci_id=p.ci_id
JOIN cmdb.mig_configuration_period g ON g.tenant_id=p.tenant_id AND g.gpu_id=mig.parent_gpu_ci_id AND g.generation=mig.generation
 AND tstzrange(g.valid_from,g.valid_to,'[)') @> $3::timestamptz
 AND tstzrange(g.recorded_from,g.recorded_to,'[)') @> $4::timestamptz
WHERE p.tenant_id=$1 AND mig.parent_gpu_ci_id=ANY($2)` + revisionTime + `
ORDER BY 1,3,2`

const lifecycleHistoricalGPURelationSQL = lifecycleHistoricalMembers + `
SELECT p.relationship_id,p.from_ci_id,p.to_ci_id,p.relation_type,p.technology,p.direction,p.bandwidth_bps,p.provenance
FROM cmdb.hardware_relation_period p
JOIN cmdb.hardware_component_period f ON f.tenant_id=p.tenant_id AND f.ci_id=p.from_ci_id
 AND tstzrange(f.valid_from,f.valid_to,'[)') @> $7::timestamptz
 AND tstzrange(f.recorded_from,f.recorded_to,'[)') @> $8::timestamptz
JOIN cmdb.hardware_component_period t ON t.tenant_id=p.tenant_id AND t.ci_id=p.to_ci_id
 AND tstzrange(t.valid_from,t.valid_to,'[)') @> $7::timestamptz
 AND tstzrange(t.recorded_from,t.recorded_to,'[)') @> $8::timestamptz
JOIN authorized_members a ON a.ci_id=f.root_asset_id
JOIN authorized_members b ON b.ci_id=t.root_asset_id
WHERE p.tenant_id=$1 AND (p.from_ci_id=ANY($6) OR p.to_ci_id=ANY($6))` + lifecycleHistoricalTime + `
ORDER BY p.relationship_id`

const lifecycleHistoricalAddressingSQL = `
SELECT p.asset_id,p.interface_id,p.period_id,p.addresses,p.provenance
FROM cmdb.network_address_configuration_period p
WHERE p.tenant_id=$1 AND p.asset_id=ANY($2)` + revisionTime + `
ORDER BY p.asset_id,p.interface_id`
