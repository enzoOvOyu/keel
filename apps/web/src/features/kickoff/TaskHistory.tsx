import { PreparationTaskHistory } from "./PreparationTasks";
import { useSearchParams, Link } from "@/routing";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { TaskRecord, useTaskLabels } from "./TaskRecord";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import { KickoffLayout } from "./Layout";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
export function KickoffTaskHistory() {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const [params, setParams] = useSearchParams();
  const type = ["adoption", "preparation"].includes(params.get("type") || "")
    ? params.get("type")!
    : "recognition";
  const { label, date } = useTaskLabels();
  const imports = useInfiniteQuery({
    queryKey: [
      "kickoff-task-history",
      scope.data?.project_id,
      scope.data?.deployment_id,
    ],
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
  const batches = imports.data?.pages.flatMap((p) => p.items) || [];
  const id = params.get("import") || batches[0]?.import_id;
  const change = (key: string, value: string) =>
    setParams((previous) => {
      const next = new URLSearchParams(previous);
      next.set(key, value);
      return next;
    });
  const job = useQuery({
    queryKey: ["kickoff-task-history", id, "job"],
    enabled: !!id && type !== "preparation",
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
    enabled: !!id && type === "adoption",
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
    enabled: !!id && type !== "preparation",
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
  const records = chunks.data?.pages.flatMap((p) => p.items) || [];
  const relevantChunks = records.filter((c) =>
    type === "adoption" ? c.stage === "commit" : c.stage !== "commit",
  );
  return (
    <KickoffLayout
      title={w("任务记录", "Task history")}
      description={w(
        "按任务类型查看执行进度与结果，展开记录追溯处理详情。",
        "Browse execution progress and results by task type. Expand a record for details.",
      )}
    >
      <Tabs value={type} onValueChange={(value) => change("type", value)}>
        <TabsList className="h-auto max-w-full flex-wrap justify-start">
          <TabsTrigger value="recognition">
            {w("资料识别", "Source recognition")}
          </TabsTrigger>
          <TabsTrigger value="adoption">
            {w("采用与入库", "Adoption & commit")}
          </TabsTrigger>
          <TabsTrigger value="preparation">
            {w("场景准备", "Scenario preparation")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value={type} className="mt-4">
          {type === "preparation" ? (
            <PreparationTaskHistory />
          ) : (
            <section className="overflow-hidden rounded-xl border bg-card">
              <div className="flex flex-wrap items-center justify-between gap-4 border-b px-5 py-4">
                <div>
                  <h2 className="text-sm font-semibold">
                    {type === "adoption"
                      ? w("采用与入库记录", "Adoption and commit history")
                      : w("资料识别记录", "Recognition history")}
                  </h2>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {w(
                      "当前资料批次 · 后台任务持续执行",
                      "Selected source batch · tasks continue in the background",
                    )}
                  </p>
                </div>
                {batches.length > 0 && (
                  <Select
                    value={id}
                    onValueChange={(value) => change("import", value)}
                  >
                    <SelectTrigger
                      aria-label={w("资料批次", "Source batch")}
                      className="w-full sm:w-80"
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      {batches.map((batch) => (
                        <SelectItem
                          key={batch.import_id}
                          value={batch.import_id}
                        >
                          {batch.display_name}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              </div>
              <ErrorNotice
                error={
                  imports.error || job.error || adoption.error || chunks.error
                }
              />
              {imports.hasNextPage && (
                <Button
                  variant="ghost"
                  className="m-3"
                  disabled={imports.isFetchingNextPage}
                  onClick={() => void imports.fetchNextPage()}
                >
                  {w("加载更多资料批次", "Load more source batches")}
                </Button>
              )}
              {imports.isPending || (!!id && job.isPending) ? (
                <Skeleton className="m-5 h-32" />
              ) : !id ? (
                <p className="p-8 text-sm text-muted-foreground">
                  {w(
                    "暂无任务。导入资料后，处理记录会保留在这里。",
                    "No tasks yet. Processing history will appear after importing sources.",
                  )}
                </p>
              ) : (
                <>
                  {type === "recognition" ? (
                    <>
                      {job.data?.stage_runs?.map((stage) => (
                        <TaskRecord
                          key={stage.stage_run_id}
                          title={label(stage.stage)}
                          state={stage.state}
                          time={date(stage.started_at)}
                          progress={`${stage.output_rows ?? 0} ${w("行输出", "output rows")}`}
                        >
                          <dl className="grid grid-cols-2 gap-4 text-xs sm:grid-cols-3">
                            <div>
                              <dt className="text-muted-foreground">
                                {w("执行次数", "Attempt")}
                              </dt>
                              <dd className="mt-1">{stage.attempt}</dd>
                            </div>
                            <div>
                              <dt className="text-muted-foreground">
                                {w("完成时间", "Finished at")}
                              </dt>
                              <dd className="mt-1">
                                {date(stage.finished_at)}
                              </dd>
                            </div>
                            <div>
                              <dt className="text-muted-foreground">
                                {w("来源大小", "Source size")}
                              </dt>
                              <dd className="mt-1">
                                {stage.source_bytes.toLocaleString()} B
                              </dd>
                            </div>
                          </dl>
                          {stage.failure && (
                            <p className="text-destructive">
                              {stage.failure.message} · {stage.failure.code}
                            </p>
                          )}
                        </TaskRecord>
                      ))}
                      {!job.data?.stage_runs?.length && (
                        <p className="p-8 text-sm text-muted-foreground">
                          {w(
                            "本批次暂无识别阶段记录。",
                            "No recognition stages for this batch yet.",
                          )}
                        </p>
                      )}
                    </>
                  ) : (
                    <>
                      {adoption.isPending ? (
                        <Skeleton className="m-5 h-24" />
                      ) : !adoption.data?.pages[0]?.items.length ? (
                        <p className="p-8 text-sm text-muted-foreground">
                          {w(
                            "本批次尚无采用或参考资料处理任务。",
                            "No adoption or reference-material task has been started for this batch.",
                          )}
                        </p>
                      ) : (
                        adoption.data.pages
                          .flatMap((p) => p.items)
                          .map((task) => (
                            <TaskRecord
                              key={task.task_id}
                              title={
                                task.action === "reject"
                                  ? w(
                                      "忽略参考资料",
                                      "Ignore reference material",
                                    )
                                  : w(
                                      "候选确认 → 采用冻结 → 入库",
                                      "Confirm candidates → freeze → commit",
                                    )
                              }
                              state={task.state}
                              time={date(task.created_at)}
                              progress={
                                task.action === "reject"
                                  ? `${w("已忽略", "Ignored")} ${task.processed - task.skipped} / ${task.total}`
                                  : `${w("已入库", "Committed")} ${task.committed} / ${task.total}`
                              }
                            >
                              <dl className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                                {(task.action === "reject"
                                  ? [
                                      [
                                        w("已处理", "Processed"),
                                        task.processed,
                                      ],
                                      [
                                        w("已忽略", "Ignored"),
                                        task.processed - task.skipped,
                                      ],
                                      [
                                        w("跳过或保留", "Skipped / retained"),
                                        task.skipped,
                                      ],
                                      [
                                        w("选择范围", "Selected records"),
                                        task.total,
                                      ],
                                    ]
                                  : [
                                      [w("已整理", "Prepared"), task.prepared],
                                      [w("已采用", "Adopted"), task.accepted],
                                      [
                                        w("已入库", "Committed"),
                                        task.committed,
                                      ],
                                      [
                                        w("跳过或保留", "Skipped / retained"),
                                        task.skipped,
                                      ],
                                    ]
                                ).map(([name, value]) => (
                                  <div key={name}>
                                    <dt className="text-xs text-muted-foreground">
                                      {name}
                                    </dt>
                                    <dd className="mt-1 font-medium tabular-nums">
                                      {value}
                                    </dd>
                                  </div>
                                ))}
                              </dl>
                              {task.error_code && (
                                <p className="text-destructive">
                                  {task.error_code}
                                </p>
                              )}
                              <p className="break-all text-xs text-muted-foreground">
                                {w("任务编号", "Task ID")}: {task.task_id}
                              </p>
                            </TaskRecord>
                          ))
                      )}
                      {adoption.hasNextPage && (
                        <Button
                          variant="ghost"
                          className="m-3"
                          disabled={adoption.isFetchingNextPage}
                          onClick={() => void adoption.fetchNextPage()}
                        >
                          {w("加载更多记录", "More records")}
                        </Button>
                      )}
                    </>
                  )}
                  <details className="border-t">
                    <summary className="cursor-pointer px-5 py-4 text-xs font-medium text-muted-foreground">
                      {type === "adoption"
                        ? w("入库执行分组", "Commit execution groups")
                        : w("识别处理分组", "Recognition processing groups")}
                    </summary>
                    {relevantChunks.map((chunk) => (
                      <TaskRecord
                        key={chunk.chunk_id}
                        title={label(chunk.stage)}
                        state={
                          chunk.stage === "commit"
                            ? chunk.commit_state || chunk.state
                            : chunk.state
                        }
                        time={`${w("执行次数", "Attempt")}: ${chunk.attempt}`}
                        progress={`${chunk.row_count ?? "—"} ${w("条记录", "records")}`}
                      >
                        {(chunk.commit_failure || chunk.failure) && (
                          <p className="text-destructive">
                            {(chunk.commit_failure || chunk.failure)?.message} ·{" "}
                            {(chunk.commit_failure || chunk.failure)?.code}
                          </p>
                        )}
                        <p className="break-all text-xs text-muted-foreground">
                          {w("分组编号", "Group ID")}: {chunk.chunk_id}
                        </p>
                      </TaskRecord>
                    ))}
                    {!relevantChunks.length && (
                      <p className="px-5 pb-4 text-xs text-muted-foreground">
                        {chunks.isPending
                          ? w("正在读取分组…", "Loading groups…")
                          : w(
                              "当前已加载记录中没有此类分组。",
                              "No groups of this type in loaded records.",
                            )}
                      </p>
                    )}
                    {chunks.hasNextPage && (
                      <Button
                        variant="ghost"
                        className="m-3"
                        disabled={chunks.isFetchingNextPage}
                        onClick={() => void chunks.fetchNextPage()}
                      >
                        {w("加载更多分组", "More groups")}
                      </Button>
                    )}
                  </details>
                  <div className="border-t px-5 py-3 text-xs">
                    <Link
                      className="text-muted-foreground hover:text-primary"
                      to={`/kickoff/results/${id}`}
                    >
                      {w(
                        "查看本批次识别结果",
                        "View this batch's recognition results",
                      )}{" "}
                      →
                    </Link>
                  </div>
                </>
              )}
            </section>
          )}
        </TabsContent>
      </Tabs>
    </KickoffLayout>
  );
}
