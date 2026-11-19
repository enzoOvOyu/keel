import { useMemo } from "react";
import {
  ReactFlow,
  ReactFlowProvider,
  Background,
  Controls,
  type Node,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Server, Box, ArrowUpRight } from "lucide-react";
import { Choice } from "./InteractiveFields";
import { ErrorNotice } from "../admin/common";
import {
  type PlanningRecord,
  type PlanningRun,
  type PlanningSolution,
  usePlanningRecords,
  recordRows,
  useReviewText,
  power,
} from "./planning-review-data";
type RackNode = Node<
  {
    record: PlanningRecord;
    metric?: PlanningSolution["racks"][number];
    active: boolean;
    constrained: boolean;
    select: () => void;
  },
  "rack"
>;
function RackDrawing({ data }: NodeProps<RackNode>) {
  const { w } = useReviewText();
  return (
    <button
      onClick={(e) => {
        e.stopPropagation();
        data.select();
      }}
      className={`nodrag flex h-full w-full flex-col items-center justify-center gap-2 rounded-md border-2 bg-card p-2 text-center shadow-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${data.active ? "border-primary bg-primary/5" : "border-border hover:border-primary/50"}`}
      aria-label={data.record.label}
      aria-pressed={data.active}
    >
      <Server className="size-5 text-primary" />
      <b className="max-w-full truncate text-xs">{data.record.label}</b>
      {data.constrained && (
        <span className="rounded bg-primary/10 px-1.5 text-[10px] font-medium text-primary">
          {w("约束组", "Selected group")}
        </span>
      )}
      <span className="text-[11px] text-muted-foreground">
        {data.metric
          ? `${data.metric.device_count} ${w("个资产", "assets")} · ${data.record.rack_capacity_u == null ? w("U位未知", "U unknown") : `${data.metric.used_u} U`}`
          : w("备用机柜", "Standby")}
      </span>
      <div className="h-1 w-full overflow-hidden rounded bg-muted">
        <div
          className="h-full bg-primary/70"
          style={{
            width: `${data.record.rack_layout?.height_u ? Math.min(100, ((data.metric?.used_u || 0) / data.record.rack_layout.height_u) * 100) : 0}%`,
          }}
        />
      </div>
    </button>
  );
}
const nodeTypes = { rack: RackDrawing };
const roomKey = (r: PlanningRecord) =>
  JSON.stringify([r.resource?.site || "", r.resource?.room || ""]);

