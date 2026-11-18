import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { ChevronDown, ChevronRight, RefreshCw } from "lucide-react";
import { useSearchParams } from "@/routing";
import { DateValue } from "../admin/common";
import { FlowErrorNotice } from "./Notice";
import { ExecutionLogs } from "./ExecutionLogs";
import { NativeState, isActiveState } from "./ExecutionState";
import { executionDuration } from "./executionPresentation";
import "./batchI18n";
type Summary = components["schemas"]["WorkbenchExecutionSummary"];
type Target = components["schemas"]["WorkbenchBatchTarget"];
export function BatchExecutionLog({
  project,
  summary,
  progress,
  progressCursor,
  progressError,
  onRefresh,
  onPage,
}: {
  project: string;
  summary: Summary;
  progress?: components["schemas"]["WorkbenchBatchPage"];
  progressCursor?: string;
  progressError?: unknown;
  onRefresh?: () => void;
  onPage?: (cursor?: string) => void;
}) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const [cursor, setCursor] = useState<string>();
  const selected = params.get("device");
  const query = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "batch-log",
      summary.execution_id,
      summary.native_state,
      cursor,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/batch", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: summary.execution_id },
            query: { limit: 20, cursor },
          },
        }),
      ),
    refetchInterval: (query) =>
      isActiveState(summary.native_state) ||
      (query.state.data &&
        query.state.data.counts.running + query.state.data.counts.pending > 0)
        ? 3000
        : false,
    refetchIntervalInBackground: false,
    retry: false,
    enabled: progress === undefined,
  });
  const data = progress || query.data;
  const problem = progressError || query.error;
  const refresh = onRefresh || (() => void query.refetch());
  const page = onPage || setCursor;
  const currentCursor = onPage ? progressCursor : cursor;
  const counts = data?.counts;
  const choose = (row: Target) =>
    setParams(
      (p) => {
        if (selected === row.target_id) p.delete("device");
        else p.set("device", row.target_id);
        for (const k of [
          "task_run_id",
          "task_id",
          "attempt",
          "log_q",
          "log_level",
          "log_exact",
        ])
          p.delete(k);
        return p;
      },
      { replace: true },
    );
  return (
    <section className="space-y-4 p-4" data-testid="batch-execution-log">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-sm font-semibold">{t("batch.title")}</h2>
          <div className="mt-1 font-mono text-xs text-muted-foreground">
            {t("batch.id")}: {summary.execution_id}
          </div>
        </div>
        <Button
          size="sm"
          variant="outline"
          onClick={refresh}
          disabled={query.isFetching}
        >
          <RefreshCw className="size-3.5" />
          {t("wb.refresh")}
        </Button>
      </div>
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2 border-y py-3 text-sm">
        <span>
          {t("batch.start")}: <DateValue value={summary.started_at} />
        </span>
        <span>
          {t("batch.end")}: <DateValue value={summary.ended_at} />
        </span>
        {counts && (
          <span className="font-medium" data-testid="batch-completion">
            {t("batch.completed")}: {counts.completed}/{counts.total}
            {counts.total > 0 &&
              ` · ${Math.floor((counts.completed / counts.total) * 100)}%`}
          </span>
        )}
        <span className="text-xs text-muted-foreground">
          {t("batch.engine")}: <NativeState value={summary.native_state} />
        </span>
      </div>
      <FlowErrorNotice error={problem} retry={refresh} />
      {counts && (
        <>
          <div
            className="flex flex-wrap gap-4 text-sm"
            data-testid="batch-counts"
          >
            <span className="text-success">
              {t("batch.status.success")} {counts.success}
            </span>
            <span
              className={
                counts.failed
                  ? "font-semibold text-destructive"
                  : "text-muted-foreground"
              }
            >
              {t("batch.status.failed")} {counts.failed}
            </span>
            <span>
              {t("batch.status.running")} {counts.running}
            </span>
            <span>
              {t("batch.status.pending")} {counts.pending}
            </span>
            {counts.cancelled > 0 && (
              <span>
                {t("batch.status.cancelled")} {counts.cancelled}
              </span>
            )}
            {counts.warning > 0 && (
              <span className="text-warning">
                {t("batch.status.warning")} {counts.warning}
              </span>
            )}
            {counts.unknown > 0 && (
              <span>
                {t("batch.status.unknown")} {counts.unknown}
              </span>
            )}
          </div>
          <div
            className="h-1.5 overflow-hidden rounded bg-muted"
            role="progressbar"
            aria-label={t("batch.completed")}
            aria-valuemin={0}
            aria-valuemax={counts.total || 1}
            aria-valuenow={counts.completed}
          >
            <div
              className="h-full bg-primary transition-[width]"
              style={{
                width: counts.total
                  ? `${(counts.completed / counts.total) * 100}%`
                  : "0%",
              }}
            />
          </div>
        </>
      )}
      {!progress && query.isPending ? (
        <p className="py-8 text-sm text-muted-foreground">{t("lc.loading")}</p>
      ) : data?.items.length ? (
        <div className="overflow-hidden rounded-md border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>
                  {t("batch." + (data.unit === "task" ? "task" : "device"))}
                </TableHead>
                <TableHead>{t("batch.start")}</TableHead>
                <TableHead>{t("batch.end")}</TableHead>
                <TableHead>{t("batch.duration")}</TableHead>
                <TableHead>{t("batch.state")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.items.map((row) => (
                <DeviceRow
                  key={row.target_id}
                  row={row}
                  selected={selected === row.target_id}
                  choose={() => choose(row)}
                  project={project}
                />
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        !problem && (
          <p className="py-8 text-sm text-muted-foreground">
            {t("batch.waiting")}
          </p>
        )
      )}
      {(currentCursor || data?.has_more) && (
        <div className="flex justify-end gap-2">
          <Button
            size="sm"
            variant="ghost"
            disabled={!currentCursor}
            onClick={() => page(undefined)}
          >
            {t("p1.first")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={!data?.has_more}
            onClick={() => page(data?.next_cursor || undefined)}
          >
            {t("wb.next")}
          </Button>
        </div>
      )}
    </section>
  );
}
function DeviceRow({
  row,
  selected,
  choose,
  project,
}: {
  row: Target;
  selected: boolean;
  choose: () => void;
  project: string;
}) {
  const { t } = useTranslation();
  return (
    <>
      <TableRow
        className={row.status === "failed" ? "bg-destructive/5" : undefined}
      >
        <TableCell>
          <button
            className="flex items-center gap-2 text-left font-medium hover:text-primary"
            aria-expanded={selected}
            onClick={choose}
          >
            {selected ? (
              <ChevronDown className="size-4" />
            ) : (
              <ChevronRight className="size-4" />
            )}
            {row.label}
          </button>
          {row.error && (
            <p className="mt-1 max-w-xl whitespace-normal text-xs text-destructive">
              {row.error}
            </p>
          )}
        </TableCell>
        <TableCell>
          <DateValue value={row.started_at} />
        </TableCell>
        <TableCell>
          <DateValue value={row.ended_at} />
        </TableCell>
        <TableCell className="font-mono text-xs">
          {executionDuration(row.started_at, row.ended_at)}
        </TableCell>
        <TableCell>
          <Badge
            variant="outline"
            className={
              row.status === "failed"
                ? "border-destructive/20 text-destructive"
                : row.status === "success"
                  ? "border-success/20 text-success"
                  : "text-muted-foreground"
            }
          >
            {t("batch.status." + row.status)}
            {row.exit_code != null && ` · exit ${row.exit_code}`}
          </Badge>
        </TableCell>
      </TableRow>
      {selected && (
        <TableRow>
          <TableCell colSpan={5} className="bg-muted/10 p-0">
            {row.execution_id ? (
              <DeviceOutput
                key={row.execution_id}
                project={project}
                row={row}
              />
            ) : (
              <p className="p-4 text-sm text-muted-foreground">
                {t(
                  row.status === "pending"
                    ? "batch.notStarted"
                    : "batch.notReported",
                )}
              </p>
            )}
          </TableCell>
        </TableRow>
      )}
    </>
  );
}
function DeviceOutput({ project, row }: { project: string; row: Target }) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const id = row.execution_id!;
  const [cursor, setCursor] = useState<string>();
  const detail = useQuery({
    queryKey: ["flows-wb", project, "device-execution", id, row.native_state],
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
    refetchInterval: (query) =>
      isActiveState(
        query.state.data?.summary.native_state || row.native_state || "",
      )
        ? 3000
        : false,
    retry: false,
  });
  const tasks = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "device-tasks",
      id,
      cursor,
      row.native_state,
      detail.data?.summary.native_state,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/task-runs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { limit: 50, cursor },
          },
        }),
      ),
    refetchInterval: !row.completed ? 3000 : false,
    retry: false,
  });
  const selected =
    tasks.data?.items.find(
      (v) => v.task_run_id === params.get("task_run_id"),
    ) ||
    tasks.data?.items.find((v) => v.task_run_id === row.task_run_id) ||
    tasks.data?.items[0];
  const outputs = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "device-outputs",
      id,
      row.native_state,
      selected?.task_run_id,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/outputs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { task_run_id: selected?.task_run_id, limit: 200 },
          },
        }),
      ),
    enabled: !!selected,
    refetchInterval: !row.completed ? 3000 : false,
    retry: false,
  });
  const files = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "device-files",
      id,
      row.native_state,
      selected?.task_run_id,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/files", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { task_run_id: selected?.task_run_id, limit: 200 },
          },
        }),
      ),
    enabled: !!selected,
    refetchInterval: !row.completed ? 3000 : false,
    retry: false,
  });
  const [fileText, setFileText] = useState<{ name: string; text: string }>();
  const [fileError, setFileError] = useState<unknown>();
  const [reading, setReading] = useState<string>();
  const readFile = async (file: components["schemas"]["WorkbenchFileInfo"]) => {
    setReading(file.file_ref);
    setFileError(undefined);
    setFileText(undefined);
    try {
      const response = await api.GET(
        "/flows/workbench/executions/{execution_id}/file",
        {
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: id },
            query: { file_ref: file.file_ref },
          },
          parseAs: "text",
        },
      );
      if (response.error) unwrap(response);
      setFileText({ name: file.name, text: response.data || "" });
    } catch (error) {
      setFileError(error);
    } finally {
      setReading(undefined);
    }
  };
  return (
    <div className="space-y-4 p-4">
      <FlowErrorNotice
        error={
          detail.error ||
          tasks.error ||
          outputs.error ||
          files.error ||
          fileError
        }
      />
      <div className="space-y-3">
        {tasks.data?.items.map((task) => (
          <div
            key={task.task_run_id}
            className="flex flex-wrap items-center gap-3 text-xs"
          >
            <button
              className="font-medium text-primary hover:underline"
              onClick={() =>
                setParams(
                  (p) => {
                    p.set("task_run_id", task.task_run_id);
                    p.delete("attempt");
                    return p;
                  },
                  { replace: true },
                )
              }
            >
              {task.task_id}
            </button>
            <span className="text-muted-foreground">
              {t("lc.attemptCount", { count: task.attempts.length })}
            </span>
            {task.histories.map((h, i) => (
              <span key={i} className="flex items-center gap-1 border-l pl-3">
                <NativeState value={h.state} />
                <DateValue value={h.at} />
              </span>
            ))}
          </div>
        ))}
      </div>
      {row.result && (
        <details
          open={row.status === "failed"}
          className="rounded-md border bg-surface p-3"
        >
          <summary className="cursor-pointer text-sm font-medium">
            {t("batch.returned")}
          </summary>
          <pre className="mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-words text-xs">
            {JSON.stringify(row.result, null, 2)}
          </pre>
        </details>
      )}
      {!!outputs.data?.items.length && (
        <details className="rounded-md border bg-surface p-3">
          <summary className="cursor-pointer text-sm font-medium">
            {t("batch.taskOutput")}
          </summary>
          {outputs.data.items.map((v) => (
            <div className="mt-2" key={v.path}>
              <div className="text-xs font-semibold">{v.path}</div>
              <pre className="max-h-56 overflow-auto whitespace-pre-wrap break-words text-xs">
                {typeof v.value === "string"
                  ? v.value
                  : JSON.stringify(v.value, null, 2)}
              </pre>
            </div>
          ))}
        </details>
      )}
      {!!files.data?.items.length && (
        <div className="rounded-md border bg-surface p-3">
          <div className="mb-2 text-sm font-medium">
            {t("batch.outputFiles")}
          </div>
          <div className="flex flex-wrap gap-2">
            {files.data.items.map((file) => (
              <Button
                key={file.file_ref}
                size="sm"
                variant="outline"
                disabled={!!reading}
                onClick={() => void readFile(file)}
              >
                {file.name}
                {reading === file.file_ref ? "…" : ""}
              </Button>
            ))}
          </div>
          {fileText && (
            <div className="mt-3">
              <div className="mb-1 text-xs font-medium">{fileText.name}</div>
              <pre className="max-h-80 overflow-auto whitespace-pre-wrap break-words text-xs">
                {fileText.text || t("batch.emptyFile")}
              </pre>
            </div>
          )}
        </div>
      )}
      <div className="overflow-hidden rounded-md border bg-surface">
        <div className="border-b px-3 py-2 text-sm font-medium">
          {t("batch.commandOutput")}
        </div>
        <ExecutionLogs
          compact
          key={id}
          project={project}
          executionId={id}
          state={
            detail.data?.summary.native_state || row.native_state || undefined
          }
          tasks={tasks.data}
          tasksError={tasks.error}
          selected={selected?.task_run_id}
          onSelect={(_, run) =>
            setParams(
              (p) => {
                if (run) p.set("task_run_id", run);
                else p.delete("task_run_id");
                p.delete("attempt");
                return p;
              },
              { replace: true },
            )
          }
          onNextTasks={setCursor}
        />
      </div>
    </div>
  );
}
