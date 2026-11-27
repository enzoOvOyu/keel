import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type KeyboardEvent,
} from "react";
import { Network } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { S } from "./query";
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
    ? value.slice(0, length - 12) + "…" + value.slice(-11)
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
}: {
  planes: Plane[];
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
  const unitIndex = layout.sections.flatMap(({ partitions }) =>
    partitions.flatMap(({ pod, units }) =>
      units.flatMap((unit) => (unit.key ? [{ pod, ...unit }] : [])),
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
                  top: unit.y - 9,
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
        style={{ height: `min(60vh, max(220px, ${layout.height + 4}px))` }}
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
                    <g key={part.pod}>
                      <rect
                        className={part.pod ? "atlas-pod-bg" : "atlas-zone-bg"}
                        x="13"
                        y={part.y}
                        width={layout.width - 26}
                        height={part.height}
                        rx="7"
                      />
                      {part.hasUnits &&
                        part.units.map((unit) => (
                          <rect
                            key={unit.key}
                            className="atlas-unit-bg"
                            x="23"
                            y={unit.y}
                            width={layout.width - 46}
                            height={unit.height}
                            rx="5"
                          />
                        ))}
                    </g>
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
                  {columns.map(({ tier, x }) => (
                    <text key={tier} className="atlas-tier" x={x} y={top + 26}>
                      {c(...tierNames[tier])}
                    </text>
                  ))}
                  {partitions.map(({ pod, y, units, hasUnits }) => (
                    <g key={pod} className="atlas-part-label">
                      {pod && (
                        <text className="atlas-pod-label" x="25" y={y + 24}>
                          {pod}
                        </text>
                      )}
                      {units.map((unit) => {
                        if (!hasUnits && pod) return null;
                        const name = unit.key
                          ? (unit.key.split("/").at(-1) ?? unit.key)
                          : pod
                            ? c("SU 未登记", "SU unrecorded")
                            : partitions.length > 1
                              ? c("Pod 未登记", "Pod unrecorded")
                              : c("设备范围", "Equipment");
                        return (
                          <g
                            key={unit.key}
                            className={
                              unit.key ? "atlas-unit-label" : "atlas-zone-label"
                            }
                          >
                            <title>{unit.key || name}</title>
                            <text x="33" y={unit.y + 38}>
                              {fitLabel(name, 16)}
                            </text>
                          </g>
                        );
                      })}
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
                    <svg x="19" y="8" width="119" height="23" overflow="hidden">
                      <text y="15">
                        {fitLabel(group.label.replaceAll("_", " "), 18)}
                      </text>
                    </svg>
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
    </div>
  );
}
