import { useRef, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowLeft,
  ArrowRight,
  FileDown,
  Search,
  Sparkles,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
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
import { TaskLogAsk } from "./TaskLogAsk";
import { ExecutionLogs } from "./ExecutionLogs";
import { isActiveState, NativeState } from "./ExecutionState";
import { FlowErrorNotice } from "./Notice";
import { executionDuration } from "./executionPresentation";
import "./scriptRecordI18n";
import "./batchI18n";

type Detail = components["schemas"]["ScriptBatchDetail"];
type RecordData = components["schemas"]["ScriptBatchRecord"];
type Presentation = components["schemas"]["ScriptBatchPresentation"];
type Unit = components["schemas"]["WorkbenchBatchTarget"];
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
  const [wideAsk, setWideAsk] = useState(false);
  const [previousPages, setPreviousPages] = useState<
    Record<string, string | undefined>
  >({});
  const askButton = useRef<HTMLButtonElement>(null);
  const askOpen = canAnalyze && params.get("ask") === "1";
  const targetCursor = params.get("nodes") || undefined;
  const progress = detail.progress;
  const selection = params.get("device");
  const tab = params.get("record") === "run" ? "run" : "input";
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
      directory?.native_state ?? parent?.native_state,
      directory?.completed,
    ],
    queryFn: ({ signal }) => readRecord(project, batch, signal, unitID),
    enabled: !!unitID,
    refetchInterval: () =>
      !directory?.completed &&
      (isActiveState(directory?.native_state ?? "") ||
        isActiveState(parent?.native_state ?? ""))
        ? 3000
        : false,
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
    enabled: !!reportUnit && !unitID,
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
  const targetLabel = unitID
    ? unit.data?.input?.display_name ||
      exact?.label ||
      unit.data?.input?.host ||
      t("record.unit")
    : t("record.wholeTask");
  function setAsk(open: boolean) {
    setParams(
      (p) => {
        if (open) p.set("ask", "1");
        else p.delete("ask");
        return p;
      },
      { replace: true },
    );
    if (!open) askButton.current?.focus();
  }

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
    <section
      className={`grid items-start overflow-clip rounded-xl border bg-surface ${
        askOpen
          ? wideAsk
            ? "lg:grid-cols-[minmax(12rem,18%)_minmax(0,1fr)_minmax(20rem,37%)]"
            : "lg:grid-cols-[minmax(12rem,18%)_minmax(0,1fr)_minmax(18rem,32%)]"
          : "lg:grid-cols-[minmax(15rem,22%)_minmax(0,1fr)]"
      }`}
    >
      <aside
        aria-label={t("record.detailsSidebar")}
        className="order-1 min-w-0 border-b lg:border-b-0"
      >
        <div className="space-y-2 border-b px-3 py-2.5">
          <h2 className="flex items-center justify-between px-1 text-sm font-semibold">
            {t("record.targets")}
            <span className="text-xs font-normal tabular-nums text-muted-foreground">
              {detail.summary.target_count}
            </span>
          </h2>
          {progress ? (
            <div className="overflow-hidden rounded-md border">
              <div className="space-y-2 px-2 py-2">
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
                {!!(counts?.failed || params.get("unit_status")) && (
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
                className="max-h-52 overflow-auto overscroll-contain border-t"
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
                    status={item.status === "success" ? undefined : item.status}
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
                    onClick={() =>
                      setDirectory(
                        "nodes",
                        targetCursor ? previousPages[targetCursor] : undefined,
                      )
                    }
                  >
                    <ArrowLeft className="size-3.5" />
                    {t(
                      targetCursor && targetCursor in previousPages
                        ? "record.previousTargets"
                        : "p1.first",
                    )}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={!progress.has_more || fetching}
                    onClick={() => {
                      const next = progress.next_cursor;
                      if (!next) return;
                      setPreviousPages((pages) => ({
                        ...pages,
                        [next]: targetCursor,
                      }));
                      setDirectory("nodes", next);
                    }}
                  >
                    {t("wb.next")}
                    <ArrowRight className="size-3.5" />
                  </Button>
                </div>
              )}
            </div>
          ) : (
            <p className="break-words px-1 text-sm text-muted-foreground">
              {targetLabel}
            </p>
          )}
        </div>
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
          <div className="px-3 pt-2">
            <TabsList
              aria-label={t("record.scope")}
              className="grid w-full grid-cols-2"
            >
              <TabsTrigger value="input">{t("record.input")}</TabsTrigger>
              <TabsTrigger value="run">{t("record.run")}</TabsTrigger>
            </TabsList>
          </div>
          <TabsContent
            value="input"
            className="mt-0 min-w-0 p-3 lg:max-h-[calc(100dvh-15rem)] lg:overflow-auto"
          >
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
          <TabsContent
            value="run"
            className="mt-0 min-w-0 p-3 lg:max-h-[calc(100dvh-15rem)] lg:overflow-auto"
          >
            {execution ? (
              <ExecutionRecordPane
                key={unitID || execution}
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
      </aside>
      <section
        className="order-3 min-w-0 lg:order-2 lg:min-h-[calc(100dvh-8.5rem)] lg:border-l"
        aria-label={t("record.outputAndLogs")}
      >
        <div className="flex min-h-12 flex-wrap items-center justify-between gap-2 border-b px-4 py-2">
          <h2 className="min-w-0 break-words text-base font-semibold">
            {targetLabel}
          </h2>
          {detail.execution && canAnalyze && (
            <Button
              ref={askButton}
              size="sm"
              variant={askOpen ? "secondary" : "outline"}
              aria-expanded={askOpen}
              aria-controls="engineering-log-ask"
              onClick={() => setAsk(!askOpen)}
            >
              <Sparkles className="size-4" />
              {t("record.askLogs")}
            </Button>
          )}
        </div>
        <div
          className="@container min-w-0 space-y-3 p-3 sm:p-4"
          data-testid="engineering-output"
        >
          {exact && <TargetResult unit={exact} />}
          <FlowErrorNotice
            error={unit.error}
            retry={() => void unit.refetch()}
          />
          {exact?.error && (
            <p className="whitespace-pre-wrap break-words rounded-md border border-destructive/20 bg-destructive/5 p-3 text-sm text-destructive">
              {exact.error}
            </p>
          )}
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
                    detail.presentation?.title || t("record.structuredOutput")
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
              key={unitID || execution}
              project={project}
              id={execution}
              state={nativeState || undefined}
              view="output"
              unit={exact}
              presentation={detail.presentation}
            />
          ) : (
            !unit.error && (
              <p className="text-sm text-muted-foreground">
                {detail.summary.message || t("record.noOutput")}
              </p>
            )
          )}
        </div>
      </section>
      {canAnalyze && (
        <TaskLogAsk
          project={project}
          batch={batch}
          unit={unitID}
          execution={execution || undefined}
          label={targetLabel}
          open={askOpen}
          wide={wideAsk}
          onClose={() => setAsk(false)}
          onResize={() => setWideAsk((value) => !value)}
        />
      )}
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
            : status === "warning"
              ? "text-warning"
              : "text-muted-foreground"
      }
    >
      {t("batch.status." + status)}
    </Badge>
  );
}
function TargetResult({ unit }: { unit: Unit }) {
  const { t } = useTranslation();
  return (
    <dl className="grid grid-cols-2 gap-x-4 gap-y-3 rounded-lg border px-4 py-3 text-sm tabular-nums @lg:grid-cols-[auto_auto_minmax(0,1fr)_auto]">
      <div>
        <dt className="mb-1 text-xs text-muted-foreground">
          {t("batch.state")}
        </dt>
        <dd>
          <UnitStatus status={unit.status} />
        </dd>
      </div>
      <div>
        <dt className="mb-1 text-xs text-muted-foreground">
          {t("scripts.exitCode")}
        </dt>
        <dd
          className={
            unit.exit_code ? "font-mono text-destructive" : "font-mono"
          }
        >
          {unit.exit_code ?? "—"}
        </dd>
      </div>
      <div className="min-w-0">
        <dt className="mb-1 text-xs text-muted-foreground">{t("batch.end")}</dt>
        <dd className="[&>span]:whitespace-normal">
          <DateValue value={unit.ended_at} />
        </dd>
      </div>
      <div>
        <dt className="mb-1 text-xs text-muted-foreground">
          {t("batch.duration")}
        </dt>
        <dd>{executionDuration(unit.started_at, unit.ended_at)}</dd>
      </div>
    </dl>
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
            <details open>
              <summary className="cursor-pointer text-sm font-medium list-none text-primary hover:underline [&::-webkit-details-marker]:hidden">
                {t("record.unitInput")}
              </summary>
              <OutputValue value={input.input} nested />
            </details>
          )}
        </>
      )}
      {shared && (
        <>
          {!!Object.keys(shared.parameters || {}).length && (
            <details>
              <summary className="cursor-pointer text-sm font-medium list-none text-primary hover:underline [&::-webkit-details-marker]:hidden">
                {t("record.parameters")}
              </summary>
              <OutputValue value={shared.parameters} nested />
            </details>
          )}
          {!!shared.arguments?.length && (
            <details>
              <summary className="cursor-pointer text-sm font-medium list-none text-primary hover:underline [&::-webkit-details-marker]:hidden">
                {t("record.arguments")}
              </summary>
              <OutputValue value={shared.arguments} nested />
            </details>
          )}
          {shared.script && (
            <details>
              <summary className="cursor-pointer text-sm font-medium list-none text-primary hover:underline [&::-webkit-details-marker]:hidden">
                {t("record.frozenScript")}
              </summary>
              <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted/40 p-2 text-xs">
                {shared.script}
              </pre>
            </details>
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
}: {
  project: string;
  id: string;
  state?: string;
  view: "output" | "run";
  unit?: Unit;
  presentation?: Presentation;
}) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const [taskCursor, setTaskCursor] = useState<string>();
  const [outputCursor, setOutputCursor] = useState<string>();
  const [fileCursor, setFileCursor] = useState<string>();
  const header = { "X-Project-ID": project };
  const path = { execution_id: id };
  const scope = ["record", project, params.get("deployment_id"), id];
  const hasUnitOutput = !!(unit?.script_output || unit?.result);
  const outputs = useQuery({
    queryKey: [...scope, "outputs", state, outputCursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/outputs", {
          signal,
          params: { header, path, query: { limit: 30, cursor: outputCursor } },
        }),
      ),
    enabled: view === "output" && !hasUnitOutput,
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
  const visibleOutputs = hasUnitOutput
    ? []
    : (outputs.data?.items || []).filter((item) => !item.file_ref);
  const tasks = useQuery({
    queryKey: [...scope, "tasks", state, taskCursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/task-runs", {
          signal,
          params: { header, path, query: { limit: 40, cursor: taskCursor } },
        }),
      ),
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
          <FlowErrorNotice
            error={
              (!hasUnitOutput && outputs.error) || files.error || file.error
            }
          />
          {unit?.result && <UnitTextOutput unit={unit} />}
          {unit?.script_output && (
            <OutputValue
              title={presentation?.title || t("record.structuredOutput")}
              value={unit.script_output.data}
              presentation={presentation}
            />
          )}
          {!hasUnitOutput && outputs.isPending && <Skeleton className="h-20" />}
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
          {!hasUnitOutput && (outputCursor || outputs.data?.has_more) && (
            <RecordPaging
              cursor={outputCursor}
              next={outputs.data?.next_cursor}
              change={setOutputCursor}
            />
          )}
        </>
      )}
      {view === "run" && (
        <>
          <FlowErrorNotice
            error={tasks.error}
            retry={() => void tasks.refetch()}
          />
          {unit?.started_at && (
            <p className="text-xs text-muted-foreground">
              {t("batch.start")} <DateValue value={unit.started_at} />
            </p>
          )}
          {unit?.ended_at && (
            <p className="text-xs text-muted-foreground">
              {t("batch.end")} <DateValue value={unit.ended_at} />
            </p>
          )}
          {tasks.isPending ? (
            <Skeleton className="h-10" />
          ) : (
            !tasks.error &&
            !tasks.data?.items.length && (
              <p className="text-sm text-muted-foreground">
                {t("scripts.noTaskRuns")}
              </p>
            )
          )}
        </>
      )}
      {view === "run" && !!tasks.data?.items.length && (
        <section aria-label={t("record.taskRuns")}>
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
          {(taskCursor || tasks.data?.has_more) && (
            <RecordPaging
              cursor={taskCursor}
              next={tasks.data?.next_cursor}
              change={setTaskCursor}
            />
          )}
        </section>
      )}
      {view === "output" && (
        <section className="min-w-0 overflow-hidden rounded-lg border">
          <h3 className="border-b px-3 py-2.5 text-sm font-medium">
            {t("record.logs")}
          </h3>
          <ExecutionLogs
            compact
            showRunMetadata={false}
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
      {view === "output" && (
        <>
          {(!!files.data?.items.length || fileCursor) && (
            <details className="space-y-3 rounded-lg border p-3">
              <summary className="cursor-pointer text-sm font-medium list-none text-primary hover:underline [&::-webkit-details-marker]:hidden">
                {t("batch.outputFiles")}{" "}
                <span className="text-muted-foreground">
                  {files.data?.items.length}
                  {files.data?.has_more ? "+" : ""}
                </span>
              </summary>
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
            </details>
          )}
        </>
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

function UnitTextOutput({ unit }: { unit: Unit }) {
  const { t } = useTranslation();
  const result = unit.result;
  if (!result) return null;
  return (
    <section className="space-y-3 rounded-lg border p-3">
      {(["stdout", "stderr"] as const).map((channel) => {
        const preview = result[`${channel}_preview`];
        if (typeof preview !== "string" || !preview || preview === unit.error)
          return null;
        return (
          <div key={channel} className="space-y-1.5">
            <h3 className="text-sm font-medium">{t(`record.${channel}`)}</h3>
            <pre className="max-h-52 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted/40 p-3 text-xs leading-relaxed">
              {preview}
            </pre>
            {result[`${channel}_truncated`] === true && (
              <p className="text-xs text-muted-foreground">
                {t("record.outputTruncated")}
              </p>
            )}
          </div>
        );
      })}
      <RawOutput title={t("record.rawExecutionResult")} value={result} />
    </section>
  );
}

function RawOutput({ title, value }: { title: string; value: unknown }) {
  return (
    <details className="text-xs text-muted-foreground">
      <summary className="cursor-pointer rounded-sm text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
        {title}
      </summary>
      <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted/40 p-3">
        {JSON.stringify(value, null, 2)}
      </pre>
    </details>
  );
}

const objectValue = (value: unknown): value is Record<string, unknown> =>
  !!value && typeof value === "object" && !Array.isArray(value);
const scalar = (value: unknown) =>
  value == null || ["string", "number", "boolean"].includes(typeof value);
const tableRows = (value: unknown): value is Record<string, unknown>[] =>
  Array.isArray(value) &&
  value.length > 0 &&
  value.every((row) => objectValue(row) && Object.values(row).every(scalar)) &&
  value.some((row) => Object.keys(row).length > 0);

function OutputValue({
  title,
  value,
  presentation,
  nested,
}: {
  title?: string;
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
    ? Object.entries(value).sort(
        ([a], [b]) =>
          Number(b === presentation?.primary_output) -
          Number(a === presentation?.primary_output),
      )
    : [];
  const fields = entries.filter(([, entry]) => scalar(entry));
  const tables = entries.filter(([, entry]) => tableRows(entry));
  const table = tableRows(value) ? value : undefined;
  const columns = table
    ? [...new Set(table.flatMap((row) => Object.keys(row)))]
    : [];
  const structured = objectValue(value) || Array.isArray(value);
  const text =
    typeof value === "string"
      ? value
      : Array.isArray(value) &&
          value.length > 0 &&
          value.every((item) => typeof item === "string")
        ? value.join("\n")
        : undefined;
  return (
    <section
      className={nested ? "space-y-2" : "space-y-3 rounded-lg border p-4"}
    >
      {title && <h3 className="break-words text-sm font-semibold">{title}</h3>}
      {table ? (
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
      ) : !nested && (fields.length > 0 || tables.length > 0) ? (
        <div className="space-y-4">
          {fields.length > 0 && (
            <dl className="grid gap-3 @sm:grid-cols-2 @xl:grid-cols-3">
              {fields.map(([key, entry]) => (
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
          {tables.map(([key, entry]) => (
            <OutputValue
              key={key}
              title={label(key)}
              value={entry}
              presentation={presentation}
              nested
            />
          ))}
        </div>
      ) : nested || !structured || text !== undefined ? (
        <pre className="max-h-[36rem] overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted/40 p-3 text-xs leading-relaxed">
          {text ?? (JSON.stringify(value, null, 2) || "—")}
        </pre>
      ) : null}
      {structured && !nested && (
        <RawOutput title={t("record.rawData")} value={value} />
      )}
    </section>
  );
}
