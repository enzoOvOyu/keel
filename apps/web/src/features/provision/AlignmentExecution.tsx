import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowUpRight, Terminal } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Link } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import type { Scope, Target, Words } from "./ExecutionShared";
import "../flows/batchI18n";

export function AlignmentExecution({
  cacheKey,
  scope,
  target,
  w,
}: {
  cacheKey: unknown[];
  scope: Scope;
  target: Target;
  w: Words;
}) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const flow = target.baseline?.flow_batch_id;
  const canRead = scope.permissions.includes("autojobs.execution.read");
  const record = useQuery({
    queryKey: [
      ...cacheKey,
      "alignment-run",
      flow,
      target.asset_id,
      target.baseline?.state,
    ],
    enabled: expanded && !!flow && canRead,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}/record", {
          signal,
          params: {
            header: { "X-Project-ID": scope.project },
            path: { batch_id: flow! },
            query: { unit_id: target.asset_id },
          },
        })
        .then(unwrap),
    refetchInterval: target.baseline?.state === "pending" ? 5000 : false,
  });
  if (!flow || !canRead) return null;
  const unit = record.data?.unit;
  const task =
    "/flows/jobs/" +
    flow +
    "?" +
    new URLSearchParams({ device: target.asset_id, record: "run" });

  return (
    <div className="border-t pt-3">
      <Button
        size="sm"
        variant="ghost"
        aria-expanded={expanded}
        onClick={() => setExpanded(!expanded)}
      >
        <Terminal /> {w("本次采集记录", "Collection run")}
      </Button>
      {expanded && (
        <div className="space-y-2 px-2 pt-2 text-sm">
          <ErrorNotice error={record.error} retry={() => record.refetch()} />
          {record.isPending && (
            <span className="text-muted-foreground">
              {w("读取执行结果…", "Reading run result…")}
            </span>
          )}
          {unit && (
            <dl className="flex flex-wrap gap-x-5 gap-y-2">
              <div>
                <dt className="text-xs text-muted-foreground">
                  {w("结果", "Result")}
                </dt>
                <dd>{t("batch.status." + unit.status)}</dd>
              </div>
              {unit.started_at && (
                <div>
                  <dt className="text-xs text-muted-foreground">
                    {w("开始时间", "Started")}
                  </dt>
                  <dd>
                    <DateValue value={unit.started_at} />
                  </dd>
                </div>
              )}
              {unit.ended_at && (
                <div>
                  <dt className="text-xs text-muted-foreground">
                    {w("结束时间", "Finished")}
                  </dt>
                  <dd>
                    <DateValue value={unit.ended_at} />
                  </dd>
                </div>
              )}
            </dl>
          )}
          {unit?.error && (
            <p className="break-words text-destructive">{unit.error}</p>
          )}
          <Button asChild size="sm" variant="link" className="px-0">
            <Link to={task}>
              {w("打开 Flows 日志", "Open Flows logs")} <ArrowUpRight />
            </Link>
          </Button>
        </div>
      )}
    </div>
  );
}
