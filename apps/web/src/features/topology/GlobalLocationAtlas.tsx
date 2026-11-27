import { useLayoutEffect, useMemo, useRef, useState } from "react";
import { Cable, Cpu, HardDrive, Network, Server, Unplug } from "lucide-react";
import { useEngineeringCopy } from "./CablingTraceShared";
import type { S } from "./query";

type Group = S["TopologyGroup"];
type Bundle = S["TopologyBundle"];
type Point = { x: number; y: number };
type Tile = {
  group: Group;
  label: string;
  x: number;
  y: number;
  width: number;
};
const tileHeight = 59;
const rowHeight = 88;
export const locationID = (group: Group) => group.ci_id ?? group.group_id;

export function locationSections(groups: Group[], parents: Group[]) {
  const byKey = new Map(
    [...parents, ...groups].map((group) => [group.group_id, group]),
  );
  const sections = new Map<string, { label: string; groups: Group[] }>();
  for (const group of groups) {
    if (group.kind !== "rack") continue;
    const names: string[] = [];
    const seen = new Set([group.group_id]);
    let id = group.parent_group_id;
    while (id && !seen.has(id)) {
      const ancestor = byKey.get(id);
      if (!ancestor) break;
      names.unshift(ancestor.label);
      seen.add(id);
      id = ancestor.parent_group_id;
    }
    const key = names.length ? (group.parent_group_id ?? "") : "";
    const section = sections.get(key);
    if (section) section.groups.push(group);
    else sections.set(key, { label: names.join(" / "), groups: [group] });
  }
  return [...sections.values()];
}

function sharedLabelPrefix(groups: Group[]) {
  if (groups.length < 2) return "";
  const first = groups[0].label;
  let length = first.length;
  for (const group of groups.slice(1)) {
    while (length && !group.label.startsWith(first.slice(0, length))) length--;
  }
  // This shortens only presentation text. The complete label and original CI are retained.
  const boundary = first.slice(0, length).search(/[-_/.: ](?=[^-_/.: ]*$)/);
  return boundary >= 6 &&
    groups.every((group) => group.label.length > boundary + 2)
    ? first.slice(0, boundary + 1)
    : "";
}

function mapLayout(
  sections: ReturnType<typeof locationSections>,
  width: number,
) {
  const padding = 25;
  const columns = Math.max(
    1,
    Math.min(12, Math.floor((width - 2 * padding) / 128)),
  );
  const step = (width - 2 * padding) / columns;
  const tileWidth = Math.min(160, step - 19);
  const tiles = new Map<string, Tile>();
  const headings: { name: string; prefix: string; y: number }[] = [];
  let offset = 27;
  for (const section of sections) {
    const prefix = sharedLabelPrefix(section.groups);
    if (section.label || prefix) {
      headings.push({ name: section.label, prefix, y: offset });
      offset += 29;
    }
    section.groups.forEach((group, i) => {
      tiles.set(locationID(group), {
        group,
        label: group.label.slice(prefix.length),
        x: padding + ((i % columns) + 0.5) * step - tileWidth / 2,
        y: offset + Math.floor(i / columns) * rowHeight,
        width: tileWidth,
      });
    });
    offset += Math.ceil(section.groups.length / columns) * rowHeight + 5;
  }
  return { tiles, headings, height: Math.max(136, offset + 5) };
}

function mapLinks(
  data: S["TopologySubgraph"] | undefined,
  tiles: Map<string, Tile>,
) {
  const groups = new Map(
    [...(data?.groups ?? []), ...(data?.boundary_groups ?? [])].map((g) => [
      g.group_id,
      g,
    ]),
  );
  return (data?.bundles ?? []).flatMap((bundle) => {
    const a = groups.get(bundle.source_group_id);
    const b = groups.get(bundle.target_group_id);
    if (!a || !b || bundle.internal || locationID(a) === locationID(b))
      return [];
    return [
      {
        bundle,
        a,
        b,
        first: tiles.get(locationID(a)),
        last: tiles.get(locationID(b)),
      },
    ];
  });
}

