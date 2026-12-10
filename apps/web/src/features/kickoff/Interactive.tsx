import { computeReferences, networkDemand } from "./network-demand";
import {
  computeSummary,
} from "./compute-platform";
import "./interactive-i18n";
import { newPlanningID, planningHeaders } from "./interactive-api";
import { useState, useEffect, useMemo, useRef } from "react";
import { useTranslation } from "react-i18next";
import {
  useMutation,
  useQuery,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useParams, useSearchParams } from "@/routing";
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
  Layers3,
} from "lucide-react";
import { KickoffLayout } from "./Layout";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { PlanningReview } from "./PlanningReview";
import { withoutDraftAccessGrouping } from "./network-demand";
import { syncRoomPowerMembership } from "./RoomPowerSettings";
import { siteInputAnchor } from "./SitePlanningInputs";
import {
  inputAnchors,
  type PlanningInputFocus,
} from "./planning-review-findings";
import { InteractiveScenarioWorkspace } from "./InteractiveScenarios";
import { PlanningHistory } from "./PlanningHistory";
import { PreparationTaskHistory } from "./PreparationTasks";
import { RoomDrawingTasks } from "./RoomDrawingTasks";
import { DeviceBOMTasks } from "./DeviceBOM";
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
  "Idempotency-Key": newPlanningID(),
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
  const savedPlanToOpen = useRef<string | null>(null);
  const [focusVisit, setFocusVisit] = useState(0);
  const [draft, setDraft] = useState<PlanningInput | null>(null);
  const [roomLayoutPending, setRoomLayoutPending] = useState(false);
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
  const savedInput = useMemo(() => {
    const current = selected?.input;
    return current && withoutDraftAccessGrouping(syncRoomPowerMembership(current, current));
  }, [selected?.input]);
  const input = useMemo(() => {
    const current = draft || savedInput || initialPlanningInput();
    return {
      ...current,
      policy: { ...initialPlanningInput().policy!, ...current.policy },
    };
  }, [draft, savedInput]);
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
  const computeModelRevisions = [
    ...new Set(
      networkDemand(input.device_groups).compute.flatMap((group) =>
        group.model_revision_id ? [group.model_revision_id] : [],
      ),
    ),
  ].sort();
  const catalog = useQuery({
    queryKey: [...rootKey, "patterns", computeModelRevisions],
    enabled: !!scope.data?.project_id,
    staleTime: 300_000,
    queryFn: async ({ signal }) => {
      const read = async (ids: string[]) =>
        unwrap(
          await api.GET("/kickoff/interactive/patterns", {
            signal,
            params: {
              header: planningHeaders(),
              query: { model_revision_id: ids.length ? ids : undefined },
            },
          }),
        );
      const catalog = await read(computeModelRevisions.slice(0, 200));
      const models = [...(catalog.model_capabilities ?? [])];
      for (
        let offset = 200;
        offset < computeModelRevisions.length;
        offset += 200
      ) {
        const page = await read(
          computeModelRevisions.slice(offset, offset + 200),
        );
        models.push(...(page.model_capabilities ?? []));
      }
      return { ...catalog, model_capabilities: models };
    },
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
  const inputFocus = params.get("input_focus") as PlanningInputFocus | null;
  const inputSubject = params.get("input_subject") || undefined;
  const focusAnchor =
    inputFocus === "site" && inputSubject
      ? inputSubject.startsWith("network_requirements:")
        ? inputAnchors.network
        : ["facility_groups", "paths"].includes(inputSubject)
          ? inputAnchors.room
          : siteInputAnchor(inputSubject)
      : inputFocus && Object.hasOwn(inputAnchors, inputFocus)
        ? inputAnchors[inputFocus]
        : undefined;
  const groupTarget = input.device_groups.some(
    (g) => g.group_key === inputSubject,
  );
  useEffect(() => {
    if (step !== "input" || !focusAnchor || plan.isPending) return;
    const section = document.getElementById(focusAnchor);
    const rowId =
      inputFocus === "rack"
        ? "interactive-rack-"
        : inputFocus === "devices" ||
            inputFocus === "model" ||
            inputFocus === "placement"
          ? "interactive-group-"
          : undefined;
    const row =
      inputSubject && rowId
        ? document.getElementById(rowId + inputSubject)
        : null;
    (row || section)?.scrollIntoView({ block: "start" });
    if (
      !(
        groupTarget &&
        (inputFocus === "model" || inputFocus === "placement")
      ) &&
      !(inputFocus === "rack" && row)
    )
      (row || section)?.focus({ preventScroll: true });
  }, [
    step,
    focusAnchor,
    inputFocus,
    inputSubject,
    groupTarget,
    plan.isPending,
    focusVisit,
  ]);
  const exactReferences = computeReferences(
    input.device_groups,
    catalog.data?.references ?? [],
    catalog.data?.model_capabilities ?? [],
    input.compute_pattern,
  );
  const currentReference =
    reference ||
    (exactReferences.length === 1
      ? exactReferences[0].reference.reference_id
      : "") ||
    catalog.data?.references.find(
      (r) =>
        input.equipment_profiles.some((p) => r.platforms.includes(p)) &&
        (!input.compute_pattern ||
          r.pattern_ids.includes(input.compute_pattern)) &&
        (input.network_technology !== "infiniband" ||
          r.pattern_ids.includes("ib-rail-leaf-spine")),
    )?.reference_id ||
    "";
  const ref = catalog.data?.references.find(
    (r) => r.reference_id === currentReference,
  );
  const availablePatterns = (ref?.pattern_ids || []).filter(
    (key) =>
      !input.compute_pattern ||
      key === input.compute_pattern ||
      catalog.data?.patterns.some(
        (pattern) =>
          pattern.pattern_id === key && pattern.network_plane !== "compute",
      ),
  );
  const dedicatedStorage =
    input.site_constraints?.storage_groups?.some(
      (group) => group.mode === "dedicated",
    ) ||
    (input.include_storage &&
      input.device_groups.some(
        (device) =>
          !input.site_constraints?.storage_groups?.some(
            (group) => group.network_group === (device.network_group ?? ""),
          ),
      ));
  const currentPatterns = patterns.length
    ? patterns
    : availablePatterns.filter(
        (p) =>
          (input.compute_pattern
            ? p === input.compute_pattern
            : p.startsWith(
                input.network_technology === "infiniband" ? "ib-" : "roce-",
              )) ||
          (input.include_oob && p === "oob-fanout") ||
          (dedicatedStorage && p === "storage-fanout"),
      );
  const demandCheck = useMutation({
    mutationFn: async (submittedInput: PlanningInput) =>
      unwrap(
        await api.POST("/kickoff/interactive/device-demand/check", {
          params: {
            header: { ...planningHeaders(), "Accept-Language": i18n.language },
            query: !fresh && id ? { plan_id: id } : undefined,
          },
          body: submittedInput,
        }),
      ),
    onSettled: () => {
      requestAnimationFrame(() => {
        const result = document.getElementById(
          "interactive-device-demand-check",
        );
        result?.focus({ preventScroll: true });
        result?.scrollIntoView({ block: "nearest" });
      });
    },
  });
  const reviewedInput = useRef<{ plan: string; version: number } | null>(null);
  const demandChecked =
    demandCheck.isSuccess && demandCheck.variables === input;
  const canWrite = !!scope.data?.permissions.includes("kickoff.import.create");
  const canAdvanceInput =
    canWrite &&
    !busy(run.data) &&
    !demandCheck.isPending &&
    !roomLayoutPending &&
    input.resources.length > 0 &&
    input.resources.every(
      (r) => r.available_power_w != null && r.available_power_w > 0,
    ) &&
    input.device_groups.length > 0 &&
    !!input.display_name &&
    input.device_groups.every(
      (g) =>
        !g.fixed_u_positions ||
        (g.fixed_u_positions.every((u) => u >= 1 && Number.isInteger(u * 2)) &&
          new Set(g.fixed_u_positions).size === g.quantity),
    );
  const openGeneration = (planId: string, version: number, proposalRevision: number, hasProposal: boolean) => {
    reviewedInput.current = { plan: planId, version };
    action({
      plan: planId,
      generation: undefined,
      solution: undefined,
      step: "generate",
      input_focus: undefined,
      input_subject: undefined,
    });
    generate.mutate({ planId, version, proposalRevision, mode: hasProposal ? "existing" : "ai" });
  };
  const save = useMutation({
    mutationFn: async (selection?: { input: PlanningInput }) => {
      const submittedInput = selection?.input ?? input;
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
    onSuccess: (data, selection) => {
      savedPlanToOpen.current = data.plan_id;
      if (selection) action({ plan: data.plan_id, step: "input" });
      else openGeneration(data.plan_id, data.input_version ?? 1, data.proposal_revision ?? 0, !!data.proposal);
      cache.setQueryData([...rootKey, "plan", data.plan_id], data);
      setDraft(null);
      setFresh(false);
      setReference("");
      setPatterns([]);
      void cache.invalidateQueries({ queryKey: [...rootKey, "plans"] });
    },
  });
  const selectedComputeGroups = new Set(input.site_constraints?.network_requirements
    ?.filter(r => r.plane === "compute" && r.compute_architecture_id).map(r => r.network_group));
  const unconfirmedNetwork = networkDemand(input.device_groups).compute
    .find(device => device.quantity > 0 && !selectedComputeGroups.has(device.network_group ?? ""));
  const advanceInput = () => {
    if (unconfirmedNetwork) {
      action({ step: "input", input_focus: "site", input_subject: `network_requirements:compute:${unconfirmedNetwork.network_group ?? ""}` });
      document.getElementById("interactive-network")?.scrollIntoView({ block: "start" });
      return;
    }
    if (
      !canAdvanceInput ||
      save.isPending ||
      !(
        document.getElementById(
          "interactive-input-form",
        ) as HTMLFormElement | null
      )?.reportValidity()
    )
      return;
    if (!demandChecked) {
      demandCheck.mutate(input);
      return;
    }
    if (
      id &&
      selected &&
      !draft &&
      savedInput === selected.input
    ) {
      openGeneration(id, selected.input_version ?? 1, selected.proposal_revision ?? 0, !!selected.proposal);
      return;
    }
    save.mutate();
  };
  const savedInputReviewed =
    reviewedInput.current?.plan === id &&
    reviewedInput.current?.version === selected?.input_version;
  const generate = useMutation({
    mutationFn: async (run?: { planId: string; version: number; proposalRevision: number; mode: "ai" | "existing" }) =>
      unwrap(
        await api.POST("/kickoff/interactive/plans/{planId}/generations", {
          headers: headers(),
          params: { header: planningHeaders(), path: { planId: run?.planId ?? id } },
          body: {
            expected_input_version: run?.version ?? selected?.input_version ?? 1,
            expected_proposal_revision: run?.proposalRevision ?? selected?.proposal_revision ?? 0,
            mode: run?.mode ?? (manual ? "manual" : selected?.proposal ? "existing" : "ai"),
            ...(!run && manual
              ? {
                  reference_id: currentReference,
                  reference_ids: [
                    ...new Set(
                      exactReferences.map(
                        ({ reference }) => reference.reference_id,
                      ),
                    ),
                  ].filter((id) => id !== currentReference),
                  pattern_ids: currentPatterns,
                }
              : {}),
          },
        }),
      ),
    onSuccess: (data) => {
      cache.setQueryData([...rootKey, "run", data.plan_id, data.generation_id], data);
      action({
        plan: data.plan_id,
        generation: data.generation_id,
        step: "generate",
        solution: undefined,
      });
      void cache.invalidateQueries({ queryKey: [...rootKey, "plan", data.plan_id] });
    },
  });
  const choices = run.data?.solutions ?? [];
  const requested = choices.find(s => s.solution_key === params.get("solution"));
  const selectedSolution = requested?.solution_key || run.data?.staged_solution || choices[0]?.solution_key || "";
  const stage = useMutation({
    mutationFn: async (additionalSpares: Record<string, number>) =>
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
              solution_key: selectedSolution,
              expected_input_version: selected?.input_version || 1,
              confirm_commit: true,
              additional_spares: additionalSpares,
            },
          },
        ),
      ),
    onSuccess: (data) =>
      cache.setQueryData([...rootKey, "run", id, generation], data),
  });
  const canReview = !!scope.data?.permissions.includes(
    "kickoff.review.approve",
  );
  const openPlan = (plan: string) => {
    setRoomLayoutPending(false);
    setDraft(null);
    setFresh(false);
    action({
      plan,
      generation: undefined,
      step: undefined,
      input_focus: undefined,
      input_subject: undefined,
      solution: undefined,
    });
  };
  const availablePlans = plans.data?.pages.flatMap((p) => p.items) || [];
  const latestPlanId = plans.data?.pages[0]?.items[0]?.plan_id;
  useEffect(() => {
    if (id && id === savedPlanToOpen.current) savedPlanToOpen.current = null;
    // 保存发起的跳转尚未渲染时，草稿列表刷新不能覆盖下一步。
    if (
      id ||
      fresh ||
      save.isPending ||
      savedPlanToOpen.current ||
      !latestPlanId
    )
      return;
    const next = new URLSearchParams(params);
    next.set("plan", latestPlanId);
    setParams(next, { replace: true });
  }, [id, fresh, save.isPending, latestPlanId, params, setParams]);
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
                setRoomLayoutPending(false);
                setDraft(initialPlanningInput());
                setFresh(true);
                action({
                  plan: undefined,
                  generation: undefined,
                  step: "input",
                  input_focus: undefined,
                  input_subject: undefined,
                  panel: undefined,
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
        </div>
      </div>
      <div className="flex items-center gap-2 rounded-xl border bg-card px-4 py-3">
        {["input", "generate", "review", "scenarios"].map((s, n) => (
          <div key={s} className="flex min-w-0 flex-1 items-center gap-2">
            <button
              onClick={() => {
                if (s === "generate" && step === "input" && canWrite) {
                  advanceInput();
                  return;
                }
                action({
                  step: s,
                  panel: undefined,
                  input_focus: undefined,
                  input_subject: undefined,
                });
              }}
              disabled={
                roomLayoutPending ||
                (s !== "input" && !id) ||
                (s === "generate" &&
                  step === "input" &&
                  canWrite &&
                  (!canAdvanceInput || save.isPending)) ||
                (s === "review" && !run.data)
              }
              className={`flex items-center gap-2 rounded-md px-3 py-1.5 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40 ${step === s ? "bg-primary/10 font-medium text-primary" : "text-muted-foreground hover:bg-accent"}`}
            >
              <span
                className={`flex size-6 items-center justify-center rounded-full border text-xs ${step === s ? "border-primary/40" : ""}`}
              >
                {n + 1}
              </span>
              {tr(s)}
            </button>
            {n < 3 && (
              <ChevronRight className="ml-auto size-4 text-muted-foreground" />
            )}
          </div>
        ))}
        <Button
          variant={params.get("panel") === "tasks" ? "secondary" : "ghost"}
          size="sm"
          className="ml-auto shrink-0"
          aria-pressed={params.get("panel") === "tasks"}
          disabled={roomLayoutPending}
          onClick={() =>
            action({
              panel: params.get("panel") === "tasks" ? undefined : "tasks",
            })
          }
        >
          {tr("history")}
        </Button>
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
      {params.get("panel") === "tasks" ? (
        <section className="space-y-4" id="interactive-content">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="font-semibold">
                {i18n.language.startsWith("zh")
                  ? "工程开局任务记录"
                  : "Engineering task history"}
              </h2>
              <p className="mt-1 text-xs text-muted-foreground">
                {i18n.language.startsWith("zh")
                  ? "查看施工图与客户 BOM 识别、规划生成、方案入库和场景准备。"
                  : "Track drawing and BOM recognition, generation, commit and scenario preparation."}
              </p>
            </div>
            <Button
              variant="outline"
              size="sm"
              onClick={() => action({ panel: undefined, task_kind: undefined })}
            >
              {i18n.language.startsWith("zh")
                ? "返回当前步骤"
                : "Back to current step"}
            </Button>
          </div>
          <div className="flex gap-2">
            <Button
              size="sm"
              variant={!params.get("task_kind") ? "secondary" : "ghost"}
              onClick={() => action({ task_kind: undefined })}
            >
              {i18n.language.startsWith("zh")
                ? "规划生成与入库"
                : "Generation & commit"}
            </Button>
            <Button
              size="sm"
              variant={
                params.get("task_kind") === "drawings" ? "secondary" : "ghost"
              }
              onClick={() => action({ task_kind: "drawings" })}
            >
              {t("roomDrawing.import")}
            </Button>
            <Button
              size="sm"
              variant={params.get("task_kind") === "bom" ? "secondary" : "ghost"}
              onClick={() => action({ task_kind: "bom" })}
            >
              {i18n.language.startsWith("zh") ? "客户 BOM 识别" : "Customer BOM recognition"}
            </Button>
            <Button
              size="sm"
              variant={
                params.get("task_kind") === "preparation"
                  ? "secondary"
                  : "ghost"
              }
              onClick={() => action({ task_kind: "preparation" })}
            >
              {i18n.language.startsWith("zh")
                ? "场景准备"
                : "Scenario preparation"}
            </Button>
          </div>
          {params.get("task_kind") === "preparation" ? (
            <PreparationTaskHistory
              topologyPath={`/kickoff/interactive?plan=${id}&generation=${generation}&step=scenarios&scenario=topology`}
            />
          ) : params.get("task_kind") === "drawings" ? (
            <RoomDrawingTasks
              onOpen={(drawing) =>
                action({
                  panel: undefined,
                  task_kind: undefined,
                  step: "input",
                  room_drawing: drawing,
                  input_focus: undefined,
                  input_subject: undefined,
                })
              }
            />
          ) : params.get("task_kind") === "bom" ? (
            <DeviceBOMTasks
              w={(zh, en) => i18n.language.startsWith("zh") ? zh : en}
              onOpen={(task) => {
                action({
                  panel: undefined,
                  task_kind: undefined,
                  step: "input",
                  device_input: "bom",
                  bom_category: task.category,
                  bom: task.bom_id,
                  input_focus: undefined,
                  input_subject: undefined,
                });
                requestAnimationFrame(() =>
                  document.getElementById("interactive-device-demand")?.scrollIntoView(),
                );
              }}
            />
          ) : (
            <PlanningHistory embedded />
          )}
        </section>
      ) : id && plan.isPending ? (
        <Skeleton className="h-96 rounded-xl" />
      ) : step === "input" ? (
        <>
          <PlanningInputs
            key={`${fresh ? "new" : id}:${selected?.input_version || 0}:${inputFocus || ""}:${inputSubject || ""}:${focusVisit}`}
            focus={
              focusAnchor && inputFocus
                ? { focus: inputFocus, subject: inputSubject }
                : undefined
            }
            value={input}
            references={catalog.data?.references}
            platformModels={catalog.data?.platform_model_ids}
            computeModels={catalog.data?.model_capabilities}
            effectiveSolution={
              !draft && run.data?.input_version === selected?.input_version
                ? run.data?.solutions.find(s => s.solution_key === selectedSolution)
                : undefined
            }
            onReviewFocus={({ focus, subject }) => {
              if (focus === inputFocus && subject === inputSubject) {
                setFocusVisit((visit) => visit + 1);
              } else {
                action({ input_focus: focus, input_subject: subject });
              }
            }}
            demandCheck={demandCheck}
            onChange={setDraft}
            onConfirmDesign={(next) => save.mutate({ input: next })}
            roomLayoutPending={roomLayoutPending}
            setRoomLayoutPending={setRoomLayoutPending}
            disabled={!canWrite || busy(run.data) || save.isPending}
          />
          <div className="flex flex-wrap items-center justify-end gap-3 border-t pt-5">
            {roomLayoutPending && (
              <a
                href="#interactive-room-resources"
                className="text-sm font-medium text-primary hover:underline"
              >
                {t("roomLayout.outOfSync")}
              </a>
            )}
            {input.resources.some(
              (r) => !r.available_power_w || r.available_power_w <= 0,
            ) && (
              <p className="text-sm text-destructive">
                {i18n.language.startsWith("zh")
                  ? "请在机房资源的电力信息中填写各柜可用功率上限。"
                  : "Enter each rack's available power limit under room power information."}
              </p>
            )}

            {unconfirmedNetwork && <p className="text-sm text-muted-foreground">
              {i18n.language.startsWith("zh") ? "请先选择本期计算网方案。" : "Choose the compute network design first."}
            </p>}
            {demandChecked && (
              <a
                href="#interactive-device-demand-check"
                className="text-sm font-medium text-primary hover:underline"
              >
                {i18n.language.startsWith("zh")
                  ? "查看设备需求核查"
                  : "View device demand review"}
              </a>
            )}
            <Button
              disabled={!canAdvanceInput || save.isPending}
              onClick={advanceInput}
            >
              {(save.isPending || demandCheck.isPending) && (
                <Loader2 className="size-4 animate-spin" />
              )}
              {demandChecked
                ? i18n.language.startsWith("zh")
                  ? "确认并进入规划生成"
                  : "Confirm and open plan generation"
                : i18n.language.startsWith("zh")
                  ? "核查并继续"
                  : "Review and continue"}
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
                      {n === index && run.data?.stage.includes("/") && !run.data.stage.endsWith("/balanced") && (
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
                  {tr(selected?.proposal ? "reuseProposal" : "ai")}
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
                {tr(
                  selected?.proposal ? "reuseProposalHelp" : "manualFallback",
                )}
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
                      {availablePatterns.map((id) => (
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
                  demandCheck.isPending ||
                  !!draft ||
                  (manual &&
                    input.equipment_profiles.length > 0 &&
                    (!currentReference || !currentPatterns.length))
                }
                onClick={() => {
                  if (!savedInputReviewed) {
                    action({
                      step: "input",
                      input_focus: undefined,
                      input_subject: undefined,
                    });
                    demandCheck.mutate(input);
                    return;
                  }
                  generate.mutate(undefined);
                }}
              >
                {busy(run.data) || generate.isPending ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Sparkles className="size-4" />
                )}
                {tr(!manual && selected?.proposal ? "rerun" : "run")}
              </Button>
            </div>
          </div>
        </section>
      ) : step === "scenarios" ? (
        <InteractiveScenarioWorkspace
          planningGeneration={generation}
          groups={run.data?.solutions.find(s => s.solution_key === run.data?.staged_solution)?.effective_device_groups ?? run.data?.matched_groups}
          solution={run.data?.solutions.find(s => s.solution_key === run.data?.staged_solution)}
          planningImportId={run.data?.staging_import_id ?? undefined}
        />
      ) : run.data ? (
        <PlanningReview
          key={run.data.generation_id + selectedSolution}
          planId={id}
          generation={run.data}
          selectedSolution={selectedSolution}
          choices={choices}
          savedInput={
            selected?.input_version === run.data.input_version
              ? selected.input
              : undefined
          }
          onAdjust={(target) =>
            action({
              step: "input",
              input_focus: target?.focus,
              input_subject: target?.subject,
              ...(target?.focus === "cabling" && { device_input: "bom", bom_category: "materials", bom: undefined }),
            })
          }
          onStage={(extras) => stage.mutate(extras)}
          canStage={
            canReview &&
            !busy(run.data) &&
            !!scope.data?.permissions.includes("cmdb.assets.update") &&
            selected?.input_version === run.data.input_version
          }
          staging={stage.isPending}
          currentInputVersion={selected?.input_version}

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
                {computeSummary(p.input, i18n.language.startsWith("zh"))}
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
