import { test } from "node:test";
import assert from "node:assert/strict";
import { scriptCanvasGraph } from "../apps/web/src/features/flows/scriptGraph.ts";
import type { components } from "../packages/api-client/src/schema.d.ts";
type Graph = components["schemas"]["WorkbenchGraph"];
const node = (id: string, task?: string, type?: string) => ({
  node_id: id,
  task_id: task,
  type: "task",
  label: id,
  task_run_ids: [],
  native_attributes: task
    ? { task: { type: type || "io.kestra.plugin.scripts.shell.Commands" } }
    : {},
});
const edge = (id: string, from: string, to: string) => ({
  edge_id: id,
  source_id: from,
  target_id: to,
  relation: "SEQUENTIAL",
  native_relation: {},
});
test("Script canvas collapses engine routing with exact native edge provenance", () => {
  const graph: Graph = {
    source_hash: "test",
    flow_revision: null,
    nodes: [
      node("start"),
      node("group", "scripts", "io.kestra.plugin.core.flow.Dag"),
      node("a", "a"),
      node("route"),
      node("b", "b"),
      node("end"),
    ],
    edges: [
      edge("1", "start", "group"),
      edge("2", "group", "a"),
      edge("3", "a", "route"),
      edge("4", "route", "b"),
      edge("5", "b", "end"),
    ],
    clusters: [],
    complete: true,
    diagnostics: [],
  };
  const view = scriptCanvasGraph(graph, ["a", "b"]);
  assert.deepEqual(
    view.graph.nodes.map((n) => n.task_id),
    ["a", "b"],
  );
  assert.equal(view.graph.edges.length, 1);
  assert.equal(view.graph.edges[0].source_id, "a");
  assert.equal(view.graph.edges[0].target_id, "b");
  assert.deepEqual(view.edgeMembers.get(view.graph.edges[0].edge_id), [
    "3",
    "4",
  ]);
  assert.equal(graph.nodes.length, 6);
});
test("Independent scripts stay unconnected, advanced control tasks retain the original graph", () => {
  const graph: Graph = {
    source_hash: "test",
    flow_revision: null,
    nodes: [node("start"), node("a", "a"), node("b", "b")],
    edges: [edge("1", "start", "a"), edge("2", "start", "b")],
    clusters: [],
    complete: true,
    diagnostics: [],
  };
  assert.equal(scriptCanvasGraph(graph, ["a", "b"]).graph.edges.length, 0);
  graph.nodes.push(node("pause", "pause", "io.kestra.plugin.core.flow.Pause"));
  assert.equal(scriptCanvasGraph(graph, ["a", "b"]).graph, graph);
});

test("Verified If and Loop controls retain native branch labels and provenance without drawing cross-branch relationships", () => {
  const graph: Graph = {
    source_hash: "test",
    flow_revision: null,
    complete: true,
    diagnostics: [],
    clusters: [],
    nodes: [
      node("loop", "loop", "io.kestra.plugin.core.flow.Loop"),
      node("routing"),
      node("condition", "condition", "io.kestra.plugin.core.flow.If"),
      node("yes", "yes"),
      node("no", "no", "io.kestra.plugin.core.log.Log"),
      node("end"),
    ],
    edges: [
      edge("1", "loop", "routing"),
      edge("2", "routing", "condition"),
      { ...edge("3", "condition", "yes"), label: "then" },
      { ...edge("4", "condition", "no"), label: "else" },
      edge("5", "yes", "end"),
      edge("6", "no", "end"),
    ],
  };
  const view = scriptCanvasGraph(graph, ["yes"]);
  assert.deepEqual(
    view.graph.nodes.map((n) => n.task_id),
    ["loop", "condition", "yes", "no"],
  );
  assert.equal(view.graph.edges.length, 3);
  assert.deepEqual(view.edgeMembers.get(view.graph.edges[0].edge_id), [
    "1",
    "2",
  ]);
  assert.deepEqual(
    view.graph.edges
      .filter((e) => e.source_id === "condition")
      .map((e) => e.label)
      .sort(),
    ["else", "then"],
  );
  assert.ok(
    !view.graph.edges.some(
      (e) => e.source_id === "yes" && e.target_id === "no",
    ),
  );
});
