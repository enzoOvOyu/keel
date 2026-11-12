import type { S } from "./query";

/** Read-only presentation: server groups and selectors remain the fact authority. */
export function networkViewModel(
  data: Pick<S["TopologySubgraph"], "groups" | "boundary_groups" | "bundles">,
  inventory: readonly S["TopologyNode"][] = [],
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
  const roleOf = (g: S["TopologyGroup"]) =>
    assets.get(g.ci_id ?? "")?.asset_type === "server"
      ? "server:" + (g.role || "server")
      : g.role || (g.kind === "host_group" ? "host" : "unclassified");
  const rank = (role: string) =>
    role.startsWith("server:")
      ? 4
      : ({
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
  const columns = roles.map((role) => {
    const members = groups
      .filter((g) => roleOf(g) === role)
      .sort(
        (a, b) =>
          a.label.localeCompare(b.label, undefined, { numeric: true }) ||
          a.group_id.localeCompare(b.group_id),
      );
    const tier = { role, x: 24, y: tierY, width: 968, groups: members };
    tierY += 60 + Math.ceil(members.length / 6) * 76;
    return tier;
  });
  const positioned = columns.flatMap((tier, index) =>
    tier.groups.map((group, offset) => ({
      group,
      column: index,
      position: {
        x: 24 + (offset % 6) * 164,
        y: tier.y + 44 + Math.floor(offset / 6) * 76,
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
    height: tierY + 40,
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
) {
  const rail = 1024 + lane * 12;
  return sameTier
    ? `M ${sx} ${sy} H ${sx + 8} V ${sy + 38} H ${rail} V ${ty - 38} H ${tx + 8} V ${ty} H ${tx}`
    : `M ${sx} ${sy} V ${sy + 6} H ${rail} V ${ty - 6} H ${tx} V ${ty}`;
}
