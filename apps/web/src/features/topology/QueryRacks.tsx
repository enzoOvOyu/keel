import "./rack-i18n";
import { useEffect, useMemo, useRef, useState, lazy, Suspense } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@keel/ui/components/popover";
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "@keel/ui/components/command";
import {
  Search,
  Server,
  Network,
  Box,
  ChevronLeft,
  ChevronRight,
  Focus,
  Layers,
  PanelLeftClose,
  Minus,
  Plus,
  Maximize,
  Download,
  Undo2,
  Save,
  RotateCcw,
  ArrowUp,
  ArrowDown,
  ChevronsUpDown,
} from "lucide-react";
import { QueryState, Pager } from "./QueryShared";
import {
  useSubgraph,
  useConnections,
  type S,
  type useTopologySource,
} from "./query";
import type { SetView } from "./shared";
import { NVL72RackWorkspace } from "./NVL72RackWorkspace";
import { nvl72Systems, sourceAssemblyStart } from "./rack-scale";
import { RackCanvas } from "./RackCanvas";
import { Elevation } from "./RackElevation";
import { RackInformation } from "./RackInformation";
import type { Device, Rack } from "./model";
const Room = lazy(() => import("./RackRoom"));
type Source = ReturnType<typeof useTopologySource>;
export function rackFromSummary(
  s: S["TopologyRackSummary"],
  model?: S["CmdbPinnedModelRevision"] | null,
): Rack | null {
  if (s.rack_height_u == null) return null;
  const specification =
    model?.model_revision_id === s.model_revision_id
      ? model?.specification
      : undefined;
  return {
    rack_id: s.rack_id,
    name: s.name,
    pod_id: "",
    height_u: s.rack_height_u,
    depth_mm:
      s.spatial?.depth_m != null
        ? Math.round(s.spatial.depth_m * 1000)
        : (specification?.depth_mm ?? null),
    model_name: "",
    model_revision_id: s.model_revision_id ?? "",
    specification: specification ?? {},
    expected_power_models: [],
  };
}
export function previewDevices(s: S["TopologyRackSummary"]): Device[] {
  return s.placement_preview.map((p) => ({
    asset_id: p.asset_id,
    display_name: p.display_name,
    asset_type: p.asset_type,
    model_revision_id: null,
    device_role: p.device_role ?? undefined,
    pod_id: "",
    rack_id: s.rack_id,
    placement: {
      u_start: p.u_start,
      u_height: p.u_height,
      mounting_face: p.mounting_face as "front" | "rear" | "both",
    },
    fact_state: "planned",
    expected_gpu_count: p.expected_gpu_count ?? null,
  }));
}
export function QueryRacks({ source, set }: { source: Source; set: SetView }) {
  const { t, i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const p = source.params;
  const noRacks =
    source.source.stage === "installed"
      ? zh
        ? "本次交付快照未捕获现场机柜与落位。可在页首查看已交付设备。"
        : "This delivery snapshot has no surveyed racks or placements. Open Delivered devices to inspect the recorded hardware."
      : t("rack.noRacks");
  const mode = p.get("mode") ?? "spatial";
  const isGallery = mode === "gallery" || mode === "room";
  // Rack scope is the project/rack context, not a previously selected network plane.
  const rackSource = {
    ...source,
    source: { ...source.source, root_id: undefined, network_scope: undefined },
    key: [...source.key, "rack-workspace"],
  };
  const searchQuery = p.get("rack_q") ?? "";
  const [search, setSearch] = useState({
    query: searchQuery,
    value: searchQuery,
  });
  const [rackPickerOpen, setRackPickerOpen] = useState(false);
  const searchTimer = useRef<ReturnType<typeof setTimeout> | undefined>(
    undefined,
  );
  if (search.query !== searchQuery)
    setSearch({ query: searchQuery, value: searchQuery });
  useEffect(() => () => clearTimeout(searchTimer.current), [searchQuery]);
  useEffect(() => {
    // Back can cancel a pending Router render before its query reaches props.
    const restoreSearch = () => {
      clearTimeout(searchTimer.current);
      const value =
        new URLSearchParams(window.location.search).get("rack_q") ?? "";
      setSearch({ query: value, value });
    };
    window.addEventListener("popstate", restoreSearch);
    return () => window.removeEventListener("popstate", restoreSearch);
  }, []);
  const changeSearch = (value: string) => {
    setSearch({ query: searchQuery, value });
    clearTimeout(searchTimer.current);
    searchTimer.current = setTimeout(
      () => set({ rack_q: value || null, rack_cursor: null }),
      250,
    );
  };
  const gallery = useSubgraph(rackSource, {
    view: "racks",
    q: p.get("rack_q") ?? undefined,
    limit: 24,
    cursor: p.get("rack_cursor") ?? undefined,
    root_id: undefined,
    network_scope: undefined,
  });
  const rackList = useMemo(
    () =>
      [...(gallery.data?.rack_summaries ?? [])].sort(
        (a, b) =>
          a.name.localeCompare(b.name, undefined, { numeric: true }) ||
          a.rack_id.localeCompare(b.rack_id),
      ),
    [gallery.data],
  );
  const id = p.get("rack") ?? rackList[0]?.rack_id ?? "";
  const detail = useQuery({
    queryKey: [...rackSource.key, "rack-placements", id],
    enabled: source.enabled && !!id && !isGallery,
    queryFn: async ({ signal }) => {
      const first = unwrap(
        await api.GET("/topology/racks/{rack_id}/detail", {
          params: {
            path: { rack_id: id },
            query: {
              ...rackSource.source,
              view: "placements",
              limit: 100,
              detail: "summary",
            },
          },
          signal,
        }),
      );
      let page = first;
      const devices = [...first.devices];
      while (page.has_more && page.next_cursor) {
        page = unwrap(
          await api.GET("/topology/racks/{rack_id}/detail", {
            params: {
              path: { rack_id: id },
              query: {
                ...rackSource.source,
                view: "placements",
                limit: 100,
                detail: "summary",
                cursor: page.next_cursor,
              },
            },
            signal,
          }),
        );
        devices.push(...page.devices);
      }
      return { ...first, devices };
    },
    staleTime: 60_000,
    retry: false,
  });
  const nodes = useMemo(
    () =>
      [...(detail.data?.devices ?? [])].sort(
        (a, b) =>
          (b.placement?.u_start ?? -1) - (a.placement?.u_start ?? -1) ||
          a.asset.asset_id.localeCompare(b.asset.asset_id),
      ),
    [detail.data],
  );
  const ds: Device[] = useMemo(
    () =>
      nodes.map((n) => ({
        ...n.asset,
        pod_id: "",
        rack_id: n.placement?.rack_id ?? id,
        placement: n.placement,
        source_u:
          source.source.stage === "planning"
            ? sourceAssemblyStart(n)
            : undefined,
        expected_gpu_count: n.expected_gpu_count,
        depth_mm: n.model?.specification.depth_mm,
        port_count: n.port_count,
        component_counts: n.component_counts,
      })),
    [nodes, id, source.source.stage],
  );
  const isNVL72 = nvl72Systems(nodes).length > 0;
  const selectedAsset =
    (p.get("selected_kind") ?? "asset") === "asset"
      ? p.get("selected")
      : (p.get("owner") ?? p.get("selected"));
  const selectedNode =
    nodes.find((n) => n.asset.asset_id === selectedAsset) ??
    nodes.find((n) => n.asset.asset_id === p.get("selected")) ??
    nodes[0];
  const device = ds.find((d) => d.asset_id === selectedNode?.asset.asset_id);
  const summary = detail.data?.summary;
  const rack = summary
    ? rackFromSummary(summary, detail.data?.rack.model)
    : null;
  const tab =
    p.get("rack_tab") ??
    (mode === "rear"
      ? "cabling"
      : mode === "section"
        ? "installation"
        : "assets");
  const [deviceSearch, setDeviceSearch] = useState({ rack: id, value: "" });
  if (deviceSearch.rack !== id) setDeviceSearch({ rack: id, value: "" });
  const localSearch = deviceSearch.rack === id ? deviceSearch.value : "";
  const [focus, setFocus] = useState(false),
    [explode, setExplode] = useState(false),
    [side, setSide] = useState(false),
    [drafting, setDrafting] = useState(false);
  const zoom = Math.max(0.6, Math.min(2.5, Number(p.get("rack_zoom")) || 1));
  const [canvasReset, setCanvasReset] = useState(0);
  const [fitToViewport, setFitToViewport] = useState(false);
  const fitCanvas = () => {
    setFitToViewport(true);
    set({ rack_zoom: null });
    setCanvasReset((v) => v + 1);
  };
  const ports = useConnections(
    rackSource,
    {
      view: "ports",
      asset_id: device?.asset_id,
      limit: 48,
      cursor: p.get("port_cursor") ?? undefined,
    },
    !!device && !isGallery && !isNVL72 && (mode === "rear" || mode === "dual"),
  );
  const currentConnection = useConnections(
    rackSource,
    { connection_id: p.get("selected") ?? undefined, limit: 1 },
    !isGallery && !isNVL72 && p.get("selected_kind") === "connection",
  );
  const portConnections = useConnections(
    rackSource,
    {
      root_id: undefined,
      asset_id: device?.asset_id,
      port_id: p.get("port") ?? undefined,
      limit: 12,
      cursor: p.get("member_cursor") ?? undefined,
    },
    !isGallery && !isNVL72 && !!device && !!p.get("port"),
  );
  const exactPort = useConnections(
    rackSource,
    {
      view: "ports",
      asset_id: device?.asset_id,
      port_id: p.get("port") ?? undefined,
      limit: 1,
    },
    !isGallery &&
      !isNVL72 &&
      !!device &&
      !!p.get("port") &&
      !ports.data?.ports?.some((x) => x.port_id === p.get("port")),
  );
  const drawingPorts = [
    ...(ports.data?.ports ?? []),
    ...(exactPort.data?.ports ?? []),
  ].filter((x, i, a) => a.findIndex((v) => v.port_id === x.port_id) === i);
  const guideConnection =
    p.get("selected_kind") === "connection"
      ? currentConnection.data?.items[0]
      : p.get("port")
        ? portConnections.data?.items[0]
        : undefined;
  const connectedOwners =
    (guideConnection ? [guideConnection] : [])
      .flatMap((x) => [x.asset_a?.asset_id, x.asset_b?.asset_id])
      .filter((x): x is string => !!x) ?? [];
  const draftKey = `keel.topology.rack-draft.${source.source.project_id}.${source.source.cmdb_revision_id}.${id}`;
  const readDraft = (): Record<string, number> => {
    const raw = localStorage.getItem(draftKey);
    if (!raw) return {};
    try {
      const parsed: unknown = JSON.parse(raw);
      if (!parsed || typeof parsed !== "object" || Array.isArray(parsed))
        return {};
      return Object.fromEntries(
        Object.entries(parsed).filter(
          ([, value]) => typeof value === "number" && Number.isFinite(value),
        ),
      );
    } catch {
      return {};
    }
  };
  const initialDraft = () => {
    const values = readDraft();
    return {
      key: draftKey,
      values,
      history: [] as Record<string, number>[],
      persisted: JSON.stringify(values),
    };
  };
  const [draft, setDraft] = useState(initialDraft);
  if (draft.key !== draftKey) setDraft(initialDraft());
  const values = draft.key === draftKey ? draft.values : {};
  const saved = JSON.stringify(values) === draft.persisted;
  const dragSnapshot = useRef<Record<string, number> | null>(null);
  const canPlace = (d: Device, u: number) =>
    !!rack &&
    !!d.placement &&
    u >= 1 &&
    u + d.placement.u_height <= rack.height_u + 1 &&
    !ds.some(
      (other) =>
        other.asset_id !== d.asset_id &&
        other.placement &&
        (other.placement.mounting_face === d.placement!.mounting_face ||
          other.placement.mounting_face === "both" ||
          d.placement!.mounting_face === "both") &&
        u <
          (values[other.asset_id] ?? other.placement.u_start) +
            other.placement.u_height &&
        u + d.placement!.u_height >
          (values[other.asset_id] ?? other.placement.u_start),
    );
  const remember = () =>
    setDraft((v) => ({
      ...v,
      history: [...v.history, v.values],
    }));
  const move = (delta: number) => {
    if (!device?.placement) return;
    const u = (values[device.asset_id] ?? device.placement.u_start) + delta;
    if (canPlace(device, u)) {
      remember();
      setDraft((v) => ({
        ...v,
        values: { ...v.values, [device.asset_id]: u },
      }));
    }
  };
  const setTab = (next: string) => set({ rack_tab: next });
  const openRack = (rackId: string, asset?: string) =>
    set({
      rack: rackId,
      mode: "spatial",
      selected: asset ?? null,
      selected_kind: asset ? "asset" : null,
      owner: asset ?? null,
      port: null,
      member: null,
      member_cursor: null,
      mapping_cursor: null,
      port_cursor: null,
      root: null,
      network: null,
    });
  const select = (asset: string, rear = false) => {
    set({
      rack: id,
      selected: asset,
      selected_kind: "asset",
      owner: asset,
      port: device?.asset_id === asset ? p.get("port") : null,
      member_cursor: null,
      port_cursor: device?.asset_id === asset ? p.get("port_cursor") : null,
      mapping_cursor: null,
      rack_tab: rear ? "cabling" : tab,
    });
  };
  const changeMode = (next: string) =>
    set({
      mode: next,
      rack: id || null,
      rack_tab:
        next === "rear"
          ? "cabling"
          : next === "section"
            ? "installation"
            : next === "front"
              ? "assets"
              : tab,
    });
  const canvas = useRef<HTMLDivElement>(null);
  const selectedAssetId = device?.asset_id;
  useEffect(() => {
    const scroll =
      canvas.current?.querySelector<HTMLElement>("[data-rack-scroll]");
    const target = canvas.current?.querySelector<SVGGraphicsElement>(
      `[data-rack-asset="${selectedAssetId}"]`,
    );
    if (!scroll || !target) return;
    const frame = scroll.getBoundingClientRect(),
      item = target.getBoundingClientRect();
    if (item.top < frame.top || item.bottom > frame.bottom)
      scroll.scrollTop +=
        item.top - frame.top - (frame.height - item.height) / 2;
  }, [selectedAssetId, mode, fitToViewport]);
  const exportSVG = () => {
    const original = canvas.current?.querySelector("svg");
    if (!original) return;
    const clone = original.cloneNode(true) as SVGSVGElement;
    const descendants = original.querySelectorAll("*");
    clone.querySelectorAll("*").forEach((el, index) => {
      const style = getComputedStyle(descendants[index]);
      for (const key of [
        "fill",
        "stroke",
        "color",
        "font-family",
        "font-size",
        "font-weight",
        "letter-spacing",
        "stroke-width",
        "stroke-dasharray",
        "opacity",
      ]) {
        const value = style.getPropertyValue(key);
        if (!value.includes("url("))
          (el as SVGElement).style.setProperty(key, value);
      }
    });
    clone.setAttribute("xmlns", "http://www.w3.org/2000/svg");
    clone.setAttribute("width", String(original.viewBox.baseVal.width));
    clone.setAttribute("height", String(original.viewBox.baseVal.height));
    const label = document.createElementNS(
      "http://www.w3.org/2000/svg",
      "title",
    );
    label.textContent = `${summary?.name ?? id} · ${t(Object.keys(values).length ? "rack.draftNote" : "rack.placementOnly")} · ${source.source.cmdb_revision_id}`;
    clone.prepend(label);
    const url = URL.createObjectURL(
      new Blob([new XMLSerializer().serializeToString(clone)], {
        type: "image/svg+xml",
      }),
    );
    const a = document.createElement("a");
    a.href = url;
    a.download = `${summary?.name ?? id}-${mode}.svg`;
    a.click();
    URL.revokeObjectURL(url);
  };
  const visible = ds
    .filter((d) =>
      `${d.display_name} ${d.model_name ?? ""} ${d.device_role ?? ""}`
        .toLowerCase()
        .includes(localSearch.toLowerCase()),
    )
    .sort(
      (a, b) =>
        (b.placement?.u_start ?? b.source_u ?? -1) -
          (a.placement?.u_start ?? a.source_u ?? -1) ||
        a.asset_id.localeCompare(b.asset_id),
    );
  const rackIndex = rackList.findIndex((x) => x.rack_id === id);
  const rackName = rackList[rackIndex]?.name ?? summary?.name;
  const topMode =
    mode === "gallery" ? "gallery" : mode === "room" ? "room" : "workspace";
  const icon = (d: Device) =>
    d.asset_type === "server" ? (
      <Server className="size-4 shrink-0" />
    ) : d.asset_type === "switch" ? (
      <Network className="size-4 shrink-0" />
    ) : (
      <Box className="size-4 shrink-0" />
    );
  const iconButton = (
    label: string,
    onClick: () => void,
    Icon: typeof Focus,
    active = false,
  ) => (
    <Button
      variant={active ? "secondary" : "ghost"}
      size="icon"
      className="size-8"
      title={t(label)}
      aria-label={t(label)}
      onClick={onClick}
    >
      <Icon className="size-4" />
    </Button>
  );
  return (
    <section className="space-y-3" data-testid="rack-workspace">
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="mr-2 text-base font-semibold">Spatial Rack</h2>
        <Tabs
          value={topMode}
          onValueChange={(v) => changeMode(v === "workspace" ? "spatial" : v)}
        >
          <TabsList className="h-9">
            {["workspace", "gallery", "room"].map((v) => (
              <TabsTrigger value={v} key={v} className="text-xs">
                {t("rack." + v)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
        <div className="ml-auto flex items-center gap-2">
          {isGallery ? (
            <div className="relative">
              <Search className="absolute left-2.5 top-2.5 size-4 text-muted-foreground" />
              <Input
                className="h-9 w-72 pl-9"
                aria-label={t("rack.search")}
                placeholder={t("rack.search")}
                value={search.value}
                onChange={(e) => changeSearch(e.target.value)}
              />
            </div>
          ) : (
            <Popover
              open={rackPickerOpen}
              onOpenChange={(open) => {
                if (open && id && !p.has("rack")) set({ rack: id });
                setRackPickerOpen(open);
              }}
            >
              <PopoverTrigger asChild>
                <Button
                  variant="outline"
                  role="combobox"
                  aria-expanded={rackPickerOpen}
                  aria-label={t("rack.rack")}
                  className="h-9 w-40 justify-between"
                >
                  <span className="truncate">{rackName ?? t("rack.rack")}</span>
                  <ChevronsUpDown className="size-3.5 shrink-0 text-muted-foreground" />
                </Button>
              </PopoverTrigger>
              <PopoverContent align="end" className="w-64 p-0">
                <Command shouldFilter={false}>
                  <CommandInput
                    value={search.value}
                    onValueChange={changeSearch}
                    placeholder={t("rack.search")}
                    aria-label={t("rack.search")}
                  />
                  <CommandList>
                    <CommandEmpty>
                      {gallery.isFetching
                        ? t("topo.loading")
                        : t("rack.noMatch")}
                    </CommandEmpty>
                    {rackList.map((rack) => (
                      <CommandItem
                        key={rack.rack_id}
                        value={rack.rack_id}
                        onSelect={() => {
                          openRack(rack.rack_id);
                          setRackPickerOpen(false);
                        }}
                      >
                        {rack.name}
                      </CommandItem>
                    ))}
                  </CommandList>
                </Command>
                {gallery.data && (
                  <Pager
                    more={gallery.data.has_more}
                    cursor={gallery.data.next_cursor}
                    name="rack_cursor"
                    set={set}
                  />
                )}
              </PopoverContent>
            </Popover>
          )}
        </div>
      </div>
      <QueryState
        query={{ ...gallery, isPending: isGallery && gallery.isPending }}
      />
      {isGallery ? (
        <>
          <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-y py-2 text-xs text-muted-foreground">
            <span className="font-medium text-foreground">
              {gallery.data?.coverage.total ?? "—"} {t("rack.rack")}
            </span>
            <span>
              {rackList.reduce((n, r) => n + r.device_count, 0)}{" "}
              {t("rack.devices")} · {t("rack.currentPage")}
            </span>
            <span className="ml-auto">
              {t(mode === "room" ? "rack.room" : "rack.capacityNote")}
            </span>
            {gallery.data && (
              <div className="ml-auto">
                <Pager
                  more={gallery.data.has_more}
                  cursor={gallery.data.next_cursor}
                  name="rack_cursor"
                  set={set}
                />
              </div>
            )}
          </div>
          {mode === "room" && rackList.length > 0 ? (
            <Suspense fallback={<Skeleton className="h-[600px]" />}>
              <Room
                racks={rackList}
                selected={id}
                onPick={(rack) => set({ rack })}
                onSelect={openRack}
              />
            </Suspense>
          ) : (
            <div className="grid grid-cols-2 gap-4 xl:grid-cols-4 2xl:grid-cols-5">
              {rackList.map((s) => {
                const r = rackFromSummary(s);
                const scale =
                  !r && source.source.stage === "planning"
                    ? s.planned_rack_height_u
                    : undefined;
                const plannedPreview =
                  scale != null ||
                  (!r &&
                    source.source.stage === "planning" &&
                    s.has_recorded_planned_u_positions);
                return (
                  <article
                    key={s.rack_id}
                    data-rack-gallery={s.rack_id}
                    className="overflow-hidden rounded-xl border bg-surface transition-shadow hover:shadow-md"
                  >
                    <button
                      className="w-full text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      onClick={() => openRack(s.rack_id)}
                    >
                      <header className="flex items-center justify-between px-4 pt-3">
                        <h3 className="font-semibold">{s.name}</h3>
                        <span className="text-xs text-muted-foreground">
                          {scale
                            ? zh
                              ? `规划 ${scale}U`
                              : `${scale}U plan`
                            : plannedPreview
                              ? zh
                                ? "有规划 U 位"
                                : "Planned U positions"
                              : `${s.rack_height_u ?? "—"}U`}
                        </span>
                      </header>
                      <div className="h-56 overflow-hidden px-3 pt-2">
                        {r ? (
                          <Elevation
                            rack={r}
                            devices={previewDevices(s)}
                            compact
                            selected=""
                            onSelect={() => openRack(s.rack_id)}
                          />
                        ) : plannedPreview ? (
                          <div
                            data-testid="nvl72-rack-planning-preview"
                            className="mx-auto flex h-full max-w-32 gap-2 py-3"
                          >
                            {scale && (
                              <span className="flex flex-col justify-between text-[10px] tabular-nums text-muted-foreground">
                                <span>{scale}U</span>
                                <span>1U</span>
                              </span>
                            )}
                            <div className="grid flex-1 place-content-center gap-1 rounded-md border-2 border-primary/25 bg-muted/40 text-center">
                              <Box className="mx-auto size-5 text-primary" />
                              <span className="text-xs font-semibold">
                                NVL72
                              </span>
                              <span className="text-[10px] text-muted-foreground">
                                {scale
                                  ? zh
                                    ? "规划刻度"
                                    : "Planning scale"
                                  : zh
                                    ? "查看已记录 U 位"
                                    : "View recorded U positions"}
                              </span>
                            </div>
                          </div>
                        ) : (
                          <div className="flex h-full items-center justify-center text-xs text-muted-foreground">
                            {t("rack.unknownHeight")}
                          </div>
                        )}
                      </div>
                      {plannedPreview ? (
                        <div className="space-y-1 px-4 pt-2 pb-4 text-xs text-muted-foreground">
                          <div>
                            {s.device_count}{" "}
                            {zh ? "登记对象" : "registered assets"}
                          </div>
                          <div>
                            {s.expected_gpu_count ?? "—"}{" "}
                            {t("rack.expectedGPU")}
                          </div>
                        </div>
                      ) : (
                        <>
                          <div className="mx-4 my-3 h-1 overflow-hidden rounded bg-muted">
                            <div
                              className="h-full bg-primary/70"
                              style={{
                                width:
                                  s.rack_height_u && s.occupied_u != null
                                    ? `${Math.min(100, (s.occupied_u / s.rack_height_u) * 100)}%`
                                    : "0%",
                              }}
                            />
                          </div>
                          <div className="space-y-1.5 px-4 pb-4 text-xs">
                            <div className="flex justify-between">
                              <span>
                                {s.occupied_u ?? "—"} / {s.rack_height_u ?? "—"}
                                U
                              </span>
                              <span className="text-muted-foreground">
                                {s.rack_height_u &&
                                s.occupied_u != null &&
                                s.placement_count >= s.device_count
                                  ? `${s.rack_height_u - s.occupied_u}U ${t("rack.vacant")}`
                                  : t("rack.positionUnknown")}
                              </span>
                            </div>
                            <div className="text-muted-foreground">
                              {s.server_count} {t("rack.servers")} ·{" "}
                              {s.switch_count} {t("rack.switches")}
                            </div>
                            <div className="text-muted-foreground">
                              {s.expected_gpu_count ?? "—"}{" "}
                              {t("rack.expectedGPU")}
                            </div>
                          </div>
                        </>
                      )}
                    </button>
                  </article>
                );
              })}
            </div>
          )}
          {gallery.data && !rackList.length && (
            <p className="rounded-xl border bg-surface p-12 text-center text-muted-foreground">
              {searchQuery ? t("rack.noMatch") : noRacks}
            </p>
          )}
        </>
      ) : (
        <>
          <QueryState
            query={{
              ...detail,
              isPending:
                !detail.data &&
                !gallery.error &&
                (gallery.isPending || (!!id && detail.isPending)),
            }}
          />
          {gallery.data && !id && !rackList.length && (
            <p className="rounded-xl border bg-surface p-12 text-center text-muted-foreground">
              {searchQuery ? t("rack.noMatch") : noRacks}
            </p>
          )}
          {detail.data && isNVL72 && (
            <NVL72RackWorkspace
              key={id}
              source={rackSource}
              nodes={nodes}
              rackNode={detail.data.rack}
              summary={summary}
              set={set}
            />
          )}
          {detail.data && !isNVL72 && (
            <div
              className="overflow-hidden rounded-xl border bg-surface"
              data-testid="rack-spatial-workspace"
            >
              <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-b px-4 py-2.5">
                <span className="text-sm font-semibold">
                  {summary?.name ?? detail.data.rack.asset.display_name}
                </span>
                <span className="text-xs text-muted-foreground">
                  {summary?.rack_height_u ?? "—"}U
                </span>
                <span className="text-xs text-muted-foreground">
                  {detail.data.coverage.total} {t("rack.devices")}
                </span>
                <span className="text-xs text-muted-foreground">
                  {summary?.occupied_u ?? "—"}U {t("rack.occupied")}
                </span>
                <Tabs
                  className="ml-auto"
                  value={p.get("overlay") ?? "asset"}
                  onValueChange={(v) => set({ overlay: v })}
                >
                  <TabsList className="h-8 bg-[#eaf0f7]">
                    {["asset", "capacity", "compute"].map((v) => (
                      <TabsTrigger
                        key={v}
                        value={v}
                        className="h-7 px-2 text-xs"
                      >
                        {t("rack." + v)}
                      </TabsTrigger>
                    ))}
                  </TabsList>
                </Tabs>
              </div>
              <div className="grid min-h-[520px] xl:h-[calc(100dvh-330px)] xl:grid-cols-[168px_minmax(0,1fr)_385px] 2xl:grid-cols-[180px_minmax(0,1fr)_430px]">
                <aside className="hidden min-h-0 flex-col border-r bg-surface-subtle/40 xl:flex">
                  <header className="flex justify-between px-3 pt-3 text-xs font-medium">
                    <span>{t("rack.objects")}</span>
                    <span className="text-muted-foreground">{ds.length}</span>
                  </header>
                  <div className="relative m-2">
                    <Search className="absolute left-2 top-2.5 size-3.5 text-muted-foreground" />
                    <Input
                      className="h-8 pl-7 text-xs"
                      placeholder={t("rack.searchDevices")}
                      aria-label={t("rack.objects")}
                      value={localSearch}
                      onChange={(e) =>
                        setDeviceSearch({ rack: id, value: e.target.value })
                      }
                    />
                  </div>
                  <div className="min-h-0 flex-1 overflow-auto px-1.5">
                    {visible.map((d) => (
                      <Button
                        key={d.asset_id}
                        data-rack-tree={d.asset_id}
                        variant={
                          device?.asset_id === d.asset_id
                            ? "secondary"
                            : "ghost"
                        }
                        className={
                          "mb-1 h-auto w-full justify-start gap-2 rounded-md border px-2 py-2.5 text-left " +
                          (device?.asset_id === d.asset_id
                            ? "border-[#d9dcff] bg-[#edeeff] hover:bg-[#edeeff]"
                            : "border-transparent")
                        }
                        title={d.display_name}
                        onClick={() => select(d.asset_id)}
                      >
                        <span
                          className={
                            "rounded p-1 " +
                            (d.asset_type === "switch"
                              ? "bg-[#e5f1ef] text-[#608c89]"
                              : "bg-[#e8edf6] text-[#6c87ad]")
                          }
                        >
                          {icon(d)}
                        </span>
                        <span className="min-w-0">
                          <span className="block truncate text-xs font-medium">
                            {d.display_name}
                          </span>
                          <span className="mt-1 block text-xs font-normal text-muted-foreground">
                            {d.placement
                              ? `U${values[d.asset_id] ?? d.placement.u_start} · ${d.placement.u_height}U`
                              : d.source_u != null
                                ? `U${d.source_u} · ${t("rack.sourceU")}`
                                : t("rack.positionUnknown")}
                          </span>
                        </span>
                      </Button>
                    ))}
                    {!visible.length && (
                      <p className="p-3 text-xs text-muted-foreground">
                        {t("rack.noMatch")}
                      </p>
                    )}
                  </div>
                  <div className="grid grid-cols-2 gap-2 border-y p-3 text-xs">
                    <div>
                      <strong className="block text-base font-semibold">
                        {summary?.server_count ?? 0}
                      </strong>
                      <span className="text-muted-foreground">
                        {t("rack.servers")}
                      </span>
                    </div>
                    <div>
                      <strong className="block text-base font-semibold">
                        {summary?.switch_count ?? 0}
                      </strong>
                      <span className="text-muted-foreground">
                        {t("rack.switches")}
                      </span>
                    </div>
                    <div className="col-span-2 flex items-center justify-between">
                      <span className="text-muted-foreground">
                        {t("rack.expectedGPU")}
                      </span>
                      <strong>{summary?.expected_gpu_count ?? "—"}</strong>
                    </div>
                  </div>
                  <div className="max-h-40 overflow-auto p-2">
                    <p className="mb-2 px-1 text-xs text-muted-foreground">
                      {t("rack.scope")}
                    </p>
                    <div
                      role="group"
                      aria-label={t("rack.scope")}
                      className="grid grid-cols-1 gap-1"
                    >
                      {rackList.map((r) => (
                        <Button
                          variant={id === r.rack_id ? "secondary" : "ghost"}
                          size="sm"
                          className="h-7 min-w-0 justify-start px-2 text-left text-xs"
                          key={r.rack_id}
                          title={r.name}
                          aria-current={id === r.rack_id ? "true" : undefined}
                          onClick={() => openRack(r.rack_id)}
                        >
                          <span className="min-w-0 flex-1 truncate">
                            {r.name}
                          </span>
                        </Button>
                      ))}
                    </div>
                    {gallery.data && (
                      <Pager
                        more={gallery.data.has_more}
                        cursor={gallery.data.next_cursor}
                        name="rack_cursor"
                        set={set}
                      />
                    )}
                  </div>
                  <div className="flex shrink-0 items-center justify-between border-t px-2 py-1 text-xs">
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-6"
                      disabled={rackIndex <= 0}
                      aria-label={t("rack.back")}
                      onClick={() => openRack(rackList[rackIndex - 1].rack_id)}
                    >
                      <ChevronLeft className="size-3.5" />
                    </Button>
                    <span className="truncate text-muted-foreground">
                      {Object.keys(values).length
                        ? t("rack.draftNote")
                        : t("rack.placementOnly")}
                    </span>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-6"
                      disabled={
                        rackIndex < 0 || rackIndex >= rackList.length - 1
                      }
                      aria-label={t("rack.more")}
                      onClick={() => openRack(rackList[rackIndex + 1].rack_id)}
                    >
                      <ChevronRight className="size-3.5" />
                    </Button>
                  </div>
                </aside>
                <div className="flex min-h-0 min-w-0 flex-col bg-surface-subtle/40">
                  <div className="flex shrink-0 flex-wrap items-center gap-1 border-b bg-surface px-2 py-2">
                    <Tabs value={mode} onValueChange={changeMode}>
                      <TabsList className="h-8 bg-[#eaf0f7]">
                        {["spatial", "dual", "front", "rear", "section"].map(
                          (v) => (
                            <TabsTrigger
                              className="h-7 px-2 text-xs"
                              key={v}
                              value={v}
                            >
                              {t("rack." + v)}
                            </TabsTrigger>
                          ),
                        )}
                      </TabsList>
                    </Tabs>
                    <div className="ml-auto flex">
                      {iconButton(
                        "rack.focus",
                        () => setFocus(!focus),
                        Focus,
                        focus,
                      )}
                      {iconButton(
                        "rack.explode",
                        () => setExplode(!explode),
                        Layers,
                        explode,
                      )}
                      {iconButton(
                        "rack.side",
                        () => setSide(!side),
                        PanelLeftClose,
                        side,
                      )}
                    </div>
                  </div>
                  <div
                    ref={canvas}
                    className="relative min-h-[450px] flex-1 overflow-hidden bg-[#eef2f6] xl:min-h-0"
                    data-testid="rack-canvas"
                  >
                    <div
                      className="h-full w-full overflow-auto"
                      data-rack-scroll
                    >
                      {rack &&
                        ds.some((d) => !d.placement && d.source_u != null) && (
                          <p className="px-4 pt-3 text-xs text-muted-foreground">
                            {t("rack.sourcePlacement")}
                          </p>
                        )}
                      {rack ? (
                        <RackCanvas
                          key={`${id}:${canvasReset}`}
                          rack={rack}
                          devices={ds}
                          selected={device?.asset_id ?? ""}
                          highlighted={connectedOwners}
                          ports={drawingPorts}
                          portSummaries={[
                            ...(ports.data?.port_summaries ?? []),
                            ...(exactPort.data?.port_summaries ?? []),
                          ]}
                          selectedPort={p.get("port")}
                          connection={guideConnection}
                          onConnection={(connection) =>
                            set({
                              selected: connection,
                              selected_kind: "connection",
                              owner: device?.asset_id ?? null,
                              rack_tab: "cabling",
                            })
                          }
                          onEndpoint={(asset, port, rackId) =>
                            set({
                              view: rackId ? "racks" : "cabling",
                              rack: rackId ?? null,
                              mode: rackId ? "rear" : "panel",
                              selected: port ?? asset,
                              selected_kind: port ? "port" : "asset",
                              owner: asset,
                              port: port ?? null,
                              rack_tab: "cabling",
                              port_cursor: null,
                              member_cursor: null,
                              mapping_cursor: null,
                            })
                          }
                          mode={mode}
                          overlay={p.get("overlay") ?? "asset"}
                          freeU={detail.data.free_u_intervals}
                          focus={focus}
                          explode={explode}
                          side={side}
                          zoom={zoom}
                          fitToViewport={fitToViewport}
                          drafts={values}
                          onSelect={select}
                          onPort={(port) =>
                            set({
                              selected: port.port_id,
                              selected_kind: "port",
                              owner: port.owner_asset_id,
                              port: port.port_id,
                              rack_tab: "cabling",
                              member_cursor: null,
                            })
                          }
                          onDraftStart={
                            drafting
                              ? () => {
                                  dragSnapshot.current = values;
                                }
                              : undefined
                          }
                          onDraftMove={
                            drafting
                              ? (asset, u) => {
                                  const d = ds.find(
                                    (d) => d.asset_id === asset,
                                  );
                                  if (
                                    d &&
                                    canPlace(d, u) &&
                                    (values[asset] ?? d.placement?.u_start) !==
                                      u
                                  ) {
                                    const before = dragSnapshot.current;
                                    dragSnapshot.current = null;
                                    setDraft((v) => ({
                                      ...v,
                                      history: before
                                        ? [...v.history, before]
                                        : v.history,
                                      values: { ...v.values, [asset]: u },
                                    }));
                                  }
                                }
                              : undefined
                          }
                        />
                      ) : (
                        <div className="mx-auto max-w-md px-4 py-5">
                          <p className="mb-3 text-xs text-muted-foreground">
                            {t("rack.unknownHeight")}
                          </p>
                          <div className="divide-y rounded-lg border bg-surface">
                            {visible.map((d) => (
                              <Button
                                key={d.asset_id}
                                variant={
                                  device?.asset_id === d.asset_id
                                    ? "secondary"
                                    : "ghost"
                                }
                                className="w-full justify-between gap-3 rounded-none px-3 text-xs"
                                onClick={() =>
                                  select(d.asset_id, mode === "rear")
                                }
                              >
                                <span
                                  className="truncate"
                                  title={d.display_name}
                                >
                                  {d.display_name}
                                </span>
                                <span className="shrink-0 text-muted-foreground">
                                  {d.source_u == null
                                    ? t("rack.positionUnknown")
                                    : `U${d.source_u} · ${t("rack.sourceU")}`}
                                </span>
                              </Button>
                            ))}
                          </div>
                        </div>
                      )}
                    </div>
                    <div className="absolute bottom-3 right-3 z-10 flex items-center rounded-md border bg-surface/95 p-1 shadow-sm">
                      {iconButton(
                        "rack.zoomOut",
                        () => {
                          setFitToViewport(false);
                          set({
                            rack_zoom: String(Math.max(0.6, zoom - 0.15)),
                          });
                        },
                        Minus,
                      )}
                      <span className="w-10 text-center text-xs tabular-nums">
                        {Math.round(zoom * 100)}%
                      </span>
                      {iconButton(
                        "rack.zoomIn",
                        () => {
                          setFitToViewport(false);
                          set({
                            rack_zoom: String(Math.min(2.5, zoom + 0.15)),
                          });
                        },
                        Plus,
                      )}
                      {iconButton("rack.fit", fitCanvas, Maximize)}
                    </div>
                  </div>
                  {rack && (
                    <div className="flex shrink-0 items-center gap-3 border-t bg-surface px-3 py-2">
                      <span className="text-xs text-muted-foreground">U1</span>
                      <div className="flex min-w-0 flex-1 gap-px">
                        {Array.from({ length: rack.height_u * 2 }, (_, i) => {
                          const u = i / 2 + 1,
                            d = ds.find(
                              (x) =>
                                x.placement &&
                                u >=
                                  (values[x.asset_id] ?? x.placement.u_start) &&
                                u <
                                  (values[x.asset_id] ?? x.placement.u_start) +
                                    x.placement.u_height,
                            );
                          return (
                            <button
                              key={i}
                              className={
                                "h-2.5 min-w-0 flex-1 rounded-[1px] " +
                                (d?.asset_id === device?.asset_id
                                  ? "bg-[#747ce0]"
                                  : d
                                    ? "bg-[#a2afc7]"
                                    : "bg-muted")
                              }
                              title={`U${u}${d ? " · " + d.display_name : ""}`}
                              aria-label={`U${u}${d ? " " + d.display_name : ""}`}
                              onClick={() => d && select(d.asset_id)}
                            />
                          );
                        })}
                      </div>
                      <span className="text-xs text-muted-foreground">
                        U{rack.height_u}
                      </span>
                    </div>
                  )}
                  <footer className="flex shrink-0 flex-wrap items-center gap-1 border-t bg-surface px-2 py-1">
                    <span className="mr-auto flex items-center gap-2 text-[10px] text-muted-foreground">
                      <span className="w-3 border-t border-[#8194b7]" />
                      {t("rack.registeredPosition")}
                      <span className="ml-2 w-3 border-t border-dashed border-[#8194b7]" />
                      {t("rack.unbounded")}
                    </span>
                    <Button
                      variant={drafting ? "secondary" : "ghost"}
                      size="sm"
                      className="h-8 text-xs"
                      onClick={() => setDrafting(!drafting)}
                    >
                      {t("rack.draft")}
                    </Button>
                    {iconButton("rack.export", exportSVG, Download)}
                  </footer>
                  {drafting && (
                    <div className="flex shrink-0 flex-wrap items-center gap-1 border-t px-2 py-2 text-xs">
                      <span className="mr-auto text-muted-foreground">
                        {saved ? t("rack.saved") : t("rack.draftNote")}
                      </span>
                      <Button
                        size="icon"
                        variant="ghost"
                        className="size-7"
                        aria-label={t("rack.up")}
                        disabled={
                          !device?.placement ||
                          !canPlace(
                            device,
                            (values[device?.asset_id ?? ""] ??
                              device?.placement?.u_start ??
                              0) + 0.5,
                          )
                        }
                        onClick={() => move(0.5)}
                      >
                        <ArrowUp className="size-3.5" />
                      </Button>
                      <Button
                        size="icon"
                        variant="ghost"
                        className="size-7"
                        aria-label={t("rack.down")}
                        disabled={
                          !device?.placement ||
                          !canPlace(
                            device,
                            (values[device?.asset_id ?? ""] ??
                              device?.placement?.u_start ??
                              0) - 0.5,
                          )
                        }
                        onClick={() => move(-0.5)}
                      >
                        <ArrowDown className="size-3.5" />
                      </Button>
                      <Button
                        size="icon"
                        variant="ghost"
                        className="size-7"
                        aria-label={t("rack.undo")}
                        disabled={!draft.history.length}
                        onClick={() =>
                          setDraft((v) => ({
                            ...v,
                            values: v.history.at(-1)!,
                            history: v.history.slice(0, -1),
                          }))
                        }
                      >
                        <Undo2 className="size-3.5" />
                      </Button>
                      <Button
                        size="icon"
                        variant="ghost"
                        className="size-7"
                        aria-label={t("rack.reset")}
                        disabled={
                          !Object.keys(values).length &&
                          draft.persisted === "{}"
                        }
                        onClick={() => {
                          localStorage.removeItem(draftKey);
                          setDraft({
                            key: draftKey,
                            values: {},
                            history: [],
                            persisted: "{}",
                          });
                        }}
                      >
                        <RotateCcw className="size-3.5" />
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        className="h-7 text-xs"
                        disabled={saved}
                        onClick={() => {
                          localStorage.setItem(
                            draftKey,
                            JSON.stringify(values),
                          );
                          setDraft((v) => ({
                            ...v,
                            persisted: JSON.stringify(v.values),
                          }));
                        }}
                      >
                        <Save className="size-3" />
                        {t("rack.saveDraft")}
                      </Button>
                    </div>
                  )}
                </div>
                <RackInformation
                  source={rackSource}
                  rackId={id}
                  node={selectedNode}
                  rackNode={detail.data.rack}
                  tab={tab}
                  setTab={setTab}
                  set={set}
                />
              </div>
            </div>
          )}
        </>
      )}
    </section>
  );
}
