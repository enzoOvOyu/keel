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
export function useAdoption(importId: string, enabled = true) {
  return useQuery({
    queryKey: ["kickoff-review-tasks", importId],
    enabled,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/review-tasks", {
          params: { path: { importId }, query: { limit: 20 } },
        }),
      ),
    refetchInterval: 2000,
  });
}

export function reviewLockMessage(
  state: string,
  w: (zh: string, en: string) => string,
) {
  if (state === "frozen")
    return w(
      "本次采用已冻结。完成入库或取消剩余批次后，可继续修改。",
      "This selection is frozen. Finish committing or cancel the remaining batch to make changes.",
    );
  if (state === "ready" || state === "preparing")
    return w(
      "先完成当前采用操作，或取消本次选择后再修改。",
      "Finish the current adoption or cancel the selection before making changes.",
    );
  return w(
    "当前任务完成后可继续修改。",
    "Changes are available once the current task finishes.",
  );
}

export function ReviewTasks({
  importId,
  queryKey,
  input,
  label,
  scopeLabel,
  job,
  tasks,
}: {
  importId: string;
  queryKey: unknown[];
  input?: components["schemas"]["KickoffReviewTaskCreate"];
  label?: string;
  scopeLabel?: string;
  job: components["schemas"]["KickoffImport"];
  tasks: ReturnType<typeof useAdoption>;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const cache = useQueryClient(),
    scope = useEngineering();
  const rows = tasks.data?.items || [],
    task = rows.find((t) => activeAdoption(t.state)),
    last = rows[0];
  const adoptionTask = task?.action === "match_models" ? undefined : task;
  const remaining = task ? Math.max(0, task.accepted - task.committed) : 0;
  const showCommitHistory =
    task?.action !== "match_models" &&
    (task?.state === "frozen" || job.state === "partially_committed");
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
  const canPrepare =
    allowed &&
    ["awaiting_review", "partially_committed", "failed", "cancelled"].includes(
      job.state,
    );
  const canCommit =
    allowed && scope.data?.permissions.includes("cmdb.assets.update");
  const step = adoptionTask
    ? adoptionTask.state === "preparing"
      ? 0
      : ["ready", "running"].includes(adoptionTask.state)
        ? 1
        : 2
    : job.state === "completed"
      ? 3
      : 0;
  return (
    <section
      className="space-y-3"
      aria-label={w("采用与入库", "Adoption and commit")}
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-col items-start gap-2">
          <ol className="flex flex-wrap items-center gap-5 text-xs">
            {[
              w("确认候选", "Confirm candidates"),
              w("确认采用", "Confirm adoption"),
              w("入库 CMDB", "Commit to CMDB"),
            ].map((name, i) => (
              <li
                key={name}
                aria-current={i === step ? "step" : undefined}
                className={
                  i === step
                    ? "flex items-center gap-2 font-semibold text-primary"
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
          {(!task && canPrepare && scopeLabel) ||
          task?.state === "committing" ? (
            <p className="text-xs text-muted-foreground">
              {task?.state === "committing"
                ? w(
                    `本次已入库 ${task.committed.toLocaleString()} / ${task.accepted.toLocaleString()} 条`,
                    `${task.committed.toLocaleString()} of ${task.accepted.toLocaleString()} committed in this run`,
                  )
                : scopeLabel}
            </p>
          ) : null}
        </div>
        <div className="flex flex-wrap items-center gap-3">
          {!task && canPrepare && (
            <Button
              disabled={!canPrepare || command.isPending || tasks.isPending}
              onClick={() => command.mutate("prepare")}
            >
              {(command.isPending || tasks.isPending) && (
                <Loader2 className="size-4 animate-spin" />
              )}
              {tasks.isPending
                ? w("读取采用状态…", "Loading adoption status…")
                : label || w("确认候选并匹配", "Confirm candidates & match")}
            </Button>
          )}
          {task &&
            ["preparing", "running", "committing"].includes(task.state) && (
              <span role="status" className="flex items-center gap-2 text-sm">
                <Loader2 className="size-4 animate-spin" />
                {task.worker_queued
                  ? task.state === "committing"
                    ? w("CMDB 入库排队中…", "Queued for CMDB commit…")
                    : w("排队中…", "Queued…")
                  : task.action === "match_models"
                    ? `${w("正在匹配设备型号", "Matching device models")} ${task.prepared}/${task.total}`
                    : task.state === "preparing"
                      ? `${w("正在整理所选资料", "Preparing selection")} ${task.prepared}/${task.total}`
                      : task.state === "committing"
                        ? w("正在写入 CMDB…", "Committing to CMDB…")
                        : `${task.action === "reject" ? w("正在忽略参考信息", "Ignoring reference records") : task.action === "confirm_inferences" ? w("正在确认推断", "Confirming inferred fields") : w("正在冻结", "Freezing")} ${task.processed}/${task.total}`}
              </span>
            )}
          {task?.state === "ready" && (
            <>
              <span className="text-sm tabular-nums">
                {w(
                  `${task.ready.toLocaleString()} / ${task.total.toLocaleString()} 条可采用`,
                  `${task.ready.toLocaleString()} of ${task.total.toLocaleString()} records ready`,
                )}
              </span>
              {task.samples.some(
                (sample) => sample.entity_type === "device",
              ) && (
                <p className="w-full break-words text-xs text-muted-foreground">
                  {w(
                    "本次确认包含的设备示例",
                    "Devices included in this confirmation",
                  )}
                  {" · "}
                  {task.samples
                    .filter((sample) => sample.entity_type === "device")
                    .slice(0, 4)
                    .map((sample) => sample.display_name)
                    .join(" · ")}
                </p>
              )}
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
                            : {String(inference.value)} ·{" "}
                            {inference.description}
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
              <span className="text-sm tabular-nums">
                {task.committed > 0 && (
                  <>
                    {w(
                      `本次已入库 ${task.committed.toLocaleString()} 条`,
                      `${task.committed.toLocaleString()} committed this run`,
                    )}{" "}
                    ·{" "}
                  </>
                )}
                {w(
                  `${remaining.toLocaleString()} 条待入库`,
                  `${remaining.toLocaleString()} awaiting commit`,
                )}
              </span>
              <Button
                disabled={!canCommit || command.isPending || !remaining}
                onClick={() => command.mutate("commit")}
              >
                {task.committed > 0 || task.error_code
                  ? w("继续入库", "Resume commit")
                  : w("入库 CMDB", "Commit to CMDB")}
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
                  ? w("取消剩余批次", "Cancel remaining batch")
                  : w("取消本次选择", "Cancel selection")}
              </Button>
            )}
          <Button variant="link" size="sm" asChild>
            <Link
              to={`/kickoff/tasks?type=${modelTask && !showCommitHistory ? "model_matching" : "adoption"}&import=${importId}${showCommitHistory ? "&groups=commit" : ""}`}
            >
              {showCommitHistory
                ? w("查看入库记录", "View commit history")
                : w("查看任务记录", "Task history")}
            </Link>
          </Button>
        </div>
      </div>
      {modelTask && activeAdoption(modelTask.state) && (
        <p role="status" className="text-xs text-muted-foreground">
          {w("型号匹配", "Model matching")} ·{" "}
          {taskLabel(modelTask.worker_queued ? "queued" : modelTask.state)} ·{" "}
          {w("已匹配", "Matched")} {modelTask.model_matched} / {modelTask.total}
          {modelTask.error_code && (
            <span className="ml-2 text-destructive">
              {modelTask.error_code}
            </span>
          )}
        </p>
      )}
      {!task &&
        !scope.isPending &&
        (!canPrepare || job.counts.committed > 0) && (
          <p className="text-xs text-muted-foreground">
            {job.counts.committed > 0
              ? w(
                  `本批资料已入库 ${job.counts.committed.toLocaleString()} 条。`,
                  `${job.counts.committed.toLocaleString()} records committed from this import.`,
                )
              : !allowed
                ? w(
                    "当前账号没有候选审阅权限。",
                    "Your account does not have review permission.",
                  )
                : job.state === "completed"
                  ? w("本批资料已完成入库。", "This import has been committed.")
                  : w(
                      "资料处理结束后可确认候选。",
                      "Confirm candidates after source processing completes.",
                    )}
          </p>
        )}
      {task?.state === "ready" && !task.ready && (
        <p className="text-xs text-warning">
          {w(
            "本批次暂无可采用记录，请查看需要判断的问题或调整选择范围。",
            "No adoptable records in this batch. Review decisions or change the selection.",
          )}
        </p>
      )}
      {task?.state === "frozen" && !canCommit && (
        <p className="text-xs text-muted-foreground">
          {w(
            "当前账号没有 CMDB 入库权限。",
            "Your account does not have CMDB write permission.",
          )}
        </p>
      )}
      {task?.state === "ready" && task.ready > 0 && (
        <p className="text-xs text-muted-foreground">
          {w(
            "确认采用后会冻结所选结果。下一步再写入 CMDB。",
            "Adoption freezes the selection. Commit it to CMDB in the next step.",
          )}
        </p>
      )}
      {task?.state === "frozen" && task.committed > 0 && remaining > 0 && (
        <p className="text-xs text-muted-foreground">
          {w(
            "取消剩余批次后可继续修改。已写入的记录会保留。",
            "Cancel the remaining batch to make changes. Committed records are retained.",
          )}
        </p>
      )}
      {!task && last?.state === "succeeded" && last.action === "reject" && (
        <p role="status" className="text-xs text-muted-foreground">
          {w("已忽略参考信息", "Reference records ignored")}{" "}
          {last.processed - last.skipped} · {w("保留待处理", "Retained")}{" "}
          {last.skipped}
        </p>
      )}
      <ErrorNotice error={command.error || tasks.error} />
    </section>
  );
}
