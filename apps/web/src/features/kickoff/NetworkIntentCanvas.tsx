import "@xyflow/react/dist/style.css";
import { useMemo, useState } from "react";
import {
  Background,
  BackgroundVariant,
  BaseEdge,
  EdgeLabelRenderer,
  getSmoothStepPath,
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
    rowTop?: number;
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
  const [path, x, y] = getSmoothStepPath({
    ...props,
    borderRadius: 6,
    offset: 14,
  });
  const data = props.data;
  if (!data) return null;
  const band = bands[data.band];
  const vertical = props.sourcePosition === Position.Bottom;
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
            transform: `translate(${x}px, ${data.rowTop ?? y}px) translate(${vertical ? "8px" : "-50%"}, ${vertical ? "-50%" : "calc(-100% - 3px)"})`,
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
  { id: "west-out", type: "source", position: Position.Left },
  { id: "east", type: "source", position: Position.Right },
  { id: "east-in", type: "target", position: Position.Right },
  { id: "north", type: "target", position: Position.Top },
  { id: "south", type: "source", position: Position.Bottom },
] as const;

function IntentNode({ data }: NodeProps<FlowNode>) {
  if (data.kind === "heading")
    return (
      <div className="whitespace-nowrap text-sm font-semibold tracking-wide text-foreground">
        {data.label}
      </div>
    );
  return (
    <div
      className={
        data.kind === "missing"
          ? "flex min-h-14 flex-col justify-center rounded-lg border border-dashed bg-background px-3 py-2"
          : "flex min-h-14 flex-col justify-center rounded-lg border border-primary/30 bg-card px-3 py-2 shadow-xs"
      }
    >
      <div className="text-sm font-semibold text-foreground">{data.label}</div>
      <div className="text-xs leading-5 text-muted-foreground">
        {data.detail}
      </div>
      {handles.map((handle) => (
        <Handle key={handle.id} {...handle} className="!opacity-0" />
      ))}
    </div>
  );
}
const nodeTypes = { intent: IntentNode };
const fitOptions = { padding: 0.12, maxZoom: 1.2 };

