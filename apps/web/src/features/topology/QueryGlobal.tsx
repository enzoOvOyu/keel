import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Counts } from "./QueryShared";
import { Button } from "@keel/ui/components/button";
import {
  Layers,
  ChevronRight,
  ArrowUpRight,
  Network,
  Search,
  Server,
} from "lucide-react";
import { QueryState, Members, Pager } from "./QueryShared";
import {
  useConnections,
  useTopologyMatrix,
  useSubgraph,
  type S,
  type useTopologySource,
} from "./query";
import type { SetView } from "./shared";
type Source = ReturnType<typeof useTopologySource>;
type Pod = {
  id: string;
  name: string;
  ciId?: string;
  parentLabels: string[];
  racks: S["TopologyGroup"][];
  deviceCount: number;
  ungrouped: boolean;
};
const order = (
  a: { label: string; id?: string },
  b: { label: string; id?: string },
) =>
  a.label.localeCompare(b.label, undefined, { numeric: true }) ||
  (a.id ?? "").localeCompare(b.id ?? "");
export function globalLocationContainers(groups: S["TopologyGroup"][]): Pod[] {
  const all = [...new Map(groups.map((g) => [g.group_id, g])).values()];
  const byId = new Map(all.map((g) => [g.group_id, g]));
  const pods = new Map<string, Pod>();
  const ancestors = (g: S["TopologyGroup"]) => {
    const chain: S["TopologyGroup"][] = [];
    const seen = new Set<string>();
    let current: S["TopologyGroup"] | undefined = g;
    while (current && !seen.has(current.group_id)) {
      seen.add(current.group_id);
      chain.unshift(current);
      current = current.parent_group_id
        ? byId.get(current.parent_group_id)
        : undefined;
    }
    return chain;
  };
  for (const g of all.filter((g) => g.location_level === "pod"))
    pods.set(g.group_id, {
      id: g.group_id,
      name: g.label,
      ciId: g.ci_id ?? undefined,
      parentLabels: ancestors(g)
        .slice(0, -1)
        .map((p) => p.label),
      racks: [],
      deviceCount: g.asset_count,
      ungrouped: false,
    });
  for (const rack of all.filter((g) => g.kind === "rack")) {
    const parent = ancestors(rack)
      .reverse()
      .find((g) => g.location_level === "pod");
    const id = parent?.group_id ?? rack.group_id;
    if (!pods.has(id))
      pods.set(id, {
        id,
        name: rack.label,
        ciId: rack.ci_id ?? undefined,
        parentLabels: [],
        racks: [],
        deviceCount: 0,
        ungrouped: false,
      });
    const pod = pods.get(id)!;
    pod.racks.push(rack);
    if (!parent) pod.deviceCount += rack.asset_count;
  }
  const unplaced = all.find((g) => g.kind === "unplaced");
  if (unplaced?.asset_count) {
    const id = "pod-unregistered";
    if (!pods.has(id))
      pods.set(id, {
        id,
        name: "未分组",
        parentLabels: [],
        racks: [],
        deviceCount: 0,
        ungrouped: true,
      });
    pods.get(id)!.deviceCount += unplaced.asset_count;
  }
  if (!pods.size)
    pods.set("pod-unregistered", {
      id: "pod-unregistered",
      name: "未分组",
      parentLabels: [],
      racks: [],
      deviceCount: 0,
      ungrouped: true,
    });
  return [...pods.values()]
    .sort((a, b) =>
      order({ label: a.name, id: a.id }, { label: b.name, id: b.id }),
    )
    .map((p) => ({
      ...p,
      racks: p.racks.sort((a, b) =>
        order(
          { label: a.label, id: a.group_id },
          { label: b.label, id: b.group_id },
        ),
      ),
    }));
}
function useMatrix(
  source: Source,
  {
    root,
    axes,
    rowCursor,
    columnCursor,
    rowLimit = 12,
    columnLimit = 8,
    enabled = true,
  }: {
    root?: string;
    axes: "rack_leaf" | "server_leaf" | "leaf_spine";
    rowCursor?: string;
    columnCursor?: string;
    rowLimit?: number;
    columnLimit?: number;
    enabled?: boolean;
  },
) {
  return useTopologyMatrix(
    source,
    {
      root_id: root ?? source.source.root_id,
      axes,
      row_cursor: rowCursor,
      column_cursor: columnCursor,
      row_limit: rowLimit,
      column_limit: columnLimit,
    },
    enabled,
  );
}

