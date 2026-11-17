import { scriptCanvasGraph } from "./scriptGraph";
import { FlowErrorNotice as ErrorNotice } from "./Notice";
import { useEffect, useMemo, useRef, useState } from "react";
import {
  ReactFlow,
  Background,
  Controls,
  applyNodeChanges,
  applyEdgeChanges,
  Panel,
  type ReactFlowInstance,
  type NodeProps,
  Position,
  MarkerType,
  type Node,
  type Edge,
} from "@xyflow/react";
import ELK from "elkjs/lib/elk.bundled.js";
import type { ElkNode } from "elkjs/lib/elk-api";
import type { components } from "@keel/api-client/schema";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";

import "@xyflow/react/dist/style.css";
type Graph = components["schemas"]["WorkbenchGraph"];
const elk = new ELK();
const nodeTypes = {
  group: ({ data }: NodeProps) => <div>{data.label as React.ReactNode}</div>,
};
export function FlowCanvas({
  graph: nativeGraph,
  scriptTaskIds,
  selected,
  selectedTaskRun,
  onSelect,
  editable = false,
  onConnectTasks,
  onRemoveDependency,
  canConnectTasks,
  canRemoveDependency,
}: {
  graph?: Graph;
  scriptTaskIds?: string[];
  selected?: string;
  selectedTaskRun?: string;
  onSelect: (task: string, taskRunId?: string) => void;
  editable?: boolean;
  onConnectTasks?: (from: string, to: string) => void;
  onRemoveDependency?: (from: string, to: string) => void;
  canConnectTasks?: (from: string, to: string) => boolean;
  canRemoveDependency?: (from: string, to: string) => boolean;
}) {
  const { t } = useTranslation();
  const projection = useMemo(
    () =>
      nativeGraph && scriptTaskIds
        ? scriptCanvasGraph(nativeGraph, scriptTaskIds)
        : undefined,
    [nativeGraph, scriptTaskIds],
  );
  const graph = projection?.graph || nativeGraph;
  const instance = useRef<Pick<ReactFlowInstance, "fitView"> | null>(null);
  const [layoutVersion, setLayoutVersion] = useState(0);
  const [selectedEdge, setSelectedEdge] = useState<string>();
  const [nodes, setNodes] = useState<Node[]>([]);
  const [edges, setEdges] = useState<Edge[]>([]);
  const [error, setError] = useState<unknown>();
  useEffect(() => {
    let current = true;
    if (!graph) {
      setNodes([]);
      setEdges([]);
      return;
    }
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
    const vertical =
      editable &&
      graph.nodes.some((n) =>
        [
          "io.kestra.plugin.core.flow.If",
          "io.kestra.plugin.core.flow.Loop",
          "io.kestra.plugin.core.flow.LoopUntil",
        ].includes(
          String(
            (n.native_attributes.task as { type?: string } | undefined)?.type,
          ),
        ),
      );
    void elk
      .layout({
        id: "flow",
        layoutOptions: {
          "elk.algorithm": "layered",
          "elk.direction": vertical ? "DOWN" : "RIGHT",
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
                draggable: !editable,
                deletable: false,
                connectable: false,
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
              sourcePosition: vertical ? Position.Bottom : Position.Right,
              targetPosition: vertical ? Position.Top : Position.Left,
              className:
                "!border-border !bg-surface !text-foreground !shadow-sm",
              style: {
                width: n.task_id ? 208 : 76,
                minHeight: n.task_id ? 70 : 32,
                borderRadius: 8,
              },
              ariaLabel: n.label,
              deletable: false,
              connectable: !!n.task_id,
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
            label: e.label
              ? e.label
                  .split(" · ")
                  .map((label) =>
                    ["then", "else", "errors", "finally"].includes(label)
                      ? t("wb.branch_" + label)
                      : label,
                  )
                  .join(" · ")
              : undefined,
            style: { stroke: "var(--muted-foreground)", strokeWidth: 1.4 },
            markerEnd: { type: MarkerType.ArrowClosed },
            interactionWidth: 12,
            data: {
              native_edge_ids: projection?.edgeMembers.get(e.edge_id) || [
                e.edge_id,
              ],
            },
          })),
        );
        setLayoutVersion((v) => v + 1);
        setSelectedEdge(undefined);
        setError(undefined);
      })
      .catch((e) => {
        if (current) setError(e);
      });
    return () => {
      current = false;
    };
  }, [graph, projection, editable, t]);
  useEffect(() => {
    const frame = requestAnimationFrame(
      () =>
        void instance.current?.fitView({
          padding: 0.15,
          duration: 150,
          minZoom: editable ? 0.55 : undefined,
          maxZoom: editable ? 1 : undefined,
        }),
    );
    return () => cancelAnimationFrame(frame);
  }, [layoutVersion, editable]);
  const taskId = (nodeId: string) =>
    graph?.nodes.find((n) => n.node_id === nodeId)?.task_id;
  const removable = edges.find((e) => e.id === selectedEdge);
  const from = removable ? taskId(removable.source) : undefined;
  const to = removable ? taskId(removable.target) : undefined;
  if (error) return <ErrorNotice error={error} />;
  if (!graph) return <Skeleton className="h-full min-h-96" />;
  if (!graph.nodes.length)
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-sm text-muted-foreground">
        <p>{t("wb.incompleteCanvas")}</p>
        {graph.diagnostics.map((d, i) => (
          <p key={i} className="max-w-lg break-words text-xs">
            {d.message}
          </p>
        ))}
      </div>
    );
  return (
    <ReactFlow<Node, Edge>
      nodeTypes={nodeTypes}
      onInit={(value) => {
        instance.current = value;
        void value.fitView({
          padding: 0.15,
          minZoom: editable ? 0.55 : undefined,
          maxZoom: editable ? 1 : undefined,
        });
      }}
      nodesDraggable={!editable}
      className={
        editable
          ? "[&_.react-flow__handle]:!size-2.5 [&_.react-flow__handle]:!border-surface [&_.react-flow__handle]:!bg-primary"
          : undefined
      }
      connectionRadius={24}
      nodes={nodes.map((n) => {
        const active = selectedTaskRun
          ? !!graph.nodes
              .find((v) => v.node_id === n.id)
              ?.task_run_ids.includes(selectedTaskRun)
          : graph.nodes.find((v) => v.node_id === n.id)?.task_id === selected;
        return {
          ...n,
          selected: active,
          className: active
            ? n.className?.replace("!border-border", "!border-primary") +
              " ring-2 ring-primary/20"
            : n.className,
        };
      })}
      edges={edges.map((edge) => ({
        ...edge,
        deletable: false,
        style: {
          ...edge.style,
          stroke:
            edge.id === selectedEdge
              ? "var(--primary)"
              : "var(--muted-foreground)",
        },
      }))}
      onEdgesChange={(changes) =>
        setEdges((old) =>
          applyEdgeChanges(
            changes.filter((c) => c.type !== "remove"),
            old,
          ),
        )
      }
      onEdgeClick={(_, edge) => setSelectedEdge(edge.id)}
      onPaneClick={() => setSelectedEdge(undefined)}
      isValidConnection={(connection) => {
        const from = taskId(connection.source),
          to = taskId(connection.target);
        return !!(editable && from && to && canConnectTasks?.(from, to));
      }}
      onConnect={(connection) => {
        const from = taskId(connection.source!),
          to = taskId(connection.target!);
        if (from && to) onConnectTasks?.(from, to);
      }}
      onNodesChange={(changes) => setNodes((n) => applyNodeChanges(changes, n))}
      onNodeClick={(_, node) => {
        const fact = graph.nodes.find((n) => n.node_id === node.id);
        if (fact?.task_id)
          onSelect(
            fact.task_id,
            fact.task_run_ids.length === 1 ? fact.task_run_ids[0] : undefined,
          );
      }}
      nodesConnectable={editable}
      edgesReconnectable={false}
      fitView
      minZoom={0.2}
      maxZoom={1.8}
      proOptions={{ hideAttribution: true }}
    >
      {editable && from && to && canRemoveDependency?.(from, to) && (
        <Panel position="top-right">
          <Button
            size="sm"
            variant="outline"
            onClick={() => onRemoveDependency?.(from, to)}
          >
            {t("wb.removeDependency")}: {from} → {to}
          </Button>
        </Panel>
      )}
      <Background gap={20} size={1} />
      <Controls showInteractive={false} />
    </ReactFlow>
  );
}
