import { useInfiniteQuery } from "@tanstack/react-query";
import { TaskRecord, useTaskLabels } from "./TaskRecord";
import { Skeleton } from "@keel/ui/components/skeleton";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";

import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { Link } from "@/routing";
export function usePreparationTasks() {
  const scope = useEngineering();
  return useInfiniteQuery({
    queryKey: [
      "kickoff-preparation-tasks",
      scope.data?.project_id,
      scope.data?.deployment_id,
    ],
    enabled: !!scope.data?.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}/preparation-tasks", {
          params: {
            path: { scenarioKey: "topology" },
            query: {
              project_id: scope.data!.project_id!,
              deployment_id: scope.data?.deployment_id || undefined,
              limit: 20,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
    refetchInterval: 3000,
  });
}
export function PreparationTaskHistory({
  topologyPath = "/kickoff/scenarios/topology",
}: { topologyPath?: string } = {}) {
  const tasks = usePreparationTasks();
  const { w, label, date } = useTaskLabels();
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <div className="border-b px-5 py-4">
        <h2 className="text-sm font-semibold">
          {w("Topology · 补充信息计算", "Topology · gap calculation")}
        </h2>
        <p className="mt-1 text-xs text-muted-foreground">
          {w(
            "记录计算范围、执行结果与固定版本；展开后查看详情。",
            "Execution results and pinned revisions. Expand a record to inspect details.",
          )}
        </p>
      </div>
      <ErrorNotice error={tasks.error} retry={() => void tasks.refetch()} />
      {tasks.isPending ? (
        <Skeleton className="m-5 h-28" />
      ) : tasks.data?.pages[0].items.length === 0 ? (
        <p className="p-8 text-sm text-muted-foreground">
          {w(
            "暂无场景准备任务。提交计算后，进度和结果会保留在这里。",
            "No preparation tasks yet. Submitted calculations and their results will appear here.",
          )}
        </p>
      ) : (
        tasks.data?.pages
          .flatMap((p) => p.items)
          .map((task) => (
            <TaskRecord
              key={task.task_id}
              title={w("Topology 补充信息计算", "Topology gap calculation")}
              state={task.state}
              time={date(task.created_at)}
              progress={`${label(task.stage)} · ${task.processed}/${task.total}`}
            >
              {task.failure && (
                <p className="text-destructive">
                  {task.failure.message} · {task.failure.code}
                </p>
              )}
              <dl className="grid gap-3 text-xs sm:grid-cols-2">
                <div>
                  <dt className="text-muted-foreground">
                    {w("当前阶段", "Current stage")}
                  </dt>
                  <dd className="mt-1">{label(task.stage)}</dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">
                    {w("最后更新", "Last updated")}
                  </dt>
                  <dd className="mt-1">{date(task.updated_at)}</dd>
                </div>
                <div className="sm:col-span-2">
                  <dt className="text-muted-foreground">
                    {w("任务编号", "Task ID")}
                  </dt>
                  <dd className="mt-1 break-all">{task.task_id}</dd>
                </div>
                {task.cmdb_revision_id && (
                  <div className="sm:col-span-2">
                    <dt className="text-muted-foreground">CMDB Revision</dt>
                    <dd className="mt-1 break-all">{task.cmdb_revision_id}</dd>
                  </div>
                )}
              </dl>
              {task.state === "succeeded" && task.cmdb_revision_id && (
                <Link
                  className="inline-block text-xs font-medium text-primary hover:underline"
                  to={`/topology?cmdb_revision=${task.cmdb_revision_id}`}
                >
                  {w("查看此版本拓扑", "View this revision's topology")} →
                </Link>
              )}
            </TaskRecord>
          ))
      )}
      {tasks.hasNextPage && (
        <Button
          variant="ghost"
          className="m-3"
          onClick={() => void tasks.fetchNextPage()}
          disabled={tasks.isFetchingNextPage}
        >
          {w("加载更多", "Load more")}
        </Button>
      )}
      <div className="border-t px-5 py-3 text-xs">
        <Link
          className="text-muted-foreground hover:text-primary"
          to={topologyPath}
        >
          {w("返回拓扑准备", "Back to topology preparation")} →
        </Link>
      </div>
    </section>
  );
}
