import { useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  ArrowDownRight,
  ArrowUpRight,
  Cable,
  Check as CheckIcon,
  ChevronRight,
  CircleAlert,
  ClipboardList,
  Clock3,
  Cpu,
  Layers3,
  ListFilter,
  Network,
  RotateCcw,
  Search,
  Server,
} from "lucide-react";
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
import { SpecialistTestPanel } from "./SpecialistWorkspaces";
import {
  DeliverySourceLink,
  isDeliveryActive,
  phases,
  scopeKey,
  selected,
  toScopeInput,
  useStartDelivery,
  withDeliveryScope,
  type Check,
  type DeliveryScope,
  type Phase,
  type Row,
  type Schema,
} from "./delivery-api";
import {
  RackFacts,
  RackScopeIndex,
  useRackFacts,
} from "./EngineeringRackFacts";
import {
  EmptyState,
  findingPath,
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
import { useEngineeringCopy } from "./EngineeringCopy";

export type EngineeringWorkspaceKind = Schema["LifecycleEngineeringWorkspace"];
type Finding = Schema["LifecycleFinding"];
type Update = ReturnType<typeof useFilters>[1];

const projects: DeliveryScope = { type: "project" };
const scopeTypes = [
  "project",
  "rack",
  "asset",
  "network_group",
  "fabric_delivery",
  "provision_delivery",
  "unplaced",
] as const satisfies readonly DeliveryScope["type"][];
const views = {
  facilities: {
    icon: Layers3,
    scopeTitle: "facilitiesScope",
    run: "runFacilities",
    checkOrder: [
      "placement",
      "rack_assembly",
      "facility_power",
      "facility_cooling",
    ],
  },
  network: {
    icon: Network,
    scopeTitle: "networkScope",
    run: "runNetwork",
    checkOrder: [
      "physical_links",
      "ipam",
      "network_delivery",
      "network_assurance",
    ],
  },
  baseline: {
    icon: Cpu,
    scopeTitle: "baselineScope",
    run: "runBaseline",
    checkOrder: [
      "planning_scope",
      "installation_delivery",
      "hardware_inventory",
      "gpu_identity",
      "gpu_fabric",
      "software_baseline",
    ],
  },
} as const;

const checkFields: Record<string, [string, string]> = {
  placement: ["plannedAsset", "recordedAsset"],
  rack_assembly: ["modelExpected", "installedHardware"],
  facility_power: ["required", "measuredPower"],
  facility_cooling: ["required", "ratedCooling"],
  physical_links: ["plannedPeer", "observedPeer"],
  ipam: ["plannedIp", "observedIp"],
  network_delivery: ["intended", "effective"],
  network_assurance: ["required", "runtime"],
  planning_scope: ["plannedAsset", "recordedAsset"],
  installation_delivery: ["plannedAsset", "recordedAsset"],
  hardware_inventory: ["modelExpected", "installedHardware"],
  gpu_identity: ["modelExpected", "installedHardware"],
  gpu_fabric: ["modelExpected", "installedHardware"],
  software_baseline: ["approvedBaseline", "liveBaseline"],
};

const clearEvidence = {
  check_subject: undefined,
  check_item: undefined,
  check_cursor: undefined,
  rack_facts_cursor: undefined,
};

function useEngineeringDelivery(
  kind: EngineeringWorkspaceKind,
  params: URLSearchParams,
) {
  const scope = useValidationScope();
  const query = {
    workspace: kind,
    scope_type: selected(scopeTypes, params.get("scope_type")),
    scope_id: params.get("scope_id") || undefined,
    phase: selected(phases, params.get("phase")),
    q: params.get("q")?.trim().slice(0, 120) || undefined,
    cursor: params.get("matrix_cursor") || undefined,
  };
  return useQuery({
    queryKey: [...scope.key, "delivery", query],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/delivery", { params: { query }, signal }),
      ),
    refetchInterval: ({ state }) =>
      isDeliveryActive(state.data?.latest_run?.state) ? 2000 : false,
  });
}

