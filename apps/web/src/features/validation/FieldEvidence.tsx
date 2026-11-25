import { useId, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRight,
  CircleAlert,
  Download,
  Paperclip,
  Play,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { cn } from "@keel/ui/lib/utils";
import { Link } from "@/routing";
import { DateValue } from "../admin/common";
import {
  downloadFile,
  headingValue,
  newRequestKey,
  QueryMessage,
  StatusBadge,
  useCopy,
  useFilters,
  useLabel,
  useValidationScope,
  writeHeaders,
} from "./shared";

type Schema = components["schemas"];
type Evidence = Schema["LifecycleTestEvidence"];
type EvidenceRequest = Schema["LifecycleTestEvidenceCreate"];

export function FieldEvidence({
  revision,
  asset,
  frozenIds,
  launchRun,
}: {
  revision: string;
  asset?: string;
  frozenIds?: string[];
  launchRun?: string;
}) {
  const t = useCopy();
  const label = useLabel();
  const scope = useValidationScope();
  const [params, update] = useFilters();
  const [mode, setMode] = useState<"launch" | "review">();
  const [selected, setSelected] = useState<string>();
  const titleId = useId();
  const operationId = useId();
  const canRun =
    !!launchRun &&
    scope.permissions.includes("validation.run") &&
    scope.permissions.includes("autojobs.execution.launch");
  const canReview =
    !frozenIds && scope.permissions.includes("validation.signoff");
  const executionId =
    launchRun && params.get("field_execution_run") === launchRun
      ? params.get("field_execution_id")
      : null;
  const execution = useQuery({
    queryKey: [...scope.key, "field-execution", executionId],
    enabled: !!executionId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/executions/{execution_id}", {
          params: { path: { execution_id: executionId! } },
          signal,
        }),
      ),
    refetchInterval: ({ state }) =>
      ["queued", "running"].includes(state.data?.status ?? "") ? 2500 : false,
  });
  const query = useQuery({
    queryKey: [...scope.key, "test-evidence", revision],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/delivery/test-evidence", {
          params: { query: { planning_revision_id: revision, limit: 100 } },
          signal,
        }),
      ),
  });
  const download = useMutation({
    mutationFn: async (item: Evidence) => {
      const raw = unwrap(
        await api.GET(
          "/validation/delivery/test-evidence/{evidence_id}/artifact",
          {
            params: { path: { evidence_id: item.id } },
            parseAs: "text",
          },
        ),
      );
      downloadFile(
        item.artifact_name ?? "validation-" + item.id,
        raw,
        "application/octet-stream",
      );
    },
  });
  const items = query.data?.items.filter(
    (item) =>
      (!frozenIds || frozenIds.includes(item.id)) &&
      (!asset || item.report.asset_ids.includes(asset)),
  );
  const report = items?.find((item) => item.id === selected) ?? items?.[0];
  const executionActive =
    !!executionId &&
    (execution.isPending ||
      ["queued", "running"].includes(execution.data?.status ?? ""));
  const reviewExecution =
    execution.data?.status === "success" && execution.data.result_valid === true
      ? execution.data.keel_execution_id
      : undefined;

  return (
    <section aria-labelledby={titleId} className="min-w-0 space-y-3">
      <header className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <h3 id={titleId} className="text-sm font-semibold">
          {t("deliveryTestEvidence")}
        </h3>
        <div className="flex flex-wrap items-center gap-1.5">
          {canReview && (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              aria-expanded={mode === "review"}
              aria-controls={mode === "review" ? operationId : undefined}
              onClick={() =>
                setMode((previous) =>
                  previous === "review" ? undefined : "review",
                )
              }
            >
              <Paperclip aria-hidden />
              {t("deliveryRegisterEvidence")}
            </Button>
          )}
          {canRun && (
            <Button
              type="button"
              size="sm"
              variant={mode === "launch" ? "secondary" : "outline"}
              aria-expanded={mode === "launch"}
              aria-controls={mode === "launch" ? operationId : undefined}
              onClick={() =>
                setMode((previous) =>
                  previous === "launch" ? undefined : "launch",
                )
              }
            >
              <Play aria-hidden />
              {t("deliveryPrepareTest")}
            </Button>
          )}
        </div>
      </header>

      {executionId && (
        <div className="space-y-2 rounded-lg border bg-muted/35 px-3 py-2.5">
          <div
            aria-live="polite"
            className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-sm"
          >
            <StatusBadge
              value={execution.data?.status ?? "unknown"}
              group="deliveryExecutionStates"
            />
            {execution.data && (
              <span className="text-xs text-muted-foreground">
                <DateValue
                  value={execution.data.ended_at ?? execution.data.created_at}
                />
              </span>
            )}
            <Link
              to={"/flows/executions/" + executionId}
              className="ml-auto inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
            >
              {t("deliveryOpenExecution")}
              <ArrowUpRight className="size-3.5" aria-hidden />
            </Link>
          </div>
          <QueryMessage
            error={execution.error}
            retry={() => void execution.refetch()}
          />
        </div>
      )}

      {((mode === "launch" && canRun) || (mode === "review" && canReview)) && (
        <div id={operationId} className="rounded-lg border bg-muted/25 p-3">
          {mode === "launch" && launchRun && (
            <LaunchTest
              key={launchRun}
              run={launchRun}
              executionActive={executionActive}
              onLaunch={(execution_id) => {
                update({
                  field_execution_id: execution_id,
                  field_execution_run: launchRun,
                });
                setMode(undefined);
              }}
              close={() => setMode(undefined)}
            />
          )}
          {mode === "review" && canReview && (
            <ReviewEvidence
              key={revision}
              revision={revision}
              suggestedExecution={reviewExecution}
              onRegistered={(evidence) => {
                setSelected(evidence.id);
                setMode(undefined);
              }}
              close={() => setMode(undefined)}
            />
          )}
        </div>
      )}

      <QueryMessage
        pending={query.isPending}
        error={query.error || download.error}
        retry={query.error ? () => void query.refetch() : undefined}
      />
      {items && !report && (
        <p className="my-1 rounded-lg border border-dashed px-3 py-4 text-sm text-muted-foreground">
          {t("deliveryNoTestEvidence")}
        </p>
      )}
      {report && items && (
        <div className="min-w-0 overflow-hidden rounded-lg border bg-card">
          {items.length > 1 && (
            <div className="border-b bg-muted/25 px-3 py-2">
              <Select value={report.id} onValueChange={setSelected}>
                <SelectTrigger
                  aria-label={t("deliverySelectReport")}
                  className="h-8 w-full"
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {items.map((item) => (
                    <SelectItem value={item.id} key={item.id}>
                      {label("deliveryTestKinds", item.report.kind)} ·{" "}
                      <DateValue value={item.report.observed_at} />
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}
          <ReportResult
            report={report}
            downloadPending={download.isPending}
            download={() => download.mutate(report)}
          />
        </div>
      )}
    </section>
  );
}

const operators = { gte: "≥", lte: "≤", eq: "=" } as const;

function ReportResult({
  report,
  download,
  downloadPending,
}: {
  report: Evidence;
  download: () => void;
  downloadPending: boolean;
}) {
  const t = useCopy();
  const label = useLabel();
  const result = report.report;
  return (
    <>
      <div className="flex flex-wrap items-start justify-between gap-2 px-3 py-3">
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-center gap-2">
            <h4 className="text-sm font-semibold">
              {label("deliveryTestKinds", result.kind)}
            </h4>
            <StatusBadge
              value={
                report.conclusion === "difference" ? "differences" : "passed"
              }
              group="deliveryStates"
            />
          </div>
          <p className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted-foreground">
            <span>
              {result.tool} · {result.tool_version}
            </span>
            <span>
              {t("deliveryMemberCount", { count: result.asset_ids.length })}
            </span>
            <DateValue value={result.observed_at} />
          </p>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t("deliveryDownloadArtifact")}
          title={t("deliveryDownloadArtifact")}
          disabled={downloadPending}
          onClick={download}
        >
          <Download aria-hidden />
        </Button>
      </div>
      <Table aria-label={t("deliveryTestMetrics")} className="border-y">
        <TableHeader>
          <TableRow className="bg-muted/35">
            <TableHead scope="col" className="h-8 pl-3 text-xs">
              {t("metric")}
            </TableHead>
            <TableHead scope="col" className="h-8 text-right text-xs">
              {t("deliveryMeasuredValue")}
            </TableHead>
            <TableHead scope="col" className="h-8 pr-3 text-right text-xs">
              {t("deliveryMetricThreshold")}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {result.metrics.map((metric) => {
            const meetsCriterion =
              metric.operator === "gte"
                ? metric.value >= metric.threshold
                : metric.operator === "lte"
                  ? metric.value <= metric.threshold
                  : metric.value === metric.threshold;
            return (
              <TableRow key={metric.name + "\0" + metric.unit}>
                <TableCell className="min-w-24 whitespace-normal break-words py-2 pl-3 text-xs">
                  {metric.name}
                </TableCell>
                <TableCell
                  className={cn(
                    "text-right font-mono text-sm font-semibold tabular-nums",
                    !meetsCriterion && "text-destructive",
                  )}
                >
                  {!meetsCriterion && (
                    <CircleAlert className="mr-1 inline size-3.5" aria-hidden />
                  )}
                  {!meetsCriterion && (
                    <span className="sr-only">
                      {t("deliveryMetricDeviation")}{" "}
                    </span>
                  )}
                  {metric.value}{" "}
                  <span className="text-xs font-normal">{metric.unit}</span>
                </TableCell>
                <TableCell className="pr-3 text-right font-mono text-xs tabular-nums text-muted-foreground">
                  {operators[metric.operator]} {metric.threshold} {metric.unit}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
      <details className="px-3 py-2.5 text-xs">
        <summary className="cursor-pointer font-medium text-primary">
          {t("deliveryTestCriteria")}
        </summary>
        <dl className="mt-3 grid gap-x-3 gap-y-2 sm:grid-cols-[minmax(0,max-content)_minmax(0,1fr)]">
          <dt className="text-muted-foreground">{t("profile")}</dt>
          <dd className="break-words">{result.test_profile}</dd>
          <dt className="text-muted-foreground">{t("deliveryTestCriteria")}</dt>
          <dd className="break-words">{result.criteria_ref}</dd>
          <dt className="text-muted-foreground">
            {t("deliveryTestConditions")}
          </dt>
          <dd className="whitespace-pre-line break-words">
            {result.conditions}
          </dd>
          <dt className="text-muted-foreground">{t("deliverySampleCount")}</dt>
          <dd className="tabular-nums">{result.samples}</dd>
        </dl>
      </details>
    </>
  );
}

const runnableTests = [
  "nccl",
  "dcgm",
  "nvlink",
  "rdma",
  "hpl",
  "storage",
  "workload",
] as const;

function LaunchTest({
  run,
  executionActive,
  onLaunch,
  close,
}: {
  run: string;
  executionActive: boolean;
  onLaunch: (execution: string) => void;
  close: () => void;
}) {
  const t = useCopy();
  const label = useLabel();
  const scope = useValidationScope();
  const [kind, setKind] = useState<(typeof runnableTests)[number]>();
  const attempt = useRef<{ body: string; key: string }>(undefined);
  const preview = useQuery({
    queryKey: [...scope.key, "field-launch", run, kind],
    enabled: !!kind,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/delivery/test-launch", {
          params: { query: { run_id: run, kind: kind! } },
          signal,
        }),
      ),
  });
  const launch = useMutation({
    mutationFn: async (body: Schema["LifecycleTestLaunch"]) => {
      const payload = JSON.stringify(body);
      if (attempt.current?.body !== payload)
        attempt.current = { body: payload, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/delivery/test-launch", {
          params: { header: writeHeaders(attempt.current.key) },
          body,
        }),
      );
    },
    onSuccess: ({ execution_id }) => onLaunch(execution_id),
  });
  const choice = preview.data;
  const binding = choice?.binding_revision;
  return (
    <form
      className="space-y-2.5"
      onSubmit={(event) => {
        event.preventDefault();
        if (
          !executionActive &&
          kind &&
          choice?.available &&
          binding !== undefined
        )
          launch.mutate({ run_id: run, kind, binding_revision: binding });
      }}
    >
      <Select
        value={kind ?? ""}
        onValueChange={(value) =>
          setKind(runnableTests.find((item) => item === value))
        }
      >
        <SelectTrigger
          aria-label={t("deliveryChooseLaunchTest")}
          className="w-full"
        >
          <SelectValue placeholder={t("deliveryChooseLaunchTest")} />
        </SelectTrigger>
        <SelectContent>
          {runnableTests.map((item) => (
            <SelectItem key={item} value={item}>
              {label("deliveryTestKinds", item)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <QueryMessage
        pending={!!kind && preview.isPending}
        error={preview.error || launch.error}
        retry={() => void preview.refetch()}
      />
      {choice && !choice.available && (
        <p className="text-xs text-muted-foreground">
          {t(`deliveryReasons.${choice.reason}`, {
            defaultValue: choice.reason ?? t("deliveryNoOwnerRecords"),
          })}
        </p>
      )}
      {choice?.available && (
        <dl className="grid grid-cols-[minmax(0,max-content)_minmax(0,1fr)] gap-x-3 gap-y-1.5 rounded-md border bg-card p-2.5 text-xs">
          <dt className="text-muted-foreground">{t("deliveryScope")}</dt>
          <dd className="tabular-nums">
            {t("deliveryMemberCount", { count: choice.target_count })}
          </dd>
          <dt className="text-muted-foreground">{t("deliveryFlowVersion")}</dt>
          <dd className="break-words">
            <code>{choice.flow_id}</code> · {choice.flow_revision}
          </dd>
          {choice.actual_revision_id && (
            <>
              <dt className="text-muted-foreground">
                {t("deliveryActualEvidence")}
              </dt>
              <dd>
                <code title={choice.actual_revision_id}>
                  {headingValue(choice.actual_revision_id)}
                </code>
              </dd>
            </>
          )}
        </dl>
      )}
      <div className="flex flex-wrap items-center justify-end gap-1.5">
        <Button type="button" size="sm" variant="ghost" onClick={close}>
          {t("cancel")}
        </Button>
        <Button
          type="submit"
          size="sm"
          disabled={
            executionActive ||
            !choice?.available ||
            binding === undefined ||
            launch.isPending
          }
        >
          {t("deliveryLaunchTest")}
        </Button>
      </div>
    </form>
  );
}

function ReviewEvidence({
  revision,
  suggestedExecution,
  onRegistered,
  close,
}: {
  revision: string;
  suggestedExecution?: string;
  onRegistered: (evidence: Evidence) => void;
  close: () => void;
}) {
  const t = useCopy();
  const scope = useValidationScope();
  const client = useQueryClient();
  const [method, setMethod] = useState<"execution" | "report">("execution");
  const [reason, setReason] = useState("");
  const [execution, setExecution] = useState(suggestedExecution ?? "");
  const [file, setFile] = useState<File>();
  const [fileError, setFileError] = useState("");
  const fileId = useId();
  const reasonId = useId();
  const attempt = useRef<{ payload: string; key: string }>(undefined);
  const candidates = useQuery({
    queryKey: [...scope.key, "field-executions"],
    enabled: method === "execution",
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/executions", {
          signal,
          params: { query: { limit: 50 } },
        }),
      ),
    select: (page) =>
      page.items.filter(
        (item) => item.status === "success" && item.result_valid === true,
      ),
  });
  const save = useMutation({
    mutationFn: async (body: EvidenceRequest) => {
      const payload = JSON.stringify(body);
      if (attempt.current?.payload !== payload)
        attempt.current = { payload, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/delivery/test-evidence", {
          body,
          params: { header: writeHeaders(attempt.current.key) },
        }),
      );
    },
    onSuccess: (evidence) => {
      onRegistered(evidence);
      void client.invalidateQueries({
        queryKey: [...scope.key, "test-evidence", revision],
      });
      void client.invalidateQueries({ queryKey: [...scope.key, "delivery"] });
    },
  });

  async function register() {
    setFileError("");
    if (method === "execution") {
      save.mutate({ flow_execution_id: execution, reason: reason.trim() });
      return;
    }
    if (!file) return;
    try {
      if (file.size > 65536) throw new Error();
      const raw = await file.text();
      const report = JSON.parse(raw) as Schema["LifecycleTestReport"];
      if (report?.planning_revision_id !== revision) {
        setFileError(t("deliveryTestWrongRevision"));
        return;
      }
      save.mutate({
        report,
        artifact_name: file.name,
        artifact_text: raw,
        reason: reason.trim(),
      });
    } catch {
      setFileError(t("deliveryTestInvalidFile"));
    }
  }

  return (
    <form
      className="space-y-2.5"
      onSubmit={(event) => {
        event.preventDefault();
        void register();
      }}
    >
      <div
        className="flex flex-wrap gap-1.5"
        role="group"
        aria-label={t("source")}
      >
        {(["execution", "report"] as const).map((item) => (
          <Button
            key={item}
            type="button"
            size="sm"
            variant={item === method ? "secondary" : "ghost"}
            aria-pressed={item === method}
            onClick={() => {
              setMethod(item);
              setFileError("");
            }}
          >
            {t(
              item === "execution"
                ? "deliveryAssociateFlow"
                : "deliveryAttachReport",
            )}
          </Button>
        ))}
      </div>
      {method === "execution" ? (
        <>
          <QueryMessage
            pending={candidates.isPending}
            error={candidates.error}
            retry={() => void candidates.refetch()}
          />
          {candidates.data?.length ? (
            <Select value={execution} onValueChange={setExecution}>
              <SelectTrigger
                aria-label={t("deliverySelectExecution")}
                className="w-full"
              >
                <SelectValue placeholder={t("deliverySelectExecution")} />
              </SelectTrigger>
              <SelectContent>
                {candidates.data.map((item) => (
                  <SelectItem
                    key={item.keel_execution_id}
                    value={item.keel_execution_id}
                  >
                    {item.task_key} ·{" "}
                    <DateValue value={item.ended_at ?? item.created_at} /> ·{" "}
                    {headingValue(item.keel_execution_id)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          ) : (
            candidates.data && (
              <p className="text-xs text-muted-foreground">
                {t("deliveryNoOwnerRecords")}
              </p>
            )
          )}
        </>
      ) : (
        <div className="space-y-1.5">
          <Label htmlFor={fileId}>{t("deliveryTestJson")}</Label>
          <Input
            type="file"
            accept=".json,application/json"
            id={fileId}
            onChange={(event) => setFile(event.target.files?.[0])}
          />
        </div>
      )}
      <div className="space-y-1.5">
        <Label htmlFor={reasonId}>{t("deliveryTestReviewReason")}</Label>
        <Input
          id={reasonId}
          required
          maxLength={3000}
          value={reason}
          onChange={(event) => setReason(event.target.value)}
        />
      </div>
      {fileError && (
        <p role="alert" className="text-sm text-destructive">
          {fileError}
        </p>
      )}
      <QueryMessage error={save.error} />
      <div className="flex flex-wrap items-center justify-end gap-1.5">
        <Button type="button" variant="ghost" size="sm" onClick={close}>
          {t("cancel")}
        </Button>
        <Button
          type="submit"
          size="sm"
          disabled={
            save.isPending ||
            !reason.trim() ||
            (method === "execution" ? !execution : !file)
          }
        >
          {t("deliveryConfirmEvidence")}
        </Button>
      </div>
    </form>
  );
}
