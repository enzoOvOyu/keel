import { useEffect, useRef } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Loader2 } from "lucide-react";
import { Link } from "@/routing";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
export const activeAdoption = (state: string) =>
  ["preparing", "ready", "running", "committing"].includes(state);
export function useAdoption(importId: string) {
  return useQuery({
    queryKey: ["kickoff-review-tasks", importId],
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/review-tasks", {
          params: { path: { importId }, query: { limit: 20 } },
        }),
      ),
    refetchInterval: 2000,
  });
}
export function ReviewTasks({
  importId,
  queryKey,
  input,
  label,
}: {
  importId: string;
  queryKey: unknown[];
  input?: components["schemas"]["KickoffReviewTaskCreate"];
  label?: string;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const cache = useQueryClient(),
    scope = useEngineering(),
    tasks = useAdoption(importId);
  const rows = tasks.data?.items || [],
    task = rows.find((t) => activeAdoption(t.state)),
    last = rows[0];
  const updated = useRef("");
  const signature = rows.map((t) => t.task_id + ":" + t.state).join(",");
  useEffect(() => {
    if (updated.current !== signature) {
      updated.current = signature;
      void cache.invalidateQueries({ queryKey });
    }
  }, [signature, cache, queryKey]);
  const command = useMutation({
    mutationFn: async (action: "prepare" | "accept" | "cancel") => {
      if (action === "prepare")
        return unwrap(
          await api.POST("/kickoff/imports/{importId}/review-tasks", {
            params: {
              path: { importId },
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": crypto.randomUUID(),
              },
            },
            body: input || { filters: {} },
          }),
        );
      return unwrap(
        await api.POST("/kickoff/review-tasks/{taskId}/run", {
          params: {
            path: { taskId: task!.task_id },
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": task!.task_id + ":" + action,
            },
          },
          body: {
            action,
            reason:
              action === "cancel"
                ? "Cancel pending adoption selection"
                : "Adopt reviewed engineering candidates and commit eligible groups with source provenance",
          },
        }),
      );
    },
    onSettled: () => {
      void tasks.refetch();
    },
  });
  const allowed =
    scope.data?.permissions.includes("kickoff.review.approve") &&
    scope.data?.permissions.includes("cmdb.assets.update");
  return (
    <div className="space-y-3" aria-label={w("采用操作", "Adoption action")}>
      <div className="flex flex-wrap items-center gap-3">
        {!task && (
          <Button
            disabled={!allowed || command.isPending || tasks.isPending}
            onClick={() => command.mutate("prepare")}
          >
            {command.isPending && <Loader2 className="size-4 animate-spin" />}
            {label || w("预览并采用", "Preview & adopt")}
          </Button>
        )}
        {task && task.state !== "ready" && (
          <span role="status" className="flex items-center gap-2 text-sm">
            <Loader2 className="size-4 animate-spin" />
            {task.state === "preparing"
              ? `${w("正在整理所选资料", "Preparing selection")} ${task.prepared}/${task.total}`
              : task.state === "committing"
                ? w("正在写入 CMDB…", "Committing to CMDB…")
                : `${w("正在采用", "Adopting")} ${task.processed}/${task.total}`}
          </span>
        )}
        {!task && (
          <details className="text-xs text-muted-foreground">
            <summary className="cursor-pointer">
              {w("更多操作", "More actions")}
            </summary>
            <Button
              variant="ghost"
              size="sm"
              disabled={!allowed || command.isPending}
              onClick={() => command.mutate("prepare")}
            >
              {w("重新匹配工程关联", "Rematch engineering associations")}
            </Button>
          </details>
        )}
        {task?.state === "ready" && (
          <>
            <span className="text-sm">
              {w("已选", "Selected")} {task.total} · {w("可采用", "Ready")}{" "}
              {task.ready} · {w("已复用型号", "Model enriched")}{" "}
              {task.model_matched}
            </span>
            <Button
              disabled={!allowed || !task.ready || command.isPending}
              onClick={() => command.mutate("accept")}
            >
              {w("确认采用并入库", "Adopt & commit")}
            </Button>
          </>
        )}
        {task && ["preparing", "ready"].includes(task.state) && (
          <Button
            variant="ghost"
            size="sm"
            disabled={command.isPending}
            onClick={() => command.mutate("cancel")}
          >
            {w("取消本次选择", "Cancel selection")}
          </Button>
        )}
        <Button variant="link" size="sm" asChild>
          <Link to={`/kickoff/tasks?import=${importId}`}>
            {w("查看任务记录", "Task history")}
          </Link>
        </Button>
      </div>
      {task?.state === "ready" && (
        <p className="text-xs text-muted-foreground">
          {w(
            "已匹配的型号配置自动复用；未匹配型号可后补。真实异常与未就绪关系保留，其余数据继续入库。",
            "Matched model configurations are reused. Missing models remain optional; exceptions and unresolved relationships are retained.",
          )}
        </p>
      )}
      {!task && last?.state === "succeeded" && (
        <p role="status" className="text-xs text-muted-foreground">
          {w("上次操作：已确认", "Last action: approved")} {last.accepted} ·{" "}
          {w("已入库", "Committed")} {last.committed} ·{" "}
          {w("保留待处理", "Retained")} {last.total - last.committed}
        </p>
      )}
      <ErrorNotice error={command.error || tasks.error} />
    </div>
  );
}
