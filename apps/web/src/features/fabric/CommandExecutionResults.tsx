import { useQueries, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Link } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { formatCommand } from "./commandModules";
import type { W } from "./planPresentation";

type S = components["schemas"];
type Target = S["FabricConfigTarget"];
type ChangeSet = S["FabricChangeSet"];
type CommandStatus = NonNullable<Target["command_execution"]>["status"];

const commandStatusLabels: Record<CommandStatus, [string, string]> = {
  pending: ["待执行", "Pending"],
  running: ["执行中", "Running"],
  success: ["执行成功", "Succeeded"],
  failed: ["执行失败", "Failed"],
  warning: ["执行有警告", "Warning"],
  cancelled: ["已取消", "Cancelled"],
  unknown: ["状态未知", "Unknown"],
};

export function CommandExecutionStatus({
  status = "unknown",
  submitted,
  w,
}: {
  status?: CommandStatus;
  submitted: boolean;
  w: W;
}) {
  return (
    <Badge
      variant={status === "failed" ? "destructive" : "outline"}
      className={
        status === "success"
          ? "text-success"
          : status === "warning"
            ? "text-warning"
            : undefined
      }
    >
      {submitted
        ? w(...commandStatusLabels[status])
        : w("未提交", "Not submitted")}
    </Badge>
  );
}

export function CommandExecutionSummary({
  change,
  queryKey,
  w,
}: {
  change: ChangeSet;
  queryKey: unknown[];
  w: W;
}) {
  const execution = change.command_execution;
  const historical = useQueries({
    queries:
      !execution && change.state !== "submitted"
        ? (change.flows_batch_ids ?? []).map((id) => ({
            queryKey: [...queryKey, "historical-command-batch", id],
            queryFn: ({ signal }: { signal: AbortSignal }) =>
              api
                .GET("/flows/script-batches/{batch_id}", {
                  signal,
                  params: {
                    header: { "X-Project-ID": change.project_id },
                    path: { batch_id: id },
                    query: { view: "directory", limit: 1 },
                  },
                })
                .then(unwrap),
            staleTime: 30_000,
            retry: false,
          }))
        : [],
  });
  const submitted = execution?.submitted ?? change.submitted_asset_ids?.length;
  const directory = historical.map(({ data }) => data?.progress?.counts);
  const directoryTotal = directory.reduce(
    (sum, item) => sum + (item?.total ?? 0),
    0,
  );
  const completeDirectory =
    directory.length > 0 &&
    directory.every(Boolean) &&
    (submitted === undefined || submitted === directoryTotal);
  const endings = historical.map(({ data }) => data?.execution?.ended_at);
  const endedAt =
    execution?.ended_at ??
    (endings.length && endings.every((time): time is string => !!time)
      ? endings.reduce((latest, time) =>
          Date.parse(time) > Date.parse(latest) ? time : latest,
        )
      : undefined);
  const nativeCount = (key: "success" | "failed" | "running" | "pending") =>
    completeDirectory
      ? directory.reduce((sum, item) => sum + (item?.[key] ?? 0), 0)
      : undefined;
  const counts = [
    [
      w("已提交", "Submitted"),
      submitted ?? (completeDirectory ? directoryTotal : undefined),
    ],
    [w("成功", "Succeeded"), execution?.succeeded ?? nativeCount("success")],
    [w("失败", "Failed"), execution?.failed ?? nativeCount("failed")],
    [w("执行中", "Running"), execution?.running ?? nativeCount("running")],
    [w("待执行", "Pending"), execution?.pending ?? nativeCount("pending")],
  ] as const;
  const other =
    (submitted ?? directoryTotal) -
    counts.slice(1).reduce((sum, [, count]) => sum + (count ?? 0), 0);
  const title = completeDirectory
    ? w("历史工程任务结果", "Historical engineering task results")
    : w("设备命令执行汇总", "Device command execution summary");
  return (
    <section
      className="space-y-2 rounded-lg border bg-card px-4 py-3"
      aria-label={title}
      aria-busy={historical.some((batch) => batch.isPending)}
    >
      {completeDirectory && <h3 className="text-sm font-medium">{title}</h3>}
      <div className="flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
        <dl className="flex flex-wrap gap-x-8 gap-y-2">
          {counts.map(([label, count]) => (
            <div key={label} className="flex items-baseline gap-2">
              <dt className="text-xs text-muted-foreground">{label}</dt>
              <dd className="font-semibold tabular-nums">{count ?? "—"}</dd>
            </div>
          ))}
          {(execution || completeDirectory) && other > 0 && (
            <div className="flex items-baseline gap-2">
              <dt className="text-xs text-muted-foreground">
                {w("其他状态", "Other states")}
              </dt>
              <dd className="font-semibold tabular-nums">{other}</dd>
            </div>
          )}
        </dl>
        {endedAt && (
          <p className="text-xs text-muted-foreground">
            {w("批次结束时间", "Batch ended")}{" "}
            <time dateTime={endedAt}>
              <DateValue value={endedAt} />
            </time>
          </p>
        )}
      </div>
    </section>
  );
}