function curve(a: Tile, b: Tile, slot: number) {
  const start: Point = { x: a.x + a.width / 2, y: a.y + tileHeight };
  const end: Point = { x: b.x + b.width / 2, y: b.y + tileHeight };
  const depth = 8 + (slot % 5) * 3;
  if (a.y === b.y)
    return `M ${start.x} ${start.y} C ${start.x} ${start.y + depth}, ${end.x} ${end.y + depth}, ${end.x} ${end.y}`;
  // Cross intervening rows in the margin, clear of registered location cells.
  const x = 7 + (slot % 5) * 2.6;
  const s = start.y + depth;
  const t = end.y + depth;
  return `M ${start.x} ${start.y} Q ${start.x} ${s}, ${start.x - 11} ${s} L ${x + 6} ${s} Q ${x} ${s}, ${x} ${s + Math.sign(t - s) * 6} L ${x} ${t - Math.sign(t - s) * 6} Q ${x} ${t}, ${x + 6} ${t} L ${end.x - 11} ${t} Q ${end.x} ${t}, ${end.x} ${end.y}`;
}

export function GlobalLocationAtlas({
  groups,
  parents,
  relations,
  active,
  activeBundle,
  overlay,
  select,
  selectBundle,
  unplacedCount,
  selectUnplaced,
}: {
  groups: Group[];
  parents: Group[];
  relations?: S["TopologySubgraph"];
  active: string | null;
  activeBundle: string | null;
  overlay: boolean;
  select: (group: Group) => void;
  selectBundle: (bundle: Bundle) => void;
  unplacedCount: number;
  selectUnplaced: () => void;
}) {
  const c = useEngineeringCopy();
  const viewport = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  const [hot, setHot] = useState<string | null>(null);
  useLayoutEffect(() => {
    const el = viewport.current;
    if (!el) return;
    const measure = () => setWidth(el.clientWidth);
    const observer = new ResizeObserver(measure);
    observer.observe(el);
    measure();
    return () => observer.disconnect();
  }, []);
  const layout = useMemo(
    () => mapLayout(locationSections(groups, parents), Math.max(258, width)),
    [groups, parents, width],
  );
  useLayoutEffect(() => {
    const el = viewport.current;
    const tile = active ? layout.tiles.get(active) : undefined;
    if (
      el &&
      tile &&
      (tile.y < el.scrollTop ||
        tile.y + tileHeight > el.scrollTop + el.clientHeight)
    ) {
      el.scrollTo({ top: Math.max(0, tile.y - 23), behavior: "instant" });
    }
  }, [active, layout]);
  const links = mapLinks(relations, layout.tiles);
  const plotted = links.filter((link) => link.first && link.last);
  const current = links.find(
    ({ bundle }) => bundle.bundle_id === (hot ?? activeBundle),
  );
  return (
    <div className="global-map-content">
      <div
        ref={viewport}
        className="global-map-viewport"
        aria-label={c("全局位置画布", "Global location canvas")}
      >
        {layout.tiles.size ? (
          <div
            className="global-map-world"
            style={{ minWidth: Math.max(258, width), height: layout.height }}
          >
            {overlay && plotted.length > 0 && (
              <svg
                className="global-map-links"
                width={Math.max(258, width)}
                height={layout.height}
              >
                {plotted.map(({ bundle, first, last, a, b }, i) => {
                  const selected = (hot ?? activeBundle) === bundle.bundle_id;
                  const name = `${a.label} ↔ ${b.label} · ${bundle.connection_count}`;
                  const path = curve(first!, last!, i);
                  return (
                    <g
                      key={bundle.bundle_id}
                      role="button"
                      tabIndex={0}
                      aria-label={name}
                      aria-pressed={activeBundle === bundle.bundle_id}
                      data-hot={selected}
                      onPointerEnter={() => setHot(bundle.bundle_id)}
                      onPointerLeave={() => setHot(null)}
                      onClick={() => selectBundle(bundle)}
                      onKeyDown={(event) => {
                        if (event.key !== "Enter" && event.key !== " ") return;
                        event.preventDefault();
                        selectBundle(bundle);
                      }}
                    >
                      <title>{name}</title>
                      <path className="global-map-hit" d={path} />
                      <path className="global-map-wire" d={path} />
                    </g>
                  );
                })}
              </svg>
            )}
            {layout.headings.map(({ name, prefix, y }) => (
              <span
                key={name + y}
                className="global-section-name"
                style={{ top: y }}
              >
                {name}
                {name && prefix ? " · " : ""}
                {prefix && (
                  <span title={c("编号公共前缀", "Shared label prefix")}>
                    {prefix}
                  </span>
                )}
              </span>
            ))}
            {[...layout.tiles.values()].map(({ group, label, x, y, width }) => {
              const related =
                current &&
                [locationID(current.a), locationID(current.b)].includes(
                  locationID(group),
                );
              const signals = [
                {
                  total:
                    (group.server_count ?? 0) + (group.compute_tray_count ?? 0),
                  icon: Server,
                  name: c("服务器与计算托盘", "Servers and compute trays"),
                  kind: "compute",
                },
                {
                  total: group.switch_count ?? 0,
                  icon: Network,
                  name: c("交换机", "Switches"),
                  kind: "switch",
                },
                {
                  total: group.rack_scale_system_count ?? 0,
                  icon: Cpu,
                  name: c("整柜系统", "Rack-scale systems"),
                  kind: "system",
                },
                {
                  total: group.storage_count ?? 0,
                  icon: HardDrive,
                  name: c("存储设备", "Storage devices"),
                  kind: "storage",
                },
              ].filter((item) => item.total > 0);
              const description = [
                group.label,
                ...signals.map(({ total, name }) => `${name} ${total}`),
                `${group.asset_count} ${c("台设备", "devices")}`,
              ].join(" · ");
              return (
                <button
                  type="button"
                  key={group.group_id}
                  className="global-rack-cell"
                  data-global-rack={locationID(group)}
                  aria-label={group.label}
                  title={description}
                  aria-pressed={active === locationID(group)}
                  data-related={!!related}
                  style={{ left: x, top: y, width, height: tileHeight }}
                  onClick={() => select(group)}
                >
                  <strong>{label}</strong>
                  <span className="global-rack-signals">
                    {signals
                      .slice(0, 3)
                      .map(({ total, icon: Icon, name, kind }) => (
                        <span
                          key={kind}
                          data-kind={kind}
                          title={`${name} ${total}`}
                        >
                          <Icon size={12} aria-hidden="true" />
                          {total}
                        </span>
                      ))}
                    {!signals.length && (
                      <small>
                        {group.asset_count} {c("台设备", "devices")}
                      </small>
                    )}
                  </span>
                </button>
              );
            })}
          </div>
        ) : (
          <div className="global-map-empty">
            {c(
              "当前范围没有机柜位置记录",
              "No rack locations registered in this scope",
            )}
          </div>
        )}
      </div>
      {unplacedCount > 0 && (
        <div className="global-unplaced">
          <button
            className="global-unplaced-button"
            type="button"
            aria-pressed={active === "unplaced"}
            onClick={selectUnplaced}
          >
            <Unplug size={15} aria-hidden="true" />
            {c("未定位设备", "Unplaced devices")}{" "}
            <strong>{unplacedCount}</strong>
          </button>
        </div>
      )}
      {overlay && relations && (
        <div
          className="global-connection-strip"
          aria-label={c("机柜间连接", "Inter-rack connections")}
        >
          {links.map(({ bundle, a, b }) => (
            <button
              type="button"
              key={bundle.bundle_id}
              aria-pressed={activeBundle === bundle.bundle_id}
              onFocus={() => setHot(bundle.bundle_id)}
              onBlur={() => setHot(null)}
              onPointerEnter={() => setHot(bundle.bundle_id)}
              onPointerLeave={() => setHot(null)}
              onClick={() => selectBundle(bundle)}
              title={`${a.label} ↔ ${b.label} · ${bundle.media_type}`}
            >
              <Cable size={13} aria-hidden="true" />
              <span>
                {a.label} ↔ {b.label}
              </span>
              <strong>{bundle.connection_count}</strong>
            </button>
          ))}
          {!links.length && (
            <span>
              {c(
                "当前范围没有已登记的完整跨柜端接",
                "No complete cross-rack terminations in this scope",
              )}
            </span>
          )}
        </div>
      )}
    </div>
  );
}
