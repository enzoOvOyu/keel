import {
  parseDocument,
  isMap,
  isSeq,
  isNode,
  YAMLMap,
  visit as visitYaml,
  isScalar,
  type Node,
} from "yaml";
export type YAMLPath = (string | number)[];
export type FlowTask = {
  path: YAMLPath;
  id: string;
  type: string;
  value: Record<string, unknown>;
};
export function flowDocument(source: string) {
  const doc = parseDocument(source, { keepSourceTokens: true });
  const tasks: FlowTask[] = [];
  const visit = (node: unknown, path: YAMLPath) => {
    if (isMap(node)) {
      const id = node.get("id");
      const type = node.get("type");
      const task =
        typeof id === "string" &&
        typeof type === "string" &&
        type.startsWith("io.kestra.");
      if (task)
        tasks.push({
          path,
          id,
          type,
          value: node.toJSON() as Record<string, unknown>,
        });
      node.items.forEach((pair) => {
        const key = String(pair.key);
        if (
          !task ||
          [
            "tasks",
            "task",
            "then",
            "else",
            "errors",
            "finally",
            "branches",
            "cases",
          ].includes(key)
        )
          visit(pair.value, [...path, key]);
      });
    } else if (isSeq(node))
      node.items.forEach((item, i) => visit(item, [...path, i]));
  };
  let error = doc.errors.map((e) => e.message).join("\n");
  if (!error)
    try {
      for (const key of ["tasks", "errors", "finally"])
        visit(doc.getIn([key], true), [key]);
      doc.toJS();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    }
  return { doc, tasks, error };
}
// Only the changed AST subtree is spliced back. Unrelated source stays byte-for-byte intact.
export function patchFlow(
  source: string,
  path: YAMLPath,
  value: unknown,
): string {
  const { doc, error } = flowDocument(source);
  if (error) throw new Error(error);
  let parent = path.slice(0, -1);
  while (parent.length && !isNode(doc.getIn(parent, true)))
    parent = parent.slice(0, -1);
  const original = parent.length
    ? (doc.getIn(parent, true) as Node)
    : undefined;
  const range = original?.range;
  const edited = doc.clone();
  if (value === undefined) edited.deleteIn(path);
  else edited.setIn(path, value);
  const rendered = edited.toString({ lineWidth: 0 });
  const splice = (old: Node, next: Node) => {
    const range = old.range!;
    let replacement = rendered.slice(next.range![0], next.range![1]);
    const lineStart = source.lastIndexOf("\n", range[0] - 1) + 1;
    // A flow collection can share its key's line; its block replacement cannot.
    if (
      (isSeq(next) || isMap(next)) &&
      !next.flow &&
      /:\s*$/.test(source.slice(lineStart, range[0]))
    ) {
      const nextLineStart = rendered.lastIndexOf("\n", next.range![0] - 1) + 1;
      replacement =
        "\n" + rendered.slice(nextLineStart, next.range![0]) + replacement;
    }
    // Block collections include their final newline, flow collections do not.
    // Preserve that boundary when replacing the last task with an empty list.
    if (
      /\n$/.test(source.slice(range[0], range[1])) &&
      !replacement.endsWith("\n")
    )
      replacement += "\n";
    return source.slice(0, range[0]) + replacement + source.slice(range[1]);
  };
  if (!parent.length) {
    // Root collections (tasks/inputs/labels) are patched as a single collection, preserving other root fields.
    const old = doc.getIn([path[0]], true);
    const nextDoc = parseDocument(rendered);
    const next = nextDoc.getIn([path[0]], true);
    if (isNode(old) && old.range && isNode(next) && next.range)
      return splice(old, next);
    if (path.length === 1 && !isNode(old)) {
      const isolated = parseDocument("");
      isolated.setIn(path, value);
      return source.trimEnd() + "\n" + isolated.toString({ lineWidth: 0 });
    }
    throw new Error("This structure requires YAML mode");
  }
  const next = parseDocument(rendered).getIn(parent, true);
  if (!range || !isNode(next) || !next.range)
    throw new Error("This structure requires YAML mode");
  return splice(original!, next);
}
export function addFlowTask(
  source: string,
  type: string,
  id: string,
  parent: YAMLPath = ["tasks"],
) {
  const { doc } = flowDocument(source);
  const old = doc.clone().getIn(parent, true);
  const existing = isSeq(old) ? old : doc.createNode([]);
  const task: Record<string, unknown> = { id, type };
  if (type === "io.kestra.plugin.scripts.shell.Commands")
    Object.assign(task, {
      containerImage: "keel-flows-ssh-anchor:stage1",
      taskRunner: {
        type: "io.kestra.plugin.scripts.runner.docker.Docker",
        pullPolicy: "NEVER",
      },
      commands: ['echo "Hello from Keel"'],
    });
  if (
    [
      "io.kestra.plugin.scripts.python.Script",
      "io.kestra.plugin.scripts.shell.Script",
    ].includes(type)
  )
    Object.assign(task, {
      containerImage: "keel-flows-ssh-anchor:stage1",
      taskRunner: {
        type: "io.kestra.plugin.scripts.runner.docker.Docker",
        pullPolicy: "NEVER",
      },
      script:
        type === "io.kestra.plugin.scripts.python.Script"
          ? 'print("Hello from Keel")\n'
          : 'echo "Hello from Keel"\n',
    });
  if (
    [
      "io.kestra.plugin.core.flow.Sequential",
      "io.kestra.plugin.core.flow.Dag",
      "io.kestra.plugin.core.flow.Parallel",
      "io.kestra.plugin.core.flow.Loop",
      "io.kestra.plugin.core.flow.LoopUntil",
    ].includes(type)
  )
    task.tasks = [];
  if (type === "io.kestra.plugin.core.flow.Loop")
    task.values = '["first", "second"]';
  if (type === "io.kestra.plugin.core.flow.LoopUntil")
    task.condition = "{{ true }}";
  if (type === "io.kestra.plugin.core.flow.If")
    Object.assign(task, { condition: "{{ true }}", then: [] });
  if (type === "io.kestra.plugin.core.flow.If") task.else = [];
  if (type === "io.kestra.plugin.core.log.Log")
    task.message = "Hello from Keel";
  const owner = doc.getIn([...parent.slice(0, -1), "type"]);
  if (isSeq(existing)) existing.flow = false;
  if (isSeq(existing))
    existing.add(
      doc.createNode(
        owner === "io.kestra.plugin.core.flow.Dag" ? { task } : task,
      ),
    );
  return patchFlow(source, parent, existing);
}
export const taskKey = (p: YAMLPath) => JSON.stringify(p);
export const freshFlow = (namespace: string) =>
  `id: untitled_flow\nnamespace: ${namespace}\ndescription: ""\ntasks:\n  - id: script\n    type: io.kestra.plugin.scripts.shell.Commands\n    containerImage: keel-flows-ssh-anchor:stage1\n    taskRunner:\n      type: io.kestra.plugin.scripts.runner.docker.Docker\n      pullPolicy: NEVER\n    commands:\n      - echo "Hello from Keel"\n`;

