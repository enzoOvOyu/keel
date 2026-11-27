import "./network-i18n";
import "./network-atlas.css";
import { lazy, Suspense, useEffect, useMemo, useRef } from "react";
import { ArrowUpRight, Cable, Layers3, Network, X } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Heading, Choice, type SetView } from "./shared";
import { Pager, QueryState, MemberTable } from "./QueryShared";
import {
  EngineeringSearch,
  useEngineeringCopy,
  type QuerySource,
} from "./CablingTraceShared";
import { useNetworkOverview } from "./overview-query";
import { useConnections, type S } from "./query";
import { EndpointPairs } from "./NetworkMembers";
import { NetworkActualFacts } from "./NetworkActualFacts";
import { atlasName } from "./network-atlas-labels";

const NetworkAtlasMap = lazy(() =>
  import("./NetworkAtlasMap").then((module) => ({
    default: module.NetworkAtlasMap,
  })),
);
const NetworkHardware = lazy(() =>
  import("./NetworkHardware").then((module) => ({
    default: module.NetworkHardware,
  })),
);
const reset = {
  cursor: null,
  bundle_cursor: null,
  bundle: null,
  member: null,
  member_root: null,
  member_cursor: null,
  network_group: null,
  network_directory_cursor: null,
  selected: null,
  selected_kind: null,
  atlas_focus: null,
};

