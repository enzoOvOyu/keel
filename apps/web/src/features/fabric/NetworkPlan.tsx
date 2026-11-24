import { PlanResult } from "./PlanResult";
import { planDomainNames } from "./planPresentation";
import { useFabricBackgroundTask } from "./background";
import { useState, useEffect } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Layers3,
  Sparkles,
  ArrowRight,
  Check,
  Loader2,
  SlidersHorizontal,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { fabricDestination } from "./navigation";
type S = components["schemas"];
type Domain = S["FabricGeneratePlan"]["domains"][number];
type W = (z: string, e: string) => string;
function assignments(
  decisions: S["FabricPlanDecision"][],
): S["FabricPlanAssignment"][] {
  return decisions.flatMap((d) => {
    if (d.applicability === "not_applicable") return [];
    const p = d.options.find(
      (p) =>
        p.profile_id === d.selected_profile_id &&
        p.revision === d.selected_profile_revision,
    );
    return p
      ? [
          {
            decision_key: d.decision_key,
            profile_id: p.profile_id,
            profile_revision: p.revision,
            profile_name: p.name,
            domain: d.domain,
            asset_ids: d.asset_ids,
            inherit_profile_parameters:
              d.domain === "baseline" || d.domain === "routing"
                ? false
                : undefined,
            hostname_from_device_name:
              d.domain === "baseline" ? true : undefined,
            port_selection_source:
              d.domain === "port" && p.port_defaults
                ? "confirmed_connections"
                : undefined,
          },
        ]
      : [];
  });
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
  const { i18n } = useTranslation();
  const w: W = (z, e) => (i18n.language.startsWith("en") ? e : z);
  const engineering = useEngineering();
  const can = engineering.data?.permissions.includes("fabric.blueprint.write");
  const cache = useQueryClient();
  const [params] = useSearchParams();
  const saved = plan?.implementation;
  const [domainOverride, setDomains] = useState<Domain[] | null>(null);
  const [useAI, setUseAI] = useState(true);
  const background = useFabricBackgroundTask(
    "plan_generation",
    workspace,
    queryKey,
  );
  const scope = selected.length
    ? [...new Set(selected)].sort()
    : background.task?.request?.planning?.target_asset_ids ||
      saved?.target_asset_ids ||
      [];
  const domains = domainOverride ||
    background.task?.request?.planning?.domains ||
    saved?.domains || ["baseline", "port", "routing", "roce"];
  const draftKey = `fabric-plan-draft:${queryKey.join(":")}:${workspace.revision}`;
  const [edited, setCandidate] = useState<S["FabricPlanCandidate"] | null>(
    () => {
      try {
        const value = JSON.parse(sessionStorage.getItem(draftKey) || "null") as
          S["FabricPlanCandidate"] | null;
        return value &&
          value.plan.expected_revision === (plan?.revision || 0) &&
          JSON.stringify(
            [...(value.plan.implementation?.target_asset_ids || [])].sort(),
          ) === JSON.stringify([...scope].sort())
          ? value
          : null;
      } catch {
        return null;
      }
    },
  );
  useEffect(() => {
    try {
      if (edited) sessionStorage.setItem(draftKey, JSON.stringify(edited));
      else sessionStorage.removeItem(draftKey);
    } catch {
      /* 浏览器存储不可用时保留当前页面草稿。 */
    }
  }, [draftKey, edited]);
  const restored = background.task?.planning_result;
  const currentResult =
    restored?.plan.expected_revision === (plan?.revision || 0) &&
    JSON.stringify(
      [...(restored?.plan.implementation?.target_asset_ids || [])].sort(),
    ) === JSON.stringify([...scope].sort()) &&
    JSON.stringify(
      [...(restored?.plan.implementation?.domains || [])].sort(),
    ) === JSON.stringify([...domains].sort())
      ? restored
      : null;
  const candidate = background.running ? null : edited || currentResult;
  const generate = {
    isPending: background.running,
    error: background.error,
    mutate: () => {
      setCandidate(null);
      save.reset();
      background.start({
        planning: {
          workspace_revision: workspace.revision,
          expected_plan_revision: plan?.revision || 0,
          target_asset_ids: scope,
          domains,
          choices:
            candidate?.decisions
              .filter(
                (d) =>
                  d.selection_source === "user" &&
                  d.selected_profile_id &&
                  d.selected_profile_revision,
              )
              .map((d) => ({
                decision_key: d.decision_key,
                profile_id: d.selected_profile_id!,
                profile_revision: d.selected_profile_revision!,
              })) || [],
          use_ai: useAI,
          language: i18n.language.startsWith("en") ? "en" : "zh-CN",
        },
      });
    },
  };
  const save = useMutation({
    mutationFn: () =>
      api.PUT("/fabric/plan", { body: candidate!.plan }).then(unwrap),
    onSuccess: async () => {
      setCandidate(null);
      await cache.invalidateQueries({ queryKey });
    },
  });
  const updateAssignment = (value: S["FabricPlanAssignment"]) => {
    const current =
      candidate?.plan ||
      (plan
        ? {
            expected_revision: plan.revision,
            workspace_revision: plan.workspace_revision,
            planes: plan.planes,
            devices: plan.devices,
            groups: plan.groups,
            port_intents: plan.port_intents,
            implementation: plan.implementation,
            change_note: "更新网络实施参数",
          }
        : null);
    if (!current?.implementation) return;
    setCandidate({
      device_count: current.implementation.target_asset_ids.length,
      decisions: candidate?.decisions || [],
      plan: {
        ...current,
        implementation: {
          ...current.implementation,
          assignments: current.implementation.assignments.map((a) =>
            a.decision_key === value.decision_key ? value : a,
          ),
        },
      },
    });
    save.reset();
  };
  const choose = (key: string, value: string) => {
    setCandidate(() => {
      const c = candidate;
      if (!c || !c.plan.implementation) return c;
      const decisions = c.decisions.map((d) => {
        if (d.decision_key !== key) return d;
        const profile = d.options.find(
          (p) => `${p.profile_id}:${p.revision}` === value,
        );
        return {
          ...d,
          selected_profile_id: profile?.profile_id || null,
          selected_profile_revision: profile?.revision || null,
          selection_source: profile
            ? ("user" as const)
            : ("unresolved" as const),
        };
      });
      return {
        ...c,
        decisions,
        plan: {
          ...c.plan,
          implementation: {
            ...c.plan.implementation,
            assignments: assignments(decisions).map((a) => {
              const old = c.plan.implementation?.assignments.find(
                (v) => v.decision_key === a.decision_key,
              );
              return old &&
                old.profile_id === a.profile_id &&
                old.profile_revision === a.profile_revision
                ? { ...a, ...old }
                : a;
            }),
          },
        },
      };
    });
    save.reset();
  };
  const configurationLink = () => {
    const p = new URLSearchParams(params);
    for (const key of [
      "plan_profile",
      "plan_group",
      "profile_revision",
      "changeset",
      "config_asset",
      "configuration_task",
    ])
      p.delete(key);
    p.set("configuration_view", "generate");
    return fabricDestination("configuration", p);
  };
  if (!scope.length)
    return (
      <div className="flex min-h-80 flex-col items-center justify-center rounded-xl border bg-card p-8 text-center">
        <Layers3 className="mb-4 size-8 text-primary" />
        <h2 className="text-lg font-semibold">
          {w(
            "先确定本次网络实施范围",
            "Choose this implementation scope first",
          )}
        </h2>
        <p className="mt-2 max-w-lg text-sm text-muted-foreground">
          {w(
            "在实施设备中选择目标，已有型号、角色和工程版本会自动带入。",
            "Select target devices in Implementation. Models, roles and the engineering version are carried automatically.",
          )}
        </p>
        <Button className="mt-5" asChild>
          <Link to={fabricDestination("devices", params)}>
            {w("选择实施设备", "Select devices")}
            <ArrowRight className="size-4" />
          </Link>
        </Button>
      </div>
    );
  const result = candidate?.plan.implementation;
  return (
    <div className="space-y-5">
      <section className="overflow-hidden rounded-xl border bg-card">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b bg-muted/20 px-5 py-4">
          <div className="flex items-center gap-3">
            <Layers3 className="size-5 shrink-0 text-primary" />
            <div>
              <h2 className="text-base font-semibold">
                {w("交换机实施方案", "Switch implementation plan")}
              </h2>
              <p
                className="mt-0.5 text-xs text-muted-foreground"
                title={workspace.kickoff_release_id}
              >
                {w("开局规划已载入", "Kickoff plan loaded")} · {scope.length}
                {w(" 台设备", " devices")}
              </p>
            </div>
          </div>
          <Button size="sm" variant="ghost" asChild>
            <Link to={fabricDestination("devices", params)}>
              {w("调整范围", "Change scope")}
            </Link>
          </Button>
        </div>
        <div className="space-y-4 p-5">
          <div>
            <div
              className="flex flex-wrap gap-2"
              aria-label={w("配置范围", "Configuration scope")}
            >
              {(Object.keys(planDomainNames) as Domain[]).map((d) => (
                <label
                  key={d}
                  className={`flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 transition-colors hover:bg-accent/40 focus-within:ring-2 focus-within:ring-ring ${domains.includes(d) ? "border-primary/40 bg-primary/5" : ""}`}
                >
                  <Checkbox
                    disabled={!can || generate.isPending}
                    checked={domains.includes(d)}
                    onCheckedChange={(checked) => {
                      setDomains(
                        checked
                          ? [...domains, d]
                          : domains.filter((x) => x !== d),
                      );
                      setCandidate(null);
                      save.reset();
                    }}
                  />
                  <span className="text-sm font-medium">
                    {w(...planDomainNames[d])}
                  </span>
                </label>
              ))}
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-4 border-t pt-4">
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={useAI}
                disabled={generate.isPending || !can}
                onCheckedChange={(v) => setUseAI(!!v)}
              />
              <Sparkles className="size-4 text-primary" />
              {w(
                "AI 按官方资料复核",
                "Review against official references with AI",
              )}
            </label>
            <Button
              disabled={
                !can || !domains.length || generate.isPending || save.isPending
              }
              onClick={() => generate.mutate()}
            >
              {generate.isPending ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <SlidersHorizontal className="size-4" />
              )}
              {generate.isPending
                ? w("正在生成规划", "Generating plan")
                : candidate || saved
                  ? w("重新编制", "Regenerate")
                  : w("编制并核查", "Build and review")}
            </Button>
          </div>
        </div>
      </section>
      <ErrorNotice error={generate.error} />
      {background.task &&
        (background.running || background.task.state === "failed") && (
          <div
            role="status"
            className="flex items-center justify-between gap-3 rounded-lg border bg-card px-4 py-3 text-sm"
          >
            <span>
              {background.running
                ? w(
                    "配置核查正在后台执行，切换页面不会中断",
                    "Configuration review continues in the background",
                  )
                : background.task.state === "failed"
                  ? background.task.message
                  : w(
                      "核查任务已完成，结果已保存",
                      "Review complete; results saved",
                    )}
            </span>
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
                {w("任务记录", "Task history")}
              </Link>
            </Button>
          </div>
        )}
      {!candidate &&
        saved &&
        JSON.stringify([...scope].sort()) !==
          JSON.stringify([...saved.target_asset_ids].sort()) && (
          <p
            role="status"
            className="rounded-lg border px-4 py-3 text-sm text-muted-foreground"
          >
            {w(
              "当前选择与已确认方案的设备范围不同。下方保留上次已确认方案，重新生成并确认后才会替换。",
              "The selection differs from the confirmed scope. The previous plan remains below until you regenerate and confirm.",
            )}
          </p>
        )}
      {(candidate || saved) && (
        <PlanResult
          key={`${workspace.revision}:${plan?.revision || 0}:${background.task?.task_id || ""}`}
          workspace={workspace}
          candidate={candidate}
          plan={plan}
          queryKey={queryKey}
          w={w}
          can={!!can}
          choose={choose}
          updateAssignment={updateAssignment}
          configurationLink={configurationLink}
        />
      )}
      {candidate && result && (
        <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border bg-card p-5">
          <div>
            <p className="text-sm font-semibold">
              {w("确认本次实施方案", "Confirm this implementation plan")}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {result.target_asset_ids.length}
              {w(" 台设备", " devices")}
            </p>
          </div>
          <Button
            disabled={save.isPending || !can}
            onClick={() => save.mutate()}
          >
            {save.isPending ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <Check className="size-4" />
            )}
            {w("确认实施方案", "Confirm implementation plan")}
          </Button>
        </div>
      )}
      <ErrorNotice error={save.error} />
    </div>
  );
}
