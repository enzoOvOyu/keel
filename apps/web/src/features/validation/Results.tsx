import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowLeft,
  ArrowRight,
  CircleAlert,
  CircleStop,
  Download,
  FileText,
  Layers3,
  Plus,
  RotateCcw,
} from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@keel/ui/components/tabs";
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
import { Link, useLocation, useParams } from "@/routing";
import { DateValue } from "../admin/common";
import { DeliveryChecklist } from "./Delivery";
import { DeliveryMatrix } from "./DeliveryMatrix";
import {
  DeliveryBaselines,
  deliveryCheckName,
  useComparisonTitle,
  useStartDelivery,
  withDeliveryScope,
} from "./delivery-api";
import { exportCopy, runReportHtml } from "./run-export";
import {
  acceptancePath,
  downloadFile,
  EmptyState,
  findingPath,
  formatField,
  headingValue,
  Identifier,
  lifecyclePath,
  LinkButton,
  PageHeading,
  Pagination,
  QueryMessage,
  runPath,
  StatusBadge,
  Surface,
  useCopy,
  useFilters,
  useLabel,
  useValidationScope,
} from "./shared";

type Schema = components["schemas"];
type Run = Schema["LifecycleRun"];
type Finding = Schema["LifecycleFinding"];
type Coverage = Schema["LifecycleCoverage"];
type DomainSummary = Schema["LifecycleDomainSummary"];
type Source = Schema["LifecycleSource"];
type Baseline = Schema["LifecycleBaseline"];
type Page = Schema["LifecycleFindingPage"];

export const domains = [
  "inventory",
  "hardware",
  "placement",
  "connectivity",
  "ipam",
  "network",
  "software",
  "gpu",
  "lifecycle",
  "evidence",
] as const satisfies readonly Schema["LifecycleDomain"][];
const outcomes = [
  "matched",
  "value_changed",
  "missing_on_right",
  "extra_on_right",
  "relationship_changed",
  "version_mismatch",
  "identity_conflict",
  "identity_unresolved",
  "evidence_insufficient",
  "source_stale",
  "source_unavailable",
  "not_applicable",
  "rule_not_found",
  "comparison_error",
] as const satisfies readonly Schema["LifecycleOutcome"][];
const severities = ["critical", "high", "medium", "low", "info"] as const;
const allStatuses = [
  "open",
  "acknowledged",
  "confirmed_issue",
  "false_positive",
  "accepted_risk",
  "remediation_required",
  "remediation_linked",
  "fixed_pending_recheck",
  "resolved",
  "reopened",
] as const satisfies readonly Schema["LifecycleDispositionState"][];
const remediationStatuses = [
  "open",
  "acknowledged",
  "remediation_required",
  "remediation_linked",
  "fixed_pending_recheck",
  "confirmed_issue",
  "reopened",
] as const;

export function useProfileList() {
  const scope = useValidationScope();
  return useQuery({
    queryKey: [...scope.key, "profiles"],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/validation/lifecycle/profiles", { signal })),
  });
}

function ratio(numerator: number, denominator: number) {
  return denominator
    ? `${Math.round((numerator * 1000) / denominator) / 10}%`
    : "—";
}

export function RecordHeader({
  title,
  back,
  description,
  action,
}: {
  title: string;
  back?: { to: string; label: string };
  description?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <div className="space-y-3 border-b pb-4">
      {back && (
        <Link
          to={back.to}
          className="inline-flex items-center gap-2 rounded-sm text-sm font-medium text-muted-foreground hover:text-primary focus-visible:outline-2 focus-visible:outline-ring"
        >
          <ArrowLeft aria-hidden className="size-4" />
          {back.label}
        </Link>
      )}
      <PageHeading title={title} description={description} action={action} />
    </div>
  );
}

export function historyDate(value: string, locale: string) {
  return new Intl.DateTimeFormat(locale, { dateStyle: "medium" }).format(
    new Date(value),
  );
}

export function historyLink(
  path: string,
  cursor?: string | null,
  key: "cursor" | "history_cursor" = "cursor",
) {
  if (!cursor) return path;
  const params = new URLSearchParams({ [key]: cursor });
  return path + "?" + params;
}

export function recordedScope(
  run: Run,
  t: ReturnType<typeof useCopy>,
  label: ReturnType<typeof useLabel>,
) {
  const scope = run.delivery_scope;
  if (scope) return scope.label || label("deliveryScopeTypes", scope.type);
  const legacy = run.request.scope;
  if (legacy.rack_id) return t("rack") + " · " + headingValue(legacy.rack_id);
  if (legacy.group_id)
    return t("group") + " · " + headingValue(legacy.group_id);
  if (legacy.asset_ids?.length || legacy.component_ids?.length)
    return t("deliveryMemberCount", {
      count:
        (legacy.asset_ids?.length ?? 0) + (legacy.component_ids?.length ?? 0),
    });
  if (legacy.asset_types?.length)
    return legacy.asset_types.map((type) => label("asset", type)).join(" · ");
  return t("projectWide");
}

export function CoverageStrip({
  coverage,
  runId,
}: {
  coverage: Coverage;
  runId?: string;
}) {
  const t = useCopy();
  const entries = [
    [
      "coverage",
      ratio(coverage.compared, coverage.eligible),
      `${coverage.compared} / ${coverage.eligible}`,
      "#comparison-coverage",
    ],
    [
      "passRate",
      ratio(coverage.passed, coverage.compared),
      `${coverage.passed} / ${coverage.compared}`,
      "outcome=matched",
    ],
    ["scopeTotal", coverage.scope_total, "", ""],
    ["differences", coverage.differences, "", ""],
    ["blocking", coverage.blocking, "", "blocking=true"],
    ["insufficient", coverage.missing_evidence, "", ""],
    ["stale", coverage.stale_evidence, "", "outcome=source_stale"],
  ] as const;
  return (
    <dl className="flex flex-wrap gap-x-3 gap-y-1 border-y bg-muted/15 px-1 py-1.5">
      {entries.map(([name, count, denominator, filter]) => {
        const content = (
          <>
            <dt className="text-xs font-medium text-muted-foreground">
              {t(name)}
            </dt>
            <dd className="font-semibold tabular-nums">{count}</dd>
            {denominator && (
              <dd className="text-xs tabular-nums text-muted-foreground">
                {denominator}
              </dd>
            )}
          </>
        );
        return runId && filter ? (
          <div key={name}>
            <Link
              className="flex h-full flex-wrap items-baseline gap-x-2 rounded-md px-2.5 py-1.5 text-sm transition-colors hover:bg-muted/40 hover:text-primary focus-visible:outline-2 focus-visible:outline-ring"
              to={
                runPath(runId) +
                (filter.startsWith("#") ? filter : filter ? "?" + filter : "")
              }
            >
              {content}
            </Link>
          </div>
        ) : (
          <div
            key={name}
            className="flex flex-wrap items-baseline gap-x-2 px-2.5 py-1.5 text-sm"
          >
            {content}
          </div>
        );
      })}
    </dl>
  );
}

