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
import { FlowErrorNotice } from "./Notice";
import {
  businessTargetResult,
  isLocalTrial,
  uniqueTargetResult,
} from "./executionPresentation";
import type { ExecutionSummary } from "./ExecutionHistory";
type FileItem = components["schemas"]["WorkbenchFileInfo"];
type TargetResult = {
  target_id: string;
  status: string;
  exit_code?: number;
  error_summary?: string;
  stdout_file?: string;
  stderr_file?: string;
};
export function ExecutionResults({
  summary,
  canReadJobs,
  files,
  targets,
  resultsError,
  onLogs,
}: {
  summary: ExecutionSummary;
  canReadJobs: boolean;
  files: FileItem[];
  targets: TargetResult[];
  resultsError: unknown;
  onLogs: () => void;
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
    <section className="space-y-5 p-5" aria-label={t("lc.results")}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-sm font-semibold">
          {t("lc.results")}
          {d?.scope_kind === "assets" &&
            ` · ${t("ec.assetCount", { count: d.target_count ?? 0 })}`}
        </h2>
        <Button size="sm" variant="ghost" onClick={onLogs}>
          {t("lc.openLogs")}
        </Button>
      </div>
      <FlowErrorNotice error={job.error || trial.error || resultsError} />
      {isLocalTrial(summary) ? (
        <div className="space-y-2 rounded-md border bg-muted/10 p-4">
          <p className="text-sm font-medium">{t("ec.localOnly")}</p>
          <p className="text-xs text-muted-foreground">
            {t("lc.localResultHint")}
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
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("ec.assetRef")}</TableHead>
                    <TableHead>{t("ec.deviceResult")}</TableHead>
                    {targets.some((r) => r.exit_code !== undefined) && (
                      <TableHead>{t("ec.scriptExit")}</TableHead>
                    )}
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
                        {targets.some((r) => r.exit_code !== undefined) && (
                          <TableCell className="font-mono">
                            {result?.exit_code ?? "—"}
                          </TableCell>
                        )}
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
          <p className="text-sm">{t("lc.noDeviceResults")}</p>
        </div>
      )}
    </section>
  );
}
