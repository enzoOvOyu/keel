import { useEffect, useRef } from "react";
import {
  ArrowUpRight,
  Box,
  ChevronRight,
  Grid2X2,
  List,
  MapPin,
  Network,
  Search,
  X,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Heading, type SetView } from "./shared";
import { MemberTable, Pager, QueryState } from "./QueryShared";
import {
  EngineeringSearch,
  useEngineeringCopy,
  type QuerySource,
} from "./CablingTraceShared";
import { useGlobalOverview } from "./overview-query";
import { useConnections, type S } from "./query";
import { GlobalLocationAtlas, locationID } from "./GlobalLocationAtlas";
import { LocalOverviewMatrix } from "./LocalOverviewMatrix";
import "./global-location.css";
import "./overview.css";

const clearInspection = {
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
const noGroups: S["TopologyGroup"][] = [];

export function QueryGlobal({
  source,
  set,
}: {
  source: QuerySource;
  set: SetView;
}) {
  const c = useEngineeringCopy();
  const p = source.params;
  const root = source.source.root_id;
  const key = p.get("global_rack") ?? root ?? null;
  const overlay = p.get("global_layer") === "network";
  const list = p.get("global_list") === "1";
  const matrix = p.get("global_detail") === "matrix";
  const lookup = p.get("q") || undefined;
  const memberRef = p.get("member") ?? undefined;
  const summary = useGlobalOverview(source, {
    limit: 48,
    cursor: p.get("global_group_cursor") ?? undefined,
  });
  const groups = summary.data?.groups ?? noGroups;
  const activePage = groups.find(
    (g) => locationID(g) === key || g.group_id === key,
  );
  const offPage = useGlobalOverview(
    source,
    { root_id: key ?? undefined, view: "summary", limit: 1 },
    !!key && key !== "unplaced" && !activePage && !summary.isPending && !root,
  );
  const active =
    activePage ??
    (root === key && groups.length === 1
      ? groups[0]
      : offPage.data?.groups?.[0]);
  const groupRoot = active?.ci_id ?? root ?? undefined;
  const search = useGlobalOverview(
    source,
    { view: "assets", q: lookup, limit: 8 },
    !!lookup,
  );
  const inspect =
    !p.get("selected") &&
    !!(list || memberRef || (key && p.get("global_detail") !== "closed"));
  const directory = useGlobalOverview(
    source,
    {
      view: "assets",
      root_id: groupRoot,
      unplaced: key === "unplaced" || undefined,
      asset_type: "!rack",
      limit: 16,
      cursor: p.get("global_directory_cursor") ?? undefined,
    },
    inspect &&
      !memberRef &&
      (!matrix || !groupRoot) &&
      (!key || key === "unplaced" || !!groupRoot),
  );
  const showRelations = overlay && (key === null || !!groupRoot);
  const relations = useGlobalOverview(
    source,
    {
      view: "relationships",
      root_id: groupRoot,
      limit: 48,
      bundle_limit: 8,
      bundle_cursor: p.get("global_relation_cursor") ?? undefined,
    },
    showRelations,
  );
  const members = useConnections(
    source,
    {
      member_query_ref: memberRef,
      root_id: p.get("member_root") ?? undefined,
      network_scope: p.get("network") ?? undefined,
      limit: 12,
      cursor: p.get("member_cursor") ?? undefined,
    },
    !!memberRef && inspect,
  );
  const selectedLabel =
    key === "unplaced" ? c("未定位设备", "Unplaced devices") : active?.label;
  const visibleRacks = groups.filter((group) => group.kind === "rack").length;
  const unplacedCount =
    summary.data?.unplaced_asset_count ??
    groups.find((g) => g.kind === "unplaced")?.asset_count ??
    0;
  const rackTotal =
    summary.data?.group_total != null &&
    summary.data.unplaced_asset_count != null
      ? summary.data.group_total - Number(unplacedCount > 0)
      : visibleRacks;
  const dismiss = () =>
    set({
      ...clearInspection,
      global_rack: null,
      global_list: null,
      global_detail: root ? "closed" : null,
      network: null,
    });
  const closeMembers = () =>
    set({ member: null, member_root: null, member_cursor: null, bundle: null });
  const close = useRef(dismiss);
  close.current = memberRef ? closeMembers : dismiss;
  const trigger = useRef<HTMLElement | null>(null);
  useEffect(() => {
    if (!inspect) return;
    const escape = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !event.defaultPrevented) close.current();
    };
    window.addEventListener("keydown", escape);
    return () => {
      window.removeEventListener("keydown", escape);
      trigger.current?.focus({ preventScroll: true });
    };
  }, [inspect]);

  const selectGroup = (group: S["TopologyGroup"]) => {
    trigger.current = document.activeElement as HTMLElement;
    set({
      ...clearInspection,
      global_rack: locationID(group),
      global_detail: null,
      network: null,
    });
  };
  const selectBundle = (bundle: S["TopologyBundle"]) => {
    trigger.current = document.activeElement as HTMLElement;
    set({
      ...clearInspection,
      global_relation_cursor: p.get("global_relation_cursor"),
      bundle: bundle.bundle_id,
      member: bundle.member_query_ref,
      member_root: groupRoot ?? null,
      network: null,
    });
  };
  const locate = (node: S["TopologyNode"]) => {
    const rack =
      node.asset.asset_type === "rack"
        ? node.asset.asset_id
        : (node.placement?.rack_id ?? node.asset.source_details?.rack_id);
    set({
      ...clearInspection,
      global_rack: rack ?? "unplaced",
      global_detail: null,
      q: null,
      network: null,
      selected: node.asset.asset_type === "rack" ? null : node.asset.asset_id,
      selected_kind: node.asset.asset_type === "rack" ? null : "asset",
    });
  };
  const number = (n: number) => n.toLocaleString();

  return (
    <div className="global-location">
      <div className="global-location-toolbar">
        {root && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() =>
              set({
                ...clearInspection,
                root: null,
                global_rack: null,
                global_group_cursor: null,
              })
            }
          >
            {c("项目范围", "Project scope")} <ChevronRight size={13} />{" "}
            {selectedLabel ?? c("当前范围", "Current scope")}
          </Button>
        )}
        <div className="global-location-search">
          <EngineeringSearch
            value={lookup ?? ""}
            label={c("搜索设备、序列号或 CI", "Search device, serial or CI")}
            onChange={(q) => set({ q: q || null })}
          />
          {lookup && (
            <div
              className="overview-search-results"
              aria-label={c("设备搜索结果", "Asset search results")}
            >
              <QueryState query={search} />
              {search.data?.nodes.map((node) => (
                <button
                  type="button"
                  className="global-search-hit"
                  key={node.asset.asset_id}
                  onClick={() => locate(node)}
                >
                  <Search size={14} aria-hidden="true" />
                  <span>
                    <strong>{node.asset.display_name}</strong>
                    <small>
                      {node.placement?.rack_name ??
                        node.asset.source_details?.rack_name ??
                        node.asset.asset_type}
                    </small>
                  </span>
                  <ArrowUpRight size={13} aria-hidden="true" />
                </button>
              ))}
              {search.data && !search.data.nodes.length && (
                <p className="p-3 text-xs text-muted-foreground">
                  {c("没有匹配设备", "No matching assets")}
                </p>
              )}
            </div>
          )}
        </div>
        <Button
          size="sm"
          variant={overlay ? "secondary" : "outline"}
          aria-pressed={overlay}
          onClick={() =>
            set({
              ...clearInspection,
              global_layer: overlay ? null : "network",
              network: null,
            })
          }
        >
          <Network className="size-4" />
          {c("跨柜连接", "Cross-rack links")}
        </Button>
        <Button
          size="sm"
          variant={list ? "secondary" : "ghost"}
          aria-pressed={list}
          onClick={() =>
            set({
              ...clearInspection,
              global_list: list ? null : "1",
              global_detail: null,
            })
          }
        >
          <List className="size-4" />
          {c("设备目录", "Device directory")}
        </Button>
      </div>
      <QueryState query={summary} />
      {summary.data && (
        <section
          className="global-location-board"
          data-inspecting={inspect}
          aria-label={c("项目位置索引", "Project location index")}
        >
          <header className="global-location-caption">
            <div>
              <Box size={17} aria-hidden="true" />
              <h2>{c("机柜索引", "Rack index")}</h2>
            </div>
            <div className="global-location-metrics">
              <span>
                {number(rackTotal)} {c("柜", "racks")}
              </span>
              <span>
                {number(summary.data.coverage.total)}{" "}
                {c("个登记资产", "registered assets")}
              </span>
            </div>
          </header>
          {active && !activePage && active.kind === "rack" && (
            <div className="global-pinned-location">
              <MapPin size={15} aria-hidden="true" />
              <strong>{active.label}</strong>
              <span>
                {c(
                  "定位结果 · 当前页外",
                  "Located rack · outside current page",
                )}
              </span>
            </div>
          )}
          <GlobalLocationAtlas
            groups={groups}
            parents={summary.data.boundary_groups ?? noGroups}
            active={key}
            activeBundle={p.get("bundle")}
            relations={showRelations ? relations.data : undefined}
            overlay={showRelations}
            select={selectGroup}
            selectBundle={selectBundle}
            unplacedCount={unplacedCount}
            selectUnplaced={() =>
              set({
                ...clearInspection,
                global_rack: "unplaced",
                global_detail: null,
                network: null,
              })
            }
          />
          {showRelations && (
            <>
              <QueryState query={relations} />
              <Pager
                name="global_relation_cursor"
                set={set}
                more={relations.data?.bundle_has_more ?? false}
                cursor={relations.data?.bundle_next_cursor ?? null}
                extra={{ member: null, member_cursor: null, bundle: null }}
              />
            </>
          )}
          <footer className="global-location-footer">
            <span>
              {summary.data.has_more || p.get("global_group_cursor")
                ? c(
                    `当前页 ${number(visibleRacks)} 柜 · 按登记位置排列`,
                    `${number(visibleRacks)} racks on this page · ordered by registered location`,
                  )
                : c("按登记位置排列", "Ordered by registered location")}
            </span>
            <Pager
              name="global_group_cursor"
              set={set}
              more={summary.data.has_more}
              cursor={summary.data.next_cursor}
            />
          </footer>
          {inspect && (
            <section
              className="global-location-inspector"
              data-scope={key ?? "project"}
            >
              <Heading
                title={
                  memberRef
                    ? c("连接成员", "Connection members")
                    : (selectedLabel ?? c("设备目录", "Device directory"))
                }
                action={
                  <Button
                    size="icon-sm"
                    variant="ghost"
                    onClick={memberRef ? closeMembers : dismiss}
                    aria-label={
                      memberRef
                        ? c("收起端接成员", "Close connection members")
                        : c("收起详情", "Close details")
                    }
                  >
                    <X size={16} />
                  </Button>
                }
              />
              {memberRef ? (
                <>
                  <QueryState query={members} />
                  {members.data && (
                    <>
                      <MemberTable items={members.data.items} set={set} />
                      <Pager
                        name="member_cursor"
                        set={set}
                        more={members.data.has_more}
                        cursor={members.data.next_cursor}
                      />
                    </>
                  )}
                </>
              ) : (
                <>
                  {active && (
                    <div className="global-inspector-actions">
                      <Button
                        size="sm"
                        variant={matrix ? "ghost" : "secondary"}
                        aria-pressed={!matrix}
                        onClick={() =>
                          set({
                            global_detail: null,
                            global_directory_cursor: null,
                          })
                        }
                      >
                        <List size={14} />
                        {c("设备", "Devices")}
                      </Button>
                      <span className="global-rack-totals">
                        {number(active.asset_count)} {c("台设备", "devices")}
                        {!!active.management_server_count &&
                          ` · ${number(active.management_server_count)} ${c("管理服务器", "management servers")}`}
                        {!!active.expected_gpu_count &&
                          ` · ${number(active.expected_gpu_count)} ${c("预期 GPU", "expected GPUs")}`}
                      </span>
                      {groupRoot && key !== "unplaced" && (
                        <>
                          <Button
                            size="sm"
                            variant={matrix ? "secondary" : "ghost"}
                            aria-pressed={matrix}
                            onClick={() =>
                              set({
                                ...clearInspection,
                                global_detail: "matrix",
                              })
                            }
                          >
                            <Grid2X2 size={14} />
                            {c("局部连接矩阵", "Local connection matrix")}
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            className="global-rack-jump"
                            onClick={() =>
                              set({
                                view: "fabric",
                                root: groupRoot,
                                network: null,
                                selected: null,
                                atlas_plane: null,
                                atlas_pod: null,
                                atlas_unit: null,
                                atlas_rail: null,
                                atlas_neighbor: null,
                              })
                            }
                          >
                            {c("网络架构", "Network architecture")}{" "}
                            <ArrowUpRight size={14} />
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() =>
                              set({
                                view: "racks",
                                root: null,
                                rack: groupRoot,
                                mode: "spatial",
                                network: null,
                                selected: null,
                              })
                            }
                          >
                            {c("机柜空间", "Rack visualization")}{" "}
                            <ArrowUpRight size={14} />
                          </Button>
                        </>
                      )}
                    </div>
                  )}
                  {matrix && groupRoot && key !== "unplaced" ? (
                    <LocalOverviewMatrix
                      source={source}
                      rack={groupRoot}
                      set={set}
                    />
                  ) : (
                    <>
                      {key && key !== "unplaced" && !groupRoot ? (
                        <QueryState query={offPage} />
                      ) : (
                        <QueryState query={directory} />
                      )}
                      {directory.data && (
                        <>
                          {directory.data.nodes.length ? (
                            <div className="global-device-list">
                              {directory.data.nodes.map((node) => (
                                <button
                                  type="button"
                                  key={node.asset.asset_id}
                                  onClick={() =>
                                    set({
                                      selected: node.asset.asset_id,
                                      selected_kind: "asset",
                                    })
                                  }
                                >
                                  <strong>{node.asset.display_name}</strong>
                                  <span>
                                    {node.asset.device_role ??
                                      node.asset.asset_type}
                                  </span>
                                  <span>{node.asset.model_name}</span>
                                  <ArrowUpRight size={14} aria-hidden="true" />
                                </button>
                              ))}
                            </div>
                          ) : (
                            <p className="p-4 text-sm text-muted-foreground">
                              {c(
                                "当前范围没有登记设备",
                                "No registered devices in this scope",
                              )}
                            </p>
                          )}
                          <Pager
                            name="global_directory_cursor"
                            set={set}
                            more={directory.data.has_more}
                            cursor={directory.data.next_cursor}
                          />
                        </>
                      )}
                    </>
                  )}
                </>
              )}
            </section>
          )}
        </section>
      )}
    </div>
  );
}