export function SourceDetails({
  title,
  source,
  baseline,
}: {
  title: string;
  source?: Source;
  baseline?: Baseline;
}) {
  const t = useCopy();
  const label = useLabel();
  const kind = source?.kind ?? baseline?.kind;
  const name = source?.label;
  const sourceTitle =
    name && name !== source?.id && name !== source?.revision_id
      ? name
      : label("sources", kind);
  return (
    <Surface title={title}>
      <dl className="grid gap-2 p-4 text-sm">
        <div className="flex flex-wrap items-center gap-2">
          <dt className="sr-only">{t("source")}</dt>
          <dd className="font-medium">{sourceTitle}</dd>
          {baseline?.layer && (
            <Badge variant="outline">{label("sources", baseline.layer)}</Badge>
          )}
        </div>
        {(source?.revision_id || source?.id || baseline?.id) && (
          <div className="flex flex-wrap items-center gap-x-2">
            <dt className="text-muted-foreground">{t("revision")}</dt>
            <dd className="min-w-0">
              <Identifier
                value={(source?.revision_id ?? source?.id ?? baseline?.id)!}
              />
            </dd>
          </div>
        )}
        {source?.release_id && source.release_id !== source.id && (
          <div className="flex flex-wrap items-center gap-x-2">
            <dt className="text-muted-foreground">{t("sourceRelease")}</dt>
            <dd>
              <Identifier value={source.release_id} />
            </dd>
          </div>
        )}
        {source?.captured_at && (
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">{t("createdAt")}</dt>
            <dd>
              <DateValue value={source.captured_at} />
            </dd>
          </div>
        )}
        {(source?.valid_at || baseline?.valid_at) && (
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">{t("validAt")}</dt>
            <dd>
              <DateValue value={source?.valid_at ?? baseline?.valid_at} />
            </dd>
          </div>
        )}
        {(source?.known_at || baseline?.known_at) && (
          <div className="flex justify-between gap-2">
            <dt className="text-muted-foreground">{t("knownAt")}</dt>
            <dd>
              <DateValue value={source?.known_at ?? baseline?.known_at} />
            </dd>
          </div>
        )}
        {source?.hash && (
          <div className="flex items-center gap-2">
            <dt className="text-muted-foreground">{t("hash")}</dt>
            <dd
              className="min-w-0 [&_code]:max-w-28 [&_code]:truncate"
              title={source.hash}
            >
              <Identifier value={source.hash} />
            </dd>
          </div>
        )}
      </dl>
    </Surface>
  );
}

function domainState(row: DomainSummary) {
  if (row.coverage.failed) return "failed";
  if (row.coverage.missing_evidence || row.coverage.unresolved)
    return "insufficient";
  if (row.coverage.stale_evidence) return "stale";
  if (row.coverage.differences) return "difference";
  if (row.coverage.compared && row.coverage.compared === row.coverage.passed)
    return "matched";
  if (!row.coverage.eligible && row.coverage.not_applicable)
    return "not_applicable";
  return "not_started";
}

function sourceStage(source?: Source, baseline?: Baseline) {
  const kind = source?.kind ?? baseline?.kind;
  if (
    kind === "kickoff_release" ||
    baseline?.layer === "planned" ||
    baseline?.layer === "expected"
  )
    return "planning";
  if (kind === "fabric_changeset" || kind === "fabric_delivery")
    return "fabric";
  if (
    kind === "provision_baseline" ||
    kind === "provision_delivery" ||
    kind === "provision_operation"
  )
    return "provision";
  if (kind === "cmdb_revision" || kind === "as_of") return "facts";
}

