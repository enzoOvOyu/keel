import { Button } from "@keel/ui/components/button";
import { useEngineeringCopy, type QuerySource } from "./CablingTraceShared";
import { useTopologyMatrix } from "./query";
import { Heading, type SetView } from "./shared";
import { Pager, QueryState, Counts } from "./QueryShared";
export function LocalOverviewMatrix({
  source,
  rack,
  set,
}: {
  source: QuerySource;
  rack: string;
  set: SetView;
}) {
  const c = useEngineeringCopy(),
    p = source.params;
  const query = useTopologyMatrix(source, {
    axes: "server_leaf",
    root_id: rack,
    network_scope: undefined,
    row_limit: 12,
    column_limit: 6,
    row_cursor: p.get("local_row_cursor") ?? undefined,
    column_cursor: p.get("local_column_cursor") ?? undefined,
  });
  const data = query.data;
  const cells = new Map<string, NonNullable<typeof data>["cells"]>();
  for (const cell of data?.cells ?? []) {
    const k = cell.row_id + ":" + cell.column_id;
    cells.set(k, [...(cells.get(k) ?? []), cell]);
  }
  return (
    <section className="topo-surface overflow-hidden">
      <Heading
        title={c(
          "服务器 × Leaf · 局部连接",
          "Servers × Leaf · local connections",
        )}
        action={data ? <Counts coverage={data.coverage} /> : undefined}
      />
      <QueryState query={query} />
      {data && (
        <>
          <div className="max-h-80 overflow-auto">
            <table className="topo-matrix">
              <thead>
                <tr>
                  <th>{c("服务器 / 交换机", "Server / switch")}</th>
                  {data.columns?.items.map((col) => (
                    <th key={col.id}>
                      <Button
                        className="h-auto max-w-40 whitespace-normal py-2 text-left text-xs"
                        variant="ghost"
                        onClick={() =>
                          set({ selected: col.id, selected_kind: "asset" })
                        }
                      >
                        {col.label}
                      </Button>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {data.rows?.items.map((row) => (
                  <tr key={row.id}>
                    <th className="sticky left-0">
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() =>
                          set({ selected: row.id, selected_kind: "asset" })
                        }
                      >
                        {row.label}
                      </Button>
                    </th>
                    {data.columns?.items.map((col) => (
                      <td key={col.id}>
                        {(cells.get(row.id + ":" + col.id) ?? []).map(
                          (cell) => (
                            <Button
                              key={cell.member_query_ref}
                              size="sm"
                              variant="ghost"
                              className="topo-cell has-members"
                              title={cell.media_type}
                              onClick={() =>
                                set({
                                  member: cell.member_query_ref,
                                  member_root: rack,
                                  member_cursor: null,
                                  network: null,
                                  row: row.id,
                                  col: col.id,
                                  bundle: null,
                                })
                              }
                            >
                              {cell.connection_count}
                            </Button>
                          ),
                        )}
                        {!cells.has(row.id + ":" + col.id) && (
                          <span className="text-muted-foreground/40">·</span>
                        )}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            {!data.rows?.items.length && (
              <p className="p-6 text-sm text-muted-foreground">
                {c(
                  "当前机柜未登记服务器与 Leaf 的端接。",
                  "No server–Leaf terminations registered in this rack.",
                )}
              </p>
            )}
          </div>
          <div className="flex justify-end gap-3 text-xs">
            <Pager
              name="local_row_cursor"
              set={set}
              more={data.rows?.has_more ?? false}
              cursor={data.rows?.next_cursor ?? null}
            />
            <Pager
              name="local_column_cursor"
              set={set}
              more={data.columns?.has_more ?? false}
              cursor={data.columns?.next_cursor ?? null}
            />
          </div>
        </>
      )}
    </section>
  );
}
