import { useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowUpRight, Radio, Sparkles } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Link } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { TaskLogAsk } from "../flows/TaskLogAsk";
import "../flows/scriptRecordI18n";
import "../flows/scriptTasksI18n";
import "../flows/batchI18n";
import { RelatedFlows } from "./ExecutionEvidence";
import { short } from "./ExecutionShared";
import type { Batch, S, Scope, Target, Words } from "./ExecutionShared";

export function AlignmentExecution({
  cacheKey,
  scope,
  batch,
  target,
  targets,
  w,
}: {
  cacheKey: unknown[];
  scope: Scope;
  batch: Batch;
  target: Target;
  targets: Target[];
  w: Words;
}) {
  const { t } = useTranslation();
  const canRead = scope.permissions.includes("autojobs.execution.read");
  const canAnalyze = scope.permissions.includes("flows.manage");
  const flow = target.baseline?.flow_batch_id;
  const header = { "X-Project-ID": scope.project };
  const active = target.baseline?.state === "pending";
  const taskInProgress = (summary: S["ScriptBatchSummary"] | undefined) => {
    const status = summary?.runtime?.status;
    if (status) return status === "pending" || status === "running";
    return (
      active &&
      (summary?.dispatch_state === "accepted" ||
        summary?.dispatch_state === "dispatched")
    );
  };
  const detail = useQuery({
    queryKey: [...cacheKey, "alignment-flow", flow],
    enabled: !!flow && canRead,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}", {
          signal,
          params: {
            header,
            path: { batch_id: flow! },
            query: { limit: 1, view: "directory" },
          },
        })
        .then(unwrap),
    refetchInterval: ({ state }) =>
      taskInProgress(state.data?.summary) ? 4500 : false,
  });
  const summary = detail.data?.summary;
  const linked = summary?.caller_module === "provision";
  const record = useQuery({
    queryKey: [
      ...cacheKey,
      "alignment-record",
      flow,
      target.asset_id,
      summary?.runtime?.status,
    ],
    enabled: !!flow && linked && canRead,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}/record", {
          signal,
          params: {
            header,
            path: { batch_id: flow! },
            query: { unit_id: target.asset_id },
          },
        })
        .then(unwrap),
    refetchInterval: taskInProgress(summary) ? 4500 : false,
  });
  const unit = record.data?.unit;
  const [ask, setAsk] = useState(false);
  const [wide, setWide] = useState(false);
  const askButton = useRef<HTMLButtonElement>(null);
  const logs =
    "/flows/jobs/" +
    flow +
    "?device=" +
    encodeURIComponent(target.asset_id) +
    "&record=run";
  const collected = targets.filter((item) =>
    ["mismatch", "passed", "recorded"].includes(item.baseline?.state ?? ""),
  ).length;
  const failed = targets.filter(
    (item) => item.baseline?.state === "failed",
  ).length;
  const pending = targets.filter(
    (item) => item.baseline?.state === "pending",
  ).length;
  return (
    <aside
      className="min-w-0 overflow-hidden rounded-lg border bg-card lg:col-span-2 xl:col-span-1"
      aria-labelledby="alignment-flows"
    >
      <header className="flex items-center gap-2 border-b px-4 py-3">
        <Radio className="size-4 shrink-0 text-primary" />
        <h2 id="alignment-flows" className="font-semibold">
          {w("任务与进度", "Tasks and progress")}
        </h2>
      </header>
      <div className="space-y-4 p-4">
        <dl className="grid grid-cols-3 gap-2 text-sm">
          <div>
            <dt className="text-xs text-muted-foreground">
              {w("已核对", "Reconciled")}
            </dt>
            <dd className="mt-1 font-semibold tabular-nums">
              {collected} / {targets.length}
            </dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">
              {w("待核对", "Pending")}
            </dt>
            <dd className="mt-1 font-semibold tabular-nums">{pending}</dd>
          </div>
          <div>
            <dt className="text-xs text-muted-foreground">
              {w("采集失败", "Failed")}
            </dt>
            <dd
              className={
                "mt-1 font-semibold tabular-nums " +
                (failed ? "text-destructive" : "")
              }
            >
              {failed}
            </dd>
          </div>
        </dl>
        {collected > 0 && collected < targets.length && (
          <p className="text-xs text-muted-foreground">
            {w(
              "部分设备已有采集结论。",
              "Some devices have reconciled results.",
            )}
          </p>
        )}
        <div className="space-y-3 border-t pt-3">
          <h3 className="break-words text-sm font-semibold">
            {target.display_name}
          </h3>
          {!canRead ? (
            <p className="text-sm text-muted-foreground">
              {w(
                "查看任务和日志需要 Flows 执行读取权限。",
                "Viewing tasks and logs requires Flows execution read access.",
              )}
            </p>
          ) : !flow ? (
            <p className="text-sm text-muted-foreground">
              {active
                ? w(
                    "采集请求已记录，Flows 任务编号待确认。",
                    "The collection request is recorded. A Flows task reference is pending.",
                  )
                : w(
                    "此设备没有关联的采集任务。",
                    "This device has no linked collection task.",
                  )}
            </p>
          ) : (
            <>
              <ErrorNotice
                error={detail.error}
                retry={() => detail.refetch()}
              />
              <ErrorNotice
                error={record.error}
                retry={() => record.refetch()}
              />
              {(detail.isPending || (linked && record.isPending)) && (
                <Skeleton className="h-20" />
              )}
              {summary && !linked && (
                <p role="status" className="text-sm text-muted-foreground">
                  {w(
                    "关联任务的来源与 Provision 不符。",
                    "The linked task has a different source module.",
                  )}
                </p>
              )}
              {linked && (
                <>
                  <p className="break-words text-sm font-medium">
                    {summary.name}
                  </p>
                  <dl className="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2 gap-y-2 text-xs">
                    <dt className="text-muted-foreground">
                      {w("任务编号", "Task ID")}
                    </dt>
                    <dd>
                      <code title={flow}>{short(flow)}</code>
                    </dd>
                    <dt className="text-muted-foreground">
                      {w("派发", "Dispatch")}
                    </dt>
                    <dd>
                      <Badge
                        variant={
                          summary.dispatch_state === "failed"
                            ? "destructive"
                            : "outline"
                        }
                      >
                        {t("scripts.dispatchState." + summary.dispatch_state)}
                      </Badge>
                    </dd>
                    <dt className="text-muted-foreground">
                      {w("设备运行", "Device run")}
                    </dt>
                    <dd>
                      {unit ? (
                        <Badge
                          variant={
                            unit.status === "failed" ? "destructive" : "outline"
                          }
                        >
                          {t("batch.status." + unit.status)}
                        </Badge>
                      ) : (
                        "—"
                      )}
                    </dd>
                    {unit?.exit_code != null && (
                      <>
                        <dt className="text-muted-foreground">
                          {w("退出码", "Exit code")}
                        </dt>
                        <dd>
                          <code>{unit.exit_code}</code>
                        </dd>
                      </>
                    )}
                    <dt className="text-muted-foreground">
                      {w("提交时间", "Submitted")}
                    </dt>
                    <dd>
                      <DateValue value={summary.submitted_at} />
                    </dd>
                  </dl>
                  {(unit?.error || summary.message) && (
                    <p
                      role="status"
                      className="break-words text-sm text-muted-foreground"
                    >
                      {unit?.error || summary.message}
                    </p>
                  )}
                  <div className="flex flex-wrap gap-2">
                    <Button size="sm" variant="outline" asChild>
                      <Link to={logs}>
                        {w("输出和日志", "Output and logs")} <ArrowUpRight />
                      </Link>
                    </Button>
                    {canAnalyze && unit?.execution_id && (
                      <Button
                        ref={askButton}
                        size="sm"
                        variant="ghost"
                        onClick={() => {
                          setWide(false);
                          setAsk(true);
                        }}
                      >
                        <Sparkles /> {w("问日志", "Ask about logs")}
                      </Button>
                    )}
                  </div>
                </>
              )}
            </>
          )}
        </div>
        {canRead && (
          <RelatedFlows
            project={scope.project}
            cacheKey={cacheKey}
            text="RoCE"
            label={w("RoCE 验证（模拟）", "RoCE verification (simulated)")}
            batch={batch.batch_id}
            suffix="/nic-roce-verification-simulation"
            device={target.asset_id}
            w={w}
          />
        )}
      </div>
      {canAnalyze && flow && unit?.execution_id && ask && (
        <Sheet open onOpenChange={setAsk}>
          <SheetContent
            showCloseButton={false}
            onCloseAutoFocus={(event) => {
              event.preventDefault();
              askButton.current?.focus();
            }}
            className={
              wide
                ? "w-full gap-0 overflow-y-auto sm:max-w-3xl"
                : "w-full gap-0 overflow-y-auto sm:max-w-md"
            }
          >
            <SheetHeader className="sr-only">
              <SheetTitle>{w("问日志", "Ask about logs")}</SheetTitle>
              <SheetDescription>{target.display_name}</SheetDescription>
            </SheetHeader>
            <TaskLogAsk
              project={scope.project}
              batch={flow}
              unit={target.asset_id}
              execution={unit.execution_id}
              label={target.display_name}
              open
              wide={wide}
              onClose={() => setAsk(false)}
              onResize={() => setWide((value) => !value)}
            />
          </SheetContent>
        </Sheet>
      )}
    </aside>
  );
}
