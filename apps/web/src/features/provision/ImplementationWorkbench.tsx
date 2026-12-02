import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ClipboardList, ListChecks, Terminal } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Link, useSearchParams } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { type Scope, type S, type Target, type Words } from "./ExecutionShared";
import { useProvisionBatch, useProvisionBatches } from "./Execution";
import { AlignmentDelivery } from "./AlignmentDelivery";
import { GroupEditor } from "./ImplementationGroupEditor";
import { ImplementationCommands } from "./ImplementationCommands";
import { RunResults } from "./ImplementationResults";

type Group = S["ProvisionImplementationGroup"];
type Stage = "plan" | "commands" | "results";
type WorkspaceProps = { scope: Scope; cacheKey: unknown[]; stage: Stage };
const selectStyle = "h-9 min-w-0 rounded-md border bg-background px-2 text-sm";

export function ImplementationWorkbench({
  scope,
  cacheKey,
  stage,
}: WorkspaceProps) {
  const { i18n, t } = useTranslation();
  const w: Words = (zh, en) => (i18n.language.startsWith("zh") ? zh : en);
  const [params, setParams] = useSearchParams();
  const batches = useProvisionBatches(cacheKey);
  const list = batches.data?.pages.flatMap((p) => p.items) ?? [];
  const batch = params.get("batch_id") || list[0]?.batch_id;
  const details = useProvisionBatch(cacheKey, batch);
  const cache = useQueryClient();
  const refresh = () => void cache.invalidateQueries({ queryKey: cacheKey });
  const stages = [
    ["plan", w("方案编制", "Plan"), ClipboardList],
    ["commands", w("命令实施", "Commands"), Terminal],
    ["results", w("实施结果", "Results"), ListChecks],
  ] as const;
  const path = (value: Stage, patch?: Record<string, string>) => {
    const query = new URLSearchParams(params);
    for (const [key, item] of Object.entries(patch ?? {})) query.set(key, item);
    if (batch) query.set("batch_id", batch);
    return "/provision/workbench/" + value + "?" + query.toString();
  };
  return (
    <main className="mx-auto max-w-[100rem] space-y-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold">
          {w("实施工作台", "Implementation workbench")}
        </h1>
        {details.data && (
          <label className="flex items-center gap-2 text-sm">
            {w("装机批次", "Installation batch")}
            <select
              className={selectStyle}
              value={batch}
              onChange={(e) => {
                const next = new URLSearchParams();
                next.set("batch_id", e.target.value);
                if (scope.deployment)
                  next.set("deployment_id", scope.deployment);
                setParams(next);
              }}
            >
              {list.map((b) => (
                <option key={b.batch_id} value={b.batch_id}>
                  {new Date(b.created_at).toLocaleString()} · {b.target_count}
                </option>
              ))}
            </select>
          </label>
        )}
      </header>
      <nav
        className="flex gap-2 border-b"
        aria-label={w("实施阶段", "Implementation stages")}
      >
        {stages.map(([id, label, Icon]) => (
          <Button
            asChild
            key={id}
            size="sm"
            variant={stage === id ? "secondary" : "ghost"}
          >
            <Link
              aria-current={stage === id ? "page" : undefined}
              to={path(id)}
            >
              <Icon />
              {label}
            </Link>
          </Button>
        ))}
      </nav>
      <ErrorNotice error={batches.error || details.error} />
      {details.data ? (
        <>
          {params.get("section") === "delivery" ? (
            <AlignmentDelivery
              scope={scope}
              cacheKey={cacheKey}
              batch={details.data.batch}
              targets={details.data.targets}
              loading={false}
              refresh={refresh}
              w={w}
            />
          ) : (
            <WorkbenchStages
              key={batch}
              batch={batch!}
              targets={details.data.targets}
              scope={scope}
              cacheKey={cacheKey}
              stage={stage}
              w={w}
              roleLabel={(k) => t("provisionUI." + k)}
              path={path}
            />
          )}
        </>
      ) : (
        <p className="text-sm text-muted-foreground">
          {batches.isPending || batch
            ? w("读取装机批次…", "Loading installation batch…")
            : w("暂无装机批次", "No installation batch")}
        </p>
      )}
    </main>
  );
}

