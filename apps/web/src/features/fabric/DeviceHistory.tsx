import { useInfiniteQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useLocation } from "@/routing";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Badge } from "@keel/ui/components/badge";
import { DateValue, ErrorNotice } from "../admin/common";
import { AssetHistory } from "../cmdb/AssetHistory";
import type { W } from "./planPresentation";
import { activityLabel } from "./DeviceWorkbench";

type S = components["schemas"];
type RecordKind = S["FabricDeviceHistoryRecord"]["kind"];
const kinds: Record<RecordKind, [string, string]> = {
  discovery: ["设备发现", "Discovery"],
  ztp: ["设备接入", "ZTP"],
  configuration: ["配置变更", "Configuration"],
  readback: ["只读回采批次", "Read-only collection batch"],
};

function followingDay(value: string) {
  const date = new Date(`${value}T00:00:00Z`);
  date.setUTCDate(date.getUTCDate() + 1);
  return date.toISOString();
}

export function DeviceHistory({
  id,
  queryKey,
  execution,
  w,
}: {
  id: string;
  queryKey: unknown[];
  execution: boolean;
  w: W;
}) {
  const location = useLocation();
  const [{ from, to }, setDates] = useState({ from: "", to: "" });
  const [kind, setKind] = useState<RecordKind | "">("");
  const invalidRange = !!from && !!to && from > to;
  const records = useInfiniteQuery({
    queryKey: [...queryKey, "device-history", id, kind, from, to],
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/devices/{asset_id}/history", {
          signal,
          params: {
            path: { asset_id: id },
            query: {
              kind: kind || undefined,
              cursor: pageParam,
              limit: 25,
              from: from ? `${from}T00:00:00Z` : undefined,
              to: to ? followingDay(to) : undefined,
            },
          },
        })
        .then(unwrap),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next_cursor,
    enabled: !invalidRange,
    retry: false,
  });
  const items = records.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <div className="space-y-4">
      <section className="space-y-4 rounded-xl border bg-card p-5">
        <div className="flex flex-wrap items-end justify-between gap-3">
          <h3 className="font-semibold">
            {execution
              ? w("设备执行记录", "Device executions")
              : w("Fabric 实施记录", "Fabric implementation records")}
          </h3>
          <div className="flex flex-wrap items-end gap-3">
            <label className="text-xs text-muted-foreground">
              {w("记录类型", "Record type")}
              <select
                className="mt-1 block h-9 rounded-md border bg-background px-2 text-sm text-foreground"
                value={kind}
                onChange={(e) => setKind(e.target.value as RecordKind | "")}
              >
                <option value="">{w("全部", "All")}</option>
                {Object.entries(kinds).map(([value, label]) => (
                  <option key={value} value={value}>
                    {w(...label)}
                  </option>
                ))}
              </select>
            </label>
            <label className="text-xs text-muted-foreground">
              {w("起始日期 UTC", "From date UTC")}
              <Input
                className="mt-1"
                type="date"
                value={from}
                onChange={(e) => setDates({ from: e.target.value, to })}
              />
            </label>
            <label className="text-xs text-muted-foreground">
              {w("截止日期 UTC", "To date UTC")}
              <Input
                className="mt-1"
                type="date"
                value={to}
                onChange={(e) => setDates({ from, to: e.target.value })}
              />
            </label>
          </div>
        </div>
        {invalidRange ? (
          <p role="alert" className="text-sm text-destructive">
            {w(
              "截止日期须等于或晚于起始日期。",
              "The end date must be on or after the start date.",
            )}
          </p>
        ) : (
          <>
            <ErrorNotice
              error={records.error}
              retry={() => void records.refetch()}
            />
            {records.isPending && <Skeleton className="h-32" />}
            {!items.length && records.isSuccess && (
              <p className="text-sm text-muted-foreground">
                {w("当前范围内没有记录。", "No records in the selected range.")}
              </p>
            )}
            {items.map((item) => {
              const params = new URLSearchParams(location.search);
              params.set("changeset", item.reference_id);
              params.set("device_view", "configuration");
              return (
                <article
                  key={item.record_key}
                  className="space-y-2 border-t pt-3 text-sm"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium">
                        {w(...kinds[item.kind])}
                      </span>
                      <Badge variant="outline">
                        {activityLabel(item.status, w)}
                      </Badge>
                    </div>
                    <span className="text-xs text-muted-foreground">
                      {item.kind === "readback"
                        ? w("关联变更创建", "ChangeSet created")
                        : w("业务记录创建", "Record created")}{" "}
                      · <DateValue value={item.created_at} />
                    </span>
                  </div>
                  {item.message && (
                    <p className="text-muted-foreground">{item.message}</p>
                  )}
                  <details className="text-xs text-muted-foreground">
                    <summary className="cursor-pointer">
                      {w("记录与证据", "Record and evidence")}
                    </summary>
                    <dl className="mt-2 grid gap-2 sm:grid-cols-2">
                      <div>
                        <dt>{w("引用", "Reference")}</dt>
                        <dd className="break-all font-mono">
                          {item.reference_id}
                        </dd>
                      </div>
                      <div>
                        <dt>
                          {w(
                            "工作区和方案版本",
                            "Workspace and plan revisions",
                          )}
                        </dt>
                        <dd>
                          r{item.workspace_revision}
                          {item.plan_revision !== undefined
                            ? ` / r${item.plan_revision}`
                            : ""}
                        </dd>
                      </div>
                      {item.observed_at && (
                        <div>
                          <dt>{w("观测时间", "Observed at")}</dt>
                          <dd>
                            <DateValue value={item.observed_at} />
                          </dd>
                        </div>
                      )}
                      {item.created_by && (
                        <div>
                          <dt>{w("操作者", "Actor")}</dt>
                          <dd className="break-all font-mono">
                            {item.created_by}
                          </dd>
                        </div>
                      )}
                      {item.approved_by && (
                        <div>
                          <dt>{w("审批人", "Approved by")}</dt>
                          <dd className="break-all font-mono">
                            {item.approved_by}
                          </dd>
                        </div>
                      )}
                      {item.evidence_ref && (
                        <div>
                          <dt>{w("证据引用", "Evidence reference")}</dt>
                          <dd className="break-all font-mono">
                            {item.evidence_ref}
                          </dd>
                        </div>
                      )}
                    </dl>
                  </details>
                  <div className="flex flex-wrap gap-x-4 gap-y-2 text-xs text-primary">
                    {(item.kind === "configuration" ||
                      item.kind === "readback") && (
                      <Link
                        className="hover:underline"
                        to={`${location.pathname}?${params}`}
                      >
                        {w("打开配置核对", "Open configuration evidence")}
                      </Link>
                    )}
                    {item.kind === "ztp" && (
                      <Link
                        className="hover:underline"
                        to={`/fabric/ztp?ztp_batch=${item.reference_id}`}
                      >
                        {w("打开接入批次", "Open ZTP batch")}
                      </Link>
                    )}
                    {item.flows_batch_id && (
                      <Link
                        className="hover:underline"
                        to={`/flows/jobs/${item.flows_batch_id}?record=run&device=${id}`}
                      >
                        {w(
                          "打开设备执行与日志",
                          "Open device execution and logs",
                        )}
                      </Link>
                    )}
                    {!item.flows_batch_id && item.execution_id && (
                      <Link
                        className="hover:underline"
                        to={`/flows/executions/${item.execution_id}`}
                      >
                        {w("打开历史执行", "Open historical execution")}
                      </Link>
                    )}
                  </div>
                </article>
              );
            })}
            {records.hasNextPage && (
              <Button
                variant="outline"
                size="sm"
                disabled={records.isFetchingNextPage}
                onClick={() => void records.fetchNextPage()}
              >
                {w("加载更多记录", "Load more records")}
              </Button>
            )}
          </>
        )}
      </section>
      {!execution && <AssetHistory id={id} readOnly />}
    </div>
  );
}
