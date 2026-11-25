import { Fragment, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Download, FileCheck2, Fingerprint } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Label } from "@keel/ui/components/label";
import { Textarea } from "@keel/ui/components/textarea";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { Link, useNavigate, useParams } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { DeliveryChecklist } from "./Delivery";
import {
  DeliveryBaselines,
  useComparisonTitle,
  useDeliveryWorkbench,
  withDeliveryScope,
} from "./delivery-api";
import {
  CoverageMatrix,
  CoverageStrip,
  SourceDetails,
  formatValue,
  historyDate,
  historyLink,
  RecordHeader,
  recordedScope,
} from "./Results";
import {
  acceptancePath,
  downloadFile,
  EmptyState,
  headingValue,
  Identifier,
  lifecyclePath,
  LinkButton,
  newRequestKey,
  Pagination,
  QueryMessage,
  runPath,
  StatusBadge,
  Surface,
  useCopy,
  useFilters,
  useLabel,
  useValidationScope,
  writeHeaders,
} from "./shared";

type Schema = components["schemas"];
type Run = Schema["LifecycleRun"];
type Report = Schema["LifecycleAcceptance"];

export function AcceptanceIndex({
  historyOnly = false,
}: {
  historyOnly?: boolean;
}) {
  const t = useCopy();
  const label = useLabel();
  const { i18n } = useTranslation();
  const title = useComparisonTitle();
  const scope = useValidationScope();
  const [params] = useFilters();
  const cursor = params.get("cursor") ?? undefined;
  const runId = historyOnly ? null : params.get("run_id");
  const query = useQuery({
    queryKey: [...scope.key, "acceptance", cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/acceptance", {
          params: { query: { cursor, limit: 30 } },
          signal,
        }),
      ),
  });
  const run = useQuery({
    queryKey: [...scope.key, "run", runId],
    enabled: !!runId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons/{run_id}", {
          params: { path: { run_id: runId! } },
          signal,
        }),
      ),
  });
  const delivery = useDeliveryWorkbench(!historyOnly);
  const selected = historyOnly
    ? undefined
    : runId
      ? run.data
      : delivery.data?.latest_run;
  const signingTitle =
    selected?.delivery_phase === "planning"
      ? t("deliveryPlanningApproval")
      : t("deliverySignoff");
  const existing =
    query.data?.items.find((item) => item.run.id === selected?.id) ??
    (delivery.data?.latest_acceptance?.run.id === selected?.id
      ? delivery.data?.latest_acceptance
      : undefined);
  const latest = delivery.data?.latest_run?.id === selected?.id;
  const dates =
    query.data?.items.map((item) =>
      historyDate(item.signed_at, i18n.resolvedLanguage ?? i18n.language),
    ) ?? [];
  return (
    <div className="space-y-4">
      <RecordHeader title={t("acceptance")} />
      {runId && (run.isPending || run.isError) && (
        <QueryMessage
          pending={run.isPending}
          error={run.error}
          retry={() => void run.refetch()}
        />
      )}
      <div
        className={
          selected
            ? "grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_20rem]"
            : "space-y-4"
        }
      >
        <Surface title={t("signedReports")}>
          {query.isPending || query.isError ? (
            <div className="p-4">
              <QueryMessage
                pending={query.isPending}
                error={query.error}
                retry={() => void query.refetch()}
              />
            </div>
          ) : !query.data?.items.length ? (
            <EmptyState title={t("noSignedReports")}>
              {delivery.data && !selected && !runId && (
                <LinkButton to={withDeliveryScope(lifecyclePath, params)}>
                  {t("deliveryOpenActive")}
                </LinkButton>
              )}
            </EmptyState>
          ) : (
            <>
              <Table className="min-w-[39rem] text-[13px]">
                <TableHeader>
                  <TableRow className="bg-muted/25 hover:bg-muted/25 [&_th]:h-9">
                    {["deliveryScope", "conclusion", "signer", "signedAt"].map(
                      (field) => (
                        <TableHead key={field} scope="col">
                          {t(field)}
                        </TableHead>
                      ),
                    )}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {query.data.items.map((item, index) => (
                    <Fragment key={item.id}>
                      {dates[index] !== dates[index - 1] && (
                        <TableRow className="bg-muted/25 hover:bg-muted/25">
                          <TableCell
                            colSpan={4}
                            className="py-1.5 text-xs font-medium text-muted-foreground"
                          >
                            {dates[index]}
                          </TableCell>
                        </TableRow>
                      )}
                      <TableRow className="[&_td]:py-2.5">
                        <TableCell className="max-w-64 whitespace-normal">
                          <Link
                            to={withDeliveryScope(
                              historyLink(
                                acceptancePath + "/" + item.id,
                                cursor,
                                "history_cursor",
                              ),
                              params,
                            )}
                            className="font-semibold text-foreground hover:text-primary hover:underline"
                            title={item.id}
                          >
                            {item.qualification
                              ? qualificationScopeLabel(
                                  item.qualification,
                                  label,
                                )
                              : recordedScope(item.run, t, label)}
                          </Link>
                          <p className="text-xs text-muted-foreground">
                            {item.run.delivery_phase
                              ? label("deliveryPhases", item.run.delivery_phase)
                              : title(item.run)}
                            {" · "}
                            <code>{headingValue(item.id)}</code>
                          </p>
                        </TableCell>
                        <TableCell>
                          <StatusBadge value={item.conclusion} />
                        </TableCell>
                        <TableCell title={item.signed_by} className="font-mono">
                          {headingValue(item.signed_by)}
                        </TableCell>
                        <TableCell>
                          <DateValue value={item.signed_at} />
                        </TableCell>
                      </TableRow>
                    </Fragment>
                  ))}
                </TableBody>
              </Table>
              <Pagination
                size={query.data.items.length}
                next={query.data.next_cursor}
              />
            </>
          )}
        </Surface>
        {selected && (
          <section
            className="order-first space-y-4 rounded-lg border bg-card p-4 xl:order-last"
            aria-label={signingTitle}
          >
            <header className="space-y-2">
              <h2 className="text-base font-semibold">{signingTitle}</h2>
              <Link
                to={runPath(selected.id)}
                className="block text-sm font-medium text-primary hover:underline"
              >
                {recordedScope(selected, t, label)}
              </Link>
              <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                {selected.delivery_phase && (
                  <span>
                    {label("deliveryPhases", selected.delivery_phase)}
                  </span>
                )}
                <span className="tabular-nums">
                  {t("coverage")} · {selected.coverage.compared} /{" "}
                  {selected.coverage.eligible}
                </span>
              </div>
            </header>
            {existing ? (
              <LinkButton
                to={withDeliveryScope(
                  acceptancePath + "/" + existing.id,
                  params,
                  selected,
                )}
              >
                {t("openReport")}
              </LinkButton>
            ) : !selected.delivery_baselines ? (
              <div className="space-y-2">
                <p className="text-sm text-muted-foreground">
                  {t("deliverySignoffScope")}
                </p>
                <LinkButton to={withDeliveryScope(lifecyclePath, params)}>
                  {t("deliveryOpenActive")}
                </LinkButton>
              </div>
            ) : scope.permissions.includes("validation.signoff") ? (
              latest && delivery.data?.ready_to_sign ? (
                <SignAcceptance key={selected.id} run={selected} />
              ) : (
                <div className="space-y-2">
                  <p className="text-sm text-muted-foreground">
                    {latest && delivery.data?.sign_reason
                      ? t(`deliveryReasons.${delivery.data.sign_reason}`, {
                          defaultValue: delivery.data.sign_reason,
                        })
                      : t("deliverySignoffPending")}
                  </p>
                  <LinkButton to={withDeliveryScope(lifecyclePath, params)}>
                    {t("deliveryOpenActive")}
                  </LinkButton>
                </div>
              )
            ) : null}
          </section>
        )}
        {!runId && (delivery.isPending || delivery.isError) && (
          <QueryMessage
            pending={delivery.isPending}
            error={delivery.error}
            retry={() => void delivery.refetch()}
          />
        )}
      </div>
    </div>
  );
}

