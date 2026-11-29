import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useInfiniteQuery } from "@tanstack/react-query";
import {
  Check,
  ChevronDown,
  History,
  Loader2,
  RotateCcw,
  RefreshCw,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Dialog,
  DialogContent,
  DialogTrigger,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { DateValue, ErrorNotice } from "../admin/common";
import type { S, useTopologySource } from "./query";
import type { SetView } from "./shared";
import { topologySnapshotChange } from "./state-model";

export function snapshotPublication(
  source: ReturnType<typeof useTopologySource>,
  context?: S["TopologyContext"],
) {
  if (
    context?.fabric_delivery &&
    source.source.stage === "network_implementation"
  )
    return context.network_implementation === "partial"
      ? "partialDelivery"
      : "availableDelivery";
  if (context?.provision_delivery && source.source.stage === "installed")
    return context.installed === "partial"
      ? "partialDelivery"
      : "availableDelivery";
  if (context?.release_id) return "published";
  if (source.release.isSuccess && !source.source.release_id)
    return "unpublished";
  return "snapshotPublicationUnknown";
}

export function SnapshotSwitcher({
  source,
  context,
  set,
}: {
  source: ReturnType<typeof useTopologySource>;
  context?: S["TopologyContext"];
  set: SetView;
}) {
  const { t, i18n } = useTranslation();
  const [open, setOpen] = useState(false);
  const current = source.scenario.data?.cmdb_revision_id;
  const selected = source.source.cmdb_revision_id;
  const isCurrent = !!current && current === selected;
  const snapshots = useInfiniteQuery({
    queryKey: [
      ...source.key.slice(0, 6),
      "snapshot-list",
      source.source.project_id,
      source.source.deployment_id,
    ],
    enabled: open && !!source.source.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/cmdb/revisions", {
          params: {
            query: {
              project_id: source.source.project_id,
              deployment_id: source.source.deployment_id,
              limit: 20,
              cursor: pageParam,
            },
          },
          signal,
        }),
      ),
    getNextPageParam: (page) =>
      page.has_more ? (page.next_cursor ?? undefined) : undefined,
    staleTime: 0,
    retry: false,
  });
  const choose = (revision: string) => {
    set(
      topologySnapshotChange(
        new URLSearchParams(window.location.search),
        revision,
      ),
    );
    setOpen(false);
  };
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <div className="ml-auto flex flex-wrap items-center justify-end gap-2">
        {selected && (
          <Badge variant="outline">
            {t(
              "topo." +
                (context?.working_view
                  ? "workingSnapshot"
                  : source.source.stage !== "planning"
                    ? "snapshotViewing"
                    : isCurrent
                      ? "snapshotCurrent"
                      : current
                        ? "snapshotHistory"
                        : "snapshotViewing"),
            )}
          </Badge>
        )}
        <DialogTrigger asChild>
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              if (source.canReadReleases) void source.scenario.refetch();
            }}
            disabled={!source.source.project_id}
            aria-label={t("topo.snapshotSwitch")}
          >
            <History className="size-4" />
            {context ? (
              <time dateTime={context.known_at}>
                {new Date(context.known_at).toLocaleString(
                  i18n.resolvedLanguage,
                )}
              </time>
            ) : (
              t("topo.snapshotSwitch")
            )}
            <ChevronDown className="size-3.5" />
          </Button>
        </DialogTrigger>
        {current && (
          <Button
            size="sm"
            variant="ghost"
            disabled={source.scenario.isFetching}
            onClick={async () => {
              const result = await source.scenario.refetch();
              if (!result.error && result.data?.cmdb_revision_id)
                choose(result.data.cmdb_revision_id);
            }}
          >
            {isCurrent ? (
              <RefreshCw className="size-4" />
            ) : (
              <RotateCcw className="size-4" />
            )}
            {t(isCurrent ? "topo.refresh" : "topo.snapshotReturn")}
          </Button>
        )}
      </div>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t("topo.snapshotSwitch")}</DialogTitle>
          <DialogDescription>{t("topo.snapshotHelp")}</DialogDescription>
        </DialogHeader>
        {selected && (
          <div className="flex flex-wrap items-center gap-2 rounded-lg bg-muted/40 px-3 py-2 text-xs">
            <span>{t("topo.snapshotViewing")}</span>
            <code>{selected.slice(0, 8)}</code>
            <Badge variant="outline">
              {t("topo." + snapshotPublication(source, context))}
            </Badge>
          </div>
        )}
        <ErrorNotice
          error={snapshots.error}
          retry={() => void snapshots.refetch()}
        />
        <ErrorNotice
          error={source.scenario.error}
          retry={() => void source.scenario.refetch()}
        />
        <ErrorNotice
          error={source.release.error}
          retry={() => void source.release.refetch()}
        />
        <div className="max-h-[55vh] space-y-2 overflow-y-auto">
          {snapshots.isPending && <Skeleton className="h-28" />}
          {snapshots.data?.pages
            .flatMap((page) => page.items)
            .map((snapshot) => {
              const id = snapshot.cmdb_revision.revision_id;
              return (
                <Button
                  key={id}
                  variant="ghost"
                  className="h-auto w-full justify-start gap-3 border px-3 py-3 text-left whitespace-normal"
                  onClick={() => choose(id)}
                  aria-pressed={selected === id}
                >
                  <History className="size-4 shrink-0 text-muted-foreground" />
                  <span className="min-w-0 flex-1 space-y-1">
                    <span className="flex flex-wrap items-center gap-2 font-medium">
                      <DateValue value={snapshot.known_at} />
                      {id === current && (
                        <Badge variant="secondary">
                          {t("topo.snapshotCurrent")}
                        </Badge>
                      )}
                    </span>
                    <span className="flex flex-wrap gap-3 text-xs text-muted-foreground">
                      <span>
                        {t("topo.snapshotAssets", {
                          count: snapshot.asset_count,
                        })}
                      </span>
                      <span>
                        {t("topo.snapshotEffective")}{" "}
                        <DateValue value={snapshot.valid_at} />
                      </span>
                      <code>{id.slice(0, 8)}</code>
                    </span>
                  </span>
                  {selected === id && (
                    <Check className="size-4 shrink-0 text-primary" />
                  )}
                </Button>
              );
            })}
          {snapshots.isSuccess && !snapshots.data.pages[0].items.length && (
            <p className="py-8 text-center text-sm text-muted-foreground">
              {t("topo.snapshotEmpty")}
            </p>
          )}
        </div>
        {snapshots.hasNextPage && (
          <Button
            variant="outline"
            disabled={snapshots.isFetchingNextPage}
            onClick={() => void snapshots.fetchNextPage()}
          >
            {snapshots.isFetchingNextPage && (
              <Loader2 className="size-4 animate-spin" />
            )}
            {t("topo.snapshotMore")}
          </Button>
        )}
      </DialogContent>
    </Dialog>
  );
}
