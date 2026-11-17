import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@keel/ui/components/table";
import { Link, projectFromURL } from "@/routing";
import { DateValue } from "../admin/common";
import { FlowErrorNotice } from "./Notice";
import {
  businessTargetResult,
  isLocalTrial,
  executionDuration,
  uniqueTargetResult,
} from "./executionPresentation";
import type { ExecutionSummary } from "./ExecutionHistory";
import { isActiveState } from "./ExecutionState";
type FileItem = components["schemas"]["WorkbenchFileInfo"];
type TargetResult = {
  target_id: string;
  status: string;
  exit_code?: number;
  error_summary?: string;
  stdout_file?: string;
  stderr_file?: string;
};
export function ExecutionScope({
  summary,
  canReadJobs,
  files,
  targets,
  resultsError,
  onInputs,
}: {
  summary: ExecutionSummary;
  canReadJobs: boolean;
  files: FileItem[];
  targets: TargetResult[];
  resultsError: unknown;
  onInputs: () => void;
}) {
  const { t } = useTranslation(),
    project = projectFromURL()!,
    d = summary.dispatch;
  const [page, setPage] = useState(0);
  const job = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "submitted-scope",
      summary.keel_execution_id,
    ],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/executions/{execution_id}", {
          signal,
          params: { path: { execution_id: summary.keel_execution_id! } },
        }),
      ),
    enabled:
      canReadJobs && d?.scope_kind === "assets" && !!summary.keel_execution_id,
    retry: false,
    staleTime: 30000,
  });
  const resultFile = files.find((f) => f.name === ".keel_result.json");
  const trial = useQuery({
    queryKey: [
      "flows-wb",
      project,
      "trial-result",
      summary.execution_id,
      resultFile?.file_ref,
    ],
    queryFn: async ({ signal }) => {
      const r = await api.GET(
        "/flows/workbench/executions/{execution_id}/file",
        {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: summary.execution_id },
            query: { file_ref: resultFile!.file_ref },
          },
          parseAs: "text",
        },
      );
      return JSON.parse(unwrap(r)) as { exit_code: number };
    },
    enabled: isLocalTrial(summary) && !!resultFile,
    retry: false,
  });
  const ids = [...new Set(job.data?.request.target_assets || [])],
    visible = ids.slice(page * 10, page * 10 + 10);
  return (
    <section className="space-y-5 p-5" aria-label={t("ec.scopeAndTime")}>
      <dl className="grid gap-x-6 gap-y-4 border-b pb-5 sm:grid-cols-2 xl:grid-cols-4">
        {[
          [t("ec.submitted"), <DateValue value={d?.submitted_at} />],
          [
            t("ec.initiator"),
            <span title={d?.initiated_by}>
              {d?.initiator_name || d?.initiated_by || "—"}
            </span>,
          ],
          [t("ec.engineStarted"), <DateValue value={summary.started_at} />],
          [t("ec.ended"), <DateValue value={summary.ended_at} />],
          [
            t("wb.duration"),
            executionDuration(
              summary.started_at,
              summary.ended_at ||
                (isActiveState(summary.native_state)
                  ? summary.observed_at
                  : null),
            ),
          ],
          [
            t("ec.source"),
            isLocalTrial(summary)
              ? t("ec.localTrial")
              : t("ec.origin." + summary.origin, {
                  defaultValue: summary.origin,
                }),
          ],
          [t("ec.job"), d?.job_name || d?.task_key || summary.flow_id],
          [t("ec.module"), d?.module || "—"],
        ].map(([name, value], i) => (
          <div key={i} className="min-w-0">
            <dt className="mb-1 text-xs text-muted-foreground">{name}</dt>
            <dd className="break-words text-sm">{value}</dd>
          </div>
        ))}
      </dl>
      <p className="text-xs text-muted-foreground">{t("ec.timeMeaning")}</p>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-sm font-semibold">
          {t("ec.dispatchScope")}
          {d?.scope_kind === "assets" &&
            ` · ${t("ec.assetCount", { count: d.target_count ?? 0 })}`}
        </h2>
        <Button size="sm" variant="ghost" onClick={onInputs}>
          {t("ec.inspectInputs")}
        </Button>
      </div>
      <FlowErrorNotice error={job.error || trial.error || resultsError} />
      {isLocalTrial(summary) ? (
        <div className="space-y-2 rounded-md border bg-muted/10 p-4">
          <p className="text-sm font-medium">{t("ec.localOnly")}</p>
          <p className="text-xs text-muted-foreground">
            {t("ec.localBoundary")}
          </p>
          {trial.data && (
            <p role="status" className="font-mono text-sm">
              {t("ec.scriptExit")}: {trial.data.exit_code}
            </p>
          )}
        </div>
      ) : d?.scope_kind === "assets" ? (
        <>
          {job.isPending ? (
            <Skeleton className="h-24" />
          ) : ids.length ? (
            <>
              <p className="text-xs text-muted-foreground">
                {t("ec.scopeEvidence")}
              </p>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("ec.assetRef")}</TableHead>
                    <TableHead>{t("ec.deviceResult")}</TableHead>
                    <TableHead>{t("ec.scriptExit")}</TableHead>
                    <TableHead>{t("ec.errorSummary")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {visible.map((id, index) => {
                    const result = uniqueTargetResult(id, targets);
                    const reported = businessTargetResult(
                      id,
                      job.data?.outputs,
                      job.data?.result_valid,
                    );
                    const hostname =
                      typeof reported?.hostname === "string"
                        ? reported.hostname
                        : undefined;
                    const reportedStatus =
                      typeof reported?.status === "string"
                        ? reported.status
                        : undefined;
                    return (
                      <TableRow key={id + index}>
                        <TableCell>
                          <Link
                            to={"/cmdb/assets/" + id}
                            className="font-mono text-xs text-primary hover:underline"
                          >
                            {hostname && (
                              <span className="mb-1 block font-sans text-sm font-medium">
                                {hostname}
                              </span>
                            )}
                            {id}
                          </Link>
                        </TableCell>
                        <TableCell>
                          {reportedStatus ||
                            result?.status ||
                            t("ec.notReported")}
                        </TableCell>
                        <TableCell className="font-mono">
                          {result?.exit_code ?? "—"}
                        </TableCell>
                        <TableCell className="max-w-72 whitespace-normal text-xs">
                          {(typeof reported?.error === "string"
                            ? reported.error
                            : undefined) ||
                            result?.error_summary ||
                            "—"}
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
              <div className="flex items-center justify-between text-xs text-muted-foreground">
                <span>
                  {page * 10 + 1}–{Math.min((page + 1) * 10, ids.length)} /{" "}
                  {ids.length}
                </span>
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={page === 0}
                    onClick={() => setPage((v) => v - 1)}
                  >
                    {t("ec.previous")}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={(page + 1) * 10 >= ids.length}
                    onClick={() => setPage((v) => v + 1)}
                  >
                    {t("wb.next")}
                  </Button>
                </div>
              </div>
              {!targets.length && !job.data?.result_valid && (
                <p className="text-xs text-muted-foreground">
                  {t("ec.resultsBoundary")}
                </p>
              )}
            </>
          ) : (
            <p className="text-sm text-muted-foreground">{t("ec.noAssets")}</p>
          )}
        </>
      ) : (
        <div className="space-y-2 rounded-md border p-4">
          <p className="text-sm">{t("ec.scopeUnrecorded")}</p>
          <p className="text-xs text-muted-foreground">
            {t("ec.scopeBoundary")}
          </p>
        </div>
      )}
    </section>
  );
}
