import "@xyflow/react/dist/style.css";
import { useMemo, useState } from "react";
import {
  Background,
  BackgroundVariant,
  BaseEdge,
  EdgeLabelRenderer,
  getStraightPath,
  Controls,
  Handle,
  Position,
  ReactFlow,
  type Edge,
  type EdgeProps,
  type Node,
  type NodeProps,
} from "@xyflow/react";
import type { components } from "@keel/api-client/schema";
import {
  deviceCount,
  storageMode,
  storageSolutions,
  storageTransports,
  type NetworkArea,
  type NetworkDemand,
  type NetworkWords,
} from "./network-demand";

type Input = components["schemas"]["KickoffInteractiveInput"];
type FlowNode = Node<
  {
    label: string;
    detail?: string;
    area: NetworkArea;
    kind: "heading" | "target" | "missing";
  },
  "intent"
>;
type LinkPreview = components["schemas"]["KickoffNetworkLinkPreview"];
type RateBand = "management" | "data" | "high" | "mixed" | "pending";
type RateEdge = Edge<
  {
    label: string;
    description: string;
    band: RateBand;
    muted: boolean;
  },
  "lineRate"
>;
const bands = {
  management: { color: "var(--chart-2)", dash: "2 3" },
  data: { color: "var(--chart-3)", dash: "5 3" },
  high: { color: "var(--chart-1)", dash: "8 3" },
  mixed: { color: "var(--chart-4)", dash: "8 3 2 3" },
  pending: { color: "var(--muted-foreground)", dash: "2 4" },
};
const rateBand = (rate: number): RateBand =>
  rate < 50e9 ? "management" : rate < 400e9 ? "data" : "high";
const bandOf = (rates: number[]): RateBand => {
  if (!rates.length) return "pending";
  const band = rateBand(rates[0]);
  return rates.every((rate) => rateBand(rate) === band) ? band : "mixed";
};
const rateText = (rate: number) =>
  rate >= 1e9 ? `${rate / 1e9}G` : `${rate / 1e6}M`;

function LinkRateEdge(props: EdgeProps<RateEdge>) {
  const [path, x, y] = getStraightPath(props);
  const data = props.data;
  if (!data) return null;
  const band = bands[data.band];
  return (
    <>
      <BaseEdge
        id={props.id}
        path={path}
        style={{
          stroke: band.color,
          strokeDasharray: band.dash,
          strokeWidth: 1.8,
          opacity: data.muted ? 0.2 : 1,
        }}
      />
      <EdgeLabelRenderer>
        <span
          data-link-rate={props.id}
          className="pointer-events-auto absolute whitespace-nowrap rounded border bg-card px-1.5 py-0.5 text-[11px] font-semibold tabular-nums text-foreground"
          title={data.description}
          aria-label={data.description}
          style={{
            borderColor: band.color,
            opacity: data.muted ? 0.24 : 1,
            transform: `translate(${x}px, ${y}px) translate(-50%, calc(-100% - 4px))`,
          }}
        >
          {data.label}
        </span>
      </EdgeLabelRenderer>
    </>
  );
}
const edgeTypes = { lineRate: LinkRateEdge };
const handles = [
  { id: "west", type: "target", position: Position.Left },
  { id: "east", type: "source", position: Position.Right },
] as const;

function IntentNode({ data }: NodeProps<FlowNode>) {
  if (data.kind === "heading")
    return (
      <div className="whitespace-nowrap text-center text-sm font-semibold text-foreground">
        {data.label}
      </div>
    );
  return (
    <div
      className={
        data.kind === "missing"
          ? "flex h-full min-h-0 flex-col justify-center rounded-lg border border-dashed bg-background px-3 py-1.5"
          : "flex h-full min-h-0 flex-col justify-center rounded-lg border border-primary/30 bg-card px-3 py-1.5 shadow-xs"
      }
    >
      <div
        className="truncate text-sm font-semibold text-foreground"
        title={data.label}
      >
        {data.label}
      </div>
      <div
        className="line-clamp-2 text-xs leading-4 text-muted-foreground"
        title={data.detail}
      >
        {data.detail}
      </div>
      {handles.map((handle) => (
        <Handle key={handle.id} {...handle} className="!opacity-0" />
      ))}
    </div>
  );
}
const nodeTypes = { intent: IntentNode };
const nodeWidth = 174;
const nodeHeight = 70;
const columnPitch = 256;
const fitOptions = { padding: 0.12, maxZoom: 1.2 };

