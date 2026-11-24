import { useState } from "react";
import type { components } from "@keel/api-client/schema";
import { useQueryClient } from "@tanstack/react-query";
import { ReviewIdentity } from "./ObservationReview";
import { useEngineering } from "../project/context";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import "./activity-i18n";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice, DateValue } from "../admin/common";
import { CatalogRows } from "./CatalogTables";
import { useCatalogScope } from "./catalog-api";
export function AssetHistory({
  id,
  readOnly = false,
}: {
  id: string;
  readOnly?: boolean;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [review, setReview] =
    useState<components["schemas"]["CmdbAssetObservation"]>();
  const history = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "history", id],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/ci/{ciId}/history", {
          params: {
            path: { ciId: id },
            query: { cursor: pageParam, limit: 25 },
          },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const facts = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "all-observations", id],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/observations", {
          params: {
            path: { assetId: id },
            query: { cursor: pageParam, limit: 25, field_path: "all" },
          },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  return (
    <div className="space-y-8">
      <section aria-label={t("activity.changes")} className="space-y-4">
        <div>
          <h2 className="font-semibold">{t("activity.changes")}</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("activity.timeHelp")}
          </p>
        </div>
        <ErrorNotice
          error={history.error}
          retry={() => void history.refetch()}
        />
        {history.isPending ? (
          <Skeleton className="h-24" />
        ) : (
          <CatalogRows
            items={history.data?.pages.flatMap((p) => p.items) || []}
            columns={[
              {
                id: "event",
                header: t("activity.change"),
                cell: ({ row }) => (
                  <div>
                    <p>
                      {t("activity.events." + row.original.event_type, {
                        defaultValue: row.original.event_type,
                      })}
                    </p>
                    <p className="text-xs text-muted-foreground">
                      {row.original.reason ||
                        row.original.changed_fields.join(", ")}
                    </p>
                  </div>
                ),
              },
              {
                id: "revision",
                header: t("cm.revision"),
                cell: ({ row }) => row.original.aggregate_revision,
              },
              {
                id: "recorded",
                header: t("activity.recorded"),
                cell: ({ row }) => (
                  <DateValue value={row.original.recorded_from} />
                ),
              },
              {
                id: "valid",
                header: t("activity.valid"),
                cell: ({ row }) =>
                  row.original.valid_from ? (
                    <DateValue value={row.original.valid_from} />
                  ) : (
                    t("activity.unknown")
                  ),
              },
            ]}
          />
        )}{" "}
        {history.hasNextPage && (
          <Button
            variant="outline"
            size="sm"
            disabled={history.isFetchingNextPage}
            onClick={() => void history.fetchNextPage()}
          >
            {t("cm.next")}
          </Button>
        )}
      </section>
      <section aria-label={t("activity.sources")} className="space-y-4">
        <div>
          <h2 className="font-semibold">{t("activity.sources")}</h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("activity.sourceHelp")}
          </p>
        </div>
        <ErrorNotice error={facts.error} retry={() => void facts.refetch()} />
        {facts.isPending ? (
          <Skeleton className="h-24" />
        ) : facts.data?.pages.flatMap((p) => p.items).length ? (
          <div className="divide-y rounded-xl border bg-surface">
            {facts.data.pages
              .flatMap((p) => p.items)
              .map((item) => (
                <article key={item.observation_id} className="space-y-3 p-4">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">
                      {t("activity.fields." + item.assertion.field_path, {
                        defaultValue: item.assertion.field_path,
                      })}
                    </span>
                    <Badge variant="outline">
                      {t("activity." + item.status)}
                    </Badge>
                    <Badge variant="secondary">
                      {t("activity." + item.resolution)}
                    </Badge>
                  </div>
                  <p className="break-words text-sm">
                    {item.provenance.evidence_ref}
                  </p>
                  <div className="flex flex-wrap gap-4 text-xs text-muted-foreground">
                    <span>
                      {[
                        item.provenance.source_system,
                        item.provenance.collector_id,
                        item.provenance.collector_version,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                    <span className="break-all">
                      {t("activity.sourceRevision")} ·{" "}
                      {item.provenance.source_revision_id}
                    </span>
                    <span>
                      {t("activity.observed")}:{" "}
                      <DateValue value={item.provenance.observed_at} />
                    </span>
                    <span>
                      {t("activity.received")}:{" "}
                      <DateValue value={item.provenance.received_at} />
                    </span>
                  </div>
                  {item.review_reason && (
                    <p className="text-sm">{item.review_reason}</p>
                  )}
                  {!readOnly &&
                    item.assertion.field_path === "identity.external_ref" &&
                    item.conflict_id &&
                    item.resolution === "pending" &&
                    item.status === "candidate" &&
                    engineering.data?.permissions.includes(
                      "cmdb.assets.update",
                    ) && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => setReview(item)}
                      >
                        {t("activity.review")}
                      </Button>
                    )}
                  <details className="text-sm">
                    <summary className="cursor-pointer text-muted-foreground">
                      {t("activity.assertion")}
                    </summary>
                    <pre className="mt-2 max-h-72 overflow-auto rounded-lg bg-muted p-3 text-xs">
                      {JSON.stringify(item.assertion, null, 2)}
                    </pre>
                  </details>
                </article>
              ))}
          </div>
        ) : (
          <p className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
            {t("activity.empty")}
          </p>
        )}
        {facts.hasNextPage && (
          <Button
            size="sm"
            variant="outline"
            disabled={facts.isFetchingNextPage}
            onClick={() => void facts.fetchNextPage()}
          >
            {t("cm.next")}
          </Button>
        )}
      </section>
      <Sheet
        open={!!review}
        onOpenChange={(open) => {
          if (!open) setReview(undefined);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>{t("activity.review")}</SheetTitle>
            <SheetDescription>
              {t("activity.assetIdentityHelp")}
            </SheetDescription>
          </SheetHeader>
          {review && (
            <ReviewIdentity
              assetId={id}
              observation={review}
              done={async () => {
                await cache.invalidateQueries({ queryKey: ["cmdb"] });
                setReview(undefined);
              }}
            />
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