function SignAcceptance({ run }: { run: Run }) {
  const t = useCopy();
  const scope = useValidationScope();
  const client = useQueryClient();
  const navigate = useNavigate();
  const [rationale, setRationale] = useState("");
  const idempotency = useRef({ key: "", rationale: "" });
  const mutation = useMutation({
    mutationFn: async (reason: string) => {
      if (reason !== idempotency.current.rationale) {
        idempotency.current = { rationale: reason, key: newRequestKey() };
      }
      return unwrap(
        await api.POST("/validation/acceptance", {
          body: { run_id: run.id, rationale: reason },
          params: { header: writeHeaders(idempotency.current.key) },
        }),
      );
    },
    onSuccess: (report) => {
      client.setQueryData([...scope.key, "report", report.id], report);
      void client.invalidateQueries({ queryKey: [...scope.key, "delivery"] });
      void client.invalidateQueries({ queryKey: [...scope.key, "acceptance"] });
      navigate(acceptancePath + "/" + report.id);
    },
  });
  return (
    <form
      className="space-y-3"
      onSubmit={(event) => {
        event.preventDefault();
        if (rationale.trim()) mutation.mutate(rationale.trim());
      }}
    >
      <div className="grid gap-1.5">
        <Label htmlFor="acceptance-rationale">{t("signingRationale")}</Label>
        <Textarea
          id="acceptance-rationale"
          required
          maxLength={3000}
          rows={3}
          value={rationale}
          onChange={(e) => setRationale(e.target.value)}
        />
      </div>
      {mutation.isError && <ErrorNotice error={mutation.error} />}
      <Button type="submit" disabled={mutation.isPending || !rationale.trim()}>
        <FileCheck2 />
        {t(
          run.delivery_phase === "planning"
            ? "deliverySignPlanning"
            : "signing",
        )}
      </Button>
    </form>
  );
}

