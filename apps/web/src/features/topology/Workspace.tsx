import "./i18n";
import "./topology.css";
import { useCallback, useEffect } from "react";
import { useTranslation } from "react-i18next";
import { useSearchParams, useParams } from "@/routing";
import {
  Layers,
  Network,
  Grid2X2,
  Route,
  Server,
  X,
  RefreshCw,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Input } from "@keel/ui/components/input";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { useIsMobile } from "@keel/ui/hooks/use-mobile";
import { Heading, Choice, type SetView } from "./shared";
import { QueryGraphs } from "./QueryGraphs";
import { QueryCabling } from "./QueryCabling";
import { QueryTrace } from "./QueryTrace";
import { QueryRacks } from "./QueryRacks";
import { QueryState, MemberEndpoint } from "./QueryShared";
import { useTopologySource, useSubgraph, useConnections } from "./query";
const views = [
  ["global", Layers],
  ["fabric", Network],
  ["cabling", Grid2X2],
  ["trace", Route],
  ["racks", Server],
] as const;
export function TopologyWorkspace() {
  const { t } = useTranslation(),
    [p, setParams] = useSearchParams(),
    route = useParams(),
    source = useTopologySource();
  const mobile = useIsMobile();
  const requested = p.get("view") ?? route.workspace ?? "global",
    view = views.some(([v]) => v === requested) ? requested : "global";
  const set: SetView = useCallback(
    (values) =>
      setParams((old) => {
        const next = new URLSearchParams(old);
        for (const [k, v] of Object.entries(values)) {
          if (v === null) next.delete(k);
          else next.set(k, v);
        }
        return next;
      }),
    [setParams],
  );
  useEffect(() => {
    const escape = (event: KeyboardEvent) => {
      if (event.key === "Escape") set({ selected: null });
    };
    window.addEventListener("keydown", escape);
    return () => window.removeEventListener("keydown", escape);
  }, [set]);
  const context = useSubgraph(source, { view: "assets", limit: 1 });
  const c = context.data?.context;
  return (
    <div className="topology-workspace -m-4 md:-m-6">
      <header className="border-b bg-surface px-4 pt-5 md:px-6">
        <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
              KEEL / {t("topo.title")}
              <Badge variant="outline">
                CMDB ·{" "}
                {source.source.stage === "network_implementation"
                  ? "Network Implementation"
                  : source.source.stage === "installed"
                    ? "Installed"
                    : "Planning"}
              </Badge>
            </div>
            <h1 className="text-2xl">{t("topo." + view)}</h1>
            <p className="mt-1 text-sm text-muted-foreground">
              {t("topo." + view + "Desc")}
            </p>
          </div>
          <Button
            size="sm"
            variant="outline"
            onClick={async () => {
              const current = await source.scenario.refetch();
              if (current.data?.cmdb_revision_id)
                set({
                  revision: current.data.cmdb_revision_id,
                  selected: null,
                  member: null,
                  row_cursor: null,
                  column_cursor: null,
                  cursor: null,
                  bundle_cursor: null,
                  rack: null,
                });
            }}
          >
            <RefreshCw className="size-4" />
            刷新来源
          </Button>
        </div>
      </header>
      <div className="topo-lifecycle flex flex-wrap gap-3 border-b bg-surface px-6 py-3 text-xs">
        {(
          [
            ["planning", "Planning"],
            ["network_implementation", "Network Implementation"],
            ["installed", "Installed"],
          ] as const
        ).map(([stage, label]) => {
          const availability = c?.stage_availability?.find(
            (a) => a.stage === stage,
          );
          const disabled =
            stage !== "planning" &&
            (!availability || availability.state === "unavailable");
          return (
            <Button
              key={stage}
              size="sm"
              variant={source.source.stage === stage ? "secondary" : "ghost"}
              disabled={disabled}
              title={availability?.reason ?? undefined}
              onClick={() =>
                set({
                  stage,
                  release: source.source.release_id ?? c?.release_id ?? null,
                  member: null,
                  member_cursor: null,
                  branch_cursor: null,
                  cursor: null,
                  bundle_cursor: null,
                  row_cursor: null,
                  column_cursor: null,
                  selected: null,
                  mapping_cursor: null,
                })
              }
            >
              {label}
              <span className="text-xs text-muted-foreground">
                {stage === "planning"
                  ? c?.release_id
                    ? "已发布"
                    : "准备中 / 未发布"
                  : disabled
                    ? stage === "installed"
                      ? "等待 Provision 交付"
                      : "等待 Fabric 交付"
                    : availability?.state === "partial"
                      ? "部分交付"
                      : "可用"}
              </span>
            </Button>
          );
        })}
        <span className="ml-auto break-all font-mono text-muted-foreground">
          {source.source.cmdb_revision_id}
        </span>
      </div>
      <div className="space-y-4 p-4 md:p-6">
        {!source.enabled && <QueryState query={source.scenario} />}
        {!source.enabled &&
          !source.scenario.isPending &&
          !source.scenario.error && (
            <div className="topo-surface p-6 text-sm">
              当前项目尚未准备 Topology 固定版本，请在 Kickoff 完成拓扑准备。
            </div>
          )}
        {source.enabled && (
          <>
            <QueryState query={context} />
            <div className="flex flex-wrap gap-3">
              <Choice
                label="网络范围"
                value={p.get("network") ?? "all"}
                options={[
                  { id: "all", label: "所有已知与未分类网络" },
                  ...(c?.network_scopes ?? []).map((n) => ({
                    id: n.key,
                    label: n.label,
                  })),
                ]}
                onChange={(network) =>
                  set({
                    network: network === "all" ? null : network,
                    cursor: null,
                    bundle_cursor: null,
                    member: null,
                    member_cursor: null,
                    row_cursor: null,
                    column_cursor: null,
                  })
                }
              />
              {(view === "global" ||
                view === "fabric" ||
                view === "cabling") && (
                <Input
                  className="h-9 max-w-sm bg-surface"
                  aria-label="搜索当前固定版本"
                  placeholder="搜索设备或稳定身份"
                  value={p.get("q") ?? ""}
                  onChange={(e) =>
                    set({
                      q: e.target.value || null,
                      directory_cursor: null,
                      member_cursor: null,
                      row_cursor: null,
                      column_cursor: null,
                    })
                  }
                />
              )}
            </div>
            {!!c?.gaps?.length && (
              <details className="topo-surface p-3 text-xs">
                <summary className="cursor-pointer">
                  来源与精度说明 · {c.gaps.length}
                </summary>
                <div className="mt-3 space-y-2">
                  {c.gaps.map((g, i) => (
                    <div key={i}>
                      {g.requirement_ids.join(", ")} · {g.message} · {g.count}
                    </div>
                  ))}
                </div>
              </details>
            )}
            <div
              className={
                "grid items-start gap-4 " +
                (p.get("selected") ? "xl:grid-cols-[minmax(0,1fr)_320px]" : "")
              }
            >
              <main className="min-w-0">
                {(view === "global" || view === "fabric") && (
                  <QueryGraphs
                    source={source}
                    fabric={view === "fabric"}
                    set={set}
                  />
                )}
                {view === "cabling" && (
                  <QueryCabling source={source} set={set} />
                )}
                {view === "trace" && <QueryTrace source={source} set={set} />}
                {view === "racks" && (
                  <QueryRacks
                    key={[
                      source.source.project_id,
                      source.source.cmdb_revision_id,
                      p.get("rack"),
                    ].join(":")}
                    source={source}
                    set={set}
                  />
                )}
              </main>
              {p.get("selected") &&
                (mobile ? (
                  <Sheet
                    open
                    onOpenChange={(open) => {
                      if (!open) set({ selected: null });
                    }}
                  >
                    <SheetContent
                      className="overflow-y-auto p-0"
                      showCloseButton={false}
                    >
                      <SheetHeader className="sr-only">
                        <SheetTitle>工程证据</SheetTitle>
                        <SheetDescription>
                          固定版本中的身份、双端和来源
                        </SheetDescription>
                      </SheetHeader>
                      <Evidence
                        key={p.get("selected")}
                        source={source}
                        set={set}
                      />
                    </SheetContent>
                  </Sheet>
                ) : (
                  <Evidence key={p.get("selected")} source={source} set={set} />
                ))}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
function Evidence({
  source,
  set,
}: {
  source: ReturnType<typeof useTopologySource>;
  set: SetView;
}) {
  const p = source.params,
    id = p.get("selected")!,
    kind = p.get("selected_kind") ?? "asset";
  const asset = useSubgraph(
    source,
    { view: "assets", root_id: id, q: id, detail: "full", limit: 1 },
    kind === "asset",
  );
  const records = useConnections(source, {
    connection_id: kind === "connection" ? id : undefined,
    asset_id: kind === "asset" ? id : undefined,
    port_id: kind === "port" ? id : undefined,
    detail: "full",
    limit: 12,
  });
  const node = asset.data?.nodes[0];
  return (
    <aside className="topo-surface min-w-0 overflow-hidden xl:sticky xl:top-20">
      <Heading
        title="工程证据"
        action={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="关闭证据"
            onClick={() => set({ selected: null })}
          >
            <X />
          </Button>
        }
      />
      <div className="space-y-4 p-4">
        <p className="break-all font-mono text-xs">{id}</p>
        {kind === "asset" && <QueryState query={asset} />}
        {node && (
          <>
            <h2>{node.asset.display_name}</h2>
            <dl className="topo-definition">
              <dt>角色</dt>
              <dd>{node.asset.device_role ?? node.asset.asset_type}</dd>
              <dt>事实层</dt>
              <dd>{node.asset.fact_state}</dd>
              <dt>型号</dt>
              <dd>{node.asset.model_name ?? "未知"}</dd>
              <dt>位置</dt>
              <dd>
                {node.placement
                  ? `${node.placement.rack_name ?? node.placement.rack_id} · U${node.placement.u_start} · ${node.placement.u_height}U`
                  : "未登记落位"}
              </dd>
              <dt>预期GPU</dt>
              <dd>{node.expected_gpu_count ?? "未知"}</dd>
            </dl>
            {node.placement && (
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  set({
                    view: "racks",
                    rack: node.placement!.rack_id,
                    mode: "spatial",
                  })
                }
              >
                定位机柜
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                set({
                  view: "cabling",
                  mode: "panel",
                  owner: id,
                  port: null,
                  member: null,
                  selected: null,
                })
              }
            >
              已登记端口
            </Button>
          </>
        )}
      </div>
      <QueryState query={records} />
      {records.data && (
        <div className="max-h-[65vh] space-y-4 overflow-y-auto border-t p-4">
          {records.data.items.map((m) => (
            <section
              key={m.connection.connection_id}
              className="space-y-3 border-b pb-4 last:border-0"
            >
              {kind !== "connection" && (
                <Button
                  variant="link"
                  className="h-auto justify-start p-0 text-xs"
                  onClick={() =>
                    set({
                      selected: m.connection.connection_id,
                      selected_kind: "connection",
                    })
                  }
                >
                  连接 {m.connection.connection_id.slice(0, 8)} →
                </Button>
              )}
              <div className="space-y-1">
                <p className="text-xs font-semibold text-muted-foreground">
                  端点 A
                </p>
                <MemberEndpoint member={m} side="a" set={set} />
              </div>
              <div className="space-y-1">
                <p className="text-xs font-semibold text-muted-foreground">
                  端点 B
                </p>
                <MemberEndpoint member={m} side="b" set={set} />
              </div>
              <dl className="topo-definition text-xs">
                <dt>事实 / 核验</dt>
                <dd>
                  {m.connection.fact_state} · {m.connection.verification_state}
                </dd>
                <dt>Cable身份</dt>
                <dd className="break-all font-mono">
                  {m.cable?.cable_id ?? "未登记独立Cable"}
                </dd>
                <dt>介质 / 长度</dt>
                <dd>
                  {m.cable?.media_type && m.cable.media_type !== "unknown"
                    ? m.cable.media_type
                    : "未提供介质"}{" "}
                  ·{" "}
                  {m.cable?.length_mm == null
                    ? "未提供长度"
                    : m.cable.length_mm / 1000 + " m"}
                </dd>
                <dt>连接器</dt>
                <dd>
                  {m.cable?.connector_a_type &&
                  m.cable.connector_a_type !== "unknown"
                    ? m.cable.connector_a_type
                    : "未提供"}{" "}
                  /{" "}
                  {m.cable?.connector_b_type &&
                  m.cable.connector_b_type !== "unknown"
                    ? m.cable.connector_b_type
                    : "未提供"}
                </dd>
                <dt>固定版本</dt>
                <dd className="break-all font-mono">
                  {source.source.cmdb_revision_id}
                </dd>
              </dl>
              <details className="text-xs">
                <summary className="cursor-pointer text-muted-foreground">
                  事实来源 · {m.connection.provenance.length}
                </summary>
                {m.connection.provenance.map((e, i) => (
                  <p key={i} className="mt-2 break-all">
                    {e.source_system} · {e.source_revision_id}
                    <br />
                    {e.evidence_ref}
                    <br />
                    {e.observed_at}
                  </p>
                ))}
              </details>
              <Button
                size="sm"
                variant="outline"
                disabled={!m.endpoint_a}
                onClick={() =>
                  set({
                    view: "trace",
                    mode: "physical",
                    port: m.endpoint_a!.port_id,
                    candidate: m.connection.connection_id,
                    selected: null,
                    member: null,
                    member_cursor: null,
                    branch_cursor: null,
                  })
                }
              >
                从此连接追踪 →
              </Button>
            </section>
          ))}
          {records.data.has_more && (
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                set({
                  view: "cabling",
                  mode: "inventory",
                  owner: kind === "asset" ? id : null,
                  port: kind === "port" ? id : null,
                  selected: null,
                  member: null,
                  member_cursor: null,
                })
              }
            >
              打开完整连接清单 →
            </Button>
          )}
        </div>
      )}
    </aside>
  );
}
