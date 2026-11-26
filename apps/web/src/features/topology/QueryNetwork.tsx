import "./network-i18n";
import { NetworkActualFacts } from "./NetworkActualFacts";
import { useEffect, useMemo, useRef } from "react";
import {
  Network,
  Server,
  Layers,
  ArrowUpRight,
  List,
  X,
  GitBranch,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Heading, Choice, type SetView } from "./shared";
import { Counts, Pager, QueryState, MemberTable } from "./QueryShared";
import {
  EngineeringSearch,
  useEngineeringCopy,
  type QuerySource,
} from "./CablingTraceShared";
import { useNetworkOverview } from "./overview-query";
import { useConnections, type S } from "./query";
import { networkRoleLayout } from "./overview-layout";
import { EndpointPairs } from "./NetworkMembers";
import { NetworkHardware } from "./NetworkHardware";
import "./overview.css";
const reset = {
  cursor: null,
  bundle_cursor: null,
  bundle: null,
  member: null,
  member_cursor: null,
  network_group: null,
  network_directory_cursor: null,
  selected: null,
  selected_kind: null,
};
export function QueryNetwork({
  source,
  set,
}: {
  source: QuerySource;
  set: SetView;
}) {
  const c = useEngineeringCopy(),
    p = source.params,
    installed = source.source.stage === "installed",
    actual = installed || source.source.stage === "network_implementation",
    layer =
      (["physical", "logical", "operational"] as const).find(
        (v) => v === p.get("network_layer"),
      ) ?? "physical",
    detail = p.get("network_detail") === "racks";
  const physical = useNetworkOverview(source, {
    group_by: detail ? "architecture" : "role_summary",
    layer: "physical",
    limit: 80,
    bundle_limit: 32,
    cursor: p.get("cursor") ?? undefined,
    bundle_cursor: p.get("bundle_cursor") ?? undefined,
  });
  const layerQuery = useNetworkOverview(
    source,
    { layer },
    layer !== "physical",
  );
  const graph = layer === "physical" ? physical : layerQuery;
  const data = graph.data,
    scopeKey = physical.data?.resolved_network_scope ?? p.get("network") ?? "",
    scopes = physical.data?.context.network_scopes ?? [],
    plane = scopes.find((s) => s.key === scopeKey),
    planeKey = plane?.parent_scope_key ?? scopeKey,
    rails = scopes.filter((s) => s.parent_scope_key === planeKey),
    hardware = plane?.plane_type === "nvlink";
  const groups = useMemo(
    () => [
      ...new Map(
        [...(data?.groups ?? []), ...(data?.boundary_groups ?? [])].map((g) => [
          g.group_id,
          g,
        ]),
      ).values(),
    ],
    [data?.groups, data?.boundary_groups],
  );
  const chosen = groups.find((g) => g.group_id === p.get("network_group")),
    directoryOpen = p.get("network_directory") === "1";
  const requestedGroup = p.get("network_group");
  useEffect(() => {
    if (graph.isSuccess && requestedGroup && !chosen)
      set({
        network_group: null,
        network_directory: null,
        network_directory_cursor: null,
      });
  }, [graph.isSuccess, requestedGroup, chosen, set]);

  const search = useNetworkOverview(
    source,
    {
      view: "assets",
      network_scope: scopeKey || undefined,
      q: p.get("q") || undefined,
      limit: 8,
    },
    !!p.get("q") && !!scopeKey,
  );
  const directory = useNetworkOverview(
    source,
    {
      view: "assets",
      network_scope: scopeKey || undefined,
      root_id: chosen?.parent_ci_id ?? source.source.root_id,
      device_role: chosen ? (chosen.role ?? "") : undefined,
      asset_type: chosen?.asset_type ?? undefined,
      unplaced:
        (chosen?.kind === "host_group" && !chosen.parent_ci_id) || undefined,
      limit: 16,
      cursor: p.get("network_directory_cursor") ?? undefined,
    },
    directoryOpen && !!scopeKey && (!p.get("network_group") || !!chosen),
  );
  const memberMode = p.get("network_member_mode") ?? "pairs";
  const memberPanel = useRef<HTMLElement | null>(null);
  const selectedMember = p.get("member");
  useEffect(() => {
    if (selectedMember)
      memberPanel.current?.scrollIntoView({
        block: "nearest",
        behavior: "smooth",
      });
  }, [selectedMember]);

  const members = useConnections(
    source,
    {
      member_query_ref: p.get("member") ?? undefined,
      network_scope: p.get("network") || undefined,
      root_id: p.get("member_root") ?? source.source.root_id,
      limit: memberMode === "pairs" ? 12 : 25,
      cursor: p.get("member_cursor") ?? undefined,
    },
    !!p.get("member") && layer === "physical",
  );
  const bundle = data?.bundles?.find((b) => b.bundle_id === p.get("bundle"));
  const selectBundle = (b: S["TopologyBundle"]) =>
    set({
      network: scopeKey,
      bundle: b.bundle_id,
      member: b.member_query_ref,
      member_root: source.source.root_id ?? null,
      member_cursor: null,
      network_member_mode: "pairs",
      selected: null,
      selected_kind: null,
    });
  const selectGroup = (g: S["TopologyGroup"]) =>
    set({
      network: scopeKey,
      network_group: g.group_id,
      network_directory: "1",
      network_directory_cursor: null,
      selected: null,
    });
  const selectScope = (network: string) =>
    set({
      ...reset,
      network,
      network_detail: null,
      q: null,
      network_directory: null,
    });
  return (
    <div className="space-y-3 network-overview">
      <NetworkActualFacts source={source} />
      <div className="flex flex-wrap items-center gap-2">
        <Choice
          label={c("网络平面", "Network plane")}
          value={planeKey || "__loading"}
          options={
            scopes.length
              ? scopes
                  .filter((s) => !s.parent_scope_key)
                  .map((s) => ({
                    id: s.key,
                    label: `${planeLabel(s, c)}${s.connection_count != null ? ` · ${s.connection_count}` : ""}`,
                  }))
              : [{ id: "__loading", label: c("网络范围", "Network scope") }]
          }
          onChange={(network) => {
            if (network !== "__loading") selectScope(network);
          }}
        />
        {rails.length > 0 && (
          <Choice
            label={c("平面内 Rail", "Rail within plane")}
            value={scopeKey}
            options={[
              { id: planeKey, label: c("完整平面", "Entire plane") },
              ...rails.map((rail) => ({
                id: rail.key,
                label: `${rail.label} · ${rail.connection_count}`,
              })),
            ]}
            onChange={selectScope}
          />
        )}
        <Choice
          label={c("事实层", "Evidence layer")}
          value={layer}
          options={[
            { id: "physical", label: c("物理结构", "Physical") },
            { id: "logical", label: c("逻辑网络", "Logical") },
            { id: "operational", label: c("运行证据", "Operational") },
          ]}
          onChange={(network_layer) =>
            set({ ...reset, network_layer, network_directory: null })
          }
        />
        <div className="relative min-w-56 flex-1">
          <EngineeringSearch
            value={p.get("q") ?? ""}
            label={c("查找并高亮设备", "Find & highlight a device")}
            onChange={(q) => set({ q: q || null })}
          />
          {p.get("q") && (
            <div className="overview-search-results">
              <QueryState query={search} />
              {search.data?.nodes.map((n) => (
                <Button
                  key={n.asset.asset_id}
                  variant="ghost"
                  className="h-auto w-full flex-col items-start py-3 text-left"
                  onClick={() =>
                    set({
                      selected: n.asset.asset_id,
                      selected_kind: "asset",
                      network_asset: n.asset.asset_id,
                      q: null,
                    })
                  }
                >
                  <span>{n.asset.display_name}</span>
                  <small className="text-muted-foreground">
                    {n.asset.device_role ?? n.asset.asset_type} ·{" "}
                    {n.placement?.rack_name ??
                      n.asset.source_details?.rack_name ??
                      "—"}
                  </small>
                </Button>
              ))}
            </div>
          )}
        </div>
        <Button
          variant={detail ? "secondary" : "outline"}
          size="sm"
          onClick={() =>
            set({ ...reset, network_detail: detail ? null : "racks" })
          }
        >
          <Layers className="size-4" />
          {detail
            ? c("角色概览", "Role overview")
            : c("按机柜展开", "Expand racks")}
        </Button>
        <Button
          variant={directoryOpen ? "secondary" : "outline"}
          size="sm"
          onClick={() =>
            set({
              network_directory: directoryOpen ? null : "1",
              network_group: null,
              network_directory_cursor: null,
            })
          }
        >
          <List className="size-4" />
          {c("设备目录", "Devices")}
        </Button>
      </div>
      <QueryState query={graph} />
      {data && layer !== "physical" ? (
        <section className="topo-surface p-10 text-center">
          <Network className="mx-auto mb-4 size-8 text-muted-foreground" />
          <h2 className="text-sm font-semibold">
            {layer === "logical"
              ? c(
                  "尚无可消费的逻辑网络投影",
                  "Logical network projection unavailable",
                )
              : c(
                  "运行证据关系图未提供",
                  "Operational relationship graph unavailable",
                )}
          </h2>
          <p className="mt-3 text-xs text-muted-foreground">
            {layer === "logical"
              ? c(
                  "VLAN、VRF、Subnet 等规划或配置须有明确登记；物理线缆不代表逻辑连通。",
                  "VLAN, VRF and subnet plans/configuration must be explicitly recorded; cables do not establish logical reachability.",
                )
              : installed
                ? c(
                    "在已交付设备详情查看本次装机的网络回采。",
                    "Open a delivered device to inspect its host network observations.",
                  )
                : actual
                  ? c(
                      "在上方按设备查看本次交付的回采记录。",
                      "Open the records above to inspect this delivery's device observations.",
                    )
                  : c(
                      "运行证据由网络实施阶段回采。",
                      "Network implementation collects operational evidence.",
                    )}
          </p>
        </section>
      ) : data && hardware ? (
        <NetworkHardware source={source} set={set} />
      ) : data ? (
        <>
          <section className="topo-surface overflow-hidden">
            <div className="overview-scene-heading">
              <div>
                <strong>
                  {plane
                    ? planeLabel(plane, c)
                    : c("网络结构", "Network architecture")}
                </strong>
                <span>
                  {actual
                    ? c("快照设备目录", "Snapshot device directory")
                    : c("登记角色", "Recorded roles")}{" "}
                  · {data.coverage.included} {c("设备", "devices")} ·{" "}
                  {data.connection_coverage?.total ?? 0}{" "}
                  {c("端接", "terminations")}
                </span>
              </div>
              <span className="topo-label">
                {actual
                  ? c("实际物理连接", "Actual physical connections")
                  : c("规划物理连接", "Planned physical connections")}
              </span>
            </div>
            <RoleFlow
              data={data}
              selected={p.get("bundle")}
              selectedAsset={p.get("selected")}
              selectBundle={selectBundle}
              selectGroup={selectGroup}
              set={set}
            />
            <div className="overview-scene-footer">
              <span>
                {c(
                  "连接按角色与介质汇聚；数字是端接记录数",
                  "Connections grouped by roles and media; numbers count recorded terminations",
                )}
              </span>
              {data.connection_coverage && (
                <Counts coverage={data.connection_coverage} />
              )}
            </div>
          </section>
          <div className="flex flex-wrap justify-end gap-3">
            <Pager
              name="cursor"
              set={set}
              more={data.has_more}
              cursor={data.next_cursor}
              extra={{
                bundle: null,
                member: null,
                member_cursor: null,
                network_group: null,
                network_directory: null,
                network_directory_cursor: null,
              }}
            />
            <Pager
              name="bundle_cursor"
              set={set}
              more={data.bundle_has_more ?? false}
              cursor={data.bundle_next_cursor ?? null}
              extra={{
                bundle: null,
                member: null,
                member_cursor: null,
                network_group: null,
                network_directory: null,
                network_directory_cursor: null,
              }}
            />
          </div>
          {!!data.connection_coverage?.excluded && (
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                set({
                  view: "cabling",
                  mode: "inventory",
                  status: "incomplete",
                  owner: null,
                  port: null,
                  network: scopeKey,
                  root: source.source.root_id ?? null,
                })
              }
            >
              {c("待核查端接", "Incomplete terminations")} ·{" "}
              {data.connection_coverage.excluded}
              <ArrowUpRight className="size-3" />
            </Button>
          )}
        </>
      ) : null}
      {directoryOpen && (
        <>
          <QueryState query={directory} />
          {directory.data && (
            <section className="topo-surface">
              <Heading
                title={
                  chosen
                    ? `${chosen.label} · ${c("设备", "devices")}`
                    : c("平面设备目录", "Plane device directory")
                }
                action={
                  <>
                    <Counts coverage={directory.data.coverage} />
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() =>
                        set({ network_directory: null, network_group: null })
                      }
                    >
                      <X className="size-4" />
                    </Button>
                  </>
                }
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
                        network_asset: n.asset.asset_id,
                      })
                    }
                  >
                    <span className="font-medium">{n.asset.display_name}</span>
                    <span>{n.asset.device_role ?? n.asset.asset_type}</span>
                    <span>
                      {n.placement?.rack_name ??
                        n.asset.source_details?.rack_name ??
                        c("机柜未登记", "Rack unavailable")}
                    </span>
                    <ArrowUpRight className="size-3" />
                  </Button>
                ))}
              </div>
              <Pager
                name="network_directory_cursor"
                set={set}
                more={directory.data.has_more}
                cursor={directory.data.next_cursor}
              />
            </section>
          )}
        </>
      )}
      {p.get("member") && layer === "physical" && (
        <section ref={memberPanel} className="topo-surface overflow-hidden">
          <Heading
            title={
              bundle
                ? `${groups.find((g) => g.group_id === bundle.source_group_id)?.label ?? "A"} ↔ ${groups.find((g) => g.group_id === bundle.target_group_id)?.label ?? "B"}`
                : c("连接成员", "Connection members")
            }
            action={
              <div className="flex gap-2">
                <Button
                  size="sm"
                  variant={memberMode === "pairs" ? "secondary" : "ghost"}
                  onClick={() =>
                    set({ network_member_mode: "pairs", member_cursor: null })
                  }
                >
                  Bipartite
                </Button>
                <Button
                  size="sm"
                  variant={memberMode === "table" ? "secondary" : "ghost"}
                  onClick={() =>
                    set({ network_member_mode: "table", member_cursor: null })
                  }
                >
                  {c("连接记录", "Records")}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    set({ bundle: null, member: null, member_cursor: null })
                  }
                >
                  <X className="size-4" />
                </Button>
              </div>
            }
          />
          <QueryState query={members} />
          {members.data && (
            <>
              {memberMode === "pairs" ? (
                <EndpointPairs items={members.data.items} set={set} />
              ) : (
                <MemberTable items={members.data.items} set={set} />
              )}
              <div className="flex items-center justify-between border-t pl-4">
                <Counts coverage={members.data.coverage} />
                <Pager
                  set={set}
                  name="member_cursor"
                  more={members.data.has_more}
                  cursor={members.data.next_cursor}
                />
              </div>
            </>
          )}
        </section>
      )}
    </div>
  );
}
function planeLabel(
  scope: S["TopologyNetworkScope"],
  c: (zh: string, en: string) => string,
) {
  if (
    scope.classification_basis === "planned_wiring" ||
    scope.key.startsWith("reviewed:nvl72:")
  )
    return scope.label;
  const labels: Record<string, string> = {
    ethernet: scope.protocol === "roce" ? "Ethernet / RoCE" : "Ethernet",
    infiniband: "InfiniBand",
    nvlink: "NVLink / NVSwitch",
    out_of_band_management: c("带外管理 OOB", "Out-of-band management"),
    in_band_management: c("带内管理", "In-band management"),
    storage: c("存储网络", "Storage network"),
    unknown: c("未分类", "Unclassified"),
  };
  return labels[scope.plane_type] ?? scope.label;
}
function RoleFlow({
  data,
  selected,
  selectedAsset,
  selectBundle,
  selectGroup,
  set,
}: {
  data: S["TopologySubgraph"];
  selected: string | null;
  selectedAsset: string | null;
  selectBundle: (b: S["TopologyBundle"]) => void;
  selectGroup: (g: S["TopologyGroup"]) => void;
  set: SetView;
}) {
  const c = useEngineeringCopy();
  const groups = useMemo(
    () => [
      ...new Map(
        [...(data.groups ?? []), ...(data.boundary_groups ?? [])].map((g) => [
          g.group_id,
          g,
        ]),
      ).values(),
    ],
    [data.groups, data.boundary_groups],
  );
  const model = useMemo(
    () => networkRoleLayout(groups, data.bundles ?? []),
    [groups, data.bundles],
  );
  const active = data.bundles?.find((b) => b.bundle_id === selected),
    activeGroups = new Set(
      active ? [active.source_group_id, active.target_group_id] : [],
    );
  return (
    <div className="network-scene" data-network-flow>
      <div
        className="network-scene-inner"
        style={{ width: model.width, height: model.height }}
      >
        <svg
          width={model.width}
          height={model.height}
          className="network-connections"
          role="img"
          aria-label="Fabric Flow"
        >
          <g className="network-group-brackets" aria-hidden="true">
            {model.roles
              .filter((r) => r.items.length === 1)
              .map((r) => (
                <path
                  key={r.key}
                  d={`M ${r.x - 5} 105 H ${r.x - 12} V ${model.height - 145} H ${r.x - 5} M ${r.x + 255} 105 H ${r.x + 262} V ${model.height - 145} H ${r.x + 255}`}
                  fill="none"
                  stroke="var(--border-strong)"
                  strokeWidth={1}
                />
              ))}
          </g>
          <g>
            {model.edges.map((e) => (
              <g
                key={e.bundle.bundle_id}
                data-network-bundle={e.bundle.bundle_id}
                className={`network-semantic-bundle ${selected === e.bundle.bundle_id ? "active" : ""}`}
                style={{
                  opacity:
                    selected && selected !== e.bundle.bundle_id?.toString()
                      ? 0.28
                      : 1,
                }}
                role="button"
                tabIndex={0}
                aria-label={`${e.bundle.connection_count} ${c("条端接", "terminations")}`}
                onClick={() => selectBundle(e.bundle)}
                onKeyDown={(event) => {
                  if (event.key === "Enter" || event.key === " ") {
                    event.preventDefault();
                    selectBundle(e.bundle);
                  }
                }}
              >
                <title>
                  {e.bundle.media_type} · {e.bundle.technology} ·{" "}
                  {e.bundle.connection_count} {c("条端接", "terminations")}
                </title>
                <path
                  d={e.path}
                  fill="none"
                  stroke="transparent"
                  strokeWidth={18}
                />
                <path
                  d={e.path}
                  fill="none"
                  stroke="var(--primary)"
                  strokeWidth={selected === e.bundle.bundle_id ? 3 : 2}
                />
                <rect
                  x={e.x - 27}
                  y={e.y - 11}
                  width={54}
                  height={22}
                  rx={6}
                  fill="var(--surface)"
                  stroke="var(--border)"
                />
                <text
                  x={e.x}
                  y={e.y + 4}
                  textAnchor="middle"
                  fontSize={12}
                  fontWeight={600}
                  fill="var(--primary)"
                >
                  {e.bundle.connection_count}
                </text>
              </g>
            ))}
          </g>
        </svg>
        {model.roles.map((role) => {
          const first = role.items[0],
            internal = (data.bundles ?? []).filter(
              (b) =>
                b.internal &&
                role.items.some((g) => g.group_id === b.source_group_id),
            );
          return (
            <section
              key={role.key}
              className={`network-role-pane ${active && role.items.some((g) => activeGroups.has(g.group_id)) ? "active" : ""}`}
              style={{
                left: role.x,
                top: 48,
                width: role.width,
                height: model.height - 180,
              }}
              data-network-role={role.role ?? role.assetType ?? "unknown"}
            >
              <header>
                <div>
                  {role.assetType === "server" ||
                  role.assetType === "compute_tray" ? (
                    <Server className="size-4" />
                  ) : (
                    <Network className="size-4" />
                  )}
                  <h3>
                    {(role.assetType === "compute_tray"
                      ? c("计算托盘", "Compute trays")
                      : role.role) ??
                      role.assetType ??
                      c("未登记角色", "Unassigned role")}
                  </h3>
                </div>
                <span>
                  {role.count} {c("设备", "devices")}
                </span>
              </header>
              {role.items.length > 1 ? (
                <div className="network-placement-rows">
                  {role.items.map((g) => (
                    <Button
                      variant="ghost"
                      key={g.group_id}
                      className="network-placement-row"
                      style={{
                        height: model.groupHeights.get(g.group_id) ?? 29,
                      }}
                      data-network-group={g.group_id}
                      onClick={() => selectGroup(g)}
                    >
                      <Layers className="size-3.5" />
                      <span>{g.label}</span>
                      <strong>{g.asset_count}</strong>
                    </Button>
                  ))}
                </div>
              ) : role.previews.length ? (
                <div className="network-device-roster">
                  {role.previews.map((asset) => (
                    <Button
                      variant="ghost"
                      key={asset.asset_id}
                      data-network-device={asset.asset_id}
                      className={
                        selectedAsset === asset.asset_id ? "active" : ""
                      }
                      onClick={() =>
                        set({
                          selected: asset.asset_id,
                          selected_kind: "asset",
                          network_asset: asset.asset_id,
                        })
                      }
                      title={asset.display_name}
                    >
                      <Network className="size-3.5" />
                      <span>{asset.display_name}</span>
                    </Button>
                  ))}
                </div>
              ) : (
                <div className="network-role-total">
                  <Server className="size-10 text-primary/60" />
                  <strong>{role.count}</strong>
                  <span>
                    {role.assetType === "server" ||
                    role.assetType === "compute_tray"
                      ? role.assetType === "compute_tray"
                        ? c("个计算托盘", "compute trays")
                        : c("台服务器", "servers")
                      : c("登记设备", "registered devices")}
                  </span>
                  <small>
                    {first.rack_count} {c("个机柜", "racks")}
                  </small>
                  {(role.assetType === "server" ||
                    role.assetType === "compute_tray") && (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => set({ ...reset, network_detail: "racks" })}
                    >
                      <Layers className="size-3" />
                      {c("按机柜展开", "Expand racks")}
                    </Button>
                  )}
                </div>
              )}
              <footer>
                <Button
                  variant="ghost"
                  size="sm"
                  className="w-full justify-between"
                  onClick={() => selectGroup(first)}
                >
                  {c("查看设备", "View devices")} · {role.count}
                  <ArrowUpRight className="size-3" />
                </Button>
                {internal.map((b) => (
                  <Button
                    variant="ghost"
                    size="sm"
                    key={b.bundle_id}
                    className="w-full justify-between"
                    onClick={() => selectBundle(b)}
                  >
                    <GitBranch className="size-3" />
                    {c("角色内连接", "Within-role connections")}{" "}
                    {b.connection_count}
                  </Button>
                ))}
              </footer>
            </section>
          );
        })}
        {!groups.length && (
          <p className="p-12 text-sm text-muted-foreground">
            {c(
              "当前范围尚无可展示的已登记网络对象。",
              "No registered network objects in this scope.",
            )}
          </p>
        )}
      </div>
    </div>
  );
}
