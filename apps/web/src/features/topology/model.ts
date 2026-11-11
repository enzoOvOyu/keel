import type { components } from "@keel/api-client/schema";
type Schema = components["schemas"];
// Read-side view models project canonical fields; fixture-only evidence never becomes a CMDB fact.
export type Device = Pick<
  Schema["CmdbAsset"],
  | "asset_id"
  | "display_name"
  | "asset_type"
  | "model_name"
  | "model_revision_id"
  | "fact_state"
  | "device_role"
> & {
  pod_id: string;
  rack_id: string;
  placement: Pick<
    Schema["CmdbPlacement"],
    "u_start" | "u_height" | "mounting_face"
  > | null;
  expected_gpu_count: number | null;
};
export type Port = Pick<
  Schema["CmdbPort"],
  "port_id" | "owner_asset_id" | "name" | "fact_state" | "supported_speed_bps"
>;
export type Rack = {
  rack_id: string;
  name: string;
  pod_id: string;
  height_u: number;
  geometry_known?: boolean;
  occupied_u?: number | null;
  live?: boolean;
  depth_mm: number | null;
  model_name: string;
  model_revision_id: string;
  specification: Schema["CmdbModelSpecification"];
  expected_power_models: {
    name: string;
    model_revision_id: string;
    profile: Schema["CmdbInfrastructureProfile"];
  }[];
};
export type Cable = Pick<
  Schema["CmdbCable"],
  "media_type" | "length_mm" | "fact_state"
