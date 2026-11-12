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
import { useTaskLabels } from "./TaskRecord";
export const activeAdoption = (state: string) =>
  ["preparing", "ready", "running", "frozen", "committing"].includes(state);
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
  const lastAdoption = rows.find(
    (row) => row.action !== "match_models" && row.action !== "reject",
  );
  const adoptionTask = task?.action === "match_models" ? undefined : task;
  const modelTask =
    task?.action === "match_models"
      ? task
      : !task && last?.action === "match_models"
        ? last
        : undefined;
  const { label: taskLabel } = useTaskLabels();
  const updated = useRef("");
  const signature = rows.map((t) => t.task_id + ":" + t.state).join(",");
  useEffect(() => {
    if (updated.current !== signature) {
      updated.current = signature;
      void cache.invalidateQueries({ queryKey });
    }
  }, [signature, cache, queryKey]);
  const command = useMutation({
    mutationFn: async (
      action: "prepare" | "accept" | "cancel" | "commit" | "confirm_inferences",
    ) => {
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
              "Idempotency-Key":
                action === "commit"
                  ? crypto.randomUUID()
                  : task!.task_id + ":" + action,
            },
          },
          body: {
            action,
            reason:
              action === "confirm_inferences"
                ? "Explicitly confirm the displayed naming-derived field proposals for the selected cohort"
                : action === "cancel"
                  ? "Cancel pending adoption selection"
                  : action === "commit"
                    ? "Commit the explicitly frozen candidate batch to CMDB"
                    : "Freeze the confirmed candidate results, matches and source evidence",
          },
        }),
      );
    },
    onSettled: () => {
      void tasks.refetch();
    },
  });
  const allowed = scope.data?.permissions.includes("kickoff.review.approve");
  const canCommit =
    allowed && scope.data?.permissions.includes("cmdb.assets.update");
  const step = adoptionTask
    ? adoptionTask.state === "preparing"
      ? 0
      : ["ready", "running"].includes(adoptionTask.state)
        ? 1
        : 2
    : lastAdoption?.state === "succeeded"
      ? 3
      : 0;
  return (
    <div className="space-y-3" aria-label={w("采用操作", "Adoption action")}>
      <ol className="grid gap-2 border-b pb-4 text-xs">
        {[
          w("候选确认与匹配", "Confirm & match"),
          w("采用冻结", "Freeze adoption"),
          w("写入 CMDB", "Commit to CMDB"),
        ].map((name, i) => (
          <li
            key={name}
            aria-current={i === step ? "step" : undefined}
            className={
              i === step
                ? "flex items-center gap-2 font-medium text-foreground"
                : "flex items-center gap-2 text-muted-foreground"
            }
          >
            <span className="flex size-6 shrink-0 items-center justify-center rounded-full border bg-muted/30 text-xs">
              {i < step ? "✓" : i + 1}
            </span>
            {name}
          </li>
        ))}
      </ol>
      <div className="flex flex-wrap items-center gap-3">
        {!task && (
          <Button
            disabled={!allowed || command.isPending || tasks.isPending}
            onClick={() => command.mutate("prepare")}
          >
            {command.isPending && <Loader2 className="size-4 animate-spin" />}
            {label || w("确认候选并匹配", "Confirm candidates & match")}
          </Button>
        )}
        {task &&
          ["preparing", "running", "committing"].includes(task.state) && (
            <span role="status" className="flex items-center gap-2 text-sm">
              <Loader2 className="size-4 animate-spin" />
              {task.action === "match_models"
                ? `${w("正在匹配设备型号", "Matching device models")} ${task.prepared}/${task.total}`
                : task.state === "preparing"
                  ? `${w("正在整理所选资料", "Preparing selection")} ${task.prepared}/${task.total}`
                  : task.state === "committing"
                    ? w("正在写入 CMDB…", "Committing to CMDB…")
                    : `${task.action === "reject" ? w("正在忽略参考信息", "Ignoring reference records") : task.action === "confirm_inferences" ? w("正在确认推断", "Confirming inferred fields") : w("正在冻结", "Freezing")} ${task.processed}/${task.total}`}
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
            {!!task.inference_count && (
              <div className="w-full space-y-3 rounded-lg border border-warning/30 bg-warning/5 p-3">
                <p className="text-sm font-medium">
                  {w(
                    "名称推断 · 需要批量确认",
                    "Name-derived fields · batch confirmation required",
                  )}{" "}
                  · {task.inference_count}
                </p>
                <p className="text-xs text-muted-foreground">
                  {w(
                    "以下位置来自设备命名规律，尚未作为事实入库。确认仅采用这些推断，不会自动冻结或提交 CMDB；原有明确字段保持优先。",
                    "These positions are inferred from naming patterns and are not committed facts. Confirmation accepts the inferred values without freezing or committing to CMDB. Explicit source fields take precedence.",
                  )}
                </p>
                {task.samples
                  .filter((sample) => sample.inferences?.length)
                  .slice(0, 3)
                  .map((sample) => (
                    <div
                      key={sample.candidate_id}
                      className="space-y-1 text-xs"
                    >
                      <p className="break-all font-medium">
                        {sample.display_name}
                      </p>
                      {sample.inferences?.map((inference, i) => (
                        <p key={i} className="text-muted-foreground">
                          {inference.field_path === "rack_name"
                            ? w("机柜", "Rack")
                            : inference.field_path === "u_start"
                              ? w("起始 U 位", "Start U")
                              : w("高度 U", "Height U")}
                          : {String(inference.value)} · {inference.description}
                        </p>
                      ))}
                    </div>
                  ))}
                <Button
                  variant="outline"
                  disabled={!allowed || command.isPending}
                  onClick={() => command.mutate("confirm_inferences")}
                >
                  {w("批量确认这些推断", "Confirm inferred values in batch")}
                </Button>
              </div>
            )}
            <Button
              disabled={!allowed || !task.ready || command.isPending}
              onClick={() => command.mutate("accept")}
            >
              {w("确认采用", "Confirm adoption")}
            </Button>
          </>
        )}
        {task?.state === "frozen" && (
          <>
            <span className="text-sm">
              {w("已冻结", "Frozen")} {task.accepted} ·{" "}
              {w("待入库", "Pending commit")} {task.accepted - task.committed}
            </span>
            <Button
              disabled={
                !canCommit ||
                command.isPending ||
                task.accepted <= task.committed
              }
              onClick={() => command.mutate("commit")}
            >
              {w("入库 CMDB", "Commit to CMDB")}
            </Button>
          </>
        )}
        {allowed &&
          task &&
          task.action !== "match_models" &&
          ["preparing", "ready", "frozen"].includes(task.state) && (
            <Button
              variant="ghost"
              size="sm"
              disabled={command.isPending}
              onClick={() => command.mutate("cancel")}
            >
              {task?.state === "frozen"
                ? w("取消待入库批次", "Cancel frozen batch")
                : w("取消本次选择", "Cancel selection")}
            </Button>
          )}
        <Button variant="link" size="sm" asChild>
          <Link
            to={`/kickoff/tasks?type=${modelTask ? "model_matching" : "adoption"}&import=${importId}`}
          >
            {w("查看任务记录", "Task history")}
          </Link>
        </Button>
      </div>
      {modelTask && (
        <div className="space-y-2 text-xs" role="status">
          <p className="font-medium">
            {w("型号匹配", "Model matching")} · {taskLabel(modelTask.state)}
          </p>
          <p className="tabular-nums">
            {w("已处理", "Processed")} {modelTask.prepared}/{modelTask.total} ·{" "}
            {w("已匹配", "Matched")} {modelTask.model_matched} ·{" "}
            {w("未匹配", "Unmatched")} {modelTask.model_unmatched} ·{" "}
            {w("跳过", "Skipped")} {modelTask.skipped}
          </p>
          <p className="text-muted-foreground">
            {w(
              "此任务只匹配型号，不冻结采用范围，也不将设备、端口或关系入库。",
              "This task matches models without freezing adoption or committing devices, ports or relationships.",
            )}
          </p>
          {modelTask.error_code && (
            <p className="break-all font-mono text-destructive">
              {modelTask.error_code}
            </p>
          )}
        </div>
      )}
      {task?.state === "ready" && (
        <p className="text-xs text-muted-foreground">
          {w(
            "已匹配的型号配置自动复用；未匹配型号可后补。本步只冻结采用结果，下一步再写入 CMDB。真实异常与未就绪关系保留。",
            "Matched model configurations are reused. Missing models remain optional. This step freezes results; CMDB is written only in the next step.",
          )}
        </p>
      )}
      {task?.state === "frozen" && (
        <p className="text-xs text-muted-foreground">
          {w(
            task.committed > 0
              ? "批次已部分入库，剩余冻结记录可继续提交。"
              : "结果、匹配信息和来源证据已冻结，尚未写入 CMDB。",
            "Results, matches and source evidence are frozen; this batch has not yet been committed.",
          )}{" "}
          {task.frozen_at ? new Date(task.frozen_at).toLocaleString() : ""}
        </p>
      )}
      {!task &&
        last?.state === "succeeded" &&
        last.action !== "match_models" && (
          <p role="status" className="text-xs text-muted-foreground">
            {last.action === "reject" ? (
              <>
                {w("已忽略参考信息", "Reference records ignored")}{" "}
                {last.processed - last.skipped} · {w("保留待处理", "Retained")}{" "}
                {last.skipped}
              </>
            ) : (
              <>
                {w("上次操作：已确认", "Last action: approved")} {last.accepted}{" "}
                · {w("已入库", "Committed")} {last.committed} ·{" "}
                {w("保留待处理", "Retained")} {last.total - last.committed}
              </>
            )}
          </p>
        )}
      <ErrorNotice error={command.error || tasks.error} />
    </div>
  );
}