export function NetworkIntentCanvas({
  input,
  group,
  demand,
  computePattern,
  cabling,
  linkRates,
  ratesStatus,
  w,
  onEdit,
}: {
  input: Input;
  group: string;
  demand: NetworkDemand;
  computePattern: string;
  cabling: string;
  linkRates?: LinkPreview[];
  ratesStatus: "loading" | "error" | "ready";
  w: NetworkWords;
  onEdit: (area: NetworkArea) => void;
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
    const nodeTops = new Map<string, number>();
    const heading = (area: NetworkArea, y: number, label: string) => {
      nodes.push({
        id: area,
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
      nodeTops.set(id, y);
      nodes.push({
        id,
        type: "intent",
        position: { x, y },
        width: 174,
        ariaLabel: `${label} · ${detail}`,
        data: { label, detail, area, kind: missing ? "missing" : "target" },
      });
    };
    const byLink = new Map(linkRates?.map((entry) => [entry.link, entry]));
    const relation = (
      source: string,
      target: string,
      link: LinkPreview["link"],
      direction: "right" | "left" | "down" = "right",
    ) => {
      const profile = byLink.get(link);
      const rates = profile?.speeds_bps ?? [];
      const badge = rates.slice(-3).map(rateText);
      const label = badge.length
        ? badge.join(" / ") +
          (rates.length > badge.length
            ? ` +${rates.length - badge.length}`
            : "")
        : profile?.state === "incompatible"
          ? w("无共同线速", "Incompatible")
          : profile?.state === "endpoint_missing"
            ? w("待选端点", "Endpoint pending")
            : profile?.state === "rate_unknown"
              ? w("缺型号线速", "Rate missing")
              : ratesStatus === "loading"
                ? w("核算中", "Checking")
                : w("线速待定", "Rate pending");
      const description = rates.length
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
        sourceHandle: { right: "east", left: "west-out", down: "south" }[
          direction
        ],
        targetHandle: { right: "west", left: "east-in", down: "north" }[
          direction
        ],
        selectable: false,
        focusable: false,
        data: {
          label,
          description,
          band: bandOf(rates),
          muted: false,
          rowTop:
            direction === "down"
              ? undefined
              : Math.min(nodeTops.get(source) ?? 0, nodeTops.get(target) ?? 0),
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
    const unassigned = deviceCount(demand.computeSwitches) - leaves - spines;
    const managed = deviceCount(demand.management);
    const hosts = deviceCount(demand.hosts);
    const mode = storageMode(input, group);
    const storagePlan = input.site_constraints?.storage_groups?.find(
      (row) => row.network_group === group,
    );
    const external = storagePlan?.source === "existing";
    const storage = deviceCount(demand.storage);
    const oobClients = hosts + deviceCount(demand.oobClients);
    const oobSwitches = deviceCount(demand.oob);
    const technology = {
      recommend: w("待推荐组网", "Architecture to be recommended"),
      roce: "Ethernet / RoCE",
      ethernet: "Ethernet",
      infiniband: "InfiniBand",
    }[input.network_technology];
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

    heading("compute", 0, w("东西向 · GPU 计算", "East–west · GPU compute"));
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
      234,
      34,
      w("Leaf 接入", "Leaf access"),
      leaves > 0
        ? [
            w(
              `${leaves} 台 · ${technology}`,
              `${leaves} switches · ${technology}`,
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
            : technology,
      leaves === 0,
    );
    if (gpu && leaves > 0) {
      relation("gpu", "fabric", "compute_access");
    }
    if (spines) {
      target(
        "spine",
        "compute",
        468,
        34,
        w("Spine 上联", "Spine uplinks"),
        count(spines, missing),
      );
      if (leaves > 0) relation("fabric", "spine", "compute_uplink");
    }

    heading(
      "access",
      120,
      w(
        "南北向 · CPU、管理与存储",
        "North–south · CPU, management and storage",
      ),
    );
    target(
      "hosts",
      "access",
      0,
      155,
      w("主机接入需求", "Host access demand"),
      demand.access.length
        ? w(
            `${hosts} 个接入对象 · 其中 ${deviceCount(demand.access)} 个 CPU／服务／存储设备`,
            `${hosts} access units · ${deviceCount(demand.access)} CPU, service or storage`,
          )
        : w(`${hosts} 个主机设备单元`, `${hosts} host units`),
      !hosts,
    );
    target(
      "inband",
      "access",
      0,
      240,
      w("带内管理交换", "In-band management"),
      count(managed, hosts ? missing : w("尚未录入", "Not entered")),
      !managed,
    );
    if (hosts && managed)
      relation("hosts", "inband", "management_access", "down");
    if (mode !== "none") {
      const dedicated = mode === "dedicated";
      target(
        "storage",
        "access",
        234,
        dedicated ? 155 : 240,
        dedicated
          ? w("独立存储网", "Dedicated storage")
          : w("存储与带内共网", "Converged storage"),
        [
          external
            ? w("接入现有存储", "Existing storage")
            : count(dedicated ? storage : managed, missing),
          storagePlan?.minimum_host_gbps
            ? w(
                `每主机合计 ≥ ${storagePlan.minimum_host_gbps} Gbps`,
                `≥ ${storagePlan.minimum_host_gbps} Gbps total per host`,
              )
            : "",
          storagePlan?.minimum_member_count
            ? w(
                `${storagePlan.minimum_member_count} 个独立对端`,
                `${storagePlan.minimum_member_count} independent peers`,
              )
            : "",
        ]
          .filter(Boolean)
          .join(" · "),
        dedicated ? !storage : !managed,
      );
      if (hosts && dedicated && storage)
        relation("hosts", "storage", "storage_access");
      if (hosts && !dedicated && managed)
        relation("storage", "inband", "storage_converged", "left");
    } else {
      target(
        "storage",
        "access",
        234,
        195,
        w("存储接入", "Storage access"),
        w("本组未规划", "Omitted in this group"),
        true,
      );
    }

    heading("oob", 331, w("独立带外 · OOB", "Out of band · OOB"));
    const includeOob = input.include_oob !== false;
    target(
      "bmc",
      "oob",
      0,
      365,
      w("带外接入范围", "OOB access scope"),
      includeOob
        ? w(
            `${oobClients} 个设备 · 待核对端口`,
            `${oobClients} devices · verify ports`,
          )
        : w("本期不规划", "Omitted"),
      !includeOob || !oobClients,
    );
    target(
      "oob-access",
      "oob",
      234,
      365,
      w("带外交换网络", "OOB switching"),
      includeOob
        ? count(
            oobSwitches,
            input.include_oob === undefined
              ? w("由规划确认", "To be determined")
              : missing,
          )
        : w("本期不规划", "Omitted"),
      !includeOob || !oobSwitches,
    );
    if (includeOob && oobClients && oobSwitches)
      relation("bmc", "oob-access", "oob_access");
    const oobAggregation = deviceCount(demand.oobAggregation);
    if (includeOob && oobAggregation > 0) {
      target(
        "oob-aggregation",
        "oob",
        468,
        365,
        w("带外汇聚", "OOB aggregation"),
        count(oobAggregation, missing),
      );
      if (oobSwitches) relation("oob-access", "oob-aggregation", "oob_uplink");
    }
    return { nodes, edges };
  }, [computePattern, demand, group, input, linkRates, ratesStatus, w]);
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
      <div className="h-[450px]">
        <ReactFlow
          key={group}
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
          onNodeClick={(_, node) => {
            if (node.data.kind !== "heading") onEdit(node.data.area);
          }}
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
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-t px-3 py-2">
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
        {ratesStatus === "error" && (
          <span role="status" className="text-xs text-destructive">
            {w("线速暂未读取", "Link rates unavailable")}
          </span>
        )}

        <button
          type="button"
          className="text-xs text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
          onClick={() => onEdit("cabling")}
        >
          {w("高速线缆偏好", "High-speed cabling preference")} · {cabling}
        </button>
      </div>
    </div>
  );
}
