import { useMemo, type ComponentProps } from "react";
import type { components } from "@keel/api-client/schema";
import { RoomDimensionCanvas } from "./RoomDimensionCanvas";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Box, ArrowUpRight } from "lucide-react";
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
type RoomDrawing = ComponentProps<typeof RoomDimensionCanvas>["data"];
type RoomLayouts = NonNullable<
  components["schemas"]["KickoffInteractiveInput"]["room_layouts"]
>;
const resourceKey = (r: PlanningRecord) => r.rack_key ?? r.label;

function reviewRoomDrawing(
  members: PlanningRecord[],
  layouts: RoomLayouts,
  partial: boolean,
): RoomDrawing {
  const layoutId = members[0]?.room_layout_id;
  const oneLayout =
    !!layoutId &&
    members.every((r) => r.room_layout_id === layoutId && r.rack_layout);
  const spec = oneLayout
    ? layouts.find((layout) => layout.layout_id === layoutId)
    : undefined;
  const metric =
    oneLayout &&
    members.every(
      ({ rack_layout: r }) =>
        r?.x_m != null &&
        r.y_m != null &&
        r.width_m != null &&
        r.depth_m != null,
    );
  const schematicRows = new Map<string, number>();
  const rows = new Map<number, RoomDrawing["racks"]>();
  const rowNames: string[] = [];
  const racks = members.map((record, index) => {
    const layout = record.rack_layout;
    const rowName = record.resource?.row;
    const rowKey = rowName || String(Math.floor(index / 8));
    if (!schematicRows.has(rowKey))
      schematicRows.set(rowKey, schematicRows.size);
    const rowIndex = oneLayout ? layout!.row_index : schematicRows.get(rowKey)!;
    const row = rows.get(rowIndex) ?? [];
    const rack = {
      ...layout,
      resource_key: resourceKey(record),
      displayLabel: record.resource?.display_name,
      row_index: rowIndex,
      slot_index: oneLayout ? layout!.slot_index : row.length,
      height_u: record.rack_capacity_u ?? layout?.height_u,
    };
    rowNames[rowIndex] = spec?.row_names?.[rowIndex] || rowName || "";
    row.push(rack);
    rows.set(rowIndex, row);
    return rack;
  });
  const aisles: RoomDrawing["aisles"] = [];
  const importedDrawing = spec?.drawing;
  if (oneLayout && !importedDrawing)
    for (const [row, before] of rows) {
      const facing = before[0].facing;
      const after = rows.get(row + 1);
      const nextFacing = after?.[0].facing;
      if (
        !after ||
        !facing ||
        !nextFacing ||
        facing === "unknown" ||
        nextFacing === "unknown"
      )
        continue;
      const kind =
        facing === nextFacing
          ? "service"
          : facing === "positive_y"
            ? "cold"
            : "hot";
      const y = metric
        ? Math.max(...before.map((r) => r.y_m! + r.depth_m!))
        : undefined;
      const clearance =
        y != null
          ? Number((Math.min(...after.map((r) => r.y_m!)) - y).toFixed(2))
          : kind === "service"
            ? spec?.service_aisle_m
            : kind === "cold"
              ? spec?.cold_aisle_m
              : spec?.hot_aisle_m;
      if (clearance == null || clearance > 0)
        aisles.push({
          row_a: row,
          row_b: row + 1,
          kind,
          y_m: y,
          clearance_m: clearance,
        });
    }
  return {
    racks,
    aisles,
    drawingSpace: importedDrawing
      ? {
          axis: "x",
          metersPerPoint: importedDrawing.scale?.meters_per_point,
          clearances: (importedDrawing.row_clearances || []).map((gap) => ({
            key: gap.row_a + "/" + gap.row_b,
            box: gap.box,
            kind: gap.kind,
            widthM: importedDrawing.scale
              ? gap.box.height * importedDrawing.scale.meters_per_point
              : undefined,
          })),
          features: importedDrawing.spatial_features || [],
        }
      : undefined,
    geometry_complete: metric,
    specification: {
      row_counts:
        spec?.row_counts ??
        Array.from(rowNames, (_, row) => rows.get(row)?.length ?? 0),
      row_names: rowNames,
      room_width_m: spec?.room_width_m,
      room_depth_m: spec?.room_depth_m,
      rack_gap_m: spec?.rack_gap_m,
    },
    extent_width_m:
      metric && !partial
        ? Math.max(...racks.map((r) => r.x_m! + r.width_m!))
        : undefined,
    extent_depth_m:
      metric && !partial
        ? Math.max(...racks.map((r) => r.y_m! + r.depth_m!))
        : undefined,
  };
}

const roomKey = (r: PlanningRecord) =>
  JSON.stringify([r.resource?.site || "", r.resource?.room || ""]);

