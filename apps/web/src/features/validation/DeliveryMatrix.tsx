import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowRight,
  ArrowUpRight,
  ChevronRight,
  CircleAlert,
  CircleCheck,
  Layers3,
  ListChecks,
  RotateCcw,
  Server,
  X,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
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
import { FieldEvidence } from "./FieldEvidence";
import {
  findingPath,
  QueryMessage,
  runPath,
  StatusBadge,
  useCopy,
  useFilters,
  useLabel,
  useValidationScope,
} from "./shared";
import {
  cellId,
  clearMatrix,
  deliveryCheckName,
  deliveryScopeSearch,
  DeliverySourceLink,
  families,
  isDeliveryActive,
  scopeKey,
  selected,
  toScopeInput,
  useStartDelivery,
  type Check,
  type DeliveryScope,
  type Phase,
  type Row,
  type Run,
  type Schema,
} from "./delivery-api";

function aggregate(checks: Check[]) {
  const states = checks.map(({ state }) => state);
  const count = checks.reduce(
    (sum, check) => {
      sum.compared += check.compared ?? 0;
      sum.eligible += check.eligible ?? 0;
      sum.differences += check.differences ?? 0;
      return sum;
    },
    { compared: 0, eligible: 0, differences: 0 },
  );
  const pending = states.some(
    (state) =>
      state === "missing_evidence" || state === "insufficient_evidence",
  );
  const state = states.includes("differences")
    ? "differences"
    : pending
      ? count.eligible > 0 || states.includes("insufficient_evidence")
        ? "insufficient_evidence"
        : "missing_evidence"
      : states.includes("ready")
        ? "ready"
        : states.includes("passed")
          ? "passed"
          : "not_applicable";
  return { ...count, state, pending };
}

function MatrixState({
  state,
  iconOnly,
}: {
  state: string;
  iconOnly?: boolean;
}) {
  const Icon =
    state === "passed"
      ? CircleCheck
      : state === "differences"
        ? CircleAlert
        : state === "ready"
          ? ListChecks
          : CircleAlert;
  const tone =
    state === "passed"
      ? "text-success"
      : state === "differences"
        ? "text-destructive"
        : state === "ready"
          ? "text-primary"
          : "text-warning";
  return (
    <Icon
      className={cn("size-3.5 shrink-0", tone)}
      aria-hidden={iconOnly || undefined}
    />
  );
}

function deliveryValue(value: Schema["LifecycleValue"]) {
  if (value.text !== undefined) return value.text;
  if (value.number !== undefined)
    return [value.number, value.unit]
      .filter((part) => part !== undefined)
      .join(" ");
  if (value.boolean !== undefined) return String(value.boolean);
  if (value.items?.length) return value.items.join(" · ");
  if (value.ids?.length) return value.ids.join(" · ");
  return "—";
}

const dispositionView = (check?: Check) =>
  check?.state === "passed" ? "passed" : "open";

