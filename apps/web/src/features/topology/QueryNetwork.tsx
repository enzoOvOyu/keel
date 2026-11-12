import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  ReactFlow,
  BaseEdge,
  Background,
  Controls,
  Handle,
  Position,
  type EdgeProps,
  type Node,
  type NodeProps,
  type Edge,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { ArrowDownToLine, Layers, Network, Server, X } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Heading, type SetView } from "./shared";
import { Counts, QueryState, MemberTable } from "./QueryShared";
import {
  useSubgraph,
  useConnections,
  type useTopologySource,
  type S,
} from "./query";
import { networkViewModel, networkTierRoute } from "./network-view-model";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import "./network-i18n";

type Source = ReturnType<typeof useTopologySource>;
type ObjectData = {
  group: S["TopologyGroup"];
  active: boolean;
  dim: boolean;
  boundary: boolean;
  asset?: S["TopologyNode"];
  set: SetView;
};
function NetworkObject({ data }: NodeProps<Node<ObjectData>>) {
  const { t } = useTranslation();
  const { group: g, set } = data;
  const device = g.kind === "device" && !!g.ci_id;
  const DeviceIcon =
    data.asset?.asset.asset_type === "server" ? Server : Network;
  return (
    <div
      data-ci-id={g.ci_id ?? undefined}
      data-asset-type={data.asset?.asset.asset_type}
      className={`relative h-16 w-[148px] border bg-surface px-3 py-2 ${device ? "rounded-md" : "rounded-lg border-dashed"} ${data.active ? "border-primary ring-2 ring-primary/20" : "border-border-strong"} ${data.dim ? "opacity-75" : ""}`}
    >
      <Handle
        style={{ opacity: 0 }}
        type="target"
        position={Position.Top}
        id="in"
      />
      <Handle
        style={{ opacity: 0 }}
        type="target"
        position={Position.Right}
        id="return"
      />
      <div className="flex items-center gap-2">
        {device ? (
          <DeviceIcon className="size-4 shrink-0 text-primary" />
        ) : (
          <Layers className="size-4 shrink-0 text-muted-foreground" />
        )}
        <Button
          variant="ghost"
          className="nodrag h-8 min-w-0 flex-1 justify-start px-0 text-left text-xs leading-tight"
          title={g.label}
          onClick={() =>
            device
              ? set({
                  selected: g.ci_id,
                  selected_kind: "asset",
                  graph_device: g.group_id,
                  network_asset: g.ci_id,
                  network_tier: null,
                  bundle_cursor: null,
                  bundle: null,
                  member: null,
                  member_cursor: null,
                })
              : g.expandable
                ? set({
                    scope: g.group_id,
                    cursor: null,
                    bundle_cursor: null,
                    bundle: null,
                    member: null,
                    member_cursor: null,
                    graph_device: null,
                  })
                : undefined
          }
          disabled={!device && !g.expandable}
        >
          <span className="line-clamp-2 whitespace-normal break-all">
            {g.label}
          </span>
        </Button>
      </div>
      <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <span>
          {device
            ? g.role || t("network.unknownRole")
            : t("network.deviceGroup", { count: g.asset_count })}
        </span>
        {g.expandable ? <ArrowDownToLine className="size-3" /> : null}
      </div>
      {data.boundary && (
        <span className="absolute -top-4 right-0 text-xs text-muted-foreground">
          {t("network.boundary")}
        </span>
      )}
      <Handle
        style={{ opacity: 0 }}
        type="source"
        position={Position.Bottom}
        id="out"
      />
      <Handle
        style={{ opacity: 0 }}
        type="source"
        position={Position.Right}
        id="sideout"
      />
    </div>
  );
}
function RoleLabel({
  data,
}: NodeProps<Node<{ title: string; width: number }>>) {
  return (
    <div
      className="border-b border-border-strong pb-2 text-sm font-semibold text-muted-foreground"
      style={{ width: data.width }}
    >
      {data.title}
    </div>
  );
}
function BundleEdge({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  style,
  data,
}: EdgeProps) {
  const path = networkTierRoute(
    sourceX,
    sourceY,
    targetX,
    targetY,
    !!data?.sameColumn,
    Number(data?.lane ?? 0),
  );
  return <BaseEdge id={id} path={path} style={style} interactionWidth={18} />;
}
const nodeTypes = { networkObject: NetworkObject, roleLabel: RoleLabel };
const edgeTypes = { semanticBundle: BundleEdge };

