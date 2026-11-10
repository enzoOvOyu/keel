import "./workspace-i18n";
import { FactRevision } from "./FactRevision";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import {
  List,
  Library,
  GitBranch,
  ArrowUpRight,
  FolderOpen,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { useCatalogScope } from "./catalog-api";
import { CatalogRows } from "./CatalogTables";
import { GPUIdentitySearch } from "./Hardware";
import { ErrorNotice, DateValue } from "../admin/common";
export function CMDBOverview() {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "overview-recent"],
    enabled: !!scope[1],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets", {
          params: {
            query: {
              project_id: scope[1]!,
              sort: "updated_at",
              order: "desc",
              limit: 8,
            },
          },
        }),
      ),
  });
  return (
    <div className="space-y-7">
      <PageHeader
        title={t("cmw.overview")}
        description={t("cmw.intro")}
        action={
          <div className="flex flex-wrap gap-2">
            <GPUIdentitySearch />
            <Button asChild>
              <Link to="/cmdb/assets">
                {t("cmw.viewAssets")}
                <ArrowUpRight />
              </Link>
            </Button>
          </div>
        }
      />
      <div className="grid gap-4 lg:grid-cols-3">
        {[
          ["assets", List],
          ["models", Library],
          ["relationships", GitBranch],
        ].map(([key, Icon]) => {
          const Name = Icon as typeof List;
          return (
            <Link
              key={String(key)}
              to={"/cmdb/" + key}
              className="group rounded-xl border bg-surface p-5 transition-colors hover:border-primary/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <div className="flex items-center gap-3">
                <Name className="size-5 text-primary" />
                <h2 className="font-semibold">{t("cmw." + key)}</h2>
                <ArrowUpRight className="ml-auto size-4 text-muted-foreground group-hover:text-primary" />
              </div>
              <p className="mt-3 text-sm text-muted-foreground">
                {t("cmw." + key + "Help")}
              </p>
            </Link>
          );
        })}
      </div>
      <FactRevision />
      <section className="space-y-4">
        <div>
          <h2 className="font-semibold">{t("cmw.recent")}</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("cmw.recentHelp")}
          </p>
        </div>
        {!scope[1] ? (
          <div className="rounded-lg border border-dashed p-6">
            <FolderOpen className="mb-3 size-5 text-muted-foreground" />
            <h3 className="font-medium">{t("cm.needProject")}</h3>
            <p className="mt-1 text-sm text-muted-foreground">
              {t("cm.projectHelp")}
            </p>
          </div>
        ) : (
          <>
            <ErrorNotice
              error={query.error}
              retry={() => void query.refetch()}
            />
            {query.isPending ? (
              <Skeleton className="h-48" />
            ) : query.data?.items.length ? (
              <CatalogRows
                items={query.data.items}
                columns={[
                  {
                    accessorKey: "display_name",
                    header: t("cm.name"),
                    cell: ({ row }) => (
                      <Link
                        className="block min-w-48 max-w-80 whitespace-normal font-medium hover:text-primary"
                        to={"/cmdb/assets/" + row.original.asset_id}
                      >
                        {row.original.display_name}
                      </Link>
                    ),
                  },
                  {
                    accessorKey: "asset_type",
                    header: t("cm.type"),
                    cell: ({ row }) =>
                      t("cm." + row.original.asset_type, {
                        defaultValue: row.original.asset_type,
                      }),
                  },
                  {
                    accessorKey: "fact_state",
                    header: t("cm.fact"),
                    cell: ({ row }) => (
                      <Badge variant="outline">
                        {t(
                          row.original.fact_state === "observed"
                            ? "cm.observedFact"
                            : "cm." + row.original.fact_state,
                        )}
                      </Badge>
                    ),
                  },
                  {
                    accessorKey: "updated_at",
                    header: t("cm.updated"),
                    cell: ({ row }) => (
                      <DateValue value={row.original.updated_at} />
                    ),
                  },
                ]}
              />
            ) : (
              !query.isError && (
                <div className="rounded-lg border border-dashed p-6">
                  <h3 className="font-medium">{t("cm.empty")}</h3>
                  <p className="mt-1 text-sm text-muted-foreground">
                    {t("cm.emptyHelp")}
                  </p>
                  <Button className="mt-4" asChild variant="outline">
                    <Link to="/cmdb/assets">{t("cmw.viewAssets")}</Link>
                  </Button>
                </div>
              )
            )}
          </>
        )}
      </section>
    </div>
  );
}