export function PlanningPlacementCanvas({
  planId,
  runId,
  solution,
  resources,
  roomLayouts,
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
  roomLayouts?: RoomLayouts;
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
    !!rackId && !resources.some((r) => resourceKey(r) === rackId),
  );
  const requestedRack = targetRack.data?.pages[0]?.items[0];
  const visibleResources = useMemo(
    () =>
      requestedRack &&
      !resources.some((r) => resourceKey(r) === resourceKey(requestedRack))
        ? [...resources, requestedRack]
        : resources,
    [requestedRack, resources],
  );
  const target = visibleResources.find((r) => resourceKey(r) === rackId);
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
    members.some((r) => resourceKey(r) === m.rack_key),
  );
  const selected =
    members.find((r) => resourceKey(r) === rackId) ||
    members.find((r) =>
      solution.racks.some((m) => m.rack_key === resourceKey(r)),
    ) ||
    members[0];
  const selectedRack = selected && resourceKey(selected);
  const placements = usePlanningRecords(
    planId,
    runId,
    solution.solution_key,
    "device",
    { rack: selectedRack },
    !!selected,
  );
  const placementRows = usePlanningRecords(
    planId,
    runId,
    solution.solution_key,
    "placement",
    { rack: selectedRack },
    !!selected,
  );
  const byAsset = new Map(
    recordRows(placementRows.data?.pages).map((r) => [r.label, r]),
  );
  const devices = recordRows(placements.data?.pages).map((d) => ({
    ...d,
    ...byAsset.get(d.label),
  }));
  const metric = solution.racks.find((r) => r.rack_key === selectedRack);
  const drawing = useMemo(
    () => reviewRoomDrawing(members, roomLayouts ?? [], hasMore),
    [members, roomLayouts, hasMore],
  );
  const rackCounts = useMemo(
    () =>
      new Map(solution.racks.map((rack) => [rack.rack_key, rack.device_count])),
    [solution.racks],
  );
  const highlighted = useMemo(
    () => new Set(groupRows.flatMap((r) => (r.rack_key ? [r.rack_key] : []))),
    [groupRows],
  );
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
                    r.rack_key === selectedRack ? "secondary" : "outline"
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
      <div className="grid gap-4 p-4 xl:grid-cols-[minmax(0,1fr)_minmax(300px,350px)]">
        <div className="min-w-0 self-start overflow-hidden rounded-xl border bg-surface">
          {members.length ? (
            <RoomDimensionCanvas
              key={currentRoom}
              data={drawing}
              selection={{
                active: selectedRack,
                highlighted,
                counts: rackCounts,
                select: onRack,
              }}
            />
          ) : (
            <div className="flex min-h-72 items-center justify-center bg-muted/20 text-sm text-muted-foreground">
              {w("暂无机柜资源", "No rack resources")}
            </div>
          )}
          {hasMore && (
            <div className="flex justify-end border-t px-3 py-2">
              <Button size="sm" variant="outline" onClick={onMore}>
                {w("载入更多机柜", "Load more racks")}
              </Button>
            </div>
          )}
        </div>
        <div className="min-w-0 self-start rounded-xl border bg-surface p-4">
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
                  {metric?.power_basis === "reference_estimate" && (
                    <p className="mt-1 text-xs text-muted-foreground">
                      {w(
                        "已计入型号功耗估算",
                        "Includes catalog power estimates",
                      )}
                    </p>
                  )}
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
              {!!Object.keys(metric?.feed_loads ?? {}).length && (
                <div className="mb-4 grid gap-1.5 text-xs">
                  <p className="font-medium text-muted-foreground">
                    {w("规划回路负载", "Planned load by feed")}
                    {metric?.power_coverage === "feed_estimate" &&
                      ` · ${w("估算", "Estimated")}`}
                  </p>
                  {Object.entries(metric?.feed_loads ?? {}).map(
                    ([feed, watts]) => (
                      <div
                        key={feed}
                        className="flex flex-wrap justify-between gap-2 tabular-nums"
                      >
                        <span>{feed}</span>
                        <span>
                          {power(watts)}
                          {metric?.feed_failover_loads?.[feed] != null && (
                            <span className="ml-2 text-muted-foreground">
                              N−1 {power(metric.feed_failover_loads[feed])}
                            </span>
                          )}
                        </span>
                      </div>
                    ),
                  )}
                </div>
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
                <div className="max-h-[380px] min-w-0 flex-1 divide-y overflow-auto">
                  <ErrorNotice error={placements.error} />
                  {placements.isPending && <Skeleton className="h-32" />}
                  {devices.map((d) => (
                    <div
                      key={d.record_key}
                      className={`px-2 py-2.5 text-xs ${selectedGroup && d.group_key === group ? "bg-primary/5" : ""}`}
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
