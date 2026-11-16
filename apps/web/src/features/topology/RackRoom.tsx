import "./rack-i18n";
import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import { Box, Maximize, ArrowRight } from "lucide-react";
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { roomFrame, roomGeometry } from "./room-layout";
import type { S } from "./query";
// Demand-rendered fixed-revision scene; independent planning frames never overlap.
export default function RackRoom({
  racks,
  selected,
  onSelect,
  onPick,
}: {
  racks: S["TopologyRackSummary"][];
  selected: string;
  onSelect: (id: string) => void;
  onPick: (id: string) => void;
}) {
  const { t } = useTranslation();
  const mount = useRef<HTMLDivElement>(null);
  const [chosenFrame, setChosenFrame] = useState<{
    frame: string;
    selected: string;
  } | null>(null);
  const frames = useMemo(
    () => [...new Set(racks.map(roomFrame))].sort(),
    [racks],
  );
  const selectedFrame = racks.find((r) => r.rack_id === selected);
  const activeFrame =
    chosenFrame &&
    chosenFrame.selected === selected &&
    frames.includes(chosenFrame.frame)
      ? chosenFrame.frame
      : selectedFrame
        ? roomFrame(selectedFrame)
        : frames[0];
  const visibleRacks = useMemo(
    () =>
      racks
        .filter((r) => roomFrame(r) === activeFrame)
        .sort((a, b) => a.rack_id.localeCompare(b.rack_id)),
    [racks, activeFrame],
  );
  const frameName = (frame: string) => {
    if (frame === "schematic") return t("rack.schematic");
    const r = racks.find((r) => roomFrame(r) === frame);
    return (
      [r?.spatial?.site, r?.spatial?.room].filter(Boolean).join(" / ") ||
      t("rack.planningLayout")
    );
  };
  const controls = useRef<{
    top: () => void;
    fit: () => void;
    select: (id: string) => void;
  } | null>(null);
  const pickRef = useRef(onPick);
  useEffect(() => {
    pickRef.current = onPick;
  }, [onPick]);
  const [unsupported, setUnsupported] = useState(false);
  const picked =
    visibleRacks.find((r) => r.rack_id === selected) ?? visibleRacks[0];
  const pickedId = picked?.rack_id;
  useEffect(() => {
    const host = mount.current;
    if (!host) return;
    let renderer: THREE.WebGLRenderer;
    try {
      renderer = new THREE.WebGLRenderer({ antialias: true, alpha: true });
    } catch {
      setUnsupported(true);
      return;
    }
    renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
    renderer.domElement.style.width = "100%";
    renderer.domElement.style.height = "100%";
    renderer.domElement.style.display = "block";
    host.prepend(renderer.domElement);
    const css = getComputedStyle(document.documentElement);
    const palette = (token: string) => {
      const c = document.createElement("canvas");
      c.width = c.height = 1;
      const ctx = c.getContext("2d")!;
      ctx.fillStyle = css.getPropertyValue(token);
      ctx.fillRect(0, 0, 1, 1);
      const rgb = ctx.getImageData(0, 0, 1, 1).data;
      return new THREE.Color().setRGB(
        rgb[0] / 255,
        rgb[1] / 255,
        rgb[2] / 255,
        THREE.SRGBColorSpace,
      );
    };
    const primary = palette("--primary"),
      border = palette("--border"),
      cabinet = palette("--sidebar"),
      surface = palette("--surface"),
      secondary = palette("--foreground-secondary");
    const scene = new THREE.Scene();
    scene.background = palette("--background");
    const camera = new THREE.OrthographicCamera(-8, 8, 6, -6, 0.1, 200);
    camera.position.set(8, 12, 12);
    const orbit = new OrbitControls(camera, renderer.domElement);
    orbit.enableDamping = false;
    orbit.minZoom = 0.5;
    orbit.maxZoom = 4;
    orbit.maxPolarAngle = Math.PI / 2 - 0.02;
    scene.add(new THREE.AmbientLight(surface, 2));
    const light = new THREE.DirectionalLight(surface, 3);
    light.position.set(4, 10, 6);
    scene.add(light);
    const group = new THREE.Group();
    scene.add(group);
    const room = visibleRacks[0]?.spatial;
    if (
      activeFrame !== "schematic" &&
      room?.room_width_m &&
      room.room_depth_m &&
      visibleRacks.every(
        (r) =>
          r.spatial?.room_width_m === room.room_width_m &&
          r.spatial?.room_depth_m === room.room_depth_m,
      )
    ) {
      const floor = new THREE.BufferGeometry().setFromPoints([
        new THREE.Vector3(0, -0.01, 0),
        new THREE.Vector3(room.room_width_m, -0.01, 0),
        new THREE.Vector3(room.room_width_m, -0.01, room.room_depth_m),
        new THREE.Vector3(0, -0.01, room.room_depth_m),
      ]);
      group.add(
        new THREE.LineLoop(
          floor,
          new THREE.LineBasicMaterial({ color: secondary }),
        ),
      );
    }
    const targets: THREE.Object3D[] = [];
    const markers: {
      id: string;
      edge: THREE.LineBasicMaterial;
      top: THREE.MeshStandardMaterial;
    }[] = [];
    const labels: { node: HTMLButtonElement; position: THREE.Vector3 }[] = [];
    for (const [slot, rack] of visibleRacks.entries()) {
      const geometry = roomGeometry(rack, slot);
      const { x, z, width, depth, height: h } = geometry;
      const frame = new THREE.Group();
      frame.position.set(x, 0, z);
      frame.rotation.y = geometry.rotation;
      group.add(frame);
      const body = new THREE.Mesh(
        new THREE.BoxGeometry(width, h, depth),
        new THREE.MeshStandardMaterial({ color: cabinet, roughness: 0.7 }),
      );
      body.position.y = h / 2;
      body.userData.rackId = rack.rack_id;
      targets.push(body);
      frame.add(body);
      const outline = new THREE.LineSegments(
        new THREE.EdgesGeometry(body.geometry),
        new THREE.LineBasicMaterial({
          color: border,
        }),
      );
      outline.position.copy(body.position);
      frame.add(outline);
      const top = new THREE.Mesh(
        new THREE.BoxGeometry(width + 0.04, 0.045, depth + 0.04),
        new THREE.MeshStandardMaterial({
          color: secondary,
        }),
      );
      top.position.y = h + 0.02;
      frame.add(top);
      markers.push({
        id: rack.rack_id,
        edge: outline.material,
        top: top.material,
      });
      if (
        rack.rack_height_u &&
        (activeFrame === "schematic" || rack.spatial?.facing)
      )
        for (const item of rack.placement_preview) {
          const height = (item.u_height / rack.rack_height_u) * h;
          const stripe = new THREE.Mesh(
            new THREE.BoxGeometry(
              width * 0.86,
              Math.max(0.01, height - 0.008),
              0.025,
            ),
            new THREE.MeshStandardMaterial({
              color: item.asset_type === "switch" ? primary : surface,
              roughness: 0.9,
            }),
          );
          stripe.position.set(
            0,
            ((item.u_start - 1 + item.u_height / 2) / rack.rack_height_u) * h,
            (item.mounting_face === "rear" ? -1 : 1) * (depth / 2 + 0.016),
          );
          frame.add(stripe);
        }
      const label = document.createElement("button");
      label.className =
        "absolute z-10 rounded border bg-surface/95 px-2 py-1 text-xs font-medium shadow-sm hover:border-primary";
      label.textContent = rack.name;
      label.title = geometry.dimensionsKnown
        ? rack.name
        : `${rack.name} · ${t("rack.geometrySchematic")}`;
      label.setAttribute("aria-label", rack.name);
      label.onclick = () => pickRef.current(rack.rack_id);
      host.appendChild(label);
      labels.push({ node: label, position: new THREE.Vector3(x, h + 0.3, z) });
    }
    const bounds = new THREE.Box3().setFromObject(group);
    const center = bounds.isEmpty()
      ? new THREE.Vector3()
      : bounds.getCenter(new THREE.Vector3());
    const size = bounds.isEmpty()
      ? new THREE.Vector3(8, 3, 6)
      : bounds.getSize(new THREE.Vector3());
    const grid = new THREE.GridHelper(
      Math.max(size.x, size.z, 8) + 6,
      24,
      border,
      border,
    );
    grid.position.set(center.x, -0.025, center.z);
    scene.add(grid);
    orbit.target.copy(center);
    const span = Math.max(size.x, size.z, 5) * 0.8;
    const distance = Math.max(size.length() * 2, 20);
    camera.far = distance * 4;
    const render = () => {
      const w = host.clientWidth,
        h = host.clientHeight;
      if (!w || !h) return;
      renderer.setSize(w, h, false);
      camera.left = (-span * w) / h;
      camera.right = (span * w) / h;
      camera.top = span;
      camera.bottom = -span;
      camera.updateProjectionMatrix();
      renderer.render(scene, camera);
      const placed: { x: number; y: number; width: number; height: number }[] =
        [];
      for (const l of labels) {
        const v = l.position.clone().project(camera);
        const x = ((v.x + 1) * w) / 2;
        let y = ((-v.y + 1) * h) / 2;
        const width = l.node.offsetWidth,
          height = l.node.offsetHeight;
        for (const previous of placed) {
          if (
            Math.abs(x - previous.x) < (width + previous.width) / 2 + 4 &&
            Math.abs(y - previous.y) < (height + previous.height) / 2 + 4
          )
            y = previous.y - (height + previous.height) / 2 - 4;
        }
        placed.push({ x, y, width, height });
        l.node.style.left = x + "px";
        l.node.style.top = y + "px";
        l.node.style.transform = "translate(-50%,-50%)";
        l.node.hidden = v.z > 1 || Math.abs(v.x) > 1 || Math.abs(v.y) > 1;
      }
    };
    const fit = () => {
      camera.position
        .copy(center)
        .add(new THREE.Vector3(7, 10, 11).normalize().multiplyScalar(distance));
      camera.zoom = 1;
      camera.lookAt(center);
      orbit.update();
      render();
    };
    controls.current = {
      fit,
      select: (id) => {
        for (const marker of markers) {
          marker.edge.color.copy(marker.id === id ? primary : border);
          marker.top.color.copy(marker.id === id ? primary : secondary);
        }
        render();
      },
      top: () => {
        camera.position.copy(center).add(new THREE.Vector3(0, distance, 0.01));
        camera.lookAt(center);
        orbit.update();
        render();
      },
    };
    orbit.addEventListener("change", render);
    fit();
    const resize = new ResizeObserver(render);
    resize.observe(host);
    const ray = new THREE.Raycaster();
    let downX = 0,
      downY = 0;
    const down = (e: PointerEvent) => {
      downX = e.clientX;
      downY = e.clientY;
    };
    const pick = (e: PointerEvent) => {
      if (Math.hypot(e.clientX - downX, e.clientY - downY) > 4) return;
      const rect = renderer.domElement.getBoundingClientRect();
      ray.setFromCamera(
        new THREE.Vector2(
          ((e.clientX - rect.left) / rect.width) * 2 - 1,
          (-(e.clientY - rect.top) / rect.height) * 2 + 1,
        ),
        camera,
      );
      const hit = ray.intersectObjects(targets)[0];
      if (hit) pickRef.current(hit.object.userData.rackId as string);
    };
    renderer.domElement.addEventListener("pointerdown", down);
    renderer.domElement.addEventListener("pointerup", pick);
    return () => {
      controls.current = null;
      resize.disconnect();
      orbit.dispose();
      renderer.domElement.removeEventListener("pointerdown", down);
      renderer.domElement.removeEventListener("pointerup", pick);
      for (const l of labels) l.node.remove();
      scene.traverse((o) => {
        if ("geometry" in o) (o.geometry as THREE.BufferGeometry).dispose();
        if ("material" in o) {
          const materials = Array.isArray(o.material)
            ? o.material
            : [o.material];
          materials.forEach((m) => (m as THREE.Material).dispose());
        }
      });
      renderer.dispose();
      renderer.domElement.remove();
    };
  }, [visibleRacks, activeFrame, t]);
  useEffect(
    () => controls.current?.select(pickedId ?? ""),
    [pickedId, visibleRacks],
  );
  return (
    <div className="relative h-[min(720px,calc(100dvh-290px))] min-h-[520px] overflow-hidden rounded-xl border bg-surface">
      <div
        ref={mount}
        className="absolute inset-0"
        aria-label={t("rack.room")}
      />
      <div className="absolute left-3 top-3 z-20 flex gap-1 rounded-lg border bg-surface p-1">
        <Button
          variant="ghost"
          size="sm"
          onClick={() => controls.current?.fit()}
        >
          <Box className="size-4" />
          {t("rack.perspective")}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          onClick={() => controls.current?.top()}
        >
          {t("rack.floor")}
        </Button>
        <Button
          variant="ghost"
          size="icon"
          aria-label={t("rack.fit")}
          onClick={() => controls.current?.fit()}
        >
          <Maximize className="size-4" />
        </Button>
      </div>
      {frames.length > 1 && (
        <div className="absolute right-3 top-3 z-20 max-w-72 rounded-lg bg-surface">
          <Select
            value={activeFrame}
            onValueChange={(frame) => setChosenFrame({ frame, selected })}
          >
            <SelectTrigger aria-label={t("rack.roomFrame")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {frames.map((f, i) => (
                <SelectItem key={f} value={f}>
                  {frameName(f)}
                  {f === "schematic" ? "" : ` · ${i + 1}`} (
                  {racks.filter((r) => roomFrame(r) === f).length})
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
      )}
      {unsupported && (
        <div className="absolute inset-0 z-10 flex items-center justify-center bg-surface">
          <Button onClick={() => picked && onSelect(picked.rack_id)}>
            {t("rack.workspace")}
          </Button>
        </div>
      )}
      {picked && (
        <div className="absolute bottom-4 right-4 z-20 w-56 rounded-xl border bg-surface/95 p-4 shadow-sm">
          <h3 className="font-semibold">{picked.name}</h3>
          <dl className="mt-3 grid grid-cols-2 gap-y-2 text-xs">
            <dt className="text-muted-foreground">{t("rack.occupied")}</dt>
            <dd className="text-right tabular-nums">
              {picked.occupied_u ?? "—"} / {picked.rack_height_u ?? "—"}U
            </dd>
            <dt className="text-muted-foreground">{t("rack.servers")}</dt>
            <dd className="text-right">{picked.server_count}</dd>
            <dt className="text-muted-foreground">{t("rack.switches")}</dt>
            <dd className="text-right">{picked.switch_count}</dd>
            <dt className="text-muted-foreground">{t("rack.expectedGPU")}</dt>
            <dd className="text-right">{picked.expected_gpu_count ?? "—"}</dd>
          </dl>
          <Button
            className="mt-4 w-full"
            size="sm"
            onClick={() => onSelect(picked.rack_id)}
          >
            {t("rack.workspace")}
            <ArrowRight className="size-3.5" />
          </Button>
        </div>
      )}
      <p className="absolute bottom-4 left-4 z-20 rounded bg-surface/90 px-2 py-1 text-xs text-muted-foreground">
        {activeFrame === "schematic"
          ? t("rack.schematic")
          : `${frameName(activeFrame)} · ${t(picked?.spatial?.fact_state === "planned" ? "rack.planningLayout" : "rack.registeredLayout")}`}
        {visibleRacks.some((r) => !roomGeometry(r, 0).dimensionsKnown) &&
          ` · ${t("rack.geometrySchematic")}`}
      </p>
    </div>
  );
}
