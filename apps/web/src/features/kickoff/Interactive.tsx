import "./interactive-i18n";
import { planningHeaders } from "./interactive-api";
import { useState, useEffect, useMemo } from "react";
import { useTranslation } from "react-i18next";
import {
  useMutation,
  useQuery,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  useReactTable,
  getCoreRowModel,
  getSortedRowModel,
  flexRender,
  type SortingState,
  type ColumnDef,
} from "@tanstack/react-table";
import { useParams, useSearchParams, Link } from "@/routing";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  ArrowRight,
  Check,
  ChevronRight,
  Loader2,
  Sparkles,
  SlidersHorizontal,
  Download,
  History,
  Layers3,
} from "lucide-react";
import { KickoffLayout } from "./Layout";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { ReviewTasks } from "./ReviewTasks";
import {
  PlanningInputs,
  initialPlanningInput,
  Choice,
  Field,
  type PlanningInput,
} from "./InteractiveInputs";
type S = components["schemas"];
type Run = S["KickoffPlanningRun"];
const headers = () => ({
  ...csrfHeaders(),
  "Idempotency-Key": crypto.randomUUID(),
});
const busy = (run?: Run) =>
  !!run &&
  (["queued", "running"].includes(run.state) ||
    ["queued", "running"].includes(run.staging_state || ""));