function WorkbenchStages({
  batch,
  targets,
  scope,
  cacheKey,
  stage,
  w,
  roleLabel,
  path,
}: WorkspaceProps & {
  batch: string;
  targets: Target[];
  w: Words;
  roleLabel: (kind: string) => string;
  path: (stage: Stage, patch?: Record<string, string>) => string;
}) {
  const [params, setParams] = useSearchParams();
  const key = [...cacheKey, "implementation", batch];
  const cache = useQueryClient();
  const workspace = useQuery({
    queryKey: key,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/batches/{batch_id}/workbench", {
          signal,
          params: { path: { batch_id: batch } },
        })
        .then(unwrap),
  });
  const selected =
    workspace.data?.plans.find((p) => p.plan_id === params.get("plan_id")) ??
    workspace.data?.plans[0];
  const save = useMutation({
    mutationFn: (groups: Group[]) =>
      api
        .POST("/provision/batches/{batch_id}/workbench", {
          params: { path: { batch_id: batch }, header: csrfHeaders() },
          body: { groups },
        })
        .then(unwrap),
    onSuccess: (plan) => {
      cache.setQueryData<S["ProvisionImplementationWorkspace"]>(
        key,
        (previous) => ({
          plans: [plan, ...(previous?.plans ?? [])],
          runs: previous?.runs ?? [],
          targets: previous?.targets ?? [],
        }),
      );
      setParams((previous) => {
        const next = new URLSearchParams(previous);
        next.set("plan_id", plan.plan_id);
        return next;
      });
    },
  });
  const [runID, setRunID] = useState("");
  const run =
    workspace.data?.runs.find(
      (r) => r.run_id === (runID || params.get("run_id")),
    ) ?? workspace.data?.runs.find((r) => r.flow_id);
  return (
    <>
      <ErrorNotice error={workspace.error || save.error} />
      {workspace.isPending ? (
        <p>{w("读取实施方案…", "Loading implementation plans…")}</p>
      ) : stage === "plan" ? (
        <GroupEditor
          key={selected?.plan_id}
          initial={selected?.groups ?? []}
          targets={targets}
          sources={workspace.data?.targets ?? []}
          writable={scope.permissions.includes("provision.plan.write")}
          busy={save.isPending}
          save={(groups) => save.mutate(groups)}
          commands={
            selected
              ? path("commands", { plan_id: selected.plan_id })
              : undefined
          }
          w={w}
          roleLabel={roleLabel}
        />
      ) : stage === "commands" ? (
        selected ? (
          <ImplementationCommands
            key={selected.plan_id}
            plan={selected.plan_id}
            scope={scope}
            cacheKey={cacheKey}
            w={w}
            complete={(r) => {
              setRunID(r.run_id);
              void cache.invalidateQueries({ queryKey: key });
            }}
            resultPath={(id) => path("results", { run_id: id })}
          />
        ) : (
          <Button asChild variant="link">
            <Link to={path("plan")}>
              {w("先保存分组方案", "Save a group plan first")}
            </Link>
          </Button>
        )
      ) : (
        <div className="space-y-3">
          <div className="flex flex-wrap gap-2">
            <select
              className={selectStyle}
              aria-label={w("实施任务", "Implementation run")}
              value={run?.run_id ?? ""}
              onChange={(e) => {
                setRunID(e.target.value);
                setParams((previous) => {
                  const next = new URLSearchParams(previous);
                  next.set("run_id", e.target.value);
                  return next;
                });
              }}
            >
              <option value="">{w("选择实施任务", "Select a run")}</option>
              {workspace.data?.runs
                .filter((item) => item.flow_id)
                .map((r) => (
                  <option key={r.run_id} value={r.run_id}>
                    {new Date(r.created_at).toLocaleString()} ·{" "}
                    {r.target_ids.length}
                  </option>
                ))}
            </select>
            <Button asChild variant="outline">
              <Link to={path("results", { section: "delivery" })}>
                {w("装机交付", "Installation delivery")}
              </Link>
            </Button>
          </div>
          {run?.flow_id ? (
            <RunResults
              key={run.run_id}
              flow={run.flow_id}
              scope={scope}
              cacheKey={cacheKey}
              w={w}
            />
          ) : (
            <p className="text-sm text-muted-foreground">
              {w("暂无实施结果", "No implementation results")}
            </p>
          )}
        </div>
      )}
    </>
  );
}
