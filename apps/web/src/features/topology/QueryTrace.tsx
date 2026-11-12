import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Network, Cable, ArrowRight, GitBranch } from "lucide-react";
import { Heading, type SetView } from "./shared";
import { QueryState, MemberTable, Pager } from "./QueryShared";
import { useConnections, type useTopologySource, type S } from "./query";
import { useSession } from "../auth/session";
type Source = ReturnType<typeof useTopologySource>;
type Member = S["TopologyConnectionMember"];
const reasons = {
  endpoint_boundary: "已到达设备端口",
  missing_endpoint: "缺少对端",
  select_connection: "选择要追踪的连接",
  no_record: "未找到端接记录",
  unsupported: "暂无转发数据",
};
export function QueryTrace({ source, set }: { source: Source; set: SetView }) {
  const p = source.params;
  const { session } = useSession();
  const port = p.get("port") ?? "";
  const logical = p.get("mode") === "logical";
  const starts = useConnections(
    source,
    {
      q: p.get("q") || undefined,
      limit: 12,
      cursor: p.get("member_cursor") || undefined,
    },
    !port && !logical,
  );
  const trace = useQuery({
    queryKey: [
      ...source.key,
      "trace",
      port,
      p.get("candidate"),
      p.get("member_cursor"),
    ],
    enabled: source.enabled && !!port && !logical,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST("/topology/trace", {
          params: {
            query: {
              ...source.source,
              cursor: p.get("member_cursor") || undefined,
              limit: 12,
            },
            header: { "X-CSRF-Token": session?.csrf_token ?? "" },
          },
          body: {
            from_port_id: port,
            candidate_connection_id: p.get("candidate") || undefined,
            mode: "physical",
          },
          signal,
        }),
      ),
    retry: false,
  });
  const first = trace.data?.items[0];
  const startAsset =
    first?.endpoint_a?.port_id === port
      ? first.asset_a
      : first?.endpoint_b?.port_id === port
        ? first.asset_b
        : undefined;
  const branches = useConnections(
    source,
    {
      asset_id: startAsset?.asset_id,
      limit: 12,
      cursor: p.get("branch_cursor") || undefined,
    },
    !!startAsset,
  );
  const choose = (m: Member, side: "a" | "b") =>
    set({
      port: m[`endpoint_${side}`]?.port_id ?? null,
      candidate: m.connection.connection_id,
      mode: "physical",
      selected: null,
      member_cursor: null,
      branch_cursor: null,
    });
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Button
          size="sm"
          variant="secondary"
          onClick={() => set({ mode: "physical" })}
        >
          物理追踪
        </Button>
        <Button size="sm" variant="ghost" disabled title="尚未接入转发表">
          逻辑追踪
        </Button>
        {port ? (
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              set({
                port: null,
                candidate: null,
                selected: null,
                member_cursor: null,
                branch_cursor: null,
              })
            }
          >
            重选起点
          </Button>
        ) : (
          <Input
            className="max-w-sm"
            placeholder="搜索设备或端口"
            value={p.get("q") ?? ""}
            onChange={(e) =>
              set({ q: e.target.value || null, member_cursor: null })
            }
          />
        )}
      </div>
      {logical ? (
        <div className="topo-surface p-6 text-sm text-muted-foreground">
          尚未接入转发表
        </div>
      ) : !port ? (
        <div className="topo-surface">
          <Heading title="选择起始端口" />
          <QueryState query={starts} />
          <div className="divide-y">
            {starts.data?.items.map((m) => (
              <div
                key={m.connection.connection_id}
                className="grid gap-2 p-3 sm:grid-cols-[1fr_auto_1fr]"
              >
                {(["a", "b"] as const).map((side, i) => (
                  <div key={side} className="contents">
                    {i > 0 && (
                      <ArrowRight className="hidden size-4 self-center text-muted-foreground sm:block" />
                    )}
                    <Button
                      variant="ghost"
                      className="h-auto min-w-0 justify-start py-2 text-left"
                      disabled={!m[`endpoint_${side}`]}
                      onClick={() => choose(m, side)}
                    >
                      <Network className="size-4 shrink-0" />
                      <span className="min-w-0">
                        <span className="block truncate">
                          {m[`asset_${side}`]?.display_name ?? "未知设备"}
                        </span>
                        <span className="text-xs text-muted-foreground">
                          {m[`endpoint_${side}`]?.name ?? "缺少端口"}
                        </span>
                      </span>
                    </Button>
                  </div>
                ))}
              </div>
            ))}
          </div>
          {starts.data && (
            <Pager
              more={starts.data.has_more}
              cursor={starts.data.next_cursor}
              set={set}
              name="member_cursor"
            />
          )}
        </div>
      ) : (
        <>
          <QueryState query={trace} />
          {trace.data && (
            <>
              <div className="topo-surface overflow-hidden">
                <Heading title="物理路径" detail={reasons[trace.data.reason]} />
                {trace.data.reason === "select_connection" ? (
                  <div className="divide-y">
                    {trace.data.items.map((m) => (
                      <Button
                        key={m.connection.connection_id}
                        variant="ghost"
                        className="h-auto w-full justify-between whitespace-normal p-4 text-left"
                        onClick={() =>
                          choose(m, m.endpoint_a?.port_id === port ? "a" : "b")
                        }
                      >
                        {m.asset_a?.display_name} · {m.endpoint_a?.name} ↔{" "}
                        {m.asset_b?.display_name} · {m.endpoint_b?.name}
                        <ArrowRight className="size-4 shrink-0" />
                      </Button>
                    ))}
                  </div>
                ) : (
                  trace.data.items.map((m) => {
                    const a = m.endpoint_b?.port_id === port ? "b" : "a",
                      b = a === "a" ? "b" : "a";
                    const stops = [
                      {
                        id: m[`endpoint_${a}`]?.port_id,
                        label: m[`asset_${a}`]?.display_name ?? "缺少端点",
                        sub: m[`endpoint_${a}`]?.name,
                        Icon: Network,
                        kind: "port",
                      },
                      {
                        id: m.connection.connection_id,
                        label:
                          m.cable?.media_type &&
                          m.cable.media_type !== "unknown"
                            ? m.cable.media_type
                            : "连接",
                        sub:
                          m.cable?.length_mm == null
                            ? undefined
                            : `${m.cable.length_mm / 1000} m`,
                        Icon: Cable,
                        kind: "connection",
                      },
                      {
                        id: m[`endpoint_${b}`]?.port_id,
                        label: m[`asset_${b}`]?.display_name ?? "缺少端点",
                        sub: m[`endpoint_${b}`]?.name,
                        Icon: Network,
                        kind: "port",
                      },
                    ];
                    return (
                      <div
                        key={m.connection.connection_id}
                        className="topo-route overflow-x-auto px-6 py-5"
                      >
                        <div className="relative grid min-w-[600px] grid-cols-3 gap-4">
                          <div
                            className={`pointer-events-none absolute left-[16%] right-[16%] top-5 border-t-2 ${m.integrity === "incomplete" ? "border-dashed" : ""} border-primary/50`}
                          />
                          {stops.map((n, i) => (
                            <Button
                              key={i}
                              variant="ghost"
                              className="relative h-auto min-w-0 flex-col gap-2 px-2 py-0 hover:bg-transparent"
                              disabled={!n.id}
                              onClick={() =>
                                set({ selected: n.id!, selected_kind: n.kind })
                              }
                            >
                              <span className="flex size-10 items-center justify-center rounded-full border-2 border-primary bg-surface text-primary">
                                {n.id ? <n.Icon className="size-4" /> : "?"}
                              </span>
                              <span className="max-w-full truncate text-sm">
                                {n.label}
                              </span>
                              <span className="text-xs text-muted-foreground">
                                {n.sub ?? "—"}
                              </span>
                            </Button>
                          ))}
                        </div>
                      </div>
                    );
                  })
                )}
                <Pager
                  more={trace.data.has_more}
                  cursor={trace.data.next_cursor}
                  set={set}
                  name="member_cursor"
                />
              </div>
              <div className="grid items-start gap-4 xl:grid-cols-[280px_minmax(0,1fr)]">
                <details className="topo-surface" open>
                  <summary className="cursor-pointer border-b p-4 text-sm font-semibold">
                    关联端口
                  </summary>
                  {startAsset && (
                    <div className="px-4 pt-3 text-xs text-muted-foreground">
                      {startAsset.display_name}
                    </div>
                  )}
                  {startAsset && <QueryState query={branches} />}
                  <div className="max-h-96 overflow-y-auto p-3">
                    {branches.data?.items
                      .filter(
                        (m) =>
                          !trace.data.items.some(
                            (x) =>
                              x.connection.connection_id ===
                              m.connection.connection_id,
                          ),
                      )
                      .map((m) => {
                        const side =
                            m.asset_a?.asset_id === startAsset?.asset_id
                              ? "a"
                              : "b",
                          remote = side === "a" ? "b" : "a";
                        return (
                          <Button
                            key={m.connection.connection_id}
                            variant="ghost"
                            className="h-auto w-full min-w-0 justify-start py-3 text-left"
                            onClick={() => choose(m, side)}
                          >
                            <GitBranch className="size-4 shrink-0 text-muted-foreground" />
                            <span className="min-w-0">
                              <span className="block truncate">
                                {m[`endpoint_${side}`]?.name ?? "未知端口"}
                              </span>
                              <span className="block truncate text-xs text-muted-foreground">
                                {m[`asset_${remote}`]?.display_name ??
                                  "缺少对端"}{" "}
                                · {m[`endpoint_${remote}`]?.name}
                              </span>
                            </span>
                          </Button>
                        );
                      })}
                    {!startAsset && (
                      <p className="p-2 text-sm text-muted-foreground">
                        暂无关联端口
                      </p>
                    )}
                  </div>
                  {branches.data && (
                    <Pager
                      more={branches.data.has_more}
                      cursor={branches.data.next_cursor}
                      set={set}
                      name="branch_cursor"
                    />
                  )}
                </details>
                <div className="topo-surface min-w-0">
                  <Heading
                    title="端接明细"
                    action={
                      first ? (
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() =>
                            set({
                              view: "cabling",
                              mode: "inventory",
                              q: first.connection.connection_id,
                              port: null,
                              selected: null,
                              member: null,
                              member_cursor: null,
                            })
                          }
                        >
                          定位布线记录
                        </Button>
                      ) : undefined
                    }
                  />
                  <MemberTable
                    items={trace.data.items}
                    set={set}
                    showTrace={false}
                  />
                </div>
              </div>
            </>
          )}
        </>
      )}
    </div>
  );
}
