import type { ReactNode } from "react";
import { useMemo } from "react";
import { Button } from "@keel/ui/components/button";
import { Heading, type SetView } from "./shared";
import { QueryState, MemberTable, Pager, Counts } from "./QueryShared";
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
  const { rows, rowIndex, columns } = useMemo(
    () => bioFabricModel(data),
    [data],
  );
  const selected = columns.find(
    (column) => column.column_id === source.params.get("bio_column"),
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
  const height = Math.max(112, rows.length * 28),
    width = Math.max(520, columns.length * 52 + 28);
  const choose = (id: string) =>
    set({
      bio_column: id,
      bio_member_cursor: null,
      selected: null,
      selected_kind: null,
    });
  const openPort = (id: string) => set({ selected: id, selected_kind: "port" });
  const focusPort =
    source.params.get("selected_kind") === "port"
      ? source.params.get("selected")
      : null;
  return (
    <div className="space-y-3" data-biofabric>
      <section className="topo-surface overflow-hidden">
        <Heading
          title="BioFabric"
          action={
            <div className="flex flex-wrap items-center gap-3">
              {scopeControl}
              <span className="text-xs text-muted-foreground">
                {columns.length} / {data.column_total ?? columns.length}{" "}
                {c("列", "columns")} · {data.coverage.total}{" "}
                {c("条端接", "terminations")}
              </span>
            </div>
          }
        />
        <div
          className="bio-index-scroll"
          tabIndex={0}
          aria-label={c(
            "端口线缆索引，支持横向和纵向滚动",
            "Port and cable index, scroll horizontally and vertically",
          )}
        >
          <div
            className="bio-index"
            style={{ gridTemplateColumns: `300px ${width}px` }}
          >
            <div className="bio-corner">
              {c("设备 / Physical Port", "Device / Physical Port")}
            </div>
            <div className="bio-column-heads" style={{ width }}>
              {columns.map((column, i) => (
                <button
                  key={column.column_id}
                  className={`bio-column-head ${selected?.column_id === column.column_id ? "active" : ""}`}
                  style={{ left: 2 + i * 52 }}
                  data-bio-column={column.column_id}
                  aria-label={`${c("列", "Column")} ${i + 1} · ${column.cable_id ? "Cable" : "Connection"} ${column.column_id}`}
                  title={`${column.cable_id ? "Cable" : c("未关联Cable的端接", "Unbound connection")} ${column.column_id} · ${column.connection_count} ${c("条端接", "terminations")}`}
                  onClick={() => choose(column.column_id)}
                >
                  <strong>
                    {String(i + 1).padStart(2, "0")}
                    {!column.coherent ? " !" : ""}
                  </strong>
                  <small>{column.cable_id ? "Cable" : "Conn."}</small>
                </button>
              ))}
            </div>
            <div className="bio-port-labels" style={{ minHeight: height }}>
              {rows.map((row) => (
                <button
                  key={row.port.port_id}
                  data-bio-port={row.port.port_id}
                  className={`bio-port-label ${focusPort === row.port.port_id ? "active" : ""}`}
                  onClick={() => openPort(row.port.port_id)}
                  title={`${row.owner} / ${row.port.name} · ${row.port.port_id}`}
                >
                  <span>{row.owner}</span>
                  <span aria-hidden="true">/</span>
                  <strong>{row.port.name}</strong>
                </button>
              ))}
              {!rows.length && (
                <p className="p-4 text-xs text-muted-foreground">
                  {columns.length
                    ? c(
                        "尚无可定位端口，点击列查看原始端接",
                        "No recorded ports; select a column to inspect its records",
                      )
                    : c(
                        "当前范围尚无线缆端接",
                        "No cable terminations in this scope",
                      )}
                </p>
              )}
            </div>
            <svg
              width={width}
              height={height}
              role="img"
              aria-label="BioFabric"
              className="bio-plot"
            >
              {rows.map((row, i) => (
                <line
                  key={row.port.port_id}
                  x1={0}
                  x2={width}
                  y1={14 + i * 28}
                  y2={14 + i * 28}
                  stroke={
                    focusPort === row.port.port_id
                      ? "var(--primary)"
                      : "var(--border)"
                  }
                />
              ))}
              {columns.map((column, i) => {
                const x = 26 + i * 52,
                  first = column.members[0];
                const a = rowIndex.get(first?.endpoint_a?.port_id ?? ""),
                  b = rowIndex.get(first?.endpoint_b?.port_id ?? "");
                const known = a ?? b,
                  missing =
                    column.coherent && (a === undefined || b === undefined);
                return (
                  <g key={column.column_id} data-bio-cable={column.column_id}>
                    <rect
                      x={x - 18}
                      width={36}
                      height={height}
                      fill={
                        selected?.column_id === column.column_id
                          ? "color-mix(in srgb,var(--primary) 8%,transparent)"
                          : "transparent"
                      }
                      role="button"
                      tabIndex={0}
                      aria-label={`${c("查看列", "Inspect column")} ${i + 1}`}
                      onClick={() => choose(column.column_id)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" || e.key === " ") {
                          e.preventDefault();
                          choose(column.column_id);
                        }
                      }}
                    />
                    {column.coherent && a !== undefined && b !== undefined && (
                      <line
                        data-bio-pair
                        x1={x}
                        x2={x}
                        y1={14 + a * 28}
                        y2={14 + b * 28}
                        stroke="var(--primary)"
                        strokeWidth={2}
                        pointerEvents="none"
                      />
                    )}
                    {missing && known !== undefined && (
                      <g pointerEvents="none">
                        <line
                          x1={x}
                          x2={x}
                          y1={14 + known * 28}
                          y2={known * 28 + 3}
                          stroke="var(--warning)"
                          strokeDasharray="3 2"
                        />
                        <text
                          x={x + 7}
                          y={known * 28 + 10}
                          fill="var(--warning)"
                          fontSize={12}
                        >
                          ?
                        </text>
                      </g>
                    )}
                    {!column.coherent && (
                      <text
                        x={x + 10}
                        y={14}
                        fill="var(--warning)"
                        fontSize={12}
                        pointerEvents="none"
                      >
                        !
                      </text>
                    )}
                    {!column.endpoints.length && (
                      <text
                        x={x}
                        y={32}
                        fill="var(--warning)"
                        textAnchor="middle"
                        pointerEvents="none"
                      >
                        ?
                      </text>
                    )}
                    {column.endpoints.map((id) => {
                      const row = rowIndex.get(id)!,
                        port = rows[row];
                      return (
                        <g
                          key={id}
                          data-bio-endpoint={id}
                          role="button"
                          tabIndex={0}
                          aria-label={`${port.owner} / ${port.port.name}`}
                          onClick={() => openPort(id)}
                          onKeyDown={(e) => {
                            if (e.key === "Enter" || e.key === " ") {
                              e.preventDefault();
                              openPort(id);
                            }
                          }}
                          className="bio-endpoint"
                        >
                          <title>
                            {port.owner} / {port.port.name} · {id}
                          </title>
                          <rect
                            x={x - 9}
                            y={5 + row * 28}
                            width={18}
                            height={18}
                            fill="transparent"
                          />
                          <rect
                            x={x - 4}
                            y={10 + row * 28}
                            width={8}
                            height={8}
                            fill={
                              focusPort === id
                                ? "var(--foreground)"
                                : "var(--primary)"
                            }
                          />
                        </g>
                      );
                    })}
                  </g>
                );
              })}
            </svg>
          </div>
        </div>
        <div className="cabling-matrix-footer">
          <span>
            {c(
              "一行一个端口 · 一列一根线缆 · 方点才是端接；交叉不表示连接",
              "One port per row · one cable per column · only squares are endpoints; crossings are not connections",
            )}
          </span>
          <span>
            {c(
              "! 多组端点或成员未展开，查看明细",
              "! Multiple endpoint pairs or additional members; inspect details",
            )}
          </span>
        </div>
      </section>
      {!selected && (
        <section className="topo-surface">
          <Heading
            title={c(
              "当前线缆列 / 可追溯原记录",
              "Current cable columns / recorded members",
            )}
            action={
              <span className="text-xs text-muted-foreground">
                {data.items.length} /{" "}
                {columns.reduce((n, column) => n + column.connection_count, 0)}{" "}
                {c("条端接", "terminations")}
              </span>
            }
          />
          <MemberTable
            items={data.items}
            set={(values) => {
              const record =
                values.selected_kind === "connection"
                  ? data.items.find(
                      (m) => m.connection.connection_id === values.selected,
                    )
                  : undefined;
              set({
                ...values,
                ...(record
                  ? {
                      bio_column:
                        record.connection.cable_id ??
                        record.connection.connection_id,
                      bio_member_cursor: null,
                    }
                  : {}),
              });
            }}
          />
          {columns.some((column) => column.members_partial) && (
            <p className="border-t px-4 py-2 text-xs text-muted-foreground">
              {c(
                "部分线缆有更多记录，点击对应列查看全部成员。",
                "Some cables have more records; select their column for all members.",
              )}
            </p>
          )}
        </section>
      )}
      {selected && (
        <>
          <div className="flex items-center justify-between text-xs">
            <span className="min-w-0 break-all">
              {selected.cable_id ? "Cable" : "Connection"} ·{" "}
              {selected.column_id} · {selected.connection_count}{" "}
              {c("条端接", "terminations")}
            </span>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => set({ bio_column: null, bio_member_cursor: null })}
            >
              {c("关闭成员", "Close members")}
            </Button>
          </div>
          <QueryState query={members} />
          {members.data && (
            <section className="topo-surface">
              <Heading
                title={c(
                  "线缆 / 精确端接成员",
                  "Cable / exact termination members",
                )}
                action={<Counts coverage={members.data.coverage} />}
              />
              <MemberTable items={members.data.items} set={set} />
              <Pager
                more={members.data.has_more}
                cursor={members.data.next_cursor}
                set={set}
                name="bio_member_cursor"
              />
            </section>
          )}
        </>
      )}
    </div>
  );
}