function WindowControls({
  title,
  more,
  next,
  name,
  source,
  set,
}: {
  title: string;
  more: boolean;
  next: string | null;
  name: string;
  source: Source;
  set: SetView;
}) {
  const { t } = useTranslation();
  if (!more && !source.params.get(name)) return null;
  return (
    <div className="flex items-center gap-1">
      <span className="mr-1 text-xs text-muted-foreground">{title}</span>
      <Button
        size="sm"
        variant="ghost"
        disabled={!source.params.get(name)}
        onClick={() => set({ [name]: null })}
      >
        {t("network.reset")}
      </Button>
      <Button
        size="sm"
        variant="outline"
        disabled={!more || !next}
        onClick={() => set({ [name]: next })}
      >
        {t("network.next")}
      </Button>
    </div>
  );
}

export function QueryNetwork({
  source,
  set,
}: {
  source: Source;
  set: SetView;
}) {
  const { t } = useTranslation();
  const p = source.params;
  const layer = p.get("network_layer") ?? "physical";
  const physical = layer === "physical";
  const mode = p.get("member") ? (p.get("bundle_mode") ?? "flow") : "flow";
  const [directoryOpen, setDirectoryOpen] = useState(false);
  const canvasScroll = useRef<HTMLDivElement>(null);
  const inventory = useSubgraph(
    source,
    { view: "assets", limit: 100, cursor: p.get("device_cursor") ?? undefined },
    physical,
  );
  const inventoryNext = useSubgraph(
    source,
    {
      view: "assets",
      limit: 100,
      cursor: inventory.data?.next_cursor ?? undefined,
    },
    physical && !!inventory.data?.has_more,
  );
  const inventoryNodes = useMemo(
    () => [
      ...(inventory.data?.nodes ?? []),
      ...(inventoryNext.data?.nodes ?? []),
    ],
    [inventory.data, inventoryNext.data],
  );
  const defaultDevice = [...inventoryNodes]
    .filter(
      (n) => n.asset.asset_type !== "rack" && n.asset.asset_type !== "cable",
    )
    .sort(
      (a, b) =>
        Number(b.asset.asset_type === "server") -
          Number(a.asset.asset_type === "server") ||
        a.asset.display_name.localeCompare(b.asset.display_name, undefined, {
          numeric: true,
        }),
    )[0];
  const focusAsset = p.get("network_asset") ?? defaultDevice?.asset.ci_id;
  const deviceGraph = useSubgraph(
    source,
    {
      view: "fabric",
      group_by: "device",
      relationship: "all",
      limit: 100,
      bundle_limit: 1,
      cursor: p.get("cursor") ?? undefined,
    },
    physical,
  );
  const graph = useSubgraph(
    source,
    {
      view: "fabric",
      group_by: "device",
      relationship: "all",
      root_id: focusAsset,
      limit: 100,
      bundle_limit: 200,
      bundle_cursor: p.get("bundle_cursor") ?? undefined,
    },
    physical && !!focusAsset,
  );
  const directory = useSubgraph(
    source,
    {
      view: "assets",
      q: p.get("q") || undefined,
      cursor: p.get("directory_cursor") || undefined,
      limit: 12,
    },
    physical && (directoryOpen || !!p.get("q")),
  );
  const members = useConnections(
    source,
    {
      member_query_ref: p.get("member") || undefined,
      root_id: p.get("member_root") ?? source.source.root_id,
      cursor: p.get("member_cursor") || undefined,
      limit: mode === "bipartite" ? 12 : 24,
    },
    physical && !!p.get("member") && mode !== "flow",
  );
  const model = useMemo(
    () =>
      deviceGraph.data
        ? networkViewModel(
            {
              ...deviceGraph.data,
              groups: [
                ...new Map(
                  [
                    ...(deviceGraph.data.groups ?? []),
                    ...(graph.data?.groups ?? []),
                    ...(graph.data?.boundary_groups ?? []),
                  ].map((g) => [g.group_id, g]),
                ).values(),
              ],
              boundary_groups: [],
              bundles: graph.data?.bundles ?? [],
            },
            inventoryNodes,
          )
        : undefined,
    [deviceGraph.data, graph.data, inventoryNodes],
  );
  const restoredFocus = useRef("");
  useEffect(() => {
    if (!model || mode !== "flow") return;
    const signature = [
      source.source.cmdb_revision_id,
      p.get("network_tier"),
      p.get("network_asset"),
    ].join(":");
    if (restoredFocus.current === signature) return;
    const tier = model.columns.find(
      (entry) => entry.role === p.get("network_tier"),
    );
    const asset = model.positioned.find(
      (entry) => entry.group.ci_id === p.get("network_asset"),
    );
    if (tier || asset)
      canvasScroll.current?.scrollTo({
        top: Math.max(0, (tier?.y ?? asset?.position.y ?? 0) - 12),
      });
    restoredFocus.current = signature;
  }, [model, mode, p, source.source.cmdb_revision_id]);
  // Each diagram object is a canonical CI; focus only bounds displayed incident relations.
  const selectedBundle = graph.data?.bundles?.find(
    (b) => b.bundle_id === p.get("bundle"),
  );
  const candidateBundles =
    model?.bundles.filter(
      ({ bundle }) =>
        !p.get("graph_device") ||
        [bundle.source_group_id, bundle.target_group_id].includes(
          p.get("graph_device")!,
        ),
    ) ?? [];
  const inspectedBundle = selectedBundle ?? candidateBundles[0]?.bundle;
  const groupLabel = (id: string) =>
    model?.positioned.find((entry) => entry.group.group_id === id)?.group
      .label ?? t("network.boundary");
  const selectBundle = (b: S["TopologyBundle"]) =>
    set({
      bundle: b.bundle_id,
      member: b.member_query_ref,
      member_root: focusAsset ?? source.source.root_id ?? null,
      member_cursor: null,
      bundle_mode: "flow",
      selected: null,
      graph_device: null,
    });
  const { nodes, edges } = useMemo(() => {
    if (!model) return { nodes: [], edges: [] };
    const active = new Set(
      selectedBundle
        ? [selectedBundle.source_group_id, selectedBundle.target_group_id]
        : model.bundles.flatMap(({ bundle }) => [
            bundle.source_group_id,
            bundle.target_group_id,
          ]),
    );
    const matches = new Set(
      directory.data?.nodes.map((n) => n.asset.asset_id) ?? [],
    );
    const nodes: Node[] = [
      ...model.columns.map((column) => ({
        id: `role-label:${column.role}`,
        type: "roleLabel",
        position: { x: column.x, y: column.y },
        selectable: false,
        data: {
          width: column.width,
          title: column.role.startsWith("server:")
            ? `${t("network.servers")} · ${column.groups.length}`
            : ["spine", "leaf", "host"].includes(column.role)
              ? t(`network.role_${column.role}`)
              : column.role === "unclassified"
                ? t("network.unknownRole")
                : t(`network.role_${column.role}`, {
                    defaultValue: column.role,
                  }),
        },
      })),
      ...model.positioned.map(({ group, position, boundary }) => ({
        id: group.group_id,
        type: "networkObject",
        position,
        data: {
          group,
          asset: inventoryNodes.find((n) => n.asset.ci_id === group.ci_id),
          boundary,
          set,
          active:
            active.has(group.group_id) ||
            (!!p.get("q") && !!group.ci_id && matches.has(group.ci_id)),
          dim: active.size > 0 && !active.has(group.group_id),
        },
      })),
    ];
    const edges: Edge[] = model.bundles.map(
      ({ bundle: b, source: start, target, sameColumn, skippedTier }) => ({
        id: b.bundle_id,
        source: start,
        target,
        sourceHandle: sameColumn ? "sideout" : "out",
        targetHandle: sameColumn ? "return" : "in",
        type: "semanticBundle",
        data: {
          sameColumn,
          skippedTier,
          lane:
            model.bundles.find(
              (entry) => entry.bundle.bundle_id === b.bundle_id,
            )?.lane ?? 0,
        },
        style: {
          opacity:
            selectedBundle && selectedBundle.bundle_id !== b.bundle_id
              ? 0.15
              : 1,
          stroke: "var(--primary)",
          strokeWidth: b.fact_state === "verified" ? 3 : 2,
          strokeDasharray:
            b.fact_state === "planned"
              ? "8 4"
              : b.fact_state === "expected"
                ? "2 5"
                : undefined,
          strokeLinecap: b.fact_state === "expected" ? "round" : "butt",
        },
      }),
    );
    return { nodes, edges };
  }, [model, selectedBundle, directory.data, inventoryNodes, p, set, t]);
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div
          className="flex gap-1"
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
                  bundle: null,
                  member: null,
                  member_cursor: null,
                })
              }
            >
              {t("topo.networkLayer_" + value)}
            </Button>
          ))}
        </div>
        {physical && (
          <span className="text-xs text-muted-foreground">
            {t("network.countLegend")}
          </span>
        )}
      </div>
      {!physical ? (
        <div
          className="topo-surface flex min-h-60 flex-col items-center justify-center gap-3 p-6 text-center"
          role="status"
        >
          <Layers className="size-6 text-muted-foreground" />
          <h2 className="font-semibold">{t("topo.networkLayer_" + layer)}</h2>
          <p className="max-w-xl text-sm text-muted-foreground">
            {t("topo.networkLayerMissing_" + layer)}
          </p>
        </div>
      ) : (
        <>
          <details className="border-l-2 border-warning px-3 text-xs text-muted-foreground">
            <summary className="cursor-pointer font-medium">
              {t("network.attribution")}
            </summary>
            <p className="pt-2">{t("network.attributionDetail")}</p>
          </details>
          <QueryState query={deviceGraph} />
          <QueryState query={inventory} />
          <QueryState query={inventoryNext} />
          <QueryState query={graph} />
          {graph.error && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => void graph.refetch()}
            >
              {t("network.retry")}
            </Button>
          )}
          {graph.data && model && (
            <section className="topo-surface overflow-hidden">
              <Heading
                title={t("network.structure")}
                action={
                  <div className="flex items-center gap-2">
                    <Button
                      size="sm"
                      variant="ghost"
                      aria-expanded={directoryOpen}
                      onClick={() => setDirectoryOpen(!directoryOpen)}
                    >
                      <Server className="size-4" />
                      {t("network.directory")}
                    </Button>
                  </div>
                }
              />
              <div className="flex flex-wrap items-center gap-3 border-b px-4 py-3">
                <span className="text-xs font-medium">
                  {t("network.deviceScope")}
                </span>
                <Select
                  value={focusAsset ?? ""}
                  onValueChange={(id) =>
                    set({
                      network_asset: id,
                      network_tier: null,
                      graph_device: `device:${id}`,
                      bundle: null,
                      member: null,
                      member_cursor: null,
                      bundle_cursor: null,
                      selected: null,
                    })
                  }
                >
                  <SelectTrigger
                    className="w-80 bg-surface"
                    aria-label={t("network.deviceScope")}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {inventoryNodes
                      .filter(
                        (n) =>
                          n.asset.asset_type !== "rack" &&
                          n.asset.asset_type !== "cable",
                      )
                      .sort((a, b) =>
                        a.asset.display_name.localeCompare(
                          b.asset.display_name,
                          undefined,
                          { numeric: true },
                        ),
                      )
                      .map((n) => (
                        <SelectItem key={n.asset.ci_id} value={n.asset.ci_id}>
                          {n.asset.display_name}
                        </SelectItem>
                      ))}
                  </SelectContent>
                </Select>
                <span className="text-xs text-muted-foreground">
                  {t("network.inventoryCount", {
                    servers: inventoryNodes.filter(
                      (n) => n.asset.asset_type === "server",
                    ).length,
                    switches: inventoryNodes.filter(
                      (n) => n.asset.asset_type === "switch",
                    ).length,
                  })}
                </span>
                {((inventory.data?.has_more && !inventoryNext.data) ||
                  inventoryNext.data?.has_more) && (
                  <span className="text-xs text-warning">
                    {t("network.inventoryPartial")}
                  </span>
                )}
              </div>
              <div
                className="flex flex-wrap items-center gap-3 border-b bg-muted/15 px-4 py-3"
                data-testid="semantic-bundle-picker"
              >
                <span className="text-xs font-medium text-muted-foreground">
                  {t("network.inspectBundle")}
                </span>
                <Select
                  value={inspectedBundle?.bundle_id ?? ""}
                  onValueChange={(id) => {
                    const bundle = graph.data.bundles?.find(
                      (b) => b.bundle_id === id,
                    );
                    if (bundle) selectBundle(bundle);
                  }}
                >
                  <SelectTrigger
                    className="min-w-64 max-w-xl flex-1 bg-surface"
                    aria-label={t("network.inspectBundle")}
                  >
                    <SelectValue placeholder={t("network.noStructure")} />
                  </SelectTrigger>
                  <SelectContent>
                    {model.bundles.map(({ bundle: b }) => (
                      <SelectItem key={b.bundle_id} value={b.bundle_id}>
                        {groupLabel(b.source_group_id)} ↔{" "}
                        {groupLabel(b.target_group_id)} · {b.connection_count} ·{" "}
                        {t(`network.${b.fact_state}`)}
                        {b.media_type !== "unknown" ? ` · ${b.media_type}` : ""}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {inspectedBundle && (
                  <>
                    <span className="rounded-md border bg-surface px-2 py-1 text-xs">
                      {t(`network.${inspectedBundle.fact_state}`)} ·{" "}
                      <strong className="font-mono">
                        {inspectedBundle.connection_count}
                      </strong>{" "}
                      {t("network.records")}
                    </span>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        selectBundle(inspectedBundle);
                        set({
                          bundle_mode: "bipartite",
                          bundle: inspectedBundle.bundle_id,
                          member: inspectedBundle.member_query_ref,
                          member_root:
                            focusAsset ?? source.source.root_id ?? null,
                          member_cursor: null,
                          selected: null,
                        });
                      }}
                    >
                      {t("network.inspectPairs")}
                    </Button>
                  </>
                )}
              </div>
              {p.get("member") && (
                <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-muted/20 px-4 py-2">
                  <div className="text-xs">
                    <span className="font-medium">
                      {selectedBundle
                        ? t("network.selection", {
                            count: selectedBundle.connection_count,
                            cables: selectedBundle.cable_count,
                          })
                        : t("network.selectionFallback")}
                    </span>
                    {selectedBundle && (
                      <span className="ml-2 text-muted-foreground">
                        {t(`network.${selectedBundle.fact_state}`)} ·{" "}
                        {selectedBundle.media_type !== "unknown"
                          ? selectedBundle.media_type
                          : ""}
                        {selectedBundle.technology &&
                        selectedBundle.technology !== "unknown"
                          ? ` · ${selectedBundle.technology}`
                          : ""}
                      </span>
                    )}
                  </div>
                  <div
                    className="flex flex-wrap gap-1"
                    role="group"
                    aria-label={t("topo.memberPresentation")}
                  >
                    {["flow", "local", "bipartite", "inventory"].map(
                      (value) => (
                        <Button
                          key={value}
                          size="sm"
                          variant={mode === value ? "secondary" : "ghost"}
                          aria-pressed={mode === value}
                          onClick={() =>
                            set({ bundle_mode: value, member_cursor: null })
                          }
                        >
                          {t(`network.${value}`)}
                        </Button>
                      ),
                    )}
                    <Button
                      size="icon-sm"
                      variant="ghost"
                      aria-label={t("network.clear")}
                      onClick={() =>
                        set({
                          bundle: null,
                          member: null,
                          member_cursor: null,
                          bundle_mode: null,
                        })
                      }
                    >
                      <X className="size-4" />
                    </Button>
                  </div>
                </div>
              )}
              {mode === "flow" && (
                <div
                  className="flex flex-wrap gap-2 border-b px-4 py-2"
                  aria-label={t("network.roleIndex")}
                >
                  {model.columns.map((tier) => (
                    <Button
                      key={tier.role}
                      size="sm"
                      variant="ghost"
                      className="h-7 text-xs"
                      onClick={() => set({ network_tier: tier.role })}
                    >
                      {tier.role.startsWith("server:")
                        ? t("network.servers")
                        : t(`network.role_${tier.role}`, {
                            defaultValue: tier.role,
                          })}{" "}
                      <span className="font-mono text-muted-foreground">
                        {tier.groups.length}
                      </span>
                    </Button>
                  ))}
                </div>
              )}
              <div
                ref={canvasScroll}
                className="h-[min(65vh,680px)] min-h-[400px] overflow-auto"
                data-testid="topology-graph"
              >
                {mode === "flow" ? (
                  <>
                    {!model.positioned.length && (
                      <p
                        role="status"
                        className="p-6 text-sm text-muted-foreground"
                      >
                        {t("network.noStructure")}
                      </p>
                    )}
                    <ReactFlow
                      key={`${source.source.cmdb_revision_id}-${p.get("scope")}-${p.get("cursor")}`}
                      nodes={nodes}
                      edges={edges}
                      style={{ width: 1140, height: model.height }}
                      panOnDrag={false}
                      zoomOnScroll={false}
                      zoomOnPinch={false}
                      preventScrolling={false}
                      nodeTypes={nodeTypes}
                      edgeTypes={edgeTypes}
                      defaultViewport={{
                        x: 0,
                        y: 0,
                        zoom: 1,
                      }}
                      onMoveEnd={(event, v) =>
                        event &&
                        set({
                          network_flow_x: String(Math.round(v.x)),
                          network_flow_y: String(Math.round(v.y)),
                          network_flow_zoom: String(v.zoom),
                        })
                      }
                      minZoom={1}
                      maxZoom={1}
                      nodesDraggable={false}
                      nodesConnectable={false}
                      deleteKeyCode={null}
                      onEdgeClick={(_, e) => {
                        const b = (graph.data.bundles ?? []).find(
                          (b) => b.bundle_id === e.id,
                        );
                        if (b) selectBundle(b);
                      }}
                    >
                      <Background gap={24} color="var(--border)" />
                    </ReactFlow>
                  </>
                ) : (
                  <div className="h-full overflow-auto">
                    <QueryState query={members} />
                    {members.error && (
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => void members.refetch()}
                      >
                        {t("network.retry")}
                      </Button>
                    )}
                    {members.data && (
                      <>
                        {mode === "inventory" ? (
                          <MemberTable items={members.data.items} set={set} />
                        ) : mode === "local" ? (
                          <MemberLinks items={members.data.items} set={set} />
                        ) : (
                          <EndpointPairs items={members.data.items} set={set} />
                        )}
                        {!members.data.items.length && (
                          <p className="p-6 text-sm text-muted-foreground">
                            {t("network.memberEmpty")}
                          </p>
                        )}
                      </>
                    )}
                  </div>
                )}
              </div>
              <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs">
                {mode === "flow" ? (
                  <>
                    <div className="flex flex-wrap gap-3 text-muted-foreground">
                      <span>
                        {t("network.visible", {
                          count: model.positioned.length,
                          bundles: model.bundles.length,
                        })}
                      </span>
                      <Counts
                        coverage={
                          graph.data.connection_coverage ?? graph.data.coverage
                        }
                      />
                    </div>
                    <div className="flex flex-wrap gap-3">
                      <WindowControls
                        title={t("network.groupWindow")}
                        more={deviceGraph.data?.has_more ?? false}
                        next={deviceGraph.data?.next_cursor ?? null}
                        name="cursor"
                        source={source}
                        set={set}
                      />
                      <WindowControls
                        title={t("network.bundleWindow")}
                        more={graph.data.bundle_has_more ?? false}
                        next={graph.data.bundle_next_cursor ?? null}
                        name="bundle_cursor"
                        source={source}
                        set={set}
                      />
                    </div>
                  </>
                ) : (
                  members.data && (
                    <>
                      <span className="text-muted-foreground">
                        {t("network.currentPage", {
                          count: members.data.items.length,
                          total:
                            selectedBundle?.connection_count ??
                            members.data.coverage.total,
                        })}
                      </span>
                      <WindowControls
                        title={t("network.memberWindow")}
                        more={members.data.has_more}
                        next={members.data.next_cursor}
                        name="member_cursor"
                        source={source}
                        set={set}
                      />
                    </>
                  )
                )}
              </div>
              {mode === "flow" &&
                (model.internal.length > 0 || model.unresolved > 0) && (
                  <div className="flex flex-wrap gap-2 border-t px-4 py-2">
                    {model.internal.map((b) => (
                      <Button
                        key={b.bundle_id}
                        size="sm"
                        variant={
                          b.bundle_id === selectedBundle?.bundle_id
                            ? "secondary"
                            : "ghost"
                        }
                        onClick={() => selectBundle(b)}
                      >
                        {
                          (graph.data.groups ?? []).find(
                            (g) => g.group_id === b.source_group_id,
                          )?.label
                        }{" "}
                        ·{" "}
                        {t("network.internal", {
                          count: b.connection_count,
                          media: b.media_type,
                        })}
                      </Button>
                    ))}
                    {model.unresolved > 0 && (
                      <span role="status" className="text-xs text-warning">
                        {t("network.unresolved", { count: model.unresolved })}
                      </span>
                    )}
                  </div>
                )}
              {mode === "flow" && (
                <details className="border-t px-4 py-2">
                  <summary className="cursor-pointer text-xs text-muted-foreground">
                    {t("network.bundleDirectory")}
                  </summary>
                  <div
                    className="flex max-h-44 flex-wrap gap-1 overflow-auto pt-2"
                    aria-label={t("topo.members")}
                  >
                    {(graph.data.bundles ?? [])
                      .filter((b) => !b.internal)
                      .map((b) => (
                        <Button
                          key={b.bundle_id}
                          size="sm"
                          variant={
                            b.bundle_id === selectedBundle?.bundle_id
                              ? "secondary"
                              : "ghost"
                          }
                          className="h-7 text-xs"
                          onClick={() => selectBundle(b)}
                          title={`${b.connection_count} Connection / ${b.cable_count} Cable`}
                        >
                          {[
                            ...(graph.data.groups ?? []),
                            ...(graph.data.boundary_groups ?? []),
                          ].find((g) => g.group_id === b.source_group_id)
                            ?.label ?? t("network.boundary")}{" "}
                          ↔{" "}
                          {[
                            ...(graph.data.groups ?? []),
                            ...(graph.data.boundary_groups ?? []),
                          ].find((g) => g.group_id === b.target_group_id)
                            ?.label ?? t("network.boundary")}{" "}
                          · {b.connection_count} · {b.media_type}
                        </Button>
                      ))}
                  </div>
                </details>
              )}
            </section>
          )}
          {(directoryOpen || p.get("q")) && (
            <section className="topo-surface">
              <Heading
                title={t("network.directory")}
                detail={t("network.searchHint")}
                action={
                  directory.data && (
                    <Counts coverage={directory.data.coverage} />
                  )
                }
              />
              <QueryState query={directory} />
              <div className="grid gap-x-4 px-4 sm:grid-cols-2">
                {directory.data?.nodes.map((n) => (
                  <Button
                    key={n.asset.asset_id}
                    variant="ghost"
                    className="justify-start border-b px-0 text-left"
                    onClick={() =>
                      set({
                        selected: n.asset.asset_id,
                        selected_kind: "asset",
                        graph_device: `device:${n.asset.asset_id}`,
                        network_asset: n.asset.asset_id,
                        network_tier: null,
                        bundle: null,
                        member: null,
                        bundle_cursor: null,
                      })
                    }
                  >
                    <Server className="size-4 shrink-0" />
                    <span className="min-w-0 flex-1 truncate">
                      {n.asset.display_name}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {n.asset.device_role ?? t("network.unknownRole")}
                    </span>
                  </Button>
                ))}
              </div>
              {directory.data && (
                <div className="flex justify-end p-2">
                  <WindowControls
                    title={t("network.groupWindow")}
                    more={directory.data.has_more}
                    next={directory.data.next_cursor}
                    name="directory_cursor"
                    source={source}
                    set={set}
                  />
                </div>
              )}
            </section>
          )}
        </>
      )}
    </div>
  );
}

