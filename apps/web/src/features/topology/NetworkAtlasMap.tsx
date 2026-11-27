import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import { ArrowUpRight, Network } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { S } from "./query";
import { useEngineeringCopy } from "./CablingTraceShared";
import {
  atlasNodeHeight,
  networkAtlasLayout,
  type AtlasTier,
} from "./network-atlas-layout";
import { atlasName, atlasTechnology } from "./network-atlas-labels";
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

function keyAction(action: () => void) {
  return (event: KeyboardEvent<SVGElement>) => {
    if (event.key !== "Enter" && event.key !== " ") return;
    event.preventDefault();
    action();
  };
}

export function NetworkAtlasMap({
  planes,
  planeKey,
  onPlane,
  groups,
  bundles,
  selectedGroup,
  selectedBundle,
  focusedGroup,
  selectGroup,
  selectBundle,
}: {
  planes: Plane[];
  planeKey?: string;
  onPlane: (key: string) => void;
  groups: Group[];
  bundles: Bundle[];
  selectedGroup?: string | null;
  selectedBundle?: string | null;
  focusedGroup?: string | null;
  selectGroup: (g: Group) => void;
  selectBundle: (b: Bundle) => void;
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
    () => networkAtlasLayout(planes, groups, bundles, sceneWidth, !!planeKey),
    [planes, groups, bundles, sceneWidth, planeKey],
  );
  const [pixi, setPixi] = useState(false);
  useEffect(() => {
    const viewport = scroll.current;
    if (!viewport) return;
    const stage = viewport.closest(".atlas-stage");
    const measure = () => {
      setSceneWidth(stage?.clientWidth ?? viewport.clientWidth);
      setCamera({
        left: viewport.scrollLeft,
        top: viewport.scrollTop,
        width: viewport.clientWidth,
        height: viewport.clientHeight,
      });
    };
    const observer = new ResizeObserver(measure);
    observer.observe(viewport);
    if (stage) observer.observe(stage);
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
  const unitIndex = layout.sections.flatMap(({ pods }) =>
    pods.flatMap(({ key, units }) =>
      units.filter((unit) => unit.key).map((unit) => ({ pod: key, ...unit })),
    ),
  );
  return (
    <div className="atlas-canvas-region">
      {unitIndex.length > 1 && (
        <nav
          className="atlas-unit-index"
          aria-label={c("定位计算单元", "Locate compute unit")}
        >
          <span>{c("定位 SU", "Jump to SU")}</span>
          {unitIndex.map((unit) => (
            <Button
              size="sm"
              variant="ghost"
              key={JSON.stringify([unit.pod, unit.key])}
              title={[unit.pod, unit.key].filter(Boolean).join(" · ")}
              onClick={() =>
                scroll.current?.scrollTo({
                  top: Math.max(0, unit.y - 62),
                  left: Math.max(0, unit.x - 14),
                  behavior: window.matchMedia(
                    "(prefers-reduced-motion: reduce)",
                  ).matches
                    ? "instant"
                    : "smooth",
                })
              }
            >
              {unit.key.split("/").at(-1) ?? unit.key}
            </Button>
          ))}
        </nav>
      )}
      <div
        ref={scroll}
        className="atlas-viewport"
        style={{ height: `min(70vh, max(220px, ${layout.height + 4}px))` }}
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
              {layout.sections.map(
                ({ plane, x, y, width, height, pods, tiers }) => (
                  <g
                    key={plane.key}
                    data-network={plane.network_kind}
                    data-plane={plane.plane}
                  >
                    <rect
                      className="atlas-plane-bg"
                      x={x}
                      y={y}
                      width={width}
                      height={height}
                      rx="8"
                    />
                    <path
                      className="atlas-plane-accent"
                      d={`M${x + 10} ${y + 3}h${width - 20}`}
                    />
                    {pods.map((pod) => (
                      <g key={pod.key}>
                        <rect
                          className="atlas-pod-bg"
                          x={pod.x}
                          y={pod.y}
                          width={pod.width}
                          height={pod.height}
                          rx="6"
                        />
                        {pod.units.map((unit) => (
                          <rect
                            key={unit.key}
                            className="atlas-unit-bg"
                            x={unit.x}
                            y={unit.y}
                            width={unit.width}
                            height={unit.height}
                            rx="4"
                          />
                        ))}
                      </g>
                    ))}
                    {tiers.map(({ tier, y: tierY }) => (
                      <path
                        key={tier}
                        className="atlas-tier-line"
                        d={`M${x + 11} ${tierY + 11}h${width - 26}`}
                      />
                    ))}
                  </g>
                ),
              )}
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
                    {(active || edge.showLabel) && (
                      <text
                        className={`atlas-edge-label ${active ? "active" : ""}`}
                        textAnchor="middle"
                        x={edge.label.x}
                        y={edge.label.y + 3}
                      >
                        {bundle.connection_count.toLocaleString()}
                      </text>
                    )}
                  </g>
                );
              })}
              {layout.nodes.map(({ group, x, y, width }) => {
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
                    <rect width={width} height={atlasNodeHeight} rx="5" />
                    <circle cx="10" cy={atlasNodeHeight / 2} r="2.5" />
                    <foreignObject
                      x="18"
                      y="0"
                      width={width - 48}
                      height={atlasNodeHeight}
                      pointerEvents="none"
                    >
                      <div className="atlas-node-title">
                        {group.label.replaceAll("_", " ")}
                      </div>
                    </foreignObject>
                    <text
                      className="atlas-node-number"
                      textAnchor="end"
                      x={width - 9}
                      y="20"
                    >
                      {group.asset_count}
                    </text>
                    {inner && (
                      <circle
                        className="atlas-node-internal"
                        cx={width - 5}
                        cy="5"
                        r="2.3"
                      />
                    )}
                  </g>
                );
              })}
              {layout.sections.map(
                ({ plane, x, y, width, tiers, pods, hasGroups }) => {
                  const name = atlasName(plane, c);
                  const metadata = [
                    plane.technology ? atlasTechnology(plane.technology) : "",
                    `${plane.device_count.toLocaleString()} ${c("台", "devices")}`,
                    `${plane.connection_count.toLocaleString()} ${c("条端接", "links")}`,
                  ]
                    .filter(Boolean)
                    .join(" · ");
                  return (
                    <g key={plane.key}>
                      <foreignObject
                        x={x + 8}
                        y={y + 10}
                        width={width - 16}
                        height={50}
                      >
                        {planeKey ? (
                          <div className="atlas-lane-heading">
                            <strong title={name}>{name}</strong>
                            <small>{metadata}</small>
                          </div>
                        ) : (
                          <button
                            className="atlas-lane-heading"
                            type="button"
                            aria-label={name}
                            title={name}
                            onClick={() => onPlane(plane.key)}
                          >
                            <strong>{name}</strong>
                            <small>{metadata}</small>
                            <ArrowUpRight size={15} aria-hidden="true" />
                          </button>
                        )}
                      </foreignObject>
                      {tiers.map(({ tier, y: tierY }) => (
                        <text
                          key={tier}
                          className="atlas-tier"
                          x={x + 12}
                          y={tierY + 10}
                        >
                          {c(...tierNames[tier])}
                        </text>
                      ))}
                      {pods.map((pod) => (
                        <g key={pod.key} className="atlas-part-label">
                          <text
                            className="atlas-pod-label"
                            x={pod.x + 9}
                            y={pod.y + 13}
                          >
                            {pod.key || c("Pod 未登记", "Pod unrecorded")}
                          </text>
                          {pod.units.map((unit) => (
                            <g className="atlas-unit-label" key={unit.key}>
                              <title>{unit.key}</title>
                              <text x={unit.x + 7} y={unit.y + 13}>
                                {unit.key.split("/").at(-1) ||
                                  c("SU 未登记", "SU unrecorded")}
                              </text>
                            </g>
                          ))}
                        </g>
                      ))}
                      {!hasGroups && (
                        <text className="subtle" x={x + 16} y={y + 89}>
                          {plane.key === "hardware:nvlink"
                            ? c("打开查看柜内互联", "Open rack interconnect")
                            : plane.device_count
                              ? c(
                                  "打开查看平面成员",
                                  "Open to see plane members",
                                )
                              : c("暂无设备记录", "No device records")}
                        </text>
                      )}
                    </g>
                  );
                },
              )}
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
    </div>
  );
}
