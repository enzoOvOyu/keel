import "./asset-workbench-i18n";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { useCatalogScope } from "./catalog-api";
export function AssetMetrics({ id }: { id: string }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "asset-overview", id],
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/360", {
          params: { path: { assetId: id }, query: { sections: ["overview"] } },
        }),
      ),
    retry: false,
  });
  if (query.isPending) return <Skeleton className="h-24" />;
  if (query.isError)
    return (
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
    );
  const d = query.data.sections.overview;
  if (!d) return null;
  return (
    <section aria-label={t("assetWork.summary")} className="space-y-2">
      <dl className="grid grid-cols-2 gap-4 rounded-xl border bg-surface p-5 md:grid-cols-4">
        {[
          ["actual", d.component_count],
          [
            "expected",
            d.asset.model_revision_id
              ? d.expected_component_count
              : t("assetWork.unknown"),
          ],
          ["interfaces", d.interface_count],
          ["connections", d.connection_count],
        ].map(([key, value]) => (
          <div key={key}>
            <dt className="text-xs text-muted-foreground">
              {t("assetWork." + key)}
            </dt>
            <dd className="mt-2 text-2xl font-semibold tabular-nums">
              {value}
            </dd>
          </div>
        ))}
      </dl>
      <p className="text-xs text-muted-foreground">
        {t("assetWork.summaryHelp")}
      </p>
    </section>
  );
}