export function InteractiveKickoff() {
  const { workspaceProjectId } = useParams();
  return <InteractiveProject key={workspaceProjectId} />;
}
function InteractiveProject() {
  const { t, i18n } = useTranslation();
  const tr = (key: string) => t("interactive." + key);
  const scope = useEngineering();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const id = params.get("plan") || "";
  const [draft, setDraft] = useState<PlanningInput | null>(null);
  const [fresh, setFresh] = useState(false);
  const [manual, setManual] = useState(false);
  const [reference, setReference] = useState("");
  const [patterns, setPatterns] = useState<string[]>([]);
  const rootKey = [
    "interactive",
    scope.data?.project_id,
    scope.data?.deployment_id,
  ];
  const plans = useInfiniteQuery({
    queryKey: [...rootKey, "plans"],
    enabled: !!scope.data?.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/plans", {
          signal,
          params: {
            header: planningHeaders(),
            query: { limit: 20, cursor: pageParam },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const plan = useQuery({
    queryKey: [...rootKey, "plan", id],
    enabled: !!id,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/plans/{planId}", {
          signal,
          params: { header: planningHeaders(), path: { planId: id } },
        }),
      ),
  });
  const selected = plan.data;
  const input = useMemo(() => {
    const current = draft || selected?.input || initialPlanningInput();
    return {
      ...current,
      policy: { ...initialPlanningInput().policy!, ...current.policy },
    };
  }, [draft, selected?.input]);
  const generation =
    params.get("generation") || selected?.latest_generation_id || "";
  const run = useQuery({
    queryKey: [...rootKey, "run", id, generation],
    enabled: !!id && !!generation,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET(
          "/kickoff/interactive/plans/{planId}/generations/{generationId}",
          {
            signal,
            params: {
              header: planningHeaders(),
              path: { planId: id, generationId: generation },
            },
          },
        ),
      ),
    refetchInterval: (q) => (busy(q.state.data) ? 1500 : false),
  });
  const runState = run.data?.state;
  useEffect(() => {
    if (runState && ["succeeded", "failed"].includes(runState))
      void cache.invalidateQueries({
        queryKey: [
          "interactive",
          scope.data?.project_id,
          scope.data?.deployment_id,
          "plan",
          id,
        ],
      });
  }, [runState, cache, scope.data?.project_id, scope.data?.deployment_id, id]);
  const catalog = useQuery({
    queryKey: [...rootKey, "patterns"],
    enabled: !!scope.data?.project_id,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/patterns", {
          signal,
          params: { header: planningHeaders() },
        }),
      ),
  });
  const action = (patch: Record<string, string | undefined>) =>
    setParams((p) => {
      const next = new URLSearchParams(p);
      for (const [k, v] of Object.entries(patch)) {
        if (v) next.set(k, v);
        else next.delete(k);
      }
      return next;
    });
  const step =
    params.get("step") ||
    (run.data?.state === "succeeded"
      ? "review"
      : generation
        ? "generate"
        : "input");
  const currentReference =
    reference ||
    catalog.data?.references.find(
      (r) =>
        input.equipment_profiles.every((p) => r.platforms.includes(p)) &&
        (!input.compute_pattern ||
          r.pattern_ids.includes(input.compute_pattern)) &&
        (input.network_technology !== "infiniband" ||
          r.pattern_ids.includes("ib-rail-leaf-spine")),
    )?.reference_id ||
    "";
  const ref = catalog.data?.references.find(
    (r) => r.reference_id === currentReference,
  );
  const currentPatterns = patterns.length
    ? patterns
    : (ref?.pattern_ids || []).filter(
        (p) =>
          (input.compute_pattern
            ? p === input.compute_pattern
            : p.startsWith(
                input.network_technology === "infiniband" ? "ib-" : "roce-",
              )) ||
          (input.include_oob && p === "oob-fanout") ||
          (input.include_storage && p === "storage-fanout"),
      );
  const save = useMutation({
    mutationFn: async () => {
      // 介质由规划按型号与路径选择，重新保存时不沿用旧版人工类别限制。
      const submittedInput = { ...input, cabling_method: undefined };
      if (id) {
        return unwrap(
          await api.PUT("/kickoff/interactive/plans/{planId}", {
            headers: headers(),
            params: { header: planningHeaders(), path: { planId: id } },
            body: {
              expected_input_version: selected?.input_version || 1,
              input: submittedInput,
            },
          }),
        );
      }
      return unwrap(
        await api.POST("/kickoff/interactive/plans", {
          params: { header: planningHeaders() },
          headers: headers(),
          body: submittedInput,
        }),
      );
    },
    onSuccess: (data) => {
      cache.setQueryData([...rootKey, "plan", data.plan_id], data);
      setDraft(null);
      setFresh(false);
      action({ plan: data.plan_id, generation: undefined, step: "generate" });
      void cache.invalidateQueries({ queryKey: [...rootKey, "plans"] });
    },
  });
  const generate = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/interactive/plans/{planId}/generations", {
          headers: headers(),
          params: { header: planningHeaders(), path: { planId: id } },
          body: {
            expected_input_version: selected?.input_version || 1,
            expected_proposal_revision: selected?.proposal_revision || 0,
            mode: manual ? "manual" : selected?.proposal ? "existing" : "ai",
            ...(manual
              ? { reference_id: currentReference, pattern_ids: currentPatterns }
              : {}),
          },
        }),
      ),
    onSuccess: (data) => {
      cache.setQueryData([...rootKey, "run", id, data.generation_id], data);
      action({ generation: data.generation_id, step: "generate" });
      void cache.invalidateQueries({ queryKey: [...rootKey, "plan", id] });
    },
  });
  const cableChoice = useMutation({
    mutationFn: async ({
      compatibilityKey,
      modelRevisionId,
    }: {
      compatibilityKey: string;
      modelRevisionId: string;
    }) => {
      if (!selected) throw new Error(tr("save"));
      const choices = [
        ...(selected.input.cable_choices || []).filter(
          (c) => c.compatibility_key !== compatibilityKey,
        ),
        {
          compatibility_key: compatibilityKey,
          model_revision_id: modelRevisionId,
        },
      ];
      const saved = unwrap(
        await api.PUT("/kickoff/interactive/plans/{planId}", {
          headers: headers(),
          params: { header: planningHeaders(), path: { planId: id } },
          body: {
            expected_input_version: selected.input_version || 1,
            input: { ...selected.input, cable_choices: choices },
          },
        }),
      );
      cache.setQueryData([...rootKey, "plan", id], saved);
      return unwrap(
        await api.POST("/kickoff/interactive/plans/{planId}/generations", {
          headers: headers(),
          params: { header: planningHeaders(), path: { planId: id } },
          body: {
            expected_input_version: saved.input_version || 1,
            expected_proposal_revision: saved.proposal_revision,
            mode: "existing",
            recalculate: "cables",
          },
        }),
      );
    },
    onSuccess: (data) => {
      cache.setQueryData([...rootKey, "run", id, data.generation_id], data);
      action({ generation: data.generation_id, step: "generate" });
      void cache.invalidateQueries({ queryKey: [...rootKey, "plans"] });
    },
  });
  const selectedSolution =
    run.data?.staged_solution ||
    params.get("solution") ||
    run.data?.solutions[0]?.solution_key ||
    "";
  const stage = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST(
          "/kickoff/interactive/plans/{planId}/generations/{generationId}/select",
          {
            headers: headers(),
            params: {
              header: planningHeaders(),
              path: { planId: id, generationId: generation },
            },
            body: {
              solution_key: run.data?.staged_solution || selectedSolution,
              expected_input_version: selected?.input_version || 1,
            },
          },
        ),
      ),
    onSuccess: (data) =>
      cache.setQueryData([...rootKey, "run", id, generation], data),
  });
  const canWrite = !!scope.data?.permissions.includes("kickoff.import.create");
  const canReview = !!scope.data?.permissions.includes(
    "kickoff.review.approve",
  );
  const openPlan = (plan: string) => {
    setDraft(null);
    setFresh(false);
    action({
      plan,
      generation: undefined,
      step: undefined,
      solution: undefined,
    });
  };
  const availablePlans = plans.data?.pages.flatMap((p) => p.items) || [];
  useEffect(() => {
    if (!id && !fresh && plans.data?.pages[0]?.items[0])
      setParams(
        (p) => {
          const next = new URLSearchParams(p);
          next.set("plan", plans.data!.pages[0].items[0].plan_id);
          return next;
        },
        { replace: true },
      );
  }, [id, fresh, plans.data, setParams]);
  return (
    <KickoffLayout title={tr("title")} description={tr("description")}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-64">
          <Choice
            value={fresh ? "new" : id || "new"}
            label={tr("drafts")}
            options={[
              ["new", tr("newPlan")],
              ...availablePlans.map(
                (p) => [p.plan_id, p.input.display_name] as [string, string],
              ),
            ]}
            onChange={(v) => {
              if (v === "new") {
                setDraft(initialPlanningInput());
                setFresh(true);
                action({
                  plan: undefined,
                  generation: undefined,
                  step: "input",
                });
              } else openPlan(v);
            }}
          />
        </div>
        <div className="flex items-center gap-2">
          {!fresh && selected && (
            <Badge variant="outline">
              {tr("planVersion")} {selected.input_version || 1}
            </Badge>
          )}
          {draft && (
            <span className="text-xs text-muted-foreground">{tr("dirty")}</span>
          )}
          <Button variant="ghost" size="sm" asChild>
            <Link to="/kickoff/tasks?type=planning">
              <History className="size-4" />
              {tr("history")}
            </Link>
          </Button>
        </div>
      </div>
      <div className="flex items-center gap-2 rounded-xl border bg-card px-4 py-3">
        {["input", "generate", "review"].map((s, n) => (
          <div key={s} className="flex min-w-0 flex-1 items-center gap-2">
            <button
              onClick={() => action({ step: s })}
              disabled={(s !== "input" && !id) || (s === "review" && !run.data)}
              className={`flex items-center gap-2 rounded-md px-3 py-1.5 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40 ${step === s ? "bg-primary/10 font-medium text-primary" : "text-muted-foreground hover:bg-accent"}`}
            >
              <span
                className={`flex size-6 items-center justify-center rounded-full border text-xs ${step === s ? "border-primary/40" : ""}`}
              >
                {n + 1}
              </span>
              {tr(s)}
            </button>
            {n < 2 && (
              <ChevronRight className="ml-auto size-4 text-muted-foreground" />
            )}
          </div>
        ))}
      </div>
      <ErrorNotice
        error={
          scope.error ||
          plans.error ||
          plan.error ||
          run.error ||
          save.error ||
          generate.error ||
          stage.error
        }
      />
      {!canWrite && !scope.isPending && (
        <p className="text-sm text-muted-foreground">{tr("noPermission")}</p>
      )}
      {id && plan.isPending ? (
        <Skeleton className="h-96 rounded-xl" />
      ) : step === "input" ? (
        <>
          <PlanningInputs
            key={`${fresh ? "new" : id}:${selected?.input_version || 0}`}
            value={input}
            onChange={setDraft}
            disabled={!canWrite || busy(run.data)}
          />
          <div className="flex flex-wrap items-center justify-end gap-3 border-t pt-5">
            {input.resources.some(
              (r) => !r.available_power_w || r.available_power_w <= 0,
            ) && (
              <p className="text-sm text-destructive">
                {i18n.language.startsWith("zh")
                  ? "请在机房资源的电力信息中填写各柜可用功率上限。"
                  : "Enter each rack's available power limit under room power information."}
              </p>
            )}

            <Button
              disabled={
                !canWrite ||
                busy(run.data) ||
                save.isPending ||
                !input.resources.length ||
                input.resources.some(
                  (r) => !r.available_power_w || r.available_power_w <= 0,
                ) ||
                !input.device_groups.length ||
                !input.display_name
              }
              onClick={() => {
                if (
                  (
                    document.getElementById(
                      "interactive-input-form",
                    ) as HTMLFormElement
                  )?.reportValidity()
                )
                  save.mutate();
              }}
            >
              {save.isPending && <Loader2 className="size-4 animate-spin" />}
              {tr("next")}
              <ArrowRight className="size-4" />
            </Button>
          </div>
        </>
      ) : step === "generate" ? (
        <section className="rounded-xl border bg-card p-6">
          <div className="grid gap-8 lg:grid-cols-[1fr_1.1fr]">
            <div>
              <div className="mb-4 inline-flex size-11 items-center justify-center rounded-xl bg-primary/10 text-primary">
                <Sparkles className="size-5" />
              </div>
              <h2 className="text-lg font-semibold">
                {busy(run.data)
                  ? tr("running")
                  : run.data?.state === "failed"
                    ? tr("failed")
                    : tr("ready")}
              </h2>
              <p className="mt-2 text-sm text-muted-foreground">
                {input.resources.length} {tr("racks")} ·{" "}
                {input.device_groups.length} {tr("group")} ·{" "}
                {input.device_groups.reduce((a, g) => a + g.quantity, 0)}{" "}
                {tr("devices")}
              </p>
              {run.data?.error && (
                <p className="mt-4 rounded-lg border border-destructive/20 bg-destructive/5 p-3 text-sm text-destructive">
                  {run.data.error}
                </p>
              )}
              <div className="mt-6 space-y-4">
                {[
                  "matching",
                  "proposal",
                  "network",
                  "placement",
                  "cables",
                  "review",
                ].map((s, n) => {
                  const index = [
                    "matching",
                    "proposal",
                    "network",
                    "placement",
                    "cables",
                    "review",
                  ].indexOf((run.data?.stage || "").split("/")[0]);
                  return (
                    <div
                      key={s}
                      className={`flex items-center gap-3 text-sm ${n > index ? "text-muted-foreground" : ""}`}
                    >
                      <span
                        className={`flex size-7 items-center justify-center rounded-full border ${n < index ? "border-primary/20 bg-primary/10 text-primary" : ""}`}
                      >
                        {n < index ? (
                          <Check className="size-3.5" />
                        ) : n === index && busy(run.data) ? (
                          <Loader2 className="size-3.5 animate-spin" />
                        ) : (
                          n + 1
                        )}
                      </span>
                      {tr(s === "review" ? "reviewStage" : s)}
                      {n === index && run.data?.stage.includes("/") && (
                        <span className="text-xs text-muted-foreground">
                          {tr(run.data.stage.split("/")[1])}
                        </span>
                      )}
                    </div>
                  );
                })}
              </div>
              {run.data?.state === "succeeded" && (
                <Button
                  className="mt-6"
                  onClick={() => action({ step: "review" })}
                >
                  {tr("compare")}
                  <ArrowRight className="size-4" />
                </Button>
              )}
            </div>
            <div className="space-y-5 rounded-lg border bg-muted/15 p-5">
              <div className="flex gap-2">
                <Button
                  variant={!manual ? "secondary" : "ghost"}
                  onClick={() => setManual(false)}
                  disabled={busy(run.data)}
                >
                  <Sparkles className="size-4" />
                  {tr("ai")}
                </Button>
                <Button
                  variant={manual ? "secondary" : "ghost"}
                  onClick={() => setManual(true)}
                  disabled={busy(run.data)}
                >
                  <SlidersHorizontal className="size-4" />
                  {tr("manual")}
                </Button>
              </div>
              <p className="text-xs leading-5 text-muted-foreground">
                {tr("manualFallback")}
              </p>
              {manual && (
                <>
                  <Field label={tr("reference")}>
                    <Choice
                      value={currentReference}
                      onChange={(v) => {
                        setReference(v);
                        setPatterns([]);
                      }}
                      label={tr("reference")}
                      options={(catalog.data?.references || [])
                        .filter((r) =>
                          r.platforms.some((p) =>
                            input.equipment_profiles.includes(p as never),
                          ),
                        )
                        .map((r) => [r.reference_id, r.reference_id])}
                    />
                  </Field>
                  <Field label={tr("patterns")}>
                    <div className="space-y-3">
                      {ref?.pattern_ids.map((id) => (
                        <label
                          key={id}
                          className="flex items-center gap-2 text-sm"
                        >
                          <Checkbox
                            checked={currentPatterns.includes(id)}
                            onCheckedChange={(v) =>
                              setPatterns(
                                v === true
                                  ? [...currentPatterns, id]
                                  : currentPatterns.filter((p) => p !== id),
                              )
                            }
                          />
                          {id}
                        </label>
                      ))}
                    </div>
                  </Field>
                </>
              )}
              <Button
                className="w-full"
                disabled={
                  !canWrite ||
                  busy(run.data) ||
                  generate.isPending ||
                  !!draft ||
                  (manual && (!currentReference || !currentPatterns.length))
                }
                onClick={() => generate.mutate()}
              >
                {busy(run.data) || generate.isPending ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Sparkles className="size-4" />
                )}
                {tr("run")}
              </Button>
            </div>
          </div>
        </section>
      ) : run.data ? (
        <PlanningReview
          planId={id}
          generation={run.data}
          selectedSolution={selectedSolution}
          setSolution={(s) => action({ solution: s })}
          onAdjust={() => {
            action({ step: "input" });
            setDraft(selected?.input || null);
          }}
          onStage={() => stage.mutate()}
          canStage={
            canReview &&
            !busy(run.data) &&
            !run.data.staged_solution &&
            selected?.input_version === run.data.input_version
          }
          staging={stage.isPending}
          onCableChoice={(compatibilityKey, modelRevisionId) =>
            cableChoice.mutate({ compatibilityKey, modelRevisionId })
          }
          cableChoicePending={cableChoice.isPending || busy(run.data)}
          cableChoiceError={cableChoice.error}

          queryKey={[...rootKey, "run", id, generation]}
        />
      ) : (
        <p className="p-12 text-center text-sm text-muted-foreground">
          {tr("emptyReview")}
        </p>
      )}
      {!id && !fresh && availablePlans.length > 0 && (
        <div className="rounded-xl border bg-card">
          <div className="flex items-center gap-2 border-b p-4 text-sm font-semibold">
            <Layers3 className="size-4" />
            {tr("drafts")}
          </div>
          {availablePlans.map((p) => (
            <button
              key={p.plan_id}
              className="flex w-full items-center justify-between gap-4 border-b p-4 text-left text-sm transition-colors hover:bg-accent/40 focus-visible:ring-2 focus-visible:ring-ring"
              onClick={() => openPlan(p.plan_id)}
            >
              <span>{p.input.display_name}</span>
              <span className="text-muted-foreground">
                {p.input.resources.length} {tr("racks")} ·{" "}
                {p.input.device_groups.reduce((a, g) => a + g.quantity, 0)}{" "}
                {tr("devices")}
              </span>
              <ChevronRight className="size-4" />
            </button>
          ))}
          {plans.hasNextPage && (
            <Button variant="ghost" onClick={() => void plans.fetchNextPage()}>
              {tr("loadMore")}
            </Button>
          )}
        </div>
      )}
    </KickoffLayout>
  );
}
function PlanningReview({
  planId,
  generation,
  selectedSolution,
  setSolution,
  onAdjust,
  onStage,
  canStage,
  staging,
  queryKey,
  onCableChoice,
  cableChoicePending,
  cableChoiceError,
}: {
  planId: string;
  generation: Run;
  selectedSolution: string;
  setSolution: (v: string) => void;
  onAdjust: () => void;
  onStage: () => void;
  canStage: boolean;
  staging: boolean;
  queryKey: unknown[];
  onCableChoice: (key: string, revision: string) => void;
  cableChoicePending: boolean;
  cableChoiceError: unknown;
}) {
  const { t } = useTranslation();
  const tr = (key: string) => t("interactive." + key);
  const [kind, setKind] = useState("placement");
  const [skuChoices, setSkuChoices] = useState<Record<string, string>>({});
  const solution = generation.solutions.find(
    (s) => s.solution_key === selectedSolution,
  );
  const [sorting, setSorting] = useState<SortingState>([]);
  const rows = useInfiniteQuery({
    queryKey: [...queryKey, selectedSolution, kind, "records"],
    enabled: !!selectedSolution,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET(
          "/kickoff/interactive/plans/{planId}/generations/{generationId}/records",
          {
            signal,
            params: {
              header: planningHeaders(),
              path: { planId, generationId: generation.generation_id },
              query: {
                solution: selectedSolution,
                kind,
                cursor: pageParam,
                limit: 100,
              },
            },
          },
        ),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const data = useMemo(
    () => rows.data?.pages.flatMap((p) => p.items) || [],
    [rows.data],
  );
  const statusText = (status: string) =>
    t("interactive.recordStatus." + status, { defaultValue: status });
  const field = (
    key: keyof S["KickoffPlanningRecord"],
    title: string,
  ): ColumnDef<S["KickoffPlanningRecord"]> => ({
    accessorKey: key,
    header: tr(title),
    cell: ({ row }) => {
      const v = row.original[key];
      return typeof v === "string" || typeof v === "number" ? v : "—";
    },
  });
  const nominal: ColumnDef<S["KickoffPlanningRecord"]> = {
    id: "nominal",
    header: tr("standardLength"),
    cell: ({ row }) =>
      row.original.length_m != null ? `${row.original.length_m} m` : "—",
  };
  const range: ColumnDef<S["KickoffPlanningRecord"]> = {
    id: "route",
    header: tr("routeEstimate"),
    cell: ({ row }) =>
      row.original.length_max_m != null
        ? `${row.original.length_min_m?.toFixed(2)}–${row.original.length_max_m.toFixed(2)} m`
        : tr("unknown"),
  };
  const status: ColumnDef<S["KickoffPlanningRecord"]> = {
    accessorKey: "status",
    header: tr("status"),
    cell: ({ row }) => (
      <span className="text-muted-foreground">
        {statusText(row.original.status)}
      </span>
    ),
  };
  const specification: ColumnDef<S["KickoffPlanningRecord"]> = {
    id: "specification",
    header: tr("cableSpecification"),
    cell: ({ row }) => {
      const r = row.original;
      return (
        <div className="min-w-36">
          <div>
            {[r.connector_a, r.connector_b].filter(Boolean).join(" ↔ ") || "—"}
          </div>
          <div className="text-xs text-muted-foreground">
            {[
              r.medium,
              r.target_speed_bps
                ? `${Math.round(r.target_speed_bps / 1e9)} Gbps`
                : null,
            ]
              .filter(Boolean)
              .join(" · ")}
          </div>
        </div>
      );
    },
  };
  const sku: ColumnDef<S["KickoffPlanningRecord"]> = {
    id: "catalog",
    header: tr("catalogChoice"),
    cell: ({ row }) => {
      const r = row.original,
        options = r.cable_candidates || [],
        key = r.compatibility_key || "";
      if (
        r.procurement_kind === "optic_requirement" ||
        r.status === "assembly_qualification_required"
      )
        return (
          <div className="max-w-80 text-xs text-muted-foreground">
            {r.model_revision_id
              ? statusText("conditional_sku")
              : options.length
                ? options.map((m) => m.label).join(" / ")
                : tr("noOpticMatch")}
          </div>
        );
      if (!options.length || !key)
        return r.quantity_basis === "connection_requirement"
          ? tr("assemblyPending")
          : "—";
      const choice = skuChoices[key] || "";
      return (
        <div className="flex min-w-72 items-center gap-2">
          <Choice
            label={tr("catalogChoice")}
            value={choice}
            onChange={(v) => setSkuChoices((old) => ({ ...old, [key]: v }))}
            options={[
              ["", tr("chooseSku")],
              ...options.map((m): [string, string] => [
                m.model_revision_id,
                `${m.label}${m.nominal_length_m != null ? ` · ${m.nominal_length_m} m` : ""}`,
              ]),
            ]}
          />
          <Button
            size="sm"
            variant="outline"
            disabled={
              !choice || cableChoicePending || !!generation.staged_solution
            }
            onClick={() => onCableChoice(key, choice)}
          >
            {tr("applySku")}
          </Button>
        </div>
      );
    },
  };
  const columns: ColumnDef<S["KickoffPlanningRecord"]>[] =
    kind === "connection"
      ? [
          field("endpoint_a", "endpointA"),
          field("endpoint_b", "endpointB"),
          field("plane", "plane"),
          field("technology", "technology"),
          specification,
          range,
          nominal,
          status,
        ]
      : kind === "bom"
        ? [
            field("label", "cableSku"),
            specification,
            nominal,
            field("quantity", "quantity"),
            {
              id: "quantityBasis",
              header: tr("countBasis"),
              cell: ({ row }) =>
                tr(
                  row.original.quantity_basis ===
                    "physical_endpoint_requirement"
                    ? row.original.procurement_kind === "optic_requirement"
                      ? "physicalOpticQuantity"
                      : "physicalAssemblyQuantity"
                    : row.original.procurement_kind === "optic_requirement"
                      ? "opticQuantity"
                      : row.original.quantity_basis === "catalog_sku"
                        ? "skuQuantity"
                        : "connectionQuantity",
                ),
            },
            status,
            sku,
          ]
        : kind === "resource"
          ? [
              field("label", "rack"),
              {
                id: "location",
                header: tr("location"),
                cell: ({ row }) =>
                  [
                    row.original.resource?.site,
                    row.original.resource?.room,
                    row.original.resource?.row,
                  ]
                    .filter(Boolean)
                    .join(" / ") || "—",
              },
              {
                id: "geometry",
                header: tr("planningGeometry"),
                cell: ({ row }) => {
                  const g = row.original.rack_layout;
                  if (!g) return "—";
                  return (
                    <div className="min-w-40">
                      <div>
                        {g.width_m != null && g.depth_m != null
                          ? `${g.width_m} × ${g.depth_m} m`
                          : tr("unknown")}
                      </div>
                      <div className="text-xs text-muted-foreground">
                        {g.x_m != null && g.y_m != null
                          ? `X ${g.x_m.toFixed(2)} · Y ${g.y_m.toFixed(2)} m`
                          : tr("unknown")}{" "}
                        · {g.facing === "positive_y" ? "+Y" : "−Y"}
                      </div>
                    </div>
                  );
                },
              },
              {
                id: "available",
                header: tr("availableU"),
                cell: ({ row }) => (
                  <div className="min-w-36">
                    {row.original.resource?.available_u
                      .map((u) => `U${u.start} / ${u.height}U`)
                      .join("; ") || "—"}
                  </div>
                ),
              },
              {
                id: "power",
                header: tr("power"),
                cell: ({ row }) =>
                  row.original.resource?.available_power_w ?? "—",
              },
              {
                id: "feed",
                header: tr("feeds"),
                cell: ({ row }) =>
                  row.original.resource?.feeds
                    ?.map((f) => `${f.feed_key}: ${f.capacity_w} W`)
                    .join("; ") || "—",
              },
              {
                id: "pdu",
                header: tr("pdus"),
                cell: ({ row }) =>
                  row.original.resource?.pdus
                    ?.map((p) => p.resource_key)
                    .join(", ") || "—",
              },
              {
                id: "exit",
                header: tr("routing"),
                cell: ({ row }) =>
                  [
                    row.original.resource?.path_node,
                    row.original.resource?.cable_exit
                      ? tr(row.original.resource.cable_exit)
                      : null,
                  ]
                    .filter(Boolean)
                    .join(" · ") || "—",
              },
            ]
          : kind === "demand"
            ? [
                field("label", "group"),
                field("asset_type", "assetType"),
                field("device_role", "role"),
                field("model_label", "model"),
                field("quantity", "quantity"),
                field("placed_quantity", "placed"),
                field("unplaced_quantity", "unplaced"),
                status,
              ]
            : [
                field("label", "device"),
                field("group_key", "group"),
                field("rack_key", "rack"),
                field("u_start", "uStart"),
                field("u_height", "uHeight"),
                {
                  accessorKey: "mounting_face",
                  header: tr("mountingFace"),
                  cell: ({ row }) =>
                    row.original.mounting_face
                      ? tr(row.original.mounting_face)
                      : "—",
                },
                field("planning_power_w", "planningPower"),
                status,
              ];
  const table = useReactTable({
    autoResetPageIndex: false,
    data,
    columns,
    state: { sorting },
    onSortingChange: setSorting,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
  });
  const stagingImport = generation.staging_import_id || planId;
  const job = useQuery({
    queryKey: ["interactive", "commit-job", stagingImport],
    enabled: generation.staging_state === "succeeded",
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}", {
          params: { path: { importId: stagingImport } },
        }),
      ),
    refetchInterval: generation.staging_state === "succeeded" ? 2000 : false,
  });
  if (!solution)
    return (
      <div className="rounded-xl border bg-card p-12 text-center text-muted-foreground">
        {generation.error || tr("noCandidates")}
      </div>
    );
  return (
    <div className="space-y-5">
      <section className="overflow-hidden rounded-xl border bg-card">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b p-5">
          <div>
            <h2 className="font-semibold">{tr("compare")}</h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {tr("metricHint")}
            </p>
          </div>
          <Button variant="outline" size="sm" onClick={onAdjust}>
            {tr("adjust")}
          </Button>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="bg-muted/30 text-xs text-muted-foreground">
              <tr>
                <th className="p-4">{tr("compare")}</th>
                {[
                  "racks",
                  "devices",
                  "unplaced",
                  "connections",
                  "sku",
                  "length",
                ].map((k) => (
                  <th key={k} className="p-4 font-medium">
                    {tr(k)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {generation.solutions.map((s) => (
                <tr
                  key={s.solution_key}
                  tabIndex={0}
                  role="button"
                  onClick={() => setSolution(s.solution_key)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      setSolution(s.solution_key);
                    }
                  }}
                  className={`cursor-pointer border-t transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${selectedSolution === s.solution_key ? "bg-primary/5" : "hover:bg-accent/40"}`}
                >
                  <td className="p-4 font-medium">
                    <span className="flex items-center gap-2">
                      <span
                        className={`flex size-4 items-center justify-center rounded-full border ${selectedSolution === s.solution_key ? "border-primary bg-primary text-primary-foreground" : ""}`}
                      >
                        {selectedSolution === s.solution_key && (
                          <Check className="size-3" />
                        )}
                      </span>
                      {tr(s.solution_key)}
                    </span>
                  </td>
                  {[
                    s.rack_count,
                    s.device_count,
                    s.unplaced_count,
                    s.connection_count,
                    s.sku_count,
                    s.procurement_length_m != null
                      ? `${s.procurement_length_m.toFixed(1)} m`
                      : tr("unknown"),
                  ].map((v, i) => (
                    <td key={i} className="p-4 tabular-nums">
                      {v}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
      <details className="rounded-xl border bg-card p-5">
        <summary className="cursor-pointer text-sm font-semibold">
          {tr("modelArchitecture")} · {generation.matched_groups?.length || 0}
        </summary>
        <div className="mt-4 space-y-4">
          {generation.proposal && (
            <p className="max-w-4xl text-sm leading-6 text-muted-foreground">
              {generation.proposal.rationale}
            </p>
          )}
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="text-xs text-muted-foreground">
                <tr>
                  {["group", "model", "quantity", "role", "status"].map((k) => (
                    <th key={k} className="p-2 font-medium">
                      {tr(k)}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {generation.matched_groups?.map((g) => (
                  <tr key={g.group_key} className="border-t">
                    <td className="p-2 font-medium">{g.group_key}</td>
                    <td className="p-2">{g.model_description}</td>
                    <td className="p-2">{g.quantity}</td>
                    <td className="p-2">{g.role || "—"}</td>
                    <td className="p-2">
                      <Badge variant="outline">
                        {tr(g.model_revision_id ? "matched" : "missingModel")}
                      </Badge>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </details>
      <div className="grid gap-5 xl:grid-cols-[1fr_320px]">
        <section className="min-w-0 overflow-hidden rounded-xl border bg-card">
          <div className="flex flex-wrap gap-2 border-b p-3">
            {["placement", "demand", "connection", "bom", "resource"].map(
              (k, i) => (
                <Button
                  key={k}
                  variant={kind === k ? "secondary" : "ghost"}
                  size="sm"
                  onClick={() => setKind(k)}
                >
                  {tr(
                    [
                      "placements",
                      "devices",
                      "connections",
                      "bom",
                      "resources",
                    ][i],
                  )}
                </Button>
              ),
            )}
          </div>
          <ErrorNotice error={rows.error || cableChoiceError} />
          <div className="max-h-[480px] overflow-auto">
            <table className="w-full min-w-[1040px] text-left text-sm">
              <thead className="sticky top-0 bg-muted">
                <tr>
                  {table.getHeaderGroups()[0]?.headers.map((h) => (
                    <th
                      key={h.id}
                      className="whitespace-nowrap px-4 py-3 font-medium"
                    >
                      <button onClick={h.column.getToggleSortingHandler()}>
                        {flexRender(h.column.columnDef.header, h.getContext())}
                      </button>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {table.getRowModel().rows.map((r) => (
                  <tr
                    key={r.original.record_key}
                    className="border-t hover:bg-accent/30"
                  >
                    {r.getVisibleCells().map((c) => (
                      <td key={c.id} className="px-4 py-3">
                        {flexRender(c.column.columnDef.cell, c.getContext()) ??
                          "—"}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {rows.isPending && <Skeleton className="m-5 h-40" />}
          {rows.hasNextPage && (
            <Button
              className="m-3"
              variant="outline"
              disabled={rows.isFetchingNextPage}
              onClick={() => void rows.fetchNextPage()}
            >
              {tr("loadMore")}
            </Button>
          )}
        </section>
        <aside className="space-y-4">
          <section className="rounded-xl border bg-card p-4">
            <h3 className="mb-3 text-sm font-semibold">
              {tr("racks")} · {solution.racks.length}
            </h3>
            <div className="max-h-64 space-y-3 overflow-auto">
              {solution.racks.map((r) => (
                <div key={r.rack_key} className="border-b pb-2 text-xs">
                  <div className="flex justify-between">
                    <b>{r.rack_key}</b>
                    <span>
                      {r.device_count} · {r.used_u} U
                    </span>
                  </div>
                  <p className="mt-1 text-muted-foreground">
                    {r.planning_power_w != null
                      ? `${(r.planning_power_w / 1000).toFixed(1)} kW · ${tr(r.power_basis)}`
                      : tr("unknown")}
                  </p>
                  {Object.entries(r.feed_loads).map(([k, v]) => (
                    <p key={k} className="mt-1 text-muted-foreground">
                      {k} · {(v / 1000).toFixed(1)} kW
                    </p>
                  ))}
                </div>
              ))}
            </div>
          </section>
          <section className="rounded-xl border bg-card p-4">
            <h3 className="mb-3 text-sm font-semibold">
              {tr("issues")} · {solution.issues.length}
            </h3>
            <div className="max-h-72 space-y-3 overflow-auto">
              {solution.issues.map((i, n) => (
                <details key={n} className="text-xs">
                  <summary className="cursor-pointer text-foreground">
                    {t("interactive.issueTitle." + i.code, {
                      defaultValue: i.subject || i.code,
                    })}{" "}
                    · {i.count}
                  </summary>
                  <p className="mt-2 leading-5 text-muted-foreground">
                    {i.message}
                  </p>
                </details>
              ))}
            </div>
          </section>
        </aside>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border bg-card p-4">
        <p className="text-xs text-muted-foreground">{tr("noFake")}</p>
        <div className="flex items-center gap-3">
          <Button variant="outline" asChild>
            <a
              href={`/api/v1/kickoff/interactive/plans/${planId}/generations/${generation.generation_id}/export?solution=${encodeURIComponent(selectedSolution)}`}
              onClick={async (e) => {
                e.preventDefault();
                const response = await fetch(e.currentTarget.href, {
                  headers: {
                    ...planningHeaders(),
                  },
                });
                if (!response.ok) throw Error("Export failed");
                const url = URL.createObjectURL(await response.blob());
                const a = document.createElement("a");
                a.href = url;
                a.download = "engineering-plan.xlsx";
                a.click();
                URL.revokeObjectURL(url);
              }}
            >
              <Download className="size-4" />
              {tr("export")}
            </a>
          </Button>
          {generation.staging_state ? (
            <Badge variant="secondary">
              {tr(
                generation.staging_state === "succeeded" ? "staged" : "staging",
              )}{" "}
              · {generation.staged_count}
            </Badge>
          ) : (
            <Button onClick={onStage} disabled={!canStage || staging}>
              {staging && <Loader2 className="size-4 animate-spin" />}
              {tr("select")}
            </Button>
          )}
        </div>
      </div>
      {generation.stage_error && (
        <p className="text-sm text-destructive">{generation.stage_error}</p>
      )}
      {job.data && (
        <section className="rounded-xl border bg-card p-5">
          <ReviewTasks
            importId={stagingImport}
            queryKey={["interactive", "commit-job", stagingImport]}
            job={job.data}
          />
          <Button variant="link" asChild>
            <Link to="/kickoff/scenarios/topology">
              {tr("reviewCommit")}
              <ArrowRight className="size-4" />
            </Link>
          </Button>
        </section>
      )}
    </div>
  );
}
export function PlanningHistory() {
  const scope = useEngineering();
  const { t } = useTranslation();
  const tr = (k: string) => t("interactive." + k);
  const [plan, setPlan] = useState("");
  const plans = useInfiniteQuery({
    queryKey: ["interactive", scope.data?.project_id, "history-plans"],
    enabled: !!scope.data?.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/interactive/plans", {
          params: {
            header: planningHeaders(),
            query: { cursor: pageParam, limit: 50 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const items = plans.data?.pages.flatMap((p) => p.items) || [];
  const id = plan || items[0]?.plan_id || "";
  const runs = useInfiniteQuery({
    queryKey: ["interactive", scope.data?.project_id, id, "history"],
    enabled: !!id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/interactive/plans/{planId}/generations", {
          params: {
            header: planningHeaders(),
            path: { planId: id },
            query: { cursor: pageParam, limit: 50 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
    refetchInterval: 3000,
  });
  return (
    <section className="rounded-xl border bg-card p-5">
      <Choice
        label={tr("drafts")}
        value={id}
        options={items.map((p) => [p.plan_id, p.input.display_name])}
        onChange={setPlan}
      />
      <ErrorNotice error={plans.error || runs.error} />
      {runs.data?.pages
        .flatMap((p) => p.items)
        .map((r) => (
          <details key={r.generation_id} className="mt-4 rounded-lg border p-4">
            <summary className="flex cursor-pointer justify-between gap-4 text-sm">
              <span>
                {new Date(r.created_at).toLocaleString()} · v{r.input_version}
              </span>
              <Badge variant="outline">
                {r.state} · {tr(r.stage === "review" ? "reviewStage" : r.stage)}
              </Badge>
            </summary>
            <div className="mt-4 space-y-3 text-xs text-muted-foreground">
              {r.error && <p className="text-destructive">{r.error}</p>}
              {r.stage_error && (
                <p className="text-destructive">{r.stage_error}</p>
              )}
              <div className="flex flex-wrap gap-4">
                {Object.entries(r.metrics).map(([k, v]) => (
                  <span key={k}>
                    {k}: {Number(v).toFixed(1)}
                  </span>
                ))}
              </div>
              <p>
                {tr("staging")}: {r.staged_count}
              </p>
              <Button variant="link" size="sm" asChild>
                <Link
                  to={`/kickoff/interactive?plan=${id}&generation=${r.generation_id}`}
                >
                  {tr("result")}
                </Link>
              </Button>
            </div>
          </details>
        ))}
      {runs.hasNextPage && (
        <Button
          variant="outline"
          className="mt-4"
          onClick={() => void runs.fetchNextPage()}
        >
          {tr("loadMore")}
        </Button>
      )}
    </section>
  );
}
