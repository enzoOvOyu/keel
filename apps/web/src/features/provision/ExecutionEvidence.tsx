import { useQuery } from "@tanstack/react-query";
import { ArrowUpRight } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Link } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import type { Words } from "./ExecutionShared";
export function RelatedFlows({
  project,
  cacheKey,
  text,
  suffix,
  label,
  timeline,
  batch,
  device,
  w,
}: {
  project: string;
  cacheKey: unknown[];
  text: string;
  suffix?: string;
  label?: string;
  timeline?: boolean;
  batch?: string;
  device?: string;
  w: Words;
}) {
  const flows = useQuery({
    queryKey: [...cacheKey, "related-flows", text],
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { q: text, limit: 25 },
          },
        })
        .then(unwrap),
  });
  const items =
    flows.data?.items.filter(
      (item) =>
        item.caller_module === "provision" &&
        (!batch ||
          item.business_ref === "provision/batches/" + batch + (suffix ?? "")),
    ) ?? [];
  const timelineBatch = timeline && device ? items[0]?.batch_id : undefined;
  const record = useQuery({
    queryKey: [...cacheKey, "install-report", timelineBatch, device],
    enabled: !!timelineBatch,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}/record", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { batch_id: timelineBatch! },
            query: { unit_id: device },
          },
        })
        .then(unwrap),
  });
  const report = record.data?.unit?.script_output;
  const events = report?.data.events;
  if (flows.isPending) return <Skeleton className="h-10" />;
  if (flows.error)
    return <ErrorNotice error={flows.error} retry={() => flows.refetch()} />;
  if (!items.length) return null;
  return (
    <section className="rounded-xl border bg-card px-4 py-3">
      <h2 className="text-sm font-semibold">{label ?? text}</h2>
      <ErrorNotice error={record.error} retry={() => record.refetch()} />
      {timelineBatch && record.isPending && <Skeleton className="mt-3 h-16" />}
      {report?.schema_version === "provision.pxe.simulation.v1" &&
        Array.isArray(events) && (
          <ol className="mt-3 space-y-3 border-l pl-3 text-sm">
            {events.map(
              (
                event: {
                  step?: string;
                  attempt?: number;
                  at?: string;
                  message?: string;
                },
                index,
              ) => (
                <li key={String(event.at) + index}>
                  <div className="text-xs text-muted-foreground">
                    <DateValue value={event.at} /> · {w("尝试", "Attempt")}{" "}
                    {event.attempt}
                  </div>
                  <p>{event.message ?? event.step}</p>
                </li>
              ),
            )}
          </ol>
        )}
      <ul className="mt-2 divide-y">
        {items.map((item) => (
          <li
            key={item.batch_id}
            className="flex flex-wrap items-center justify-between gap-2 py-2 text-sm"
          >
            <span>{item.name}</span>
            <Button size="sm" variant="ghost" asChild>
              <Link
                to={
                  "/flows/jobs/" +
                  item.batch_id +
                  (device ? "?device=" + device : "")
                }
              >
                {w("查看执行与日志", "View execution and logs")}{" "}
                <ArrowUpRight />
              </Link>
            </Button>
          </li>
        ))}
      </ul>
    </section>
  );
}

export function HandoverPreviews({
  project,
  cacheKey,
  w,
}: {
  project: string;
  cacheKey: unknown[];
  w: Words;
}) {
  return (
    <RelatedFlows
      project={project}
      cacheKey={cacheKey}
      text="交付预演"
      label={w("交付预演（模拟）", "Handover previews (simulated)")}
      w={w}
    />
  );
}