> & {
  view_key: string;
  cable_id: string | null;
  connection_id: string;
  a: string;
  b: string | null;
  fabric_id: string;
  source_locator: string;
  // Incomplete endpoint records are query projections, never a forged complete CmdbConnection.
  integrity: "complete" | "incomplete";
  verification_state: "unverified";
};
export type Snapshot = {
  mode: "mock" | "live";
  snapshot_id: string;
  generated_at: string;
  devices: Device[];
  racks: Rack[];
  ports: Port[];
  cables: Cable[];
};
export const uid = (n: number) =>
  `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
export function occupiedU(rack: Rack, devices: Device[]) {
  if (rack.occupied_u != null) return rack.occupied_u;
  const spans = devices
    .filter((d) => d.rack_id === rack.rack_id && d.placement)
    .map((d) => [
      d.placement!.u_start - 1,
      d.placement!.u_start - 1 + d.placement!.u_height,
    ])
    .filter(([a, b]) => a >= 0 && b <= rack.height_u && b > a)
    .sort((a, b) => a[0] - b[0]);
  let total = 0,
    end = 0;
  for (const [a, b] of spans) {
    total += Math.max(0, b - Math.max(a, end));
    end = Math.max(end, b);
  }
  return total;
}
export function endpoint(s: Snapshot, id: string | null) {
  const port = s.ports.find((p) => p.port_id === id);
  return {
    port,
    device: s.devices.find((d) => d.asset_id === port?.owner_asset_id),
  };
}
// A/B is storage order, never engineering direction. Used by every aggregate.
export function between(
  s: Snapshot,
  c: Cable,
  left: (d: Device) => boolean,
  right: (d: Device) => boolean,
) {
  const a = endpoint(s, c.a).device,
    b = endpoint(s, c.b).device;
  return !!a && !!b && ((left(a) && right(b)) || (left(b) && right(a)));
}
export function connectionMatrix(s: Snapshot, rows: Cable[], axes: string) {
  const devices = new Map(s.devices.map((d) => [d.asset_id, d]));
  const ports = new Map(s.ports.map((p) => [p.port_id, p]));
  const racks = new Map(s.racks.map((r) => [r.rack_id, r]));
  const cells = new Map<string, Cable[]>();
  const left = new Map<string, string>(),
    right = new Map<string, string>();
  let included = 0;
  for (const c of rows) {
    let a = devices.get(ports.get(c.a)?.owner_asset_id ?? "");
    let b = devices.get(ports.get(c.b ?? "")?.owner_asset_id ?? "");
    const lr = axes === "spines" ? "leaf" : "compute";
    const rr = axes === "spines" ? "spine" : "leaf";
    if (a?.device_role === rr && b?.device_role === lr) [a, b] = [b, a];
    if (!a || !b || a.device_role !== lr || b.device_role !== rr) continue;
    const rack = axes === "rackLeaf" ? racks.get(a.rack_id) : undefined;
    if (axes === "rackLeaf" && !rack) continue;
    const id = rack?.rack_id ?? a.asset_id;
    left.set(id, rack?.name ?? a.display_name);
    right.set(b.asset_id, b.display_name);
    const key = id + ":" + b.asset_id;
    const cell = cells.get(key);
    if (cell) cell.push(c);
    else cells.set(key, [c]);
    included++;
  }
  const sorted = (m: Map<string, string>) =>
    [...m]
      .map(([id, label]) => ({ id, label }))
      .sort(
        (a, b) =>
          a.label.localeCompare(b.label, undefined, { numeric: true }) ||
          a.id.localeCompare(b.id),
      );
  return {
    left: sorted(left),
    right: sorted(right),
    included,
    members: (a: string, b: string) => cells.get(a + ":" + b) ?? [],
  };
}
export function members(s: Snapshot, a: string, b?: string) {
  return s.cables.filter((c) => {
    const x = endpoint(s, c.a).device,
      y = endpoint(s, c.b).device;
    return b
      ? (x?.asset_id === a && y?.asset_id === b) ||
          (x?.asset_id === b && y?.asset_id === a)
      : x?.asset_id === a || y?.asset_id === a;
  });
}
export function fixture(): Snapshot {
  const s: Snapshot = {
    mode: "mock",
    snapshot_id: "synthetic-planning-01",
    generated_at: "2026-11-11T00:00:00Z",
    devices: [],
    ports: [],
    racks: [],
    cables: [],
  };
  let pn = 2000,
    cn = 5000;
  const addDevice = (
    n: number,
    name: string,
    role: string,
    rack: Rack,
    u: number,
    height: number,
  ) => {
    const d: Device = {
      asset_id: uid(n),
      display_name: name,
      asset_type: role === "compute" ? "server" : "switch",
      model_name:
        role === "compute"
          ? "GPU compute · example"
          : "Ethernet switch · example",
      model_revision_id: uid(role === "compute" ? 9001 : 9002),
      fact_state: "planned",
      device_role: role,
      pod_id: rack.pod_id,
      rack_id: rack.rack_id,
      placement: { u_start: u, u_height: height, mounting_face: "front" },
      expected_gpu_count: role === "compute" ? 8 : null,
    };
    s.devices.push(d);
    return d;
  };
  const link = (a: Device, b: Device | null, an: string, bn: string) => {
    const pa: Port = {
      port_id: uid(pn++),
      owner_asset_id: a.asset_id,
      name: an,
      fact_state: "planned",
      supported_speed_bps: [400e9],
    };
    s.ports.push(pa);
    let pb: Port | undefined;
    if (b) {
      pb = {
        port_id: uid(pn++),
        owner_asset_id: b.asset_id,
        name: bn,
        fact_state: "planned",
        supported_speed_bps: [400e9],
      };
      s.ports.push(pb);
    }
    const n = cn++;
    s.cables.push({
      view_key: uid(n),
      cable_id: uid(n),
      connection_id: uid(n + 10000),
      a: pa.port_id,
      b: pb?.port_id ?? null,
      fabric_id: "compute-ethernet",
      media_type: "fiber",
      length_mm: 15000 + (n % 3) * 5000,
      fact_state: "planned",
      integrity: b ? "complete" : "incomplete",
      verification_state: "unverified",
      source_locator: `Synthetic workbook / Connections!A${n - 4997}:H${n - 4997}`,
    });
  };
  for (let p = 0; p < 2; p++)
    for (let r = 0; r < 4; r++)
      s.racks.push({
        rack_id: uid(100 + p * 4 + r),
        name: `${p ? "B" : "A"}${String(r + 1).padStart(2, "0")}`,
        pod_id: `pod-${p + 1}`,
        height_u: 52,
        depth_mm: null,
        model_name: "52U · illustrative rack",
        model_revision_id: uid(9010),
        specification: {
          infrastructure: {
            schema_version: "cmdb.infrastructure.v1",
            category: "rack",
            rack_height_u: 52,
            mounting_width_inches: 19,
          },
        },
        expected_power_models: ["A", "B"].map((feed) => ({
          name: `PDU-${feed} · illustrative`,
          model_revision_id: uid(9020),
          profile: {
            schema_version: "cmdb.infrastructure.v1" as const,
            category: "pdu" as const,
            phase_count: 3 as const,
            input_voltage_min_v: 380,
            input_voltage_max_v: 415,
            outlet_count: 24,
            outlet_type: "IEC C13 / C19",
          },
        })),
      });
  const spines = [
    addDevice(1, "SPINE-01", "spine", s.racks[0], 49, 2),
    addDevice(2, "SPINE-02", "spine", s.racks[4], 49, 2),
  ];
  for (let r = 0; r < 8; r++) {
    const rack = s.racks[r],
      leaf = addDevice(
        10 + r,
        `LEAF-${String(r + 1).padStart(2, "0")}`,
        "leaf",
        rack,
        45,
        2,
      );
    for (let k = 0; k < 4; k++) {
      const server = addDevice(
        1000 + r * 4 + k,
        `GPU-${rack.name}-${String(k + 1).padStart(2, "0")}`,
        "compute",
        rack,
        5 + k * 8,
        6,
      );
      link(server, leaf, "eth1", `swp${k + 1}s0`);
      link(server, leaf, "eth2", `swp${k + 1}s1`);
    }
    spines.forEach((sp, i) => link(leaf, sp, `swp${49 + i}`, `swp${r + 1}`));
  }
  link(
    s.devices.find((d) => d.device_role === "compute")!,
    null,
    "eth3",
    "",
  );
  return s;
}
export const snapshot = fixture();
