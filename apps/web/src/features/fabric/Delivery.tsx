import { useState } from "react";
import {
  useMutation,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Badge } from "@keel/ui/components/badge";
import { ErrorNotice, DateValue } from "../admin/common";
import { Link } from "@/routing";

import { useEngineering } from "../project/context";
type S = components["schemas"];
export function Delivery({
  workspace,
  planRevision,
  selected,
  changesetId,
  queryKey,
}: {
  workspace: S["FabricWorkspace"];
  planRevision: number;
  selected: string[];
  changesetId?: string;
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("en") ? en : zh;

  const cache = useQueryClient();
  const engineering = useEngineering();
  const [chosen, setChosen] = useState<string[]>(
    changesetId ? [changesetId] : [],
  );
  const changes = useInfiniteQuery({
    queryKey: [...queryKey, "delivery-changes"],
    enabled: !changesetId,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/configuration/changesets", {
          signal,
          params: { query: { limit: 50, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const deliveries = useInfiniteQuery({
    queryKey: [...queryKey, "deliveries"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/deliveries", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const finish = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/deliveries", {
          params: { header: csrfHeaders() },
          headers: {
            "Idempotency-Key": crypto.randomUUID(),
          },
          body: {
            workspace_revision: workspace.revision,
            plan_revision: planRevision,
            asset_ids: selected,
            changeset_ids: chosen,
            reason: w(
              "确认所选设备适用实施与实际核查完成",
              "Confirm applicable implementation and actual checks for the selected devices",
            ),
          },
        })
        .then(unwrap),
    onSuccess: () => {
      setChosen([]);
      void cache.invalidateQueries({ queryKey: ["fabric"] });
      void cache.invalidateQueries({ queryKey: ["cmdb"] });
      void cache.invalidateQueries({ queryKey: ["topology"] });
    },
  });
  const candidates =
    changes.data?.pages
      .flatMap((p) => p.items)
      .filter(
        (c) =>
          c.workspace_revision === workspace.revision &&
          c.plan_revision === planRevision &&
          c.applied_count > 0,
      ) || [];
  return (
    <section className="space-y-4 rounded-xl border bg-card p-5">
      <div className="flex items-center justify-between gap-4">
        <div>
          <h3 className="font-semibold">
            {changesetId
              ? w("确认本次交付", "Confirm this delivery")
              : w("网络实施交付", "Network implementation delivery")}
          </h3>
          <p className="mt-1 text-sm text-muted-foreground">
            {changesetId
              ? `${selected.length} ${w("台设备", "devices")} · ${w("实施方案", "Plan")} r${planRevision}`
              : w(
                  "选择已核查的配置记录，完成当前选定设备并保存实际工程快照。",
                  "Select checked changes to complete the selected devices and pin an actual engineering snapshot.",
                )}
          </p>
        </div>
        <Button
          disabled={
            !engineering.data?.permissions.includes("fabric.configure") ||
            !selected.length ||
            !chosen.length ||
            !planRevision ||
            finish.isPending
          }
          onClick={() => finish.mutate()}
        >
          {finish.isPending
            ? w("正在保存…", "Saving…")
            : w(
                `完成选定 ${selected.length} 台设备`,
                `Complete ${selected.length} devices`,
              )}
        </Button>
      </div>
      <ErrorNotice error={changes.error || deliveries.error || finish.error} />
      {!selected.length && (
        <Button variant="ghost" size="sm" asChild>
          <Link to="/fabric/devices">
            {w("先选择本次实施设备", "Select implementation devices")}
          </Link>
        </Button>
      )}
      <div className="flex flex-wrap gap-2">
        {!changesetId &&
          candidates.map((c) => (
            <label
              key={c.changeset_id}
              className="flex cursor-pointer items-center gap-2 rounded-lg border px-3 py-2 text-sm hover:bg-muted/40"
            >
              <Checkbox
                checked={chosen.includes(c.changeset_id)}
                onCheckedChange={(v) =>
                  setChosen(
                    v
                      ? [...chosen, c.changeset_id]
                      : chosen.filter((id) => id !== c.changeset_id),
                  )
                }
              />
              <span>
                {c.profile_name} · r{c.profile_revision}
              </span>
              <Badge variant="secondary">
                {c.applied_count}/{c.target_count}
              </Badge>
              <DateValue value={c.created_at} />
            </label>
          ))}
      </div>
      {changes.hasNextPage && (
        <Button
          variant="ghost"
          disabled={changes.isFetchingNextPage}
          onClick={() => void changes.fetchNextPage()}
        >
          {w("更多配置记录", "More changes")}
        </Button>
      )}
      <div className="divide-y">
        {deliveries.data?.pages
          .flatMap((p) => p.items)
          .map((d) => (
            <div
              key={d.delivery_id}
              className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
            >
              <div className="flex items-center gap-3">
                <Badge>{w("网络实施完成", "Network complete")}</Badge>
                <span>
                  {d.asset_ids.length} {w("台设备", "devices")}
                </span>
                <DateValue value={d.created_at} />
              </div>
              <Button variant="outline" size="sm" asChild>
                <Link
                  to={`/topology/fabric?revision=${d.cmdb_revision.revision_id}&stage=network_implementation&fabric_delivery_id=${d.delivery_id}`}
                >
                  {w("查看实际网络架构", "View actual network architecture")}
                </Link>
              </Button>
            </div>
          ))}
      </div>
      {deliveries.hasNextPage && (
        <Button variant="ghost" onClick={() => void deliveries.fetchNextPage()}>
          {w("更多交付记录", "More deliveries")}
        </Button>
      )}
    </section>
  );
}