export function DeliveryMatrix({
  rows,
  run,
  phase,
  currentScope,
  planningRevision,
  frozen = false,
  footer,
  running = false,
}: {
  rows: Row[];
  run?: Run;
  phase?: Phase;
  currentScope?: DeliveryScope;
  planningRevision?: string;
  frozen?: boolean;
  footer?: ReactNode;
  running?: boolean;
}) {
  const t = useCopy();
  const label = useLabel();
  const scope = useValidationScope();
  const [params, update] = useFilters();
  const restoreFocus = useRef<HTMLButtonElement | null>(null);
  const currentRow = rows.find(
    (row) => scopeKey(row.scope) === params.get("matrix_row"),
  );
  const family = selected(families, params.get("matrix_cell"));
  const activeId =
    currentRow && family ? cellId(currentRow.scope, family) : undefined;
  useEffect(() => {
    if (!activeId) return;
    const trigger = document.getElementById(activeId);
    if (trigger instanceof HTMLButtonElement) {
      restoreFocus.current = trigger;
      trigger.scrollIntoView({ block: "nearest", inline: "nearest" });
    }
  }, [activeId]);
  const cell = currentRow?.cells.find(
    (item) =>
      item.family === family &&
      item.checks.some((check) => check.state !== "not_applicable"),
  );
  const check =
    cell?.checks.find((item) => item.key === params.get("matrix_check")) ??
    cell?.checks.find(
      (item) =>
        item.state === "differences" ||
        item.state === "insufficient_evidence" ||
        item.state === "missing_evidence",
    ) ??
    cell?.checks[0];
  const runId = check?.run_id ?? run?.id;
  const view = params.get("matrix_view") ?? dispositionView(check);
  const ready =
    !!runId &&
    !!currentRow &&
    !!check &&
    !!run &&
    !isDeliveryActive(run.state) &&
    run.state !== "failed" &&
    run.state !== "cancelled";
  const sourceLink =
    currentRow?.scope.type === "asset" ? currentRow.scope.id : undefined;
  const rowScope = currentRow?.scope;
  const findings = useQuery({
    queryKey: [
      ...scope.key,
      "delivery-cell",
      runId,
      check?.key,
      rowScope?.type,
      rowScope?.id,
      view,
    ],
    enabled: ready,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons/{run_id}/findings", {
          params: {
            path: { run_id: runId! },
            query: {
              check_key: check!.key,
              outcome: view === "passed" ? "matched" : undefined,
              open_only: view === "open" || undefined,
              scope_type: rowScope?.type,
              scope_id: rowScope?.id,
              limit: 5,
            },
          },
          signal,
        }),
      ),
  });
  const start = useStartDelivery(!frozen);
  const { t: translate } = useTranslation();
  const effectiveScope = rowScope ?? currentScope;
  const close = useCallback(() => {
    update({
      matrix_row: undefined,
      matrix_cell: undefined,
      matrix_check: undefined,
      matrix_view: undefined,
    });
    restoreFocus.current?.focus();
  }, [update]);
  const detailParams = deliveryScopeSearch(params);
  if (check) detailParams.set("check_key", check.key);
  if (rowScope) {
    detailParams.set("row_scope_type", rowScope.type);
    if (rowScope.id) detailParams.set("row_scope_id", rowScope.id);
  }
  if (view === "passed") detailParams.set("outcome", "matched");

  const inspectorOpen = !!cell && !!check;
  const [dock, setDock] = useState(false);
  useEffect(() => {
    const media = window.matchMedia("(min-width: 1536px)");
    const sync = () => setDock(media.matches);
    sync();
    media.addEventListener("change", sync);
    return () => media.removeEventListener("change", sync);
  }, []);
  const inspectorRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!dock || !inspectorOpen) return;
    const onEscape = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !event.defaultPrevented) close();
    };
    window.addEventListener("keydown", onEscape);
    return () => window.removeEventListener("keydown", onEscape);
  }, [dock, inspectorOpen, close]);
  const previousInspector = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (dock && activeId && activeId !== previousInspector.current) {
      inspectorRef.current?.focus({ preventScroll: true });
      previousInspector.current = activeId;
    }
    if (!activeId || !dock) previousInspector.current = undefined;
  }, [activeId, dock]);

  const title = label("deliveryFamilies", family);
  const target = rowScope?.label ?? label("deliveryScopeTypes", rowScope?.type);
  const planningCheck = phase === "planning" || check?.key === "planning_scope";
  const detail = cell && check && (
    <div className="min-w-0 space-y-5 px-5 pb-5">
      {cell.checks.length > 1 && (
        <ul className="divide-y border-y" aria-label={t("deliveryChecks")}>
          {cell.checks
            .filter((item) => item.state !== "not_applicable")
            .map((item) => (
              <li key={item.key}>
                <button
                  type="button"
                  aria-pressed={item.key === check.key}
                  className={cn(
                    "flex min-h-10 w-full items-center justify-between gap-2 rounded-sm py-2 text-left text-sm transition-colors hover:text-primary focus-visible:outline-2 focus-visible:outline-ring",
                    item.key === check.key && "font-semibold text-primary",
                  )}
                  onClick={() =>
                    update({ matrix_check: item.key, matrix_view: undefined })
                  }
                >
                  {deliveryCheckName(item, translate)}
                  <span className="shrink-0 text-xs font-normal text-muted-foreground">
                    {label("deliveryStates", item.state)}
                  </span>
                </button>
              </li>
            ))}
        </ul>
      )}
      <div className="space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <StatusBadge value={check.state} group="deliveryStates" />
          {cell.checks.length === 1 && (
            <h3 className="text-sm font-semibold">
              {deliveryCheckName(check, translate)}
            </h3>
          )}
          {!check.required && (
            <span className="text-xs text-muted-foreground">
              {t("deliveryAdvisory")}
            </span>
          )}
        </div>
        {check.reason && (
          <p className="text-sm leading-relaxed text-muted-foreground">
            {t(`deliveryReasons.${check.reason}`, {
              defaultValue: check.reason,
            })}
          </p>
        )}
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          {check.state !== "passed" && (
            <DeliverySourceLink action={check.action} assetId={sourceLink} />
          )}
          {ready && scope.permissions.includes("validation.run") && (
            <Button
              variant={check.state === "passed" ? "outline" : "ghost"}
              size="sm"
              disabled={start.isPending || running}
              onClick={() =>
                start.mutate({
                  scope: toScopeInput(effectiveScope),
                  phase,
                  previous_run_id: runId,
                  check_key: check.key,
                })
              }
            >
              <RotateCcw aria-hidden />
              {t(
                start.isPending ? "deliverySubmitting" : "deliveryRecheckItem",
              )}
            </Button>
          )}
        </div>
        <QueryMessage error={start.error} />
      </div>
      {family === "performance" && planningRevision && (
        <FieldEvidence
          revision={planningRevision}
          asset={sourceLink}
          launchRun={
            !frozen &&
            ready &&
            run?.delivery_phase === "installed" &&
            run.delivery_scope &&
            rowScope &&
            scopeKey(run.delivery_scope) === scopeKey(rowScope)
              ? run.id
              : undefined
          }
          frozenIds={
            frozen ? (run?.delivery_test_evidence_ids ?? []) : undefined
          }
        />
      )}
      {ready && (
        <div className="min-w-0 border-t pt-4">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-semibold">
              {t("deliveryFindingsScope")}
            </h3>
            <div className="inline-flex rounded-md bg-muted p-0.5 text-xs">
              {(["open", "passed"] as const).map((value) => (
                <button
                  type="button"
                  className={cn(
                    "rounded-sm px-2.5 py-1.5 focus-visible:outline-2 focus-visible:outline-ring",
                    view === value
                      ? "bg-card font-medium text-foreground shadow-sm"
                      : "text-muted-foreground hover:text-foreground",
                  )}
                  key={value}
                  aria-pressed={view === value}
                  onClick={() => update({ matrix_view: value })}
                >
                  {value === "open"
                    ? t("deliveryOpenFindings")
                    : label("deliveryStates", "passed")}
                </button>
              ))}
            </div>
          </div>
          <QueryMessage
            pending={findings.isPending}
            error={findings.error}
            retry={() => void findings.refetch()}
          />
          {findings.data && (
            <>
              {findings.data.items.length ? (
                <ul className="divide-y">
                  {findings.data.items.map((item) => (
                    <li key={item.id} className="py-3">
                      <Link
                        to={
                          findingPath(item.id) +
                          "?" +
                          new URLSearchParams([
                            ...params,
                            ["from", frozen ? "delivery_run" : "delivery"],
                            ["origin_run", runId!],
                          ])
                        }
                        className="group mb-2 flex items-start justify-between gap-3 text-sm font-medium hover:text-primary focus-visible:outline-2 focus-visible:outline-ring"
                      >
                        <span className="min-w-0 break-words">
                          {item.subject.label}
                        </span>
                        <ArrowUpRight
                          className="size-4 shrink-0 text-muted-foreground group-hover:text-primary"
                          aria-hidden
                        />
                      </Link>
                      <div
                        className={cn(
                          "grid rounded-md bg-muted/50",
                          !planningCheck && "grid-cols-2 divide-x",
                        )}
                      >
                        {(planningCheck
                          ? ([["deliveryPlannedRecord", item.right]] as const)
                          : ([
                              ["deliveryExpected", item.left],
                              ["deliveryObserved", item.right],
                            ] as const)
                        ).map(([key, side]) => (
                          <div className="min-w-0 px-2.5 py-2" key={key}>
                            <p className="mb-1 text-xs text-muted-foreground">
                              {t(key)}
                            </p>
                            <div className="line-clamp-3 break-words text-xs font-medium">
                              {side.value
                                ? deliveryValue(side.value)
                                : label("states", side.state)}
                            </div>
                          </div>
                        ))}
                      </div>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="py-3 text-sm text-muted-foreground">
                  {t("noFindings")}
                </p>
              )}
              {(findings.data.next_cursor ||
                findings.data.items.length > 1) && (
                <Link
                  to={
                    runPath(runId!) + "?" + detailParams + "#delivery-findings"
                  }
                  className="inline-flex items-center gap-1.5 py-2 text-sm font-medium text-primary hover:underline"
                >
                  {t("deliveryViewEvidence")}
                  <ArrowRight className="size-4" aria-hidden />
                </Link>
              )}
            </>
          )}
        </div>
      )}
    </div>
  );

  return (
    <div
      className={cn(
        "grid min-w-0 items-start gap-4",
        inspectorOpen && dock && "grid-cols-[minmax(0,1fr)_23rem]",
      )}
    >
      <section
        className="min-w-0 overflow-hidden rounded-xl border bg-card"
        id={frozen ? "comparison-coverage" : undefined}
        aria-labelledby={
          frozen ? "snapshot-matrix-title" : "delivery-matrix-title"
        }
      >
        <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3.5">
          <h2
            id={frozen ? "snapshot-matrix-title" : "delivery-matrix-title"}
            className="text-base font-semibold tracking-tight"
          >
            {t("deliveryMatrix")}
          </h2>
          <div className="flex items-center gap-4 text-xs text-muted-foreground">
            {["passed", "differences", "insufficient_evidence"].map((state) => (
              <span key={state} className="inline-flex items-center gap-1.5">
                <MatrixState state={state} iconOnly />
                {label("deliveryStates", state)}
              </span>
            ))}
          </div>
        </div>
        <div className="max-h-[min(65vh,44rem)] overflow-auto border-t [scrollbar-gutter:stable] [&>div]:overflow-visible">
          <Table className="min-w-[770px] table-fixed">
            <TableHeader className="sticky top-0 z-20 bg-muted">
              <TableRow className="hover:bg-transparent">
                <TableHead
                  scope="col"
                  className="sticky left-0 z-10 w-[23%] border-r bg-muted pl-4"
                >
                  {t("deliveryScope")}
                </TableHead>
                {families.map((item) => (
                  <TableHead
                    scope="col"
                    key={item}
                    className="whitespace-normal leading-tight"
                  >
                    {label("deliveryFamilies", item)}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {!rows.length && (
                <TableRow>
                  <TableCell
                    colSpan={families.length + 1}
                    className="py-10 text-center text-muted-foreground"
                  >
                    {t("deliveryScopeEmpty")}
                  </TableCell>
                </TableRow>
              )}
              {rows.map((row) => {
                const isTarget = row.scope.type === "asset";
                const fullLabel =
                  row.scope.label ??
                  label("deliveryScopeTypes", row.scope.type);
                const displayLabel = isTarget
                  ? (fullLabel.split("/").filter(Boolean).at(-1) ?? fullLabel)
                  : fullLabel;
                const canExpand =
                  !frozen &&
                  currentScope &&
                  scopeKey(row.scope) !== scopeKey(currentScope);
                const Icon = isTarget ? Server : Layers3;
                const name = (
                  <>
                    <Icon
                      size={15}
                      className="shrink-0 text-muted-foreground"
                      aria-hidden
                    />
                    <span className="min-w-0 truncate">{displayLabel}</span>
                    {!isTarget && row.scope.member_count !== undefined && (
                      <span className="ml-auto rounded-sm bg-muted px-1.5 py-0.5 font-mono text-xs font-normal tabular-nums text-muted-foreground">
                        {row.scope.member_count}
                      </span>
                    )}
                  </>
                );
                return (
                  <TableRow
                    key={scopeKey(row.scope)}
                    className={cn(
                      "group/row",
                      currentRow === row && "bg-primary/5",
                    )}
                  >
                    <th
                      scope="row"
                      className={cn(
                        "sticky left-0 z-10 border-r bg-card p-0 text-left font-medium group-hover/row:bg-muted",
                        currentRow === row && "bg-primary/5",
                      )}
                    >
                      {canExpand ? (
                        <button
                          type="button"
                          title={fullLabel}
                          aria-label={
                            row.scope.member_count === undefined
                              ? fullLabel
                              : fullLabel +
                                " · " +
                                t("deliveryMemberCount", {
                                  count: row.scope.member_count,
                                })
                          }
                          className="flex min-h-12 w-full items-center gap-2 px-3 text-sm hover:text-primary focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
                          onClick={() =>
                            update(
                              {
                                scope_type: row.scope.type,
                                scope_id: row.scope.id,
                                ...clearMatrix,
                                active_run: undefined,
                              },
                              false,
                            )
                          }
                        >
                          {name}
                          <ChevronRight
                            className="size-3.5 shrink-0 text-muted-foreground"
                            aria-hidden
                          />
                        </button>
                      ) : (
                        <span
                          title={fullLabel}
                          className="flex min-h-12 items-center gap-2 px-3 text-sm"
                        >
                          {name}
                        </span>
                      )}
                    </th>
                    {families.map((item) => {
                      const checks = row.cells.find(
                        (candidate) => candidate.family === item,
                      )?.checks;
                      const result = checks?.length
                        ? aggregate(checks)
                        : undefined;
                      if (!result || result.state === "not_applicable")
                        return (
                          <TableCell
                            key={item}
                            className="pl-3.5 text-muted-foreground/60"
                          >
                            <span aria-hidden>—</span>
                            <span className="sr-only">
                              {label("deliveryStates", "not_applicable")}
                            </span>
                          </TableCell>
                        );
                      const active = currentRow === row && item === family;
                      return (
                        <TableCell
                          className="border-r last:border-r-0 p-0"
                          key={item}
                        >
                          <button
                            id={cellId(row.scope, item)}
                            type="button"
                            aria-expanded={active}
                            aria-label={`${fullLabel} · ${label("deliveryFamilies", item)} · ${label("deliveryStates", result.state)}`}
                            className={cn(
                              "flex min-h-12 w-full flex-col items-start justify-center gap-0.5 border-l-2 border-transparent px-2.5 py-1.5 text-left text-xs transition-colors hover:bg-muted focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring",
                              active &&
                                "border-primary bg-primary/10 hover:bg-primary/10",
                            )}
                            onClick={(event) => {
                              restoreFocus.current = event.currentTarget;
                              update({
                                matrix_row: scopeKey(row.scope),
                                matrix_cell: item,
                                matrix_check: undefined,
                                matrix_view: undefined,
                              });
                            }}
                          >
                            <span className="flex items-center gap-1.5 font-medium leading-tight">
                              <MatrixState state={result.state} iconOnly />
                              {label("deliveryStates", result.state)}
                            </span>
                            {result.eligible > 0 && (
                              <span className="pl-[1.3rem] font-mono text-[11px] tabular-nums text-muted-foreground">
                                {result.compared}/{result.eligible}
                                {result.differences > 0 && (
                                  <span className="ml-1 text-destructive">
                                    · {result.differences}
                                  </span>
                                )}
                                {result.differences > 0 && result.pending && (
                                  <CircleAlert
                                    className="ml-1 inline size-3 text-warning"
                                    aria-label={label(
                                      "deliveryStates",
                                      "insufficient_evidence",
                                    )}
                                  />
                                )}
                              </span>
                            )}
                          </button>
                        </TableCell>
                      );
                    })}
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
        {footer}
      </section>
      {dock && inspectorOpen ? (
        <aside
          aria-labelledby="delivery-inspector-title"
          tabIndex={-1}
          ref={inspectorRef}
          className="sticky top-4 max-h-[77vh] min-w-0 overflow-auto rounded-xl border bg-card focus-visible:outline-2 focus-visible:outline-ring"
        >
          <div className="sticky top-0 z-10 mb-4 flex items-start justify-between gap-3 border-b bg-card px-5 py-4">
            <div className="min-w-0">
              <h2
                id="delivery-inspector-title"
                className="text-base font-semibold"
              >
                {title}
              </h2>
              <p
                className="mt-1 truncate text-xs text-muted-foreground"
                title={target}
              >
                {target}
              </p>
            </div>
            <Button
              type="button"
              size="icon-sm"
              variant="ghost"
              onClick={close}
              aria-label={t("deliveryCloseInspector")}
            >
              <X aria-hidden />
            </Button>
          </div>
          {detail}
        </aside>
      ) : (
        !dock && (
          <Sheet
            open={inspectorOpen}
            onOpenChange={(open) => {
              if (!open) close();
            }}
          >
            <SheetContent
              className="w-full overflow-y-auto sm:max-w-lg"
              onCloseAutoFocus={(event) => {
                if (!restoreFocus.current?.isConnected) return;
                event.preventDefault();
                restoreFocus.current.focus();
              }}
            >
              <SheetHeader className="border-b px-5">
                <SheetTitle>{title}</SheetTitle>
                <SheetDescription className="break-words">
                  {target}
                </SheetDescription>
              </SheetHeader>
              {detail}
            </SheetContent>
          </Sheet>
        )
      )}
    </div>
  );
}
