import type { components } from "@keel/api-client/schema";
import type { Snapshot, Device } from "./model";
type S = components["schemas"];
export type LiveNode = S["TopologyNode"];
export type LiveMember = S["TopologyConnectionMember"];
// Presentation adapters preserve canonical identities; the render key is a Connection ID, never a fabricated Cable CI.
export function liveSnapshot(
  revision: string,
  nodes: LiveNode[],
  members: LiveMember[],
  timestamp: string,
): Snapshot {
  const s: Snapshot = {
    mode: "live",
    snapshot_id: revision,
    generated_at: timestamp,
    devices: [],
    racks: [],
    ports: [],
    cables: [],
  };
  const assets = new Map(nodes.map((n) => [n.asset.asset_id, n]));
  for (const m of members)
    for (const a of [m.asset_a, m.asset_b])
      if (a && !assets.has(a.asset_id))
        assets.set(a.asset_id, {
          asset: a,
          details_deferred: m.details_deferred,
          model: null,
          placement: null,
          expected_gpu_count: null,
        });
  for (const n of assets.values()) {
    const a = n.asset;
    const device: Device = {
      ...a,
      pod_id: "unplaced",
      rack_id: n.placement?.rack_id ?? "",
      placement: n.placement,
      expected_gpu_count: n.expected_gpu_count,
    };
    s.devices.push(device);
    if (a.asset_type === "rack") {
      const spec = n.model?.specification;
      const height = spec?.infrastructure?.rack_height_u;
      s.racks.push({
        rack_id: a.asset_id,
        name: a.display_name,
        pod_id: "unplaced",
        height_u: height ?? 0,
        geometry_known: height != null,
        live: true,
        depth_mm: spec?.infrastructure?.usable_depth_mm ?? null,
        model_name: a.model_name ?? "",
        model_revision_id: a.model_revision_id ?? "",
        specification: spec ?? {},
        expected_power_models: [],
      });
    }
  }
  const ports = new Map<string, S["CmdbPort"]>();
  for (const m of members) {
    for (const p of [m.endpoint_a, m.endpoint_b])
      if (p) ports.set(p.port_id, p);
    const c = m.connection;
    s.cables.push({
      view_key: c.connection_id,
      connection_id: c.connection_id,
      cable_id: c.cable_id,
      a: m.endpoint_a?.port_id ?? c.physical_port_a_id ?? c.endpoint_a_id,
      b: m.endpoint_b?.port_id ?? null,
      fact_state: c.fact_state,
      verification_state: "unverified",
      integrity: m.integrity,
      media_type: m.cable?.media_type ?? "unknown",
      length_mm: m.cable?.length_mm ?? null,
      fabric_id: "unclassified",
      source_locator: c.provenance
        .map((p) => p.evidence_ref ?? p.source_object_id ?? p.source_system)
        .filter(Boolean)
        .join(" · "),
    });
  }
  s.ports = [...ports.values()];
  return s;
}
