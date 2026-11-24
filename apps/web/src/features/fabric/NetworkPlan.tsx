import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowRight,
  Check,
  Layers3,
  Loader2,
  SlidersHorizontal,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams } from "@/routing";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@keel/ui/components/sheet";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { useFabricBackgroundTask } from "./background";
import { fabricDestination } from "./navigation";
import { PlanResult } from "./PlanResult";
import { planDomainNames, type W } from "./planPresentation";
import "./plan-i18n";

type S = components["schemas"];
type Candidate = S["FabricPlanCandidate"];
type Domain = S["FabricGeneratePlan"]["domains"][number];
type PlanOptions = { domains: Domain[]; useAI: boolean };
const allDomains = Object.keys(planDomainNames) as Domain[];

function sameScope(a: string[], b: string[]) {
  if (a.length !== b.length) return false;
  const ids = new Set(b);
  return a.every((id) => ids.has(id));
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

export function NetworkPlan({
  workspace,
  selected,
  plan,
  queryKey,
}: {
  workspace: S["FabricWorkspace"];
  selected: string[];
  plan?: S["FabricPlan"];
  queryKey: unknown[];
}) {
  const { t, i18n } = useTranslation("translation", {
    keyPrefix: "fabricPlan",
  });
  const w: W = (z, e) => (i18n.language.startsWith("en") ? e : z);
  const engineering = useEngineering();
  const can = !!engineering.data?.permissions.includes(
    "fabric.blueprint.write",
  );
  const cache = useQueryClient();
  const [params] = useSearchParams();
  const saved = plan?.implementation;
  const revision = plan?.revision || 0;
  const draftKey = `fabric-plan-draft:${queryKey.join(":")}:${workspace.revision}`;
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

  const selectedIds = [...new Set(selected)];
  const background = useFabricBackgroundTask(
    "plan_generation",
    workspace,
    queryKey,
    (task) => {
      const input = task.request?.planning;
      const result = task.planning_result?.plan;
      const taskScope =
        input?.target_asset_ids || result?.implementation?.target_asset_ids;
      return (
        (input?.expected_plan_revision ?? result?.expected_revision) ===
          revision &&
        (!selectedIds.length ||
          (!!taskScope && sameScope(selectedIds, taskScope)))
      );
    },
  );
  const request = background.task?.request?.planning;
  const generated = background.task?.planning_result;
  const generatedScope = generated?.plan.implementation;
  const editedScope = edited?.candidate.plan.implementation;
  const scope = selectedIds.length
    ? selectedIds
    : editedScope?.target_asset_ids ||
      request?.target_asset_ids ||
      generatedScope?.target_asset_ids ||
      saved?.target_asset_ids ||
      [];
  const [override, setOverride] = useState<PlanOptions | null>(null);
  const options = override || {
    domains:
      (editedScope &&
        sameScope(scope, editedScope.target_asset_ids) &&
        editedScope.domains) ||
      request?.domains ||
      generatedScope?.domains ||
      (saved &&
        plan?.workspace_revision === workspace.revision &&
        sameScope(scope, saved.target_asset_ids) &&
        saved.domains) ||
      allDomains,
    useAI: request?.use_ai ?? true,
  };
  const [scopeEditor, setScopeEditor] = useState<PlanOptions | null>(null);
  const matchesCurrentScope = (candidate: Candidate | undefined) => {
    const impl = candidate?.plan.implementation;
    return (
      !!impl &&
      candidate.plan.expected_revision === revision &&
      candidate.plan.workspace_revision === workspace.revision &&
      sameScope(impl.target_asset_ids, scope) &&
      sameScope(impl.domains, options.domains)
    );
  };
  const currentEdit =
    !background.running && matchesCurrentScope(edited?.candidate)
      ? edited
      : null;
  const candidate = background.running
    ? null
    : currentEdit?.candidate ||
      (matchesCurrentScope(generated) ? generated! : null);
  const requiresBuild =
    !saved ||
    !sameScope(saved.target_asset_ids, scope) ||
    !sameScope(saved.domains, options.domains) ||
    plan.workspace_revision !== workspace.revision ||
    (!!edited && !currentEdit && !candidate);

  const review = useQuery({
    queryKey: [
      ...queryKey,
      "draft-plan-review",
      workspace.revision,
      revision,
      currentEdit?.reviewKey,
    ],
    enabled: !!currentEdit && can,
    queryFn: ({ signal }) =>
      api
        .POST("/fabric/plan/review", {
          signal,
          body: currentEdit!.candidate.plan,
        })
        .then(unwrap),
    staleTime: Infinity,
    gcTime: 0,
    retry: false,
  });
  const save = useMutation({
    mutationFn: (body: S["FabricPlanWrite"]) =>
      api.PUT("/fabric/plan", { body }).then(unwrap),
    onSuccess: async (value) => {
      cache.setQueryData([...queryKey, "plan", workspace.revision], value);
      setEdited(null);
      await cache.invalidateQueries({ queryKey });
    },
  });
  const stage = (value: Candidate) => {
    reviewSequence.current += 1;
    setEdited({ candidate: value, reviewKey: reviewSequence.current });
    save.reset();
  };
  const start = (next: PlanOptions) => {
    const choices =
      candidate?.decisions.flatMap((d) =>
        next.domains.includes(d.domain) &&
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
    setOverride(next);
    setEdited(null);
    save.reset();
    background.start({
      planning: {
        workspace_revision: workspace.revision,
        expected_plan_revision: revision,
        target_asset_ids: scope,
        domains: next.domains,
        choices,
        use_ai: next.useAI,
        language: i18n.language.startsWith("en") ? "en" : "zh-CN",
      },
    });
  };
  const updateAssignment = (value: S["FabricPlanAssignment"]) => {
    const impl = candidate?.plan.implementation || saved;
    const current: S["FabricPlanWrite"] | undefined =
      candidate?.plan ||
      (plan
        ? {
            expected_revision: plan.revision,
            workspace_revision: plan.workspace_revision,
            planes: plan.planes,
            devices: plan.devices,
            groups: plan.groups,
            port_intents: plan.port_intents,
            change_note: "更新网络实施参数",
          }
        : undefined);
    if (!impl || !current) return;
    stage({
      decisions: candidate?.decisions || [],
      device_count: impl.target_asset_ids.length,
      plan: {
        ...current,
        implementation: {
          ...impl,
          assignments: impl.assignments.map((a) =>
            a.decision_key === value.decision_key ? value : a,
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
  const configurationParams = new URLSearchParams(params);
  for (const key of [
    "plan_profile",
    "plan_group",
    "plan_domain",
    "plan_check",
    "profile_revision",
    "changeset",
    "config_asset",
    "configuration_task",
  ])
    configurationParams.delete(key);
  configurationParams.set("configuration_view", "generate");

  const fixedRevision =
    candidate?.plan.implementation?.cmdb_revision_id ||
    (requiresBuild ? workspace.cmdb_revision_id : saved?.cmdb_revision_id) ||
    workspace.cmdb_revision_id;
  const pending = save.isPending || background.running;
  const scopeChanged = !!saved && !sameScope(scope, saved.target_asset_ids);
  const domainsChanged = !!saved && !sameScope(options.domains, saved.domains);
  const inputChanged =
    !!plan?.implementation && plan.workspace_revision !== workspace.revision;
  const olderDraft =
    !!edited && edited.candidate.plan.expected_revision !== revision;
  const currentReview = candidate
    ? candidate.plan.implementation?.implementation_review
    : saved?.implementation_review;
  return (
    <div className="space-y-4">
      <section className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card px-4 py-3 sm:px-5">
        <div className="flex min-w-0 items-center gap-3">
          <span className="hidden size-9 shrink-0 place-items-center rounded-lg bg-primary/8 text-primary sm:grid">
            <Layers3 className="size-4" aria-hidden="true" />
          </span>
          <div className="space-y-1">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <h2 className="text-base font-semibold">{t("title")}</h2>
              {candidate ? (
                <Badge
                  variant="outline"
                  className="border-primary/30 bg-primary/5 text-primary"
                >
                  {t("draft")}
                </Badge>
              ) : saved && !requiresBuild ? (
                <Badge variant="outline">{t("confirmed", { revision })}</Badge>
              ) : null}
            </div>
            <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-xs text-muted-foreground">
              {!!scope.length && (
                <>
                  <span className="tabular-nums">
                    {t("devices", { count: scope.length })}
                  </span>
                  <span aria-hidden="true" className="text-border">
                    /
                  </span>
                </>
              )}
              <span title={fixedRevision}>
                {t("input")}{" "}
                <code className="font-mono">{fixedRevision.slice(0, 8)}</code>
              </span>
            </div>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {!!scope.length && can && (
            <Sheet
              open={!!scopeEditor}
              onOpenChange={(open) => setScopeEditor(open ? options : null)}
            >
              <SheetTrigger asChild>
                <Button variant="outline" size="sm" disabled={pending}>
                  <SlidersHorizontal className="size-4" aria-hidden="true" />
                  {t("adjustScope")}
                </Button>
              </SheetTrigger>
              <SheetContent className="w-full sm:max-w-md">
                <SheetHeader className="border-b px-5 py-4">
                  <SheetTitle>{t("adjustScope")}</SheetTitle>
                  <SheetDescription>
                    {t("devices", { count: scope.length })}
                  </SheetDescription>
                </SheetHeader>
                {scopeEditor && (
                  <>
                    <div className="space-y-5 px-5">
                      <Button variant="outline" size="sm" asChild>
                        <Link to={fabricDestination("devices", params)}>
                          {t("selectDevices")}
                          <ArrowRight className="size-4" aria-hidden="true" />
                        </Link>
                      </Button>
                      <fieldset className="space-y-3">
                        <legend className="pb-3 text-sm font-medium">
                          {t("configurationScope")}
                        </legend>
                        {allDomains.map((domain) => (
                          <label
                            key={domain}
                            className="flex items-center gap-3 text-sm"
                          >
                            <Checkbox
                              checked={scopeEditor.domains.includes(domain)}
                              onCheckedChange={(checked) =>
                                setScopeEditor({
                                  ...scopeEditor,
                                  domains:
                                    checked === true
                                      ? [...scopeEditor.domains, domain]
                                      : scopeEditor.domains.filter(
                                          (d) => d !== domain,
                                        ),
                                })
                              }
                            />
                            {w(...planDomainNames[domain])}
                          </label>
                        ))}
                      </fieldset>
                      <label className="flex items-center gap-3 border-t pt-4 text-sm">
                        <Checkbox
                          checked={scopeEditor.useAI}
                          onCheckedChange={(checked) =>
                            setScopeEditor({
                              ...scopeEditor,
                              useAI: checked === true,
                            })
                          }
                        />
                        {t("aiReview")}
                      </label>
                    </div>
                    <SheetFooter className="flex-row justify-end border-t px-5">
                      {(candidate || saved) && (
                        <Button
                          variant="outline"
                          size="sm"
                          disabled={!scopeEditor.domains.length}
                          onClick={() => {
                            start(scopeEditor);
                            setScopeEditor(null);
                          }}
                        >
                          {t("regenerate")}
                        </Button>
                      )}
                      <Button
                        size="sm"
                        disabled={!scopeEditor.domains.length}
                        onClick={() => {
                          if (
                            !sameScope(scopeEditor.domains, options.domains)
                          ) {
                            setEdited(null);
                            save.reset();
                          }
                          setOverride(scopeEditor);
                          setScopeEditor(null);
                        }}
                      >
                        {t("applyScope")}
                      </Button>
                    </SheetFooter>
                  </>
                )}
              </SheetContent>
            </Sheet>
          )}
          {background.running ? (
            <Button size="sm" disabled>
              <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              {t("generating")}
            </Button>
          ) : !scope.length ? (
            <Button size="sm" asChild>
              <Link to={fabricDestination("devices", params)}>
                {t("selectDevices")}
                <ArrowRight className="size-4" aria-hidden="true" />
              </Link>
            </Button>
          ) : candidate && can ? (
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
          ) : !candidate && !requiresBuild ? (
            <Button size="sm" asChild>
              <Link
                to={fabricDestination("configuration", configurationParams)}
              >
                {t("commands")}
                <ArrowRight className="size-4" aria-hidden="true" />
              </Link>
            </Button>
          ) : can ? (
            <Button
              size="sm"
              disabled={!options.domains.length}
              onClick={() => start(options)}
            >
              {t("generate")}
              <ArrowRight className="size-4" aria-hidden="true" />
            </Button>
          ) : (
            <span className="text-xs text-muted-foreground">
              {t("noWrite")}
            </span>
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
      {!scope.length && (
        <p className="rounded-xl border border-dashed px-5 py-6 text-sm text-muted-foreground">
          {t("empty")}
        </p>
      )}
      {!candidate &&
        !background.running &&
        (inputChanged || scopeChanged || domainsChanged || olderDraft) && (
          <p
            role="status"
            className="border-l-2 border-warning px-3 py-1 text-sm text-muted-foreground"
          >
            {olderDraft
              ? t("earlierDraft")
              : inputChanged
                ? t("earlierInput", {
                    input: saved?.cmdb_revision_id.slice(0, 8),
                  })
                : scopeChanged
                  ? t("earlierScope", {
                      revision,
                      count: saved?.target_asset_ids.length,
                    })
                  : t("earlierDomains")}
          </p>
        )}
      {(candidate || saved) && (
        <PlanResult
          workspace={workspace}
          candidate={candidate}
          plan={plan}
          queryKey={queryKey}
          w={w}
          can={can && !pending && (!!candidate || !requiresBuild)}
          choose={choose}
          updateAssignment={updateAssignment}
          review={currentEdit ? review.data : currentReview}
          reviewPending={!!currentEdit && review.isFetching}
          reviewError={currentEdit ? review.error : null}
          retryReview={() => void review.refetch()}
          onAddressSaved={() => {
            if (candidate && !currentEdit) stage(candidate);
          }}
        />
      )}
    </div>
  );
}
