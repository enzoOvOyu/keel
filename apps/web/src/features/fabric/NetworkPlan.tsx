import { PlanResult } from "./PlanResult";
import { planDomainNames } from "./planPresentation";
import { useFabricBackgroundTask } from "./background";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Layers3,
  Sparkles,
  ArrowRight,
  Check,
  Loader2,
  Server,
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
    saved?.domains || ["baseline", "port"];
  const [edited, setCandidate] = useState<S["FabricPlanCandidate"] | null>(
    null,
  );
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
                ? { ...old, ...a }
                : a;
            }),
          },
        },
      };
    });
    save.reset();
  };
  const configurationLink = (
    id?: string,
    revision?: number,
    group?: string,
  ) => {
    const p = new URLSearchParams(params);
    if (id && revision) {
      p.set("plan_profile", id);
      if (group) p.set("plan_group", group);
      p.set("profile_revision", String(revision));
      p.set("plan_revision", String(plan?.revision || 0));
    }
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
        <div className="flex flex-wrap items-center justify-between gap-3 border-b p-5">
          <div className="flex items-center gap-3">
            <div className="rounded-lg bg-primary/10 p-2 text-primary">
              <Server className="size-5" />
            </div>
            <div>
              <h2 className="font-semibold">
                {scope.length} {w("台已选网络设备", "selected network devices")}
              </h2>
              <p className="mt-1 text-xs text-muted-foreground">
                {w(
                  "自动继承固定版本设备、型号、角色与已有工程信息",
                  "Uses fixed-version devices, models, roles and existing engineering information",
                )}
              </p>
            </div>
          </div>
          <Button variant="ghost" asChild>
            <Link to={fabricDestination("devices", params)}>
              {w("调整设备范围", "Change device scope")}
              <ArrowRight className="size-4" />
            </Link>
          </Button>
        </div>
        <div className="space-y-4 p-5">
          <div>
            <h3 className="text-sm font-semibold">
              {w("本次需要规划的配置域", "Configuration domains for this plan")}
            </h3>
            <div className="mt-3 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
              {(Object.keys(planDomainNames) as Domain[]).map((d) => (
                <label
                  key={d}
                  className={`flex cursor-pointer items-center gap-3 rounded-lg border p-4 transition-colors hover:bg-accent/40 focus-within:ring-2 focus-within:ring-ring ${domains.includes(d) ? "border-primary/40 bg-primary/5" : ""}`}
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
                "结合官方知识给出方案建议",
                "Include recommendations from approved official knowledge",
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
                  ? w("重新生成规划", "Generate again")
                  : w("生成网络规划", "Generate network plan")}
            </Button>
          </div>
        </div>
      </section>
      <ErrorNotice error={generate.error} />
      {background.task && (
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
      {generate.isPending && (
        <div
          role="status"
          className="flex items-center gap-3 rounded-xl border bg-card p-5 text-sm"
        >
          <Loader2 className="size-4 animate-spin" />
          {w(
            "正在匹配设备能力、现有配置方案与必要条件…",
            "Matching device capabilities, published profiles and prerequisites…",
          )}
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
              {w(
                "保存目标设置与设备范围，随后核查实际差异；此步不下发设备。",
                "Save the selected targets and scope, then review actual differences. No device commands are sent.",
              )}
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