function orderedChecks(kind: EngineeringWorkspaceKind, checks: Check[]) {
  return views[kind].checkOrder.flatMap((key) =>
    checks.filter((check) => check.key === key),
  );
}

function scopeCaption(
  scope: DeliveryScope,
  label: ReturnType<typeof useLabel>,
) {
  return scope.label || label("deliveryScopeTypes", scope.type);
}

function lookupCheck(row: Row, key: string) {
  for (const cell of row.cells) {
    const check = cell.checks.find((item) => item.key === key);
    if (check) return check;
  }
}

function checkColor(check?: Check) {
  if (check?.state === "passed") return "text-success";
  if (check?.state === "differences") return "text-destructive";
  if (
    check?.state === "missing_evidence" ||
    check?.state === "insufficient_evidence"
  )
    return "text-warning";
  return "text-muted-foreground";
}

function selectScope(update: Update, scope: DeliveryScope) {
  update(
    {
      scope_type: scope.type === "project" ? undefined : scope.type,
      scope_id: scope.id,
      matrix_cursor: undefined,
      active_run: undefined,
      ...clearEvidence,
    },
    false,
  );
}

export function FacilitiesWorkspace() {
  return <EngineeringWorkspace kind="facilities" />;
}

export function NetworkQualificationWorkspace() {
  return <EngineeringWorkspace kind="network" />;
}

export function BaselineQualificationWorkspace() {
  return <EngineeringWorkspace kind="baseline" />;
}

