import { test } from "node:test";
import assert from "node:assert/strict";
import {
  flowDocument,
  patchFlow,
  addFlowTask,
} from "../apps/web/src/features/flows/document.ts";
const source = `# preserve this header\nid: example\nnamespace: example.project\nlabels:\n  - key: vendor.custom\n    value: '{{ inputs.custom }}' # keep expression\ninputs:\n  - id: ordinary_input\n    type: STRING\ntasks:\n  - id: parallel\n    type: io.kestra.plugin.core.flow.Parallel\n    tasks:\n      - id: script\n        type: io.kestra.plugin.scripts.python.Script\n        script: |\n          print("before")\n        env:\n          CUSTOM: '{{ inputs.custom }}'\noutputs:\n  - id: result\n    type: STRING\n    value: original\n`;
test("Task discovery excludes Flow inputs/outputs and retains nested stable paths", () => {
  assert.deepEqual(
    flowDocument(source).tasks.map((v) => v.id),
    ["parallel", "script"],
  );
  assert.deepEqual(flowDocument(source).tasks[1].path, [
    "tasks",
    0,
    "tasks",
    0,
  ]);
});
test("Script patch preserves unrelated bytes, expressions and unknown fields", () => {
  const path = ["tasks", 0, "tasks", 0, "script"];
  const updated = patchFlow(source, path, 'print("after")\n');
  const next = flowDocument(updated);
  assert.equal(next.error, "");
  assert.equal(next.doc.getIn(path), 'print("after")\n');
  assert.equal(
    updated.slice(0, updated.indexOf("tasks:")),
    source.slice(0, source.indexOf("tasks:")),
  );
  assert.equal(
    updated.slice(updated.indexOf("outputs:")),
    source.slice(source.indexOf("outputs:")),
  );
  assert.equal(
    next.doc.getIn(["tasks", 0, "tasks", 0, "env", "CUSTOM"]),
    "{{ inputs.custom }}",
  );
});
test("Adding a task preserves source outside its AST collection", () => {
  const updated = addFlowTask(
    source,
    "io.kestra.plugin.core.log.Log",
    "another",
  );
  assert.equal(flowDocument(updated).error, "");
  assert.equal(flowDocument(updated).tasks.length, 3);
  assert.ok(updated.includes("# keep expression"));
  assert.ok(updated.endsWith(source.slice(source.indexOf("outputs:"))));
});
test("New root input collection does not rebuild unrelated YAML", () => {
  const original = "id: plain\nnamespace: example.project\ntasks: []\n";
  const updated = patchFlow(
    original,
    ["inputs"],
    [{ id: "hello", type: "STRING" }],
  );
  assert.ok(updated.startsWith(original));
  assert.equal(flowDocument(updated).error, "");
});
