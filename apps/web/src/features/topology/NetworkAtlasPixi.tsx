import { Application, Graphics } from "pixi.js";
import { useEffect, useRef, useState } from "react";
import type { AtlasEdge } from "./network-atlas-layout";

export function atlasPath(edge: AtlasEdge) {
  return edge.points.map((p, i) => `${i ? "L" : "M"}${p.x} ${p.y}`).join(" ");
}

export function NetworkAtlasPixi({
  edges,
  width,
  height,
  left,
  top,
  selected,
  dim,
  onReady,
}: {
  edges: AtlasEdge[];
  width: number;
  height: number;
  left: number;
  top: number;
  selected?: string | null;
  dim: boolean;
  onReady: (v: boolean) => void;
}) {
  const host = useRef<HTMLDivElement>(null);
  const [scene, setScene] = useState<{ app: Application; lines: Graphics }>();
  useEffect(() => {
    let live = true;
    let created = false;
    const app = new Application();
    void app
      .init({
        preference: "webgl",
        backgroundAlpha: 0,
        antialias: true,
        autoDensity: true,
        resolution: Math.min(window.devicePixelRatio || 1, 1.5),
        autoStart: false,
        width: 1,
        height: 1,
      })
      .then(() => {
        created = true;
        if (!live) {
          app.destroy({ removeView: true }, { children: true });
          return;
        }
        const lines = new Graphics();
        app.stage.addChild(lines);
        host.current?.appendChild(app.canvas);
        setScene({ app, lines });
        onReady(true);
      })
      .catch(() => {
        if (live) onReady(false);
      });
    return () => {
      live = false;
      if (created) app.destroy({ removeView: true }, { children: true });
    };
  }, [onReady]);
  useEffect(() => {
    if (!scene) return;
    const { app, lines } = scene;
    if (app.screen.width !== width || app.screen.height !== height)
      app.renderer.resize(width, height);
    lines.clear();
    lines.position.set(-left, -top);
    for (const { bundle, points } of edges) {
      if (
        points.every((p) => p.x < left) ||
        points.every((p) => p.x > left + width) ||
        points.every((p) => p.y < top) ||
        points.every((p) => p.y > top + height)
      )
        continue;
      const active = selected === bundle.bundle_id;
      lines.moveTo(points[0].x, points[0].y);
      for (const p of points.slice(1)) lines.lineTo(p.x, p.y);
      lines.stroke({
        color: active ? 0x367ce1 : 0x6a8aa9,
        alpha: active ? 1 : dim ? 0.22 : 0.67,
        width: active
          ? 3
          : Math.min(3.3, 1 + Math.log2(1 + bundle.connection_count) * 0.28),
      });
    }
    app.render();
  }, [scene, edges, width, height, left, top, selected, dim]);
  return (
    <div
      ref={host}
      className="atlas-pixi"
      style={{ left, top }}
      aria-hidden="true"
    />
  );
}
