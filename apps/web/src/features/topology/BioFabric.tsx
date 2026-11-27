import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Columns3, Crosshair, X } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Heading, type SetView } from "./shared";
import { QueryState, MemberTable, Pager } from "./QueryShared";
import { useConnections, type MemberQuery, type S } from "./query";
import { useEngineeringCopy, type QuerySource } from "./CablingTraceShared";
import { bioFabricModel } from "./biofabric-model";

export function BioFabric({
  data,
  collection,
  source,
  set,
  scopeControl,
}: {
  data: S["TopologyConnections"];
  collection: Partial<MemberQuery>;
  source: QuerySource;
  set: SetView;
  scopeControl?: ReactNode;
}) {
  const c = useEngineeringCopy();
  const dense = source.params.get("bio_density") === "compact";
  const fabric = useMemo(() => bioFabricModel(data, dense), [data, dense]);
  const {
    rows,
    devices,
    columns,
    bands,
    parallel,
    width,
    height,
    rowHeight,
    deviceHeight,
    step,
  } = fabric;
  const [hovered, hover] = useState<string>();
  const scroll = useRef<HTMLDivElement>(null);
  const table = useRef<HTMLElement>(null);
  const selected = columns.find(
    (column) => column.column_id === source.params.get("bio_column"),
  );
  const active =
    columns.find((column) => column.column_id === hovered) ?? selected;
  const selectedPort =
    source.params.get("selected_kind") === "port"
      ? source.params.get("selected")
      : null;
  const activePorts = new Set(
    active?.endpoints.map((port) => port.port.port_id),
  );
  const members = useConnections(
    source,
    {
      ...collection,
      view: "connections",
      cable_id: selected?.cable_id ?? undefined,
      connection_id: selected?.connection_id ?? undefined,
      cursor: source.params.get("bio_member_cursor") || undefined,
      limit: 25,
    },
    !!selected,
  );

  const choose = (id: string) =>
    set({
      bio_column: id,
      bio_member_cursor: null,
      selected: null,
      selected_kind: null,
    });
  const openPort = (id: string) => set({ selected: id, selected_kind: "port" });
  const focusColumn = (
    column: (typeof columns)[number],
    endpoint?: "a" | "b",
  ) => {
    const element = scroll.current;
    if (!element) return;
    const labelWidth = element.querySelector(".bio-corner")?.clientWidth ?? 0;
    const availableWidth = element.clientWidth - labelWidth;
    const visibleHeight =
      element.clientHeight -
      (element.querySelector(".bio-column-heads")?.clientHeight ?? 0);
    const y = endpoint
      ? (column[endpoint]?.y ?? Infinity)
      : Math.min(...column.endpoints.map((port) => port.y));
    element.scrollTo({
      left:
        column.x < element.scrollLeft ||
        column.x > element.scrollLeft + availableWidth
          ? column.x - availableWidth / 2
          : element.scrollLeft,
      top:
        Number.isFinite(y) &&
        (y < element.scrollTop || y > element.scrollTop + visibleHeight)
          ? Math.max(y - 36, 0)
          : element.scrollTop,
    });
  };
  useEffect(() => {
    if (selected) focusColumn(selected);
  }, [selected]);
  const planeText = (plane?: string) =>
    plane === "A" || plane === "B"
      ? c(`${plane} 平面`, `Plane ${plane}`)
      : plane === "compute"
        ? c("计算网", "Compute")
        : plane;
  const anomalyText = (kind?: string) =>
    kind === "review"
      ? c("多组端点或另有成员", "Multiple pairs or additional members")
      : kind === "incomplete"
        ? c("缺端", "Incomplete")
        : "";
  const bandText = (band: (typeof bands)[number]) =>
    anomalyText(band.key) ||
    [planeText(band.plane), band.label].filter(Boolean).join(" · ") ||
    c("配线", "Cabling");
  const selectedCable = selected?.members.find((member) => member.cable)?.cable;
  const cableFacts = selectedCable
    ? [
        selectedCable.media_type !== "unknown" && selectedCable.media_type,
        selectedCable.length_mm != null &&
          `${(selectedCable.length_mm / 1000).toLocaleString()} m`,
        selectedCable.rated_speed_bps != null &&
          c(
            `额定 ${(selectedCable.rated_speed_bps / 1e9).toLocaleString()} Gbps`,
            `Rated ${(selectedCable.rated_speed_bps / 1e9).toLocaleString()} Gbps`,
          ),
      ].filter(Boolean)
    : [];
  const visibleMembers = columns.reduce(
    (n, column) => n + column.connection_count,
    0,
  );
  const incomplete = columns.filter((v) => v.anomaly === "incomplete").length;
  const ambiguous = columns.filter((v) => v.anomaly === "review").length;

  return (
    <div className="space-y-3" data-biofabric>
      <section className="topo-surface overflow-hidden">
        <Heading
          title="BioFabric"
          action={
            <div className="flex flex-wrap items-center gap-2">
              {scopeControl}
              <Button
                size="sm"
                variant={dense ? "secondary" : "outline"}
                aria-pressed={dense}
                onClick={() => set({ bio_density: dense ? null : "compact" })}
              >
                <Columns3 className="size-4" />
                {c("紧凑", "Compact")}
              </Button>
            </div>
          }
        />
        <div className="bio-status">
          <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-1">
            <span className="font-medium text-foreground tabular-nums">
              {columns.length} / {data.column_total ?? columns.length}{" "}
              {c("列", "columns")}
            </span>
            <span>
              {c(
                `本页 ${rows.length} 个端口 · ${visibleMembers} 条端接`,
                `Page · ${rows.length} ports · ${visibleMembers} terminations`,
              )}
            </span>
            {incomplete > 0 && (
              <span className="bio-status-alert">
                ? {incomplete} {c("缺端列", "incomplete")}
              </span>
            )}
            {ambiguous > 0 && (
              <span className="bio-status-alert">
                ! {ambiguous} {c("需核线", "to inspect")}
              </span>
            )}
          </div>
          <Pager
            more={data.has_more}
            cursor={data.next_cursor}
            set={set}
            name="bio_cursor"
            extra={{ bio_column: null, bio_member_cursor: null }}
          />
        </div>
        {parallel.length > 0 && (
          <div
            className="bio-patterns"
            aria-label={c("本页并行配线", "Parallel cabling on this page")}
          >
            <span>{c("并行配线", "Parallel cabling")}</span>
            {parallel.map((block) => (
              <Button
                key={block.start}
                size="sm"
                variant="outline"
                className="bio-pattern-chip"
                title={block.label}
                onClick={() => {
                  const column = columns[block.start];
                  choose(column.column_id);
                  focusColumn(column);
                  table.current
                    ?.querySelector<HTMLButtonElement>(
                      `[data-bio-column="${column.column_id}"]`,
                    )
                    ?.focus({ preventScroll: true });
                }}
              >
                <span>
                  #{block.start + 1}–{block.end}
                </span>
                <span className="truncate">{block.label}</span>
              </Button>
            ))}
          </div>
        )}
        {!columns.length ? (
          <div className="bio-empty">
            {c(
              "当前范围没有可显示的配线。",
              "No cabling records in this scope.",
            )}
          </div>
        ) : (
          <div
            ref={scroll}
            className="bio-index-scroll"
            tabIndex={0}
            aria-label={c(
              "BioFabric 配线画布，支持横向和纵向滚动",
              "BioFabric cabling canvas, scroll horizontally and vertically",
            )}
          >
            <div
              className="bio-index"
              style={{
                gridTemplateColumns: `var(--bio-label-width) ${width}px`,
              }}
            >
              <div className="bio-corner">
                <span>{c("设备 / 物理端口", "Device / physical port")}</span>
                <small>
                  {devices.length} {c("台设备", "devices")}
                </small>
              </div>
              <div
                className="bio-column-heads"
                ref={(node) => {
                  table.current = node;
                }}
                style={{ width }}
              >
                {bands.map((band) => (
                  <div
                    key={band.start}
                    className="bio-column-band"
                    data-plane={band.plane}
                    style={{
                      left: band.start * step,
                      width: (band.end - band.start) * step,
                    }}
                    title={bandText(band)}
                  >
                    {bandText(band)}
                  </div>
                ))}
                {columns.map((column, i) => (
                  <button
                    key={column.column_id}
                    type="button"
                    className="bio-column-head"
                    data-bio-column={column.column_id}
                    data-active={active?.column_id === column.column_id}
                    data-selected={selected?.column_id === column.column_id}
                    aria-pressed={selected?.column_id === column.column_id}
                    style={{ left: i * step, width: step }}
                    title={[
                      column.label,
                      planeText(column.plane),
                      column.rail,
                      column.column_id,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                    aria-label={`${c("查看列", "Inspect column")} ${i + 1} · ${column.label}`}
                    onPointerEnter={() => hover(column.column_id)}
                    onPointerLeave={() => hover(undefined)}
                    onFocus={() => hover(column.column_id)}
                    onBlur={() => hover(undefined)}
                    onKeyDown={(event) => {
                      const step =
                        event.key === "ArrowLeft"
                          ? -1
                          : event.key === "ArrowRight"
                            ? 1
                            : 0;
                      const adjacent = columns[i + step];
                      if (!step || !adjacent) return;
                      event.preventDefault();
                      table.current
                        ?.querySelector<HTMLButtonElement>(
                          `[data-bio-column="${adjacent.column_id}"]`,
                        )
                        ?.focus();
                    }}
                    onClick={() => choose(column.column_id)}
                  >
                    <span>{String(i + 1).padStart(2, "0")}</span>
                    {column.anomaly ? (
                      <span className="bio-status-alert">
                        {column.anomaly === "review" ? "!" : "?"}
                      </span>
                    ) : (
                      !column.cable_id && <small>CI</small>
                    )}
                  </button>
                ))}
              </div>
              <div className="bio-port-labels" style={{ minHeight: height }}>
                {devices.map((device) => (
                  <div
                    key={device.id}
                    className="bio-device-label"
                    style={{ top: device.y, height: deviceHeight }}
                    title={device.label}
                  >
                    <strong>{device.label}</strong>
                    <small>
                      {[device.rack, device.u == null ? null : `U${device.u}`]
                        .filter(Boolean)
                        .join(" · ") || `${device.count} ${c("口", "ports")}`}
                    </small>
                  </div>
                ))}
                {rows.map((row) => (
                  <button
                    key={row.port.port_id}
                    type="button"
                    data-bio-port={row.port.port_id}
                    className="bio-port-label"
                    data-active={
                      activePorts.has(row.port.port_id) ||
                      selectedPort === row.port.port_id
                    }
                    style={{ top: row.y - rowHeight / 2, height: rowHeight }}
                    title={`${row.owner} / ${row.port.name}`}
                    onClick={() => openPort(row.port.port_id)}
                  >
                    <strong>{row.port.name}</strong>
                    <small>
                      {row.port.supported_speed_bps.length
                        ? [...new Set(row.port.supported_speed_bps)]
                            .map((rate) => `${rate / 1e9}G`)
                            .join("/")
                        : ""}
                    </small>
                  </button>
                ))}
              </div>
              <svg
                width={width}
                height={height}
                role="img"
                aria-label={c(
                  "真实端口及线缆端接",
                  "Recorded ports and cable terminations",
                )}
                className="bio-plot"
              >
                {devices.map((device) => (
                  <rect
                    key={device.id}
                    x={0}
                    y={device.y}
                    width={width}
                    height={deviceHeight}
                    className="bio-device-band"
                  />
                ))}
                {parallel.map((run) => (
                  <rect
                    key={run.start}
                    x={run.start * step}
                    y={0}
                    width={(run.end - run.start) * step}
                    height={height}
                    className="bio-parallel-band"
                  />
                ))}
                {active && (
                  <rect
                    x={active.x - step / 2}
                    y={0}
                    width={step}
                    height={height}
                    className="bio-active-column"
                  />
                )}
                {rows.map((row) => (
                  <line
                    key={row.port.port_id}
                    x1={Math.max(1, row.first - step * 0.32)}
                    x2={Math.min(width, row.last + step * 0.32)}
                    y1={row.y}
                    y2={row.y}
                    className="bio-thread"
                    data-active={
                      activePorts.has(row.port.port_id) ||
                      selectedPort === row.port.port_id
                    }
                  />
                ))}
                {columns.map((column, i) => {
                  const { x, a, b } = column;
                  const known = a ?? b;
                  const missing = column.coherent && !!known && (!a || !b);
                  return (
                    <g
                      key={column.column_id}
                      data-bio-cable={column.column_id}
                      data-plane={column.plane}
                      data-focused={active?.column_id === column.column_id}
                      onPointerEnter={() => hover(column.column_id)}
                      onPointerLeave={() => hover(undefined)}
                    >
                      <rect
                        x={i * step + 2}
                        width={step - 4}
                        height={height}
                        fill="transparent"
                        className="bio-cable-target"
                        onClick={() => choose(column.column_id)}
                      />
                      {column.coherent && a && b && (
                        <line
                          data-bio-pair
                          x1={x}
                          x2={x}
                          y1={a.y}
                          y2={b.y}
                          className="bio-wire"
                        />
                      )}
                      {missing && (
                        <g className="bio-missing">
                          <line x1={x} x2={x} y1={known.y - 11} y2={known.y} />
                          <text x={x + 6} y={known.y - 8}>
                            ?
                          </text>
                        </g>
                      )}
                      {!column.endpoints.length && (
                        <text
                          className="bio-unknown"
                          x={x}
                          y={deviceHeight + 12}
                          textAnchor="middle"
                        >
                          ?
                        </text>
                      )}
                      {column.endpoints.map((row) => (
                        <g
                          className="bio-endpoint"
                          key={row.port.port_id}
                          data-bio-endpoint={row.port.port_id}
                          onClick={() => openPort(row.port.port_id)}
                        >
                          <title>
                            {row.owner} / {row.port.name}
                          </title>
                          <rect
                            x={x - 8}
                            y={row.y - 8}
                            width={16}
                            height={16}
                            fill="transparent"
                          />
                          <rect
                            className="bio-termination"
                            x={x - 3.5}
                            y={row.y - 3.5}
                            width={7}
                            height={7}
                          />
                        </g>
                      ))}
                    </g>
                  );
                })}
              </svg>
            </div>
          </div>
        )}
        {columns.length > 0 && (
          <div className="bio-legend">
            <span>
              <i aria-hidden="true" />
              {c(
                "方点表示端接，穿过横线的交叉点没有端接",
                "Squares mark terminations; crossings carry no junction",
              )}
            </span>
            {selected && (
              <div className="flex flex-wrap items-center gap-1">
                {selected.coherent &&
                  (["a", "b"] as const).map((side) => {
                    const port = selected[side];
                    if (!port) return null;
                    return (
                      <Button
                        key={side}
                        variant="ghost"
                        size="sm"
                        title={`${port.owner} / ${port.port.name}`}
                        onClick={() => focusColumn(selected, side)}
                      >
                        {c(
                          `定位 ${side.toUpperCase()} 端`,
                          `Locate endpoint ${side.toUpperCase()}`,
                        )}
                      </Button>
                    );
                  })}
                {!selected.coherent && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => focusColumn(selected)}
                  >
                    <Crosshair className="size-4" />
                    {c("定位所选线缆", "Locate selected cable")}
                  </Button>
                )}
              </div>
            )}
          </div>
        )}
      </section>
      {selected && (
        <section className="topo-surface overflow-hidden">
          <Heading
            title={selected.label}
            action={
              <div className="flex items-center gap-2">
                {selected.anomaly && (
                  <span className="text-xs bio-status-alert">
                    {anomalyText(selected.anomaly)}
                  </span>
                )}
                <span className="text-xs text-muted-foreground">
                  {selected.connection_count} {c("条端接", "terminations")}
                </span>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={c("关闭成员", "Close members")}
                  onClick={() =>
                    set({ bio_column: null, bio_member_cursor: null })
                  }
                >
                  <X className="size-4" />
                </Button>
              </div>
            }
          />
          {cableFacts.length > 0 && (
            <p className="border-b px-4 py-2 text-xs text-muted-foreground">
              {cableFacts.join(" · ")}
            </p>
          )}
          <QueryState query={members} />
          {members.data && (
            <>
              <MemberTable items={members.data.items} set={set} />
              <Pager
                more={members.data.has_more}
                cursor={members.data.next_cursor}
                set={set}
                name="bio_member_cursor"
              />
            </>
          )}
        </section>
      )}
    </div>
  );
}
