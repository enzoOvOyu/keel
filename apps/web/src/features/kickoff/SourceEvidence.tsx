import type { components } from "@keel/api-client/schema";

type Words = (zh: string, en: string) => string;
type Evidence = components["schemas"]["KickoffEvidence"];
type Locator = components["schemas"]["KickoffLocator"];

export function sourceAddress(locator: Partial<Locator>, w: Words) {
  return (
    [
      locator.sheet,
      locator.cell_range ||
        (locator.row && w(`第 ${locator.row} 行`, `Row ${locator.row}`)),
      locator.column && w(`列 ${locator.column}`, `Column ${locator.column}`),
      locator.page && w(`第 ${locator.page} 页`, `Page ${locator.page}`),
      locator.path,
    ]
      .filter(Boolean)
      .join(" · ") || w("未登记位置", "Location unavailable")
  );
}

function scalar(value: unknown) {
  return ["string", "number", "boolean"].includes(typeof value)
    ? String(value)
    : undefined;
}

function formulaEvidence(value: unknown) {
  if (
    typeof value !== "object" ||
    value === null ||
    !("formula" in value) ||
    typeof value.formula !== "string"
  )
    return undefined;
  return value as {
    formula: string;
    cached_value?: string;
    resolved_value?: string;
    formula_status?: string;
    referenced_cells?: { sheet: string; cell: string }[];
  };
}

export function evidencePreview(normalized: unknown, raw: unknown, w: Words) {
  const formula = formulaEvidence(raw);
  return (
    scalar(normalized) ||
    formula?.resolved_value ||
    formula?.cached_value ||
    scalar(raw) ||
    (formula ? w("公式单元格", "Formula cell") : w("查看原文", "View source"))
  );
}

export function SourceEvidence({
  evidence,
  w,
}: {
  evidence: Evidence;
  w: Words;
}) {
  const raw = evidence.raw_value;
  const formula = formulaEvidence(raw);
  const status: Record<string, string> = {
    cached: w("工作簿保存的结果", "Saved workbook result"),
    local_reference: w(
      "同一工作簿的单元格引用",
      "Cell reference within the workbook",
    ),
    local_exact_lookup: w(
      "同一工作簿的精确查找",
      "Exact lookup within the workbook",
    ),
    missing_result: w("未取得公式结果", "No formula result available"),
  };
  const original = scalar(raw);
  return (
    <section className="space-y-2 rounded-lg border bg-muted/30 p-4">
      <h3 className="text-sm font-semibold">
        {w("原表证据", "Source evidence")}
      </h3>
      <p className="break-words text-xs text-muted-foreground">
        {sourceAddress(evidence.locator, w)}
      </p>
      {formula ? (
        <div className="space-y-2">
          <p className="text-sm">
            {status[formula.formula_status ?? ""] ??
              w("公式单元格", "Formula cell")}
            {formula.resolved_value && (
              <strong className="ml-2 break-words font-medium">
                {formula.resolved_value}
              </strong>
            )}
          </p>
          <details className="text-xs text-muted-foreground">
            <summary className="cursor-pointer">
              {w("公式与引用", "Formula and references")}
            </summary>
            <code className="mt-1 block break-all">{formula.formula}</code>
            {!!formula.referenced_cells?.length && (
              <p className="mt-1 break-words">
                {formula.referenced_cells
                  .map(({ sheet, cell }) => `${sheet}!${cell}`)
                  .join(" · ")}
              </p>
            )}
          </details>
        </div>
      ) : original !== undefined ? (
        <p className="whitespace-pre-wrap break-words text-sm">{original}</p>
      ) : raw != null ? (
        <details>
          <summary className="cursor-pointer text-sm">
            {w("展开原始内容", "Show original content")}
          </summary>
          <pre className="mt-2 whitespace-pre-wrap break-all text-xs">
            {JSON.stringify(raw, null, 2)}
          </pre>
        </details>
      ) : (
        <p className="text-sm text-muted-foreground">
          {w("原单元格为空", "The source cell is blank")}
        </p>
      )}
    </section>
  );
}
