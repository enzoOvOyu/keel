import { hierarchy, tree } from "d3-hierarchy";
import type { S } from "./query";

type Group = S["TopologyGroup"];
type Plane = S["TopologyAtlasPlane"];
type Bundle = S["TopologyBundle"];
export type AtlasTier = NonNullable<Group["atlas_tier"]>;
type Cell = { key: string; children?: Cell[]; group?: Group };
type Point = { x: number; y: number };
export type AtlasEdge = { bundle: Bundle; points: Point[]; label: Point };
export const atlasNodeWidth = 142;
export const atlasNodeHeight = 37;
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

function tierOrder(a: Group, b: Group) {
  return (
    natural.compare(a.compute_unit ?? "", b.compute_unit ?? "") ||
    natural.compare(a.label, b.label) ||
    natural.compare(a.group_id, b.group_id)
  );
}

// Only containment is a hierarchy. CMDB bundle endpoints supply all connectivity.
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
    partitions: { pod: string; y: number; height: number; units: string[] }[];
  }[] = [];
  const planeGroups = new Map<string, Group[]>();
  for (const g of groups) {
    if (!g.atlas_plane) continue;
    const list = planeGroups.get(g.atlas_plane) ?? [];
    list.push(g);
    planeGroups.set(g.atlas_plane, list);
  }
  const width = Math.max(
    840,
    sceneWidth,
    ...planes.map(
      (p) => new Set(planeGroups.get(p.key)?.map(tierOf)).size * 204 + 152,
    ),
  );
  let y = 0;
  for (const plane of planes) {
    const source = planeGroups.get(plane.key);
    if (!source?.length) continue;
    const keys = tiers.filter((tier) => source.some((g) => tierOf(g) === tier));
    const step = Math.max(174, (width - 147) / keys.length);
    const columns = keys.map((tier, i) => ({ tier, x: 124 + i * step }));
    const scoped = new Map<string, Group[]>();
    for (const g of source) {
      const key = g.compute_pod ?? "";
      const list = scoped.get(key) ?? [];
      list.push(g);
      scoped.set(key, list);
    }
    let offset = y + 62;
    const partitions: (typeof sections)[number]["partitions"] = [];
    for (const [pod, subset] of [...scoped].sort((a, b) =>
      natural.compare(a[0], b[0]),
    )) {
      const root = hierarchy<Cell>({
        key: pod,
        children: keys
          .map((tier) => ({
            key: tier,
            children: subset
              .filter((g) => tierOf(g) === tier)
              .sort(tierOrder)
              .map((group) => ({ key: group.group_id, group })),
          }))
          .filter((branch) => branch.children.length),
      });
      const ordered = tree<Cell>().nodeSize([48, 1])(root).leaves();
      const rowsByTier = new Map<AtlasTier, number>();
      const podTop = offset;
      for (const leaf of ordered.sort((a, b) => a.x - b.x)) {
        const g = leaf.data.group;
        if (!g) continue;
        const tier = tierOf(g),
          column = keys.indexOf(tier);
        const row = rowsByTier.get(tier) ?? 0;
        rowsByTier.set(tier, row + 1);
        nodes.set(g.group_id, {
          group: g,
          x: columns[column].x,
          y: podTop + 13 + row * 53,
          column,
          band: podTop,
        });
      }
      const height = Math.max(...rowsByTier.values(), 1) * 53 + 15;
      const units = [
        ...new Set(
          subset.map((g) => g.compute_unit).filter((v): v is string => !!v),
        ),
      ].sort(natural.compare);
      partitions.push({ pod, y: podTop, height, units });
      offset += height + 10;
    }
    sections.push({
      plane,
      top: y,
      height: offset - y + 12,
      columns,
      partitions,
    });
    y = offset + 22;
  }
  const edges: AtlasEdge[] = [];
  const laneUse = new Map<string, number>();
  for (const b of bundles) {
    const a = nodes.get(b.source_group_id),
      z = nodes.get(b.target_group_id);
    if (!a || !z || b.internal) continue;
    const [left, right] = a.column <= z.column ? [a, z] : [z, a];
    const disjoint = left.column !== right.column;
    const laneKey = `${left.group.atlas_plane}:${left.column}:${right.column}`;
    const lane = laneUse.get(laneKey) ?? 0;
    laneUse.set(laneKey, lane + 1);
    const pinOffset = ((lane % 5) - 2) * 3;
    const y1 = left.y + atlasNodeHeight / 2 + pinOffset;
    const y2 = right.y + atlasNodeHeight / 2 + pinOffset;
    const laneX = left.x + atlasNodeWidth + 11 + (lane % 5) * 4;
    const leftEnd = left.x + atlasNodeWidth;
    const points: Point[] = [{ x: leftEnd, y: y1 }];
    let label = {
      x: laneX + 2,
      y: Math.min(y1, y2) + Math.abs(y1 - y2) / 2 - 4,
    };
    if (right.column - left.column > 1) {
      const bridgeY = Math.min(left.band, right.band) + 3 + (lane % 5);
      points.push(
        { x: laneX, y: y1 },
        { x: laneX, y: bridgeY },
        { x: right.x - 11, y: bridgeY },
        { x: right.x - 11, y: y2 },
      );
      label = { x: (laneX + right.x - 11) / 2, y: bridgeY - 3 };
    } else {
      points.push({ x: laneX, y: y1 }, { x: laneX, y: y2 });
      if (y1 === y2) label = { x: laneX + 4, y: y1 - 5 };
    }
    points.push({ x: disjoint ? right.x : right.x + atlasNodeWidth, y: y2 });
    edges.push({ bundle: b, points, label });
  }
  return {
    width,
    height: Math.max(162, y),
    sections,
    nodes: [...nodes.values()],
    edges,
  };
}
export type AtlasLayout = ReturnType<typeof networkAtlasLayout>;
