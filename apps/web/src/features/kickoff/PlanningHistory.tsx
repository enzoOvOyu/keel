import { useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Navigate, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ArrowRight, History, Loader2 } from "lucide-react";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { Choice } from "./InteractiveFields";
import { planningHeaders } from "./interactive-api";
import { useReviewText, type PlanningRun } from "./planning-review-data";
function CommitHistory({ importId }: { importId: string }) {
  const { w, name } = useReviewText();
  const scope = useEngineering();
  const job = useQuery({
    queryKey: ["planning-commit", scope.data?.project_id, importId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}", {
          signal,
          headers: planningHeaders(),
          params: { path: { importId } },
        }),
      ),
    refetchInterval: (q) =>
      q.state.data?.state === "completed" ? false : 3000,
  });
  const tasks = useQuery({
    queryKey: ["planning-commit-tasks", scope.data?.project_id, importId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/review-tasks", {
          signal,
          headers: planningHeaders(),
          params: {
            path: { importId },
            query: { limit: 20, category: "adoption" },
          },
        }),
      ),
    refetchInterval: () => (job.data?.state === "completed" ? false : 3000),
  });
  return (
    <div className="rounded-lg border p-4">
      <div className="mb-3 flex justify-between text-sm">
        <b>{w("工程数据入库", "Engineering commit")}</b>
        <Badge variant="outline">{name(job.data?.state)}</Badge>
      </div>
      <ErrorNotice error={job.error || tasks.error} />
      {tasks.data?.items.map((t) => (
        <div key={t.task_id} className="mt-3 border-t pt-3 text-xs">
          <div className="flex justify-between">
            <span>{new Date(t.created_at).toLocaleString()}</span>
            <span>{name(t.state)}</span>
          </div>
          <div className="mt-2 text-muted-foreground">
            {w("已准备", "Prepared")} {t.prepared}/{t.total} ·{" "}
            {w("已入库", "Committed")} {t.committed}/{t.total}
            {t.skipped ? ` · ${w("未采用", "Not included")} ${t.skipped}` : ""}
          </div>
          {t.error_code && (
            <p className="mt-2 text-destructive">{t.error_code}</p>
          )}
        </div>
      ))}
    </div>
  );
}
function RunRecord({
  run,
  plan,
  initialOpen = false,
}: {
  run: PlanningRun;
  plan: string;
  initialOpen?: boolean;
}) {
  const { w, name } = useReviewText();
  const [open, setOpen] = useState(initialOpen);
  const [, setParams] = useSearchParams();
  const busy =
    ["running", "queued"].includes(run.state) ||
    ["running", "queued"].includes(run.staging_state || "");
  return (
    <details
      open={open}
      className="group rounded-xl border bg-card"
      onToggle={(e) => setOpen(e.currentTarget.open)}
    >
      <summary className="flex cursor-pointer list-none flex-wrap items-center justify-between gap-4 p-5">
        <div className="flex items-center gap-3">
          <div className="rounded-lg bg-primary/10 p-2.5 text-primary">
            {busy ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <History className="size-4" />
            )}
          </div>
          <div>
            <div className="text-sm font-semibold">
              {w("工程方案生成", "Engineering generation")} ·{" "}
              {new Date(run.created_at).toLocaleString()}
            </div>
            <p className="mt-1 text-xs text-muted-foreground">
              {w("输入版本", "Input version")} {run.input_version} ·{" "}
              {run.stage.split("/").map(part => name(part)).join(" · ")}
              {run.solutions.some(s => s.compute_access_group_nodes != null)
                ? w(" · 两种计算网接法", " · Two compute wiring alternatives")
                : run.solutions.length
                  ? ` · ${run.solutions.length} ${w("个方案", "solutions")}`
                  : ""}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-3">
          <Badge variant="outline">{name(run.state)}</Badge>
          <span className="text-xs text-muted-foreground group-open:hidden">
            {w("展开记录", "Expand")}
          </span>
        </div>
      </summary>
      {open && (
        <div className="space-y-4 border-t px-5 py-4">
          {run.error && <p className="text-sm text-destructive">{run.error}</p>}
          {run.stage_error && (
            <p className="text-sm text-destructive">{run.stage_error}</p>
          )}
          <div className="flex flex-wrap gap-4 text-xs text-muted-foreground">
            {Object.entries(run.metrics)
              .filter(([k]) => k.endsWith("_ms"))
              .map(([k, v]) => (
                <span key={k}>
                  {k === "total_ms"
                    ? w("总处理耗时", "Total time")
                    : name(k.replace(/_ms$/, ""))}
                  : {(Number(v) / 1000).toFixed(2)} s
                </span>
              ))}
          </div>
          {run.staging_import_id && (
            <CommitHistory importId={run.staging_import_id} />
          )}
          <Button
            variant="outline"
            size="sm"
            onClick={() =>
              setParams((old) => {
                const n = new URLSearchParams(old);
                if (n.get("generation") !== run.generation_id) n.delete("solution");
                n.set("plan", plan);
                n.set("generation", run.generation_id);
                n.set("step", "review");
                n.delete("panel");
                n.delete("task_kind");
                return n;
              })
            }
          >
            {w("查看本次方案", "View this solution")}
            <ArrowRight className="size-3.5" />
          </Button>
        </div>
      )}
    </details>
  );
}
export function PlanningHistory({
  embedded = false,
}: { embedded?: boolean } = {}) {
  const scope = useEngineering();
  const { w } = useReviewText();
  const [params, setParams] = useSearchParams();
  const selected = params.get("plan") || "";
  const plans = useInfiniteQuery({
    queryKey: ["interactive", scope.data?.project_id, "history-plans"],
    enabled: !embedded && !!scope.data?.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/plans", {
          signal,
          params: {
            header: planningHeaders(),
            query: { cursor: pageParam, limit: 50 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const items = plans.data?.pages.flatMap((p) => p.items) || [];
  const id = selected || (!embedded ? items[0]?.plan_id : "") || "";
  const runs = useInfiniteQuery({
    queryKey: ["interactive", scope.data?.project_id, id, "history"],
    enabled: !!id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/plans/{planId}/generations", {
          signal,
          params: {
            header: planningHeaders(),
            path: { planId: id },
            query: { cursor: pageParam, limit: 20 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
    refetchInterval: (q) =>
      q.state.data?.pages.some((p) =>
        p.items.some(
          (r) =>
            ["queued", "running"].includes(r.state) ||
            ["queued", "running"].includes(r.staging_state || ""),
        ),
      )
        ? 3000
        : false,
  });
  const rows = runs.data?.pages.flatMap((p) => p.items) || [];
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3 rounded-xl border bg-card p-5">
        {!embedded && (
          <div className="min-w-72">
            <Choice
              label={w("工程规划", "Engineering plan")}
              value={id}
              options={items.map((p) => [p.plan_id, p.input.display_name])}
              onChange={(v) =>
                setParams(
                  (p) => {
                    const n = new URLSearchParams(p);
                    n.set("plan", v);
                    n.delete("generation");
                    return n;
                  },
                  { replace: true },
                )
              }
            />
          </div>
        )}
        <span className="text-xs text-muted-foreground">
          {w("已加载", "Loaded")} {rows.length} {w("次执行", "executions")}
        </span>
        {!embedded && plans.hasNextPage && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => void plans.fetchNextPage()}
          >
            {w("更多规划", "More plans")}
          </Button>
        )}
      </div>
      <ErrorNotice error={plans.error || runs.error} />
      {(!embedded && plans.isPending) || (!!id && runs.isPending) ? (
        <Skeleton className="h-48" />
      ) : rows.length ? (
        rows.map((r, i) => (
          <RunRecord
            key={r.generation_id}
            run={r}
            plan={id}
            initialOpen={i === 0}
          />
        ))
      ) : (
        <div className="rounded-xl border bg-card p-12 text-center text-sm text-muted-foreground">
          {w("暂无工程规划执行记录。", "No engineering executions yet.")}
        </div>
      )}
      {runs.hasNextPage && (
        <Button
          variant="outline"
          disabled={runs.isFetchingNextPage}
          onClick={() => void runs.fetchNextPage()}
        >
          {w("更多执行记录", "More executions")}
        </Button>
      )}
    </div>
  );
}
// 兼容旧书签；任务不再提供独立页面。
export function PlanningTaskHistory() {
  const [params] = useSearchParams();
  const next = new URLSearchParams(params);
  next.set("panel", "tasks");
  return <Navigate to={`/kickoff/interactive?${next}`} replace />;
}
