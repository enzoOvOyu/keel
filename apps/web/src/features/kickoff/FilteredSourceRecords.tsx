import { useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ChevronDown } from "lucide-react";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@keel/ui/components/collapsible";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { api, unwrap } from "@keel/api-client/index";

type Candidate = components["schemas"]["KickoffCandidate"];
type Words = (zh: string, en: string) => string;
const group = "AUXILIARY_SOURCE_FILTERED";

export function sourceFilterLabel(reason: string, w: Words) {
  switch (reason) {
    case "placeholder":
      return w("空白或占位内容", "Blank or placeholder");
    case "repeated_header":
      return w("重复表头", "Repeated headers");
    case "layout_calculation":
      return w("布局中间计算", "Intermediate layout calculation");
    default:
      return w("排版或辅助说明", "Formatting or supporting annotation");
  }
}

export function FilteredSourceRecords({
  importId,
  count,
  reviewRevision,
  queryKey,
  inspect,
}: {
  importId: string;
  count: number;
  reviewRevision: number | undefined;
  queryKey: unknown[];
  inspect: (candidate: Candidate) => void;
}) {
  const { i18n } = useTranslation();
  const w: Words = (zh, en) => (i18n.language.startsWith("zh") ? zh : en);
  const [open, setOpen] = useState(false);
  const records = useInfiniteQuery({
    queryKey: [...queryKey, importId, group, reviewRevision],
    enabled: open && count > 0,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/candidates", {
          signal,
          params: {
            path: { importId },
            query: { limit: 25, cursor: pageParam, issue_group_id: group },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  if (!count) return null;
  return (
    <Collapsible
      open={open}
      onOpenChange={setOpen}
      className="rounded-xl border bg-card"
    >
      <CollapsibleTrigger asChild>
        <Button
          variant="ghost"
          className="group h-auto w-full justify-between gap-4 px-4 py-3 text-left"
        >
          <span>
            {w("已过滤的辅助信息", "Filtered source material")} ·{" "}
            {count.toLocaleString()}
          </span>
          <ChevronDown className="size-4 text-muted-foreground group-data-[state=open]:rotate-180" />
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent className="border-t px-4 py-2">
        {records.isPending && <Skeleton className="my-2 h-12" />}
        <ErrorNotice
          error={records.error}
          retry={() => void records.refetch()}
        />
        <ul className="divide-y">
          {records.data?.pages
            .flatMap((page) => page.items)
            .map((item) => {
              const location = item.content.field_evidence
                .map(
                  (entry) => entry.resolved_locator as Record<string, unknown>,
                )
                .find((locator) => locator.sheet || locator.row);
              const attributes = item.content.attributes as Record<
                string,
                unknown
              >;
              const coordinate = location?.cell_range ?? location?.row;
              return (
                <li
                  key={item.candidate_id}
                  className="flex items-center justify-between gap-3 py-2"
                >
                  <div className="min-w-0 text-sm">
                    <p>
                      {sourceFilterLabel(
                        String(attributes.source_filter_reason),
                        w,
                      )}
                    </p>
                    {location && (
                      <p className="truncate text-xs text-muted-foreground">
                        {[location.sheet, coordinate]
                          .filter(Boolean)
                          .map(String)
                          .join(" · ")}
                      </p>
                    )}
                  </div>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => inspect(item)}
                  >
                    {w("查看原文", "View source")}
                  </Button>
                </li>
              );
            })}
        </ul>
        {records.hasNextPage && (
          <Button
            variant="ghost"
            disabled={records.isFetchingNextPage}
            onClick={() => void records.fetchNextPage()}
          >
            {w("加载更多", "Load more")}
          </Button>
        )}
      </CollapsibleContent>
    </Collapsible>
  );
}
