import { hierarchy } from "d3-hierarchy";
import type { S } from "./query";

type Group = S["TopologyGroup"];
type Plane = S["TopologyAtlasPlane"];
type Bundle = S["TopologyBundle"];
export type AtlasTier = NonNullable<Group["atlas_tier"]>;
type Point = { x: number; y: number };
type Rect = Point & { width: number; height: number };
type Lane = { plane: Plane; source: Group[] };
type Unit = { key: string; groups: Group[] };
type Pod = { key: string; units: Unit[] };
type Node = Rect & {
  group: Group;
  lane: Rect;
  corridor: { x: number; width: number };
  row: number;
};
type Section = Rect & {
  plane: Plane;
  tiers: { tier: AtlasTier; y: number }[];
  pods: (Rect & { key: string; units: (Rect & { key: string })[] })[];
  hasGroups: boolean;
};
export type AtlasEdge = {
  bundle: Bundle;
  points: Point[];
  label: Point;
  showLabel: boolean;
};

export const atlasNodeHeight = 31;
const rowHeight = 57;
const laneGap = 12;
const tierOrder: AtlasTier[] = [
  "core",
  "spine",
  "edge",
  "switches",
  "endpoints",
  "other",
];
const tierOf = (group: Group): AtlasTier => group.atlas_tier ?? "other";
const natural = new Intl.Collator("en", { numeric: true });
const compare = (a: string, b: string) => natural.compare(a, b);
const groupOrder = (a: Group, b: Group) =>
  compare(a.label, b.label) || compare(a.group_id, b.group_id);
const networkOrder: Plane["network_kind"][] = [
  "compute",
  "infiniband",
  "storage",
  "storage_shared",
  "inband",
  "oob",
  "nvlink",
  "ethernet",
  "other",
  "unclassified",
];

function groupBy<T>(items: T[], keyOf: (item: T) => string) {
  const result = new Map<string, T[]>();
  for (const item of items) {
    const key = keyOf(item);
    const group = result.get(key);
    if (group) group.push(item);
    else result.set(key, [item]);
  }
  return result;
}

function fabricKey(plane: Plane) {
  if (plane.fabric_id)
    return JSON.stringify([plane.fabric_id, plane.technology]);
  // Older Planning revisions carry this structured identity instead of Fabric ID.
  if (
    (plane.plane === "A" || plane.plane === "B") &&
    plane.key.startsWith('["plane",')
  ) {
    const [, technology, fabric] = JSON.parse(plane.key) as string[];
    if (fabric) return JSON.stringify(["plane", technology, fabric]);
  }
  return plane.key;
}

function laneRows(lanes: Lane[], columns: number) {
  const blocks = groupBy(lanes, ({ plane }) => fabricKey(plane));
  const rows: Lane[][] = [];
  let row: Lane[] = [];
  for (const block of blocks.values()) {
    if (row.length && row.length + block.length > columns) {
      rows.push(row);
      row = [];
    }
    row.push(...block);
  }
  if (row.length) rows.push(row);
  return rows;
}

function placement(source: Group[]) {
  const registered = source.filter((g) => g.compute_pod || g.compute_unit);
  const pods: Pod[] = Array.from(
    groupBy(registered, (g) => g.compute_pod ?? ""),
    ([key, members]) => ({
      key,
      units: Array.from(
        groupBy(members, (g) => g.compute_unit ?? ""),
        ([key, groups]) => ({ key, groups }),
      ),
    }),
  );
  const root = hierarchy<{
    key: string;
    children?: Pod[] | Unit[];
    units?: Unit[];
  }>(
    { key: "", children: pods },
    (branch) => branch.children ?? branch.units,
  ).sort(
    (a, b) =>
      Number(!a.data.key) - Number(!b.data.key) ||
      compare(a.data.key, b.data.key),
  );
  return (
    root.children?.map((pod) => ({
      key: pod.data.key,
      units: pod.children?.map((unit) => unit.data as Unit) ?? [],
    })) ?? []
  );
}

