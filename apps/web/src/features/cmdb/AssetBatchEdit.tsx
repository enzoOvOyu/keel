import type { ColumnDef } from "@tanstack/react-table";
import "./asset-workbench-i18n";
import { useMemo, useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { CatalogRows } from "./CatalogTables";
import { ErrorNotice } from "../admin/common";
import type { Asset } from "./api";
export function AssetBatchEdit({
  assets,
  onClose,
}: {
  assets: Asset[];
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const cache = useQueryClient();
  const [rows, setRows] = useState(assets);
  const [result, setResult] =
    useState<components["schemas"]["CmdbBulkResult"]>();
  const attempt = useRef<{ body: string; key: string }>(undefined);
  const save = useMutation({
    mutationFn: async () => {
      const body = {
        items: rows.map((a) => ({
          asset_id: a.asset_id,
          revision: a.revision,
          patch: {
            display_name: a.display_name.trim(),
            device_subtype: a.device_subtype || "",
          },
        })),
      };
      const fingerprint = JSON.stringify(body);
      if (attempt.current?.body !== fingerprint)
        attempt.current = { body: fingerprint, key: crypto.randomUUID() };
      return unwrap(
        await api.POST("/cmdb/assets/bulk-update", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": attempt.current.key,
            },
          },
          body,
        }),
      );
    },
    onSuccess: async (data) => {
      setResult(data);
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
    },
  });
  const retry = useMutation({
    mutationFn: async () => {
      const ids =
        result?.items
          .filter((i) => i.status !== "succeeded")
          .map((i) => i.item_id) || [];
      const refreshed: Asset[] = [];
      for (let offset = 0; offset < ids.length; offset += 10) {
        const group = await Promise.all(
          ids.slice(offset, offset + 10).map(
            async (id) =>
              unwrap(
                await api.GET("/cmdb/assets/{assetId}", {
                  params: { path: { assetId: id } },
                }),
              ).data,
          ),
        );
        refreshed.push(...group);
      }
      return refreshed;
    },
    onSuccess: (fresh) => {
      setRows(fresh);
      setResult(undefined);
      save.reset();
      attempt.current = undefined;
    },
  });
  const editColumns = useMemo<ColumnDef<Asset>[]>(
    () => [
      {
        id: "name",
        header: t("cm.name"),
        cell: ({ row }) => (
          <Input
            aria-label={t("cm.name") + " " + (row.index + 1)}
            value={row.original.display_name}
            disabled={save.isPending}
            onChange={(e) =>
              setRows((items) =>
                items.map((a, i) =>
                  i === row.index ? { ...a, display_name: e.target.value } : a,
                ),
              )
            }
          />
        ),
      },
      {
        id: "subtype",
        header: t("assetWork.subtype"),
        cell: ({ row }) => (
          <Input
            aria-label={t("assetWork.subtype") + " " + (row.index + 1)}
            value={row.original.device_subtype || ""}
            disabled={save.isPending}
            onChange={(e) =>
              setRows((items) =>
                items.map((a, i) =>
                  i === row.index
                    ? { ...a, device_subtype: e.target.value }
                    : a,
                ),
              )
            }
          />
        ),
      },
    ],
    [t, save.isPending],
  );
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending && !retry.isPending) onClose();
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-3xl">
        <SheetHeader>
          <SheetTitle>{t("assetWork.batchEdit")}</SheetTitle>
          <SheetDescription>{t("assetWork.batchHelp")}</SheetDescription>
        </SheetHeader>
        <div className="space-y-5 p-6">
          <ErrorNotice error={save.error || retry.error} />
          {result ? (
            <>
              <p role="status">
                {t("bulk.result", {
                  success: result.succeeded_count,
                  failed: result.failed_count,
                })}
              </p>
              <CatalogRows
                items={result.items}
                columns={[
                  {
                    id: "name",
                    header: t("cm.name"),
                    cell: ({ row }) =>
                      rows.find((a) => a.asset_id === row.original.item_id)
                        ?.display_name || t("cm.unknown"),
                  },
                  {
                    id: "status",
                    header: t("bulk.status"),
                    cell: ({ row }) =>
                      row.original.status === "succeeded"
                        ? t("assetWork.saved")
                        : row.original.message,
                  },
                ]}
              />
              {result.failed_count > 0 && (
                <Button
                  variant="outline"
                  disabled={retry.isPending}
                  onClick={() => retry.mutate()}
                >
                  {t("assetWork.refreshFailed")}
                </Button>
              )}
            </>
          ) : (
            <CatalogRows items={rows} columns={editColumns} />
          )}
          <div className="flex justify-end gap-2">
            <Button
              variant="outline"
              disabled={save.isPending || retry.isPending}
              onClick={onClose}
            >
              {t("cm.close", { defaultValue: t("cm.cancel") })}
            </Button>
            {!result && (
              <Button
                disabled={
                  save.isPending || rows.some((a) => !a.display_name.trim())
                }
                onClick={() => save.mutate()}
              >
                {t("cm.save")}
              </Button>
            )}
          </div>
        </div>
      </SheetContent>
    </Sheet>
  );
}
