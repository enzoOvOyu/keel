import { useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link } from "@/routing";
import { Button } from "@keel/ui/components/button";
import {
  Dialog,
  DialogTrigger,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { ErrorNotice } from "../admin/common";
import { TargetResult } from "./Configuration";
import { TaskState } from "./TaskRecords";
import { CommandExecutionDetail } from "./CommandExecutionResults";
import type { W } from "./planPresentation";

type S = components["schemas"];

export const targetLabels: Record<string, [string, string]> = {
  ready: ["待配置", "Needs configuration"],
  unchanged: ["与目标一致", "Matches target"],
  missing_information: ["需补信息", "Missing input"],
  unsupported: ["暂不适用", "Unsupported"],
  pending: ["执行中", "Executing"],
  applied: ["已核对配置", "Configuration verified"],
  failed: ["需处理", "Needs attention"],
  conflict: ["信息冲突", "Conflict"],
};
export function commandDispatched(change?: S["FabricChangeSet"]) {
  return !!(change?.command_execution || change?.flows_batch_ids?.length);
}
export function commandSubmitted(
  change: S["FabricChangeSet"],
  target: S["FabricConfigTarget"],
) {
  return !!(
    target.command_execution ||
    target.flows_batch_id ||
    change.submitted_asset_ids?.includes(target.asset_id)
  );
}
export function ExecutionResults({
  change,
  target,
  w,
  queryKey,
  loading,
  showTarget = true,
  showReadback = true,
}: {
  change: S["FabricChangeSet"];
  target?: S["FabricConfigTarget"];
  w: W;
  queryKey: unknown[];
  loading?: boolean;
  showTarget?: boolean;
  showReadback?: boolean;
}) {
  const batchIds = change.flows_batch_ids ?? [];
  const direct =
    commandDispatched(change) ||
    (change.state === "submitted" && !target?.execution_id);
  return (
    <div className="space-y-4">
      {direct && target && (
        <CommandExecutionDetail
          change={change}
          target={target}
          queryKey={queryKey}
          submitted={commandSubmitted(change, target)}
          w={w}
        />
      )}
      {direct && !target && (
        <div className="space-y-3 rounded-xl border bg-card p-4 text-sm">
          <p className="text-muted-foreground">
            {loading
              ? w("正在加载设备执行结果…", "Loading device execution results…")
              : w(
                  "选择设备查看命令执行记录。",
                  "Select a device to view its execution record.",
                )}
          </p>
          {!loading && batchIds.length > 0 && (
            <div className="flex flex-wrap gap-2">
              {batchIds.map((batch, i) => (
                <Button asChild key={batch} variant="outline" size="sm">
                  <Link to={`/flows/jobs/${batch}?record=run`}>
                    {w("执行批次", "Execution batch")} {i + 1}
                  </Link>
                </Button>
              ))}
            </div>
          )}
        </div>
      )}
      {!direct && target?.execution_id && (
        <section className="space-y-3 rounded-xl border bg-card p-4">
          <h3 className="text-sm font-semibold">
            {w("设备执行记录", "Device execution record")}
          </h3>
          <LegacyExecutionResults
            executionId={target.execution_id}
            w={w}
            queryKey={queryKey}
          />
        </section>
      )}
      {target && showTarget && (
        <TargetResult
          key={target.asset_id}
          target={target}
          w={w}
          state={(s) => (targetLabels[s] ? w(...targetLabels[s]) : s)}
        />
      )}
      {showReadback && change.dry_run_batches.length ? (
        <section className="space-y-3 rounded-xl border bg-card p-4">
          <h3 className="text-sm font-semibold">
            {w("只读回采记录", "Read-only collection history")}
          </h3>
          <LegacyExecutionResults
            batches={change.dry_run_batches}
            w={w}
            queryKey={queryKey}
          />
        </section>
      ) : (
        !direct &&
        !target?.execution_id && (
          <p className="rounded-xl border bg-card p-4 text-sm text-muted-foreground">
            {loading
              ? w("正在加载设备执行结果…", "Loading device execution results…")
              : w(
                  "尚无执行记录。可先只读回采，或保存命令后审阅提交。",
                  "No executions yet. Collect read-only state or save and review commands first.",
                )}
          </p>
        )
      )}
    </div>
  );
}

function LegacyExecutionResults({
  batches = [],
  executionId,
  w,
  queryKey,
}: {
  batches?: S["FabricDryRunBatch"][];
  executionId?: string;
  w: W;
  queryKey: unknown[];
}) {
  const executions = [
    ...new Set([
      ...(executionId ? [executionId] : []),
      ...batches.flatMap((b) => (b.execution_id ? [b.execution_id] : [])),
    ]),
  ];
  const [picked, setPicked] = useState("");
  const id = executions.includes(picked) ? picked : executionId;
  const execution = useQuery({
    queryKey: [...queryKey, "execution", id],
    enabled: !!id,
    queryFn: ({ signal }) =>
      api
        .GET("/auto-jobs/executions/{execution_id}", {
          signal,
          params: { path: { execution_id: id! } },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      ["queued", "running", "paused", "unknown"].includes(
        q.state.data?.status || "",
      )
        ? 2500
        : false,
    retry: false,
  });
  const logs = useInfiniteQuery({
    queryKey: [...queryKey, "logs", id],
    enabled: !!id,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/auto-jobs/executions/{execution_id}/logs", {
          signal,
          params: {
            path: { execution_id: id! },
            query: { cursor: pageParam, limit: 100 },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    refetchInterval: ["queued", "running"].includes(
      execution.data?.status || "",
    )
      ? 3000
      : false,
    retry: false,
  });
  return (
    <div className="space-y-4">
      {batches.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {batches.map((b) => {
            const key = `${b.round || 0}:${b.batch_index}`;
            const content = (
              <>
                {w("回采", "Readback")} {b.round || 0} · {b.batch_index + 1}
                <TaskState
                  state={b.state === "success" ? "succeeded" : b.state}
                />
              </>
            );
            return b.flows_batch_id ? (
              <Button asChild key={key} size="sm" variant="outline">
                <Link to={`/flows/jobs/${b.flows_batch_id}?record=run`}>
                  {content}
                </Link>
              </Button>
            ) : (
              <Button
                key={key}
                size="sm"
                variant={id === b.execution_id ? "secondary" : "outline"}
                onClick={() => b.execution_id && setPicked(b.execution_id)}
                disabled={!b.execution_id}
              >
                {content}
              </Button>
            );
          })}
        </div>
      )}
      {batches
        .filter((batch) => batch.state === "failed" && batch.message)
        .slice(-1)
        .map((batch) => (
          <p
            key={`${batch.round}:${batch.batch_index}`}
            role="alert"
            className="text-sm text-destructive"
          >
            {batch.message}
          </p>
        ))}
      {id && (
        <>
          <ErrorNotice error={execution.error || logs.error} />
          {execution.data && (
            <div className="flex flex-wrap items-center gap-3 text-sm">
              <TaskState
                state={
                  execution.data.status === "success"
                    ? "succeeded"
                    : execution.data.status
                }
              />
              <span>
                {execution.data.flow_id} · r{execution.data.flow_revision}
              </span>
              {execution.data.error && (
                <p className="w-full text-destructive">
                  {execution.data.error}
                </p>
              )}
            </div>
          )}
          <div
            className="max-h-[370px] overflow-auto rounded-lg border bg-muted/20 p-4 font-mono text-xs leading-6"
            aria-label={w("执行日志", "Execution logs")}
          >
            {logs.isPending && (
              <p role="status" className="text-muted-foreground">
                {w("加载日志…", "Loading logs…")}
              </p>
            )}
            {logs.data?.pages
              .flatMap((p) => p.items)
              .map((l, i) => (
                <div key={i} className="flex gap-3">
                  <span className="shrink-0 text-muted-foreground">
                    {l.timestamp.slice(11, 19)} {l.level}
                  </span>
                  <span className="break-all whitespace-pre-wrap">
                    {l.message}
                  </span>
                </div>
              ))}
            {logs.data?.pages[0]?.items.length === 0 && (
              <p className="text-muted-foreground">
                {w("暂无日志。", "No logs yet.")}
              </p>
            )}
          </div>
          {logs.hasNextPage && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => logs.fetchNextPage()}
              disabled={logs.isFetchingNextPage}
            >
              {w("更多日志", "More logs")}
            </Button>
          )}
          {execution.data?.outputs && (
            <Dialog>
              <DialogTrigger asChild>
                <Button size="sm" variant="outline">
                  {w("执行原始结果", "Raw execution output")}
                </Button>
              </DialogTrigger>
              <DialogContent className="sm:max-w-2xl">
                <DialogHeader>
                  <DialogTitle>
                    {w("执行原始结果", "Raw execution output")}
                  </DialogTitle>
                  <DialogDescription>
                    {execution.data.flow_id} · r{execution.data.flow_revision}
                  </DialogDescription>
                </DialogHeader>
                <pre className="max-h-[70vh] overflow-auto whitespace-pre-wrap text-xs">
                  {JSON.stringify(execution.data.outputs, null, 2)}
                </pre>
              </DialogContent>
            </Dialog>
          )}
        </>
      )}
    </div>
  );
}
