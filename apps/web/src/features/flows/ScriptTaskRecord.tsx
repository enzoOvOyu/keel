import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowLeft,
  ArrowRight,
  FileDown,
  Search,
  Sparkles,
} from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@keel/ui/components/tabs";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { useSearchParams } from "@/routing";
import { DateValue } from "../admin/common";
import { ExecutionLogs } from "./ExecutionLogs";
import { NativeState } from "./ExecutionState";
import { FlowErrorNotice } from "./Notice";
import "./scriptRecordI18n";
import "./batchI18n";

type Detail = components["schemas"]["ScriptBatchDetail"];
type RecordData = components["schemas"]["ScriptBatchRecord"];
type Presentation = components["schemas"]["ScriptBatchPresentation"];
type Unit = components["schemas"]["WorkbenchBatchTarget"];
const tabs = ["output", "input", "run"] as const;
const logParams = [
  "task_run_id",
  "task_id",
  "attempt",
  "log_q",
  "log_level",
  "log_exact",
];
const readRecord = async (
  project: string,
  batch: string,
  signal: AbortSignal,
  unit?: string,
) =>
  unwrap(
    await api.GET("/flows/script-batches/{batch_id}/record", {
      signal,
      params: {
        header: { "X-Project-ID": project },
        path: { batch_id: batch },
        query: { unit_id: unit },
      },
    }),
  );

