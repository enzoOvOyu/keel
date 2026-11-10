import { useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders, APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Textarea } from "@keel/ui/components/textarea";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice, Field } from "../admin/common";
import type { Asset } from "./api";
import "./retirement-i18n";
export function RetireAsset({
  asset,
  onClose,
}: {
  asset: Asset;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const cache = useQueryClient();
  const [reason, setReason] = useState("");
  const attempt = useRef<{ body: string; key: string }>(undefined);
  const save = useMutation({
    mutationFn: async () => {
      const body = { reason: reason.trim(), expected_revision: asset.revision };
      const serialized = JSON.stringify(body);
      if (attempt.current?.body !== serialized)
        attempt.current = { body: serialized, key: crypto.randomUUID() };
      return unwrap(
        await api.POST("/cmdb/assets/{assetId}/retire", {
          params: {
            path: { assetId: asset.asset_id },
            header: {
              ...csrfHeaders(),
              "If-Match": String(asset.revision),
              "Idempotency-Key": attempt.current.key,
            },
          },
          body,
        }),
      );
    },
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      onClose();
    },
  });
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v && !save.isPending) onClose();
      }}
    >
      <SheetContent className="sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{t("retirement.title")}</SheetTitle>
          <SheetDescription>{asset.display_name}</SheetDescription>
        </SheetHeader>
        <form
          className="space-y-6 p-6"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <p className="text-sm text-muted-foreground">
            {t("retirement.help")}
          </p>
          <ErrorNotice error={save.error} />
          {save.error instanceof APIError &&
            save.error.code === "REVISION_MISMATCH" && (
              <Button
                type="button"
                variant="outline"
                onClick={() =>
                  void cache.invalidateQueries({ queryKey: ["cmdb"] })
                }
              >
                {t("cm.reload")}
              </Button>
            )}
          <Field label={t("retirement.reason")}>
            <Textarea
              required
              value={reason}
              disabled={save.isPending}
              onChange={(e) => setReason(e.target.value)}
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={save.isPending}
              onClick={onClose}
            >
              {t("cm.cancel")}
            </Button>
            <Button
              type="submit"
              variant="destructive"
              disabled={save.isPending || !reason.trim()}
            >
              {t("retirement.confirm")}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
