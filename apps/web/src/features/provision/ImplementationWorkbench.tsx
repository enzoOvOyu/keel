import { useEffect, useRef } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ClipboardList,
  ListChecks,
  Terminal,
  Server,
  ArrowRight,
} from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Link, useSearchParams, useNavigate } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { type Scope, type S, type Target, type Words } from "./ExecutionShared";
import { useProvisionBatch, useProvisionBatches } from "./Execution";
import { AlignmentDelivery } from "./AlignmentDelivery";
import { GroupEditor } from "./ImplementationGroupEditor";
import { ImplementationCommands } from "./ImplementationCommands";
import { RunResults } from "./ImplementationResults";
import { selectStyle, phaseLabel } from "./WorkbenchControls";

type Page = "plan" | "commands" | "results";
type Group = S["ProvisionImplementationGroup"];
type WorkspaceProps = { scope: Scope; cacheKey: unknown[]; stage: Page };

export function ImplementationWorkbench({
  scope,
  cacheKey,
  stage,
}: WorkspaceProps) {
  const { i18n, t } = useTranslation();
  const w: Words = (z, e) => (i18n.language.startsWith("zh") ? z : e);
  const [params, setParams] = useSearchParams();
  const batches = useProvisionBatches(cacheKey);
  const list = batches.data?.pages.flatMap((p) => p.items) ?? [];
  const batch = params.get("batch_id") ?? list[0]?.batch_id;
  const details = useProvisionBatch(cacheKey, batch);
  const navigation = [
    ["plan", ClipboardList, w("方案编制", "Plan")],
    ["commands", Terminal, w("命令实施", "Execute")],
    ["results", ListChecks, w("实施结果", "Results")],
  ] as const;
  const path = (page: Page, patch: Record<string, string> = {}) => {
    const next = new URLSearchParams(params);
    next.delete("section");
    if (stage !== page) next.delete("round");
    if (batch) next.set("batch_id", batch);
    if (page !== "results") {
      next.delete("run_id");
      next.delete("device");
    }
    Object.entries(patch).forEach(([key, value]) => next.set(key, value));
    return "/provision/workbench/" + page + "?" + next;
  };
  return (
    <div className="mx-auto max-w-[105rem] min-w-0 space-y-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">
          {w("服务器实施工作台", "Server implementation")}
        </h1>
        {list.length > 0 && (
          <div className="flex flex-wrap items-center gap-2">
            <label className="flex items-center gap-2 text-sm">
              <Server className="size-4 text-muted-foreground" />
              {w("装机批次", "Installation batch")}
              <select
                className={selectStyle}
                value={batch ?? ""}
                onChange={(e) => {
                  const next = new URLSearchParams();
                  if (scope.deployment)
                    next.set("deployment_id", scope.deployment);
                  next.set("batch_id", e.target.value);
                  setParams(next);
                }}
              >
                {batch && !list.some((b) => b.batch_id === batch) && (
                  <option value={batch}>
                    {details.data
                      ? new Date(details.data.batch.created_at).toLocaleString()
                      : batch}
                  </option>
                )}
                {list.map((b) => (
                  <option key={b.batch_id} value={b.batch_id}>
                    {new Date(b.created_at).toLocaleString()} · {b.target_count}{" "}
                    {w("台", "servers")}
                  </option>
                ))}
              </select>
            </label>
            {batches.hasNextPage && (
              <Button
                variant="ghost"
                size="sm"
                disabled={batches.isFetchingNextPage}
                onClick={() => batches.fetchNextPage()}
              >
                {w("更早批次", "Older batches")}
              </Button>
            )}
          </div>
        )}
      </header>
      <nav
        className="flex gap-2 border-b"
        aria-label={w("工作台", "Workbench")}
      >
        {navigation.map(([key, Icon, label]) => (
          <Link
            key={key}
            to={path(key)}
            aria-current={stage === key ? "page" : undefined}
            className={
              "inline-flex items-center gap-2 border-b-2 px-4 py-2.5 text-sm transition-colors " +
              (stage === key
                ? "border-primary font-semibold text-primary"
                : "border-transparent text-muted-foreground hover:bg-muted")
            }
          >
            <Icon className="size-4" />
            {label}
          </Link>
        ))}
      </nav>
      <ErrorNotice error={batches.error || details.error} />
      {details.data && batch ? (
        <WorkbenchStages
          key={batch}
          scope={scope}
          cacheKey={cacheKey}
          stage={stage}
          batch={details.data.batch}
          targets={details.data.targets}
          w={w}
          roleLabel={(k) => t("provisionUI." + k)}
          path={path}
        />
      ) : (
        !details.error &&
        !batches.error &&
        (batches.isPending || batch ? (
          <Skeleton className="h-44 w-full" />
        ) : (
          <div className="flex flex-wrap items-center gap-4 py-10 text-sm">
            <span>
              {w(
                "当前项目尚无装机批次。",
                "This project has no installation batches.",
              )}
            </span>
            <Button asChild variant="outline">
              <Link to="/provision/pxe">
                {w("打开 PXE 工作台", "Open PXE workspace")}
                <ArrowRight />
              </Link>
            </Button>
          </div>
        ))
      )}
    </div>
  );
}

