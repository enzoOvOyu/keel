import "./executionI18n";
import { ExecutionHistory } from "./ExecutionHistory";
import { ExecutionResults } from "./ExecutionResults";
import { ExecutionLogs } from "./ExecutionLogs";
import { ExecutionLifecycle } from "./ExecutionLifecycle";
import "./lifecycleI18n";
import { NativeState, isActiveState } from "./ExecutionState";
import { FlowErrorNotice as ErrorNotice } from "./Notice";
import { useEffect, useRef, useState } from "react";
import { useQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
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
import { Download, FileCode2 } from "lucide-react";
import { Collection, DateValue } from "../admin/common";
import { WBHeader, type WorkbenchProps } from "./Workbench";
import { FlowCanvas } from "./FlowCanvas";
import { CodeEditor } from "./CodeEditor";
export function ExecutionCenter(props: WorkbenchProps) {
  const { pathname } = useLocation();
  const project = projectFromURL();
  const id = pathname.match(/^\/flows\/runs\/([^/]+)$/)?.[1];
  return id ? (
    <RunDetail key={project + id} id={id} {...props} />
  ) : (
    <ExecutionHistory />
  );
}
function RunDetail({ id, can }: WorkbenchProps & { id: string }) {
  const { t } = useTranslation();
  const project = projectFromURL()!;
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const selected = params.get("task_run_id") || undefined;
  const taskId = params.get("task_id") || undefined;
  const tab =
    params.get("tab") ||
    (params.get("view") === "timeline"
      ? "lifecycle"
      : params.get("view") === "graph"
        ? "graph"
        : "logs");
  const setTab = (value: string) =>
    setParams(
      (p) => {
        p.set("tab", value);
        p.delete("view");
        return p;
      },
      { replace: true },
    );
  const [cursor, setCursor] = useState<string>();
  const [taskCursor, setTaskCursor] = useState<string>();
  const [action, setAction] = useState<string>();
  const actionKey = useRef(crypto.randomUUID());
  const autoSelected = useRef(false);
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
    enabled: !!query.data && tab === "graph",
    refetchOnWindowFocus: false,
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
    enabled: !!query.data && tab === "source",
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
    enabled:
      !!query.data &&
      (tab === "results" || tab === "files" || tab === "targets"),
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
    enabled: (tab === "results" || tab === "targets") && !!resultFile,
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
      !autoSelected.current &&
      !selected &&
      query.data?.task_run_count === 1 &&
      tasks.data?.items.length === 1
    ) {
      autoSelected.current = true;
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
        p.set("tab", "logs");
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
        title={
          summary?.dispatch?.job_name ||
          summary?.dispatch?.task_key ||
          summary?.flow_id ||
          t("wb.execution")
        }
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
                    {t("lc.action." + c.name)}
                  </Button>
                ))}
          </>
        )}
      </WBHeader>
      <ErrorNotice
        error={query.error || tasks.error || graph.error || control.error}
      />
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3 text-xs text-muted-foreground">
        <span className="font-mono">
          {id} · r{summary?.flow_revision}
        </span>
        <span>{summary?.dispatch?.initiator_name}</span>
      </div>
      <div className="overflow-hidden rounded-xl border bg-surface">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-2">
          <Tabs
            value={tab}
            onValueChange={(value) => {
              setCursor(undefined);
              setTab(value);
            }}
          >
            <TabsList className="bg-transparent">
              <TabsTrigger value="logs">{t("wb.logs")}</TabsTrigger>
              <TabsTrigger value="lifecycle">{t("lc.lifecycle")}</TabsTrigger>
              <TabsTrigger value="results">{t("lc.results")}</TabsTrigger>
            </TabsList>
          </Tabs>
          <Select
            value={
              ["inputs", "outputs", "files", "source", "graph"].includes(tab)
                ? tab
                : "more"
            }
            onValueChange={setTab}
          >
            <SelectTrigger className="h-8 w-36" aria-label={t("lc.inspect")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="more" disabled>
                {t("lc.inspect")}
              </SelectItem>
              {["inputs", "outputs", "files", "source", "graph"].map(
                (value) => (
                  <SelectItem key={value} value={value}>
                    {value === "graph"
                      ? t("ec.advancedGraph")
                      : t("wb." + value)}
                  </SelectItem>
                ),
              )}
            </SelectContent>
          </Select>
        </div>
        {query.isPending ? (
          <div className="p-6">{t("lc.loading")}</div>
        ) : tab === "logs" ? (
          <ExecutionLogs
            project={project}
            executionId={id}
            state={nativeState}
            tasks={tasks.data}
            tasksError={tasks.error}
            selected={selected}
            selectedTaskId={taskId}
            onSelect={(task, run) => {
              setParams(
                (p) => {
                  p.delete("attempt");
                  if (task) p.set("task_id", task);
                  else p.delete("task_id");
                  if (run) p.set("task_run_id", run);
                  else p.delete("task_run_id");
                  return p;
                },
                { replace: true },
              );
              setTaskCursor(undefined);
            }}
            onNextTasks={(cursor) => setTaskCursor(cursor)}
          />
        ) : tab === "lifecycle" ? (
          <ExecutionLifecycle
            histories={query.data?.histories || []}
            tasks={tasks.data}
            error={tasks.error}
            onTask={choose}
            onNext={setTaskCursor}
          />
        ) : tab === "results" && summary ? (
          <>
            <ExecutionResults
              summary={summary}
              canReadJobs={can("autojobs.execution.read")}
              files={files.data?.items || []}
              targets={targets.data?.targets || []}
              resultsError={targets.error || files.error}
              onLogs={() => setTab("logs")}
            />
            <ChildExecutions parent={id} state={nativeState} enabled={true} />
          </>
        ) : tab === "graph" ? (
          <div className="h-[60vh]">
            <FlowCanvas
              graph={graph.data}
              selected={selectedTask?.task_id}
              selectedTaskRun={selected}
              onSelect={(task, run) => {
                setParams((p) => {
                  p.set("task_id", task);
                  if (run) p.set("task_run_id", run);
                  p.set("tab", "logs");
                  return p;
                });
                setTaskCursor(undefined);
              }}
            />
          </div>
        ) : (
          <div className="flex min-h-[55vh] flex-col">
            <div className="min-h-0 flex-1 overflow-auto">
              {tab === "inputs" ? (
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
              ) : null}
            </div>
            {(tab === "outputs" || tab === "files") && (
              <div className="flex justify-end gap-2 border-t p-2">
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
                    !(tab === "outputs" ? outputs.data : files.data)?.has_more
                  }
                  onClick={() =>
                    setCursor(
                      (tab === "outputs" ? outputs.data : files.data)
                        ?.next_cursor || undefined,
                    )
                  }
                >
                  {t("wb.next")}
                </Button>
              </div>
            )}
          </div>
        )}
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
              {t("lc.actionMeaning." + action)}
              <br />
              {summary?.flow_id} · r{summary?.flow_revision}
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
              {t("lc.action." + action)}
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
  if (
    !enabled ||
    (!query.isPending && !query.error && query.data?.items.length === 0)
  )
    return null;
  return (
    <details className="mb-4 rounded-xl border bg-surface">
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
