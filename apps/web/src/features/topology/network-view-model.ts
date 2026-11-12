import type { S } from "./query";

/** Read-only presentation: server groups and selectors remain the fact authority. */
export function networkViewModel(
  data: Pick<S["TopologySubgraph"], "groups" | "boundary_groups" | "bundles">,
  inventory: readonly S["TopologyNode"][] = [],
  planeType: S["TopologyNetworkScope"]["plane_type"] = "unknown",
) {
  const boundaryIds = new Set(
    (data.boundary_groups ?? []).map((g) => g.group_id),
  );
  const groups = [
    ...new Map(
      [...(data.groups ?? []), ...(data.boundary_groups ?? [])].map((g) => [
        g.group_id,
        g,
      ]),
    ).values(),
  ];
  const assets = new Map(inventory.map((n) => [n.asset.ci_id, n.asset]));
  const roleOf = (g: S["TopologyGroup"]) => {
    const type = assets.get(g.ci_id ?? "")?.asset_type;
    if (planeType === "infiniband")
      return type === "switch"
        ? "ib_switch"
        : type === "server"
          ? "ib_host"
          : g.role || "unclassified";
    if (["out_of_band_management", "in_band_management"].includes(planeType)) {
      return type === "switch" &&
        [
          "oob-leaf",
          "oob-spine",
          "oob-switch",
          "oob switch",
          "management switch",
          "management-switch",
          "management_switch",
          "inband-switch",
        ].includes((g.role ?? "").toLowerCase())
        ? g.role!
        : "managed_endpoint";
    }
    if (planeType === "storage")
      return type === "switch"
        ? "storage_switch"
        : type === "server"
          ? "storage_endpoint"
          : g.role || "unclassified";
    return type === "server"
      ? "server:" + (g.role || "server")
      : g.role || (g.kind === "host_group" ? "host" : "unclassified");
  };
  const rank = (role: string) =>
    role.startsWith("server:")
      ? 4
      : ({
          ib_switch: 0,
          hca: 1,
          ib_host: 4,
          managed_endpoint: 4,
          storage_switch: 0,
          storage_endpoint: 4,
          spine: 0,
          "spine switch": 0,
          leaf: 1,
          "leaf switch": 1,
          "oob-spine": 2,
          "oob-leaf": 3,
          host: 4,
        }[role] ?? 5);
  const roles = [...new Set(groups.map(roleOf))].sort(
    (a, b) => rank(a) - rank(b) || a.localeCompare(b),
  );
  let tierY = 16;
  const clos = [
    "ethernet",
    "infiniband",
    "out_of_band_management",
    "in_band_management",
    "storage",
  ].includes(planeType);
  let tierX = 24;
  const columns = roles.map((role) => {
    const members = groups
      .filter((g) => roleOf(g) === role)
      .sort(
        (a, b) =>
          a.label.localeCompare(b.label, undefined, { numeric: true }) ||
          a.group_id.localeCompare(b.group_id),
      );
    const axisColumns = clos
      ? role.startsWith("server:") ||
        ["managed_endpoint", "ib_host", "storage_endpoint"].includes(role)
        ? 3
        : members.length > 8
          ? 2
          : 1
      : 6;
    const width = clos ? axisColumns * 164 - 16 : 968;
    const tier = {
      role,
      x: clos ? tierX : 24,
      y: clos ? 16 : tierY,
      width,
      axisColumns,
      groups: members,
    };
    tierX += width + 100;
    tierY += 60 + Math.ceil(members.length / axisColumns) * 76;
    return tier;
  });
  const positioned = columns.flatMap((tier, index) =>
    tier.groups.map((group, offset) => ({
      group,
      column: index,
      position: {
        x: tier.x + (offset % tier.axisColumns) * 164,
        y: tier.y + 44 + Math.floor(offset / tier.axisColumns) * 76,
      },
      boundary: boundaryIds.has(group.group_id),
    })),
  );
  const byId = new Map(
    positioned.map((entry) => [entry.group.group_id, entry]),
  );
  const semanticKeys = [
    ...new Set(
      (data.bundles ?? []).map((b) =>
        [b.network_scope, b.fact_state, b.media_type, b.technology].join("|"),
      ),
    ),
  ].sort();
  const bundles = (data.bundles ?? [])
    .filter(
      (b) =>
        !b.internal &&
        byId.has(b.source_group_id) &&
        byId.has(b.target_group_id),
    )
    .map((bundle) => {
      const a = byId.get(bundle.source_group_id)!,
        b = byId.get(bundle.target_group_id)!;
      const [left, right] = a.column <= b.column ? [a, b] : [b, a];
      return {
        bundle,
        source: left.group.group_id,
        target: right.group.group_id,
        sameColumn: left.column === right.column,
        skippedTier: Math.abs(left.column - right.column) > 1,
        lane: semanticKeys.indexOf(
          [
            bundle.network_scope,
            bundle.fact_state,
            bundle.media_type,
            bundle.technology,
          ].join("|"),
        ),
      };
    });
  return {
    columns,
    height: clos
      ? Math.max(400, ...positioned.map((n) => n.position.y + 100))
      : tierY + 40,
    width: Math.max(
      1140,
      ...positioned.map(
        (n) => n.position.x + 148 + 96 + semanticKeys.length * 4,
      ),
    ),
    rail: Math.max(1024, ...positioned.map((n) => n.position.x + 148 + 32)),
    positioned,
    bundles,
    internal: (data.bundles ?? []).filter((b) => b.internal),
    unresolved: (data.bundles ?? []).filter(
      (b) =>
        !b.internal &&
        (!byId.has(b.source_group_id) || !byId.has(b.target_group_id)),
    ).length,
  };
}