function routeBundles(bundles: Bundle[], nodes: Map<string, Node>) {
  const edges: AtlasEdge[] = [];
  const labelSpots: Point[] = [];
  const channels = new Map<string, number>();
  const gutters = new Map<Node["corridor"], number>();
  const byLane = groupBy(
    [...nodes.values()],
    (node) => node.group.atlas_plane ?? "",
  );
  for (const bundle of [...bundles].sort(
    (a, b) =>
      b.connection_count - a.connection_count ||
      compare(a.bundle_id, b.bundle_id),
  )) {
    const a = nodes.get(bundle.source_group_id);
    const z = nodes.get(bundle.target_group_id);
    if (!a || !z || a.lane !== z.lane || bundle.internal) continue;
    const [upper, lower] = a.y <= z.y ? [a, z] : [z, a];
    const key = JSON.stringify([upper.group.atlas_plane, upper.row]);
    const channel = channels.get(key) ?? 0;
    channels.set(key, channel + 1);
    const offset = (channel % 5) * 3;
    const anchor = (node: Node) =>
      Math.round(node.x + node.width / 2) + offset - 6;
    const sameRow = upper.y === lower.y;
    const start = { x: anchor(upper), y: upper.y + upper.height };
    const end = { x: anchor(lower), y: lower.y + (sameRow ? lower.height : 0) };
    const exit = start.y + 7 + offset;
    const entry = end.y - 7 - offset;
    const adjacent =
      !sameRow &&
      !byLane
        .get(upper.group.atlas_plane ?? "")
        ?.some((node) => node.y > upper.y && node.y < lower.y);
    const bypass = !sameRow && !adjacent;
    const corridor =
      upper.corridor === lower.corridor ? upper.corridor : upper.lane;
    const track = gutters.get(corridor) ?? 0;
    if (bypass) gutters.set(corridor, track + 1);
    const inset = 3 + (Math.floor(track / 2) % 5) * 2.5;
    const gutter = corridor.x + (track % 2 ? inset : corridor.width - inset);
    const points = [
      start,
      { x: start.x, y: exit },
      ...(bypass
        ? [
            { x: gutter, y: exit },
            { x: gutter, y: entry },
          ]
        : []),
      { x: end.x, y: adjacent || sameRow ? exit : entry },
      end,
    ];
    const candidates = points.slice(1).flatMap((to, i) => {
      const from = points[i];
      const vertical = to.x === from.x;
      const length = Math.hypot(to.x - from.x, to.y - from.y);
      if (length < (vertical ? 26 : 36)) return [];
      return [0.5, 0.66, 0.34].map((p) => ({
        x: from.x + (to.x - from.x) * p,
        y: from.y + (to.y - from.y) * p,
      }));
    });
    const spot = candidates.find((p) =>
      labelSpots.every(
        (other) =>
          Math.abs(p.x - other.x) >= 36 || Math.abs(p.y - other.y) >= 16,
      ),
    );
    const showLabel = !!spot && (bundles.length <= 16 || channel < 2);
    if (spot && showLabel) labelSpots.push(spot);
    edges.push({
      bundle,
      points,
      label: spot ?? { x: start.x, y: exit },
      showLabel,
    });
  }
  return edges;
}

