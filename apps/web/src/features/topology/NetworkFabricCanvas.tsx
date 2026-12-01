import { ArrowUpRight, Network, Server } from "lucide-react";
import {
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import type { S } from "./query";
import { useEngineeringCopy } from "./CablingTraceShared";
import { atlasName, atlasTechnology } from "./network-atlas-labels";
import {
  groupFabrics,
  layoutFabric,
  type FabricPlane,
  type NetworkDomain,
} from "./network-fabric-layout";

type Group = S["TopologyGroup"];
type Bundle = S["TopologyBundle"];
type Copy = ReturnType<typeof useEngineeringCopy>;
const domainOrder: NetworkDomain[] = [
  "compute",
  "cpu",
  "storage",
  "management",
  "other",
];
const domainNames: Record<NetworkDomain, [string, string]> = {
  compute: ["计算网络", "Compute Fabric"],
  cpu: ["CPU 网络", "CPU Fabric"],
  storage: ["存储网络", "Storage Fabric"],
  management: ["管理网络", "Management Fabric"],
  other: ["其他网络关系", "Other network relationships"],
};
const tierNames: Record<NonNullable<Group["atlas_tier"]>, [string, string]> = {
  core: ["核心 / Super Spine", "Core / Super Spine"],
  spine: ["Spine", "Spine"],
  edge: ["接入层", "Access"],
  switches: ["交换层", "Switching"],
  endpoints: ["终端接入", "Endpoints"],
  other: ["其他设备", "Other devices"],
};

type Props = {
  planes: FabricPlane[];
  groups: Group[];
  bundles: Bundle[];
  planeKey?: string;
  selectedGroup?: string | null;
  selectedBundle?: string | null;
  focusedGroup?: string | null;
  neighborhood?: ReactNode;
  onPlane: (key: string) => void;
  selectGroup: (g: Group) => void;
  selectBundle: (b: Bundle) => void;
};

function groupName(g: Group, c: Copy) {
  if (g.ci_id || g.parent_ci_id) return g.label;
  switch (g.role) {
    case "cpu_compute":
    case "cpu_server":
      return c("CPU 节点", "CPU nodes");
    case "gpu_compute":
    case "gpu_server":
      return c("GPU 节点", "GPU nodes");
    case "management_server":
      return c("管理节点", "Management hosts");
    case "storage_server":
      return c("存储节点", "Storage nodes");
    default:
      return g.label.replaceAll("_", " ");
  }
}

export function NetworkFabricCanvas(props: Props) {
  const c = useEngineeringCopy();
  const canvas = useRef<HTMLDivElement>(null);
  const servicesRef = useRef<HTMLDivElement>(null);
  const [overviewHeight, setOverviewHeight] = useState(0);
  useLayoutEffect(() => {
    const serviceColumn = servicesRef.current;
    const element = canvas.current;
    if (!serviceColumn || !element) return;
    const measure = () =>
      setOverviewHeight(
        element.clientWidth > 950 ? serviceColumn.offsetHeight : 0,
      );
    const observer = new ResizeObserver(measure);
    observer.observe(serviceColumn);
    observer.observe(element);
    measure();
    return () => observer.disconnect();
  }, [props.planeKey, props.planes.length]);
  const [visibleFabrics, setVisibleFabrics] = useState<Record<string, string>>(
    {},
  );
  const hasPlanes = props.planes.length > 0;
  useLayoutEffect(() => {
    const element = canvas.current;
    if (!element) return;
    const footer = element.parentElement?.querySelector(".atlas-map-foot");
    const header = element.closest(".topology-workspace");
    const measure = () => {
      const top = element.getBoundingClientRect().top;
      const footerHeight = footer?.getBoundingClientRect().height ?? 44;
      const available = window.innerHeight - top - footerHeight - 24;
      element.style.setProperty(
        "--fabric-viewport-height",
        `${Math.max(available, 190)}px`,
      );
    };
    const observer = new ResizeObserver(measure);
    const observed = [
      header?.firstElementChild,
      header?.querySelector(".atlas-toolbar"),
      footer,
    ];
    observed.forEach((node) => node && observer.observe(node));
    window.addEventListener("resize", measure);
    measure();
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", measure);
    };
  }, [hasPlanes]);
  const fabrics = useMemo(() => groupFabrics(props.planes), [props.planes]);
  if (!fabrics.size)
    return (
      props.neighborhood ?? (
        <div className="atlas-empty">
          <Network />
          {c(
            "当前快照没有登记的网络关系",
            "No registered network relationships in this snapshot",
          )}
        </div>
      )
    );
  function showDomain(domain: NetworkDomain) {
    const sections = fabrics.get(domain);
    if (!sections) return null;
    const all = [...sections];
    const kinds = domain === "management" ? ["inband", "oob"] : [domain];
    return (
      <section key={domain} className="fabric-domain" data-domain={domain}>
        <h2>{c(...domainNames[domain])}</h2>
        <div className="fabric-domain-body">
          {kinds.map((kind) => {
            const choices =
              kind === domain
                ? all
                : all.filter(([, planes]) => planes[0]?.network_kind === kind);
            if (!choices.length) return null;
            const selected =
              choices.find(([key]) => key === visibleFabrics[kind]) ??
              choices.find(
                ([, planes]) =>
                  planes.some((p) => p.plane === "A") &&
                  planes.some((p) => p.plane === "B"),
              ) ??
              choices[0];
            return (
              <div key={kind} className="fabric-domain-pane">
                {choices.length > 1 && (
                  <div
                    className="fabric-fabric-picker"
                    aria-label={c("此区域的 Fabric", "Fabrics in this area")}
                  >
                    {choices.map(([key, planes]) => (
                      <button
                        type="button"
                        key={key}
                        title={
                          planes.length > 1
                            ? planes[0].label
                            : atlasName(planes[0], c)
                        }
                        aria-pressed={selected[0] === key}
                        onClick={() =>
                          setVisibleFabrics((previous) => ({
                            ...previous,
                            [kind]: key,
                          }))
                        }
                      >
                        {planes.length > 1
                          ? planes[0].label
                          : atlasName(planes[0], c)}
                      </button>
                    ))}
                  </div>
                )}
                <FabricDiagram
                  {...props}
                  key={selected[0]}
                  planes={selected[1]}
                  compact={!props.planeKey}
                  minimumHeight={
                    domain === "compute" && !fabrics.has("cpu")
                      ? Math.max(0, overviewHeight - 70)
                      : 0
                  }
                />
              </div>
            );
          })}
        </div>
      </section>
    );
  }

  const focus = props.planeKey;
  const main = domainOrder.filter(
    (domain) => domain === "compute" || domain === "cpu",
  );
  const auxiliary = domainOrder.filter(
    (domain) => domain === "storage" || domain === "management",
  );
  const split =
    !focus &&
    main.some((domain) => fabrics.has(domain)) &&
    auxiliary.some((domain) => fabrics.has(domain));
  return (
    <div
      ref={canvas}
      className={`fabric-canvas ${focus ? "fabric-focused" : ""} ${props.neighborhood ? "has-neighborhood" : ""}`}
      aria-label={c("网络架构画布", "Network architecture canvas")}
    >
      <div className="fabric-map-context">
        <div className={`fabric-board ${split ? "fabric-board-split" : ""}`}>
          {split ? (
            <>
              <div className="fabric-board-main">{main.map(showDomain)}</div>
              <div className="fabric-board-services" ref={servicesRef}>
                {auxiliary.map(showDomain)}
              </div>
            </>
          ) : (
            domainOrder.filter((domain) => domain !== "other").map(showDomain)
          )}
        </div>
        {showDomain("other")}
      </div>
      {props.neighborhood}
    </div>
  );
}

