import { useId, useRef } from "react";
import { useTranslation } from "react-i18next";
import type { Device, Rack, Port } from "./model";
export function Elevation({
  rack,
  devices,
  selected,
  onSelect,
  compact = false,
  fit = false,
  rear = false,
  spatial = false,
  section = false,
  drafts = {},
  overlay = "asset",
  focus = false,
  explode = false,
  cutaway = false,
  ports = [],
  selectedIds = [],
  onDraftMove,
  onDraftStart,
}: {
  rack: Rack;
  devices: Device[];
  selected: string;
  onSelect: (id: string) => void;
  compact?: boolean;
  fit?: boolean;
  rear?: boolean;
  spatial?: boolean;
  section?: boolean;
  drafts?: Record<string, number>;
  overlay?: string;
  focus?: boolean;
  explode?: boolean;
  cutaway?: boolean;
  ports?: Port[];
  selectedIds?: string[];
  onDraftMove?: (id: string, u: number) => void;
  onDraftStart?: () => void;
}) {
  const { t } = useTranslation(),
    id = useId().replaceAll(":", "");
  const drag = useRef<{ id: string; y: number; u: number } | null>(null);
  const scale = compact ? 4 : 11,
    top = 40,
    bottom = top + rack.height_u * scale,
    x = compact ? 18 : 48,
    inner = compact ? 120 : 238,
    width = compact ? 160 : 350;
  const ds = devices.filter((d) => d.rack_id === rack.rack_id && d.placement);
  const activeId =
    ports.find((p) => p.port_id === selected)?.owner_asset_id ?? selected;
  if (section)
    return (
      <SectionElevation
        fit={fit}
        rack={rack}
        devices={ds}
        selected={activeId}
        selectedIds={selectedIds}
        drafts={drafts}
        onSelect={onSelect}
        focus={focus}
      />
    );
  return (
    <svg
      viewBox={`${spatial && explode ? -70 : 0} 0 ${width + (spatial ? 115 : 0) + (spatial && explode ? 70 : 0)} ${bottom + 42}`}
      className={
        compact
          ? "h-56 w-full"
          : fit
            ? "h-full min-h-0 w-full max-h-full"
            : "h-auto max-h-[700px] w-full"
      }
      role="img"
      aria-label={`${rack.name} ${t("topo." + (rear ? "rear" : "front"))}`}
    >
      <defs>
        <linearGradient id={id + "frame"} x1="0" x2="1">
          <stop stopColor="var(--sidebar)" />
          <stop offset=".5" stopColor="var(--sidebar-accent)" />
          <stop offset="1" stopColor="var(--sidebar)" />
        </linearGradient>
        <linearGradient id={id + "device"} x1="0" y1="0" x2="0" y2="1">
          <stop stopColor="var(--surface)" />
          <stop offset="1" stopColor="var(--surface-muted)" />
        </linearGradient>
        <pattern
          id={id + "vacant"}
          width="6"
          height="6"
          patternUnits="userSpaceOnUse"
        >
          <path d="M0 6L6 0" stroke="var(--border)" strokeWidth=".5" />
        </pattern>
      </defs>
      {spatial && (
        <>
          <path
            d={`M${x + inner + 8} ${top - 10} l84 -28 v${rack.height_u * scale + 20} l-84 28Z`}
            fill={cutaway ? "none" : `url(#${id}frame)`}
            opacity={cutaway ? 1 : 0.15}
            stroke="var(--border-strong)"
            strokeDasharray={cutaway ? "5 4" : undefined}
          />
          <path
            d={`M${x - 8} ${top - 10} l84 -28 h${inner + 16} l-84 28Z`}
            fill="var(--surface-muted)"
            stroke="var(--border-strong)"
          />
          <path
            d={`M${x + 76} ${top - 38} v${rack.height_u * scale + 20}`}
            fill="none"
            stroke="var(--border-strong)"
            strokeDasharray="4 4"
          />
        </>
      )}
      <rect
        x={x - 10}
        y={top - 12}
        width={inner + 20}
        height={rack.height_u * scale + 24}
        rx="5"
        fill={`url(#${id}frame)`}
      />
      <rect
        x={x + 7}
        y={top}
        width={inner - 14}
        height={rack.height_u * scale}
        fill="var(--surface-subtle)"
      />
      <rect
        x={x + 7}
        y={top}
        width={inner - 14}
        height={rack.height_u * scale}
        fill={`url(#${id}vacant)`}
      />
      {Array.from({ length: rack.height_u }, (_, i) => {
        const y = top + i * scale;
        return (
          <g key={i}>
            <line
              x1={x + 8}
              x2={x + inner - 8}
              y1={y}
              y2={y}
              stroke="var(--border)"
            />
            {!compact && (rack.height_u - i) % 2 === 0 && (
              <text
                x={x - 18}
                y={y + scale * 0.8}
                textAnchor="end"
                className="fill-muted-foreground"
                fontSize={fit ? 15 : 12}
              >
                {rack.height_u - i}
              </text>
            )}
            {!compact &&
              [0, inner].map((dx) => (
                <rect
                  key={dx}
                  x={x + dx - 1.5}
                  y={y + scale * 0.3}
                  width="3"
                  height="4"
                  rx=".5"
                  fill="var(--sidebar-muted)"
                />
              ))}
          </g>
        );
      })}
      {ds.map((d) => {
        const p = d.placement!,
          u = drafts[d.asset_id] ?? p.u_start,
          y = top + (rack.height_u - (u - 1) - p.u_height) * scale,
          h = p.u_height * scale,
          active = activeId === d.asset_id || selectedIds.includes(d.asset_id),
          offset = spatial && explode && active ? -60 : 0,
          opposite = rear
            ? p.mounting_face === "front"
            : p.mounting_face === "rear",
          unknownFace =
            !p.mounting_face ||
            !["front", "rear", "both"].includes(p.mounting_face);
        const ps = ports.filter((p) => p.owner_asset_id === d.asset_id),
          switchDevice = d.asset_type !== "server";
        return (
          <g
            key={d.asset_id}
            opacity={
              focus && (activeId || selectedIds.length) && !active ? 0.22 : 1
            }
          >
            {offset !== 0 && (
              <>
                <rect
                  x={x + 8}
                  y={y + 1}
                  width={inner - 16}
                  height={h - 2}
                  fill="none"
                  stroke="var(--primary)"
                  strokeDasharray="4 3"
                />
                <path
                  d={`M${x + 8 + offset} ${y + 1} H${x + 8} M${x + inner - 8 + offset} ${y + h - 1} H${x + inner - 8}`}
                  stroke="var(--primary)"
                  strokeDasharray="3 3"
                />
              </>
            )}
            {spatial && (
              <path
                d={`M${x + inner - 8 + offset} ${y + 1} L${x + inner + 76} ${y - 27} v${h - 2} L${x + inner - 8 + offset} ${y + h - 1}`}
                fill="none"
                stroke={active ? "var(--primary)" : "var(--border-strong)"}
                strokeDasharray="4 3"
              />
            )}
            <g
              transform={`translate(${offset},0)`}
              role="button"
              tabIndex={compact ? -1 : 0}
              aria-label={`${d.display_name} U${u}${opposite ? " 对面安装" : unknownFace ? " 安装面未知" : ""}`}
              data-asset-id={d.asset_id}
              className="cursor-pointer outline-none focus:stroke-ring"
              onPointerDown={(e) => {
                if (!onDraftMove || compact || e.button !== 0) return;
                const matrix = e.currentTarget.ownerSVGElement?.getScreenCTM();
                if (!matrix) return;
                const point = new DOMPoint(
                  e.clientX,
                  e.clientY,
                ).matrixTransform(matrix.inverse());
                drag.current = { id: d.asset_id, y: point.y, u };
                onDraftStart?.();
                e.currentTarget.setPointerCapture(e.pointerId);
                e.preventDefault();
              }}
              onPointerMove={(e) => {
                if (
                  !drag.current ||
                  drag.current.id !== d.asset_id ||
                  !e.currentTarget.hasPointerCapture(e.pointerId)
                )
                  return;
                const matrix = e.currentTarget.ownerSVGElement?.getScreenCTM();
                if (!matrix) return;
                const point = new DOMPoint(
                  e.clientX,
                  e.clientY,
                ).matrixTransform(matrix.inverse());
                onDraftMove?.(
                  d.asset_id,
                  Math.round(
                    (drag.current.u + (drag.current.y - point.y) / scale) * 2,
                  ) / 2,
                );
              }}
              onPointerUp={(e) => {
                drag.current = null;
                if (e.currentTarget.hasPointerCapture(e.pointerId))
                  e.currentTarget.releasePointerCapture(e.pointerId);
              }}
              onPointerCancel={() => {
                drag.current = null;
              }}
              onClick={(e) => {
                e.stopPropagation();
                onSelect(d.asset_id);
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  onSelect(d.asset_id);
                }
              }}
            >
              <title>
                {d.display_name} · U{u} · {p.u_height}U · {t("topo.planned")}
              </title>
              <rect
                x={x + 8}
                y={y + 1}
                width={inner - 16}
                height={Math.max(2, h - 2)}
                rx="2"
                fill={
                  opposite
                    ? "var(--surface-subtle)"
                    : section
                      ? "var(--surface)"
                      : active
                        ? "var(--primary)"
                        : switchDevice
                          ? "var(--sidebar-accent)"
                          : `url(#${id}device)`
                }
                stroke={active ? "var(--primary)" : "var(--border-strong)"}
                strokeWidth={active ? 2 : 1}
                strokeDasharray={opposite || unknownFace ? "5 3" : undefined}
              />
              {!compact && (
                <>
                  <rect
                    x={x + 13}
                    y={y + 5}
                    width="3"
                    height={Math.max(3, h - 10)}
                    rx="1"
                    fill={
                      active ? "var(--primary-foreground)" : "var(--primary)"
                    }
                    opacity=".65"
                  />
                  <text
                    x={x + 23}
                    y={y + Math.min(h / 2 + 4, 20)}
                    fontSize={fit ? 15 : 12}
                    fontWeight="600"
                    fill={
                      !opposite && !section && (active || switchDevice)
                        ? "var(--primary-foreground)"
                        : "var(--foreground)"
                    }
                  >
                    {d.display_name.length > 27
                      ? d.display_name.slice(0, 26) + "…"
                      : d.display_name}
                  </text>
                  {h > 45 && !rear && (
                    <text
                      x={x + 23}
                      y={y + h - 12}
                      fontSize={fit ? 15 : 12}
                      fill={
                        active && !opposite
                          ? "var(--primary-foreground)"
                          : "var(--foreground-secondary)"
                      }
                    >
                      {overlay === "compute"
                        ? d.expected_gpu_count === null
                          ? t("topo.unknown")
                          : `${d.expected_gpu_count} ${t("topo.compute")}`
                        : `U${u}–${u + p.u_height - 1} · ${p.u_height}U`}
                    </text>
                  )}
                  {rear &&
                    h > 45 &&
                    ps.slice(0, 3).map((port, i) => (
                      <g
                        key={port.port_id}
                        role="button"
                        tabIndex={0}
                        aria-label={port.name}
                        onClick={(e) => {
                          e.stopPropagation();
                          onSelect(port.port_id);
                        }}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" || e.key === " ") {
                            e.preventDefault();
                            e.stopPropagation();
                            onSelect(port.port_id);
                          }
                        }}
                      >
                        <rect
                          x={x + 23 + i * 64}
                          y={y + h - 26}
                          width="58"
                          height="18"
                          rx="3"
                          fill="var(--surface)"
                          stroke={
                            selected === port.port_id
                              ? "var(--primary)"
                              : "var(--border-strong)"
                          }
                        />
                        <text
                          x={x + 52 + i * 64}
                          y={y + h - 13}
                          textAnchor="middle"
                          fontSize={fit ? 15 : 12}
                          fill="var(--primary)"
                        >
                          {port.name}
                        </text>
                      </g>
                    ))}
                </>
              )}
            </g>
          </g>
        );
      })}
      <text
        x={x + inner / 2}
        y={bottom + 33}
        textAnchor="middle"
        fontSize={fit ? 15 : 12}
        className="fill-muted-foreground"
      >
        {rack.name} · {rack.height_u}U{rear ? " · " + t("topo.portIndex") : ""}
      </text>
    </svg>
  );
}

