import { candidateModelRevisionId } from "./CandidatePreview";
import { activeAdoption, useAdoption } from "./ReviewTasks";
import { useEngineering } from "../project/context";
import { useRef, useState } from "react";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { ErrorNotice } from "../admin/common";
import { ModelConfigurationPicker } from "./ModelConfigurationPicker";
type S = components["schemas"];
export function ModelGroupBinding({
  group,
  close,
}: {
  group: S["KickoffReviewGroup"];
  close: () => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const adoption = useAdoption(group.import_id);
  const locked = adoption.data?.items.some((t) => activeAdoption(t.state));
  const canApply =
    !!scope.data?.permissions.includes("kickoff.review.approve") && !locked;
  const cache = useQueryClient();
  const [model, setModel] = useState("");
  const [reason, setReason] = useState("");
  const [done, setDone] = useState(0);
  const attempt = useRef(crypto.randomUUID());
  const operation = useRef<
    | { items: S["KickoffCandidate"][]; model: string; reason: string }
    | undefined
  >(undefined);
  const records = useQuery({
    queryKey: [
      "kickoff",
      "model-group",
      scope.data?.project_id,
      group.import_id,
      group.group_id,
    ],
    queryFn: async ({ signal }) => {
      const all: S["KickoffCandidate"][] = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/kickoff/imports/{importId}/candidates", {
            signal,
            params: {
              path: { importId: group.import_id },
              query: { issue_group_id: group.group_id, limit: 200, cursor },
            },
          }),
        );
        all.push(...page.items);
        cursor = page.next_cursor || undefined;
      } while (cursor);
      return all;
    },
  });
  const eligible = (records.data || []).filter(
    (c) =>
      !c.committed_at &&
      !candidateModelRevisionId(c) &&
      ["suggested", "needs_input"].includes(c.review_state),
  );
  const first = records.data?.[0];
  const type = String(first?.content.attributes.asset_type || "");
  const name = String(first?.content.attributes.model_name || "");
  const apply = useMutation({
    mutationFn: async () => {
      operation.current ??= { items: eligible, model, reason };
      const {
        items,
        model: selectedModel,
        reason: selectedReason,
      } = operation.current;
      for (let offset = done; offset < items.length; offset += 200) {
        const batch = items.slice(offset, offset + 200);
        const result = unwrap(
          await api.POST("/kickoff/reviews/bulk-resolve-model", {
            params: {
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": attempt.current + ":" + offset,
              },
            },
            body: {
              import_id: group.import_id,
              model_revision_id: selectedModel,
              reason: selectedReason,
              items: batch.map((c) => ({
                candidate_id: c.candidate_id,
                expected_revision: c.revision,
              })),
            },
          }),
        );
        if (result.items.some((item) => item.status === "failed"))
          throw new Error(
            result.items.find((item) => item.status === "failed")?.message ||
              w(
                "部分设备关联失败，请刷新后查看",
                "Some associations failed; refresh to inspect results",
              ),
          );
        setDone(offset + batch.length);
      }
    },
    onSuccess: () => close(),
    onSettled: () => {
      void cache.invalidateQueries({ queryKey: ["kickoff"] });
    },
  });
  return (
    <Dialog
      open
      onOpenChange={(v) => {
        if (!v && !apply.isPending) close();
      }}
    >
      <DialogContent className="max-h-[90vh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>
            {w("整组关联型号", "Associate this model group")}
          </DialogTitle>
          <DialogDescription>
            {group.subject_label} · {records.data?.length ?? group.count}{" "}
            {w(
              "台设备，一次选择统一关联。",
              "devices; choose one configuration for the group.",
            )}
          </DialogDescription>
        </DialogHeader>
        <ErrorNotice error={records.error || apply.error} />
        {locked && (
          <p className="text-sm text-muted-foreground">
            {w(
              "当前批次正在匹配或已冻结。可以查看型号；需调整时先在流程操作区取消本次选择或待入库批次。",
              "This selection is matching or frozen. You can inspect configurations; cancel the pending selection or frozen batch before changing it.",
            )}
          </p>
        )}
        {records.data?.length && records.data.every((c) => c.committed_at) ? (
          <p className="text-sm text-muted-foreground">
            {w(
              "设备已入库，请在 CMDB 中调整型号关联。",
              "These devices are committed; adjust their model bindings in CMDB.",
            )}
          </p>
        ) : null}
        {first && (
          <>
            <p className="text-xs text-muted-foreground">
              {w("来源样例：", "Source examples: ")}
              {records.data
                ?.slice(0, 3)
                .map((c) =>
                  String(
                    c.content.attributes.display_name ||
                      c.content.attributes.serial_number ||
                      "—",
                  ),
                )
                .join(" · ")}
            </p>
            <p className="text-xs text-muted-foreground">
              {w(
                "仅关联未绑定、未确认且未入库的设备；覆盖已有绑定 0 条。",
                "Only unbound, undecided, uncommitted devices are included; 0 existing bindings overwritten.",
              )}
              {w("可关联", "Eligible")} {eligible.length} /{" "}
              {records.data?.length ?? 0}
            </p>
            <fieldset disabled={apply.isPending || !!operation.current}>
              <ModelConfigurationPicker
                modelType={type}
                initialSearch={name}
                value={model}
                onChange={setModel}
              />
            </fieldset>
            <Label htmlFor="group-model-reason">
              {w("关联依据", "Association reason")}
            </Label>
            <Input
              id="group-model-reason"
              value={reason}
              disabled={apply.isPending || !!operation.current}
              onChange={(e) => setReason(e.target.value)}
              placeholder={w(
                "说明所选配置与来源型号的对应关系",
                "Explain how the configuration matches the source model",
              )}
            />
            <Button
              disabled={
                !canApply ||
                !model ||
                !reason.trim() ||
                apply.isPending ||
                !(operation.current?.items.length || eligible.length)
              }
              onClick={() => apply.mutate()}
            >
              {apply.isPending
                ? w("正在关联", "Associating")
                : w("关联未绑定设备", "Associate unbound devices")}{" "}
              {done > 0 ? `${done}/` : ""}
              {operation.current?.items.length ?? eligible.length}
            </Button>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
