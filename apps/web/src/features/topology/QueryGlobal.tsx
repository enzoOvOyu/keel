import { useMemo } from "react";
import {
  Network,
  List,
  ArrowUpRight,
  ChevronRight,
  X,
  Server,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Heading, type SetView } from "./shared";
import { Counts, Pager, QueryState, Members } from "./QueryShared";
import {
  EngineeringSearch,
  useEngineeringCopy,
  type QuerySource,
} from "./CablingTraceShared";
import { useGlobalOverview } from "./overview-query";
import { useConnections, type S } from "./query";
import { useOverviewWidth, rackMapLayout } from "./overview-layout";
import { LocalOverviewMatrix } from "./LocalOverviewMatrix";
import "./overview.css";
const clearLocal = {
  member: null,
  member_root: null,
  member_cursor: null,
  bundle: null,
  row: null,
  col: null,
  local_row_cursor: null,
  local_column_cursor: null,
  global_directory_cursor: null,
  global_relation_cursor: null,
  selected: null,
  selected_kind: null,
};
export function QueryGlobal({
  source,
  set,
}: {
  source: QuerySource;
  set: SetView;
}) {
  const c = useEngineeringCopy(),
    p = source.params,
    { ref, width } = useOverviewWidth();
  const summary = useGlobalOverview(source, {
    limit: 48,
    cursor: p.get("global_group_cursor") ?? undefined,
  });
  const groups = useMemo(
      () => summary.data?.groups ?? [],
      [summary.data?.groups],
    ),
    rack = source.source.root_id ?? p.get("global_rack") ?? "";
  const selectedSummary = useGlobalOverview(
    source,
    { root_id: rack, limit: 1 },
    !!rack &&
      rack !== "unplaced" &&
      !source.source.root_id &&
      !summary.isPending &&
      !groups.some((g) => g.ci_id === rack),
  );
  const active =
    groups.find((g) => g.ci_id === rack || g.group_id === rack) ??
    selectedSummary.data?.groups?.[0] ??
    (source.source.root_id && groups.length === 1 ? groups[0] : undefined);
  const search = useGlobalOverview(
    source,
    { view: "assets", q: p.get("q") || undefined, limit: 8 },
    !!p.get("q"),
  );
  const listMode = p.get("global_list") === "1",
    overlay = p.get("global_layer") === "network";
  const directory = useGlobalOverview(
    source,
    {
      view: "assets",
      root_id: active?.ci_id ?? source.source.root_id,
      unplaced: active?.kind === "unplaced" || rack === "unplaced" || undefined,
      asset_type: "!rack",
      limit: 16,
      cursor: p.get("global_directory_cursor") ?? undefined,
    },
    listMode,
  );
  const relations = useGlobalOverview(
    source,
    {
      view: "relationships",
      root_id: active?.ci_id ?? undefined,
      limit: 48,
      bundle_limit: 8,
      bundle_cursor: p.get("global_relation_cursor") ?? undefined,
    },
    overlay && !!active?.ci_id,
  );
  const members = useConnections(
    source,
    {
      member_query_ref: p.get("member") ?? undefined,
      root_id: p.get("member_root") ?? undefined,
      network_scope: p.get("network") || undefined,
      limit: 12,
      cursor: p.get("member_cursor") ?? undefined,
    },
    !!p.get("member"),
  );
  const nvlContext = groups.some(
    (g) => g.management_server_count != null || g.storage_count != null,
  );
  const layout = useMemo(() => rackMapLayout(groups, width), [groups, width]);
  const locate = (node: S["TopologyNode"]) => {
    const id = node.asset.asset_id,
      home =
        node.asset.asset_type === "rack"
          ? id
          : (node.placement?.rack_id ?? node.asset.source_details?.rack_id);
    set({
      ...clearLocal,
      root: home ?? null,
      global_rack: home ?? "unplaced",
      selected: node.asset.asset_type === "rack" ? null : id,
      selected_kind: node.asset.asset_type === "rack" ? null : "asset",
      q: null,
      network: null,
      global_group_cursor: null,
      global_list: home ? null : "1",
    });
  };
  const choose = (g: S["TopologyGroup"]) =>
    set({
      ...clearLocal,
      global_rack: g.ci_id ?? g.group_id,
      global_list: g.kind === "unplaced" ? "1" : null,
      network: null,
    });
  return (
    <div className="space-y-3 global-overview">
      <div className="flex flex-wrap items-center gap-2">
        <div className="mr-2 flex items-center gap-1 text-xs text-muted-foreground">
          <Button
            variant="ghost"
            size="sm"
            onClick={() =>
              set({
                ...clearLocal,
                root: null,
                global_rack: null,
                global_group_cursor: null,
                global_list: null,
              })
            }
          >
            {c("项目位置", "Project locations")}
          </Button>
          {source.source.root_id && (
            <>
              <ChevronRight className="size-3" />
              <span>{groups[0]?.label ?? c("选定范围", "Selected scope")}</span>
              <Button
                size="icon-sm"
                variant="ghost"
                aria-label={c("返回项目范围", "Return to project scope")}
                onClick={() =>
                  set({
                    ...clearLocal,
                    root: null,
                    global_rack: null,
                    global_group_cursor: null,
                  })
                }
              >
                <X className="size-3" />
              </Button>
            </>
          )}
        </div>
        <div className="relative min-w-64 flex-1">
          <EngineeringSearch
            value={p.get("q") ?? ""}
            label={c("查找设备、SN 或稳定 ID", "Find device, SN or stable ID")}
            onChange={(q) => set({ q: q || null, global_search_cursor: null })}
          />
          {p.get("q") && (
            <div className="overview-search-results">
              <QueryState query={search} />
              {search.data?.nodes.map((n) => (
                <Button
                  key={n.asset.asset_id}
                  variant="ghost"
                  className="h-auto w-full flex-col items-start py-3 text-left"
                  onClick={() => locate(n)}
                >
                  <span>{n.asset.display_name}</span>
                  <small className="text-muted-foreground">
                    {n.placement?.rack_name ??
                      n.asset.source_details?.rack_name ??
                      n.asset.asset_type}{" "}
                    {n.placement
                      ? `· U${n.placement.u_start}`
                      : n.asset.source_details?.u_start != null
                        ? `· ${c("规划", "Planned")} U${n.asset.source_details.u_start}`
                        : ""}
                  </small>
                </Button>
              ))}
              {search.data && !search.data.nodes.length && (
                <p className="p-4 text-xs text-muted-foreground">
                  {c("没有匹配对象", "No matching objects")}
                </p>
              )}
            </div>
          )}
        </div>
        <Button
          size="sm"
          variant={overlay ? "secondary" : "outline"}
          onClick={() =>
            set({
              ...clearLocal,
              global_layer: overlay ? null : "network",
              global_rack: rack || null,
            })
          }
        >
          <Network className="size-4" />
          {c("位置关联", "Location links")}
        </Button>
        <Button
          size="sm"
          variant={listMode ? "secondary" : "outline"}
          onClick={() =>
            set({
              global_list: listMode ? null : "1",
              global_directory_cursor: null,
            })
          }
        >
          <List className="size-4" />
          {c("设备目录", "Device directory")}
        </Button>
      </div>
      <QueryState query={summary} />
      {summary.data && (
        <section className="overview-map" ref={ref}>
          <div className="overview-map-caption">
            <span>{c("位置与资产", "Locations & assets")}</span>
            <span>
              {groups.filter((g) => g.kind === "rack").length}{" "}
              {c("个机柜", "racks")}
              {summary.data.has_more
                ? c(" · 当前页", " · current page")
                : ""} · {summary.data.coverage.total} {c("个资产", "assets")}
            </span>
          </div>
          <div className="overflow-x-auto">
            <svg
              width={width}
              height={layout.height}
              role="img"
              aria-label={c("全局位置拓扑", "Global location topology")}
            >
              <rect
                x={12}
                y={12}
                width={width - 24}
                height={layout.height - 24}
                rx={18}
                fill="var(--surface)"
                stroke="var(--border)"
              />
              {layout.items.map(({ group: g, x, y }) => {
                const selected = rack === (g.ci_id ?? g.group_id);
                const icon = (
                  <>
                    <rect
                      x={-25}
                      y={-28}
                      width={50}
                      height={64}
                      rx={6}
                      fill={
                        selected ? "var(--primary)" : "var(--surface-subtle)"
                      }
                      stroke={
                        selected ? "var(--primary)" : "var(--border-strong)"
                      }
                    />
                    {[-15, -1, 13].map((offset) => (
                      <g key={offset}>
                        <rect
                          x={-17}
                          y={offset}
                          width={34}
                          height={10}
                          rx={2}
                          fill={selected ? "var(--surface)" : "var(--surface)"}
                          stroke={selected ? "var(--primary)" : "var(--border)"}
                        />
                        <circle
                          cx={10}
                          cy={offset + 5}
                          r={1.5}
                          fill={
                            selected
                              ? "var(--primary)"
                              : "var(--muted-foreground)"
                          }
                        />
                      </g>
                    ))}
                  </>
                );
                return (
                  <g
                    key={g.group_id}
                    data-global-rack={g.ci_id ?? g.group_id}
                    transform={`translate(${x},${y})`}
                    role="button"
                    tabIndex={0}
                    aria-label={g.label}
                    onClick={() => choose(g)}
                    onKeyDown={(e) => {
                      if (e.key === "Enter" || e.key === " ") {
                        e.preventDefault();
                        choose(g);
                      }
                    }}
                    className="overview-rack"
                  >
                    <title>
                      {g.label} · {g.asset_count} {c("设备", "devices")}
                      {g.expected_gpu_count != null
                        ? ` · ${g.expected_gpu_count} ${c("预期 GPU", "expected GPUs")}`
                        : ""}
                    </title>
                    {selected && (
                      <rect
                        x={-54}
                        y={-40}
                        width={108}
                        height={130}
                        rx={12}
                        fill="color-mix(in srgb,var(--primary) 7%,transparent)"
                      />
                    )}
                    {g.kind === "rack" ? (
                      icon
                    ) : (
                      <>
                        <rect
                          x={-29}
                          y={-24}
                          width={58}
                          height={60}
                          rx={12}
                          fill="var(--surface-subtle)"
                          stroke="var(--border-strong)"
                          strokeDasharray="4 3"
                        />
                        <text
                          y={14}
                          textAnchor="middle"
                          fontSize={24}
                          fill="var(--muted-foreground)"
                        >
                          ?
                        </text>
                      </>
                    )}
                    <text
                      textAnchor="middle"
                      y={57}
                      fontSize={13}
                      fontWeight={600}
                      fill="var(--foreground)"
                    >
                      {g.kind === "unplaced"
                        ? c("未落位", "Unplaced")
                        : g.label}
                    </text>
                    <text
                      textAnchor="middle"
                      y={77}
                      fontSize={11}
                      fill="var(--muted-foreground)"
                    >
                      {g.rack_scale_system_count
                        ? `${g.rack_scale_system_count} ${c("整柜", "rack systems")} · ${g.compute_tray_count ?? 0} ${c("计算托盘", "compute trays")}`
                        : nvlContext &&
                            (g.management_server_count || g.storage_count)
                          ? [
                              g.management_server_count
                                ? `${g.management_server_count} ${c("管理", "management")}`
                                : null,
                              g.storage_count
                                ? `${g.storage_count} ${c("存储", "storage")}`
                                : null,
                              g.server_count
                                ? `${g.server_count} ${c("服务器", "servers")}`
                                : null,
                            ]
                              .filter(Boolean)
                              .join(" · ")
                          : g.server_count
                            ? `${g.server_count} ${c("服务器", "servers")}`
                            : g.switch_count
                              ? `${g.switch_count} ${c("交换机", "switches")}`
                              : `${g.asset_count} ${c("设备", "devices")}`}
                    </text>
                  </g>
                );
              })}
            </svg>
          </div>
          {!groups.length && (
            <p className="p-8 text-center text-sm text-muted-foreground">
              {c("当前范围尚无登记资产", "No registered assets in this scope")}
            </p>
          )}
          <Pager
            name="global_group_cursor"
            set={set}
            more={summary.data.has_more}
            cursor={summary.data.next_cursor}
            extra={{ global_rack: null, ...clearLocal }}
          />
        </section>
      )}
      {active && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-surface px-4 py-3">
          <div className="flex items-center gap-3">
            <Server className="size-4 text-primary" />
            <strong className="text-sm">{active.label}</strong>
            <span className="text-xs text-muted-foreground">
              {active.asset_count} {c("设备", "devices")}
              {!!active.rack_scale_system_count &&
                ` · ${active.rack_scale_system_count} ${c("整柜系统", "rack systems")}`}
              {!!active.compute_tray_count &&
                ` · ${active.compute_tray_count} ${c("计算托盘", "compute trays")}`}
              {nvlContext &&
                !!active.management_server_count &&
                ` · ${active.management_server_count} ${c("管理服务器", "management servers")}`}
              {nvlContext &&
                !!active.storage_count &&
                ` · ${active.storage_count} ${c("存储设备", "storage devices")}`}
              {!!active.server_count &&
                ` · ${active.server_count} ${c("普通服务器", "standalone servers")}`}
              {active.expected_gpu_count != null
                ? ` · ${active.expected_gpu_count} ${c("预期 GPU", "expected GPUs")}`
                : ""}
            </span>
          </div>
          <div className="flex gap-2">
            {active.ci_id && (
              <Button
                variant="outline"
                size="sm"
                onClick={() =>
                  set({
                    view: "fabric",
                    root: active.ci_id,
                    network: null,
                    selected: null,
                    network_group: null,
                    network_directory: null,
                  })
                }
              >
                <Network className="size-3" />
                {c("查看网络", "Open network")}
              </Button>
            )}
            {active.ci_id && (
              <Button
                variant="outline"
                size="sm"
                onClick={() =>
                  set({
                    view: "racks",
                    mode: "spatial",
                    rack: active.ci_id,
                    selected: null,
                    owner: null,
                    port: null,
                    network: null,
                    root: null,
                  })
                }
              >
                {c("打开机柜", "Open rack")}
                <ArrowUpRight className="size-3" />
              </Button>
            )}
            <Button
              variant="ghost"
              size="sm"
              onClick={() =>
                set({ ...clearLocal, global_rack: null, global_list: null })
              }
            >
              <X className="size-4" />
            </Button>
          </div>
        </div>
      )}
      {listMode ? (
        <>
          <QueryState query={directory} />
          {directory.data && (
            <section className="topo-surface">
              <Heading
                title={c("登记设备", "Registered devices")}
                action={<Counts coverage={directory.data.coverage} />}
              />
              <div className="overview-directory">
                {directory.data.nodes.map((n) => (
                  <Button
                    key={n.asset.asset_id}
                    className="overview-directory-row"
                    variant="ghost"
                    onClick={() =>
                      set({
                        selected: n.asset.asset_id,
                        selected_kind: "asset",
                      })
                    }
                  >
                    <span className="font-medium">{n.asset.display_name}</span>
                    <span>{n.asset.device_role ?? n.asset.asset_type}</span>
                    <span>{n.asset.model_name ?? "—"}</span>
                    <ArrowUpRight className="size-3" />
                  </Button>
                ))}
              </div>
              <Pager
                name="global_directory_cursor"
                set={set}
                more={directory.data.has_more}
                cursor={directory.data.next_cursor}
              />
            </section>
          )}
        </>
      ) : active?.ci_id ? (
        <LocalOverviewMatrix source={source} rack={active.ci_id} set={set} />
      ) : null}
      {overlay && active?.ci_id && (
        <>
          <QueryState query={relations} />
          {relations.data && (
            <LocationRelations
              data={relations.data}
              rack={active.ci_id}
              set={set}
            />
          )}
          <Pager
            name="global_relation_cursor"
            set={set}
            more={relations.data?.bundle_has_more ?? false}
            cursor={relations.data?.bundle_next_cursor ?? null}
            extra={{ member: null, member_cursor: null }}
          />
        </>
      )}
      {overlay && !active && (
        <p className="px-2 text-xs text-muted-foreground">
          {c(
            "选择一个机柜，展开它的已登记位置关联。",
            "Select a rack to reveal its recorded inter-location connections.",
          )}
        </p>
      )}
      {p.get("member") && (
        <>
          <QueryState query={members} />
          {members.data && (
            <Members
              data={members.data}
              set={set}
              title={c("精确连接成员", "Exact connection members")}
            />
          )}
        </>
      )}
    </div>
  );
}
function LocationRelations({
  data,
  rack,
  set,
}: {
  data: S["TopologySubgraph"];
  rack: string;
  set: SetView;
}) {
  const c = useEngineeringCopy(),
    groups = new Map(
      [...(data.groups ?? []), ...(data.boundary_groups ?? [])].map((g) => [
        g.group_id,
        g,
      ]),
    );
  return (
    <section className="topo-surface">
      <Heading
        title={c("机柜间关联", "Inter-rack connections")}
        action={
          data.connection_coverage ? (
            <Counts coverage={data.connection_coverage} />
          ) : undefined
        }
      />
      <div className="divide-y">
        {data.bundles?.map((b) => {
          const a = groups.get(b.source_group_id),
            z = groups.get(b.target_group_id);
          return (
            <button
              key={b.bundle_id}
              className="overview-location-link"
              onClick={() =>
                set({
                  bundle: b.bundle_id,
                  member: b.member_query_ref,
                  member_root: rack,
                  member_cursor: null,
                  selected: null,
                  network: null,
                })
              }
            >
              <span>{a?.label ?? "—"}</span>
              <span className="overview-link-line">
                <span>
                  {b.connection_count} {c("端接", "connections")}
                </span>
              </span>
              <span>{z?.label ?? "—"}</span>
              <small>
                {b.media_type} · {b.technology}
              </small>
            </button>
          );
        })}
        {!data.bundles?.length && (
          <p className="p-4 text-xs text-muted-foreground">
            {c(
              "当前范围没有完整双端的机柜间记录。",
              "No complete inter-rack records in this scope.",
            )}
          </p>
        )}
      </div>
    </section>
  );
}
