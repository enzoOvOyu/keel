import { useEffect, useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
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
import { activeAdoption, useAdoption } from "./ReviewTasks";

export function ReferenceCleanup({
  importId,
  groupId,
  count,
}: {
  importId: string;
  groupId?: string;
  count: number;
}) {
  const [open, setOpen] = useState(false);
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering(),
    tasks = useAdoption(importId),
    cache = useQueryClient();
  const cleanup = tasks.data?.items.find((t) => t.action === "reject");
  const signature = cleanup ? `${cleanup.task_id}:${cleanup.state}` : "";
  const previous = useRef("");
  useEffect(() => {
    if (signature && previous.current !== signature) {
      previous.current = signature;
      void cache.invalidateQueries({ queryKey: ["kickoff"] });
    }
  }, [signature, cache]);
  const locked = tasks.data?.items.some((t) => activeAdoption(t.state));
  const can = scope.data?.permissions.includes("kickoff.review.approve");
  const ignore = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/imports/{importId}/review-tasks", {
          params: {
            path: { importId },
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            action: "reject",
            filters: { review_lane: "reference", issue_group_id: groupId },
          },
        }),
      ),
    onSuccess: () => {
      setOpen(false);
      void cache.invalidateQueries({
        queryKey: ["kickoff-review-tasks", importId],
      });
      void cache.invalidateQueries({ queryKey: ["kickoff"] });
    },
  });
  if (!count) return null;
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        disabled={!can || locked || ignore.isPending}
        onClick={() => setOpen(true)}
      >
        {w("忽略这组参考信息", "Ignore these reference records")}
      </Button>
      {cleanup?.state === "running" && (
        <span role="status" className="text-xs text-muted-foreground">
          {w("正在忽略参考信息", "Ignoring reference records")}{" "}
          {cleanup.processed}/{cleanup.total}
        </span>
      )}
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {w("从待处理列表忽略参考信息", "Ignore reference information")}
            </DialogTitle>
            <DialogDescription>
              {w(
                `将忽略此范围内 ${count} 条说明、辅助或汇总记录。这些记录不作为资产或端接入库；原文件、来源证据和操作记录仍保留。已入库信息不受影响，后台任务离开页面后仍会继续。`,
                `Ignore ${count} reference records in this scope. They will not become assets or connections. Source files, evidence and audit history are retained. Existing CMDB facts are unchanged; the background task continues after leaving the page.`,
              )}
            </DialogDescription>
          </DialogHeader>
          <ErrorNotice error={ignore.error} />
          <DialogFooter>
            <Button variant="outline" onClick={() => setOpen(false)}>
              {w("保留", "Keep")}
            </Button>
            <Button
              disabled={ignore.isPending || locked}
              onClick={() => ignore.mutate()}
            >
              {ignore.isPending
                ? w("正在提交…", "Submitting…")
                : w("确认忽略", "Confirm ignore")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
