import { useMemo } from "react";
import type { components } from "@keel/api-client/schema";
import { RoomDimensionCanvas } from "./RoomDimensionCanvas";

type S = components["schemas"];
type Box = S["KickoffDrawingBox"];
type Room = S["KickoffDrawingRoom"];
type Rack = S["KickoffDrawingRack"];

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

const noHighlights = new Set<string>();
const noAssetCounts = new Map<string, number>();

export function DrawingRoomCanvas({
  room,
  metersPerPoint,
  selected,
  excluded,
  labels,
  onSelect,
}: {
  room: Room;
  metersPerPoint?: number;
  selected?: string;
  excluded: ReadonlySet<string>;
  labels: Record<string, string>;
  onSelect: (key: string) => void;
}) {
  const data = useMemo(() => {
    const racks = room.rows.flatMap((row, i) =>
      row.racks.map((r, j) => {
        const box = drawingPlanBox(room, r);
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
          displayLabel:
            labels[r.key] || r.label || (isNonRack(r) ? "—" : r.key),
          drawing_box: box,
          excluded: excluded.has(r.key) || isNonRack(r),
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
      drawingClearances: (room.row_clearances || []).map((gap) => ({
        box: gap.box,
        key: gap.row_a + "/" + gap.row_b,
        metersPerPoint,
      })),
      racks,
    };
  }, [room, metersPerPoint, excluded, labels]);
  return (
    <RoomDimensionCanvas
      data={data}
      selection={{
        active: selected,
        highlighted: noHighlights,
        counts: noAssetCounts,
        select: onSelect,
      }}
    />
  );
}
