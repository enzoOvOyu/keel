import test from "node:test";
import assert from "node:assert/strict";
import { buildInputDefinitions } from "../apps/web/src/features/flows/studioInputs.ts";
import {
  addFlowTask,
  flowDocument,
  patchFlow,
  renameFlowTask,
} from "../apps/web/src/features/flows/document.ts";
test("Inputs preserve extension fields and typed defaults; reject invalid or repeated names and wrong types", () => {
  const definitions = buildInputDefinitions([
    {
      entry: {
        id: "count",
        type: "INT",
        required: false,
        custom: { keep: true },
      },
      defaultText: "0",
    },
    { entry: { id: "enabled", type: "BOOLEAN" }, defaultText: "false" },
    { entry: { id: "targets", type: "ARRAY" }, defaultText: '["one","two"]' },
  ]);
  assert.equal(definitions[0].defaults, 0);
  assert.equal(definitions[1].defaults, false);
  assert.equal(definitions[2].itemType, "STRING");
  assert.deepEqual(definitions[0].custom, { keep: true });
  assert.throws(() =>
    buildInputDefinitions([
      { entry: { id: "a", type: "INT" }, defaultText: '"3"' },
    ]),
  );
  assert.throws(() =>
    buildInputDefinitions([
      { entry: { id: "a", type: "INT" }, defaultText: "1" },
      { entry: { id: "a", type: "STRING" }, defaultText: "" },
    ]),
  );
  const unsupported = {
    id: "custom",
    type: "CUSTOM",
    defaults: "kept",
    extension: true,
  };
  assert.deepEqual(
    buildInputDefinitions([{ entry: unsupported, defaultText: "ignored" }]),
    [unsupported],
  );
});
test("Native Loop, If, Parallel, Sequential and LoopUntil retain nested tasks, branch structure and unrelated source", () => {
  let source = "id: test\nnamespace: qa\ntasks: []\noutputs: [] # preserve\n";
  for (const name of ["Loop", "If", "Parallel", "Sequential", "LoopUntil"]) {
    source = addFlowTask(
      source,
      "io.kestra.plugin.core.flow." + name,
      name.toLowerCase(),
    );
    const parent = flowDocument(source).tasks.find(
      (t) => t.id === name.toLowerCase(),
    )!;
    source = addFlowTask(
      source,
      "io.kestra.plugin.core.log.Log",
      "child_" + name,
      [...parent.path, name === "If" ? "then" : "tasks"],
    );
  }
  const parsed = flowDocument(source);
  assert.equal(parsed.error, "");
  assert.equal(parsed.tasks.length, 10);
  assert.ok(source.endsWith("outputs: [] # preserve\n"));
  assert.deepEqual(parsed.doc.toJS().tasks[1].else, []);
  assert.equal(parsed.doc.toJS().tasks[4].condition, "{{ true }}");
});
test("Removing an optional task field deletes its YAML key without replacing false or unrelated extensions", () => {
  const source =
    "id: test\nnamespace: qa\ntasks:\n  - id: hello\n    type: io.kestra.plugin.core.log.Log\n    message: hello\n    optional: false\n    extension: keep\n";
  const next = patchFlow(source, ["tasks", 0, "optional"], undefined);
  const task = flowDocument(next).tasks[0].value;
  assert.ok(!("optional" in task));
  assert.equal(task.extension, "keep");
});
test("Task rename updates DAG and exact Pebble output references while preserving script literals and other task IDs", () => {
  const source = `id: qa\nnamespace: qa\ntasks:\n  - id: dag\n    type: io.kestra.plugin.core.flow.Dag\n    tasks:\n      - task:\n          id: first\n          type: io.kestra.plugin.core.log.Log\n          message: literal outputs.first\n      - task:\n          id: second\n          type: io.kestra.plugin.core.log.Log\n          message: "{{ outputs.first.value }} / {{ outputs['first'].value }} / {{ outputs.first_other.value }}"\n        dependsOn: [first]\noutputs:\n  - id: result\n    type: STRING\n    value: "{{ outputs.first.value }}"\n`;
  const task = flowDocument(source).tasks.find((t) => t.id === "first")!;
  const next = renameFlowTask(source, task, "renamed");
  const parsed = flowDocument(next).doc.toJS();
  assert.equal(parsed.tasks[0].tasks[0].task.id, "renamed");
  assert.equal(parsed.tasks[0].tasks[0].task.message, "literal outputs.first");
  assert.deepEqual(parsed.tasks[0].tasks[1].dependsOn, ["renamed"]);
  assert.match(
    parsed.tasks[0].tasks[1].task.message,
    /outputs\.renamed\.value/,
  );
  assert.match(parsed.tasks[0].tasks[1].task.message, /outputs\['renamed'\]/);
  assert.match(parsed.tasks[0].tasks[1].task.message, /outputs\.first_other/);
  assert.equal(parsed.outputs[0].value, "{{ outputs.renamed.value }}");
  assert.throws(() => renameFlowTask(source, task, "second"));
});
