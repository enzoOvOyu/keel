import { FlowErrorNotice as ErrorNotice } from "./Notice";
import { useEffect, useRef, useState } from "react";
import { useQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";
import { api, unwrap, APIError } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Link,
  projectFromURL,
  useLocation,
  useNavigate,
  useSearchParams,
} from "@/routing";
import {
  Activity,
  Clock,
  Download,
  FileCode2,
  RefreshCw,
  Sparkles,
  CircleCheck,
  CircleAlert,
} from "lucide-react";
import { Collection, DateValue } from "../admin/common";
import { WBHeader, type WorkbenchProps } from "./Workbench";
import { FlowCanvas } from "./FlowCanvas";
import { CodeEditor } from "./CodeEditor";
export const isActiveState = (value: string) =>
  ["CREATED", "QUEUED", "RUNNING", "RETRYING", "RESTARTED", "KILLING"].includes(
    value,
  );
export function NativeState({ value }: { value: string }) {
  const { t } = useTranslation();
  const labels: Record<string, string> = {
    SUCCESS: "success",
    FAILED: "failed",
    RUNNING: "running",
    CREATED: "queued",
    QUEUED: "queued",
    RETRYING: "running",
    PAUSED: "paused",
    KILLED: "cancelled",
    WARNING: "warning",
  };
  return (
    <Badge
      variant="outline"
      className={
        "gap-1.5 " +
        (value === "SUCCESS"
          ? "text-success border-success/20 bg-success-subtle"
          : value === "FAILED"
            ? "text-destructive border-destructive/20"
            : value === "WARNING"
              ? "text-warning"
              : "text-muted-foreground")
      }
    >
      {value === "SUCCESS" ? (
        <CircleCheck className="size-3" />
      ) : value === "FAILED" ? (
        <CircleAlert className="size-3" />
      ) : (
        <Activity className="size-3" />
      )}
      {labels[value] && <span>{t("flows." + labels[value])}</span>}
      <span className="font-mono text-xs">{value}</span>
    </Badge>
  );
}
export function ExecutionCenter(props: WorkbenchProps) {
  const { pathname } = useLocation();
  const project = projectFromURL();
  const id = pathname.match(/^\/flows\/runs\/([^/]+)$/)?.[1];
  return id ? <RunDetail key={project + id} id={id} {...props} /> : <RunList />;
}
function RunList() {
  const { t } = useTranslation();
  const project = projectFromURL()!;
  const [params, setParams] = useSearchParams();
  const cursor = params.get("cursor") || undefined;
  const state = params.get("state") || undefined;
  const flow = params.get("flow") || undefined;
  const [search, setSearch] = useState(flow || "");
  const query = useQuery({
    queryKey: ["flows-wb", project, "runs", state, flow, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { flow_id: flow, native_state: state, cursor, limit: 40 },
          },
        }),
      ),
    refetchInterval: (q) =>
      q.state.data?.items.some((r) => isActiveState(r.native_state))
        ? 5000
        : false,
    refetchIntervalInBackground: false,
  });
  return (
    <>
      <WBHeader title={t("wb.center")}>
        <Button
          size="sm"
          variant="outline"
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          <RefreshCw className="size-4" />
          {t("wb.refresh")}
        </Button>
      </WBHeader>
      <form
        className="mb-4 flex flex-wrap gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          setParams((p) => {
            p.set("flow", search);
            p.delete("cursor");
            return p;
          });
        }}
      >
        <Input
          value={search}
          className="max-w-xs"
          placeholder={t("wb.flowName")}
          aria-label={t("wb.flowName")}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Button variant="outline">{t("p1.searchAction")}</Button>
        <Select
          value={state || "all"}
          onValueChange={(value) =>
            setParams((p) => {
              if (value === "all") p.delete("state");
              else p.set("state", value);
              p.delete("cursor");
              return p;
            })
          }
        >
          <SelectTrigger className="w-44" aria-label={t("wb.state")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">
              {t("wb.state")} · {t("flows.all")}
            </SelectItem>
            {[
              "RUNNING",
              "SUCCESS",
              "FAILED",
              "PAUSED",
              "KILLED",
              "WARNING",
            ].map((v) => (
              <SelectItem key={v} value={v}>
                {v}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </form>
      <Collection
        query={query}
        columns={[
          {
            accessorKey: "flow_id",
            header: t("wb.execution"),
            cell: ({ row }) => (
              <Link
                to={"/flows/runs/" + row.original.execution_id}
                className="block py-1 hover:text-primary"
              >
                <span className="font-medium">{row.original.flow_id}</span>
                <span className="mt-1 block font-mono text-xs text-muted-foreground">
                  {row.original.execution_id}
                </span>
              </Link>
            ),
          },
          {
            accessorKey: "native_state",
            header: t("wb.state"),
            cell: ({ row }) => (
              <NativeState value={row.original.native_state} />
            ),
          },
          {
            accessorKey: "flow_revision",
            header: t("wb.revision"),
            cell: ({ row }) => (
              <span className="font-mono text-xs">
                r{row.original.flow_revision}
              </span>
            ),
          },
          {
            accessorKey: "started_at",
            header: t("wb.started"),
            cell: ({ row }) => <DateValue value={row.original.started_at} />,
          },
          {
            accessorKey: "duration_ms",
            header: t("wb.duration"),
            cell: ({ row }) => (
              <span className="font-mono text-xs">
                {row.original.duration_ms === null
                  ? "—"
                  : (row.original.duration_ms / 1000).toFixed(2) + "s"}
              </span>
            ),
          },
        ]}
      />
      <div className="mt-4 flex justify-end gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={!cursor}
          onClick={() =>
            setParams((p) => {
              p.delete("cursor");
              return p;
            })
          }
        >
          {t("p1.first")}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={!query.data?.has_more}
          onClick={() =>
            setParams((p) => {
              p.set("cursor", query.data!.next_cursor!);
              return p;
            })
          }
        >
          {t("wb.next")}
        </Button>
      </div>
    </>
  );
}
function RunDetail({ id, can }: WorkbenchProps & { id: string }) {
  const { t } = useTranslation();
  const project = projectFromURL()!;
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const selected = params.get("task_run_id") || undefined;
  const taskId = params.get("task_id") || undefined;
  const [view, setView] = useState("graph");
  const [tab, setTab] = useState(params.get("tab") || "logs");
  const [cursor, setCursor] = useState<string>();
  const [taskCursor, setTaskCursor] = useState<string>();
  const [level, setLevel] = useState<string>();
  const [action, setAction] = useState<string>();
  const actionKey = useRef(crypto.randomUUID());
  const query = useQuery({
    queryKey: ["flows-wb", project, "execution", id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
          },
        }),
      ),
    refetchInterval: (q) =>
      q.state.data && isActiveState(q.state.data.summary.native_state)
        ? 3000
        : false,
    refetchIntervalInBackground: false,
  });
  const nativeState = query.data?.summary.native_state;
  const active = !!nativeState && isActiveState(nativeState);
  const tasks = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "task-runs",
      id,
      taskId,
      taskCursor,
      nativeState,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/task-runs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { limit: 50, task_id: taskId, cursor: taskCursor },
          },
        }),
      ),
    refetchInterval: active ? 3000 : false,
    refetchIntervalInBackground: false,
  });
  const graph = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "execution-graph",
      id,
      query.data?.summary.native_state,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/graph", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
          },
        }),
      ),
    enabled: !!query.data && view === "graph",
    refetchOnWindowFocus: false,
  });
  const logs = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "logs",
      id,
      selected,
      level,
      cursor,
      nativeState,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/logs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { task_run_id: selected, level, cursor, limit: 50 },
          },
        }),
      ),
    enabled: !!query.data && tab === "logs",
    refetchInterval: active ? 3000 : false,
    refetchIntervalInBackground: false,
  });
  const outputs = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "outputs",
      id,
      selected,
      cursor,
      nativeState,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/outputs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { task_run_id: selected, cursor, limit: 50 },
          },
        }),
      ),
    enabled: !!query.data && tab === "outputs",
  });
  const source = useQuery({
    queryKey: ["flows-wb", project, "execution-source", id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/source", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
          },
        }),
      ),
    enabled: !!query.data && (tab === "source" || tab === "inputs"),
  });
  const files = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "output-files",
      id,
      selected,
      cursor,
      nativeState,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/files", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { limit: 50, cursor, task_run_id: selected },
          },
        }),
      ),
    enabled: !!query.data && (tab === "files" || tab === "targets"),
  });
  const resultFile = files.data?.items.find((f) => f.name === "result.json");
  const targets = useQuery({
    queryKey: ["flows-wb", project, "target-results", id, resultFile?.file_ref],
    queryFn: async ({ signal }) => {
      const r = await api.GET(
        "/flows/workbench/executions/{execution_id}/file",
        {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { file_ref: resultFile!.file_ref },
          },
          parseAs: "text",
        },
      );
      return JSON.parse(unwrap(r)) as {
        targets?: {
          target_id: string;
          status: string;
          exit_code?: number;
          error_summary?: string;
          stdout_file?: string;
          stderr_file?: string;
        }[];
      };
    },
    enabled: tab === "targets" && !!resultFile,
  });
  const control = useMutation({
    mutationFn: async (name: string) =>
      unwrap(
        await api.POST("/flows/workbench/executions/{execution_id}/actions", {
          params: {
            header: {
              "X-Project-ID": project,
              "X-CSRF-Token": "",
              "Idempotency-Key": actionKey.current,
            },
            path: { execution_id: id },
          },
          body: {
            action:
              name as components["schemas"]["WorkbenchExecutionAction"]["action"],
            flow_revision: query.data!.summary.flow_revision,
          },
        }),
      ),
    onSuccess: (v) => {
      if (v.dispatch_state === "failed")
        throw new APIError(
          "EXECUTION_ACTION_FAILED",
          v.message || "Execution action failed",
        );
      if (v.dispatch_state === "unknown" || v.dispatch_state === "accepted")
        return;
      setAction(undefined);
      if (v.result_execution_id && v.result_execution_id !== id)
        navigate("/flows/runs/" + v.result_execution_id);
      else {
        void query.refetch();
        void tasks.refetch();
        void graph.refetch();
      }
    },
  });
  useEffect(() => {
    if (
      !selected &&
      query.data?.task_run_count === 1 &&
      tasks.data?.items.length === 1
    ) {
      const run = tasks.data.items[0];
      setParams(
        (p) => {
          p.set("task_run_id", run.task_run_id);
          p.set("task_id", run.task_id);
          return p;
        },
        { replace: true },
      );
    }
  }, [selected, query.data?.task_run_count, tasks.data, setParams]);
  const summary = query.data?.summary;
  const selectedTask = tasks.data?.items.find(
    (v) => v.task_run_id === selected,
  );
  const choose = (run: { task_run_id: string; task_id: string }) => {
    setParams(
      (p) => {
        p.set("task_run_id", run.task_run_id);
        p.set("task_id", run.task_id);
        return p;
      },
      { replace: true },
    );
    setCursor(undefined);
  };
  const download = async (fileRef: string, name: string) => {
    const r = await api.GET("/flows/workbench/executions/{execution_id}/file", {
      params: {
        header: { "X-Project-ID": project },
        path: { execution_id: id },
        query: { file_ref: fileRef },
      },
      parseAs: "blob",
    });
    const url = URL.createObjectURL(unwrap(r));
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    a.click();
    URL.revokeObjectURL(url);
  };
  return (
    <>
      <WBHeader
        title={summary?.flow_id || t("wb.execution")}
        back={
          query.data?.parent_execution_id
            ? "/flows/runs/" + query.data.parent_execution_id
            : "/flows/runs"
        }
      >
        {summary && (
          <>
            <NativeState value={summary.native_state} />
            <Badge variant="outline">r{summary.flow_revision}</Badge>
            <Button size="sm" variant="outline" asChild>
              <Link to={"/flows/studio/" + encodeURIComponent(summary.flow_id)}>
                <FileCode2 className="size-4" />
                {t("wb.open")}
              </Link>
            </Button>
            {can("autojobs.execution.manage") &&
              summary.capabilities
                .filter((c) => c.available)
                .map((c) => (
                  <Button
                    key={c.name}
                    variant="outline"
                    size="sm"
                    onClick={() => {
                      actionKey.current = crypto.randomUUID();
                      control.reset();
                      setAction(c.name);
                    }}
                  >
                    {t("wb." + c.name)}
                  </Button>
                ))}
          </>
        )}
      </WBHeader>
      <ErrorNotice
        error={query.error || tasks.error || graph.error || control.error}
      />
      <div className="mb-4 flex flex-wrap items-center gap-5 text-xs text-muted-foreground">
        <span className="font-mono">{id}</span>
        <span className="flex items-center gap-1.5">
          <Clock className="size-3.5" />
          <DateValue value={summary?.started_at} />
        </span>
        {summary?.duration_ms !== null &&
          summary?.duration_ms !== undefined && (
            <span>{(summary.duration_ms / 1000).toFixed(2)}s</span>
          )}
      </div>
      <ChildExecutions
        parent={id}
        state={nativeState}
        enabled={
          !!graph.data?.nodes.some((node) => {
            const type = (
              node.native_attributes as { task?: { type?: string } }
            )?.task?.type;
            return (
              type === "io.kestra.plugin.core.flow.Loop" ||
              type === "io.kestra.plugin.core.flow.Subflow"
            );
          })
        }
      />
      <div className="flex h-[calc(100dvh-275px)] min-h-[650px] overflow-hidden rounded-xl border bg-surface">
        <aside className="flex w-64 shrink-0 flex-col border-r bg-muted/10">
          <div className="flex h-12 items-center justify-between border-b px-3 text-xs font-semibold">
            <span>
              {t("wb.taskRuns")} · {query.data?.task_run_count ?? "—"}
            </span>
            {taskId && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => {
                  setParams((p) => {
                    p.delete("task_id");
                    p.delete("task_run_id");
                    return p;
                  });
                  setTaskCursor(undefined);
                }}
              >
                {t("wb.allTasks")}
              </Button>
            )}
          </div>
          <div className="flex-1 overflow-y-auto p-2">
            {tasks.data?.items.map((run) => (
              <button
                key={run.task_run_id}
                className={
                  "mb-1 w-full rounded-lg border p-3 text-left transition-colors " +
                  (selected === run.task_run_id
                    ? "border-primary/30 bg-primary/5"
                    : "border-transparent hover:bg-muted")
                }
                onClick={() => choose(run)}
              >
                <span className="block truncate text-sm font-medium">
                  {run.task_id}
                </span>
                <span className="mt-2 flex items-center justify-between gap-2">
                  <NativeState value={run.native_state} />
                  <span className="font-mono text-xs text-muted-foreground">
                    {run.value ?? run.iteration ?? ""}
                  </span>
                </span>
              </button>
            ))}
          </div>
          <div className="flex justify-end gap-1 border-t p-2">
            <Button
              variant="ghost"
              size="sm"
              disabled={!taskCursor}
              onClick={() => setTaskCursor(undefined)}
            >
              {t("p1.first")}
            </Button>
            <Button
              variant="ghost"
              size="sm"
              disabled={!tasks.data?.has_more}
              onClick={() =>
                setTaskCursor(tasks.data?.next_cursor || undefined)
              }
            >
              {t("wb.next")}
            </Button>
          </div>
        </aside>
        <main className="flex min-w-0 flex-1 flex-col">
          <div className="flex h-12 items-center justify-between border-b px-3">
            <Tabs value={view} onValueChange={setView}>
              <TabsList className="h-8">
                <TabsTrigger value="graph">{t("wb.canvas")}</TabsTrigger>
                <TabsTrigger value="timeline">{t("wb.timeline")}</TabsTrigger>
              </TabsList>
            </Tabs>
            {selected && can("flows.manage") && (
              <Button size="sm" variant="ghost" asChild>
                <Link
                  to={
                    "/flows/studio/" +
                    encodeURIComponent(summary?.flow_id || "") +
                    "?fix_execution_id=" +
                    id +
                    "&task_run_id=" +
                    selected
                  }
                >
                  <Sparkles className="size-4 text-primary" />
                  {t("wb.fix")}
                </Link>
              </Button>
            )}
          </div>
          <div className="min-h-44 flex-1">
            {view === "graph" ? (
              <FlowCanvas
                graph={graph.data}
                selected={selectedTask?.task_id}
                selectedTaskRun={selected}
                onSelect={(task, run) => {
                  setParams((p) => {
                    p.set("task_id", task);
                    if (run) p.set("task_run_id", run);
                    else p.delete("task_run_id");
                    return p;
                  });
                  setTaskCursor(undefined);
                }}
              />
            ) : (
              <div className="h-full overflow-y-auto p-5">
                {(selectedTask ? [selectedTask] : tasks.data?.items || []).map(
                  (run) => (
                    <div
                      className="mb-4 rounded-lg border p-3"
                      key={run.task_run_id}
                    >
                      <div className="flex items-center justify-between">
                        <button
                          className="text-sm font-medium hover:text-primary"
                          onClick={() => choose(run)}
                        >
                          {run.task_id}
                        </button>
                        <NativeState value={run.native_state} />
                      </div>
                      <ol className="mt-3 flex flex-wrap gap-3">
                        {run.histories.map((h, i) => (
                          <li
                            key={i}
                            className="border-l-2 border-primary/30 pl-3 text-xs"
                          >
                            <span>{h.state}</span>
                            <div className="mt-1 text-muted-foreground">
                              <DateValue value={h.at} />
                            </div>
                          </li>
                        ))}
                      </ol>
                      <div className="mt-2 text-xs text-muted-foreground">
                        {t("wb.attempts")}: {run.attempts.length}
                      </div>
                    </div>
                  ),
                )}
              </div>
            )}
          </div>
          <div className="flex h-[330px] shrink-0 flex-col border-t">
            <div className="flex min-h-11 flex-wrap items-center justify-between gap-2 border-b px-3">
              <Tabs
                value={tab}
                onValueChange={(v) => {
                  setTab(v);
                  setCursor(undefined);
                  setParams(
                    (p) => {
                      p.set("tab", v);
                      return p;
                    },
                    { replace: true },
                  );
                }}
              >
                <TabsList className="h-8 bg-transparent">
                  {[
                    "logs",
                    "inputs",
                    "outputs",
                    "files",
                    "targets",
                    "source",
                  ].map((v) => (
                    <TabsTrigger className="text-xs" key={v} value={v}>
                      {t("wb." + v)}
                    </TabsTrigger>
                  ))}
                </TabsList>
              </Tabs>
              <Button
                size="icon"
                variant="ghost"
                className="size-7"
                aria-label={t("wb.refresh")}
                onClick={() => {
                  void query.refetch();
                  if (tab === "logs") void logs.refetch();
                  if (tab === "outputs") void outputs.refetch();
                  if (tab === "files") void files.refetch();
                }}
              >
                <RefreshCw className="size-3.5" />
              </Button>
            </div>
            <div className="min-h-0 flex-1 overflow-auto">
              {tab === "logs" ? (
                <>
                  <ErrorNotice error={logs.error} />
                  <div className="sticky top-0 flex justify-end gap-2 border-b bg-surface px-3 py-2">
                    <Select
                      value={level || "all"}
                      onValueChange={(v) => {
                        setLevel(v === "all" ? undefined : v);
                        setCursor(undefined);
                      }}
                    >
                      <SelectTrigger
                        className="h-7 w-32 text-xs"
                        aria-label={t("wb.logs")}
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="all">{t("wb.logs")}</SelectItem>
                        {["TRACE", "DEBUG", "INFO", "WARN", "ERROR"].map(
                          (v) => (
                            <SelectItem key={v} value={v}>
                              {v}
                            </SelectItem>
                          ),
                        )}
                      </SelectContent>
                    </Select>
                  </div>
                  {logs.data?.items.length ? (
                    logs.data.items.map((log, i) => (
                      <div
                        className="flex items-start gap-3 border-b border-border/40 px-4 py-2 font-mono text-xs"
                        key={i}
                      >
                        <time className="shrink-0 text-muted-foreground">
                          {new Date(log.timestamp).toLocaleTimeString()}
                        </time>
                        <span
                          className={
                            "w-10 shrink-0 " +
                            (log.level === "ERROR"
                              ? "text-destructive"
                              : "text-muted-foreground")
                          }
                        >
                          {log.level}
                        </span>
                        <pre className="whitespace-pre-wrap break-all leading-5">
                          {log.message}
                        </pre>
                      </div>
                    ))
                  ) : (
                    <p className="p-5 text-sm text-muted-foreground">
                      {t("wb.noLogs")}
                    </p>
                  )}
                </>
              ) : tab === "inputs" ? (
                <pre className="p-4 font-mono text-xs leading-6">
                  {JSON.stringify(query.data?.inputs || {}, null, 2)}
                </pre>
              ) : tab === "outputs" ? (
                <>
                  <ErrorNotice error={outputs.error} />
                  {outputs.data?.items.length ? (
                    outputs.data.items.map((v) => (
                      <details
                        key={v.path}
                        className="border-b px-4 py-3 text-xs"
                      >
                        <summary className="cursor-pointer font-mono">
                          {v.path}{" "}
                          <span className="text-muted-foreground">
                            {v.value_type}
                          </span>
                        </summary>
                        <pre className="mt-2 whitespace-pre-wrap break-all font-mono">
                          {JSON.stringify(v.value, null, 2)}
                        </pre>
                      </details>
                    ))
                  ) : (
                    <p className="p-5 text-sm text-muted-foreground">
                      {t("wb.noOutputs")}
                    </p>
                  )}
                </>
              ) : tab === "source" ? (
                <CodeEditor
                  language="yaml"
                  value={source.data?.source || ""}
                  options={{ readOnly: true }}
                />
              ) : tab === "files" ? (
                <>
                  <ErrorNotice error={files.error} />
                  {files.data?.items.map((file) => (
                    <div
                      className="flex items-center justify-between border-b px-4 py-3"
                      key={file.file_ref}
                    >
                      <span className="font-mono text-xs">{file.name}</span>
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => void download(file.file_ref, file.name)}
                      >
                        <Download className="size-3.5" />
                        {t("wb.download")}
                      </Button>
                    </div>
                  ))}
                  {!files.data?.items.length && (
                    <p className="p-5 text-sm text-muted-foreground">
                      {t("wb.noFiles")}
                    </p>
                  )}
                </>
              ) : (
                <>
                  <ErrorNotice error={targets.error || files.error} />
                  {targets.data?.targets?.length ? (
                    <table className="w-full text-left text-xs">
                      <thead className="border-b">
                        <tr>
                          {[
                            t("wb.targets"),
                            t("wb.status"),
                            "Exit Code",
                            t("wb.logs"),
                          ].map((v) => (
                            <th className="px-4 py-2 font-medium" key={v}>
                              {v}
                            </th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {targets.data.targets.map((target, i) => (
                          <tr key={i} className="border-b">
                            <td className="px-4 py-2 font-mono">
                              {target.target_id}
                            </td>
                            <td className="px-4 py-2">{target.status}</td>
                            <td className="px-4 py-2 font-mono">
                              {target.exit_code ?? "—"}
                            </td>
                            <td className="px-4 py-2">
                              {target.error_summary || ""}
                              {[target.stdout_file, target.stderr_file]
                                .filter(Boolean)
                                .map((name) => {
                                  const file = files.data?.items.find(
                                    (f) => f.name === name,
                                  );
                                  return file ? (
                                    <Button
                                      size="sm"
                                      variant="ghost"
                                      key={name}
                                      onClick={() =>
                                        void download(file.file_ref, file.name)
                                      }
                                    >
                                      {name}
                                    </Button>
                                  ) : null;
                                })}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  ) : (
                    <p className="p-5 text-sm text-muted-foreground">
                      {t("wb.resultUnknown")}
                    </p>
                  )}
                </>
              )}
            </div>
            {(tab === "logs" || tab === "outputs" || tab === "files") && (
              <div className="flex justify-end gap-2 border-t px-3 py-2">
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={!cursor}
                  onClick={() => setCursor(undefined)}
                >
                  {t("p1.first")}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={
                    !(
                      tab === "logs"
                        ? logs.data
                        : tab === "outputs"
                          ? outputs.data
                          : files.data
                    )?.has_more
                  }
                  onClick={() =>
                    setCursor(
                      (tab === "logs"
                        ? logs.data
                        : tab === "outputs"
                          ? outputs.data
                          : files.data
                      )?.next_cursor || undefined,
                    )
                  }
                >
                  {t("wb.next")}
                </Button>
              </div>
            )}
          </div>
        </main>
      </div>
      <Dialog
        open={!!action}
        onOpenChange={(v) => {
          if (!v && !control.isPending) setAction(undefined);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("wb.actionTitle")}</DialogTitle>
            <DialogDescription>
              {t("wb." + action)} · {summary?.flow_id} · r
              {summary?.flow_revision}
            </DialogDescription>
          </DialogHeader>
          <ErrorNotice error={control.error} />
          {(control.data?.dispatch_state === "unknown" ||
            control.data?.dispatch_state === "accepted") && (
            <p className="text-sm text-muted-foreground">{t("wb.uncertain")}</p>
          )}
          <DialogFooter>
            <Button
              variant="outline"
              disabled={control.isPending}
              onClick={() => setAction(undefined)}
            >
              {t("wb.cancel")}
            </Button>
            <Button
              disabled={control.isPending}
              onClick={() => control.mutate(action!)}
            >
              {t("wb." + action)}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

function ChildExecutions({
  parent,
  state,
  enabled,
}: {
  parent: string;
  state?: string;
  enabled: boolean;
}) {
  const { t } = useTranslation();
  const project = projectFromURL()!;
  const [cursor, setCursor] = useState<string>();
  const query = useQuery({
    queryKey: ["flows-wb", project, "child-executions", parent, state, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { parent_execution_id: parent, limit: 10, cursor },
          },
        }),
      ),
    enabled,
    refetchInterval: state && isActiveState(state) ? 3000 : false,
    refetchIntervalInBackground: false,
  });
  if (!enabled) return null;
  return (
    <details open className="mb-4 rounded-xl border bg-surface">
      <summary className="cursor-pointer px-4 py-3 text-sm font-semibold">
        {t("wb.children")}
      </summary>
      <div className="border-t p-3">
        <Collection
          query={query}
          columns={[
            {
              accessorKey: "iteration_value",
              header: t("wb.iteration"),
              cell: ({ row }) => (
                <Link
                  className="font-medium text-primary hover:underline"
                  to={"/flows/runs/" + row.original.execution_id}
                >
                  {row.original.iteration_value ?? row.original.execution_id}
                </Link>
              ),
            },
            {
              accessorKey: "native_state",
              header: t("wb.state"),
              cell: ({ row }) => (
                <NativeState value={row.original.native_state} />
              ),
            },
            {
              accessorKey: "started_at",
              header: t("wb.started"),
              cell: ({ row }) => <DateValue value={row.original.started_at} />,
            },
          ]}
        />
        <div className="mt-2 flex justify-end gap-2">
          {cursor && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => setCursor(undefined)}
            >
              {t("wb.back")}
            </Button>
          )}
          {query.data?.has_more && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => setCursor(query.data?.next_cursor ?? undefined)}
            >
              {t("wb.next")}
            </Button>
          )}
        </div>
      </div>
    </details>
  );
}
