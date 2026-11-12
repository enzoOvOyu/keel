import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Network, Cable, ArrowRight } from "lucide-react";
import { Heading, Modes, type SetView } from "./shared";
import { QueryState, Members, MemberTable, Pager } from "./QueryShared";
import { useConnections, type useTopologySource } from "./query";
import { useSession } from "../auth/session";
type Source = ReturnType<typeof useTopologySource>;
export function QueryTrace({ source, set }: { source: Source; set: SetView }) {
  const p = source.params,
    { session } = useSession(),
    port = p.get("port") ?? "",
    mode = p.get("mode") === "logical" ? "logical" : "physical";
  const starts = useConnections(
    source,
    { limit: 12, cursor: p.get("member_cursor") || undefined },
    !port,
  );
  const trace = useQuery({
    queryKey: [
      ...source.key,
      "trace",
      port,
      mode,
      p.get("candidate"),
      p.get("member_cursor"),
    ],
    enabled: source.enabled && !!port,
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
            mode,
          },
          signal,
        }),
      ),
    retry: false,
  });
  const first = trace.data?.items[0];
  const startAsset =
    first?.endpoint_a?.port_id === port
      ? first?.asset_a
      : first?.endpoint_b?.port_id === port
        ? first?.asset_b
        : undefined;
  const branches = useConnections(
    source,
    {
      asset_id: startAsset?.asset_id,
      limit: 12,
      cursor: p.get("branch_cursor") || undefined,
    },
    !!startAsset && mode === "physical",
  );
  const reasonText = {
    endpoint_boundary:
      "已追踪到登记端点；没有明确的内部贯通关系，不继续穿越设备。",
    missing_endpoint: "该连接缺少一端记录；保留已知端点及连接证据。",
    select_connection: "此端口存在多个连接候选，请选择本次要追踪的连接。",
    no_record: "当前固定版本未登记此端口的连接。",
    unsupported: "当前没有支持此查询的转发或贯通证据；物理端接仍可查看。",
  };
  return (
    <div className="space-y-4">
      <Modes
        value={mode}
        items={["physical", "logical"]}
        onChange={(mode) =>
          set({ mode, member_cursor: null, branch_cursor: null })
        }
      />
      {!port ? (
        <>
          <p className="text-sm text-muted-foreground">
            从真实连接选择起始端口；或从设备端口、连接证据进入追踪。
          </p>
          <QueryState query={starts} />
          {starts.data && <Members data={starts.data} set={set} />}
        </>
      ) : (
        <>
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              set({
                port: null,
                candidate: null,
                member_cursor: null,
                branch_cursor: null,
              })
            }
          >
            重选起点
          </Button>
          <QueryState query={trace} />
          {trace.data && (
            <div className="topo-surface">
              <Heading
                title="Metro Trace"
                detail={reasonText[trace.data.reason]}
              />
              {trace.data.reason === "select_connection" ? (
                <div className="space-y-2 p-4">
                  {trace.data.items.map((m) => (
                    <Button
                      key={m.connection.connection_id}
                      variant="outline"
                      className="h-auto w-full justify-between gap-4 whitespace-normal p-3 text-left"
                      onClick={() =>
                        set({
                          candidate: m.connection.connection_id,
                          selected: null,
                          member_cursor: null,
                          branch_cursor: null,
                        })
                      }
                    >
                      <span>
                        {m.asset_a?.display_name ?? "未知设备"} ·{" "}
                        {m.endpoint_a?.name ?? "缺失端点"} ↔{" "}
                        {m.asset_b?.display_name ?? "未知设备"} ·{" "}
                        {m.endpoint_b?.name ?? "缺失端点"}
                      </span>
                      <span className="shrink-0 text-xs">选择追踪</span>
                    </Button>
                  ))}
                </div>
              ) : (
                trace.data.items.map((m) => {
                  // 阅读顺序从用户选中的端口出发，存储的 A/B 顺序不代表方向。
                  const reverse = m.endpoint_b?.port_id === port;
                  const a = reverse ? "b" : "a",
                    b = reverse ? "a" : "b";
                  return (
                    <div
                      key={m.connection.connection_id}
                      className="topo-route overflow-x-auto"
                    >
                      <div className="flex min-w-[720px] items-center justify-center px-6 py-10">
                        {[
                          {
                            id: m[`endpoint_${a}`]?.port_id,
                            label: m[`asset_${a}`]?.display_name ?? "未知设备",
                            sub: m[`endpoint_${a}`]?.name,
                            Icon: Network,
                            kind: "port",
                          },
                          {
                            id: m.connection.connection_id,
                            label:
                              "Connection " +
                              m.connection.connection_id.slice(0, 8),
                            sub: m.cable
                              ? "Cable " + m.cable.cable_id.slice(0, 8)
                              : "无Cable CI",
                            Icon: Cable,
                            kind: "connection",
                          },
                          {
                            id: m[`endpoint_${b}`]?.port_id,
                            label: m[`asset_${b}`]?.display_name ?? "缺失端点",
                            sub: m[`endpoint_${b}`]?.name,
                            Icon: Network,
                            kind: "port",
                          },
                        ].map((n, i) => (
                          <div key={i} className="flex items-center">
                            {i > 0 && (
                              <ArrowRight className="mx-6 shrink-0 text-primary" />
                            )}
                            <Button
                              variant="ghost"
                              className="h-auto max-w-64 flex-col border bg-surface p-5"
                              disabled={!n.id}
                              onClick={() =>
                                set({ selected: n.id!, selected_kind: n.kind })
                              }
                            >
                              <n.Icon className="mb-3 size-6 text-primary" />
                              <span className="max-w-full truncate">
                                {n.label}
                              </span>
                              <span className="font-mono text-xs text-muted-foreground">
                                {n.sub ?? "未知"}
                              </span>
                            </Button>
                          </div>
                        ))}
                      </div>
                    </div>
                  );
                })
              )}
              <Heading
                title="端接证据"
                detail="箭头仅表示阅读顺序；端点引用及来源沿用同一固定版本。"
              />
              <MemberTable items={trace.data.items} set={set} />
              <div className="grid gap-3 border-t p-4 md:grid-cols-2">
                {trace.data.items.map((m) => (
                  <div
                    key={m.connection.connection_id}
                    className="min-w-0 space-y-1 text-xs"
                  >
                    <p className="font-medium">
                      {m.asset_a?.display_name ?? "未知端点"} ↔{" "}
                      {m.asset_b?.display_name ?? "未知端点"}
                    </p>
                    <p className="text-muted-foreground">
                      来源摘要 · {m.connection.fact_state}
                    </p>
                    {m.connection.provenance.slice(0, 1).map((e) => (
                      <p
                        key={e.evidence_ref}
                        className="break-words text-muted-foreground"
                      >
                        {e.source_system} · 来源时间 {e.observed_at} · 记录时间{" "}
                        {e.received_at}
                      </p>
                    ))}
                    <Button
                      variant="link"
                      className="h-auto p-0 text-xs"
                      onClick={() =>
                        set({
                          selected: m.connection.connection_id,
                          selected_kind: "connection",
                        })
                      }
                    >
                      查看完整来源与端点证据
                    </Button>
                  </div>
                ))}
              </div>
              <Pager
                more={trace.data.has_more}
                cursor={trace.data.next_cursor}
                set={set}
                name="member_cursor"
              />
            </div>
          )}
          {startAsset && mode === "physical" && (
            <div className="topo-surface">
              <Heading
                title={`${startAsset.display_name} · 独立关联连接`}
                detail="同设备的其他登记端接；不表示本路径的下一跳、备路或故障传播。"
              />
              <QueryState query={branches} />
              {branches.data && (
                <>
                  <MemberTable
                    items={branches.data.items.filter(
                      (m) =>
                        !trace.data?.items.some(
                          (x) =>
                            x.connection.connection_id ===
                            m.connection.connection_id,
                        ),
                    )}
                    set={set}
                  />
                  <Pager
                    more={branches.data.has_more}
                    cursor={branches.data.next_cursor}
                    set={set}
                    name="branch_cursor"
                  />
                </>
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
}
