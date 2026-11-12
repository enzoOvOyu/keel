import { useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap, APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import {
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  ArrowDown,
  Undo2,
  Save,
  RotateCcw,
  Focus,
  Layers,
  PanelLeftClose,
  Download,
  Search,
  Server,
  Network,
  Box,
  ChevronRight,
} from "lucide-react";
import { Elevation } from "./RackElevation";
import { Modes, Choice, Empty, type SetView } from "./shared";
import { Pager, QueryState } from "./QueryShared";
import {
  useSubgraph,
  useConnections,
  type S,
  type useTopologySource,
} from "./query";
import type { Device, Rack } from "./model";
type Source = ReturnType<typeof useTopologySource>;
function rackModel(
  s: S["TopologyRackSummary"],
  model?: S["CmdbPinnedModelRevision"] | null,
): Rack | null {
  if (!s.rack_height_u) return null;
  return {
    rack_id: s.rack_id,
    name: s.name,
    pod_id: "",
    height_u: s.rack_height_u,
    depth_mm: model?.specification.depth_mm ?? null,
    model_name: "",
    model_revision_id: s.model_revision_id ?? "",
    specification: model?.specification ?? {},
    expected_power_models: [],
  };
}
function devices(s: S["TopologyRackSummary"]): Device[] {
  return s.placement_preview.map((p) => ({
    asset_id: p.asset_id,
    display_name: p.display_name,
    asset_type: p.asset_type as Device["asset_type"],
    device_role: undefined,
    model_name: undefined,
    model_revision_id: null,
    fact_state: "planned",
    pod_id: "",
    rack_id: s.rack_id,
    placement: {
      u_start: p.u_start,
      u_height: p.u_height,
      mounting_face: p.mounting_face as NonNullable<
        Device["placement"]
      >["mounting_face"],
    },
    expected_gpu_count: null,
  }));
}
export function QueryRacks({ source, set }: { source: Source; set: SetView }) {
  const p = source.params,
    mode = p.get("mode") ?? "gallery",
    id = p.get("rack") ?? "";
  const gallery = useSubgraph(
    source,
    {
      view: "racks",
      limit: 12,
      q: p.get("q") || undefined,
      cursor: p.get("rack_cursor") || undefined,
    },
    true,
  );
  const detail = useQuery({
    queryKey: [...source.key, "rack", id],
    enabled: source.enabled && !!id && mode !== "gallery",
    queryFn: async ({ signal }) => {
      // Drain only the selected rack's placement pages; never the project or port inventory.
      const first = unwrap(
        await api.GET("/topology/racks/{rack_id}/detail", {
          params: {
            path: { rack_id: id },
            query: {
              ...source.source,
              view: "placements",
              detail: "full",
              limit: 100,
            },
          },
          signal,
        }),
      );
      let page = first;
      const all = [...first.devices];
      while (page.has_more && page.next_cursor) {
        page = unwrap(
          await api.GET("/topology/racks/{rack_id}/detail", {
            params: {
              path: { rack_id: id },
              query: {
                ...source.source,
                view: "placements",
                detail: "full",
                limit: 100,
                cursor: page.next_cursor,
              },
            },
            signal,
          }),
        );
        all.push(...page.devices);
      }
      return { ...first, devices: all };
    },
    retry: false,
  });
  const selectedConnection = useConnections(
    source,
    { connection_id: p.get("selected") || undefined, limit: 1 },
    !!id && p.get("selected_kind") === "connection",
  );

  const ds: Device[] =
    detail.data?.devices.map((n) => ({
      ...n.asset,
      pod_id: "",
      rack_id: n.placement?.rack_id ?? "",
      placement: n.placement,
      expected_gpu_count: n.expected_gpu_count,
      depth_mm: n.model?.specification.depth_mm,
    })) ?? [];
  const selectedOwners = [
    selectedConnection.data?.items[0]?.asset_a?.asset_id,
    selectedConnection.data?.items[0]?.asset_b?.asset_id,
  ].filter((v): v is string => !!v);
  const selection = p.get("selected") ?? "";
  const device =
    ds.find((d) => d.asset_id === selection) ??
    ds.find((d) => selectedOwners.includes(d.asset_id)) ??
    ds[0];
  const selectedNode = detail.data?.devices.find(
    (n) => n.asset.asset_id === device?.asset_id,
  );
  const summary = detail.data?.summary;
  const rack = summary ? rackModel(summary, detail.data?.rack.model) : null;
  const [information, setInformation] = useState(
    mode === "rear"
      ? "cabling"
      : mode === "section"
        ? "installation"
        : "devices",
  );
  const [deviceType, setDeviceType] = useState("all");
  const [search, setSearch] = useState("");
  const [focus, setFocus] = useState(false),
    [explode, setExplode] = useState(false),
    [cutaway, setCutaway] = useState(false);
  const rackCanvas = useRef<HTMLDivElement>(null);
  const draftKey = `keel.topology.layout.v2.${source.source.project_id}.${source.source.cmdb_revision_id}.${id}`;
  const readDrafts = (key: string): Record<string, number> => {
    try {
      return JSON.parse(localStorage.getItem(key) ?? "{}");
    } catch {
      return {};
    }
  };
  const [draftState, setDraftState] = useState(() => ({
    key: draftKey,
    values: readDrafts(draftKey),
    history: [] as Record<string, number>[],
    saved: false,
  }));
  if (draftState.key !== draftKey)
    setDraftState({
      key: draftKey,
      values: readDrafts(draftKey),
      history: [],
      saved: false,
    });
  const drafts = draftState.key === draftKey ? draftState.values : {};
  const portInventory = useConnections(
    source,
    {
      view: "ports",
      asset_id: device?.asset_id,
      limit: 48,
      cursor: p.get("port_cursor") || undefined,
    },
    !!device && mode !== "gallery",
  );
  const rackConnections = useConnections(
    source,
    {
      root_id: id,
      asset_id: device?.asset_id,
      port_id: p.get("port") || undefined,
      limit: 12,
      cursor: p.get("member_cursor") || undefined,
    },
    !!device && mode !== "gallery" && information === "cabling",
  );
  const ports = portInventory.data?.ports ?? [];
  const selectedPort = ports.find((port) => port.port_id === p.get("port"));
  const canPlace = (d: Device, u: number) =>
    !!rack &&
    !!d.placement &&
    u >= 1 &&
    u + d.placement.u_height <= rack.height_u + 1 &&
    !ds.some(
      (x) =>
        x.asset_id !== d.asset_id &&
        x.placement &&
        (x.placement.mounting_face === d.placement!.mounting_face ||
          x.placement.mounting_face === "both" ||
          d.placement!.mounting_face === "both") &&
        u <
          (drafts[x.asset_id] ?? x.placement.u_start) + x.placement.u_height &&
        u + d.placement!.u_height > (drafts[x.asset_id] ?? x.placement.u_start),
    );
  const beginDraft = () =>
    setDraftState((v) => ({
      ...v,
      history: [...v.history, v.values],
      saved: false,
    }));
  const move = (delta: number) => {
    if (!device?.placement) return;
    const u = (drafts[device.asset_id] ?? device.placement.u_start) + delta;
    if (!canPlace(device, u)) return;
    beginDraft();
    setDraftState((v) => ({
      ...v,
      values: { ...v.values, [device.asset_id]: u },
      saved: false,
    }));
  };
  const selectDevice = (asset: string, panel?: string, port?: string) => {
    if (panel) setInformation(panel);
    set({
      selected: asset,
      selected_kind: "asset",
      port: port ?? (device?.asset_id === asset ? p.get("port") : null),
      owner: asset,
      member_cursor: null,
      mapping_cursor: null,
      port_cursor: device?.asset_id === asset ? p.get("port_cursor") : null,
    });
  };
  const openRack = (rackId: string) =>
    set({
      rack: rackId,
      mode: "spatial",
      selected: null,
      selected_kind: null,
      owner: null,
      port: null,
      member_cursor: null,
      mapping_cursor: null,
      port_cursor: null,
    });
  const changeMode = (next: string) => {
    if (next === "rear") setInformation("cabling");
    if (next === "front") setInformation("devices");
    if (next === "section") setInformation("installation");
    set({
      mode: next,
      rack: id || gallery.data?.rack_summaries?.[0]?.rack_id || null,
    });
  };
  const exportSVG = () => {
    const svgs = Array.from(rackCanvas.current?.querySelectorAll("svg") ?? []);
    if (!svgs.length) return;
    const ns = "http://www.w3.org/2000/svg";
    const result = document.createElementNS(ns, "svg");
    result.setAttribute("xmlns", ns);
    let width = 0,
      height = 0;
    for (const svg of svgs) {
      const box = svg.viewBox.baseVal;
      const copy = svg.cloneNode(true) as SVGSVGElement;
      copy.setAttribute("x", String(width));
      copy.setAttribute("y", "0");
      copy.setAttribute("width", String(box.width));
      copy.setAttribute("height", String(box.height));
      copy.removeAttribute("class");
      const originals = svg.querySelectorAll("*");
      copy.querySelectorAll("*").forEach((el, index) => {
        const style = getComputedStyle(originals[index]);
        for (const name of [
          "fill",
          "stroke",
          "color",
          "stop-color",
          "font-family",
        ]) {
          const value = style.getPropertyValue(name);
          if (!value.includes("url("))
            (el as SVGElement).style.setProperty(name, value);
        }
      });
      result.append(copy);
      width += box.width;
      height = Math.max(height, box.height);
    }
    result.setAttribute("viewBox", `0 0 ${width} ${height + 32}`);
    const note = document.createElementNS(ns, "text");
    note.setAttribute("x", "16");
    note.setAttribute("y", String(height + 22));
    note.setAttribute("font-size", "12");
    note.textContent = `SYNTHETIC · 规划${Object.keys(drafts).length ? " / 本地草稿" : ""} · 非实装测量`;
    result.append(note);
    const url = URL.createObjectURL(
      new Blob([new XMLSerializer().serializeToString(result)], {
        type: "image/svg+xml",
      }),
    );
    const link = document.createElement("a");
    link.href = url;
    link.download = `${summary?.name ?? "rack"}-${mode}-planning.svg`;
    link.click();
    URL.revokeObjectURL(url);
  };
  const visibleDevices = [...ds]
    .sort((a, b) => (b.placement?.u_start ?? -1) - (a.placement?.u_start ?? -1))
    .filter(
      (d) =>
        (deviceType === "all" ||
          (deviceType === "switch"
            ? ["switch", "switch_tray"].includes(d.asset_type)
            : d.asset_type === deviceType)) &&
        `${d.display_name} ${d.model_name ?? ""} ${d.asset_id}`
          .toLowerCase()
          .includes(search.toLowerCase()),
    );
  const rackList = [...(gallery.data?.rack_summaries ?? [])].sort((a, b) =>
    a.name.localeCompare(b.name, undefined, { numeric: true }),
  );
  const rackIndex = rackList.findIndex((r) => r.rack_id === id);
  const specification = selectedNode?.model?.specification;
  return (
    <div className="space-y-3">
      {mode === "gallery" || !id ? (
        <>
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="mr-auto text-base font-semibold">
              机柜阵列{" "}
              <span className="ml-2 text-sm font-normal text-muted-foreground">
                {gallery.data?.coverage.total ?? "—"} 柜
              </span>
            </h2>
            <Input
              className="h-9 w-64"
              aria-label="搜索机柜"
              placeholder="搜索机柜或设备"
              value={p.get("q") ?? ""}
              onChange={(e) =>
                set({ q: e.target.value || null, rack_cursor: null })
              }
            />
          </div>
          <QueryState query={gallery} />
          {gallery.data && (
            <div className="topo-surface">
              <div className="grid gap-3 p-4 sm:grid-cols-2 xl:grid-cols-4">
                {rackList.map((s) => {
                  const r = rackModel(s);
                  return (
                    <Button
                      key={s.rack_id}
                      variant="outline"
                      className="h-auto min-w-0 flex-col items-stretch overflow-hidden p-0"
                      onClick={() => openRack(s.rack_id)}
                    >
                      <span className="flex items-center justify-between border-b px-4 py-3 text-left font-semibold">
                        {s.name}
                        <ChevronRight className="size-4 text-muted-foreground" />
                      </span>
                      <span className="bg-muted/20 p-3">
                        {r ? (
                          <Elevation
                            rack={r}
                            devices={devices(s)}
                            compact
                            selected=""
                            onSelect={() => openRack(s.rack_id)}
                          />
                        ) : (
                          <span className="block py-14">柜高未知</span>
                        )}
                      </span>
                      <span className="grid grid-cols-2 gap-2 border-t p-3 text-left text-xs">
                        <span>
                          {s.occupied_u ?? "—"} / {s.rack_height_u ?? "—"} U
                        </span>
                        <span className="text-right">
                          {s.device_count} 设备
                        </span>
                        <span className="text-muted-foreground">
                          {s.server_count} 服务器 · {s.switch_count} 交换机
                        </span>
                        <span className="text-right text-muted-foreground">
                          {s.expected_gpu_count ?? "—"} 预期GPU
                        </span>
                      </span>
                    </Button>
                  );
                })}
              </div>
              {!rackList.length && <Empty />}
              <Pager
                more={gallery.data.has_more}
                cursor={gallery.data.next_cursor}
                name="rack_cursor"
                set={set}
              />
            </div>
          )}
        </>
      ) : (
        <>
          <QueryState query={detail} />
          {detail.data && (
            <section
              className="topo-surface overflow-hidden"
              aria-label="机柜空间工作台"
            >
              <header className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b px-4 py-3">
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => changeMode("gallery")}
                >
                  <ArrowLeft className="size-4" />
                  机柜阵列
                </Button>
                <div className="mr-auto">
                  <h2 className="text-base font-semibold">
                    {summary?.name ?? detail.data.rack.asset.display_name}
                  </h2>
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {summary?.rack_height_u ?? "—"}U · {ds.length} 设备 ·{" "}
                    {detail.data.occupied_u ?? "—"}U 占用 ·{" "}
                    {summary?.expected_gpu_count ?? "—"} 预期GPU
                  </p>
                </div>
                <Badge variant="outline">规划位置</Badge>
                <Modes
                  value={p.get("overlay") ?? "asset"}
                  items={["asset", "capacity", "compute"]}
                  onChange={(overlay) => set({ overlay })}
                />
              </header>
              <div className="grid min-h-[500px] xl:h-[min(680px,calc(100dvh-238px))] xl:grid-cols-[156px_minmax(250px,1fr)_350px] 2xl:grid-cols-[168px_minmax(280px,1fr)_385px]">
                <aside
                  className="hidden min-h-0 flex-col border-r bg-muted/10 xl:flex"
                  aria-label="柜内设备与邻柜"
                >
                  <div className="border-b p-2.5">
                    <div className="relative">
                      <Search className="absolute left-2 top-2 size-3.5 text-muted-foreground" />
                      <Input
                        className="h-8 pl-7 text-xs"
                        placeholder="柜内搜索"
                        aria-label="柜内搜索"
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                      />
                    </div>
                    <div className="mt-2 flex gap-1">
                      {[
                        ["all", "全部"],
                        ["server", "服务器"],
                        ["switch", "交换机"],
                      ].map(([v, label]) => (
                        <Button
                          key={v}
                          size="sm"
                          className="h-7 px-1.5 text-xs"
                          variant={deviceType === v ? "secondary" : "ghost"}
                          onClick={() => setDeviceType(v)}
                        >
                          {label}
                        </Button>
                      ))}
                    </div>
                  </div>
                  <div className="min-h-0 flex-1 overflow-auto py-1">
                    {visibleDevices.map((d) => (
                      <Button
                        key={d.asset_id}
                        variant={
                          device?.asset_id === d.asset_id
                            ? "secondary"
                            : "ghost"
                        }
                        className="h-auto w-full justify-start gap-2 rounded-none px-2.5 py-2.5 text-left"
                        onClick={() => selectDevice(d.asset_id)}
                      >
                        <span className="w-7 shrink-0 font-mono text-xs text-muted-foreground">
                          {d.placement
                            ? `U${drafts[d.asset_id] ?? d.placement.u_start}`
                            : "—"}
                        </span>
                        <span className="min-w-0">
                          <span className="block truncate text-xs font-medium">
                            {d.display_name}
                          </span>
                          <span className="mt-0.5 block truncate text-xs text-muted-foreground">
                            {d.placement?.u_height ?? "—"}U ·{" "}
                            {d.asset_type === "server"
                              ? "服务器"
                              : d.asset_type === "switch"
                                ? "交换机"
                                : "设备"}
                            {drafts[d.asset_id] !== undefined ? " · 草稿" : ""}
                          </span>
                        </span>
                      </Button>
                    ))}
                    {!visibleDevices.length && (
                      <p className="p-3 text-xs text-muted-foreground">
                        无匹配设备
                      </p>
                    )}
                  </div>
                  <div className="max-h-44 overflow-auto border-t p-2">
                    <p className="mb-1 px-1 text-xs text-muted-foreground">
                      邻柜范围
                    </p>
                    {rackList.map((r) => (
                      <Button
                        key={r.rack_id}
                        size="sm"
                        variant={r.rack_id === id ? "secondary" : "ghost"}
                        className="h-7 w-full justify-between px-2 text-xs"
                        onClick={() => openRack(r.rack_id)}
                      >
                        {r.name}
                        <span className="text-muted-foreground">
                          {r.device_count}
                        </span>
                      </Button>
                    ))}
                    {gallery.data && (
                      <Pager
                        more={gallery.data.has_more}
                        cursor={gallery.data.next_cursor}
                        name="rack_cursor"
                        set={set}
                      />
                    )}
                  </div>
                </aside>
                <div className="flex min-h-0 min-w-0 flex-col bg-muted/15">
                  <div className="flex flex-wrap items-center justify-between gap-2 border-b bg-background p-2.5">
                    <Modes
                      value={mode}
                      items={["spatial", "dual", "front", "rear", "section"]}
                      onChange={changeMode}
                    />
                    <div className="flex gap-1">
                      <Button
                        size="icon"
                        className="size-8"
                        variant={focus ? "secondary" : "ghost"}
                        title="聚焦选择"
                        aria-label="聚焦选择"
                        onClick={() => setFocus(!focus)}
                      >
                        <Focus className="size-4" />
                      </Button>
                      <Button
                        size="icon"
                        className="size-8"
                        variant={explode ? "secondary" : "ghost"}
                        title="分解选择"
                        aria-label="分解选择"
                        onClick={() => setExplode(!explode)}
                      >
                        <Layers className="size-4" />
                      </Button>
                      <Button
                        size="icon"
                        className="size-8"
                        variant={cutaway ? "secondary" : "ghost"}
                        title="柜侧参考面"
                        aria-label="柜侧参考面"
                        onClick={() => setCutaway(!cutaway)}
                      >
                        <PanelLeftClose className="size-4" />
                      </Button>
                      <Button
                        size="icon"
                        className="size-8"
                        variant="ghost"
                        title="导出SVG"
                        aria-label="导出SVG"
                        onClick={exportSVG}
                      >
                        <Download className="size-4" />
                      </Button>
                    </div>
                  </div>
                  <div className="flex items-center justify-between px-4 pt-2 text-xs text-muted-foreground">
                    <span>
                      {mode === "section"
                        ? "安装剖面"
                        : mode === "rear"
                          ? "背面 · 端口索引"
                          : mode === "dual"
                            ? "正面 / 背面"
                            : "U位安装视图"}
                    </span>
                    <span>
                      {Object.keys(drafts).length ? "本地草稿" : "登记位置"}
                    </span>
                  </div>
                  <div
                    ref={rackCanvas}
                    className="topo-rack-canvas flex min-h-[360px] min-w-0 flex-1 items-center justify-center overflow-auto p-3 xl:min-h-0"
                  >
                    {rack ? (
                      <div className="flex h-full min-h-0 w-full items-center justify-center gap-2">
                        {(mode === "dual"
                          ? [false, true]
                          : [mode === "rear"]
                        ).map((rear, i) => (
                          <div
                            key={i}
                            className="flex h-full min-h-0 min-w-0 flex-1 flex-col items-center justify-center"
                          >
                            {mode === "dual" && (
                              <span className="mb-1 text-xs text-muted-foreground">
                                {rear ? "背面 · 端口索引" : "正面"}
                              </span>
                            )}
                            <Elevation
                              rack={rack}
                              devices={ds}
                              selected={p.get("port") ?? device?.asset_id ?? ""}
                              ports={ports}
                              selectedIds={selectedOwners}
                              fit
                              overlay={p.get("overlay") ?? "asset"}
                              onSelect={(selected) => {
                                const port = ports.find(
                                  (v) => v.port_id === selected,
                                );
                                selectDevice(
                                  port?.owner_asset_id ?? selected,
                                  port || rear
                                    ? "cabling"
                                    : mode === "section"
                                      ? "installation"
                                      : "devices",
                                  port?.port_id,
                                );
                              }}
                              rear={rear}
                              spatial={mode === "spatial"}
                              section={mode === "section"}
                              focus={focus}
                              explode={explode}
                              cutaway={cutaway}
                              drafts={drafts}
                              onDraftStart={beginDraft}
                              onDraftMove={(assetId, u) => {
                                const d = ds.find(
                                  (x) => x.asset_id === assetId,
                                );
                                if (d && canPlace(d, u))
                                  setDraftState((v) => ({
                                    ...v,
                                    values: { ...v.values, [assetId]: u },
                                    saved: false,
                                  }));
                              }}
                            />
                          </div>
                        ))}
                      </div>
                    ) : (
                      <Empty />
                    )}
                  </div>
                  <div className="flex flex-wrap items-center gap-1 border-t bg-background p-2">
                    <Button
                      size="icon"
                      className="size-8"
                      variant="ghost"
                      title="上移0.5U"
                      aria-label="上移0.5U"
                      disabled={
                        !device?.placement ||
                        !canPlace(
                          device,
                          (drafts[device.asset_id] ??
                            device.placement.u_start) + 0.5,
                        )
                      }
                      onClick={() => move(0.5)}
                    >
                      <ArrowUp className="size-4" />
                    </Button>
                    <Button
                      size="icon"
                      className="size-8"
                      variant="ghost"
                      title="下移0.5U"
                      aria-label="下移0.5U"
                      disabled={
                        !device?.placement ||
                        !canPlace(
                          device,
                          (drafts[device.asset_id] ??
                            device.placement.u_start) - 0.5,
                        )
                      }
                      onClick={() => move(-0.5)}
                    >
                      <ArrowDown className="size-4" />
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={!draftState.history.length}
                      onClick={() =>
                        setDraftState((v) => ({
                          ...v,
                          values: v.history.at(-1)!,
                          history: v.history.slice(0, -1),
                          saved: false,
                        }))
                      }
                    >
                      <Undo2 className="size-3.5" />
                      撤销
                    </Button>
                    <span className="mr-auto text-xs text-muted-foreground">
                      {draftState.saved ? "已保存 · 此浏览器" : "本地布局"}
                    </span>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={!Object.keys(drafts).length}
                      onClick={() => {
                        localStorage.removeItem(draftKey);
                        setDraftState({
                          key: draftKey,
                          values: {},
                          history: [],
                          saved: false,
                        });
                      }}
                    >
                      <RotateCcw className="size-3.5" />
                      恢复
                    </Button>
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={!Object.keys(drafts).length}
                      onClick={() => {
                        localStorage.setItem(draftKey, JSON.stringify(drafts));
                        setDraftState((v) => ({ ...v, saved: true }));
                      }}
                    >
                      <Save className="size-3.5" />
                      保存草稿
                    </Button>
                  </div>
                  <div className="flex items-center justify-between border-t px-3 py-1.5 text-xs text-muted-foreground">
                    <Button
                      size="sm"
                      variant="ghost"
                      className="h-6 px-1"
                      disabled={rackIndex <= 0}
                      onClick={() => openRack(rackList[rackIndex - 1].rack_id)}
                    >
                      <ArrowLeft className="size-3" />
                      上一柜
                    </Button>
                    <span>
                      {detail.data.free_u_intervals
                        ?.map(
                          (v) => `U${v.start_u}起 · ${v.end_u - v.start_u}U`,
                        )
                        .join(" · ") || "空闲区间未知"}
                    </span>
                    <Button
                      size="sm"
                      variant="ghost"
                      className="h-6 px-1"
                      disabled={
                        rackIndex < 0 || rackIndex >= rackList.length - 1
                      }
                      onClick={() => openRack(rackList[rackIndex + 1].rack_id)}
                    >
                      下一柜
                      <ArrowRight className="size-3" />
                    </Button>
                  </div>
                </div>
                <aside
                  className="flex min-h-0 min-w-0 flex-col border-t bg-background xl:border-l xl:border-t-0"
                  aria-label="设备信息"
                >
                  <div className="border-b p-4">
                    <div className="flex items-center gap-2">
                      {device?.asset_type === "server" ? (
                        <Server className="size-4 text-primary" />
                      ) : (
                        <Network className="size-4 text-primary" />
                      )}
                      <h3 className="truncate text-sm font-semibold">
                        {device?.display_name ?? "选择设备"}
                      </h3>
                    </div>
                    <p className="mt-1 truncate text-xs text-muted-foreground">
                      {device?.model_name ?? "型号未知"}
                      {device?.placement
                        ? ` · U${drafts[device.asset_id] ?? device.placement.u_start} · ${device.placement.u_height}U`
                        : ""}
                    </p>
                  </div>
                  <div
                    className="flex flex-wrap gap-0.5 border-b p-2"
                    role="tablist"
                    aria-label="设备信息分类"
                  >
                    {[
                      ["devices", "资产"],
                      ["cabling", "面板端接"],
                      ["installation", "安装"],
                      ["power", "型号电力"],
                      ["mapping", "Mapping"],
                    ].map(([key, label]) => (
                      <Button
                        key={key}
                        size="sm"
                        role="tab"
                        aria-selected={information === key}
                        className="h-8 px-2 text-xs"
                        variant={information === key ? "secondary" : "ghost"}
                        onClick={() => setInformation(key)}
                      >
                        {label}
                      </Button>
                    ))}
                  </div>
                  <div className="min-h-0 flex-1 overflow-auto">
                    {information === "devices" && (
                      <div className="space-y-5 p-4">
                        <div className="grid grid-cols-2 gap-3">
                          <RackMetric
                            label="设备类型"
                            value={
                              device?.asset_type === "server"
                                ? "服务器"
                                : device?.asset_type === "switch"
                                  ? "交换机"
                                  : device?.asset_type
                            }
                          />
                          <RackMetric
                            label="工程角色"
                            value={device?.device_role}
                          />
                          <RackMetric
                            label="预期GPU"
                            value={device?.expected_gpu_count}
                          />
                          <RackMetric
                            label="登记端口"
                            value={portInventory.data?.coverage.total}
                          />
                        </div>
                        <div>
                          <p className="mb-2 text-xs font-medium text-muted-foreground">
                            型号
                          </p>
                          <p className="text-sm">
                            {device?.model_name ?? "未绑定型号"}
                          </p>
                        </div>
                        <div>
                          <p className="mb-2 text-xs font-medium text-muted-foreground">
                            安装位置
                          </p>
                          <p className="text-sm">
                            {summary?.name} · U
                            {device?.placement?.u_start ?? "—"} ·{" "}
                            {device?.placement?.u_height ?? "—"}U
                          </p>
                          {drafts[device?.asset_id ?? ""] !== undefined && (
                            <p className="mt-1 text-xs text-primary">
                              草稿 U{drafts[device!.asset_id]}
                            </p>
                          )}
                        </div>
                        <details className="border-t pt-3">
                          <summary className="cursor-pointer text-xs text-muted-foreground">
                            资产标识
                          </summary>
                          <p className="mt-2 break-all font-mono text-xs">
                            {device?.asset_id}
                          </p>
                        </details>
                        <Button
                          variant="outline"
                          size="sm"
                          className="w-full"
                          onClick={() => setInformation("mapping")}
                        >
                          <Box className="size-4" />
                          查看组件与安装结构
                          <ChevronRight className="ml-auto size-4" />
                        </Button>
                      </div>
                    )}
                    {information === "installation" && (
                      <div className="space-y-4 p-4">
                        <div className="grid grid-cols-2 gap-4">
                          <RackMetric
                            label="登记起始U"
                            value={device?.placement?.u_start}
                          />
                          <RackMetric
                            label="占用高度"
                            value={device?.placement?.u_height}
                            unit="U"
                          />
                          <RackMetric
                            label="安装面"
                            value={
                              device?.placement?.mounting_face === "front"
                                ? "前面"
                                : device?.placement?.mounting_face === "rear"
                                  ? "后面"
                                  : device?.placement?.mounting_face === "both"
                                    ? "双面"
                                    : undefined
                            }
                          />
                          <RackMetric
                            label="草稿起始U"
                            value={drafts[device?.asset_id ?? ""]}
                          />
                          <RackMetric
                            label="设备深度"
                            value={specification?.depth_mm}
                            unit="mm"
                          />
                          <RackMetric
                            label="机柜深度"
                            value={rack?.depth_mm}
                            unit="mm"
                          />
                        </div>
                        <div className="border-t pt-4">
                          <p className="text-xs text-muted-foreground">
                            未占用区间
                          </p>
                          <p className="mt-2 text-sm">
                            {detail.data.free_u_intervals
                              ?.map(
                                (v) =>
                                  `U${v.start_u}起 · ${v.end_u - v.start_u}U`,
                              )
                              .join(" / ") || "未知"}
                          </p>
                        </div>
                        {(!specification?.depth_mm || !rack?.depth_mm) && (
                          <Badge variant="outline">深度适配待确认</Badge>
                        )}
                      </div>
                    )}
                    {information === "power" && (
                      <div className="space-y-5 p-4">
                        <h4 className="text-xs font-semibold text-muted-foreground">
                          设备型号
                        </h4>
                        <div className="grid grid-cols-2 gap-4">
                          <RackMetric
                            label="额定功率"
                            value={specification?.power_w}
                            unit="W"
                          />
                          <RackMetric
                            label="重量"
                            value={specification?.weight_kg}
                            unit="kg"
                          />
                          <RackMetric
                            label="宽度"
                            value={specification?.width_mm}
                            unit="mm"
                          />
                          <RackMetric
                            label="高度"
                            value={specification?.height_mm}
                            unit="mm"
                          />
                          <RackMetric
                            label="深度"
                            value={specification?.depth_mm}
                            unit="mm"
                          />
                        </div>
                        <div className="border-t pt-4">
                          <h4 className="mb-3 text-xs font-semibold text-muted-foreground">
                            机柜规格
                          </h4>
                          <div className="grid grid-cols-2 gap-4">
                            {[
                              ["可用U高", summary?.rack_height_u, "U"],
                              ["宽度", rack?.specification.width_mm, "mm"],
                              ["外部高度", rack?.specification.height_mm, "mm"],
                              ["深度", rack?.depth_mm, "mm"],
                              [
                                "可用深度",
                                rack?.specification.infrastructure
                                  ?.usable_depth_mm,
                                "mm",
                              ],
                              [
                                "安装宽度",
                                rack?.specification.infrastructure
                                  ?.mounting_width_inches,
                                "in",
                              ],
                              [
                                "静载",
                                rack?.specification.infrastructure
                                  ?.static_load_kg,
                                "kg",
                              ],
                              [
                                "动载",
                                rack?.specification.infrastructure
                                  ?.dynamic_load_kg,
                                "kg",
                              ],
                              ["自重", rack?.specification.weight_kg, "kg"],
                              ["额定功率", rack?.specification.power_w, "W"],
                              [
                                "典型功率",
                                rack?.specification.infrastructure
                                  ?.typical_power_w,
                                "W",
                              ],
                              [
                                "最大功率",
                                rack?.specification.infrastructure
                                  ?.maximum_power_w,
                                "W",
                              ],
                              [
                                "额定视在功率",
                                rack?.specification.infrastructure
                                  ?.rated_power_va,
                                "VA",
                              ],
                              [
                                "输出功率",
                                rack?.specification.infrastructure
                                  ?.output_power_w,
                                "W",
                              ],
                              [
                                "输入电压下限",
                                rack?.specification.infrastructure
                                  ?.input_voltage_min_v,
                                "V",
                              ],
                              [
                                "输入电压上限",
                                rack?.specification.infrastructure
                                  ?.input_voltage_max_v,
                                "V",
                              ],
                              [
                                "轨道最小深度",
                                rack?.specification.infrastructure
                                  ?.rail_depth_min_mm,
                                "mm",
                              ],
                              [
                                "轨道最大深度",
                                rack?.specification.infrastructure
                                  ?.rail_depth_max_mm,
                                "mm",
                              ],
                            ].map(([label, value, unit]) => (
                              <RackMetric
                                key={String(label)}
                                label={String(label)}
                                value={value}
                                unit={String(unit)}
                              />
                            ))}
                          </div>
                        </div>
                        <details className="border-t pt-3">
                          <summary className="cursor-pointer text-xs">
                            全柜设备额定功率
                          </summary>
                          {detail.data.devices.map((n) => (
                            <div
                              key={n.asset.asset_id}
                              className="mt-3 flex justify-between gap-3 text-xs"
                            >
                              <span className="truncate">
                                {n.asset.display_name}
                              </span>
                              <span className="shrink-0 font-mono">
                                {n.model?.specification.power_w ?? "—"} W
                              </span>
                            </div>
                          ))}
                        </details>
                      </div>
                    )}
                    {information === "cabling" && (
                      <div className="space-y-4 p-3">
                        <div>
                          <div className="mb-2 flex items-center justify-between">
                            <h4 className="text-xs font-medium">登记端口</h4>
                            <span className="text-xs text-muted-foreground">
                              {portInventory.data?.coverage.total ?? "—"}
                            </span>
                          </div>
                          <QueryState query={portInventory} />
                          <div className="grid grid-cols-4 gap-1.5">
                            {ports.map((port) => (
                              <Button
                                key={port.port_id}
                                size="sm"
                                variant={
                                  p.get("port") === port.port_id
                                    ? "secondary"
                                    : "outline"
                                }
                                className="h-8 min-w-0 truncate px-1.5 font-mono text-xs"
                                title={port.name}
                                onClick={() =>
                                  selectDevice(
                                    port.owner_asset_id,
                                    "cabling",
                                    p.get("port") === port.port_id
                                      ? ""
                                      : port.port_id,
                                  )
                                }
                              >
                                {port.name}
                              </Button>
                            ))}
                          </div>
                          {!ports.length && portInventory.data && (
                            <p className="py-3 text-xs text-muted-foreground">
                              尚无登记端口
                            </p>
                          )}
                          <p className="mt-2 text-xs text-muted-foreground">
                            {selectedPort
                              ? `${selectedPort.name} · 支持速率 ${selectedPort.supported_speed_bps?.map((v) => `${v / 1e9} Gbps`).join(" / ") || "未知"}`
                              : "端口索引"}
                          </p>
                          {portInventory.data && (
                            <Pager
                              more={portInventory.data.has_more}
                              cursor={portInventory.data.next_cursor}
                              name="port_cursor"
                              set={set}
                            />
                          )}
                        </div>
                        <div className="border-t pt-3">
                          <h4 className="mb-2 text-xs font-medium">
                            {p.get("port") ? "选中端口端接" : "设备端接"}
                          </h4>
                          <QueryState query={rackConnections} />
                          {rackConnections.data?.items.map((m) => (
                            <RackConnection
                              key={m.connection.connection_id}
                              member={m}
                              rackId={id}
                              selected={selection}
                              set={set}
                            />
                          ))}
                          {rackConnections.data &&
                            !rackConnections.data.items.length && (
                              <p className="py-3 text-xs text-muted-foreground">
                                暂无端接记录
                              </p>
                            )}
                          {rackConnections.data && (
                            <Pager
                              more={rackConnections.data.has_more}
                              cursor={rackConnections.data.next_cursor}
                              name="member_cursor"
                              set={set}
                            />
                          )}
                        </div>
                        <Button
                          size="sm"
                          variant="outline"
                          className="w-full"
                          onClick={() =>
                            set({
                              view: "cabling",
                              mode: "panel",
                              owner: device?.asset_id ?? null,
                              member: null,
                              port_cursor: null,
                              member_cursor: null,
                            })
                          }
                        >
                          打开布线工作台
                          <ArrowRight className="size-3.5" />
                        </Button>
                      </div>
                    )}
                    {information === "mapping" && (
                      <RackMapping
                        source={source}
                        rackId={id}
                        devices={ds}
                        set={set}
                      />
                    )}
                  </div>
                </aside>
              </div>
            </section>
          )}
        </>
      )}
    </div>
  );
}
function RackMetric({
  label,
  value,
  unit,
}: {
  label: string;
  value: unknown;
  unit?: string;
}) {
  return (
    <div className="min-w-0">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="mt-1 break-words text-sm font-medium tabular-nums">
        {value === undefined || value === null || value === "" ? (
          <span className="font-normal text-muted-foreground">未知</span>
        ) : (
          <>
            {String(value)}
            {unit && (
              <span className="ml-1 text-xs font-normal text-muted-foreground">
                {unit}
              </span>
            )}
          </>
        )}
      </dd>
    </div>
  );
}
function RackConnection({
  member: m,
  rackId,
  selected,
  set,
}: {
  member: S["TopologyConnectionMember"];
  rackId: string;
  selected: string;
  set: SetView;
}) {
  return (
    <div
      className={`mb-2 rounded-md border p-3 ${selected === m.connection.connection_id ? "border-primary bg-primary/5" : ""}`}
    >
      <Button
        variant="ghost"
        className="h-auto w-full justify-start p-0 text-xs"
        onClick={() =>
          set({
            selected: m.connection.connection_id,
            selected_kind: "connection",
          })
        }
      >
        <span className="truncate">
          {m.endpoint_a?.name ?? "端口未知"} →{" "}
          {m.endpoint_b?.name ?? "端口未知"}
        </span>
      </Button>
      <div className="mt-2 space-y-2">
        {(["a", "b"] as const).map((side) => {
          const asset = m[`asset_${side}`],
            port = m[`endpoint_${side}`],
            location = m[`location_${side}`];
          return (
            <div key={side} className="flex items-start gap-2 text-xs">
              <span className="text-muted-foreground">
                {side.toUpperCase()}
              </span>
              <div className="min-w-0 flex-1">
                <p className="truncate">{asset?.display_name ?? "端点缺失"}</p>
                <p className="mt-0.5 truncate font-mono text-muted-foreground">
                  {port?.name ?? "—"}
                </p>
              </div>
              {location?.rack_id && (
                <Button
                  size="sm"
                  className="h-auto max-w-32 px-0 text-xs"
                  variant="link"
                  onClick={() =>
                    set({
                      rack: location.rack_id!,
                      mode: "spatial",
                      selected: asset?.asset_id ?? null,
                      selected_kind: "asset",
                      port: null,
                      port_cursor: null,
                      member_cursor: null,
                      mapping_cursor: null,
                    })
                  }
                >
                  {location.rack_id === rackId
                    ? `U${location.u_start ?? "—"}`
                    : (location.rack_name ?? "远端机柜")}
                  <ChevronRight className="size-3" />
                </Button>
              )}
            </div>
          );
        })}
      </div>
      <div className="mt-2 flex items-center gap-2 border-t pt-2 text-xs text-muted-foreground">
        <span>
          {!m.cable?.media_type || m.cable.media_type === "unknown"
            ? "介质未知"
            : ((
                {
                  copper: "铜缆",
                  fiber: "光纤",
                  optical: "光纤",
                  dac: "DAC 铜缆",
                  aoc: "AOC 光缆",
                } as Record<string, string>
              )[m.cable.media_type.toLowerCase()] ?? m.cable.media_type)}
          {m.cable?.length_mm != null &&
            ` · ${m.cable.length_mm >= 1000 ? `${m.cable.length_mm / 1000} m` : `${m.cable.length_mm} mm`}`}
        </span>
        <Button
          size="sm"
          className="ml-auto h-6 px-0 text-xs"
          variant="link"
          onClick={() =>
            set({
              view: "trace",
              mode: "physical",
              port: m.endpoint_a?.port_id ?? null,
              selected: m.connection.connection_id,
              selected_kind: "connection",
            })
          }
        >
          追踪
          <ArrowRight className="size-3" />
        </Button>
      </div>
    </div>
  );
}