function Endpoint({
  member,
  side,
  set,
}: {
  member: S["TopologyConnectionMember"];
  side: "a" | "b";
  set: SetView;
}) {
  const { t } = useTranslation();
  const asset = member[`asset_${side}`],
    port = member[`endpoint_${side}`];
  return (
    <div className={`min-w-0 ${side === "a" ? "text-right" : "text-left"}`}>
      <Button
        variant="link"
        className="h-auto max-w-full truncate p-0 text-sm"
        disabled={!asset}
        onClick={() =>
          set({ selected: asset!.asset_id, selected_kind: "asset" })
        }
      >
        {asset?.display_name ?? t("network.unknownEndpoint")}
      </Button>
      <div>
        <Button
          variant="ghost"
          className="h-auto max-w-full truncate px-0 text-xs text-muted-foreground"
          disabled={!port}
          onClick={() =>
            set({ selected: port!.port_id, selected_kind: "port" })
          }
        >
          {port?.name ?? t("network.unknownEndpoint")}
        </Button>
      </div>
    </div>
  );
}
function EndpointPairs({
  items,
  set,
}: {
  items: S["TopologyConnectionMember"][];
  set: SetView;
}) {
  const { t } = useTranslation();
  return (
    <div className="px-4 py-3">
      <p className="mb-2 text-xs text-muted-foreground">
        {t("network.pairLegend")}
      </p>
      <div className="grid grid-cols-[minmax(0,1fr)_140px_minmax(0,1fr)] gap-x-4 border-b pb-2 text-xs font-medium">
        <span className="text-right">A</span>
        <span className="text-center">Connection</span>
        <span>B</span>
      </div>
      {items.map((m) => (
        <div
          key={m.connection.connection_id}
          className="grid grid-cols-[minmax(0,1fr)_140px_minmax(0,1fr)] items-center gap-x-4 border-b py-2"
        >
          <Endpoint member={m} side="a" set={set} />
          <Button
            variant="ghost"
            className="h-auto flex-col gap-1 px-1"
            title={m.connection.connection_id}
            onClick={() =>
              set({
                selected: m.connection.connection_id,
                selected_kind: "connection",
              })
            }
          >
            <span
              className={`block w-full border-t-2 ${m.integrity === "complete" ? "border-primary" : "border-warning border-dashed"}`}
            />
            <span className="text-xs text-muted-foreground">
              {t(`network.${m.connection.fact_state}`)} ·{" "}
              {m.cable?.media_type && m.cable.media_type !== "unknown"
                ? m.cable.media_type
                : t("network.missing")}
            </span>
          </Button>
          <Endpoint member={m} side="b" set={set} />
        </div>
      ))}
    </div>
  );
}

