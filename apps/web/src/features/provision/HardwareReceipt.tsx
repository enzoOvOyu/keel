import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  ArrowUpRight,
  Check,
  Clock3,
  RefreshCw,
  Server,
} from "lucide-react";
import { Link } from "react-router-dom";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Confirm, DateValue, ErrorNotice } from "../admin/common";
import { useSession } from "../auth/session";
import {
  hardwareLabel,
  provisionHardwarePath,
  useHardwareText,
  type HardwareScope,
} from "./hardware-ui";

type Action = "approve" | "execute" | "reconcile" | "reboot" | "cancel";
function awaitingDispatch(
  value: import("./hardware-ui").HardwareOperation | undefined,
) {
  return (
    value?.state === "approved" &&
    value.firmware_executions?.some(
      (receipt) =>
        receipt.phase === "execute" &&
        (receipt.dispatch_state === "dispatching" ||
          (receipt.dispatch_state === "dispatched" &&
            ["CREATED", "QUEUED", "RUNNING", "RESTARTED"].includes(
              receipt.native_state ?? "",
            ))),
    )
  );
}
const runningStates = ["queued", "running", "verifying", "waiting_device"];

export function HardwareReceipt({
  scope,
  operationId,
}: {
  scope: HardwareScope;
  operationId: string;
}) {
  const text = useHardwareText();
  const cache = useQueryClient();
  const { session } = useSession();
  const [selected, setSelected] = useState<string>();
  const [action, setAction] = useState<Action>();
  const path = { operation_id: operationId };
  const key = [...scope.key, "operation", operationId];
  const result = useQuery({
    queryKey: key,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/hardware-operations/{operation_id}", {
          signal,
          params: { path },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      runningStates.includes(q.state.data?.state ?? "") ||
      awaitingDispatch(q.state.data)
        ? 3500
        : false,
    retry: false,
  });
  const command = useMutation({
    mutationFn: (action: Action) => {
      const params = { path, header: csrfHeaders() };
      switch (action) {
        case "approve":
          return api
            .POST("/provision/hardware-operations/{operation_id}/approve", {
              params,
            })
            .then(unwrap);
        case "execute":
          return api
            .POST("/provision/hardware-operations/{operation_id}/execute", {
              params,
            })
            .then(unwrap);
        case "reconcile":
          return api
            .POST("/provision/hardware-operations/{operation_id}/reconcile", {
              params,
            })
            .then(unwrap);
        case "reboot":
          return api
            .POST("/provision/hardware-operations/{operation_id}/reboot", {
              params,
            })
            .then(unwrap);
        case "cancel":
          return api
            .POST("/provision/hardware-operations/{operation_id}/cancel", {
              params,
            })
            .then(unwrap);
      }
    },
    onSuccess: (value) => {
      cache.setQueryData(key, value);
      void cache.invalidateQueries({ queryKey: [...scope.key, "operations"] });
      setAction(undefined);
    },
  });
  const op = result.data;
  const displayState = awaitingDispatch(op) ? "queued" : op?.state;
  const selectId = selected ?? op?.targets[0]?.asset_id;
  const target = op?.targets.find((t) => t.asset_id === selectId);
  const labels: Record<Action, string> = {
    approve: text("批准计划", "Approve plan"),
    execute: text("开始执行", "Start execution"),
    reconcile: text("重新核查结果", "Reconcile device result"),
    reboot: text("重启并应用", "Reboot and apply"),
    cancel: text("取消未开始的操作", "Cancel pending operation"),
  };
  const history =
    provisionHardwarePath(scope) +
    (scope.deployment ? "&" : "?") +
    "view=history";
  const server = useQuery({
    queryKey: [...scope.key, "target-label", selectId],
    enabled: !!selectId,
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/assets/{assetId}", {
          signal,
          params: { path: { assetId: selectId! } },
        })
        .then(unwrap),
  });
  const canApprove =
    scope.permissions.includes("provision.hardware.approve") &&
    (!op?.created_by || op.created_by !== session?.user.user_id);
  const canExecute = scope.permissions.includes("provision.hardware.execute");
  const body = op
    ? op.kind === "bios"
      ? op.bios_attributes
      : op.kind === "boot"
        ? { boot_target: op.boot_target, mode: op.boot_enabled }
        : op.kind === "power"
          ? { action: op.power_action }
          : op.kind === "firmware"
            ? {
                package_id: op.firmware_package_id,
                canary: op.canary,
                max_parallel: op.max_parallel,
              }
            : undefined
    : undefined;
  return (
    <div className="space-y-5">
      <Button asChild variant="ghost" size="sm" className="-ml-2">
        <Link to={history}>
          <ArrowLeft />
          {text("操作记录", "Operations")}
        </Link>
      </Button>
      {result.isPending && <Skeleton className="h-72" />}
      <ErrorNotice error={result.error} retry={() => result.refetch()} />
      {op && (
        <>
          <header className="flex flex-wrap items-end justify-between gap-4">
            <div>
              <div className="flex flex-wrap items-center gap-2">
                <h1>{hardwareLabel(op.kind, text)}</h1>
                <Badge
                  variant={op.state === "succeeded" ? "default" : "outline"}
                >
                  {hardwareLabel(displayState ?? op.state, text)}
                </Badge>
              </div>
              <p className="mt-2 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
                <Clock3 className="size-4" />
                <DateValue value={op.created_at} />
                <span>·</span>
                {op.targets.length} {text("台设备", "devices")}
              </p>
              <p className="mt-1 break-all font-mono text-xs text-muted-foreground">
                {op.operation_id}
              </p>
            </div>
            <div className="flex flex-wrap gap-2">
              {op.state === "awaiting_approval" && canApprove && (
                <Button onClick={() => setAction("approve")}>
                  <Check />
                  {labels.approve}
                </Button>
              )}
              {op.state === "approved" &&
                !awaitingDispatch(op) &&
                canExecute && (
                  <Button onClick={() => setAction("execute")}>
                    {labels.execute}
                  </Button>
                )}
              {op.state === "reboot_required" && canExecute && (
                <Button onClick={() => setAction("reboot")}>
                  {labels.reboot}
                </Button>
              )}
              {[
                "queued",
                "waiting_device",
                "unknown",
                "verifying",
                "partial",
              ].includes(op.state) &&
                canExecute && (
                  <Button
                    variant="outline"
                    disabled={command.isPending}
                    onClick={() => command.mutate("reconcile")}
                  >
                    <RefreshCw />
                    {labels.reconcile}
                  </Button>
                )}
              {[
                "awaiting_approval",
                "approved",
                "queued",
                "waiting_device",
                "reboot_required",
              ].includes(op.state) &&
                canExecute &&
                op.targets.some(
                  (target) =>
                    target.state === "queued" || target.state === "blocked",
                ) && (
                  <Button variant="ghost" onClick={() => setAction("cancel")}>
                    {labels.cancel}
                  </Button>
                )}
            </div>
          </header>
          {op.state === "awaiting_approval" && !canApprove && (
            <p className="rounded-lg border bg-muted/35 px-4 py-3 text-sm text-muted-foreground">
              {text(
                "等待另一位有审批权限的成员批准。",
                "Waiting for a different authorized member to approve.",
              )}
            </p>
          )}
          {!action && <ErrorNotice error={command.error} />}
          <div className="grid items-start gap-4 lg:grid-cols-[minmax(15rem,0.6fr)_minmax(0,1.4fr)]">
            <div className="min-w-0 space-y-3">
              <section className="overflow-hidden rounded-xl border bg-card">
                <h2 className="border-b px-4 py-3 text-sm font-semibold">
                  {text("目标设备", "Target devices")}
                </h2>
                <div className="max-h-[32rem] overflow-auto divide-y">
                  {op.targets.map((item, index) => (
                    <button
                      key={item.asset_id}
                      onClick={() => setSelected(item.asset_id)}
                      aria-pressed={item.asset_id === selectId}
                      className={
                        "flex w-full items-center gap-3 px-3 py-3 text-left text-sm focus-visible:outline-ring " +
                        (item.asset_id === selectId
                          ? "bg-muted"
                          : "hover:bg-muted/45")
                      }
                    >
                      <Server className="size-4 shrink-0 text-muted-foreground" />
                      <div className="min-w-0 flex-1">
                        <p className="truncate font-mono">
                          {item.asset_id === selectId && server.data
                            ? server.data.data.display_name
                            : typeof item.before?.serial === "string"
                              ? item.before.serial
                              : item.asset_id}
                        </p>
                        <p className="text-xs text-muted-foreground">
                          {text("波次", "Wave")} {item.wave + 1} · #{index + 1}
                        </p>
                        {op.kind === "firmware" && (
                          <div className="mt-2 grid grid-cols-3 gap-x-2 text-xs">
                            {(
                              [
                                [
                                  text("升级前", "Before"),
                                  item.before?.firmware_version,
                                ],
                                [
                                  text("目标", "Target"),
                                  item.before?.firmware_target_version,
                                ],
                                [
                                  text("实际回读", "Readback"),
                                  item.verified?.version,
                                ],
                              ] as const
                            ).map(([label, value]) => (
                              <span
                                key={String(label)}
                                className="min-w-0 break-words"
                              >
                                <span className="block text-muted-foreground">
                                  {label}
                                </span>
                                <span className="font-mono">
                                  {typeof value === "string" && value
                                    ? value
                                    : "—"}
                                </span>
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                      <Badge variant="outline">
                        {hardwareLabel(item.state, text)}
                      </Badge>
                    </button>
                  ))}
                </div>
              </section>
              {body && (
                <section className="rounded-xl border bg-card p-4">
                  <h2 className="mb-3 text-sm font-semibold">
                    {text("冻结参数", "Frozen inputs")}
                  </h2>
                  <Fields value={body} />
                </section>
              )}
              {!!op.firmware_executions?.length && (
                <section className="overflow-hidden rounded-xl border bg-card">
                  <h2 className="border-b px-4 py-2.5 text-sm font-semibold">
                    {text("Kestra 执行回执", "Kestra execution receipts")}
                  </h2>
                  <ul className="divide-y">
                    {op.firmware_executions.map((item) => (
                      <li
                        key={item.dispatch_id}
                        className="flex flex-wrap gap-3 px-4 py-2.5 text-xs"
                      >
                        <span className="font-medium">
                          {item.phase === "execute"
                            ? text("执行", "Execute")
                            : text("核查", "Reconcile")}
                        </span>
                        <span>{item.dispatch_state}</span>
                        {item.native_state && <span>{item.native_state}</span>}
                        <code className="ml-auto break-all text-muted-foreground">
                          {item.kestra_execution_id ?? item.dispatch_id}
                        </code>
                      </li>
                    ))}
                  </ul>
                </section>
              )}
            </div>
            <section className="min-w-0 space-y-4 rounded-xl border bg-card p-4">
              {target ? (
                <>
                  <header className="flex flex-wrap items-start justify-between gap-3">
                    <div>
                      <h2 className="text-sm font-semibold">
                        {text("设备核查结果", "Device verification")}
                      </h2>
                      <p className="mt-1 text-xs text-muted-foreground">
                        <DateValue value={target.updated_at} />
                      </p>
                    </div>
                    <Button asChild variant="ghost" size="sm">
                      <Link
                        to={provisionHardwarePath(scope, "/" + target.asset_id)}
                      >
                        {text("设备详情", "Device detail")}
                        <ArrowUpRight />
                      </Link>
                    </Button>
                  </header>
                  {target.message && target.state !== "succeeded" && (
                    <p className="rounded-lg border bg-muted/35 px-3 py-2 text-sm">
                      {target.message}
                    </p>
                  )}
                  {target.task_state && (
                    <p className="text-sm text-muted-foreground">
                      {text("远端任务", "Remote task")} · {target.task_state}
                    </p>
                  )}
                  {target.verified && (
                    <div>
                      <h3 className="mb-2 text-sm font-medium">
                        {text("实际回读", "Readback")}
                      </h3>
                      <Fields value={target.verified} />
                    </div>
                  )}
                  {target.observations?.length ? (
                    <div>
                      <h3 className="mb-2 text-sm font-medium">
                        {text("工程事实回执", "Engineering fact receipts")}
                      </h3>
                      {target.observations.map((item) => (
                        <p
                          key={item.observation_id}
                          className="break-all py-1 font-mono text-xs"
                        >
                          {item.observation_id} · {item.status}
                        </p>
                      ))}
                    </div>
                  ) : null}
                  {target.before && (
                    <div>
                      <h3 className="mb-2 text-sm font-medium">
                        {text("预检", "Preflight")}
                      </h3>
                      <Fields value={target.before} />
                    </div>
                  )}
                </>
              ) : (
                <p className="text-sm text-muted-foreground">
                  {text(
                    "选择设备查看结果。",
                    "Select a device to inspect results.",
                  )}
                </p>
              )}
            </section>
          </div>
        </>
      )}
      <Confirm
        open={!!action}
        title={action ? labels[action] : ""}
        pending={command.isPending}
        error={command.error}
        description={
          action === "approve"
            ? text(
                "批准此计划的固定目标与参数，审批后可由有权限的成员执行。",
                "Approve these exact targets and inputs for authorized execution.",
              )
            : action === "cancel"
              ? text(
                  "取消会停止未启动的设备操作。已提交到设备的动作仍需核查。",
                  "Stop pending targets. Previously submitted actions still need verification.",
                )
              : text(
                  "设备状态可能改变，操作可能中断服务。请确认目标、参数和维护时段。",
                  "Device state may change and services may be interrupted. Confirm targets, inputs and maintenance window.",
                )
        }
        onConfirm={() => {
          if (action) command.mutate(action);
        }}
        onClose={() => setAction(undefined)}
      />
    </div>
  );
}

function Fields({ value }: { value: Record<string, unknown> }) {
  return (
    <dl className="divide-y rounded-lg border">
      {Object.entries(value)
        .filter(([, val]) => val != null)
        .map(([name, val]) => (
          <div
            key={name}
            className="grid gap-1 px-3 py-1.5 text-xs sm:grid-cols-[minmax(8rem,0.5fr)_minmax(0,1fr)]"
          >
            <dt className="break-words text-muted-foreground">{name}</dt>
            <dd className="break-all font-mono">
              {typeof val === "object" ? JSON.stringify(val) : String(val)}
            </dd>
          </div>
        ))}
    </dl>
  );
}