export function flowLabels(value: unknown): { key: string; value: string }[] {
  if (Array.isArray(value)) return value;
  if (value && typeof value === "object")
    return Object.entries(value).map(([key, value]) => ({
      key,
      value: String(value),
    }));
  return [];
}

export function scriptField(type?: string): "commands" | "script" | undefined {
  if (type === "io.kestra.plugin.scripts.shell.Commands") return "commands";
  if (
    type === "io.kestra.plugin.scripts.shell.Script" ||
    type === "io.kestra.plugin.scripts.python.Script"
  )
    return "script";
  return undefined;
}
export function scriptLanguage(type?: string): "shell" | "python" {
  return type === "io.kestra.plugin.scripts.python.Script" ? "python" : "shell";
}

// Dag stores wrappers ({task, dependsOn}), unlike Sequential/Parallel task arrays.
export function taskEntryPath(task: FlowTask): YAMLPath {
  return task.path.at(-1) === "task" && typeof task.path.at(-2) === "number"
    ? task.path.slice(0, -1)
    : task.path;
}
export function dagForTask(source: string, id: string) {
  const parsed = flowDocument(source);
  const task = parsed.tasks.find((t) => t.id === id);
  if (!task || task.path.at(-1) !== "task") return undefined;
  const path = task.path.slice(0, -3);
  const parent = parsed.tasks.find((t) => taskKey(t.path) === taskKey(path));
  return parent?.type === "io.kestra.plugin.core.flow.Dag" ? parent : undefined;
}
export function setTaskDependency(
  source: string,
  from: string,
  to: string,
  remove = false,
): string {
  const parsed = flowDocument(source);
  const parent = dagForTask(source, from);
  if (!parent || parent.id !== dagForTask(source, to)?.id)
    throw new Error("DAG_SAME_CONTAINER_REQUIRED");
  if (from === to) throw new Error("DAG_CYCLE");
  const path = [...parent.path, "tasks"];
  const seq = parsed.doc.clone().getIn(path, true);
  if (!isSeq(seq)) throw new Error("DAG_SAME_CONTAINER_REQUIRED");
  const target = seq.items.find(
    (item) => isMap(item) && item.getIn(["task", "id"]) === to,
  );
  if (!isMap(target)) throw new Error("DAG_TASK_NOT_FOUND");
  const dependencies = target.get("dependsOn");
  const values = isSeq(dependencies) ? (dependencies.toJSON() as string[]) : [];
  const next = remove
    ? values.filter((id) => id !== from)
    : [...new Set([...values, from])];
  if (next.length) target.set("dependsOn", parsed.doc.createNode(next));
  else target.delete("dependsOn");
  const parents = new Map<string, string[]>();
  for (const item of seq.items)
    if (isMap(item))
      parents.set(
        String(item.getIn(["task", "id"])),
        (item.get("dependsOn") as { toJSON?: () => string[] })?.toJSON?.() ||
          [],
      );
  const visiting = new Set<string>(),
    done = new Set<string>();
  const visit = (id: string) => {
    if (visiting.has(id)) throw new Error("DAG_CYCLE");
    if (done.has(id)) return;
    visiting.add(id);
    for (const parent of parents.get(id) || []) visit(parent);
    visiting.delete(id);
    done.add(id);
  };
  for (const id of parents.keys()) visit(id);
  return patchFlow(source, path, seq);
}

