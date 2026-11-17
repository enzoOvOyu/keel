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

test("Script fields distinguish Shell Commands, Shell Script and Python; unsupported languages stay code-only", async () => {
  const { scriptField, scriptLanguage } =
    await import("../apps/web/src/features/flows/document.ts");
  assert.equal(
    scriptField("io.kestra.plugin.scripts.shell.Commands"),
    "commands",
  );
  assert.equal(scriptField("io.kestra.plugin.scripts.shell.Script"), "script");
  assert.equal(
    scriptLanguage("io.kestra.plugin.scripts.shell.Script"),
    "shell",
  );
  assert.equal(scriptField("io.kestra.plugin.scripts.python.Script"), "script");
  assert.equal(
    scriptLanguage("io.kestra.plugin.scripts.python.Script"),
    "python",
  );
  assert.equal(scriptField("io.kestra.plugin.scripts.bun.Script"), undefined);
  const next = addFlowTask(
    "id: shell\nnamespace: test\ntasks: []\n",
    "io.kestra.plugin.scripts.shell.Script",
    "shell",
  );
  const doc = flowDocument(next).doc;
  assert.equal(doc.getIn(["tasks", 0, "script"]), 'echo "Hello from Keel"\n');
  assert.equal(doc.getIn(["tasks", 0, "commands"]), undefined);
});

test("Binary content is never decoded into replacement text; original download bytes are retained", async () => {
  const { decodeFile } =
    await import("../apps/web/src/features/flows/file-data.ts");
  const bytes = new Uint8Array([
    0x50, 0x4b, 0x03, 0x04, 0xff, 0x00, 0x80, 0x41,
  ]);
  const blob = new Blob([bytes]);
  assert.equal(await decodeFile(blob, "driver.zip"), null);
  assert.equal(await decodeFile(blob, "unknown.data"), null);
  assert.deepEqual(new Uint8Array(await blob.arrayBuffer()), bytes);
  const script = new Blob(['echo "你好"\r\n']);
  assert.equal(await decodeFile(script, "check.sh"), 'echo "你好"\r\n');
  assert.deepEqual(
    new Uint8Array(await script.arrayBuffer()),
    new TextEncoder().encode('echo "你好"\r\n'),
  );
});

test("Removing the last task preserves the following root collection boundary", () => {
  const original =
    "id: example\nnamespace: example.project\ntasks:\n  - id: hello\n    type: io.kestra.plugin.core.log.Log\n    message: hi\ninputs: []\noutputs: []\n";
  const updated = patchFlow(original, ["tasks"], []);
  const parsed = flowDocument(updated);
  assert.equal(parsed.error, "");
  assert.equal(parsed.tasks.length, 0);
  assert.deepEqual(parsed.doc.toJS().inputs, []);
  assert.ok(updated.endsWith("inputs: []\noutputs: []\n"));
  const next = addFlowTask(
    updated,
    "io.kestra.plugin.core.log.Log",
    "replacement",
  );
  assert.equal(flowDocument(next).error, "");
  assert.equal(flowDocument(next).tasks[0].id, "replacement");
});

test("Clearing a nested branch preserves its sibling and root fields", () => {
  const original =
    'id: branches\nnamespace: example.project\ntasks:\n  - id: condition\n    type: io.kestra.plugin.core.flow.If\n    condition: "{{ true }}"\n    then:\n      - id: hello\n        type: io.kestra.plugin.core.log.Log\n        message: hi\n    else: []\ninputs: []\n';
  const updated = patchFlow(original, ["tasks", 0, "then"], []);
  const parsed = flowDocument(updated);
  assert.equal(parsed.error, "");
  assert.deepEqual(parsed.doc.toJS().tasks[0].then, []);
  assert.deepEqual(parsed.doc.toJS().tasks[0].else, []);
  assert.ok(updated.endsWith("inputs: []\n"));
});

test("Dag tasks are wrapped, dependencies reject cycles and removal cleans references", async () => {
  const { setTaskDependency, removeFlowTask } =
    await import("../apps/web/src/features/flows/document.ts");
  let s = addFlowTask(
    "id: dag_test\nnamespace: test\ntasks: []\ninputs: []\n",
    "io.kestra.plugin.core.flow.Dag",
    "pipeline",
  );
  for (const id of ["first", "second", "third"])
    s = addFlowTask(s, "io.kestra.plugin.core.log.Log", id, [
      "tasks",
      0,
      "tasks",
    ]);
  assert.equal(flowDocument(s).error, "");
  assert.deepEqual(
    flowDocument(s).tasks.map((t) => t.id),
    ["pipeline", "first", "second", "third"],
  );
  s = setTaskDependency(s, "first", "second");
  s = setTaskDependency(s, "second", "third");
  assert.deepEqual(flowDocument(s).doc.toJS().tasks[0].tasks[1].dependsOn, [
    "first",
  ]);
  assert.throws(() => setTaskDependency(s, "third", "first"), /DAG_CYCLE/);
  assert.throws(
    () => setTaskDependency(s, "first", "pipeline"),
    /DAG_SAME_CONTAINER_REQUIRED/,
  );
  assert.equal(setTaskDependency(s, "first", "second"), s);
  s = setTaskDependency(s, "first", "second", true);
  assert.equal(
    flowDocument(s).doc.toJS().tasks[0].tasks[1].dependsOn,
    undefined,
  );
  s = removeFlowTask(
    s,
    flowDocument(s).tasks.find((t) => t.id === "second")!,
  );
  assert.deepEqual(
    flowDocument(s).tasks.map((t) => t.id),
    ["pipeline", "first", "third"],
  );
  assert.equal(
    flowDocument(s).doc.toJS().tasks[0].tasks[1].dependsOn,
    undefined,
  );
  assert.ok(s.endsWith("inputs: []\n"));
});

test("Enabling script dependencies preserves script bodies, existing order and root metadata", async () => {
  const { wrapScriptsInDag, removeFlowTask } =
    await import("../apps/web/src/features/flows/document.ts");
  const original =
    'id: example\nnamespace: example.project\ntasks:\n  - id: shell\n    type: io.kestra.plugin.scripts.shell.Commands\n    commands:\n      - echo first\n  - id: python\n    type: io.kestra.plugin.scripts.python.Script\n    script: |\n      print("second")\ninputs: []\nlabels:\n  source: preserved\n';
  const next = wrapScriptsInDag(original),
    parsed = flowDocument(next);
  assert.equal(parsed.error, "");
  assert.equal(
    parsed.doc.toJS().tasks[0].type,
    "io.kestra.plugin.core.flow.Dag",
  );
  assert.deepEqual(parsed.doc.toJS().tasks[0].tasks[1].dependsOn, ["shell"]);
  assert.equal(
    parsed.tasks.find((t) => t.id === "python")!.value.script,
    'print("second")\n',
  );
  assert.ok(next.endsWith(original.slice(original.indexOf("inputs:"))));
  const empty = removeFlowTask(next, parsed.tasks[0]);
  assert.equal(flowDocument(empty).error, "");
  assert.deepEqual(flowDocument(empty).doc.toJS().inputs, []);
});