export function QueryNetwork({
  source,
  set,
}: {
  source: QuerySource;
  set: SetView;
}) {
  const c = useEngineeringCopy();
  const p = source.params;
  const layer =
    (["physical", "logical", "operational"] as const).find(
      (v) => v === p.get("network_layer"),
    ) ?? "physical";
  const planeKey = p.get("atlas_plane") || undefined;
  const pod = p.get("atlas_pod") || undefined;
  const rail = p.get("atlas_rail") || undefined;
  const groupID = p.get("network_group") || undefined;
  const member = p.get("member") || undefined;
  const selectedAsset = p.get("selected");
  const physical = layer === "physical";
  const atlasScope = {
    atlas_plane: planeKey,
    atlas_pod: pod,
    atlas_rail: rail,
  };
  const graph = useNetworkOverview(
    source,
    {
      view: "atlas",
      ...atlasScope,
      limit: 44,
      bundle_limit: 38,
      cursor: p.get("cursor") || undefined,
      bundle_cursor: p.get("bundle_cursor") || undefined,
    },
    physical,
  );
  const data = graph.data;
  const planes = data?.network_planes;
  const plane = planes?.find((v) => v.key === planeKey);
  const hardware = planeKey === "hardware:nvlink";
  const activePlanes = useMemo(() => {
    if (!planeKey) return planes ?? [];
    if (!plane) return [];
    if (!pod && !rail) return [plane];
    return [
      {
        ...plane,
        device_count: data?.coverage.total ?? 0,
        connection_count: data?.connection_coverage?.total ?? 0,
      },
    ];
  }, [
    planes,
    plane,
    planeKey,
    pod,
    rail,
    data?.coverage.total,
    data?.connection_coverage?.total,
  ]);
  const groups = useMemo(
    () => [...(data?.groups ?? []), ...(data?.boundary_groups ?? [])],
    [data?.groups, data?.boundary_groups],
  );
  const selectedGroup = groups.find((g) => g.group_id === groupID);
  const bundleID = p.get("bundle");
  const bundles = data?.bundles ?? [];
  const bundle = bundles.find((b) => b.bundle_id === bundleID);
  const groupsByID = new Map(groups.map((g) => [g.group_id, g]));
  const incident = bundles.filter(
    (b) => b.source_group_id === groupID || b.target_group_id === groupID,
  );
  const directory = useNetworkOverview(
    source,
    {
      view: "atlas_assets",
      ...atlasScope,
      atlas_group: groupID,
      limit: 16,
      cursor: p.get("network_directory_cursor") || undefined,
    },
    !!groupID && physical && !selectedAsset,
  );
  const searchText = p.get("q") || undefined;
  const search = useNetworkOverview(
    source,
    { view: "atlas_assets", ...atlasScope, q: searchText, limit: 8 },
    physical && !!searchText,
  );
  const members = useConnections(
    source,
    {
      member_query_ref: member,
      root_id: p.get("member_root") ?? source.source.root_id,
      cursor: p.get("member_cursor") || undefined,
      limit: 8,
    },
    !!member && physical && !selectedAsset,
  );
  const memberMode = p.get("network_member_mode") ?? "pairs";
  const close = () =>
    set({
      network_group: null,
      bundle: null,
      member: null,
      member_root: null,
      member_cursor: null,
      network_directory_cursor: null,
    });
  const closeRef = useRef(close);
  closeRef.current = close;
  const inspectorOpen =
    physical &&
    !graph.isPlaceholderData &&
    !selectedAsset &&
    !!(groupID || member);
  const trigger = useRef<HTMLElement | SVGElement | null>(null);
  useEffect(() => {
    if (!inspectorOpen) return;
    const escape = (event: globalThis.KeyboardEvent) => {
      if (event.key === "Escape") closeRef.current();
    };
    window.addEventListener("keydown", escape);
    return () => {
      window.removeEventListener("keydown", escape);
      if (trigger.current?.isConnected)
        trigger.current.focus({ preventScroll: true });
    };
  }, [inspectorOpen]);
  const selectPlane = (key?: string) =>
    set({
      ...reset,
      network: null,
      atlas_plane: key ?? null,
      atlas_pod: null,
      atlas_rail: null,
      q: null,
    });
  const selectGroup = (g: S["TopologyGroup"]) => {
    trigger.current = document.activeElement as HTMLElement;
    set({
      network_group: g.group_id,
      network_directory_cursor: null,
      selected: null,
      member: null,
      bundle: null,
      member_cursor: null,
    });
  };
  const selectBundle = (b: S["TopologyBundle"]) => {
    if (!inspectorOpen) trigger.current = document.activeElement as HTMLElement;
    set({
      bundle: b.bundle_id,
      member: b.member_query_ref,
      member_root: source.source.root_id ?? null,
      member_cursor: null,
      network_member_mode: "pairs",
      network_group: null,
      selected: null,
      q: null,
    });
  };
  const selectAsset = (node: S["TopologyNode"]) =>
    set({
      selected: node.asset.asset_id,
      selected_kind: "asset",
      network_asset: node.asset.asset_id,
      atlas_focus: node.atlas_group ?? null,
      q: null,
    });
  const page = (values: Record<string, string | null>) =>
    set({ ...reset, ...values });
  const stateWord =
    source.source.stage === "planning"
      ? c("规划物理连接", "Planned physical links")
      : c("实际物理连接", "Actual physical links");
  const incomplete = data?.connection_coverage?.excluded ?? 0;

  return (
    <div className="atlas-workspace space-y-3">
      <div className="atlas-toolbar">
        <Choice
          label={c("事实层", "Evidence layer")}
          value={layer}
          options={[
            { id: "physical", label: c("物理结构", "Physical") },
            { id: "logical", label: c("逻辑网络", "Logical") },
            { id: "operational", label: c("运行证据", "Operational") },
          ]}
          onChange={(network_layer) =>
            set({ ...reset, network_layer, q: null })
          }
        />
        {physical && (
          <>
            <div className="atlas-search">
              <EngineeringSearch
                value={searchText ?? ""}
                label={c(
                  "搜索设备名、序列号、型号或 CI",
                  "Find device, serial, model or CI",
                )}
                onChange={(q) => set({ q: q || null })}
              />
              {searchText && (
                <div className="overview-search-results">
                  <QueryState query={search} />
                  {search.data?.nodes.map((n) => (
                    <Button
                      key={n.asset.asset_id}
                      variant="ghost"
                      className="h-auto w-full min-w-0 justify-between py-2 text-left"
                      onClick={() => selectAsset(n)}
                    >
                      <span className="truncate">{n.asset.display_name}</span>
                      <ArrowUpRight className="size-3.5" />
                    </Button>
                  ))}
                  {search.data && !search.data.nodes.length && (
                    <p className="p-3 text-xs text-muted-foreground">
                      {c(
                        "当前范围没有匹配设备。",
                        "No matching devices in this scope.",
                      )}
                    </p>
                  )}
                </div>
              )}
            </div>
            {!!plane?.pods.length && (
              <Choice
                label="Pod"
                value={pod ?? "all"}
                options={[
                  { id: "all", label: c("全部 Pod", "All Pods") },
                  ...plane.pods.map(({ key, count }) => ({
                    id: key,
                    label: `${key} · ${count}`,
                  })),
                ]}
                onChange={(key) =>
                  set({ ...reset, atlas_pod: key === "all" ? null : key })
                }
              />
            )}
            {!!plane?.rails.length && (
              <Choice
                label="Rail"
                value={rail ?? "all"}
                options={[
                  { id: "all", label: c("全部 Rail", "All Rails") },
                  ...plane.rails.map(({ key, count }) => ({
                    id: key,
                    label: `${key} · ${count}`,
                  })),
                ]}
                onChange={(key) =>
                  set({ ...reset, atlas_rail: key === "all" ? null : key })
                }
              />
            )}
          </>
        )}
      </div>
      {!physical ? (
        <section className="topo-surface atlas-layer">
          {layer === "operational" &&
          source.source.stage === "network_implementation" ? (
            <NetworkActualFacts source={source} />
          ) : (
            <>
              <h2>
                {layer === "logical"
                  ? c("逻辑网络", "Logical fabric")
                  : c("运行证据", "Operational evidence")}
              </h2>
              <p>
                {layer === "logical"
                  ? c(
                      "当前快照没有可绘制的逻辑网络关系。",
                      "This snapshot has no drawable logical-fabric projection.",
                    )
                  : source.source.stage === "installed"
                    ? c(
                        "选择已交付设备查看接口与硬件回采。",
                        "Select a delivered device to view its interface and hardware observations.",
                      )
                    : c(
                        "当前规划快照尚无网络实施回采。",
                        "Operational observations are unavailable in this planning snapshot.",
                      )}
              </p>
            </>
          )}
        </section>
      ) : (
        <>
          <QueryState query={graph} />
          {data && (
            <div className="topo-surface atlas-shell">
              <div
                className="atlas-scope-bar"
                role="group"
                aria-label={c("所有网络平面", "All network planes")}
              >
                <Button
                  size="sm"
                  variant="ghost"
                  aria-pressed={!planeKey}
                  onClick={() => selectPlane()}
                >
                  <Layers3 className="size-4" />
                  {c("全部平面", "All planes")}
                </Button>
                {planes?.map((item) => (
                  <Button
                    key={item.key}
                    size="sm"
                    variant="ghost"
                    aria-pressed={planeKey === item.key}
                    title={[item.fabric_type, item.technology, item.fabric_id]
                      .filter(Boolean)
                      .join(" · ")}
                    onClick={() => selectPlane(item.key)}
                  >
                    <i className={`atlas-dot is-${item.network_kind}`} />
                    {atlasName(item, c)}
                    {item.technology &&
                      !["nvlink", "ethernet", "infiniband"].includes(
                        item.network_kind,
                      ) && (
                        <small>
                          {item.technology === "infiniband"
                            ? "IB"
                            : item.technology}
                        </small>
                      )}
                    {item.key !== "hardware:nvlink" && (
                      <b>{item.connection_count.toLocaleString()}</b>
                    )}
                  </Button>
                ))}
              </div>
              {hardware ? (
                <Suspense fallback={<div className="h-40 animate-pulse" />}>
                  <NetworkHardware source={source} set={set} />
                </Suspense>
              ) : (
                <div
                  className={`atlas-stage ${inspectorOpen ? "has-inspector" : ""}`}
                >
                  <div className="atlas-map">
                    <div className="atlas-map-head">
                      <strong>
                        <Network className="size-4" />
                        {plane
                          ? atlasName(plane, c)
                          : c("Fabric 结构", "Fabric map")}
                      </strong>
                      <span>
                        {stateWord}
                        {pod ? ` · ${pod}` : ""}
                        {rail ? ` · Rail ${rail}` : ""}
                      </span>
                    </div>
                    {graph.isPlaceholderData ? (
                      <div className="atlas-empty atlas-pending" role="status">
                        {c(
                          "正在读取所选网络范围",
                          "Loading selected network scope",
                        )}
                      </div>
                    ) : (
                      <Suspense
                        fallback={<div className="h-56 animate-pulse" />}
                      >
                        <NetworkAtlasMap
                          planes={activePlanes}
                          groups={groups}
                          bundles={bundles}
                          selectedGroup={groupID}
                          selectedBundle={bundleID}
                          focusedGroup={
                            selectedAsset ? p.get("atlas_focus") : null
                          }
                          selectGroup={selectGroup}
                          selectBundle={selectBundle}
                          selectPlane={selectPlane}
                        />
                      </Suspense>
                    )}

                    {!graph.isPlaceholderData && (
                      <div className="atlas-map-foot">
                        <span>
                          {data.coverage.total.toLocaleString()}{" "}
                          {c("台设备", "devices")} ·{" "}
                          {data.connection_coverage?.included.toLocaleString() ??
                            "0"}{" "}
                          {c("条完整端接", "complete terminations")}
                        </span>
                        {incomplete > 0 && (
                          <Button
                            size="sm"
                            variant="outline"
                            className="atlas-missing"
                            onClick={() =>
                              set({
                                view: "cabling",
                                mode: "inventory",
                                status: "incomplete",
                                member: data.atlas_incomplete_ref ?? null,
                                member_root: source.source.root_id ?? null,
                                q: null,
                                owner: null,
                                port: null,
                                selected: null,
                                selected_kind: null,
                              })
                            }
                          >
                            {incomplete}{" "}
                            {c("条缺端", "incomplete terminations")}
                            <ArrowUpRight className="size-3.5" />
                          </Button>
                        )}
                        {(data.has_more ||
                          p.get("cursor") ||
                          data.bundle_has_more ||
                          p.get("bundle_cursor")) && (
                          <div className="atlas-pages">
                            {(p.get("cursor") || p.get("bundle_cursor")) && (
                              <Button
                                size="sm"
                                variant="ghost"
                                onClick={() => page({})}
                              >
                                {c("回到首页", "First window")}
                              </Button>
                            )}
                            {data.has_more && (
                              <Button
                                size="sm"
                                variant="outline"
                                onClick={() =>
                                  page({ cursor: data.next_cursor })
                                }
                              >
                                {c("下一组设备", "More equipment")}
                              </Button>
                            )}
                            {data.bundle_has_more && (
                              <Button
                                size="sm"
                                variant="outline"
                                onClick={() =>
                                  page({
                                    cursor: p.get("cursor"),
                                    bundle_cursor:
                                      data.bundle_next_cursor ?? null,
                                  })
                                }
                              >
                                {c("下一组连接", "More links")}
                              </Button>
                            )}
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                  {inspectorOpen && (
                    <aside
                      className={`atlas-inspector ${member ? "is-members" : ""}`}
                    >
                      <Heading
                        title={
                          bundle
                            ? `${groupsByID.get(bundle.source_group_id)?.label ?? "A"} ↔ ${groupsByID.get(bundle.target_group_id)?.label ?? "B"}`
                            : member
                              ? c("连接成员", "Connection members")
                              : (selectedGroup?.label ??
                                c("组内设备", "Group devices"))
                        }
                        action={
                          <Button
                            size="icon"
                            variant="ghost"
                            aria-label={c(
                              "关闭属性面板",
                              "Close properties panel",
                            )}
                            onClick={close}
                          >
                            <X className="size-4" />
                          </Button>
                        }
                      />
                      {member ? (
                        <>
                          <div className="atlas-inspector-controls">
                            <Button
                              size="sm"
                              variant={
                                memberMode === "pairs" ? "secondary" : "ghost"
                              }
                              onClick={() =>
                                set({ network_member_mode: "pairs" })
                              }
                            >
                              Bipartite
                            </Button>
                            <Button
                              size="sm"
                              variant={
                                memberMode === "table" ? "secondary" : "ghost"
                              }
                              onClick={() =>
                                set({ network_member_mode: "table" })
                              }
                            >
                              {c("记录", "Records")}
                            </Button>
                            {members.data && (
                              <span>
                                {members.data.coverage.total}{" "}
                                {c("条端接", "terminations")}
                              </span>
                            )}
                          </div>
                          <QueryState query={members} />
                          {members.data && (
                            <div className="atlas-inspector-body">
                              {memberMode === "pairs" ? (
                                <EndpointPairs
                                  items={members.data.items}
                                  set={set}
                                />
                              ) : (
                                <MemberTable
                                  items={members.data.items}
                                  set={set}
                                />
                              )}
                              <Pager
                                name="member_cursor"
                                more={members.data.has_more}
                                cursor={members.data.next_cursor}
                                set={set}
                              />
                            </div>
                          )}
                        </>
                      ) : (
                        <>
                          {selectedGroup && (
                            <div className="atlas-inspector-controls">
                              {[
                                selectedGroup.compute_pod,
                                selectedGroup.compute_unit,
                                `${selectedGroup.asset_count} ${c("台设备", "devices")}`,
                              ]
                                .filter(Boolean)
                                .join(" · ")}
                            </div>
                          )}
                          <QueryState query={directory} />
                          {directory.data && (
                            <div className="atlas-inspector-body">
                              {incident.map((b) => (
                                <Button
                                  key={b.bundle_id}
                                  variant="outline"
                                  size="sm"
                                  className="m-2"
                                  onClick={() => selectBundle(b)}
                                >
                                  <Cable className="size-4" />
                                  {b.internal
                                    ? c("组内连接", "Internal links")
                                    : groupsByID.get(
                                        b.source_group_id === groupID
                                          ? b.target_group_id
                                          : b.source_group_id,
                                      )?.label}{" "}
                                  · {b.connection_count}
                                </Button>
                              ))}
                              {directory.data.nodes.map((n) => (
                                <Button
                                  key={n.asset.asset_id}
                                  variant="ghost"
                                  className="atlas-device"
                                  onClick={() => selectAsset(n)}
                                >
                                  <span className="min-w-0">
                                    <strong>{n.asset.display_name}</strong>
                                    <small>
                                      {n.asset.device_role ??
                                        n.asset.asset_type}
                                      {n.placement?.rack_name
                                        ? ` · ${n.placement.rack_name}`
                                        : ""}
                                    </small>
                                  </span>
                                  <ArrowUpRight className="size-3.5" />
                                </Button>
                              ))}
                              <Pager
                                name="network_directory_cursor"
                                more={directory.data.has_more}
                                cursor={directory.data.next_cursor}
                                set={set}
                              />
                            </div>
                          )}
                        </>
                      )}
                    </aside>
                  )}
                </div>
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
}