export function ScriptTaskRecord({
  project,
  detail,
  fetching,
  canAnalyze,
}: {
  project: string;
  detail: Detail;
  fetching: boolean;
  canAnalyze: boolean;
}) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState(params.get("unit_q") || "");
  const progress = detail.progress;
  const selection = params.get("device");
  const rawTab = params.get("record");
  const tab = tabs.find((value) => rawTab === value) || "output";
  const batch = detail.summary.batch_id;
  const deployment = params.get("deployment_id");
  const parent = detail.execution;
  const reportUnit = detail.presentation?.task_output_unit_id;
  const rootOutput = useQuery({
    queryKey: [
      "record",
      project,
      deployment,
      parent?.execution_id,
      "outputs",
      parent?.native_state,
      undefined,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/outputs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: parent!.execution_id },
            query: { limit: 30 },
          },
        }),
      ),
    enabled: !!parent && !selection && !params.has("whole"),
    retry: false,
  });
  const defaultUnit =
    !params.has("whole") &&
    !reportUnit &&
    rootOutput.isSuccess &&
    !rootOutput.data.items.length
      ? (
          progress?.items.find((item) => item.status === "failed") ||
          progress?.items[0]
        )?.target_id
      : undefined;
  const unitID = selection || defaultUnit;
  const directory = progress?.items.find((item) => item.target_id === unitID);
  const shared = useQuery({
    queryKey: ["engineering-record", project, deployment, batch],
    queryFn: ({ signal }) => readRecord(project, batch, signal),
    enabled: tab === "input",
  });
  const unit = useQuery({
    queryKey: [
      "engineering-record",
      project,
      deployment,
      batch,
      unitID,
      directory?.native_state,
    ],
    queryFn: ({ signal }) => readRecord(project, batch, signal, unitID),
    enabled: !!unitID,
    refetchInterval: () => (directory && !directory.completed ? 3000 : false),
    retry: false,
  });
  const report = useQuery({
    queryKey: [
      "engineering-record",
      project,
      deployment,
      batch,
      reportUnit,
      parent?.native_state,
    ],
    queryFn: ({ signal }) => readRecord(project, batch, signal, reportUnit),
    enabled: !!reportUnit && !unitID && tab === "output",
    refetchInterval: () =>
      detail.summary.runtime?.status === "running" ? 3000 : false,
    retry: false,
  });
  const reportOutput = report.data?.unit?.script_output;
  const exact = unit.data?.unit || directory;
  const execution = unitID
    ? exact?.execution_id
    : detail.execution?.execution_id;
  const nativeState = unitID
    ? exact?.native_state
    : detail.execution?.native_state;
  const counts = progress?.counts;
  function select(id?: string) {
    setParams(
      (p) => {
        if (id) {
          p.set("device", id);
          p.delete("whole");
        } else {
          p.delete("device");
          p.set("whole", "1");
        }
        logParams.forEach((key) => p.delete(key));
        return p;
      },
      { replace: true },
    );
  }
  function setDirectory(
    key: "nodes" | "unit_q" | "unit_status",
    value?: string,
  ) {
    setParams(
      (p) => {
        if (key !== "nodes") p.delete("nodes");
        if (value) p.set(key, value);
        else p.delete(key);
        return p;
      },
      { replace: true },
    );
  }

  return (
    <section className="overflow-hidden rounded-xl border bg-surface">
      {counts && (
        <div
          className="flex flex-wrap items-center gap-x-5 gap-y-2 border-b bg-muted/20 px-4 py-2.5 text-sm tabular-nums sm:px-5"
          data-testid="batch-completion"
        >
          <strong>
            {t("scripts.nodesCompleted", {
              completed: counts.completed,
              total: counts.total,
            })}
          </strong>
          {(
            [
              "success",
              "failed",
              "running",
              "pending",
              "warning",
              "cancelled",
              "unknown",
            ] as const
          )
            .filter((status) => counts[status] > 0)
            .map((status) => (
              <span
                key={status}
                className={
                  status === "failed"
                    ? "font-medium text-destructive"
                    : "text-muted-foreground"
                }
              >
                {t("batch.status." + status)} {counts[status]}
              </span>
            ))}
        </div>
      )}
      <div
        className={
          progress && detail.summary.target_count > 1
            ? "grid lg:grid-cols-[minmax(14rem,18rem)_minmax(0,1fr)]"
            : ""
        }
      >
        {progress && detail.summary.target_count > 1 && (
          <aside
            aria-label={t("record.units")}
            className="border-b lg:border-b-0 lg:border-r"
          >
            <div className="space-y-2 border-b p-3">
              <h2 className="text-sm font-semibold">{t("record.units")}</h2>
              <form
                className="flex gap-1"
                onSubmit={(e) => {
                  e.preventDefault();
                  setDirectory("unit_q", search.trim());
                }}
              >
                <Input
                  type="search"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder={t("record.findUnit")}
                  aria-label={t("record.findUnit")}
                  className="h-8 min-w-0"
                />
                <Button
                  size="icon-sm"
                  variant="outline"
                  aria-label={t("p1.searchAction")}
                  title={t("p1.searchAction")}
                >
                  <Search className="size-4" />
                </Button>
              </form>
              {!!counts?.failed && (
                <Button
                  size="sm"
                  variant={params.get("unit_status") ? "secondary" : "ghost"}
                  aria-pressed={!!params.get("unit_status")}
                  onClick={() =>
                    setDirectory(
                      "unit_status",
                      params.get("unit_status") ? undefined : "failed",
                    )
                  }
                >
                  {t("record.failedOnly")}
                </Button>
              )}
            </div>
            <nav
              aria-label={t("record.scope")}
              aria-busy={fetching}
              className="max-h-64 overflow-auto lg:max-h-[36rem]"
            >
              <RecordNav
                label={t("record.wholeTask")}
                selected={!unitID}
                onClick={() => select()}
              />
              {progress.items.map((item) => (
                <RecordNav
                  key={item.target_id}
                  label={item.label}
                  status={item.status}
                  selected={unitID === item.target_id}
                  onClick={() => select(item.target_id)}
                />
              ))}
              {!progress.items.length && (
                <p className="px-3 py-3 text-xs text-muted-foreground">
                  {t("record.noUnits")}
                </p>
              )}
            </nav>
            {(progress.has_more || params.has("nodes")) && (
              <div className="flex items-center justify-between border-t p-2">
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={!params.has("nodes") || fetching}
                  onClick={() => setDirectory("nodes")}
                >
                  <ArrowLeft className="size-3.5" />
                  {t("p1.first")}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={!progress.has_more || fetching}
                  onClick={() =>
                    setDirectory("nodes", progress.next_cursor || undefined)
                  }
                >
                  {t("wb.next")}
                  <ArrowRight className="size-3.5" />
                </Button>
              </div>
            )}
          </aside>
        )}
        <div className="min-w-0 p-4 sm:p-5">
          <div className="mb-4 flex flex-wrap items-start justify-between gap-2">
            <div className="min-w-0">
              <h2 className="break-words text-base font-semibold">
                {unitID
                  ? exact?.label || unit.data?.input?.host || t("record.unit")
                  : t("record.wholeTask")}
              </h2>
              {exact && (
                <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <UnitStatus status={exact.status} />
                  {exact.exit_code != null && (
                    <span>
                      {t("scripts.exitCode")} {exact.exit_code}
                    </span>
                  )}
                  {exact.started_at && (
                    <span>
                      {t("batch.start")} <DateValue value={exact.started_at} />
                    </span>
                  )}
                  {exact.ended_at && (
                    <span>
                      {t("batch.end")} <DateValue value={exact.ended_at} />
                    </span>
                  )}
                </div>
              )}
            </div>
            {detail.summary.target_count === 1 &&
              progress?.items[0] &&
              (reportUnit || !!rootOutput.data?.items.length) && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    select(unitID ? undefined : progress.items[0].target_id)
                  }
                >
                  {unitID ? t("record.wholeTask") : progress.items[0].label}
                </Button>
              )}
            {execution && canAnalyze && (
              <LogAnalysis
                key={execution}
                project={project}
                batch={batch}
                unit={unitID}
              />
            )}
          </div>
          <FlowErrorNotice
            error={unit.error}
            retry={() => void unit.refetch()}
          />
          {exact?.error && (
            <p className="mb-4 whitespace-pre-wrap break-words rounded-md border border-destructive/20 bg-destructive/5 p-3 text-sm text-destructive">
              {exact.error}
            </p>
          )}
          <Tabs
            value={tab}
            onValueChange={(next) =>
              setParams(
                (p) => {
                  p.set("record", next);
                  return p;
                },
                { replace: true },
              )
            }
          >
            <TabsList aria-label={t("record.scope")}>
              {tabs.map((value) => (
                <TabsTrigger key={value} value={value}>
                  {t("record." + value)}
                </TabsTrigger>
              ))}
            </TabsList>
            <TabsContent value="output" className="mt-4 space-y-4">
              {!unitID && reportUnit && (
                <>
                  <FlowErrorNotice
                    error={report.error}
                    retry={() => void report.refetch()}
                  />
                  {report.isPending && <Skeleton className="h-24" />}
                  {reportOutput && (
                    <OutputValue
                      title={
                        detail.presentation?.title ||
                        t("record.structuredOutput")
                      }
                      value={reportOutput.data}
                      presentation={detail.presentation}
                    />
                  )}
                </>
              )}
              {unitID && unit.isPending ? (
                <Skeleton className="h-24" />
              ) : execution ? (
                <ExecutionRecordPane
                  key={execution}
                  project={project}
                  id={execution}
                  state={nativeState || undefined}
                  view="output"
                  unit={exact}
                  presentation={detail.presentation}
                  fallbackLogs={!reportOutput}
                />
              ) : (
                !unit.error && (
                  <p className="text-sm text-muted-foreground">
                    {detail.summary.message || t("record.noOutput")}
                  </p>
                )
              )}
            </TabsContent>
            <TabsContent value="input" className="mt-4">
              <FlowErrorNotice
                error={shared.error}
                retry={() => void shared.refetch()}
              />
              {shared.isPending || (!!unitID && unit.isPending) ? (
                <Skeleton className="h-24" />
              ) : (
                <RecordInput
                  shared={shared.data?.shared}
                  input={unit.data?.input}
                />
              )}
            </TabsContent>
            <TabsContent value="run" className="mt-4">
              {execution ? (
                <ExecutionRecordPane
                  key={execution}
                  project={project}
                  id={execution}
                  state={nativeState || undefined}
                  view="run"
                  unit={exact}
                />
              ) : (
                <p className="text-sm text-muted-foreground">
                  {detail.summary.message || t("record.noRun")}
                </p>
              )}
            </TabsContent>
          </Tabs>
        </div>
      </div>
    </section>
  );
}

