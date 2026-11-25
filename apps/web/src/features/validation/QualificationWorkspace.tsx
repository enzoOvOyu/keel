import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRight,
  CheckCircle2,
  ChevronRight,
  CircleAlert,
  ClipboardCheck,
  FileClock,
  Fingerprint,
  LoaderCircle,
  Settings2,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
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
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@keel/ui/components/tabs";
import { Textarea } from "@keel/ui/components/textarea";
import { cn } from "@keel/ui/lib/utils";
import { Link, useNavigate } from "@/routing";
import { DateValue } from "../admin/common";
import {
  phases,
  scopeKey,
  selected,
  useDeliveryWorkbench,
  withDeliveryScope,
} from "./delivery-api";
import {
  acceptancePath,
  EmptyState,
  headingValue,
  Identifier,
  newRequestKey,
  QueryMessage,
  runPath,
  Surface,
  useFilters,
  useLabel,
  useValidationScope,
  writeHeaders,
} from "./shared";
import { useQualificationCopy } from "./QualificationCopy";
import { QualificationPlanEditor } from "./QualificationPlan";

type Schema = components["schemas"];
type Qualification = Schema["LifecycleQualification"];
type Decision = Schema["LifecycleQualificationDecision"];
type Scope = Schema["LifecycleDeliveryScope"];
type Sign = Schema["LifecycleQualificationSign"];

const sections = [
  "facilities",
  "network",
  "baseline",
  "gpu_communication",
  "stability",
] as const;
const scopeTypes = [
  "project",
  "rack",
  "asset",
  "fabric_delivery",
  "provision_delivery",
  "network_group",
  "unplaced",
] as const satisfies Scope["type"][];
const route: Record<Decision["workspace"], string> = {
  facilities: "/validation/facilities",
  network: "/validation/network",
  baseline: "/validation/baseline",
  gpu_communication: "/validation/gpu-communication",
  stability: "/validation/stability",
};

