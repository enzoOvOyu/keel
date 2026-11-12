import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  ReactFlow,
  Background,
  Handle,
  Position,
  BaseEdge,
  useUpdateNodeInternals,
  type Node,
  type Edge,
  type NodeProps,
  type EdgeProps,
} from "@xyflow/react";
import { Server, Network, Layers, X } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { QueryState, Counts, Pager, MemberTable } from "./QueryShared";
import {
  useSubgraph,
  useConnections,
  type S,
  type useTopologySource,
} from "./query";
import {
  networkOverviewLayout,
  networkOverviewRoute,
  isManagementPlane,
} from "./network-view-model";
import { EndpointPairs, MemberLinks } from "./NetworkMembers";
import type { SetView } from "./shared";

type Group = S["TopologyGroup"];
type Data = {
  group: Group;
  height: number;
  endpoint: boolean;
  set: SetView;
  active: boolean;
  selected: string | null;
  incoming: { id: string; count: number; top: boolean; title: string }[];
  pick: (id: string) => void;
  chosen?: string;
  matches: ReadonlySet<string>;
  showBundleIndex: (id: string) => void;
};
function GroupNode({ data, id }: NodeProps<Node<Data>>) {
  const { t } = useTranslation();
  const { group: g, set } = data;
  const members = [...(g.member_preview ?? [])].sort(
    (a, b) =>
      a.display_name.localeCompare(b.display_name, undefined, {
        numeric: true,
      }) || a.ci_id.localeCompare(b.ci_id),
  );
  const serverGroup = g.kind === "host_group";
  const update = useUpdateNodeInternals();
  const dense = data.incoming.some((edge) => {
    const same = data.incoming.filter((v) => v.top === edge.top);
    const labelSize = edge.top
      ? Math.max(...same.map((v) => String(v.count).length)) * 8 + 14
      : 26;
    return (edge.top ? 232 : data.height) / (same.length + 1) < labelSize;
  });
  const anchorKey = data.incoming.map((edge) => edge.id + edge.top).join(":");
  useEffect(() => {
    update(id);
  }, [anchorKey, id, update]);
  return (
    <section
      className={`relative w-[232px] rounded-lg border bg-surface px-3 py-2 ${data.active ? "border-primary ring-2 ring-primary/10" : "border-border-strong"}`}
      style={{ height: data.height }}
      data-network-group={g.group_id}
    >
      <Handle
        type="source"
        position={Position.Right}
        id="out"
        style={{ opacity: 0 }}
      />
      <Handle
        type="source"
        position={Position.Bottom}
        id="bottom"
        style={{ opacity: 0 }}
      />
      {data.incoming.map((edge) => {
        const same = data.incoming.filter((v) => v.top === edge.top);
        const index = same.findIndex((v) => v.id === edge.id);
        const ratio = ((index + 1) / (same.length + 1)) * 100;
        return (
          <div key={edge.id}>
            <Handle
              type="target"
              position={edge.top ? Position.Top : Position.Left}
              id={edge.id}
              style={{
                opacity: 0,
                ...(edge.top ? { left: `${ratio}%` } : { top: `${ratio}%` }),
              }}
            />
            {(!dense || data.chosen === edge.id) && (
              <Button
                size="xs"
                variant="outline"
                className="absolute z-20 h-5 rounded px-1 text-xs font-normal shadow-none"
                style={
                  edge.top
                    ? {
                        left: `${ratio}%`,
                        top: -15,
                        transform: "translateX(-50%)",
                      }
                    : {
                        left: -1,
                        top: `${ratio}%`,
                        transform: "translate(-100%,-50%)",
                      }
                }
                title={edge.title}
                aria-label={edge.title}
                onClick={() => data.pick(edge.id)}
              >
                {edge.count}
              </Button>
            )}
          </div>
        );
      })}
      <header className="mb-1 flex h-6 items-center justify-between gap-2 text-xs font-semibold">
        <span className="flex min-w-0 items-center gap-1.5">
          {serverGroup ? (
            <Server className="size-3.5 shrink-0 text-muted-foreground" />
          ) : (
            <Network className="size-3.5 shrink-0 text-primary" />
          )}
          <span className="truncate">
            {serverGroup ? (
              g.parent_ci_id ? (
                <Button
                  variant="link"
                  className="h-auto p-0 text-xs font-semibold"
                  onClick={() =>
                    set({
                      view: "cabling",
                      root: g.parent_ci_id!,
                      selected: null,
                      member: null,
                      bundle: null,
                    })
                  }
                >
                  {t("network.rack")} {g.label}
                </Button>
              ) : (
                t("network.unplacedGroup")
              )
            ) : (
              t(`network.role_${g.role}`, { defaultValue: g.label })
            )}
          </span>
        </span>
        {dense && (
          <Button
            size="xs"
            variant="ghost"
            className="h-5 px-1 text-xs"
            onClick={() => data.showBundleIndex(g.group_id)}
          >
            {data.incoming.length} {t("network.bundlesUnit")}
          </Button>
        )}
        <span className="shrink-0 font-mono text-muted-foreground">
          {g.asset_count} {t("network.assetsUnit")}
        </span>
      </header>
      <div
        className={`grid gap-1 ${serverGroup ? "grid-cols-4 gap-x-0" : "grid-cols-2"}`}
      >
        {members.map((asset) => {
          const Icon = asset.asset_type === "server" ? Server : Network;
          const label =
            asset.display_name.split("-").at(-1) ?? asset.display_name;
          return (
            <Button
              key={asset.ci_id}
              size="sm"
              variant={
                data.selected === asset.ci_id || data.matches.has(asset.ci_id)
                  ? "secondary"
                  : "ghost"
              }
              className="h-6 min-w-0 justify-start gap-0.5 px-0 has-[>svg]:px-0 text-xs font-normal"
              title={asset.display_name}
              data-preview-asset={asset.ci_id}
              data-preview-type={asset.asset_type}
              onClick={() =>
                set({ selected: asset.ci_id, selected_kind: "asset" })
              }
            >
              <Icon className="size-2.5 shrink-0 text-muted-foreground" />
              <span className="truncate">{label}</span>
            </Button>
          );
        })}
      </div>
      {g.members_has_more && (
        <Button
          size="sm"
          variant="ghost"
          className="mt-1 h-6 px-0 text-xs"
          onClick={() =>
            set({
              scope: g.group_id,
              cursor: null,
              bundle_cursor: null,
              member: null,
              bundle: null,
            })
          }
        >
          {t("network.expand", { count: g.asset_count })}
        </Button>
      )}
      {g.kind === "device" && !members.length && g.ci_id && (
        <Button
          variant="ghost"
          size="sm"
          className="h-6 px-0 text-xs"
          onClick={() => set({ selected: g.ci_id, selected_kind: "asset" })}
        >
          {g.label}
        </Button>
      )}
    </section>
  );
}
function Rail({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  data,
  style,
}: EdgeProps) {
  const path = networkOverviewRoute(
    sourceX,
    sourceY,
    targetX,
    targetY,
    data ?? {},
  );
  return <BaseEdge id={id} path={path} style={style} interactionWidth={16} />;
}
const nodeTypes = { networkGroup: GroupNode };
const edgeTypes = { rail: Rail };