export function NetworkIntentCanvas({
  input,
  group,
  demand,
  computePattern,
  computeTechnology,
  dualPlane,
  separateRacks,
  pod,
  linkRates,
  w,
  sizing,
  referenceLayout,
}: {
  input: Input;
  group: string;
  demand: NetworkDemand;
  computePattern: string;
  computeTechnology: string;
  dualPlane: boolean;
  separateRacks: boolean;
  pod?: string;
  linkRates?: LinkPreview[];
  w: NetworkWords;
  sizing?: components["schemas"]["KickoffComputeReferenceSizing"];
  referenceLayout?: components["schemas"]["KickoffComputeReferenceLayout"];
}) {
  const [legendSelection, setLegendSelection] = useState<{
    group: string;
    band: RateBand;
  }>();
  const selectedBand =
    legendSelection?.group === group ? legendSelection.band : undefined;
  const { nodes, edges } = useMemo(() => {
    const nodes: FlowNode[] = [];
    const edges: RateEdge[] = [];
    const rowWidths = new Map<number, number>();
    const heading = (area: NetworkArea, y: number, label: string) => {
      nodes.push({
        id: `heading-${area}`,
        type: "intent",
        position: { x: 0, y },
        selectable: false,
        focusable: false,
        data: { area, label, kind: "heading" },
      });
    };
    const target = (
      id: string,
      area: NetworkArea,
      x: number,
      y: number,
      label: string,
      detail: string,
      missing = false,
    ) => {
      rowWidths.set(y, Math.max(rowWidths.get(y) ?? 0, x + nodeWidth));
      nodes.push({
        id,
        type: "intent",
        position: { x, y },
        width: nodeWidth,
        height: nodeHeight,
        ariaLabel: `${label} · ${detail}`,
        data: { label, detail, area, kind: missing ? "missing" : "target" },
      });
    };
    const byLink = new Map(linkRates?.map((entry) => [entry.link, entry]));
    const relation = (
      source: string,
      target: string,
      link: LinkPreview["link"],
    ) => {
      const profile = byLink.get(link);
      const rates = profile?.speeds_bps ?? [];
      const logicalCompute = referenceLayout && (link === "compute_access" || link === "compute_uplink");
      const label = logicalCompute ? w("参考路径", "Reference path") : rates.length > 2
        ? w(`最高 ${rateText(rates[rates.length - 1])}`, `Up to ${rateText(rates[rates.length - 1])}`)
        : rates.length
        ? rates.map(rateText).join(" / ")
        : profile?.state === "incompatible"
          ? w("无共同线速", "Incompatible")
          : profile?.state === "endpoint_missing"
            ? w("待选端点", "Endpoint pending")
            : profile?.state === "rate_unknown"
              ? w("缺型号线速", "Rate missing")
              : w("线速待定", "Rate pending");
      const description = !logicalCompute && rates.length
        ? w(
            `两端可用线速：${rates.map(rateText).join(" / ")}`,
            `Compatible link rates: ${rates.map(rateText).join(" / ")}`,
          )
        : label;
      edges.push({
        id: `${source}-${target}`,
        source,
        target,
        type: "lineRate",
        sourceHandle: "east",
        targetHandle: "west",
        selectable: false,
        focusable: false,
        data: {
          label,
          description,
          band: bandOf(logicalCompute ? [] : rates),
          muted: false,
        },
      });
    };
    const count = (n: number, empty: string) =>
      n ? w(`${n} 台设备`, `${n} devices`) : empty;
    const missing = w("待补设备", "Equipment pending");
    const gpu = deviceCount(demand.compute);
    const leaves = deviceCount(
      demand.computeSwitches.filter(
        (g) => g.role === "leaf" || g.role === "compute_leaf",
      ),
    );
    const spines = deviceCount(
      demand.computeSwitches.filter(
        (g) => g.role === "spine" || g.role === "compute_spine",
      ),
    );
    const core = deviceCount(
      demand.computeSwitches.filter((g) => g.role === "super_spine"),
    );
    const unassigned =
      deviceCount(demand.computeSwitches) - leaves - spines - core;
    const managed = deviceCount(demand.management);
    const hosts = deviceCount(demand.hosts);
    const mode = storageMode(input, group);
    const storagePlan = input.site_constraints?.storage_groups?.find(
      (row) => row.network_group === group,
    );
    const external = storagePlan?.source === "existing";
    const storage = deviceCount(demand.storage);
    const systems = deviceCount(demand.storageSystems);
    const storageIntent =
      mode === "dedicated" ? storagePlan?.intent : undefined;
    const oobSwitches = deviceCount(demand.oob);
    const rackSystems = deviceCount(
      demand.compute.filter((g) => g.asset_type === "rack_scale_system"),
    );
    const gpuCount = [
      gpu > rackSystems
        ? w(`${gpu - rackSystems} 台服务器`, `${gpu - rackSystems} servers`)
        : "",
      rackSystems
        ? w(`${rackSystems} 柜整柜系统`, `${rackSystems} rack-scale systems`)
        : "",
    ]
      .filter(Boolean)
      .join(" · ");

    if (gpu || leaves || spines || unassigned) {
      heading(
        "compute",
        0,
        w("Compute Fabric · GPU 东西向", "Compute Fabric · GPU east–west"),
      );
      if (sizing) {
        const total = (count: number) => w(`${count} 台`, `${count} switches`);
        target(
          "rubin-trays",
          "compute",
          0,
          34,
          w("NVL72 计算托盘", "NVL72 compute trays"),
          w(
            `${sizing.racks} 柜 · ${sizing.unit_count} SU`,
            `${sizing.racks} racks · ${sizing.unit_count} SU`,
          ),
        );
        target(
          "rubin-leaf",
          "compute",
          columnPitch,
          34,
          sizing.implementation,
          `${total(sizing.leaf_count)} · ${w(`${sizing.planes} 平面`, `${sizing.planes} planes`)} · ${sizing.rails} Rail`,
        );
        target(
          "rubin-spine",
          "compute",
          columnPitch * 2,
          34,
          "Spine",
          total(sizing.spine_count),
        );
        relation("rubin-trays", "rubin-leaf", "compute_access");
        relation("rubin-leaf", "rubin-spine", "compute_uplink");
      } else if (dualPlane) {
        target(
          "gpu",
          "compute",
          0,
          77,
          w("GPU 计算设备", "GPU compute devices"),
          gpuCount || missing,
          !gpu,
        );
        (["A", "B"] as const).forEach((plane, index) => {
          const row = 34 + index * 86;
          target(
            `leaf-${plane}`,
            "compute",
            columnPitch,
            row,
            w(`Leaf · ${plane} 平面`, `Leaf · Plane ${plane}`),
            referenceLayout ? w("参考接入层", "Reference access tier") : leaves
              ? w("按 Rail 与端口分配", "Rail and port assignment")
              : missing,
            !leaves && !referenceLayout,
          );
          if (gpu && (leaves || referenceLayout))
            relation("gpu", `leaf-${plane}`, "compute_access");
          if (spines || referenceLayout) {
            target(
              `spine-${plane}`,
              "compute",
              columnPitch * 2,
              row,
              w(`Spine · ${plane} 平面`, `Spine · Plane ${plane}`),
              w("本平面上联", "Same-plane uplinks"),
            );
            if (leaves || referenceLayout)
              relation(`leaf-${plane}`, `spine-${plane}`, "compute_uplink");
            if (core && !referenceLayout) {
              target(
                `core-${plane}`,
                "compute",
                columnPitch * 3,
                row,
                `Super Spine · ${plane}`,
                w("跨 SU 上联", "Cross-SU uplinks"),
              );
              relation(
                `spine-${plane}`,
                `core-${plane}`,
                "compute_core_uplink",
              );
            }
          }
        });
        rowWidths.set(77, rowWidths.get(34) ?? nodeWidth);
      } else {
        target(
          "gpu",
          "compute",
          0,
          34,
          w("GPU 服务器 / 整柜系统", "GPU servers / rack-scale"),
          gpuCount || w("尚无 GPU 计算需求", "No GPU compute demand"),
          !gpu,
        );
        target(
          "fabric",
          "compute",
          columnPitch,
          34,
          w("Leaf 接入", "Leaf access"),
          leaves > 0
            ? [
                w(
                  `${leaves} 台 · ${computeTechnology}`,
                  `${leaves} switches · ${computeTechnology}`,
                ),
                computePattern,
              ]
                .filter(Boolean)
                .join(" · ")
            : unassigned
              ? w(
                  `${unassigned} 台计算交换机待分配角色`,
                  `${unassigned} compute switches awaiting roles`,
                )
              : gpu
                ? missing
                : computeTechnology,
          leaves === 0,
        );
        if (gpu && leaves > 0) {
          relation("gpu", "fabric", "compute_access");
        }
        if (spines) {
          target(
            "spine",
            "compute",
            columnPitch * 2,
            34,
            w("Spine 上联", "Spine uplinks"),
            count(spines, missing),
          );
          if (leaves > 0) relation("fabric", "spine", "compute_uplink");
          if (core) {
            target(
              "core",
              "compute",
              columnPitch * 3,
              34,
              "Super Spine",
              count(core, missing),
            );
            relation("spine", "core", "compute_core_uplink");
          }
        }
      }
    }
    const computeOffset =
      gpu || leaves || spines || unassigned ? (dualPlane ? 86 : 0) : -120;
    const hasManagement = demand.access.length > 0 || managed > 0;
    if (hasManagement) {
      heading(
        "access",
        120 + computeOffset,
        w(
          "In-band Management · 集群管理与业务访问",
          "In-band Management · cluster and user access",
        ),
      );
      target(
        "hosts",
        "access",
        0,
        155 + computeOffset,
        w("主机接入需求", "Host access demand"),
        demand.access.length
          ? w(
              `含 ${deviceCount(demand.access)} 台 CPU／管理设备`,
              `Includes ${deviceCount(demand.access)} CPU or management devices`,
            )
          : w("服务器 OS 管理接口", "Server OS management interfaces"),
        !hosts,
      );
      target(
        "inband",
        "access",
        columnPitch,
        155 + computeOffset,
        w("带内管理交换", "In-band management"),
        count(managed, hosts ? missing : w("尚未录入", "Not entered")),
        !managed,
      );
      if (hosts && managed) relation("hosts", "inband", "management_access");
    }
    const accessOffset = computeOffset - (hasManagement ? 0 : 110);
    const storageRow = 265 + accessOffset;
    if (mode !== "none") {
      const dedicated = mode === "dedicated";
      heading(
        "storage",
        231 + accessOffset,
        w("Storage Fabric · 存储接入", "Storage Fabric · storage access"),
      );
      target(
        "storage-hosts",
        "storage",
        0,
        storageRow,
        w("主机存储接口", "Host storage interfaces"),
        storagePlan?.minimum_host_gbps
          ? w(
              `每主机合计 ≥ ${storagePlan.minimum_host_gbps} Gbps`,
              `≥ ${storagePlan.minimum_host_gbps} Gbps total per host`,
            )
          : count(hosts, missing),
        !hosts,
      );
      target(
        "storage",
        "storage",
        columnPitch,
        storageRow,
        dedicated
          ? w("独立存储网", "Dedicated storage")
          : w("存储与带内共网", "Converged storage"),
        [
          dedicated ? count(storage, missing) : count(managed, missing),
          storageIntent && storageTransports[storageIntent.transport],
        ]
          .filter(Boolean)
          .join(" · "),
        dedicated ? !storage : !managed,
      );
      if (hosts && (dedicated ? storage : managed)) {
        relation(
          "storage-hosts",
          "storage",
          dedicated ? "storage_access" : "storage_converged",
        );
      }
      if (dedicated && (systems || external || storageIntent)) {
        target(
          "storage-systems",
          "storage",
          columnPitch * 2,
          storageRow,
          storageIntent
            ? w(
                storageSolutions[storageIntent.solution].label,
                storageSolutions[storageIntent.solution].english,
              )
            : w("存储系统", "Storage systems"),
          external
            ? w("接入现有存储", "Existing storage")
            : count(systems, missing),
          !external && !systems,
        );
        if (storage && systems) {
          relation("storage", "storage-systems", "storage_appliance_access");
        }
      }
    }

    const oobOffset = accessOffset + (mode === "none" ? 0 : 110);
    const includeOob =
      input.include_oob !== false &&
      (byLink.has("oob_access") || input.include_oob === true);
    const rackOob = oobSwitches === 0 && rackSystems > 0 &&
      byLink.get("oob_access")?.state === "compatible";
    if (includeOob) {
      heading(
        "oob",
        231 + oobOffset,
        w(
          "Out-of-band Management · 独立带外",
          "Out-of-band Management · BMC access",
        ),
      );
      target(
        "bmc",
        "oob",
        0,
        265 + oobOffset,
        w("带外接入范围", "OOB access scope"),
        w("BMC 与设备管理口", "BMC and device management ports"),
        byLink.get("oob_access")?.state === "endpoint_missing" && !sizing,
      );
      target(
        "oob-access",
        "oob",
        columnPitch,
        265 + oobOffset,
        rackOob ? w("柜内带外交换", "In-rack OOB switching") : w("带外交换网络", "OOB switching"),
        rackOob ? w("按整柜型号配置", "From rack model configuration") : count(oobSwitches, missing),
        !rackOob && !oobSwitches,
      );
      if ((rackOob || oobSwitches) && byLink.has("oob_access"))
        relation("bmc", "oob-access", "oob_access");
      const oobAggregation = deviceCount(demand.oobAggregation);
      if (includeOob && oobAggregation > 0) {
        target(
          "oob-aggregation",
          "oob",
          columnPitch * 2,
          265 + oobOffset,
          w("带外汇聚", "OOB aggregation"),
          count(oobAggregation, missing),
        );
        if (rackOob || oobSwitches)
          relation("oob-access", "oob-aggregation", "oob_uplink");
      }
    }
    const top = Math.min(...nodes.map((node) => node.position.y));
    const width = Math.max(...rowWidths.values());
    for (const node of nodes) {
      if (node.data.kind === "heading") {
        node.width = width;
      } else {
        node.position.x +=
          (width - (rowWidths.get(node.position.y) ?? width)) / 2;
      }
      node.position.y -= top;
    }
    return { nodes, edges };
  }, [
    computePattern,
    computeTechnology,
    demand,
    dualPlane,
    group,
    input,
    linkRates,
    sizing,
    referenceLayout,
    w,
  ]);
  const legend: Record<RateBand, string> = {
    management: w("低于 50G", "Below 50G"),
    data: w("50G 至低于 400G", "50G to below 400G"),
    high: w("400G 及以上", "400G and above"),
    mixed: w("多档可用线速", "Multiple rates"),
    pending: w("待确定／不兼容", "Pending or incompatible"),
  };
  const visibleBands = [
    ...new Set(edges.flatMap((edge) => (edge.data ? [edge.data.band] : []))),
  ];
  const flowEdges =
    selectedBand && visibleBands.includes(selectedBand)
      ? edges.map((edge) =>
          edge.data?.band !== selectedBand && edge.data
            ? { ...edge, data: { ...edge.data, muted: true } }
            : edge,
        )
      : edges;



  return (
    <div
      className="bg-muted/15"
      role="region"
      aria-label={w("网络规划示意画布", "Network planning canvas")}
    >
      {(pod || dualPlane) && (
        <div className="flex flex-wrap gap-x-4 border-b px-4 py-2 text-xs text-muted-foreground">
          {pod && <span>Pod · {pod}</span>}
          {dualPlane && separateRacks && (
            <span>{w("A/B 交换机分柜", "Separate A/B switch racks")}</span>
          )}
        </div>
      )}
      <div
        className={
          nodes.length > 12
            ? "h-[520px]"
            : nodes.length > 6
              ? "h-[380px]"
              : "h-[240px]"
        }
      >
        <ReactFlow
          key={JSON.stringify([group, nodes.map(({ id }) => id)])}
          nodes={nodes}
          edges={flowEdges}
          nodeTypes={nodeTypes}
          edgeTypes={edgeTypes}
          nodesDraggable={false}
          nodesConnectable={false}
          zoomOnScroll={false}
          zoomActivationKeyCode="Control"
          deleteKeyCode={null}
          fitView
          fitViewOptions={fitOptions}
          minZoom={0.3}
          maxZoom={1.8}
          proOptions={{ hideAttribution: true }}
          elementsSelectable={false}
        >
          <Background
            variant={BackgroundVariant.Dots}
            gap={20}
            size={1}
            className="!text-muted-foreground/30"
          />
          <Controls showInteractive={false} position="bottom-right" />
        </ReactFlow>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t px-3 py-1.5">
        <ul
          aria-label={w("线速图例", "Link rate legend")}
          className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground"
        >
          {visibleBands.map((band) => (
            <li key={band}>
              <button
                type="button"
                aria-pressed={selectedBand === band}
                className="flex items-center gap-1.5 rounded px-1 py-0.5 hover:bg-accent aria-pressed:bg-accent aria-pressed:text-foreground"
                onClick={() =>
                  setLegendSelection(
                    selectedBand === band ? undefined : { group, band },
                  )
                }
              >
                <svg
                  viewBox="0 0 20 6"
                  width="20"
                  height="6"
                  aria-hidden="true"
                >
                  <path
                    d="M0 3 H20"
                    fill="none"
                    stroke={bands[band].color}
                    strokeDasharray={bands[band].dash}
                    strokeWidth="2"
                  />
                </svg>
                {legend[band]}
              </button>
            </li>
          ))}
        </ul>

      </div>
    </div>
  );
}
