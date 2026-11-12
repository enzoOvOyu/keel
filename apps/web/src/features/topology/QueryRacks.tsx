import { useEffect, useRef, useState } from "react";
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
import { Elevation } from "./RackElevation";
import { Heading, Modes, Choice, Empty, type SetView } from "./shared";
import { Counts, Pager, QueryState, Members } from "./QueryShared";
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
    { view: "racks", limit: 12, cursor: p.get("rack_cursor") || undefined },
    mode === "gallery" || !id,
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
  const rackConnections = useConnections(
    source,
    { root_id: id, limit: 24, cursor: p.get("member_cursor") || undefined },
    !!id && mode !== "gallery",
  );
  const selectedConnection = useConnections(
    source,
    { connection_id: p.get("selected") || undefined, limit: 1 },
    !!id && p.get("selected_kind") === "connection",
  );
  const selectedOwners = [
    selectedConnection.data?.items[0]?.asset_a?.asset_id,
    selectedConnection.data?.items[0]?.asset_b?.asset_id,
  ].filter((v): v is string => !!v);
  const [information, setInformation] = useState("devices");
  const [deviceType, setDeviceType] = useState("all");
  const rackCanvas = useRef<HTMLDivElement>(null);
  const selection = source.params.get("selected");
  const selectionOwners = selectedOwners.join(",");
  const placementsReady = !!detail.data;
  const locateSelection = () => {
    const target = ds.some((d) => d.asset_id === selection)
      ? selection
      : selectedOwners.find((owner) => ds.some((d) => d.asset_id === owner));
    if (target)
      rackCanvas.current
        ?.querySelector<SVGGElement>(`[data-asset-id="${target}"]`)
        ?.scrollIntoView({ block: "center", inline: "nearest" });
  };
  useEffect(() => {
    if (!placementsReady) return;
    const frame = requestAnimationFrame(() => {
      const target =
        selectionOwners
          .split(",")
          .find((owner) =>
            rackCanvas.current?.querySelector(`[data-asset-id="${owner}"]`),
          ) || selection;
      if (target)
        rackCanvas.current
          ?.querySelector<SVGGElement>(`[data-asset-id="${target}"]`)
          ?.scrollIntoView({ block: "center", inline: "nearest" });
    });
    return () => cancelAnimationFrame(frame);
  }, [selection, selectionOwners, placementsReady]);
  const [focus, setFocus] = useState(false),
    [explode, setExplode] = useState(false),
    [cutaway, setCutaway] = useState(false);
  const draftKey = `keel.topology.layout.v2.${source.source.project_id}.${source.source.cmdb_revision_id}.${id}`;
  const [drafts, setDrafts] = useState<Record<string, number>>(() => {
    try {
      return JSON.parse(localStorage.getItem(draftKey) ?? "{}");
    } catch {
      return {};
    }
  });
  const [history, setHistory] = useState<Record<string, number>[]>([]);
  const [saved, setSaved] = useState(false);
  const summary = detail.data?.summary,
    rack = summary ? rackModel(summary, detail.data?.rack.model) : null;
  const ds: Device[] =
    detail.data?.devices.map((n) => ({
      ...n.asset,
      pod_id: "",
      rack_id: n.placement?.rack_id ?? "",
      placement: n.placement,
      expected_gpu_count: n.expected_gpu_count,
      depth_mm: n.model?.specification.depth_mm,
    })) ?? [];
  const device = ds.find((d) => d.asset_id === p.get("selected"));
  const canMove = (delta: number) => {
    if (!rack || !device?.placement) return false;
    const u = (drafts[device.asset_id] ?? device.placement.u_start) + delta,
      end = u + device.placement.u_height;
    return (
      u >= 1 &&
      end <= rack.height_u + 1 &&
      !ds.some(
        (d) =>
          d.asset_id !== device.asset_id &&
          d.placement &&
          (d.placement.mounting_face === device.placement!.mounting_face ||
            d.placement.mounting_face === "both" ||
            device.placement!.mounting_face === "both") &&
          u <
            (drafts[d.asset_id] ?? d.placement.u_start) +
              d.placement.u_height &&
          end > (drafts[d.asset_id] ?? d.placement.u_start),
      )
    );
  };
  const move = (delta: number) => {
    if (!canMove(delta) || !device?.placement) return;
    setHistory((h) => [...h, drafts]);
    setDrafts({
      ...drafts,
      [device.asset_id]:
        (drafts[device.asset_id] ?? device.placement.u_start) + delta,
    });
    setSaved(false);
  };
  return (
    <div className="space-y-4">
      <div className="max-w-full overflow-x-auto">
        <Modes
          value={mode}
          items={["gallery", "spatial", "dual", "front", "rear", "section"]}
          onChange={(mode) =>
            set({
              mode,
              rack: id || gallery.data?.rack_summaries?.[0]?.rack_id || null,
            })
          }
        />
      </div>
      {mode === "gallery" || !id ? (
        <>
          <QueryState query={gallery} />
          {gallery.data && (
            <div className="topo-surface">
              <Heading
                title="Rack Gallery"
                detail="登记机柜与轻量落位预览；排列仅为展示，不是现场平面坐标"
                action={<Counts coverage={gallery.data.coverage} />}
              />
              <div className="grid gap-4 p-5 sm:grid-cols-2 lg:grid-cols-4">
                {gallery.data.rack_summaries?.map((s) => {
                  const r = rackModel(s);
                  return (
                    <Button
                      key={s.rack_id}
                      variant="outline"
                      className="h-auto min-w-0 flex-col items-stretch overflow-hidden p-0"
                      onClick={() =>
                        set({
                          rack: s.rack_id,
                          mode: "spatial",
                          selected: null,
                          member_cursor: null,
                          mapping_cursor: null,
                          port_cursor: null,
                        })
                      }
                    >
                      <span className="truncate p-3 text-left font-semibold">
                        {s.name}
                      </span>
                      {r ? (
                        <Elevation
                          rack={r}
                          devices={devices(s)}
                          compact
                          selected=""
                          onSelect={() =>
                            set({ rack: s.rack_id, mode: "spatial" })
                          }
                        />
                      ) : (
                        <span className="p-8">柜高未知</span>
                      )}
                      <span className="border-t p-3 text-left text-xs text-muted-foreground">
                        {s.device_count} 设备 · {s.occupied_u ?? "?"}/
                        {s.rack_height_u ?? "?"} U<br />
                        {s.expected_gpu_count ?? "?"} 预期GPU
                        {s.preview_partial ? " · 部分预览" : ""}
                      </span>
                    </Button>
                  );
                })}
              </div>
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
            <div className="topo-surface">
              <Heading
                title={summary?.name ?? detail.data.rack.asset.display_name}
                detail={`${summary?.device_count ?? detail.data.coverage.total} 设备 · 占用 ${detail.data.occupied_u ?? "?"}/${summary?.rack_height_u ?? "?"} U · 预期GPU ${summary?.expected_gpu_count ?? "?"}`}
              />
              <div className="flex flex-wrap justify-end gap-2 border-b p-3">
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    setFocus(!focus);
                    locateSelection();
                  }}
                >
                  聚焦选择
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setExplode(!explode)}
                >
                  展开选择
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setCutaway(!cutaway)}
                >
                  开放示意
                </Button>
              </div>
              <div className="grid lg:grid-cols-[190px_minmax(0,1fr)]">
                <aside className="border-r p-3">
                  {ds.map((d) => (
                    <Button
                      key={d.asset_id}
                      variant={
                        p.get("selected") === d.asset_id ? "secondary" : "ghost"
                      }
                      className="h-auto w-full justify-start py-3 text-left"
                      onClick={() =>
                        set({ selected: d.asset_id, selected_kind: "asset" })
                      }
                    >
                      <span className="min-w-0">
                        <span className="block truncate">{d.display_name}</span>
                        <span className="text-xs text-muted-foreground">
                          U{d.placement?.u_start} · {d.placement?.u_height}U
                        </span>
                      </span>
                    </Button>
                  ))}
                </aside>
                <div
                  ref={rackCanvas}
                  className="topo-rack-canvas min-w-0 max-h-[420px] overflow-auto p-5"
                >
                  {rack ? (
                    <div className="mx-auto flex max-w-4xl gap-5">
                      {(mode === "dual"
                        ? [false, true]
                        : [mode === "rear"]
                      ).map((rear, i) => (
                        <div
                          key={i}
                          className="shrink-0"
                          style={{ width: mode === "spatial" ? 465 : 350 }}
                        >
                          <p className="mb-2 text-center text-xs">
                            {rear ? "背面示意" : "正面"}
                          </p>
                          <Elevation
                            rack={rack}
                            devices={ds}
                            selected={p.get("selected") ?? ""}
                            onSelect={(selected) =>
                              set({ selected, selected_kind: "asset" })
                            }
                            rear={rear}
                            spatial={mode === "spatial"}
                            section={mode === "section"}
                            focus={focus}
                            explode={explode}
                            cutaway={cutaway}
                            drafts={drafts}
                            selectedIds={selectedOwners}
                            onDraftStart={() => {
                              setHistory((h) => [...h, drafts]);
                              setSaved(false);
                            }}
                            onDraftMove={(assetId, u) => {
                              const d = ds.find((x) => x.asset_id === assetId);
                              if (!d?.placement || !rack) return;
                              const end = u + d.placement.u_height;
                              if (
                                u < 1 ||
                                end > rack.height_u + 1 ||
                                ds.some(
                                  (x) =>
                                    x.asset_id !== assetId &&
                                    x.placement &&
                                    (x.placement.mounting_face ===
                                      d.placement!.mounting_face ||
                                      x.placement.mounting_face === "both" ||
                                      d.placement!.mounting_face === "both") &&
                                    u <
                                      (drafts[x.asset_id] ??
                                        x.placement.u_start) +
                                        x.placement.u_height &&
                                    end >
                                      (drafts[x.asset_id] ??
                                        x.placement.u_start),
                                )
                              )
                                return;
                              setDrafts((old) => ({ ...old, [assetId]: u }));
                              setSaved(false);
                            }}
                          />
                        </div>
                      ))}
                    </div>
                  ) : (
                    <Empty />
                  )}
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2 border-t p-3">
                <span className="mr-auto text-xs text-muted-foreground">
                  {saved
                    ? "布局草稿已保存于此浏览器"
                    : "布局草稿仅影响示意，不修改CMDB"}
                </span>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!canMove(0.5)}
                  onClick={() => move(0.5)}
                >
                  上移 0.5U
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!canMove(-0.5)}
                  onClick={() => move(-0.5)}
                >
                  下移 0.5U
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={!history.length}
                  onClick={() => {
                    setDrafts(history.at(-1)!);
                    setHistory((h) => h.slice(0, -1));
                    setSaved(false);
                  }}
                >
                  撤销
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!Object.keys(drafts).length}
                  onClick={() => {
                    localStorage.setItem(draftKey, JSON.stringify(drafts));
                    setSaved(true);
                  }}
                >
                  保存布局草稿
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={!Object.keys(drafts).length}
                  onClick={() => {
                    setDrafts({});
                    setHistory([]);
                    localStorage.removeItem(draftKey);
                    setSaved(false);
                  }}
                >
                  恢复登记位置
                </Button>
              </div>
              <div className="border-t">
                <div className="flex flex-wrap gap-1 border-b px-4 py-2">
                  {[
                    ["devices", "设备 / Server / Switch"],
                    ["cabling", "布线与远端"],
                    ["mapping", "端口 Mapping"],
                    ["power", "型号与额定电力"],
                  ].map(([key, label]) => (
                    <Button
                      key={key}
                      size="sm"
                      variant={information === key ? "secondary" : "ghost"}
                      onClick={() => setInformation(key)}
                    >
                      {label}
                    </Button>
                  ))}
                </div>
                {information === "devices" && (
                  <div className="p-4">
                    <div className="mb-3 flex gap-1">
                      {[
                        ["all", "全部设备"],
                        ["server", "服务器"],
                        ["switch", "交换机"],
                      ].map(([key, label]) => (
                        <Button
                          size="sm"
                          key={key}
                          variant={deviceType === key ? "secondary" : "ghost"}
                          onClick={() => setDeviceType(key)}
                        >
                          {label}
                        </Button>
                      ))}
                    </div>
                    <div className="space-y-2">
                      {detail.data.devices
                        .filter(
                          (n) =>
                            deviceType === "all" ||
                            n.asset.asset_type === deviceType,
                        )
                        .map((n) => (
                          <details
                            key={n.asset.asset_id}
                            className="rounded border p-3"
                          >
                            <summary className="cursor-pointer text-sm">
                              {n.asset.display_name} · U{n.placement?.u_start} ·{" "}
                              {n.placement?.u_height}U
                            </summary>
                            <dl className="topo-definition mt-3 text-xs">
                              <dt>CMDB身份</dt>
                              <dd className="break-all font-mono">
                                {n.asset.asset_id}
                              </dd>
                              <dt>角色 / 事实</dt>
                              <dd>
                                {n.asset.device_role ?? n.asset.asset_type} ·{" "}
                                {n.asset.fact_state}
                              </dd>
                              <dt>固定型号版本</dt>
                              <dd className="break-all">
                                {n.asset.model_name ??
                                  n.model?.revision_label ??
                                  "未绑定型号"}
                                <br />
                                {n.asset.model_revision_id}
                              </dd>
                              <dt>宽 / 高 / 深</dt>
                              <dd>
                                {n.model?.specification.width_mm ?? "?"} /{" "}
                                {n.model?.specification.height_mm ?? "?"} /{" "}
                                {n.model?.specification.depth_mm ?? "?"} mm
                              </dd>
                              <dt>重量</dt>
                              <dd>
                                {n.model?.specification.weight_kg ?? "未知"} kg
                              </dd>
                              <dt>额定功率</dt>
                              <dd>
                                {n.model?.specification.power_w ?? "未知"} W
                              </dd>
                              <dt>预期GPU</dt>
                              <dd>
                                {n.expected_gpu_count ?? "未知"} ·
                                独立于已发现组件
                              </dd>
                            </dl>
                            <Button
                              variant="link"
                              size="sm"
                              onClick={() =>
                                set({
                                  selected: n.asset.asset_id,
                                  selected_kind: "asset",
                                  mapping_cursor: null,
                                })
                              }
                            >
                              选择并查看完整来源证据
                            </Button>
                          </details>
                        ))}
                    </div>
                  </div>
                )}
                {information === "cabling" && (
                  <>
                    <p className="px-4 pt-3 text-xs text-muted-foreground">
                      按Connection身份选择，立面同时高亮本柜两端；位置按钮跳转确切远端机柜，Cable身份独立可空。
                    </p>
                    <QueryState query={rackConnections} />
                    {rackConnections.data && (
                      <Members data={rackConnections.data} set={set} />
                    )}
                  </>
                )}
                {information === "mapping" && (
                  <RackMapping
                    source={source}
                    rackId={id}
                    devices={ds}
                    set={set}
                  />
                )}
                {information === "power" && (
                  <div className="space-y-4 p-4">
                    <h3 className="text-sm font-semibold">
                      固定型号规格 · 额定值，不表示实际负载
                    </h3>
                    <dl className="grid gap-3 text-xs sm:grid-cols-3">
                      {[
                        ["机柜U高", summary?.rack_height_u, "U"],
                        ["宽", rack?.specification.width_mm, "mm"],
                        ["外部高", rack?.specification.height_mm, "mm"],
                        ["深", rack?.specification.depth_mm, "mm"],
                        [
                          "可用深",
                          rack?.specification.infrastructure?.usable_depth_mm,
                          "mm",
                        ],
                        [
                          "安装宽",
                          rack?.specification.infrastructure
                            ?.mounting_width_inches,
                          "in",
                        ],
                        [
                          "静载",
                          rack?.specification.infrastructure?.static_load_kg,
                          "kg",
                        ],
                        ["机柜型号额定功率", rack?.specification.power_w, "W"],
                        [
                          "轨道最小深",
                          rack?.specification.infrastructure?.rail_depth_min_mm,
                          "mm",
                        ],
                        [
                          "轨道最大深",
                          rack?.specification.infrastructure?.rail_depth_max_mm,
                          "mm",
                        ],
                        [
                          "动载",
                          rack?.specification.infrastructure?.dynamic_load_kg,
                          "kg",
                        ],
                        ["自重", rack?.specification.weight_kg, "kg"],
                        [
                          "型号典型功率",
                          rack?.specification.infrastructure?.typical_power_w,
                          "W",
                        ],
                        [
                          "型号最大功率",
                          rack?.specification.infrastructure?.maximum_power_w,
                          "W",
                        ],
                        [
                          "额定视在功率",
                          rack?.specification.infrastructure?.rated_power_va,
                          "VA",
                        ],
                        [
                          "型号输出功率",
                          rack?.specification.infrastructure?.output_power_w,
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
                      ].map(([label, value, unit]) => (
                        <div key={String(label)}>
                          <dt className="mb-1 text-muted-foreground">
                            {label}
                          </dt>
                          <dd>
                            {value ?? "未提供"} {unit}
                          </dd>
                        </div>
                      ))}
                    </dl>
                    <div className="border-t pt-3">
                      <h4 className="text-sm">设备型号额定值</h4>
                      {detail.data.devices.map((n) => (
                        <p
                          key={n.asset.asset_id}
                          className="mt-2 flex justify-between text-xs"
                        >
                          <span>{n.asset.display_name}</span>
                          <span>
                            {n.model?.specification.power_w ?? "未提供"} W
                          </span>
                        </p>
                      ))}
                    </div>
                    <p className="border-t pt-3 text-xs text-muted-foreground">
                      R07 ·
                      实例供电：当前契约未提供PowerConnection/PDU实例端接，不能展示实际A/B供电图或实际负载；不影响额定规格与规划立面。
                    </p>
                  </div>
                )}
              </div>
              <div className="space-y-2 border-t p-4 text-xs text-muted-foreground">
                <p>
                  空余U区间：[start, end) ·{" "}
                  {detail.data.free_u_intervals
                    ?.map((x) => `[${x.start_u}, ${x.end_u})`)
                    .join(" / ") ?? "未知"}
                </p>
                <p>
                  机柜型号额定功率：
                  {detail.data.rack.model?.specification.power_w ?? "未知"} W ·{" "}
                  {rack?.depth_mm
                    ? `深度 ${rack.depth_mm} mm`
                    : "深度未知，几何为开放示意"}{" "}
                  · 无实际供电连线证据
                </p>
              </div>
            </div>
          )}
        </>
      )}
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
          "Mapping投影尚未部署，请刷新后重试；这不是项目事实缺失。",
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
      ? ["真实组件", "类型", "事实层", "槽位", "CMDB身份"]
      : section === "expected_components"
        ? ["模板路径", "类型", "预期数", "已实现", "未关联"]
        : section === "slots"
          ? ["槽位", "类型", "位置", "容量", "适用类型"]
          : ["Expected身份", "真实组件", "事实层", "有效时间", "关系身份"];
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
            set({ mapping_cursor: null });
          }}
        />
        <div className="flex flex-wrap gap-1">
          {(
            [
              ["expected_components", "Expected预期结构"],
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
        固定Revision下独立读取已登记结构；Expected与真实组件分列，只有明确实现关系才关联。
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
              <p className="p-5 text-sm text-muted-foreground">
                此设备在固定版本没有该类记录；不推断未安装或缺失。
              </p>
            )}
          </div>
          <Counts coverage={query.data.coverage} />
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
        已登记端口与端接 Mapping →
      </Button>
    </div>
  );
}
