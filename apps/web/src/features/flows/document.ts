import { parseDocument, isMap, isSeq, isNode, type Node } from "yaml";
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
  if (!parent.length) {
    // Root collections (tasks/inputs/labels) are patched as a single collection, preserving other root fields.
    const old = doc.getIn([path[0]], true);
    const nextDoc = parseDocument(rendered);
    const next = nextDoc.getIn([path[0]], true);
    if (isNode(old) && old.range && isNode(next) && next.range)
      return (
        source.slice(0, old.range[0]) +
        rendered.slice(next.range[0], next.range[1]) +
        source.slice(old.range[1])
      );
    if (path.length === 1 && !isNode(old)) {
      const isolated = parseDocument("");
      isolated.setIn(path, value);
      return source.trimEnd() + "\n" + isolated.toString({ lineWidth: 0 });
    }
    // Identity scalar updates are local too; malformed/unsupported YAML remains Code-only.
    if (isNode(old) && old.range && isNode(next) && next.range)
      return (
        source.slice(0, old.range[0]) +
        rendered.slice(next.range[0], next.range[1]) +
        source.slice(old.range[1])
      );
    throw new Error("This structure requires YAML mode");
  }
  const next = parseDocument(rendered).getIn(parent, true);
  if (!range || !isNode(next) || !next.range)
    throw new Error("This structure requires YAML mode");
  return (
    source.slice(0, range[0]) +
    rendered.slice(next.range[0], next.range[1]) +
    source.slice(range[1])
  );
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
      "io.kestra.plugin.core.flow.Parallel",
      "io.kestra.plugin.core.flow.Loop",
    ].includes(type)
  )
    task.tasks = [];
  if (type === "io.kestra.plugin.core.flow.Loop")
    task.values = '["first", "second"]';
  if (type === "io.kestra.plugin.core.flow.If")
    Object.assign(task, { condition: "{{ true }}", then: [] });
  if (isSeq(existing)) existing.add(doc.createNode(task));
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
