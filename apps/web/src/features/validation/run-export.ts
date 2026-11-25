import type { components } from "@keel/api-client/schema";
import type { useCopy, useLabel } from "./shared";

type Schema = components["schemas"];
type Run = Schema["LifecycleRun"];
type Finding = Schema["LifecycleFinding"];

export function exportCopy(locale: string) {
  return locale.startsWith("zh")
    ? {
        report: "未签署比较报告",
        exporting: "正在导出",
        cancel: "取消导出",
        layer: "事实层",
      }
    : {
        report: "Unsigned comparison report",
        exporting: "Exporting",
        cancel: "Cancel export",
        layer: "Fact layer",
      };
}

function html(value: unknown) {
  return String(value ?? "—")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function table(headers: string[], rows: unknown[][]) {
  return `<table><thead><tr>${headers.map((header) => `<th>${html(header)}</th>`).join("")}</tr></thead><tbody>${rows
    .map(
      (row) =>
        `<tr>${row.map((cell) => `<td>${html(cell)}</td>`).join("")}</tr>`,
    )
    .join("")}</tbody></table>`;
}

export function runReportHtml(
  run: Run,
  findings: Finding[],
  locale: string,
  t: ReturnType<typeof useCopy>,
  label: ReturnType<typeof useLabel>,
  formatValue: (value?: Schema["LifecycleValue"]) => string,
) {
  const copy = exportCopy(locale);
  const title = copy.report;
  const metadata = [
    [t("runDetail"), run.id],
    [t("project"), run.project_id],
    [t("deployment"), run.deployment_id ?? t("projectWide")],
    [
      t("scope"),
      Object.keys(run.request.scope).length
        ? JSON.stringify(run.request.scope)
        : t("projectWide"),
    ],
    [t("type"), label("types", run.request.comparison_type)],
    [t("state"), label("states", run.state)],
    [t("creator"), run.requested_by],
    [t("createdAt"), run.created_at],
    [t("ruleSet"), run.rule_set_revision],
    [t("engineVersion"), run.engine_version],
    [t("hash"), run.evidence_hash],
  ];
  const sources = [
    [t("left"), run.left_source, run.request.left_baseline],
    [t("right"), run.right_source, run.request.right_baseline],
  ] as const;
  const sourceRows = sources.map(([side, source, baseline]) => [
    side,
    label("sources", source?.kind ?? baseline.kind),
    label("sources", baseline.layer),
    source?.revision_id ?? source?.id ?? baseline.id,
    source?.release_id,
    source?.valid_at ?? baseline.valid_at,
    source?.known_at ?? baseline.known_at,
    source?.captured_at,
    source?.hash,
  ]);
  const summary = run.coverage;
  const itemRows = findings.map((finding) => [
    `${finding.subject.label} · ${finding.subject.asset_id ?? finding.id}`,
    `${finding.rule.key} · ${finding.rule.version}`,
    label("findings", finding.outcome),
    label("severity", finding.severity),
    label("states", finding.disposition),
    formatValue(finding.left.normalized ?? finding.left.value),
    formatValue(finding.right.normalized ?? finding.right.value),
    finding.explanation,
  ]);
  return `<!doctype html><html lang="${html(locale)}"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>${html(title)}</title><style>
    body{font:14px/1.5 system-ui;max-width:82rem;margin:2rem auto;padding:0 1rem}
    table{border-collapse:collapse;width:100%;margin:1rem 0}th,td{padding:.45rem;border:1px solid #b9c4ce;text-align:left;overflow-wrap:anywhere}
    th{background:#f1f4f7}small{display:block}tr{break-inside:avoid}
    </style><body><h1>${html(title)}</h1>${table([t("metric"), t("normalized")], metadata)}
    ${table([t("evidence"), t("source"), copy.layer, t("revision"), t("sourceRelease"), t("validAt"), t("knownAt"), t("observedAt"), t("hash")], sourceRows)}
    <h2>${html(t("matrix"))}</h2><p>${html(t("coverage"))} ${summary.compared} / ${summary.eligible} · ${html(t("passRate"))} ${summary.passed} / ${summary.compared} · ${html(t("blocking"))} ${summary.blocking}</p>
    ${table(
      [t("domain"), t("left"), t("right"), t("evaluated"), t("differences")],
      run.domains.map((item) => [
        label("domains", item.domain),
        [label("states", item.left_state), item.left_reason]
          .filter(Boolean)
          .join(" · "),
        [label("states", item.right_state), item.right_reason]
          .filter(Boolean)
          .join(" · "),
        `${item.coverage.compared} / ${item.coverage.eligible}`,
        item.coverage.differences,
      ]),
    )}
    <h2>${html(t("findings"))}</h2>${
      itemRows.length
        ? table(
            [
              t("subject"),
              t("rule"),
              t("classification"),
              t("severity"),
              t("status"),
              t("left"),
              t("right"),
              t("description"),
            ],
            itemRows,
          )
        : `<p>${html(t("noFindings"))}</p>`
    }</body></html>`;
}
