import { useInfiniteQuery } from "@tanstack/react-query";
import {
  Check,
  ChevronRight,
  CircleAlert,
  Clock3,
  Loader2,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { ErrorNotice } from "../admin/common";
import { useTaskLabels } from "./TaskRecord";

type S = components["schemas"];
type Stage = S["KickoffStageRun"];

function groupedStages(runs: Stage[]) {
  const groups = new Map<string, Stage[]>();
  for (const run of runs) {
    const key = `${run.source_document_id}:${run.stage}`;
    const group = groups.get(key) || [];
    group.push(run);
    groups.set(key, group);
  }
  return [...groups.entries()]
    .map(([key, attempts]) => {
      const history = [...attempts].sort(
        (a, b) =>
          a.started_at.localeCompare(b.started_at) || a.attempt - b.attempt,
      );
      return { key, history, latest: history[history.length - 1] };
    })
    .sort((a, b) =>
      a.history[0].started_at.localeCompare(b.history[0].started_at),
    );
}

export function RecognitionHistory({ job }: { job: S["KickoffImport"] }) {
  const { w, label, date } = useTaskLabels();
  const files = useInfiniteQuery({
    queryKey: [
      "kickoff-task-history",
      job.scope.project_id,
      job.import_id,
      "files",
    ],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/files", {
          params: {
            path: { importId: job.import_id },
            query: { cursor: pageParam, limit: 100 },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const filenames = new Map(
    files.data?.pages
      .flatMap((page) => page.items)
      .map((file) => [file.source_document_id, file.filename]) || [],
  );
  const runs = job.stage_runs || [];
  const groups = groupedStages(runs);
  const current = groups.filter((group) => group.latest.state === "running");
  const duration = (start: string, end?: string | null) => {
    if (!end) return "—";
    const seconds = Math.max(
      0,
      Math.round((Date.parse(end) - Date.parse(start)) / 1000),
    );
    if (seconds < 60) return `${seconds} ${w("秒", "s")}`;
    const minutes = Math.floor(seconds / 60);
    return minutes < 60
      ? `${minutes} ${w("分", "min")} ${seconds % 60} ${w("秒", "s")}`
      : `${Math.floor(minutes / 60)} ${w("小时", "h")} ${minutes % 60} ${w("分", "min")}`;
  };
  const finished = runs
    .flatMap((run) => (run.finished_at ? [run.finished_at] : []))
    .sort();
  const started = runs.map((run) => run.started_at).sort()[0];
  const end = current.length
    ? new Date().toISOString()
    : finished[finished.length - 1];
  const states: Record<string, string> = {
    uploaded: w("待开始识别", "Awaiting recognition"),
    awaiting_review: w("待核对", "Awaiting review"),
    partially_committed: w("部分入库", "Partially committed"),
    quarantined: w("已隔离", "Quarantined"),
    projecting: w("生成场景投影", "Projecting scenario data"),
  };
  const recognized = job.engineering_summary?.recognized_by_type as
    Record<string, number> | undefined;
  const skillIssues = (job.engineering_summary?.skill_issues || []) as {
    code: string;
    step: string;
    subject_id?: string;
  }[];
  const summaryCount = (key: string) =>
    recognized?.[key]?.toLocaleString() ?? "—";
  const stageName =
    job.active_stage ||
    current[0]?.latest.stage ||
    [...runs].sort((a, b) => b.started_at.localeCompare(a.started_at))[0]
      ?.stage;
  const fileName = (id: string) => filenames.get(id) || id;
  return (
    <div>
      <section
        className="space-y-4 border-b px-5 py-5"
        aria-label={w("识别任务摘要", "Recognition task summary")}
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <h3 className="break-words text-sm font-semibold">
              {job.display_name}
            </h3>
            <p className="mt-1 text-xs text-muted-foreground">
              {w("创建于", "Created")} {date(job.created_at)}
            </p>
          </div>
          <Badge
            variant="outline"
            className={
              job.state === "failed"
                ? "border-destructive/30 text-destructive"
                : ""
            }
          >
            {states[job.state] || label(job.state)}
          </Badge>
        </div>
        <div className="grid gap-3 text-xs sm:grid-cols-2">
          <p className="text-muted-foreground">
            {current.length
              ? w("当前阶段", "Current stage")
              : w("最近记录阶段", "Last recorded stage")}{" "}
            ·{" "}
            <span className="font-medium text-foreground">
              {stageName
                ? label(stageName)
                : w("暂无阶段记录", "No stage recorded")}
            </span>
          </p>
          <p className="flex items-center gap-1.5 text-muted-foreground">
            <Clock3 className="size-3.5" />
            {w("已记录阶段跨度", "Recorded stage span")} ·{" "}
            {started ? duration(started, end) : "—"}
          </p>
        </div>
        <dl className="grid grid-cols-3 gap-3 border-t pt-4">
          {[
            [w("设备候选", "Device candidates"), summaryCount("device")],
            [w("连接关系", "Connections"), summaryCount("physical_connection")],
            [
              w("人工待判断", "Human decisions"),
              job.review_summary
                ? (job.review_summary.attention ?? 0).toLocaleString()
                : "—",
            ],
          ].map(([name, value]) => (
            <div key={name}>
              <dt className="text-xs text-muted-foreground">{name}</dt>
              <dd className="mt-1 text-xl font-semibold tabular-nums">
                {value}
              </dd>
            </div>
          ))}
        </dl>
        {!!job.review_summary?.processing && (
          <p className="text-xs text-warning">
            {job.review_summary.processing.toLocaleString()}{" "}
            {w(
              "条原文仍待系统识别，与人工判断分开处理。",
              "source records await system recognition, separately from human decisions.",
            )}
          </p>
        )}
        {!!skillIssues.length && (
          <details className="rounded-lg border border-warning/30 bg-warning/5 px-3 py-3">
            <summary className="cursor-pointer text-xs font-medium text-warning">
              {skillIssues.length}{" "}
              {w("项系统增强处理未完成", "system enhancement issues remain")}
            </summary>
            <div className="mt-3 space-y-3 text-xs">
              {skillIssues.map((issue, index) => (
                <div
                  key={`${issue.subject_id}:${issue.step}:${issue.code}:${index}`}
                  className="space-y-1"
                >
                  <p className="break-all font-mono">{issue.code}</p>
                  <p className="text-muted-foreground">
                    {w("处理步骤", "Processing step")}: {issue.step}
                  </p>
                  {issue.subject_id && (
                    <p className="break-all text-muted-foreground">
                      {w("处理对象编号", "Subject ID")}:{" "}
                      <span className="font-mono">{issue.subject_id}</span>
                    </p>
                  )}
                </div>
              ))}
            </div>
          </details>
        )}
        {job.ai_state === "unavailable" && (
          <p className="text-xs text-warning">
            {w(
              "AI 增强当前不可用，已有识别结果与来源仍可查看。",
              "AI enhancement is unavailable. Existing recognition results and sources remain accessible.",
            )}
          </p>
        )}
        {job.failure && (
          <div className="rounded-lg border border-destructive/20 p-3">
            <p className="mb-2 text-xs font-medium text-destructive">
              {w("系统处理失败", "System processing failed")}
            </p>
            <FailureDetail failure={job.failure} />
          </div>
        )}
      </section>
      <section
        className="px-5 py-5"
        aria-label={w("识别阶段时间线", "Recognition stage timeline")}
      >
        <div className="mb-4 flex items-center justify-between gap-3">
          <h3 className="text-sm font-semibold">
            {w("执行过程", "Execution timeline")}
          </h3>
          <span className="text-xs text-muted-foreground">
            {w("按来源与阶段归组", "Grouped by source and stage")}
          </span>
        </div>
        {groups.length ? (
          <ol className="space-y-0">
            {groups.map(({ key, history, latest }) => (
              <li
                key={key}
                className="relative border-l pb-3 pl-6 last:border-transparent last:pb-0"
              >
                <span
                  className={`absolute -left-2.5 top-3 flex size-5 items-center justify-center rounded-full bg-card ${latest.state === "running" ? "text-primary" : latest.state === "failed" ? "text-destructive" : latest.state === "succeeded" ? "text-success" : "text-muted-foreground"}`}
                >
                  {latest.state === "running" ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : latest.state === "failed" ? (
                    <CircleAlert className="size-4" />
                  ) : latest.state === "succeeded" ? (
                    <Check className="size-4" />
                  ) : (
                    <Clock3 className="size-4" />
                  )}
                </span>
                <details
                  open={latest.state === "running" || latest.state === "failed"}
                  className={`group rounded-lg border ${latest.state === "running" ? "border-primary/30 bg-primary/5" : latest.state === "failed" ? "border-destructive/20" : "border-transparent"}`}
                >
                  <summary className="grid grid-cols-[minmax(0,1fr)_auto] cursor-pointer list-none gap-2 rounded-lg px-3 py-3 text-sm hover:bg-muted/30 focus-visible:outline-ring sm:grid-cols-[minmax(0,1fr)_auto_auto] [&::-webkit-details-marker]:hidden">
                    <span className="row-span-2 min-w-0 sm:row-span-1">
                      <span className="flex items-center gap-2 font-medium">
                        <ChevronRight className="size-3.5 shrink-0 text-muted-foreground group-open:rotate-90" />
                        {label(latest.stage)}
                        {history.length > 1 && (
                          <span className="text-xs font-normal text-muted-foreground">
                            {history.length} {w("次记录", "runs")}
                          </span>
                        )}
                      </span>
                      <span className="mt-1 block break-all pl-5 text-xs text-muted-foreground">
                        {fileName(latest.source_document_id)}
                      </span>
                    </span>
                    <span
                      className={`text-xs sm:pt-0.5 ${latest.state === "failed" ? "text-destructive" : latest.state === "running" ? "text-primary" : "text-muted-foreground"}`}
                    >
                      {label(latest.state)}
                    </span>
                    <span className="col-start-2 text-xs tabular-nums text-muted-foreground sm:col-start-auto sm:pl-3 sm:pt-0.5">
                      {duration(
                        latest.started_at,
                        latest.state === "running"
                          ? new Date().toISOString()
                          : latest.finished_at,
                      )}
                    </span>
                  </summary>
                  <div className="space-y-4 border-t px-3 py-4">
                    {history.map((run) => (
                      <article
                        key={run.stage_run_id}
                        className="space-y-3 text-xs"
                      >
                        <div className="flex flex-wrap items-center justify-between gap-2">
                          <span className="font-medium">
                            {w("第", "Attempt")} {run.attempt}
                            {w(" 次执行", "")} · {label(run.state)}
                          </span>
                          <span className="text-muted-foreground">
                            {date(run.started_at)} →{" "}
                            {run.finished_at
                              ? date(run.finished_at)
                              : w("尚无结束时间", "No end time recorded")}
                          </span>
                        </div>
                        <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                          {[
                            [
                              w("来源大小", "Source size"),
                              `${run.source_bytes.toLocaleString()} B`,
                            ],
                            [
                              w("阶段记录行数", "Recorded stage rows"),
                              run.output_rows.toLocaleString(),
                            ],
                            [
                              w("执行耗时", "Run duration"),
                              duration(
                                run.started_at,
                                run.state === "running" && run === latest
                                  ? new Date().toISOString()
                                  : run.finished_at,
                              ),
                            ],
                          ].map(([name, value]) => (
                            <div key={name}>
                              <dt className="text-muted-foreground">{name}</dt>
                              <dd className="mt-1 tabular-nums">{value}</dd>
                            </div>
                          ))}
                        </dl>
                        {run.failure && <FailureDetail failure={run.failure} />}
                        <p className="break-all text-muted-foreground">
                          {w("阶段记录", "Stage run")}:{" "}
                          <span className="font-mono">{run.stage_run_id}</span>{" "}
                          · {run.stage}
                        </p>
                        <p className="break-all text-muted-foreground">
                          {w("来源文档", "Source document")}:{" "}
                          <span className="font-mono">
                            {run.source_document_id}
                          </span>
                        </p>
                      </article>
                    ))}
                  </div>
                </details>
              </li>
            ))}
          </ol>
        ) : (
          <p className="py-3 text-sm text-muted-foreground">
            {w(
              "尚无实际执行阶段记录。任务状态和已有识别结果保留在上方。",
              "No executed stages are recorded yet. Task state and existing recognition results are shown above.",
            )}
          </p>
        )}
        <ErrorNotice error={files.error} retry={() => void files.refetch()} />
        {files.hasNextPage && (
          <Button
            size="sm"
            variant="ghost"
            className="mt-3"
            disabled={files.isFetchingNextPage}
            onClick={() => void files.fetchNextPage()}
          >
            {w("加载更多来源文件名", "Load more source filenames")}
          </Button>
        )}
      </section>
    </div>
  );
}

function FailureDetail({ failure }: { failure: S["KickoffFailure"] }) {
  const { w } = useTaskLabels();
  return (
    <div className="space-y-2 text-xs">
      <p className="break-words text-destructive">{failure.message}</p>
      <p className="break-all font-mono text-destructive">{failure.code}</p>
      {failure.request_id && (
        <p className="break-all text-muted-foreground">
          Request ID: {failure.request_id}
        </p>
      )}
      {!!failure.evidence_refs?.length && (
        <p className="break-all text-muted-foreground">
          {w("来源范围", "Source references")}:{" "}
          {failure.evidence_refs.join(" · ")}
        </p>
      )}
      <p className="text-muted-foreground">
        {failure.retryable
          ? w(
              "系统标记此失败可重试。",
              "The system marks this failure as retryable.",
            )
          : w(
              "系统未将此失败标记为可重试。",
              "The system has not marked this failure as retryable.",
            )}
      </p>
    </div>
  );
}
