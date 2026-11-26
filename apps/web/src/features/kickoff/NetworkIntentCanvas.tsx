import "@xyflow/react/dist/style.css";
import { useMemo } from "react";
import {
  Background,
  BackgroundVariant,
  Controls,
  Handle,
  Position,
  ReactFlow,
  type Edge,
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
const handles = [
  { id: "west", type: "target", position: Position.Left },
  { id: "east", type: "source", position: Position.Right },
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
  w,
  onEdit,
}: {
  input: Input;
  group: string;
  demand: NetworkDemand;
  computePattern: string;
  cabling: string;
  w: NetworkWords;
  onEdit: (area: NetworkArea) => void;
}) {
  const { nodes, edges } = useMemo(() => {
    const nodes: FlowNode[] = [];
    const edges: Edge[] = [];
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
      nodes.push({
        id,
        type: "intent",
        position: { x, y },
        width: 174,
        ariaLabel: `${label} · ${detail}`,
        data: { label, detail, area, kind: missing ? "missing" : "target" },
      });
    };
    const relation = (source: string, target: string, vertical = false) => {
      edges.push({
        id: `${source}-${target}`,
        source,
        target,
        type: "smoothstep",
        sourceHandle: vertical ? "south" : "east",
        targetHandle: vertical ? "north" : "west",
        selectable: false,
        focusable: false,
        style: {
          stroke: "var(--color-primary)",
          strokeWidth: 1.6,
          strokeDasharray: "5 4",
          opacity: 0.65,
        },
      });
    };
    const count = (n: number, empty: string) =>
      n ? w(`${n} 台设备`, `${n} devices`) : empty;
    const missing = w("待补设备", "Equipment pending");
    const gpu = deviceCount(demand.compute);
    const computeSwitches = deviceCount(demand.computeSwitches);
    const spines = deviceCount(
      demand.computeSwitches.filter(
        (g) => g.role === "spine" || g.role === "compute_spine",
      ),
    );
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
      w("计算交换网络", "Compute fabric"),
      computeSwitches - spines > 0
        ? [
            w(
              `${computeSwitches - spines} 台 · ${technology}`,
              `${computeSwitches - spines} switches · ${technology}`,
            ),
            computePattern,
          ]
            .filter(Boolean)
            .join(" · ")
        : gpu
          ? missing
          : technology,
      computeSwitches === spines,
    );
    if (gpu && computeSwitches > spines) {
      relation("gpu", "fabric");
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
      if (computeSwitches > spines) relation("fabric", "spine");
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
      w("主机业务 / 带内接口", "Host and in-band interfaces"),
      demand.access.length
        ? w(
            `${hosts} 个接入对象 · 其中 ${deviceCount(demand.access)} 个 CPU／服务／存储设备`,
            `${hosts} access units · ${deviceCount(demand.access)} CPU, service or storage`,
          )
        : count(hosts, w("尚无主机组", "No host groups")),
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
    if (hosts && managed) relation("hosts", "inband", true);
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
            ? `≥ ${storagePlan.minimum_host_gbps} Gbps`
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
      if (hosts && dedicated && storage) relation("hosts", "storage");
      if (hosts && !dedicated && managed) relation("inband", "storage");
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
      w("设备 BMC / 管理口", "Device BMC / management"),
      includeOob
        ? count(oobClients, w("尚无接入设备", "No access devices"))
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
    if (includeOob && oobClients && oobSwitches) relation("bmc", "oob-access");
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
      if (oobSwitches) relation("oob-access", "oob-aggregation");
    }
    return { nodes, edges };
  }, [computePattern, demand, group, input, w]);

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
          edges={edges}
          nodeTypes={nodeTypes}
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
      <div className="border-t px-3 py-2">
        <button
          type="button"
          className="text-xs text-muted-foreground hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
          onClick={() => onEdit("cabling")}
        >
          {w("线缆", "Cabling")} · {cabling}
        </button>
      </div>
    </div>
  );
}
