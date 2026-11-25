import { useEffect, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRight,
  Cable,
  Check as CheckIcon,
  CircleAlert,
  CircleCheck,
  FileCheck2,
  HardDrive,
  Layers3,
  ListChecks,
  LoaderCircle,
  RotateCcw,
  Search,
  X,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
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
  acceptancePath,
  EmptyState,
  headingValue,
  QueryMessage,
  runPath,
  StatusBadge,
  Surface,
  useCopy,
  useFilters,
  useLabel,
  useValidationScope,
} from "./shared";
import { DeliveryMatrix } from "./DeliveryMatrix";
import {
  clearMatrix,
  deliveryCheckName,
  deliveryScopeSearch,
  DeliveryBaselines,
  DeliverySourceLink,
  isDeliveryActive,
  phases,
  scopeKey,
  selected,
  sourceStages,
  toScopeInput,
  useDeliveryWorkbench,
  useStartDelivery,
  withDeliveryScope,
  type Check,
  type Phase,
  type Run,
  type Schema,
} from "./delivery-api";

export { DeliveryMatrix } from "./DeliveryMatrix";
export {
  deliveryCheckName,
  DeliveryBaselines,
  DeliverySourceLink,
  useComparisonTitle,
  useStartDelivery,
  withDeliveryScope,
} from "./delivery-api";