function WorkbenchStages({
  scope,
  cacheKey,
  stage,
  batch,
  targets,
  w,
  roleLabel,
  path,
}: WorkspaceProps & {
  batch: S["ProvisionBatch"];
  targets: Target[];
  w: Words;
  roleLabel: (k: string) => string;
  path: (view: Page, patch?: Record<string, string>) => string;
}) {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const cache = useQueryClient();
  const key = [...cacheKey, "implementation", batch.batch_id];
  const discoveryVersion = targets
    .filter((t) => t.discovery_task_id || t.installed_at)
    .map((t) =>
      [
        t.target_id,
        t.installed_at,
        t.discovery_task_id,
        t.discovery_state,
        t.baseline?.collected_at,
      ].join("/"),
    )
    .join(",");
  const workspace = useQuery({
    queryKey: key,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/batches/{batch_id}/workbench", {
          signal,
          params: { path: { batch_id: batch.batch_id } },
        })
        .then(unwrap),
  });
  const previousDiscovery = useRef(discoveryVersion);
  const refreshWorkspace = workspace.refetch;
  useEffect(() => {
    if (previousDiscovery.current !== discoveryVersion) {
      previousDiscovery.current = discoveryVersion;
      void refreshWorkspace();
    }
  }, [discoveryVersion, refreshWorkspace]);
  const plans = workspace.data?.plans ?? [],
    runs = workspace.data?.runs ?? [];
  const latestConfirmed = plans.find((p) => p.status !== "draft");
  const planID =
    params.get("plan_id") ??
    (stage === "commands" ? latestConfirmed?.plan_id : undefined) ??
    plans[0]?.plan_id;
  useEffect(() => {
    if (stage !== "plan" || !planID || params.has("plan_id")) return;
    setParams(
      (current) => {
        const next = new URLSearchParams(current);
        next.set("plan_id", planID);
        return next;
      },
      { replace: true },
    );
  }, [stage, planID, params, setParams]);
  const cachedPlan = plans.find((p) => p.plan_id === planID);
  const pinned = useQuery({
    queryKey: [...key, "plan", planID],
    enabled: !!planID && !cachedPlan && stage !== "results",
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/implementation-plans/{plan_id}", {
          signal,
          params: { path: { plan_id: planID! } },
        })
        .then(unwrap),
  });
  const plan = cachedPlan ?? pinned.data;
  const runID =
    params.get("run_id") ??
    runs.find((r) => !params.has("plan_id") || r.plan_id === planID)?.run_id;
  const save = useMutation({
    mutationFn: ({
      groups,
      action,
    }: {
      groups: Group[];
      action: "draft" | "confirm";
    }) =>
      api
        .POST("/provision/batches/{batch_id}/workbench", {
          params: { path: { batch_id: batch.batch_id }, header: csrfHeaders() },
          body: { groups, action, base_plan_id: plan?.plan_id },
        })
        .then(unwrap),
    onSuccess: (saved, request) => {
      if (request.action === "confirm") {
        navigate(path("commands", { plan_id: saved.plan_id, stage: "os" }));
        void cache.invalidateQueries({ queryKey: key });
        return;
      }
      cache.setQueryData<S["ProvisionImplementationWorkspace"]>(
        key,
        (current) =>
          current
            ? {
                ...current,
                plans: [
                  saved,
                  ...current.plans.filter((p) => p.plan_id !== saved.plan_id),
                ],
              }
            : undefined,
      );
      void cache.invalidateQueries({ queryKey: key });
      setParams(
        (p) => {
          const q = new URLSearchParams(p);
          q.set("plan_id", saved.plan_id);
          return q;
        },
        { replace: true },
      );
    },
  });
  if (workspace.isPending) return <Skeleton className="h-60 w-full" />;
  if (workspace.error)
    return (
      <ErrorNotice error={workspace.error} retry={() => workspace.refetch()} />
    );
  if (stage !== "results" && plan?.batch_id && plan.batch_id !== batch.batch_id)
    return (
      <p role="alert">
        {w(
          "所选方案不属于当前装机批次。",
          "Selected plan belongs to another installation batch.",
        )}
      </p>
    );
  const linkPlan = () => (
    <Button variant="outline" asChild>
      <Link to={path("plan")}>
        {w("前往方案编制", "Open plan editor")}
        <ArrowRight />
      </Link>
    </Button>
  );
  const choose = (field: string, id: string) =>
    setParams((p) => {
      const q = new URLSearchParams(p);
      q.set(field, id);
      q.delete("device");
      q.delete("target_id");
      if (field === "plan_id") q.delete("run_id");
      else {
        const run = runs.find((r) => r.run_id === id);
        if (run) q.set("plan_id", run.plan_id);
      }
      return q;
    });
  return (
    <div className="space-y-3">
      {stage !== "results" && plans.length > 0 && (
        <label className="inline-flex items-center gap-2 text-sm text-muted-foreground">
          {w("方案记录", "Plan revision")}
          <select
            className={selectStyle}
            value={planID}
            onChange={(e) => choose("plan_id", e.target.value)}
          >
            {planID && !cachedPlan && (
              <option value={planID}>
                {plan ? new Date(plan.created_at).toLocaleString() : planID}
              </option>
            )}
            {plans.map((p) => (
              <option key={p.plan_id} value={p.plan_id}>
                {new Date(p.created_at).toLocaleString()} ·{" "}
                {phaseLabel(p.status ?? "confirmed", w)}
              </option>
            ))}
          </select>
        </label>
      )}
      {stage === "plan" &&
        plans[0] &&
        planID &&
        plans[0].plan_id !== planID && (
          <Button
            variant="link"
            size="sm"
            onClick={() => choose("plan_id", plans[0].plan_id)}
          >
            {w(
              "历史方案 · 编辑最新版本",
              "Historical plan · edit latest revision",
            )}
          </Button>
        )}
      {stage === "commands" &&
        latestConfirmed &&
        planID &&
        latestConfirmed.plan_id !== planID && (
          <Button
            variant="link"
            size="sm"
            onClick={() => choose("plan_id", latestConfirmed.plan_id)}
          >
            {w(
              "历史命令 · 打开当前实施版本",
              "Historical commands · open current execution revision",
            )}
          </Button>
        )}
      {stage !== "results" && <ErrorNotice error={pinned.error} />}
      {stage !== "results" && planID && !plan ? (
        !pinned.error && <Skeleton className="h-60" />
      ) : stage === "plan" ? (
        <GroupEditor
          key={plan?.plan_id ?? batch.batch_id}
          initial={plan?.groups ?? []}
          historical={!!plans[0] && plans[0].plan_id !== planID}
          targets={targets}
          sources={workspace.data?.targets ?? []}
          scope={scope}
          batch={batch}
          cacheKey={cacheKey}
          roleLabel={roleLabel}
          w={w}
          busy={save.isPending}
          error={save.error}
          save={(groups, action) => save.mutate({ groups, action })}
        />
      ) : stage === "commands" ? (
        plan && plan.status !== "draft" ? (
          <ImplementationCommands
            key={plan.plan_id}
            plan={plan}
            canStart={!latestConfirmed || latestConfirmed.plan_id === planID}
            targets={targets}
            scope={scope}
            cacheKey={cacheKey}
            w={w}
            complete={(run) => {
              void cache.invalidateQueries({ queryKey: key });
              navigate(
                path("results", { run_id: run.run_id, plan_id: run.plan_id }),
              );
            }}
          />
        ) : (
          <div className="flex items-center gap-4 py-8 text-sm">
            {w(
              "确认方案后可查看逐机命令。",
              "Confirm a plan to review its server commands.",
            )}
            {linkPlan()}
          </div>
        )
      ) : (
        <>
          {params.get("section") === "delivery" ? (
            <DeliveryScope
              key={runID || batch.batch_id}
              runId={runID}
              batch={batch}
              targets={targets}
              scope={scope}
              cacheKey={cacheKey}
              w={w}
            />
          ) : (
            <>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <label className="flex items-center gap-2 text-sm text-muted-foreground">
                  {w("实施记录", "Implementation run")}
                  <select
                    className={selectStyle}
                    value={runID ?? ""}
                    onChange={(e) => choose("run_id", e.target.value)}
                  >
                    {!runID && (
                      <option value="">{w("暂无记录", "No runs")}</option>
                    )}
                    {runID && !runs.some((r) => r.run_id === runID) && (
                      <option value={runID}>{runID}</option>
                    )}
                    {runs.map((r) => (
                      <option key={r.run_id} value={r.run_id}>
                        {new Date(r.created_at).toLocaleString()} ·{" "}
                        {r.target_ids.length} {w("台", "servers")}
                      </option>
                    ))}
                  </select>
                </label>
                <Button size="sm" variant="outline" asChild>
                  <Link to={path("results", { section: "delivery" })}>
                    {w("装机交付", "Installation delivery")}
                    <ArrowRight />
                  </Link>
                </Button>
              </div>
              {runID ? (
                <RunResults
                  key={runID}
                  runId={runID}
                  batchId={batch.batch_id}
                  scope={scope}
                  cacheKey={cacheKey}
                  w={w}
                />
              ) : (
                <p className="py-8 text-sm text-muted-foreground">
                  {w(
                    "本批次还没有实施任务。",
                    "No implementation runs for this batch.",
                  )}
                </p>
              )}
            </>
          )}
        </>
      )}
    </div>
  );
}

