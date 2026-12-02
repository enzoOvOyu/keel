import { Button } from "@keel/ui/components/button";
import { DateValue, ErrorNotice } from "../admin/common";
import type { Scope, Words } from "./ExecutionShared";

import { Link, useSearchParams } from "@/routing";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
export function RunResults({
  flow,
  scope,
  cacheKey,
  w,
}: {
  flow: string;
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
}) {
  const [params, setParams] = useSearchParams();
  const summary = useQuery({
    queryKey: [...cacheKey, "implementation-flow", flow],
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}", {
          signal,
          params: {
            path: { batch_id: flow },
            header: { "X-Project-ID": scope.project },
            query: { limit: 100, view: "directory" },
          },
        })
        .then(unwrap),
    refetchInterval: (query) => {
      const counts = query.state.data?.progress?.counts;
      return counts && counts.completed === counts.total ? false : 5000;
    },
  });
  const entries = summary.data?.progress?.items ?? [];
  const device = params.get("device") ?? entries[0]?.target_id;
  const record = useQuery({
    queryKey: [...cacheKey, "implementation-unit", flow, device],
    enabled: !!device,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/{batch_id}/record", {
          signal,
          params: {
            path: { batch_id: flow },
            header: { "X-Project-ID": scope.project },
            query: { unit_id: device },
          },
        })
        .then(unwrap),
    refetchInterval: (query) =>
      query.state.data?.unit?.completed ? false : 5000,
  });
  const unit = record.data?.unit;
  const result = unit?.script_output?.data as
    | {
        verified?: boolean;
        steps?: {
          index: number;
          kind: string;
          subject?: string;
          status: string;
          started_at: string;
          ended_at: string;
          readback?: string;
          error?: string;
        }[];
      }
    | undefined;
  return (
    <div className="space-y-3">
      <ErrorNotice error={summary.error || record.error} />
      <div className="grid gap-3 lg:grid-cols-[15rem_minmax(0,1fr)]">
        <aside className="max-h-[32rem] overflow-auto rounded-lg border bg-card p-2">
          {entries.map((item) => (
            <Button
              key={item.target_id}
              size="sm"
              className="w-full justify-between"
              variant={device === item.target_id ? "secondary" : "ghost"}
              onClick={() =>
                setParams((previous) => {
                  const next = new URLSearchParams(previous);
                  next.set("device", item.target_id);
                  return next;
                })
              }
            >
              {item.label}
              <span>{item.status}</span>
            </Button>
          ))}
        </aside>
        <section className="min-w-0 space-y-3 rounded-lg border bg-card p-4">
          {unit && (
            <>
              <h2 className="font-semibold">{unit.label}</h2>
              <div className="flex flex-wrap gap-4 text-sm">
                <span>{unit.status}</span>
                {unit.started_at && <DateValue value={unit.started_at} />}–
                {unit.ended_at && <DateValue value={unit.ended_at} />}
                <span>
                  {w("退出码", "Exit code")} {unit.exit_code ?? "—"}
                </span>
                {result && (
                  <strong>
                    {result.verified
                      ? w("配置已核验", "Configuration verified")
                      : w("配置有未通过项", "Configuration issues")}
                  </strong>
                )}
              </div>
              {unit.error && <p className="text-destructive">{unit.error}</p>}
              {result?.steps?.map((step) => (
                <article key={step.index} className="border-t pt-2 text-sm">
                  <header className="flex flex-wrap gap-3">
                    <strong>
                      {[step.subject, step.kind].filter(Boolean).join(" · ")}
                    </strong>
                    <span>{step.status}</span>
                    <DateValue value={step.started_at} />
                    <DateValue value={step.ended_at} />
                  </header>
                  <pre className="overflow-auto whitespace-pre-wrap text-xs">
                    {step.readback ?? step.error}
                  </pre>
                </article>
              ))}
            </>
          )}
          <Button asChild variant="link">
            <Link
              to={"/flows/jobs/" + flow + (device ? "?device=" + device : "")}
            >
              {w("查看 Flows 日志与产物", "Flows logs and artifacts")}
            </Link>
          </Button>
        </section>
      </div>
    </div>
  );
}
