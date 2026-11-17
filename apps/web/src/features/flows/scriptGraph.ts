import type { components } from "@keel/api-client/schema";
type Graph = components["schemas"]["WorkbenchGraph"];

// Hide engine routing nodes for scripts and verified native controls. Every displayed edge
// retains the IDs of the native edges it traverses; never infer dependencies from layout.
export function scriptCanvasGraph(graph: Graph, scriptIds: string[]) {
  const scripts = new Set(scriptIds);
  const isContainer = (node: Graph["nodes"][number]) => {
    const task = node.native_attributes.task as { type?: string } | undefined;
    return [
      "io.kestra.plugin.core.flow.Dag",
      "io.kestra.plugin.core.flow.Sequential",
      "io.kestra.plugin.core.flow.Parallel",
    ].includes(task?.type || "");
  };
  const supportedControl = (node: Graph["nodes"][number]) =>
    ["If", "Loop", "LoopUntil", "Subflow"].some(
      (type) =>
        (node.native_attributes.task as { type?: string } | undefined)?.type ===
        "io.kestra.plugin.core.flow." + type,
    ) ||
    (node.native_attributes.task as { type?: string } | undefined)?.type ===
      "io.kestra.plugin.core.log.Log";
  if (
    graph.nodes.some(
      (n) =>
        n.task_id &&
        !scripts.has(n.task_id) &&
        !isContainer(n) &&
        !supportedControl(n),
    )
  )
    return {
      graph,
      edgeMembers: new Map(graph.edges.map((e) => [e.edge_id, [e.edge_id]])),
    };
  const nodes = graph.nodes.filter(
    (n) => n.task_id && (scripts.has(n.task_id) || supportedControl(n)),
  );
  const visible = new Set(nodes.map((n) => n.node_id));
  const outgoing = new Map<string, Graph["edges"]>();
  for (const e of graph.edges)
    outgoing.set(e.source_id, [...(outgoing.get(e.source_id) || []), e]);
  const edges: Graph["edges"] = [],
    edgeMembers = new Map<string, string[]>();
  for (const node of nodes) {
    const queue = (outgoing.get(node.node_id) || []).map((e) => ({
      edge: e,
      path: [e],
    }));
    const seen = new Set<string>();
    while (queue.length) {
      const { edge, path } = queue.shift()!;
      if (edge.target_id === node.node_id || seen.has(edge.target_id)) continue;
      seen.add(edge.target_id);
      if (visible.has(edge.target_id)) {
        const id = "script:" + path.map((e) => e.edge_id).join("/");
        edges.push({
          ...edge,
          edge_id: id,
          source_id: node.node_id,
          label:
            path
              .map((e) => e.label)
              .filter(Boolean)
              .join(" · ") || undefined,
        });
        edgeMembers.set(
          id,
          path.map((e) => e.edge_id),
        );
      } else
        for (const next of outgoing.get(edge.target_id) || [])
          queue.push({ edge: next, path: [...path, next] });
    }
  }
  const clusters = graph.clusters
    .map((c) => ({
      ...c,
      node_ids: c.node_ids.filter((id) => visible.has(id)),
    }))
    .filter((c) => c.node_ids.length);
  const groupIds = new Set(clusters.map((c) => c.cluster_id));
  return {
    graph: {
      ...graph,
      nodes,
      edges,
      clusters: clusters.map((c) => ({
        ...c,
        parent_ids: c.parent_ids.filter((id) => groupIds.has(id)),
      })),
    },
    edgeMembers,
  };
}