function FabricDiagram({
  compact,
  minimumHeight,
  planes,
  groups,
  bundles,
  planeKey,
  selectedGroup,
  selectedBundle,
  focusedGroup,
  onPlane,
  selectGroup,
  selectBundle,
}: Props & { compact: boolean; minimumHeight: number }) {
  const c = useEngineeringCopy();
  const viewport = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(0);
  const [hover, setHover] = useState<string>();
  const [hoveredGroup, setHoveredGroup] = useState<Group[]>();
  const [allLinks, setAllLinks] = useState(false);
  const layout = useMemo(() => {
    const keys = new Set(planes.map((p) => p.key));
    return layoutFabric(
      planes,
      groups.filter((g) => keys.has(g.atlas_plane ?? "")),
      bundles,
      width,
      compact,
      minimumHeight,
    );
  }, [planes, groups, bundles, width, compact, minimumHeight]);
  useLayoutEffect(() => {
    const element = viewport.current;
    if (!element) return;
    const measure = () => setWidth(element.clientWidth);
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    measure();
    return () => observer.disconnect();
  }, []);
  useLayoutEffect(() => {
    if (focusedGroup)
      viewport.current
        ?.querySelector("[data-focused=true]")
        ?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [focusedGroup, layout.tiles]);

  const selected = bundles.find(
    (b) => b.bundle_id === (hover ?? selectedBundle),
  );
  const group = layout.tiles.find((tile) =>
    tile.groups.some((g) => g.group_id === selectedGroup),
  )?.groups;
  const hotGroups = new Set(
    (hoveredGroup ?? group ?? []).map((g) => g.group_id),
  );
  const related = (b: Bundle) =>
    hotGroups.has(b.source_group_id) || hotGroups.has(b.target_group_id);
  const shown = layout.wires.filter(
    (wire) =>
      allLinks ||
      !wire.secondary ||
      related(wire.bundle) ||
      selected?.bundle_id === wire.bundle.bundle_id,
  );
  const hiddenLinks = layout.wires.filter((wire) => wire.secondary).length;
  const players = new Set([
    ...hotGroups,
    focusedGroup,
    selected?.source_group_id,
    selected?.target_group_id,
    ...shown
      .filter((w) => related(w.bundle))
      .flatMap(({ bundle }) => [
        bundle.source_group_id,
        bundle.target_group_id,
      ]),
  ]);
  return (
    <div className="fabric-diagram" data-compact={compact} ref={viewport}>
      <div
        className="fabric-diagram-world"
        style={{ minWidth: layout.width, height: layout.height }}
      >
        {layout.lanes.map(({ plane, x, width }) => {
          const title = atlasName(plane, c);
          const info = `${plane.device_count.toLocaleString()} ${c("台设备", "devices")} · ${plane.connection_count.toLocaleString()} ${c("条端接", "links")}`;
          const technology = plane.technology
            ? [atlasTechnology(plane.technology), plane.planned_rocev2_links ? c(`规划 RoCEv2 · ${plane.planned_rocev2_links} 条`, `Planned RoCEv2 · ${plane.planned_rocev2_links} links`) : ""].filter(Boolean).join(" · ")
            : "";
          return (
            <div
              className="fabric-lane"
              key={plane.key}
              data-plane={plane.plane}
              style={{ left: x, width }}
            >
              {planeKey ? (
                <div className="fabric-plane-title">
                  <strong>{title}</strong>
                  <span>{[technology, info].filter(Boolean).join(" · ")}</span>
                </div>
              ) : (
                <button
                  className="fabric-plane-title"
                  type="button"
                  title={title}
                  aria-label={title}
                  onClick={() => onPlane(plane.key)}
                >
                  <strong>{title}</strong>
                  <span>{[technology, info].filter(Boolean).join(" · ")}</span>
                  <ArrowUpRight size={14} aria-hidden="true" />
                </button>
              )}
            </div>
          );
        })}
        {layout.hasShared && (
          <div
            className="fabric-shared"
            style={{
              top: layout.sharedTop,
              height: layout.height - layout.sharedTop - 5,
            }}
          >
            <Server size={14} aria-hidden="true" />
            <strong>
              {c(
                "双平面接入 · 同一设备的独立端口",
                "Dual-plane access · distinct ports on the same devices",
              )}
            </strong>
          </div>
        )}
        {layout.labels.map(({ tier, x, y }) => (
          <span
            className="fabric-tier"
            key={`${tier}:${x}`}
            style={{ left: x, top: y - 12 }}
          >
            {c(...tierNames[tier])}
          </span>
        ))}
        <svg
          className="fabric-wires"
          width={layout.width}
          height={layout.height}
        >
          {shown.map((wire) => {
            const { bundle } = wire;
            const label = `${bundle.connection_count} ${c("条端接", "terminations")} · ${bundle.media_type}`;
            const picked = selected?.bundle_id === bundle.bundle_id;
            const active = picked || (!selected && related(bundle));
            const dim = selected
              ? !picked
              : hotGroups.size > 0 && !related(bundle);
            const side = planes.find(
              (p) => p.key === bundle.network_scope,
            )?.plane;
            return (
              <g
                key={bundle.bundle_id}
                data-side={side}
                data-active={active}
                data-dim={dim}
                className="fabric-wire"
                role="button"
                tabIndex={0}
                aria-label={label}
                aria-pressed={selectedBundle === bundle.bundle_id}
                onPointerEnter={() => setHover(bundle.bundle_id)}
                onPointerLeave={() => setHover(undefined)}
                onClick={() => selectBundle(bundle)}
                onKeyDown={(e) => {
                  if (e.key !== "Enter" && e.key !== " ") return;
                  e.preventDefault();
                  selectBundle(bundle);
                }}
              >
                <title>{label}</title>
                <path className="fabric-wire-target" d={wire.path} />
                <path
                  className="fabric-wire-line"
                  d={wire.path}
                  strokeWidth={Math.min(
                    2.8,
                    1 + Math.log2(bundle.connection_count + 1) * 0.22,
                  )}
                />
                {active && (
                  <>
                    <circle
                      className="fabric-edge-anchor"
                      cx={wire.source.x}
                      cy={wire.source.y}
                      r="3"
                    />
                    <circle
                      className="fabric-edge-anchor"
                      cx={wire.target.x}
                      cy={wire.target.y}
                      r="3"
                    />
                  </>
                )}
                {((wire.showCount && !dim) || picked) && (
                  <text
                    x={wire.label.x}
                    y={wire.label.y + 3}
                    textAnchor="middle"
                  >
                    {bundle.connection_count.toLocaleString()}
                  </text>
                )}
              </g>
            );
          })}
        </svg>
        {layout.tiles.map(
          ({ groups: members, x, y, width, height, column }) => {
            const item = members[0];
            const label = groupName(item, c);
            const cpuHost =
              (item.ci_id || item.parent_ci_id) &&
              (item.role === "cpu_compute" || item.role === "cpu_server");
            const unit = item.compute_unit?.split("/").at(-1);
            const details = [label, item.compute_pod, unit]
              .filter(Boolean)
              .join(" · ");
            const name = `${details} · ${item.asset_count} ${c("台设备", "devices")}`;
            return (
              <button
                type="button"
                key={item.group_id}
                className="fabric-device"
                style={{ left: x, top: y, width, height }}
                title={name}
                aria-label={name}
                data-common={column === -1}
                data-focused={
                  !!focusedGroup &&
                  members.some((g) => g.group_id === focusedGroup)
                }
                data-active={members.some((g) => players.has(g.group_id))}
                onPointerEnter={() => setHoveredGroup(members)}
                onPointerLeave={() => setHoveredGroup(undefined)}
                onFocus={() => setHoveredGroup(members)}
                onBlur={() => setHoveredGroup(undefined)}
                onClick={() => selectGroup(item)}
              >
                {column === -1 && (
                  <>
                    <i className="fabric-socket socket-a" />
                    <i className="fabric-socket socket-b" />
                  </>
                )}
                {cpuHost && <small className="fabric-device-role">CPU</small>}
                <span>{label}</span>
                {unit && <small className="fabric-device-role">{unit}</small>}
                <b>{item.asset_count.toLocaleString()}</b>
              </button>
            );
          },
        )}
        {!layout.tiles.length && (
          <p className="fabric-diagram-empty">
            {planes[0]?.key === "hardware:nvlink"
              ? c("打开查看柜内互联", "Open rack interconnect")
              : c("展开此网络查看成员", "Open this network to see members")}
          </p>
        )}
      </div>
      {hiddenLinks > 0 && (
        <button
          type="button"
          className="fabric-link-disclosure"
          aria-pressed={allLinks}
          onClick={() => setAllLinks(!allLinks)}
        >
          {allLinks
            ? c("收起密集连线", "Collapse dense links")
            : c(
                `展开 ${hiddenLinks} 束连线`,
                `Show ${hiddenLinks} more bundles`,
              )}
        </button>
      )}
    </div>
  );
}
