import { useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import {
  Play,
  Code2,
  Terminal,
  Sparkles,
  AlertCircle,
  Server,
} from "lucide-react";
import { useSearchParams } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import type { Scope, S, Words, Target } from "./ExecutionShared";
import { hasInstallationHandoff, executeHeaders } from "./ExecutionShared";
import { FlowsExecutionArtifact } from "./FlowsExecutionArtifact";
import {
  selectStyle,
  SegmentNav,
  stageInfo,
  stages,
  PageControls,
  type Stage,
} from "./WorkbenchControls";

export function ImplementationCommands({
  plan,
  canStart,
  targets,
  scope,
  cacheKey,
  w,
  complete,
}: {
  plan: S["ProvisionImplementationPlan"];
  canStart: boolean;
  targets: Target[];
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
  complete: (r: S["ProvisionImplementationRun"]) => void;
}) {
  const [params, setParams] = useSearchParams();
  const [filter, setFilter] = useState("");
  const [group, setGroup] = useState("");
  const [page, setPage] = useState(0);
  const [selected, setSelected] = useState<string[]>([]);
  const source = params.get("content") === "flows";
  const activeStage = stages.includes(params.get("stage") as Stage)
    ? (params.get("stage") as Stage)
    : "os";
  const round = Number(params.get("round")) || undefined;
  const [dialog, setDialog] = useState(false);
  const [assist, setAssist] = useState(false);
  const [credential, setCredential] = useState("");
  const [enteredUsername, setUsername] = useState<string>();
  const [through, setThrough] = useState<Stage>("post");
  const [batchSize, setBatchSize] = useState("");
  const [pilot, setPilot] = useState<string[]>([]);
  const [choosePilot, setChoosePilot] = useState(false);
  const [pilotSearch, setPilotSearch] = useState("");
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const [retry, setRetry] = useState<{
    body: S["ProvisionImplementationStart"];
    key: string;
  }>();
  const write = canStart && scope.permissions.includes("provision.execute");
  const continuation = params.get("continue_run");
  const prior = useQuery({
    queryKey: [...cacheKey, "implementation-run", continuation],
    enabled: !!continuation,
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/implementation-runs/{run_id}", {
          signal,
          params: { path: { run_id: continuation! } },
        })
        .then(unwrap),
  });
  const first =
    continuation && prior.data
      ? stages.findIndex((s) => s === prior.data.through_stage) + 1
      : 0;
  const readiness = useQuery({
    queryKey: [...cacheKey, "implementation-readiness", plan.plan_id],
    queryFn: ({ signal }) =>
      api
        .GET("/provision/implementation-plans/{plan_id}/preview", {
          signal,
          params: {
            path: { plan_id: plan.plan_id },
            query: { readiness_only: true, limit: 200 },
          },
        })
        .then(unwrap),
  });
  const byReadiness = new Map(
    readiness.data?.nodes.map((n) => [n.target_id, n]),
  );
  const targetMap = useMemo(
    () => new Map(targets.map((t) => [t.target_id, t])),
    [targets],
  );
  const groupMap = useMemo(
    () =>
      new Map(
        plan.groups.flatMap((g) =>
          g.target_ids.map((id) => [id, g.name] as const),
        ),
      ),
    [plan],
  );
  const all = [...groupMap.keys()];
  const matches = all.filter(
    (id) =>
      (!group || groupMap.get(id) === group) &&
      (!filter ||
        [
          targetMap.get(id)?.display_name,
          id,
          targetMap.get(id)?.model_name,
        ].some((v) => v?.toLowerCase().includes(filter.toLowerCase()))),
  );
  const requested = params.get("target_id");
  const id = requested ?? matches[0];
  const selectTarget = (id: string) =>
    setParams(
      (p) => {
        const q = new URLSearchParams(p);
        q.set("target_id", id);
        q.delete("round");
        return q;
      },
      { replace: true },
    );
  const preview = useQuery({
    queryKey: [
      ...cacheKey,
      "implementation-preview",
      plan.plan_id,
      id,
      source,
      source && activeStage,
      source && round,
    ],
    enabled: !!id,
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/implementation-plans/{plan_id}/preview", {
          signal,
          params: {
            path: { plan_id: plan.plan_id },
            query: {
              target_id: id,
              include_script: source,
              stage: source ? activeStage : undefined,
              round: source ? round : undefined,
              limit: 1,
            },
          },
        })
        .then(unwrap),
  });
  const node = preview.data?.nodes.find((n) => n.target_id === id);
  const options = useQuery({
    queryKey: [...cacheKey, "ssh-options"],
    enabled: dialog && write,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": scope.project } },
        })
        .then(unwrap),
  });
  const profiles = options.data?.profiles ?? [];
  const inherited = selected.map((id) => targetMap.get(id)?.ssh_access);
  const common =
    inherited.length &&
    inherited.every(
      (a) =>
        a &&
        a.credential_ref === inherited[0]?.credential_ref &&
        a.username === inherited[0]?.username,
    )
      ? inherited[0]
      : undefined;
  const profile =
    credential ||
    common?.credential_ref ||
    (profiles.length === 1 ? profiles[0].credential_ref : "");
  const username = enteredUsername ?? common?.username ?? "";
  const advice = useMutation({
    mutationFn: () =>
      api
        .POST("/provision/implementation-plans/{plan_id}/assist", {
          params: { path: { plan_id: plan.plan_id }, header: csrfHeaders() },
        })
        .then(unwrap),
  });
  const execution = useMutation({
    mutationFn: (request: NonNullable<typeof retry>) =>
      api
        .POST("/provision/implementation-plans/{plan_id}/run", {
          params: {
            path: { plan_id: plan.plan_id },
            header: executeHeaders(request.key),
          },
          body: request.body,
        })
        .then(unwrap),
    onSuccess: complete,
  });
  const visible = matches.slice(page * 20, page * 20 + 20);
  const blockers = (id: string) => {
    if (!hasInstallationHandoff(targetMap.get(id)))
      return [w("待 PXE 交接", "Awaiting PXE handoff")];
    if (
      continuation &&
      (prior.data?.plan_id !== plan.plan_id ||
        !prior.data?.targets?.some(
          (target) => target.target_id === id && target.state === "completed",
        ))
    )
      return [w("原任务尚未完成该设备", "Device not completed in prior run")];
    const node = byReadiness.get(id);
    if (!node) return [w("待加载实施条件", "Awaiting execution conditions")];
    const scope = stages.slice(first, stages.indexOf(through) + 1);
    const issues = [
      ...node.blocked,
      ...scope.flatMap((stage) => node.stage_issues?.[stage] ?? []),
    ];
    if (issues.length) return issues;
    return scope.some((stage) => node.action_stages?.includes(stage))
      ? []
      : [w("所选阶段无编制动作", "No actions in selected stages")];
  };
  const ready = matches.filter((id) => !blockers(id).length);
  const blockedSelected = selected.filter((id) => blockers(id).length);
  const toggleIds = (ids: string[], on: boolean) =>
    setSelected((prev) =>
      on
        ? [...new Set([...prev, ...ids])]
        : prev.filter((id) => !ids.includes(id)),
    );
  const focusStage = (stage: Stage) => {
    setParams(
      (p) => {
        const q = new URLSearchParams(p);
        q.set("stage", stage);
        q.delete("round");
        return q;
      },
      { replace: true },
    );
  };
  const stageSteps =
    node?.steps.filter((step) => step.stage === activeStage) ?? [];
  const issues = [
    ...new Set([
      ...(node?.blocked ?? []),
      ...(node?.stage_issues?.[activeStage] ?? []),
    ]),
  ];
  const header = new Date(plan.created_at).toLocaleString();
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-sm">
          <Terminal className="size-4 text-primary" />
          <span>{w("已确认方案", "Confirmed plan")}</span>
          <time className="text-muted-foreground">{header}</time>
        </div>
        <div className="flex gap-2">
          {write && (
            <Button variant="outline" onClick={() => setAssist(true)}>
              <Sparkles />
              {w("AI 实施建议", "AI guidance")}
            </Button>
          )}
          {write && (
            <Button
              disabled={
                !selected.length || selected.length > 200 || !preview.data
              }
              onClick={() => setDialog(true)}
            >
              <Play />
              {w("开始实施", "Start implementation")}
              {selected.length > 0 && " · " + selected.length}
            </Button>
          )}
        </div>
      </div>
      <div className="grid items-start gap-3 lg:grid-cols-[minmax(12rem,16rem)_minmax(0,1fr)]">
        <aside className="min-w-0 space-y-2 rounded-xl border bg-card p-3">
          <h2 className="flex items-center gap-2 font-medium text-sm">
            <Server className="size-4 text-primary" />
            {w("目标服务器", "Target servers")}
          </h2>
          <select
            className={selectStyle + " w-full"}
            aria-label={w("实施组", "Group")}
            value={group}
            onChange={(e) => {
              setGroup(e.target.value);
              setPage(0);
            }}
          >
            <option value="">{w("所有实施组", "All groups")}</option>
            {plan.groups.map((g) => (
              <option key={g.name}>{g.name}</option>
            ))}
          </select>
          <Input
            type="search"
            aria-label={w("查找服务器", "Find server")}
            placeholder={w("查找服务器", "Find server")}
            value={filter}
            onChange={(e) => {
              setFilter(e.target.value);
              setPage(0);
            }}
          />
          {write && (
            <label className="grid gap-1 text-sm">
              {w("实施至", "Run through")}
              <select
                className={selectStyle}
                value={through}
                onChange={(e) => setThrough(e.target.value as Stage)}
              >
                {stages.slice(first).map((s) => (
                  <option key={s} value={s}>
                    {stageInfo[s].title} ·{" "}
                    {w(stageInfo[s].label[0], stageInfo[s].label[1])}
                  </option>
                ))}
              </select>
            </label>
          )}
          {write && (
            <label className="flex items-center gap-2 text-xs">
              <input
                type="checkbox"
                checked={
                  ready.length > 0 && ready.every((id) => selected.includes(id))
                }
                disabled={!ready.length || !!retry}
                onChange={(e) => toggleIds(ready, e.target.checked)}
              />
              {w("选择筛选内可交接目标", "Select handoff-ready matches")} (
              {ready.length})
            </label>
          )}
          {write && matches.length > 20 && (
            <Button
              variant="ghost"
              size="sm"
              disabled={!!retry}
              onClick={() =>
                toggleIds(
                  visible.filter((t) =>
                    hasInstallationHandoff(targetMap.get(t)),
                  ),
                  true,
                )
              }
            >
              {w(
                "选择本页可交接目标",
                "Select handoff-ready devices on this page",
              )}
            </Button>
          )}
          <ErrorNotice error={readiness.error ?? prior.error} />
          {selected.length > 200 && (
            <p role="alert" className="text-xs text-destructive">
              {w(
                "单次实施最多 200 台，请缩小本次选择。",
                "Select up to 200 servers for this run.",
              )}
            </p>
          )}
          <div className="max-h-[48vh] overflow-y-auto">
            {visible.map((t) => (
              <div
                key={t}
                className={
                  "flex items-center gap-2 rounded-md px-2 py-1.5 text-sm transition-colors hover:bg-muted " +
                  (t === id ? "bg-primary/10 text-primary" : "")
                }
              >
                {write && (
                  <input
                    type="checkbox"
                    aria-label={
                      w("选择", "Select") +
                      " " +
                      (targetMap.get(t)?.display_name ?? t)
                    }
                    checked={selected.includes(t)}
                    disabled={
                      (!selected.includes(t) && !!blockers(t).length) || !!retry
                    }
                    onChange={(e) => toggleIds([t], e.target.checked)}
                  />
                )}
                <button
                  className="min-w-0 flex-1 truncate py-1 text-left"
                  title={blockers(t).join("；") || t}
                  type="button"
                  aria-current={id === t ? "true" : undefined}
                  onClick={() => selectTarget(t)}
                >
                  {targetMap.get(t)?.display_name ?? t}
                </button>
              </div>
            ))}
          </div>
          <PageControls
            page={page}
            size={20}
            total={matches.length}
            change={setPage}
            w={w}
          />
        </aside>
        <section className="min-w-0 rounded-xl border bg-card">
          <header className="flex flex-wrap items-center justify-between gap-2 px-4 pt-3">
            <div className="min-w-0">
              <h2 className="truncate font-semibold">
                {node?.label ||
                  targetMap.get(id ?? "")?.display_name ||
                  w("逐机命令", "Server commands")}
              </h2>
              <span className="text-xs text-muted-foreground">
                {groupMap.get(id ?? "")}
              </span>
            </div>
            <Button
              variant={source ? "secondary" : "outline"}
              size="sm"
              aria-pressed={source}
              onClick={() =>
                setParams(
                  (p) => {
                    const q = new URLSearchParams(p);
                    if (source) q.delete("content");
                    else q.set("content", "flows");
                    return q;
                  },
                  { replace: true },
                )
              }
            >
              <Code2 />
              {w("Flows 执行内容", "Flows execution content")}
            </Button>
          </header>
          <SegmentNav
            value={activeStage}
            select={focusStage}
            w={w}
            navLabel={w("命令范围", "Command stages")}
            count={(s) => node?.steps.filter((step) => step.stage === s).length}
          />
          <div className="space-y-3 p-4">
            <ErrorNotice
              error={preview.error}
              retry={() => preview.refetch()}
            />
            {preview.isLoading ? (
              <p aria-live="polite">
                {w("读取逐机工件…", "Loading server artifact…")}
              </p>
            ) : !node && !preview.error ? (
              <p>
                {w(
                  "本方案未找到选定的服务器。",
                  "Server not found in this plan.",
                )}
              </p>
            ) : null}
            {issues.length > 0 && (
              <div className="space-y-1 border-s-2 border-destructive/50 ps-3">
                <div className="flex items-center gap-2 text-sm font-medium">
                  <AlertCircle className="size-4 shrink-0 text-destructive" />
                  {w("本阶段暂不能派发", "Stage dispatch blocked")} ·{" "}
                  {issues.length}
                </div>
                <ul
                  tabIndex={0}
                  aria-label={w("待处理事项", "Dispatch issues")}
                  className="max-h-16 overflow-y-auto text-xs leading-5 text-muted-foreground focus-visible:outline-ring"
                >
                  {issues.map((issue) => (
                    <li key={issue}>{issue}</li>
                  ))}
                </ul>
              </div>
            )}
            {source
              ? preview.data?.artifact && (
                  <FlowsExecutionArtifact
                    artifact={preview.data.artifact}
                    script={preview.data.script}
                    stage={activeStage}
                    w={w}
                    changeRound={(n) =>
                      setParams(
                        (p) => {
                          const q = new URLSearchParams(p);
                          q.set("round", String(n));
                          return q;
                        },
                        { replace: true },
                      )
                    }
                  />
                )
              : node && (
                  <>
                    {stageSteps.length === 0 &&
                      !node.stage_issues?.[activeStage]?.length && (
                        <p className="py-4 text-sm text-muted-foreground">
                          {w(
                            "该阶段没有已编制的变更。",
                            "No changes compiled for this stage.",
                          )}
                        </p>
                      )}
                    {stageSteps.map((step) => (
                      <article
                        key={step.step_id}
                        className="space-y-2 border-t pt-3"
                      >
                        <div className="flex justify-between text-sm">
                          <b>{step.kind}</b>
                          {step.round && (
                            <span>
                              {w("轮次", "Round")} {step.round}
                            </span>
                          )}
                        </div>
                        {step.blocking_reason && (
                          <p className="text-sm text-destructive">
                            {step.blocking_reason}
                          </p>
                        )}
                        {(step.command || step.arguments.length > 0) && (
                          <pre className="overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-3 font-mono text-sm leading-relaxed">
                            {step.command ||
                              JSON.stringify(step.arguments, null, 2)}
                          </pre>
                        )}
                        {step.readback.length > 0 && (
                          <div className="text-xs">
                            <span className="text-muted-foreground">
                              {w("回读", "Readback")}{" "}
                            </span>
                            <code>{step.readback.join(" · ")}</code>
                          </div>
                        )}
                      </article>
                    ))}
                  </>
                )}
          </div>
        </section>
      </div>
      <Dialog
        open={dialog}
        onOpenChange={(open) => {
          if (!execution.isPending) setDialog(open);
        }}
      >
        <DialogContent className="max-h-[85vh] overflow-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>
              {w("实施范围与执行条件", "Execution scope & conditions")}
            </DialogTitle>
          </DialogHeader>
          <form
            className="space-y-4"
            onSubmit={(e) => {
              e.preventDefault();
              if (
                !preview.data ||
                !profile ||
                !username.trim() ||
                !selected.length ||
                selected.length > 200 ||
                (!retry && blockedSelected.length > 0)
              )
                return;
              const request = retry ?? {
                key: newPlanningID(),
                body: {
                  target_ids: selected,
                  script_sha256: preview.data.script_sha256,
                  credential_ref: profile,
                  username: username.trim(),
                  through_stage: through,
                  continue_run_id: continuation ?? undefined,
                  batch_size: batchSize ? Number(batchSize) : undefined,
                  pilot_target_ids: pilot.filter((id) => selected.includes(id)),
                  window_start: start
                    ? new Date(start).toISOString()
                    : undefined,
                  window_end: end ? new Date(end).toISOString() : undefined,
                },
              };
              setRetry(request);
              execution.mutate(request);
            }}
          >
            <p className="text-sm">
              {selected.length} {w("台服务器", "servers")} ·{" "}
              {stageInfo[stages[first] ?? "os"].title}
              {through !== stages[first] && " → " + stageInfo[through].title}
            </p>
            <fieldset disabled={!!retry} className="grid gap-3 sm:grid-cols-2">
              <label className="grid gap-1 text-sm">
                {w("每批台数", "Servers per batch")}
                <Input
                  type="number"
                  min="1"
                  max={Math.min(100, selected.length)}
                  value={batchSize}
                  placeholder={w("使用调度默认值", "Use scheduler default")}
                  onChange={(e) => setBatchSize(e.target.value)}
                />
              </label>
              <label className="grid gap-1 text-sm">
                {w("SSH 执行配置", "SSH profile")}
                <select
                  className={selectStyle}
                  required
                  value={profile}
                  onChange={(e) => setCredential(e.target.value)}
                >
                  <option value="">
                    {w("选择项目凭据", "Select project credential")}
                  </option>
                  {profiles.map((p) => (
                    <option key={p.credential_ref} value={p.credential_ref}>
                      {p.name}
                    </option>
                  ))}
                </select>
              </label>
              <label className="grid gap-1 text-sm">
                {w("SSH 用户", "SSH username")}
                <Input
                  required
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  autoComplete="off"
                />
              </label>
              <label className="grid gap-1 text-sm">
                {w("维护窗口开始", "Maintenance window start")}
                <Input
                  type="datetime-local"
                  value={start}
                  onChange={(e) => setStart(e.target.value)}
                />
              </label>
              <label className="grid gap-1 text-sm">
                {w("维护窗口结束", "Maintenance window end")}
                <Input
                  type="datetime-local"
                  min={start}
                  value={end}
                  onChange={(e) => setEnd(e.target.value)}
                />
              </label>
              {selected.length > 1 && (
                <section className="space-y-2 sm:col-span-2">
                  <button
                    className="text-sm font-medium text-primary"
                    type="button"
                    aria-expanded={choosePilot}
                    onClick={() => setChoosePilot(!choosePilot)}
                  >
                    {w("先行设备", "Pilot servers")} ·{" "}
                    {pilot.filter((id) => selected.includes(id)).length ||
                      w("按批次顺序", "Batch order")}
                  </button>
                  {choosePilot && (
                    <>
                      <Input
                        type="search"
                        aria-label={w("筛选先行设备", "Filter pilot servers")}
                        placeholder={w("筛选先行设备", "Filter pilot servers")}
                        value={pilotSearch}
                        onChange={(e) => setPilotSearch(e.target.value)}
                      />
                      <div className="max-h-32 overflow-auto rounded-md border px-2">
                        {selected
                          .filter((t) =>
                            (targetMap.get(t)?.display_name ?? t)
                              .toLowerCase()
                              .includes(pilotSearch.trim().toLowerCase()),
                          )
                          .map((t) => (
                            <label
                              className="flex items-center gap-2 py-1 text-sm"
                              key={t}
                            >
                              <input
                                type="checkbox"
                                checked={pilot.includes(t)}
                                onChange={(e) =>
                                  setPilot((prior) =>
                                    e.target.checked
                                      ? [...prior, t]
                                      : prior.filter((x) => x !== t),
                                  )
                                }
                              />
                              {targetMap.get(t)?.display_name ?? t}
                            </label>
                          ))}
                      </div>
                    </>
                  )}
                </section>
              )}
            </fieldset>
            <p className="text-sm text-muted-foreground">
              {w(
                "OS 按内核和驱动变更所需的轮次重启并回读。网络、磁盘发生变更时也会按本次授权重启。",
                "OS reboots and verifies each round that requires it. Network and disk changes also authorize a reboot within this run.",
              )}
            </p>
            {blockedSelected.length > 0 && (
              <ul className="text-sm text-destructive">
                {blockedSelected.map((id) => (
                  <li key={id}>
                    {targetMap.get(id)?.display_name ?? id} ·{" "}
                    {blockers(id).join("；")}
                  </li>
                ))}
              </ul>
            )}
            <ErrorNotice error={execution.error || options.error} />
            <div className="flex justify-end gap-2">
              {retry && !execution.isPending && (
                <Button
                  variant="outline"
                  type="button"
                  onClick={() => {
                    setRetry(undefined);
                    execution.reset();
                  }}
                >
                  {w("调整范围", "Edit scope")}
                </Button>
              )}
              <Button
                type="submit"
                disabled={
                  execution.isPending ||
                  !profile ||
                  !username.trim() ||
                  (!retry && !!blockedSelected.length)
                }
              >
                <Play />
                {execution.isPending
                  ? w("提交中…", "Submitting…")
                  : retry
                    ? w("重试原请求", "Retry request")
                    : w("确认实施", "Confirm implementation")}
              </Button>
            </div>
          </form>
        </DialogContent>
      </Dialog>
      <Dialog open={assist} onOpenChange={setAssist}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {w("AI 实施建议", "AI implementation guidance")}
            </DialogTitle>
          </DialogHeader>
          <ErrorNotice error={advice.error} />
          {advice.data ? (
            <ul className="list-disc space-y-2 ps-5 text-sm">
              {!advice.data.suggestions.length && (
                <li className="list-none text-muted-foreground">
                  {w(
                    "本次分析没有新增建议。",
                    "This analysis produced no further recommendations.",
                  )}
                </li>
              )}
              {advice.data.suggestions.map((s, i) => (
                <li key={i}>{s}</li>
              ))}
            </ul>
          ) : (
            <Button disabled={advice.isPending} onClick={() => advice.mutate()}>
              <Sparkles />
              {advice.isPending
                ? w("分析中…", "Analyzing…")
                : w("分析已确认方案", "Analyze confirmed plan")}
            </Button>
          )}
        </DialogContent>
      </Dialog>
    </div>
  );
}
