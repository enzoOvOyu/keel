import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import { Network } from "lucide-react";
import type { S } from "./query";
import { atlasName } from "./network-atlas-labels";
import { useEngineeringCopy } from "./CablingTraceShared";
import {
  atlasNodeHeight,
  atlasNodeWidth,
  networkAtlasLayout,
  type AtlasTier,
} from "./network-atlas-layout";
import { atlasPath, NetworkAtlasPixi } from "./NetworkAtlasPixi";

type Plane = S["TopologyAtlasPlane"];
type Group = S["TopologyGroup"];
type Bundle = S["TopologyBundle"];

const tierNames: Record<AtlasTier, [string, string]> = {
  core: ["核心／Super Spine", "Core / Super Spine"],
  spine: ["Spine", "Spine"],
  edge: ["接入／Leaf", "Access / Leaf"],
  switches: ["交换设备", "Switches"],
  endpoints: ["终端设备", "Endpoints"],
  other: ["其他设备", "Other devices"],
};

function fitLabel(value: string, length = 17) {
  return value.length > length
    ? value.slice(0, length - 9) + "…" + value.slice(-8)
    : value;
}

function keyAction(action: () => void) {
  return (event: KeyboardEvent<SVGElement>) => {
    if (event.key !== "Enter" && event.key !== " ") return;
    event.preventDefault();
    action();
  };
}

