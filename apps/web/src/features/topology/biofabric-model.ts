import type { S } from "./query";

export type BioWindow = S["TopologyBioFabricWindow"];
export type BioColumn = S["TopologyBioFabricColumn"];
export type BioRow = S["TopologyBioFabricRow"];

export const bioLabelWidth = 226;
export const bioRowPitch = 25;
export const bioColumnPitch = 19;
export const bioPad = 18;

export function bioTile(offset: number, size: number, pitch: number) {
  const block = 24;
  const start = Math.max(
    0,
    Math.floor((offset - bioPad) / pitch / block) * block - block,
  );
  const count = Math.min(
    160,
    Math.ceil(size / pitch / block) * block + block * 2,
  );
  return { start, count };
}

export function bioGeometry(
  window: BioWindow,
  zoom: number,
  left: number,
  top: number,
  width: number,
  height: number,
) {
  const columnPitch = bioColumnPitch * zoom;
  const rowPitch = bioRowPitch * zoom;
  const x = (column: number) => bioPad + columnPitch * (column + 0.5) - left;
  const y = (row: number) => bioPad + rowPitch * (row + 0.5) - top;
  const rows = window.rows.filter(({ row }) => y(row) >= 0 && y(row) <= height);
  const columns = window.columns.filter(
    (edge) =>
      x(edge.column) >= 0 &&
      x(edge.column) <= width &&
      y(edge.last_row) +
        (edge.first_row === edge.last_row ? rowPitch / 2 : 0) >=
        0 &&
      y(edge.first_row) <= height,
  );
  return { x, y, rows, columns, columnPitch, rowPitch };
}

export type BioGeometry = ReturnType<typeof bioGeometry>;

export function bioHit(geometry: BioGeometry, x: number, y: number) {
  const edge = geometry.columns.find(
    ({ column }) =>
      Math.abs(x - geometry.x(column)) < Math.min(7, geometry.columnPitch / 2),
  );
  if (!edge) return;
  const upper = geometry.y(edge.first_row);
  const lower = geometry.y(edge.last_row);
  const threshold = Math.min(7, geometry.rowPitch / 2);
  if (Math.abs(y - upper) <= threshold)
    return { edge, device: edge.first_device_id };
  if (edge.last_device_id && Math.abs(y - lower) <= threshold)
    return { edge, device: edge.last_device_id };
  if (y > upper && y <= lower + (upper === lower ? geometry.rowPitch / 2 : 0))
    return { edge };
}