type EndpointData = {
  name: string;
  portName: string;
  assetId: string | null;
  portId: string | null;
  side: "a" | "b";
  set: SetView;
};
function EndpointNode({ data }: NodeProps<Node<EndpointData>>) {
  const { t } = useTranslation();
  return (
    <div className="w-52 rounded-md border bg-surface px-3 py-2">
      <Handle
        type={data.side === "a" ? "source" : "target"}
        position={data.side === "a" ? Position.Right : Position.Left}
      />
      <Button
        variant="link"
        className="h-auto max-w-full truncate p-0"
        disabled={!data.assetId}
        onClick={() =>
          data.set({ selected: data.assetId, selected_kind: "asset" })
        }
      >
        {data.name}
      </Button>
      <div>
        <Button
          variant="ghost"
          className="h-auto max-w-full truncate px-0 text-xs text-muted-foreground"
          disabled={!data.portId}
          onClick={() =>
            data.set({ selected: data.portId, selected_kind: "port" })
          }
        >
          {data.portName || t("network.unknownEndpoint")}
        </Button>
      </div>
    </div>
  );
}
const memberNodeTypes = { endpoint: EndpointNode };
function MemberLinks({
  items,
  set,
}: {
  items: S["TopologyConnectionMember"][];
  set: SetView;
}) {
  const { t } = useTranslation();
  const nodes: Node[] = [];

  const endpointId = (m: S["TopologyConnectionMember"], side: "a" | "b") =>
    `${side}:${m.connection.connection_id}:${m[`endpoint_${side}`]?.port_id ?? "missing"}`;
  for (const [row, m] of items.entries())
    for (const side of ["a", "b"] as const) {
      const id = endpointId(m, side);
      const asset = m[`asset_${side}`],
        port = m[`endpoint_${side}`];
      nodes.push({
        id,
        type: "endpoint",
        position: { x: side === "a" ? 0 : 560, y: row * 88 },
        data: {
          name: asset?.display_name ?? t("network.unknownEndpoint"),
          portName: port?.name ?? "",
          assetId: asset?.asset_id ?? null,
          portId: port?.port_id ?? null,
          side,
          set,
        },
      });
    }
  const edges: Edge[] = items.map((m) => ({
    id: m.connection.connection_id,
    source: endpointId(m, "a"),
    target: endpointId(m, "b"),
    type: "straight",
    style: {
      stroke: m.integrity === "complete" ? "var(--primary)" : "var(--warning)",
      strokeDasharray:
        m.integrity !== "complete" || m.connection.fact_state === "planned"
          ? "8 4"
          : m.connection.fact_state === "expected"
            ? "2 5"
            : undefined,
    },
    label: t(`network.${m.connection.fact_state}`),
    labelStyle: { fontSize: 12 },
    labelBgStyle: { fill: "var(--surface)" },
  }));
  return (
    <div className="h-full">
      <p className="px-4 py-2 text-xs text-muted-foreground">
        {t("network.pairLegend")}
      </p>
      <div className="h-[calc(100%-36px)]">
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={memberNodeTypes}
          defaultViewport={{ x: 20, y: 20, zoom: 1 }}
          nodesDraggable={false}
          nodesConnectable={false}
          deleteKeyCode={null}
          minZoom={0.85}
          onEdgeClick={(_, e) =>
            set({ selected: e.id, selected_kind: "connection" })
          }
        >
          <Background gap={24} color="var(--border)" />
          <Controls showInteractive={false} />
        </ReactFlow>
      </div>
    </div>
  );
}
