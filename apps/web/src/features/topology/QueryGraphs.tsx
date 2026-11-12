import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { networkColumns, bundleWidth } from "./network-structure";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import {
  ReactFlow,
  BaseEdge,
  type EdgeProps,
  Background,
  Controls,
  Handle,
  Position,
  type Node,
  type NodeProps,
  type Edge,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Layers, Server, ArrowUpRight } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Heading, type SetView } from "./shared";
import { Counts, Pager, QueryState, Members } from "./QueryShared";
import {
  useSubgraph,
  useConnections,
  type useTopologySource,
  type S,
} from "./query";
function SemanticBundle({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  style,
  data,
  label,
}: EdgeProps) {
  const lane = (sourceX + targetX) / 2 + Number(data?.lane ?? 0);
  const middleY = (sourceY + targetY) / 2;
  // Same semantic key shares a fixed corridor. It is a drawing channel, never a CI or junction.
  const path = `M ${sourceX} ${sourceY} C ${sourceX + 28} ${sourceY}, ${lane} ${sourceY}, ${lane} ${middleY} C ${lane} ${targetY}, ${targetX - 28} ${targetY}, ${targetX} ${targetY}`;
  return (
    <BaseEdge
      id={id}
      path={path}
      style={style}
      interactionWidth={10}
      label={label}
      labelX={data?.labelAtTarget ? targetX - 24 : lane}
      labelY={data?.labelAtTarget ? targetY : middleY}
      labelBgStyle={{ fill: "var(--surface)" }}
      labelStyle={{ fill: "var(--foreground)", fontSize: 12 }}
    />
  );
}
function ClusterBundle({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  style,
  label,
}: EdgeProps) {
  const gutterX = Math.floor(sourceX / 235) * 235 + 222;
  const y1 = sourceY + 12,
    y2 = targetY - 12;
  const path = `M ${sourceX} ${sourceY} Q ${sourceX} ${y1} ${sourceX + 12} ${y1} L ${gutterX - 6} ${y1} Q ${gutterX} ${y1} ${gutterX} ${y1 + 6} L ${gutterX} ${y2 - 6} Q ${gutterX} ${y2} ${gutterX - 6} ${y2} L ${targetX + 6} ${y2} Q ${targetX} ${y2} ${targetX} ${targetY}`;
  return (
    <BaseEdge
      id={id}
      path={path}
      style={style}
      interactionWidth={8}
      label={label}
      labelX={gutterX}
      labelY={(y1 + y2) / 2}
      labelBgStyle={{ fill: "var(--surface)" }}
      labelStyle={{ fill: "var(--foreground)", fontSize: 12 }}
    />
  );
}
const edgeTypes = {
  semanticBundle: SemanticBundle,
  clusterBundle: ClusterBundle,
};
function semanticLane(b: S["TopologyBundle"]) {
  const key = [b.fact_state, b.network_scope, b.media_type, b.technology].join(
    "|",
  );
  let n = 0;
  for (const c of key) n = (n * 31 + c.charCodeAt(0)) >>> 0;
  return ((n % 7) - 3) * 8;
}
type Source = ReturnType<typeof useTopologySource>;
type GroupData = {
  group: S["TopologyGroup"];
  set: SetView;
  active: boolean;
  fabric: boolean;
  preview?: S["TopologyRackSummary"];
};
function GroupBlock({ data }: NodeProps<Node<GroupData>>) {
  const { group: g, set, active, preview: s } = data;
  return (
    <div
      className={
        "rounded-lg border bg-surface " +
        (active
          ? "border-primary ring-2 ring-primary/20"
          : "border-border-strong")
      }
      style={{ width: 210, height: 150 }}
    >
      <Handle type="target" position={Position.Top} />
      <div className="flex items-center gap-2 border-b px-3 py-2">
        {g.kind === "location" ? (
          <Layers className="size-4 text-primary" />
        ) : (
          <Server className="size-4 text-primary" />
        )}
        <h3 className="min-w-0 flex-1 truncate text-sm font-semibold">
          {g.label}
        </h3>
        <Button
          size="icon-sm"
          variant="ghost"
          className="nodrag size-6"
          aria-label={"打开 " + g.label}
          onClick={() =>
            g.kind === "rack"
              ? set({ view: "racks", rack: g.ci_id, mode: "spatial" })
              : set({ scope: g.group_id, group: null, local_root: null })
          }
        >
          <ArrowUpRight className="size-3" />
        </Button>
      </div>
      <div className="px-3 pt-2">
        <p className="flex justify-between text-sm">
          <span>{g.asset_count} 台设备</span>
          <span className="font-mono text-muted-foreground">
            {s?.occupied_u ?? "?"}/{s?.rack_height_u ?? "?"}U
          </span>
        </p>
        <div
          className="mt-2 flex h-3 items-stretch gap-1"
          aria-label="已登记落位设备"
        >
          {s?.placement_preview.slice(0, 12).map((d) => (
            <span
              key={d.asset_id}
              className="flex-1 rounded-sm bg-primary/25"
              title={`${d.display_name} · U${d.u_start} · ${d.u_height}U`}
            />
          ))}
        </div>
        <Button
          size="sm"
          variant="ghost"
          className="nodrag mt-1 h-7 w-full justify-start px-0 text-sm"
          onClick={() =>
            set({
              group: g.group_id,
              local_root: g.ci_id,
              member: null,
              member_cursor: null,
            })
          }
        >
          局部矩阵与设备
          <ArrowUpRight className="size-3" />
        </Button>
      </div>
      <Handle type="source" position={Position.Bottom} />
    </div>
  );
}
const nodeTypes = { engineeringGroup: GroupBlock, roleColumn: RoleColumn };
type RoleData = {
  title: string;
  groups: S["TopologyGroup"][];
  set: SetView;
  active: string[];
  collapsedHandles: S["TopologyGroup"][];
};
function RoleColumn({ data }: NodeProps<Node<RoleData>>) {
  const { t } = useTranslation();
  return (
    <section
      className="overflow-visible rounded-lg border bg-surface"
      style={{ width: 280 }}
    >
      <header className="relative flex justify-between border-b bg-muted/30 px-4 py-3">
        {data.collapsedHandles.flatMap((g) => [
          <Handle
            key={g.group_id + "in"}
            id={g.group_id + "-in"}
            type="target"
            position={Position.Left}
          />,
          <Handle
            key={g.group_id + "out"}
            id={g.group_id + "-out"}
            type="source"
            position={Position.Right}
          />,
        ])}
        <h3 className="text-sm font-semibold">{data.title}</h3>
        <span className="text-xs text-muted-foreground">
          {t("topo.deviceCount", {
            count: data.groups.reduce((n, g) => n + g.asset_count, 0),
          })}
        </span>
      </header>
      <div className="py-2">
        {data.groups.map((g, i) => (
          <div
            key={g.group_id}
            className={
              "relative flex h-10 items-center gap-2 border-b border-border/40 px-3 last:border-0 " +
              (data.active.includes(g.group_id) ? "bg-primary/10" : "")
            }
          >
            <Handle
              id={g.group_id + "-in"}
              type="target"
              position={Position.Left}
              style={{
                top: "50%",
                background: "var(--primary)",
                border: 0,
                width: 5,
                height: 5,
              }}
            />
            <span className="w-5 shrink-0 font-mono text-xs text-muted-foreground">
              {String(i + 1).padStart(2, "0")}
            </span>
            <Button
              variant="ghost"
              className="nodrag h-auto min-w-0 flex-1 justify-start p-0 text-left text-sm"
              onClick={() =>
                g.kind === "device" && g.ci_id
                  ? data.set({
                      selected: g.ci_id,
                      selected_kind: "asset",
                      graph_device: g.group_id,
                      member: null,
                      bundle: null,
                      member_cursor: null,
                    })
                  : data.set({
                      scope: g.group_id,
                      graph_device: null,
                      member: null,
                      bundle: null,
                      member_cursor: null,
                      cursor: null,
                      bundle_cursor: null,
                    })
              }
            >
              <span className="truncate" title={g.label}>
                {g.kind === "role_group"
                  ? t("topo.expandDevices", { count: g.asset_count })
                  : g.label}
              </span>
            </Button>
            {g.kind === "host_group" && (
              <span className="shrink-0 text-xs text-muted-foreground">
                {g.asset_count} 台
              </span>
            )}
            <Handle
              id={g.group_id + "-out"}
              type="source"
              position={Position.Right}
              style={{
                top: "50%",
                background: "var(--primary)",
                border: 0,
                width: 5,
                height: 5,
              }}
            />
          </div>
        ))}
      </div>
    </section>
  );
}
export function QueryGraphs({
  source,
  fabric,
  set,
}: {
  source: Source;
  fabric: boolean;
  set: SetView;
}) {
  const { t } = useTranslation();
  const p = source.params;
  const layer = p.get("network_layer") ?? "physical";
  const physical = layer === "physical";
  const memberMode = p.get("member")
    ? (p.get("bundle_mode") ?? "flow")
    : "flow";
  const [directoryOpen, setDirectoryOpen] = useState(false);
  const canvasRef = useRef<HTMLDivElement>(null);
  const [columns, setColumns] = useState(5);
  const graph = useSubgraph(
    source,
    {
      view: fabric ? "fabric" : "hierarchy",
      group_by: fabric ? "role" : undefined,
      group_id: p.get("scope") || undefined,
      cursor: p.get("cursor") || undefined,
      bundle_cursor: p.get("bundle_cursor") || undefined,
      limit: 100,
      bundle_limit: 200,
    },
    physical,
  );
  const aggregate = useSubgraph(
    source,
    { view: "fabric", group_by: "role", limit: 100, bundle_limit: 200 },
    physical && fabric && !!p.get("scope"),
  );
  const aggregateData =
    (p.get("scope") ? aggregate.data : graph.data) ?? graph.data;
  const graphReady = !!graph.data;
  useEffect(() => {
    const el = canvasRef.current;
    if (!el) return;
    const observer = new ResizeObserver(([entry]) =>
      setColumns(
        Math.max(
          1,
          Math.min(5, Math.floor((entry.contentRect.width - 36) / 212)),
        ),
      ),
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [graphReady, fabric]);
  const previews = useSubgraph(source, { view: "racks", limit: 40 }, !fabric);
  const directory = useSubgraph(
    source,
    {
      view: "assets",
      q: p.get("q") || undefined,
      root_id: p.get("local_root") || source.source.root_id,
      cursor: p.get("directory_cursor") || undefined,
      limit: 12,
    },
    directoryOpen || !!p.get("q") || !!p.get("group"),
  );
  const members = useConnections(
    source,
    {
      member_query_ref: p.get("member") || undefined,
      root_id: p.get("member_root") ?? source.source.root_id,
      cursor: p.get("member_cursor") || undefined,
      limit: memberMode === "bipartite" ? 12 : 24,
    },
    physical && !!p.get("member") && memberMode !== "flow",
  );
  const { nodes, edges } = useMemo(() => {
    const groups = [
      ...(graph.data?.groups ?? []),
      ...(graph.data?.boundary_groups ?? []),
    ];
    const unique = [
      ...new Map(groups.map((g) => [g.group_id, g])).values(),
    ].sort(
      (a, b) =>
        a.label.localeCompare(b.label, undefined, { numeric: true }) ||
        a.group_id.localeCompare(b.group_id),
    );
    const edgeBundles =
      p.get("scope") && p.get("graph_device")
        ? (graph.data?.bundles ?? []).filter((b) =>
            [b.source_group_id, b.target_group_id].includes(
              p.get("graph_device")!,
            ),
          )
        : (aggregateData?.bundles ?? []);
    const selectedBundle = edgeBundles.find(
      (b) => b.bundle_id === p.get("bundle"),
    );
    const hits = directory.data?.nodes ?? [];
    const matchedGroups = unique
      .filter((g) =>
        hits.some(
          (n) =>
            g.ci_id === n.asset.asset_id ||
            (g.kind === "role_group" && g.role === n.asset.device_role) ||
            (n.placement && g.group_id === "hosts:" + n.placement.rack_id),
        ),
      )
      .map((g) => g.group_id);
    const active = selectedBundle
      ? [selectedBundle.source_group_id, selectedBundle.target_group_id]
      : p.get("graph_device") &&
          unique.some((g) => g.group_id === p.get("graph_device"))
        ? [p.get("graph_device")!]
        : p.get("q")
          ? matchedGroups
          : [];
    const roleColumns = networkColumns(unique);
    const roleIndex = (g: S["TopologyGroup"]) => {
      const role = networkColumns([g])[0].role;
      return roleColumns.findIndex((column) => column.role === role);
    };
    const roleTitle = (role: string) =>
      ["spine", "leaf", "host", "unclassified"].includes(role)
        ? t("topo.role_" + role)
        : role;
    const nodes: Node[] = fabric
      ? roleColumns.flatMap(({ groups, role }, i) =>
          groups.length
            ? [
                {
                  id: "role-" + i,
                  type: "roleColumn",
                  position: { x: i * 420, y: 30 },
                  data: {
                    title: roleTitle(role),
                    groups,
                    set,
                    active,
                    collapsedHandles: [
                      ...(aggregateData?.groups ?? []),
                      ...(aggregateData?.boundary_groups ?? []),
                    ].filter(
                      (g) =>
                        roleIndex(g) === i &&
                        !groups.some(
                          (current) => current.group_id === g.group_id,
                        ),
                    ),
                  },
                },
              ]
            : [],
        )
      : unique.map((g, i) => ({
          id: g.group_id,
          type: "engineeringGroup",
          position: {
            x: (i % columns) * 235,
            y: Math.floor(i / columns) * 175,
          },
          data: {
            group: g,
            set,
            fabric: false,
            active:
              active.includes(g.group_id) || p.get("group") === g.group_id,
            preview: previews.data?.rack_summaries?.find(
              (r) => r.rack_id === g.ci_id,
            ),
          },
          draggable: false,
        }));
    const groupMap = new Map(
      [
        ...(aggregateData?.groups ?? []),
        ...(aggregateData?.boundary_groups ?? []),
        ...unique,
      ].map((g) => [g.group_id, g]),
    );
    const edges: Edge[] = edgeBundles
      .filter((b) => !b.internal)
      .map((b) => {
        const isActive =
          selectedBundle?.bundle_id === b.bundle_id ||
          (!selectedBundle &&
            !!p.get("group") &&
            [b.source_group_id, b.target_group_id].includes(p.get("group")!));
        const left = groupMap.get(b.source_group_id),
          right = groupMap.get(b.target_group_id);
        const reverse =
          fabric && left && right && roleIndex(left) > roleIndex(right);
        const a = reverse ? right : left,
          z = reverse ? left : right;
        return {
          id: b.bundle_id,
          source: fabric ? "role-" + roleIndex(a!) : b.source_group_id,
          target: fabric ? "role-" + roleIndex(z!) : b.target_group_id,
          sourceHandle: fabric ? a!.group_id + "-out" : undefined,
          targetHandle: fabric ? z!.group_id + "-in" : undefined,
          label:
            selectedBundle?.bundle_id === b.bundle_id || !p.get("graph_device")
              ? `${b.connection_count}`
              : undefined,
          type: fabric ? "semanticBundle" : "clusterBundle",
          data: {
            lane: semanticLane(b),
            labelAtTarget: z?.kind === "host_group",
          },
          zIndex: isActive ? 20 : 0,
          style: {
            stroke: "var(--primary)",
            strokeWidth: bundleWidth(b.connection_count),
            opacity: isActive ? 1 : selectedBundle ? 0.16 : 0.5,
          },
          labelBgStyle: { fill: "var(--surface)" },
          selected: isActive,
          interactionWidth: 8,
        };
      });
    return { nodes, edges };
  }, [
    graph.data,
    aggregateData,
    previews.data,
    directory.data,
    fabric,
    p,
    set,
    columns,
    t,
  ]);
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className="flex gap-1 rounded-lg border bg-surface p-1"
          role="group"
          aria-label={t("topo.networkEvidenceLayers")}
        >
          {["physical", "logical", "operational"].map((value) => (
            <Button
              key={value}
              size="sm"
              variant={layer === value ? "secondary" : "ghost"}
              aria-pressed={layer === value}
              onClick={() =>
                set({
                  network_layer: value === "physical" ? null : value,
                  member: null,
                  member_cursor: null,
                  bundle: null,
                  selected: null,
                })
              }
            >
              {t("topo.networkLayer_" + value)}
            </Button>
          ))}
        </div>
        {physical && (
          <span className="text-xs text-muted-foreground">
            {t("topo.bundleCountLegend")}
          </span>
        )}
      </div>
      {!physical && (
        <div
          className="flex min-h-80 flex-col items-center justify-center gap-3 rounded-xl border bg-surface px-6 text-center"
          role="status"
        >
          <Layers className="size-7 text-muted-foreground" />
          <h2 className="text-base font-semibold">
            {t("topo.networkLayer_" + layer)}
          </h2>
          <p className="max-w-md text-sm text-muted-foreground">
            {t("topo.networkLayerMissing_" + layer)}
          </p>
        </div>
      )}
      {physical && p.get("scope") && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() =>
            set({
              scope: null,
              graph_device: null,
              group: null,
              local_root: null,
              cursor: null,
              bundle: null,
              member: null,
              member_cursor: null,
            })
          }
        >
          {t("topo.roleOverview")}
        </Button>
      )}
      {physical && <QueryState query={graph} />}
      {physical && graph.data && (
        <div className="topo-surface overflow-hidden">
          <Heading
            title={fabric ? t("topo.physicalStructure") : "Cluster Map"}
            action={
              <div className="flex flex-wrap items-center gap-3">
                <Counts
                  coverage={
                    graph.data.connection_coverage ?? graph.data.coverage
                  }
                />
                {p.get("member") && (
                  <div
                    className="flex gap-1"
                    role="group"
                    aria-label={t("topo.memberPresentation")}
                  >
                    {["flow", "bipartite", "inventory"].map((mode) => (
                      <Button
                        key={mode}
                        size="sm"
                        variant={memberMode === mode ? "secondary" : "ghost"}
                        aria-pressed={memberMode === mode}
                        onClick={() =>
                          set({ bundle_mode: mode, member_cursor: null })
                        }
                      >
                        {t("topo.presentation_" + mode)}
                      </Button>
                    ))}
                  </div>
                )}
              </div>
            }
          />
          <div
            className="h-[min(65vh,680px)] min-h-[420px]"
            data-testid="topology-graph"
            ref={canvasRef}
          >
            {memberMode !== "flow" ? (
              <div className="h-full overflow-auto">
                <QueryState query={members} />
                {members.data &&
                  (memberMode === "bipartite" ? (
                    <>
                      <Bipartite items={members.data.items} set={set} />
                      <Pager
                        more={members.data.has_more}
                        cursor={members.data.next_cursor}
                        set={set}
                        name="member_cursor"
                      />
                    </>
                  ) : (
                    <Members data={members.data} set={set} />
                  ))}
              </div>
            ) : (
              <>
                {!nodes.length && (
                  <p
                    className="p-8 text-sm text-muted-foreground"
                    role="status"
                  >
                    {t("topo.noStructure")}
                  </p>
                )}
                <ReactFlow
                  key={`${source.source.cmdb_revision_id}-${fabric}-${p.get("scope")}-${p.get("cursor")}`}
                  nodes={nodes}
                  edges={edges}
                  nodeTypes={nodeTypes}
                  edgeTypes={edgeTypes}
                  defaultViewport={{
                    x: Number(p.get("network_x") ?? 18),
                    y: Number(p.get("network_y") ?? 12),
                    zoom: Number(p.get("network_zoom") ?? 1),
                  }}
                  onMoveEnd={(_, viewport) =>
                    set({
                      network_x: String(Math.round(viewport.x)),
                      network_y: String(Math.round(viewport.y)),
                      network_zoom: String(viewport.zoom),
                    })
                  }
                  minZoom={0.65}
                  maxZoom={1.6}
                  nodesDraggable={false}
                  nodesConnectable={false}
                  deleteKeyCode={null}
                  onEdgeClick={(_, e) => {
                    const b = [
                      ...(graph.data.bundles ?? []),
                      ...(aggregateData?.bundles ?? []),
                    ].find((b) => b.bundle_id === e.id);
                    if (b)
                      set({
                        bundle: b.bundle_id,
                        bundle_mode: "flow",
                        member: b.member_query_ref,
                        member_root: source.source.root_id ?? null,
                        member_cursor: null,
                        selected: null,
                      });
                  }}
                >
                  <Background gap={24} color="var(--border-strong)" />
                  <Controls showInteractive={false} />
                </ReactFlow>
              </>
            )}
          </div>
          {!!graph.data.bundles?.filter((b) => b.internal).length && (
            <div className="flex flex-wrap gap-2 border-t p-3">
              {graph.data.bundles
                .filter((b) => b.internal)
                .map((b) => (
                  <Button
                    key={b.bundle_id}
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      set({
                        member: b.member_query_ref,
                        member_root: source.source.root_id ?? null,
                        member_cursor: null,
                        bundle: b.bundle_id,
                      })
                    }
                  >
                    {graph.data.groups?.find(
                      (g) => g.group_id === b.source_group_id,
                    )?.label ?? "所选组"}{" "}
                    · 组内 {b.connection_count}
                    {b.media_type !== "unknown" ? " · " + b.media_type : ""}
                  </Button>
                ))}
            </div>
          )}
          <Pager
            more={graph.data.has_more}
            cursor={graph.data.next_cursor}
            set={set}
          />
          <Pager
            more={graph.data.bundle_has_more ?? false}
            cursor={graph.data.bundle_next_cursor ?? null}
            set={set}
            name="bundle_cursor"
          />
        </div>
      )}
      {physical && p.get("group") && <LocalMatrix source={source} set={set} />}
      {physical && (
        <details
          className="topo-surface"
          open={directoryOpen || !!p.get("q") || !!p.get("group")}
          onToggle={(e) => setDirectoryOpen(e.currentTarget.open)}
        >
          <summary className="cursor-pointer px-4 py-3 text-sm font-semibold">
            {t("topo.directory")}
          </summary>
          <Heading
            title={t("topo.directory")}
            action={
              directory.data && <Counts coverage={directory.data.coverage} />
            }
          />
          <QueryState query={directory} />
          <div className="grid gap-2 p-4 sm:grid-cols-2 xl:grid-cols-3">
            {directory.data?.nodes.map((n) => (
              <Button
                key={n.asset.asset_id}
                variant="ghost"
                className="h-auto min-w-0 justify-start border px-3 py-3 text-left"
                onClick={() =>
                  set({
                    selected: n.asset.asset_id,
                    selected_kind: "asset",
                    graph_device: "device:" + n.asset.asset_id,
                  })
                }
              >
                <Server className="size-4 shrink-0 text-primary" />
                <span className="min-w-0">
                  <span className="block truncate">{n.asset.display_name}</span>
                  <span className="block truncate text-xs text-muted-foreground">
                    {n.asset.device_role ?? t("topo.registeredDevices")}
                    {n.asset.model_name ? " · " + n.asset.model_name : ""}
                  </span>
                </span>
              </Button>
            ))}
          </div>
          {directory.data && (
            <Pager
              more={directory.data.has_more}
              cursor={directory.data.next_cursor}
              set={set}
              name="directory_cursor"
            />
          )}
        </details>
      )}
    </div>
  );
}
function LocalMatrix({ source, set }: { source: Source; set: SetView }) {
  const p = source.params;
  const query = useQuery({
    queryKey: [
      ...source.key,
      "local-matrix",
      p.get("group"),
      p.get("local_root"),
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/matrix", {
          params: {
            query: {
              ...source.source,
              root_id: p.get("local_root") || undefined,
              axes: "rack_leaf",
              row_limit: 12,
              column_limit: 16,
            },
          },
          signal,
        }),
      ),
    retry: false,
  });
  return (
    <div className="topo-surface">
      <Heading
        title="局部 Rack × Leaf"
        detail="所选真实位置范围；零记录不代表空闲"
        action={
          <Button
            variant="ghost"
            size="sm"
            onClick={() => set({ group: null, local_root: null })}
          >
            关闭局部
          </Button>
        }
      />
      <QueryState query={query} />
      {query.data && (
        <div className="overflow-auto">
          <table className="topo-matrix">
            <thead>
              <tr>
                <th>Rack / Leaf</th>
                {query.data.columns?.items.map((c) => (
                  <th key={c.id}>{c.label}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {query.data.rows?.items.map((r) => (
                <tr key={r.id}>
                  <th>{r.label}</th>
                  {query.data.cells.filter((c) => c.row_id === r.id).length ===
                    0 && !query.data.columns?.items.length ? (
                    <td>未登记适用Leaf</td>
                  ) : (
                    query.data.columns?.items.map((c) => {
                      const cells = query.data.cells.filter(
                        (x) => x.row_id === r.id && x.column_id === c.id,
                      );
                      return (
                        <td key={c.id}>
                          {cells.length
                            ? cells.map((cell) => (
                                <Button
                                  key={cell.member_query_ref}
                                  variant="ghost"
                                  className="topo-cell has-members"
                                  onClick={() =>
                                    set({
                                      view: "cabling",
                                      axes: "rack_leaf",
                                      root: p.get("local_root"),
                                      row: r.id,
                                      col: c.id,
                                      member: cell.member_query_ref,
                                      member_cursor: null,
                                    })
                                  }
                                >
                                  {cell.connection_count} · {cell.media_type}
                                </Button>
                              ))
                            : "·"}
                        </td>
                      );
                    })
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
function Bipartite({
  items,
  set,
}: {
  items: S["TopologyConnectionMember"][];
  set: SetView;
}) {
  const { t } = useTranslation();
  return (
    <div className="topo-surface">
      <Heading title={t("topo.endpointPairs")} />
      <div className="space-y-2 p-4">
        {items.map((m) => (
          <Button
            key={m.connection.connection_id}
            variant="ghost"
            className="grid h-auto w-full grid-cols-[1fr_80px_1fr] gap-2 py-3"
            onClick={() =>
              set({
                selected: m.connection.connection_id,
                selected_kind: "connection",
              })
            }
          >
            <span className="text-right text-xs">
              {m.asset_a?.display_name}
              <span className="block font-mono text-muted-foreground">
                {m.endpoint_a?.name ?? "?"}
              </span>
            </span>
            <span className="space-y-1 text-center text-xs">
              <span className="block border-t-2 border-primary" />
              <span
                className="block truncate font-mono text-muted-foreground"
                title={m.connection.connection_id}
              >
                {m.connection.connection_id.slice(0, 8)}
              </span>
            </span>
            <span className="text-left text-xs">
              {m.asset_b?.display_name ?? "缺端"}
              <span className="block font-mono text-muted-foreground">
                {m.endpoint_b?.name ?? "?"}
              </span>
            </span>
          </Button>
        ))}
      </div>
    </div>
  );
}
