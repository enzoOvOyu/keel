import {
  useExecutionEnvironments,
  type ExecutionEnvironment,
} from "./ExecutionEnvironment";
import { ScriptTrial } from "./ScriptTrial";
import { FlowSettings } from "./FlowSettings";
import { taskChoices } from "./studioConfig";
import ReactMarkdown from "react-markdown";
import { TaskFields } from "./TaskFields";
import { FlowErrorNotice as ErrorNotice } from "./Notice";
import { lazy, Suspense, useEffect, useMemo, useRef, useState } from "react";
import { useQuery, useMutation, useQueries } from "@tanstack/react-query";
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
  RefreshCw,
} from "lucide-react";
import { api, unwrap, APIError } from "@keel/api-client/index";
import { Link, projectFromURL, useNavigate, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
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
  setTaskDependency,
  dagForTask,
  taskEntryPath,
  removeFlowTask,
  wrapScriptsInDag,
  renameFlowTask,
  flowDocument,
  flowLabels,
  patchFlow,
  addFlowTask,
  freshFlow,
  taskKey,
  scriptField,
  scriptLanguage,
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
const Copilot = lazy(() =>
  import("./Copilot").then((m) => ({ default: m.Copilot })),
);
type Validation = components["schemas"]["WorkbenchValidation"];
export function Studio({ id, context, can }: WorkbenchProps & { id: string }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const project = projectFromURL()!;
  const { session } = useSession();
  const [params, setParams] = useSearchParams();
  const creating = id === "new";
  const editable = can("flows.manage");
  const [source, setSource] = useState("");
  const configScroll = useRef<HTMLDivElement>(null);
  const [base, setBase] = useState<SourceDocument>();
  const [selected, setSelected] = useState(params.get("task") || "");
  const [mode, setMode] = useState(params.get("mode") || "script");
  const [aiWide, setAiWide] = useState(false);
  const [right, setRight] = useState<"config" | "ai">(
    params.has("fix_execution_id") ? "ai" : "config",
  );
  const [validation, setValidation] = useState<Validation>();
  const [error, setError] = useState<unknown>();
  const [review, setReview] = useState(false);
  const [running, setRunning] = useState(params.has("run_revision"));
  const [trialOpen, setTrialOpen] = useState(false);
  const environments = useExecutionEnvironments(project);
  const defaultEnvironment = environments.data?.items.find(
    (e) => e.available && e.kind === "container",
  );
  const [runAfterSave, setRunAfterSave] = useState(false);
  const [taskPicker, setTaskPicker] = useState(false);
  const [pickerTarget, setPickerTarget] = useState<YAMLPath>(["tasks"]);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [discardPrompt, setDiscardPrompt] = useState(false);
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
    if (
      initialized.current ||
      (!creating && !original.data) ||
      (creating && environments.isPending)
    )
      return;
    initialized.current = true;
    let server = original.data;
    let initial = server?.source || freshFlow(context.namespace);
    if (!server && defaultEnvironment?.image_ref)
      initial = patchFlow(
        initial,
        ["tasks", 0, "containerImage"],
        defaultEnvironment.image_ref,
      );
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
            tasks.find((t) => scriptField(t.type))?.path ||
            tasks[0]?.path ||
            [],
        ),
    );
    if (!params.get("mode"))
      setMode(
        tasks.filter((t) => scriptField(t.type)).length > 1
          ? "canvas"
          : tasks.some((t) => scriptField(t.type))
            ? "script"
            : "canvas",
      );
  }, [
    creating,
    original.data,
    context.namespace,
    draftKey,
    project,
    params,
    environments.isPending,
    defaultEnvironment,
  ]);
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
  const scriptTaskIds = useMemo(
    () =>
      flowDocument(source)
        .tasks.filter((t) => scriptField(t.type))
        .map((t) => t.id),
    [source],
  );
  const parsed = flowDocument(source);
  const task = parsed.tasks.find((v) => taskKey(v.path) === selected);
  const root = parsed.error ? {} : parsed.doc.toJS() || {};
  const scriptProperty = scriptField(task?.type);
  const script =
    task && scriptProperty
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
  useEffect(() => {
    configScroll.current?.scrollTo({ top: 0 });
  }, [selected]);
  const showMode = (next: string, clearSelection = false) => {
    setMode(next);
    if (clearSelection) setSelected("");
    setParams(
      (p) => {
        p.set("mode", next);
        if (clearSelection) {
          p.delete("task");
          p.delete("task_id");
        }
        return p;
      },
      { replace: true },
    );
  };
  const select = (value: FlowTask, forceMode?: string) => {
    const nextMode =
      forceMode ||
      (mode === "script" && !scriptField(value.type) ? "canvas" : mode);
    setMode(nextMode);
    setSelected(taskKey(value.path));
    setParams(
      (p) => {
        p.set("task", taskKey(value.path));
        p.set("mode", nextMode);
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
  const taskPlugins = useQueries({
    queries: taskChoices.map((choice) => ({
      queryKey: ["flows-wb", project, "plugin", choice.type],
      queryFn: async ({ signal }: { signal: AbortSignal }) =>
        unwrap(
          await api.GET("/flows/workbench/plugins/{plugin_type}", {
            signal,
            params: {
              header: { "X-Project-ID": project },
              path: { plugin_type: choice.type },
            },
          }),
        ),
      enabled: taskPicker,
      staleTime: 300000,
      retry: false,
    })),
  });
  const openTaskPicker = (target: YAMLPath = ["tasks"]) => {
    setPickerTarget(target);
    setTaskPicker(true);
  };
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
        navigate(
          "/flows/studio/" +
            encodeURIComponent(v.flow_id) +
            "?" +
            new URLSearchParams({
              ...(task ? { task_id: task.id } : {}),
              mode,
              ...(runAfterSave ? { run_revision: String(v.revision) } : {}),
            }),
          { replace: true },
        );
      else {
        if (runAfterSave) setRunning(true);
        void original.refetch();
      }
      setRunAfterSave(false);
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
      const owner =
        task &&
        (task.type === "io.kestra.plugin.core.flow.Dag"
          ? task
          : dagForTask(source, task.id));
      const target = parent || (owner ? [...owner.path, "tasks"] : undefined);
      const prefix = type
        .split(".")
        .pop()!
        .toLowerCase()
        .replace(/[^a-z0-9_]/g, "_");
      let number = parsed.tasks.length + 1;
      while (parsed.tasks.some((v) => v.id === `${prefix}_${number}`)) number++;
      const name = `${prefix}_${number}`;
      let next = addFlowTask(source, type, name, target);
      if (scriptField(type) && defaultEnvironment?.image_ref) {
        const added = flowDocument(next).tasks.find((v) => v.id === name);
        if (added)
          next = patchFlow(
            next,
            [...added.path, "containerImage"],
            defaultEnvironment.image_ref,
          );
      }
      change(next);
      const added = flowDocument(next).tasks.find((v) => v.id === name);
      if (added) {
        select(added, scriptField(type) ? "script" : "canvas");
        setRight("config");
      }
    } catch (e) {
      setError(e);
    }
  };
  const reorder = (step: number | undefined) => {
    if (!task) return;
    const entry = taskEntryPath(task),
      parent = entry.slice(0, -1),
      index = Number(entry.at(-1));
    try {
      const seq = parsed.doc.clone().getIn(parent, true);
      if (!isSeq(seq) || !Number.isInteger(index)) return;
      let next: string;
      if (step === undefined) next = removeFlowTask(source, task);
      else {
        const target = index + step;
        if (target < 0 || target >= seq.items.length) return;
        [seq.items[index], seq.items[target]] = [
          seq.items[target],
          seq.items[index],
        ];
        next = patchFlow(source, parent, seq);
      }
      change(next);
      const remaining = flowDocument(next).tasks;
      const keep =
        remaining.find((v) => v.id === task.id) ||
        remaining.find((v) => scriptField(v.type)) ||
        remaining[0];
      if (keep) select(keep);
      else {
        setSelected("");
        setParams(
          (p) => {
            p.delete("task");
            return p;
          },
          { replace: true },
        );
      }
    } catch (e) {
      setError(e);
    }
  };
  const dependency = (from: string, to: string, remove = false) => {
    try {
      change(setTaskDependency(source, from, to, remove));
    } catch (e) {
      setError(
        new Error(
          t(
            e instanceof Error && e.message === "DAG_CYCLE"
              ? "wb.dagCycle"
              : "wb.dagScope",
          ),
        ),
      );
    }
  };
  const dag = parsed.tasks.find(
    (t) => t.type === "io.kestra.plugin.core.flow.Dag",
  );
  const entry = task ? taskEntryPath(task) : [];
  const siblings = task
    ? parsed.doc.getIn(entry.slice(0, -1), true)
    : undefined;
  const siblingCount = isSeq(siblings) ? siblings.items.length : 0;
  const taskIndex = Number(entry.at(-1));

  const bindFile = (file: SelectedFile) => {
    if (!task || !scriptProperty) return;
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
          scriptLanguage(task.type) === "python"
            ? `exec(open(${JSON.stringify(file.path.split("/").pop())}).read())`
            : `${file.path.endsWith(".py") ? "python3" : "bash"} ${JSON.stringify(file.path.split("/").pop())}`,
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
        <div className="flex items-center gap-1">
          <Button
            variant="outline"
            size="sm"
            disabled={
              !can("autojobs.execution.launch") ||
              (!base?.revision && !editable) ||
              save.isPending
            }
            onClick={() => {
              if (dirty && editable) {
                setRunAfterSave(true);
                setReview(true);
              } else setRunning(true);
            }}
          >
            <Play className="size-4" />
            {t(dirty && editable ? "wb.saveAndRun" : "wb.run")}
          </Button>
          {dirty && base?.revision && can("autojobs.execution.launch") && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  size="icon"
                  variant="outline"
                  className="size-9"
                  aria-label={t("wb.runOptions")}
                >
                  <ChevronDown className="size-4" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem onClick={() => setRunning(true)}>
                  {t("wb.runSaved", { revision: base.revision })}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          )}
        </div>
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
      {parsed.error && editable && (
        <Button
          variant="outline"
          className="mb-3"
          onClick={() => setDiscardPrompt(true)}
        >
          {t("wb.discardDraft")}
        </Button>
      )}
      <div className="flex min-h-[650px] h-[calc(100dvh-220px)] overflow-hidden rounded-xl border bg-surface shadow-sm">
        <aside className="flex w-[210px] shrink-0 flex-col border-r bg-muted/20 max-lg:w-[170px]">
          <div className="flex h-12 items-center justify-between border-b px-3">
            <span className="text-xs font-semibold">{t("wb.tasks")}</span>
            {editable && (
              <Button
                size="sm"
                variant="outline"
                className="h-8 px-2"
                onClick={() => openTaskPicker()}
              >
                <Plus className="size-3.5" />
                {t("wb.addTask")}
              </Button>
            )}
          </div>
          <div className="flex-1 overflow-y-auto p-2">
            {!parsed.tasks.length && (
              <p className="p-2 text-xs text-muted-foreground">
                {t("wb.taskEmpty")}
              </p>
            )}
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
                    {t(
                      "wb." +
                        (taskChoices.find((c) => c.type === item.type)?.label ||
                          ""),
                      { defaultValue: item.type.split(".").pop() },
                    )}
                    {item.path.includes("then")
                      ? " · " + t("wb.branch_then")
                      : item.path.includes("else")
                        ? " · " + t("wb.branch_else")
                        : item.path.includes("errors")
                          ? " · " + t("wb.branch_errors")
                          : item.path.includes("finally")
                            ? " · " + t("wb.branch_finally")
                            : ""}
                  </span>
                </span>
              </button>
            ))}
          </div>
          <div className="border-t px-3 py-3 text-xs text-muted-foreground">
            <Button
              className="mb-3 w-full justify-start"
              variant="outline"
              size="sm"
              onClick={() => setSettingsOpen(true)}
            >
              {t("wb.flowSettings")}
            </Button>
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
                onMount={(editor) => {
                  if (!task) return;
                  const node = parsed.doc.getIn(task.path, true) as
                    { range?: number[] } | undefined;
                  const model = editor.getModel();
                  if (node?.range && model) {
                    const position = model.getPositionAt(node.range[0]);
                    editor.setPosition(position);
                    editor.revealLineInCenter(position.lineNumber);
                    editor.focus();
                  }
                }}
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
                <div className="flex flex-wrap items-center gap-2 border-b bg-muted/20 px-3 py-2 text-xs text-muted-foreground">
                  <span className="min-w-0 flex-1">{t("wb.branchHint")}</span>
                  {editable &&
                    !dag &&
                    parsed.tasks.length > 0 &&
                    parsed.tasks.every((v) => !!scriptField(v.type)) && (
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() => {
                          try {
                            const next = wrapScriptsInDag(source);
                            change(next);
                            const selectedTask = flowDocument(next).tasks.find(
                              (v) => v.id === task?.id,
                            );
                            if (selectedTask) select(selectedTask);
                          } catch (e) {
                            setError(e);
                          }
                        }}
                      >
                        {t("wb.enableScriptGraph")}
                      </Button>
                    )}
                </div>
                <ErrorNotice
                  error={graph.error}
                  retry={() => void graph.refetch()}
                />
                <div className="h-[calc(100%-64px)] min-h-64">
                  <FlowCanvas
                    graph={graphSource === source ? graph.data : undefined}
                    selected={task?.id}
                    scriptTaskIds={scriptTaskIds}
                    editable={editable}
                    onConnectTasks={(from, to) => dependency(from, to)}
                    onRemoveDependency={(from, to) =>
                      dependency(from, to, true)
                    }
                    canConnectTasks={(from, to) => {
                      try {
                        setTaskDependency(source, from, to);
                        return true;
                      } catch {
                        return false;
                      }
                    }}
                    canRemoveDependency={(from, to) =>
                      !!dagForTask(source, from) &&
                      dagForTask(source, from)?.id ===
                        dagForTask(source, to)?.id
                    }
                    onSelect={(id) => {
                      const selected = parsed.tasks.find((v) => v.id === id);
                      if (selected) select(selected);
                    }}
                  />
                </div>
              </>
            ) : task && scriptProperty ? (
              <div className="flex h-full flex-col">
                <div className="flex h-10 items-center justify-between border-b bg-muted/20 px-4 text-xs">
                  <span className="font-mono">
                    {task.id}.
                    {scriptLanguage(task.type) === "python" ? "py" : "sh"}
                  </span>
                  {editable && can("autojobs.execution.launch") && (
                    <Button
                      variant="outline"
                      size="sm"
                      className="ml-auto h-7 text-xs"
                      onClick={() => setTrialOpen(true)}
                    >
                      {t("wb.containerTrial")}
                    </Button>
                  )}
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
                    language={scriptLanguage(task.type)}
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
                  onClick={() => showMode("yaml")}
                >
                  {t("wb.yaml")}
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
        <aside
          className={
            "flex shrink-0 flex-col border-l max-lg:hidden " +
            (right === "ai"
              ? aiWide
                ? "w-[520px] max-xl:w-[440px]"
                : "w-[400px] max-xl:w-[340px]"
              : "w-[300px] max-xl:w-[260px]")
          }
        >
          {right === "ai" ? (
            <Suspense fallback={<Skeleton className="m-3 h-full min-h-40" />}>
              <Copilot
                source={source}
                storageKey={draftKey + ":copilot"}
                wide={aiWide}
                onResize={() => setAiWide(!aiWide)}
                task={task}
                editable={editable}
                onApply={change}
                onClose={() => setRight("config")}
                aiConfigured={context.ai_configured}
              />
            </Suspense>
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
                      disabled={
                        !Number.isInteger(taskIndex) ||
                        taskIndex === 0 ||
                        !!(task && dagForTask(source, task.id))
                      }
                      onClick={() => reorder(-1)}
                    >
                      <ChevronUp className="size-4" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-7"
                      aria-label={t("wb.moveDown")}
                      disabled={
                        !Number.isInteger(taskIndex) ||
                        taskIndex >= siblingCount - 1 ||
                        !!(task && dagForTask(source, task.id))
                      }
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
              <div
                ref={configScroll}
                className="flex-1 space-y-4 overflow-y-auto p-4"
              >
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
                    <TaskIdentity
                      key={taskKey(task.path)}
                      id={task.id}
                      disabled={!editable}
                      onApply={(value) => {
                        try {
                          change(renameFlowTask(source, task, value));
                        } catch (e) {
                          setError(e);
                        }
                      }}
                    />
                    <p className="text-xs leading-5 text-muted-foreground">
                      {t("wb.taskPurpose_" + task.type.split(".").pop(), {
                        defaultValue: "",
                      })}
                    </p>
                    {plugin.isPending && <Skeleton className="h-24" />}
                    <ErrorNotice
                      error={plugin.error}
                      retry={() => void plugin.refetch()}
                    />
                    {plugin.data && (
                      <TaskFields
                        key={taskKey(task.path) + task.type}
                        task={task}
                        project={project}
                        onEnvironmentChange={(
                          environment: ExecutionEnvironment,
                        ) =>
                          patch(task.path, {
                            ...task.value,
                            containerImage: environment.image_ref,
                            taskRunner: {
                              ...(task.value.taskRunner &&
                              (task.value.taskRunner as { type?: string })
                                .type ===
                                "io.kestra.plugin.scripts.runner.docker.Docker"
                                ? (task.value.taskRunner as Record<
                                    string,
                                    unknown
                                  >)
                                : {}),
                              type: "io.kestra.plugin.scripts.runner.docker.Docker",
                              pullPolicy: "NEVER",
                              entryPoint: environment.entry_point || [""],
                            },
                          })
                        }
                        schema={plugin.data.schema}
                        disabled={!editable}
                        inputIds={(root.inputs || []).map(
                          (v: { id: string }) => v.id,
                        )}
                        inLoop={parsed.tasks.some(
                          (v) =>
                            v.type === "io.kestra.plugin.core.flow.Loop" &&
                            v.path.length < task.path.length &&
                            v.path.every((part, i) => part === task.path[i]),
                        )}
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
                          <Button
                            key={key}
                            variant="outline"
                            size="sm"
                            disabled={!editable}
                            onClick={() => openTaskPicker([...task.path, key])}
                          >
                            <Plus className="size-3" />
                            {t("wb.branch_" + key)}
                          </Button>
                        ))}
                    </div>
                    <Button
                      variant="link"
                      size="sm"
                      className="h-auto whitespace-normal px-0 text-left"
                      onClick={() => showMode("yaml")}
                    >
                      {t("wb.advancedSource")}
                    </Button>
                    {plugin.data && (
                      <details className="border-t pt-3">
                        <summary className="cursor-pointer text-xs font-medium">
                          {t("wb.pluginHelp")}
                        </summary>
                        <div className="mt-3 break-words text-xs leading-5 text-muted-foreground [&_pre]:overflow-x-auto [&_a]:text-primary">
                          <ReactMarkdown skipHtml>
                            {plugin.data.documentation_markdown
                              .replace(/^---[\s\S]*?---/, "")
                              .replace(/!\[[^\]]*\]\([^)]*\)/g, "")}
                          </ReactMarkdown>
                        </div>
                      </details>
                    )}
                  </>
                ) : (
                  <p className="text-sm text-muted-foreground">
                    {t("wb.noSelection")}
                  </p>
                )}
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
      <Dialog open={taskPicker} onOpenChange={setTaskPicker}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("wb.addTask")}</DialogTitle>
            <DialogDescription>
              {t("wb.addTaskHint")}
              <span className="mt-2 block font-medium">
                {t("wb.addTo", {
                  target:
                    (parsed.tasks.find(
                      (v) =>
                        taskKey(v.path) === taskKey(pickerTarget.slice(0, -1)),
                    )?.id || String(root.id || "Flow")) +
                    " · " +
                    t("wb.branch_" + pickerTarget.at(-1)),
                })}
              </span>
            </DialogDescription>
          </DialogHeader>
          {pickerTarget.length === 1 && (
            <div className="flex flex-wrap gap-2">
              {["tasks", "errors", "finally"].map((key) => (
                <Button
                  key={key}
                  size="sm"
                  variant={pickerTarget[0] === key ? "secondary" : "outline"}
                  onClick={() => setPickerTarget([key])}
                >
                  {t("wb.branch_" + key)}
                </Button>
              ))}
            </div>
          )}
          {taskPlugins.some((p) => p.isPending) && (
            <Skeleton className="h-12" />
          )}
          {["scripts", "control", "utilities"].map((group) => (
            <section key={group} className="space-y-2">
              <h3 className="text-xs font-semibold">{t("wb." + group)}</h3>
              <div className="grid gap-2 sm:grid-cols-2">
                {taskChoices.map(
                  (choice, i) =>
                    choice.group === group && (
                      <div key={choice.type}>
                        <Button
                          disabled={!editable || !taskPlugins[i].data}
                          variant="outline"
                          className="h-auto w-full justify-start whitespace-normal p-3 text-left"
                          onClick={() => {
                            add(choice.type, pickerTarget);
                            setTaskPicker(false);
                          }}
                        >
                          {choice.group === "scripts" ? (
                            <Terminal className="size-4 shrink-0" />
                          ) : (
                            <GitBranch className="size-4 shrink-0" />
                          )}
                          <span>{t("wb." + choice.label)}</span>
                        </Button>
                        {taskPlugins[i].error && (
                          <ErrorNotice
                            error={taskPlugins[i].error}
                            retry={() => void taskPlugins[i].refetch()}
                          />
                        )}
                      </div>
                    ),
                )}
              </div>
            </section>
          ))}
        </DialogContent>
      </Dialog>
      <Dialog open={settingsOpen} onOpenChange={setSettingsOpen}>
        <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>{t("wb.flowSettings")}</DialogTitle>
            <DialogDescription>{t("wb.settingsHint")}</DialogDescription>
          </DialogHeader>
          <FlowSettings
            source={source}
            project={project}
            namespace={context.namespace}
            disabled={!editable}
            patch={patch}
            onCode={() => {
              setSettingsOpen(false);
              showMode("yaml", true);
            }}
          />
        </DialogContent>
      </Dialog>
      <Dialog open={discardPrompt} onOpenChange={setDiscardPrompt}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("wb.discardDraft")}</DialogTitle>
            <DialogDescription>{t("wb.discardDraftHint")}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDiscardPrompt(false)}>
              {t("wb.cancel")}
            </Button>
            <Button
              variant="destructive"
              onClick={() => {
                const next = base?.source || freshFlow(context.namespace);
                sessionStorage.removeItem(draftKey);
                change(next);
                setSelected(
                  taskKey(
                    flowDocument(next).tasks.find((t) => scriptField(t.type))
                      ?.path || [],
                  ),
                );
                setDiscardPrompt(false);
              }}
            >
              {t("wb.discardDraft")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog
        open={review}
        onOpenChange={(v) => {
          if (!save.isPending) {
            setReview(v);
            if (!v) setRunAfterSave(false);
          }
        }}
      >
        <DialogContent className="sm:max-w-6xl">
          <DialogHeader>
            <DialogTitle>
              {t(runAfterSave ? "wb.saveAndRun" : "wb.diff")}
            </DialogTitle>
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
              onClick={() => {
                setReview(false);
                setRunAfterSave(false);
              }}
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
          onClose={() => {
            setRunning(false);
            setParams(
              (p) => {
                p.delete("run_revision");
                return p;
              },
              { replace: true },
            );
          }}
          source={base}
          draftPending={dirty}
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
      {trialOpen && task && scriptProperty && (
        <ScriptTrial
          key={project + task.id}
          source={source}
          task={task}
          project={project}
          canStop={can("autojobs.execution.manage")}
          onClose={() => setTrialOpen(false)}
        />
      )}
      <FileRevisionPicker
        open={filePicker}
        onClose={() => setFilePicker(false)}
        onPick={bindFile}
        scriptOnly
      />
    </>
  );
}

function TaskIdentity({
  id,
  disabled,
  onApply,
}: {
  id: string;
  disabled: boolean;
  onApply: (value: string) => void;
}) {
  const { t } = useTranslation();
  const [value, setValue] = useState(id);
  useEffect(() => setValue(id), [id]);
  return (
    <Field label={t("wb.task")} help={t("wb.taskIdHint")}>
      <Input
        value={value}
        disabled={disabled}
        onChange={(e) => setValue(e.target.value)}
        onBlur={() => {
          if (value !== id) onApply(value);
        }}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.currentTarget.blur();
          }
        }}
      />
    </Field>
  );
}