function RecordNav({
  label,
  status,
  selected,
  onClick,
}: {
  label: string;
  status?: Unit["status"];
  selected: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-current={selected ? "true" : undefined}
      className={`flex w-full items-center justify-between gap-2 border-b border-l-2 px-3 py-2.5 text-left text-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring ${selected ? "border-l-primary bg-primary/10 font-medium" : "border-l-transparent hover:bg-muted/60"}`}
    >
      <span className="truncate" title={label}>
        {label}
      </span>
      {status && <UnitStatus status={status} />}
    </button>
  );
}
function UnitStatus({ status }: { status: Unit["status"] }) {
  const { t } = useTranslation();
  return (
    <Badge
      variant="outline"
      className={
        status === "failed"
          ? "text-destructive"
          : status === "success"
            ? "text-success"
            : "text-muted-foreground"
      }
    >
      {t("batch.status." + status)}
    </Badge>
  );
}
function RecordInput({ shared, input }: Pick<RecordData, "shared" | "input">) {
  const { t } = useTranslation();
  if (!shared && !input)
    return (
      <p className="text-sm text-muted-foreground">{t("record.noInput")}</p>
    );
  return (
    <div className="space-y-4">
      {input && (
        <>
          <p className="break-all font-mono text-sm">
            {input.username}@{input.host}
            {input.port ? `:${input.port}` : ""}
          </p>
          {input.input && Object.keys(input.input).length > 0 && (
            <OutputValue title={t("record.unitInput")} value={input.input} />
          )}
        </>
      )}
      {shared && (
        <>
          {!!Object.keys(shared.parameters || {}).length && (
            <OutputValue
              title={t("record.parameters")}
              value={shared.parameters}
            />
          )}
          {!!shared.arguments?.length && (
            <OutputValue
              title={t("record.arguments")}
              value={shared.arguments}
            />
          )}
          {shared.script && (
            <OutputValue
              title={t("record.frozenScript")}
              value={shared.script}
            />
          )}
        </>
      )}
    </div>
  );
}

