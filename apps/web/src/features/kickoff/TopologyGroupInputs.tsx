import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { ErrorNotice } from "../admin/common";
type S = components["schemas"];
type Props = {
  items: S["KickoffRuleResult"][];
  updated: () => void;
  busyChanged?: (busy: boolean) => void;
};
export function NetworkRoleGroup({ items, updated, busyChanged }: Props) {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [role, setRole] = useState("");
  const save = useMutation({
    onMutate: () => busyChanged?.(true),
    onSettled: () => busyChanged?.(false),
    mutationFn: async () => {
      const assets = await Promise.all(
        items.map(
          async (i) =>
            unwrap(
              await api.GET("/cmdb/assets/{assetId}", {
                params: { path: { assetId: i.entity_ref } },
              }),
            ).data,
        ),
      );
      if (!assets.some((a) => !a.device_role))
        return { items: [], succeeded_count: 0, failed_count: 0 };
      return unwrap(
        await api.POST("/cmdb/assets/bulk-update", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            items: assets
              .filter((a) => !a.device_role)
              .map((a) => ({
                asset_id: a.asset_id,
                revision: a.revision,
                patch: { device_role: role },
              })),
          },
        }),
      );
    },
    onSuccess: updated,
  });
  return (
    <div className="space-y-4 rounded-lg border p-4">
      <p className="text-sm">
        {zh
          ? `为这 ${items.length} 台设备确认共同的网络用途。仅填写仍未知的角色，已有角色保持不变。`
          : `Confirm the shared network role for ${items.length} devices. Existing roles are preserved.`}
      </p>
      <Select value={role} onValueChange={setRole} disabled={save.isPending}>
        <SelectTrigger>
          <SelectValue
            placeholder={zh ? "选择网络用途" : "Choose a network role"}
          />
        </SelectTrigger>
        <SelectContent>
          {[
            ["oob", "带外管理", "Out-of-band management"],
            ["management", "管理网络", "Management"],
            ["leaf", "Leaf 接入", "Leaf"],
            ["spine", "Spine 汇聚", "Spine"],
            ["storage", "存储网络", "Storage"],
          ].map(([v, c, e]) => (
            <SelectItem key={v} value={v}>
              {zh ? c : e}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <ErrorNotice error={save.error} />
      {save.data && (
        <p role="status" className="text-sm">
          {zh
            ? `已保存 ${save.data.succeeded_count} 台，未保存 ${save.data.failed_count} 台`
            : `Saved ${save.data.succeeded_count}; failed ${save.data.failed_count}`}
        </p>
      )}
      {save.data?.items
        .filter((i) => i.status !== "succeeded")
        .map((i) => (
          <p key={i.item_id} className="text-sm text-destructive">
            {
              items.find((x) => x.entity_ref === i.item_id)?.preparation_context
                ?.display_name
            }
            : {i.message}
          </p>
        ))}
      <Button
        disabled={!role || !items.length || save.isPending}
        onClick={() => save.mutate()}
      >
        {save.isPending
          ? zh
            ? "正在保存…"
            : "Saving…"
          : zh
            ? "批量确认网络用途"
            : "Confirm roles for group"}
      </Button>
    </div>
  );
}
