import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectItem,
  SelectValue,
} from "@keel/ui/components/select";
import { Link, projectFromURL, useSearchParams } from "@/routing";
import { RefreshCw } from "lucide-react";
import { Collection, DateValue, Field } from "../admin/common";
import { WBHeader } from "./Workbench";
import { NativeState, isActiveState } from "./ExecutionState";
import { isLocalTrial, localDateInput } from "./executionPresentation";
export type ExecutionSummary =
  components["schemas"]["WorkbenchExecutionSummary"];
export function executionTitle(row: ExecutionSummary, trial: string) {
  if (isLocalTrial(row)) return trial;
  return row.dispatch?.job_name || row.dispatch?.task_key || row.flow_id;
}
export function ExecutionHistory() {
  const { t } = useTranslation(),
    project = projectFromURL()!;
  const [params, setParams] = useSearchParams();
  const cursor = params.get("cursor") || undefined,
    flow = params.get("flow") || undefined,
    state = params.get("state") || undefined;
  const after = params.get("started_after") || undefined,
    before = params.get("started_before") || undefined;
  const [search, setSearch] = useState(flow || ""),
    [from, setFrom] = useState(localDateInput(after)),
    [to, setTo] = useState(localDateInput(before));
  const [invalid, setInvalid] = useState(false);
  const query = useQuery({
    queryKey: ["flows-wb", project, "runs", state, flow, after, before, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: {
              flow_id: flow,
              native_state: state,
              started_after: after,
              started_before: before,
              cursor,
              limit: 40,
            },
          },
        }),
      ),
    refetchInterval: (q) =>
      q.state.data?.items.some((r) => isActiveState(r.native_state))
        ? 5000
        : false,
    refetchIntervalInBackground: false,
  });
  return (
    <>
      <WBHeader title={t("wb.center")}>
        <Button
          size="sm"
          variant="outline"
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          <RefreshCw className="size-4" />
          {t("wb.refresh")}
        </Button>
      </WBHeader>
      <form
        className="mb-4 flex flex-wrap items-center gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (from && to && new Date(from) > new Date(to)) {
            setInvalid(true);
            return;
          }
          setInvalid(false);
          setParams((p) => {
            for (const [key, value] of [
              ["flow", search],
              ["started_after", from ? new Date(from).toISOString() : ""],
              ["started_before", to ? new Date(to).toISOString() : ""],
            ]) {
              if (value) p.set(key, value);
              else p.delete(key);
            }
            p.delete("cursor");
            return p;
          });
        }}
      >
        <div className="w-56">
          <Field label={t("ec.flowId")}>
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t("ec.flowId")}
            />
          </Field>
        </div>
        <details className="relative">
          <summary className="cursor-pointer rounded-md border bg-surface px-3 py-2 text-sm">
            {t("lc.dateRange")}
          </summary>
          <div className="absolute right-0 z-20 mt-2 flex gap-3 rounded-lg border bg-surface p-4 shadow-md">
            {" "}
            <Field label={t("ec.startAfter")}>
              <Input
                type="datetime-local"
                value={from}
                onChange={(e) => setFrom(e.target.value)}
              />
            </Field>
            <Field label={t("ec.startBefore")}>
              <Input
                type="datetime-local"
                value={to}
                onChange={(e) => setTo(e.target.value)}
              />
            </Field>
          </div>
        </details>
        <Field label={t("wb.state")}>
          <Select
            value={state || "all"}
            onValueChange={(v) =>
              setParams((p) => {
                if (v === "all") p.delete("state");
                else p.set("state", v);
                p.delete("cursor");
                return p;
              })
            }
          >
            <SelectTrigger className="w-40" aria-label={t("wb.state")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t("ec.allStates")}</SelectItem>
              {[
                "CREATED",
                "QUEUED",
                "RUNNING",
                "RETRYING",
                "PAUSED",
                "SUCCESS",
                "FAILED",
                "WARNING",
                "KILLING",
                "KILLED",
              ].map((v) => (
                <SelectItem key={v} value={v}>
                  {v}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Button type="submit" variant="outline">
          {t("p1.searchAction")}
        </Button>
        <Button
          type="button"
          variant="ghost"
          onClick={() => {
            setSearch("");
            setFrom("");
            setTo("");
            setInvalid(false);
            setParams({});
          }}
        >
          {t("ec.reset")}
        </Button>
        {invalid && (
          <p role="alert" className="w-full text-sm text-destructive">
            {t("ec.invalidDates")}
          </p>
        )}
      </form>
      <div
        className="mb-3 flex flex-wrap items-center gap-2"
        aria-label={t("lc.stateFilters")}
      >
        {[
          ["", t("ec.allStates")],
          ["RUNNING", t("lc.state.RUNNING")],
          ["FAILED", t("lc.state.FAILED")],
          ["PAUSED", t("lc.state.PAUSED")],
          ["QUEUED", t("lc.state.QUEUED")],
        ].map(([value, label]) => (
          <Button
            key={value}
            size="sm"
            variant={(state || "") === value ? "secondary" : "ghost"}
            onClick={() =>
              setParams((p) => {
                if (value) p.set("state", value);
                else p.delete("state");
                p.delete("cursor");
                return p;
              })
            }
          >
            {label}
          </Button>
        ))}
        <span className="ml-auto text-xs text-muted-foreground">
          {t("ec.pageRecords", { count: query.data?.items.length || 0 })}
        </span>
      </div>
      <Collection
        query={query}
        columns={[
          {
            accessorKey: "flow_id",
            header: t("ec.taskAndSource"),
            cell: ({ row }) => (
              <Link
                title={row.original.execution_id}
                className="block max-w-80 space-y-1 hover:text-primary"
                to={"/flows/runs/" + row.original.execution_id}
              >
                <span className="block font-medium">
                  {executionTitle(row.original, t("ec.localTrial"))}
                </span>
                <span
                  className="block truncate text-xs text-muted-foreground"
                  title={row.original.execution_id}
                >
                  {row.original.flow_id} · r{row.original.flow_revision}
                </span>
              </Link>
            ),
          },
          {
            id: "module",
            header: t("ec.module"),
            cell: ({ row }) => (
              <span className="text-sm">
                {row.original.dispatch?.module
                  ? t("lc.module." + row.original.dispatch.module)
                  : isLocalTrial(row.original)
                    ? t("ec.localTrial")
                    : row.original.origin === "auto_job"
                      ? "—"
                      : "Flows"}
              </span>
            ),
          },
          {
            id: "scope",
            header: t("ec.dispatchScope"),
            cell: ({ row }) => {
              const d = row.original.dispatch;
              return (
                <span className="text-sm">
                  {isLocalTrial(row.original)
                    ? t("ec.localOnly")
                    : d?.scope_kind === "assets"
                      ? t("ec.assetCount", { count: d.target_count ?? 0 })
                      : t("ec.scopeUnrecorded")}
                </span>
              );
            },
          },
          {
            accessorKey: "native_state",
            header: t("ec.engineState"),
            cell: ({ row }) => (
              <button
                type="button"
                aria-label={t("lc.filterState", {
                  state: row.original.native_state,
                })}
                onClick={() =>
                  setParams((p) => {
                    p.set("state", row.original.native_state);
                    p.delete("cursor");
                    return p;
                  })
                }
              >
                <NativeState value={row.original.native_state} />
              </button>
            ),
          },
          {
            id: "actor",
            header: t("ec.initiator"),
            cell: ({ row }) => (
              <span title={row.original.dispatch?.initiated_by}>
                {row.original.dispatch?.initiator_name ||
                  row.original.dispatch?.initiated_by ||
                  "—"}
              </span>
            ),
          },
          {
            id: "time",
            header: t("lc.launchedAt"),
            cell: ({ row }) => (
              <DateValue
                value={
                  row.original.dispatch?.submitted_at || row.original.started_at
                }
              />
            ),
          },
        ]}
      />
      <div className="mt-4 flex justify-end gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={!cursor}
          onClick={() =>
            setParams((p) => {
              p.delete("cursor");
              return p;
            })
          }
        >
          {t("p1.first")}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={!query.data?.has_more}
          onClick={() =>
            setParams((p) => {
              p.set("cursor", query.data!.next_cursor!);
              return p;
            })
          }
        >
          {t("wb.next")}
        </Button>
      </div>
    </>
  );
}
