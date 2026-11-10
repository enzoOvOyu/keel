import "./asset-workbench-i18n";
import { useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { CatalogRows } from "./CatalogTables";
import { useCatalogScope } from "./catalog-api";
export function RevisionAssets({ revisionId }: { revisionId: string }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const [open, setOpen] = useState(false);
  const query = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "revision-assets", revisionId],
    enabled: open,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/assets", {
          params: {
            path: { revisionId },
            query: { cursor: pageParam, limit: 50 },
          },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  return (
    <details
      onToggle={(e) => setOpen(e.currentTarget.open)}
      className="text-sm"
    >
      <summary className="cursor-pointer text-muted-foreground">
        {t("assetWork.pinnedAssets")}
      </summary>
      {open && (
        <div className="mt-4 space-y-3">
          <p className="text-xs text-muted-foreground">
            {t("assetWork.pinnedHelp")}
          </p>
          <ErrorNotice error={query.error} retry={() => void query.refetch()} />
          {query.isPending ? (
            <Skeleton className="h-24" />
          ) : (
            <CatalogRows
              items={query.data?.pages.flatMap((p) => p.items) || []}
              columns={[
                {
                  id: "name",
                  header: t("cm.name"),
                  cell: ({ row }) => row.original.display_name,
                },
                {
                  id: "type",
                  header: t("cm.type"),
                  cell: ({ row }) =>
                    t("cm." + row.original.asset_type, {
                      defaultValue: row.original.asset_type,
                    }),
                },
                {
                  id: "version",
                  header: t("cm.revision"),
                  cell: ({ row }) => row.original.revision,
                },
                {
                  id: "current",
                  header: t("assetWork.currentAsset"),
                  cell: ({ row }) => (
                    <Link
                      className="text-primary underline underline-offset-4"
                      to={"/cmdb/assets/" + row.original.asset_id}
                    >
                      {t("assetWork.currentAsset")}
                    </Link>
                  ),
                },
              ]}
            />
          )}
          {query.hasNextPage && (
            <Button
              variant="outline"
              size="sm"
              disabled={query.isFetchingNextPage}
              onClick={() => void query.fetchNextPage()}
            >
              {t("cm.next")}
            </Button>
          )}
        </div>
      )}
    </details>
  );
}