export function PlanningPlacementCanvas({
  planId,
  runId,
  solution,
  resources,
  constrainedGroups,
  group,
  onGroup,
  rackId,
  onRack,
  room,
  onRoom,
  hasMore,
  onMore,
}: {
  planId: string;
  runId: string;
  solution: PlanningSolution;
  resources: PlanningRecord[];
  constrainedGroups: NonNullable<PlanningRun["matched_groups"]>;
  group: string;
  onGroup: (v: string) => void;
  rackId: string;
  onRack: (v: string) => void;
  room: string;
  onRoom: (v: string) => void;
  hasMore: boolean;
  onMore: () => void;
}) {
  const { w, name } = useReviewText();
  const selectedGroup = constrainedGroups.find((g) => g.group_key === group);
  const groupPlacements = usePlanningRecords(
    planId,
    runId,
    solution.solution_key,
    selectedGroup?.asset_type === "rack_scale_system" ? "device" : "placement",
    { group },
    !!selectedGroup,
  );
  const groupPages = groupPlacements.data?.pages;
  const groupRows = useMemo(
    () => recordRows(groupPages).filter((r) => r.rack_key && !r.parent_label),
    [groupPages],
  );
  const targetRack = usePlanningRecords(
    planId,
    runId,
    solution.solution_key,
    "resource",
    { rack: rackId },
    !!rackId && !resources.some((r) => r.label === rackId),
  );
  const requestedRack = targetRack.data?.pages[0]?.items[0];
  const visibleResources = useMemo(
    () =>
      requestedRack && !resources.some((r) => r.label === requestedRack.label)
        ? [...resources, requestedRack]
        : resources,
    [requestedRack, resources],
  );
  const target = visibleResources.find((r) => r.label === rackId);
  const rooms = useMemo(
    () => [
      ...new Map(
        visibleResources.map((r) => [
          roomKey(r),
          [r.resource?.site, r.resource?.room].filter(Boolean).join(" / ") ||
            w("未登记机房", "Unassigned room"),
        ]),
      ).entries(),
    ],
    [visibleResources, w],
  );
  const currentRoom = rooms.some(([k]) => k === room)
    ? room
    : target
      ? roomKey(target)
      : rooms[0]?.[0] || "";
  const members = useMemo(
    () =>
      visibleResources
        .filter((r) => roomKey(r) === currentRoom)
        .sort(
          (a, b) =>
            (a.resource?.row || "").localeCompare(b.resource?.row || "") ||
            (a.resource?.row_order || 0) - (b.resource?.row_order || 0) ||
            a.label.localeCompare(b.label),
        ),
    [visibleResources, currentRoom],
  );
  const roomMetrics = solution.racks.filter((m) =>
    members.some((r) => r.label === m.rack_key),
  );
  const selected =
    members.find((r) => r.label === rackId) ||
    members.find((r) => solution.racks.some((m) => m.rack_key === r.label)) ||
    members[0];
  const placements = usePlanningRecords(
    planId,
    runId,
    solution.solution_key,
    "device",
    { rack: selected?.label },
    !!selected,
  );
  const placementRows = usePlanningRecords(
    planId,
    runId,
    solution.solution_key,
    "placement",
    { rack: selected?.label },
    !!selected,
  );
  const byAsset = new Map(
    recordRows(placementRows.data?.pages).map((r) => [r.label, r]),
  );
  const devices = recordRows(placements.data?.pages).map((d) => ({
    ...d,
    ...byAsset.get(d.label),
  }));
  const metric = solution.racks.find((r) => r.rack_key === selected?.label);
  const nodes = useMemo<RackNode[]>(() => {
    const groupRackKeys = new Set(groupRows.map((r) => r.rack_key));
    return members.map((r, i) => ({
      id: r.record_key,
      type: "rack",
      position: {
        x: r.rack_layout?.x_m != null ? r.rack_layout.x_m * 180 : (i % 8) * 140,
        y:
          r.rack_layout?.y_m != null
            ? r.rack_layout.y_m * 180
            : Math.floor(i / 8) * 240,
      },
      style: {
        width: r.rack_layout?.width_m
          ? Math.max(86, r.rack_layout.width_m * 180)
          : 110,
        height: r.rack_layout?.depth_m
          ? Math.max(140, r.rack_layout.depth_m * 180)
          : 180,
      },
      data: {
        record: r,
        metric: solution.racks.find((m) => m.rack_key === r.label),
        active: r.label === selected?.label,
        constrained: groupRackKeys.has(r.label),
        select: () => onRack(r.label),
      },
    }));
  }, [members, solution.racks, selected?.label, groupRows, onRack]);
  const capacity = selected?.rack_layout?.height_u;
  const nominalBudget = selected?.resource?.available_power_w;
  const knownPower = metric?.planning_power_w;
  return (
    <div>
      <div className="flex flex-wrap items-end justify-between gap-3 border-b px-5 py-4">
        <div>
          <h3 className="font-semibold">
            {w("机房布局与设备落位", "Room layout & placement")}
          </h3>
          <p className="mt-1 text-xs text-muted-foreground">
            {w("已加载", "Loaded")} {members.length} {w("个机柜", "racks")} ·{" "}
            {roomMetrics.length} {w("个使用中", "in use")} ·{" "}
            {roomMetrics.reduce((n, r) => n + r.device_count, 0)}{" "}
            {w("个资产已分配到机柜", "assets assigned to racks")}
          </p>
        </div>
        <div className="flex flex-wrap gap-3">
          {constrainedGroups.length > 0 && (
            <Choice
              label={w("落位约束组", "Placement constraint group")}
              value={selectedGroup?.group_key ?? ""}
              onChange={onGroup}
              options={[
                ["", w("定位约束组", "Locate constrained group")],
                ...constrainedGroups.map((g): [string, string] => [
                  g.group_key,
                  g.group_key,
                ]),
              ]}
            />
          )}
          <div className="min-w-48">
            <Choice
              label={w("机房", "Room")}
              value={currentRoom}
              onChange={onRoom}
              options={rooms}
            />
          </div>
        </div>
      </div>
      {selectedGroup && (
        <div className="space-y-2 border-b bg-muted/20 px-5 py-3">
          <h4 className="text-sm font-medium">
            {w("实际规划落位", "Resulting planned positions")} · {group}
          </h4>
          <ErrorNotice error={groupPlacements.error || targetRack.error} />
          {groupPlacements.isPending ? (
            <Skeleton className="h-8 w-48" />
          ) : groupRows.length ? (
            <div className="flex max-h-32 flex-wrap gap-2 overflow-auto">
              {groupRows.map((r) => (
                <Button
                  key={r.record_key}
                  size="sm"
                  variant={
                    r.rack_key === selected?.label ? "secondary" : "outline"
                  }
                  onClick={() => onRack(r.rack_key!)}
                >
                  {r.label} · {r.rack_key}
                  {r.u_start != null && ` · U${r.u_start}`}
                  <ArrowUpRight className="size-3" />
                </Button>
              ))}
              {groupPlacements.hasNextPage && (
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={groupPlacements.isFetchingNextPage}
                  onClick={() => void groupPlacements.fetchNextPage()}
                >
                  {w("更多落位", "More positions")}
                </Button>
              )}
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">
              {w("该组暂无落位记录。", "No placement records for this group.")}
            </p>
          )}
        </div>
      )}
      <div className="grid min-h-[530px] xl:grid-cols-[minmax(0,1fr)_350px]">
        <div className="relative min-h-[530px] bg-muted/20">
          <ReactFlowProvider>
            <ReactFlow
              key={currentRoom}
              nodes={nodes}
              edges={[]}
              nodeTypes={nodeTypes}
              fitView
              fitViewOptions={{ padding: 0.22, maxZoom: 1.1 }}
              minZoom={0.2}
              maxZoom={2}
              nodesDraggable={false}
              nodesConnectable={false}
              elementsSelectable={false}
              onNodeClick={(_, node) => node.data.select()}
              proOptions={{ hideAttribution: true }}
            >
              <Background gap={22} />
              <Controls showInteractive={false} />
            </ReactFlow>
          </ReactFlowProvider>
          <div className="absolute left-4 top-4 rounded-md border bg-card/95 px-3 py-2 text-xs shadow-sm">
            {w("规划平面", "Planning layout")}
            <span className="ml-2 text-muted-foreground">
              {members.every((r) => r.rack_layout?.x_m != null)
                ? w("依据已输入的机柜空间", "Using declared rack geometry")
                : w(
                    "部分空间未提供，位置仅示意",
                    "Some positions are schematic",
                  )}
            </span>
          </div>
          {hasMore && (
            <Button
              variant="outline"
              className="absolute bottom-4 right-4"
              onClick={onMore}
            >
              {w("载入更多机柜", "Load more racks")}
            </Button>
          )}
        </div>
        <div className="border-t bg-card p-5 xl:border-l xl:border-t-0">
          {selected ? (
            <>
              <div className="flex items-start justify-between">
                <div>
                  <div className="text-xs text-muted-foreground">
                    {w("当前机柜", "Selected rack")}
                  </div>
                  <h4 className="mt-1 text-lg font-semibold">
                    {selected.label}
                  </h4>
                </div>
                <Badge variant="outline">
                  {metric ? w("使用中", "In use") : w("备用", "Standby")}
                </Badge>
              </div>
              <div className="mt-3 text-xs text-muted-foreground">
                {[
                  selected.resource?.site,
                  selected.resource?.room,
                  selected.resource?.row,
                ]
                  .filter(Boolean)
                  .join(" / ")}
              </div>
              <div className="my-4 grid grid-cols-2 gap-4 rounded-lg bg-muted/40 p-3">
                <div>
                  <span className="text-xs text-muted-foreground">
                    {w("U位占用", "U occupancy")}
                  </span>
                  <p className="mt-1 font-medium">
                    {capacity == null ? "—" : (metric?.used_u ?? 0)} /{" "}
                    {capacity ?? "—"} U
                  </p>
                </div>
                <div>
                  <span className="text-xs text-muted-foreground">
                    {w("规划负载 / 现场上限", "Planned / site ceiling")}
                  </span>
                  <p className="mt-1 text-sm font-medium">
                    {power(knownPower)} / {power(nominalBudget)}
                  </p>
                </div>
              </div>
              {metric?.power_coverage === "partial" && (
                <p className="mb-4 text-xs text-warning">
                  {w(
                    "部分设备功耗未提供，不能视为零负载。",
                    "Some device power is unavailable; missing is not zero.",
                  )}
                </p>
              )}
              {metric?.power_basis === "reference_estimate" && (
                <p className="mb-4 text-xs text-warning">
                  {w(
                    "含型号功耗参考值，厂商最大功耗待确认。",
                    "Includes catalog power estimates. Vendor maximums remain unconfirmed.",
                  )}
                </p>
              )}
              <div className="flex gap-3">
                {capacity != null && capacity > 0 && (
                  <div
                    className="relative w-12 shrink-0 rounded border bg-muted/40"
                    style={{ height: Math.max(300, capacity * 6) }}
                    aria-label={w("机柜U位预览", "Rack U preview")}
                  >
                    {devices.map((d) =>
                      d.u_start != null && d.u_height != null ? (
                        <div
                          key={d.record_key}
                          title={`${d.label} · U${d.u_start}`}
                          className="absolute left-1 right-1 overflow-hidden rounded-sm border border-primary/40 bg-primary/20"
                          style={{
                            bottom: `${((d.u_start - 1) / capacity) * 100}%`,
                            height: `${(d.u_height / capacity) * 100}%`,
                          }}
                        />
                      ) : null,
                    )}
                  </div>
                )}
                <div className="max-h-[380px] min-w-0 flex-1 space-y-2 overflow-auto">
                  <ErrorNotice error={placements.error} />
                  {placements.isPending && <Skeleton className="h-32" />}
                  {devices.map((d) => (
                    <div
                      key={d.record_key}
                      className={`rounded-md border p-2.5 text-xs ${selectedGroup && d.group_key === group ? "border-primary/50 bg-primary/5" : ""}`}
                    >
                      <div className="truncate font-medium" title={d.label}>
                        {d.label}
                      </div>
                      <div className="mt-1 text-muted-foreground">
                        {name(d.asset_type)}
                      </div>
                      {d.parent_label && (
                        <div
                          className="mt-1 truncate text-muted-foreground"
                          title={d.parent_label}
                        >
                          {w("所属", "Part of")}: {d.parent_label}
                        </div>
                      )}
                      <div className="mt-1 text-muted-foreground">
                        {d.asset_type === "rack_scale_system"
                          ? w(
                              "整柜系统 · 独占规划位置",
                              "Rack-scale system · dedicated position",
                            )
                          : d.u_start != null && d.u_height != null
                            ? `U${d.u_start}–${d.u_start + d.u_height - 1} · ${name(d.mounting_face)}`
                            : d.parent_label
                              ? w(
                                  "内部设备 · 具体U位未提供",
                                  "Assembly member · U position not supplied",
                                )
                              : w("位置未提供", "Position not supplied")}
                      </div>
                      <div className="mt-1 text-muted-foreground">
                        {power(d.planning_power_w)}
                        {d.power_basis === "reference_estimate" &&
                          w("（参考估算）", " (estimate)")}
                      </div>
                    </div>
                  ))}
                  {!placements.isPending && !devices.length && (
                    <div className="py-10 text-center text-xs text-muted-foreground">
                      <Box className="mx-auto mb-2 size-6" />
                      {w(
                        "本方案未在该柜安排设备",
                        "No devices assigned to this rack",
                      )}
                    </div>
                  )}
                  {placements.hasNextPage && (
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => void placements.fetchNextPage()}
                      disabled={placements.isFetchingNextPage}
                    >
                      {w("继续查看设备", "More devices")}
                      <ArrowUpRight className="size-3" />
                    </Button>
                  )}
                </div>
              </div>
              <details className="mt-4 border-t pt-3 text-xs">
                <summary className="cursor-pointer font-medium">
                  {w("空间与供电条件", "Space & supply")}
                </summary>
                <dl className="mt-3 space-y-2 text-muted-foreground">
                  <div>
                    {w("占地", "Footprint")}:{" "}
                    {selected.rack_layout?.width_m ?? "—"} ×{" "}
                    {selected.rack_layout?.depth_m ?? "—"} m
                  </div>
                  <div>
                    {w("供电方式", "Supply")}:{" "}
                    {(
                      {
                        three_phase_ac: w("三相交流", "Three-phase AC"),
                        single_phase_ac: w("单相交流", "Single-phase AC"),
                        dc: w("直流", "DC"),
                      } as Record<string, string>
                    )[selected.resource?.power_supply_type || ""] ||
                      w("未提供", "Not provided")}{" "}
                    · {selected.resource?.input_voltage_v ?? "—"} V
                  </div>
                  <div>
                    {w("A/B双路", "A/B feeds")}:{" "}
                    {selected.resource?.dual_feed == null
                      ? w("未提供", "Not provided")
                      : selected.resource.dual_feed
                        ? w("已声明", "Declared")
                        : w("否", "No")}
                  </div>
                  <div>
                    {w("可用U区间", "Available U")}:{" "}
                    {selected.resource?.available_u
                      .map((v) => `${v.start}–${v.start + v.height - 1} U`)
                      .join(", ")}
                  </div>
                </dl>
              </details>
            </>
          ) : (
            <p className="text-sm text-muted-foreground">
              {w("暂无机柜资源", "No rack resources")}
            </p>
          )}
        </div>
      </div>
    </div>
  );
}
