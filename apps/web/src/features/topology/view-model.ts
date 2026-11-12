import type { S } from "./query";

// These are read-only projections of returned facts, not another asset store.
export type FactEnvelope = Readonly<{
  fact_layer: S["CmdbFactState"];
  source: readonly S["CmdbProvenanceRef"][];
  evidence: readonly string[];
  observed_at: readonly string[];
  revision: Readonly<S["CmdbRevisionRef"]>;
  freshness: "unknown";
  support: "available" | "partial";
}>;
function envelope(
  context: S["TopologyContext"],
  fact: S["CmdbFactState"],
  provenance: S["CmdbProvenanceRef"][],
  deferred?: boolean,
): FactEnvelope {
  return {
    fact_layer: fact,
    source: provenance,
    evidence: provenance.map((p) => p.evidence_ref),
    observed_at: provenance.map((p) => p.observed_at),
    revision: context.cmdb_revision,
    freshness: "unknown",
    support: deferred ? "partial" : "available",
  };
}
export function assetViewModel(
  context: S["TopologyContext"],
  node: S["TopologyNode"],
) {
  return {
    ...envelope(
      context,
      node.asset.fact_state,
      node.asset.provenance,
      node.details_deferred,
    ),
    id: node.asset.ci_id,
    asset_id: node.asset.asset_id,
    label: node.asset.display_name,
    asset_type: node.asset.asset_type,
    model_revision_id: node.asset.model_revision_id,
    rack_id: node.placement?.rack_id ?? null,
    fact: node,
  } as const;
}
export function connectionViewModel(
  context: S["TopologyContext"],
  member: S["TopologyConnectionMember"],
) {
  return {
    ...envelope(
      context,
      member.connection.fact_state,
      member.connection.provenance,
      member.details_deferred,
    ),
    id: member.connection.connection_id,
    cable_id: member.cable?.cable_id ?? member.connection.cable_id,
    port_a_id: member.endpoint_a?.port_id ?? null,
    port_b_id: member.endpoint_b?.port_id ?? null,
    endpoint_a_id: member.connection.endpoint_a_id,
    endpoint_b_id: member.connection.endpoint_b_id,
    integrity: member.integrity,
    fact: member,
  } as const;
}
export function subgraphViewModel(data: S["TopologySubgraph"]) {
  return {
    context: data.context,
    coverage: data.coverage,
    connection_coverage: data.connection_coverage,
    assets: data.nodes.map((node) => assetViewModel(data.context, node)),
    groups: data.groups ?? [],
    bundles: data.bundles ?? [],
    partial: data.coverage.partial,
    has_more: data.has_more,
    next_cursor: data.next_cursor,
  } as const;
}