export function QueryGlobal({ source, set }: { source: Source; set: SetView }) {
  const { t } = useTranslation();
  const p = source.params;
  const networkLayer = p.get("global_layer") === "network";
  const detailId = p.get("global_detail");
  const canvasRef = useRef<HTMLDivElement>(null);
  const [wires, setWires] = useState<
    { bundle: S["TopologyBundle"]; path: string }[]
  >([]);
  const hierarchy = useSubgraph(source, {
    view: "hierarchy",
    relationship: "all",
    limit: 12,
    bundle_limit: 24,
    bundle_cursor: p.get("global_uplink_cursor") || undefined,
    cursor: p.get("global_group_cursor") || undefined,
  });
  const summaries = useSubgraph(source, { view: "racks", limit: 12 });
  const search = useSubgraph(
    source,
    {
      view: "assets",
      q: p.get("q") || undefined,
      limit: 8,
      cursor: p.get("global_search_cursor") || undefined,
    },
    !!p.get("q"),
  );
  const members = useConnections(
    source,
    {
      member_query_ref: p.get("member") || undefined,
      root_id: p.get("member_root") ?? source.source.root_id,
      limit: 24,
      cursor: p.get("member_cursor") || undefined,
    },
    !!p.get("member"),
  );
  const incomplete = useConnections(source, { status: "incomplete", limit: 1 });
  const pods = useMemo(
    () => globalLocationContainers([...(hierarchy.data?.groups ?? [])]),
    [hierarchy.data],
  );
  const selectedPod = pods.find((pod) => pod.id === p.get("global_pod"));
  useLayoutEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const measure = () => {
      if (!networkLayer) {
        setWires([]);
        return;
      }
      const bounds = canvas.getBoundingClientRect();
      const boxes = new Map<string, DOMRect>();
      canvas
        .querySelectorAll<HTMLElement>("[data-pod-id]")
        .forEach((element) =>
          boxes.set(element.dataset.podId!, element.getBoundingClientRect()),
        );
      const owner = new Map<string, string>();
      pods.forEach((pod) =>
        pod.racks.forEach((rack) => owner.set(rack.group_id, pod.id)),
      );
      const paths: { bundle: S["TopologyBundle"]; path: string }[] = [];
      for (const bundle of hierarchy.data?.bundles ?? []) {
        const leftId = owner.get(bundle.source_group_id),
          rightId = owner.get(bundle.target_group_id);
        if (!leftId || !rightId || leftId === rightId || bundle.internal)
          continue;
        const a = boxes.get(leftId),
          b = boxes.get(rightId);
        if (!a || !b) continue;
        const rightward = a.left < b.left;
        const sameColumn = Math.abs(a.left - b.left) < 2;
        const x1 = (sameColumn || rightward ? a.right : a.left) - bounds.left;
        const x2 =
          (sameColumn ? b.right : rightward ? b.left : b.right) - bounds.left;
        const y1 = a.top + 24 - bounds.top,
          y2 = b.top + 24 - bounds.top;
        const bend = sameColumn ? x1 + 12 : (x1 + x2) / 2;
        paths.push({
          bundle,
          path: `M ${x1} ${y1} C ${bend} ${y1}, ${bend} ${y2}, ${x2} ${y2}`,
        });
      }
      setWires(paths);
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(canvas);
    canvas
      .querySelectorAll<HTMLElement>("[data-pod-id]")
      .forEach((element) => observer.observe(element));
    return () => observer.disconnect();
  }, [hierarchy.data, pods, detailId, networkLayer]);
  useEffect(() => {
    const id = p.get("global_pod");
    if (!id || !p.get("selected")) return;
    canvasRef.current
      ?.querySelector<HTMLElement>(`[data-pod-id="${CSS.escape(id)}"]`)
      ?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [p, pods]);
  const chooseCell = (cell: S["TopologyMatrixCell"], root?: string) =>
    set({
      member: cell.member_query_ref,
      member_root: root ?? source.source.root_id ?? null,
      row: cell.row_id,
      col: cell.column_id,
      member_cursor: null,
      selected: null,
      bundle: null,
    });
  return (
    <div className="space-y-4">
      <nav
        aria-label={t("topo.globalLocation")}
        className="flex flex-wrap items-center gap-1 text-sm"
      >
        <Button
          variant="ghost"
          size="sm"
          className="px-0"
          onClick={() =>
            set({
              global_pod: null,
              global_detail: null,
              root: null,
              global_group_cursor: null,
              global_uplink_cursor: null,
              member: null,
              member_cursor: null,
              selected: null,
              row: null,
              col: null,
              bundle: null,
            })
          }
        >
          <Layers className="size-4" />
          {t("topo.globalProject")}
        </Button>
        {selectedPod?.parentLabels.map((label, i) => (
          <span key={i} className="flex items-center gap-1">
            <ChevronRight className="size-3 text-muted-foreground" />
            {label}
          </span>
        ))}
        {selectedPod && (
          <span className="flex items-center gap-1">
            <ChevronRight className="size-3 text-muted-foreground" />
            {selectedPod.name}
          </span>
        )}
      </nav>
      {p.get("q") && (
        <section className="rounded-lg border bg-surface p-3">
          <div className="mb-2 flex items-center gap-2 text-sm">
            <Search className="size-4" />
            {t("topo.searchResults")}
          </div>
          <QueryState query={search} />
          <div className="flex flex-wrap gap-2">
            {search.data?.nodes.map((n) => (
              <Button
                key={n.asset.asset_id}
                variant="outline"
                size="sm"
                onClick={() => {
                  const pod =
                    pods.find((pod) =>
                      pod.racks.some(
                        (rack) => rack.ci_id === n.placement?.rack_id,
                      ),
                    ) ??
                    (!n.placement?.rack_id
                      ? pods.find((pod) => pod.ungrouped)
                      : undefined);
                  set({
                    selected: n.asset.asset_id,
                    selected_kind: "asset",
                    global_pod:
                      pod?.id ??
                      (n.placement?.rack_id
                        ? `rack:${n.placement.rack_id}`
                        : null),
                    global_detail:
                      pod?.id ??
                      (n.placement?.rack_id
                        ? `rack:${n.placement.rack_id}`
                        : null),
                    ...(!pod && n.placement?.rack_id
                      ? {
                          root: n.placement.rack_id,
                          global_group_cursor: null,
                          global_uplink_cursor: null,
                        }
                      : {}),
                    member: null,
                    member_cursor: null,
                  });
                }}
              >
                {n.asset.display_name}
                {n.placement?.rack_name && (
                  <span className="text-muted-foreground">
                    {n.placement.rack_name}
                  </span>
                )}
              </Button>
            ))}
          </div>
          {search.data && !search.data.nodes.length && (
            <p className="py-2 text-sm text-muted-foreground">
              {t("topo.noMatchingDevice")}
            </p>
          )}
          {search.data && (
            <Pager
              more={search.data.has_more}
              cursor={search.data.next_cursor}
              name="global_search_cursor"
              set={set}
            />
          )}
        </section>
      )}
      <QueryState query={hierarchy} />
      {hierarchy.data && (
        <section
          className="overflow-hidden rounded-xl border bg-surface"
          aria-label={t("topo.globalCanvas")}
        >
          <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
            <div className="flex items-center gap-3">
              <Layers className="size-4 text-primary" />
              <span className="text-sm font-semibold">
                {t("topo.locationOrganization")}
              </span>
              <Counts coverage={hierarchy.data.coverage} />
            </div>
            <Button
              size="sm"
              variant={networkLayer ? "secondary" : "outline"}
              aria-pressed={networkLayer}
              onClick={() =>
                set({
                  global_layer: networkLayer ? null : "network",
                  bundle: null,
                  member: null,
                  member_cursor: null,
                })
              }
            >
              <Network className="size-4" />
              {t("topo.networkAssociations")}
            </Button>
          </div>
          {networkLayer && (
            <Backbone source={source} select={chooseCell} set={set} />
          )}
          <div
            ref={canvasRef}
            className={
              "relative grid items-start gap-4 bg-muted/20 p-4 " +
              (pods.length > 1 ? "lg:grid-cols-3" : "")
            }
          >
            {pods.map((pod) => (
              <PodCluster
                key={pod.id}
                pod={pod}
                source={source}
                summaries={summaries.data?.rack_summaries ?? []}
                mixedLocations={pod.ungrouped}
                uplinks={(networkLayer
                  ? (hierarchy.data.bundles ?? [])
                  : []
                ).filter(
                  (b) =>
                    !b.internal &&
                    pod.racks.some(
                      (r) =>
                        r.group_id === b.source_group_id ||
                        r.group_id === b.target_group_id,
                    ),
                )}
                groupLabels={
                  new Map(
                    [
                      ...(hierarchy.data.groups ?? []),
                      ...(hierarchy.data.boundary_groups ?? []),
                    ].map((g) => [g.group_id, g.label]),
                  )
                }
                set={set}
                select={chooseCell}
              />
            ))}
            <svg
              className="pointer-events-none absolute inset-0 z-10 size-full overflow-visible"
              aria-label={t("topo.globalWires")}
            >
              {wires.map(({ bundle, path }) => (
                <path
                  key={bundle.bundle_id}
                  d={path}
                  fill="none"
                  stroke="var(--primary)"
                  strokeOpacity={
                    p.get("bundle") && p.get("bundle") !== bundle.bundle_id
                      ? 0.15
                      : 0.55
                  }
                  strokeWidth={Math.min(
                    5,
                    1 + Math.log2(1 + bundle.connection_count) / 2,
                  )}
                  pointerEvents="stroke"
                  className="cursor-pointer"
                  onClick={() =>
                    set({
                      bundle: bundle.bundle_id,
                      member: bundle.member_query_ref,
                      member_root: source.source.root_id ?? null,
                      member_cursor: null,
                      selected: null,
                    })
                  }
                >
                  <title>
                    {t("topo.cableCount", { count: bundle.cable_count })}
                  </title>
                </path>
              ))}
            </svg>
          </div>
          <Pager
            more={hierarchy.data.has_more}
            cursor={hierarchy.data.next_cursor}
            name="global_group_cursor"
            set={set}
          />
          {hierarchy.data.bundle_has_more && (
            <Pager
              more
              cursor={hierarchy.data.bundle_next_cursor ?? null}
              name="global_uplink_cursor"
              set={set}
            />
          )}
          {!!incomplete.data?.coverage.total && (
            <div className="flex justify-end border-t px-4 py-2">
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  set({
                    view: "cabling",
                    mode: "inventory",
                    status: "incomplete",
                    member: null,
                    member_cursor: null,
                    selected: null,
                    q: null,
                  })
                }
              >
                {t("topo.incompleteCount", {
                  count: incomplete.data.coverage.total,
                })}
                <ArrowUpRight className="size-3" />
              </Button>
            </div>
          )}
        </section>
      )}
      {p.get("member") && (
        <>
          <QueryState query={members} />
          {members.data && (
            <Members
              data={members.data}
              set={set}
              title={t("topo.selectedConnections")}
            />
          )}
        </>
      )}
    </div>
  );
}
function AxisPaging({
  source,
  set,
  name,
  label,
  window,
}: {
  source: Source;
  set: SetView;
  name: string;
  label: string;
  window?: S["TopologyAxisWindow"];
}) {
  const { t } = useTranslation();
  if (!window?.has_more && !source.params.get(name)) return null;
  return (
    <div className="flex items-center gap-2">
      {source.params.get(name) && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() =>
            set({ [name]: null, member: null, member_cursor: null })
          }
        >
          {t("topo.firstAxis", { axis: label })}
        </Button>
      )}
      <Button
        size="sm"
        variant="outline"
        disabled={!window?.has_more || !window.next_cursor}
        onClick={() =>
          set({
            [name]: window!.next_cursor,
            member: null,
            member_cursor: null,
          })
        }
      >
        {t("topo.moreAxis", { axis: label })}
      </Button>
    </div>
  );
}
function Backbone({
  source,
  select,
  set,
}: {
  source: Source;
  select: (cell: S["TopologyMatrixCell"], root?: string) => void;
  set: SetView;
}) {
  const { t } = useTranslation();
  const p = source.params,
    open = p.get("global_uplinks_open") === "1";
  const roles = useSubgraph(source, {
    view: "fabric",
    group_by: "role",
    relationship: "leaf_spine",
    limit: 100,
    bundle_limit: 100,
    bundle_cursor: p.get("global_role_cursor") || undefined,
  });
  const groups = [
    ...(roles.data?.groups ?? []),
    ...(roles.data?.boundary_groups ?? []),
  ];
  const spine = groups.find(
      (g) => g.kind === "role_group" && g.role === "spine",
    ),
    leaf = groups.find((g) => g.kind === "role_group" && g.role === "leaf");
  const bundles = roles.data?.bundles ?? [];
  const query = useMatrix(source, {
    axes: "leaf_spine",
    root: p.get("global_uplink_leaf") || undefined,
    rowLimit: 8,
    columnLimit: 8,
    rowCursor: p.get("uplink_leaf_cursor") || undefined,
    columnCursor: p.get("uplink_spine_cursor") || undefined,
    enabled: open,
  });
  const rows = [...(query.data?.rows?.items ?? [])].sort((a, b) => order(a, b));
  const short = (label: string) => label.split("-").at(-1) ?? label;
  if (roles.data && !spine && !leaf && !bundles.length) return null;
  return (
    <div className="border-b px-4 py-3">
      {roles.error && <QueryState query={roles} />}
      {roles.isPending && (
        <div className="h-9 animate-pulse rounded-md bg-muted" />
      )}
      {roles.data && (
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex flex-1 items-center gap-4">
            <div className="flex shrink-0 items-center gap-2 text-sm font-semibold">
              <Network className="size-4 text-primary" />
              Spine
              <span className="font-mono text-muted-foreground">
                {spine?.asset_count ?? "—"}
              </span>
            </div>
            <div className="relative flex min-w-32 flex-1 flex-wrap items-center justify-center gap-2">
              <div className="absolute inset-x-0 top-1/2 border-t-2 border-primary/20" />
              {bundles.map((bundle) => (
                <Button
                  key={bundle.bundle_id}
                  size="sm"
                  variant={
                    p.get("member") === bundle.member_query_ref
                      ? "secondary"
                      : "outline"
                  }
                  className="relative h-8 bg-surface text-xs"
                  title={
                    bundle.media_type !== "unknown"
                      ? bundle.media_type
                      : undefined
                  }
                  onClick={() =>
                    set({
                      bundle: bundle.bundle_id,
                      member: bundle.member_query_ref,
                      member_root: source.source.root_id ?? null,
                      member_cursor: null,
                      selected: null,
                    })
                  }
                >
                  {bundle.connection_count} 连接 · {bundle.cable_count} 线缆
                </Button>
              ))}
            </div>
            <div className="shrink-0 text-sm font-semibold">
              Leaf{" "}
              <span className="font-mono text-muted-foreground">
                {leaf?.asset_count ?? "—"}
              </span>
            </div>
          </div>
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              set({
                global_uplinks_open: open ? null : "1",
                global_uplink_leaf: null,
                uplink_leaf_cursor: null,
                uplink_spine_cursor: null,
              })
            }
          >
            {open ? t("topo.collapseUplinks") : t("topo.expandUplinks")}
            <ChevronRight className={"size-3 " + (open ? "rotate-90" : "")} />
          </Button>
        </div>
      )}
      {roles.data?.bundle_has_more && (
        <Pager
          more
          cursor={roles.data.bundle_next_cursor ?? null}
          set={set}
          name="global_role_cursor"
        />
      )}
      {open && (
        <div className="mt-3 rounded-lg border bg-muted/15 p-3">
          <QueryState query={query} />
          {query.data && (
            <>
              <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs text-muted-foreground">
                  Leaf × Spine · 当前窗口 {query.data.rows?.items.length}/
                  {query.data.rows?.total} Leaf ·{" "}
                  {query.data.columns?.items.length}/{query.data.columns?.total}{" "}
                  Spine
                </span>
                <div className="flex gap-2">
                  <AxisPaging
                    source={source}
                    set={set}
                    name="uplink_leaf_cursor"
                    label="Leaf"
                    window={query.data.rows}
                  />
                  <AxisPaging
                    source={source}
                    set={set}
                    name="uplink_spine_cursor"
                    label="Spine"
                    window={query.data.columns}
                  />
                </div>
              </div>
              <div className="space-y-2">
                {rows.map((row) => (
                  <div
                    key={row.id}
                    className="flex flex-wrap items-center gap-2"
                  >
                    <Button
                      variant="ghost"
                      size="sm"
                      className="min-w-44 justify-start px-0 text-xs"
                      onClick={() =>
                        set({ selected: row.id, selected_kind: "asset" })
                      }
                    >
                      {row.label}
                    </Button>
                    {query.data.cells
                      .filter((cell) => cell.row_id === row.id)
                      .map((cell) => (
                        <Button
                          key={cell.member_query_ref}
                          size="sm"
                          variant={
                            p.get("member") === cell.member_query_ref
                              ? "secondary"
                              : "outline"
                          }
                          className="h-auto bg-surface px-2 py-1.5 text-xs"
                          onClick={() =>
                            select(
                              cell,
                              p.get("global_uplink_leaf") ||
                                source.source.root_id,
                            )
                          }
                        >
                          {short(cell.column_label)}
                          <span className="ml-1 text-muted-foreground">
                            {cell.connection_count}连接 /{" "}
                            {cell.cable_count ?? "?"}线缆
                            {cell.media_type !== "unknown"
                              ? " · " + cell.media_type
                              : ""}
                          </span>
                        </Button>
                      ))}
                  </div>
                ))}
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}
function PodCluster({
  pod,
  source,
  summaries,
  mixedLocations,
  uplinks,
  groupLabels,
  set,
  select,
}: {
  pod: Pod;
  source: Source;
  summaries: S["TopologyRackSummary"][];
  mixedLocations: boolean;
  uplinks: S["TopologyBundle"][];
  groupLabels: Map<string, string>;
  set: SetView;
  select: (cell: S["TopologyMatrixCell"], root?: string) => void;
}) {
  const { t } = useTranslation();
  const p = source.params,
    expanded = p.get("global_detail") === pod.id;
  const showMatrix = expanded;
  const rowName = `global_rows_${pod.id}`,
    columnName = `global_columns_${pod.id}`;
  const query = useMatrix(source, {
    root: pod.ciId,
    axes: expanded ? "server_leaf" : "rack_leaf",
    rowCursor: p.get(rowName) || undefined,
    columnCursor: p.get(columnName) || undefined,
    enabled: !pod.ungrouped && showMatrix,
  });
  const directory = useSubgraph(
    source,
    {
      view: "assets",
      root_id: pod.ciId,
      limit: 12,
      cursor: p.get("global_directory_cursor") || undefined,
    },
    expanded && !pod.ungrouped,
  );
  const unplaced = useSubgraph(
    source,
    {
      view: "hierarchy",
      group_id: "unplaced",
      limit: 100,
      cursor: p.get("global_unplaced_cursor") || undefined,
    },
    expanded && pod.ungrouped,
  );
  const rows = [...(query.data?.rows?.items ?? [])].sort((a, b) => order(a, b)),
    columns = [...(query.data?.columns?.items ?? [])].sort((a, b) =>
      order(a, b),
    );
  const cellMap = new Map<string, S["TopologyMatrixCell"][]>();
  for (const cell of query.data?.cells ?? []) {
    const key = cell.row_id + "|" + cell.column_id;
    cellMap.set(key, [...(cellMap.get(key) ?? []), cell]);
  }
  return (
    <section
      data-pod-id={pod.id}
      className={
        "min-w-0 overflow-hidden rounded-lg border bg-surface " +
        (expanded ? "xl:col-span-full " : "") +
        (p.get("global_pod") === pod.id ? "border-primary/50" : "")
      }
      aria-label={pod.name}
    >
      <header className="flex items-center justify-between gap-2 border-b px-3 py-2">
        <div className="flex items-center gap-3">
          <Layers className="size-4 text-primary" />
          <div>
            <h2 className="text-sm font-semibold">
              {pod.ungrouped ? t("topo.ungroupedLocation") : pod.name}
            </h2>
          </div>
        </div>
        <Button
          variant="ghost"
          size="sm"
          onClick={() =>
            set({
              global_pod: pod.id,
              global_detail: expanded ? null : pod.id,
              [rowName]: null,
              [columnName]: null,
              member: null,
              member_cursor: null,
            })
          }
        >
          {expanded ? t("topo.locationOverview") : t("topo.localStructure")}
          <ArrowUpRight className="size-3" />
        </Button>
      </header>
      {!showMatrix && !pod.ungrouped && (
        <div className="divide-y px-4">
          {pod.racks.map((rack) => (
            <div key={rack.group_id} className="py-3">
              <RackIndex
                compact
                source={source}
                row={{
                  id: rack.ci_id!,
                  label: rack.label,
                  kind: "rack",
                  role: null,
                }}
                known={summaries.find((r) => r.rack_id === rack.ci_id)}
                pod={pod}
                set={set}
              />
            </div>
          ))}
        </div>
      )}
      {showMatrix && !pod.ungrouped && <QueryState query={query} />}
      {mixedLocations ? (
        <div className="px-4 py-4 text-sm text-muted-foreground">
          {t("topo.noRackPlacement")}
        </div>
      ) : (
        showMatrix &&
        query.data && (
          <>
            <div className="flex items-center justify-between gap-2 border-b px-4 py-2 text-xs text-muted-foreground">
              <span>{expanded ? "Server" : "Rack"} × Leaf</span>
              <span>
                当前窗口{" "}
                {query.data.cells.reduce((n, c) => n + c.connection_count, 0)}{" "}
                连接 · {query.data.rows?.total ?? 0}{" "}
                {expanded ? "台服务器" : "个机柜"} /{" "}
                {query.data.columns?.total ?? 0} 台 Leaf
              </span>
            </div>
            <div className="max-h-[330px] overflow-auto">
              <table className="w-full border-separate border-spacing-0 text-xs">
                <thead className="sticky top-0 z-20 bg-surface">
                  <tr>
                    <th className="sticky left-0 z-30 min-w-36 border-b border-r bg-surface px-3 py-2 text-left font-medium">
                      {expanded
                        ? t("topo.serverLabel")
                        : t("topo.registeredServers")}
                    </th>
                    {columns.map((col) => {
                      const name = col.label.split("-");
                      const main = name.pop();
                      return (
                        <th
                          key={col.id}
                          className="min-w-16 max-w-24 border-b px-1 py-2 text-center font-medium"
                          title={col.label}
                        >
                          <Button
                            variant="ghost"
                            size="sm"
                            className="h-auto max-w-24 truncate px-1 text-xs"
                            onClick={() =>
                              set({ selected: col.id, selected_kind: "asset" })
                            }
                          >
                            <span className="truncate">{main}</span>
                          </Button>
                        </th>
                      );
                    })}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row) => (
                    <tr key={row.id}>
                      <th className="sticky left-0 z-10 border-b border-r bg-surface px-3 py-1 text-left font-normal">
                        {expanded ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            className="h-auto max-w-52 justify-start whitespace-normal px-0 text-left"
                            onClick={() =>
                              set({
                                selected: row.id,
                                selected_kind: "asset",
                                global_pod: pod.id,
                              })
                            }
                          >
                            {row.label}
                          </Button>
                        ) : (
                          <RackIndex
                            source={source}
                            row={row}
                            known={summaries.find((s) => s.rack_id === row.id)}
                            pod={pod}
                            set={set}
                          />
                        )}
                      </th>
                      {columns.map((col) => {
                        const cells = cellMap.get(row.id + "|" + col.id) ?? [];
                        return (
                          <td
                            key={col.id}
                            className={
                              "border-b px-1 py-2 text-center " +
                              (cells.some(
                                (c) => c.member_query_ref === p.get("member"),
                              )
                                ? "bg-primary/10"
                                : "")
                            }
                          >
                            {cells.length ? (
                              <div className="flex justify-center gap-1">
                                {cells.map((cell) => (
                                  <Button
                                    key={cell.member_query_ref}
                                    variant={
                                      p.get("member") === cell.member_query_ref
                                        ? "secondary"
                                        : "ghost"
                                    }
                                    size="sm"
                                    className="h-7 min-w-8 px-1 font-mono text-xs text-primary"
                                    title={`${cell.connection_count}连接 / ${cell.cable_count ?? "?"}线缆${cell.media_type !== "unknown" ? " · " + cell.media_type : ""}`}
                                    onClick={() =>
                                      select(
                                        cell,
                                        pod.ciId ?? source.source.root_id,
                                      )
                                    }
                                  >
                                    {cell.connection_count}
                                  </Button>
                                ))}
                              </div>
                            ) : (
                              <span className="text-muted-foreground">
                                {query.data.window_complete ? "·" : "—"}
                              </span>
                            )}
                          </td>
                        );
                      })}
                    </tr>
                  ))}
                </tbody>
              </table>
              {!rows.length && (
                <p className="p-6 text-sm text-muted-foreground">
                  {t("topo.noRegisteredObjects")}
                </p>
              )}
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2">
              <span className="text-xs text-muted-foreground">
                行 {rows.length}/{query.data.rows?.total} · 列 {columns.length}/
                {query.data.columns?.total}
              </span>
              <div className="flex gap-2">
                <AxisPaging
                  source={source}
                  set={set}
                  name={rowName}
                  label={expanded ? "服务器" : "机柜"}
                  window={query.data.rows}
                />
                <AxisPaging
                  source={source}
                  set={set}
                  name={columnName}
                  label="Leaf"
                  window={query.data.columns}
                />
              </div>
            </div>
          </>
        )
      )}
      {uplinks.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 border-t px-3 py-2">
          <span className="text-xs text-muted-foreground">
            {t("topo.uplinksLabel")}
          </span>
          {uplinks.map((bundle) => {
            const local = pod.racks.some(
              (r) => r.group_id === bundle.source_group_id,
            )
              ? bundle.source_group_id
              : bundle.target_group_id;
            const remote =
              local === bundle.source_group_id
                ? bundle.target_group_id
                : bundle.source_group_id;
            return (
              <Button
                key={bundle.bundle_id}
                variant={
                  p.get("bundle") === bundle.bundle_id ? "secondary" : "outline"
                }
                size="sm"
                className="h-7 text-xs"
                onClick={() =>
                  set({
                    bundle: bundle.bundle_id,
                    member: bundle.member_query_ref,
                    member_root: source.source.root_id ?? null,
                    member_cursor: null,
                    selected: null,
                  })
                }
              >
                {groupLabels.get(local) ?? "位置"} ↔{" "}
                {groupLabels.get(remote) ?? "未落位"} · {bundle.cable_count}{" "}
                线缆
              </Button>
            );
          })}
        </div>
      )}
      {expanded && (
        <div className="border-t px-4 py-3">
          <div className="mb-2 text-xs font-semibold text-muted-foreground">
            {t("topo.directory")}
          </div>
          <div className="flex flex-wrap gap-2">
            {directory.data?.nodes
              .filter((n) => n.asset.asset_type !== "rack")
              .map((n) => (
                <Button
                  key={n.asset.asset_id}
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    set({ selected: n.asset.asset_id, selected_kind: "asset" })
                  }
                >
                  {n.asset.display_name}
                </Button>
              ))}
            {unplaced.data?.groups
              ?.filter((g) => g.parent_group_id === "unplaced" && g.ci_id)
              .map((g) => (
                <Button
                  key={g.group_id}
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    set({ selected: g.ci_id!, selected_kind: "asset" })
                  }
                >
                  {g.label}
                </Button>
              ))}
          </div>
          {directory.data && (
            <Pager
              more={directory.data.has_more}
              cursor={directory.data.next_cursor}
              name="global_directory_cursor"
              set={set}
            />
          )}
          {unplaced.data?.has_more && (
            <Pager
              more
              cursor={unplaced.data.next_cursor}
              set={set}
              name="global_unplaced_cursor"
            />
          )}
        </div>
      )}
    </section>
  );
}
function RackIndex({
  source,
  row,
  known,
  pod,
  set,
  compact = false,
}: {
  source: Source;
  row: S["TopologyAxisItem"];
  compact?: boolean;
  known?: S["TopologyRackSummary"];
  pod: Pod;
  set: SetView;
}) {
  const { t } = useTranslation();
  const detail = useSubgraph(
    source,
    { view: "racks", root_id: row.id, limit: 1 },
    !known,
  );
  const summary = known ?? detail.data?.rack_summaries?.[0];
  const devices = summary?.placement_preview ?? [];
  return (
    <div className="flex min-h-9 flex-wrap items-center gap-2">
      <Button
        variant="ghost"
        size="sm"
        className="h-auto min-w-6 justify-start px-0 font-semibold"
        aria-label={row.label}
        title={row.label}
        onClick={() =>
          set({
            view: "racks",
            rack: row.id,
            mode: "spatial",
            selected: null,
            member_cursor: null,
            mapping_cursor: null,
            port_cursor: null,
          })
        }
      >
        {compact ? (
          <Layers className="size-4 text-muted-foreground" />
        ) : (
          row.label
        )}
      </Button>
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-1">
        {devices.map((server) => (
          <Button
            key={server.asset_id}
            variant={
              source.params.get("selected") === server.asset_id
                ? "secondary"
                : "ghost"
            }
            className="size-7 rounded-md border border-border bg-muted/30 p-1 text-primary"
            title={`${server.display_name} · U${server.u_start}`}
            aria-label={server.display_name}
            onClick={() =>
              set({
                selected: server.asset_id,
                selected_kind: "asset",
                global_pod: pod.id,
              })
            }
          >
            {server.asset_type === "server" ? (
              <Server className="size-4" />
            ) : server.asset_type === "switch" ? (
              <Network className="size-4" />
            ) : (
              <Layers className="size-4" />
            )}
          </Button>
        ))}
        {summary && summary.device_count > devices.length && (
          <span className="text-xs text-muted-foreground">
            +{summary.device_count - devices.length}
          </span>
        )}
        {summary && (
          <span className="mt-2 block w-full text-xs text-muted-foreground">
            {t("topo.serverLabel")} {summary.server_count} ·{" "}
            {t("topo.switchCount", { count: summary.switch_count })}
            {summary.expected_gpu_count != null && (
              <>
                {" "}
                · {t("topo.expectedGpuLabel")} {summary.expected_gpu_count}
              </>
            )}
          </span>
        )}
        {summary?.device_count === 0 && (
          <span className="text-xs text-muted-foreground">—</span>
        )}
        {!summary && (
          <span className="text-xs text-muted-foreground">
            {detail.isPending ? "…" : t("topo.notLoaded")}
          </span>
        )}
      </div>
    </div>
  );
}