function RackMapping({
  source,
  rackId,
  devices,
  set,
}: {
  source: Source;
  rackId: string;
  devices: Device[];
  set: SetView;
}) {
  const [assetChoice, setAssetChoice] = useState({
    asset: "",
    selection: source.params.get("selected"),
  });
  const [section, setSection] = useState<S["TopologyRackMapping"]["section"]>(
    "expected_components",
  );
  const selectedAsset = devices.find(
    (d) => d.asset_id === source.params.get("selected"),
  );
  const asset =
    (selectedAsset && assetChoice.selection !== source.params.get("selected")
      ? selectedAsset.asset_id
      : assetChoice.asset) ||
    selectedAsset?.asset_id ||
    devices[0]?.asset_id;
  const cursor = source.params.get("mapping_cursor");
  const query = useQuery({
    queryKey: [...source.key, "rack-mapping", rackId, asset, section, cursor],
    enabled: source.enabled && !!asset,
    queryFn: async ({ signal }) => {
      const response = unwrap(
        await api.GET("/topology/racks/{rack_id}/detail", {
          params: {
            path: { rack_id: rackId },
            query: {
              ...source.source,
              view: section,
              asset_id: asset,
              limit: 24,
              cursor: cursor || undefined,
              detail: "full",
            },
          },
          signal,
        }),
      );
      if (!response.mapping)
        throw new APIError(
          "PROJECTION_UNAVAILABLE",
          "组件信息暂不可用，请刷新后重试。",
        );
      return response;
    },
    retry: false,
  });
  const mapping = query.data?.mapping;
  const rows: (string | number)[][] =
    section === "components"
      ? (mapping?.components ?? []).map((c) => [
          c.display_name,
          c.component_type,
          c.fact_state,
          c.slot_name ?? c.slot_id ?? "未登记槽位",
          c.component_id,
        ])
      : section === "expected_components"
        ? (mapping?.expected_components ?? []).map((c) => [
            c.template_path,
            c.component_type,
            c.quantity,
            c.realized_count,
            c.unlinked_count,
          ])
        : section === "slots"
          ? (mapping?.slots ?? []).map((c) => [
              c.slot_name,
              c.slot_type,
              c.position,
              c.capacity,
              c.supported_component_types.join(", "),
            ])
          : (mapping?.realizations ?? []).map((c) => [
              c.expectation_id,
              c.component_display_name ?? c.component_id,
              c.fact_state,
              c.valid_from,
              c.realization_id,
            ]);
  const headers =
    section === "components"
      ? ["真实组件", "类型", "事实层", "槽位", "资产标识"]
      : section === "expected_components"
        ? ["模板路径", "类型", "预期数", "已实现", "未关联"]
        : section === "slots"
          ? ["槽位", "类型", "位置", "容量", "适用类型"]
          : ["预期项", "真实组件", "事实层", "有效时间", "关系身份"];
  return (
    <div className="space-y-4 p-4">
      <div className="flex flex-wrap gap-3">
        <Choice
          label="设备"
          value={asset ?? ""}
          options={devices.map((d) => ({
            id: d.asset_id,
            label: d.display_name,
          }))}
          onChange={(v) => {
            setAssetChoice({
              asset: v,
              selection: source.params.get("selected"),
            });
            set({
              selected: v,
              selected_kind: "asset",
              mapping_cursor: null,
              port_cursor: null,
              port: null,
            });
          }}
        />
        <div className="flex flex-wrap gap-1">
          {(
            [
              ["expected_components", "预期结构"],
              ["components", "真实组件"],
              ["slots", "物理槽位"],
              ["realizations", "实现关系"],
            ] as const
          ).map(([key, label]) => (
            <Button
              key={key}
              size="sm"
              variant={section === key ? "secondary" : "ghost"}
              onClick={() => {
                setSection(key);
                set({ mapping_cursor: null });
              }}
            >
              {label}
            </Button>
          ))}
        </div>
      </div>
      <p className="text-xs text-muted-foreground">
        预期结构 · 实际组件 · 安装关联
      </p>
      <QueryState query={query} />
      {query.data && (
        <>
          <div className="max-h-[420px] overflow-auto">
            <Table className="text-xs">
              <TableHeader>
                <TableRow>
                  {headers.map((h) => (
                    <TableHead
                      className="px-3 py-2 font-medium text-muted-foreground"
                      key={h}
                    >
                      {h}
                    </TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((row, i) => (
                  <TableRow key={i}>
                    {row.map((value, j) => (
                      <TableCell
                        key={j}
                        className="max-w-64 break-words px-3 py-3"
                      >
                        {value}
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {!rows.length && (
              <p className="p-5 text-sm text-muted-foreground">暂无此类记录</p>
            )}
          </div>
          <p className="text-xs text-muted-foreground">
            {query.data.coverage.total} 条记录
          </p>
          <Pager
            more={query.data.has_more}
            cursor={query.data.next_cursor}
            set={set}
            name="mapping_cursor"
          />
        </>
      )}
      <Button
        size="sm"
        variant="outline"
        disabled={!asset}
        onClick={() =>
          set({
            view: "cabling",
            mode: "panel",
            owner: asset!,
            port: null,
            member: null,
            selected: null,
            port_cursor: null,
            member_cursor: null,
          })
        }
      >
        打开端口与端接 →
      </Button>
    </div>
  );
}