export function NetworkOverview({
  source,
  set,
  planeType,
  matches,
}: {
  source: ReturnType<typeof useTopologySource>;
  set: SetView;
  planeType: S["TopologyNetworkScope"]["plane_type"];
  matches: ReadonlySet<string>;
}) {
  const { t } = useTranslation();
  const widthRef = useRef<HTMLElement>(null);
  const [width, setWidth] = useState(1100);
  const [pickerOpen, setPickerOpen] = useState(false);
  useEffect(() => {
    const element = widthRef.current;
    if (!element) return;
    const observer = new ResizeObserver(([entry]) =>
      setWidth(Math.round(entry.contentRect.width)),
    );
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  const hostColumns = width >= 1410 ? 3 : 2;
  const p = source.params;
  const graph = useSubgraph(source, {
    view: "fabric",
    group_by: "role",
    relationship: "all",
    group_id: p.get("scope") ?? undefined,
    limit: 60,
    bundle_limit: 200,
    cursor: p.get("overview_cursor") ?? undefined,
    bundle_cursor: p.get("overview_bundle_cursor") ?? undefined,
  });
  const members = useConnections(
    source,
    {
      member_query_ref: p.get("member") ?? undefined,
      root_id: p.get("member_root") ?? source.source.root_id,
      cursor: p.get("member_cursor") ?? undefined,
      limit: p.get("bundle_mode") === "bipartite" ? 12 : 24,
    },
    !!p.get("member"),
  );
  const groups = useMemo(
    () => [
      ...new Map(
        [
          ...(graph.data?.groups ?? []),
          ...(graph.data?.boundary_groups ?? []),
        ].map((g) => [g.group_id, g]),
      ).values(),
    ],
    [graph.data],
  );
  useEffect(() => {
    const id = p.get("selected");
    if (!id) return;
    const marker = widthRef.current?.querySelector<HTMLElement>(
      `[data-preview-asset="${CSS.escape(id)}"]`,
    );
    marker?.scrollIntoView({ block: "nearest", inline: "nearest" });
  }, [p, groups, hostColumns]);
  const chosen = graph.data?.bundles?.find(
    (b) => b.bundle_id === p.get("bundle"),
  );
  const pick = (b: S["TopologyBundle"]) =>
    set({
      bundle: b.bundle_id,
      member: b.member_query_ref,
      member_root: source.source.root_id ?? null,
      member_cursor: null,
      bundle_mode: "bipartite",
      selected: null,
    });
  const { placements, keys, columnX, visibleTiers, bottom, projectedEdges } =
    networkOverviewLayout(
      groups,
      graph.data?.bundles ?? [],
      planeType,
      hostColumns,
    );
  const active = new Set(
    chosen ? [chosen.source_group_id, chosen.target_group_id] : [],
  );
  const nodes: Node[] = groups.map((g) => {
    const pos = placements.get(g.group_id)!;
    return {
      id: g.group_id,
      type: "networkGroup",
      position: { x: pos.x, y: pos.y },
      data: {
        group: g,
        height: pos.height,
        endpoint: pos.tier === 2,
        set,
        active: active.has(g.group_id),
        selected: p.get("selected"),
        chosen: chosen?.bundle_id,
        matches,
        showBundleIndex: (id: string) => {
          set({ overview_bundle_group: id });
          setPickerOpen(true);
        },
        incoming: projectedEdges
          .filter((edge) => edge.z === g.group_id)
          .map((edge) => ({
            id: edge.b.bundle_id,
            count: edge.b.connection_count,
            top: edge.top,
            title: `${groups.find((v) => v.group_id === edge.a)?.label} ↔ ${g.label} · ${edge.b.connection_count} ${t("network.records")} · ${t("network." + edge.b.fact_state)}`,
          })),
        pick: (id: string) => {
          const bundle = graph.data?.bundles?.find((v) => v.bundle_id === id);
          if (bundle) pick(bundle);
        },
      },
      selectable: false,
      draggable: false,
      style: { pointerEvents: "all" },
    };
  });
  const edges: Edge[] = projectedEdges.map(
    ({ b, a, z, pa, pz, local, top }) => ({
      id: b.bundle_id,
      source: a,
      target: z,
      sourceHandle: local ? "bottom" : "out",
      targetHandle: b.bundle_id,
      type: "rail",
      data: {
        endpoint: top,
        local,
        skip: pz.tier - pa.tier > 1,
        gap: (columnX.get(pz.tier) ?? pz.x) - 20 - keys.length * 4,
        lane: keys.indexOf(
          [b.network_scope, b.fact_state, b.media_type, b.technology].join("|"),
        ),
        localRail:
          (columnX.get(pa.tier) ?? pa.x) + (pa.tier === 2 ? 484 : 232) + 16,
        localExit:
          Math.max(
            ...[...placements.values()]
              .filter((v) => v.tier === pa.tier && v.y === pa.y)
              .map((v) => v.y + v.height),
          ) + 8,
      },
      style: {
        stroke:
          b.network_scope === "role:oob"
            ? "var(--foreground-secondary)"
            : "var(--primary)",
        strokeWidth: 2,
        strokeDasharray:
          b.fact_state === "planned"
            ? "8 4"
            : b.fact_state === "expected"
              ? "2 5"
              : undefined,
        opacity: chosen && chosen.bundle_id !== b.bundle_id ? 0.14 : 0.8,
      },
    }),
  );
  const previewAssets = [
    ...new Map(
      groups
        .flatMap((g) => g.member_preview ?? [])
        .map((asset) => [asset.ci_id, asset]),
    ).values(),
  ];
  const previewComplete = groups.every((g) => !g.members_has_more);
  return (
    <section ref={widthRef} className="topo-surface overflow-hidden">
      <QueryState query={graph} />
      {(graph.error || members.error) && (
        <div className="px-4 py-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              set({
                member: null,
                bundle: null,
                scope: null,
                overview_bundle_group: null,
                ...Object.fromEntries(
                  [...p.keys()]
                    .filter((key) => key.endsWith("cursor"))
                    .map((key) => [key, null]),
                ),
              });
              void graph.refetch();
            }}
          >
            {t("network.resetRange")}
          </Button>
        </div>
      )}
      <header className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
        <span className="flex items-center gap-2 text-sm font-semibold">
          <Layers className="size-4" />
          {t("network.mode_overview")}
        </span>
        <span className="text-xs text-muted-foreground">
          {previewComplete
            ? t("network.inventoryCount", {
                servers: previewAssets.filter((a) => a.asset_type === "server")
                  .length,
                switches: previewAssets.filter((a) => a.asset_type === "switch")
                  .length,
              })
            : t("network.overviewLegend")}
        </span>
      </header>
      {graph.data && (
        <>
          <div
            className="relative h-[min(66vh,680px)] min-h-[420px] overflow-auto"
            data-testid="network-flow-overview"
          >
            <ReactFlow
              nodes={nodes}
              edges={edges}
              nodeTypes={nodeTypes}
              edgeTypes={edgeTypes}
              style={{
                width:
                  Math.max(
                    1040,
                    ...[...placements.values()].map((v) => v.x + 232 + 32),
                  ) +
                  keys.length * 8,
                height: bottom,
              }}
              defaultViewport={{ x: 0, y: 0, zoom: 1 }}
              panOnDrag={false}
              zoomOnScroll={false}
              zoomOnPinch={false}
              preventScrolling={false}
              minZoom={1}
              maxZoom={1}
              nodesDraggable={false}
              nodesConnectable={false}
              deleteKeyCode={null}
              onEdgeClick={(_, e) => {
                const b = graph.data?.bundles?.find(
                  (b) => b.bundle_id === e.id,
                );
                if (b) pick(b);
              }}
            >
              <Background color="var(--border)" gap={24} />
            </ReactFlow>
            {visibleTiers.map((tier) => (
              <div
                key={tier}
                className="pointer-events-none absolute top-4 border-b pb-2 text-xs font-semibold text-muted-foreground"
                style={{
                  left: columnX.get(tier),
                  width: tier === 2 ? hostColumns * 252 - 20 : 232,
                }}
              >
                {t(
                  planeType === "infiniband"
                    ? tier === 2
                      ? "network.ibEndpoints"
                      : "network.role_ib_switch"
                    : isManagementPlane(planeType)
                      ? tier === 2
                        ? "network.role_managed_endpoint"
                        : "network.managementSwitches"
                      : planeType === "storage"
                        ? tier === 2
                          ? "network.role_storage_endpoint"
                          : "network.role_storage_switch"
                        : tier === 0
                          ? "network.role_spine"
                          : tier === 1
                            ? "network.role_leaf"
                            : "network.racksAndDevices",
                )}
              </div>
            ))}
            {groups.length === 0 && (
              <p className="absolute left-4 top-4 text-sm text-muted-foreground">
                {t("network.noStructure")}
              </p>
            )}
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs">
            <div className="flex items-center gap-3">
              <Counts
                coverage={graph.data.connection_coverage ?? graph.data.coverage}
              />
              <span className="text-muted-foreground">
                {t("network.bundleCountLegend")}
              </span>
            </div>
            <div className="flex gap-3">
              <Pager
                more={graph.data.has_more}
                cursor={graph.data.next_cursor}
                name="overview_cursor"
                set={set}
              />
              <Pager
                more={graph.data.bundle_has_more ?? false}
                cursor={graph.data.bundle_next_cursor ?? null}
                name="overview_bundle_cursor"
                set={set}
              />
              {p.get("scope") && (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    set({
                      scope: null,
                      member: null,
                      bundle: null,
                      overview_cursor: null,
                      overview_bundle_cursor: null,
                    })
                  }
                >
                  {t("network.overview")}
                </Button>
              )}
            </div>
          </div>
          {(graph.data.bundles ?? []).some((b) => b.internal) && (
            <div className="flex flex-wrap gap-2 border-t px-3 py-2">
              {(graph.data.bundles ?? [])
                .filter((b) => b.internal)
                .map((b) => (
                  <Button
                    key={b.bundle_id}
                    size="sm"
                    variant="ghost"
                    className="h-7 text-xs"
                    onClick={() => pick(b)}
                  >
                    {
                      groups.find((g) => g.group_id === b.source_group_id)
                        ?.label
                    }{" "}
                    ·{" "}
                    {t("network.internal", {
                      count: b.connection_count,
                      media: b.media_type,
                    })}
                  </Button>
                ))}
            </div>
          )}
          <div className="flex flex-wrap items-center gap-2 border-t p-3">
            <span className="text-xs text-muted-foreground">
              {t("network.inspectBundle")}
            </span>
            {p.get("overview_bundle_group") && (
              <Button
                variant="secondary"
                size="xs"
                onClick={() => set({ overview_bundle_group: null })}
              >
                {
                  groups.find(
                    (g) => g.group_id === p.get("overview_bundle_group"),
                  )?.label
                }
                <X className="size-3" />
              </Button>
            )}
            <Select
              open={pickerOpen}
              onOpenChange={setPickerOpen}
              value={chosen?.bundle_id ?? ""}
              onValueChange={(id) => {
                const b = graph.data?.bundles?.find((b) => b.bundle_id === id);
                if (b) pick(b);
              }}
            >
              <SelectTrigger
                className="min-w-64 max-w-2xl flex-1 bg-surface"
                aria-label={t("network.inspectBundle")}
              >
                <SelectValue placeholder={t("network.pickBundle")} />
              </SelectTrigger>
              <SelectContent>
                {(graph.data.bundles ?? [])
                  .filter(
                    (b) =>
                      !groups.some(
                        (g) => g.group_id === p.get("overview_bundle_group"),
                      ) ||
                      [b.source_group_id, b.target_group_id].includes(
                        p.get("overview_bundle_group")!,
                      ),
                  )
                  .map((b) => (
                    <SelectItem key={b.bundle_id} value={b.bundle_id}>
                      {
                        groups.find((g) => g.group_id === b.source_group_id)
                          ?.label
                      }{" "}
                      ↔{" "}
                      {
                        groups.find((g) => g.group_id === b.target_group_id)
                          ?.label
                      }{" "}
                      · {b.connection_count} · {t("network." + b.fact_state)}
                      {b.network_scope === "role:oob" ? " · OOB" : ""}
                    </SelectItem>
                  ))}
              </SelectContent>
            </Select>
          </div>
          {p.get("member") && (
            <div className="border-t">
              <div className="flex flex-wrap items-center gap-1 bg-muted/15 px-3 py-2">
                {["bipartite", "inventory", "local"].map((mode) => (
                  <Button
                    key={mode}
                    size="sm"
                    variant={
                      (p.get("bundle_mode") ?? "bipartite") === mode
                        ? "secondary"
                        : "ghost"
                    }
                    onClick={() =>
                      set({ bundle_mode: mode, member_cursor: null })
                    }
                  >
                    {t("network." + mode)}
                  </Button>
                ))}
                <Button
                  variant="ghost"
                  size="icon-sm"
                  className="ml-auto"
                  aria-label={t("network.clear")}
                  onClick={() =>
                    set({ member: null, bundle: null, member_cursor: null })
                  }
                >
                  <X className="size-4" />
                </Button>
              </div>
              <QueryState query={members} />
              {members.data && (
                <>
                  <div className="max-h-80 overflow-auto">
                    {p.get("bundle_mode") === "inventory" ? (
                      <MemberTable items={members.data.items} set={set} />
                    ) : p.get("bundle_mode") === "local" ? (
                      <div className="h-80">
                        <MemberLinks items={members.data.items} set={set} />
                      </div>
                    ) : (
                      <EndpointPairs items={members.data.items} set={set} />
                    )}
                  </div>
                  <div className="flex justify-end p-2">
                    <Pager
                      more={members.data.has_more}
                      cursor={members.data.next_cursor}
                      name="member_cursor"
                      set={set}
                    />
                  </div>
                </>
              )}
            </div>
          )}
        </>
      )}
    </section>
  );
}
