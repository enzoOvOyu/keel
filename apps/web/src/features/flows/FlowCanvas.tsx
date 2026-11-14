import { FlowErrorNotice as ErrorNotice } from "./Notice";
import { useEffect, useState } from "react";
import {
  ReactFlow,
  Background,
  Controls,
  applyNodeChanges,
  Position,
  MarkerType,
  type Node,
  type Edge,
} from "@xyflow/react";
import ELK from "elkjs/lib/elk.bundled.js";
import type { ElkNode } from "elkjs/lib/elk-api";
import type { components } from "@keel/api-client/schema";
import { Skeleton } from "@keel/ui/components/skeleton";

import "@xyflow/react/dist/style.css";
type Graph = components["schemas"]["WorkbenchGraph"];
const elk = new ELK();
export function FlowCanvas({
  graph,
  selected,
  selectedTaskRun,
  onSelect,
}: {
  graph?: Graph;
  selected?: string;
  selectedTaskRun?: string;
  onSelect: (task: string, taskRunId?: string) => void;
}) {
  const [nodes, setNodes] = useState<Node[]>([]);
  const [edges, setEdges] = useState<Edge[]>([]);
  const [error, setError] = useState<unknown>();
  useEffect(() => {
    let current = true;
    if (!graph) return;
    const ids = new Set(graph.nodes.map((n) => n.node_id));
    const actualEdges = graph.edges.filter(
      (e) => ids.has(e.source_id) && ids.has(e.target_id),
    );
    const clusters = graph.clusters;
    const owner = new Map<string, string>();
    [...clusters]
      .sort((a, b) => a.parent_ids.length - b.parent_ids.length)
      .forEach((group) =>
        group.node_ids.forEach((id) => owner.set(id, group.cluster_id)),
      );
    const groupParent = (id: string) => {
      const group = clusters.find((g) => g.cluster_id === id);
      return group?.parent_ids.at(-1);
    };
    const children = (parent?: string): ElkNode[] => [
      ...clusters
        .filter((g) => groupParent(g.cluster_id) === parent)
        .map((g) => ({
          id: g.cluster_id,
          layoutOptions: {
            "elk.padding": "[top=36,left=20,bottom=20,right=20]",
          },
          children: children(g.cluster_id),
        })),
      ...graph.nodes
        .filter((n) => owner.get(n.node_id) === parent)
        .map((n) => ({
          id: n.node_id,
          width: n.task_id ? 208 : 76,
          height: n.task_id ? 70 : 32,
        })),
    ];
    void elk
      .layout({
        id: "flow",
        layoutOptions: {
          "elk.algorithm": "layered",
          "elk.direction": "RIGHT",
          "elk.hierarchyHandling": "INCLUDE_CHILDREN",
          "elk.edgeRouting": "ORTHOGONAL",
          "elk.spacing.nodeNode": "32",
          "elk.layered.spacing.nodeNodeBetweenLayers": "64",
        },
        children: children(),
        edges: actualEdges.map((e) => ({
          id: e.edge_id,
          sources: [e.source_id],
          targets: [e.target_id],
        })),
      })
      .then((layout) => {
        if (!current) return;
        const next: Node[] = [];
        const flatten = (
          children: ElkNode[] | undefined,
          parentId?: string,
        ) => {
          for (const item of children || []) {
            const group = clusters.find((g) => g.cluster_id === item.id);
            if (group) {
              next.push({
                id: item.id,
                type: "group",
                parentId,
                position: { x: item.x || 0, y: item.y || 0 },
                data: {
                  label: (
                    <div className="px-3 py-2 text-xs font-semibold text-muted-foreground">
                      {group.label || group.type}
                    </div>
                  ),
                },
                className: "!border-border !bg-muted/15",
                style: {
                  width: item.width,
                  height: item.height,
                  borderRadius: 10,
                },
                draggable: true,
              });
              flatten(item.children, item.id);
              continue;
            }
            const n = graph.nodes.find((n) => n.node_id === item.id)!;
            const attrs = n.native_attributes as Record<string, unknown>;
            const task = attrs.task as Record<string, unknown> | undefined;
            const run = attrs.taskRun as Record<string, unknown> | undefined;
            const state = run?.state as Record<string, unknown> | undefined;
            next.push({
              id: n.node_id,
              parentId,
              position: { x: item.x || 0, y: item.y || 0 },
              data: {
                label: (
                  <div className="text-left">
                    <div className="truncate text-sm font-medium">
                      {n.label}
                    </div>
                    {n.task_id && (
                      <div className="mt-1 truncate text-xs text-muted-foreground">
                        {String(task?.type || n.type)
                          .split(".")
                          .slice(-2)
                          .join(".")}
                      </div>
                    )}
                    {state && (
                      <div className="mt-1 text-xs">
                        {String(state.current)}
                      </div>
                    )}
                  </div>
                ),
              },
              sourcePosition: Position.Right,
              targetPosition: Position.Left,
              className:
                "!border-border !bg-surface !text-foreground !shadow-sm",
              style: {
                width: n.task_id ? 208 : 76,
                minHeight: n.task_id ? 70 : 32,
                borderRadius: 8,
              },
              ariaLabel: n.label,
            });
          }
        };
        flatten(layout.children);
        setNodes(next);
        setEdges(
          actualEdges.map((e) => ({
            id: e.edge_id,
            source: e.source_id,
            target: e.target_id,
            type: "smoothstep",
            label: e.label || undefined,
            style: { stroke: "var(--muted-foreground)", strokeWidth: 1.4 },
            markerEnd: { type: MarkerType.ArrowClosed },
            interactionWidth: 12,
          })),
        );
        setError(undefined);
      })
      .catch((e) => {
        if (current) setError(e);
      });
    return () => {
      current = false;
    };
  }, [graph]);
  if (error) return <ErrorNotice error={error} />;
  if (!graph) return <Skeleton className="h-full min-h-96" />;
  return (
    <ReactFlow
      nodes={nodes.map((n) => ({
        ...n,
        selected: selectedTaskRun
          ? !!graph.nodes
              .find((v) => v.node_id === n.id)
              ?.task_run_ids.includes(selectedTaskRun)
          : graph.nodes.find((v) => v.node_id === n.id)?.task_id === selected,
      }))}
      edges={edges}
      onNodesChange={(changes) => setNodes((n) => applyNodeChanges(changes, n))}
      onNodeClick={(_, node) => {
        const fact = graph.nodes.find((n) => n.node_id === node.id);
        if (fact?.task_id)
          onSelect(
            fact.task_id,
            fact.task_run_ids.length === 1 ? fact.task_run_ids[0] : undefined,
          );
      }}
      nodesConnectable={false}
      edgesReconnectable={false}
      fitView
      minZoom={0.2}
      maxZoom={1.8}
      proOptions={{ hideAttribution: true }}
    >
      <Background gap={20} size={1} />
      <Controls showInteractive={false} />
    </ReactFlow>
  );
}
