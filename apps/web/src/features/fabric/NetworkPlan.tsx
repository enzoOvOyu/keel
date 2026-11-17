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
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { fabricDestination } from "./navigation";
type S = components["schemas"];
type Domain = S["FabricGeneratePlan"]["domains"][number];
type W = (z: string, e: string) => string;
export const planDomainNames: Record<Domain, [string, string]> = {
  baseline: ["基础初始化", "Baseline"],
  port: ["端口策略", "Port policy"],
  routing: ["Underlay / 路由", "Underlay / routing"],
  roce: ["RoCE / 无损策略", "RoCE / lossless"],
};
export function profileSummary(p: S["FabricConfigProfile"], w: W) {
  const c = p.target;
  if (p.domain === "baseline") {
    const b = c.baseline;
    return (
      [
        b?.timezone,
        b?.dns_servers?.length ? `DNS ${b.dns_servers.join(", ")}` : "",
        b?.ntp_servers?.length ? `NTP ${b.ntp_servers.join(", ")}` : "",
      ]
        .filter(Boolean)
        .join(" · ") ||
      w(
        "设备基础配置；准备时展开具体目标",
        "Device baseline; targets expanded during preparation",
      )
    );
  }
  if (p.domain === "port") {
    const d = p.port_defaults;
    return (
      [d?.speed, d?.mtu ? `MTU ${d.mtu}` : "", d?.fec ? `FEC ${d.fec}` : ""]
        .filter(Boolean)
        .join(" · ") ||
      w("按登记端口应用策略", "Apply policy to registered ports")
    );
  }
  if (p.domain === "routing") {
    const r = c.routing;
    return r
      ? `VRF ${r.vrf} · ASN ${r.local_asn} · ${r.peers.length} ${w("个邻居", "peers")}`
      : w(
          "核对 ASN、接口地址和邻居参数",
          "Review ASN, interface addresses and peers",
        );
  }
  const r = c.roce;
  return r
    ? `${r.mode} · PFC ${(r.pfc_priorities || []).join(", ")} · ECN ${r.ecn_enabled ? w("启用", "on") : w("关闭", "off")}`
    : w(
        "核对 ASIC / NOS 与无损参数",
        "Review ASIC / NOS and lossless settings",
      );
}
function assignments(
  decisions: S["FabricPlanDecision"][],
): S["FabricPlanAssignment"][] {
  return decisions.flatMap((d) => {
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
    saved?.domains || ["baseline"];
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
            assignments: assignments(decisions),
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
      {candidate && result && (
        <section className="space-y-4">
          <header className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold">
                {w(
                  "规划候选 · 待确认",
                  "Plan candidate · awaiting confirmation",
                )}
              </h2>
              <p className="mt-1 text-sm text-muted-foreground">
                {result.summary}
              </p>
            </div>
            <Badge variant="outline">
              {result.assignments.length} / {candidate.decisions.length}{" "}
              {w("组已匹配", "groups matched")}
            </Badge>
          </header>
          {result.ai_status === "unavailable" && (
            <p
              role="status"
              className="rounded-lg border border-warning/30 bg-warning/5 p-3 text-sm"
            >
              {result.ai_message ||
                w(
                  "AI 暂不可用，仍可手动选择并保存。",
                  "AI unavailable; manual selection and saving remain available.",
                )}
            </p>
          )}
          <div className="grid gap-4 xl:grid-cols-2">
            {candidate.decisions.map((d) => {
              const p = d.options.find(
                (p) =>
                  p.profile_id === d.selected_profile_id &&
                  p.revision === d.selected_profile_revision,
              );
              const advice = result.advice.find(
                (a) => a.decision_key === d.decision_key,
              );
              return (
                <article
                  key={d.decision_key}
                  className="space-y-4 rounded-xl border bg-card p-5"
                >
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <h3 className="font-semibold">
                        {w(...planDomainNames[d.domain])}
                      </h3>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {d.model_name || w("型号未关联", "Model not bound")} ·{" "}
                        {d.role || w("角色待核查", "Role to review")} ·{" "}
                        {d.asset_ids.length} {w("台", "devices")}
                      </p>
                    </div>
                    <Badge
                      variant={
                        d.selection_source === "unresolved"
                          ? "outline"
                          : "secondary"
                      }
                    >
                      {d.selection_source === "ai"
                        ? w("AI 建议", "AI recommendation")
                        : d.selection_source === "unique"
                          ? w("唯一适用方案", "Unique matching profile")
                          : d.selection_source === "user"
                            ? w("已选择", "Selected")
                            : w("待完善", "Needs input")}
                    </Badge>
                  </div>
                  <Select
                    disabled={!can || !d.options.length}
                    value={p ? `${p.profile_id}:${p.revision}` : "none"}
                    onValueChange={(v) => choose(d.decision_key, v)}
                  >
                    <SelectTrigger
                      aria-label={`${w(...planDomainNames[d.domain])} ${d.model_name || ""} ${d.role || ""}`}
                    >
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="none">
                        {d.options.length
                          ? w("暂不指定方案", "Leave unassigned")
                          : w(
                              "暂无适用的已发布配置方案",
                              "No compatible published profile",
                            )}
                      </SelectItem>
                      {d.options.map((p) => (
                        <SelectItem
                          key={p.profile_id}
                          value={`${p.profile_id}:${p.revision}`}
                        >
                          {p.name} · r{p.revision}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {p && <p className="text-sm">{profileSummary(p, w)}</p>}
                  {advice && (
                    <div className="flex gap-2 rounded-lg bg-primary/5 p-3 text-sm">
                      <Sparkles className="mt-0.5 size-4 shrink-0 text-primary" />
                      <p>{advice.recommendation}</p>
                    </div>
                  )}
                  <details className="border-t pt-3">
                    <summary className="cursor-pointer text-xs font-medium text-muted-foreground">
                      {w(
                        "实施前需要确认的内容",
                        "Review before implementation",
                      )}
                    </summary>
                    <ul className="mt-3 list-disc space-y-2 pl-4 text-xs text-muted-foreground">
                      {d.requirements.map((text, i) => (
                        <li key={i}>{text}</li>
                      ))}
                    </ul>
                  </details>
                </article>
              );
            })}
          </div>
          <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border bg-card p-4">
            <p className="max-w-2xl text-sm text-muted-foreground">
              {w(
                "确认后仅保存 Fabric 方案版本；未匹配的配置域保留为待完善项，不会执行设备配置。",
                "Confirmation saves a Fabric plan revision only. Unassigned domains remain pending; no device configuration is executed.",
              )}
            </p>
            <Button
              disabled={save.isPending || !can}
              onClick={() => save.mutate()}
            >
              {save.isPending ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Check className="size-4" />
              )}
              {w("确认保存规划", "Confirm and save plan")}
            </Button>
          </div>
          <ErrorNotice error={save.error} />
        </section>
      )}
      {!candidate && saved && (
        <section className="space-y-4 rounded-xl border bg-card p-5">
          <div className="flex items-center justify-between gap-3">
            <div>
              <h2 className="font-semibold">
                {w("已确认的网络规划", "Confirmed network plan")} · r
                {plan?.revision}
              </h2>
              <p className="mt-2 text-sm text-muted-foreground">
                {saved.summary}
              </p>
            </div>
            <Check className="size-5 text-success" />
          </div>
          {saved.cmdb_revision_id !== workspace.cmdb_revision_id && (
            <p className="text-sm text-warning">
              {w(
                "输入版本已改变；旧方案保留，请为当前范围重新生成。",
                "Input changed. The original plan is preserved; regenerate for the current scope.",
              )}
            </p>
          )}
          {selected.length > 0 &&
            JSON.stringify([...selected].sort()) !==
              JSON.stringify([...saved.target_asset_ids].sort()) && (
              <p className="rounded-lg border p-3 text-sm text-muted-foreground">
                {w(
                  "当前选择与此已保存方案的范围不同。重新生成并确认后才会替换；下面入口仍对应已保存方案中的设备。",
                  "The current selection differs from this saved plan. Regenerate and confirm to replace it; the actions below still use the saved device scopes.",
                )}
              </p>
            )}
          {saved.assignments.map((a) => (
            <div
              key={a.decision_key}
              className="flex flex-wrap items-center justify-between gap-3 border-t py-3"
            >
              <div>
                <p className="text-sm font-medium">
                  {w(...planDomainNames[a.domain])} · {a.profile_name}{" "}
                  <span className="text-xs text-muted-foreground">
                    r{a.profile_revision}
                  </span>
                </p>
                <p className="mt-1 text-xs text-muted-foreground">
                  {a.asset_ids.length}{" "}
                  {w(
                    "台设备 · 精确方案版本",
                    "devices · pinned profile revision",
                  )}
                </p>
              </div>
              {saved.cmdb_revision_id !== workspace.cmdb_revision_id ? (
                <Button variant="outline" size="sm" disabled>
                  {w("进入配置准备", "Prepare configuration")}
                  <ArrowRight className="size-4" />
                </Button>
              ) : (
                <Button variant="outline" size="sm" asChild>
                  <Link
                    to={configurationLink(
                      a.profile_id,
                      a.profile_revision,
                      a.decision_key,
                    )}
                  >
                    {w("进入配置准备", "Prepare configuration")}
                    <ArrowRight className="size-4" />
                  </Link>
                </Button>
              )}
            </div>
          ))}
          {!saved.assignments.length && (
            <p className="rounded-lg bg-muted/30 p-4 text-sm">
              {w(
                "规划范围和配置域已保存；尚无适用配置方案，请先在配置与核查中补充方案。",
                "Scope and domains saved. Add a compatible profile in Configuration before preparing changes.",
              )}
            </p>
          )}
          <Button variant="ghost" asChild>
            <Link to={configurationLink()}>
              {w("配置与核查", "Configuration")}
              <ArrowRight className="size-4" />
            </Link>
          </Button>
        </section>
      )}
    </div>
  );
}