function SectionElevation({
  fit,
  rack,
  devices,
  selected,
  selectedIds,
  drafts,
  onSelect,
  focus,
}: {
  fit?: boolean;
  rack: Rack;
  devices: Device[];
  selected: string;
  selectedIds: string[];
  drafts: Record<string, number>;
  onSelect: (id: string) => void;
  focus: boolean;
}) {
  const height = rack.height_u * 11,
    top = 42,
    left = 58,
    depthWidth = 240;
  const maximum = Math.max(
    rack.depth_mm ?? 0,
    ...devices.map((d) => d.depth_mm ?? 0),
  );
  const xScale = maximum > 0 ? depthWidth / maximum : 1;
  const rackWidth = rack.depth_mm ? rack.depth_mm * xScale : depthWidth;
  return (
    <svg
      viewBox={`0 0 390 ${height + 115}`}
      className={
        fit ? "h-full min-h-0 w-full max-h-full" : "h-auto max-h-[700px] w-full"
      }
      role="img"
      aria-label={`${rack.name} 安装剖面`}
    >
      <text
        x={left}
        y={18}
        fontSize={fit ? 15 : 12}
        fill="var(--muted-foreground)"
      >
        前端 → 深度方向 → 后端
      </text>
      <rect
        x={left}
        y={top}
        width={rackWidth}
        height={height}
        fill="var(--surface)"
        stroke="var(--border-strong)"
        strokeDasharray={rack.depth_mm ? undefined : "5 4"}
      />
      {Array.from({ length: Math.ceil(rack.height_u) }, (_, i) => (
        <g key={i}>
          <line
            x1={left}
            x2={left + rackWidth}
            y1={top + i * 11}
            y2={top + i * 11}
            stroke="var(--border)"
          />
          {i % 5 === 0 && (
            <text
              x={left - 9}
              y={top + i * 11 + 5}
              textAnchor="end"
              fontSize={fit ? 15 : 12}
              fill="var(--muted-foreground)"
            >
              {rack.height_u - i}
            </text>
          )}
        </g>
      ))}
      {devices.map((d) => {
        const p = d.placement!,
          u = drafts[d.asset_id] ?? p.u_start,
          y = top + (rack.height_u - (u - 1) - p.u_height) * 11,
          h = p.u_height * 11,
          known = !!d.depth_mm && !!rack.depth_mm,
          w = known ? d.depth_mm! * xScale : Math.min(150, rackWidth),
          x = p.mounting_face === "rear" ? left + rackWidth - w : left,
          active = selected === d.asset_id || selectedIds.includes(d.asset_id);
        return (
          <g
            key={d.asset_id}
            role="button"
            tabIndex={0}
            aria-label={`${d.display_name} U${u}`}
            onClick={() => onSelect(d.asset_id)}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") onSelect(d.asset_id);
            }}
            opacity={
              focus && (selected || selectedIds.length) && !active ? 0.25 : 1
            }
            className="cursor-pointer"
          >
            <title>
              {d.display_name} · U{u} · {p.u_height}U ·{" "}
              {d.depth_mm ? d.depth_mm + " mm" : "深度未提供"}
            </title>
            <rect
              x={x + 2}
              y={y + 1}
              width={w - 4}
              height={Math.max(2, h - 2)}
              fill={active ? "var(--primary)" : "var(--surface-muted)"}
              stroke={active ? "var(--primary)" : "var(--border-strong)"}
              strokeDasharray={known ? undefined : "5 3"}
            />
            <text
              x={x + 8}
              y={y + Math.min(h / 2 + 4, 18)}
              fontSize={fit ? 15 : 12}
              fill={active ? "var(--primary-foreground)" : "var(--foreground)"}
            >
              {d.display_name}
            </text>
            {h > 45 && (
              <text
                x={x + 8}
                y={y + h - 10}
                fontSize={fit ? 15 : 12}
                fill={
                  active
                    ? "var(--primary-foreground)"
                    : "var(--muted-foreground)"
                }
              >
                {known ? d.depth_mm + " mm" : "深度未知 · 开放示意"}
              </text>
            )}
          </g>
        );
      })}
      <text
        x={left}
        y={top + height + 24}
        fontSize={fit ? 15 : 12}
        fill="var(--muted-foreground)"
      >
        {rack.depth_mm ? `机柜深度 ${rack.depth_mm} mm` : "机柜深度未知"}
      </text>
      <text
        x={left}
        y={top + height + 46}
        fontSize={fit ? 15 : 12}
        fill="var(--muted-foreground)"
      >
        U位安装剖面
      </text>
    </svg>
  );
}
