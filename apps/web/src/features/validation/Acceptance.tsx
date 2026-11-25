import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Download, FileCheck2, Fingerprint } from "lucide-react";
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
import {
  CoverageMatrix,
  CoverageStrip,
  SourceDetails,
  formatValue,
} from "./Results";
import {
  acceptancePath,
  downloadFile,
  EmptyState,
  headingValue,
  Identifier,
  LinkButton,
  newRequestKey,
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
  writeHeaders,
} from "./shared";

type Schema = components["schemas"];
type Run = Schema["LifecycleRun"];
type Report = Schema["LifecycleAcceptance"];

export function AcceptanceIndex() {
  const t = useCopy();
  const label = useLabel();
  const scope = useValidationScope();
  const [params] = useFilters();
  const cursor = params.get("cursor") ?? undefined;
  const runId = params.get("run_id");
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
  const summary = useQuery({
    queryKey: [...scope.key, "summary"],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/validation/lifecycle/summary", { signal })),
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
  const selected = runId ? run.data : summary.data?.latest_run;
  const existing =
    query.data?.items.find((item) => item.run.id === selected?.id) ??
    (summary.data?.latest_acceptance?.run.id === selected?.id
      ? summary.data?.latest_acceptance
      : undefined);
  const latest = summary.data?.latest_run?.id === selected?.id;
  return (
    <div className="space-y-5">
      <PageHeading title={t("acceptance")} />
      {runId && (run.isPending || run.isError) && (
        <QueryMessage
          pending={run.isPending}
          error={run.error}
          retry={() => void run.refetch()}
        />
      )}
      {selected && (
        <Surface title={t("signing")}>
          <div className="grid items-start gap-4 p-4 lg:grid-cols-2">
            <dl className="grid gap-3 text-sm">
              <div className="grid grid-cols-[max-content_1fr] gap-2">
                <dt className="text-muted-foreground">{t("runDetail")}</dt>
                <dd>
                  <Link
                    to={runPath(selected.id)}
                    className="font-medium text-primary hover:underline"
                  >
                    {label("types", selected.request.comparison_type)} ·{" "}
                    {headingValue(selected.id)}
                  </Link>
                </dd>
              </div>
              <div className="flex gap-2">
                <dt className="text-muted-foreground">{t("coverage")}</dt>
                <dd className="tabular-nums">
                  {selected.coverage.compared} / {selected.coverage.eligible}
                </dd>
              </div>
              {latest && (
                <div className="flex gap-2">
                  <dt className="text-muted-foreground">{t("openBlocking")}</dt>
                  <dd className="tabular-nums">
                    {summary.data?.open_blocking}
                  </dd>
                </div>
              )}
            </dl>
            {existing ? (
              <LinkButton to={acceptancePath + "/" + existing.id}>
                {t("openReport")}
              </LinkButton>
            ) : (
              scope.permissions.includes("validation.signoff") && (
                <SignAcceptance
                  key={selected.id}
                  run={selected}
                  openBlockers={
                    latest ? summary.data?.open_blocking : undefined
                  }
                />
              )
            )}
          </div>
        </Surface>
      )}
      {!runId && !selected && (summary.isPending || summary.isError) && (
        <QueryMessage
          pending={summary.isPending}
          error={summary.error}
          retry={() => void summary.refetch()}
        />
      )}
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
          <EmptyState title={t("noSignedReports")} />
        ) : (
          <>
            <Table>
              <TableHeader>
                <TableRow>
                  {[
                    "reportVersion",
                    "type",
                    "conclusion",
                    "signer",
                    "signedAt",
                  ].map((field) => (
                    <TableHead key={field}>{t(field)}</TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {query.data.items.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell>
                      <Link
                        to={acceptancePath + "/" + item.id}
                        className="font-mono text-sm text-primary hover:underline"
                        title={item.id}
                      >
                        {headingValue(item.id)}
                      </Link>
                    </TableCell>
                    <TableCell>
                      {label("types", item.run.request.comparison_type)}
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
    </div>
  );
}

function SignAcceptance({
  run,
  openBlockers,
}: {
  run: Run;
  openBlockers?: number;
}) {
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
      void client.invalidateQueries({ queryKey: [...scope.key, "summary"] });
      void client.invalidateQueries({ queryKey: [...scope.key, "acceptance"] });
      navigate(acceptancePath + "/" + report.id);
    },
  });
  if (run.state !== "complete")
    return (
      <p className="text-sm text-muted-foreground">{t("signNeedsComplete")}</p>
    );
  if (
    !run.coverage.eligible ||
    run.coverage.compared !== run.coverage.eligible
  ) {
    return (
      <p className="text-sm text-muted-foreground">{t("signNeedsCoverage")}</p>
    );
  }
  if (openBlockers) {
    return (
      <LinkButton to={runPath(run.id) + "?blocking=true"}>
        {t("reviewBlockers")}
      </LinkButton>
    );
  }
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
        {t("signing")}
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

function reportHtml(
  report: Report,
  t: ReturnType<typeof useCopy>,
  label: ReturnType<typeof useLabel>,
) {
  const { run } = report;
  const e = htmlEscape;
  const row = (cells: Array<string | number>, tag = "td") =>
    "<tr>" +
    cells.map((cell) => "<" + tag + ">" + e(cell) + "</" + tag + ">").join("") +
    "</tr>";
  const fieldRows = [
    [t("reportVersion"), report.id],
    [t("project"), report.project_id],
    [t("deployment"), report.deployment_id ?? t("projectWide")],
    [t("reportScope"), scopeSummary(run, t)],
    [t("type"), label("types", run.request.comparison_type)],
    [t("runDetail"), run.id],
    [t("createdAt"), run.created_at],
    [t("finishedAt"), run.completed_at ?? "—"],
    [t("left"), JSON.stringify(run.left_source ?? run.request.left_baseline)],
    [
      t("right"),
      JSON.stringify(run.right_source ?? run.request.right_baseline),
    ],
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
    e(t("acceptance")) +
    " · " +
    e(headingValue(report.id)) +
    "</title><style>body{font:14px/1.5 system-ui;max-width:84rem;margin:2rem auto;padding:0 1rem}table{width:100%;border-collapse:collapse;margin:1rem 0}th,td{padding:.5rem;border:1px solid #aab5c2;text-align:left;overflow-wrap:anywhere;white-space:pre-line}pre{white-space:pre-wrap;overflow-wrap:anywhere}article{border-top:1px solid #aab5c2}</style></head><body><h1>" +
    e(t("acceptance")) +
    "</h1><table>" +
    fieldRows.map((fields) => row(fields)).join("") +
    "</table><h2>" +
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
    "</tbody></table><h2>" +
    e(t("evidenceManifest")) +
    "</h2>" +
    details +
    "</body></html>"
  );
}

export function AcceptanceDetail() {
  const t = useCopy();
  const label = useLabel();
  const scope = useValidationScope();
  const { acceptanceId } = useParams();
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
  const run = report.run;
  const risks = report.findings.filter(
    (item) => item.disposition === "accepted_risk",
  );
  return (
    <div className="space-y-5">
      <Link
        to={acceptancePath}
        className="inline-flex items-center gap-2 text-sm text-primary hover:underline"
      >
        <ArrowLeft aria-hidden className="size-4" />
        {t("acceptance")}
      </Link>
      <PageHeading
        title={t("signedReport")}
        description={
          <div className="flex flex-wrap items-center gap-2">
            <StatusBadge value={report.conclusion} />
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
      <Surface title={t("reportScope")}>
        <dl className="grid gap-3 p-4 text-sm md:grid-cols-2">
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
          <div>
            <dt className="text-muted-foreground">{t("runDetail")}</dt>
            <dd>
              <Link
                className="text-primary hover:underline"
                to={runPath(run.id)}
              >
                {label("types", run.request.comparison_type)} ·{" "}
                {headingValue(run.id)}
              </Link>
            </dd>
          </div>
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
          <div className="md:col-span-2">
            <dt className="text-muted-foreground">{t("footprint")}</dt>
            <dd className="whitespace-pre-line break-words">
              {scopeSummary(run, t)}
            </dd>
          </div>
          <div className="md:col-span-2">
            <dt className="text-muted-foreground">{t("signingRationale")}</dt>
            <dd className="whitespace-pre-wrap break-words">
              {report.rationale}
            </dd>
          </div>
          <div className="md:col-span-2">
            <dt className="flex items-center gap-1.5 text-muted-foreground">
              <Fingerprint aria-hidden className="size-3.5" />
              {t("hash")}
            </dt>
            <dd className="break-all">
              <Identifier value={report.evidence_hash} />
            </dd>
          </div>
        </dl>
      </Surface>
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
      <CoverageStrip coverage={run.coverage} />
      <CoverageMatrix domains={run.domains} run={run} />
      <Surface title={t("acceptedRisks")}>
        {risks.length ? (
          <ul className="divide-y px-4">
            {risks.map((finding) => {
              const decision = finding.history
                ?.slice()
                .reverse()
                .find((record) => record.action === "accepted_risk");
              return (
                <li key={finding.id} className="space-y-1 py-3 text-sm">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">{finding.subject.label}</span>
                    <StatusBadge value={finding.severity} group="severity" />
                  </div>
                  <p>{decision?.reason ?? finding.explanation}</p>
                  {decision?.expires_at && (
                    <p className="text-xs text-muted-foreground">
                      {t("riskUntil")} ·{" "}
                      <DateValue value={decision.expires_at} />
                    </p>
                  )}
                  <code className="text-xs text-muted-foreground">
                    {finding.id}
                  </code>
                </li>
              );
            })}
          </ul>
        ) : (
          <EmptyState title={t("noAcceptedRisks")} />
        )}
      </Surface>
    </div>
  );
}