export function CoverageMatrix({
  domains: items,
  run,
  showStages,
}: {
  domains: DomainSummary[];
  run?: Run;
  showStages?: boolean;
}) {
  const t = useCopy();
  const label = useLabel();
  const stages = ["planning", "facts", "fabric", "provision"] as const;
  const left = sourceStage(run?.left_source, run?.request.left_baseline);
  const right = sourceStage(run?.right_source, run?.request.right_baseline);
  return (
    <Surface id="comparison-coverage" title={t("matrix")}>
      {!items.length ? (
        <EmptyState title={t("noData")} />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">{t("domain")}</TableHead>
              {showStages ? (
                stages.map((stage) => (
                  <TableHead scope="col" key={stage}>
                    {label("stage", stage)}
                  </TableHead>
                ))
              ) : (
                <>
                  <TableHead scope="col">{t("left")}</TableHead>
                  <TableHead scope="col">{t("right")}</TableHead>
                </>
              )}
              <TableHead scope="col">{t("evaluated")}</TableHead>
              <TableHead scope="col">{t("state")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((row) => (
              <TableRow key={row.domain}>
                <TableCell className="font-medium">
                  {run ? (
                    <Link
                      to={runPath(run.id) + "?domain=" + row.domain}
                      className="text-primary hover:underline"
                    >
                      {label("domains", row.domain)}
                    </Link>
                  ) : (
                    label("domains", row.domain)
                  )}
                </TableCell>
                {showStages ? (
                  stages.map((stage) => (
                    <TableCell key={stage}>
                      <div className="flex gap-1.5">
                        {stage === left && row.left_state && (
                          <StageCell
                            runId={run?.id}
                            domain={row.domain}
                            state={row.left_state}
                          />
                        )}
                        {stage === right && row.right_state && (
                          <StageCell
                            runId={run?.id}
                            domain={row.domain}
                            state={row.right_state}
                          />
                        )}
                        {stage !== left && stage !== right && (
                          <span className="text-xs text-muted-foreground">
                            {t("outOfRun")}
                          </span>
                        )}
                      </div>
                    </TableCell>
                  ))
                ) : (
                  <>
                    <TableCell>
                      {row.left_state && <StatusBadge value={row.left_state} />}
                      {row.left_reason && (
                        <p className="mt-1 max-w-xs whitespace-normal text-xs text-muted-foreground">
                          {row.left_reason}
                        </p>
                      )}
                    </TableCell>
                    <TableCell>
                      {row.right_state && (
                        <StatusBadge value={row.right_state} />
                      )}
                      {row.right_reason && (
                        <p className="mt-1 max-w-xs whitespace-normal text-xs text-muted-foreground">
                          {row.right_reason}
                        </p>
                      )}
                    </TableCell>
                  </>
                )}
                <TableCell className="tabular-nums">
                  {row.coverage.compared} / {row.coverage.eligible}
                </TableCell>
                <TableCell>
                  <StatusBadge value={domainState(row)} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </Surface>
  );
}

function StageCell({
  runId,
  domain,
  state,
}: {
  runId?: string;
  domain: DomainSummary["domain"];
  state: Schema["LifecycleValueState"];
}) {
  if (!runId) return <StatusBadge value={state} />;
  return (
    <Link
      to={runPath(runId) + "?domain=" + domain}
      className="rounded-md focus-visible:outline-2 focus-visible:outline-ring"
    >
      <StatusBadge value={state} />
    </Link>
  );
}

export function Overview() {
  const scope = useValidationScope();
  const t = useCopy();
  const summary = useQuery({
    queryKey: [...scope.key, "summary"],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/validation/lifecycle/summary", { signal })),
  });
  const recent = useQuery({
    queryKey: [...scope.key, "runs", "recent"],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons", {
          params: { query: { limit: 5 } },
          signal,
        }),
      ),
  });
  const latest = summary.data?.latest_run;
  const acceptance = summary.data?.latest_acceptance;
  const canRun = scope.permissions.includes("validation.run");
  return (
    <div className="space-y-5">
      <PageHeading
        title={t("lifecycle")}
        action={
          canRun && (
            <LinkButton to={lifecyclePath + "/runs/new"} primary>
              <Plus />
              {t("newRun")}
            </LinkButton>
          )
        }
      />
      <QueryMessage
        pending={summary.isPending}
        error={summary.error}
        retry={() => void summary.refetch()}
      />
      {summary.data && !latest && (
        <Surface>
          <EmptyState title={t("noRuns")} />
        </Surface>
      )}
      {latest && (
        <>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-muted-foreground">
            <span>{t("latestRun")}</span>
            <Link
              to={runPath(latest.id)}
              className="font-medium text-primary hover:underline"
            >
              {headingValue(latest.id)}
            </Link>
            <StatusBadge value={latest.state} />
            <DateValue value={latest.completed_at ?? latest.created_at} />
            {latest.left_source?.release_id && (
              <span>
                {t("sourceRelease")} ·{" "}
                <code>{headingValue(latest.left_source.release_id)}</code>
              </span>
            )}
            {latest.right_source?.revision_id && (
              <span>
                {t("revision")} ·{" "}
                <code>{headingValue(latest.right_source.revision_id)}</code>
              </span>
            )}
          </div>
          <CoverageStrip coverage={latest.coverage} runId={latest.id} />
          <CoverageMatrix domains={latest.domains} run={latest} showStages />
          <div className="grid gap-4 xl:grid-cols-[minmax(0,2fr)_minmax(16rem,1fr)]">
            <Surface title={t("priorities")}>
              <FindingsRows items={summary.data?.priorities ?? []} compact />
            </Surface>
            <Surface title={t("readiness")}>
              <div className="space-y-3 p-4 text-sm">
                <CountLink
                  title={t("openBlocking")}
                  count={summary.data?.open_blocking ?? 0}
                  to={runPath(latest.id) + "?blocking=true"}
                />
                <CountLink
                  title={t("remediation")}
                  count={summary.data?.open_remediation ?? 0}
                  to={lifecyclePath + "/remediation"}
                />
                <CountLink
                  title={t("acceptedRisks")}
                  count={summary.data?.accepted_risks ?? 0}
                  to={runPath(latest.id) + "?status=accepted_risk"}
                />
                <div className="border-t pt-3">
                  {acceptance ? (
                    <Link
                      to={acceptancePath + "/" + acceptance.id}
                      className="inline-flex items-center gap-2 hover:underline"
                    >
                      <StatusBadge value={acceptance.conclusion} />
                      <DateValue value={acceptance.signed_at} />
                    </Link>
                  ) : (
                    <p className="text-muted-foreground">{t("noAcceptance")}</p>
                  )}
                </div>
              </div>
            </Surface>
          </div>
        </>
      )}
      <Surface
        title={t("recentRuns")}
        action={
          <Button asChild variant="ghost" size="sm">
            <Link to={lifecyclePath + "/runs"}>
              {t("runs")}
              <ArrowRight />
            </Link>
          </Button>
        }
      >
        <QueryMessage
          pending={recent.isPending}
          error={recent.error}
          retry={() => void recent.refetch()}
        />
        {recent.data && <RunRows runs={recent.data.items} />}
      </Surface>
    </div>
  );
}

function CountLink({
  title,
  count,
  to,
}: {
  title: string;
  count: number;
  to: string;
}) {
  return (
    <Link
      to={to}
      className="flex items-center justify-between gap-2 rounded-md px-2 py-2 hover:bg-muted/50"
    >
      <span>{title}</span>
      <span className="font-semibold tabular-nums">{count}</span>
    </Link>
  );
}

function RunRows({ runs, cursor }: { runs: Run[]; cursor?: string }) {
  const t = useCopy();
  const label = useLabel();
  const { i18n } = useTranslation();
  const title = useComparisonTitle();
  if (!runs.length) return <EmptyState title={t("noRuns")} />;
  const dates = runs.map((run) =>
    historyDate(run.created_at, i18n.resolvedLanguage ?? i18n.language),
  );
  return (
    <Table className="min-w-[46rem] text-[13px]">
      <TableHeader>
        <TableRow className="bg-muted/25 hover:bg-muted/25 [&_th]:h-9">
          <TableHead scope="col">{t("deliveryScope")}</TableHead>
          <TableHead scope="col">{t("type")}</TableHead>
          <TableHead scope="col">{t("state")}</TableHead>
          <TableHead scope="col">{t("coverage")}</TableHead>
          <TableHead scope="col">{t("blocking")}</TableHead>
          <TableHead scope="col">{t("createdAt")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {runs.map((run, index) => {
          const ready = run.state === "complete" || run.state === "partial";
          const count = run.delivery_scope?.member_count;
          return (
            <Fragment key={run.id}>
              {dates[index] !== dates[index - 1] && (
                <TableRow className="bg-muted/25 hover:bg-muted/25">
                  <TableCell
                    colSpan={6}
                    className="py-1.5 text-xs font-medium text-muted-foreground"
                  >
                    {dates[index]}
                  </TableCell>
                </TableRow>
              )}
              <TableRow className="[&_td]:py-2.5">
                <TableCell className="max-w-64 whitespace-normal">
                  <Link
                    to={historyLink(runPath(run.id), cursor, "history_cursor")}
                    className="font-semibold text-foreground hover:text-primary hover:underline"
                  >
                    {recordedScope(run, t, label)}
                  </Link>
                  {count !== undefined && count > 1 && (
                    <p className="text-xs tabular-nums text-muted-foreground">
                      {t("deliveryMemberCount", { count })}
                    </p>
                  )}
                </TableCell>
                <TableCell>
                  {title(run)}
                  <div className="text-xs text-muted-foreground" title={run.id}>
                    {run.delivery_phase
                      ? label("deliveryPhases", run.delivery_phase)
                      : headingValue(run.id)}
                  </div>
                </TableCell>
                <TableCell>
                  <StatusBadge value={run.state} />
                </TableCell>
                <TableCell className="tabular-nums">
                  {ready && run.coverage.eligible > 0
                    ? `${run.coverage.compared} / ${run.coverage.eligible}`
                    : "—"}
                </TableCell>
                <TableCell
                  className={cn(
                    "tabular-nums",
                    ready &&
                      run.coverage.blocking > 0 &&
                      "font-semibold text-destructive",
                  )}
                >
                  {ready ? run.coverage.blocking : "—"}
                </TableCell>
                <TableCell>
                  <DateValue value={run.created_at} />
                </TableCell>
              </TableRow>
            </Fragment>
          );
        })}
      </TableBody>
    </Table>
  );
}

export function RunIndex() {
  const t = useCopy();
  const scope = useValidationScope();
  const [params] = useFilters();
  const cursor = params.get("cursor") ?? undefined;
  const runs = useQuery({
    queryKey: [...scope.key, "runs", cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons", {
          params: { query: { cursor, limit: 30 } },
          signal,
        }),
      ),
  });
  return (
    <div className="space-y-4">
      <RecordHeader
        title={t("deliveryHistory")}
        action={
          <div className="flex flex-wrap items-center gap-2">
            <Button asChild variant="ghost">
              <Link to={lifecyclePath + "/analysis"}>
                {t("deliveryAdvancedOverview")}
              </Link>
            </Button>
            {scope.permissions.includes("validation.run") && (
              <LinkButton to={lifecyclePath + "/runs/new"} primary>
                <Plus />
                {t("deliveryAdvanced")}
              </LinkButton>
            )}
          </div>
        }
      />
      <QueryMessage
        pending={runs.isPending}
        error={runs.error}
        retry={() => void runs.refetch()}
      />
      {runs.data && (
        <Surface>
          <RunRows runs={runs.data.items} cursor={cursor} />
          <Pagination
            size={runs.data.items.length}
            next={runs.data.has_more ? runs.data.next_cursor : undefined}
          />
        </Surface>
      )}
    </div>
  );
}

export function RunDetail() {
  const { runId } = useParams();
  const scope = useValidationScope();
  const t = useCopy();
  const label = useLabel();
  const title = useComparisonTitle();
  const query = useQuery({
    queryKey: [...scope.key, "run", runId],
    enabled: !!runId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons/{run_id}", {
          params: { path: { run_id: runId! } },
          signal,
        }),
      ),
    refetchInterval: ({ state }) =>
      state.data?.state === "queued" || state.data?.state === "running"
        ? 2500
        : false,
  });
  const run = query.data;
  const startDelivery = useStartDelivery();
  const [filters, updateFilters] = useFilters();
  const checkKey = filters.get("check_key") ?? undefined;
  const isDelivery = !!run?.delivery_baselines;
  const { hash } = useLocation();
  const view = selectFrom(
    ["findings", "matrix", "evidence"] as const,
    filters.get("view"),
  );
  const currentView =
    view ?? (hash === "#comparison-coverage" ? "matrix" : "findings");
  const shownId = run?.id;
  const hasCoverage = run && run.state !== "queued" && run.state !== "running";
  useEffect(() => {
    if (
      hasCoverage &&
      (hash === "#comparison-coverage" || hash === "#delivery-findings")
    ) {
      document
        .getElementById(hash.slice(1))
        ?.scrollIntoView({ block: "start" });
    }
  }, [shownId, hasCoverage, hash, checkKey, currentView]);
  const client = useQueryClient();
  const canRun = scope.permissions.includes("validation.run");
  const previous = useQuery({
    queryKey: [...scope.key, "run", run?.previous_run_id],
    enabled: !!run?.previous_run_id,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons/{run_id}", {
          params: { path: { run_id: run!.previous_run_id! } },
          signal,
        }),
      ),
  });
  const cancellation = useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/validation/lifecycle/comparisons/{run_id}/cancel", {
          params: { path: { run_id: id }, header: csrfHeaders() },
        }),
      ),
    onSuccess: (updated) => {
      client.setQueryData([...scope.key, "run", updated.id], updated);
      void client.invalidateQueries({ queryKey: [...scope.key, "runs"] });
      void client.invalidateQueries({ queryKey: [...scope.key, "summary"] });
      void client.invalidateQueries({ queryKey: [...scope.key, "delivery"] });
    },
  });
  if (!run)
    return (
      <QueryMessage
        pending={query.isPending}
        error={query.error}
        retry={() => void query.refetch()}
      />
    );
  const active = run.state === "queued" || run.state === "running";
  return (
    <div className="space-y-5">
      <RecordHeader
        title={title(run)}
        back={{
          to: withDeliveryScope(
            historyLink(lifecyclePath + "/runs", filters.get("history_cursor")),
            filters,
            run,
          ),
          label: t("deliveryHistory"),
        }}
        description={
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge value={run.state} />
            <span>{recordedScope(run, t, label)}</span>
            {run.delivery_phase && (
              <span>{label("deliveryPhases", run.delivery_phase)}</span>
            )}
            <span aria-hidden>·</span>
            <DateValue value={run.completed_at ?? run.created_at} />
          </div>
        }
        action={
          active && canRun ? (
            <Button
              variant="outline"
              disabled={cancellation.isPending}
              onClick={() => cancellation.mutate(run.id)}
            >
              <CircleStop />
              {t("cancelRun")}
            </Button>
          ) : (
            !active && (
              <div className="flex flex-wrap gap-2">
                {canRun &&
                  (isDelivery ? (
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() =>
                        startDelivery.mutate({
                          scope: run.delivery_scope
                            ? {
                                type: run.delivery_scope.type,
                                id: run.delivery_scope.id,
                              }
                            : undefined,
                          phase: run.delivery_phase,
                          previous_run_id: run.id,
                          check_key: run.delivery_check_key,
                        })
                      }
                      disabled={startDelivery.isPending}
                    >
                      <RotateCcw aria-hidden />
                      {t(
                        startDelivery.isPending
                          ? "deliverySubmitting"
                          : "deliveryRecheck",
                      )}
                    </Button>
                  ) : (
                    <LinkButton
                      to={lifecyclePath + "/runs/new?previous_run_id=" + run.id}
                    >
                      <RotateCcw />
                      {t("recompare")}
                    </LinkButton>
                  ))}
                {(run.state === "complete" || run.state === "partial") &&
                  isDelivery && (
                    <LinkButton
                      to={withDeliveryScope(
                        acceptancePath + "?run_id=" + run.id,
                        filters,
                        run,
                      )}
                      primary={scope.permissions.includes("validation.signoff")}
                    >
                      {t(
                        run.delivery_phase === "planning"
                          ? "deliveryConfirmPlanning"
                          : "signoffLink",
                      )}
                    </LinkButton>
                  )}
              </div>
            )
          )
        }
      />
      <QueryMessage error={cancellation.error || startDelivery.error} />
      {run.previous_run_id && (
        <Surface title={t("recheckChanges")}>
          {previous.data ? (
            <RecheckSummary current={run} previous={previous.data} />
          ) : (
            <div className="p-4">
              <QueryMessage
                pending={previous.isPending}
                error={previous.error}
                retry={() => void previous.refetch()}
              />
            </div>
          )}
        </Surface>
      )}
      {run.message && (
        <p className="flex items-start gap-2 rounded-md border border-warning/30 bg-warning/5 p-3 text-sm text-warning">
          <CircleAlert className="size-4 shrink-0" />
          {run.message}
        </p>
      )}
      {active ? (
        <Surface>
          <EmptyState title={label("states", run.state)} />
        </Surface>
      ) : (
        <CoverageStrip coverage={run.coverage} runId={run.id} />
      )}
      <Tabs
        value={active ? "evidence" : currentView}
        onValueChange={(value) => updateFilters({ view: value })}
      >
        {!active && (
          <TabsList
            variant="line"
            className="h-auto max-w-full flex-wrap justify-start"
          >
            <TabsTrigger value="findings">{t("findings")}</TabsTrigger>
            <TabsTrigger value="matrix">{t("matrix")}</TabsTrigger>
            <TabsTrigger value="evidence">
              {t("pinnedDeliveryEvidence")}
            </TabsTrigger>
          </TabsList>
        )}
        {!active && (
          <>
            <TabsContent value="findings" className="min-w-0 pt-2">
              <FindingResults run={run} />
            </TabsContent>
            <TabsContent value="matrix" className="min-w-0 pt-2">
              <div
                id={
                  !run.delivery_rows && run.delivery_checks
                    ? "comparison-coverage"
                    : undefined
                }
              >
                {run.delivery_rows ? (
                  <DeliveryMatrix
                    rows={run.delivery_rows}
                    run={run}
                    phase={run.delivery_phase}
                    currentScope={run.delivery_scope}
                    planningRevision={
                      run.delivery_baselines?.planning?.revision_id
                    }
                    frozen
                  />
                ) : isDelivery && run.delivery_checks ? (
                  <DeliveryChecklist
                    checks={run.delivery_checks}
                    runId={run.id}
                    selected={checkKey}
                  />
                ) : (
                  <CoverageMatrix domains={run.domains} run={run} />
                )}
              </div>
            </TabsContent>
          </>
        )}
        <TabsContent value="evidence" className="space-y-4 pt-2">
          {isDelivery ? (
            <DeliveryBaselines
              baselines={run.delivery_baselines ?? {}}
              frozen
            />
          ) : (
            <div className="grid gap-4 lg:grid-cols-2">
              <SourceDetails
                title={t("left")}
                source={run.left_source}
                baseline={run.request.left_baseline}
              />
              <SourceDetails
                title={t("right")}
                source={run.right_source}
                baseline={run.request.right_baseline}
              />
            </div>
          )}
          <dl className="grid gap-4 border-t pt-4 text-sm sm:grid-cols-2 xl:grid-cols-4">
            <div>
              <dt className="text-muted-foreground">{t("runDetail")}</dt>
              <dd>
                <Identifier value={run.id} />
              </dd>
            </div>
            <div>
              <dt className="text-muted-foreground">{t("ruleSet")}</dt>
              <dd>
                <code>{run.rule_set_revision}</code>
              </dd>
            </div>
            <div>
              <dt className="text-muted-foreground">{t("engineVersion")}</dt>
              <dd>
                <code>{run.engine_version}</code>
              </dd>
            </div>
            <div>
              <dt className="text-muted-foreground">{t("creator")}</dt>
              <dd>
                <Identifier value={run.requested_by} />
              </dd>
            </div>
          </dl>
        </TabsContent>
      </Tabs>
    </div>
  );
}