// Fabric identity determines swimlanes. Containment and roles determine coordinates independently of cables.
export function networkAtlasLayout(
  planes: Plane[],
  groups: Group[],
  bundles: Bundle[],
  sceneWidth: number,
  detail: boolean,
) {
  const byPlane = groupBy(groups, (group) => group.atlas_plane ?? "");
  const lanes = planes
    .map((plane) => ({ plane, source: byPlane.get(plane.key) ?? [] }))
    .sort(
      (a, b) =>
        networkOrder.indexOf(a.plane.network_kind) -
          networkOrder.indexOf(b.plane.network_kind) ||
        compare(a.plane.label, b.plane.label) ||
        compare(a.plane.plane ?? "", b.plane.plane ?? "") ||
        compare(a.plane.key, b.plane.key),
    );
  const minLane = 206;
  const columns = Math.max(
    2,
    Math.min(5, Math.floor((sceneWidth - laneGap) / (minLane + laneGap))),
  );
  const detailPods = detail ? placement(lanes[0]?.source ?? []) : [];
  const units = detailPods.flatMap((pod) => pod.units);
  const local = new Set(units.flatMap((unit) => unit.groups));
  const localTiers = new Set([...local].map(tierOf));
  const hasSharedTier = lanes[0]?.source.some(
    (group) => !local.has(group) && localTiers.has(tierOf(group)),
  );
  const width = Math.max(
    sceneWidth,
    detail
      ? Math.max(510, (units.length + Number(!!hasSharedTier)) * 165 + 62)
      : 2 * minLane + 3 * laneGap,
  );
  const nodes = new Map<string, Node>();
  const sections: Section[] = [];
  let offset = laneGap;
  for (const layoutRow of laneRows(lanes, columns)) {
    const laneWidth = Math.floor(
      (width - laneGap * (layoutRow.length + 1)) / layoutRow.length,
    );
    const plans = layoutRow.map((lane, index) => {
      const x = laneGap + index * (laneWidth + laneGap);
      const available = laneWidth - 38;
      const unitWidth =
        available / Math.max(1, units.length + Number(!!hasSharedTier));
      const shared = lane.source.filter((group) => !local.has(group));
      const bands = [
        {
          groups: hasSharedTier
            ? shared.filter((g) => !localTiers.has(tierOf(g)))
            : shared,
          x: x + 13,
          width: available,
          unit: undefined,
        },
        ...(hasSharedTier
          ? [
              {
                groups: shared.filter((g) => localTiers.has(tierOf(g))),
                x: x + 13,
                width: unitWidth,
                unit: undefined,
              },
            ]
          : []),
        ...units.map((unit, i) => ({
          groups: unit.groups,
          x: x + 13 + (i + Number(!!hasSharedTier)) * unitWidth,
          width: unitWidth,
          unit,
        })),
      ];
      return { lane, x, bands };
    });
    const peersByFabric = groupBy(plans, ({ lane }) => fabricKey(lane.plane));
    const tierLayouts = new Map(
      [...peersByFabric].map(([key, peers]) => {
        const tierRows = new Map<AtlasTier, { top: number; rows: number }>();
        let y = offset + 68;
        for (const tier of tierOrder) {
          const rows = Math.max(
            0,
            ...peers.flatMap(({ bands }) =>
              bands.map((band) => {
                const columns = Math.max(
                  1,
                  Math.floor(band.width / (detail ? 158 : 111)),
                );
                return Math.ceil(
                  band.groups.filter((g) => tierOf(g) === tier).length /
                    columns,
                );
              }),
            ),
          );
          if (!rows) continue;
          const startsPods =
            localTiers.has(tier) &&
            ![...tierRows.keys()].some((knownTier) =>
              localTiers.has(knownTier),
            );
          if (startsPods) y += 42;
          tierRows.set(tier, { top: y, rows });
          y += 19 + rows * rowHeight;
        }
        const height = Math.max(y - offset + 5, 134);
        return [key, { tierRows, height }] as const;
      }),
    );
    let rowExtent = 0;
    for (const { lane, x, bands } of plans) {
      const { tierRows, height } = tierLayouts.get(fabricKey(lane.plane))!;
      rowExtent = Math.max(rowExtent, height);
      const rect = { x, y: offset, width: laneWidth, height };
      const tiers: Section["tiers"] = [];
      const boxes = new Map<Unit, Rect>();
      for (const [tier, bandRows] of tierRows) {
        if (!lane.source.some((g) => tierOf(g) === tier)) continue;
        tiers.push({ tier, y: bandRows.top });
        for (const band of bands) {
          const members = band.groups.filter((g) => tierOf(g) === tier);
          if (members.length)
            putGroups(members, band, bandRows, rect, nodes, detail);
        }
      }
      // Use a single Pod/SU start below the backbone; labels occupy their own strip.
      const firstLocal = [...tierRows].find(([tier]) =>
        units.some((unit) => unit.groups.some((g) => tierOf(g) === tier)),
      );
      if (firstLocal) {
        const top = firstLocal[1].top - 36;
        for (const band of bands)
          if (band.unit) {
            boxes.set(band.unit, {
              x: band.x + 3,
              y: top + 17,
              width: band.width - 6,
              height: offset + height - top - 30,
            });
          }
      }
      const pods = detailPods.flatMap((pod) => {
        const children = pod.units.flatMap((unit) => {
          const area = boxes.get(unit);
          return area ? [{ ...area, key: unit.key }] : [];
        });
        if (!children.length) return [];
        const left = children[0];
        const right = children.at(-1)!;
        return [
          {
            key: pod.key,
            x: left.x - 3,
            y: left.y - 18,
            width: right.x + right.width - left.x + 6,
            height: left.height + 23,
            units: children,
          },
        ];
      });
      sections.push({
        ...rect,
        plane: lane.plane,
        tiers,
        pods,
        hasGroups: lane.source.length > 0,
      });
    }
    offset += rowExtent + laneGap;
  }
  return {
    width,
    height: Math.max(162, offset),
    sections,
    nodes: [...nodes.values()],
    edges: routeBundles(bundles, nodes),
  };
}

function putGroups(
  groups: Group[],
  space: { x: number; width: number; unit?: Unit },
  band: { top: number; rows: number },
  lane: Rect,
  nodes: Map<string, Node>,
  detail: boolean,
) {
  const { x, width, unit } = space;
  const columns = Math.min(
    groups.length,
    Math.max(1, Math.floor(width / (detail ? 158 : 111))),
  );
  const pitch = width / columns;
  const nodeWidth = Math.min(detail ? 176 : 150, pitch - (unit ? 29 : 12));
  groups.sort(groupOrder).forEach((group, index) => {
    const row = Math.floor(index / columns);
    nodes.set(group.group_id, {
      group,
      lane,
      corridor: unit ? space : lane,
      row: band.top + row * rowHeight,
      x: Math.round(x + ((index % columns) + 0.5) * pitch - nodeWidth / 2),
      y: band.top + 17 + row * rowHeight,
      width: nodeWidth,
      height: atlasNodeHeight,
    });
  });
}
