import "./rack-i18n";
import "./rack-canvas.css";
import { useId, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import type { Device, Rack, Port } from "./model";
import type { S } from "./query";

type DrawingDevice = Device & {
  port_count?: number;
  component_counts?: S["TopologyHardwareCount"][];
};
type Props = {
  rack: Rack;
  devices: DrawingDevice[];
  selected: string;
  ports?: Port[];
  portSummaries?: S["TopologyPortSummary"][];
  selectedPort?: string | null;
  connection?: S["TopologyConnectionMember"];
  mode: string;
  overlay?: string;
  freeU?: S["TopologyUInterval"][];
  focus?: boolean;
  explode?: boolean;
  side?: boolean;
  zoom?: number;
  fitToViewport?: boolean;
  drafts?: Record<string, number>;
  highlighted?: string[];
  onDraftMove?: (id: string, u: number) => void;
  onDraftStart?: () => void;
  onSelect: (id: string, rear?: boolean) => void;
  onPort: (port: Port) => void;
  onConnection: (id: string) => void;
  onEndpoint: (
    asset: string,
    port: string | undefined,
    rack: string | null | undefined,
  ) => void;
};

// Replica of the user-supplied 8080 drawing grammar. All scene coordinates are
// presentation coordinates; identity, placement, capability and cables are CMDB facts.
export function RackCanvas({
  rack,
  devices,
  selected,
  ports = [],
  portSummaries = [],
  selectedPort,
  connection,
  mode,
  overlay = "asset",
  freeU,
  focus = false,
  explode = false,
  side = false,
  zoom = 1,
  fitToViewport = false,
  drafts = {},
  highlighted = [],
  onDraftMove,
  onDraftStart,
  onSelect,
  onPort,
  onEndpoint,
  onConnection,
}: Props) {
  const { t } = useTranslation();
  const uid = useId().replaceAll(":", "");
  const svg = useRef<SVGSVGElement>(null);
  const drag = useRef<{
    id?: string;
    x: number;
    y: number;
    u: number;
    panY: number;
    rear?: boolean;
  } | null>(null);
  const [pan, setPan] = useState({ x: 0, y: 0 });
  const unit = 12.8,
    top = 106,
    bottom = top + rack.height_u * unit;
  const height = Math.max(770, bottom + 100),
    dual = mode === "dual",
    spatial = mode === "spatial",
    section = mode === "section";
  const width = dual ? (connection ? 1050 : 790) : 680,
    cabinetWidth = dual ? 224 : 238;
  const valid = devices.filter((d) => d.placement && d.placement.u_height > 0);
  const sourceRows = new Map<number, DrawingDevice[]>();
  for (const device of devices) {
    const start = device.source_u;
    if (device.placement || start == null || start < 1 || start > rack.height_u)
      continue;
    const row = sourceRows.get(start) ?? [];
    row.push(device);
    sourceRows.set(start, row);
  }
  const u = (d: DrawingDevice) => drafts[d.asset_id] ?? d.placement!.u_start;
  const y = (d: DrawingDevice) =>
    top + (rack.height_u - u(d) - d.placement!.u_height + 1) * unit;
  const activeIds = new Set(
    [
      selected,
      ...highlighted,
      connection?.asset_a?.asset_id,
      connection?.asset_b?.asset_id,
    ].filter(Boolean),
  );
  const selectedDevice = devices.find((d) => d.asset_id === selected);
  const short = (s: string, max = 31) =>
    s.length > max ? s.slice(0, max - 1) + "…" : s;
  const point = (e: React.PointerEvent<SVGElement>) => {
    const matrix = svg.current?.getScreenCTM();
    return matrix
      ? new DOMPoint(e.clientX, e.clientY).matrixTransform(matrix.inverse())
      : new DOMPoint();
  };
  const events = (d: DrawingDevice, rear: boolean) => ({
    role: "button" as const,
    tabIndex: 0,
    "aria-label": `${d.display_name} U${u(d)} ${d.placement!.u_height}U`,
    "aria-pressed": selected === d.asset_id,
    "data-rack-asset": d.asset_id,
    onClick: () => !onDraftMove && onSelect(d.asset_id, rear),
    onKeyDown: (e: React.KeyboardEvent) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        onSelect(d.asset_id, rear);
      }
      if (onDraftMove && (e.key === "ArrowUp" || e.key === "ArrowDown")) {
        e.preventDefault();
        onDraftStart?.();
        onDraftMove(d.asset_id, u(d) + (e.key === "ArrowUp" ? 0.5 : -0.5));
      }
    },
    onPointerDown: onDraftMove
      ? (e: React.PointerEvent<SVGGElement>) => {
          e.stopPropagation();
          e.preventDefault();
          e.currentTarget.setPointerCapture(e.pointerId);
          const p = point(e);
          drag.current = {
            id: d.asset_id,
            x: p.x,
            y: p.y,
            u: u(d),
            panY: 0,
            rear,
          };
          onDraftStart?.();
        }
      : undefined,
  });
  const hasDraft = Object.keys(drafts).length > 0;
  const capacity =
    overlay === "capacity" && !hasDraft
      ? (freeU ?? []).map(({ start_u, end_u }) => [start_u, end_u])
      : [];
  if (overlay === "capacity" && hasDraft && valid.length === devices.length) {
    const spans = valid
      .map((d) => [
        Math.max(1, u(d)),
        Math.min(rack.height_u + 1, u(d) + d.placement!.u_height),
      ])
      .sort((a, b) => a[0] - b[0]);
    let end = 1;
    for (const [a, b] of spans) {
      if (a > end) capacity.push([end, a]);
      end = Math.max(end, b);
    }
    if (end < rack.height_u + 1) capacity.push([end, rack.height_u + 1]);
  }
  const dims = (x: number, a: number, b: number, label: string) => (
    <g className="sr-dimension">
      <path d={`M${x} ${a}V${b}M${x - 4} ${a}h8M${x - 4} ${b}h8`} />
      <text x={x - 8} y={(a + b) / 2} textAnchor="end">
        {label}
      </text>
    </g>
  );
  const portPanel = (
    d: DrawingDevice,
    x: number,
    Y: number,
    w: number,
    h: number,
  ) => {
    const all = ports.filter((p) => p.owner_asset_id === d.asset_id);
    const chosen = all.find((p) => p.port_id === selectedPort);
    const columns = 4,
      rows = Math.max(0, Math.min(4, Math.floor((h - 48) / 20))),
      count = columns * rows;
    const visible = all.slice(0, count);
    if (chosen && count && !visible.includes(chosen))
      visible[visible.length - 1] = chosen;
    const cell = (w - 20) / columns;
    return (
      <g className="rv-connection-panel">
        <text
          x={x + 12}
          y={Y + (h >= 28 ? 15 : h / 2 + 3)}
          className="rv-rear-name"
          style={{ fontSize: h < 22 ? 9 : 12 }}
        >
          {short(d.display_name, 32)}
        </text>
        {visible.map((p, i) => {
          const meta = portSummaries.find((s) => s.port_id === p.port_id);
          return (
            <g
              key={p.port_id}
              transform={`translate(${x + 10 + (i % columns) * cell} ${Y + 27 + Math.floor(i / columns) * 20})`}
              className={`rv-port-chip ${p.port_id === selectedPort ? "selected" : ""}`}
              data-rack-port={p.port_id}
              role="button"
              tabIndex={0}
              aria-label={`${p.name} · ${d.display_name}`}
              onPointerDown={(e) => e.stopPropagation()}
              onClick={(e) => {
                e.stopPropagation();
                onPort(p);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  e.stopPropagation();
                  onPort(p);
                }
              }}
            >
              <title>
                {p.name} ·{" "}
                {meta
                  ? `${meta.connection_count} ${t("rack.terminations")}`
                  : t("rack.portIndex")}
              </title>
              <rect width={cell - 4} height={16} rx={3} />
              <circle
                cx={6}
                cy={8}
                r={2}
                fill={meta?.connection_count ? "#a2c2e9" : "none"}
                stroke="#a2c2e9"
              />
              <text x={12} y={11}>
                {short(p.name, 9)}
              </text>
            </g>
          );
        })}
        {h >= 42 && (
          <text x={x + 12} y={Y + h - 6} className="rv-rear-summary">
            {d.port_count ?? (all.length || "—")} {t("rack.ports")}
            {all.length > visible.length
              ? ` · ${t("rack.allPortsInPanel")}`
              : !all.length
                ? ` · ${t("rack.selectPorts")}`
                : ""}
          </text>
        )}
      </g>
    );
  };
  const front = (x: number, rear: boolean) => (
    <g data-rack-side={rear ? "rear" : "front"}>
      {spatial && (
        <g opacity={side ? 0.48 : 0.88}>
          <path
            d={`M${x + 130} ${top - 61}H${x + cabinetWidth + 130}V${bottom - 61}H${x + 130}Z`}
            fill="none"
            stroke="#8e9fb4"
            strokeWidth={5}
          />
          <path
            d={`M${x} ${top}l130 -61M${x + cabinetWidth} ${top}l130 -61M${x} ${bottom}l130 -61M${x + cabinetWidth} ${bottom}l130 -61`}
            stroke="#8b9db3"
            fill="none"
            strokeWidth={3}
          />
          {!side && (
            <path
              d={`M${x + cabinetWidth} ${top}l130 -61V${bottom - 61}l-130 61Z`}
              fill="#c1ccd9"
              fillOpacity=".28"
              stroke="#8c9fb7"
              strokeDasharray="5 4"
            />
          )}
          <text
            x={x + 130 + cabinetWidth / 2}
            y={top - 77}
            textAnchor="middle"
            className="sr-axis-note"
          >
            REAR / {t("rack.referencePlane")}
          </text>
          <text
            x={x + cabinetWidth + 82}
            y={bottom + 10}
            className="sr-axis-note"
          >
            {rack.depth_mm ? `${rack.depth_mm} mm` : t("rack.depthUnknown")}
          </text>
        </g>
      )}
      <rect
        x={x - 12}
        y={top - 18}
        width={cabinetWidth + 24}
        height={rack.height_u * unit + 38}
        rx={4}
        className="sr-cabinet-frame"
      />
      <rect
        x={x}
        y={top}
        width={cabinetWidth}
        height={rack.height_u * unit}
        fill="#172437"
      />
      <text x={x + 10} y={top - 5} className="sr-frame-id">
        {rack.name}
      </text>
      <text
        x={x + cabinetWidth - 8}
        y={top - 5}
        textAnchor="end"
        className="sr-frame-id"
      >
        {rear ? "REAR" : "FRONT"}
      </text>
      {Array.from({ length: Math.ceil(rack.height_u) }, (_, i) => (
        <g key={i}>
          <path
            d={`M${x} ${top + (i + 1) * unit}h${cabinetWidth}`}
            stroke="#2b3c52"
            strokeWidth=".6"
          />
          <text
            x={x - 22}
            y={top + i * unit + 9}
            className="sr-u-label"
            textAnchor="end"
          >
            {rack.height_u - i}
          </text>
          <rect
            x={x - 8}
            y={top + i * unit + 4}
            width={3}
            height={4}
            fill="#7d8da4"
          />
          <rect
            x={x + cabinetWidth + 5}
            y={top + i * unit + 4}
            width={3}
            height={4}
            fill="#7d8da4"
          />
        </g>
      ))}
      {capacity.map(([a, b]) => (
        <g key={a}>
          <rect
            x={x + 1}
            y={top + (rack.height_u - b + 1) * unit}
            width={cabinetWidth - 2}
            height={(b - a) * unit}
            fill={`url(#free-${uid})`}
          />
          {b - a >= 2 && (
            <text
              x={x + cabinetWidth / 2}
              y={top + (rack.height_u - b + 1 + (b - a) / 2) * unit}
              textAnchor="middle"
              className="sr-free-label"
            >
              {b - a}U {t("rack.unoccupied")}
            </text>
          )}
        </g>
      ))}
      {[...valid]
        .sort(
          (a, b) =>
            Number(a.asset_id === selected) - Number(b.asset_id === selected),
        )
        .map((d) => {
          const Y = y(d),
            h = d.placement!.u_height * unit,
            chosen = d.asset_id === selected;
          const dx =
              (spatial && d.placement!.mounting_face === "rear" ? 130 : 0) +
              (chosen && explode ? -70 : 0),
            dy =
              (spatial && d.placement!.mounting_face === "rear" ? -61 : 0) +
              (chosen && explode ? 32 : 0);
          const anchored =
            !!d.depth_mm &&
            !!rack.depth_mm &&
            d.placement!.mounting_face !== "both";
          const ratio = anchored ? d.depth_mm! / rack.depth_mm! : 1;
          const kind =
            d.asset_type === "server"
              ? "server"
              : d.asset_type === "switch"
                ? "switch"
                : "infrastructure";
          return (
            <g
              key={d.asset_id}
              {...events(d, rear)}
              className={`sr-device ${kind} ${chosen ? "selected" : ""} ${activeIds.has(d.asset_id) && connection ? "connected" : ""} ${overlay === "compute" && kind === "server" ? "compute" : ""}`}
              opacity={
                focus && selected && !activeIds.has(d.asset_id) ? 0.22 : 1
              }
              data-u={u(d)}
              data-projection={rear ? "rear-index" : "front"}
            >
              <title>
                {d.display_name} · {d.model_name ?? ""} · U{u(d)} ·{" "}
                {d.placement!.u_height}U
              </title>
              {chosen && explode && (
                <g>
                  <rect
                    x={x + 1}
                    y={Y + 1}
                    width={cabinetWidth - 2}
                    height={h - 2}
                    fill="none"
                    stroke="#a6b5cb"
                    strokeDasharray="5 4"
                  />
                  <path
                    d={`M${x} ${Y}l${dx} ${dy}M${x + cabinetWidth} ${Y + h}l${dx} ${dy}`}
                    className="sr-guide"
                  />
                </g>
              )}
              {spatial && chosen && (
                <g>
                  <path
                    d={`M${x + dx} ${Y + dy}l${130 * ratio} ${-61 * ratio}h${cabinetWidth}l${-130 * ratio} ${61 * ratio}M${x + cabinetWidth + dx} ${Y + h + dy}l${130 * ratio} ${-61 * ratio}`}
                    fill={anchored ? "#6a7b96" : "none"}
                    stroke="#a6b4d0"
                    strokeDasharray={anchored ? undefined : "3 4"}
                    strokeWidth="1.5"
                  />
                  <text
                    x={x + cabinetWidth + 142}
                    y={Y - 49}
                    className="sr-axis-note"
                  >
                    {anchored ? `${d.depth_mm} mm` : t("rack.unbounded")}
                  </text>
                </g>
              )}
              <g transform={`translate(${dx} ${dy})`}>
                <rect
                  x={x + 2}
                  y={Y + 1.5}
                  width={cabinetWidth - 4}
                  height={Math.max(1, h - 3)}
                  rx={2}
                  className="sr-device-body"
                  strokeDasharray={rear ? "4 3" : undefined}
                />
                <rect
                  x={x + 4}
                  y={Y + 2}
                  width={3}
                  height={Math.max(1, h - 4)}
                  className="sr-device-accent"
                />
                {rear ? (
                  portPanel(d, x + 2, Y, cabinetWidth - 4, h)
                ) : h >= 38 ? (
                  <>
                    <path
                      d={`M${x + 14} ${Y + 12}h16v12h-16z M${x + 18} ${Y + 15}h8v6h-8z`}
                      className="sr-category-glyph"
                    />
                    <text x={x + 39} y={Y + 22} className="sr-device-name">
                      {short(d.display_name, 22)}
                    </text>
                    <text
                      x={x + cabinetWidth - 13}
                      y={Y + 22}
                      textAnchor="end"
                      className="sr-device-u"
                    >
                      {d.placement!.u_height}U
                    </text>
                    {h >= 62 && (
                      <text x={x + 14} y={Y + 41} className="sr-device-model">
                        {short(d.model_name ?? t("rack.unknown"), 37)}
                      </text>
                    )}
                    {h >= 78 && (
                      <>
                        <path
                          d={`M${x + 14} ${Y + h - 25}h${cabinetWidth - 28}`}
                          stroke="#ffffff16"
                        />
                        <text
                          x={x + 14}
                          y={Y + h - 11}
                          className="sr-device-resources"
                        >
                          {d.expected_gpu_count != null
                            ? `${d.expected_gpu_count} ${t("rack.expectedGPU")}`
                            : t("rack.registeredAsset")}
                          {d.port_count != null
                            ? ` / ${d.port_count} ${t("rack.ports")}`
                            : ""}
                        </text>
                      </>
                    )}
                  </>
                ) : (
                  <>
                    <text
                      x={x + 14}
                      y={Y + h / 2 + 3.4}
                      className="sr-device-name compact"
                    >
                      {short(d.display_name, 22)}
                    </text>
                    {h >= 22 && (
                      <text
                        x={x + cabinetWidth - 12}
                        y={Y + h / 2 + 3.4}
                        textAnchor="end"
                        className="sr-device-u"
                      >
                        {d.placement!.u_height}U
                      </text>
                    )}
                  </>
                )}
                {chosen && (
                  <rect
                    x={x - 1}
                    y={Y - 1}
                    width={cabinetWidth + 2}
                    height={h + 2}
                    rx={3}
                    fill="none"
                    stroke="#8a8fff"
                    strokeWidth={2}
                  />
                )}
              </g>
            </g>
          );
        })}
      {(!dual || !rear) &&
        [...sourceRows].map(([start, devicesAtU]) => {
          const Y = top + (rack.height_u - start) * unit;
          const cell = cabinetWidth / devicesAtU.length;
          return devicesAtU.map((d, index) => {
            const X = x + cell * index;
            const label = `${d.display_name} · ${t("rack.sourceU")} U${start}`;
            return (
              <g
                key={d.asset_id}
                role="button"
                tabIndex={0}
                aria-label={label}
                data-rack-asset={d.asset_id}
                data-rack-source-u={start}
                onClick={() => onSelect(d.asset_id, rear)}
                onKeyDown={(event) => {
                  if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    onSelect(d.asset_id, rear);
                  }
                }}
              >
                <title>{label}</title>
                <rect
                  x={X + 2}
                  y={Y + 1}
                  width={cell - 4}
                  height={unit - 2}
                  rx={2}
                  fill="var(--muted)"
                  stroke={
                    d.asset_id === selected
                      ? "var(--primary)"
                      : "var(--muted-foreground)"
                  }
                  strokeDasharray="3 2"
                />
                {cell >= 52 && (
                  <text
                    x={X + 8}
                    y={Y + unit / 2 + 3}
                    style={{ fontSize: 9 }}
                    fill="var(--foreground)"
                  >
                    {short(d.display_name, Math.floor((cell - 16) / 5))}
                  </text>
                )}
              </g>
            );
          });
        })}
      {!dual && dims(x - 48, top, bottom, `${rack.height_u}U`)}
      {!dual && (
        <text
          x={x + cabinetWidth / 2}
          y={bottom + 48}
          textAnchor="middle"
          className="sr-axis-note"
        >
          {rack.specification.width_mm
            ? `${rack.specification.width_mm} mm`
            : t("rack.widthUnknown")}{" "}
          · {t("rack.uScale")}
        </text>
      )}
    </g>
  );
  const sectionDrawing = (
    <g>
      <text x={138} y={75} className="sr-scene-heading">
        {t("rack.installationSection")} / {selectedDevice?.display_name ?? ""}
      </text>
      <path
        d={`M138 ${top}V${bottom}H528V${top}`}
        className="sr-section-outline"
      />
      <path d={`M138 ${top}H528`} className="sr-guide" />
      <text x={138} y={top - 12} className="sr-axis-note">
        FRONT
      </text>
      <text x={528} y={top - 12} textAnchor="end" className="sr-axis-note">
        REAR
      </text>
      {valid.map((d) => {
        const known =
          !!d.depth_mm &&
          !!rack.depth_mm &&
          d.placement!.mounting_face !== "both";
        const w = known ? 390 * (d.depth_mm! / rack.depth_mm!) : 388,
          x = d.placement!.mounting_face === "rear" ? 528 - w : 139,
          Y = y(d),
          h = d.placement!.u_height * unit;
        return (
          <g
            key={d.asset_id}
            {...events(d, false)}
            opacity={focus && d.asset_id !== selected ? 0.35 : 1}
            className="sr-section-device"
          >
            <rect
              x={x}
              y={Y + 1}
              width={w}
              height={h - 2}
              fill={known ? "#627c9c" : `url(#unknown-${uid})`}
              stroke={d.asset_id === selected ? "#6473df" : "#aab8c9"}
              strokeDasharray={known ? undefined : "5 4"}
              strokeWidth={d.asset_id === selected ? 2 : 1}
            />
            {h >= 38 && (
              <>
                <text x={x + 14} y={Y + 22} className="sr-section-name">
                  {short(d.display_name, 42)}
                </text>
                {h >= 58 && (
                  <text x={x + 14} y={Y + 40} className="sr-axis-note">
                    {d.depth_mm ? `${d.depth_mm} mm` : t("rack.depthUnknown")} ·{" "}
                    {known
                      ? t("rack.modelDimensions")
                      : t("rack.clearanceUnknown")}
                  </text>
                )}
              </>
            )}
          </g>
        );
      })}
      {dims(105, top, bottom, `${rack.height_u}U`)}
      <text
        x={333}
        y={bottom + 30}
        textAnchor="middle"
        className="sr-axis-note"
      >
        {rack.depth_mm ? `${rack.depth_mm} mm` : t("rack.depthUnknown")} ·{" "}
        {t("rack.referenceExtent")}
      </text>
    </g>
  );
  const guide = (x: number, w: number) =>
    connection && (
      <RackConnectionGuide
        member={connection}
        devices={valid}
        rack={rack}
        y={(d) =>
          y(d) +
          (spatial && d.placement!.mounting_face === "rear" ? -61 : 0) +
          (d.asset_id === selected && explode ? 32 : 0)
        }
        offsetX={(d) =>
          (spatial && d.placement!.mounting_face === "rear" ? 130 : 0) +
          (d.asset_id === selected && explode ? -70 : 0)
        }
        unit={unit}
        top={top}
        bottom={bottom}
        x={x}
        width={w}
        onEndpoint={onEndpoint}
        onConnection={onConnection}
      />
    );
  return (
    <svg
      ref={svg}
      xmlns="http://www.w3.org/2000/svg"
      className="rack-demo sr-scene-svg"
      viewBox={`0 0 ${width} ${height}`}
      style={
        fitToViewport
          ? undefined
          : { minWidth: width * 1.25, height: height * 1.25 }
      }
      role="group"
      aria-label={`${rack.name} ${t("rack." + mode)}`}
      data-camera={mode}
      onPointerMove={(e) => {
        const d = drag.current;
        if (!d) return;
        const p = point(e);
        if (d.id) {
          onDraftMove?.(
            d.id,
            Math.round((d.u + (d.y - p.y) / unit / zoom) * 2) / 2,
          );
        } else setPan({ x: d.u + p.x - d.x, y: d.panY + p.y - d.y });
      }}
      onPointerUp={(e) => {
        const d = drag.current;
        if (d?.id) {
          const p = point(e);
          if (Math.abs(p.y - d.y) < 3)
            onSelect(d.id, d.rear ?? mode === "rear");
        }
        drag.current = null;
      }}
      onPointerCancel={() => {
        drag.current = null;
      }}
    >
      <defs>
        <pattern
          id={`grid-${uid}`}
          width={24}
          height={24}
          patternUnits="userSpaceOnUse"
        >
          <path d="M24 0H0V24" fill="none" stroke="#d8e0ea" strokeWidth=".5" />
        </pattern>
        <pattern
          id={`free-${uid}`}
          width={7}
          height={7}
          patternUnits="userSpaceOnUse"
        >
          <path
            d="M0 7L7 0"
            stroke="#7890aa"
            strokeOpacity=".32"
            strokeWidth={1}
          />
        </pattern>
        <pattern
          id={`unknown-${uid}`}
          width={5}
          height={5}
          patternUnits="userSpaceOnUse"
        >
          <circle cx={1} cy={1} r=".65" fill="#a9b9cd" />
        </pattern>
      </defs>
      <rect width={width} height={height} fill="#eef2f6" />
      <rect
        width={width}
        height={height}
        fill={`url(#grid-${uid})`}
        className="sr-pan-background"
        onPointerDown={(e) => {
          const p = point(e);
          e.currentTarget.setPointerCapture(e.pointerId);
          drag.current = { x: p.x, y: p.y, u: pan.x, panY: pan.y };
        }}
      />
      <g
        transform={`translate(${pan.x} ${pan.y}) translate(${width / 2} ${height / 2}) scale(${zoom}) translate(${-width / 2} ${-height / 2})`}
      >
        {section ? (
          sectionDrawing
        ) : dual ? (
          <>
            <g className="sr-dual-labels">
              <text
                x={180}
                y={60}
                textAnchor="middle"
                onClick={() => selected && onSelect(selected, false)}
                onKeyDown={(e) => {
                  if (selected && (e.key === "Enter" || e.key === " ")) {
                    e.preventDefault();
                    onSelect(selected, false);
                  }
                }}
                role="button"
                tabIndex={0}
              >
                FRONT · {t("rack.sideFront")}
              </text>
              <text
                x={570}
                y={60}
                textAnchor="middle"
                onClick={() => selected && onSelect(selected, true)}
                onKeyDown={(e) => {
                  if (selected && (e.key === "Enter" || e.key === " ")) {
                    e.preventDefault();
                    onSelect(selected, true);
                  }
                }}
                role="button"
                tabIndex={0}
              >
                REAR · {t("rack.sideRear")}
              </text>
            </g>
            {front(65, false)}
            {front(455, true)}
            {guide(455, cabinetWidth)}
          </>
        ) : (
          <>
            {front(spatial ? 160 : 145, mode === "rear")}
            {guide(spatial ? 160 : 145, cabinetWidth)}
          </>
        )}
        {!section && !dual && selectedDevice?.placement && !connection && (
          <g className="sr-selection-callout">
            <path
              d={`M${(spatial ? 160 : 145) + cabinetWidth + 9} ${y(selectedDevice) + (selectedDevice.placement.u_height * unit) / 2}h32`}
              stroke="#8997bb"
            />
            <text
              x={(spatial ? 160 : 145) + cabinetWidth + 47}
              y={
                y(selectedDevice) +
                (selectedDevice.placement.u_height * unit) / 2 -
                4
              }
              className="sr-callout-name"
            >
              {short(selectedDevice.display_name, 30)}
            </text>
            <text
              x={(spatial ? 160 : 145) + cabinetWidth + 47}
              y={
                y(selectedDevice) +
                (selectedDevice.placement.u_height * unit) / 2 +
                12
              }
              className="sr-axis-note"
            >
              U{u(selectedDevice)} · {selectedDevice.placement.u_height}U
            </text>
          </g>
        )}
        {!dual && (
          <g
            transform={`translate(565 ${height - 80})`}
            className="sr-axis-triad"
          >
            <path d="M0 0h38M0 0v-38M0 0l24-17" />
            <text x={42} y={4}>
              W
            </text>
            <text x={-4} y={-44}>
              U
            </text>
            <text x={28} y={-20}>
              D
            </text>
            <circle r={2} />
          </g>
        )}
      </g>
      <text x={22} y={height - 26} className="sr-axis-note">
        {section
          ? "INSTALLATION SECTION"
          : spatial
            ? "PARALLEL PROJECTION"
            : dual
              ? "FRONT / REAR"
              : mode === "rear"
                ? "REAR ORTHOGRAPHIC"
                : "FRONT ORTHOGRAPHIC"}
      </text>
      <text
        x={width - 22}
        y={height - 26}
        textAnchor="end"
        className="sr-axis-note"
      >
        {t(
          connection
            ? "rack.connectionGuide"
            : Object.keys(drafts).length
              ? "rack.draftNote"
              : "rack.placementOnly",
        )}
      </text>
    </svg>
  );
}

