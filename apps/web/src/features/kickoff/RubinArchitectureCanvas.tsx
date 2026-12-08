import { useMemo } from "react";
import { Background, ReactFlow, type Edge, type Node } from "@xyflow/react";
import type { components } from "@keel/api-client/schema";

type Sizing = components["schemas"]["KickoffComputeReferenceSizing"];

export function RubinArchitectureCanvas({
  sizing,
  w,
}: {
  sizing: Sizing;
  w: (zh: string, en: string) => string;
}) {
  const packed = sizing.implementation === "SN6800-LD";
  const { nodes, edges } = useMemo(() => {
    const nodes: Node[] = [];
    const edges: Edge[] = [];
    const columns = packed ? 2 : sizing.planes;
    const width = packed ? 245 : 103;
    const total = columns * (width + 22);
    const fabric = {
      id: "fabric",
      position: { x: total / 2 - 190, y: 0 },
      data: { label: `${sizing.implementation} · ${sizing.spine_count} Spine · ${sizing.leaf_count} Leaf` },
      style: { width: 380 },
    };
    const floor = {
      id: "floor",
      position: { x: total / 2 - 190, y: 206 },
      data: {
        label: w(
          `${sizing.racks} 柜 · ${sizing.unit_count} SU · 每柜 18 托盘`,
          `${sizing.racks} racks · ${sizing.unit_count} SU · 18 trays per rack`,
        ),
      },
      style: { width: 380 },
    };
    nodes.push(fabric, floor);
    for (let col = 0; col < columns; col++) {
      const id = `plane-${col + 1}`;
      const title = packed ? `Plane ${col * 4 + 1}–${col * 4 + 4}` : `Plane ${col + 1}`;
      nodes.push({
        id,
        position: { x: col * (width + 22), y: 91 },
        data: { label: <span>{title}<br /><small>{sizing.rails} Rail</small></span> },
        style: { width },
      });
      edges.push(
        { id: `core-${id}`, source: fabric.id, target: id, type: "straight" },
        { id: `rack-${id}`, source: id, target: floor.id, type: "straight" },
      );
    }
    return { nodes, edges };
  }, [packed, sizing, w]);

  return (
    <figure className="border-b bg-background">
      <div
        className="h-72"
        aria-label={w("Rubin NCP 参考架构定容图", "Rubin NCP reference sizing diagram")}
      >
        <ReactFlow
          key={`${sizing.implementation}/${sizing.uplinks_per_leaf}`}
          nodes={nodes}
          edges={edges}
          fitView
          fitViewOptions={{ padding: 0.18 }}
          nodesDraggable={false}
          nodesConnectable={false}
          elementsSelectable={false}
          panOnScroll={false}
          zoomOnScroll={false}
        >
          <Background />
        </ReactFlow>
      </div>
      <figcaption className="flex flex-wrap gap-x-5 gap-y-1 border-t px-4 py-2 text-xs text-muted-foreground">
        <span>{`${sizing.access_lane_gbps} Gb/s / lane`}</span>
        <span>{w(`每 Leaf ${sizing.uplinks_per_leaf} 上联 lane／ASIC`, `${sizing.uplinks_per_leaf} uplink lanes per leaf ASIC`)}</span>
        <span>{sizing.access_shuffle ? w("接入需 Shuffle", "Access shuffle required") : w("接入使用内置 Shuffle", "Integrated access shuffle")}</span>
        {sizing.uplink_shuffle && <span>{w("上联需外部 Shuffle", "External uplink shuffle required")}</span>}
        <span>{`NVIDIA #${sizing.document_id} · ${sizing.document_revision} · ${w("页", "pp.")} ${sizing.source_pages.join(", ")}`}</span>
      </figcaption>
    </figure>
  );
}
