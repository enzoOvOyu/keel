import { FlowErrorNotice as ErrorNotice } from "./Notice";
import { useEffect, useRef, useState } from "react";
import { useQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  Code2,
  GitBranch,
  Terminal,
  Play,
  Check,
  Save,
  History,
  Sparkles,
  Plus,
  ChevronUp,
  ChevronDown,
  Trash2,
  FileCode2,
  Layers,
  ArrowLeft,
  RefreshCw,
} from "lucide-react";
import { api, unwrap, APIError } from "@keel/api-client/index";
import { Link, projectFromURL, useNavigate, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Textarea } from "@keel/ui/components/textarea";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import {
  Select,
  SelectContent,
  SelectTrigger,
  SelectValue,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
  DialogDescription,
} from "@keel/ui/components/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@keel/ui/components/dropdown-menu";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Field } from "../admin/common";
import { useSession } from "../auth/session";
import { CodeEditor, CodeDiff } from "./CodeEditor";
import { FlowCanvas } from "./FlowCanvas";
import {
  flowDocument,
  flowLabels,
  patchFlow,
  addFlowTask,
  freshFlow,
  taskKey,
  type YAMLPath,
  type FlowTask,
} from "./document";
import {
  WBHeader,
  RunDialog,
  type WorkbenchProps,
  type SourceDocument,
} from "./Workbench";
import { FileRevisionPicker, type SelectedFile } from "./Library";
import { isSeq } from "yaml";
import type { components } from "@keel/api-client/schema";
type Validation = components["schemas"]["WorkbenchValidation"];
const knownTaskTypes = [
  "io.kestra.plugin.scripts.shell.Commands",
  "io.kestra.plugin.scripts.python.Script",
  "io.kestra.plugin.core.flow.Sequential",
  "io.kestra.plugin.core.flow.Parallel",
  "io.kestra.plugin.core.flow.If",
  "io.kestra.plugin.core.flow.ForEach",
  "io.kestra.plugin.core.flow.Subflow",
  "io.kestra.plugin.core.log.Log",
];
export function Studio({ id, context, can }: WorkbenchProps & { id: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const project = projectFromURL()!;
  const { session } = useSession();
  const [params, setParams] = useSearchParams();
  const creating = id === "new";
  const editable = can("flows.manage");
  const [source, setSource] = useState("");
  const [base, setBase] = useState<SourceDocument>();
  const [selected, setSelected] = useState(params.get("task") || "");
  const [mode, setMode] = useState(params.get("mode") || "script");
  const [right, setRight] = useState<"config" | "ai">(
    params.has("fix_execution_id") ? "ai" : "config",
  );
  const [validation, setValidation] = useState<Validation>();
  const [error, setError] = useState<unknown>();
  const [review, setReview] = useState(false);
  const [running, setRunning] = useState(false);
  const [history, setHistory] = useState(false);
  const [historical, setHistorical] = useState<SourceDocument>();
  const [conflict, setConflict] = useState<SourceDocument>();
  const [filePicker, setFilePicker] = useState(false);
  const [pluginsOpen, setPluginsOpen] = useState(false);
  const [pluginSearch, setPluginSearch] = useState("");
  const [pluginCursor, setPluginCursor] = useState<string>();
  const initialized = useRef(false);
  const draftKey = ["flows-draft", session?.user.user_id, project, id].join(
    ":",
  );
  const original = useQuery({
    queryKey: ["flows-wb", project, "source", id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/flows/{flow_id}/source", {
          signal,
          params: {
            header: { "X-Project-ID": project, "X-CSRF-Token": "" },
            path: { flow_id: id },
          },
        }),
      ),
    enabled: !creating,
    refetchOnWindowFocus: false,
  });
  useEffect(() => {
    if (initialized.current || (!creating && !original.data)) return;
    initialized.current = true;
    let server = original.data;
    let initial = server?.source || freshFlow(context.namespace);
    if (creating) {
      const template = sessionStorage.getItem("flows-template:" + project);
      if (template) {
        initial = template;
        sessionStorage.removeItem("flows-template:" + project);
      }
    }
    try {
      const stored = JSON.parse(sessionStorage.getItem(draftKey) || "null");
      if (stored?.source) {
        initial = stored.source;
        server = stored.base || server;
      }
    } catch {
      /* Browser storage may be cleared independently of the project. */
    }
    setBase(server);
    setSource(initial);
    const tasks = flowDocument(initial).tasks;
    setSelected(
      (current) =>
        current ||
        taskKey(
          tasks.find((t) => t.id === params.get("task_id"))?.path ||
            tasks[0]?.path ||
            [],
        ),
    );
    if (!params.get("mode"))
      setMode(
        tasks.length > 1
          ? "canvas"
          : tasks[0]?.type.includes("scripts.")
            ? "script"
            : "canvas",
      );
  }, [creating, original.data, context.namespace, draftKey, project, params]);
  const dirty = source !== (base?.source || "");
  useEffect(() => {
    if (!initialized.current || !source) return;
    if (dirty)
      sessionStorage.setItem(draftKey, JSON.stringify({ source, base }));
    else sessionStorage.removeItem(draftKey);
    const prevent = (event: BeforeUnloadEvent) => {
      if (dirty) {
        event.preventDefault();
        event.returnValue = "";
      }
    };
    window.addEventListener("beforeunload", prevent);
    return () => {
      window.removeEventListener("beforeunload", prevent);
    };
  }, [source, base, dirty, draftKey]);
  const parsed = flowDocument(source);
  const task = parsed.tasks.find((v) => taskKey(v.path) === selected);
  const root = parsed.error ? {} : parsed.doc.toJS() || {};
  const scriptProperty =
    task?.type === "io.kestra.plugin.scripts.python.Script"
      ? "script"
      : "commands";
  const script = task
    ? scriptProperty === "commands"
      ? Array.isArray(task.value.commands)
        ? task.value.commands.join("\n")
        : String(task.value.commands || "")
      : String(task.value.script || "")
    : "";
  const change = (next: string) => {
    setSource(next);
    setValidation(undefined);
    setError(undefined);
  };
  const patch = (path: YAMLPath, value: unknown) => {
    try {
      change(patchFlow(source, path, value));
    } catch (e) {
      setError(e);
    }
  };
  const select = (value: FlowTask) => {
    setSelected(taskKey(value.path));
    setParams(
      (p) => {
        p.set("task", taskKey(value.path));
        return p;
      },
      { replace: true },
    );
  };
  const [graphSource, setGraphSource] = useState("");
  useEffect(() => {
    if (mode !== "canvas") return;
    const timer = setTimeout(() => setGraphSource(source), 350);
    return () => clearTimeout(timer);
  }, [mode, source]);
  const graph = useQuery({
    queryKey: ["flows-wb", project, "draft-graph", graphSource],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST("/flows/workbench/graph", {
          signal,
          params: { header: { "X-Project-ID": project, "X-CSRF-Token": "" } },
          body: { source: graphSource },
        }),
      ),
    enabled: !!graphSource && !parsed.error && mode === "canvas",
    retry: false,
    refetchOnWindowFocus: false,
  });
  const plugin = useQuery({
    queryKey: ["flows-wb", project, "plugin", task?.type],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/plugins/{plugin_type}", {
          signal,
          params: {
            header: { "X-Project-ID": project, "X-CSRF-Token": "" },
            path: { plugin_type: task!.type },
          },
        }),
      ),
    enabled: !!task,
    staleTime: 300000,
    retry: false,
  });
  const validate = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/flows/workbench/validate", {
          params: { header: { "X-Project-ID": project, "X-CSRF-Token": "" } },
          body: { source },
        }),
      ),
    onSuccess: (v) => {
      setValidation(v);
      if (v.valid) toast.success(t("wb.valid"));
    },
    onError: setError,
  });
  const save = useMutation({
    mutationFn: async () => {
      if (creating)
        return unwrap(
          await api.POST("/flows/workbench/flows", {
            params: {
              header: {
                "X-Project-ID": project,
                "X-CSRF-Token": "",
                "Idempotency-Key": crypto.randomUUID(),
              },
            },
            body: { source },
          }),
        );
      return unwrap(
        await api.PUT("/flows/workbench/flows/{flow_id}", {
          params: {
            header: {
              "X-Project-ID": project,
              "X-CSRF-Token": "",
              "If-Match": base!.etag,
            },
            path: { flow_id: id },
          },
          body: { source },
        }),
      );
    },
    onSuccess: (v) => {
      sessionStorage.removeItem(draftKey);
      setBase(v);
      setSource(v.source);
      setReview(false);
      toast.success(t("wb.savedToast") + " · r" + v.revision);
      if (creating)
        navigate("/flows/studio/" + encodeURIComponent(v.flow_id), {
          replace: true,
        });
      else void original.refetch();
    },
    onError: async (e) => {
      setReview(false);
      setError(e);
      if (!creating && e instanceof APIError && e.status === 409) {
        const current = unwrap(
          await api.GET("/flows/workbench/flows/{flow_id}/source", {
            params: {
              header: { "X-Project-ID": project },
              path: { flow_id: id },
            },
          }),
        );
        setConflict(current);
      }
    },
  });
  const installedPlugins = useQuery({
    queryKey: ["flows-wb", project, "task-picker", pluginSearch, pluginCursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/plugins", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: {
              kind: "task",
              q: pluginSearch,
              limit: 30,
              cursor: pluginCursor,
            },
          },
        }),
      ),
    enabled: pluginsOpen,
    staleTime: 300000,
  });
  const dependencies = useQuery({
    queryKey: ["flows-wb", project, "dependencies", id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/flows/{flow_id}/dependencies", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { flow_id: id },
          },
        }),
      ),
    enabled: history && !creating,
  });
  const revisions = useQuery({
    queryKey: ["flows-wb", project, "revisions", id, base?.revision],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/flows/{flow_id}/revisions", {
          signal,
          params: {
            header: { "X-Project-ID": project, "X-CSRF-Token": "" },
            path: { flow_id: id },
            query: { limit: 200 },
          },
        }),
      ),
    enabled: history && !creating,
  });
  const inspectRevision = useMutation({
    mutationFn: async (revision: number) =>
      unwrap(
        await api.GET("/flows/workbench/flows/{flow_id}/source", {
          params: {
            header: { "X-Project-ID": project, "X-CSRF-Token": "" },
            path: { flow_id: id },
            query: { revision },
          },
        }),
      ),
    onSuccess: setHistorical,
  });
  const remove = useMutation({
    mutationFn: async () => {
      const r = await api.DELETE("/flows/workbench/flows/{flow_id}", {
        params: {
          header: {
            "X-Project-ID": project,
            "X-CSRF-Token": "",
            "If-Match": base!.etag,
          },
          path: { flow_id: id },
        },
      });
      if (r.error) unwrap(r);
    },
    onSuccess: () => {
      sessionStorage.removeItem(draftKey);
      navigate("/flows/studio");
    },
    onError: setError,
  });
  const add = (type: string, parent?: YAMLPath) => {
    try {
      const name =
        type
          .split(".")
          .pop()!
          .toLowerCase()
          .replace(/[^a-z0-9_]/g, "_") +
        "_" +
        (parsed.tasks.length + 1);
      change(addFlowTask(source, type, name, parent));
    } catch (e) {
      setError(e);
    }
  };
  const reorder = (step: number | undefined) => {
    if (!task) return;
    const parent = task.path.slice(0, -1),
      index = Number(task.path.at(-1));
    const seq = flowDocument(source).doc.clone().getIn(parent, true);
    if (!isSeq(seq)) return;
    if (step === undefined) {
      seq.items.splice(index, 1);
      setSelected("");
    } else {
      const target = index + step;
      if (target < 0 || target >= seq.items.length) return;
      [seq.items[index], seq.items[target]] = [
        seq.items[target],
        seq.items[index],
      ];
      setSelected(taskKey([...parent, target]));
    }
    patch(parent, seq);
  };
  const bindFile = (file: SelectedFile) => {
    if (!task) return;
    try {
      const input = "script_" + task.id;
      let next = source;
      const existingInputs = flowDocument(next).doc.toJS()?.inputs || [];
      if (!existingInputs.some((v: { id: string }) => v.id === input))
        next = patchFlow(
          next,
          ["inputs"],
          [...existingInputs, { id: input, type: "FILE" }],
        );
      const labels = flowLabels(flowDocument(next).doc.toJS()?.labels);
      next = patchFlow(
        next,
        ["labels"],
        [
          ...labels.filter((v) => v.key !== "keel.script." + input),
          { key: "keel.script." + input, value: file.file_ref },
        ],
      );
      next = patchFlow(next, [...task.path, "inputFiles"], {
        ...((task.value.inputFiles as Record<string, unknown>) || {}),
        [file.path.split("/").pop()!]: `{{ inputs['${input}'] }}`,
      });
      if (scriptProperty === "commands")
        next = patchFlow(
          next,
          [...task.path, "commands"],
          [
            `${file.path.endsWith(".py") ? "python3" : "bash"} ${JSON.stringify(file.path.split("/").pop())}`,
          ],
        );
      else
        next = patchFlow(
          next,
          [...task.path, "script"],
          `exec(open(${JSON.stringify(file.path.split("/").pop())}).read())`,
        );
      change(next);
    } catch (e) {
      setError(e);
    }
  };
  if ((original.isPending && !creating) || !source)
    return original.error ? (
      <ErrorNotice error={original.error} />
    ) : (
      <Skeleton className="h-[70vh]" />
    );
  return (
    <>
      <WBHeader title={String(root.id || t("wb.create"))} back="/flows/studio">
        <Badge variant="outline">
          {base?.revision ? "r" + base.revision : t("wb.create")}
        </Badge>
        <span
          className={
            "text-xs " + (dirty ? "text-warning" : "text-muted-foreground")
          }
        >
          {t(dirty ? "wb.unsaved" : "wb.saved")}
        </span>
        <Button
          variant="outline"
          size="sm"
          onClick={() => validate.mutate()}
          disabled={validate.isPending || !!parsed.error}
        >
          {validate.isPending ? (
            <RefreshCw className="size-4 animate-spin" />
          ) : (
            <Check className="size-4" />
          )}
          {t("wb.validate")}
        </Button>
        {!creating && (
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("wb.history")}
            onClick={() => setHistory(true)}
          >
            <History className="size-4" />
          </Button>
        )}
        <Button
          variant="outline"
          size="sm"
          disabled={!base?.revision || !can("autojobs.execution.launch")}
          title={!base?.revision ? t("wb.saveFirst") : undefined}
          onClick={() => setRunning(true)}
        >
          <Play className="size-4" />
          {t("wb.run")}
        </Button>
        {editable && (
          <Button
            size="sm"
            onClick={() => setReview(true)}
            disabled={!dirty || !!parsed.error || save.isPending}
          >
            <Save className="size-4" />
            {t("wb.save")}
          </Button>
        )}
      </WBHeader>
      <ErrorNotice error={error} />
      <div className="flex min-h-[650px] h-[calc(100dvh-220px)] overflow-hidden rounded-xl border bg-surface shadow-sm">
        <aside className="flex w-[210px] shrink-0 flex-col border-r bg-muted/20 max-lg:w-[170px]">
          <div className="flex h-12 items-center justify-between border-b px-3">
            <span className="text-xs font-semibold">{t("wb.tasks")}</span>
            {editable && (
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button
                    size="icon"
                    variant="ghost"
                    className="size-7"
                    aria-label={t("wb.add")}
                  >
                    <Plus className="size-4" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent>
                  {knownTaskTypes.map((type) => (
                    <DropdownMenuItem key={type} onClick={() => add(type)}>
                      {type.split(".").pop()}
                    </DropdownMenuItem>
                  ))}
                  <DropdownMenuItem onClick={() => setPluginsOpen(true)}>
                    {t("wb.plugins")}…
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            )}
          </div>
          <div className="flex-1 overflow-y-auto p-2">
            {parsed.tasks.map((item) => (
              <button
                key={taskKey(item.path)}
                onClick={() => select(item)}
                aria-current={
                  selected === taskKey(item.path) ? "true" : undefined
                }
                className={
                  "mb-1 flex w-full items-start gap-2 rounded-md px-3 py-2 text-left transition-colors " +
                  (selected === taskKey(item.path)
                    ? "bg-primary/10 text-primary"
                    : "hover:bg-muted")
                }
                style={{
                  paddingLeft: 12 + Math.min(item.path.length - 2, 6) * 8,
                }}
              >
                {item.type.includes("scripts.") ? (
                  <Terminal className="mt-0.5 size-4 shrink-0" />
                ) : (
                  <GitBranch className="mt-0.5 size-4 shrink-0" />
                )}
                <span className="min-w-0">
                  <span className="block truncate text-sm font-medium">
                    {item.id}
                  </span>
                  <span className="block truncate text-xs text-muted-foreground">
                    {item.type.split(".").pop()}
                  </span>
                </span>
              </button>
            ))}
          </div>
          <div className="border-t px-3 py-3 text-xs text-muted-foreground">
            <span className="flex items-center gap-1.5">
              <Layers className="size-3" />
              {parsed.tasks.length} {t("wb.tasks")}
            </span>
            <span className="mt-1 block truncate" title={context.namespace}>
              {context.namespace}
            </span>
          </div>
        </aside>
        <main className="flex min-w-0 flex-1 flex-col">
          <div className="flex h-12 shrink-0 items-center justify-between gap-2 border-b px-3">
            <Tabs
              value={mode}
              onValueChange={(v) => {
                setMode(v);
                setParams(
                  (p) => {
                    p.set("mode", v);
                    return p;
                  },
                  { replace: true },
                );
              }}
            >
              <TabsList className="h-8 bg-muted/60">
                <TabsTrigger className="text-xs" value="script">
                  <Terminal className="size-3.5" />
                  {t("wb.script")}
                </TabsTrigger>
                <TabsTrigger className="text-xs" value="canvas">
                  <GitBranch className="size-3.5" />
                  {t("wb.canvas")}
                </TabsTrigger>
                <TabsTrigger className="text-xs" value="yaml">
                  <Code2 className="size-3.5" />
                  {t("wb.yaml")}
                </TabsTrigger>
              </TabsList>
            </Tabs>
            <Button
              size="sm"
              variant={right === "ai" ? "secondary" : "ghost"}
              aria-pressed={right === "ai"}
              onClick={() => setRight(right === "ai" ? "config" : "ai")}
            >
              <Sparkles className="size-4 text-primary" />
              <span className="max-xl:hidden">{t("wb.copilot")}</span>
            </Button>
          </div>
          <div className="min-h-0 flex-1">
            {mode === "yaml" ? (
              <CodeEditor
                language="yaml"
                path={`keel://${project}/flows/${encodeURIComponent(id)}/source.yaml`}
                onSave={() => {
                  if (editable && dirty) setReview(true);
                }}
                value={source}
                options={{ readOnly: !editable }}
                onChange={(v) => change(v || "")}
              />
            ) : mode === "canvas" ? (
              <>
                <ErrorNotice error={graph.error} />
                <FlowCanvas
                  graph={graph.data}
                  selected={task?.id}
                  onSelect={(id) => {
                    const selected = parsed.tasks.find((v) => v.id === id);
                    if (selected) select(selected);
                  }}
                />
              </>
            ) : task?.type.includes("scripts.") ? (
              <div className="flex h-full flex-col">
                <div className="flex h-10 items-center justify-between border-b bg-muted/20 px-4 text-xs">
                  <span className="font-mono">
                    {task.id}.{scriptProperty === "script" ? "py" : "sh"}
                  </span>
                  {editable && (
                    <Button
                      variant="ghost"
                      size="sm"
                      className="h-7 text-xs"
                      onClick={() => setFilePicker(true)}
                    >
                      <FileCode2 className="size-3.5" />
                      {t("wb.external")}
                    </Button>
                  )}
                </div>
                <div className="min-h-0 flex-1">
                  <CodeEditor
                    language={scriptProperty === "script" ? "python" : "shell"}
                    value={script}
                    options={{ readOnly: !editable }}
                    onChange={(v) =>
                      patch(
                        [...task.path, scriptProperty],
                        scriptProperty === "commands" ? [v || ""] : v || "",
                      )
                    }
                  />
                </div>
              </div>
            ) : (
              <div className="flex h-full flex-col items-center justify-center gap-3 text-sm text-muted-foreground">
                <Terminal className="size-7" />
                {t(task ? "wb.codeOnly" : "wb.noSelection")}
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setMode(task ? "canvas" : "yaml")}
                >
                  {t(task ? "wb.canvas" : "wb.yaml")}
                </Button>
              </div>
            )}
          </div>
          <div className="max-h-40 shrink-0 overflow-y-auto border-t bg-muted/10 px-4 py-3">
            <div className="flex items-center gap-2 text-xs">
              <span className="font-medium">{t("wb.problems")}</span>
              {validation && (
                <Badge
                  variant="outline"
                  className={
                    validation.valid ? "text-success" : "text-destructive"
                  }
                >
                  {validation.valid
                    ? t("wb.valid")
                    : validation.diagnostics.length}
                </Badge>
              )}
            </div>
            {parsed.error && (
              <pre className="mt-2 whitespace-pre-wrap text-xs text-destructive">
                {parsed.error}
              </pre>
            )}
            {validation?.diagnostics.map((v, i) => (
              <p className="mt-2 text-xs text-destructive" key={i}>
                {v.message}
              </p>
            ))}
          </div>
        </main>
        <aside className="flex w-[300px] shrink-0 flex-col border-l max-xl:w-[260px] max-lg:hidden">
          {right === "ai" ? (
            <Copilot
              source={source}
              task={task}
              editable={editable}
              onApply={change}
              onClose={() => setRight("config")}
              aiConfigured={context.ai_configured}
            />
          ) : (
            <>
              <div className="flex h-12 shrink-0 items-center justify-between border-b px-4 text-xs font-semibold">
                {t("wb.configuration")}
                {task && editable && (
                  <div className="flex gap-1">
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-7"
                      aria-label={t("wb.moveUp")}
                      onClick={() => reorder(-1)}
                    >
                      <ChevronUp className="size-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-7"
                      aria-label={t("wb.moveDown")}
                      onClick={() => reorder(1)}
                    >
                      <ChevronDown className="size-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-7"
                      aria-label={t("wb.remove")}
                      onClick={() => reorder(undefined)}
                    >
                      <Trash2 className="size-3.5" />
                    </Button>
                  </div>
                )}
              </div>
              <div className="flex-1 space-y-4 overflow-y-auto p-4">
                {creating && (
                  <Field label={t("wb.flowName")}>
                    <Input
                      value={String(root.id || "")}
                      onChange={(e) => patch(["id"], e.target.value)}
                    />
                  </Field>
                )}
                {task ? (
                  <>
                    <Field label={t("wb.task")}>
                      <Input
                        value={task.id}
                        disabled={!editable}
                        onChange={(e) =>
                          patch([...task.path, "id"], e.target.value)
                        }
                      />
                    </Field>
                    <p className="break-all font-mono text-xs text-muted-foreground">
                      {task.type}
                    </p>
                    <ErrorNotice error={plugin.error} />
                    {plugin.data && (
                      <TaskFields
                        task={task}
                        schema={plugin.data.schema}
                        disabled={!editable}
                        patch={(key, value) =>
                          patch([...task.path, key], value)
                        }
                      />
                    )}
                    <div className="flex flex-wrap gap-2">
                      {["tasks", "then", "else", "errors", "finally"]
                        .filter(
                          (key) =>
                            key in task.value ||
                            key in
                              ((plugin.data?.schema.properties as Record<
                                string,
                                unknown
                              >) || {}),
                        )
                        .map((key) => (
                          <DropdownMenu key={key}>
                            <DropdownMenuTrigger asChild>
                              <Button
                                variant="outline"
                                size="sm"
                                disabled={!editable}
                              >
                                <Plus className="size-3" />
                                {key}
                              </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent>
                              {knownTaskTypes.map((type) => (
                                <DropdownMenuItem
                                  key={type}
                                  onClick={() => add(type, [...task.path, key])}
                                >
                                  {type.split(".").pop()}
                                </DropdownMenuItem>
                              ))}
                            </DropdownMenuContent>
                          </DropdownMenu>
                        ))}
                    </div>
                    <details className="border-t pt-3">
                      <summary className="cursor-pointer text-xs font-medium">
                        {t("wb.code")}
                      </summary>
                      <TaskCode
                        key={taskKey(task.path)}
                        source={source}
                        task={task}
                        disabled={!editable}
                        patch={(value) => patch(task.path, value)}
                        onError={setError}
                      />
                    </details>
                    {plugin.data && (
                      <details className="border-t pt-3">
                        <summary className="cursor-pointer text-xs font-medium">
                          {t("wb.documentation")}
                        </summary>
                        <pre className="mt-3 whitespace-pre-wrap break-words text-xs leading-5 text-muted-foreground">
                          {plugin.data.documentation_markdown
                            .replace(/^---[\s\S]*?---/, "")
                            .replace(/!\[[^\]]*\]\([^)]*\)/g, "")}
                        </pre>
                      </details>
                    )}
                  </>
                ) : (
                  <p className="text-sm text-muted-foreground">
                    {t("wb.noSelection")}
                  </p>
                )}
                <details className="border-t pt-3">
                  <summary className="cursor-pointer text-xs font-medium">
                    {t("wb.inputs")} / {t("wb.triggers")}
                  </summary>
                  <RootFields
                    source={source}
                    disabled={!editable}
                    patch={patch}
                  />
                </details>
                {!creating && (
                  <div className="flex flex-wrap gap-2 border-t pt-4">
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={async () => {
                        const result = await api.GET(
                          "/flows/workbench/flows/{flow_id}/export",
                          {
                            params: {
                              header: {
                                "X-Project-ID": project,
                                "X-CSRF-Token": "",
                              },
                              path: { flow_id: id },
                              query: { revision: base?.revision ?? undefined },
                            },
                            parseAs: "blob",
                          },
                        );
                        const url = URL.createObjectURL(unwrap(result));
                        const a = document.createElement("a");
                        a.href = url;
                        a.download = id + ".yaml";
                        a.click();
                        URL.revokeObjectURL(url);
                      }}
                    >
                      {t("wb.export")}
                    </Button>
                    {editable && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          if (confirm(t("wb.confirmDelete"))) remove.mutate();
                        }}
                      >
                        {t("wb.delete")}
                      </Button>
                    )}
                  </div>
                )}
              </div>
            </>
          )}
        </aside>
      </div>
      <Dialog
        open={review}
        onOpenChange={(v) => {
          if (!save.isPending) setReview(v);
        }}
      >
        <DialogContent className="sm:max-w-6xl">
          <DialogHeader>
            <DialogTitle>{t("wb.diff")}</DialogTitle>
            <DialogDescription>
              {t("wb.saveRevision")} · {String(root.id || "")}
            </DialogDescription>
          </DialogHeader>
          <div className="h-[55vh]">
            <CodeDiff
              language="yaml"
              original={base?.source || ""}
              modified={source}
            />
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              disabled={save.isPending}
              onClick={() => setReview(false)}
            >
              {t("wb.cancel")}
            </Button>
            <Button onClick={() => save.mutate()} disabled={save.isPending}>
              {t("wb.saveRevision")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog
        open={!!conflict}
        onOpenChange={(v) => {
          if (!v) setConflict(undefined);
        }}
      >
        <DialogContent className="sm:max-w-6xl">
          <DialogHeader>
            <DialogTitle>{t("wb.versionConflict")}</DialogTitle>
            <DialogDescription>
              {t("wb.serverVersion")} r{conflict?.revision} ·{" "}
              {t("wb.localDraft")}
            </DialogDescription>
          </DialogHeader>
          <div className="h-[55vh]">
            <CodeDiff
              language="yaml"
              original={conflict?.source || ""}
              modified={source}
            />
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setBase(conflict);
                setSource(conflict!.source);
                setConflict(undefined);
                setError(undefined);
              }}
            >
              {t("wb.loadServer")}
            </Button>
            <Button
              onClick={() => {
                setBase(conflict);
                setConflict(undefined);
                setError(undefined);
                setReview(true);
              }}
            >
              {t("wb.keepDraft")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog open={history} onOpenChange={setHistory}>
        <DialogContent className="sm:max-w-6xl">
          <DialogHeader>
            <DialogTitle>{t("wb.history")}</DialogTitle>
            <DialogDescription>{String(root.id || "")}</DialogDescription>
          </DialogHeader>
          <ErrorNotice error={revisions.error || inspectRevision.error} />
          <div className="flex gap-4">
            <div className="w-48 space-y-1">
              {revisions.data?.items.map((v) => (
                <Button
                  key={v.revision}
                  variant={
                    historical?.revision === v.revision ? "secondary" : "ghost"
                  }
                  className="w-full justify-start"
                  onClick={() => inspectRevision.mutate(v.revision)}
                >
                  r{v.revision}
                </Button>
              ))}
              <div className="mt-4 border-t pt-3">
                <h3 className="mb-2 text-xs font-semibold">
                  {t("wb.dependencies")}
                </h3>
                <ErrorNotice error={dependencies.error} />
                {dependencies.data?.nodes
                  .filter((n) => n.flow_id !== id)
                  .map((n) => (
                    <Link
                      key={n.node_id}
                      to={"/flows/studio/" + encodeURIComponent(n.flow_id)}
                      className="mb-2 block truncate text-xs text-primary hover:underline"
                    >
                      {n.flow_id}
                    </Link>
                  ))}
                {dependencies.data?.nodes.length === 0 && (
                  <p className="text-xs text-muted-foreground">
                    {t("wb.noDependencies")}
                  </p>
                )}
                <p className="mt-2 text-xs leading-5 text-muted-foreground">
                  {t("wb.revisionDependencies")}
                </p>
              </div>
            </div>
            <div className="h-[55vh] min-w-0 flex-1">
              {historical ? (
                <CodeDiff
                  language="yaml"
                  original={historical.source}
                  modified={source}
                />
              ) : (
                <div className="p-8 text-sm text-muted-foreground">
                  {t("wb.compare")}
                </div>
              )}
            </div>
          </div>
          <DialogFooter>
            {historical && editable && (
              <Button
                onClick={() => {
                  change(historical.source);
                  setHistory(false);
                }}
              >
                {t("wb.restore")}
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
      {running && base && (
        <RunDialog
          open={running}
          onClose={() => setRunning(false)}
          source={base}
          context={context}
        />
      )}
      <Dialog open={pluginsOpen} onOpenChange={setPluginsOpen}>
        <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>{t("wb.plugins")}</DialogTitle>
            <DialogDescription>{t("wb.add")}</DialogDescription>
          </DialogHeader>
          <Input
            aria-label={t("p1.search")}
            placeholder={t("p1.search")}
            value={pluginSearch}
            onChange={(e) => {
              setPluginSearch(e.target.value);
              setPluginCursor(undefined);
            }}
          />
          <ErrorNotice error={installedPlugins.error} />
          <div className="max-h-[50vh] overflow-y-auto">
            {installedPlugins.data?.items.map((plugin) => (
              <button
                key={plugin.type}
                className="flex w-full items-center justify-between gap-3 border-b px-2 py-3 text-left hover:bg-muted"
                onClick={() => {
                  add(plugin.type);
                  setPluginsOpen(false);
                }}
              >
                <span className="min-w-0">
                  <span className="block truncate text-sm font-medium">
                    {plugin.type.split(".").slice(-2).join(".")}
                  </span>
                  <span className="mt-1 block truncate text-xs text-muted-foreground">
                    {plugin.title}
                  </span>
                </span>
                <Plus className="size-4 shrink-0 text-primary" />
              </button>
            ))}
          </div>
          <DialogFooter>
            <Button
              variant="outline"
              disabled={!pluginCursor}
              onClick={() => setPluginCursor(undefined)}
            >
              {t("p1.first")}
            </Button>
            <Button
              variant="outline"
              disabled={!installedPlugins.data?.has_more}
              onClick={() =>
                setPluginCursor(installedPlugins.data?.next_cursor || undefined)
              }
            >
              {t("wb.next")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <FileRevisionPicker
        open={filePicker}
        onClose={() => setFilePicker(false)}
        onPick={bindFile}
      />
    </>
  );
}
function TaskFields({
  task,
  schema,
  disabled,
  patch,
}: {
  task: FlowTask;
  schema: Record<string, unknown>;
  disabled: boolean;
  patch: (key: string, value: unknown) => void;
}) {
  const { t } = useTranslation();
  const properties = (schema.properties || {}) as Record<
    string,
    Record<string, unknown>
  >;
  const required = (schema.required || []) as string[];
  const fields = Object.entries(properties).filter(
    ([key, v]) =>
      ![
        "id",
        "type",
        "script",
        "commands",
        "taskRunner",
        "inputFiles",
        "outputFiles",
        "namespaceFiles",
        "inputs",
        "outputs",
        "tasks",
        "then",
        "else",
        "errors",
        "finally",
        "assets",
      ].includes(key) &&
      !v.$secret &&
      (key in task.value ||
        required.includes(key) ||
        ["description", "timeout", "containerImage", "disabled"].includes(key)),
  );
  return (
    <>
      {fields.map(([key, spec]) => {
        const value = task.value[key];
        const values = (spec.enum ||
          (Array.isArray(spec.allOf)
            ? (spec.allOf as Record<string, unknown>[]).find((v) => v.enum)
                ?.enum
            : undefined)) as string[] | undefined;
        if (values)
          return (
            <Field key={key} label={key}>
              <Select
                disabled={disabled}
                value={String(value ?? "__unset")}
                onValueChange={(value) =>
                  patch(key, value === "__unset" ? undefined : value)
                }
              >
                <SelectTrigger>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="__unset">—</SelectItem>
                  {values.map((v) => (
                    <SelectItem key={v} value={v}>
                      {v}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
          );
        if (typeof value === "boolean" || spec.type === "boolean")
          return (
            <label key={key} className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={value === true}
                disabled={disabled}
                onCheckedChange={(v) => patch(key, v === true)}
              />
              {key}
            </label>
          );
        if (value !== undefined && typeof value === "object") return null;
        return (
          <Field
            key={key}
            label={
              t(
                (
                  {
                    containerImage: "wb.image",
                    description: "wb.description",
                    timeout: "wb.timeout",
                  } as Record<string, string>
                )[key] || key,
                { defaultValue: key },
              ) + (required.includes(key) ? " *" : "")
            }
          >
            <Input
              disabled={disabled}
              value={String(value ?? "")}
              placeholder={String(spec.default ?? "")}
              onChange={(e) =>
                patch(
                  key,
                  spec.type === "integer" || spec.type === "number"
                    ? Number(e.target.value)
                    : e.target.value,
                )
              }
            />
          </Field>
        );
      })}
      {task.value.taskRunner !== undefined && (
        <div className="rounded-md border bg-muted/20 p-3 text-xs">
          <span className="font-medium">{t("wb.runner")}</span>
          <p className="mt-1 break-all font-mono text-muted-foreground">
            {String(
              (task.value.taskRunner as Record<string, unknown>)?.type || "",
            )}
          </p>
        </div>
      )}
    </>
  );
}
function TaskCode({
  source,
  task,
  disabled,
  patch,
  onError,
}: {
  source: string;
  task: FlowTask;
  disabled: boolean;
  patch: (value: unknown) => void;
  onError: (e: unknown) => void;
}) {
  const [value, setValue] = useState(
    () => flowDocument(source).doc.getIn(task.path, true)?.toString() || "",
  );
  const { t } = useTranslation();
  const pathKey = taskKey(task.path);
  useEffect(() => {
    const path = JSON.parse(pathKey) as YAMLPath;
    setValue(flowDocument(source).doc.getIn(path, true)?.toString() || "");
  }, [source, pathKey]);
  return (
    <div className="mt-3 space-y-2">
      <Textarea
        className="min-h-48 font-mono text-xs"
        value={value}
        disabled={disabled}
        onChange={(e) => setValue(e.target.value)}
      />
      <Button
        size="sm"
        variant="outline"
        disabled={disabled}
        onClick={() => {
          try {
            const doc = flowDocument(value);
            if (doc.error) throw new Error(doc.error);
            patch(doc.doc.contents);
          } catch (e) {
            onError(e);
          }
        }}
      >
        {t("wb.apply")}
      </Button>
    </div>
  );
}
function RootFields({
  source,
  disabled,
  patch,
}: {
  source: string;
  disabled: boolean;
  patch: (path: YAMLPath, value: unknown) => void;
}) {
  const parsed = flowDocument(source);
  const [value, setValue] = useState(
    JSON.stringify(
      {
        inputs: parsed.doc.toJS()?.inputs || [],
        triggers: parsed.doc.toJS()?.triggers || [],
      },
      null,
      2,
    ),
  );
  const [error, setError] = useState<unknown>();
  const { t } = useTranslation();
  useEffect(() => {
    const value = flowDocument(source).doc.toJS();
    setValue(
      JSON.stringify(
        { inputs: value?.inputs || [], triggers: value?.triggers || [] },
        null,
        2,
      ),
    );
  }, [source]);
  return (
    <div className="mt-3 space-y-2">
      <Textarea
        className="min-h-44 font-mono text-xs"
        value={value}
        disabled={disabled}
        onChange={(e) => setValue(e.target.value)}
      />
      <ErrorNotice error={error} />
      <Button
        size="sm"
        variant="outline"
        disabled={disabled}
        onClick={() => {
          try {
            const v = JSON.parse(value);
            patch(["inputs"], v.inputs);
          } catch (e) {
            setError(e);
          }
        }}
      >
        {t("wb.inputs")}
      </Button>
      <Button
        size="sm"
        variant="outline"
        disabled={disabled}
        onClick={() => {
          try {
            const v = JSON.parse(value);
            patch(["triggers"], v.triggers);
          } catch (e) {
            setError(e);
          }
        }}
      >
        {t("wb.triggers")}
      </Button>
    </div>
  );
}
function Copilot({
  source,
  task,
  editable,
  onApply,
  onClose,
  aiConfigured,
}: {
  source: string;
  task?: FlowTask;
  editable: boolean;
  onApply: (source: string) => void;
  onClose: () => void;
  aiConfigured: boolean;
}) {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const [prompt, setPrompt] = useState("");
  const [mode, setMode] = useState<"ask" | "edit" | "plan" | "fix">(
    params.get("fix_execution_id") ? "fix" : "ask",
  );
  const [review, setReview] = useState(false);
  const requestSource = useRef("");
  const result = useMutation({
    mutationFn: async () => {
      requestSource.current = source;
      return unwrap(
        await api.POST("/flows/assistant", {
          body: {
            prompt,
            source,
            mode,
            task_path: task ? JSON.stringify(task.path) : undefined,
            execution_id: params.get("fix_execution_id") || undefined,
            task_run_id: params.get("task_run_id") || undefined,
          },
        }),
      );
    },
  });
  const candidate = (() => {
    if (!result.data) return "";
    if (result.data.yaml) return result.data.yaml;
    if (result.data.script && task) {
      const key =
        task.type === "io.kestra.plugin.scripts.python.Script"
          ? "script"
          : "commands";
      return patchFlow(
        source,
        [...task.path, key],
        key === "commands" ? [result.data.script] : result.data.script,
      );
    }
    return "";
  })();
  return (
    <>
      <div className="flex h-12 shrink-0 items-center justify-between border-b px-4">
        <span className="flex items-center gap-2 text-xs font-semibold">
          <Sparkles className="size-4 text-primary" />
          {t("wb.copilot")}
        </span>
        <Button
          size="icon"
          variant="ghost"
          className="size-7"
          aria-label={t("wb.back")}
          onClick={onClose}
        >
          <ArrowLeft className="size-3.5" />
        </Button>
      </div>
      <div className="flex-1 space-y-4 overflow-y-auto p-4">
        <Select value={mode} onValueChange={(v) => setMode(v as typeof mode)}>
          <SelectTrigger aria-label={t("wb.copilot")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {["ask", "edit", "plan", "fix"].map((v) => (
              <SelectItem key={v} value={v} disabled={!editable && v !== "ask"}>
                {t("wb." + v)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {task && <Badge variant="outline">{task.id}</Badge>}
        {!aiConfigured && (
          <p className="text-xs text-muted-foreground">
            {t("wb.aiUnavailable")}
          </p>
        )}
        <Textarea
          aria-label={t("wb.prompt")}
          placeholder={t("wb.prompt")}
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          className="min-h-32"
        />
        <Button
          className="w-full"
          variant="outline"
          disabled={!prompt.trim() || result.isPending || !aiConfigured}
          onClick={() => result.mutate()}
        >
          <Sparkles
            className={"size-4 " + (result.isPending ? "animate-pulse" : "")}
          />
          {t("wb.send")}
        </Button>
        <ErrorNotice error={result.error} />
        {result.data && (
          <>
            <p className="whitespace-pre-wrap text-sm leading-6">
              {result.data.explanation}
            </p>
            {candidate && editable && (
              <Button
                className="w-full"
                disabled={source !== requestSource.current}
                onClick={() => setReview(true)}
              >
                {t("wb.preview")}
              </Button>
            )}
          </>
        )}
      </div>
      <Dialog
        open={review}
        onOpenChange={(v) => {
          setReview(v);
        }}
      >
        <DialogContent className="sm:max-w-6xl">
          <DialogHeader>
            <DialogTitle>{t("wb.candidate")}</DialogTitle>
            <DialogDescription>{t("wb.aiApplied")}</DialogDescription>
          </DialogHeader>
          <div className="h-[55vh]">
            <CodeDiff language="yaml" original={source} modified={candidate} />
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setReview(false)}>
              {t("wb.cancel")}
            </Button>
            <Button
              disabled={source !== requestSource.current}
              onClick={() => {
                onApply(candidate);
                setReview(false);
                toast.success(t("wb.aiApplied"));
              }}
            >
              {t("wb.apply")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
