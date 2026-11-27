import { getBezierPath, Position } from "@xyflow/react";
import type { S } from "./query";

type Point = { x: number; y: number };
type Group = S["TopologyGroup"];
type Bundle = S["TopologyBundle"];
export type FabricTile = Point & {
  width: number;
  height: number;
  groups: Group[];
  column: number;
};
export type FabricWire = {
  bundle: Bundle;
  path: string;
  label: Point;
  showCount: boolean;
  secondary: boolean;
  source: Point;
  target: Point;
};
type Route = {
  bundle: Bundle;
  start: FabricTile;
  end: FabricTile;
  bottom: boolean;
  obstructed: boolean;
  index: number;
};

const center = (tile: FabricTile) => tile.x + tile.width / 2;
const coordinate = (point: Point) =>
  `${Math.round(point.x * 10) / 10} ${Math.round(point.y * 10) / 10}`;
function approach(from: Point, to: Point, distance: number) {
  const scale = Math.min(
    0.45,
    distance / Math.hypot(to.x - from.x, to.y - from.y),
  );
  return {
    x: from.x + (to.x - from.x) * scale,
    y: from.y + (to.y - from.y) * scale,
  };
}

// Curves turn before a clearance point and leave along the next segment.
function smoothPath(points: Point[]) {
  const steps = points.filter(
    (p, i) => i === 0 || p.x !== points[i - 1].x || p.y !== points[i - 1].y,
  );
  return steps.reduce((path, point, i) => {
    if (i === 0) return `M${coordinate(point)}`;
    if (i === steps.length - 1) return `${path} L${coordinate(point)}`;
    const entry = approach(point, steps[i - 1], 17);
    const exit = approach(point, steps[i + 1], 17);
    return `${path} L${coordinate(entry)} Q${coordinate(point)} ${coordinate(exit)}`;
  }, "");
}

function buckets<K, T>(items: T[], key: (item: T) => K) {
  const grouped = new Map<K, T[]>();
  for (const item of items) {
    const existing = grouped.get(key(item));
    if (existing) existing.push(item);
    else grouped.set(key(item), [item]);
  }
  return grouped;
}

