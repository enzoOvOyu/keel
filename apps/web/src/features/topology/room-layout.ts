import type { S } from "./query";
export type RoomRack = S["TopologyRackSummary"];
export function roomFrame(rack: RoomRack): string {
  const s = rack.spatial;
  return s?.coordinate_basis === "kickoff_room_layout" &&
    s.layout_id &&
    s.x_m != null &&
    s.y_m != null
    ? s.layout_id
    : "schematic";
}
export function roomGeometry(rack: RoomRack, slot: number) {
  const s = rack.spatial;
  const positioned = roomFrame(rack) !== "schematic";
  const width = s?.width_m ?? 0.6;
  const depth = s?.depth_m ?? 1.2;
  const height = s?.height_m ?? 2.2;
  return {
    width,
    depth,
    height,
    x: positioned ? s!.x_m! + width / 2 : (slot % 6) * 1.7,
    z: positioned ? s!.y_m! + depth / 2 : Math.floor(slot / 6) * 2.1,
    rotation: s?.facing === "negative_y" ? Math.PI : 0,
    dimensionsKnown:
      s?.width_m != null && s?.depth_m != null && s?.height_m != null,
  };
}
