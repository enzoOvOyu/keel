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
    ["server_switch", "leaf_spine", "rack_leaf", "port_pair"].find(
      (x) => x === p.get("axes"),
    ) ?? "rack_leaf";
  const matrix = useQuery({
    queryKey: [
      ...source.key,
      "matrix",
      axes,
      p.get("row_cursor"),
      p.get("column_cursor"),
      p.get("q"),
    ],
    enabled: source.enabled && mode === "matrix",
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/matrix", {
          params: {
            query: {
              ...source.source,
              axes: axes as
                "rack_leaf" | "server_switch" | "leaf_spine" | "port_pair",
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
      cursor: p.get("member_cursor") || undefined,
      asset_id: p.get("owner") || undefined,
      port_id: p.get("port") || undefined,
      status: p.get("status") === "incomplete" ? "incomplete" : "all",
      q: p.get("q") || undefined,
      limit: mode === "bio" ? 24 : 25,
    },
    mode !== "matrix" || !!p.get("member"),
  );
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
      {p.get("member") && (
        <div className="flex items-center justify-between text-xs text-muted-foreground">
          <span>已固定单元格/束成员集合 · 表达切换保留同一来源</span>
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
                detail="· 为当前完整窗口无记录，不表示端口空闲；不同介质/事实类别分别下钻"
                action={<Counts coverage={matrix.data.coverage} />}
              />
              <div className="max-h-[620px] overflow-auto">
                <table className="topo-matrix">
                  <thead>
                    <tr>
                      <th>对象 / 对端</th>
                      {matrix.data.columns?.items.map((c) => (
                        <th key={c.id}>{c.label}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {matrix.data.rows?.items.map((r) => (
                      <tr key={r.id}>
                        <th>
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() =>
                              r.kind === "rack"
                                ? set({
                                    view: "racks",
                                    rack: r.id,
                                    mode: "spatial",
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
                        {matrix.data.columns?.items.map((c) => {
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
                                      aria-label={`${r.label} × ${c.label}: ${cell.connection_count} ${cell.media_type}`}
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
                      选择设备以读取全部已登记端口；下面仅为当前连接页端口。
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
      <Heading
        title="BioFabric"
        detail="端点方点才表示端接；交叉不是连接。最多24个原始Connection列，Cable身份独立保留"
      />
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
                {p.name}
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
      <Heading
        title="Port Panel · 编号示意"
        detail="已登记实例端口，含未连接端口；编号示意不是实体面板位置，无连接记录不表示空闲"
      />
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
              {
                items.filter(
                  (m) =>
                    m.endpoint_a?.port_id === p.port_id ||
                    m.endpoint_b?.port_id === p.port_id,
                ).length
              }{" "}
              records
            </span>
          </Button>
        ))}
      </div>
    </div>
  );
}