function RackConnectionGuide({
  member,
  devices,
  rack,
  y,
  offsetX,
  unit,
  top,
  bottom,
  x,
  width,
  onEndpoint,
  onConnection,
}: {
  member: S["TopologyConnectionMember"];
  devices: DrawingDevice[];
  rack: Rack;
  y: (d: DrawingDevice) => number;
  offsetX: (d: DrawingDevice) => number;
  unit: number;
  top: number;
  bottom: number;
  x: number;
  width: number;
  onEndpoint: Props["onEndpoint"];
  onConnection: Props["onConnection"];
}) {
  const { t } = useTranslation();
  const ends = (["a", "b"] as const).map((side) => {
    const asset = member[`asset_${side}`],
      port = member[`endpoint_${side}`],
      location = member[`location_${side}`];
    const device = devices.find((d) => d.asset_id === asset?.asset_id);
    return {
      side,
      asset,
      port,
      location,
      device,
      X: x + width + 12 + (device ? offsetX(device) : 0),
      Y: device ? y(device) + (device.placement!.u_height * unit) / 2 : null,
    };
  });
  if (ends[0].Y !== null && ends[0].Y === ends[1].Y) {
    ends[0].Y -= 10;
    ends[1].Y! += 10;
  }
  const local = ends.filter((e) => e.Y !== null);
  if (!local.length) return null;
  const remote = ends.find((e) => e.Y === null),
    first = local[0].Y!,
    rail = x + width + 148;
  const remoteY = Math.min(
    bottom - 85,
    Math.max(
      top + 70,
      first < top + (bottom - top) / 2 ? first + 145 : first - 145,
    ),
  );
  const length = member.cable?.length_mm;
  return (
    <g
      className="sr-connection-guide"
      data-rack-connection={member.connection.connection_id}
      role="button"
      tabIndex={0}
      aria-label={`${t("rack.inspectConnection")} ${member.cable?.part_number ?? member.connection.connection_id}`}
      onClick={() => onConnection(member.connection.connection_id)}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          onConnection(member.connection.connection_id);
        }
      }}
    >
      <title>
        {member.connection.connection_id} · {t("rack.connectionGuide")}
      </title>
      {local.map((e) => (
        <g key={e.side}>
          <path
            d={`M${e.X} ${e.Y}H${rail}`}
            fill="none"
            stroke="#6e72dc"
            strokeWidth={2}
          />
          <circle cx={e.X} cy={e.Y!} r={4} />
          <text x={e.X + 8} y={e.Y! - 8} className="sr-port-caption">
            {e.side.toUpperCase()} · {e.port?.name ?? t("rack.unknown")}
          </text>
        </g>
      ))}
      <path
        d={`M${rail} ${first}V${remote ? remoteY : (local[1]?.Y ?? first)}`}
        fill="none"
        stroke="#6e72dc"
        strokeWidth={2}
      />
      {!remote && (
        <text
          x={rail + 10}
          y={(first + local[1].Y!) / 2}
          transform={`rotate(90 ${rail + 10} ${(first + local[1].Y!) / 2})`}
        >
          {member.cable?.media_type ?? "Cable"} ·{" "}
          {length != null ? length / 1000 : "—"} m
        </text>
      )}
      {remote && (
        <g
          className={`sr-remote-endpoint ${remote.asset && remote.port ? "known" : "missing"}`}
          transform={`translate(${rail - 92} ${remoteY - 34})`}
          role="button"
          tabIndex={0}
          aria-label={`${t("rack.locatePeer")} ${remote.asset?.display_name ?? ""}`}
          onClick={(e) => {
            e.stopPropagation();
            if (remote.asset)
              onEndpoint(
                remote.asset.asset_id,
                remote.port?.port_id,
                remote.location?.rack_id,
              );
          }}
          onKeyDown={(e) => {
            if ((e.key === "Enter" || e.key === " ") && remote.asset) {
              e.preventDefault();
              e.stopPropagation();
              onEndpoint(
                remote.asset.asset_id,
                remote.port?.port_id,
                remote.location?.rack_id,
              );
            }
          }}
        >
          <rect width={190} height={length == null ? 79 : 95} rx={5} />
          <text x={10} y={17} className="sr-endpoint-context">
            {remote.location?.rack_id === rack.rack_id
              ? rack.name
              : (remote.location?.rack_name ?? t("rack.positionUnknown"))}{" "}
            · {t("rack.externalEndpoint")}
          </text>
          <text x={10} y={35} className="sr-endpoint-name">
            {remote.asset?.display_name?.slice(0, 29) ?? t("rack.noPeer")}
          </text>
          <text x={10} y={51} className="sr-endpoint-port">
            {remote.port?.name ?? t("rack.unknown")}
          </text>
          {length != null && (
            <text x={10} y={67} className="sr-endpoint-port">
              {length / 1000} m
            </text>
          )}
          <text
            x={10}
            y={length == null ? 67 : 83}
            className="sr-endpoint-action"
          >
            {t("rack.locatePeer")} ↗
          </text>
        </g>
      )}
    </g>
  );
}
