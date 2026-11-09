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
export function ModelBinding({
  asset,
  onClose,
}: {
  asset: Asset;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const cache = useQueryClient();
  const [model, setModel] = useState<Model | null>(null);
  const [revision, setRevision] = useState("");
  const revisions = useRevisions(model?.model_id, true);
  const variants = useVariants(model?.model_id);
  const names = new Map(
    variants.data?.pages
      .flatMap((p) => p.items)
      .map((v) => [v.variant_id, v.name]),
  );
  const preview = usePreview(
    model?.model_id,
    revision,
    asset.asset_id,
    asset.revision,
  );
  const attempt = useRef<{ identity: string; key: string } | null>(null);
  const first = preview.data?.pages[0];
  const blocked = first?.issues.some((i) => i.blocking);
  const save = useMutation({
    mutationFn: async () => {
      if (!first?.asset_revision || !revision)
        throw new Error("Missing preview");
      const identity = JSON.stringify([
        asset.asset_id,
        revision,
        first.asset_revision,
      ]);
      if (attempt.current?.identity !== identity)
        attempt.current = { identity, key: crypto.randomUUID() };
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
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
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
            {t("catalog.bind")} · {asset.display_name}
          </SheetTitle>
          <SheetDescription>{t("catalog.bindHelp")}</SheetDescription>
        </SheetHeader>
        <div className="space-y-6 p-6">
          {!model ? (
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
                    .map((r) => (
                      <SelectItem
                        key={r.model_revision_id}
                        value={r.model_revision_id}
                      >
                        {names.get(r.variant_id) || t("catalog.unknown")} ·{" "}
                        {r.revision_label} · {t("catalog.published")}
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
                    assetId={asset.asset_id}
                    assetRevision={asset.revision}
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
