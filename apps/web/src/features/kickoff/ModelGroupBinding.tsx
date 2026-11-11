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
  const canApply = !!scope.data?.permissions.includes("kickoff.review.approve");
  const cache = useQueryClient();
  const [model, setModel] = useState("");
  const [reason, setReason] = useState("");
  const [done, setDone] = useState(0);
  const attempt = useRef(crypto.randomUUID());
  const records = useQuery({
    queryKey: ["kickoff", "model-group", group.group_id],
    queryFn: async () => {
      const all: S["KickoffCandidate"][] = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/kickoff/imports/{importId}/candidates", {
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
  const first = records.data?.[0];
  const type = String(first?.content.attributes.asset_type || "");
  const name = String(first?.content.attributes.model_name || "");
  const apply = useMutation({
    mutationFn: async () => {
      const items = records.data || [];
      for (let offset = done; offset < items.length; offset += 200) {
        const batch = items.slice(offset, offset + 200);
        unwrap(
          await api.POST("/kickoff/reviews/bulk-resolve-model", {
            params: {
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": attempt.current + ":" + offset,
              },
            },
            body: {
              import_id: group.import_id,
              model_revision_id: model,
              reason,
              items: batch.map((c) => ({
                candidate_id: c.candidate_id,
                expected_revision: c.revision,
              })),
            },
          }),
        );
        setDone(offset + batch.length);
      }
    },
    onSuccess: () => {
      void cache.invalidateQueries({ queryKey: ["kickoff"] });
      close();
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
        {first && (
          <>
            <p className="text-xs text-muted-foreground">
              {w("来源样例：", "Source examples: ")}
              {records.data
                ?.slice(0, 3)
                .map((c) => String(c.content.attributes.display_name))
                .join(" · ")}
            </p>
            <fieldset disabled={apply.isPending || done > 0}>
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
              disabled={apply.isPending || done > 0}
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
                !records.data?.length
              }
              onClick={() => apply.mutate()}
            >
              {apply.isPending
                ? w("正在关联", "Associating")
                : w("应用到整组设备", "Apply to the entire group")}{" "}
              {done > 0 ? `${done}/` : ""}
              {records.data?.length}
            </Button>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