function ExecutionRecordPane({
  project,
  id,
  state,
  view,
  unit,
  presentation,
  fallbackLogs = true,
}: {
  project: string;
  id: string;
  state?: string;
  view: "output" | "run";
  unit?: Unit;
  presentation?: Presentation;
  fallbackLogs?: boolean;
}) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const [taskCursor, setTaskCursor] = useState<string>();
  const [outputCursor, setOutputCursor] = useState<string>();
  const [fileCursor, setFileCursor] = useState<string>();
  const header = { "X-Project-ID": project };
  const path = { execution_id: id };
  const scope = ["record", project, params.get("deployment_id"), id];
  const outputs = useQuery({
    queryKey: [...scope, "outputs", state, outputCursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/outputs", {
          signal,
          params: { header, path, query: { limit: 30, cursor: outputCursor } },
        }),
      ),
    enabled: view === "output" && !unit?.script_output,
    retry: false,
  });
  const files = useQuery({
    queryKey: [...scope, "files", state, unit?.task_run_id, fileCursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/files", {
          signal,
          params: {
            header,
            path,
            query: {
              limit: 30,
              cursor: fileCursor,
              task_run_id: unit?.task_run_id || undefined,
            },
          },
        }),
      ),
    enabled: view === "output",
    retry: false,
  });
  const hasStructured = !!unit?.script_output;
  const visibleOutputs = (outputs.data?.items || []).filter(
    (item) => !item.file_ref,
  );
  const noValues =
    !hasStructured && !outputs.isPending && !visibleOutputs.length;
  const showLogs = view === "run" || (fallbackLogs && noValues);
  const tasks = useQuery({
    queryKey: [...scope, "tasks", state, taskCursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/task-runs", {
          signal,
          params: { header, path, query: { limit: 40, cursor: taskCursor } },
        }),
      ),
    enabled: showLogs,
    retry: false,
  });
  const [preview, setPreview] = useState<{ name: string; text: string }>();
  const file = useMutation({
    mutationFn: async (item: components["schemas"]["WorkbenchFileInfo"]) => {
      const response = await api.GET(
        "/flows/workbench/executions/{execution_id}/file",
        {
          params: { header, path, query: { file_ref: item.file_ref } },
          parseAs: "blob",
        },
      );
      if (response.error) unwrap(response);
      const blob = response.data;
      if (!blob) return;
      const start = await blob.slice(0, 8192).text();
      if (
        blob.size <= 256 * 1024 &&
        !start.includes("\0") &&
        !start.includes("\uFFFD")
      ) {
        setPreview({ name: item.name, text: await blob.text() });
        return;
      }
      setPreview(undefined);
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = item.name;
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    },
  });
  function selectRun(task?: string, run?: string) {
    setParams(
      (p) => {
        if (task) p.set("task_id", task);
        else p.delete("task_id");
        if (run) p.set("task_run_id", run);
        else p.delete("task_run_id");
        p.delete("attempt");
        return p;
      },
      { replace: true },
    );
  }

  return (
    <div className="space-y-4">
      {view === "output" && (
        <>
          <FlowErrorNotice error={outputs.error || files.error || file.error} />
          {hasStructured && unit.script_output && (
            <OutputValue
              title={presentation?.title || t("record.structuredOutput")}
              value={unit.script_output.data}
              presentation={presentation}
            />
          )}
          {!hasStructured && outputs.isPending && <Skeleton className="h-20" />}
          {[...visibleOutputs]
            .sort(
              (a, b) =>
                Number(b.path === presentation?.primary_output) -
                Number(a.path === presentation?.primary_output),
            )
            .map((item) => (
              <OutputValue
                key={item.path}
                title={presentation?.fields?.[item.path]?.label || item.path}
                value={item.value}
                presentation={presentation}
              />
            ))}
          {(outputCursor || outputs.data?.has_more) && (
            <RecordPaging
              cursor={outputCursor}
              next={outputs.data?.next_cursor}
              change={setOutputCursor}
            />
          )}
          {(!!files.data?.items.length || fileCursor) && (
            <section
              className="space-y-3 rounded-lg border p-3"
              aria-label={t("batch.outputFiles")}
            >
              <h3 className="text-sm font-semibold">
                {t("batch.outputFiles")}
              </h3>
              <div className="flex flex-wrap gap-2">
                {files.data?.items.map((item) => (
                  <Button
                    key={item.file_ref}
                    size="sm"
                    variant="outline"
                    disabled={file.isPending}
                    onClick={() => file.mutate(item)}
                  >
                    <FileDown className="size-4" />
                    {item.name}
                  </Button>
                ))}
              </div>
              {preview && (
                <>
                  <div className="flex items-center justify-between">
                    <strong className="text-sm">{preview.name}</strong>
                    <Button size="sm" variant="ghost" asChild>
                      <a
                        href={`data:text/plain;charset=utf-8,${encodeURIComponent(preview.text)}`}
                        download={preview.name}
                      >
                        {t("record.download")}
                      </a>
                    </Button>
                  </div>
                  <pre className="max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted/40 p-3 text-xs">
                    {preview.text || t("batch.emptyFile")}
                  </pre>
                </>
              )}
              {(fileCursor || files.data?.has_more) && (
                <RecordPaging
                  cursor={fileCursor}
                  next={files.data?.next_cursor}
                  change={setFileCursor}
                />
              )}
            </section>
          )}
        </>
      )}
      {view === "run" && !!tasks.data?.items.length && (
        <details className="rounded-lg border px-3 py-2.5">
          <summary className="cursor-pointer text-sm font-medium">
            {t("record.taskRuns")}
          </summary>
          <ol className="mt-3 divide-y">
            {tasks.data.items.map((task) => (
              <li key={task.task_run_id} className="space-y-2 py-2 text-sm">
                <div className="flex flex-wrap items-center gap-3">
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => selectRun(task.task_id, task.task_run_id)}
                  >
                    {task.task_id}
                  </Button>
                  {task.attempts.length > 1 && (
                    <span className="text-xs text-muted-foreground">
                      {t("lc.attemptCount", { count: task.attempts.length })}
                    </span>
                  )}
                </div>
                <div className="flex flex-wrap gap-2">
                  {task.histories.map((event, index) => (
                    <span
                      className="inline-flex items-center gap-1 text-xs"
                      key={index}
                    >
                      <NativeState value={event.state} />
                      <DateValue value={event.at} />
                    </span>
                  ))}
                </div>
              </li>
            ))}
          </ol>
        </details>
      )}
      {showLogs && (
        <section className="min-w-0 overflow-hidden rounded-lg border">
          {view === "output" && (
            <h3 className="border-b px-3 py-2.5 text-sm font-medium">
              {t("record.logs")}
            </h3>
          )}
          <ExecutionLogs
            compact
            project={project}
            executionId={id}
            state={state}
            tasks={tasks.data}
            tasksError={tasks.error}
            selected={params.get("task_run_id") || undefined}
            onSelect={selectRun}
            onNextTasks={setTaskCursor}
          />
        </section>
      )}
    </div>
  );
}
function RecordPaging({
  cursor,
  next,
  change,
}: {
  cursor?: string;
  next?: string | null;
  change: (cursor?: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex justify-end gap-2">
      <Button
        variant="ghost"
        size="sm"
        disabled={!cursor}
        onClick={() => change()}
      >
        {t("p1.first")}
      </Button>
      <Button
        variant="ghost"
        size="sm"
        disabled={!next}
        onClick={() => change(next || undefined)}
      >
        {t("wb.next")}
      </Button>
    </div>
  );
}

const objectValue = (value: unknown): value is Record<string, unknown> =>
  !!value && typeof value === "object" && !Array.isArray(value);
const scalar = (value: unknown) =>
  value == null || ["string", "number", "boolean"].includes(typeof value);
function OutputValue({
  title,
  value,
  presentation,
  nested,
}: {
  title: string;
  value: unknown;
  presentation?: Presentation;
  nested?: boolean;
}) {
  const { t } = useTranslation();
  const label = (key: string) => presentation?.fields?.[key]?.label || key;
  const display = (entry: unknown, key = "") => {
    if (entry == null) return "—";
    if (typeof entry === "boolean")
      return t(entry ? "record.yes" : "record.no");
    if (typeof entry === "number")
      return [entry, presentation?.fields?.[key]?.unit]
        .filter((part) => part !== undefined)
        .join(" ");
    return typeof entry === "string" ? entry : JSON.stringify(entry);
  };
  const entries = objectValue(value)
    ? Object.entries(value)
        .filter(
          ([, field]) =>
            !(Array.isArray(field) && field.length === 0) &&
            !(objectValue(field) && Object.keys(field).length === 0),
        )
        .sort(
          ([a], [b]) =>
            Number(b === presentation?.primary_output) -
            Number(a === presentation?.primary_output),
        )
    : [];
  const table =
    Array.isArray(value) &&
    value.length > 0 &&
    value.every(objectValue) &&
    value.every((row) => Object.values(row).every(scalar))
      ? value
      : undefined;
  const columns = table
    ? [...new Set(table.flatMap((row) => Object.keys(row)))]
    : [];
  return (
    <section
      className={nested ? "space-y-2" : "space-y-3 rounded-lg border p-4"}
    >
      <h3 className="break-words text-sm font-semibold">{title}</h3>
      {table && columns.length ? (
        <Table>
          <TableHeader>
            <TableRow>
              {columns.map((key) => (
                <TableHead key={key}>{label(key)}</TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {table.map((row, index) => (
              <TableRow key={index}>
                {columns.map((key) => (
                  <TableCell
                    className="whitespace-normal break-words tabular-nums"
                    key={key}
                  >
                    {display(row[key], key)}
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : entries.length && !nested ? (
        <div className="space-y-4">
          {entries.some(([, entry]) => scalar(entry)) && (
            <dl className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {entries
                .filter(([, entry]) => scalar(entry))
                .map(([key, entry]) => (
                  <div key={key} className="min-w-0">
                    <dt className="break-words text-xs text-muted-foreground">
                      {label(key)}
                    </dt>
                    <dd className="whitespace-pre-wrap break-words text-sm tabular-nums">
                      {display(entry, key)}
                    </dd>
                  </div>
                ))}
            </dl>
          )}
          {entries
            .filter(([, entry]) => !scalar(entry))
            .map(([key, entry]) => (
              <OutputValue
                key={key}
                title={label(key)}
                value={entry}
                presentation={presentation}
                nested
              />
            ))}
        </div>
      ) : (
        <pre className="max-h-[36rem] overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted/40 p-3 text-xs leading-relaxed">
          {typeof value === "string"
            ? value
            : Array.isArray(value) &&
                value.every((item) => typeof item === "string")
              ? value.join("\n")
              : JSON.stringify(value, null, 2) || "—"}
        </pre>
      )}
      {entries.length > 0 && !nested && (
        <details className="border-t pt-2 text-xs text-muted-foreground">
          <summary className="cursor-pointer">{t("record.rawData")}</summary>
          <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted/40 p-3">
            {JSON.stringify(value, null, 2)}
          </pre>
        </details>
      )}
    </section>
  );
}

function LogAnalysis({
  project,
  batch,
  unit,
}: {
  project: string;
  batch: string;
  unit?: string;
}) {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = useState(false);
  const analysis = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/flows/script-batches/{batch_id}/log-analysis", {
          params: {
            header: { "X-Project-ID": project, ...csrfHeaders() },
            path: { batch_id: batch },
          },
          body: {
            language: i18n.resolvedLanguage?.startsWith("zh")
              ? "zh-CN"
              : "en-US",
            unit_id: unit,
          },
        }),
      ),
  });
  if (!open)
    return (
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        <Sparkles className="size-4" />
        {t("record.analyzeLogs")}
      </Button>
    );
  return (
    <section className="order-last w-full space-y-3 rounded-lg border bg-muted/20 p-3">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="mr-auto text-sm font-semibold">
          {t("record.analyzeLogs")}
        </h3>
        <Button variant="ghost" size="sm" onClick={() => setOpen(false)}>
          {t("close")}
        </Button>
        {!analysis.data && (
          <Button
            size="sm"
            disabled={analysis.isPending}
            onClick={() => analysis.mutate()}
          >
            {t(
              analysis.isPending ? "record.analyzing" : "record.startAnalysis",
            )}
          </Button>
        )}
      </div>
      <FlowErrorNotice error={analysis.error} />
      {!analysis.data && !analysis.error && (
        <p className="text-xs text-muted-foreground">
          {t(unit ? "record.analyzeUnit" : "record.analyzeBatch")}
        </p>
      )}
      {analysis.data && (
        <div className="space-y-2 text-sm">
          <p className="text-xs text-muted-foreground">
            {t("record.analyzedLines", { count: analysis.data.log_count })}
          </p>
          <p className="whitespace-pre-wrap break-words font-medium">
            {analysis.data.summary}
          </p>
          {!!analysis.data.findings.length && (
            <ul className="list-disc space-y-1 pl-4">
              {analysis.data.findings.map((item, index) => (
                <li className="break-words" key={index}>
                  {item.message}
                  {item.lines.length > 0 && (
                    <span className="ml-2 text-xs text-muted-foreground">
                      {t("record.evidence", { lines: item.lines.join(", ") })}
                    </span>
                  )}
                </li>
              ))}
            </ul>
          )}
          {!!analysis.data.evidence.length && (
            <details className="rounded-md border p-2.5">
              <summary className="cursor-pointer text-xs font-medium">
                {t("record.logEvidence")}
              </summary>
              <ol className="mt-2 space-y-2">
                {analysis.data.evidence.map((line) => (
                  <li key={line.line} className="border-t pt-2 text-xs">
                    <div className="flex flex-wrap gap-x-2 text-muted-foreground">
                      <span>#{line.line}</span>
                      {line.unit && <span>{line.unit}</span>}
                      {line.level && <span>{line.level}</span>}
                      {line.at && <DateValue value={line.at} />}
                    </div>
                    <p className="break-words whitespace-pre-wrap font-mono">
                      {line.message}
                    </p>
                  </li>
                ))}
              </ol>
            </details>
          )}
          {!!analysis.data.next_checks.length && (
            <div>
              <h4 className="font-medium">{t("record.nextChecks")}</h4>
              <ul className="list-disc space-y-1 pl-4">
                {analysis.data.next_checks.map((check, index) => (
                  <li key={index}>{check}</li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}
    </section>
  );
}
