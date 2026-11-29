import { useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import {
  Box,
  Cpu,
  Network,
  Zap,
  Search,
  ChevronLeft,
  Minus,
  Plus,
  Maximize,
  Download,
} from "lucide-react";
import { RackInformation } from "./RackInformation";
import { QueryState } from "./QueryShared";
import { useConnections, type useTopologySource, type S } from "./query";
import type { SetView } from "./shared";
import {
  nvl72Systems,
  assemblyMembers,
  assemblySections,
  assemblyGeometry,
  assemblyPosition,
  recordedRackPositions,
  selectedAssemblyAsset,
  assemblyExpectedGPUs,
  sourceAssemblyStart,
  type RackNode,
} from "./rack-scale";
import "./nvl72-rack.css";
import {
  NVL72Connections,
  NVL72ConnectionMembers,
  nvl72Groups,
} from "./NVL72Connections";
import { NVL72Scene } from "./NVL72Scene";
import { NVL72Details, nvl72DetailTab } from "./NVL72Details";
import { rackPlanningPower } from "./rackPlanningPower";
type Source = ReturnType<typeof useTopologySource>;
export function NVL72RackWorkspace({
  source,
  nodes,
  rackNode,
  summary,
  set,
}: {
  source: Source;
  nodes: RackNode[];
  rackNode: RackNode;
  summary?: S["TopologyRackSummary"] | null;
  set: SetView;
}) {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const w = (a: string, b: string) => (zh ? a : b);
  const systems = nvl72Systems(nodes),
    p = source.params;
  const requested = selectedAssemblyAsset(p);
  const system =
    systems.find(
      (s) =>
        s.asset.asset_id === requested ||
        assemblyMembers(nodes, s.asset.asset_id).some(
          (n) => n.asset.asset_id === requested,
        ),
    ) ?? systems[0];
  const planning = source.source.stage === "planning";
  const plannedHeightU = summary?.planned_rack_height_u;
  const needsSourcePositions =
    planning &&
    (plannedHeightU != null ||
      (summary?.has_recorded_planned_u_positions === true &&
        nodes.some(
          (node) =>
            node.asset.parent_asset_id &&
            !node.placement &&
            sourceAssemblyStart(node) == null,
        )));
  const planningDetails = useQuery({
    queryKey: [
      ...source.key,
      "nvl72-source-positions",
      rackNode.asset.asset_id,
    ],
    enabled: source.enabled && needsSourcePositions,
    retry: false,
    queryFn: async ({ signal }) => {
      const devices: RackNode[] = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/topology/racks/{rack_id}/detail", {
            signal,
            params: {
              path: { rack_id: rackNode.asset.asset_id },
              query: {
                ...source.source,
                view: "placements",
                detail: "full",
                limit: 100,
                cursor,
              },
            },
          }),
        );
        devices.push(...page.devices);
        cursor = page.has_more ? (page.next_cursor ?? undefined) : undefined;
      } while (cursor);
      return devices;
    },
    staleTime: Infinity,
  });
  const assemblyNodes = planningDetails.data ?? nodes;
  const members = useMemo(
    () => assemblyMembers(assemblyNodes, system.asset.asset_id),
    [assemblyNodes, system.asset.asset_id],
  );
  const memberIds = new Set(members.map((n) => n.asset.asset_id));
  const otherAssets = assemblyNodes.filter(
    (n) =>
      n.asset.asset_id !== system.asset.asset_id &&
      !memberIds.has(n.asset.asset_id),
  );
  const rackPositions = planning
    ? recordedRackPositions(otherAssets, rackNode.asset.asset_id)
    : [];
  const missingAssembly = planning && members.length === 0;
  const selected =
    assemblyNodes.find(
      (n) => n.asset.asset_id === requested && n.asset.asset_type !== "rack",
    ) ?? system;
  const ownerChanged =
    (p.get("selected_kind") ?? "asset") === "asset" &&
    !!p.get("owner") &&
    p.get("owner") !== selected.asset.asset_id;
  const requestedPort = ownerChanged ? null : p.get("port");
  const informationParams = new URLSearchParams(p);
  if (ownerChanged) {
    informationParams.set("owner", selected.asset.asset_id);
    for (const key of [
      "port",
      "port_cursor",
      "member_cursor",
      "mapping_cursor",
    ])
      informationParams.delete(key);
  }
  const informationSource = ownerChanged
    ? { ...source, params: informationParams }
    : source;

  const model = useQuery({
    queryKey: [...source.key, "nvl72-model", system.model?.model_revision_id],
    enabled: source.enabled && !!system.model,
    retry: false,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}/revisions/{revisionId}", {
          signal,
          params: {
            path: {
              modelId: system.model!.model_id,
              revisionId: system.model!.model_revision_id,
            },
          },
        }),
      ),
    staleTime: Infinity,
  });
  // 只读取该资产已绑定的精确版本；完整模板只用于这一整柜，不升级为latest。
  const capturedSystem =
    assemblyNodes.find(
      (node) => node.asset.asset_id === system.asset.asset_id,
    ) ?? system;
  const root: RackNode = model.data
    ? { ...capturedSystem, model: { ...system.model!, ...model.data.data } }
    : capturedSystem;
  const templateRackId =
    systems.length === 1 ? rackNode.asset.asset_id : undefined;
  const canvasReady =
    !planningDetails.isLoading && (!system.model || !model.isPending);
  const geometry = assemblyGeometry(root, [...members, ...rackPositions], {
      plannedHeightU,
      planning,
      rackHeightU: summary?.rack_height_u,
      templateRackId,
    }),
    sections = assemblySections(members),
    mode = p.get("mode") ?? "spatial";
  const rear = mode === "rear" || mode === "dual",
    tab =
      p.get("rack_tab") ??
      (rear ? "cabling" : mode === "section" ? "installation" : "assets");
  const usesSpecializedDetails =
    selected.asset.asset_id === system.asset.asset_id ||
    memberIds.has(selected.asset.asset_id) ||
    ["compute_tray", "switch_tray", "pdu", "ups", "power_shelf"].includes(
      selected.asset.asset_type,
    );
  const detailTab = nvl72DetailTab(
    selected.asset.asset_type,
    p.get("rack_tab"),
  );
  const rootNetwork =
    selected.asset.asset_id === system.asset.asset_id &&
    detailTab === "cabling";
  const cablingScope =
    system.asset.asset_id + ":" + source.source.cmdb_revision_id;
  const select = (id: string, back = false) =>
    set({
      selected: id,
      selected_kind: "asset",
      owner: id,
      port: null,
      port_cursor: null,
      member_cursor: null,
      mapping_cursor: null,
      nvl_system: cablingScope,
      nvl_group: null,
      nvl_cursor: null,
      nvl_owner:
        id !== system.asset.asset_id &&
        members.some((m) => m.asset.asset_id === id)
          ? id
          : null,
      rack_tab: back ? "cabling" : null,
    });
  const ports = useConnections(
    source,
    {
      view: "ports",
      asset_id: selected.asset.asset_id,
      limit: 48,
      cursor: ownerChanged ? undefined : (p.get("port_cursor") ?? undefined),
    },
    rear,
  );
  const exactPort = useConnections(
    source,
    {
      view: "ports",
      asset_id: selected.asset.asset_id,
      port_id: requestedPort ?? undefined,
      limit: 1,
    },
    rear &&
      !!requestedPort &&
      !ports.data?.ports?.some((x) => x.port_id === requestedPort),
  );
  const drawingPorts = [
    ...(ports.data?.ports ?? []),
    ...(exactPort.data?.ports ?? []),
  ].filter((x, i, a) => a.findIndex((p) => p.port_id === x.port_id) === i);
  const activeScope = p.get("nvl_system") === cablingScope;
  const groupName = activeScope ? p.get("nvl_group") : null;
  const group =
    groupName && Object.hasOwn(nvl72Groups, groupName)
      ? (groupName as S["TopologyNvl72Group"])
      : undefined;
  const groupOwner =
    activeScope && rear ? (p.get("nvl_owner") ?? undefined) : undefined;
  const rackQuery = {
    root_id: rackNode.asset.asset_id,
    nvl72_system_id: system.asset.asset_id,
    view: "nvl72" as const,
    detail: "summary" as const,
  };
  const cablingSummary = useConnections(source, {
    ...rackQuery,
    asset_id: groupOwner,
  });
  const cablingMembers = useConnections(
    source,
    {
      ...rackQuery,
      asset_id: groupOwner,
      nvl72_group: group,
      limit: 12,
      cursor: p.get("nvl_cursor") ?? undefined,
    },
    (rear || rootNetwork) && !!group,
  );
  const exact = useConnections(
    source,
    {
      root_id: rackNode.asset.asset_id,
      connection_id: p.get("selected") ?? undefined,
      limit: 1,
    },
    p.get("selected_kind") === "connection",
  );
  const connection =
    cablingMembers.data?.items.find(
      (m) => m.connection.connection_id === p.get("selected"),
    ) ?? exact.data?.items[0];
  const canvasError = planningDetails.error
    ? planningDetails
    : model.error
      ? model
      : rear && ports.error
        ? ports
        : rear && exactPort.error
          ? exactPort
          : p.get("selected_kind") === "connection" && exact.error
            ? exact
            : null;
  const [search, setSearch] = useState("");
  const zoom = Math.max(0.15, Math.min(2.5, Number(p.get("rack_zoom")) || 1));
  const setZoom = (v: number | ((n: number) => number)) =>
    set({ rack_zoom: String(typeof v === "function" ? v(zoom) : v) });
  const svg = useRef<SVGSVGElement>(null);
  const scroll = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const area = scroll.current;
    const target = area?.querySelector<SVGGraphicsElement>(
      `[data-rack-asset="${selected.asset.asset_id}"]`,
    );
    if (!area || !target) return;
    const frame = area.getBoundingClientRect(),
      item = target.getBoundingClientRect();
    if (item.top < frame.top || item.bottom > frame.bottom)
      area.scrollTop += item.top - frame.top - (frame.height - item.height) / 2;
  }, [selected.asset.asset_id, mode, canvasReady]);
  const labels: Record<string, [string, string]> = {
    compute_tray: ["计算托盘", "Compute trays"],
    switch_tray: ["NVLink 交换托盘", "NVLink switch trays"],
    power_shelf: ["电源架", "Power shelves"],
    switch: ["管理交换机", "Management switches"],
    other: ["其他成员", "Other members"],
    rack_others: ["本柜其他登记对象", "Other registered rack objects"],
  };
  const label = (k: string) => (labels[k] ? w(...labels[k]) : k);
  const icons: Record<string, typeof Box> = {
    compute_tray: Cpu,
    switch_tray: Network,
    power_shelf: Zap,
    switch: Network,
  };
  const groups = [
    ...sections,
    ...(otherAssets.length
      ? [{ kind: "rack_others", members: otherAssets }]
      : []),
  ].map((s) => ({
    ...s,
    members: s.members.filter((n) =>
      (n.asset.display_name + " " + n.asset.assembly_template_path)
        .toLowerCase()
        .includes(search.toLowerCase()),
    ),
  }));
  const spec = root.model?.specification,
    platform = spec?.infrastructure?.compute_platform;
  const expected = assemblyExpectedGPUs(root);
  const assembly = root.model?.assembly_templates ?? [];
  const expectedMembers = assembly.reduce((n, a) => n + a.quantity, 0);
  const plannedLoad = rackPlanningPower(
    "planned_load",
    root.asset.source_details,
    rackNode.asset.source_details,
  );
  const exportSVG = () => {
    if (!svg.current) return;
    const clone = svg.current.cloneNode(true) as SVGSVGElement;
    clone.setAttribute("xmlns", "http://www.w3.org/2000/svg");
    const original = svg.current.querySelectorAll("*");
    clone.querySelectorAll("*").forEach((el, i) => {
      const style = getComputedStyle(original[i]);
      for (const k of [
        "fill",
        "stroke",
        "color",
        "font-family",
        "font-size",
        "font-weight",
        "stroke-width",
        "stroke-dasharray",
      ])
        (el as SVGElement).style.setProperty(k, style.getPropertyValue(k));
    });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(
      new Blob([new XMLSerializer().serializeToString(clone)], {
        type: "image/svg+xml",
      }),
    );
    a.download = system.asset.display_name + "-" + mode + ".svg";
    a.click();
    URL.revokeObjectURL(a.href);
  };
  return (
    <section
      className="overflow-hidden rounded-xl border bg-surface"
      data-testid="nvl72-workspace"
    >
      <header className="flex flex-wrap items-center gap-3 border-b px-4 py-3">
        <Box className="size-5 text-primary" />
        <div>
          <h3 className="text-sm font-semibold">
            {system.asset.display_name}{" "}
            <span className="ml-2 text-muted-foreground">
              {platform?.toUpperCase()} NVL72
            </span>
          </h3>
          <p className="mt-1 text-xs text-muted-foreground">
            {rackNode.asset.display_name} · {w("整柜系统", "Rack-scale system")}
          </p>
        </div>
        <Badge variant="outline" className="ml-auto">
          {system.asset.fact_state === "planned"
            ? w("规划", "Planned")
            : system.asset.fact_state}
        </Badge>
        <Button
          size="sm"
          variant="outline"
          onClick={() =>
            set({
              view: "cabling",
              mode: "inventory",
              nvl_rack: missingAssembly ? null : rackNode.asset.asset_id,
              nvl_system_id: missingAssembly ? null : system.asset.asset_id,
              nvl_group: null,
              nvl_cursor: null,
              nvl_owner: null,
              selected: null,
              owner: null,
              port: null,
              member: null,
              root: missingAssembly ? rackNode.asset.asset_id : null,
              network: null,
            })
          }
        >
          {missingAssembly
            ? w("查看机柜端接", "View connections in this rack")
            : w("整柜配线核查", "Review rack cabling")}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={() => set({ mode: "gallery" })}
        >
          <ChevronLeft className="size-4" />
          {w("机柜阵列", "Rack gallery")}
        </Button>
      </header>
      <div className="flex flex-wrap gap-x-6 gap-y-2 border-b bg-muted/30 px-4 py-2.5 text-xs">
        <span>
          <b>{expected ?? "—"}</b> {w("预期 GPU", "expected GPUs")}
        </span>
        {plannedLoad && (
          <span>
            <b>
              {plannedLoad.value} {plannedLoad.unit}
            </b>{" "}
            {plannedLoad.basis === "reference_estimate"
              ? w("参考功耗估算", "estimated planning load")
              : w("规划功率", "planned load")}
          </span>
        )}
        {!rear && cablingSummary.data && !missingAssembly && (
          <span>
            <b>
              {cablingSummary.data.nvl72_groups?.reduce(
                (n, g) => n + g.external,
                0,
              ) ?? 0}
            </b>{" "}
            {w("出柜端接", "external links")}
          </span>
        )}
        <span className="ml-auto text-muted-foreground">
          {members.length} {w("登记成员", "registered members")}
          {expectedMembers > 0 && expectedMembers !== members.length
            ? ` / ${expectedMembers} ${w("型号预期", "model expected")}`
            : ""}
        </span>
      </div>
      {missingAssembly && (
        <p className="border-b px-4 py-2 text-xs text-muted-foreground">
          {rackPositions.length
            ? w(
                "画布显示本柜已记录的 U 位。整柜装配关系待确认。",
                "The canvas shows recorded rack positions. Assembly relationships are pending confirmation.",
              )
            : w(
                "当前快照缺少整柜装配关系。同柜设备与已有端接仍可查看。",
                "This snapshot is missing the assembly relationships. The recorded devices and connections in this rack are available.",
              )}
        </p>
      )}
      {rear && !rootNetwork && !missingAssembly && (
        <NVL72Connections
          zh={zh}
          summary={cablingSummary}
          group={group}
          scopeName={
            members.find((m) => m.asset.asset_id === groupOwner)?.asset
              .display_name
          }
          onResetScope={() => set({ nvl_owner: null, nvl_cursor: null })}
          onGroup={(nvl_group) =>
            set({
              nvl_system: cablingScope,
              nvl_group,
              nvl_cursor: null,
            })
          }
        />
      )}
      <div className="grid min-h-[640px] xl:h-[calc(100dvh-340px)] xl:min-h-[560px] xl:grid-cols-[200px_minmax(0,1fr)_360px] 2xl:grid-cols-[220px_minmax(0,1fr)_410px]">
        <aside className="flex min-h-0 flex-col border-r bg-muted/20">
          <div className="relative m-3">
            <Search className="absolute left-2 top-2.5 size-3.5 text-muted-foreground" />
            <Input
              className="h-8 pl-7 text-xs"
              aria-label={w("搜索整柜成员", "Search assembly members")}
              placeholder={w("搜索柜内成员", "Search members")}
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
          <div className="min-h-0 flex-1 overflow-auto px-2 pb-3">
            <Button
              variant={
                selected.asset.asset_id === system.asset.asset_id
                  ? "secondary"
                  : "ghost"
              }
              className="mb-2 h-auto w-full justify-start gap-2 px-2 py-2 text-left"
              onClick={() => select(system.asset.asset_id)}
            >
              <Box className="size-4 shrink-0" />
              <span className="truncate text-xs">
                {w("整柜概览", "System overview")}
              </span>
            </Button>
            {groups.map((s) => (
              <div key={s.kind} className="mb-3">
                <h4 className="flex items-center justify-between px-2 py-1.5 text-xs font-medium text-muted-foreground">
                  {label(s.kind)}
                  <span>{s.members.length}</span>
                </h4>
                {s.members.map((n, i) => {
                  const Icon = icons[s.kind] ?? Box;
                  const position = geometry.plannedScale
                    ? assemblyPosition(
                        n,
                        geometry.heightU,
                        true,
                        root,
                        templateRackId,
                      )
                    : null;
                  const sourceU = planning ? sourceAssemblyStart(n) : undefined;
                  return (
                    <Button
                      key={n.asset.asset_id}
                      variant={
                        selected.asset.asset_id === n.asset.asset_id
                          ? "secondary"
                          : "ghost"
                      }
                      className="mb-0.5 h-auto w-full justify-start gap-2 px-2 py-2 text-left"
                      title={n.asset.display_name}
                      onClick={() => select(n.asset.asset_id)}
                    >
                      <Icon className="size-3.5 shrink-0" />
                      <span className="min-w-0">
                        <span className="block truncate text-xs">
                          {n.asset.display_name.split("/").at(-1)}
                        </span>
                        <span className="mt-0.5 block text-xs font-normal text-muted-foreground">
                          {n.placement
                            ? `U${n.placement.u_start} · ${n.placement.u_height}U`
                            : position
                              ? `${w("规划", "Planned")} U${position.u_start} · ${position.u_height}U${n.asset.source_details?.u_height ? "" : w("（型号预期）", " (model expected)")}`
                              : sourceU
                                ? `${w("规划", "Planned")} U${sourceU} · ${w("设备高度待确认", "Device height unconfirmed")}`
                                : s.kind === "rack_others"
                                  ? w("同柜登记设备", "Registered in this rack")
                                  : w("装配成员", "Assembly member")}
                        </span>
                      </span>
                      <span className="sr-only">{i + 1}</span>
                    </Button>
                  );
                })}
              </div>
            ))}
          </div>
        </aside>
        <div className="flex min-h-0 min-w-0 flex-col bg-muted/30">
          <div className="flex flex-wrap items-center gap-2 border-b bg-surface p-2">
            <Tabs
              value={mode}
              onValueChange={(v) =>
                set({
                  mode: v,
                  rack_tab:
                    v === "rear"
                      ? "cabling"
                      : v === "section"
                        ? "installation"
                        : "assets",
                })
              }
            >
              <TabsList className="h-8">
                {["spatial", "dual", "front", "rear", "section"].map((v, i) => (
                  <TabsTrigger key={v} value={v} className="px-2 text-xs">
                    {w(
                      ...(
                        [
                          ["空间", "Spatial"],
                          ["双面", "Dual"],
                          ["正视", "Front"],
                          ["背视", "Rear"],
                          ["剖面", "Section"],
                        ] as [string, string][]
                      )[i],
                    )}
                  </TabsTrigger>
                ))}
              </TabsList>
            </Tabs>
            <span className="ml-auto flex">
              <Button
                variant="ghost"
                size="icon"
                className="size-7"
                aria-label={w("缩小", "Zoom out")}
                onClick={() =>
                  setZoom((z) => Math.min(z, Math.max(0.15, z - 0.15)))
                }
              >
                <Minus className="size-3.5" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="size-7"
                aria-label={w("适配画布", "Fit canvas")}
                onClick={() => {
                  const area = scroll.current;
                  const drawing = svg.current;
                  if (!area || !drawing) return;
                  const box = drawing.getBoundingClientRect();
                  setZoom(
                    Math.min(
                      1,
                      zoom *
                        Math.min(
                          area.clientWidth / box.width,
                          area.clientHeight / box.height,
                        ),
                    ),
                  );
                  area.scrollTo(0, 0);
                }}
              >
                <Maximize className="size-3.5" />
              </Button>
              <Button
                variant="ghost"
                size="icon"
                className="size-7"
                aria-label={w("放大", "Zoom in")}
                onClick={() => setZoom((z) => Math.min(2.5, z + 0.15))}
              >
                <Plus className="size-3.5" />
              </Button>
            </span>
          </div>
          {canvasError && (
            <div className="border-b p-3">
              <QueryState query={canvasError} />
            </div>
          )}
          <div
            className="nvl-scroll min-h-0 flex-1 overflow-auto"
            data-nvl-scroll
            ref={scroll}
          >
            {canvasReady ? (
              <NVL72Scene
                root={root}
                geometry={geometry}
                templateRackId={templateRackId}
                members={members}
                rackPositions={rackPositions}
                selected={selected.asset.asset_id}
                mode={mode}
                zoom={zoom}
                ports={drawingPorts}
                selectedPort={requestedPort}
                portTotal={ports.data?.coverage.total}
                connection={connection}
                svgRef={svg}
                onSelect={select}
                onPort={(port) =>
                  set({
                    selected: port.port_id,
                    selected_kind: "port",
                    owner: port.owner_asset_id,
                    port: port.port_id,
                    rack_tab: "cabling",
                    member_cursor: null,
                    port_cursor: null,
                  })
                }
                onEndpoint={(asset, port, rack) =>
                  set({
                    view: rack ? "racks" : "cabling",
                    rack: rack ?? null,
                    mode: rack ? "rear" : "panel",
                    selected: port ?? asset,
                    selected_kind: port ? "port" : "asset",
                    owner: asset,
                    port: port ?? null,
                    rack_tab: "cabling",
                    member_cursor: null,
                    port_cursor: null,
                    mapping_cursor: null,
                  })
                }
                zh={zh}
              />
            ) : (
              !canvasError && (
                <div
                  role="status"
                  className="grid h-full min-h-32 place-items-center text-sm text-muted-foreground"
                >
                  {w("正在加载整柜落位…", "Loading rack placements…")}
                </div>
              )
            )}
          </div>
          <footer className="flex items-center gap-2 border-t bg-surface px-3 py-2 text-xs text-muted-foreground">
            <span className="mr-auto">
              {canvasReady &&
                (geometry.partialScale
                  ? w(
                      "已知规划 U 位 · 柜高待确认",
                      "Recorded planned U positions · cabinet height unconfirmed",
                    )
                  : geometry.sourceScale ||
                      (!planning &&
                        members.some(
                          (n) => n.placement?.fact_state === "planned",
                        ))
                    ? w(
                        "源资料规划刻度 · 非实装占用",
                        "Source planning scale · not installed occupancy",
                      )
                    : geometry.heightU
                      ? w("按登记 U 位绘制", "Registered U placement")
                      : w(
                          "组成示意 · 不代表内部 U 位",
                          "Assembly diagram · internal U positions not asserted",
                        ))}
            </span>
            <Button
              size="icon"
              variant="ghost"
              className="size-7"
              aria-label={w("导出整柜图", "Export assembly SVG")}
              disabled={!canvasReady}
              onClick={exportSVG}
            >
              <Download className="size-4" />
            </Button>
          </footer>
        </div>
        <div
          className={
            (rear || rootNetwork) && group
              ? "grid min-h-0 min-w-0 grid-rows-[auto_minmax(0,1fr)] border-l"
              : "grid min-h-0 min-w-0"
          }
        >
          {(rear || rootNetwork) && group && (
            <NVL72ConnectionMembers
              zh={zh}
              group={group}
              members={cablingMembers}
              owner={groupOwner ?? selected.asset.asset_id}
              localIds={memberIds}
              selected={
                p.get("selected_kind") === "connection"
                  ? p.get("selected")
                  : null
              }
              onPage={(nvl_cursor) => set({ nvl_cursor })}
              onSelect={(selected, owner, port) =>
                set({
                  selected,
                  selected_kind: "connection",
                  owner,
                  port: port ?? null,
                  member_cursor: null,
                  port_cursor: null,
                  rack_tab: "cabling",
                })
              }
            />
          )}
          {usesSpecializedDetails ? (
            <NVL72Details
              key={selected.asset.asset_id}
              source={informationSource}
              node={
                selected.asset.asset_id === system.asset.asset_id
                  ? root
                  : selected
              }
              root={root}
              rack={rackNode}
              members={members}
              summary={summary}
              templateRackId={templateRackId}
              tab={detailTab}
              setTab={(rack_tab) => set({ rack_tab })}
              set={set}
              onRack={() => select(system.asset.asset_id)}
              connections={cablingSummary}
              connectionGroup={group}
              onGroup={(nvl_group) =>
                set({
                  nvl_system: cablingScope,
                  nvl_owner: null,
                  nvl_group,
                  nvl_cursor: null,
                })
              }
            />
          ) : (
            <RackInformation
              source={informationSource}
              rackId={rackNode.asset.asset_id}
              node={selected}
              rackNode={rackNode}
              tab={tab}
              setTab={(rack_tab) => set({ rack_tab })}
              set={set}
            />
          )}
        </div>
      </div>
    </section>
  );
}
