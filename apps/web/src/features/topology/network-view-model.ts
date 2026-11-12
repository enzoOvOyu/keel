import type { S } from "./query";

/** Read-only presentation: server groups and selectors remain the fact authority. */
export function networkViewModel(
  data: Pick<S["TopologySubgraph"], "groups" | "boundary_groups" | "bundles">,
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
  const roleOf = (g: S["TopologyGroup"]) =>
    g.role || (g.kind === "host_group" ? "host" : "unclassified");
  const rank = (role: string) => ({ spine: 0, leaf: 1, host: 2 })[role] ?? 3;
  const roles = [...new Set(groups.map(roleOf))].sort(
    (a, b) => rank(a) - rank(b) || a.localeCompare(b),
  );
  let columnX = 24;
  const columns = roles.map((role) => {
    const width = role === "host" ? 444 : 210;
    const x = columnX;
    columnX += width + 112;
    return {
      role,
      x,
      width,
      groups: groups
        .filter((g) => roleOf(g) === role)
        .sort(
          (a, b) =>
            a.label.localeCompare(b.label, undefined, { numeric: true }) ||
            a.group_id.localeCompare(b.group_id),
        ),
    };
  });
  const positioned = columns.flatMap((column, x) =>
    column.groups.map((group, y) => ({
      group,
      column: x,
      position: {
        x: column.x + (column.role === "host" ? (y % 2) * 234 : 0),
        y: (column.role === "host" ? Math.floor(y / 2) : y) * 84 + 70,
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

export function networkBundleWidth(count: number) {
  return Math.min(5, 1 + Math.log2(1 + count) / 2);
}