export function CommandExecutionDetail({
  change,
  target,
  queryKey,
  submitted,
  w,
}: {
  change: ChangeSet;
  target: Target;
  queryKey: unknown[];
  submitted: boolean;
  w: W;
}) {
  const execution = target.command_execution;
  const revision = change.submitted_command_revision;
  const commands = useQuery({
    queryKey: [
      ...queryKey,
      "submitted-commands",
      change.changeset_id,
      revision,
      target.asset_id,
    ],
    enabled: submitted && !!revision,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/commands", {
          signal,
          params: {
            path: { changeset_id: change.changeset_id },
            query: { asset_id: target.asset_id },
          },
        })
        .then(unwrap),
    staleTime: Infinity,
    retry: false,
  });
  const frozen =
    commands.data?.revision === revision
      ? commands.data?.targets.find((item) => item.asset_id === target.asset_id)
      : undefined;
  const batch = target.flows_batch_id;
  const historical = useQuery({
    queryKey: [...queryKey, "historical-command-node", batch, target.asset_id],
    enabled: submitted && !!batch && !execution,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}/record", {
          signal,
          params: {
            header: { "X-Project-ID": change.project_id },
            path: { batch_id: batch! },
            query: { unit_id: target.asset_id },
          },
        })
        .then(unwrap),
    staleTime: 30_000,
    retry: false,
  });
  const unit = !execution ? historical.data?.unit : undefined;
  const output = unit?.script_output;
  const deviceResult =
    output?.schema_version === "fabric.configuration.output.v1" &&
    output.data.asset_id === target.asset_id
      ? output.data
      : undefined;
  const step = deviceResult?.current_step;
  let status =
    execution?.status ?? (change.state === "submitted" ? "pending" : undefined);
  if (unit) {
    if (
      (step === "readback" || step === "completed") &&
      frozen?.commands.length
    ) {
      status = "success";
    } else if (step === "applying" && unit.completed) {
      status = "failed";
    } else if (["pending", "running", "cancelled"].includes(unit.status)) {
      status = unit.status;
    } else {
      status = "unknown";
    }
  }
  const time = execution?.ended_at ?? unit?.ended_at;
  const code = execution?.exit_code ?? unit?.exit_code;
  const error =
    execution?.error ??
    (status !== "success"
      ? typeof deviceResult?.error === "string"
        ? deviceResult.error
        : unit?.error
      : undefined);
  const failedCommand = execution?.failed_command;
  const failure = status === "failed" || status === "cancelled";

  return (
    <section className="space-y-4">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <h3 className="break-all font-semibold">{target.display_name}</h3>
          <CommandExecutionStatus status={status} submitted={submitted} w={w} />
        </div>
        {submitted && target.flows_batch_id && (
          <Button asChild variant="outline" size="sm">
            <Link
              to={`/flows/jobs/${target.flows_batch_id}?device=${target.asset_id}&record=run`}
            >
              {w("查看设备执行日志", "Device execution logs")}
            </Link>
          </Button>
        )}
      </header>
      {submitted && (
        <>
          <ErrorNotice
            error={historical.error}
            retry={() => void historical.refetch()}
          />
          {(failure || error || failedCommand) && (
            <div className="space-y-2 rounded-lg border border-destructive/20 bg-destructive/5 p-3 text-sm">
              <h4 className="font-medium text-destructive">
                {w("执行异常", "Execution issue")}
              </h4>
              {failedCommand && (
                <p className="flex flex-wrap items-baseline gap-2">
                  <span className="text-muted-foreground">
                    {w("失败命令", "Failed command")}
                  </span>
                  <code className="break-all">{failedCommand}</code>
                </p>
              )}
              {error && (
                <p className="break-words whitespace-pre-wrap">{error}</p>
              )}
              {failure && !error && !failedCommand && (
                <p className="text-muted-foreground">
                  {w(
                    "执行回执未提供失败详情。",
                    "The execution receipt contains no failure details.",
                  )}
                </p>
              )}
            </div>
          )}
          <dl className="flex flex-wrap gap-x-6 gap-y-2 text-xs">
            <div className="flex items-baseline gap-2">
              <dt className="text-muted-foreground">
                {w("结束时间", "Ended")}
              </dt>
              <dd>
                {time ? (
                  <time dateTime={time}>
                    <DateValue value={time} />
                  </time>
                ) : (
                  "—"
                )}
              </dd>
            </div>
            {code != null && (
              <div className="flex items-baseline gap-2">
                <dt className="text-muted-foreground">
                  {unit
                    ? w("设备任务退出码", "Device task exit code")
                    : w("退出码", "Exit code")}
                </dt>
                <dd className="font-mono">{code}</dd>
              </div>
            )}
          </dl>
          <section className="overflow-hidden rounded-lg border">
            <header className="flex flex-wrap items-center justify-between gap-2 border-b bg-muted/20 px-3 py-2">
              <h4 className="text-sm font-medium">
                {w("本次提交的命令", "Submitted commands")}
              </h4>
              <span className="text-xs text-muted-foreground">
                {revision ? `r${revision}` : "—"} ·{" "}
                {execution?.command_count ?? frozen?.commands.length ?? "—"}
              </span>
            </header>
            {revision && commands.isPending ? (
              <p role="status" className="p-3 text-sm text-muted-foreground">
                {w("正在读取已提交的命令…", "Loading submitted commands…")}
              </p>
            ) : commands.error ? (
              <div className="p-3">
                <ErrorNotice error={commands.error} />
              </div>
            ) : frozen?.commands.length ? (
              <ol className="max-h-80 list-decimal space-y-1 overflow-auto py-3 pr-3 pl-12 font-mono text-xs leading-relaxed marker:text-muted-foreground">
                {frozen.commands.map((command, index) => (
                  <li
                    key={index}
                    className="break-all whitespace-pre-wrap pl-1"
                  >
                    <code>{formatCommand(command)}</code>
                  </li>
                ))}
              </ol>
            ) : (
              <p className="p-3 text-sm text-muted-foreground">
                {w(
                  "当前没有可读取的已提交命令。",
                  "No submitted command list is available.",
                )}
              </p>
            )}
          </section>
        </>
      )}
    </section>
  );
}
