import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import {
  ArrowLeft,
  ArrowUpRight,
  Box,
  ChevronUp,
  ChevronDown,
  Undo2,
  Save,
  RotateCcw,
} from "lucide-react";
import type { Snapshot, Device, Rack } from "./model";
import { occupiedU } from "./model";
import { Heading, Modes, Choice, Empty, type SetView } from "./shared";
function Elevation({
  rack,
  devices,
  selected,
  onSelect,
  compact = false,
  rear = false,
  spatial = false,
  section = false,
  drafts = {},
  overlay = "asset",
}: {
  rack: Rack;
  devices: Device[];
  selected: string;
  onSelect: (id: string) => void;
  compact?: boolean;
  rear?: boolean;
  spatial?: boolean;
  section?: boolean;
  drafts?: Record<string, number>;
  overlay?: string;
}) {
  const { t } = useTranslation();
  const scale = compact ? 4 : 11,
    top = 30,
    bottom = top + rack.height_u * scale,
    width = compact ? 160 : 290,
    x = compact ? 18 : 40,
    inner = compact ? 120 : 210;
  const ds = devices.filter((d) => d.rack_id === rack.rack_id && d.placement);
  return (
    <svg
      viewBox={`0 0 ${width + (spatial ? 100 : 0)} ${bottom + 40}`}
      className={compact ? "h-56 w-full" : "h-auto max-h-[680px] w-full"}
      role="img"
      aria-label={`${rack.name} ${t("topo." + (rear ? "rear" : "front"))}`}
    >
      {spatial && (
        <>
          <path
            d={`M ${x + inner} ${top} l 72 -24 v ${rack.height_u * scale} l -72 24 Z`}
            fill="var(--surface-subtle)"
            stroke="var(--border-strong)"
          />
          <path
            d={`M ${x} ${top} l 72 -24 h ${inner} l -72 24 Z`}
            fill="var(--surface)"
            stroke="var(--border-strong)"
          />
        </>
      )}
      <rect
        x={x - 6}
        y={top - 6}
        width={inner + 12}
        height={rack.height_u * scale + 12}
        rx={3}
        fill="var(--surface-subtle)"
        stroke="var(--border-strong)"
        strokeWidth={2}
      />
      {Array.from({ length: rack.height_u }, (_, i) => {
        const y = top + i * scale;
        return (
          <g key={i}>
            <line x1={x} x2={x + inner} y1={y} y2={y} stroke="var(--border)" />
            {!compact && (rack.height_u - i) % 2 === 0 && (
              <text
                x={x - 13}
                y={y + scale * 0.8}
                textAnchor="end"
                className="fill-muted-foreground"
                fontSize={12}
              >
                {rack.height_u - i}
              </text>
            )}
            {!compact && (
              <>
                <circle
                  cx={x - 3}
                  cy={y + scale / 2}
                  r={1}
                  fill="var(--foreground-muted)"
                />
                <circle
                  cx={x + inner + 3}
                  cy={y + scale / 2}
                  r={1}
                  fill="var(--foreground-muted)"
                />
              </>
            )}
          </g>
        );
      })}
      {ds.map((d) => {
        const p = d.placement!,
          u = drafts[d.asset_id] ?? p.u_start,
          y = top + (rack.height_u - (u - 1) - p.u_height) * scale,
          h = p.u_height * scale,
          active = selected === d.asset_id,
          fill =
            d.asset_type === "server"
              ? "var(--surface-muted)"
              : "var(--sidebar-accent)";
        return (
          <g
            key={d.asset_id}
            role="button"
            tabIndex={compact ? -1 : 0}
            aria-label={`${d.display_name} U${u}`}
            onClick={(e) => {
              e.stopPropagation();
              onSelect(d.asset_id);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                onSelect(d.asset_id);
              }
            }}
            className="cursor-pointer outline-none focus:stroke-ring"
          >
            <title>
              {d.display_name} · U{u}–{u + p.u_height - 1} · {t("topo.planned")}
            </title>
            {spatial && (
              <path
                d={`M ${x + inner} ${y} l 72 -24 v ${h - 2} l -72 24 Z`}
                fill="none"
                stroke={active ? "var(--primary)" : "var(--border-strong)"}
                strokeDasharray="4 3"
              />
            )}
            <rect
              x={x + 3}
              y={y + 1}
              width={inner - 6}
              height={Math.max(2, h - 2)}
              rx={2}
              fill={
                section ? "var(--surface)" : active ? "var(--primary)" : fill
              }
              stroke={active ? "var(--primary)" : "var(--border-strong)"}
              strokeWidth={active ? 2 : 1}
              strokeDasharray={section ? "4 3" : undefined}
            />
            {!compact && (
              <>
                <text
                  x={x + 12}
                  y={y + Math.min(h / 2 + 4, 20)}
                  fontSize={12}
                  fontWeight={600}
                  fill={
                    active || d.asset_type !== "server"
                      ? "var(--primary-foreground)"
                      : "var(--foreground)"
                  }
                >
                  {d.display_name}
                </text>
                {h > 45 && (
                  <text
                    x={x + 12}
                    y={y + h - 12}
                    fontSize={12}
                    fill={
                      active
                        ? "var(--primary-foreground)"
                        : "var(--foreground-secondary)"
                    }
                  >
                    {overlay === "compute"
                      ? d.expected_gpu_count === null
                        ? t("topo.unknown")
                        : `${d.expected_gpu_count} ${t("topo.compute")}`
                      : rear
                        ? t("topo.rearProjection")
                        : `U${u} · ${p.u_height}U`}
                  </text>
                )}
              </>
            )}
          </g>
        );
      })}
      <text
        x={x + inner / 2}
        y={bottom + 28}
        textAnchor="middle"
        className="fill-muted-foreground"
        fontSize={12}
      >
        {rack.name} · {rack.height_u}U
      </text>
    </svg>
  );
}
export function Racks({
  s,
  pod,
  rackId,
  mode,
  overlay,
  selected,
  set,
  inspect,
}: {
  s: Snapshot;
  pod: string;
  rackId: string;
  mode: string;
  overlay: string;
  selected: string;
  set: SetView;
  inspect: (id: string) => void;
}) {
  const { t } = useTranslation();
  const racks = s.racks.filter((r) => pod === "all" || r.pod_id === pod),
    rack = rackId ? racks.find((r) => r.rack_id === rackId) : racks[0];
  const [drafts, setDrafts] = useState<Record<string, number>>(() => {
    try {
      return JSON.parse(
        localStorage.getItem("keel.topology.mock.draft.v1") ?? "{}",
      );
    } catch {
      return {};
    }
  });
  const [history, setHistory] = useState<Record<string, number>[]>([]),
    [saved, setSaved] = useState(false);
  const device = s.devices.find(
    (d) => d.asset_id === selected && d.rack_id === rack?.rack_id,
  );
  const invalid = (d: Device, u: number) => {
    if (!rack || !d.placement) return true;
    const end = u + d.placement.u_height;
    return (
      u < 1 ||
      end > rack.height_u + 1 ||
      s.devices.some(
        (x) =>
          x.rack_id === rack.rack_id &&
          x.asset_id !== d.asset_id &&
          x.placement &&
          u <
            (drafts[x.asset_id] ?? x.placement.u_start) +
              x.placement.u_height &&
          end > (drafts[x.asset_id] ?? x.placement.u_start),
      )
    );
  };
  const move = (amount: number) => {
    if (!device?.placement) return;
    const u = (drafts[device.asset_id] ?? device.placement.u_start) + amount;
    if (invalid(device, u)) return;
    setHistory((h) => [...h, drafts]);
    setDrafts({ ...drafts, [device.asset_id]: u });
    setSaved(false);
  };
  const select = (id: string) => inspect(id);
  if (!rack) return <Empty />;
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {mode !== "gallery" && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => set({ mode: "gallery", selected: null })}
            >
              <ArrowLeft className="size-4" />
              {t("topo.back")}
            </Button>
          )}
          <Modes
            value={mode}
            items={["gallery", "spatial", "dual", "section"]}
            onChange={(v) => set({ mode: v, rack: rack.rack_id })}
          />
        </div>
        <Modes
          value={overlay}
          items={["asset", "capacity", "compute"]}
          onChange={(v) => set({ overlay: v })}
        />
      </div>
      {mode === "gallery" ? (
        <div className="topo-surface">
          <Heading title={t("topo.gallery")} detail={t("topo.rackLayout")} />
          <div className="grid gap-6 p-6 md:grid-cols-2">
            {["pod-1", "pod-2"]
              .filter((p) => pod === "all" || p === pod)
              .map((p) => (
                <section key={p}>
                  <div className="mb-4 flex items-center gap-2 text-sm font-semibold">
                    <span className="h-2 w-2 rounded-full bg-primary" />
                    {p.toUpperCase()}
                    <span className="ml-auto font-mono text-xs font-normal text-muted-foreground">
                      {racks.filter((r) => r.pod_id === p).length}{" "}
                      {t("topo.rack")}
                    </span>
                  </div>
                  <div className="grid grid-cols-2 gap-3">
                    {racks
                      .filter((r) => r.pod_id === p)
                      .map((r) => {
                        const ds = s.devices.filter(
                            (d) => d.rack_id === r.rack_id,
                          ),
                          occ = occupiedU(r, s.devices);
                        return (
                          <Button
                            variant="outline"
                            key={r.rack_id}
                            className="group h-auto min-w-0 flex-col gap-0 overflow-hidden bg-surface p-0 text-left"
                            onClick={() =>
                              set({
                                rack: r.rack_id,
                                mode: "spatial",
                                selected: null,
                              })
                            }
                          >
                            <span className="flex w-full justify-between p-3 text-sm font-semibold">
                              RACK {r.name}
                              <ArrowUpRight className="size-4 text-muted-foreground group-hover:text-primary" />
                            </span>
                            <div className="w-full bg-muted/30 px-4">
                              <Elevation
                                rack={r}
                                devices={s.devices}
                                selected=""
                                onSelect={() => {}}
                                compact
                              />
                            </div>
                            <span className="w-full space-y-2 p-3">
                              <span className="flex justify-between text-xs font-normal text-muted-foreground">
                                <span>{t("topo." + overlay)}</span>
                                <span className="font-mono text-foreground">
                                  {overlay === "capacity"
                                    ? `${occ} / ${r.height_u} U`
                                    : overlay === "compute"
                                      ? ds.reduce(
                                          (n, d) =>
                                            n + (d.expected_gpu_count ?? 0),
                                          0,
                                        )
                                      : ds.length}
                                </span>
                              </span>
                              <span className="block h-1 w-full overflow-hidden rounded bg-muted">
                                <span
                                  className="block h-full rounded bg-primary/65"
                                  style={{
                                    width: `${(occ / r.height_u) * 100}%`,
                                  }}
                                />
                              </span>
                            </span>
                          </Button>
                        );
                      })}
                  </div>
                </section>
              ))}
          </div>
        </div>
      ) : (
        <div className="topo-surface overflow-hidden">
          <Heading
            title={`RACK ${rack.name}`}
            detail={`${rack.pod_id.toUpperCase()} · ${t("topo.planned")} · ${t("topo.depthUnknown")}`}
            action={
              <Choice
                label={t("topo.selectRack")}
                value={rack.rack_id}
                options={racks.map((r) => ({
                  id: r.rack_id,
                  label: `RACK ${r.name}`,
                }))}
                onChange={(id) => set({ rack: id, selected: null })}
              />
            }
          />
          <div className="grid lg:grid-cols-[180px_minmax(0,1fr)]">
            <aside className="border-b bg-muted/25 p-3 lg:border-r lg:border-b-0">
              <p className="mb-3 px-2 text-xs text-muted-foreground">
                {t("topo.devices")}
              </p>
              {s.devices
                .filter((d) => d.rack_id === rack.rack_id)
                .sort(
                  (a, b) =>
                    (b.placement?.u_start ?? 0) - (a.placement?.u_start ?? 0),
                )
                .map((d) => (
                  <Button
                    key={d.asset_id}
                    variant={selected === d.asset_id ? "secondary" : "ghost"}
                    className="mb-1 h-auto w-full justify-start px-2 py-3 text-left"
                    onClick={() => select(d.asset_id)}
                  >
                    <Box className="size-3.5 shrink-0 text-muted-foreground" />
                    <span className="min-w-0">
                      <span className="block truncate text-xs">
                        {d.display_name}
                      </span>
                      <span className="block font-mono text-xs font-normal text-muted-foreground">
                        U{drafts[d.asset_id] ?? d.placement?.u_start} ·{" "}
                        {d.placement?.u_height}U
                      </span>
                    </span>
                  </Button>
                ))}
              <div className="mt-5 border-t px-2 pt-4 text-xs text-muted-foreground">
                <p>{t("topo.capacity")}</p>
                <p className="my-1 font-mono text-xl text-foreground">
                  {occupiedU(rack, s.devices)}{" "}
                  <span className="text-xs">/ {rack.height_u} U</span>
                </p>
                <p>{t("topo.notInstallable")}</p>
              </div>
            </aside>
            <div className="topo-rack-canvas min-w-0 p-5">
              <div className="mx-auto flex max-w-3xl justify-center gap-5">
                <div className={mode === "dual" ? "w-1/2" : "w-full max-w-sm"}>
                  <p className="mb-2 text-center text-xs font-medium text-muted-foreground">
                    {t(
                      "topo." +
                        (mode === "section"
                          ? "section"
                          : mode === "spatial"
                            ? "spatial"
                            : "front"),
                    )}
                  </p>
                  <Elevation
                    rack={rack}
                    devices={s.devices}
                    selected={selected}
                    onSelect={select}
                    spatial={mode === "spatial"}
                    section={mode === "section"}
                    drafts={drafts}
                    overlay={overlay}
                  />
                </div>
                {mode === "dual" && (
                  <div className="w-1/2">
                    <p className="mb-2 text-center text-xs font-medium text-muted-foreground">
                      {t("topo.rear")} · {t("topo.schematic")}
                    </p>
                    <Elevation
                      rack={rack}
                      devices={s.devices}
                      selected={selected}
                      onSelect={select}
                      rear
                      drafts={drafts}
                      overlay={overlay}
                    />
                  </div>
                )}
              </div>
              {Object.keys(drafts).length > 0 && (
                <p className="mt-3 text-center text-xs text-warning">
                  {t("topo.draftHint")}
                </p>
              )}
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2 border-t px-4 py-3">
            <span className="mr-auto text-xs text-muted-foreground">
              {device ? t("topo.draftHint") : t("topo.choose")}
            </span>
            <Button
              size="icon-sm"
              variant="outline"
              title={t("topo.collision")}
              aria-label={t("topo.moveUp")}
              disabled={
                !device?.placement ||
                invalid(
                  device,
                  (drafts[device.asset_id] ?? device.placement.u_start) + 0.5,
                )
              }
              onClick={() => move(0.5)}
            >
              <ChevronUp />
            </Button>
            <Button
              size="icon-sm"
              variant="outline"
              title={t("topo.collision")}
              aria-label={t("topo.moveDown")}
              disabled={
                !device?.placement ||
                invalid(
                  device,
                  (drafts[device.asset_id] ?? device.placement.u_start) - 0.5,
                )
              }
              onClick={() => move(-0.5)}
            >
              <ChevronDown />
            </Button>
            <Button
              size="icon-sm"
              variant="outline"
              aria-label={t("topo.undo")}
              disabled={!history.length}
              onClick={() => {
                setDrafts(history.at(-1)!);
                setHistory((h) => h.slice(0, -1));
                setSaved(false);
              }}
            >
              <Undo2 />
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!Object.keys(drafts).length}
              onClick={() => {
                localStorage.setItem(
                  "keel.topology.mock.draft.v1",
                  JSON.stringify(drafts),
                );
                setSaved(true);
              }}
            >
              <Save className="size-3.5" />
              {t("topo.saveDraft")}
            </Button>
            <Button
              size="icon-sm"
              variant="ghost"
              aria-label={t("topo.discard")}
              onClick={() => {
                setDrafts({});
                setHistory([]);
                localStorage.removeItem("keel.topology.mock.draft.v1");
                setSaved(false);
              }}
            >
              <RotateCcw />
            </Button>
            {saved && (
              <span role="status" className="text-xs text-muted-foreground">
                {t("topo.draftSaved")}
              </span>
            )}
          </div>
        </div>
      )}
      <p className="text-xs text-muted-foreground">{t("topo.noPower")}</p>
    </div>
  );
}