/** Selected-device incident edges use the empty gaps between rows and an external rail. */
export function networkTierRoute(
  sx: number,
  sy: number,
  tx: number,
  ty: number,
  sameTier: boolean,
  lane: number,
  outerRail = 1024,
) {
  const rail = outerRail + lane * 4;
  return sameTier
    ? `M ${sx} ${sy} H ${sx + 8} V ${sy + 38} H ${rail} V ${ty - 38} H ${tx + 8} V ${ty} H ${tx}`
    : `M ${sx} ${sy} V ${sy + 6} H ${rail} V ${ty - 6} H ${tx} V ${ty}`;
}

type Group = S["TopologyGroup"];
export const isManagementPlane = (type: string) =>
  ["out_of_band_management", "in_band_management"].includes(type);
function overviewTierOf(g: Group, type: string) {
  const r = (g.role ?? "").toLowerCase();
  if (isManagementPlane(type))
    return ["oob-spine"].includes(r)
      ? 0
      : [
            "oob-leaf",
            "oob switch",
            "oob-switch",
            "management switch",
            "management-switch",
          ].includes(r)
        ? 1
        : 2;
  if (type === "infiniband" || type === "storage")
    return g.member_preview?.length &&
      g.member_preview.every((asset) => asset.asset_type === "switch")
      ? 0
      : 2;
  if (["spine", "spine switch", "oob-spine"].includes(r)) return 0;
  if (["leaf", "leaf switch", "oob-leaf"].includes(r)) return 1;
  return 2;
}

export function networkOverviewLayout(
  groups: readonly S["TopologyGroup"][],
  bundles: readonly S["TopologyBundle"][],
  planeType: S["TopologyNetworkScope"]["plane_type"],
  hostColumns = 2,
) {
  const placements = new Map<
    string,
    { x: number; y: number; height: number; tier: number }
  >();
  const keys = [
    ...new Set(
      bundles.map((b) =>
        [b.network_scope, b.fact_state, b.media_type, b.technology].join("|"),
      ),
    ),
  ].sort();
  const step = 280 + keys.length * 4;
  const visibleTiers = [0, 1, 2].filter((tier) =>
    groups.some((g) => overviewTierOf(g, planeType) === tier),
  );
  const columnX = new Map(
    visibleTiers.map((tier, index) => [tier, 24 + index * step]),
  );
  let bottom = 420;
  for (const tier of [0, 1, 2]) {
    const list = groups
      .filter((g) => overviewTierOf(g, planeType) === tier)
      .sort(
        (a, b) =>
          Number((a.role ?? "").startsWith("oob")) -
            Number((b.role ?? "").startsWith("oob")) ||
          a.label.localeCompare(b.label, undefined, { numeric: true }) ||
          a.group_id.localeCompare(b.group_id),
      );
    let rowY = 70;
    for (
      let index = 0;
      index < list.length;
      index += tier === 2 ? hostColumns : 1
    ) {
      const row = list.slice(index, index + (tier === 2 ? hostColumns : 1));
      const heights = row.map(
        (g) =>
          44 +
          Math.ceil(
            (g.member_preview?.length ?? 0) / (g.kind === "host_group" ? 4 : 2),
          ) *
            28 +
          (g.members_has_more ? 26 : 0),
      );
      row.forEach((g, i) =>
        placements.set(g.group_id, {
          x: (columnX.get(tier) ?? 24) + (tier === 2 ? i * 252 : 0),
          y: rowY,
          height: Math.max(62, heights[i]),
          tier,
        }),
      );
      rowY += Math.max(62, ...heights) + 22;
    }
    bottom = Math.max(bottom, rowY + 24);
  }
  const projectedEdges = bundles
    .filter(
      (b) =>
        !b.internal &&
        placements.has(b.source_group_id) &&
        placements.has(b.target_group_id),
    )
    .map((b) => {
      let a = b.source_group_id,
        z = b.target_group_id,
        pa = placements.get(a)!,
        pz = placements.get(z)!;
      if (pa.tier > pz.tier) {
        [a, z] = [z, a];
        [pa, pz] = [pz, pa];
      }
      return {
        b,
        a,
        z,
        pa,
        pz,
        local: pa.tier === pz.tier,
        top: pz.tier === 2 || pa.tier === pz.tier,
      };
    });

  return { placements, keys, columnX, visibleTiers, bottom, projectedEdges };
}

export function networkOverviewRoute(
  sourceX: number,
  sourceY: number,
  targetX: number,
  targetY: number,
  data: Readonly<Record<string, unknown>>,
) {
  const endpoint = !!data?.endpoint;
  const lane = Number(data?.lane ?? 0);
  const gap = Number(data?.gap ?? (sourceX + targetX) / 2) + lane * 4;
  let path: string;
  if (data?.local) {
    const rail = Number(data?.localRail ?? 1100) + lane * 4;
    path = `M ${sourceX} ${sourceY} V ${Number(data?.localExit ?? sourceY + 8)} H ${rail} V ${targetY - 8} H ${targetX} V ${targetY}`;
  } else if (data?.skip) {
    path = `M ${sourceX} ${sourceY} H ${sourceX + 16} V 52 H ${gap} V ${targetY - (endpoint ? 8 : 0)} H ${targetX}${endpoint ? ` V ${targetY}` : ""}`;
  } else {
    path = endpoint
      ? `M ${sourceX} ${sourceY} H ${gap} V ${targetY - 8} H ${targetX} V ${targetY}`
      : `M ${sourceX} ${sourceY} H ${gap} V ${targetY} H ${targetX}`;
  }

  return path;
}
