import { useEffect, useRef, useState } from "react";
import { Application, Graphics } from "pixi.js";
import type { BioColumn, BioGeometry } from "./biofabric-model";

export function bioColor(edge: BioColumn) {
  if (edge.status === "incomplete") return 0xc17833;
  if (edge.network_kind === "storage") return 0x1a9877;
  if (edge.network_kind === "storage_shared") return 0x5d841c;
  if (edge.network_kind === "inband") return 0x198899;
  if (edge.network_kind === "oob") return 0xa36183;
  if (edge.plane === "A") return 0x4386da;
  if (edge.plane === "B") return 0x9f68d5;
  return 0x65809e;
}

export function BioFabricPixi({
  geometry,
  width,
  height,
  cable,
  device,
  hovered,
}: {
  geometry: BioGeometry;
  width: number;
  height: number;
  cable?: string;
  device?: string;
  hovered?: string;
}) {
  const host = useRef<HTMLDivElement>(null);
  const [scene, setScene] = useState<{ app: Application; marks: Graphics }>();
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let disposed = false;
    const app = new Application();
    void app
      .init({
        preference: "webgl",
        width: 1,
        height: 1,
        backgroundAlpha: 0,
        resolution: Math.min(window.devicePixelRatio || 1, 2),
        autoDensity: true,
        antialias: true,
        autoStart: false,
      })
      .then(() => {
        if (disposed) {
          app.destroy({ removeView: true }, { children: true });
          return;
        }
        const marks = new Graphics();
        host.current?.appendChild(app.canvas);
        app.stage.addChild(marks);
        setScene({ app, marks });
      })
      .catch(() => {
        if (!disposed) setFailed(true);
      });
    return () => {
      disposed = true;
      if (app.renderer) app.destroy({ removeView: true }, { children: true });
    };
  }, []);
  useEffect(() => {
    if (!scene) return;
    const { app, marks } = scene;
    if (app.screen.width !== width || app.screen.height !== height)
      app.renderer.resize(width, height);
    marks.clear();
    const { x, y, rows, columns, rowPitch, columnPitch } = geometry;
    for (const row of rows) {
      const start = Math.max(0, x(row.first_column) - columnPitch / 2);
      const end = Math.min(width, x(row.last_column) + columnPitch / 2);
      if (start <= end) {
        marks
          .moveTo(start, y(row.row))
          .lineTo(end, y(row.row))
          .stroke({
            color: row.device_id === device ? 0x4386da : 0x7188a1,
            alpha: row.device_id === device ? 0.8 : 0.36,
            width: 1,
          });
      }
    }
    // Paint focus last. Intermediate row crossings are line intersections only.
    const active = (edge: BioColumn) =>
      edge.cable_id === cable || edge.cable_id === hovered;
    for (const edge of [
      ...columns.filter((edge) => !active(edge)),
      ...columns.filter(active),
    ]) {
      const horizontal = x(edge.column);
      const upper = y(edge.first_row);
      const lower = y(edge.last_row);
      const color = bioColor(edge);
      const incident =
        device != null &&
        (edge.first_device_id === device || edge.last_device_id === device);
      const alpha = active(edge)
        ? 1
        : cable || device
          ? incident
            ? 0.7
            : 0.44
          : 0.82;
      const weight = active(edge) ? 2 : 1;
      const half = active(edge) ? 4 : Math.min(3, columnPitch / 4);
      if (edge.status === "incomplete") {
        for (let offset = 4; offset < rowPitch / 2; offset += 4) {
          marks
            .moveTo(horizontal, upper + offset)
            .lineTo(horizontal, upper + offset + 2)
            .stroke({ color, alpha, width: weight });
        }
      } else if (lower > upper) {
        marks
          .moveTo(horizontal, Math.max(0, upper))
          .lineTo(horizontal, Math.min(height, lower))
          .stroke({ color, alpha, width: weight });
      } else {
        marks
          .moveTo(horizontal, upper)
          .lineTo(horizontal, upper - 7)
          .lineTo(horizontal + 4, upper - 7)
          .lineTo(horizontal + 4, upper)
          .stroke({ color, alpha, width: weight });
      }
      for (const vertical of edge.last_device_id && lower !== upper
        ? [upper, lower]
        : [upper]) {
        if (vertical >= -half && vertical <= height + half)
          marks
            .rect(horizontal - half, vertical - half, half * 2, half * 2)
            .fill({ color, alpha });
      }
    }
    app.render();
  }, [scene, geometry, width, height, cable, device, hovered]);
  return (
    <div ref={host} className="bio2-pixi" aria-hidden="true">
      {failed && (
        <svg width={width} height={height}>
          {geometry.rows.map((row) => (
            <path
              key={row.device_id}
              d={`M${geometry.x(row.first_column)} ${geometry.y(row.row)}H${geometry.x(row.last_column)}`}
              stroke="currentColor"
              opacity=".3"
            />
          ))}
          {geometry.columns.map((edge) => {
            const x = geometry.x(edge.column),
              y = geometry.y(edge.first_row),
              end = geometry.y(edge.last_row);
            const stroke = "#" + bioColor(edge).toString(16).padStart(6, "0");
            return (
              <g key={edge.cable_id} fill={stroke}>
                <path
                  d={
                    edge.status === "incomplete"
                      ? `M${x} ${y}v${geometry.rowPitch / 2}`
                      : end === y
                        ? `M${x} ${y}v-7h4v7`
                        : `M${x} ${y}V${end}`
                  }
                  stroke={stroke}
                  fill="none"
                  strokeWidth={edge.cable_id === cable ? 2 : 1}
                  strokeDasharray={
                    edge.status === "incomplete" ? "2 2" : undefined
                  }
                />
                <rect x={x - 3} y={y - 3} width={6} height={6} />
                {edge.last_device_id && end !== y && (
                  <rect x={x - 3} y={end - 3} width={6} height={6} />
                )}
              </g>
            );
          })}
        </svg>
      )}
    </div>
  );
}