export function NetworkAtlasMap({
  planes,
  groups,
  bundles,
  selectedGroup,
  selectedBundle,
  focusedGroup,
  selectGroup,
  selectBundle,
  selectPlane,
}: {
  planes: Plane[];
  groups: Group[];
  bundles: Bundle[];
  selectedGroup?: string | null;
  selectedBundle?: string | null;
  focusedGroup?: string | null;
  selectGroup: (g: Group) => void;
  selectBundle: (b: Bundle) => void;
  selectPlane: (key: string) => void;
}) {
  const c = useEngineeringCopy();
  const scroll = useRef<HTMLDivElement>(null);
  const frame = useRef(0);
  const [camera, setCamera] = useState({
    left: 0,
    top: 0,
    width: 1,
    height: 1,
  });
  const [sceneWidth, setSceneWidth] = useState(0);
  const layout = useMemo(
    () => networkAtlasLayout(planes, groups, bundles, sceneWidth),
    [planes, groups, bundles, sceneWidth],
  );
  const [pixi, setPixi] = useState(false);
  useEffect(() => {
    const viewport = scroll.current;
    if (!viewport) return;
    const measure = () => {
      setSceneWidth((width) => Math.max(width, viewport.clientWidth));
      setCamera({
        left: viewport.scrollLeft,
        top: viewport.scrollTop,
        width: viewport.clientWidth,
        height: viewport.clientHeight,
      });
    };
    const observer = new ResizeObserver(measure);
    observer.observe(viewport);
    measure();
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame.current);
    };
  }, []);
  useEffect(() => {
    const focus = layout.nodes.find(
      ({ group }) => group.group_id === focusedGroup,
    );
    const viewport = scroll.current;
    if (!focus || !viewport) return;
    viewport.scrollTo({
      left: Math.max(0, focus.x - viewport.clientWidth / 3),
      top: Math.max(0, focus.y - viewport.clientHeight / 3),
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches
        ? "instant"
        : "smooth",
    });
  }, [focusedGroup, layout]);
  const activeBundle = bundles.find((b) => b.bundle_id === selectedBundle);
  const highlight = new Set([
    selectedGroup,
    focusedGroup,
    activeBundle?.source_group_id,
    activeBundle?.target_group_id,
  ]);
  const internal = new Set(
    bundles.filter((b) => b.internal).map((b) => b.source_group_id),
  );
  const dim = !!(selectedBundle || selectedGroup);
  const [hover, setHover] = useState<string>();
  return (
    <div
      ref={scroll}
      className="atlas-viewport"
      tabIndex={0}
      aria-label={c("网络架构画布", "Network architecture canvas")}
      onScroll={(e) => {
        const div = e.currentTarget;
        cancelAnimationFrame(frame.current);
        frame.current = requestAnimationFrame(() =>
          setCamera({
            left: div.scrollLeft,
            top: div.scrollTop,
            width: div.clientWidth,
            height: div.clientHeight,
          }),
        );
      }}
    >
      {layout.sections.length ? (
        <div
          className="atlas-world"
          style={{ minWidth: layout.width, height: layout.height }}
        >
          <svg
            className="atlas-backdrop"
            width={layout.width}
            height={layout.height}
            aria-hidden="true"
          >
            {layout.sections.map((s) => (
              <g key={s.plane.key}>
                <rect
                  className="atlas-plane-bg"
                  x="4"
                  y={s.top + 2}
                  width={layout.width - 8}
                  height={s.height - 2}
                  rx="9"
                />
                {s.partitions.map((part) => (
                  <rect
                    key={part.pod}
                    className="atlas-pod-bg"
                    x="12"
                    y={part.y}
                    width={layout.width - 24}
                    height={part.height}
                    rx="5"
                  />
                ))}
              </g>
            ))}
          </svg>
          <NetworkAtlasPixi
            edges={layout.edges}
            {...camera}
            selected={selectedBundle ?? hover}
            dim={dim}
            onReady={setPixi}
          />
          <svg
            className="atlas-geometry"
            width={layout.width}
            height={layout.height}
          >
            {layout.sections.map(({ plane, top, columns, partitions }) => (
              <g key={plane.key}>
                <g
                  className="atlas-plane-label"
                  role="button"
                  tabIndex={0}
                  aria-label={atlasName(plane, c)}
                  onClick={() => selectPlane(plane.key)}
                  onKeyDown={keyAction(() => selectPlane(plane.key))}
                >
                  <rect
                    x="14"
                    y={top + 10}
                    width={layout.width - 28}
                    height="29"
                    rx="4"
                  />
                  <text x="20" y={top + 28}>
                    {atlasName(plane, c)}
                  </text>
                  <text
                    className="subtle"
                    x={layout.width - 22}
                    y={top + 28}
                    textAnchor="end"
                  >
                    {plane.device_count.toLocaleString()}{" "}
                    {c("台设备", "devices")} ·{" "}
                    {plane.connection_count.toLocaleString()}{" "}
                    {c("条端接", "terminations")}
                  </text>
                </g>
                {columns.map(({ tier, x }) => (
                  <text key={tier} className="atlas-tier" x={x} y={top + 54}>
                    {c(...tierNames[tier])}
                  </text>
                ))}
                {partitions.map(({ pod, y, units }) => (
                  <g key={pod} className="atlas-part-label">
                    <title>{[pod, ...units].filter(Boolean).join(" · ")}</title>
                    <text x="20" y={y + 25}>
                      {(pod && fitLabel(pod, 15)) ||
                        (partitions.length > 1
                          ? c("未分组", "Ungrouped")
                          : c("网络范围", "Fabric scope"))}
                    </text>
                    {!!units.length && (
                      <text className="subtle" x="20" y={y + 43}>
                        {units.length === 1
                          ? fitLabel(units[0].split("/").at(-1) ?? units[0], 15)
                          : `${units.length} SU`}
                      </text>
                    )}
                  </g>
                ))}
              </g>
            ))}
            {layout.edges.map((edge) => {
              const { bundle } = edge;
              const active = bundle.bundle_id === (selectedBundle ?? hover);
              const label = `${bundle.connection_count} ${c("条端接", "terminations")} · ${bundle.media_type}`;
              return (
                <g
                  key={bundle.bundle_id}
                  className="atlas-edge"
                  role="button"
                  tabIndex={0}
                  aria-label={label}
                  aria-pressed={bundle.bundle_id === selectedBundle}
                  onClick={() => selectBundle(bundle)}
                  onKeyDown={keyAction(() => selectBundle(bundle))}
                  onPointerEnter={() => setHover(bundle.bundle_id)}
                  onPointerLeave={() => setHover(undefined)}
                >
                  <title>{label}</title>
                  <path className="atlas-hit" d={atlasPath(edge)} />
                  {(!pixi || active) && (
                    <path
                      className={`atlas-visible ${active ? "active" : ""}`}
                      d={atlasPath(edge)}
                    />
                  )}
                  {(active || layout.edges.length <= 12) && (
                    <text
                      className="atlas-edge-label"
                      x={edge.label.x}
                      y={edge.label.y}
                    >
                      {bundle.connection_count}
                    </text>
                  )}
                </g>
              );
            })}
            {layout.nodes.map(({ group, x, y }) => {
              const inner = internal.has(group.group_id);
              return (
                <g
                  key={group.group_id}
                  className={`atlas-node ${highlight.has(group.group_id) ? "active" : ""}`}
                  transform={`translate(${x},${y})`}
                  role="button"
                  tabIndex={0}
                  aria-pressed={selectedGroup === group.group_id}
                  aria-label={`${group.label} · ${group.asset_count} ${c("台设备", "devices")}`}
                  onClick={() => selectGroup(group)}
                  onKeyDown={keyAction(() => selectGroup(group))}
                >
                  <title>
                    {[
                      group.label,
                      group.compute_pod,
                      group.compute_unit,
                      `${group.asset_count} devices`,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </title>
                  <rect
                    width={atlasNodeWidth}
                    height={atlasNodeHeight}
                    rx="5"
                  />
                  <circle cx="10" cy={atlasNodeHeight / 2} r="2.5" />
                  <svg x="20" y="9" width="91" height="22" overflow="hidden">
                    <text y={group.compute_unit ? 8 : 13}>
                      {fitLabel(group.label.replaceAll("_", " "))}
                    </text>
                  </svg>
                  {group.compute_unit && (
                    <text className="atlas-node-unit" x="20" y="30">
                      {fitLabel(
                        group.compute_unit.split("/").at(-1) ??
                          group.compute_unit,
                        14,
                      )}
                    </text>
                  )}
                  <text
                    className="atlas-node-number"
                    textAnchor="end"
                    x={atlasNodeWidth - 9}
                    y="23"
                  >
                    {group.asset_count}
                  </text>
                  {inner && (
                    <circle
                      className="atlas-node-internal"
                      cx={atlasNodeWidth - 5}
                      cy="5"
                      r="2.3"
                    />
                  )}
                </g>
              );
            })}
          </svg>
        </div>
      ) : (
        <div className="atlas-empty">
          <Network />
          {c(
            "当前范围没有已登记的网络结构。",
            "No registered network structure in this scope.",
          )}
        </div>
      )}
    </div>
  );
}
