import { useMemo } from "react";
import { Background, ReactFlow, type Edge, type Node } from "@xyflow/react";
import type { components } from "@keel/api-client/schema";
import { ArchitectureSources } from "./ArchitectureSources";
import { RubinReferenceParameters } from "./RubinReferenceParameters";

type Sizing = components["schemas"]["KickoffComputeReferenceSizing"];

export function RubinArchitectureCanvas({
  sizing,
  evidence,
  w,
}: {
  sizing: Sizing;
  evidence?: components["schemas"]["KickoffArchitectureEvidence"][];
  w: (zh: string, en: string) => string;
}) {
  // Earlier frozen plans predate the explicit plane-sharing field.
  const sharing = sizing.planes_per_switch ?? (sizing.implementation === "SN6800-LD" ? 4 : 1);
  const { nodes, edges } = useMemo(() => {
    const nodes: Node[] = [];
    const edges: Edge[] = [];
    const columns = Math.ceil(sizing.planes / sharing);
    const trays = sizing.nvlink_domain?.compute_trays;
    const width = sharing > 1 ? 245 : 103;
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
          `${sizing.racks} 柜 · ${sizing.unit_count} SU${trays ? ` · 每柜 ${trays} 托盘` : ""}`,
          `${sizing.racks} racks · ${sizing.unit_count} SU${trays ? ` · ${trays} trays per rack` : ""}`,
        ),
      },
      style: { width: 380 },
    };
    nodes.push(fabric, floor);
    for (let col = 0; col < columns; col++) {
      const id = `plane-${col + 1}`;
      const title = sharing > 1 ? `Plane ${col * sharing + 1}–${Math.min((col + 1) * sharing, sizing.planes)}` : `Plane ${col + 1}`;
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
  }, [sharing, sizing, w]);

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
      <div className="flex justify-end px-4 pt-2"><ArchitectureSources sizing={sizing} evidence={evidence} w={w} /></div>
      <RubinReferenceParameters sizing={sizing} w={w} />
    </figure>
  );
}
