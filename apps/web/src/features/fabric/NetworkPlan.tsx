import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowRight,
  ArrowUpRight,
  Check,
  ChevronRight,
  Ellipsis,
  Layers3,
  Loader2,
} from "lucide-react";
import { api, APIError, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams } from "@/routing";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@keel/ui/components/dropdown-menu";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { useFabricBackgroundTask } from "./background";
import { fabricDestination } from "./navigation";
import { PlanResult } from "./PlanResult";
import { PlanReview } from "./PlanReview";
import { planDomainNames, type W } from "./planPresentation";
import "./plan-i18n";

type S = components["schemas"];
type Candidate = S["FabricPlanCandidate"];
type Scope = S["FabricPlanScope"];
type Workspace = S["FabricWorkspace"];
type Plan = S["FabricPlan"];
type Write = S["FabricPlanWrite"];
type SavedScope = NonNullable<Plan["scope_plans"]>[number];
type Domain = S["FabricGeneratePlan"]["domains"][number];

const allDomains = Object.keys(planDomainNames) as Domain[];

function sameScope(a: string[], b: string[]) {
  if (a.length !== b.length) return false;
  const ids = new Set(b);
  return a.every((id) => ids.has(id));
}

function sameIntent(a: Write, b: Plan) {
  const fields = (p: Write | Plan) => [
    p.planes,
    p.devices,
    p.groups ?? [],
    p.port_intents ?? [],
  ];
  return JSON.stringify(fields(a)) === JSON.stringify(fields(b));
}

function assignmentForProfile(
  decision: S["FabricPlanDecision"],
  profile: S["FabricConfigProfile"],
): S["FabricPlanAssignment"] {
  return {
    decision_key: decision.decision_key,
    profile_id: profile.profile_id,
    profile_revision: profile.revision,
    profile_name: profile.name,
    domain: decision.domain,
    asset_ids: decision.asset_ids,
    inherit_profile_parameters:
      decision.domain === "baseline" || decision.domain === "routing"
        ? false
        : undefined,
    hostname_from_device_name:
      decision.domain === "baseline" ? true : undefined,
    port_selection_source:
      decision.domain === "port" && profile.port_defaults
        ? "confirmed_connections"
        : undefined,
  };
}

function commandDestination(params: URLSearchParams, scopeKey?: string) {
  const next = new URLSearchParams(params);
  for (const key of [
    "plan_profile",
    "plan_group",
    "plan_domain",
    "plan_check",
    "plan_scope",
    "profile_revision",
    "changeset",
    "config_asset",
    "configuration_task",
  ])
    next.delete(key);
  if (scopeKey) next.set("plan_scope", scopeKey);
  next.set("configuration_view", "generate");
  return fabricDestination("configuration", next);
}

function scopeDestination(params: URLSearchParams, scopeKey: string) {
  const next = new URLSearchParams(params);
  for (const key of ["plan_group", "plan_domain", "plan_check"])
    next.delete(key);
  next.set("plan_scope", scopeKey);
  return fabricDestination("plan", next);
}