export function DeliveryChecklist({
  checks,
  runId,
  selected: checkKey,
}: {
  checks: Check[];
  runId?: string;
  selected?: string;
}) {
  const t = useCopy();
  const { t: translate } = useTranslation();
  return (
    <Surface title={t("deliveryChecks")}>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t("deliveryCheck")}</TableHead>
            <TableHead>{t("state")}</TableHead>
            <TableHead>{t("evaluated")}</TableHead>
            <TableHead>{t("deliveryNextAction")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {checks.map((check) => (
            <TableRow
              key={check.key}
              className={checkKey === check.key ? "bg-primary/5" : undefined}
            >
              <TableCell className="whitespace-normal">
                <div className="font-medium">
                  {deliveryCheckName(check, translate)}
                </div>
                {check.reason && (
                  <p className="mt-1 text-xs text-muted-foreground">
                    {t(`deliveryReasons.${check.reason}`, {
                      defaultValue: check.reason,
                    })}
                  </p>
                )}
              </TableCell>
              <TableCell>
                <StatusBadge value={check.state} group="deliveryStates" />
              </TableCell>
              <TableCell className="tabular-nums">
                {check.compared !== undefined && check.eligible !== undefined
                  ? `${check.compared} / ${check.eligible}`
                  : t("noValue")}
              </TableCell>
              <TableCell>
                {(check.run_id ?? runId) && check.state !== "not_applicable" ? (
                  <Link
                    to={
                      runPath((check.run_id ?? runId)!) +
                      "?" +
                      new URLSearchParams({
                        check_key: check.key,
                        ...(check.state === "passed"
                          ? { outcome: "matched" }
                          : {}),
                      }) +
                      "#delivery-findings"
                    }
                    className="text-primary hover:underline"
                  >
                    {t(
                      check.differences
                        ? "deliveryReviewFindings"
                        : "deliveryViewEvidence",
                    )}
                  </Link>
                ) : check.state === "missing_evidence" ? (
                  <DeliverySourceLink action={check.action} />
                ) : null}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Surface>
  );
}

const phaseIcons = {
  planning: Layers3,
  network_implementation: Cable,
  installed: HardDrive,
};

const phaseSources = {
  planning: "planning",
  network_implementation: "fabric",
  installed: "provision",
} as const;

type Workbench = Schema["LifecycleDeliveryWorkspace"];

function DeliveryConclusion({
  data,
  run,
  phase,
  params,
  action,
}: {
  data: Workbench;
  run?: Run;
  phase: Phase;
  params: URLSearchParams;
  action: ReactNode;
}) {
  const t = useCopy();
  const label = useLabel();
  const source = data[phaseSources[phase]];
  const scopeName =
    data.scope?.label ??
    label("deliveryScopeTypes", data.scope?.type ?? "project");
  const historical = data.latest_acceptance;
  const signed = historical?.run.id === run?.id && !!historical;
  const verdict = signed
    ? phase === "planning"
      ? t("deliveryPlanningSigned")
      : label("states", historical.conclusion)
    : t(
        data.ready_to_sign
          ? phase === "planning"
            ? "deliveryPlanningReady"
            : "deliveryVerdictReady"
          : data.sign_reason === "delivery_inputs_changed"
            ? "deliveryVerdictChanged"
            : !data.planning
              ? "deliveryVerdictNoPlan"
              : !run
                ? "deliveryVerdictUnchecked"
                : run.coverage.blocking > 0
                  ? "deliveryVerdictBlocked"
                  : "deliveryVerdictEvidence",
      );
  const reason =
    data.sign_reason &&
    !["delivery_check_required", "required_delivery_evidence_missing"].includes(
      data.sign_reason,
    ) &&
    data.can_run
      ? t(`deliveryReasons.${data.sign_reason}`, {
          defaultValue: data.sign_reason,
        })
      : undefined;
  const coverage = run?.coverage;
  const reportURL =
    signed && historical
      ? acceptancePath + "/" + historical.id
      : run && data.ready_to_sign
        ? acceptancePath +
          "?" +
          new URLSearchParams([
            ...deliveryScopeSearch(params, run),
            ["run_id", run.id],
          ])
        : undefined;
  const covered = coverage?.eligible
    ? Math.min(100, Math.round((coverage.compared / coverage.eligible) * 100))
    : undefined;
  return (
    <section
      className="overflow-hidden rounded-xl border bg-card"
      aria-labelledby="delivery-verdict-title"
    >
      <div className="grid min-w-0 divide-y lg:grid-cols-[minmax(0,1fr)_minmax(21rem,39%)] lg:divide-x lg:divide-y-0">
        <div className="min-w-0 bg-gradient-to-br from-primary/[0.07] to-card px-5 py-5 md:px-6">
          <div className="flex flex-wrap items-center gap-2 text-xs font-medium text-muted-foreground">
            <Layers3 className="size-4 text-primary" aria-hidden />
            <span title={scopeName}>{scopeName}</span>
            {data.scope?.member_count !== undefined && (
              <span className="border-l pl-2 tabular-nums">
                {t("deliveryMemberCount", { count: data.scope.member_count })}
              </span>
            )}
          </div>
          <h2
            id="delivery-verdict-title"
            className="mt-2.5 flex flex-wrap items-center gap-2 text-xl font-semibold tracking-tight"
          >
            {verdict}
          </h2>
          <p className="mt-2 flex min-h-5 flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
            {source ? (
              <>
                <span>
                  {t(
                    phase === "planning" && !source.release_id
                      ? "deliveryCommittedPlan"
                      : `deliveryStage_${phaseSources[phase]}`,
                  )}
                </span>
                {(source.revision_id ?? source.id) && (
                  <code
                    className="rounded-sm bg-muted px-1.5 py-0.5"
                    title={source.revision_id ?? source.id}
                  >
                    {headingValue(source.revision_id ?? source.id)}
                  </code>
                )}
                {(source.captured_at ?? source.known_at) && (
                  <DateValue value={source.captured_at ?? source.known_at} />
                )}
              </>
            ) : (
              t(`deliveryMissing_${phaseSources[phase]}`)
            )}
          </p>
          {reason && (
            <p className="mt-2 text-sm text-muted-foreground">{reason}</p>
          )}
          <div className="mt-4 flex flex-wrap items-center gap-2">
            {action}
            {reportURL && (
              <Button size="sm" variant="outline" asChild>
                <Link to={reportURL}>
                  <FileCheck2 aria-hidden />
                  {t(
                    signed
                      ? "openReport"
                      : phase === "planning"
                        ? "deliveryConfirmPlanning"
                        : "signoffLink",
                  )}
                </Link>
              </Button>
            )}
            {!data.can_run && !data.planning && (
              <DeliverySourceLink action="kickoff" />
            )}
            {!source && phase === "network_implementation" && (
              <DeliverySourceLink action="fabric" />
            )}
            {!source && phase === "installed" && (
              <DeliverySourceLink action="provision" />
            )}
          </div>
        </div>
        {coverage && run ? (
          <div className="grid min-w-0 content-center gap-4 px-5 py-4 md:px-6">
            <div>
              <div className="mb-2 flex items-center justify-between gap-2">
                <h3 className="text-sm font-medium">{t("deliveryCoverage")}</h3>
                <strong className="font-mono text-sm font-semibold tabular-nums">
                  {coverage.compared}/{coverage.eligible}
                </strong>
              </div>
              {covered !== undefined && (
                <div
                  role="meter"
                  aria-label={t("deliveryCoverage")}
                  aria-valuemin={0}
                  aria-valuemax={100}
                  aria-valuenow={covered}
                  className="h-1.5 overflow-hidden rounded-full bg-muted"
                >
                  <div
                    className="h-full rounded-full bg-primary motion-safe:transition-[width]"
                    style={{ width: covered + "%" }}
                  />
                </div>
              )}
            </div>
            <div className="grid grid-cols-3 divide-x text-xs text-muted-foreground">
              {(
                [
                  [
                    "deliveryPassedCount",
                    coverage.passed,
                    "text-success",
                    "?outcome=matched",
                  ],
                  [
                    "blocking",
                    coverage.blocking,
                    "text-destructive",
                    "?blocking=true",
                  ],
                  [
                    "deliveryEvidenceGap",
                    coverage.missing_evidence,
                    "text-warning",
                    undefined,
                  ],
                ] as const
              ).map(([key, count, color, query]) => {
                const metric = (
                  <>
                    <strong
                      className={cn(
                        "block font-mono text-lg font-semibold tabular-nums",
                        count > 0 ? color : "text-foreground",
                      )}
                    >
                      {count}
                    </strong>
                    {t(key)}
                  </>
                );
                return query && count > 0 ? (
                  <Link
                    key={key}
                    className="px-3 first:pl-0 hover:text-primary focus-visible:outline-2 focus-visible:outline-ring"
                    to={withDeliveryScope(
                      runPath(run.id) + query + "#delivery-findings",
                      params,
                      run,
                    )}
                  >
                    {metric}
                  </Link>
                ) : (
                  <span key={key} className="px-3 first:pl-0">
                    {metric}
                  </span>
                );
              })}
            </div>
          </div>
        ) : (
          <div className="grid min-w-0 content-center gap-2 px-5 py-4 md:px-6">
            <h3 className="text-sm font-medium">{t("deliveryEvidence")}</h3>
            <ul className="space-y-2 text-xs text-muted-foreground">
              {sourceStages.map(([stage]) => (
                <li
                  className="flex items-center justify-between gap-2"
                  key={stage}
                >
                  {t(`deliveryStage_${stage}`)}
                  <span
                    className={cn(
                      "flex items-center gap-1.5",
                      data[stage] && "text-success",
                    )}
                  >
                    {data[stage] ? (
                      <CircleCheck className="size-3.5" aria-hidden />
                    ) : (
                      <CircleAlert className="size-3.5" aria-hidden />
                    )}
                    {label(
                      "deliveryStates",
                      data[stage] ? "attached" : "missing_evidence",
                    )}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </section>
  );
}

export function DeliveryWorkspace() {
  const t = useCopy();
  const label = useLabel();
  const scope = useValidationScope();
  const [params, update] = useFilters();
  const workspace = useDeliveryWorkbench();
  const start = useStartDelivery(true);
  const data = workspace.data;
  const latest = data?.latest_run;
  const activeRunId = params.get("active_run") ?? undefined;
  const progress = useQuery({
    queryKey: [...scope.key, "run", activeRunId],
    enabled: !!activeRunId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons/{run_id}", {
          params: { path: { run_id: activeRunId! } },
          signal,
        }),
      ),
    refetchInterval: ({ state }) =>
      isDeliveryActive(state.data?.state) ? 1600 : false,
  });
  const client = useQueryClient();
  const observedRun = progress.data;
  useEffect(() => {
    if (observedRun && !isDeliveryActive(observedRun.state)) {
      void client.invalidateQueries({ queryKey: [...scope.key, "delivery"] });
    }
  }, [observedRun, client, scope.key]);
  const active = activeRunId
    ? progress.isPending || isDeliveryActive(progress.data?.state)
    : isDeliveryActive(latest?.state);
  const phase =
    data?.phase ?? selected(phases, params.get("phase")) ?? "planning";
  const summary =
    data?.sign_reason !== "delivery_inputs_changed" &&
    (latest?.state === "complete" || latest?.state === "partial")
      ? latest
      : undefined;
  const scopeOptions = data?.scope_options ?? [];
  const currentScope = data?.scope;
  const options =
    currentScope &&
    !scopeOptions.some((item) => scopeKey(item) === scopeKey(currentScope))
      ? [...scopeOptions, currentScope]
      : scopeOptions;
  const rows = data?.rows ?? [];
  const firstRow = rows[0];
  const totalChecks = summary?.delivery_checks;
  const canShowTotal =
    phase === "installed" &&
    currentScope &&
    summary?.delivery_scope &&
    scopeKey(summary.delivery_scope) === scopeKey(currentScope) &&
    totalChecks &&
    firstRow &&
    !rows.some((row) => scopeKey(row.scope) === scopeKey(currentScope)) &&
    !params.has("matrix_cursor") &&
    !params.has("q");
  const matrix = canShowTotal
    ? [
        {
          scope: currentScope,
          cells: firstRow.cells.map((cell) => ({
            ...cell,
            checks: totalChecks.filter((check) =>
              cell.checks.some((definition) => definition.key === check.key),
            ),
          })),
        },
        ...rows,
      ]
    : rows;
  const shownRun = activeRunId
    ? progress.data
    : isDeliveryActive(latest?.state)
      ? latest
      : undefined;
  const clearProgress = () => update({ active_run: undefined });

  return (
    <div className="min-w-0 space-y-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">
          {t("deliveryWorkbench")}
        </h1>
        {latest && !shownRun && (
          <Button size="sm" variant="ghost" asChild>
            <Link to={withDeliveryScope(runPath(latest.id), params, latest)}>
              <ListChecks aria-hidden />
              {t("deliveryLatestRun")}
            </Link>
          </Button>
        )}
      </header>
      <QueryMessage
        pending={workspace.isPending}
        error={workspace.error}
        retry={() => void workspace.refetch()}
      />
      {data && (
        <>
          <div
            className="grid grid-cols-3 border-b"
            role="group"
            aria-label={t("deliveryPhase")}
          >
            {phases.map((candidate) => {
              const Icon = phaseIcons[candidate];
              return (
                <button
                  className={cn(
                    "flex min-w-0 items-center justify-center gap-2 border-b-2 border-transparent px-2 py-2.5 text-xs font-medium transition-colors hover:bg-muted/50 hover:text-foreground focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring sm:text-sm",
                    candidate === phase
                      ? "border-primary text-primary"
                      : "text-muted-foreground",
                  )}
                  key={candidate}
                  type="button"
                  aria-pressed={candidate === phase}
                  onClick={() =>
                    update(
                      {
                        phase: candidate,
                        ...clearMatrix,
                        active_run: undefined,
                      },
                      false,
                    )
                  }
                >
                  <Icon className="size-4 shrink-0" aria-hidden />
                  <span>{label("deliveryPhases", candidate)}</span>
                </button>
              );
            })}
          </div>
          <DeliveryConclusion
            data={data}
            run={summary}
            phase={phase}
            params={params}
            action={
              scope.permissions.includes("validation.run") && data.can_run ? (
                <Button
                  size="sm"
                  disabled={active || start.isPending}
                  onClick={() =>
                    start.mutate({ scope: toScopeInput(currentScope), phase })
                  }
                >
                  {active || start.isPending ? (
                    <LoaderCircle
                      className="motion-safe:animate-spin"
                      aria-hidden
                    />
                  ) : summary ? (
                    <RotateCcw aria-hidden />
                  ) : (
                    <CheckIcon aria-hidden />
                  )}
                  {t(
                    active
                      ? "deliveryChecking"
                      : start.isPending
                        ? "deliverySubmitting"
                        : summary
                          ? "deliveryRecheck"
                          : "deliveryStart",
                  )}
                </Button>
              ) : undefined
            }
          />
          {start.isError && <QueryMessage error={start.error} />}
          {activeRunId && progress.isError && (
            <QueryMessage
              error={progress.error}
              retry={() => void progress.refetch()}
            />
          )}
          {shownRun && (
            <div
              className="flex flex-wrap items-center gap-x-3 gap-y-1.5 rounded-lg border bg-card px-4 py-2.5 text-sm"
              role="status"
            >
              <StatusBadge value={shownRun.state} />
              <span className="font-medium">
                {t(
                  shownRun.delivery_check_key
                    ? "deliveryFocusedRun"
                    : "deliveryWorkbench",
                )}
              </span>
              {shownRun.completed_at && (
                <DateValue value={shownRun.completed_at} />
              )}
              {shownRun.message && (
                <span className="text-muted-foreground">
                  {shownRun.message}
                </span>
              )}
              <Link
                className="ml-auto inline-flex items-center gap-1.5 text-primary hover:underline"
                to={withDeliveryScope(runPath(shownRun.id), params, shownRun)}
              >
                {t("deliveryOpenRun")}
                <ArrowUpRight className="size-3.5" aria-hidden />
              </Link>
              {activeRunId && !active && (
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onClick={clearProgress}
                  aria-label={t("deliveryDismissRun")}
                >
                  <X aria-hidden />
                </Button>
              )}
            </div>
          )}
          <div className="flex flex-wrap items-end gap-3">
            {options.length > 0 && (
              <div className="flex min-w-0 basis-56 flex-col gap-1.5">
                <label
                  htmlFor="validation-scope"
                  className="text-xs font-medium text-muted-foreground"
                >
                  {t("deliveryScope")}
                </label>
                <Select
                  value={scopeKey(currentScope ?? { type: "project" })}
                  onValueChange={(value) => {
                    const item = options.find(
                      (candidate) => scopeKey(candidate) === value,
                    );
                    if (item)
                      update(
                        {
                          scope_type: item.type,
                          scope_id: item.id,
                          ...clearMatrix,
                          active_run: undefined,
                        },
                        false,
                      );
                  }}
                >
                  <SelectTrigger
                    id="validation-scope"
                    className="w-full min-w-0 max-w-xs"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {options.map((item) => (
                      <SelectItem key={scopeKey(item)} value={scopeKey(item)}>
                        {item.label ?? label("deliveryScopeTypes", item.type)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            )}
            <form
              className="relative flex min-w-52 flex-1 gap-2"
              onSubmit={(event) => {
                event.preventDefault();
                const value = String(
                  new FormData(event.currentTarget).get("q") ?? "",
                ).trim();
                update({ q: value || undefined, ...clearMatrix }, false);
              }}
            >
              <Search
                className="pointer-events-none absolute left-3 top-3 size-4 text-muted-foreground"
                aria-hidden
              />
              <Input
                type="search"
                name="q"
                defaultValue={params.get("q") ?? ""}
                key={params.get("q") ?? ""}
                maxLength={120}
                className="min-w-0 pl-9"
                aria-label={t("deliverySearch")}
                placeholder={t("deliverySearch")}
              />
              <Button type="submit" variant="outline">
                {t("deliverySearchSubmit")}
              </Button>
              {params.has("q") && (
                <Button
                  type="button"
                  size="icon"
                  variant="ghost"
                  onClick={() => update({ q: undefined, ...clearMatrix })}
                  aria-label={t("deliveryClearSearch")}
                >
                  <X aria-hidden />
                </Button>
              )}
            </form>
          </div>
          {data.rows ? (
            <DeliveryMatrix
              rows={matrix}
              run={summary}
              running={active}
              phase={phase}
              currentScope={currentScope}
              planningRevision={data.planning?.revision_id}
              footer={
                (data.next_cursor || params.has("matrix_cursor")) && (
                  <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2">
                    <span className="text-xs text-muted-foreground">
                      {t("deliveryMatrixPage", { count: rows.length })}
                    </span>
                    <div className="flex gap-1">
                      <Button
                        size="sm"
                        variant="ghost"
                        disabled={!params.has("matrix_cursor")}
                        onClick={() => update({ ...clearMatrix }, false)}
                      >
                        {t("firstPage")}
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={!data.next_cursor}
                        onClick={() =>
                          update(
                            { ...clearMatrix, matrix_cursor: data.next_cursor },
                            false,
                          )
                        }
                      >
                        {t("nextPage")}
                      </Button>
                    </div>
                  </div>
                )
              }
            />
          ) : (
            <Surface>
              <EmptyState title={t("deliveryScopeEmpty")} />
            </Surface>
          )}
          <DeliveryBaselines baselines={data} />
        </>
      )}
    </div>
  );
}
