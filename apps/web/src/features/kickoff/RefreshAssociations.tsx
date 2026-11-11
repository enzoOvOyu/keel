import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Loader2, RefreshCw } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { ErrorNotice } from "../admin/common";

type Request = components["schemas"]["KickoffReconcileRequest"];
export function RefreshAssociations({
  job,
  queryKey,
  allowed,
}: {
  job: components["schemas"]["KickoffImport"];
  queryKey: unknown[];
  allowed: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const cache = useQueryClient();
  const pending = useRef<{ body: Request; key: string } | undefined>(undefined);
  const [progress, setProgress] = useState({ processed: 0, ready: 0 });
  const refresh = useMutation({
    mutationFn: async () => {
      if (job.review_revision == null)
        throw new Error(
          w(
            "请刷新任务以获取当前审核版本",
            "Refresh the task to load the current review revision",
          ),
        );
      if (!pending.current) {
        pending.current = {
          body: { expected_review_revision: job.review_revision },
          key: crypto.randomUUID(),
        };
        setProgress({ processed: 0, ready: 0 });
      }
      while (pending.current) {
        const command: { body: Request; key: string } = pending.current;
        const out: components["schemas"]["KickoffReconcileResult"] = unwrap(
          await api.POST("/kickoff/imports/{importId}/reconcile", {
            params: {
              path: { importId: job.import_id },
              header: { ...csrfHeaders(), "Idempotency-Key": command.key },
            },
            body: command.body,
          }),
        );
        setProgress((p) => ({
          processed: p.processed + out.processed,
          ready: p.ready + out.ready,
        }));
        pending.current = out.next_cursor
          ? {
              body: {
                expected_review_revision: out.review_revision,
                cursor: out.next_cursor,
              },
              key: crypto.randomUUID(),
            }
          : undefined;
      }
    },
    onSettled: () => {
      void cache.invalidateQueries({ queryKey });
    },
  });
  if (
    !allowed ||
    !["awaiting_review", "partially_committed"].includes(job.state)
  )
    return null;
  return (
    <div className="space-y-2 rounded-lg border bg-card p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <p className="text-sm font-medium">
            {w("型号、设备或端口已补齐？", "Updated models, devices or ports?")}
          </p>
          <p className="mt-1 text-xs text-muted-foreground">
            {w(
              "用已有识别结果刷新关联，不重新解析文件或调用 AI。不会自动批准入库。",
              "Refresh associations from existing results, without parsing files or calling AI. No automatic approval.",
            )}
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          disabled={refresh.isPending}
          onClick={() => refresh.mutate()}
        >
          {refresh.isPending ? (
            <Loader2 className="animate-spin" />
          ) : (
            <RefreshCw />
          )}
          {refresh.isPending
            ? w("正在刷新关联", "Refreshing associations")
            : refresh.isError
              ? w("继续未完成的刷新", "Resume refresh")
              : w("刷新工程关联", "Refresh associations")}
        </Button>
      </div>
      {(refresh.isPending || refresh.isSuccess || refresh.isError) && (
        <p role="status" className="text-xs text-muted-foreground">
          {refresh.isSuccess
            ? w("刷新完成", "Refresh complete")
            : w("本次已处理", "Processed so far")}{" "}
          · {progress.processed.toLocaleString()} {w("条，", "records; ")}
          {progress.ready.toLocaleString()}{" "}
          {w("条可进入批量审阅", "prepared for batch review")}
        </p>
      )}
      <ErrorNotice error={refresh.error} />
      {refresh.isError && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() => {
            pending.current = undefined;
            refresh.reset();
            setProgress({ processed: 0, ready: 0 });
          }}
        >
          {w(
            "其他操作已改变结果？从当前版本重新开始",
            "Results changed elsewhere? Restart from the current revision",
          )}
        </Button>
      )}
    </div>
  );
}
