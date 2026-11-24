import { useQueries, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { useTranslation } from "react-i18next";
import { Link } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { formatCommand } from "./commandModules";
import type { W } from "./planPresentation";

type S = components["schemas"];
type Target = S["FabricConfigTarget"];
type ChangeSet = S["FabricChangeSet"];
type CommandStatus = NonNullable<Target["command_execution"]>["status"];
type CommandSteps = NonNullable<S["FabricCommandPhase"]["steps"]>;

function executionBatchQuery(change: ChangeSet, scope: unknown[], id: string) {
  return {
    queryKey: [...scope, "command-batch", id],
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
  };
}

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
        ? (change.flows_batch_ids ?? []).map((id) =>
            executionBatchQuery(change, queryKey, id),
          )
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
  const { i18n } = useTranslation();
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
  const batchInfo = useQuery({
    ...executionBatchQuery(change, queryKey, batch ?? ""),
    enabled: submitted && !!batch,
  });
  const active = change.state === "submitted";
  const record = useQuery({
    queryKey: [...queryKey, "command-node", batch, target.asset_id, active],
    enabled: submitted && !!batch,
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
    refetchInterval: active ? 3500 : false,
    retry: false,
  });
  const unit = record.data?.unit;
  const output = unit?.script_output;
  const deviceResult =
    output?.schema_version === "fabric.configuration.output.v1" &&
    output.data.asset_id === target.asset_id
      ? output.data
      : undefined;
  const step = deviceResult?.current_step;
  const phase = deviceResult?.command_execution as
    S["FabricCommandPhase"] | undefined;
  const nativeId = unit?.execution_id;
  const taskRun = unit?.task_run_id;
  const trace = useQuery({
    queryKey: [...queryKey, "command-steps", nativeId, taskRun],
    enabled: !!(phase?.steps_in_stdout && nativeId && taskRun),
    queryFn: async ({ signal }) => {
      const header = { "X-Project-ID": change.project_id };
      const path = { execution_id: nativeId! };
      const files = unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/files", {
          signal,
          params: { header, path, query: { task_run_id: taskRun! } },
        }),
      );
      const stdout = files.items.find((item) => item.name === "stdout.txt");
      if (!stdout)
        throw new Error(
          w("逐条记录文件不可用。", "The command trace file is unavailable."),
        );
      const reply = await api.GET(
        "/flows/workbench/executions/{execution_id}/file",
        {
          signal,
          parseAs: "text",
          params: { header, path, query: { file_ref: stdout.file_ref } },
        },
      );
      const prefix = "KEEL_FABRIC_COMMAND_STEPS=";
      const line = unwrap(reply)
        .split(/\r?\n/)
        .find((row) => row.startsWith(prefix));
      if (!line)
        throw new Error(
          w("文件中没有逐条执行记录。", "The file contains no command trace."),
        );
      return JSON.parse(line.slice(prefix.length)) as CommandSteps;
    },
    staleTime: Infinity,
    retry: false,
  });
  const attempts = phase?.steps ?? trace.data;
  let status =
    phase?.status ?? execution?.status ?? (active ? "pending" : undefined);
  if (!phase && !execution && unit) {
    if (
      (step === "readback" || step === "completed") &&
      frozen?.commands.length
    ) {
      status = "success";
    } else if (step === "applying" && unit.completed) {
      status = "failed";
    } else {
      status = unit.status;
    }
  }
  const submittedAt = batchInfo.data?.summary.submitted_at;
  const started = unit?.started_at ?? execution?.started_at;
  const time = execution?.ended_at ?? unit?.ended_at;
  const code = unit?.exit_code ?? execution?.exit_code;
  const error =
    phase?.error ??
    execution?.error ??
    (status !== "success"
      ? typeof deviceResult?.error === "string"
        ? deviceResult.error
        : unit?.error
      : undefined);
  const failedCommand = execution?.failed_command ?? phase?.failed_command;
  const failure = status === "failed" || status === "cancelled";
  const clock = new Intl.DateTimeFormat(i18n.language, {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    fractionalSecondDigits: 3,
  });
  const baseTime = phase ? Date.parse(phase.started_at) : NaN;
  const commandTime = (offset?: number | null) =>
    offset != null && Number.isFinite(baseTime)
      ? clock.format(baseTime + offset)
      : "—";
  const unrecordedCommand = () => {
    if (
      (attempts && phase?.status === "failed") ||
      (unit?.completed && step === "identity_precheck")
    )
      return w("未执行", "Not run");
    if (active && !time) return w("待回执", "Waiting for result");
    return w("未记录", "Unrecorded");
  };

  return (
    <section
      className="min-w-0 space-y-4 rounded-xl border bg-card p-4"
      aria-label={w("命令执行记录", "Command execution record")}
    >
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <h3 className="font-semibold">
            {w("命令执行记录", "Command execution record")}
          </h3>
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
            error={record.error || trace.error || batchInfo.error}
            retry={() => {
              if (record.error) void record.refetch();
              if (trace.error) void trace.refetch();
              if (batchInfo.error) void batchInfo.refetch();
            }}
          />
          <dl className="grid gap-x-4 gap-y-3 border-b pb-4 text-sm sm:grid-cols-4">
            {(
              [
                [w("提交", "Submitted"), submittedAt],
                [w("开始执行", "Started"), started],
                [w("执行结束", "Ended"), time],
              ] as const
            ).map(([label, at]) => (
              <div key={label}>
                <dt className="mb-1 text-xs text-muted-foreground">{label}</dt>
                <dd>
                  {at ? (
                    <time dateTime={at}>
                      <DateValue value={at} />
                    </time>
                  ) : (
                    "—"
                  )}
                </dd>
              </div>
            ))}
            <div>
              <dt className="mb-1 text-xs text-muted-foreground">
                {w("任务退出码", "Task exit code")}
              </dt>
              <dd className="font-mono">{code ?? "—"}</dd>
            </div>
          </dl>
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
              <div className="max-h-[25rem] overflow-auto">
                <table className="w-full text-left text-xs">
                  <thead className="sticky top-0 bg-card text-muted-foreground">
                    <tr className="border-b">
                      <th className="px-3 py-2">{w("命令", "Command")}</th>
                      <th className="px-3 py-2 whitespace-nowrap">
                        {w("开始", "Started")}
                      </th>
                      <th className="px-3 py-2 whitespace-nowrap">
                        {w("结束", "Ended")}
                      </th>
                      <th className="px-3 py-2 whitespace-nowrap">
                        {w("结果", "Result")}
                      </th>
                    </tr>
                  </thead>
                  <tbody className="divide-y">
                    {frozen.commands.map((command, index) => {
                      const attempt = attempts?.[index];
                      const failed = attempt && attempt[2] !== 0;
                      const result = failed
                        ? w("失败", "Failed")
                        : w("成功", "Succeeded");
                      return (
                        <tr key={index}>
                          <td className="min-w-32 px-3 py-2 break-all">
                            <span className="mr-2 text-muted-foreground">
                              {index + 1}
                            </span>
                            <code>{formatCommand(command)}</code>
                          </td>
                          <td className="px-3 py-2 font-mono whitespace-nowrap">
                            {commandTime(attempt?.[0])}
                          </td>
                          <td className="px-3 py-2 font-mono whitespace-nowrap">
                            {commandTime(attempt?.[1])}
                          </td>
                          <td
                            className={`px-3 py-2 whitespace-nowrap ${failed ? "text-destructive" : attempt ? "text-success" : "text-muted-foreground"}`}
                          >
                            {attempt ? result : unrecordedCommand()}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
              </div>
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
