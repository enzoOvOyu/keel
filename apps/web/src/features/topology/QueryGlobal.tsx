import "./global-i18n";
import { RackMapNode } from "./RackMap";
import { useEffect, useMemo, useRef } from "react";
import { useTranslation } from "react-i18next";
import {
  ReactFlow,
  useUpdateNodeInternals,
  Background,
  Controls,
  Handle,
  Position,
  BaseEdge,
  type EdgeProps,
  type Node,
  type NodeProps,
  type Edge,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import {
  Layers,
  Network,
  Server,
  Box,
  Search,
  ChevronRight,
  ArrowUpRight,
  X,
  List,
  Maximize2,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { QueryState, Counts, Pager, Members } from "./QueryShared";
import {
  useSubgraph,
  useConnections,
  useTopologyMatrix,
  type useTopologySource,
  type S,
} from "./query";
import {
  locationClusters,
  compoundLocationLayout,
  type LocationCluster,
} from "./global-structure";
import type { SetView } from "./shared";

type Source = ReturnType<typeof useTopologySource>;
type ClusterData = {
  cluster: LocationCluster;
  source: Source;
  set: SetView;
  width: number;
  height: number;
  summaries: S["TopologyRackSummary"][];
};
const deviceIcon = (type: string) =>
  type === "server" ? Server : type === "switch" ? Network : Box;

function WindowControl({
  name,
  label,
  window,
  source,
  set,
}: {
  name: string;
  label: string;
  window?: S["TopologyAxisWindow"];
  source: Source;
  set: SetView;
}) {
  const { t } = useTranslation();
  if (!window?.has_more && !source.params.get(name)) return null;
  return (
    <div className="flex items-center gap-1 text-xs">
      <span className="text-muted-foreground">{label}</span>
      {source.params.get(name) && (
        <Button
          variant="ghost"
          size="sm"
          className="h-7 px-2"
          onClick={() =>
            set({ [name]: null, member: null, member_cursor: null })
          }
        >
          {t("topo.reset")}
        </Button>
      )}
      <Button
        variant="ghost"
        size="sm"
        className="h-7 px-2"
        disabled={!window?.has_more}
        onClick={() =>
          set({
            [name]: window?.next_cursor ?? null,
            member: null,
            member_cursor: null,
          })
        }
      >
        {t("topo.next")}
      </Button>
    </div>
  );
}

function ClusterNode({ data, id }: NodeProps<Node<ClusterData>>) {
  const { t } = useTranslation();
  const { cluster: c, source, set, width, height, summaries } = data;
  const p = source.params;
  const updateNode = useUpdateNodeInternals();
  const focusedRack = c.racks.find(
    (rack) => rack.ci_id === p.get("global_focus"),
  );
  const focus =
    focusedRack?.ci_id ?? (p.get("global_focus") === c.ciId ? c.ciId : null);
  useEffect(() => {
    updateNode(id);
  }, [focus, id, c.racks, updateNode]);
  const rowKey = `global_rows_${c.id}`,
    colKey = `global_columns_${c.id}`;
  const matrix = useTopologyMatrix(
    source,
    {
      axes: focus ? "server_leaf" : "rack_leaf",
      root_id: focus ?? c.ciId ?? source.source.root_id,
      row_limit: 12,
      column_limit: width > 700 ? 6 : 4,
      row_cursor: p.get(rowKey) ?? undefined,
      column_cursor: p.get(colKey) ?? undefined,
    },
    !c.unplaced && p.get("global_mode") === "matrix",
  );
  const directory = useSubgraph(
    source,
    {
      view: "assets",
      root_id: focus ?? source.source.root_id,
      limit: 12,
      cursor: p.get("global_directory_cursor") ?? undefined,
    },
    !!focus && p.get("global_directory") === "1",
  );
  const unplaced = useSubgraph(
    source,
    {
      view: "hierarchy",
      group_id: "unplaced",
      limit: 12,
      cursor: p.get("global_unplaced_cursor") ?? undefined,
    },
    c.unplaced && p.get("global_directory") === c.id,
  );
  const rowMap = new Map(matrix.data?.rows?.items.map((row) => [row.id, row]));
  const columns = matrix.data?.columns?.items ?? [];
  const rows = focus
    ? (matrix.data?.rows?.items ?? [])
    : c.racks
        .filter((rack) => rack.ci_id)
        .map((rack) => ({
          id: rack.ci_id!,
          label: rack.label,
          kind: "rack" as const,
          role: rack.role,
        }));
  const cells = new Map<string, S["TopologyMatrixCell"][]>();
  for (const cell of matrix.data?.cells ?? []) {
    const key = cell.row_id + "|" + cell.column_id;
    cells.set(key, [...(cells.get(key) ?? []), cell]);
  }
  const title = c.unplaced
    ? t("globalTopo.unplaced")
    : c.upperUnknown
      ? t("globalTopo.rackOrganization")
      : c.label;
  const select = (cell: S["TopologyMatrixCell"]) =>
    set({
      member: cell.member_query_ref,
      member_root: focus ?? c.ciId ?? source.source.root_id ?? null,
      row: cell.row_id,
      col: cell.column_id,
      member_cursor: null,
      selected: null,
      selected_kind: null,
      bundle: null,
      global_cluster: c.id,
    });
  return (
    <section
      className="relative overflow-hidden rounded-lg border border-border-strong bg-surface shadow-sm"
      style={{
        width,
        height:
          c.unplaced && p.get("global_directory") === c.id
            ? 330
            : focus && matrix.data
              ? 200 +
                Math.max(1, rows.length) * 36 +
                (p.get("global_directory") === "1" ? 200 : 0)
              : height,
      }}
      aria-label={title}
      data-location-cluster={c.id}
    >
      {c.racks
        .filter((rack) => !focus || rack.ci_id === focus || focus === c.ciId)
        .flatMap((rack, index) => [
          <Handle
            key={rack.group_id + ":in"}
            type="target"
            position={Position.Right}
            id={rack.group_id + ":in"}
            style={{
              top: focus ? 76 : 144 + index * 36,
              background: "var(--primary)",
              opacity: 0.5,
            }}
          />,
          <Handle
            key={rack.group_id + ":left"}
            type="target"
            position={Position.Left}
            id={rack.group_id + ":left"}
            style={{
              top: focus ? 76 : 144 + index * 36,
              background: "var(--primary)",
              opacity: 0.5,
            }}
          />,
          <Handle
            key={rack.group_id + ":out"}
            type="source"
            position={Position.Right}
            id={rack.group_id + ":out"}
            style={{
              top: focus ? 76 : 144 + index * 36,
              background: "var(--primary)",
              opacity: 0.5,
            }}
          />,
        ])}
      <header className="flex h-14 items-center justify-between gap-3 border-b bg-muted/25 px-4">
        <div className="min-w-0">
          {!!c.ancestors.length && (
            <p className="truncate text-xs text-muted-foreground">
              {c.ancestors.map((a) => a.label).join(" / ")}
            </p>
          )}
          <h2 className="flex items-center gap-2 text-sm font-semibold">
            <Layers className="size-4 text-primary" />
            {title}
          </h2>
        </div>
        {!c.unplaced && (
          <div className="flex items-center gap-1">
            {focus && (
              <Button
                variant="ghost"
                size="sm"
                className="nodrag h-8"
                onClick={() =>
                  set({
                    global_focus: null,
                    global_mode: null,
                    global_directory: null,
                    member: null,
                    selected: null,
                    [rowKey]: null,
                    [colKey]: null,
                  })
                }
              >
                {t("globalTopo.overview")}
              </Button>
            )}
            {c.ciId && !focus && (
              <Button
                variant="ghost"
                size="sm"
                className="nodrag h-8"
                onClick={() =>
                  set({
                    global_focus: c.ciId,
                    global_cluster: c.id,
                    member: null,
                    [rowKey]: null,
                    [colKey]: null,
                  })
                }
              >
                <Maximize2 className="size-3" />
                {t("globalTopo.local")}
              </Button>
            )}
          </div>
        )}
      </header>
      {c.unplaced ? (
        <div className="nodrag space-y-3 p-4">
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              set({
                global_directory:
                  p.get("global_directory") === c.id ? null : c.id,
              })
            }
          >
            <List className="size-4" />
            {t("globalTopo.assets")}
          </Button>
          {p.get("global_directory") === c.id && (
            <>
              <QueryState query={unplaced} />
              <div className="flex max-h-28 flex-wrap gap-2 overflow-auto">
                {unplaced.data?.groups
                  ?.filter((g) => g.ci_id && g.kind === "device")
                  .map((g) => (
                    <Button
                      key={g.group_id}
                      size="sm"
                      variant="ghost"
                      onClick={() =>
                        set({ selected: g.ci_id, selected_kind: "asset" })
                      }
                    >
                      {g.label}
                    </Button>
                  ))}
              </div>
              <Pager
                more={unplaced.data?.has_more ?? false}
                cursor={unplaced.data?.next_cursor ?? null}
                name="global_unplaced_cursor"
                set={set}
              />
            </>
          )}
        </div>
      ) : (
        <>
          <div className="flex h-9 items-center justify-between gap-3 border-b px-4 text-xs">
            <span className="font-medium">
              {t(focus ? "globalTopo.serverLeaf" : "globalTopo.rackLeaf")}
              {focusedRack ? " · " + focusedRack.label : ""}
            </span>
            <span className="text-muted-foreground">
              {t("globalTopo.noRecords")}
            </span>
          </div>
          <div
            className="nodrag nowheel overflow-auto"
            style={{ maxHeight: height - 174 }}
          >
            {matrix.error && <QueryState query={matrix} />}
            {matrix.isPending && (
              <div className="h-1 animate-pulse bg-primary/20" />
            )}
            <table
              className="w-full border-separate border-spacing-0 text-xs"
              style={{
                tableLayout: "fixed",
                minWidth: 300 + Math.max(1, columns.length) * 100,
              }}
              aria-label={t(
                focus ? "globalTopo.serverLeaf" : "globalTopo.rackLeaf",
              )}
            >
              <thead className="sticky top-0 z-20 bg-surface">
                <tr>
                  <th
                    className="sticky left-0 z-30 border-b border-r bg-surface px-3 py-2 text-left font-medium"
                    style={{ width: 300 }}
                  >
                    {t(focus ? "globalTopo.server" : "globalTopo.rack")}
                  </th>
                  {columns.map((column) => (
                    <th
                      key={column.id}
                      className="border-b bg-surface px-1 py-2 text-center font-medium"
                      style={{ width: 100 }}
                    >
                      <Button
                        variant="ghost"
                        size="sm"
                        className="h-auto max-w-28 truncate p-0 font-mono text-xs"
                        title={column.label}
                        onClick={() =>
                          set({ selected: column.id, selected_kind: "asset" })
                        }
                      >
                        <span className="block w-20 truncate">
                          {column.label.split("-").length > 2
                            ? column.label.split("-").at(-3) +
                              "/" +
                              column.label.split("-").at(-1)
                            : column.label}
                        </span>
                      </Button>
                    </th>
                  ))}
                  {!columns.length && (
                    <th className="min-w-64 border-b px-4 py-2 text-left font-normal text-muted-foreground">
                      {matrix.isPending ? "…" : t("globalTopo.noLeaf")}
                    </th>
                  )}
                </tr>
              </thead>
              <tbody>
                {rows.map((row) => {
                  const summary = summaries.find((s) => s.rack_id === row.id);
                  const preview = summary?.placement_preview ?? [];
                  return (
                    <tr
                      key={row.id}
                      data-location-rack={focus ? undefined : row.id}
                    >
                      <th className="sticky left-0 z-10 h-9 border-b border-r bg-surface px-3 py-1 text-left font-normal">
                        <div className="flex items-center gap-2">
                          <Button
                            variant="ghost"
                            size="sm"
                            className="h-7 max-w-52 justify-start truncate p-0 font-medium"
                            title={row.label}
                            onClick={() =>
                              focus
                                ? set({
                                    selected: row.id,
                                    selected_kind: "asset",
                                  })
                                : set({
                                    global_focus: row.id,
                                    global_cluster: c.id,
                                    global_directory: null,
                                    member: null,
                                    selected: null,
                                    [rowKey]: null,
                                    [colKey]: null,
                                  })
                            }
                          >
                            {focus ? (
                              <Server className="size-3.5 text-primary" />
                            ) : (
                              <Layers className="size-3.5 text-muted-foreground" />
                            )}
                            {row.label}
                          </Button>
                          {!focus && (
                            <div className="flex items-center gap-1">
                              {preview.slice(0, 12).map((asset) => {
                                const Icon = deviceIcon(asset.asset_type);
                                return (
                                  <Button
                                    key={asset.asset_id}
                                    variant={
                                      p.get("selected") === asset.asset_id
                                        ? "secondary"
                                        : "ghost"
                                    }
                                    size="icon-sm"
                                    className="size-6 rounded-sm border border-border/60 p-1 text-primary"
                                    aria-label={asset.display_name}
                                    title={`${asset.display_name} · U${asset.u_start}`}
                                    onClick={() =>
                                      set({
                                        selected: asset.asset_id,
                                        selected_kind: "asset",
                                        global_cluster: c.id,
                                        rack: row.id,
                                      })
                                    }
                                  >
                                    <Icon className="size-3.5" />
                                  </Button>
                                );
                              })}
                              {summary &&
                                summary.device_count > preview.length && (
                                  <span className="text-muted-foreground">
                                    +{summary.device_count - preview.length}
                                  </span>
                                )}
                            </div>
                          )}
                        </div>
                      </th>
                      {columns.map((column) => {
                        const members =
                          cells.get(row.id + "|" + column.id) ?? [];
                        return (
                          <td
                            key={column.id}
                            className={
                              "h-9 border-b px-2 py-1 text-center " +
                              (p.get("row") === row.id &&
                              p.get("col") === column.id
                                ? "bg-primary/10"
                                : "")
                            }
                          >
                            {members.length ? (
                              <div className="flex justify-center gap-1">
                                {members.map((cell) => (
                                  <Button
                                    key={cell.member_query_ref}
                                    size="sm"
                                    variant={
                                      p.get("member") === cell.member_query_ref
                                        ? "secondary"
                                        : "ghost"
                                    }
                                    className="h-7 min-w-7 bg-primary/5 px-2 font-mono text-xs text-primary"
                                    aria-label={`${row.label} ↔ ${column.label} · ${cell.connection_count} ${t("globalTopo.connections")} · ${cell.media_type}`}
                                    title={`${cell.connection_count} ${t("globalTopo.connections")} / ${cell.cable_count ?? "?"} ${t("globalTopo.cables")} · ${cell.media_type}`}
                                    onClick={() => select(cell)}
                                  >
                                    {cell.connection_count}
                                  </Button>
                                ))}
                              </div>
                            ) : (
                              <span
                                className="text-muted-foreground"
                                title={
                                  rowMap.has(row.id)
                                    ? t("globalTopo.noRecords")
                                    : t("globalTopo.deferred")
                                }
                              >
                                {rowMap.has(row.id) &&
                                matrix.data?.window_complete
                                  ? "·"
                                  : "—"}
                              </span>
                            )}
                          </td>
                        );
                      })}
                      {!columns.length && (
                        <td className="border-b px-4 text-muted-foreground">
                          —
                        </td>
                      )}
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          <div className="nodrag flex min-h-9 flex-wrap items-center justify-between gap-2 border-t px-3 py-1 text-xs text-muted-foreground">
            <span>
              {matrix.data
                ? `${matrix.data.rows?.items.length ?? 0}/${matrix.data.rows?.total ?? "?"} × ${columns.length}/${matrix.data.columns?.total ?? "?"}`
                : "…"}
              {matrix.data?.coverage.excluded
                ? ` · ${t("globalTopo.excluded")} ${matrix.data.coverage.excluded}`
                : ""}
            </span>
            <div className="flex gap-2">
              <WindowControl
                name={rowKey}
                label={t("globalTopo.rowWindow")}
                window={matrix.data?.rows}
                source={source}
                set={set}
              />
              <WindowControl
                name={colKey}
                label={t("globalTopo.columnWindow")}
                window={matrix.data?.columns}
                source={source}
                set={set}
              />
            </div>
          </div>
          {focus && (
            <div className="nodrag border-t px-3 py-2">
              <Button
                variant="ghost"
                size="sm"
                className="h-7"
                onClick={() =>
                  set({
                    global_directory:
                      p.get("global_directory") === "1" ? null : "1",
                  })
                }
              >
                <List className="size-3" />
                {t("globalTopo.assets")}
              </Button>
              {p.get("global_directory") === "1" && (
                <>
                  <QueryState query={directory} />
                  <div className="mt-2 flex max-h-28 flex-wrap gap-2 overflow-auto">
                    {directory.data?.nodes
                      .filter((n) => n.asset.asset_type !== "rack")
                      .map((n) => (
                        <Button
                          key={n.asset.ci_id}
                          variant="outline"
                          size="sm"
                          onClick={() =>
                            set({
                              selected: n.asset.ci_id,
                              selected_kind: "asset",
                            })
                          }
                        >
                          {n.asset.display_name}
                        </Button>
                      ))}
                  </div>
                  <Pager
                    more={directory.data?.has_more ?? false}
                    cursor={directory.data?.next_cursor ?? null}
                    name="global_directory_cursor"
                    set={set}
                  />
                </>
              )}
            </div>
          )}
        </>
      )}
    </section>
  );
}

function LocationBundle({
  id,
  sourceX,
  sourceY,
  targetX,
  targetY,
  style,
  label,
  data,
}: EdgeProps) {
  if (data?.rackMap) {
    const a = sourceX + 20,
      z = targetX - 20;
    const rail = Math.max(sourceY, targetY) + 136;
    return (
      <BaseEdge
        id={id}
        path={`M ${sourceX} ${sourceY} L ${a} ${sourceY} L ${a} ${rail} L ${z} ${rail} L ${z} ${targetY} L ${targetX} ${targetY}`}
        style={style}
        interactionWidth={14}
        label={label}
        labelX={(a + z) / 2}
        labelY={rail}
        labelStyle={{ fill: "var(--foreground)", fontSize: 12 }}
        labelBgStyle={{ fill: "var(--surface)" }}
      />
    );
  }
  const sameContainer = !!data?.sameContainer;
  const x = sameContainer
    ? Math.max(sourceX, targetX) + 28 + Number(data?.lane ?? 0)
    : (sourceX + targetX) / 2;
  const path = `M ${sourceX} ${sourceY} C ${x} ${sourceY}, ${x} ${targetY}, ${targetX} ${targetY}`;
  return (
    <BaseEdge
      id={id}
      path={path}
      style={style}
      interactionWidth={14}
      label={label}
      labelX={x}
      labelY={(sourceY + targetY) / 2}
      labelStyle={{ fill: "var(--foreground)", fontSize: 12 }}
      labelBgStyle={{ fill: "var(--surface)" }}
    />
  );
}
function LocationFrame({
  data,
}: NodeProps<
  Node<{ label: string; level: string; width: number; height: number }>
>) {
  return (
    <div
      className="pointer-events-none rounded-xl border border-dashed border-border-strong bg-muted/10"
      style={{ width: data.width, height: data.height }}
    >
      <div className="flex items-center gap-2 px-4 py-2 text-sm font-semibold">
        <Layers className="size-4 text-muted-foreground" />
        {data.label}
        <span className="text-xs font-normal uppercase text-muted-foreground">
          {data.level}
        </span>
      </div>
    </div>
  );
}
const nodeTypes = {
  locationCluster: ClusterNode,
  locationFrame: LocationFrame,
  rackMap: RackMapNode,
};
const edgeTypes = { locationBundle: LocationBundle };

export function QueryGlobal({ source, set }: { source: Source; set: SetView }) {
  const { t } = useTranslation();
  const p = source.params;
  const searchText = p.get("q") ?? "";
  const searchRef = useRef<HTMLInputElement>(null);
  const matrixMode = p.get("global_mode") === "matrix";
  const network =
    !matrixMode &&
    p.get("global_layer") !== "off" &&
    (p.get("global_layer") === "network" || !!p.get("global_focus"));
  const hierarchy = useSubgraph(source, {
    view: "hierarchy",
    relationship: "all",
    limit: 12,
    bundle_limit: 24,
    cursor: p.get("global_group_cursor") ?? undefined,
    bundle_cursor: p.get("global_uplink_cursor") ?? undefined,
  });
  const summaries = useSubgraph(source, { view: "racks", limit: 100 });
  const neighborhood = useSubgraph(
    source,
    {
      view: "hierarchy",
      root_id: p.get("global_focus") ?? undefined,
      relationship: "all",
      limit: 12,
      bundle_limit: 24,
      bundle_cursor: p.get("global_uplink_cursor") ?? undefined,
    },
    !!p.get("global_focus") && !matrixMode,
  );
  const search = useSubgraph(
    source,
    { view: "assets", q: p.get("q") ?? undefined, limit: 8 },
    !!p.get("q"),
  );
  const focused = useSubgraph(
    source,
    {
      view: "assets",
      root_id: p.get("selected") ?? undefined,
      q: p.get("selected") ?? undefined,
      limit: 1,
    },
    !!p.get("selected") && (p.get("selected_kind") ?? "asset") === "asset",
  );
  const incomplete = useConnections(source, { status: "incomplete", limit: 1 });
  const members = useConnections(
    source,
    {
      member_query_ref: p.get("member") ?? undefined,
      root_id: p.get("member_root") ?? source.source.root_id,
      cursor: p.get("member_cursor") ?? undefined,
      limit: 24,
    },
    !!p.get("member"),
  );
  const mainGroups = useMemo(
    () => hierarchy.data?.groups ?? [],
    [hierarchy.data],
  );
  const clusters = useMemo(
    () =>
      locationClusters(
        [
          ...new Map(
            [
              ...mainGroups,
              ...(neighborhood.data?.groups ?? []),
              ...(neighborhood.data?.boundary_groups ?? []),
            ]
              .filter((g) => g.kind === "rack" || mainGroups.includes(g))
              .map((g) => [g.group_id, g]),
          ).values(),
        ],
        hierarchy.data?.boundary_groups ?? [],
      ),
    [mainGroups, hierarchy.data, neighborhood.data],
  );
  const layout = useMemo(
    () => compoundLocationLayout(clusters, !!p.get("global_focus")),
    [clusters, p],
  );
  const nodeAsset = focused.data?.nodes[0];
  const selectedCluster = clusters.find(
    (c) =>
      c.id === p.get("global_cluster") ||
      c.racks.some((rack) => rack.ci_id === nodeAsset?.placement?.rack_id),
  );
  const chooseAsset = (node: S["TopologyNode"]) => {
    const rack = node.placement?.rack_id;
    const cluster = clusters.find((c) => c.racks.some((r) => r.ci_id === rack));
    set({
      selected: node.asset.ci_id,
      selected_kind: "asset",
      global_cluster: cluster?.id ?? null,
      global_focus: rack ?? null,
      global_uplink_cursor: null,
      global_directory: null,
      member: null,
      bundle: null,
      ...(rack && !cluster
        ? { root: rack, global_group_cursor: null, global_uplink_cursor: null }
        : {}),
    });
  };
  const matrixNodes: Node[] = layout
    .filter(
      (frame) =>
        !frame.cluster ||
        frame.cluster.racks.some(
          (rack) => rack.ci_id === p.get("global_focus"),
        ) ||
        frame.cluster.unplaced,
    )
    .map((frame) => ({
      id: frame.id,
      type: frame.cluster ? "locationCluster" : "locationFrame",
      position: { x: frame.x, y: frame.y },
      parentId: frame.parentId,
      data: frame.cluster
        ? {
            cluster: frame.cluster,
            source,
            set,
            summaries: summaries.data?.rack_summaries ?? [],
            width: frame.width,
            height: frame.height,
          }
        : {
            label: frame.ancestor!.label,
            level: frame.ancestor!.location_level ?? "",
            width: frame.width,
            height: frame.height,
          },
      draggable: false,
      selectable: false,
      style: {
        pointerEvents: frame.cluster ? "all" : "none",
        width: frame.width,
        height: frame.height,
      },
    }));
  const groupLabels = new Map(
    [
      ...(hierarchy.data?.groups ?? []),
      ...(hierarchy.data?.boundary_groups ?? []),
      ...(neighborhood.data?.groups ?? []),
      ...(neighborhood.data?.boundary_groups ?? []),
    ].map((g) => [g.group_id, g.label]),
  );
  const bundleResult =
    !matrixMode && p.get("global_focus") ? neighborhood.data : hierarchy.data;
  const visibleBundles = (bundleResult?.bundles ?? []).filter(
    (bundle) => !bundle.internal,
  );
  const orderRacks = (a: S["TopologyGroup"], b: S["TopologyGroup"]) =>
    a.label.localeCompare(b.label, undefined, { numeric: true }) ||
    a.group_id.localeCompare(b.group_id);
  const primaryRacks = mainGroups
    .filter((g) => g.kind === "rack")
    .sort(orderRacks);
  const primaryIds = new Set(primaryRacks.map((g) => g.group_id));
  const extraRacks = [
    ...new Map(
      [
        ...(neighborhood.data?.groups ?? []),
        ...(neighborhood.data?.boundary_groups ?? []),
      ]
        .filter((g) => g.kind === "rack" && !primaryIds.has(g.group_id))
        .map((g) => [g.group_id, g]),
    ).values(),
  ].sort(orderRacks);
  const racks = [...primaryRacks, ...extraRacks];
  const activeRack = racks.find((rack) => rack.ci_id === p.get("global_focus"));
  const focusedBundles = activeRack
    ? visibleBundles.filter(
        (b) =>
          b.source_group_id === activeRack.group_id ||
          b.target_group_id === activeRack.group_id,
      )
    : [];
  const relatedGroups = new Set(
    focusedBundles.flatMap((b) => [b.source_group_id, b.target_group_id]),
  );
  // Render a DC boundary only when its canonical parent is actually returned.
  // Missing Region/Pod levels create no blank containers or required-input warnings.
  const locationGroups = [
    ...mainGroups,
    ...(hierarchy.data?.boundary_groups ?? []),
    ...(neighborhood.data?.groups ?? []),
    ...(neighborhood.data?.boundary_groups ?? []),
  ];
  const dcBuckets = new Map<
    string,
    { dc?: S["TopologyGroup"]; racks: S["TopologyGroup"][] }
  >();
  for (const rack of racks) {
    const cluster = clusters.find((c) =>
      c.racks.some((r) => r.group_id === rack.group_id),
    );
    const dc = [
      ...(cluster?.ancestors ?? []),
      ...locationGroups.filter((g) => g.ci_id === cluster?.ciId),
    ].find((g) => g.location_level === "datacenter");
    const key = dc?.group_id ?? "scope";
    const bucket = dcBuckets.get(key) ?? { dc, racks: [] };
    bucket.racks.push(rack);
    dcBuckets.set(key, bucket);
  }
  const dcFrames: Node[] = [];
  const rackPositions = new Map<
    string,
    { parentId?: string; position: { x: number; y: number } }
  >();
  let mapY = 16;
  for (const [key, bucket] of dcBuckets) {
    const height = 64 + Math.ceil(bucket.racks.length / 3) * 292;
    const parentId = bucket.dc ? "dc-frame:" + key : undefined;
    if (parentId)
      dcFrames.push({
        id: parentId,
        type: "locationFrame",
        position: { x: 16, y: mapY },
        data: {
          label: bucket.dc!.label,
          level: "Data Center",
          width: 1030,
          height,
        },
        draggable: false,
        selectable: false,
        style: { pointerEvents: "none", width: 1030, height },
      });
    bucket.racks.forEach((rack, index) =>
      rackPositions.set(rack.group_id, {
        parentId,
        position: {
          x: 24 + (index % 3) * 338,
          y: 48 + Math.floor(index / 3) * 292 + (parentId ? 0 : mapY),
        },
      }),
    );
    mapY += height + 24;
  }
  const mapNodes: Node[] = racks.map((rack) => ({
    id: rack.group_id,
    type: "rackMap",
    position: rackPositions.get(rack.group_id)!.position,
    parentId: rackPositions.get(rack.group_id)!.parentId,
    data: {
      rack,
      summary: summaries.data?.rack_summaries?.find(
        (s) => s.rack_id === rack.ci_id,
      ),
      active: rack === activeRack,
      related: relatedGroups.has(rack.group_id),
      dimmed:
        !!activeRack &&
        rack !== activeRack &&
        !relatedGroups.has(rack.group_id),
      selected: p.get("selected"),
      set,
    },
    draggable: false,
    selectable: false,
    style: { pointerEvents: "all" },
  }));
  const mapEdges: Edge[] = network
    ? focusedBundles
        .filter(
          (b) =>
            racks.some((r) => r.group_id === b.source_group_id) &&
            racks.some((r) => r.group_id === b.target_group_id),
        )
        .map((b) => ({
          id: b.bundle_id,
          source: b.source_group_id,
          target: b.target_group_id,
          sourceHandle: "out",
          targetHandle: "in",
          type: "locationBundle",
          data: { rackMap: true },
          label: b.connection_count,
          style: {
            stroke: "var(--primary)",
            strokeWidth: Math.min(4, 1 + Math.log2(1 + b.connection_count) / 2),
          },
          labelStyle: { fill: "var(--foreground)", fontSize: 12 },
          labelBgStyle: { fill: "var(--surface)" },
        }))
    : [];
  // Keep unresolved assets reachable; they are not assigned to an invented rack or Pod.
  const unplacedNodes = matrixNodes
    .filter(
      (n) =>
        n.type === "locationCluster" &&
        (n.data as ClusterData).cluster.unplaced,
    )
    .map((n) => ({
      ...n,
      position: { x: 40, y: mapY },
    }));
  const nodes = matrixMode
    ? matrixNodes
    : [...dcFrames, ...mapNodes, ...unplacedNodes];
  const edges = matrixMode ? [] : mapEdges;
  const selectBundle = (bundle: S["TopologyBundle"]) =>
    set({
      bundle: bundle.bundle_id,
      member: bundle.member_query_ref,
      member_root:
        !matrixMode && p.get("global_focus")
          ? p.get("global_focus")
          : (source.source.root_id ?? null),
      member_cursor: null,
      selected: null,
      selected_kind: null,
    });
  const rendered =
    summaries.data?.rack_summaries?.filter((s) =>
      mainGroups.some((g) => g.ci_id === s.rack_id),
    ) ?? [];
  return (
    <section
      className="overflow-hidden rounded-xl border bg-surface"
      aria-label={t("globalTopo.title")}
    >
      <header className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
        <nav
          className="flex min-w-0 items-center gap-2 text-sm"
          aria-label={t("globalTopo.project")}
        >
          <Button
            variant="ghost"
            size="sm"
            className="h-8 px-0"
            onClick={() =>
              set({
                root: null,
                global_focus: null,
                global_mode: null,
                rack: null,
                global_cluster: null,
                global_directory: null,
                global_group_cursor: null,
                global_uplink_cursor: null,
                selected: null,
                member: null,
                bundle: null,
                row: null,
                col: null,
              })
            }
          >
            <Layers className="size-4" />
            {t("globalTopo.project")}
          </Button>
          {selectedCluster?.ancestors.map((ancestor) => (
            <span
              key={ancestor.group_id}
              className="flex items-center gap-1 text-muted-foreground"
            >
              <ChevronRight className="size-3" />
              {ancestor.label}
            </span>
          ))}
          {selectedCluster && !selectedCluster.upperUnknown && (
            <span className="flex items-center gap-1">
              <ChevronRight className="size-3 text-muted-foreground" />
              {selectedCluster.upperUnknown
                ? t("globalTopo.rackOrganization")
                : selectedCluster.label}
            </span>
          )}
        </nav>
        <div className="flex items-center gap-2">
          {p.get("global_focus") && (
            <>
              <Button
                size="sm"
                variant="ghost"
                onClick={() =>
                  set({
                    global_focus: null,
                    rack: null,
                    global_mode: null,
                    member: null,
                    selected: null,
                    bundle: null,
                  })
                }
              >
                {t("globalTopo.overview")}
              </Button>
              {!matrixMode && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => set({ global_mode: "matrix", member: null })}
                >
                  {t("globalTopo.inspectConnections")}
                </Button>
              )}
            </>
          )}
          <div className="relative">
            <Search className="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
            <Input
              ref={searchRef}
              className="h-9 w-72 bg-surface pl-9 pr-8"
              aria-label={t("globalTopo.search")}
              placeholder={t("globalTopo.search")}
              value={searchText}
              onChange={(e) => {
                set({ q: e.target.value || null });
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" && search.data?.nodes[0])
                  chooseAsset(search.data.nodes[0]);
              }}
            />
            {searchText && (
              <Button
                size="icon-sm"
                variant="ghost"
                className="absolute right-1 top-1 size-7"
                aria-label={t("globalTopo.clearSearch")}
                onClick={() => {
                  set({ q: null });
                  searchRef.current?.focus();
                }}
              >
                <X className="size-3" />
              </Button>
            )}
          </div>
          <Button
            size="sm"
            variant={network ? "secondary" : "outline"}
            aria-pressed={network}
            disabled={!activeRack}
            title={!activeRack ? t("globalTopo.selectRack") : undefined}
            onClick={() => set({ global_layer: network ? "off" : "network" })}
          >
            <Network className="size-4" />
            {t("globalTopo.network")}
          </Button>
        </div>
      </header>
      <div className="flex flex-wrap items-center justify-between gap-3 border-b bg-muted/15 px-4 py-2 text-xs text-muted-foreground">
        <span className="flex flex-wrap gap-3">
          <span>{activeRack?.label ?? t("globalTopo.rackOrganization")}</span>
          <span>
            {mainGroups.filter((g) => g.kind === "rack").length}{" "}
            {t("globalTopo.rackCount")}
          </span>
          <span>
            {rendered.reduce((sum, s) => sum + s.server_count, 0)}{" "}
            {t("globalTopo.serverCount")}
          </span>
          <span>
            {rendered.reduce((sum, s) => sum + s.switch_count, 0)}{" "}
            {t("globalTopo.switchCount")}
          </span>
          {rendered.length > 0 &&
            rendered.every((s) => s.expected_gpu_count != null) && (
              <span>
                {rendered.reduce(
                  (sum, s) => sum + (s.expected_gpu_count ?? 0),
                  0,
                )}{" "}
                {t("globalTopo.expectedGpu")}
              </span>
            )}
        </span>
        {hierarchy.data && <Counts coverage={hierarchy.data.coverage} />}
      </div>
      {p.get("q") && (
        <div className="border-b px-4 py-2">
          <QueryState query={search} />
          <div className="flex flex-wrap gap-1">
            {search.data?.nodes.map((node) => (
              <Button
                key={node.asset.ci_id}
                variant={
                  p.get("selected") === node.asset.ci_id ? "secondary" : "ghost"
                }
                size="sm"
                onClick={() => chooseAsset(node)}
              >
                {node.asset.display_name}
                {node.placement?.rack_name && (
                  <span className="text-muted-foreground">
                    {node.placement.rack_name}
                  </span>
                )}
              </Button>
            ))}
            {search.data && !search.data.nodes.length && (
              <span className="py-2 text-sm text-muted-foreground">
                {t("globalTopo.noMatches")}
              </span>
            )}
          </div>
        </div>
      )}
      <QueryState query={hierarchy} />
      {hierarchy.data && (
        <>
          {!matrixMode && activeRack && (
            <div className="border-t bg-muted/10 px-4 py-3">
              <div className="mb-2 flex items-center justify-between text-xs">
                <span className="font-medium">
                  {activeRack.label} · {t("globalTopo.network")}
                </span>
                <span className="text-muted-foreground">
                  {t("globalTopo.recordsOnly")}
                </span>
              </div>
              <div className="flex flex-wrap gap-2">
                {focusedBundles.map((b) => (
                  <Button
                    key={b.bundle_id}
                    variant={
                      p.get("bundle") === b.bundle_id ? "secondary" : "outline"
                    }
                    size="sm"
                    onClick={() => selectBundle(b)}
                  >
                    {groupLabels.get(b.source_group_id)} ↔{" "}
                    {groupLabels.get(b.target_group_id)}
                    <span className="font-mono">{b.connection_count}</span>
                    <span className="text-xs text-muted-foreground">
                      {t("globalTopo.connections")}
                    </span>
                  </Button>
                ))}
                <QueryState query={neighborhood} />
                {neighborhood.data?.connection_coverage && (
                  <Counts coverage={neighborhood.data.connection_coverage} />
                )}
                {!focusedBundles.length && !neighborhood.isPending && (
                  <span className="text-xs text-muted-foreground">
                    {t("globalTopo.noConnectionInWindow")}
                  </span>
                )}
              </div>
            </div>
          )}
          <div
            className={
              p.get("member")
                ? "h-[420px]"
                : "h-[min(67vh,680px)] min-h-[440px]"
            }
            data-testid="global-hybrid-canvas"
          >
            {!nodes.length ? (
              <p className="p-8 text-sm text-muted-foreground">
                {t("globalTopo.noLocationObjects")}
              </p>
            ) : (
              <ReactFlow
                key={[
                  source.source.cmdb_revision_id,
                  source.source.root_id,
                  p.get("global_group_cursor"),
                  matrixMode ? "matrix" : "map",
                ].join(":")}
                nodes={nodes}
                edges={edges}
                nodeTypes={nodeTypes}
                edgeTypes={edgeTypes}
                defaultViewport={{
                  x: matrixMode ? 0 : Number(p.get("rackmap_x") ?? 0),
                  y: matrixMode ? 0 : Number(p.get("rackmap_y") ?? 0),
                  zoom: matrixMode ? 1 : Number(p.get("rackmap_zoom") ?? 1),
                }}
                minZoom={0.6}
                maxZoom={1.5}
                nodesDraggable={false}
                nodesConnectable={false}
                deleteKeyCode={null}
                onMoveEnd={(event, viewport) =>
                  event &&
                  set({
                    [matrixMode ? "global_x" : "rackmap_x"]: String(
                      Math.round(viewport.x),
                    ),
                    [matrixMode ? "global_y" : "rackmap_y"]: String(
                      Math.round(viewport.y),
                    ),
                    [matrixMode ? "global_zoom" : "rackmap_zoom"]: String(
                      viewport.zoom,
                    ),
                  })
                }
                onEdgeClick={(_, edge) => {
                  const bundle = visibleBundles.find(
                    (b) => b.bundle_id === edge.id,
                  );
                  if (bundle) selectBundle(bundle);
                }}
              >
                <Background color="var(--border)" gap={24} />
                <Controls showInteractive={false} />
              </ReactFlow>
            )}
          </div>
          <footer className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs text-muted-foreground">
            <span>
              {network ? t("globalTopo.recordsOnly") : t("globalTopo.layout")}
            </span>
            <div className="flex flex-wrap items-center gap-3">
              {!!incomplete.data?.coverage.total && (
                <Button
                  size="sm"
                  variant="ghost"
                  className="h-7 text-xs"
                  onClick={() =>
                    set({
                      view: "cabling",
                      mode: "inventory",
                      status: "incomplete",
                      selected: null,
                      member: null,
                    })
                  }
                >
                  {t("globalTopo.incomplete")} ·{" "}
                  {incomplete.data.coverage.total}
                  <ArrowUpRight className="size-3" />
                </Button>
              )}
              {(hierarchy.data.has_more || p.get("global_group_cursor")) && (
                <div className="flex items-center gap-1">
                  <span>{t("globalTopo.locationWindow")}</span>
                  <Button
                    size="sm"
                    variant="ghost"
                    className="h-7 px-2"
                    onClick={() =>
                      set({
                        global_group_cursor: null,
                        global_focus: null,
                        member: null,
                      })
                    }
                  >
                    {t("topo.reset")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    className="h-7"
                    disabled={!hierarchy.data.has_more}
                    onClick={() =>
                      set({
                        global_group_cursor: hierarchy.data!.next_cursor,
                        global_focus: null,
                        selected: null,
                        member: null,
                      })
                    }
                  >
                    {t("topo.next")}
                  </Button>
                </div>
              )}
              {network &&
                (bundleResult?.bundle_has_more ||
                  p.get("global_uplink_cursor")) && (
                  <div className="flex items-center gap-1">
                    <span>{t("globalTopo.bundleWindow")}</span>
                    <Button
                      size="sm"
                      variant="ghost"
                      className="h-7 px-2"
                      onClick={() =>
                        set({ global_uplink_cursor: null, member: null })
                      }
                    >
                      {t("topo.reset")}
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      className="h-7"
                      disabled={!bundleResult?.bundle_has_more}
                      onClick={() =>
                        set({
                          global_uplink_cursor:
                            bundleResult?.bundle_next_cursor ?? null,
                          member: null,
                        })
                      }
                    >
                      {t("topo.next")}
                    </Button>
                  </div>
                )}
            </div>
          </footer>
          {network && (
            <details className="border-t">
              <summary className="cursor-pointer px-4 py-2 text-xs font-medium">
                {t("globalTopo.viewMembers")} · {visibleBundles.length}{" "}
                {t("globalTopo.bundleWindow")}
              </summary>
              <div className="flex max-h-36 flex-wrap gap-2 overflow-auto px-4 pb-3">
                {visibleBundles.map((b) => (
                  <Button
                    key={b.bundle_id}
                    size="sm"
                    variant={
                      p.get("bundle") === b.bundle_id ? "secondary" : "outline"
                    }
                    onClick={() => selectBundle(b)}
                  >
                    {groupLabels.get(b.source_group_id) ?? "—"} ↔{" "}
                    {groupLabels.get(b.target_group_id) ?? "—"} ·{" "}
                    {b.connection_count}
                  </Button>
                ))}
              </div>
            </details>
          )}
        </>
      )}
      {p.get("member") && (
        <div className="border-t">
          <div className="flex items-center justify-between bg-muted/20 px-4 py-2">
            <span className="text-sm font-semibold">
              {t("globalTopo.members")}
            </span>
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label={t("globalTopo.closeMembers")}
              onClick={() =>
                set({
                  member: null,
                  member_cursor: null,
                  bundle: null,
                  row: null,
                  col: null,
                })
              }
            >
              <X className="size-4" />
            </Button>
          </div>
          <div className="max-h-80 overflow-auto">
            <QueryState query={members} />
            {members.data && (
              <Members
                data={members.data}
                set={set}
                title={t("globalTopo.members")}
              />
            )}
          </div>
        </div>
      )}
    </section>
  );
}