export function removeFlowTask(source: string, task: FlowTask): string {
  const parsed = flowDocument(source);
  const entry = taskEntryPath(task),
    path = entry.slice(0, -1),
    index = entry.at(-1);
  if (typeof index !== "number") throw new Error("TASK_COLLECTION_REQUIRED");
  const seq = parsed.doc.clone().getIn(path, true);
  if (!isSeq(seq)) throw new Error("TASK_COLLECTION_REQUIRED");
  seq.items.splice(index, 1);
  if (dagForTask(source, task.id))
    for (const item of seq.items)
      if (isMap(item)) {
        const deps = item.get("dependsOn");
        if (isSeq(deps)) {
          const rest = (deps.toJSON() as string[]).filter(
            (id) => id !== task.id,
          );
          if (rest.length) item.set("dependsOn", parsed.doc.createNode(rest));
          else item.delete("dependsOn");
        }
      }
  return patchFlow(source, path, seq);
}

// Explicit conversion preserves the old top-level sequence as Dag dependencies.
export function wrapScriptsInDag(source: string): string {
  const parsed = flowDocument(source),
    root = parsed.doc.getIn(["tasks"], true);
  if (!isSeq(root) || !root.items.length)
    throw new Error("TASK_COLLECTION_REQUIRED");
  let id = "script_graph";
  while (parsed.tasks.some((t) => t.id === id)) id += "_group";
  const group = parsed.doc.createNode({
    id,
    type: "io.kestra.plugin.core.flow.Dag",
    tasks: [] as unknown[],
  });
  if (!isMap(group)) throw new Error("TASK_COLLECTION_REQUIRED");
  const tasks = group.get("tasks");
  if (!isSeq(tasks)) throw new Error("TASK_COLLECTION_REQUIRED");
  let previous: string | undefined;
  for (const item of root.items) {
    if (!isMap(item)) throw new Error("TASK_COLLECTION_REQUIRED");
    const wrapper = new YAMLMap();
    if (!isMap(wrapper)) throw new Error("TASK_COLLECTION_REQUIRED");
    wrapper.set("task", item.clone());
    if (previous) wrapper.set("dependsOn", parsed.doc.createNode([previous]));
    tasks.add(wrapper);
    previous = String(item.get("id"));
  }
  const seq = parsed.doc.createNode([] as unknown[]);
  if (!isSeq(seq)) throw new Error("TASK_COLLECTION_REQUIRED");
  seq.add(group);
  return patchFlow(source, ["tasks"], seq);
}

// Rename known task references atomically; arbitrary script text outside Pebble expressions is untouched.
export function renameFlowTask(source: string, task: FlowTask, nextId: string) {
  const parsed = flowDocument(source);
  if (
    !/^[a-zA-Z0-9_-]+$/.test(nextId) ||
    parsed.tasks.some(
      (t) => t.id === nextId && taskKey(t.path) !== taskKey(task.path),
    )
  )
    throw new Error("TASK_ID_INVALID_OR_DUPLICATE");
  if (nextId === task.id) return source;
  const doc = parsed.doc.clone();
  doc.setIn([...task.path, "id"], nextId);
  const escaped = task.id.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const dot = new RegExp("\\boutputs\\." + escaped + "(?=[.\\[\\s}|]|$)", "g");
  const bracket = new RegExp("\\boutputs\\[([\"'])" + escaped + "\\1\\]", "g");
  visitYaml(doc, (_key, node, path) => {
    if (!isScalar(node) || typeof node.value !== "string") return;
    const inDependency = path.some(
      (p) =>
        isMap(p) &&
        isSeq(p.get("dependsOn")) &&
        (p.get("dependsOn") as { items: unknown[] }).items.includes(node),
    );
    if (inDependency && node.value === task.id) node.value = nextId;
    else
      node.value = node.value.replace(/{{[\s\S]*?}}|{%[\s\S]*?%}/g, (expr) =>
        expr
          .replace(dot, "outputs." + nextId)
          .replace(
            bracket,
            (_match, quote: string) =>
              "outputs[" + quote + nextId + quote + "]",
          ),
      );
  });
  let next = source;
  for (const pair of doc.contents && isMap(doc.contents)
    ? doc.contents.items
    : []) {
    const key = String(pair.key);
    const old = parsed.doc.getIn([key], true),
      value = doc.getIn([key], true);
    if (
      JSON.stringify(isNode(old) ? old.toJSON() : old) !==
      JSON.stringify(isNode(value) ? value.toJSON() : value)
    )
      next = patchFlow(next, [key], value);
  }
  return next;
}