export function routeFabricWires(
  bundles: Bundle[],
  tiles: FabricTile[],
  positions: Map<string, FabricTile>,
  planeKeys: string[],
  laneWidth: number,
) {
  const routes: Route[] = [];
  for (const bundle of bundles) {
    const a = positions.get(bundle.source_group_id);
    const b = positions.get(bundle.target_group_id);
    if (bundle.internal || !a || !b || a === b) continue;
    const [start, end] =
      a.y < b.y || (a.y === b.y && a.x < b.x) ? [a, b] : [b, a];
    const left = Math.min(center(start), center(end));
    const right = Math.max(center(start), center(end));
    routes.push({
      start,
      end,
      bundle,
      index: routes.length,
      bottom: start.y === end.y,
      obstructed: tiles.some(
        (tile) =>
          tile.y > start.y &&
          tile.y < end.y &&
          tile.x < right + 18 &&
          tile.x + tile.width > left - 18,
      ),
    });
  }

  // Distinct model edges use distinct anchors, ordered by where they are going.
  const departures = buckets(routes, (route) => route.start);
  const arrivals = buckets(routes, (route) => route.end);
  const sockets = new Map<Route, { sx?: number; tx?: number }>();
  for (const [map, owner, field] of [
    [departures, "end", "sx"],
    [arrivals, "start", "tx"],
  ] as const) {
    for (const [tile, links] of map) {
      links.sort(
        (a, b) => center(a[owner]) - center(b[owner]) || a.index - b.index,
      );
      links.forEach((route, i) => {
        const pair = sockets.get(route) ?? {};
        const peer = route[owner];
        if (tile.column === -1 && planeKeys.length === 2) {
          const side = planeKeys.indexOf(route.bundle.network_scope ?? "");
          const local = links.filter(
            (link) => link.bundle.network_scope === route.bundle.network_scope,
          );
          pair[field] =
            tile.x +
            tile.width * (side === 1 ? 0.74 : 0.26) +
            (local.indexOf(route) - (local.length - 1) / 2) *
              Math.min(6, 24 / local.length);
        } else {
          pair[field] =
            links.length === 1
              ? center(tile)
              : tile.x + 14 + (i * (tile.width - 28)) / (links.length - 1);
        }
        sockets.set(route, pair);
      });
    }
  }

  const crowded = buckets(
    routes.filter((route) => route.obstructed || route.bottom),
    (route) => route.start.column,
  );
  const outerTracks = new Map<string, number>();
  const labels: Point[] = [];
  return routes.map((route): FabricWire => {
    const { start, end, bundle, obstructed, bottom } = route;
    const { sx, tx } = sockets.get(route)!;
    const from = { x: sx!, y: start.y + start.height };
    const to = { x: tx!, y: bottom ? end.y + end.height : end.y };
    let [path, labelX, labelY] = getBezierPath({
      sourceX: from.x,
      sourceY: from.y,
      sourcePosition: Position.Bottom,
      targetX: to.x,
      targetY: to.y,
      targetPosition: bottom ? Position.Bottom : Position.Top,
      curvature: 0.25,
    });
    const below = tiles
      .filter(
        (tile) =>
          tile.y > start.y &&
          (tile.column === start.column || tile.column === -1),
      )
      .reduce((top, tile) => Math.min(top, tile.y), Number.POSITIVE_INFINITY);
    const above = tiles
      .filter(
        (tile) =>
          tile.y < end.y && (tile.column === end.column || tile.column === -1),
      )
      .reduce(
        (edge, tile) => Math.max(edge, tile.y + tile.height),
        Number.NEGATIVE_INFINITY,
      );
    if (bottom) {
      // Same-level peers use a shallow arc in the available gap.
      const depth = Math.min(
        12 + Math.abs(from.x - to.x) / 85,
        23,
        Math.max(5, below - from.y - 3),
      );
      path = `M${coordinate(from)} C${from.x} ${from.y + depth} ${to.x} ${to.y + depth} ${coordinate(to)}`;
      labelX = (from.x + to.x) / 2;
      labelY = from.y + depth * 0.75;
    } else if (obstructed) {
      const bounds = [start.column * laneWidth, (start.column + 1) * laneWidth];
      const useLeft =
        Math.abs(from.x - bounds[0]) + Math.abs(to.x - bounds[0]) <
        Math.abs(from.x - bounds[1]) + Math.abs(to.x - bounds[1]);
      const side = useLeft ? 0 : 1;
      const key = `${start.column}:${side}`;
      const track = outerTracks.get(key) ?? 0;
      outerTracks.set(key, track + 1);
      const gutter =
        bounds[side] +
        (side === 0 ? 1 : -1) * (5 + (track * 3) / (1 + track * 0.1));
      const clearance = 9 + (track * 2) / (1 + track * 0.2);
      const departure = Math.min(clearance, Math.max(4, below - from.y - 3));
      const arrival = Math.min(clearance, Math.max(4, to.y - above - 3));
      path = smoothPath([
        from,
        { x: from.x, y: from.y + departure },
        { x: gutter, y: from.y + departure },
        { x: gutter, y: to.y - arrival },
        { x: to.x, y: to.y - arrival },
        to,
      ]);
      labelX = (to.x + gutter) / 2;
      labelY = to.y - arrival;
    }
    const label = { x: labelX, y: labelY };
    const secondary =
      (obstructed || bottom) && (crowded.get(start.column)?.length ?? 0) > 4;
    const showCount =
      !secondary &&
      labels.every(
        (p) => Math.abs(p.x - label.x) > 40 || Math.abs(p.y - label.y) > 16,
      );
    if (showCount) labels.push(label);
    return {
      bundle,
      path,
      label,
      showCount,
      secondary,
      source: from,
      target: to,
    };
  });
}
