import { useId } from "react";
import { useTranslation } from "react-i18next";
import type { Device, Rack, Port } from "./model";
export function Elevation({
  rack,
  devices,
  selected,
  onSelect,
  compact = false,
  rear = false,
  spatial = false,
  section = false,
  drafts = {},
  overlay = "asset",
  focus = false,
  explode = false,
  cutaway = false,
  ports = [],
}: {
  rack: Rack;
  devices: Device[];
  selected: string;
  onSelect: (id: string) => void;
  compact?: boolean;
  rear?: boolean;
  spatial?: boolean;
  section?: boolean;
  drafts?: Record<string, number>;
  overlay?: string;
  focus?: boolean;
  explode?: boolean;
  cutaway?: boolean;
  ports?: Port[];
}) {
  const { t } = useTranslation(),
    id = useId().replaceAll(":", "");
  const scale = compact ? 4 : 11,
    top = 40,
    bottom = top + rack.height_u * scale,
    x = compact ? 18 : 48,
    inner = compact ? 120 : 238,
    width = compact ? 160 : 350;
  const ds = devices.filter((d) => d.rack_id === rack.rack_id && d.placement);
  const activeId =
    ports.find((p) => p.port_id === selected)?.owner_asset_id ?? selected;
  if (rack.geometry_known === false)
    return (
      <div className="flex h-56 items-center justify-center text-sm text-muted-foreground">
        {t("topo.geometryMissing")}
      </div>
    );
  return (
    <svg
      viewBox={`${spatial && explode ? -70 : 0} 0 ${width + (spatial ? 115 : 0) + (spatial && explode ? 70 : 0)} ${bottom + 42}`}
      className={compact ? "h-56 w-full" : "h-auto max-h-[700px] w-full"}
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
                fontSize="12"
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
          active = activeId === d.asset_id,
          offset = spatial && explode && active ? -60 : 0;
        const ps = ports.filter((p) => p.owner_asset_id === d.asset_id),
          switchDevice = d.asset_type !== "server";
        return (
          <g key={d.asset_id} opacity={focus && activeId && !active ? 0.22 : 1}>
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
              aria-label={`${d.display_name} U${u}`}
              className="cursor-pointer outline-none focus:stroke-ring"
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
                  section
                    ? "var(--surface)"
                    : active
                      ? "var(--primary)"
                      : switchDevice
                        ? "var(--sidebar-accent)"
                        : `url(#${id}device)`
                }
                stroke={active ? "var(--primary)" : "var(--border-strong)"}
                strokeWidth={active ? 2 : 1}
                strokeDasharray={section ? "5 3" : undefined}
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
                    fontSize="12"
                    fontWeight="600"
                    fill={
                      !section && (active || switchDevice)
                        ? "var(--primary-foreground)"
                        : "var(--foreground)"
                    }
                  >
                    {d.display_name}
                  </text>
                  {h > 45 && !rear && (
                    <text
                      x={x + 23}
                      y={y + h - 12}
                      fontSize="12"
                      fill={
                        active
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
                    ps.slice(0, 4).map((port, i) => (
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
                          x={x + 23 + i * 48}
                          y={y + h - 26}
                          width="42"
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
                          x={x + 44 + i * 48}
                          y={y + h - 13}
                          textAnchor="middle"
                          fontSize="12"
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
        fontSize="12"
        className="fill-muted-foreground"
      >
        {rack.name} · {rack.height_u}U{rear ? " · " + t("topo.portIndex") : ""}
      </text>
    </svg>
  );
}
