import type { S } from "./query";

const natural = new Intl.Collator("en", { numeric: true, sensitivity: "base" });
const compare = (a: string, b: string) =>
  natural.compare(a, b) || (a < b ? -1 : a > b ? 1 : 0);

type PortRow = {
  port: S["CmdbPort"];
  owner: string;
  ownerId: string;
  rack?: string | null;
  rackId?: string | null;
  u?: number | null;
  y: number;
  first: number;
  last: number;
};

type Block = {
  key: string;
  label: string;
  start: number;
  end: number;
  plane?: string;
};

export function bioFabricModel(
  data: Pick<S["TopologyConnections"], "items" | "cable_columns">,
  dense: boolean,
) {
  const rowHeight = dense ? 22 : 29;
  const step = dense ? 33 : 43;
  const deviceHeight = 25;
  const ports = new Map<string, PortRow>();
  const records = new Map<string, S["TopologyConnectionMember"][]>();
  for (const member of data.items) {
    const id = member.connection.cable_id ?? member.connection.connection_id;
    let group = records.get(id);
    if (!group) records.set(id, (group = []));
    group.push(member);
    for (const side of ["a", "b"] as const) {
      const port = member[`endpoint_${side}`];
      if (!port || ports.has(port.port_id)) continue;
      const location = member[`location_${side}`];
      ports.set(port.port_id, {
        port,
        owner:
          member[`asset_${side}`]?.display_name ??
          member.connection[`asset_${side}_name`] ??
          "—",
        ownerId: port.owner_asset_id,
        rack: location?.rack_name,
        rackId: location?.rack_id,
        u: location?.u_start,
        y: 0,
        first: Infinity,
        last: -Infinity,
      });
    }
  }
  const rows = [...ports.values()].sort(
    (a, b) =>
      Number(!a.rackId) - Number(!b.rackId) ||
      compare(a.rack ?? "", b.rack ?? "") ||
      compare(a.rackId ?? "", b.rackId ?? "") ||
      (b.u ?? -1) - (a.u ?? -1) ||
      compare(a.owner, b.owner) ||
      compare(a.ownerId, b.ownerId) ||
      compare(a.port.name, b.port.name) ||
      compare(a.port.port_id, b.port.port_id),
  );
  const devices: {
    id: string;
    label: string;
    rack?: string | null;
    u?: number | null;
    y: number;
    count: number;
  }[] = [];
  let height = 0;
  for (const row of rows) {
    let device = devices.at(-1);
    if (!device || device.id !== row.ownerId) {
      device = {
        id: row.ownerId,
        label: row.owner,
        rack: row.rack,
        u: row.u,
        y: height,
        count: 0,
      };
      devices.push(device);
      height += deviceHeight;
    }
    device.count++;
    row.y = height + rowHeight / 2;
    height += rowHeight;
  }
  const bands: Block[] = [];
  const parallel: Block[] = [];
  const columns = (data.cable_columns ?? []).map((source, i) => {
    const members = records.get(source.column_id) ?? [];
    const head = members[0];
    const pairs = new Set(
      members.map((m) =>
        JSON.stringify(
          [m.endpoint_a?.port_id ?? "", m.endpoint_b?.port_id ?? ""].sort(),
        ),
      ),
    );
    const coherent = !source.members_partial && pairs.size === 1;
    const endpoints = [
      ...new Set(
        members.flatMap((m) => [m.endpoint_a?.port_id, m.endpoint_b?.port_id]),
      ),
    ].flatMap((id) => (id && ports.has(id) ? [ports.get(id)!] : []));
    const x = (i + 0.5) * step;
    for (const row of endpoints) {
      row.first = Math.min(row.first, x);
      row.last = Math.max(row.last, x);
    }
    const scopes = new Set(
      members.map((m) =>
        JSON.stringify([
          m.network_scope ?? "",
          m.connection.planning_plane ?? "",
          m.connection.planning_rail ?? "",
        ]),
      ),
    );
    const plane =
      scopes.size === 1
        ? (head?.connection.planning_plane ?? undefined)
        : undefined;
    const rail =
      scopes.size === 1
        ? (head?.connection.planning_rail ?? undefined)
        : undefined;
    const ownerPairs = new Set(
      members.map((m) =>
        JSON.stringify(
          [m.connection.owner_asset_a_id, m.connection.owner_asset_b_id].sort(),
        ),
      ),
    );
    const pairLabel = [
      head?.asset_a?.display_name ?? head?.connection.asset_a_name,
      head?.asset_b?.display_name ?? head?.connection.asset_b_name,
    ]
      .filter((name): name is string => !!name)
      .sort(compare)
      .join(" ↔ ");
    const anomaly =
      source.members_partial || pairs.size > 1
        ? "review"
        : !head?.endpoint_a || !head?.endpoint_b
          ? "incomplete"
          : undefined;
    const scopeKey = scopes.size === 1 ? [...scopes][0] : "";
    const bandKey = anomaly
      ? anomaly
      : plane
        ? JSON.stringify([head?.connection.planning_network_group, plane])
        : scopeKey;
    const band = bands.at(-1);
    if (band?.key === bandKey) band.end = i + 1;
    else
      bands.push({
        key: bandKey,
        label: plane ? (head?.connection.planning_network_group ?? "") : "",
        start: i,
        end: i + 1,
        plane,
      });
    const parallelKey =
      coherent && !anomaly && source.cable_id && ownerPairs.size === 1
        ? JSON.stringify([bandKey, [...ownerPairs][0]])
        : "";
    const run = parallel.at(-1);
    if (parallelKey && run?.key === parallelKey && run.end === i)
      run.end = i + 1;
    else if (parallelKey)
      parallel.push({
        key: parallelKey,
        label: pairLabel,
        start: i,
        end: i + 1,
        plane,
      });
    return {
      ...source,
      endpoints,
      coherent,
      anomaly,
      plane,
      rail,
      x,
      members,
      label: head?.cable?.part_number || pairLabel || source.column_id,
      a: head?.endpoint_a ? ports.get(head.endpoint_a.port_id) : undefined,
      b: head?.endpoint_b ? ports.get(head.endpoint_b.port_id) : undefined,
    };
  });
  return {
    rows,
    devices,
    bands,
    parallel: parallel.filter((p) => p.end - p.start > 1),
    columns,
    height: Math.max(120, height),
    width: Math.max(420, columns.length * step),
    rowHeight,
    deviceHeight,
    step,
  };
}
