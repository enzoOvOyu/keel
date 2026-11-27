import { hierarchy } from "d3-hierarchy";
import type { S } from "./query";

export type FabricPlane = S["TopologyAtlasPlane"];
type Group = S["TopologyGroup"];
type Bundle = S["TopologyBundle"];
type Tier = NonNullable<Group["atlas_tier"]>;
type Point = { x: number; y: number };
type Tile = Point & {
  width: number;
  height: number;
  groups: Group[];
  column: number;
};
export type Wire = {
  bundle: Bundle;
  points: Point[];
  label: Point;
  showCount: boolean;
};
export type NetworkDomain =
  "compute" | "cpu" | "storage" | "management" | "other";

export function networkDomain(plane: FabricPlane): NetworkDomain {
  switch (plane.network_kind) {
    case "compute":
      return "compute";
    case "cpu":
      return "cpu";
    case "storage":
    case "storage_shared":
      return "storage";
    case "inband":
    case "oob":
      return "management";
    default:
      return "other";
  }
}

function fabricKey(plane: FabricPlane) {
  if (plane.fabric_id)
    return JSON.stringify([plane.fabric_id, plane.technology]);
  if (
    (plane.plane === "A" || plane.plane === "B") &&
    plane.key.startsWith('["plane",')
  ) {
    const [, technology, fabric] = JSON.parse(plane.key) as string[];
    if (fabric) return JSON.stringify([technology, fabric]);
  }
  return plane.key;
}

function group<T, K>(values: T[], keyFor: (value: T) => K) {
  const result = new Map<K, T[]>();
  for (const value of values) {
    const key = keyFor(value);
    const existing = result.get(key);
    if (existing) existing.push(value);
    else result.set(key, [value]);
  }
  return result;
}

export function groupFabrics(planes: FabricPlane[]) {
  return new Map(
    [...group(planes, networkDomain)].map(([domain, members]) => [
      domain,
      group(members, fabricKey),
    ]),
  );
}

const tiers: Tier[] = [
  "core",
  "spine",
  "edge",
  "switches",
  "endpoints",
  "other",
];
const sort = new Intl.Collator("en", { numeric: true });
const tierOf = (item: Group) => item.atlas_tier ?? "other";
export const deviceHeight = 33;

