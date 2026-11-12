import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Heading, Modes, Choice, Empty, type SetView } from "./shared";
import { QueryState, Counts, Pager, Members } from "./QueryShared";
import { useConnections, type S, type useTopologySource } from "./query";
type Source = ReturnType<typeof useTopologySource>;
export function QueryCabling({
  source,
  set,
}: {
  source: Source;
  set: SetView;
}) {
  const p = source.params,
    mode = p.get("mode") ?? "matrix";
  const axes =
    [
      "server_switch",
      "server_leaf",
      "leaf_spine",
      "rack_leaf",
      "port_pair",
    ].find((x) => x === p.get("axes")) ?? "rack_leaf";
  const matrix = useQuery({
    queryKey: [
      ...source.key,
      "matrix",
      axes,
      p.get("row_cursor"),
      p.get("column_cursor"),
      p.get("q"),
    ],
    enabled: source.enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/matrix", {
          params: {
            query: {
              ...source.source,
              axes: axes as
                | "rack_leaf"
                | "server_switch"
                | "server_leaf"
                | "leaf_spine"
                | "port_pair",
              row_cursor: p.get("row_cursor") || undefined,
              column_cursor: p.get("column_cursor") || undefined,
              row_limit: 24,
              column_limit: 16,
              q: p.get("q") || undefined,
            },
          },
          signal,
        }),
      ),
    retry: false,
  });
  const incomplete = useConnections(source, {
    status: "incomplete",
    limit: 1,
    q: p.get("q") || undefined,
  });
  const openInventory = (status: string | null, member: string | null) =>
    set({
      mode: "inventory",
      status,
      member,
      member_root: member ? (source.source.root_id ?? null) : null,
      member_cursor: null,
      owner: null,
      port: null,
      selected: null,
      row: null,
      col: null,
    });
  const portInventory = useConnections(
    source,
    {
      view: "ports",
      asset_id: p.get("owner") || undefined,
      limit: 96,
      cursor: p.get("port_cursor") || undefined,
    },
    mode === "panel" && !!p.get("owner"),
  );
  const records = useConnections(
    source,
    {
      member_query_ref: p.get("member") || undefined,
      root_id: p.get("member")
        ? (p.get("member_root") ?? source.source.root_id)
        : source.source.root_id,
      cursor: p.get("member_cursor") || undefined,
      asset_id: p.get("owner") || undefined,
      port_id: p.get("port") || undefined,
      status: p.get("status") === "incomplete" ? "incomplete" : "all",
      q: p.get("q") || undefined,
      limit: mode === "bio" ? 24 : 25,
    },
    mode !== "matrix" || !!p.get("member"),
  );
  const compareAxis = (a: S["TopologyAxisItem"], b: S["TopologyAxisItem"]) =>
    a.label.localeCompare(b.label, undefined, { numeric: true }) ||
    a.id.localeCompare(b.id);
  const rows = [...(matrix.data?.rows?.items ?? [])].sort(compareAxis),
    columns = [...(matrix.data?.columns?.items ?? [])].sort(compareAxis);
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap justify-between gap-3">
        <Modes
          value={mode}
          items={["matrix", "bio", "panel", "inventory"]}
          onChange={(mode) => set({ mode, member_cursor: null })}
        />
        {mode === "matrix" && (
          <Choice
            label="矩阵轴"
            value={axes}
            options={[
              { id: "rack_leaf", label: "Rack × Leaf" },
              { id: "server_switch", label: "Server × Switch" },
              { id: "server_leaf", label: "Server × Leaf" },
              { id: "leaf_spine", label: "Leaf × Spine" },
              { id: "port_pair", label: "Port Pair" },
            ]}
            onChange={(axes) =>
              set({
                axes,
                row: null,
                col: null,
                member: null,
                row_cursor: null,
                column_cursor: null,
                member_cursor: null,
              })
            }
          />
        )}
      </div>
      <div className="flex flex-wrap items-center gap-2 text-xs">
        <Button
          size="sm"
          variant="ghost"
          onClick={() => openInventory(null, null)}
        >
          全部连接
        </Button>
        <Button
          size="sm"
          variant={p.get("status") === "incomplete" ? "secondary" : "outline"}
          onClick={() => openInventory("incomplete", null)}
        >
          缺端 {incomplete.data?.coverage.total ?? "—"}
        </Button>
        <Button
          size="sm"
          variant={
            p.get("member") === matrix.data?.excluded_member_query_ref
              ? "secondary"
              : "outline"
          }
          disabled={!matrix.data?.excluded_member_query_ref}
          onClick={() =>
            openInventory(null, matrix.data!.excluded_member_query_ref!)
          }
        >
          矩阵外 {matrix.data?.coverage.excluded ?? "—"}
        </Button>
      </div>
      {p.get("member") && (
        <div className="flex items-center justify-between text-xs text-muted-foreground">
          <span>选中连接集合</span>
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              set({ member: null, member_cursor: null, row: null, col: null })
            }
          >
            清除集合
          </Button>
        </div>
      )}
      {mode === "matrix" && (
        <>
          <QueryState query={matrix} />
          {matrix.data && (
            <div className="topo-surface overflow-hidden">
              <Heading
                title="Connection Matrix"
                action={<Counts coverage={matrix.data.coverage} />}
              />
              <div className="max-h-[620px] overflow-auto">
                <table className="topo-matrix">
                  <thead className="sticky top-0 z-20 bg-surface">
                    <tr>
                      <th className="sticky left-0 z-30 bg-surface">
                        对象 / 对端
                      </th>
                      {columns.map((c) => {
                        const parts = c.label.split("-");
                        const last = parts.pop();
                        return (
                          <th
                            key={c.id}
                            className="min-w-36 px-3 py-2 text-center"
                            title={c.label}
                          >
                            <span className="block text-sm">{last}</span>
                            <span className="mt-1 block text-xs font-normal text-muted-foreground">
                              {parts.join("-")}
                            </span>
                          </th>
                        );
                      })}
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((r) => (
                      <tr key={r.id}>
                        <th
                          className="sticky left-0 z-10 bg-surface"
                          style={{ top: "auto" }}
                        >
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() =>
                              r.kind === "rack"
                                ? set({
                                    view: "racks",
                                    rack: r.id,
                                    mode: "spatial",
                                    member_cursor: null,
                                    mapping_cursor: null,
                                    port_cursor: null,
                                  })
                                : set({
                                    selected: r.id,
                                    selected_kind:
                                      r.kind === "port" ? "port" : "asset",
                                  })
                            }
                          >
                            {r.label}
                          </Button>
                        </th>
                        {columns.map((c) => {
                          const cells = matrix.data.cells.filter(
                            (cell) =>
                              cell.row_id === r.id && cell.column_id === c.id,
                          );
                          return (
                            <td key={c.id}>
                              {cells.length
                                ? cells.map((cell) => (
                                    <Button
                                      key={cell.member_query_ref}
                                      aria-label={`${r.label} × ${c.label}: ${cell.connection_count}连接`}
                                      title={`${cell.connection_count}连接 / ${cell.cable_count ?? "?"}线缆 · ${cell.media_type !== "unknown" ? cell.media_type : "介质未提供"}`}
                                      size="sm"
                                      variant="ghost"
                                      className={
                                        "topo-cell has-members " +
                                        (p.get("member") ===
                                        cell.member_query_ref
                                          ? "is-selected"
                                          : "")
                                      }
                                      onClick={() =>
                                        set({
                                          member: cell.member_query_ref,
                                          member_root:
                                            source.source.root_id ?? null,
                                          row: r.id,
                                          col: c.id,
                                          member_cursor: null,
                                          selected: null,
                                        })
                                      }
                                    >
                                      {cell.connection_count}
                                      {cells.length > 1 && (
                                        <span className="ml-1 text-xs">
                                          {cell.media_type}
                                        </span>
                                      )}
                                    </Button>
                                  ))
                                : matrix.data.window_complete
                                  ? "·"
                                  : "未加载"}
                            </td>
                          );
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
                {!matrix.data.rows?.items.length && <Empty />}
              </div>
              <div className="flex flex-wrap items-center justify-between border-t px-3">
                <span className="text-xs text-muted-foreground">
                  行 {matrix.data.rows?.items.length} /{" "}
                  {matrix.data.rows?.total}
                </span>
                <Pager
                  more={matrix.data.rows?.has_more ?? false}
                  cursor={matrix.data.rows?.next_cursor ?? null}
                  set={set}
                  name="row_cursor"
                  extra={{ member: null, member_cursor: null }}
                />
                <span className="text-xs text-muted-foreground">
                  列 {matrix.data.columns?.items.length} /{" "}
                  {matrix.data.columns?.total}
                </span>
                <Pager
                  more={matrix.data.columns?.has_more ?? false}
                  cursor={matrix.data.columns?.next_cursor ?? null}
                  set={set}
                  name="column_cursor"
                  extra={{ member: null, member_cursor: null }}
                />
              </div>
            </div>
          )}
        </>
      )}
      {(mode !== "matrix" || p.get("member")) && (
        <>
          <QueryState query={records} />
          {records.data && (
            <>
              {mode === "bio" ? (
                <BioFabric items={records.data.items} set={set} />
              ) : mode === "panel" ? (
                <>
                  {p.get("owner") && <QueryState query={portInventory} />}
                  <PortPanel
                    items={records.data.items}
                    ports={portInventory.data?.ports}
                    set={set}
                  />
                  {portInventory.data && (
                    <Pager
                      more={portInventory.data.has_more}
                      cursor={portInventory.data.next_cursor}
                      set={set}
                      name="port_cursor"
                    />
                  )}
                  {!p.get("owner") && (
                    <p className="text-xs text-muted-foreground">
                      选择设备，查看全部登记端口。
                    </p>
                  )}
                </>
              ) : null}
              {mode === "bio" ? (
                <Pager
                  more={records.data.has_more}
                  cursor={records.data.next_cursor}
                  set={set}
                  name="member_cursor"
                />
              ) : (
                <Members
                  data={records.data}
                  set={set}
                  title={
                    mode === "matrix"
                      ? "精确单元格成员"
                      : "Connection Inventory"
                  }
                />
              )}
            </>
          )}
        </>
      )}
    </div>
  );
}
function BioFabric({
  items,
  set,
}: {
  items: S["TopologyConnectionMember"][];
  set: SetView;
}) {
  const ownerNames = new Map<string, string>();
  for (const m of items) {
    if (m.asset_a) ownerNames.set(m.asset_a.asset_id, m.asset_a.display_name);
    if (m.asset_b) ownerNames.set(m.asset_b.asset_id, m.asset_b.display_name);
  }
  const ports = [
    ...new Map(
      items
        .flatMap((m) => [m.endpoint_a, m.endpoint_b])
        .filter((p) => p !== null)
        .map((p) => [p.port_id, p]),
    ).values(),
  ];
  const height = Math.max(150, 70 + ports.length * 26),
    width = Math.max(700, 270 + items.length * 42);
  return (
    <div className="topo-surface">
      <Heading title="BioFabric" />
      <div className="max-h-[620px] overflow-auto">
        <svg
          width={width}
          height={height}
          role="img"
          aria-label="BioFabric exact endpoints"
        >
          {ports.map((p, i) => (
            <g key={p.port_id}>
              <text
                x={12}
                y={61 + i * 26}
                fontSize={12}
                fill="var(--muted-foreground)"
              >
                {ownerNames.get(p.owner_asset_id) ?? "设备"} / {p.name}
              </text>
              <line
                x1={230}
                x2={width - 20}
                y1={56 + i * 26}
                y2={56 + i * 26}
                stroke="var(--border)"
              />
            </g>
          ))}
          {items.map((m, i) => {
            const a = ports.findIndex(
                (p) => p.port_id === m.endpoint_a?.port_id,
              ),
              b = ports.findIndex((p) => p.port_id === m.endpoint_b?.port_id);
            const y1 = a >= 0 ? 56 + a * 26 : 32,
              y2 = b >= 0 ? 56 + b * 26 : y1 + 30,
              x = 250 + i * 42;
            return (
              <g
                key={m.connection.connection_id}
                role="button"
                tabIndex={0}
                onClick={() =>
                  set({
                    selected: m.connection.connection_id,
                    selected_kind: "connection",
                  })
                }
                onKeyDown={(e) => {
                  if (e.key === "Enter")
                    set({
                      selected: m.connection.connection_id,
                      selected_kind: "connection",
                    });
                }}
                style={{ cursor: "pointer" }}
              >
                <title>
                  {m.connection.connection_id} ·{" "}
                  {m.cable?.cable_id ?? "无Cable"}
                </title>
                <text
                  x={x}
                  y={20}
                  textAnchor="middle"
                  fontSize={12}
                  fill="var(--muted-foreground)"
                >
                  {i + 1}
                </text>
                <line
                  x1={x}
                  x2={x}
                  y1={y1}
                  y2={y2}
                  stroke="var(--primary)"
                  strokeWidth={2}
                  strokeDasharray={a < 0 || b < 0 ? "4 3" : undefined}
                />
                {[a, b].map((index, k) =>
                  index >= 0 ? (
                    <rect
                      key={k}
                      x={x - 4}
                      y={56 + index * 26 - 4}
                      width={8}
                      height={8}
                      fill="var(--primary)"
                    />
                  ) : (
                    <text
                      key={k}
                      x={x}
                      y={y2}
                      fill="var(--warning)"
                      fontSize={14}
                    >
                      ?
                    </text>
                  ),
                )}
              </g>
            );
          })}
        </svg>
      </div>
    </div>
  );
}
function PortPanel({
  items,
  ports: inventory,
  set,
}: {
  items: S["TopologyConnectionMember"][];
  ports?: S["CmdbPort"][];
  set: SetView;
}) {
  const ports = inventory ?? [
    ...new Map(
      items
        .flatMap((m) => [m.endpoint_a, m.endpoint_b])
        .filter((p) => p !== null)
        .map((p) => [p.port_id, p]),
    ).values(),
  ];
  return (
    <div className="topo-surface">
      <Heading title="端口面板" />
      <div className="grid grid-cols-3 gap-2 p-4 sm:grid-cols-6 lg:grid-cols-8">
        {ports.map((p) => (
          <Button
            key={p.port_id}
            className="h-auto min-w-0 flex-col border px-2 py-3"
            variant="ghost"
            title={p.port_id}
            onClick={() =>
              set({
                port: p.port_id,
                owner: p.owner_asset_id,
                member: null,
                member_cursor: null,
                selected: p.port_id,
                selected_kind: "port",
              })
            }
          >
            <span className="max-w-full truncate font-mono text-xs">
              {p.name}
            </span>
            <span className="text-xs text-muted-foreground">
              {items.some(
                (m) =>
                  m.endpoint_a?.port_id === p.port_id ||
                  m.endpoint_b?.port_id === p.port_id,
              )
                ? "本页有连接"
                : "查看连接"}
            </span>
          </Button>
        ))}
      </div>
    </div>
  );
}
