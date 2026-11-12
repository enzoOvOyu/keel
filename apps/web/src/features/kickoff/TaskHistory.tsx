import { useSearchParams, Link } from "@/routing";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { CommitPanel } from "./Review";
import { KickoffLayout } from "./Layout";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
export function KickoffTaskHistory() {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const [params, setParams] = useSearchParams();
  const id = params.get("import");
  const imports = useInfiniteQuery({
    queryKey: ["kickoff-task-history", scope.data?.project_id],
    enabled: !!scope.data?.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/imports", {
          params: {
            query: {
              project_id: scope.data!.project_id!,
              deployment_id: scope.data?.deployment_id || undefined,
              cursor: pageParam,
              limit: 20,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const job = useQuery({
    queryKey: ["kickoff-task-history", id, "job"],
    enabled: !!id,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}", {
          params: { path: { importId: id! } },
        }),
      ),
    refetchInterval: 3000,
  });
  const adoption = useInfiniteQuery({
    queryKey: ["kickoff-task-history", id, "adoption"],
    enabled: !!id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/review-tasks", {
          params: {
            path: { importId: id! },
            query: { limit: 50, cursor: pageParam },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
    refetchInterval: 3000,
  });
  const chunks = useInfiniteQuery({
    queryKey: ["kickoff-task-history", id, "chunks"],
    enabled: !!id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/chunks", {
          params: {
            path: { importId: id! },
            query: { limit: 50, cursor: pageParam },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
    refetchInterval: 3000,
  });
  const state = (value: string) =>
    ({
      preparing: w("整理中", "Preparing"),
      ready: w("等待确认", "Awaiting confirmation"),
      running: w("执行中", "Running"),
      committing: w("入库中", "Committing"),
      succeeded: w("已完成", "Completed"),
      failed: w("失败", "Failed"),
      cancelled: w("已取消", "Cancelled"),
      pending: w("待处理", "Pending"),
      queued: w("排队中", "Queued"),
    })[value] || value;
  return (
    <KickoffLayout
      title={w("任务记录", "Task history")}
      description={w(
        "集中查看资料处理、采用与入库的执行状态、进度和失败信息。",
        "Inspect source processing, adoption and commit progress and failures in one place.",
      )}
    >
      <ErrorNotice
        error={imports.error || job.error || adoption.error || chunks.error}
      />
      <div className="grid gap-6 lg:grid-cols-[260px_minmax(0,1fr)]">
        <aside className="space-y-2">
          <h2 className="mb-3 text-sm font-semibold">
            {w("导入任务", "Imports")}
          </h2>
          {imports.isPending && <Skeleton className="h-24" />}
          {imports.data?.pages
            .flatMap((p) => p.items)
            .map((j) => (
              <Button
                key={j.import_id}
                variant={id === j.import_id ? "secondary" : "ghost"}
                className="h-auto w-full justify-start whitespace-normal text-left"
                onClick={() => setParams({ import: j.import_id })}
              >
                {j.display_name}
              </Button>
            ))}
          {imports.hasNextPage && (
            <Button
              variant="ghost"
              onClick={() => void imports.fetchNextPage()}
              disabled={imports.isFetchingNextPage}
            >
              {w("加载更多", "Load more")}
            </Button>
          )}
        </aside>
        <div className="min-w-0 space-y-6">
          {!id ? (
            <p className="rounded-xl border p-8 text-sm text-muted-foreground">
              {w(
                "选择一个导入任务查看记录。",
                "Select an import to inspect its history.",
              )}
            </p>
          ) : (
            <>
              <div className="flex flex-wrap justify-between gap-3">
                <h2 className="font-semibold">{job.data?.display_name}</h2>
                <Button variant="outline" size="sm" asChild>
                  <Link to={`/kickoff/results/${id}`}>
                    {w("返回识别概览", "Recognition overview")}
                  </Link>
                </Button>
              </div>
              <section className="space-y-3 rounded-xl border bg-card p-5">
                <h3 className="text-sm font-semibold">
                  {w("资料识别与处理", "Source processing")}
                </h3>
                {job.data?.stage_runs?.map((s) => (
                  <div key={s.stage_run_id} className="border-t pt-3 text-sm">
                    <div className="flex flex-wrap justify-between gap-2">
                      <span>{s.stage}</span>
                      <Badge variant="outline">{state(s.state)}</Badge>
                    </div>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {s.started_at} · {s.output_rows ?? 0} {w("行", "rows")}
                    </p>
                    {s.failure && (
                      <p className="mt-2 text-sm text-destructive">
                        {s.failure.code} · {s.failure.message}
                      </p>
                    )}
                  </div>
                ))}
                {!job.data?.stage_runs?.length && (
                  <p className="text-sm text-muted-foreground">
                    {w("暂无阶段记录。", "No stage history yet.")}
                  </p>
                )}
              </section>
              <section className="space-y-3 rounded-xl border bg-card p-5">
                <h3 className="text-sm font-semibold">
                  {w("采用记录", "Adoption history")}
                </h3>
                {adoption.data?.pages
                  .flatMap((p) => p.items)
                  .map((t) => (
                    <details key={t.task_id} className="rounded-lg border p-3">
                      <summary className="cursor-pointer text-sm">
                        {state(t.state)} · {t.total} {w("条", "records")} ·{" "}
                        {t.created_at}
                      </summary>
                      <p className="mt-3 text-sm">
                        {w("已整理", "Prepared")} {t.prepared} ·{" "}
                        {w("已确认", "Approved")} {t.accepted} ·{" "}
                        {w("已入库", "Committed")} {t.committed} ·{" "}
                        {w("跳过或保留", "Skipped / retained")} {t.skipped}
                      </p>
                      {t.error_code && (
                        <p className="mt-2 text-destructive">{t.error_code}</p>
                      )}
                      <p className="mt-2 break-all text-xs text-muted-foreground">
                        {w("任务编号", "Task ID")}: {t.task_id}
                      </p>
                    </details>
                  ))}
                {adoption.hasNextPage && (
                  <Button
                    variant="ghost"
                    disabled={adoption.isFetchingNextPage}
                    onClick={() => void adoption.fetchNextPage()}
                  >
                    {w("加载更多记录", "More history")}
                  </Button>
                )}
              </section>
              <section className="space-y-3 rounded-xl border bg-card p-5">
                <h3 className="text-sm font-semibold">
                  {w("处理与入库分组", "Processing and commit groups")}
                </h3>
                {chunks.data?.pages
                  .flatMap((p) => p.items)
                  .map((c) => (
                    <details key={c.chunk_id} className="rounded-lg border p-3">
                      <summary className="cursor-pointer text-sm">
                        {c.stage} ·{" "}
                        {state(
                          c.stage === "commit"
                            ? c.commit_state || c.state
                            : c.state,
                        )}{" "}
                        · {c.row_count} {w("条", "records")}
                      </summary>
                      <p className="mt-2 text-xs text-muted-foreground">
                        {w("执行次数", "Attempt")}: {c.attempt}
                      </p>
                      {(c.commit_failure || c.failure) && (
                        <p className="mt-2 text-sm text-destructive">
                          {(c.commit_failure || c.failure)?.code} ·{" "}
                          {(c.commit_failure || c.failure)?.message}
                        </p>
                      )}
                    </details>
                  ))}
                {chunks.hasNextPage && (
                  <Button
                    variant="ghost"
                    disabled={chunks.isFetchingNextPage}
                    onClick={() => void chunks.fetchNextPage()}
                  >
                    {w("加载更多分组", "More groups")}
                  </Button>
                )}
              </section>
              {job.data &&
                chunks.data?.pages.some((p) =>
                  p.items.some(
                    (c) => c.ready_for_commit || c.commit_state === "failed",
                  ),
                ) && (
                  <details className="rounded-xl border bg-card p-5">
                    <summary className="cursor-pointer text-sm font-medium">
                      {w(
                        "继续或重试已有入库操作",
                        "Continue or retry a previous commit",
                      )}
                    </summary>
                    <div className="mt-4">
                      <CommitPanel
                        job={job.data}
                        queryKey={["kickoff-task-history", id]}
                      />
                    </div>
                  </details>
                )}
            </>
          )}
        </div>
      </div>
    </KickoffLayout>
  );
}
