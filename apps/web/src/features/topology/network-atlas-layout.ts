import { hierarchy, tree } from "d3-hierarchy";
import type { S } from "./query";

type Group = S["TopologyGroup"];
type Plane = S["TopologyAtlasPlane"];
type Bundle = S["TopologyBundle"];
export type AtlasTier = NonNullable<Group["atlas_tier"]>;
type Cell = { key: string; children?: Cell[]; group?: Group };
type Point = { x: number; y: number };
export type AtlasEdge = {
  bundle: Bundle;
  points: Point[];
  label: Point;
  showLabel: boolean;
};
export const atlasNodeWidth = 168;
export const atlasNodeHeight = 38;
const tiers: AtlasTier[] = [
  "core",
  "spine",
  "edge",
  "switches",
  "endpoints",
  "other",
];
const natural = new Intl.Collator("en", { numeric: true });
const tierOf = (g: Group): AtlasTier => g.atlas_tier ?? "other";
type Partition = {
  pod: string;
  y: number;
  height: number;
  units: { key: string; y: number; height: number }[];
  hasUnits: boolean;
};

// Containment positions are independent of connection topology.
export function networkAtlasLayout(
  planes: Plane[],
  groups: Group[],
  bundles: Bundle[],
  sceneWidth = 0,
) {
  const nodes = new Map<
    string,
    { group: Group; x: number; y: number; column: number; band: number }
  >();
  const sections: {
    plane: Plane;
    top: number;
    height: number;
    columns: { tier: AtlasTier; x: number }[];
    partitions: Partition[];
  }[] = [];
  const planeGroups = groupByKey(groups, (group) => group.atlas_plane ?? "");
  const width = Math.max(
    838,
    sceneWidth,
    ...planes.map(
      (p) => new Set(planeGroups.get(p.key)?.map(tierOf)).size * 232 + 138,
    ),
  );
  let y = 0;
  for (const plane of planes) {
    const source = planeGroups.get(plane.key);
    if (!source?.length) continue;
    const keys = tiers.filter((tier) => source.some((g) => tierOf(g) === tier));
    const step = (width - 157) / keys.length;
    const columns = keys.map((tier, i) => ({ tier, x: 148 + i * step }));
    const pods = [...groupByKey(source, (group) => group.compute_pod ?? "")];
    const partitionOrder = ([pod, members]: [string, Group[]]) =>
      pod
        ? 1
        : members.some((g) => tierOf(g) === "core" || tierOf(g) === "spine")
          ? 0
          : 2;
    pods.sort(
      (a, b) =>
        partitionOrder(a) - partitionOrder(b) || natural.compare(a[0], b[0]),
    );
    let offset = y + 41;
    const partitions: Partition[] = [];
    for (const [pod, subset] of pods) {
      const units = [
        ...groupByKey(subset, (group) => group.compute_unit ?? ""),
      ];
      units.sort(
        (a, b) => Number(!a[0]) - Number(!b[0]) || natural.compare(a[0], b[0]),
      );
      const hasUnits = units.some(([unit]) => !!unit);
      const part: Partition = {
        pod,
        y: offset,
        height: 0,
        units: [],
        hasUnits,
      };
      offset += pod ? 36 : 13;
      for (const [unit, unitGroups] of units) {
        const root = hierarchy<Cell>({
          key: unit,
          children: keys
            .map((tier) => ({
              key: tier,
              children: unitGroups
                .filter((g) => tierOf(g) === tier)
                .sort(
                  (a, b) =>
                    natural.compare(a.label, b.label) ||
                    natural.compare(a.group_id, b.group_id),
                )
                .map((group) => ({ key: group.group_id, group })),
            }))
            .filter((branch) => branch.children.length),
        });
        const leaves = tree<Cell>().nodeSize([49, 1])(root).leaves();
        const rows = new Map<AtlasTier, number>();
        const band = offset;
        for (const leaf of leaves.sort((a, b) => a.x - b.x)) {
          const group = leaf.data.group;
          if (!group) continue;
          const tier = tierOf(group),
            column = keys.indexOf(tier),
            row = rows.get(tier) ?? 0;
          rows.set(tier, row + 1);
          nodes.set(group.group_id, {
            group,
            x: columns[column].x,
            y: band + 15 + row * 49,
            column,
            band,
          });
        }
        const height = Math.max(...rows.values(), 1) * 49 + 20;
        part.units.push({ key: unit, y: band, height });
        offset += height + 9;
      }
      part.height = offset - part.y + 3;
      partitions.push(part);
      offset += 15;
    }
    sections.push({ plane, top: y, height: offset - y, columns, partitions });
    y = offset + 8;
  }

  const edges: AtlasEdge[] = [];
  const laneUse = new Map<string, number>();
  const tags: Point[] = [];
  for (const b of [...bundles].sort(
    (a, z) =>
      z.connection_count - a.connection_count ||
      a.bundle_id.localeCompare(z.bundle_id),
  )) {
    const a = nodes.get(b.source_group_id),
      z = nodes.get(b.target_group_id);
    if (!a || !z || b.internal) continue;
    const [left, right] =
      a.column < z.column || (a.column === z.column && a.y <= z.y)
        ? [a, z]
        : [z, a];
    const laneKey = JSON.stringify([
      left.group.atlas_plane,
      left.column,
      right.column,
    ]);
    const lane = laneUse.get(laneKey) ?? 0;
    laneUse.set(laneKey, lane + 1);
    const pinOffset = ((lane % 7) - 3) * 3;
    const exit = left.x + atlasNodeWidth;
    const entry =
      left.column === right.column ? right.x + atlasNodeWidth : right.x;
    const y1 = left.y + atlasNodeHeight / 2 + pinOffset,
      y2 = right.y + atlasNodeHeight / 2 - pinOffset;
    const laneX = exit + 13 + (lane % 7) * 4;
    const points = [
      { x: exit, y: y1 },
      { x: laneX, y: y1 },
    ];
    if (right.column - left.column > 1) {
      const bridgeY = Math.min(left.band, right.band) + 3 + (lane % 7);
      points.push(
        { x: laneX, y: bridgeY },
        { x: entry - 12, y: bridgeY },
        { x: entry - 12, y: y2 },
      );
    } else {
      points.push({ x: laneX, y: y2 });
    }
    points.push({ x: entry, y: y2 });
    const slots = points.slice(1).flatMap((p, i) => {
      const prev = points[i];
      if (p.y !== prev.y || Math.abs(p.x - prev.x) < 44) return [];
      const start = Math.min(p.x, prev.x),
        end = Math.max(p.x, prev.x);
      return [0.5, 0.73, 0.27].map((fraction) => ({
        x: start + (end - start) * fraction,
        y: p.y,
      }));
    });
    const open = slots.find((slot) =>
      tags.every(
        (tag) => Math.abs(slot.x - tag.x) > 43 || Math.abs(slot.y - tag.y) > 19,
      ),
    );
    const label = open ?? slots[0] ?? { x: laneX, y: (y1 + y2) / 2 };
    if (open) tags.push(open);
    edges.push({ bundle: b, points, label, showLabel: !!open });
  }
  return {
    width,
    height: Math.max(162, y),
    sections,
    nodes: [...nodes.values()],
    edges,
  };
}

function groupByKey<T>(items: T[], keyOf: (item: T) => string) {
  const result = new Map<string, T[]>();
  for (const item of items) {
    const key = keyOf(item);
    const group = result.get(key);
    if (group) group.push(item);
    else result.set(key, [item]);
  }
  return result;
}
