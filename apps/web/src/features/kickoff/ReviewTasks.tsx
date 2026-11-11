import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Check, Loader2 } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
type Task = components["schemas"]["KickoffReviewTask"];
export function ReviewTasks({
  importId,
  queryKey,
}: {
  importId: string;
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const cache = useQueryClient(),
    scope = useEngineering();
  const [preview, setPreview] = useState<string>();
  const updated = useRef("");
  const tasks = useQuery({
    queryKey: ["kickoff-review-tasks", importId],
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/review-tasks", {
          params: { path: { importId }, query: { limit: 20 } },
        }),
      ),
    refetchInterval: (q) =>
      q.state.data?.items.some((t) =>
        ["preparing", "running"].includes(t.state),
      )
        ? 2000
        : false,
  });
  const rows = tasks.data?.items || [];
  const selected = rows.find((t) => t.task_id === preview);
  const signature = rows
    .filter((t) => ["ready", "succeeded", "failed"].includes(t.state))
    .map((t) => t.task_id + ":" + t.state)
    .join(",");
  useEffect(() => {
    if (signature && updated.current !== signature) {
      updated.current = signature;
      void cache.invalidateQueries({ queryKey });
    }
  }, [signature, cache, queryKey]);
  const run = useMutation({
    mutationFn: async (t: Task) =>
      unwrap(
        await api.POST("/kickoff/review-tasks/{taskId}/run", {
          params: {
            path: { taskId: t.task_id },
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": `${t.task_id}:accept`,
            },
          },
          body: {
            action: "accept",
            reason: w(
              "采用已识别工程资料，自动复用匹配的型号配置；未匹配型号保留待补充。",
              "Adopt recognized engineering data and available model configurations; unmatched models remain optional enrichment.",
            ),
          },
        }),
      ),
    onSuccess: () => {
      setPreview(undefined);
      void tasks.refetch();
    },
  });
  if (!rows.length && !tasks.error) return null;
  const state = (t: Task) =>
    ({
      preparing: w("后台整理中", "Preparing"),
      ready: w("可以采用", "Ready to adopt"),
      running: w("后台采用中", "Adopting"),
      succeeded: w("任务已完成", "Completed"),
      failed: w("任务未完成", "Failed"),
    })[t.state];
  return (
    <section
      id="kickoff-review-tasks"
      className="mb-5 rounded-xl border bg-card p-4 space-y-3"
      aria-label={w("后台采用任务", "Background adoption tasks")}
    >
      <div className="flex flex-wrap justify-between gap-2">
        <h3 className="font-semibold text-sm">
          {w("后台采用任务", "Background adoption tasks")}
        </h3>
        <p className="text-xs text-muted-foreground">
          {w(
            "切换页面或关闭浏览器不会中断，任务和进度自动保存。",
            "Tasks and progress persist after navigating away or closing the browser.",
          )}
        </p>
      </div>
      <ErrorNotice error={tasks.error} />
      {rows.map((t) => (
        <div
          key={t.task_id}
          className="flex flex-wrap items-center gap-3 border-t pt-3 text-sm"
        >
          {["preparing", "running"].includes(t.state) ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <Check className="size-4 text-muted-foreground" />
          )}
          <div className="mr-auto space-y-1">
            <p>
              {state(t)} · {t.total} {w("条记录", "records")}
            </p>
            <p className="text-xs text-muted-foreground">
              {t.state === "preparing"
                ? `${w("已整理", "Prepared")} ${t.prepared}/${t.total}`
                : t.state === "running"
                  ? `${w("已处理", "Processed")} ${t.processed}/${t.total}`
                  : t.state === "succeeded"
                    ? `${w("已采用", "Adopted")} ${t.accepted} · ${w("其余记录保留", "Others retained")} ${t.total - t.accepted}`
                    : `${w("可采用", "Ready")} ${t.ready} · ${w("已复用型号配置", "Model enriched")} ${t.model_matched} · ${w("型号可后补", "Optional model enrichment")} ${t.model_unmatched}`}
            </p>
          </div>
          {t.state === "ready" && (
            <Button
              size="sm"
              disabled={
                !scope.data?.permissions.includes("kickoff.review.approve")
              }
              onClick={() => {
                run.reset();
                setPreview(t.task_id);
              }}
            >
              {w("预览并采用", "Preview & adopt")}
            </Button>
          )}
          {t.state === "failed" && (
            <span className="text-destructive">{t.error_code}</span>
          )}
        </div>
      ))}
      <Dialog
        open={!!selected}
        onOpenChange={(v) => {
          if (!v && !run.isPending) setPreview(undefined);
        }}
      >
        <DialogContent className="max-h-[90vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>
              {w("采用工程资料", "Adopt engineering data")}
            </DialogTitle>
            <DialogDescription>
              {w(
                "自动复用已匹配的型号规格与预期结构。没有匹配型号的设备照常采用，后续按需补充。",
                "Matched specifications and expected structures are reused automatically. Unmatched models do not block device adoption.",
              )}
            </DialogDescription>
          </DialogHeader>
          {selected && (
            <>
              <div className="flex flex-wrap gap-2">
                <Badge variant="secondary">
                  {w("可采用", "Ready")} {selected.ready}
                </Badge>
                <Badge variant="outline">
                  {w("已复用配置", "Enriched")} {selected.model_matched}
                </Badge>
                <Badge variant="outline">
                  {w("型号可后补", "Models optional")}{" "}
                  {selected.model_unmatched}
                </Badge>
              </div>
              {selected.total - selected.ready > 0 && (
                <p className="text-sm text-muted-foreground">
                  {selected.total - selected.ready}{" "}
                  {w(
                    "条关系依赖、参考资料或实际异常保留，不影响其余记录采用。",
                    "relationship dependencies, references or exceptions remain retained without blocking ready records.",
                  )}
                </p>
              )}
              <div className="max-h-48 overflow-y-auto divide-y rounded-lg border px-3">
                {selected.samples.map((c) => (
                  <div key={c.candidate_id} className="py-2 text-sm">
                    {c.display_name}
                  </div>
                ))}
              </div>
              <ErrorNotice error={run.error} />
              <DialogFooter>
                <Button
                  variant="outline"
                  disabled={run.isPending}
                  onClick={() => setPreview(undefined)}
                >
                  {w("返回", "Back")}
                </Button>
                <Button
                  disabled={run.isPending || !selected.ready}
                  onClick={() => run.mutate(selected)}
                >
                  {run.isPending && <Loader2 className="size-4 animate-spin" />}
                  {w("采用并继续", "Adopt & continue")} · {selected.ready}
                </Button>
              </DialogFooter>
            </>
          )}
        </DialogContent>
      </Dialog>
    </section>
  );
}