function RecheckSummary({
  current,
  previous,
}: {
  current: Run;
  previous: Run;
}) {
  const t = useCopy();
  const coverage = (run: Run) =>
    ratio(run.coverage.compared, run.coverage.eligible) +
    " (" +
    run.coverage.compared +
    " / " +
    run.coverage.eligible +
    ")";
  const metrics = [
    ["coverage", coverage(previous), coverage(current)],
    [
      "differences",
      previous.coverage.differences,
      current.coverage.differences,
    ],
    ["blocking", previous.coverage.blocking, current.coverage.blocking],
  ] as const;
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">{t("metric")}</TableHead>
          <TableHead scope="col">
            <Link
              className="text-primary hover:underline"
              to={runPath(previous.id)}
            >
              {t("previousRun")} · {headingValue(previous.id)}
            </Link>
          </TableHead>
          <TableHead scope="col">{t("currentRun")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {metrics.map(([field, before, after]) => (
          <TableRow key={field}>
            <TableCell>{t(field)}</TableCell>
            <TableCell className="tabular-nums">{before}</TableCell>
            <TableCell className="tabular-nums font-medium">
              {current.state === "queued" || current.state === "running"
                ? "—"
                : after}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function selectFrom<T extends string>(
  choices: readonly T[],
  value: string | null,
): T | undefined {
  return choices.find((item) => item === value);
}

export function FindingIndex({ remediation }: { remediation?: boolean }) {
  const t = useCopy();
  return (
    <div className="space-y-4">
      <PageHeading title={t(remediation ? "remediation" : "findings")} />
      <FindingResults remediation={remediation} />
    </div>
  );
}

export function formatValue(value?: Schema["LifecycleValue"]) {
  if (!value) return "—";
  return (
    [
      value.text,
      value.number !== undefined
        ? [value.number, value.unit]
            .filter((item) => item !== undefined)
            .join(" ")
        : undefined,
      value.boolean !== undefined ? String(value.boolean) : undefined,
      ...(value.items ?? []),
      ...(value.ids ?? []),
    ]
      .filter(Boolean)
      .join(" · ") || "—"
  );
}

function FindingsRows({
  items,
  compact,
  includeRun,
  from,
}: {
  items: Finding[];
  compact?: boolean;
  includeRun?: boolean;
  from?: "findings" | "remediation";
}) {
  const t = useCopy();
  const label = useLabel();
  const [params] = useFilters();
  if (!items.length) return <EmptyState title={t("noFindings")} />;
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead scope="col">{t("subject")}</TableHead>
          <TableHead scope="col">{t("classification")}</TableHead>
          {!compact && (
            <>
              <TableHead scope="col">{t("left")}</TableHead>
              <TableHead scope="col">{t("right")}</TableHead>
            </>
          )}
          <TableHead scope="col">{t("status")}</TableHead>
          {!compact && <TableHead scope="col">{t("createdAt")}</TableHead>}
        </TableRow>
      </TableHeader>
      <TableBody>
        {items.map((item) => {
          const destination = new URLSearchParams(params);
          if (from) destination.set("from", from);
          const path =
            findingPath(item.id) + (destination.size ? "?" + destination : "");
          return (
            <TableRow key={item.id}>
              <TableCell className="min-w-36 whitespace-normal">
                <Link
                  className="font-medium text-primary hover:underline"
                  to={path}
                >
                  {item.subject.label ||
                    headingValue(item.subject.asset_id ?? item.id)}
                </Link>
                <p className="mt-0.5 text-xs text-muted-foreground">
                  {label("domains", item.domain)} · {item.rule.key}
                </p>
                {includeRun && (
                  <Link
                    to={runPath(item.run_id)}
                    className="mt-0.5 inline-block font-mono text-xs text-primary hover:underline"
                  >
                    {headingValue(item.run_id)}
                  </Link>
                )}
              </TableCell>
              <TableCell>
                <div className="flex flex-wrap items-center gap-1.5">
                  <StatusBadge group="findings" value={item.outcome} />
                  {item.blocking && (
                    <Badge
                      variant="outline"
                      className="border-destructive/30 text-destructive"
                    >
                      {t("blocking")}
                    </Badge>
                  )}
                </div>
                {!compact && (
                  <div className="mt-1">
                    <StatusBadge group="severity" value={item.severity} />
                  </div>
                )}
              </TableCell>
              {!compact &&
                [item.left, item.right].map((side, index) => (
                  <TableCell
                    key={index}
                    className="min-w-28 max-w-52 whitespace-normal"
                  >
                    <p
                      title={formatValue(side.value)}
                      className="line-clamp-2 break-words"
                    >
                      {formatValue(side.value)}
                    </p>
                    {side.state !== "present" && (
                      <div className="mt-1">
                        <StatusBadge value={side.state} />
                      </div>
                    )}
                  </TableCell>
                ))}
              <TableCell>
                <StatusBadge value={item.disposition} />
                {item.reference && (
                  <p className="mt-1 font-mono text-xs text-muted-foreground">
                    {headingValue(item.reference.id)}
                  </p>
                )}
              </TableCell>
              {!compact && (
                <TableCell>
                  <DateValue value={item.detected_at} />
                </TableCell>
              )}
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}

function FindingResults({
  run,
  remediation,
}: {
  run?: Run;
  remediation?: boolean;
}) {
  const t = useCopy();
  const scope = useValidationScope();
  const label = useLabel();
  const { i18n, t: translate } = useTranslation();
  const locale = i18n.resolvedLanguage ?? i18n.language;
  const exportLabels = exportCopy(locale);
  const [params, update] = useFilters();
  const statusOptions = remediation ? remediationStatuses : allStatuses;
  const status = selectFrom(statusOptions, params.get("status"));
  const check = run?.delivery_checks?.find(
    (item) => item.key === params.get("check_key"),
  );
  const query = {
    cursor: params.get("cursor") ?? undefined,
    limit: 30,
    domain: selectFrom(domains, params.get("domain")),
    outcome: selectFrom(outcomes, params.get("outcome")),
    status,
    check_key: check?.key,
    scope_type: (params.get("row_scope_type") ??
      (remediation ? params.get("scope_type") : null) ??
      undefined) as Schema["LifecycleDeliveryScopeType"] | undefined,
    scope_id:
      params.get("row_scope_id") ??
      (remediation ? params.get("scope_id") : null) ??
      undefined,
    open_only: remediation || undefined,
    severity: selectFrom(severities, params.get("severity")),
    asset_id: params.get("asset_id") ?? undefined,
    blocking: params.has("blocking")
      ? params.get("blocking") === "true"
      : undefined,
    q: params.get("q")?.trim().slice(0, 150) || undefined,
    source: params.get("source") ?? undefined,
  };
  const page = useQuery({
    queryKey: [...scope.key, "findings", run?.id, query],
    queryFn: ({ signal }) => fetchPage(query, signal),
  });
  async function fetchPage(
    filters: typeof query,
    signal?: AbortSignal,
  ): Promise<Page> {
    return run
      ? unwrap(
          await api.GET("/validation/lifecycle/comparisons/{run_id}/findings", {
            params: { path: { run_id: run.id }, query: filters },
            signal,
          }),
        )
      : unwrap(
          await api.GET("/validation/lifecycle/findings", {
            params: { query: filters },
            signal,
          }),
        );
  }
  const controller = useRef<AbortController>(undefined);
  const [exportedCount, setExportedCount] = useState(0);
  useEffect(
    () => () => controller.current?.abort(),
    [scope.project, scope.deployment, run?.id],
  );
  const exportResults = useMutation({
    mutationFn: async (type: "csv" | "evidence" | "report") => {
      controller.current = new AbortController();
      const signal = controller.current.signal;
      setExportedCount(0);
      const rows: Finding[] = [];
      const outcomes: Array<typeof query.outcome> =
        type === "evidence"
          ? [undefined, "matched"]
          : [type === "csv" ? query.outcome : undefined];
      try {
        for (const outcome of outcomes) {
          let cursor: string | undefined;
          do {
            const result = await fetchPage(
              type === "csv"
                ? { ...query, cursor, limit: 200 }
                : {
                    cursor,
                    limit: 200,
                    domain: undefined,
                    outcome,
                    status: undefined,
                    severity: undefined,
                    asset_id: undefined,
                    check_key: undefined,
                    scope_type: undefined,
                    scope_id: undefined,
                    open_only: undefined,
                    blocking: undefined,
                    q: undefined,
                    source: undefined,
                  },
              signal,
            );
            rows.push(...result.items);
            if (!signal.aborted) setExportedCount(rows.length);
            cursor = result.has_more ? result.next_cursor : undefined;
          } while (cursor && !signal.aborted);
          if (signal.aborted) return;
        }
      } catch (error) {
        if (signal.aborted) return;
        throw error;
      }
      if (type === "report" && run) {
        downloadFile(
          `keel-comparison-${run.id}.html`,
          runReportHtml(run, rows, locale, t, label, formatValue),
          "text/html;charset=utf-8",
        );
      } else if (type === "evidence" && run) {
        downloadFile(
          `lifecycle-${run.id}-evidence.json`,
          JSON.stringify({ run, findings: rows }, null, 2),
          "application/json",
        );
      } else {
        downloadFile(
          `lifecycle-${run?.id ?? "findings"}.csv`,
          "\ufeff" +
            [
              [
                "id",
                "run_id",
                "subject",
                "asset_id",
                "domain",
                "rule",
                "outcome",
                "severity",
                "blocking",
                "left",
                "right",
                "disposition",
              ],
              ...rows.map((row) => [
                row.id,
                row.run_id,
                row.subject.label,
                row.subject.asset_id,
                row.domain,
                row.rule.key,
                row.outcome,
                row.severity,
                row.blocking,
                formatValue(row.left.value),
                formatValue(row.right.value),
                row.disposition,
              ]),
            ]
              .map((row) => row.map(csvField).join(","))
              .join("\r\n"),
          "text/csv;charset=utf-8",
        );
      }
    },
  });
  const filterFields = [
    {
      name: "domain",
      options: domains,
      group: "domains",
      title: t("domain"),
      value: query.domain,
    },
    {
      name: "outcome",
      options: outcomes,
      group: "findings",
      title: t("classification"),
      value: query.outcome,
    },
    {
      name: "severity",
      options: severities,
      group: "severity",
      title: t("severity"),
      value: query.severity,
    },
    {
      name: "status",
      options: statusOptions,
      group: "states",
      title: t("status"),
      value: query.status,
    },
    {
      name: "source",
      options: ["cmdb", "kickoff", "topology", "fabric", "provision", "flows"],
      group: "sources",
      title: t("source"),
      value: query.source,
    },
  ];
  return (
    <Surface
      id={run?.delivery_checks ? "delivery-findings" : undefined}
      title={t(remediation ? "remediationItems" : "findings")}
      action={
        exportResults.isPending ? (
          <div className="flex items-center gap-2">
            <span
              className="text-sm tabular-nums text-muted-foreground"
              role="status"
            >
              {exportLabels.exporting} · {exportedCount}
            </span>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => controller.current?.abort()}
            >
              {exportLabels.cancel}
            </Button>
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-1.5">
            {run?.evidence_hash && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => exportResults.mutate("report")}
              >
                <FileText />
                {exportLabels.report}
              </Button>
            )}
            {run?.evidence_hash && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => exportResults.mutate("evidence")}
              >
                <Layers3 />
                {t("downloadEvidence")}
              </Button>
            )}
            {!!page.data?.items.length && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => exportResults.mutate("csv")}
              >
                <Download />
                {t("downloadCsv")}
              </Button>
            )}
          </div>
        )
      }
    >
      <div
        className="flex flex-wrap gap-2 border-b p-3"
        role="group"
        aria-label={t("filters")}
      >
        <Label htmlFor="finding-search" className="sr-only">
          {t("search")}
        </Label>
        <Input
          id="finding-search"
          placeholder={t("search")}
          defaultValue={query.q}
          key={query.q ?? ""}
          maxLength={150}
          className="h-9 min-w-40 flex-1"
          onBlur={(event) => {
            const q = event.target.value.trim() || undefined;
            if (q !== query.q) update({ q, cursor: undefined });
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") event.currentTarget.blur();
          }}
        />
        {!!run?.delivery_checks?.length && (
          <Select
            value={check?.key ?? "all"}
            onValueChange={(value) =>
              update({
                check_key: value === "all" ? undefined : value,
                cursor: undefined,
              })
            }
          >
            <SelectTrigger
              aria-label={t("deliveryCheckFilter")}
              className="h-9 max-w-56"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">
                {t("deliveryCheckFilter")} · {t("all")}
              </SelectItem>
              {run.delivery_checks.map((item) => (
                <SelectItem value={item.key} key={item.key}>
                  {deliveryCheckName(item, translate)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        {filterFields.map(({ name, options, group, title, value }) => (
          <Select
            key={name}
            value={value ?? "all"}
            onValueChange={(value) =>
              update({
                [name]: value === "all" ? undefined : value,
                cursor: undefined,
              })
            }
          >
            <SelectTrigger aria-label={title} className="h-9 max-w-52 min-w-24">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">
                {title} · {t("all")}
              </SelectItem>
              {options.map((item) => (
                <SelectItem key={item} value={item}>
                  {label(group, item)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ))}
        <Button
          size="sm"
          variant={query.blocking ? "secondary" : "outline"}
          aria-pressed={!!query.blocking}
          onClick={() =>
            update({
              blocking: query.blocking ? undefined : "true",
              cursor: undefined,
            })
          }
        >
          {t("blocking")}
        </Button>
        {(query.asset_id ||
          query.q ||
          query.domain ||
          query.outcome ||
          query.source ||
          query.blocking ||
          query.severity ||
          query.check_key ||
          params.has("row_scope_type") ||
          query.status) && (
          <Button
            size="sm"
            variant="ghost"
            onClick={() =>
              update({
                asset_id: undefined,
                check_key: undefined,
                row_scope_type: undefined,
                row_scope_id: undefined,
                domain: undefined,
                outcome: undefined,
                status: undefined,
                severity: undefined,
                cursor: undefined,
                q: undefined,
                blocking: undefined,
                source: undefined,
              })
            }
          >
            {t("reset")}
          </Button>
        )}
      </div>
      <QueryMessage
        pending={page.isPending}
        error={page.error || exportResults.error}
        retry={page.error ? () => void page.refetch() : undefined}
      />
      {page.data && (
        <>
          <FindingsRows
            items={page.data.items}
            includeRun={!run}
            from={!run ? (remediation ? "remediation" : "findings") : undefined}
          />
          <Pagination
            size={page.data.items.length}
            next={page.data.has_more ? page.data.next_cursor : undefined}
          />
        </>
      )}
    </Surface>
  );
}

function csvField(value: unknown) {
  const text = value === undefined || value === null ? "" : formatField(value);
  const safe = /^[=+\-@\t\r]/.test(text) ? "'" + text : text;
  return '"' + safe.replaceAll('"', '""') + '"';
}

export function Profiles() {
  const t = useCopy();
  const label = useLabel();
  const { data, error, isPending, refetch } = useProfileList();
  return (
    <div className="space-y-4">
      <PageHeading title={t("profiles")} />
      <QueryMessage
        pending={isPending}
        error={error}
        retry={() => void refetch()}
      />
      {data?.items.length === 0 && (
        <Surface>
          <EmptyState title={t("noProfiles")} />
        </Surface>
      )}
      {data?.items.map((profile) => (
        <Surface key={profile.revision_id}>
          <details className="group rounded-xl p-4">
            <summary className="cursor-pointer text-sm font-medium focus-visible:outline-2 focus-visible:outline-ring">
              {profile.label} ·{" "}
              <span className="text-muted-foreground">
                {label("types", profile.comparison_type)} ·{" "}
                {profile.rule_set_revision}
              </span>
            </summary>
            <div className="mt-4 space-y-3">
              <div className="flex flex-wrap gap-2">
                {profile.domains.map((domain) => (
                  <Badge variant="outline" key={domain}>
                    {label("domains", domain)}
                  </Badge>
                ))}
              </div>
              <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                {t("revision")} <Identifier value={profile.revision_id} />
              </div>
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">{t("rule")}</TableHead>
                    <TableHead scope="col">{t("description")}</TableHead>
                    <TableHead scope="col">{t("authority")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {profile.rules.map((rule) => (
                    <TableRow key={rule.key}>
                      <TableCell>
                        <code title={rule.key}>{rule.key}</code>
                        <p className="mt-1 text-xs text-muted-foreground">
                          {rule.version} · {rule.comparator}
                        </p>
                        <div className="mt-1 flex gap-1">
                          <StatusBadge group="severity" value={rule.severity} />
                          {rule.blocking && (
                            <Badge variant="outline">{t("blocking")}</Badge>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className="min-w-40 whitespace-normal">
                        {rule.explanation}
                      </TableCell>
                      <TableCell className="whitespace-normal">
                        {rule.authority_policy ?? "—"}
                        <p className="text-xs text-muted-foreground">
                          {rule.freshness_policy}
                        </p>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          </details>
        </Surface>
      ))}
    </div>
  );
}