export function layoutFabric(
  planes: FabricPlane[],
  groups: Group[],
  bundles: Bundle[],
  availableWidth: number,
) {
  const ordered = [...planes].sort(
    (a, b) =>
      sort.compare(a.plane ?? "", b.plane ?? "") || sort.compare(a.key, b.key),
  );
  const width = Math.max(
    ordered.length > 1 ? ordered.length * 205 : 230,
    availableWidth,
  );
  const shared = group(
    groups.filter((g) => g.atlas_shared_endpoint_key),
    (g) => g.atlas_shared_endpoint_key!,
  );
  const common =
    ordered.some((p) => p.plane === "A") && ordered.some((p) => p.plane === "B")
      ? [...shared.values()].filter(
          (pair) =>
            pair.length === 2 && pair[0].atlas_plane !== pair[1].atlas_plane,
        )
      : [];
  const commonIds = new Set(
    common.flatMap((pair) => pair.map((g) => g.group_id)),
  );
  const columns = ordered.map((plane) =>
    group(
      groups.filter(
        (g) => g.atlas_plane === plane.key && !commonIds.has(g.group_id),
      ),
      tierOf,
    ),
  );
  const laneWidth = width / Math.max(1, ordered.length);
  const tiles: Tile[] = [];
  const labels: { tier: Tier; x: number; y: number }[] = [];
  const positions = new Map<string, Tile>();
  const yStart = 56;
  let y = yStart;

  function place(
    items: Group[][],
    origin: number,
    range: number,
    top: number,
    column: number,
  ) {
    if (!items.length) return 0;
    const across = Math.min(
      items.length,
      Math.max(1, Math.floor((range - 31) / 176)),
    );
    const pitch = (range - 34) / across;
    const cardWidth = Math.min(228, pitch - 16);
    items.forEach((members, i) => {
      const tile = {
        x: Math.round(
          origin + 17 + ((i % across) + 0.5) * pitch - cardWidth / 2,
        ),
        y: top + Math.floor(i / across) * 52,
        width: cardWidth,
        height: deviceHeight,
        groups: members,
        column,
      };
      tiles.push(tile);
      members.forEach((member) => positions.set(member.group_id, tile));
    });
    return Math.ceil(items.length / across) * 52;
  }

  for (const tier of tiers) {
    let height = 0;
    columns.forEach((members, column) => {
      const band = members.get(tier);
      if (!band?.length) return;
      const location = (g: Group) =>
        [g.compute_pod, g.compute_unit].filter(Boolean).join(" / ");
      const tree = hierarchy<{
        name: string;
        children?: { name: string; groups: Group[] }[];
        groups?: Group[];
      }>(
        {
          name: tier,
          children: [...group(band, location)].map(([name, groups]) => ({
            name,
            groups,
          })),
        },
        (branch) => branch.children,
      ).sort((a, b) => sort.compare(a.data.name, b.data.name));
      const ordered = tree
        .leaves()
        .flatMap(
          (branch) =>
            branch.data.groups?.sort(
              (a, b) =>
                sort.compare(a.label, b.label) ||
                sort.compare(a.group_id, b.group_id),
            ) ?? [],
        );

      labels.push({ tier, x: column * laneWidth + 17, y: y + 10 });
      height = Math.max(
        height,
        place(
          ordered.map((g) => [g]),
          column * laneWidth,
          laneWidth,
          y + 20,
          column,
        ),
      );
    });
    y += height ? height + 13 : 0;
  }
  const sharedTop = y;
  if (common.length) {
    common.sort((a, b) => sort.compare(a[0].label, b[0].label));
    y += 41 + place(common, 0, width, y + 38, -1);
  }
  const activeLinks = bundles.filter(
    (b) =>
      !b.internal &&
      positions.has(b.source_group_id) &&
      positions.has(b.target_group_id),
  );
  const density = group(activeLinks, (b) => b.network_scope ?? "");
  const wires: Wire[] = [];
  const channels = new Map<string, number>();
  const occupiedLabels: Point[] = [];
  for (const bundle of activeLinks) {
    const a = positions.get(bundle.source_group_id)!;
    const b = positions.get(bundle.target_group_id)!;
    const [start, end] = a.y <= b.y ? [a, b] : [b, a];
    if (start === end) continue;
    const key = `${start.column}:${start.y}`;
    const sequence = channels.get(key) ?? 0;
    channels.set(key, sequence + 1);
    const offset = (sequence % 5) * 2;
    const sameRow = start.y === end.y;
    const sharedEnd = end.column === -1;
    const side = ordered[start.column]?.plane;
    const x1 = Math.round(start.x + start.width / 2) + offset - 9;
    const x2 =
      Math.round(
        end.x + end.width * (sharedEnd ? (side === "A" ? 0.26 : 0.74) : 0.5),
      ) + (sharedEnd ? 0 : offset - 9);
    const y1 = start.y + start.height;
    const y2 = sameRow ? end.y + end.height : end.y;
    const exit = y1 + 6 + offset;
    const entry = y2 - 6 - offset;
    const hasIntermediate = tiles.some(
      (tile) =>
        (tile.column === start.column || tile.column === -1) &&
        tile.y > start.y &&
        tile.y < end.y,
    );
    const deeperShared = sharedEnd && end.y > sharedTop + 38;
    const gutter = deeperShared
      ? side === "A"
        ? 7 + offset / 3
        : width - 7 - offset / 3
      : start.column * laneWidth +
        (sequence % 2 ? 7 + offset / 3 : laneWidth - 7 - offset / 3);
    const bend =
      sharedEnd && !deeperShared
        ? sharedTop + 27 + (side === "A" ? -4 : 4)
        : entry;
    const points = [
      { x: x1, y: y1 },
      { x: x1, y: exit },
    ];
    if (!sameRow && hasIntermediate)
      points.push({ x: gutter, y: exit }, { x: gutter, y: bend });
    const trunkY = !sameRow && hasIntermediate ? bend : exit;
    points.push({ x: x2, y: trunkY }, { x: x2, y: y2 });
    const label =
      Math.abs(x1 - x2) > 66 && !hasIntermediate
        ? { x: (x1 + x2) / 2, y: exit }
        : { x: x1, y: Math.min(exit + 15, y2 - 13) };
    const showCount =
      ((density.get(bundle.network_scope ?? "")?.length ?? 0) <= 7 ||
        sequence === 0) &&
      occupiedLabels.every(
        (p) => Math.abs(label.x - p.x) > 39 || Math.abs(label.y - p.y) > 16,
      );
    if (showCount) occupiedLabels.push(label);
    wires.push({ bundle, points, label, showCount });
  }
  return {
    width,
    height: Math.max(y + 4, 122),
    tiles,
    labels,
    wires,
    sharedTop,
    hasShared: common.length > 0,
    lanes: ordered.map((plane, i) => ({
      plane,
      x: i * laneWidth,
      width: laneWidth,
    })),
  };
}

export function wirePath({ points }: Wire) {
  return points.map((p, i) => `${i ? "L" : "M"}${p.x} ${p.y}`).join(" ");
}
