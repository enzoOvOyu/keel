import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Loader2 } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { ModelConfigurationPicker } from "./ModelConfigurationPicker";

type S = components["schemas"];
export function ModelGroupBinding({
  group,
  close,
  submitted,
  locked = false,
  onSubmitting,
}: {
  group: S["KickoffReviewGroup"];
  locked?: boolean;
  onSubmitting?: (pending: boolean) => void;
  close: () => void;
  submitted: (task: S["KickoffReviewTask"]) => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering(),
    cache = useQueryClient();
  const [model, setModel] = useState("");
  const operation = useRef<{ key: string; model: string } | undefined>(
    undefined,
  );
  const currentModel = group.matched_models?.find(
    (entry) => entry.count === group.count,
  );
  const allowed = scope.data?.permissions.includes("kickoff.review.approve");
  const apply = useMutation({
    onMutate: () => onSubmitting?.(true),
    mutationFn: async () => {
      operation.current ??= { key: crypto.randomUUID(), model };
      return unwrap(
        await api.POST("/kickoff/imports/{importId}/review-tasks", {
          params: {
            path: { importId: group.import_id },
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": operation.current.key,
            },
          },
          body: {
            action: "match_models",
            model_revision_id: operation.current.model,
            filters: { issue_group_id: group.group_id },
          },
        }),
      );
    },
    onSuccess: submitted,
    onSettled: () => {
      onSubmitting?.(false);
      void cache.invalidateQueries({
        queryKey: ["kickoff", "bulk-model-groups", scope.data?.project_id],
      });
    },
  });
  return (
    <div
      className="space-y-3"
      aria-label={w("型号应用参数", "Model application parameters")}
    >
      <p className="text-sm font-medium">
        {w(
          "选择要应用的已发布配置",
          "Choose the published configuration to apply",
        )}
      </p>
      <fieldset disabled={apply.isPending || !!operation.current}>
        <ModelConfigurationPicker
          compact
          modelType={group.asset_type || ""}
          initialSearch={group.source_model_name || ""}
          value={model}
          onChange={setModel}
        />
      </fieldset>
      <p className="text-xs text-muted-foreground">
        {w(
          "应用于本组尚未采用的设备候选；已采用和已入库记录不变。",
          "Applies to unadopted candidates in this group. Adopted and committed records stay unchanged.",
        )}
      </p>
      <ErrorNotice error={apply.error} />
      <div className="flex justify-end gap-2">
        <Button
          variant="ghost"
          size="sm"
          disabled={apply.isPending}
          onClick={close}
        >
          {w("取消", "Cancel")}
        </Button>
        <Button
          size="sm"
          disabled={
            !allowed ||
            !!locked ||
            !model ||
            model === currentModel?.model_revision_id ||
            apply.isPending
          }
          onClick={() => apply.mutate()}
        >
          {apply.isPending && <Loader2 className="size-4 animate-spin" />}
          {w("保存型号", "Save model")}
        </Button>
      </div>
    </div>
  );
}