export function QualificationWorkspace() {
  const t = useQualificationCopy();
  const [params, update] = useFilters();
  const workspace = useDeliveryWorkbench();
  const planView = params.get("qualification_view") === "plan";
  return (
    <section className="min-w-0 space-y-5" aria-label={t("title")}>
      <header className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="flex items-center gap-2.5 text-2xl font-semibold tracking-tight">
          <ClipboardCheck className="size-6 text-primary" aria-hidden />
          {t("title")}
        </h1>
        <Button asChild variant="outline" size="sm">
          <Link to={withDeliveryScope(acceptancePath + "/history", params)}>
            <FileClock aria-hidden />
            {t("history")}
          </Link>
        </Button>
      </header>
      <Tabs
        value={planView ? "plan" : "sign"}
        onValueChange={(value) =>
          update(
            { qualification_view: value === "plan" ? "plan" : undefined },
            false,
          )
        }
        className="gap-4"
      >
        <TabsList aria-label={t("title")} variant="line" className="h-10">
          <TabsTrigger value="sign">
            <Fingerprint aria-hidden />
            {t("signView")}
          </TabsTrigger>
          <TabsTrigger value="plan">
            <Settings2 aria-hidden />
            {t("planView")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="sign">
          <QualificationSummary
            scopeOptions={workspace.data?.scope_options ?? []}
            openPlan={() => update({ qualification_view: "plan" }, false)}
          />
        </TabsContent>
        <TabsContent value="plan">
          <QualificationPlanEditor
            planningRevision={workspace.data?.planning?.revision_id}
            onApproved={() => update({ qualification_view: undefined }, false)}
          />
        </TabsContent>
      </Tabs>
    </section>
  );
}

function QualificationSummary({
  scopeOptions,
  openPlan,
}: {
  scopeOptions: Scope[];
  openPlan: () => void;
}) {
  const t = useQualificationCopy();
  const label = useLabel();
  const project = useValidationScope();
  const canSign = project.permissions.includes("validation.signoff");
  const [params, update] = useFilters();
  const scopeType = selected(scopeTypes, params.get("scope_type"));
  const scopeId = params.get("scope_id") ?? undefined;
  const requestedPhase = selected(phases, params.get("phase"));
  const options = {
    scope_type: scopeType,
    scope_id: scopeType && scopeType !== "project" ? scopeId : undefined,
    phase: requestedPhase,
  };
  const query = useQuery({
    queryKey: [...project.key, "qualification", options],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/delivery/qualification", {
          signal,
          params: { query: options },
        }),
      ),
  });
  const data = query.data;
  const navigate = useNavigate();
  const cache = useQueryClient();
  const [draft, setDraft] = useState<Qualification>();
  const [rationale, setRationale] = useState("");
  const trigger = useRef<HTMLElement>(null);
  const request = useRef<{ body: string; key: string }>(undefined);
  const save = useMutation({
    mutationFn: async (body: Sign) => {
      const json = JSON.stringify(body);
      if (request.current?.body !== json)
        request.current = { body: json, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/delivery/qualification", {
          params: { header: writeHeaders(request.current.key) },
          body,
        }),
      );
    },
    onSuccess: (report) => {
      request.current = undefined;
      setDraft(undefined);
      void cache.invalidateQueries({ queryKey: project.key });
      navigate(acceptancePath + "/" + report.id);
    },
  });

  if (!data)
    return (
      <QueryMessage
        pending={query.isPending}
        error={query.error}
        retry={() => void query.refetch()}
      />
    );
  const choices = [
    ...new Map(
      [{ type: "project" } as Scope, ...scopeOptions, data.scope].map(
        (scope) => [scopeKey(scope), scope],
      ),
    ).values(),
  ];
  const activeTotal = data.decisions.length;
  const passed = data.decisions.filter(
    (item) => item.status === "passed",
  ).length;
  const exceptions = data.decisions.filter(
    (item) => item.status === "exception",
  ).length;
  const pending = activeTotal - passed - exceptions;
  const action =
    data.phase === "planning"
      ? "planningSign"
      : data.phase === "network_implementation"
        ? "networkSign"
        : "sign";
  return (
    <div className="min-w-0 space-y-4">
      <div className="flex flex-wrap items-center gap-2 border-b pb-3">
        <Select
          value={scopeKey(data.scope)}
          onValueChange={(value) => {
            const scope = choices.find((item) => scopeKey(item) === value);
            if (scope)
              update(
                {
                  scope_type: scope.type === "project" ? undefined : scope.type,
                  scope_id: scope.id,
                  matrix_cursor: undefined,
                  q: undefined,
                },
                false,
              );
          }}
        >
          <SelectTrigger aria-label={t("chooseScope")} className="min-w-44">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {choices.map((item) => (
              <SelectItem key={scopeKey(item)} value={scopeKey(item)}>
                {item.label ??
                  (item.type === "project"
                    ? t("project")
                    : label("deliveryScopeTypes", item.type))}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select
          value={data.phase}
          onValueChange={(phase) =>
            update({ phase, matrix_cursor: undefined }, false)
          }
        >
          <SelectTrigger aria-label={t("decision")} className="min-w-40">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {phases.map((phase) => (
              <SelectItem key={phase} value={phase}>
                {t(phase)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button
          className="ml-auto"
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => void query.refetch()}
        >
          {t("refresh")}
        </Button>
      </div>
      <QueryMessage error={query.error} retry={() => void query.refetch()} />
      <div className="grid min-w-0 gap-4 lg:grid-cols-[minmax(0,1fr)_21rem]">
        <div className="min-w-0 space-y-4">
          <div
            className={cn(
              "min-w-0 rounded-xl border bg-card p-4",
              data.can_sign ? "border-success/30" : "border-warning/30",
            )}
          >
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  {data.can_sign ? (
                    <CheckCircle2 className="size-5 text-success" aria-hidden />
                  ) : (
                    <CircleAlert className="size-5 text-warning" aria-hidden />
                  )}
                  <h2 className="text-base font-semibold">
                    {t(data.can_sign ? "ready" : "blocked")}
                  </h2>
                </div>
                <p className="mt-1.5 text-sm text-muted-foreground">
                  {data.scope.label ?? t("project")} · {t(data.phase)}
                  {data.member_ids &&
                    ` · ${t("members", { count: data.member_ids.length })}`}
                </p>
                {!data.plan && (
                  <p className="mt-2 text-sm text-muted-foreground">
                    {t("noPlan")}
                  </p>
                )}
                {data.plan && data.reason && (
                  <p className="mt-2 text-sm text-muted-foreground">
                    {qualifyReason(data.reason, t)}
                  </p>
                )}
              </div>
              {!data.plan && canSign ? (
                <Button type="button" onClick={openPlan}>
                  {t("newPlan")}
                  <ChevronRight aria-hidden />
                </Button>
              ) : (
                <Button
                  type="button"
                  disabled={!canSign || !data.can_sign || query.isFetching}
                  onClick={() => {
                    save.reset();
                    setRationale("");
                    trigger.current =
                      document.activeElement instanceof HTMLElement
                        ? document.activeElement
                        : null;
                    setDraft(data);
                  }}
                >
                  {t(action)}
                  <ArrowUpRight aria-hidden />
                </Button>
              )}
            </div>
            {!canSign && (
              <p className="mt-2 text-xs text-muted-foreground">
                {t("noPermission")}
              </p>
            )}
            {activeTotal > 0 && (
              <div className="mt-4 grid grid-cols-3 divide-x rounded-md border bg-muted/25">
                {(
                  [
                    ["passed", passed, "text-success"],
                    ["attention", pending, "text-warning"],
                    ["exception", exceptions, "text-foreground"],
                  ] as const
                ).map(([key, count, color]) => (
                  <div key={key} className="px-3 py-2">
                    <p className="text-xs text-muted-foreground">{t(key)}</p>
                    <p
                      className={cn(
                        "mt-0.5 text-lg font-semibold tabular-nums",
                        color,
                      )}
                    >
                      {count}
                    </p>
                  </div>
                ))}
              </div>
            )}
          </div>
          {data.handover_basis && data.plan?.handover_kinds?.length ? (
            <HandoverPanel
              key={data.handover_basis}
              qualification={data}
              editable={canSign}
            />
          ) : null}
          <Surface title={t("decision")}>
            {activeTotal === 0 ? (
              <EmptyState title={t("noDecision")} />
            ) : (
              sections.map((workspace) => {
                const rows = data.decisions.filter(
                  (item) => item.workspace === workspace,
                );
                return rows.length ? (
                  <DecisionGroup
                    key={workspace}
                    workspace={workspace}
                    items={rows}
                    scope={data.scope}
                    phase={data.phase}
                  />
                ) : null;
              })
            )}
          </Surface>
        </div>
        <div className="min-w-0 space-y-4">
          {data.plan && (
            <Surface title={t("planView")}>
              <div className="px-4 py-3 text-sm">
                <div className="font-medium">{data.plan.title}</div>
                <p className="mt-2 text-xs text-muted-foreground">
                  {t("version", { revision: data.plan.revision })} ·{" "}
                  <DateValue value={data.plan.approved_at} />
                </p>
              </div>
            </Surface>
          )}
          <Surface title={t("factVersions")}>
            <dl className="divide-y">
              {(["planning", "fabric", "provision"] as const).map(
                (name, index) => {
                  const entry = data.baselines?.[name];
                  return (
                    <div
                      key={name}
                      className="flex min-w-0 items-center justify-between gap-2 px-4 py-2.5 text-[13px]"
                    >
                      <dt>{t(phases[index]!)}</dt>
                      <dd className="text-xs text-muted-foreground">
                        {entry?.revision_id ? (
                          <code title={entry.revision_id}>
                            {headingValue(entry.revision_id)}
                          </code>
                        ) : (
                          "—"
                        )}
                      </dd>
                    </div>
                  );
                },
              )}
            </dl>
          </Surface>
          {!!data.member_ids?.length && (
            <details className="rounded-xl border bg-card">
              <summary className="cursor-pointer px-4 py-3 text-sm font-medium focus-visible:outline-2 focus-visible:outline-ring">
                {t("memberIDs")} · {data.member_ids.length}
              </summary>
              <ul className="max-h-48 divide-y overflow-auto border-t px-4">
                {data.member_ids.map((id) => (
                  <li key={id} className="py-1.5">
                    <Identifier value={id} />
                  </li>
                ))}
              </ul>
            </details>
          )}
        </div>
      </div>
      <Dialog
        open={!!draft}
        onOpenChange={(open) => {
          if (!open && !save.isPending) setDraft(undefined);
        }}
      >
        {draft?.plan && (
          <DialogContent
            onCloseAutoFocus={(event) => {
              if (trigger.current?.isConnected) {
                event.preventDefault();
                trigger.current.focus();
              }
            }}
          >
            <DialogHeader>
              <DialogTitle>{t(action)}</DialogTitle>
              <DialogDescription>
                {draft.scope.label ?? t("project")} · {t(draft.phase)} ·{" "}
                {t("members", {
                  count:
                    draft.member_ids?.length ?? draft.scope.member_count ?? 0,
                })}
              </DialogDescription>
            </DialogHeader>
            <form
              className="space-y-3"
              onSubmit={(event) => {
                event.preventDefault();
                if (!draft.plan || !rationale.trim()) return;
                save.mutate({
                  scope: { type: draft.scope.type, id: draft.scope.id },
                  phase: draft.phase,
                  plan_id: draft.plan.id,
                  evidence_hash: draft.evidence_hash,
                  rationale: rationale.trim(),
                });
              }}
            >
              <div className="text-xs text-muted-foreground">
                {draft.plan.title} ·{" "}
                {t("version", { revision: draft.plan.revision })}
                <code
                  className="mt-1 block break-all"
                  title={draft.evidence_hash}
                >
                  {draft.evidence_hash}
                </code>
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="validation-signoff-statement">
                  {t("rationale")}
                </Label>
                <Textarea
                  id="validation-signoff-statement"
                  value={rationale}
                  onChange={(event) => setRationale(event.target.value)}
                  required
                  maxLength={3000}
                />
              </div>
              <QueryMessage
                error={save.error}
                retry={() => {
                  setDraft(undefined);
                  void query.refetch();
                }}
              />
              <DialogFooter>
                <Button
                  type="button"
                  variant="outline"
                  disabled={save.isPending}
                  onClick={() => setDraft(undefined)}
                >
                  {t("close")}
                </Button>
                <Button
                  type="submit"
                  disabled={!rationale.trim() || save.isPending}
                >
                  {save.isPending && (
                    <LoaderCircle className="animate-spin" aria-hidden />
                  )}
                  {t("confirm")}
                </Button>
              </DialogFooter>
            </form>
          </DialogContent>
        )}
      </Dialog>
    </div>
  );
}

function HandoverPanel({
  qualification,
  editable,
}: {
  qualification: Qualification;
  editable: boolean;
}) {
  const t = useQualificationCopy();
  const context = useValidationScope();
  const cache = useQueryClient();
  const [kind, setKind] = useState<Schema["LifecycleHandoverKind"]>();
  const [reference, setReference] = useState("");
  const [note, setNote] = useState("");
  const request = useRef<{ body: string; key: string }>(undefined);
  const save = useMutation({
    mutationFn: async (body: Schema["LifecycleHandoverInput"]) => {
      const json = JSON.stringify(body);
      if (request.current?.body !== json)
        request.current = { body: json, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/delivery/handover", {
          params: { header: writeHeaders(request.current.key) },
          body,
        }),
      );
    },
    onSuccess: () => {
      request.current = undefined;
      setKind(undefined);
      setReference("");
      setNote("");
      void cache.invalidateQueries({
        queryKey: [...context.key, "qualification"],
      });
    },
  });
  return (
    <Surface title={t("handover")}>
      <ul className="divide-y">
        {qualification.plan?.handover_kinds?.map((step) => {
          const item = qualification.handover?.find((row) => row.kind === step);
          return (
            <li
              className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-sm"
              key={step}
            >
              <span className="font-medium">{t(step)}</span>
              {item ? (
                <span className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <CheckCircle2
                    className="size-4 text-success"
                    aria-label={t("handoverSaved")}
                  />
                  <span>{item.reference}</span>
                  <DateValue value={item.recorded_at} />
                </span>
              ) : editable ? (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    setKind(step);
                    setReference("");
                    setNote("");
                    save.reset();
                  }}
                >
                  {t("handoverRecord")}
                </Button>
              ) : (
                <span className="text-xs text-muted-foreground">
                  {t("handoverPending")}
                </span>
              )}
            </li>
          );
        })}
      </ul>
      <Dialog
        open={!!kind}
        onOpenChange={(open) => {
          if (!open && !save.isPending) setKind(undefined);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{kind ? t(kind) : t("handover")}</DialogTitle>
            <DialogDescription>
              {qualification.scope.label ?? t("project")} ·{" "}
              {t(qualification.phase)}
            </DialogDescription>
          </DialogHeader>
          <form
            className="space-y-3"
            onSubmit={(event) => {
              event.preventDefault();
              if (
                !kind ||
                !reference.trim() ||
                !qualification.plan ||
                !qualification.handover_basis
              )
                return;
              save.mutate({
                kind,
                reference: reference.trim(),
                note: note.trim() || undefined,
                scope: {
                  type: qualification.scope.type,
                  id: qualification.scope.id,
                },
                phase: qualification.phase,
                plan_id: qualification.plan.id,
                basis: qualification.handover_basis,
              });
            }}
          >
            <div className="space-y-1.5">
              <Label htmlFor="qualification-handover-reference">
                {t("handoverReference")}
              </Label>
              <Input
                id="qualification-handover-reference"
                value={reference}
                maxLength={2048}
                required
                onChange={(event) => setReference(event.target.value)}
              />
            </div>
            <div className="space-y-1.5">
              <Label htmlFor="qualification-handover-note">
                {t("handoverNote")}
              </Label>
              <Textarea
                id="qualification-handover-note"
                value={note}
                maxLength={3000}
                onChange={(event) => setNote(event.target.value)}
              />
            </div>
            <QueryMessage error={save.error} />
            <DialogFooter>
              <Button
                type="submit"
                disabled={save.isPending || !reference.trim()}
              >
                {t("handoverRecord")}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </Surface>
  );
}

function DecisionGroup({
  workspace,
  items,
  scope,
  phase,
}: {
  workspace: Decision["workspace"];
  items: Decision[];
  scope: Scope;
  phase: Qualification["phase"];
}) {
  const t = useQualificationCopy();
  const params = new URLSearchParams({ scope_type: scope.type, phase });
  if (scope.id) params.set("scope_id", scope.id);
  const specialist =
    workspace === "gpu_communication" || workspace === "stability";
  return (
    <section className="border-t first:border-t-0">
      <div className="bg-muted/30 px-4 py-2.5">
        <h3 className="text-sm font-semibold">{t(workspace)}</h3>
      </div>
      <ul className="divide-y">
        {items.map((item) => (
          <li
            className="flex flex-wrap items-start justify-between gap-2 px-4 py-3 text-[13px]"
            key={item.key}
          >
            <div className="min-w-0 space-y-1">
              <p className="font-medium">{item.label}</p>
              <p className="flex flex-wrap gap-2 text-xs text-muted-foreground">
                {item.covered !== undefined && item.eligible !== undefined && (
                  <span className="font-mono tabular-nums">
                    {item.covered} / {item.eligible}
                  </span>
                )}
                {item.reason && <span>{qualifyReason(item.reason, t)}</span>}
                {item.exception_expires_at && (
                  <span>
                    {t("expires")}{" "}
                    <DateValue value={item.exception_expires_at} />
                  </span>
                )}
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {item.run_id ? (
                <Link
                  className="text-xs font-medium text-primary hover:underline"
                  to={withDeliveryScope(runPath(item.run_id), params)}
                >
                  {t("runEvidence")}
                </Link>
              ) : workspace !== "facilities" && item.test_ids?.length ? (
                <details className="rounded-md text-xs">
                  <summary className="cursor-pointer rounded-md px-2 py-1 font-medium text-primary focus-visible:outline-2 focus-visible:outline-ring">
                    {t("openTest")} · {item.test_ids.length}
                  </summary>
                  <ul className="max-h-32 min-w-28 overflow-auto border-l pl-2">
                    {item.test_ids.map((id, index) => (
                      <li key={id} className="py-1">
                        <Link
                          className="block text-primary hover:underline"
                          to={withDeliveryScope(
                            route[workspace] +
                              "?" +
                              new URLSearchParams({
                                test_workspace: workspace,
                                test_id: id,
                              }),
                            params,
                          )}
                        >
                          {t("workflowRecord", { index: index + 1 })}
                        </Link>
                      </li>
                    ))}
                  </ul>
                </details>
              ) : item.status === "missing" || item.status === "stale" ? (
                <Link
                  className="inline-flex items-center gap-1 text-xs font-medium text-primary hover:underline"
                  to={withDeliveryScope(
                    specialist
                      ? route[workspace]
                      : `${route[workspace]}?${new URLSearchParams({ check_item: item.key })}`,
                    params,
                  )}
                >
                  {t("openCheck")}
                  <ArrowUpRight className="size-3.5" aria-hidden />
                </Link>
              ) : null}
              <span
                className={cn(
                  "inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium",
                  item.status === "passed"
                    ? "bg-success/10 text-success"
                    : item.status === "difference"
                      ? "bg-destructive/10 text-destructive"
                      : "bg-warning/10 text-warning",
                )}
              >
                <span
                  className="size-1.5 rounded-full bg-current"
                  aria-hidden
                />
                {t(item.status)}
              </span>
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}

function qualifyReason(
  reason: string,
  t: ReturnType<typeof useQualificationCopy>,
) {
  switch (reason) {
    case "qualification_plan_required":
      return t("noPlan");
    case "qualification_stage_evidence_required":
      return t("phasePending");
    case "qualification_scope_required":
      return t("scopeError");
    case "qualification_check_missing":
      return t("missingCheck");
    case "qualification_evidence_missing":
      return t("missingEvidence");
    case "qualification_check_difference":
      return t("checkDifference");
    case "qualification_test_source_permission":
      return t("testPermission");
    case "qualification_exact_test_group_required":
      return t("exactGroup");
    case "qualification_test_missing":
      return t("missingTest");
    case "qualification_test_difference":
      return t("testDifference");
    case "qualification_handover_waiting":
      return t("handoverWaiting");
    case "qualification_test_incomplete":
      return t("testIncomplete");
    default:
      return reason;
  }
}