function htmlEscape(value: string | number) {
  return String(value).replace(
    /[&<>"']/g,
    (match) =>
      ({
        "&": "&amp;",
        "<": "&lt;",
        ">": "&gt;",
        '"': "&quot;",
        "'": "&#39;",
      })[match]!,
  );
}

function scopeSummary(run: Run, t: ReturnType<typeof useCopy>) {
  const scope = run.request.scope;
  return (
    [
      scope?.asset_ids?.length
        ? t("chooseAssets") + " · " + scope.asset_ids.join(", ")
        : undefined,
      scope?.component_ids?.length
        ? t("chooseComponents") + " · " + scope.component_ids.join(", ")
        : undefined,
      scope?.asset_types?.length
        ? t("assetTypes") + " · " + scope.asset_types.join(", ")
        : undefined,
      scope?.rack_id ? t("rack") + " · " + scope.rack_id : undefined,
      scope?.group_id ? t("group") + " · " + scope.group_id : undefined,
    ]
      .filter(Boolean)
      .join("\n") || t("allAssets")
  );
}

const professionalDestinations = {
  facilities: "facilities",
  network: "network",
  baseline: "baseline",
  gpu_communication: "gpu-communication",
  stability: "stability",
} as const;

function qualificationScopeLabel(
  qualification: Schema["LifecycleQualification"],
  label: ReturnType<typeof useLabel>,
) {
  return (
    qualification.scope.label ??
    label("deliveryScopeTypes", qualification.scope.type)
  );
}

function qualificationStatus(
  status: Schema["LifecycleQualificationDecision"]["status"],
  t: ReturnType<typeof useCopy>,
  label: ReturnType<typeof useLabel>,
) {
  return status === "exception"
    ? t("approvedException")
    : label("states", status);
}

function reportHtml(
  report: Report,
  t: ReturnType<typeof useCopy>,
  label: ReturnType<typeof useLabel>,
) {
  const { run, qualification } = report;
  const title = t(
    run.delivery_phase === "planning"
      ? "deliveryPlanningSigned"
      : "signedReport",
  );
  const e = htmlEscape;
  const row = (cells: Array<string | number>, tag = "td") =>
    "<tr>" +
    cells.map((cell) => "<" + tag + ">" + e(cell) + "</" + tag + ">").join("") +
    "</tr>";
  const commonFields = [
    [t("reportVersion"), report.id],
    [t("project"), report.project_id],
    [t("deployment"), report.deployment_id ?? t("projectWide")],
    [t("conclusion"), label("states", report.conclusion)],
    [t("signer"), report.signed_by],
    [t("signedAt"), report.signed_at],
    [t("hash"), report.evidence_hash],
    [t("signingRationale"), report.rationale],
  ];
  const fieldRows = qualification
    ? [
        ...commonFields,
        [t("reportScope"), qualificationScopeLabel(qualification, label)],
        [t("deliveryPhase"), label("deliveryPhases", qualification.phase)],
        [
          t("approvedQualification"),
          qualification.plan
            ? qualification.plan.title +
              " · " +
              qualification.plan.revision +
              " · " +
              qualification.plan.id
            : "—",
        ],
        [t("signedScopeMembers"), (qualification.member_ids ?? []).join("\n")],
        ...(qualification.handover ?? []).map((item) => [
          t("handover_" + item.kind),
          [item.reference, item.note, item.recorded_at, item.recorded_by]
            .filter(Boolean)
            .join("\n"),
        ]),
        ...(["planning", "fabric", "provision"] as const).map((stage) => [
          t(`deliveryStage_${stage}`),
          JSON.stringify(qualification.baselines?.[stage] ?? null),
        ]),
      ]
    : [
        [t("reportVersion"), report.id],
        [t("project"), report.project_id],
        [t("deployment"), report.deployment_id ?? t("projectWide")],
        [
          t("reportScope"),
          run.delivery_scope
            ? recordedScope(run, t, label)
            : scopeSummary(run, t),
        ],
        [
          t("type"),
          run.delivery_baselines
            ? t("deliveryWorkbench")
            : label("types", run.request.comparison_type),
        ],
        [t("runDetail"), run.id],
        [t("createdAt"), run.created_at],
        [t("finishedAt"), run.completed_at ?? "—"],
        ...(run.delivery_baselines
          ? (["planning", "fabric", "provision"] as const).map((stage) => [
              t(`deliveryStage_${stage}`),
              JSON.stringify(run.delivery_baselines?.[stage] ?? null),
            ])
          : [
              [
                t("left"),
                JSON.stringify(run.left_source ?? run.request.left_baseline),
              ],
              [
                t("right"),
                JSON.stringify(run.right_source ?? run.request.right_baseline),
              ],
            ]),
        ...(run.delivery_phase
          ? [[t("deliveryPhase"), label("deliveryPhases", run.delivery_phase)]]
          : []),
        [t("ruleSet"), run.rule_set_revision],
        [t("engineVersion"), run.engine_version],
        [t("conclusion"), label("states", report.conclusion)],
        [t("signer"), report.signed_by],
        [t("signedAt"), report.signed_at],
        [t("hash"), report.evidence_hash],
        [t("signingRationale"), report.rationale],
      ];
  const totals = run.coverage;
  const domainHeaders = [
    "domain",
    "eligible",
    "evaluated",
    "matched",
    "differences",
    "insufficient",
    "stale",
    "notApplicable",
  ];
  const domainRows = run.domains
    .map(({ domain, coverage: c }) =>
      row([
        label("domains", domain),
        c.eligible,
        c.compared,
        c.passed,
        c.differences,
        c.missing_evidence,
        c.stale_evidence,
        c.not_applicable,
      ]),
    )
    .join("");
  const details = report.findings
    .map(
      (finding) =>
        "<article><h3>" +
        e(finding.subject.label) +
        "</h3><p>" +
        e(label("findings", finding.outcome)) +
        " · " +
        e(label("states", finding.disposition)) +
        " · " +
        e(finding.id) +
        "</p><p>" +
        e(finding.explanation) +
        "</p><table>" +
        row([
          t("left"),
          formatValue(finding.left.normalized ?? finding.left.value),
          label("states", finding.left.state),
        ]) +
        row([
          t("right"),
          formatValue(finding.right.normalized ?? finding.right.value),
          label("states", finding.right.state),
        ]) +
        "</table><pre>" +
        e(
          JSON.stringify(
            {
              left: finding.left.evidence,
              right: finding.right.evidence,
              history: finding.history,
              reference: finding.reference,
            },
            null,
            2,
          ),
        ) +
        "</pre></article>",
    )
    .join("");
  return (
    '<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>' +
    e(title) +
    " · " +
    e(headingValue(report.id)) +
    "</title><style>body{font:14px/1.5 system-ui;max-width:84rem;margin:2rem auto;padding:0 1rem}table{width:100%;border-collapse:collapse;margin:1rem 0}th,td{padding:.5rem;border:1px solid #aab5c2;text-align:left;overflow-wrap:anywhere;white-space:pre-line}pre{white-space:pre-wrap;overflow-wrap:anywhere}article{border-top:1px solid #aab5c2}</style></head><body><h1>" +
    e(title) +
    "</h1><table>" +
    fieldRows.map((fields) => row(fields)).join("") +
    "</table>" +
    (qualification
      ? "<h2>" +
        e(t("signedDecisions")) +
        "</h2><table><thead>" +
        row(
          [t("deliveryCheck"), t("conclusion"), t("coverage"), t("evidence")],
          "th",
        ) +
        "</thead><tbody>" +
        qualification.decisions
          .map((decision) =>
            row([
              t(`deliveryCheckMap.${decision.key}`, {
                defaultValue: decision.label,
              }),
              qualificationStatus(decision.status, t, label),
              `${decision.covered ?? 0} / ${decision.eligible ?? 0}`,
              [
                decision.run_id,
                ...(decision.test_ids ?? []),
                decision.exception_expires_at,
              ]
                .filter(Boolean)
                .join("\n"),
            ]),
          )
          .join("") +
        "</tbody></table>"
      : "<h2>" +
        e(t("matrix")) +
        "</h2><p>" +
        e(t("coverage")) +
        " · " +
        e(totals.compared + " / " + totals.eligible) +
        " · " +
        e(t("passRate")) +
        " · " +
        e(totals.passed + " / " + totals.compared) +
        "</p><table><thead>" +
        row(
          domainHeaders.map((header) => t(header)),
          "th",
        ) +
        "</thead><tbody>" +
        domainRows +
        "</tbody></table>") +
    "<h2>" +
    e(t("evidenceManifest")) +
    "</h2>" +
    details +
    "</body></html>"
  );
}

export function AcceptanceDetail() {
  const t = useCopy();
  const title = useComparisonTitle();
  const label = useLabel();
  const scope = useValidationScope();
  const { acceptanceId } = useParams();
  const [params] = useFilters();
  const query = useQuery({
    queryKey: [...scope.key, "report", acceptanceId],
    enabled: !!acceptanceId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/acceptance/{acceptance_id}", {
          params: { path: { acceptance_id: acceptanceId! } },
          signal,
        }),
      ),
  });
  if (!query.data)
    return (
      <QueryMessage
        pending={query.isPending}
        error={query.error}
        retry={() => void query.refetch()}
      />
    );
  const report = query.data;
  const { run, qualification } = report;
  const risks = report.findings.filter(
    (item) => item.disposition === "accepted_risk",
  );
  return (
    <div className="space-y-4">
      <RecordHeader
        title={t(
          run.delivery_phase === "planning"
            ? "deliveryPlanningSigned"
            : "signedReport",
        )}
        back={{
          to: withDeliveryScope(
            historyLink(
              acceptancePath + "/history",
              params.get("history_cursor"),
            ),
            params,
            run,
          ),
          label: t("acceptance"),
        }}
        description={
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge value={report.conclusion} />
            <span>
              {qualification
                ? qualificationScopeLabel(qualification, label)
                : recordedScope(run, t, label)}
            </span>
            {run.delivery_phase && (
              <span>{label("deliveryPhases", run.delivery_phase)}</span>
            )}
            <span aria-hidden>·</span>
            <DateValue value={report.signed_at} />
          </div>
        }
        action={
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              onClick={() =>
                downloadFile(
                  "keel-acceptance-" + report.id + ".json",
                  JSON.stringify(report, null, 2),
                  "application/json",
                )
              }
            >
              <Download />
              {t("downloadEvidence")}
            </Button>
            <Button
              onClick={() =>
                downloadFile(
                  "keel-acceptance-" + report.id + ".html",
                  reportHtml(report, t, label),
                  "text/html;charset=utf-8",
                )
              }
            >
              <Download />
              {t("downloadReport")}
            </Button>
          </div>
        }
      />
      {!qualification && <CoverageStrip coverage={run.coverage} />}
      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_20rem]">
        <div className="min-w-0 space-y-4">
          {qualification ? (
            <Surface title={t("signedDecisions")}>
              <ul className="divide-y px-4">
                {qualification.decisions.map((decision) => (
                  <li
                    key={decision.workspace + "/" + decision.key}
                    className="flex flex-wrap items-start justify-between gap-3 py-3 text-sm"
                  >
                    <div className="min-w-0">
                      <div className="font-medium">
                        {t(`deliveryCheckMap.${decision.key}`, {
                          defaultValue: decision.label,
                        })}
                      </div>
                      <div className="mt-1 text-xs text-muted-foreground">
                        {qualificationStatus(decision.status, t, label)}
                        {decision.eligible !== undefined &&
                          ` · ${decision.covered ?? 0}/${decision.eligible}`}
                        {decision.exception_expires_at && (
                          <>
                            {" "}
                            ·{" "}
                            <DateValue value={decision.exception_expires_at} />
                          </>
                        )}
                      </div>
                    </div>
                    <div className="flex flex-wrap gap-x-3 gap-y-1">
                      {decision.run_id && (
                        <Link
                          className="text-xs font-medium text-primary hover:underline"
                          to={withDeliveryScope(
                            runPath(decision.run_id),
                            params,
                            run,
                          )}
                        >
                          {t("deliveryViewEvidence")}
                        </Link>
                      )}
                      {decision.test_ids?.map((id) => (
                        <Link
                          className="text-xs font-medium text-primary hover:underline"
                          key={id}
                          to={withDeliveryScope(
                            `/validation/${professionalDestinations[decision.workspace]}?` +
                              new URLSearchParams({
                                test_id: id,
                                test_workspace: decision.workspace,
                              }),
                            params,
                            run,
                          )}
                        >
                          {t("testExecution")} · <code>{headingValue(id)}</code>
                        </Link>
                      ))}
                    </div>
                  </li>
                ))}
              </ul>
            </Surface>
          ) : run.delivery_checks ? (
            <DeliveryChecklist checks={run.delivery_checks} runId={run.id} />
          ) : (
            <CoverageMatrix domains={run.domains} run={run} />
          )}
          {!!qualification?.handover?.length && (
            <Surface title={t("signedHandover")}>
              <dl className="divide-y">
                {qualification.handover.map((item) => (
                  <div
                    className="grid gap-1 px-4 py-3 text-sm sm:grid-cols-[9rem_minmax(0,1fr)]"
                    key={item.id}
                  >
                    <dt className="font-medium">
                      {t("handover_" + item.kind)}
                    </dt>
                    <dd className="min-w-0 space-y-1">
                      <div className="break-words">{item.reference}</div>
                      {item.note && (
                        <p className="break-words text-xs text-muted-foreground">
                          {item.note}
                        </p>
                      )}
                      <div className="flex flex-wrap gap-2 text-xs text-muted-foreground">
                        <DateValue value={item.recorded_at} />
                        <code title={item.recorded_by}>
                          {headingValue(item.recorded_by)}
                        </code>
                      </div>
                    </dd>
                  </div>
                ))}
              </dl>
            </Surface>
          )}
          <section className="space-y-2">
            <h2 className="text-base font-semibold">{t("signingRationale")}</h2>
            <p className="whitespace-pre-wrap break-words border-l-2 border-primary/40 pl-3 text-sm">
              {report.rationale}
            </p>
          </section>
          {risks.length > 0 && (
            <Surface title={t("acceptedRisks")}>
              <ul className="divide-y px-4">
                {risks.map((finding) => {
                  const decision = finding.history
                    ?.slice()
                    .reverse()
                    .find((record) => record.action === "accepted_risk");
                  return (
                    <li key={finding.id} className="space-y-1 py-3 text-sm">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium">
                          {finding.subject.label}
                        </span>
                        <StatusBadge
                          value={finding.severity}
                          group="severity"
                        />
                      </div>
                      <p>{decision?.reason ?? finding.explanation}</p>
                      {decision?.expires_at && (
                        <p className="text-xs text-muted-foreground">
                          {t("riskUntil")} ·{" "}
                          <DateValue value={decision.expires_at} />
                        </p>
                      )}
                      <Identifier value={finding.id} />
                    </li>
                  );
                })}
              </ul>
            </Surface>
          )}
        </div>
        <section className="space-y-3 rounded-lg border bg-card p-4">
          <h2 className="text-base font-semibold">{t("reportScope")}</h2>
          <dl className="grid gap-3 text-sm sm:grid-cols-2 xl:grid-cols-1">
            <div>
              <dt className="text-muted-foreground">{t("reportVersion")}</dt>
              <dd>
                <Identifier value={report.id} />
              </dd>
            </div>
            <div>
              <dt className="text-muted-foreground">{t("signer")}</dt>
              <dd>
                <Identifier value={report.signed_by} />
              </dd>
            </div>
            {qualification?.plan ? (
              <div>
                <dt className="text-muted-foreground">
                  {t("approvedQualification")}
                </dt>
                <dd className="font-medium">
                  {qualification.plan.title} · {qualification.plan.revision}
                </dd>
                <dd>
                  <Identifier value={qualification.plan.id} />
                </dd>
              </div>
            ) : (
              <div>
                <dt className="text-muted-foreground">{t("runDetail")}</dt>
                <dd>
                  <Link
                    className="text-primary hover:underline"
                    to={runPath(run.id)}
                  >
                    {title(run)} · {headingValue(run.id)}
                  </Link>
                </dd>
              </div>
            )}
            <div>
              <dt className="text-muted-foreground">{t("deployment")}</dt>
              <dd>
                {report.deployment_id ? (
                  <Identifier value={report.deployment_id} />
                ) : (
                  t("projectWide")
                )}
              </dd>
            </div>
            <div>
              <dt className="text-muted-foreground">{t("footprint")}</dt>
              <dd className="whitespace-pre-line break-words">
                {qualification ? (
                  <>
                    {qualificationScopeLabel(qualification, label)} ·{" "}
                    {t("deliveryMemberCount", {
                      count: qualification.member_ids?.length ?? 0,
                    })}
                  </>
                ) : run.delivery_scope ? (
                  <>
                    {run.delivery_scope.label ??
                      label("deliveryScopeTypes", run.delivery_scope.type)}
                    {run.delivery_scope.member_count !== undefined &&
                      " · " +
                        t("deliveryMemberCount", {
                          count: run.delivery_scope.member_count,
                        })}
                  </>
                ) : (
                  scopeSummary(run, t)
                )}
              </dd>
            </div>
            <div>
              <dt className="flex items-center gap-1.5 text-muted-foreground">
                <Fingerprint aria-hidden className="size-3.5" />
                {t("hash")}
              </dt>
              <dd className="break-all">
                <Identifier value={report.evidence_hash} />
              </dd>
            </div>
          </dl>
        </section>
      </div>
      {qualification?.baselines || run.delivery_baselines ? (
        <DeliveryBaselines
          baselines={qualification?.baselines ?? run.delivery_baselines ?? {}}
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
    </div>
  );
}
