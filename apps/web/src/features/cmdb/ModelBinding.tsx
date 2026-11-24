import "./bulk-i18n";
import type { components } from "@keel/api-client/schema";
import { CatalogRows } from "./CatalogTables";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { ErrorNotice } from "../admin/common";
import { ModelCatalog, PreviewTable } from "./Catalog";
import {
  useRevisions,
  usePreview,
  useVariants,
  type Model,
} from "./catalog-api";
import type { Asset } from "./api";
import { publicationLabel, revisionChoiceOrder } from "./catalog-version";
export function ModelBinding({
  asset,
  onClose,
  onUpdated,
  assets,
  initialModel,
  initialRevision,
  onCompleted,
}: {
  initialModel?: Model;
  initialRevision?: string;
  assets?: Asset[];
  asset: Asset;
  onClose: () => void;
  onUpdated?: () => void;
  onCompleted?: (outcome: {
    succeeded_count: number;
    failed_count: number;
  }) => void;
}) {
  const { t, i18n } = useTranslation();
  const completedIds = useRef(new Set<string>());
  const cache = useQueryClient();
  const [outcome, setOutcome] =
    useState<components["schemas"]["CmdbBulkResult"]>();
  const [targets, setTargets] = useState(assets || [asset]);
  const [refreshing, setRefreshing] = useState(false);
  const [refreshError, setRefreshError] = useState<unknown>();
  const [model, setModel] = useState<Model | null>(initialModel || null);
  const [revision, setRevision] = useState(initialRevision || "");
  const revisions = useRevisions(model?.model_id, true);
  const variants = useVariants(model?.model_id);
  const names = new Map(
    variants.data?.pages
      .flatMap((p) => p.items)
      .map((v) => [v.variant_id, v.name]),
  );
  const previewAsset = assets ? targets[0] : asset;
  const preview = usePreview(
    model?.model_id,
    revision,
    previewAsset.asset_id,
    previewAsset.revision,
  );
  const attempt = useRef<{ identity: string; key: string } | null>(null);
  const first = preview.data?.pages[0];
  const blocked = first?.issues.some((i) => i.blocking);
  const save = useMutation({
    mutationFn: async () => {
      if (!first?.asset_revision || !revision)
        throw new Error("Missing preview");
      const identity = JSON.stringify([
        targets.map((a) => [a.asset_id, a.revision]),
        revision,
        first.asset_revision,
      ]);
      if (attempt.current?.identity !== identity)
        attempt.current = { identity, key: crypto.randomUUID() };
      if (assets)
        return unwrap(
          await api.POST("/cmdb/assets/model-bindings/bulk", {
            params: {
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": attempt.current.key,
              },
            },
            body: {
              model_revision_id: revision,
              items: targets.map((a) => ({
                asset_id: a.asset_id,
                revision: a.revision,
              })),
            },
          }),
        );
      return unwrap(
        await api.POST("/cmdb/assets/{assetId}/model-binding", {
          params: {
            path: { assetId: asset.asset_id },
            header: {
              ...csrfHeaders(),
              "If-Match": String(first.asset_revision),
              "Idempotency-Key": attempt.current.key,
            },
          },
          body: { model_revision_id: revision },
        }),
      );
    },
    onSuccess: (result) => {
      // 先用真实写入回执反馈；无关目录查询的刷新不能阻塞完成/返回。
      void cache.invalidateQueries({ queryKey: ["cmdb"] });
      if ("items" in result) {
        setOutcome(result);
        for (const item of result.items)
          if (item.status === "succeeded")
            completedIds.current.add(item.item_id);
        if (result.succeeded_count > 0) onUpdated?.();
        if (
          onCompleted &&
          result.failed_count === 0 &&
          result.items.every((item) => item.status === "succeeded")
        ) {
          const count = completedIds.current.size;
          toast.success(
            i18n.language.startsWith("zh")
              ? `已关联 ${count} 个对象`
              : `Associated ${count} objects`,
          );
          onCompleted({ succeeded_count: count, failed_count: 0 });
        }
        return;
      }
      onUpdated?.();
      toast.success(t("catalog.saved"));
      onClose();
    },
  });
  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open && !save.isPending) onClose();
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-3xl">
        <SheetHeader>
          <SheetTitle>
            {assets
              ? t("bulk.bindTitle", { count: targets.length })
              : t("catalog.bind") + " · " + asset.display_name}
          </SheetTitle>
          <SheetDescription>
            {assets ? t("bulk.bindHelp") : t("catalog.bindHelp")}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-6 p-6">
          {assets && (
            <details className="text-sm">
              <summary className="cursor-pointer text-muted-foreground">
                {t("bulk.targets", { count: targets.length })}
              </summary>
              <ul className="mt-3 max-h-48 overflow-y-auto space-y-1">
                {targets.map((a) => (
                  <li key={a.ci_id}>{a.display_name}</li>
                ))}
              </ul>
            </details>
          )}
          {outcome ? (
            <div className="space-y-4">
              <p role="status" className="font-medium">
                {t("bulk.result", {
                  success: outcome.succeeded_count,
                  failed: outcome.failed_count,
                })}
              </p>
              <CatalogRows
                items={outcome.items}
                columns={[
                  {
                    id: "asset",
                    header: t("cm.name"),
                    cell: ({ row }) =>
                      targets.find((a) => a.asset_id === row.original.item_id)
                        ?.display_name || t("cm.unknown"),
                  },
                  {
                    id: "result",
                    header: t("bulk.status"),
                    cell: ({ row }) =>
                      row.original.status === "succeeded"
                        ? t("bulk.succeeded")
                        : t("errors." + row.original.error_code, {
                            defaultValue:
                              row.original.message || t("bulk.failed"),
                          }),
                  },
                ]}
              />
              <ErrorNotice error={refreshError} />
              <div className="flex flex-wrap justify-end gap-2">
                <Button
                  variant="outline"
                  onClick={onClose}
                  disabled={refreshing}
                >
                  {t("bulk.close")}
                </Button>
                {outcome.failed_count > 0 && (
                  <Button
                    disabled={refreshing}
                    onClick={async () => {
                      setRefreshing(true);
                      setRefreshError(undefined);
                      try {
                        const failed = targets.filter((a) =>
                          outcome.items.some(
                            (i) =>
                              i.item_id === a.asset_id &&
                              i.status !== "succeeded",
                          ),
                        );
                        const next: Asset[] = [];
                        for (let i = 0; i < failed.length; i += 10) {
                          const chunk = await Promise.all(
                            failed.slice(i, i + 10).map(
                              async (a) =>
                                unwrap(
                                  await api.GET("/cmdb/assets/{assetId}", {
                                    params: { path: { assetId: a.asset_id } },
                                  }),
                                ).data,
                            ),
                          );
                          next.push(...chunk);
                        }
                        setTargets(next);
                        setOutcome(undefined);
                        save.reset();
                      } catch (error) {
                        setRefreshError(error);
                      } finally {
                        setRefreshing(false);
                      }
                    }}
                  >
                    {refreshing && <Loader2 className="animate-spin" />}
                    {t("bulk.retryFailed")}
                  </Button>
                )}
              </div>
            </div>
          ) : !model ? (
            <ModelCatalog onSelect={setModel} />
          ) : (
            <>
              <Button
                variant="ghost"
                disabled={save.isPending}
                onClick={() => {
                  setModel(null);
                  setRevision("");
                  save.reset();
                }}
              >
                <ArrowLeft />
                {t("catalog.back")}
              </Button>
              <div>
                <h3 className="font-semibold">{model.model_name}</h3>
                <p className="mt-1 text-sm text-muted-foreground">
                  {model.product_family}
                </p>
              </div>
              <Select
                value={revision}
                onValueChange={(v) => {
                  setRevision(v);
                  save.reset();
                }}
                disabled={save.isPending}
              >
                <SelectTrigger aria-label={t("catalog.selectRevision")}>
                  <SelectValue placeholder={t("catalog.selectRevision")} />
                </SelectTrigger>
                <SelectContent>
                  {revisions.data?.pages
                    .flatMap((p) => p.items)
                    .sort(revisionChoiceOrder)
                    .map((r) => (
                      <SelectItem
                        key={r.model_revision_id}
                        value={r.model_revision_id}
                      >
                        {names.get(r.variant_id) || t("catalog.unknown")} ·{" "}
                        {publicationLabel(r, i18n.language)}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
              <ErrorNotice
                error={revisions.error || variants.error}
                retry={() => void revisions.refetch()}
              />
              {revisions.hasNextPage && (
                <Button
                  variant="outline"
                  onClick={() => void revisions.fetchNextPage()}
                >
                  {t("catalog.loadMore")}
                </Button>
              )}
              {revisions.isSuccess &&
                !revisions.data.pages.some((p) => p.items.length > 0) && (
                  <p className="text-sm text-muted-foreground">
                    {t("catalog.empty")}
                  </p>
                )}
              {revision && (
                <>
                  <h3 className="text-sm font-semibold">
                    {t("catalog.preview")}
                  </h3>
                  <PreviewTable
                    modelId={model.model_id}
                    revisionId={revision}
                    assetId={previewAsset.asset_id}
                    assetRevision={previewAsset.revision}
                  />
                  {first?.issues.map((issue, i) => (
                    <div
                      key={i}
                      className="rounded-md border border-warning/30 bg-warning/5 p-3 text-sm"
                    >
                      <code className="break-all text-xs">
                        {issue.field_path}
                      </code>
                      <p>
                        {t("errors." + issue.code, {
                          defaultValue: issue.message,
                        })}
                      </p>
                    </div>
                  ))}
                  <ErrorNotice error={save.error} />
                  {save.isError && (
                    <Button
                      variant="outline"
                      onClick={async () => {
                        await cache.invalidateQueries({ queryKey: ["cmdb"] });
                        await preview.refetch();
                        save.reset();
                      }}
                    >
                      {t("catalog.reload")}
                    </Button>
                  )}
                  <div className="flex justify-end gap-3 border-t pt-5">
                    <Button
                      variant="outline"
                      disabled={save.isPending}
                      onClick={onClose}
                    >
                      {t("catalog.cancel")}
                    </Button>
                    <Button
                      disabled={
                        !first ||
                        !!blocked ||
                        preview.isFetching ||
                        preview.isError ||
                        save.isPending
                      }
                      onClick={() => save.mutate()}
                    >
                      {save.isPending && <Loader2 className="animate-spin" />}
                      {t("catalog.confirmBind")}
                    </Button>
                  </div>
                </>
              )}
            </>
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
