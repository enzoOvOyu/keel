import "./room-drawing-i18n";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { TaskRecord, useTaskLabels } from "./TaskRecord";
import { planningHeaders } from "./interactive-api";

export function RoomDrawingTasks({ onOpen }: { onOpen: (id: string) => void }) {
  const scope = useEngineering().data;
  const { t } = useTranslation();
  const { date } = useTaskLabels();
  const tasks = useInfiniteQuery({
    queryKey: [
      "interactive",
      "drawing-tasks",
      scope?.project_id,
      scope?.deployment_id,
    ],
    enabled: !!scope?.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/kickoff/interactive/resources/drawings", {
          signal,
          params: {
            header: planningHeaders(),
            query: { cursor: pageParam, limit: 20 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
    refetchInterval: (q) =>
      q.state.data?.pages.some((p) =>
        p.items.some(
          (task) => task.status === "queued" || task.status === "running",
        ),
      )
        ? 2000
        : false,
  });
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <ErrorNotice error={tasks.error} retry={() => void tasks.refetch()} />
      {tasks.isPending ? (
        <Skeleton className="m-5 h-20" />
      ) : tasks.data?.pages[0]?.items.length === 0 ? (
        <p className="px-5 py-8 text-sm text-muted-foreground">
          {t("roomDrawing.noTasks")}
        </p>
      ) : (
        tasks.data?.pages
          .flatMap((p) => p.items)
          .map((task) => (
            <TaskRecord
              key={task.drawing_id}
              title={task.filename}
              state={task.status}
              time={date(task.created_at)}
              progress={
                task.total_pages
                  ? t("roomDrawing.progress", {
                      done: task.processed_pages || 0,
                      total: task.total_pages,
                    })
                  : undefined
              }
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-xs text-muted-foreground">
                  {t("roomDrawing.updated", { time: date(task.updated_at) })}
                </span>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => onOpen(task.drawing_id)}
                >
                  {t("roomDrawing.openTask")}
                </Button>
              </div>
              {task.status === "failed" && (
                <p className="text-xs text-destructive">
                  {t("roomDrawing.failed")}
                </p>
              )}
            </TaskRecord>
          ))
      )}
      {tasks.hasNextPage && (
        <div className="border-t p-3">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={tasks.isFetchingNextPage}
            onClick={() => void tasks.fetchNextPage()}
          >
            {t("roomDrawing.more")}
          </Button>
        </div>
      )}
    </section>
  );
}
