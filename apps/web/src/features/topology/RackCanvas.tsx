import "./rack-i18n";
import { useId, useRef } from "react";
import { useTranslation } from "react-i18next";
import type { Device, Rack, Port } from "./model";
// Coordinates only lay out this engineering drawing; they never become CMDB positions.
export function RackCanvas({
  rack,
  devices,
  selected,
  ports = [],
  mode,
  overlay = "asset",
  focus = false,
  explode = false,
  side = false,
  zoom = 1,
  availableHeight = 600,
  drafts = {},
  highlighted = [],
  onDraftMove,
  onDraftStart,
  onSelect,
  onPort,
}: {
  rack: Rack;
  devices: Device[];
  selected: string;
  ports?: Port[];
  mode: string;
  overlay?: string;
  focus?: boolean;
  explode?: boolean;
  side?: boolean;
  zoom?: number;
  availableHeight?: number;
  drafts?: Record<string, number>;
  highlighted?: string[];
  onDraftMove?: (id: string, u: number) => void;
  onDraftStart?: () => void;
  onSelect: (id: string, rear?: boolean) => void;
  onPort: (port: Port) => void;
}) {
  const { t } = useTranslation();
  const drag = useRef<{ id: string; y: number; u: number } | null>(null);
  const id = useId().replaceAll(":", "");
  const scale = Math.max(
      5,
      Math.min(12, (availableHeight - 100) / rack.height_u),
    ),
    top = 48,
    H = rack.height_u * scale;
  const valid = devices.filter((d) => d.placement && d.placement.u_height > 0);
  const section = mode === "section",
    dual = mode === "dual",
    spatial = mode === "spatial";
  const width = dual ? 600 : spatial ? 520 : section ? 510 : 380;
  const kinds = (d: Device) =>
    d.asset_type === "server"
      ? "server"
      : d.asset_type === "switch"
        ? "switch"
        : "infrastructure";
  const caption = (s: string, max = 30) =>
    s.length > max ? "…" + s.slice(-(max - 1)) : s;
  const select = (d: Device, rear = false) => ({
    onClick: () => onSelect(d.asset_id, rear),
    onPointerDown: (e: React.PointerEvent<SVGGElement>) => {
      if (!onDraftMove || !d.placement) return;
      const matrix = e.currentTarget.ownerSVGElement?.getScreenCTM();
      if (!matrix) return;
      const point = new DOMPoint(e.clientX, e.clientY).matrixTransform(
        matrix.inverse(),
      );
      drag.current = {
        id: d.asset_id,
        y: point.y,
        u: drafts[d.asset_id] ?? d.placement.u_start,
      };
      onDraftStart?.();
      e.currentTarget.setPointerCapture(e.pointerId);
      e.preventDefault();
    },
    onPointerMove: (e: React.PointerEvent<SVGGElement>) => {
      if (
        !drag.current ||
        drag.current.id !== d.asset_id ||
        !e.currentTarget.hasPointerCapture(e.pointerId)
      )
        return;
      const matrix = e.currentTarget.ownerSVGElement?.getScreenCTM();
      if (!matrix) return;
      const point = new DOMPoint(e.clientX, e.clientY).matrixTransform(
        matrix.inverse(),
      );
      onDraftMove?.(
        d.asset_id,
        Math.round((drag.current.u + (drag.current.y - point.y) / scale) * 2) /
          2,
      );
    },
    onPointerUp: (e: React.PointerEvent<SVGGElement>) => {
      drag.current = null;
      if (e.currentTarget.hasPointerCapture(e.pointerId))
        e.currentTarget.releasePointerCapture(e.pointerId);
    },
    onKeyDown: (e: React.KeyboardEvent) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        onSelect(d.asset_id, rear);
      }
    },
    role: "button",
    tabIndex: 0,
    "aria-label": d.display_name,
    "data-rack-asset": d.asset_id,
  });
  const front = (rear: boolean, origin: number) => (
    <g
      key={origin}
      transform={`translate(${origin},0)`}
      data-rack-side={rear ? "rear" : "front"}
    >
      <text
        x={152}
        y={21}
        textAnchor="middle"
        fontSize={12}
        fill="var(--foreground-secondary)"
      >
        {t(rear ? "rack.sideRear" : "rack.sideFront")}
      </text>
      {spatial && (
        <g fill="none" stroke="var(--border-strong)" strokeDasharray="5 4">
          <path
            d={`M40 ${top} L140 ${top - 30} H380 V${top + H - 30} L280 ${top + H} M280 ${top} L380 ${top - 30} M140 ${top - 30} V${top + H - 30}`}
          />
          {side && (
            <path
              d={`M280 ${top} L380 ${top - 30} V${top + H - 30} L280 ${top + H}Z`}
              fill="var(--surface-subtle)"
              opacity=".5"
            />
          )}
          <text
            x={310}
            y={top - 36}
            fontSize="12"
            stroke="none"
            fill="var(--foreground-secondary)"
          >
            {t("rack.referencePlane")}
          </text>
        </g>
      )}
      <rect
        x={34}
        y={top - 8}
        width={254}
        height={H + 16}
        rx={5}
        fill="var(--sidebar)"
        stroke="var(--border-strong)"
      />
      <rect
        x={48}
        y={top}
        width={226}
        height={H}
        fill="var(--sidebar-accent)"
      />
      {Array.from({ length: Math.ceil(rack.height_u) }, (_, i) => (
        <g key={i}>
          <path
            d={`M48 ${top + i * scale} H274`}
            stroke="var(--sidebar-border)"
          />
          {i % 2 === 0 && (
            <text
              x={24}
              y={top + i * scale + 10}
              textAnchor="end"
              fontSize={11}
              fill="var(--foreground-secondary)"
            >
              {rack.height_u - i}
            </text>
          )}
          <rect
            x={39}
            y={top + i * scale + 4}
            width={3}
            height={4}
            rx="1"
            fill="var(--sidebar-muted)"
          />
          <rect
            x={280}
            y={top + i * scale + 4}
            width={3}
            height={4}
            rx="1"
            fill="var(--sidebar-muted)"
          />
        </g>
      ))}
      {valid.map((d) => {
        const p = d.placement!,
          u = drafts[d.asset_id] ?? p.u_start,
          y = top + (rack.height_u - u - p.u_height + 1) * scale,
          h = p.u_height * scale,
          active = d.asset_id === selected || highlighted.includes(d.asset_id),
          opposite = rear
            ? p.mounting_face === "front"
            : p.mounting_face === "rear",
          unknown = !p.mounting_face,
          offset = spatial && active && explode ? -28 : 0;
        const ps = ports.filter((v) => v.owner_asset_id === d.asset_id);
        return (
          <g key={d.asset_id} opacity={focus && selected && !active ? 0.22 : 1}>
            {offset !== 0 && (
              <path
                d={`M48 ${y} H${48 + offset} M274 ${y + h} H${274 + offset}`}
                fill="none"
                stroke="var(--primary)"
                strokeDasharray="4 3"
              />
            )}
            {spatial && (
              <path
                d={`M${274 + offset} ${y + 1} L374 ${y - 29} V${y + h - 31} L${274 + offset} ${y + h - 1}`}
                fill="none"
                stroke={active ? "var(--primary)" : "var(--border-strong)"}
                strokeDasharray="4 3"
                opacity=".65"
              />
            )}
            <g
              transform={`translate(${offset},0)`}
              {...select(d, rear)}
              className="cursor-pointer outline-none focus:stroke-ring"
            >
              <title>
                {d.display_name} · U{u} · {p.u_height}U ·{" "}
                {d.model_name ?? t("rack.unknown")}
              </title>
              <rect
                x={49}
                y={y + 1}
                width={224}
                height={Math.max(2, h - 2)}
                rx={2}
                fill={
                  active
                    ? "var(--primary)"
                    : opposite
                      ? "var(--surface-subtle)"
                      : kinds(d) === "switch"
                        ? "var(--sidebar-accent)"
                        : "var(--surface)"
                }
                stroke={active ? "var(--ring)" : "var(--border-strong)"}
                strokeWidth={active ? 2 : 1}
                strokeDasharray={opposite || unknown ? "4 3" : undefined}
              />
              <rect
                x={52}
                y={y + 3}
                width={3}
                height={Math.max(2, h - 6)}
                fill={active ? "var(--primary-foreground)" : "var(--primary)"}
                opacity=".6"
              />
              <text
                x={61}
                y={y + Math.min(h / 2 + 4, 18)}
                fontSize={12}
                fontWeight="600"
                fill={
                  active || (!opposite && kinds(d) === "switch")
                    ? "var(--primary-foreground)"
                    : "var(--foreground)"
                }
              >
                {h >= 12 ? caption(d.display_name, 28) : ""}
              </text>
              {h >= 46 && !rear && (
                <>
                  <text
                    x={61}
                    y={y + 35}
                    fontSize={12}
                    fill={
                      active
                        ? "var(--primary-foreground)"
                        : "var(--foreground-secondary)"
                    }
                  >
                    {caption(
                      d.model_name ?? t("rack.model") + " " + t("rack.unknown"),
                      28,
                    )}
                  </text>
                  <text
                    x={61}
                    y={y + h - 9}
                    fontSize={12}
                    fill={
                      active
                        ? "var(--primary-foreground)"
                        : "var(--foreground-secondary)"
                    }
                  >
                    {overlay === "compute"
                      ? d.expected_gpu_count === null
                        ? t("rack.unknownCount")
                        : d.expected_gpu_count + " " + t("rack.expectedGPU")
                      : `U${u} · ${p.u_height}U`}
                  </text>
                </>
              )}
              {rear &&
                active &&
                h >= 58 &&
                ps.slice(0, 6).map((port, i) => (
                  <g
                    key={port.port_id}
                    role="button"
                    tabIndex={0}
                    aria-label={port.name}
                    onClick={(e) => {
                      e.stopPropagation();
                      onPort(port);
                    }}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.stopPropagation();
                        e.preventDefault();
                        onPort(port);
                      }
                    }}
                  >
                    <rect
                      x={61 + (i % 3) * 66}
                      y={y + 25 + Math.floor(i / 3) * 21}
                      width={61}
                      height={18}
                      rx={3}
                      fill="var(--surface)"
                      stroke="var(--border)"
                    />
                    <text
                      x={91 + (i % 3) * 66}
                      y={y + 38 + Math.floor(i / 3) * 21}
                      textAnchor="middle"
                      fontSize={11}
                      fill="var(--primary)"
                    >
                      {caption(port.name, 9)}
                    </text>
                  </g>
                ))}
            </g>
          </g>
        );
      })}
      <text
        x={160}
        y={top + H + 32}
        textAnchor="middle"
        fontSize={12}
        fill="var(--foreground-secondary)"
      >
        {rack.name} · {rack.height_u}U
      </text>
    </g>
  );
  return (
    <svg
      width={width * zoom}
      height={(H + 100) * zoom}
      viewBox={`0 0 ${width} ${H + 100}`}
      className="mx-auto block shrink-0"
      role="img"
      aria-label={`${rack.name} ${t("rack." + mode)}`}
    >
      <defs>
        <pattern id={id} width="16" height="16" patternUnits="userSpaceOnUse">
          <path
            d="M16 0H0V16"
            fill="none"
            stroke="var(--border)"
            strokeWidth=".4"
          />
        </pattern>
      </defs>
      <rect width={width} height={H + 100} fill={`url(#${id})`} opacity=".45" />
      {section ? (
        <>
          <text x={48} y={22} fontSize={12} fill="var(--foreground-secondary)">
            {t("rack.section")} · {t("rack.front")} → {t("rack.rear")}
          </text>
          <path
            d={`M48 ${top} H400 V${top + H} H48Z`}
            fill="none"
            stroke="var(--border-strong)"
            strokeDasharray={rack.depth_mm ? undefined : "5 4"}
          />
          {valid.map((d) => {
            const p = d.placement!,
              y =
                top +
                (rack.height_u -
                  (drafts[d.asset_id] ?? p.u_start) -
                  p.u_height +
                  1) *
                  scale,
              h = p.u_height * scale,
              known =
                !!d.depth_mm &&
                !!rack.depth_mm &&
                ["front", "rear"].includes(p.mounting_face),
              w = known
                ? Math.min(352, (d.depth_mm! / rack.depth_mm!) * 352)
                : 220,
              x = p.mounting_face === "rear" ? 400 - w : 48,
              active =
                d.asset_id === selected || highlighted.includes(d.asset_id);
            return (
              <g
                key={d.asset_id}
                {...select(d)}
                className="cursor-pointer"
                opacity={focus && selected && !active ? 0.2 : 1}
              >
                <title>
                  {d.display_name} · {d.depth_mm ?? t("rack.unknown")} mm
                </title>
                <rect
                  x={x}
                  y={y + 1}
                  width={w}
                  height={Math.max(2, h - 2)}
                  fill={
                    known
                      ? active
                        ? "var(--primary)"
                        : "var(--surface)"
                      : "none"
                  }
                  stroke={active ? "var(--primary)" : "var(--border-strong)"}
                  strokeDasharray={known ? undefined : "5 4"}
                />
                <text
                  x={x + 7}
                  y={y + Math.min(h / 2 + 4, 18)}
                  fontSize={12}
                  fill={
                    known && active
                      ? "var(--primary-foreground)"
                      : "var(--foreground)"
                  }
                >
                  {caption(d.display_name, 29)}
                </text>
                {h > 40 && (
                  <text
                    x={x + 7}
                    y={y + h - 10}
                    fontSize={12}
                    fill={
                      known && active
                        ? "var(--primary-foreground)"
                        : "var(--foreground-secondary)"
                    }
                  >
                    {known ? d.depth_mm + " mm" : t("rack.unknownDepth")}
                  </text>
                )}
              </g>
            );
          })}
          <text
            x={48}
            y={top + H + 32}
            fontSize={12}
            fill="var(--foreground-secondary)"
          >
            {rack.depth_mm ? rack.depth_mm + " mm" : t("rack.fitUnknown")}
          </text>
        </>
      ) : dual ? (
        <>
          {front(false, 0)}
          {front(true, 300)}
        </>
      ) : (
        front(mode === "rear", spatial ? 16 : 24)
      )}
    </svg>
  );
}