function DeliveryScope({
  runId,
  batch,
  targets,
  scope,
  cacheKey,
  w,
}: {
  runId?: string;
  batch: S["ProvisionBatch"];
  targets: Target[];
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
}) {
  const cache = useQueryClient();
  const run = useQuery({
    queryKey: [...cacheKey, "implementation-run", runId],
    enabled: !!runId,
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/implementation-runs/{run_id}", {
          signal,
          params: { path: { run_id: runId! } },
        })
        .then(unwrap),
  });
  if (runId && !run.data)
    return run.error ? (
      <ErrorNotice error={run.error} retry={() => run.refetch()} />
    ) : (
      <Skeleton className="h-44" />
    );
  if (run.data?.batch_id && run.data.batch_id !== batch.batch_id)
    return (
      <p role="alert">
        {w(
          "此记录不属于当前批次。",
          "This record belongs to a different batch.",
        )}
      </p>
    );
  const exact =
    run.data?.state && run.data.state !== "legacy" ? run.data : undefined;
  const ids = new Set(run.data?.target_ids);
  return (
    <AlignmentDelivery
      cacheKey={cacheKey}
      scope={scope}
      batch={batch}
      targets={run.data ? targets.filter((t) => ids.has(t.target_id)) : targets}
      run={exact}
      loading={false}
      refresh={() => void cache.invalidateQueries({ queryKey: cacheKey })}
      w={w}
    />
  );
}
