import "./i18n";
import "./topology.css";
import { useTranslation } from "react-i18next";
import { useParams } from "@/routing";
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
import { useTopologyNavigation } from "./state";
import { QueryGlobal } from "./QueryGlobal";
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
    { params: p, set } = useTopologyNavigation(),
    route = useParams(),
    source = useTopologySource();
  const mobile = useIsMobile();
  const requested = p.get("view") ?? route.workspace ?? "global",
    view = views.some(([v]) => v === requested) ? requested : "global";
  const context = useSubgraph(source, { view: "assets", limit: 1 });
  const c = context.data?.context;
  return (
    <div className="topology-workspace -m-4 md:-m-6">
      <header className="border-b bg-surface px-4 py-3 md:px-6">
        <div className="flex items-center justify-between gap-3">
          <h1 className="text-xl">{t("topo." + view)}</h1>
          {c && (
            <span
              className="ml-auto text-xs text-muted-foreground"
              title={c.cmdb_revision.revision_id}
            >
              {t("topo.pinnedRevisionLabel")}{" "}
              <span className="font-mono">
                {c.cmdb_revision.revision_id.slice(0, 8)}
              </span>
              {" · "}
              <time dateTime={c.known_at}>
                {new Date(c.known_at).toLocaleString()}
              </time>
            </span>
          )}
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
            {t("topo.refresh")}
          </Button>
        </div>
      </header>
      <div className="topo-lifecycle flex flex-wrap gap-2 border-b bg-surface px-4 py-1 text-xs md:px-6">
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
                    ? t("topo.published")
                    : t("topo.unpublished")
                  : disabled
                    ? stage === "installed"
                      ? t("topo.notDelivered")
                      : t("topo.notDelivered")
                    : availability?.state === "partial"
                      ? t("topo.partialDelivery")
                      : t("topo.availableDelivery")}
              </span>
            </Button>
          );
        })}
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
                label={t("topo.networkScope")}
                value={p.get("network") ?? "all"}
                options={[
                  { id: "all", label: t("topo.allNetworkScopes") },
                  ...(c?.network_scopes ?? []).map((n) => ({
                    id: n.key,
                    label: n.label,
                  })),
                ]}
                onChange={(network) =>
                  set({
                    network: network === "all" ? null : network,
                    selected: null,
                    selected_kind: null,
                    scope: null,
                    graph_device: null,
                    bundle: null,
                    global_uplink_cursor: null,
                    global_group_cursor: null,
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
                  aria-label={t("topo.searchPinned")}
                  placeholder={t("topo.searchPinnedPlaceholder")}
                  value={p.get("q") ?? ""}
                  onChange={(e) =>
                    set({
                      q: e.target.value || null,
                      global_search_cursor: null,
                      directory_cursor: null,
                      member_cursor: null,
                      row_cursor: null,
                      column_cursor: null,
                    })
                  }
                />
              )}
            </div>
            <div
              className={
                "grid items-start gap-4 " +
                (p.get("selected") && view !== "racks"
                  ? "xl:grid-cols-[minmax(0,1fr)_290px]"
                  : "")
              }
            >
              <main className="min-w-0">
                {view === "global" && <QueryGlobal source={source} set={set} />}
                {view === "fabric" && (
                  <QueryGraphs source={source} fabric set={set} />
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
                view !== "racks" &&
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
                        <SheetTitle>对象详情</SheetTitle>
                        <SheetDescription>设备与连接详情</SheetDescription>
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
    detail: "summary",
    limit: kind === "asset" ? 1 : 12,
  });
  const node = asset.data?.nodes[0];
  return (
    <aside className="topo-surface min-w-0 overflow-hidden xl:sticky xl:top-20">
      <Heading
        title={
          kind === "asset"
            ? "设备详情"
            : kind === "port"
              ? "端口连接"
              : "连接详情"
        }
        action={
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label="关闭详情"
            onClick={() => set({ selected: null })}
          >
            <X />
          </Button>
        }
      />
      <div className="space-y-4 p-4">
        {kind === "asset" && <QueryState query={asset} />}
        {node && (
          <>
            <h2>{node.asset.display_name}</h2>
            <dl className="topo-definition">
              <dt>角色</dt>
              <dd>{node.asset.device_role ?? node.asset.asset_type}</dd>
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
          {kind === "asset" && (
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                set({
                  view: "cabling",
                  mode: "inventory",
                  owner: id,
                  selected: null,
                  member: null,
                  member_cursor: null,
                })
              }
            >
              查看连接 · {records.data.coverage.total}
            </Button>
          )}
          {kind !== "asset" &&
            records.data.items.map((m) => (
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
                    {m.endpoint_a?.name ?? "端口"} ↔{" "}
                    {m.endpoint_b?.name ?? "端口"}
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
                </dl>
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
          {kind !== "asset" && records.data.has_more && (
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