function EngineeringWorkspace({ kind }: { kind: EngineeringWorkspaceKind }) {
  const t = useEngineeringCopy();
  const copy = useCopy();
  const label = useLabel();
  const [params, update] = useFilters();
  const query = useEngineeringDelivery(kind, params);
  const begin = useStartDelivery(true);
  const scope = useValidationScope();
  const variant = views[kind];
  const evidencePanel = useRef<HTMLDivElement>(null);
  const Icon = variant.icon;
  const data = query.data;
  const phase =
    data?.phase ?? selected(phases, params.get("phase")) ?? "planning";
  const selectedScope = data?.scope ?? projects;
  const fixedDelivery =
    selectedScope.type === "fabric_delivery" ||
    selectedScope.type === "provision_delivery";
  const fabricVersion =
    selectedScope.type === "fabric_delivery"
      ? (data?.fabric_history?.find((item) => item.id === selectedScope.id) ??
        data?.fabric)
      : data?.fabric;
  const provisionVersion =
    selectedScope.type === "provision_delivery"
      ? (data?.provision_history?.find(
          (item) => item.id === selectedScope.id,
        ) ?? data?.provision)
      : data?.provision;
  const actual =
    phase === "planning"
      ? undefined
      : kind === "network" || phase === "network_implementation"
        ? fabricVersion
        : (provisionVersion ??
          (kind === "facilities" ? fabricVersion : undefined));
  const options = data?.scope_options ?? [];
  const selections = new Map(
    [projects, ...options, selectedScope].map((item) => [scopeKey(item), item]),
  );
  const selectionRows = data?.rows ?? [];
  const active = isDeliveryActive(data?.latest_run?.state) || begin.isPending;
  const checks = orderedChecks(kind, data?.checks ?? []);
  const canRun = scope.permissions.includes("validation.run");
  const selectedRow = selectionRows.find(
    (row) => scopeKey(row.scope) === params.get("check_subject"),
  );
  const findingScope = selectedRow?.scope ?? selectedScope;
  const selectedCheck =
    (selectedRow && lookupCheck(selectedRow, params.get("check_item") ?? "")) ??
    checks.find((item) => item.key === params.get("check_item")) ??
    checks.find((item) => item.state === "differences") ??
    checks.find((item) => item.state === "insufficient_evidence") ??
    checks.find((item) => item.state === "passed") ??
    checks.find((item) => item.state !== "not_applicable");
  const run = data?.latest_run;
  const evidenceRun = selectedCheck?.run_id;
  const context = useRackFacts({
    enabled: kind === "facilities",
    scope: selectedScope,
    phase,
    planned: data?.planning,
    actual,
    previewRack:
      selectedRow?.scope.type === "rack" ? selectedRow.scope.id : undefined,
  });

  function chooseCheck(check: Check, row?: Row) {
    update(
      {
        check_subject: row ? scopeKey(row.scope) : undefined,
        check_item: check.key,
        check_cursor: undefined,
      },
      false,
    );
    if (row && evidencePanel.current) {
      evidencePanel.current.scrollIntoView({ block: "nearest" });
      evidencePanel.current.focus({ preventScroll: true });
    }
  }

  function runCheck(check: Check, previousRun?: string) {
    begin.mutate(
      {
        workspace: kind,
        phase,
        scope: toScopeInput(findingScope),
        check_key: check.key,
        previous_run_id: previousRun,
      },
      {
        onSuccess: (nextRun) => {
          if (scopeKey(selectedScope) === scopeKey(findingScope)) return;
          update(
            {
              ...clearEvidence,
              scope_type: findingScope.type,
              scope_id: findingScope.id,
              matrix_cursor: undefined,
              check_item: check.key,
              active_run: nextRun.id,
            },
            false,
          );
        },
      },
    );
  }

  return (
    <div className="space-y-4">
      <header className="flex flex-wrap items-start justify-between gap-x-4 gap-y-3">
        <div className="flex min-w-0 items-start gap-3">
          <span
            className={cn(
              "grid size-11 shrink-0 place-items-center rounded-lg border",
              kind === "network"
                ? "border-chart-3/20 bg-chart-3/10 text-chart-3"
                : kind === "baseline"
                  ? "border-chart-4/20 bg-chart-4/10 text-chart-4"
                  : "border-primary/15 bg-primary/10 text-primary",
            )}
          >
            <Icon className="size-5" aria-hidden />
          </span>
          <div className="min-w-0">
            <h1 className="text-2xl font-semibold tracking-tight">{t(kind)}</h1>
            <p className="mt-0.5 text-sm text-muted-foreground">
              {scopeCaption(selectedScope, label)}
              {selectedScope.member_count !== undefined && (
                <>
                  {" "}
                  ·{" "}
                  <span className="tabular-nums">
                    {selectedScope.member_count}
                  </span>{" "}
                  {t("checkTargets")}
                </>
              )}
            </p>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {run && (
            <Button variant="outline" asChild>
              <Link to={withDeliveryScope(runPath(run.id), params, run)}>
                <ClipboardList aria-hidden />
                {t("openRecord")}
              </Link>
            </Button>
          )}
          {canRun && data?.can_run && (
            <Button
              disabled={active}
              onClick={() =>
                begin.mutate({
                  workspace: kind,
                  phase,
                  scope: toScopeInput(selectedScope),
                })
              }
            >
              <RotateCcw aria-hidden className={cn(active && "animate-spin")} />
              {active ? copy("deliveryChecking") : t(variant.run)}
            </Button>
          )}
        </div>
      </header>
      <QueryMessage
        pending={query.isPending}
        error={query.error}
        retry={() => void query.refetch()}
      />
      <QueryMessage error={begin.error} />
      {data && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border bg-card px-3 py-2">
            <div className="flex flex-wrap items-center gap-2">
              <Select
                value={scopeKey(selectedScope)}
                onValueChange={(key) => {
                  const item = selections.get(key);
                  if (item) selectScope(update, item);
                }}
              >
                <SelectTrigger
                  className="h-9 min-w-48"
                  aria-label={t("scopeFields")}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {[...selections].map(([key, item]) => (
                    <SelectItem value={key} key={key}>
                      {scopeCaption(item, label)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select
                value={phase}
                onValueChange={(value) =>
                  update(
                    {
                      phase: value,
                      matrix_cursor: undefined,
                      active_run: undefined,
                      ...clearEvidence,
                    },
                    false,
                  )
                }
              >
                <SelectTrigger
                  className="h-9 min-w-32"
                  aria-label={t("selectStage")}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {phases.map((item) => (
                    <SelectItem value={item} key={item}>
                      {label("deliveryPhases", item)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <form
                className="flex h-9 items-center gap-2"
                key={params.get("q") ?? ""}
                onSubmit={(event) => {
                  event.preventDefault();
                  const value =
                    String(
                      new FormData(event.currentTarget).get("q") ?? "",
                    ).trim() || undefined;
                  update(
                    { q: value, matrix_cursor: undefined, ...clearEvidence },
                    false,
                  );
                }}
              >
                <label className="relative flex min-w-40 flex-1 items-center">
                  <Search
                    className="pointer-events-none absolute left-2.5 size-4 text-muted-foreground"
                    aria-hidden
                  />
                  <Input
                    name="q"
                    type="search"
                    className="h-9 pl-8"
                    maxLength={120}
                    defaultValue={params.get("q") ?? ""}
                    placeholder={copy("deliverySearch")}
                    aria-label={copy("deliverySearch")}
                  />
                </label>
              </form>
            </div>
            <div className="flex flex-wrap items-center gap-3 text-xs">
              <RevisionChip
                title={t("planningFact")}
                revision={data.planning?.revision_id}
                empty={t("lacksPlanning")}
              />
              {phase !== "planning" && (
                <RevisionChip
                  title={t("implementationFact")}
                  revision={actual?.revision_id}
                  empty={t("lacksImplementation")}
                />
              )}
            </div>
          </div>
          {(!data.can_run || (!canRun && data.can_run) || active) && (
            <div
              role="status"
              className="flex items-center gap-2.5 rounded-lg border bg-muted/40 px-3.5 py-2.5 text-sm"
            >
              {active ? (
                <Clock3 className="size-4 shrink-0 text-primary" aria-hidden />
              ) : (
                <CircleAlert
                  className="size-4 shrink-0 text-muted-foreground"
                  aria-hidden
                />
              )}
              {active
                ? copy("deliveryChecking")
                : t(!data.can_run ? "blockedNoScope" : "workspacePermission")}
              {run && active && <StatusBadge value={run.state} />}
            </div>
          )}
          {kind === "network" && !fixedDelivery && (
            <NetworkPlaneNavigation
              options={options}
              current={selectedScope}
              onChange={(value) => selectScope(update, value)}
            />
          )}
          <div
            className={cn(
              "grid min-w-0 items-start gap-4",
              kind === "facilities" ? "xl:grid-cols-[15rem_minmax(0,1fr)]" : "",
            )}
          >
            {kind === "facilities" && (
              <RackScopeIndex
                context={context}
                selection={selectedScope}
                onSelect={(value) => selectScope(update, value)}
              />
            )}
            <div className="min-w-0 space-y-4">
              <CheckStrip
                kind={kind}
                checks={checks}
                selected={selectedCheck}
                onSelect={chooseCheck}
              />
              {checks.length > 0 && (
                <EngineeringMatrix
                  kind={kind}
                  rows={selectionRows}
                  checks={checks}
                  activeCheck={selectedCheck}
                  activeRow={selectedRow}
                  onInspect={chooseCheck}
                  next={data.next_cursor}
                  hasCursor={params.has("matrix_cursor")}
                  onPage={(cursor) =>
                    update({ matrix_cursor: cursor, ...clearEvidence }, false)
                  }
                />
              )}
              <div
                className={cn(
                  "grid min-w-0 items-start gap-4",
                  kind === "facilities" && context.rack
                    ? "2xl:grid-cols-[minmax(0,1.4fr)_minmax(19rem,1fr)]"
                    : "",
                )}
                ref={evidencePanel}
                tabIndex={-1}
                aria-label={t("evidence")}
              >
                {selectedCheck ? (
                  <EvidenceInspector
                    key={
                      (evidenceRun ?? "preview") +
                      "/" +
                      selectedCheck.key +
                      "/" +
                      scopeKey(findingScope)
                    }
                    kind={kind}
                    scope={findingScope}
                    check={selectedCheck}
                    runId={evidenceRun}
                    phase={phase}
                    canRun={
                      canRun &&
                      data.can_run &&
                      !active &&
                      (!fixedDelivery || !selectedRow)
                    }
                    onRun={runCheck}
                  />
                ) : (
                  <Surface title={t("evidence")}>
                    <EmptyState title={t("selectRow")} />
                  </Surface>
                )}
                {kind === "facilities" && context.rack && (
                  <RackFacts context={context} />
                )}
              </div>
            </div>
          </div>
          {kind !== "facilities" && data.scope && (
            <SpecialistTestPanel
              key={scopeKey(data.scope)}
              workspace={kind}
              scope={data.scope}
              phase={phase}
              compact
            />
          )}
        </>
      )}
    </div>
  );
}

function RevisionChip({
  title,
  revision,
  empty,
}: {
  title: string;
  revision?: string;
  empty: string;
}) {
  return (
    <span className="inline-flex items-center gap-1.5 text-muted-foreground">
      {title}
      {revision ? (
        <code
          className="rounded bg-muted px-1.5 py-1 text-foreground"
          title={revision}
        >
          {headingValue(revision)}
        </code>
      ) : (
        <span className="rounded bg-warning/10 px-1.5 py-1 text-warning">
          {empty}
        </span>
      )}
    </span>
  );
}

function NetworkPlaneNavigation({
  options,
  current,
  onChange,
}: {
  options: DeliveryScope[];
  current: DeliveryScope;
  onChange: (scope: DeliveryScope) => void;
}) {
  const t = useEngineeringCopy();
  const label = useLabel();
  const groups = options.filter((item) => item.type === "network_group");
  return (
    <section
      className="overflow-hidden rounded-lg border bg-card"
      aria-label={t("knownNetworks")}
    >
      <div className="flex flex-wrap items-center gap-2 bg-muted/25 px-3 py-2.5">
        <Network className="size-4 text-primary" aria-hidden />
        <h2 className="mr-2 text-sm font-semibold">{t("knownNetworks")}</h2>
        {groups.length ? (
          [projects, ...groups].map((item) => (
            <Button
              key={scopeKey(item)}
              variant={
                scopeKey(item) === scopeKey(current) ? "secondary" : "ghost"
              }
              size="sm"
              aria-pressed={scopeKey(item) === scopeKey(current)}
              onClick={() => onChange(item)}
            >
              {item.type === "project"
                ? t("allNetworks")
                : scopeCaption(item, label)}
              {item.member_count !== undefined && (
                <span className="ml-1 font-mono text-xs text-muted-foreground">
                  {item.member_count}
                </span>
              )}
            </Button>
          ))
        ) : (
          <span className="text-sm text-muted-foreground">{t("noPlane")}</span>
        )}
      </div>
    </section>
  );
}

function CheckStrip({
  kind,
  checks,
  selected,
  onSelect,
}: {
  kind: EngineeringWorkspaceKind;
  checks: Check[];
  selected?: Check;
  onSelect: (item: Check) => void;
}) {
  const t = useEngineeringCopy();
  const label = useLabel();
  if (!checks.length) return null;
  return (
    <div
      className={cn(
        "grid grid-cols-2 overflow-hidden rounded-lg border bg-card sm:grid-cols-4",
        kind === "baseline" && "xl:grid-cols-6",
      )}
      role="group"
      aria-label={t("checks")}
    >
      {checks.map((check) => {
        const current = selected?.key === check.key;
        const StateIcon =
          check.state === "passed"
            ? CheckIcon
            : check.state === "differences"
              ? CircleAlert
              : Clock3;
        return (
          <button
            type="button"
            key={check.key}
            aria-pressed={current}
            onClick={() => onSelect(check)}
            className={cn(
              "relative flex min-h-20 min-w-0 flex-col justify-center gap-1.5 border-r border-b p-3 text-left outline-none transition-colors last:border-r-0 hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
              current &&
                "bg-primary/5 after:absolute after:inset-x-0 after:bottom-0 after:h-0.5 after:bg-primary",
            )}
          >
            <span className="flex min-w-0 items-center gap-2 text-sm font-medium">
              {kind === "network" && (
                <Cable
                  className="size-3.5 shrink-0 text-muted-foreground"
                  aria-hidden
                />
              )}
              {t(check.key, check.label)}
            </span>
            <span
              className={cn(
                "flex flex-wrap items-center gap-1.5 text-xs font-medium",
                checkColor(check),
              )}
            >
              <StateIcon className="size-3.5 shrink-0" aria-hidden />
              {label("deliveryStates", check.state)}
              {check.eligible !== undefined && check.eligible > 0 && (
                <span className="font-mono text-muted-foreground">
                  · {check.compared ?? 0}/{check.eligible}
                </span>
              )}
            </span>
          </button>
        );
      })}
    </div>
  );
}

function EngineeringMatrix({
  kind,
  rows,
  checks,
  activeCheck,
  activeRow,
  onInspect,
  next,
  hasCursor,
  onPage,
}: {
  kind: EngineeringWorkspaceKind;
  rows: Row[];
  checks: Check[];
  activeCheck?: Check;
  activeRow?: Row;
  onInspect: (item: Check, row: Row) => void;
  next?: string;
  hasCursor: boolean;
  onPage: (cursor?: string) => void;
}) {
  const t = useEngineeringCopy();
  const copy = useCopy();
  const label = useLabel();
  return (
    <Surface
      title={t(
        kind === "network"
          ? "planeCompare"
          : kind === "baseline"
            ? "inventoryFacet"
            : "checks",
      )}
      className="[&_[data-slot=table-container]]:max-h-[24rem]"
    >
      {rows.length ? (
        <Table className="min-w-[42rem]">
          <TableHeader className="sticky top-0 z-10 bg-card">
            <TableRow>
              <TableHead scope="col" className="min-w-44 pl-4">
                {t(views[kind].scopeTitle)}
              </TableHead>
              {checks.map((item) => (
                <TableHead scope="col" key={item.key}>
                  {t(item.key, item.label)}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((row) => (
              <TableRow key={scopeKey(row.scope)}>
                <th scope="row" className="px-4 py-2 text-left">
                  <button
                    type="button"
                    className="inline-flex min-h-8 items-center gap-1.5 rounded text-left text-sm font-medium text-primary hover:underline focus-visible:outline-2 focus-visible:outline-ring"
                    onClick={() => {
                      if (activeCheck) {
                        onInspect(
                          lookupCheck(row, activeCheck.key) ?? activeCheck,
                          row,
                        );
                      }
                    }}
                  >
                    {row.scope.type === "rack" ? (
                      <Layers3 className="size-4 shrink-0" aria-hidden />
                    ) : (
                      <Server className="size-4 shrink-0" aria-hidden />
                    )}
                    <span className="whitespace-normal">
                      {scopeCaption(row.scope, label)}
                    </span>
                    <ChevronRight
                      className="size-3.5 shrink-0 text-muted-foreground"
                      aria-hidden
                    />
                  </button>
                  {!!row.scope.member_count && row.scope.member_count > 1 && (
                    <span className="ml-2 text-xs tabular-nums text-muted-foreground">
                      {row.scope.member_count}
                    </span>
                  )}
                </th>
                {checks.map((column) => {
                  const cell = lookupCheck(row, column.key);
                  const isActive =
                    activeRow === row && activeCheck?.key === column.key;
                  return (
                    <TableCell key={column.key} className="p-0">
                      {cell &&
                      cell.state !== "not_applicable" &&
                      cell.state !== "ready" ? (
                        <button
                          type="button"
                          aria-pressed={isActive}
                          onClick={() => onInspect(cell, row)}
                          className={cn(
                            "flex min-h-11 w-full items-center justify-between gap-1.5 px-2.5 text-left text-xs font-medium outline-none hover:bg-muted/55 focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
                            isActive && "bg-primary/10",
                            checkColor(cell),
                          )}
                        >
                          <span>{label("deliveryStates", cell.state)}</span>
                          {cell.differences ? (
                            <span className="font-mono tabular-nums">
                              {cell.differences}
                            </span>
                          ) : null}
                        </button>
                      ) : (
                        <span
                          className="px-2.5 text-xs text-muted-foreground"
                          title={
                            cell
                              ? label("deliveryStates", cell.state)
                              : t("awaiting")
                          }
                        >
                          <span aria-hidden>—</span>
                          <span className="sr-only">
                            {cell
                              ? label("deliveryStates", cell.state)
                              : t("awaiting")}
                          </span>
                        </span>
                      )}
                    </TableCell>
                  );
                })}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      ) : (
        <EmptyState title={t("noChecks")} />
      )}
      {(hasCursor || next) && (
        <div className="flex justify-end gap-2 border-t p-2">
          {hasCursor && (
            <Button variant="ghost" size="sm" onClick={() => onPage()}>
              {copy("firstPage")}
            </Button>
          )}
          {next && (
            <Button variant="outline" size="sm" onClick={() => onPage(next)}>
              {copy("nextPage")}
            </Button>
          )}
        </div>
      )}
    </Surface>
  );
}

function evidenceText(value?: Schema["LifecycleValue"]) {
  if (!value) return null;
  const numeric =
    value.number === undefined
      ? undefined
      : [value.number, value.unit]
          .filter((item) => item !== undefined)
          .join(" ");
  return (
    [
      value.text,
      numeric,
      value.boolean === undefined ? undefined : String(value.boolean),
      ...(value.items ?? []),
      ...(value.ids ?? []),
    ]
      .filter(Boolean)
      .join(" · ") || null
  );
}

function EvidenceValue({ side }: { side: Finding["left"] }) {
  const label = useLabel();
  const value = evidenceText(side.value);
  const observed = side.evidence.find((item) => item.observed_at)?.observed_at;
  return (
    <div className="max-w-72 whitespace-normal break-words">
      {value ? (
        <span className="font-mono text-xs leading-relaxed">{value}</span>
      ) : (
        <span className="text-sm text-muted-foreground">
          {label("states", side.state)}
        </span>
      )}
      {observed && (
        <p className="mt-1 text-xs text-muted-foreground">
          <DateValue value={observed} />
        </p>
      )}
    </div>
  );
}

function EvidenceInspector({
  kind,
  scope,
  check,
  runId,
  phase,
  canRun,
  onRun,
}: {
  kind: EngineeringWorkspaceKind;
  scope: DeliveryScope;
  check: Check;
  runId?: string;
  phase: Phase;
  canRun: boolean;
  onRun: (item: Check, previousRun?: string) => void;
}) {
  const t = useEngineeringCopy();
  const copy = useCopy();
  const label = useLabel();
  const auth = useValidationScope();
  const [params, update] = useFilters();
  const cursor = params.get("check_cursor") ?? undefined;
  const [left, right] = checkFields[check.key] ?? ["required", "recordedAsset"];
  const onlyOpen = params.get("evidence_view") === "open";
  const hasIssue =
    check.state === "missing_evidence" ||
    check.state === "insufficient_evidence" ||
    check.state === "differences";
  const listing = useQuery({
    queryKey: [
      ...auth.key,
      "engineering-findings",
      kind,
      runId,
      scope.type,
      scope.id,
      check.key,
      cursor,
      onlyOpen,
    ],
    enabled: !!runId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/lifecycle/comparisons/{run_id}/findings", {
          params: {
            path: { run_id: runId! },
            query: {
              scope_type: scope.type,
              scope_id: scope.id,
              check_key: check.key,
              cursor,
              open_only: onlyOpen || undefined,
              limit: 15,
            },
          },
          signal,
        }),
      ),
  });
  const actions = (
    <div className="flex flex-wrap items-center gap-2">
      {runId && hasIssue && (
        <Button
          variant={onlyOpen ? "secondary" : "outline"}
          size="sm"
          aria-pressed={onlyOpen}
          onClick={() =>
            update({
              evidence_view: onlyOpen ? undefined : "open",
              check_cursor: undefined,
            })
          }
        >
          <ListFilter aria-hidden />
          {t("unresolved")}
        </Button>
      )}
      {canRun && (check.state === "ready" || (runId && hasIssue)) && (
        <Button size="sm" variant="outline" onClick={() => onRun(check, runId)}>
          <RotateCcw aria-hidden />
          {t(runId ? "retryCheck" : "runCheck")}
        </Button>
      )}
    </div>
  );

  return (
    <Surface
      title={
        <span className="inline-flex flex-wrap items-center gap-x-2.5 gap-y-1">
          {t(check.key, check.label)}
          <StatusBadge group="deliveryStates" value={check.state} />
        </span>
      }
      action={actions}
    >
      <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-2 px-4 py-2.5">
        <span className="inline-flex items-center gap-2 text-sm text-muted-foreground">
          <ArrowDownRight className="size-4" aria-hidden />
          {scopeCaption(scope, label)}
          {check.eligible !== undefined && check.eligible > 0 && (
            <>
              ·{" "}
              <span className="font-mono">
                {check.compared ?? 0}/{check.eligible}
              </span>{" "}
              {t("evaluated")}
            </>
          )}
        </span>
        {hasIssue &&
          scope.type === "asset" &&
          (check.action === "cmdb" || check.action === "fabric") && (
            <DeliverySourceLink action={check.action} assetId={scope.id} />
          )}
      </div>
      {check.reason && (
        <p className="px-4 pb-3 text-sm text-muted-foreground">
          {copy(`deliveryReasons.${check.reason}`, {
            defaultValue: check.reason,
          })}
        </p>
      )}
      {!runId ? (
        <EmptyState title={t("runToSee")} />
      ) : (
        <>
          <div className="border-t">
            <QueryMessage
              pending={listing.isPending}
              error={listing.error}
              retry={() => void listing.refetch()}
            />
          </div>
          {listing.data?.items.length ? (
            <Table className="min-w-[42rem]">
              <TableHeader className="bg-muted/35">
                <TableRow>
                  <TableHead scope="col" className="pl-4">
                    {copy("subject")}
                  </TableHead>
                  <TableHead scope="col">{t(left)}</TableHead>
                  <TableHead scope="col">{t(right)}</TableHead>
                  <TableHead scope="col">{copy("state")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {listing.data.items.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell className="whitespace-normal pl-4">
                      <Link
                        className="inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline"
                        to={
                          findingPath(item.id) +
                          "?" +
                          new URLSearchParams([
                            ...params,
                            ["from", kind],
                            ["phase", phase],
                          ])
                        }
                      >
                        {item.subject.label}
                        <ArrowUpRight
                          className="size-3.5 shrink-0"
                          aria-hidden
                        />
                      </Link>
                      <p className="mt-1 max-w-56 text-xs text-muted-foreground">
                        {item.rule.key === "connectivity.lldp"
                          ? t("neighborEvidence")
                          : item.rule.key === "connectivity.endpoints"
                            ? t("physicalEvidence")
                            : item.explanation}
                      </p>
                    </TableCell>
                    <TableCell>
                      <EvidenceValue side={item.left} />
                    </TableCell>
                    <TableCell>
                      <EvidenceValue side={item.right} />
                    </TableCell>
                    <TableCell>
                      <StatusBadge group="findings" value={item.outcome} />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          ) : (
            listing.data && <EmptyState title={t("noEvidence")} />
          )}
          {(listing.data?.next_cursor || cursor) && (
            <div className="flex flex-wrap justify-end gap-2 border-t p-2">
              {cursor && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => update({ check_cursor: undefined }, false)}
                >
                  {copy("firstPage")}
                </Button>
              )}
              {listing.data?.next_cursor && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    update({ check_cursor: listing.data?.next_cursor }, false)
                  }
                >
                  {t("showMore")}
                </Button>
              )}
            </div>
          )}
        </>
      )}
    </Surface>
  );
}
