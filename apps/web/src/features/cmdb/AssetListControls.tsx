import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useInfiniteQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { ErrorNotice, DateValue, CopyValue } from "../admin/common";
import { AssetTypeIcon } from "./AssetOverview";
import { useCatalogScope, type Model } from "./catalog-api";
import { modelTypes } from "./model-types";
import type { Asset } from "./api";

export function AssetModelFilter({
  manufacturer,
  assetType,
  publishedOnly = false,
  onSelect,
}: {
  manufacturer?: string;
  assetType?: string;
  publishedOnly?: boolean;
  onSelect: (model: Model) => void;
}) {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useCatalogScope();
  const [search, setSearch] = useState("");
  const [q, setQuery] = useState("");
  const modelType =
    assetType === "other"
      ? undefined
      : modelTypes.find((value) => value === assetType);
  const models = useInfiniteQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "asset-model-filter",
      q,
      manufacturer,
      modelType,
      publishedOnly,
    ],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/cmdb/models", {
          signal,
          params: {
            query: {
              q: q || undefined,
              manufacturer_id: manufacturer,
              model_type: modelType,
              published_only: publishedOnly || undefined,
              cursor: pageParam,
              limit: 50,
            },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  return (
    <div className="space-y-4">
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          setQuery(search.trim());
        }}
      >
        <Input
          aria-label={w("搜索目录型号", "Search catalog models")}
          placeholder={w("输入型号名称", "Model name")}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Button variant="outline">{w("搜索", "Search")}</Button>
      </form>
      <ErrorNotice error={models.error} retry={() => void models.refetch()} />
      <div className="max-h-[55vh] overflow-auto rounded-lg border">
        {models.data?.pages
          .flatMap((p) => p.items)
          .map((model) => (
            <button
              type="button"
              key={model.model_id}
              className="flex w-full items-center justify-between gap-3 border-b p-3 text-left text-sm last:border-b-0 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
              onClick={() => onSelect(model)}
            >
              <span className="font-medium">
                {model.model_name}
                <span className="mt-1 block text-xs font-normal text-muted-foreground">
                  {model.product_family}
                </span>
              </span>
              <Badge variant="outline">
                {t("cm." + model.model_type, {
                  defaultValue: model.model_type,
                })}
              </Badge>
            </button>
          ))}
        {models.isPending && (
          <p className="p-4 text-sm text-muted-foreground">
            {w("正在读取型号…", "Loading models…")}
          </p>
        )}
        {!models.isPending &&
          !models.isError &&
          !models.data?.pages.some((p) => p.items.length) && (
            <p className="p-4 text-sm text-muted-foreground">
              {w("没有匹配的目录型号", "No matching catalog models")}
            </p>
          )}
      </div>
      {models.hasNextPage && (
        <Button
          variant="outline"
          disabled={models.isFetchingNextPage}
          onClick={() => void models.fetchNextPage()}
        >
          {w("加载更多型号", "Load more models")}
        </Button>
      )}
    </div>
  );
}

// Preview is intentionally bounded to the selected list row. Opening it performs
// no per-asset enrichment requests; the full 360 owns progressive detail loading.
export function AssetQuickPreview({ asset }: { asset: Asset }) {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const unknown = w("未登记", "Not recorded");
  const fields = [
    [
      w("类型", "Type"),
      t("cm." + asset.asset_type, { defaultValue: asset.asset_type }),
    ],
    [
      w("型号 / 配置", "Model / configuration"),
      asset.model_name || asset.source_details?.model_name || unknown,
    ],
    [w("配置", "Configuration"), asset.variant_name || unknown],
    [
      w("工程角色", "Engineering role"),
      asset.device_role?.replaceAll("_", " ") ||
        asset.source_details?.device_role ||
        unknown,
    ],
  ];
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center gap-3">
        <span className="rounded-lg border bg-muted/30 p-2">
          <AssetTypeIcon type={asset.asset_type} className="size-5" />
        </span>
        <span className="text-xs text-muted-foreground">
          {t("cm.lifecycle")}: {t("cm." + asset.lifecycle_state)}
        </span>
        <span
          className="text-xs text-muted-foreground"
          title={t("cm.assetFactHelp")}
        >
          {t("cm.assetFact")}: {t("cm.fact_" + asset.fact_state)}
        </span>
      </div>
      <dl className="grid grid-cols-2 gap-5">
        {fields.map(([label, value]) => (
          <div key={label}>
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-1.5 break-words text-sm font-medium">{value}</dd>
          </div>
        ))}
      </dl>
      {asset.asset_type !== "cable" && (
        <div className="rounded-lg border p-4">
          <h3 className="mb-2 text-xs text-muted-foreground">
            {w("序列号", "Serial number")}
          </h3>
          <div className="break-all text-sm">
            {asset.primary_serial || unknown}
            {asset.primary_serial && <CopyValue value={asset.primary_serial} />}
          </div>
          <p className="mt-1 text-xs text-muted-foreground">
            {t("assetWork.identity_" + (asset.identity_status || "unknown"))}
          </p>
        </div>
      )}
      {asset.asset_type !== "cable" && asset.asset_type !== "rack" && (
        <section>
          <h3 className="mb-3 text-sm font-medium">
            {w("已登记落位", "Recorded placement")}
          </h3>
          {asset.locations?.length ? (
            asset.locations.map((p) => (
              <div
                key={p.rack_id + p.fact_state + p.u_start}
                className="mb-2 rounded-lg bg-muted/30 p-3 text-sm"
              >
                {p.rack_name} · U {p.u_start} · {p.u_height} U{" "}
                <span className="ml-2 text-xs text-muted-foreground">
                  {t("cm.fact_" + p.fact_state)}
                </span>
              </div>
            ))
          ) : (
            <p className="text-sm text-muted-foreground">{unknown}</p>
          )}
        </section>
      )}
      <div className="border-t pt-4 text-xs text-muted-foreground">
        {w("最近更新", "Last updated")}: <DateValue value={asset.updated_at} />
      </div>
      <details className="text-xs">
        <summary className="cursor-pointer text-muted-foreground">
          {w("稳定身份与版本", "Stable identity and version")}
        </summary>
        <div className="mt-3 break-all">
          {asset.ci_id}
          <CopyValue value={asset.ci_id} />
          <p className="mt-2">
            {w("对象版本", "Object revision")}: {asset.revision}
          </p>
        </div>
      </details>
    </div>
  );
}
