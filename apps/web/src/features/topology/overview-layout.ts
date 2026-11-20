import { useCallback, useEffect, useState } from "react";
import type { S } from "./query";
export function useOverviewWidth() {
  const [element, setElement] = useState<HTMLDivElement | null>(null);
  const ref = useCallback(
    (node: HTMLDivElement | null) => setElement(node),
    [],
  );
  const [width, setWidth] = useState(1100);
  useEffect(() => {
    if (!element) return;
    const resize = new ResizeObserver((entries) =>
      setWidth(Math.max(700, entries[0].contentRect.width)),
    );
    resize.observe(element);
    return () => resize.disconnect();
  }, [element]);
  return { ref, width };
}
export function rackMapLayout(
  groups: readonly S["TopologyGroup"][],
  width: number,
) {
  const columns = Math.max(3, Math.min(10, Math.floor((width - 48) / 124))),
    cell = (width - 48) / columns;
  return {
    height: Math.max(230, 80 + Math.ceil(groups.length / columns) * 146),
    items: groups.map((group, i) => ({
      group,
      x: 24 + (i % columns) * cell + cell / 2,
      y: 66 + Math.floor(i / columns) * 146,
    })),
  };
}
const knownRanks: Record<string, number> = {
  "spine switch": 0,
  spine: 0,
  "oob-spine": 0,
  "core switch": 0,
  "leaf switch": 1,
  leaf: 1,
  "oob-leaf": 1,
  "management switch": 1,
  "storage switch": 1,
  "gpu compute server": 2,
  "management server": 2,
  "storage server": 2,
};
export function networkRoleLayout(
  groups: readonly S["TopologyGroup"][],
  bundles: readonly S["TopologyBundle"][],
) {
  const map = new Map<string, S["TopologyGroup"][]>();
  for (const group of groups) {
    const key = JSON.stringify([group.asset_type, group.role]);
    map.set(key, [...(map.get(key) ?? []), group]);
  }
  const ordered = [...map].sort(
    ([, a], [, b]) =>
      (knownRanks[(a[0].role ?? "").toLowerCase()] ??
        (["server", "compute_tray"].includes(a[0].asset_type ?? "") ? 2 : 3)) -
        (knownRanks[(b[0].role ?? "").toLowerCase()] ??
          (["server", "compute_tray"].includes(b[0].asset_type ?? "")
            ? 2
            : 3)) ||
      (a[0].role ?? a[0].asset_type ?? "").localeCompare(
        b[0].role ?? b[0].asset_type ?? "",
      ) ||
      a[0].group_id.localeCompare(b[0].group_id),
  );
  const parallel = new Map<string, number>();
  for (const b of bundles) {
    const key = JSON.stringify([b.source_group_id, b.target_group_id]);
    parallel.set(key, (parallel.get(key) ?? 0) + 1);
  }
  const groupHeights = new Map<string, number>();
  for (const b of bundles) {
    const h = Math.max(
      29,
      (parallel.get(JSON.stringify([b.source_group_id, b.target_group_id])) ??
        1) *
        24 +
        5,
    );
    for (const id of [b.source_group_id, b.target_group_id])
      groupHeights.set(id, Math.max(groupHeights.get(id) ?? 29, h));
  }
  const rows = ordered.map(([key, items], index) => {
    const sorted = [...items].sort(
      (a, b) =>
        a.label.localeCompare(b.label, undefined, { numeric: true }) ||
        a.group_id.localeCompare(b.group_id),
    );
    const previews = items
      .flatMap((g) => g.member_preview ?? [])
      .sort(
        (a, b) =>
          a.display_name.localeCompare(b.display_name, "en", {
            numeric: true,
          }) || a.asset_id.localeCompare(b.asset_id),
      );
    return {
      key,
      index,
      items: sorted,
      role: items[0].role,
      assetType: items[0].asset_type,
      x: 24 + index * 370,
      width: 250,
      previews,
      count: items.reduce((n, g) => n + g.asset_count, 0),
      height: Math.max(
        320,
        140 +
          Math.max(
            previews.length * 29,
            sorted.length > 1
              ? sorted.reduce(
                  (n, g) => n + (groupHeights.get(g.group_id) ?? 29),
                  0,
                )
              : (groupHeights.get(sorted[0].group_id) ?? 29),
          ),
      ),
    };
  });
  const height = Math.max(340, ...rows.map((r) => r.height));
  const locations = new Map<
    string,
    {
      x: number;
      y: number;
      roleIndex: number;
      row: number;
      group: S["TopologyGroup"];
    }
  >();
  for (const r of rows) {
    let rowY = 105;
    r.items.forEach((g, i) => {
      const h = groupHeights.get(g.group_id) ?? 29;
      locations.set(g.group_id, {
        x: r.x,
        y: r.items.length > 1 ? rowY + h / 2 : 70 + height / 2,
        roleIndex: r.index,
        row: i,
        group: g,
      });
      rowY += h;
    });
  }
  // A deterministic orthogonal corridor per semantic category. Only selected-neighborhood detail is expanded.
  const pairIndex = new Map<string, number>();
  const edges = bundles
    .filter(
      (b) =>
        !b.internal &&
        locations.has(b.source_group_id) &&
        locations.has(b.target_group_id),
    )
    .map((bundle, i) => {
      let a = locations.get(bundle.source_group_id)!,
        b = locations.get(bundle.target_group_id)!;
      if (a.roleIndex > b.roleIndex) [a, b] = [b, a];
      let ay = a.y,
        by = b.y;
      const ar = rows[a.roleIndex],
        br = rows[b.roleIndex];
      if (ar.items.length === 1 && br.items.length > 1) ay = by;
      if (br.items.length === 1 && ar.items.length > 1) by = ay;
      const pair = JSON.stringify([
        bundle.source_group_id,
        bundle.target_group_id,
      ]);
      const slot = pairIndex.get(pair) ?? 0;
      pairIndex.set(pair, slot + 1);
      const offset = (slot - ((parallel.get(pair) ?? 1) - 1) / 2) * 24;
      ay += offset;
      by += offset;
      const sx = a.x + 250 + (ar.items.length === 1 ? 12 : 0),
        tx = b.x - (br.items.length === 1 ? 12 : 0);
      const same = a.roleIndex === b.roleIndex,
        skip = b.roleIndex - a.roleIndex > 1;
      const lane = 22 + (i % 8) * 7;
      const path = same
        ? `M ${sx} ${ay} H ${sx + lane} V ${by} H ${sx}`
        : skip
          ? `M ${sx} ${ay} H ${sx + lane} V ${height + 100 + lane} H ${tx - lane} V ${by} H ${tx}`
          : `M ${sx} ${ay} H ${(sx + tx) / 2} V ${by} H ${tx}`;
      return {
        bundle,
        path,
        x: same ? sx + lane : (sx + tx) / 2,
        y: skip ? height + 100 + lane : (ay + by) / 2,
        source: a,
        target: b,
      };
    });
  return {
    roles: rows,
    groupHeights,
    height: height + 180,
    width: Math.max(850, ordered.length * 370 - 70),
    edges,
    locations,
  };
}
