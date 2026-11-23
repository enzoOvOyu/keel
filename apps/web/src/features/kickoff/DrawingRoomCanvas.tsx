import { useMemo } from "react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { RoomDimensionCanvas } from "./RoomDimensionCanvas";

type S = components["schemas"];
type Box = S["KickoffDrawingBox"];
type Room = S["KickoffDrawingRoom"];
type Rack = S["KickoffDrawingRack"];
type Clearance = S["KickoffDrawingClearance"];

export function isNonRack(rack: Rack) {
  return rack.kind === "reserved_space" || rack.kind === "mechanical_equipment";
}

export function drawingPlanBox(room: Room, rack: Rack): Box {
  if (rack.plan_box) return rack.plan_box;
  const b = rack.box;
  const area = room.box;
  return room.row_axis === "y"
    ? {
        x: b.y - area.y,
        y: area.x + area.width - b.x - b.width,
        width: b.height,
        height: b.width,
      }
    : { ...b, x: b.x - area.x, y: b.y - area.y };
}

export function drawingClearanceKey(clearance: Clearance) {
  return clearance.row_a + "/" + clearance.row_b;
}

function sheetLocal(room: Room, b: Box): Box {
  return { ...b, x: b.x - room.box.x, y: b.y - room.box.y };
}

function planToSheet(room: Room, b: Box): Box {
  return room.row_axis === "y"
    ? {
        x: room.box.width - b.y - b.height,
        y: b.x,
        width: b.height,
        height: b.width,
      }
    : b;
}

export function drawingFrontEdge(
  axis: Room["row_axis"],
  facing?: S["KickoffDrawingRow"]["facing"],
): "left" | "right" | "top" | "bottom" | undefined {
  if (!facing) return undefined;
  const positive = facing === "positive_y";
  return axis === "y"
    ? positive
      ? "left"
      : "right"
    : positive
      ? "bottom"
      : "top";
}

const noHighlights = new Set<string>();
const noAssetCounts = new Map<string, number>();

export function DrawingRoomCanvas({
  room,
  metersPerPoint,
  selected,
  excluded,
  labels,
  onSelect,
  selectedFeature,
  onSelectFeature,
}: {
  room: Room;
  metersPerPoint?: number;
  selected?: string;
  excluded: ReadonlySet<string>;
  labels: Record<string, string>;
  onSelect: (key: string) => void;
  selectedFeature?: string;
  onSelectFeature: (key: string) => void;
}) {
  const { t } = useTranslation();
  const data = useMemo(() => {
    const racks = room.rows.flatMap((row, i) =>
      row.racks.map((r, j) => {
        const box = sheetLocal(room, r.box);
        const metric = metersPerPoint
          ? {
              x_m: box.x * metersPerPoint,
              y_m: box.y * metersPerPoint,
              width_m: box.width * metersPerPoint,
              depth_m: box.height * metersPerPoint,
            }
          : {};
        return {
          ...metric,
          resource_key: r.key,
          row_index: i,
          slot_index: j,
          displayLabel: (labels[r.key] ?? r.label ?? "").trim(),
          drawing_box: box,
          excluded: excluded.has(r.key) || isNonRack(r),
          frontEdge: drawingFrontEdge(room.row_axis, row.facing),
        };
      }),
    );
    return {
      geometry_complete: !!metersPerPoint,
      extent_width_m: metersPerPoint
        ? Math.max(0, ...racks.map((r) => r.x_m! + r.width_m!))
        : undefined,
      extent_depth_m: metersPerPoint
        ? Math.max(0, ...racks.map((r) => r.y_m! + r.depth_m!))
        : undefined,
      specification: {
        row_counts: room.rows.map((row) => row.racks.length),
        row_names: room.rows.map((row) => row.key),
      },
      aisles: [],
      drawingSpace: {
        axis: room.row_axis,
        metersPerPoint,
        clearances: (room.row_clearances || []).map((gap) => ({
          box: planToSheet(room, gap.box),
          key: drawingClearanceKey(gap),
          kind: gap.kind,
          widthM: metersPerPoint ? gap.box.height * metersPerPoint : undefined,
        })),
        features: (room.spatial_features || []).map((feature) => ({
          ...feature,
          box: sheetLocal(room, feature.source_box),
        })),
      },
      racks,
    };
  }, [room, metersPerPoint, excluded, labels]);
  return (
    <div>
      <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-card px-4 py-2 text-xs">
        <div className="flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground">
          {data.drawingSpace.clearances.some((a) => a.kind === "cold") && (
            <span className="flex items-center gap-1.5">
              <i
                aria-hidden
                className="size-2.5 rounded-sm border border-info/40 bg-info/20"
              />
              {t("roomDrawing.aisle.cold")}
            </span>
          )}
          {data.drawingSpace.clearances.some((a) => a.kind === "hot") && (
            <span className="flex items-center gap-1.5">
              <i
                aria-hidden
                className="size-2.5 rounded-sm border border-warning/45 bg-warning/20"
              />
              {t("roomDrawing.aisle.hot")}
            </span>
          )}
          {data.drawingSpace.features.length > 0 && (
            <span className="flex items-center gap-1.5">
              <i
                aria-hidden
                className="size-2.5 rounded-sm border border-dashed border-warning"
              />
              {t("roomDrawing.routingBarrier")}
            </span>
          )}
          {room.rows.some((row) => row.facing) && (
            <span className="flex items-center gap-1.5">
              <i aria-hidden className="h-0.5 w-3 rounded-full bg-info" />
              {t("roomDrawing.frontGuide")}
            </span>
          )}
        </div>
        {metersPerPoint && (
          <span className="tabular-nums text-muted-foreground">
            {t("roomDrawing.footprint", {
              width: (room.box.width * metersPerPoint).toFixed(2),
              depth: (room.box.height * metersPerPoint).toFixed(2),
            })}
          </span>
        )}
      </div>
      <RoomDimensionCanvas
        data={data}
        selection={{
          active: selected,
          highlighted: noHighlights,
          counts: noAssetCounts,
          select: onSelect,
          activeFeature: selectedFeature,
          selectFeature: onSelectFeature,
        }}
      />
    </div>
  );
}
