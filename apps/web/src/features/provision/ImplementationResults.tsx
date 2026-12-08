import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  CheckCircle2,
  CircleAlert,
  Clock3,
  ExternalLink,
  Pause,
  Play,
  Server,
} from "lucide-react";
import { Link, useSearchParams } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { useProvisionBaseline } from "./Execution";
import { newPlanningID } from "../kickoff/interactive-api";
import { executeHeaders, type Scope, type Words } from "./ExecutionShared";
import {
  PageControls,
  phaseLabel,
  stageInfo,
  type Stage,
} from "./WorkbenchControls";

const done = new Set([
  "failed",
  "completed",
  "succeeded",
  "verified",
  "partial",
  "cancelled",
  "blocked",
  "paused",
  "legacy",
  "needs_attention",
]);
const canContinue = new Set([
  "failed",
  "paused",
  "blocked",
  "timed_out",
  "drift",
]);
const success = new Set([
  "verified",
  "completed",
  "succeeded",
  "passed",
  "aligned",
]);
function stepLabel(
  kind: string | undefined,
  subject: string | undefined,
  w: Words,
) {
  const labels: Record<string, [string, string]> = {
    apt_packages: ["安装内核、驱动和软件包", "Install approved packages"],
    kernel: ["启动内核", "Boot kernel"],
    driver_module: ["目标内核的驱动模块", "Target kernel driver"],
    gpu_inventory: ["GPU 与驱动回读", "GPU and driver readback"],
    host_network_batch: [
      "接口、地址与策略路由",
      "Interfaces, addresses and routes",
    ],
    host_roce_version: ["RoCEv2 模式", "RoCEv2 mode"],
    host_roce: ["RoCE 服务质量策略", "RoCE QoS"],
    rdma_binding: ["RDMA 端口与 GID", "RDMA port and GID"],
    volume: ["数据卷与挂载", "Data volume and mount"],
    module: ["开机加载模块", "Boot module"],
    startup_script: ["开机脚本", "Startup script"],
    runtime_version: ["运行版本", "Runtime version"],
    timezone: ["时区", "Timezone"],
    service: ["系统服务", "System service"],
    ntp: ["时间源", "Time sources"],
    dns: ["名称解析", "Name resolution"],
    sysctl: ["内核参数", "System parameters"],
  };
  const name = labels[kind ?? ""];
  const title = name ? w(...name) : (kind ?? "");
  return subject &&
    subject !== kind &&
    !/^[0-9a-f]{8}-[0-9a-f-]{27}$/i.test(subject)
    ? [title, subject].filter(Boolean).join(" · ")
    : title;
}
function State({ state, w }: { state: string; w: Words }) {
  const Icon = success.has(state)
    ? CheckCircle2
    : canContinue.has(state)
      ? CircleAlert
      : Clock3;
  return (
    <span
      className={
        "inline-flex items-center gap-1 text-xs " +
        (success.has(state)
          ? "text-success"
          : canContinue.has(state)
            ? "text-destructive"
            : "text-muted-foreground")
      }
    >
      <Icon className="size-3.5" />
      {phaseLabel(state, w)}
    </span>
  );
}
export function RunResults({
  runId,
  batchId,
  scope,
  cacheKey,
  w,
}: {
  runId: string;
  batchId: string;
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
}) {
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState("");
  const [page, setPage] = useState(0);
  const [resuming, setResuming] = useState("");
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const cache = useQueryClient();
  const key = [...cacheKey, "implementation-run", runId];
  const write = scope.permissions.includes("provision.execute");
  const run = useQuery({
    queryKey: key,
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/implementation-runs/{run_id}", {
          signal,
          params: { path: { run_id: runId } },
        })
        .then(unwrap),
    refetchInterval: (q) => {
      const data = q.state.data;
      if (q.state.error || !data?.state) return false;
      const registering = data.targets?.some(
        (t) =>
          t.registration_state &&
          ((t.state === "completed" && t.registration_state === "pending") ||
            ["collecting", "recording"].includes(t.registration_state)),
      );
      return !registering && done.has(data.state) ? false : 5000;
    },
  });
  const actions = useMutation({
    mutationFn: ({
      action,
      ids,
      key,
      windowStart,
      windowEnd,
    }: {
      windowStart?: string;
      windowEnd?: string;
      action: "pause" | "resume";
      ids: string[];
      key: string;
    }) =>
      action === "resume"
        ? api
            .POST("/provision/implementation-runs/{run_id}/resume", {
              params: { path: { run_id: runId }, header: executeHeaders(key) },
              body: {
                target_ids: ids,
                window_start: windowStart,
                window_end: windowEnd,
              },
            })
            .then(unwrap)
        : api
            .POST("/provision/implementation-runs/{run_id}/pause", {
              params: { path: { run_id: runId }, header: executeHeaders(key) },
            })
            .then(unwrap),
    onSuccess: () => {
      setResuming("");
      setStart("");
      setEnd("");
      void cache.invalidateQueries({ queryKey: [...cacheKey, "baseline"] });
      void cache.invalidateQueries({ queryKey: key });
    },
  });
  const approve = useMutation({
    mutationFn: (id: string) =>
      api
        .POST("/provision/baselines/{baseline_id}/record-facts", {
          params: { path: { baseline_id: id }, header: csrfHeaders() },
        })
        .then(unwrap),
    onSuccess: () =>
      Promise.all([
        cache.invalidateQueries({ queryKey: key }),
        cache.invalidateQueries({ queryKey: [...cacheKey, "baseline"] }),
      ]),
  });
  const item = run.data;
  const units = item?.targets ?? [];
  const matches = units.filter((t) =>
    [t.label, t.target_id, t.asset_id, t.stage, t.state].some((v) =>
      v.toLowerCase().includes(search.trim().toLowerCase()),
    ),
  );
  const selected = params.get("device") ?? units[0]?.target_id;
  const unit = units.find((t) => t.target_id === selected);
  const choose = (id: string) =>
    setParams(
      (p) => {
        const q = new URLSearchParams(p);
        q.set("device", id);
        return q;
      },
      { replace: true },
    );
  if (run.isPending)
    return (
      <p className="py-8 text-sm text-muted-foreground">
        {w("载入运行记录…", "Loading implementation run…")}
      </p>
    );
  if (run.error || !item)
    return <ErrorNotice error={run.error} retry={() => run.refetch()} />;
  if (item.batch_id && item.batch_id !== batchId)
    return (
      <p role="alert">
        {w(
          "此执行记录不属于当前装机批次。",
          "This run belongs to another batch.",
        )}
      </p>
    );
  if (!units.length && item.flow_id && (!item.state || item.state === "legacy"))
    return (
      <LegacyResults
        flow={item.flow_id}
        scope={scope}
        cacheKey={cacheKey}
        w={w}
      />
    );
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-x-6 gap-y-3 rounded-xl border bg-card px-4 py-3 text-sm">
        {item.state && <State state={item.state} w={w} />}
        <span>
          {item.target_ids.length} {w("台服务器", "servers")} ·{" "}
          {units.filter((t) => success.has(t.state)).length}{" "}
          {w("台已核验", "verified")}
        </span>
        <span>
          {
            units.filter(
              (t) =>
                item.through_stage === "post" &&
                t.state === "completed" &&
                t.registration_state === "recorded",
            ).length
          }{" "}
          {w("台符合交付条件", "eligible for delivery")}
        </span>
        {units.some(
          (t) =>
            canContinue.has(t.state) ||
            ["failed", "partial", "mismatch"].includes(
              t.registration_state ?? "",
            ),
        ) && (
          <span className="text-destructive">
            {
              units.filter(
                (t) =>
                  canContinue.has(t.state) ||
                  ["failed", "partial", "mismatch"].includes(
                    t.registration_state ?? "",
                  ),
              ).length
            }{" "}
            {w("台需处理", "require attention")}
          </span>
        )}
        <span>
          {w("开始", "Started")} <DateValue value={item.created_at} />
        </span>
        {item.ended_at && (
          <span>
            {w("结束", "Finished")} <DateValue value={item.ended_at} />
          </span>
        )}
        {write &&
          item.through_stage &&
          item.through_stage !== "post" &&
          units.some((t) => t.state === "completed") && (
            <Button size="sm" variant="outline" asChild>
              <Link
                to={
                  "/provision/workbench/commands?" +
                  new URLSearchParams({
                    batch_id: batchId,
                    plan_id: item.plan_id,
                    continue_run: item.run_id,
                  })
                }
              >
                {w("从下一阶段继续", "Continue from next stage")}
              </Link>
            </Button>
          )}
        {write && item.state && !done.has(item.state) && (
          <Button
            size="sm"
            variant="outline"
            className="ms-auto"
            disabled={actions.isPending}
            onClick={() =>
              actions.mutate({ action: "pause", ids: [], key: newPlanningID() })
            }
          >
            <Pause />
            {w("暂停后续轮次", "Pause next rounds")}
          </Button>
        )}
      </div>
      <ErrorNotice error={actions.error || approve.error} />
      <div className="grid gap-3 lg:grid-cols-[minmax(13rem,17rem)_minmax(0,1fr)]">
        <aside className="min-w-0 space-y-2 self-start rounded-xl border bg-card p-3">
          <h2 className="flex items-center gap-2 text-sm font-semibold">
            <Server className="size-4 text-primary" />
            {w("任务目标", "Run targets")}
          </h2>
          <Input
            aria-label={w("查找服务器", "Find server")}
            type="search"
            placeholder={w("筛选目标", "Filter targets")}
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(0);
            }}
          />
          {matches.slice(page * 15, page * 15 + 15).map((t) => (
            <button
              key={t.target_id}
              aria-pressed={t.target_id === selected}
              onClick={() => choose(t.target_id)}
              className={
                "grid w-full gap-1 rounded-md px-2 py-2 text-left text-sm " +
                (t.target_id === selected ? "bg-primary/10" : "hover:bg-muted")
              }
            >
              <span className="truncate font-medium">{t.label}</span>
              <span className="flex flex-wrap items-center gap-2">
                <span className="text-xs">
                  {stageInfo[t.stage as Stage]?.title ?? t.stage}
                </span>
                <State state={t.state} w={w} />
              </span>
            </button>
          ))}
          <PageControls
            page={page}
            size={15}
            total={matches.length}
            change={setPage}
            w={w}
          />
        </aside>
        <section className="min-w-0 space-y-3 rounded-xl border bg-card p-4">
          {unit ? (
            <>
              <header className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h2 className="text-lg font-semibold">{unit.label}</h2>
                  <p className="text-sm text-muted-foreground">
                    {unit.message}
                  </p>
                </div>
                {write && canContinue.has(unit.state) && (
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={actions.isPending}
                    onClick={() => {
                      setResuming(unit.target_id);
                      setStart("");
                      setEnd("");
                    }}
                  >
                    <Play />
                    {w("续办此目标", "Resume target")}
                  </Button>
                )}
              </header>
              {resuming === unit.target_id && (
                <form
                  className="flex flex-wrap items-end gap-3 border-y py-3"
                  onSubmit={(e) => {
                    e.preventDefault();
                    actions.mutate({
                      action: "resume",
                      ids: [unit.target_id],
                      key: newPlanningID(),
                      windowStart: start
                        ? new Date(start).toISOString()
                        : undefined,
                      windowEnd: end ? new Date(end).toISOString() : undefined,
                    });
                  }}
                >
                  <label className="grid gap-1 text-xs">
                    {w("新窗口开始（可选）", "New window start (optional)")}
                    <Input
                      type="datetime-local"
                      value={start}
                      onChange={(e) => setStart(e.target.value)}
                    />
                  </label>
                  <label className="grid gap-1 text-xs">
                    {w("新窗口结束（可选）", "New window end (optional)")}
                    <Input
                      type="datetime-local"
                      value={end}
                      required={!!start}
                      min={start}
                      onChange={(e) => setEnd(e.target.value)}
                    />
                  </label>
                  <Button size="sm" type="submit" disabled={actions.isPending}>
                    {w("恢复实施", "Resume execution")}
                  </Button>
                  <Button
                    size="sm"
                    type="button"
                    variant="ghost"
                    onClick={() => setResuming("")}
                  >
                    {w("取消", "Cancel")}
                  </Button>
                </form>
              )}
              {unit.registration_state && (
                <div className="flex flex-wrap items-center gap-3 rounded-md bg-muted/50 px-3 py-2 text-sm">
                  <b>{w("工程事实", "Engineering facts")}</b>
                  <State state={unit.registration_state} w={w} />
                  {unit.registration_message && (
                    <span className="text-muted-foreground">
                      {unit.registration_message}
                    </span>
                  )}
                  {write &&
                    unit.state === "completed" &&
                    ["partial", "failed", "mismatch"].includes(
                      unit.registration_state,
                    ) && (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={actions.isPending}
                        onClick={() =>
                          actions.mutate({
                            action: "resume",
                            ids: [unit.target_id],
                            key: newPlanningID(),
                          })
                        }
                      >
                        {unit.registration_state === "partial"
                          ? w("重试登记", "Retry registration")
                          : unit.registration_state === "mismatch"
                            ? w("重新回采核验", "Recollect and verify")
                            : w(
                                "重试回采与登记",
                                "Retry collection and registration",
                              )}
                      </Button>
                    )}
                  {scope.permissions.includes("provision.approve") &&
                    unit.registration_state === "approval_required" &&
                    unit.baseline_id && (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={approve.isPending}
                        onClick={() => approve.mutate(unit.baseline_id!)}
                      >
                        {w("确认登记", "Record facts")}
                      </Button>
                    )}
                </div>
              )}
              {unit.baseline_id &&
                ["partial", "approval_required", "mismatch", "failed"].includes(
                  unit.registration_state ?? "",
                ) && (
                  <RegistrationEvidence
                    key={unit.baseline_id}
                    id={unit.baseline_id}
                    cacheKey={cacheKey}
                    w={w}
                  />
                )}
              {item.through_stage === "post" &&
                unit.state === "completed" &&
                unit.registration_state === "recorded" && (
                  <Button size="sm" variant="outline" asChild>
                    <Link
                      to={
                        "/provision/workbench/results?" +
                        new URLSearchParams({
                          batch_id: batchId,
                          run_id: item.run_id,
                          plan_id: item.plan_id,
                          section: "delivery",
                        })
                      }
                    >
                      {w("查看本次可发布交付", "Review delivery for this run")}
                    </Link>
                  </Button>
                )}
              {!unit.rounds.length && (
                <p className="text-sm text-muted-foreground">
                  {w("等待首轮派发。", "Awaiting first dispatch.")}
                </p>
              )}
              <ol className="space-y-4">
                {unit.rounds.map((r, i) => (
                  <li
                    key={[r.stage, r.phase, r.round, r.attempt, i].join("/")}
                    className="relative border-s-2 ps-4"
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <strong className="text-sm">
                        {stageInfo[r.stage as Stage]?.title ?? r.stage} ·{" "}
                        {phaseLabel(r.phase, w)}
                      </strong>
                      <State state={r.state} w={w} />
                      {r.attempt > 1 && (
                        <span className="text-xs">
                          {w("第", "Attempt ")}
                          {r.attempt}
                          {w("次尝试", "")}
                        </span>
                      )}
                      {r.flow_id && (
                        <Button
                          size="xs"
                          asChild
                          variant="link"
                          className="ms-auto"
                        >
                          <Link
                            to={
                              "/flows/jobs/" +
                              r.flow_id +
                              "?record=run&device=" +
                              encodeURIComponent(unit.asset_id)
                            }
                          >
                            {w("工程任务日志", "Job logs")}
                            <ExternalLink />
                          </Link>
                        </Button>
                      )}
                    </div>
                    <div className="mt-1 flex flex-wrap gap-x-4 text-xs text-muted-foreground">
                      {r.started_at && (
                        <span>
                          {w("开始", "Started")}{" "}
                          <DateValue value={r.started_at} />
                        </span>
                      )}
                      {r.ended_at && (
                        <span>
                          {w("结束", "Finished")}{" "}
                          <DateValue value={r.ended_at} />
                        </span>
                      )}
                    </div>
                    {r.message && <p className="mt-1 text-sm">{r.message}</p>}
                    {r.steps?.map((step, j) => (
                      <div className="mt-2 border-t pt-2 text-sm" key={j}>
                        <div className="flex flex-wrap items-center gap-3">
                          <b>{stepLabel(step.kind, step.subject, w)}</b>
                          <State state={step.status} w={w} />
                          {step.started_at && (
                            <DateValue value={step.started_at} />
                          )}
                          {step.ended_at && <DateValue value={step.ended_at} />}
                        </div>
                        {(step.readback || step.error) && (
                          <pre
                            className={
                              "mt-1 max-h-48 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-2 text-xs " +
                              (step.error ? "text-destructive" : "")
                            }
                          >
                            {[step.error, step.readback]
                              .filter(Boolean)
                              .join("\n")}
                          </pre>
                        )}
                      </div>
                    ))}
                  </li>
                ))}
              </ol>
            </>
          ) : (
            <p className="py-6 text-sm text-muted-foreground">
              {units.length
                ? w("该目标不属于此运行。", "Target not found in this run.")
                : w(
                    "任务已登记，等待目标回执。",
                    "Run registered; waiting for target receipts.",
                  )}
            </p>
          )}
        </section>
      </div>
    </div>
  );
}
function RegistrationEvidence({
  id,
  cacheKey,
  w,
}: {
  id: string;
  cacheKey: unknown[];
  w: Words;
}) {
  const baseline = useProvisionBaseline(cacheKey, id);
  const [page, setPage] = useState(0);
  if (baseline.error)
    return (
      <ErrorNotice error={baseline.error} retry={() => baseline.refetch()} />
    );
  if (!baseline.data) return null;
  const rows = (baseline.data.observations ?? []).filter(
    (row) => !["recorded", "accepted"].includes(row.status),
  );
  return (
    <section className="space-y-2 text-sm">
      {Object.entries(baseline.data.differences ?? {}).map(([name, value]) => (
        <div className="flex flex-wrap gap-2" key={name}>
          <b>{name}</b>
          <span>{value}</span>
        </div>
      ))}
      {rows.length > 0 && (
        <>
          <h3 className="font-medium">
            {w("待处理的事实记录", "Outstanding observations")} · {rows.length}
          </h3>
          <ul className="divide-y">
            {rows.slice(page * 10, page * 10 + 10).map((o) => (
              <li className="flex flex-wrap gap-2 py-1" key={o.item_id}>
                <b>{o.item_id}</b>
                <span>{phaseLabel(o.status, w)}</span>
                {o.message}
              </li>
            ))}
          </ul>
          <PageControls
            page={page}
            size={10}
            total={rows.length}
            change={setPage}
            w={w}
          />
        </>
      )}
    </section>
  );
}
function LegacyResults({
  flow,
  scope,
  cacheKey,
  w,
}: {
  flow: string;
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
}) {
  const [params, setParams] = useSearchParams();
  const summary = useQuery({
    queryKey: [...cacheKey, "implementation-flow", flow],
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}", {
          signal,
          params: {
            path: { batch_id: flow },
            header: { "X-Project-ID": scope.project },
            query: { limit: 100, view: "directory" },
          },
        })
        .then(unwrap),
    refetchInterval: (query) => {
      const counts = query.state.data?.progress?.counts;
      return counts && counts.completed === counts.total ? false : 5000;
    },
  });
  const entries = summary.data?.progress?.items ?? [];
  const device = params.get("device") ?? entries[0]?.target_id;
  const record = useQuery({
    queryKey: [...cacheKey, "implementation-unit", flow, device],
    enabled: !!device,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}/record", {
          signal,
          params: {
            path: { batch_id: flow },
            header: { "X-Project-ID": scope.project },
            query: { unit_id: device },
          },
        })
        .then(unwrap),
    refetchInterval: (query) =>
      query.state.data?.unit?.completed ? false : 5000,
  });
  const unit = record.data?.unit;
  const result = unit?.script_output?.data as
    | {
        verified?: boolean;
        steps?: {
          index: number;
          kind: string;
          subject?: string;
          status: string;
          started_at: string;
          ended_at: string;
          readback?: string;
          error?: string;
        }[];
      }
    | undefined;
  return (
    <div className="space-y-3">
      <ErrorNotice error={summary.error || record.error} />
      <div className="grid gap-3 lg:grid-cols-[15rem_minmax(0,1fr)]">
        <aside className="max-h-[32rem] overflow-auto rounded-lg border bg-card p-2">
          {entries.map((item) => (
            <Button
              key={item.target_id}
              size="sm"
              className="w-full justify-between"
              variant={device === item.target_id ? "secondary" : "ghost"}
              onClick={() =>
                setParams((previous) => {
                  const next = new URLSearchParams(previous);
                  next.set("device", item.target_id);
                  return next;
                })
              }
            >
              {item.label}
              <span>{item.status}</span>
            </Button>
          ))}
        </aside>
        <section className="min-w-0 space-y-3 rounded-lg border bg-card p-4">
          {unit && (
            <>
              <h2 className="font-semibold">{unit.label}</h2>
              <div className="flex flex-wrap gap-4 text-sm">
                <span>{unit.status}</span>
                {unit.started_at && <DateValue value={unit.started_at} />}–
                {unit.ended_at && <DateValue value={unit.ended_at} />}
                <span>
                  {w("退出码", "Exit code")} {unit.exit_code ?? "—"}
                </span>
                {result && (
                  <strong>
                    {result.verified
                      ? w("配置已核验", "Configuration verified")
                      : w("配置有未通过项", "Configuration issues")}
                  </strong>
                )}
              </div>
              {unit.error && <p className="text-destructive">{unit.error}</p>}
              {result?.steps?.map((step) => (
                <article key={step.index} className="border-t pt-2 text-sm">
                  <header className="flex flex-wrap gap-3">
                    <strong>{stepLabel(step.kind, step.subject, w)}</strong>
                    <span>{step.status}</span>
                    <DateValue value={step.started_at} />
                    <DateValue value={step.ended_at} />
                  </header>
                  <pre className="overflow-auto whitespace-pre-wrap text-xs">
                    {step.readback ?? step.error}
                  </pre>
                </article>
              ))}
            </>
          )}
          <Button asChild variant="link">
            <Link
              to={"/flows/jobs/" + flow + (device ? "?device=" + device : "")}
            >
              {w("查看 Flows 日志与产物", "Flows logs and artifacts")}
            </Link>
          </Button>
        </section>
      </div>
    </div>
  );
}