export function NetworkPlan({
  workspace,
  selected,
  plan,
  queryKey,
}: {
  workspace: Workspace;
  selected: string[];
  plan?: Plan;
  queryKey: unknown[];
}) {
  const { t, i18n } = useTranslation("translation", {
    keyPrefix: "fabricPlan",
  });
  const w: W = (z, e) => (i18n.language.startsWith("en") ? e : z);
  const [params] = useSearchParams();
  const cache = useQueryClient();
  const scopeKey = params.get("plan_scope");
  const revision = plan?.revision || 0;
  const selectedIds = [...new Set(selected)].sort();
  const read = useQuery({
    queryKey: [
      ...queryKey,
      "plan-scopes",
      workspace.revision,
      revision,
      selectedIds,
    ],
    queryFn: ({ signal }) =>
      api
        .POST("/fabric/plan/scopes", {
          signal,
          body: {
            workspace_revision: workspace.revision,
            expected_plan_revision: revision,
            target_asset_ids: selectedIds.length ? selectedIds : undefined,
          },
        })
        .then(unwrap),
    retry: false,
    staleTime: Infinity,
  });
  const scopes = read.data?.scopes || [];
  const confirmed = plan?.scope_plans || [];
  const savedByKey = new Map(
    confirmed.map((entry) => [entry.scope_key, entry]),
  );
  const activeScope = scopes.find((s) => s.scope_key === scopeKey);
  const savedScope = scopeKey ? savedByKey.get(scopeKey) : undefined;
  const archived = confirmed.filter(
    (entry) => !scopes.some((scope) => scope.scope_key === entry.scope_key),
  );
  const legacy =
    plan?.implementation && !confirmed.length ? plan.implementation : undefined;
  const showLegacy = scopeKey === "legacy" && !!legacy && !savedScope;
  const fixedRevision =
    read.data?.cmdb_revision_id || workspace.cmdb_revision_id;
  const label = (scope: Scope) =>
    [t(scope.purpose), scope.plane_name]
      .filter((part, index, list) => !!part && list.indexOf(part) === index)
      .join(" · ");

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className="hidden size-9 shrink-0 place-items-center rounded-lg bg-primary/10 text-primary sm:grid">
            <Layers3 className="size-4" aria-hidden="true" />
          </span>
          <div>
            <h2 className="text-base font-semibold">{t("title")}</h2>
            <div
              className="text-xs text-muted-foreground"
              title={fixedRevision}
            >
              {t("input")} <code>{fixedRevision.slice(0, 8)}</code>
            </div>
          </div>
        </div>
        <Button variant="outline" size="sm" asChild>
          <Link to={fabricDestination("devices", new URLSearchParams())}>
            {t("selectDevices")}
          </Link>
        </Button>
      </div>

      {read.isPending ? (
        <Skeleton className="h-48" />
      ) : read.error ? (
        <ErrorNotice
          error={read.error}
          retry={() => {
            if (read.error instanceof APIError && read.error.status === 409) {
              void cache.invalidateQueries({ queryKey });
            } else void read.refetch();
          }}
        />
      ) : (
        <div className="grid items-start gap-4 md:grid-cols-[13rem_minmax(0,1fr)] 2xl:grid-cols-[15rem_minmax(0,1fr)]">
          <nav
            aria-label={t("networkScopes")}
            className="overflow-hidden rounded-xl border bg-card"
          >
            <h3 className="border-b px-3.5 py-3 text-sm font-semibold">
              {t("networkScopes")}
            </h3>
            {scopes.map((scope) => {
              const saved = savedByKey.get(scope.scope_key);
              const pinned =
                saved &&
                plan?.workspace_revision === workspace.revision &&
                saved.implementation.cmdb_revision_id === fixedRevision &&
                sameScope(
                  scope.asset_ids,
                  saved.implementation.target_asset_ids,
                );
              return (
                <ScopeLink
                  key={scope.scope_key}
                  to={scopeDestination(params, scope.scope_key)}
                  active={scopeKey === scope.scope_key}
                  title={t(scope.purpose)}
                  description={[
                    scope.plane_name !== t(scope.purpose)
                      ? scope.plane_name
                      : undefined,
                    t("devices", { count: scope.asset_ids.length }),
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                  status={
                    pinned
                      ? t("confirmed", { revision: saved.plan_revision })
                      : undefined
                  }
                />
              );
            })}
            {archived.map((entry) => (
              <ScopeLink
                key={entry.scope_key}
                to={scopeDestination(params, entry.scope_key)}
                active={scopeKey === entry.scope_key}
                title={entry.scope ? label(entry.scope) : t("legacyPlan")}
                description={t("confirmed", { revision: entry.plan_revision })}
              />
            ))}
            {legacy && (
              <ScopeLink
                to={scopeDestination(params, "legacy")}
                active={showLegacy}
                title={t("legacyPlan")}
                description={t("devices", {
                  count: legacy.target_asset_ids.length,
                })}
              />
            )}
            {!scopes.length && !archived.length && !legacy && (
              <p className="px-3.5 py-3 text-sm text-muted-foreground">
                {t("noScopes")}
              </p>
            )}
          </nav>
          {activeScope ? (
            <ScopedPlan
              key={activeScope.scope_key}
              scope={activeScope}
              workspace={workspace}
              queryKey={queryKey}
              plan={plan}
              confirmed={savedScope}
              title={label(activeScope)}
              w={w}
            />
          ) : savedScope || showLegacy ? (
            <SavedPlan
              key={scopeKey}
              workspace={workspace}
              plan={plan!}
              implementation={savedScope?.implementation || legacy!}
              scopeKey={savedScope?.scope_key}
              savedRevision={savedScope?.plan_revision || revision}
              title={
                savedScope?.scope ? label(savedScope.scope) : t("legacyPlan")
              }
              selectedIds={selectedIds}
              queryKey={queryKey}
              w={w}
            />
          ) : (
            <p className="rounded-xl border border-dashed px-5 py-5 text-sm text-muted-foreground">
              {scopeKey
                ? t("scopeUnavailable")
                : scopes.length
                  ? t("chooseNetworkScope")
                  : t("empty")}
            </p>
          )}
        </div>
      )}
    </div>
  );
}

function ScopeLink({
  active,
  title,
  description,
  status,
  to,
}: {
  active: boolean;
  title: string;
  description: string;
  status?: string;
  to: string;
}) {
  return (
    <Link
      to={to}
      aria-current={active ? "page" : undefined}
      className="flex items-center justify-between gap-2 border-b px-3.5 py-2.5 text-sm last:border-b-0 hover:bg-muted/40 focus-visible:outline-ring focus-visible:-outline-offset-2 aria-[current=page]:bg-primary/8 aria-[current=page]:text-primary"
    >
      <div className="min-w-0">
        <div className="font-medium break-words">{title}</div>
        <p className="mt-0.5 break-words text-xs text-muted-foreground tabular-nums">
          {description}
        </p>
      </div>
      {status ? (
        <Check className="size-4 shrink-0 text-success" aria-label={status} />
      ) : (
        <ChevronRight
          className="size-4 shrink-0 text-muted-foreground"
          aria-hidden="true"
        />
      )}
    </Link>
  );
}

function SavedPlan({
  workspace,
  plan,
  implementation,
  scopeKey,
  savedRevision,
  title,
  selectedIds,
  queryKey,
  w,
}: {
  workspace: Workspace;
  plan: Plan;
  implementation: S["FabricImplementationPlan"];
  scopeKey?: string;
  savedRevision: number;
  title: string;
  selectedIds: string[];
  queryKey: unknown[];
  w: W;
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const [params] = useSearchParams();
  const matchesInput =
    plan.workspace_revision === workspace.revision &&
    implementation.cmdb_revision_id === workspace.cmdb_revision_id;
  const matchesSelection =
    !selectedIds.length ||
    implementation.target_asset_ids.every((id) => selectedIds.includes(id));
  return (
    <div className="min-w-0 space-y-4">
      <section className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card px-4 py-3">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="text-sm font-semibold">{title}</h3>
          <Badge variant="outline">
            {t("confirmed", { revision: savedRevision })}
          </Badge>
        </div>
        {matchesInput && matchesSelection && (
          <Button size="sm" asChild>
            <Link to={commandDestination(params, scopeKey)}>
              {t("commands")}
              <ArrowRight className="size-4" aria-hidden="true" />
            </Link>
          </Button>
        )}
      </section>
      {!matchesInput && (
        <p
          role="status"
          className="border-l-2 border-warning px-3 py-1 text-sm text-muted-foreground"
        >
          {t("earlierInput", {
            input: implementation.cmdb_revision_id.slice(0, 8),
          })}
        </p>
      )}
      {matchesInput && !matchesSelection && (
        <p
          role="status"
          className="border-l-2 border-warning px-3 py-1 text-sm text-muted-foreground"
        >
          {t("earlierScope", {
            revision: savedRevision,
            count: implementation.target_asset_ids.length,
          })}
        </p>
      )}
      <PlanResult
        workspace={workspace}
        candidate={null}
        plan={{ ...plan, implementation }}
        queryKey={queryKey}
        w={w}
        can={false}
        choose={() => {}}
        updateAssignment={() => {}}
        review={implementation.implementation_review}
        reviewPending={false}
        reviewError={null}
        retryReview={() => {}}
        onAddressSaved={() => {}}
      />
    </div>
  );
}

function ScopedPlan({
  scope,
  workspace,
  plan,
  confirmed,
  title,
  queryKey,
  w,
}: {
  scope: Scope;
  workspace: Workspace;
  plan?: Plan;
  confirmed?: SavedScope;
  title: string;
  queryKey: unknown[];
  w: W;
}) {
  const { t, i18n } = useTranslation("translation", {
    keyPrefix: "fabricPlan",
  });
  const engineering = useEngineering();
  const can = !!engineering.data?.permissions.includes(
    "fabric.blueprint.write",
  );
  const canReadKickoff = engineering.data?.permissions.includes(
    "kickoff.import.read",
  );
  const cache = useQueryClient();
  const [params] = useSearchParams();
  const revision = plan?.revision || 0;
  const saved = confirmed?.implementation;
  const scopeKey = scope.scope_key;
  const draftKey = `fabric-plan-draft:${queryKey.join(":")}:${workspace.revision}:${scopeKey}`;
  const reviewSequence = useRef(0);
  const [edited, setEdited] = useState<{
    candidate: Candidate;
    reviewKey: number;
  } | null>(() => {
    try {
      const candidate = JSON.parse(
        sessionStorage.getItem(draftKey) || "null",
      ) as Candidate | null;
      return candidate?.plan?.implementation
        ? { candidate, reviewKey: 0 }
        : null;
    } catch {
      return null;
    }
  });
  useEffect(() => {
    try {
      if (edited)
        sessionStorage.setItem(draftKey, JSON.stringify(edited.candidate));
      else sessionStorage.removeItem(draftKey);
    } catch {
      /* 浏览器存储不可用时保留当前页面草稿。 */
    }
  }, [draftKey, edited]);

  const background = useFabricBackgroundTask(
    "plan_generation",
    workspace,
    queryKey,
    (task) => {
      const input = task.request?.planning;
      const result = task.planning_result?.plan;
      return (
        (input?.scope_key || result?.scope_key) === scopeKey &&
        sameScope(
          input?.target_asset_ids ||
            result?.implementation?.target_asset_ids ||
            [],
          scope.asset_ids,
        ) &&
        (confirmed?.plan_revision || 0) <=
          (input?.expected_plan_revision ?? result?.expected_revision ?? -1)
      );
    },
    scopeKey,
  );

  // 其他网络范围的确认会推进外层CAS。当前范围和工程意图确实相同才沿用草稿。
  const currentCandidate = (value?: Candidate) => {
    const body = value?.plan;
    const impl = body?.implementation;
    if (
      !value ||
      !body ||
      !impl ||
      body.scope_key !== scopeKey ||
      body.workspace_revision !== workspace.revision ||
      !sameScope(impl.target_asset_ids, scope.asset_ids) ||
      body.expected_revision > revision ||
      (confirmed?.plan_revision || 0) > body.expected_revision
    )
      return;
    if (body.expected_revision === revision) return value;
    if (plan && sameIntent(body, plan)) {
      return { ...value, plan: { ...body, expected_revision: revision } };
    }
  };
  const currentEdit = !background.running
    ? currentCandidate(edited?.candidate)
    : undefined;
  const candidate = background.running
    ? undefined
    : currentEdit || currentCandidate(background.task?.planning_result);
  const [useAI, setUseAI] = useState<boolean | null>(null);
  const useReferences =
    useAI ?? background.task?.request?.planning?.use_ai ?? true;
  const canBuild = can && scope.purpose !== "unknown";
  const review = useQuery({
    queryKey: [
      ...queryKey,
      "draft-plan-review",
      workspace.revision,
      scopeKey,
      revision,
      edited?.reviewKey,
    ],
    enabled: !!currentEdit && canBuild,
    queryFn: ({ signal }) =>
      api
        .POST("/fabric/plan/review", {
          signal,
          body: currentEdit!.plan,
        })
        .then(unwrap),
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
  const save = useMutation({
    mutationFn: (body: Write) => api.PUT("/fabric/plan", { body }).then(unwrap),
    onError: (error) => {
      if (error instanceof APIError && error.status === 409)
        void cache.invalidateQueries({ queryKey });
    },
    onSuccess: async (value) => {
      try {
        sessionStorage.removeItem(draftKey);
      } catch {
        /* 内存草稿仍按保存结果清除。 */
      }
      setEdited(null);
      cache.setQueryData([...queryKey, "plan", workspace.revision], value);
      await cache.invalidateQueries({ queryKey });
    },
  });
  const stage = (value: Candidate) => {
    reviewSequence.current += 1;
    setEdited({ candidate: value, reviewKey: reviewSequence.current });
    save.reset();
  };
  const start = () => {
    const choices =
      candidate?.decisions.flatMap((d) =>
        d.selection_source === "user" &&
        d.selected_profile_id &&
        d.selected_profile_revision
          ? [
              {
                decision_key: d.decision_key,
                profile_id: d.selected_profile_id,
                profile_revision: d.selected_profile_revision,
              },
            ]
          : [],
      ) || [];
    setEdited(null);
    save.reset();
    background.start({
      planning: {
        scope_key: scopeKey,
        workspace_revision: workspace.revision,
        expected_plan_revision: revision,
        target_asset_ids: scope.asset_ids,
        domains: allDomains,
        choices,
        use_ai: useReferences,
        language: i18n.language.startsWith("en") ? "en" : "zh-CN",
      },
    });
  };
  const baseDraft = (): Candidate | undefined => {
    if (candidate) return candidate;
    if (!saved || !plan) return;
    return {
      decisions: [],
      device_count: saved.target_asset_ids.length,
      plan: {
        scope_key: scopeKey,
        expected_revision: revision,
        workspace_revision: workspace.revision,
        planes: plan.planes,
        devices: plan.devices,
        groups: plan.groups,
        port_intents: plan.port_intents,
        implementation: saved,
        change_note: "更新网络实施参数",
      },
    };
  };
  const updateAssignment = (value: S["FabricPlanAssignment"]) => {
    const base = baseDraft();
    const impl = base?.plan.implementation;
    if (!base || !impl) return;
    stage({
      ...base,
      plan: {
        ...base.plan,
        implementation: {
          ...impl,
          assignments: impl.assignments.map((assignment) =>
            assignment.decision_key === value.decision_key ? value : assignment,
          ),
        },
      },
    });
  };
  const choose = (key: string, selectedProfile: string) => {
    const impl = candidate?.plan.implementation;
    const decision = candidate?.decisions.find((d) => d.decision_key === key);
    const profile = decision?.options.find(
      (p) => `${p.profile_id}:${p.revision}` === selectedProfile,
    );
    if (
      !candidate ||
      !impl ||
      !decision ||
      !profile ||
      (decision.selected_profile_id === profile.profile_id &&
        decision.selected_profile_revision === profile.revision)
    )
      return;
    stage({
      ...candidate,
      decisions: candidate.decisions.map((d) =>
        d.decision_key === key
          ? {
              ...d,
              selected_profile_id: profile.profile_id,
              selected_profile_revision: profile.revision,
              selection_source: "user",
            }
          : d,
      ),
      plan: {
        ...candidate.plan,
        implementation: {
          ...impl,
          assignments: [
            ...impl.assignments.filter((a) => a.decision_key !== key),
            assignmentForProfile(decision, profile),
          ],
        },
      },
    });
  };
  const pending = save.isPending || background.running;
  const savedCurrent =
    !!saved &&
    plan?.workspace_revision === workspace.revision &&
    saved.cmdb_revision_id === workspace.cmdb_revision_id &&
    sameScope(saved.target_asset_ids, scope.asset_ids);
  const outdatedDraft =
    !!edited && !currentEdit && !background.running && !candidate;
  const currentReview = candidate
    ? candidate.plan.implementation?.implementation_review
    : saved?.implementation_review;

  return (
    <div className="min-w-0 space-y-4">
      <section className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card px-4 py-3">
        <div className="flex flex-wrap items-center gap-2">
          <h3 className="text-sm font-semibold">{title}</h3>
          {candidate ? (
            <Badge
              variant="outline"
              className="border-primary/30 bg-primary/5 text-primary"
            >
              {t("draft")}
            </Badge>
          ) : (
            savedCurrent && (
              <Badge variant="outline">
                {t("confirmed", { revision: confirmed?.plan_revision })}
              </Badge>
            )
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {canBuild && (
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  disabled={pending}
                  aria-label={t("generationOptions")}
                  title={t("generationOptions")}
                >
                  <Ellipsis className="size-4" aria-hidden="true" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuCheckboxItem
                  checked={useReferences}
                  onCheckedChange={(value) => setUseAI(value === true)}
                >
                  {t("aiReview")}
                </DropdownMenuCheckboxItem>
                {(candidate || savedCurrent) && (
                  <DropdownMenuItem onSelect={start}>
                    {t("regenerate")}
                  </DropdownMenuItem>
                )}
              </DropdownMenuContent>
            </DropdownMenu>
          )}
          {background.running ? (
            <Button size="sm" disabled>
              <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              {t("generating")}
            </Button>
          ) : scope.purpose === "unknown" && canReadKickoff ? (
            <Button size="sm" asChild>
              <Link to="/kickoff/scenarios?scenario=fabric">
                {t("reviewScopePurpose")}
                <ArrowUpRight className="size-3.5" aria-hidden="true" />
              </Link>
            </Button>
          ) : candidate && canBuild ? (
            <Button
              size="sm"
              disabled={save.isPending || (!!currentEdit && review.isFetching)}
              onClick={() => {
                const implementation = candidate.plan.implementation;
                if (implementation)
                  save.mutate({
                    ...candidate.plan,
                    implementation: {
                      ...implementation,
                      implementation_review:
                        review.data || implementation.implementation_review,
                    },
                  });
              }}
            >
              {save.isPending ? (
                <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              ) : (
                <Check className="size-4" aria-hidden="true" />
              )}
              {t("confirm")}
            </Button>
          ) : savedCurrent && !outdatedDraft ? (
            <Button size="sm" asChild>
              <Link to={commandDestination(params, scopeKey)}>
                {t("commands")}
                <ArrowRight className="size-4" aria-hidden="true" />
              </Link>
            </Button>
          ) : canBuild ? (
            <Button size="sm" onClick={start}>
              {t("generate")}
              <ArrowRight className="size-4" aria-hidden="true" />
            </Button>
          ) : (
            !can && (
              <span className="text-xs text-muted-foreground">
                {t("noWrite")}
              </span>
            )
          )}
        </div>
      </section>
      <ErrorNotice error={background.error || save.error} />
      {background.task &&
        (background.running || background.task.state === "failed") && (
          <div
            role="status"
            className="flex items-center justify-between gap-3 text-sm text-muted-foreground"
          >
            <span>{background.task.message}</span>
            <Button variant="ghost" size="sm" asChild>
              <Link
                to={fabricDestination(
                  "tasks",
                  new URLSearchParams({
                    activity: background.task.task_id,
                    kind: "plan_generation",
                  }),
                )}
              >
                {t("tasks")}
              </Link>
            </Button>
          </div>
        )}
      {!candidate &&
        !background.running &&
        (outdatedDraft || (saved && !savedCurrent)) && (
          <p
            role="status"
            className="border-l-2 border-warning px-3 py-1 text-sm text-muted-foreground"
          >
            {outdatedDraft
              ? t("earlierDraft")
              : saved?.cmdb_revision_id !== workspace.cmdb_revision_id
                ? t("earlierInput", {
                    input: saved?.cmdb_revision_id.slice(0, 8),
                  })
                : t("earlierScope", {
                    revision: confirmed?.plan_revision,
                    count: saved.target_asset_ids.length,
                  })}
          </p>
        )}
      {candidate || saved ? (
        <PlanResult
          workspace={workspace}
          candidate={candidate || null}
          plan={plan && { ...plan, implementation: saved }}
          scope={scope}
          queryKey={queryKey}
          w={w}
          can={
            canBuild &&
            !pending &&
            (!!candidate || (savedCurrent && !outdatedDraft))
          }
          choose={choose}
          updateAssignment={updateAssignment}
          review={currentEdit ? review.data : currentReview}
          reviewPending={!!currentEdit && review.isFetching}
          reviewError={currentEdit ? review.error : null}
          retryReview={() => {
            if (
              review.error instanceof APIError &&
              review.error.status === 409
            ) {
              void cache.invalidateQueries({ queryKey });
            } else void review.refetch();
          }}
          onAddressSaved={() => {
            const base = baseDraft();
            if (base && !currentEdit) stage(base);
          }}
        />
      ) : (
        <PlanReview
          workspace={workspace}
          scope={scope}
          queryKey={queryKey}
          w={w}
        />
      )}
    </div>
  );
}
