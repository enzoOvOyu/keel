import { useMemo, useState } from "react";
import { useInfiniteQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Badge } from "@keel/ui/components/badge";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { Loader2, Search } from "lucide-react";
import { newPlanningID, planningHeaders } from "./interactive-api";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
type Rack = components["schemas"]["KickoffInteractiveRackResource"];
export function ProjectRackReuse({
  open,
  onOpenChange,
  onCloseFocus,
  current,
  onApply,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  onCloseFocus: () => void;
  current: Rack[];
  onApply: (resources: Rack[]) => void;
}) {
  const { t } = useTranslation();
  const tr = (k: string, options?: { count: number }) =>
    t("interactive." + k, options || {});
  const scope = useEngineering();
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [selection, setSelection] = useState<Set<string>>(() => new Set());
  const [projectCapacity, setProjectCapacity] = useState(true);
  const existing = useInfiniteQuery({
    queryKey: [
      "interactive",
      scope.data?.project_id,
      scope.data?.deployment_id,
      "reuse-racks",
      query,
    ],
    enabled: open && !!scope.data?.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          signal,
          params: {
            query: {
              project_id: scope.data!.project_id || undefined,
              asset_type: "rack",
              q: query || undefined,
              limit: 50,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const rows = useMemo(
    () => existing.data?.pages.flatMap((p) => p.items) || [],
    [existing.data],
  );
  const loadedSelected = rows.filter((r) => selection.has(r.ci_id)).length;
  const reuse = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/interactive/resources/reuse", {
          params: { header: planningHeaders() },
          headers: { ...csrfHeaders(), "Idempotency-Key": newPlanningID() },
          body: {
            rack_ids: [...selection],
            plan_registered_capacity: projectCapacity,
          },
        }),
      ),
    onSuccess: (data) => {
      onApply(data.resources);
      setSelection(new Set());
      onOpenChange(false);
    },
  });
  const toggle = (id: string) =>
    setSelection((old) => {
      const next = new Set(old);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="sm:max-w-2xl"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          onCloseFocus();
        }}
      >
        <DialogHeader>
          <DialogTitle>{tr("reuseProjectRacks")}</DialogTitle>
          <DialogDescription>{tr("reuseRackHint")}</DialogDescription>
        </DialogHeader>
        <div className="flex gap-2">
          <Input
            aria-label={tr("searchRacks")}
            placeholder={tr("searchRacks")}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                setQuery(search.trim());
              }
            }}
          />
          <Button
            type="button"
            variant="outline"
            onClick={() => setQuery(search.trim())}
          >
            <Search className="size-4" />
            {tr("search")}
          </Button>
        </div>
        <div className="overflow-hidden rounded-lg border">
          <div className="flex items-center justify-between bg-muted/50 px-3 py-2 text-xs">
            <label className="flex items-center gap-2">
              <Checkbox
                aria-label={tr("selectLoadedRacks")}
                checked={
                  rows.length > 0 && loadedSelected === rows.length
                    ? true
                    : loadedSelected
                      ? "indeterminate"
                      : false
                }
                disabled={!rows.length || reuse.isPending}
                onCheckedChange={(checked) =>
                  setSelection((old) => {
                    const next = new Set(old);
                    for (const r of rows) {
                      if (checked === true) next.add(r.ci_id);
                      else next.delete(r.ci_id);
                    }
                    return next;
                  })
                }
              />
              {tr("selectLoadedRacks")} · {rows.length}
            </label>
            <span>{tr("selectedRacks", { count: selection.size })}</span>
          </div>
          <div className="max-h-72 overflow-auto">
            {rows.map((r) => {
              const present = current.some(
                (item) => item.rack_ci_id === r.ci_id,
              );
              return (
                <label
                  key={r.ci_id}
                  className="flex cursor-pointer items-center gap-3 border-t px-3 py-3 text-sm transition-colors hover:bg-accent/30 has-[[data-state=checked]]:bg-primary/5"
                >
                  <Checkbox
                    checked={selection.has(r.ci_id)}
                    disabled={reuse.isPending}
                    aria-label={r.display_name}
                    onCheckedChange={() => toggle(r.ci_id)}
                  />
                  <div className="min-w-0 flex-1">
                    <div className="font-medium">{r.display_name}</div>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                      {r.model_name ||
                        r.source_details?.model_name ||
                        (r.model_revision_id
                          ? tr("linkedModel")
                          : tr("unlinkedModel"))}
                    </p>
                  </div>
                  {present && (
                    <Badge variant="secondary">{tr("alreadyPlanned")}</Badge>
                  )}
                </label>
              );
            })}
            {existing.isPending && (
              <div className="p-8 text-center">
                <Loader2 className="mx-auto size-5 animate-spin" />
              </div>
            )}
            {!existing.isPending && !rows.length && (
              <p className="p-8 text-center text-sm text-muted-foreground">
                {tr("noProjectRacks")}
              </p>
            )}
          </div>
          {existing.hasNextPage && (
            <Button
              type="button"
              variant="ghost"
              className="w-full"
              disabled={existing.isFetchingNextPage}
              onClick={() => void existing.fetchNextPage()}
            >
              {tr("loadMore")}
            </Button>
          )}
        </div>
        <label className="flex items-start gap-2 text-sm">
          <Checkbox
            className="mt-0.5"
            checked={projectCapacity}
            onCheckedChange={(v) => setProjectCapacity(v === true)}
          />
          <span>
            {tr("registeredPlanningCapacity")}
            <span className="mt-1 block text-xs text-muted-foreground">
              {tr("registeredPlanningHint")}
            </span>
          </span>
        </label>
        <ErrorNotice error={existing.error || reuse.error} />
        <div className="flex justify-end gap-2">
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            {tr("cancel")}
          </Button>
          <Button
            type="button"
            disabled={!selection.size || reuse.isPending}
            onClick={() => reuse.mutate()}
          >
            {reuse.isPending && <Loader2 className="size-4 animate-spin" />}
            {tr("reuseSelectedRacks", { count: selection.size })}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
