import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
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
export function PreparationTaskHistory() {
  const tasks = usePreparationTasks();
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const stages: Record<string, string> = zh
    ? {
        scope: "读取项目事实",
        members: "整理消费范围",
        capture: "固定工程版本",
        calculate: "计算补充信息",
        complete: "计算完成",
      }
    : {
        scope: "Read project facts",
        members: "Collect members",
        capture: "Pin revision",
        calculate: "Calculate gaps",
        complete: "Complete",
      };
  return (
    <section className="space-y-3 rounded-xl border bg-card p-5">
      <div className="flex items-center justify-between">
        <h2 className="font-semibold">
          {zh ? "Topology 场景准备" : "Topology preparation"}
        </h2>
        <Button variant="ghost" size="sm" asChild>
          <Link to="/kickoff/scenarios/topology">
            {zh ? "打开工作台" : "Open workspace"}
          </Link>
        </Button>
      </div>
      <ErrorNotice error={tasks.error} />
      {tasks.data?.pages
        .flatMap((p) => p.items)
        .map((t) => (
          <div
            key={t.task_id}
            className="flex flex-wrap items-start justify-between gap-3 border-t py-3 text-sm"
          >
            <div className="space-y-1">
              <p>
                {stages[t.stage] || t.stage}{" "}
                <Badge variant="outline">{t.state}</Badge>
              </p>
              <p className="text-xs text-muted-foreground">
                {new Date(t.created_at).toLocaleString()} · {t.processed}/
                {t.total}
              </p>
              {t.failure && (
                <p className="text-destructive">
                  {t.failure.message} · {t.failure.code}
                </p>
              )}
            </div>
            {t.state === "succeeded" && t.cmdb_revision_id && (
              <Button variant="outline" size="sm" asChild>
                <Link to={`/topology?cmdb_revision=${t.cmdb_revision_id}`}>
                  {zh ? "查看对应拓扑" : "View this topology"}
                </Link>
              </Button>
            )}
          </div>
        ))}
      {tasks.data?.pages[0].items.length === 0 && (
        <p className="text-sm text-muted-foreground">
          {zh
            ? "尚无计算记录。任务提交后会在这里持续更新。"
            : "No calculations yet."}
        </p>
      )}
      {tasks.hasNextPage && (
        <Button
          variant="ghost"
          onClick={() => void tasks.fetchNextPage()}
          disabled={tasks.isFetchingNextPage}
        >
          {zh ? "加载更多" : "Load more"}
        </Button>
      )}
    </section>
  );
}
