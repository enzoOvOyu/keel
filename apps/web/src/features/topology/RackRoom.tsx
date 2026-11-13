import "./rack-i18n";
import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import { Box, Maximize, ArrowRight } from "lucide-react";
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import type { S } from "./query";
// Demand-rendered schematic scene. These layout coordinates are never CMDB measurements.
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
  const positions = useRef(new Map<string, number>());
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
  const picked = racks.find((r) => r.rack_id === selected) ?? racks[0];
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
    const targets: THREE.Object3D[] = [];
    const markers: {
      id: string;
      edge: THREE.LineBasicMaterial;
      top: THREE.MeshStandardMaterial;
    }[] = [];
    const labels: { node: HTMLButtonElement; position: THREE.Vector3 }[] = [];
    for (const rack of racks) {
      if (!positions.current.has(rack.rack_id))
        positions.current.set(rack.rack_id, positions.current.size);
      const slot = positions.current.get(rack.rack_id)!,
        x = (slot % 6) * 1.7,
        z = Math.floor(slot / 6) * 2.1;
      const frame = new THREE.Group();
      frame.position.set(x, 0, z);
      group.add(frame);
      const h = rack.rack_height_u ? Math.max(1.5, rack.rack_height_u / 24) : 2;
      const body = new THREE.Mesh(
        new THREE.BoxGeometry(1, h, 0.9),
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
        new THREE.BoxGeometry(1.04, 0.045, 0.94),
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
      if (rack.rack_height_u)
        for (const item of rack.placement_preview) {
          const height = (item.u_height / rack.rack_height_u) * h;
          const stripe = new THREE.Mesh(
            new THREE.BoxGeometry(0.86, Math.max(0.01, height - 0.008), 0.025),
            new THREE.MeshStandardMaterial({
              color: item.asset_type === "switch" ? primary : surface,
              roughness: 0.9,
            }),
          );
          stripe.position.set(
            0,
            ((item.u_start - 1 + item.u_height / 2) / rack.rack_height_u) * h,
            item.mounting_face === "rear" ? -0.466 : 0.466,
          );
          frame.add(stripe);
        }
      const label = document.createElement("button");
      label.className =
        "absolute z-10 rounded border bg-surface/95 px-2 py-1 text-xs font-medium shadow-sm hover:border-primary";
      label.textContent = rack.name;
      label.title = rack.name;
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
      for (const l of labels) {
        const v = l.position.clone().project(camera);
        l.node.style.left = ((v.x + 1) * w) / 2 + "px";
        l.node.style.top = ((-v.y + 1) * h) / 2 + "px";
        l.node.style.transform = "translate(-50%,-50%)";
        l.node.hidden = v.z > 1 || Math.abs(v.x) > 1 || Math.abs(v.y) > 1;
      }
    };
    const fit = () => {
      camera.position.copy(center).add(new THREE.Vector3(7, 10, 11));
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
        camera.position.copy(center).add(new THREE.Vector3(0, 15, 0.01));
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
  }, [racks]);
  useEffect(() => controls.current?.select(pickedId ?? ""), [pickedId, racks]);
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
        {t("rack.schematic")}
      </p>
    </div>
  );
}
