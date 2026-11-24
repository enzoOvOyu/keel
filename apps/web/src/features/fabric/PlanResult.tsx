import { useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Settings2, ChevronRight } from "lucide-react";
import { Link, useSearchParams } from "@/routing";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { ErrorNotice } from "../admin/common";
import { PlanTargetEditor } from "./PlanTargetEditor";
import { PlanReview } from "./PlanReview";
import {
  planningProfile,
  configurationFields,
  planDomainNames,
  roleName,
  type W,
} from "./planPresentation";
type S = components["schemas"];
export function PlanResult({
  candidate,
  plan,
  queryKey,
  w,
  can,
  choose,
  updateAssignment,
  configurationLink,
}: {
  workspace: S["FabricWorkspace"];
  candidate: S["FabricPlanCandidate"] | null;
  plan?: S["FabricPlan"];
  queryKey: unknown[];
  w: W;
  can: boolean;
  choose: (key: string, value: string) => void;
  updateAssignment: (value: S["FabricPlanAssignment"]) => void;
  configurationLink: () => string;
}) {
  const [params, setParams] = useSearchParams();
  const active = candidate?.plan || plan;
  const impl = active?.implementation;
  const [editing, setEditing] = useState<string | null>(null);
  const candidateProfiles = new Map(
    (candidate?.decisions || []).flatMap((d) =>
      d.options.map((p) => [`${p.profile_id}:${p.revision}`, p] as const),
    ),
  );
  const refs = [
    ...new Map(
      (impl?.assignments || []).map((a) => [
        `${a.profile_id}:${a.profile_revision}`,
        a,
      ]),
    ).values(),
  ].filter(
    (a) => !candidateProfiles.has(`${a.profile_id}:${a.profile_revision}`),
  );
  const queries = useQueries({
    queries: refs.map((a) => ({
      queryKey: [
        ...queryKey,
        "fixed-plan-profile",
        a.profile_id,
        a.profile_revision,
      ],
      queryFn: ({ signal }: { signal: AbortSignal }) =>
        api
          .GET("/fabric/configuration/profiles/{profile_id}", {
            signal,
            params: {
              path: { profile_id: a.profile_id },
              query: { revision: a.profile_revision },
            },
          })
          .then(unwrap),
      retry: false,
    })),
  });
  const profiles = candidateProfiles;
  for (const q of queries)
    if (q.data) profiles.set(`${q.data.profile_id}:${q.data.revision}`, q.data);
  if (!active || !impl) return null;
  const focusedFinding = impl.implementation_review?.checks.find(
    (v) => v.code === params.get("plan_check"),
  );
  const setFinding = (
    code?: S["FabricPlanFinding"]["code"],
    domain?: S["FabricPlanDecision"]["domain"],
  ) => {
    setParams(
      (p) => {
        if (code && code !== p.get("plan_check")) {
          p.set("plan_check", code);
          if (domain && impl.domains.includes(domain))
            p.set("plan_domain", domain);
        } else {
          p.delete("plan_check");
        }
        return p;
      },
      { replace: true },
    );
  };
  const assignment = impl.assignments.find((a) => a.decision_key === editing);
  const editProfile = assignment
    ? profiles.get(`${assignment.profile_id}:${assignment.profile_revision}`)
    : undefined;
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <h2 className="text-base font-semibold">
          {w("配置方案", "Configuration plan")}
        </h2>
        <Badge variant="outline">
          {candidate ? w("待确认", "Draft") : w("已确认", "Confirmed")} ·{" "}
          {impl.target_asset_ids.length}
          {w(" 台设备", " devices")}
        </Badge>
      </div>
      <ErrorNotice error={queries.find((q) => q.error)?.error} />
      {impl.implementation_review && (
        <PlanReview
          implementation={impl}
          focused={focusedFinding?.code}
          onFinding={setFinding}
          w={w}
        />
      )}
      {!impl.implementation_review && impl.ai_status === "unavailable" && (
        <p role="status" className="text-sm text-warning">
          {impl.ai_message}
        </p>
      )}
      <Tabs
        value={
          impl.domains.find((d) => d === params.get("plan_domain")) ||
          impl.domains[0]
        }
        onValueChange={(v) =>
          setParams(
            (p) => {
              p.set("plan_domain", v);
              p.delete("plan_check");
              return p;
            },
            { replace: true },
          )
        }
      >
        <TabsList className="mb-3 h-auto flex-wrap justify-start">
          {impl.domains.map((d) => (
            <TabsTrigger value={d} key={d}>
              {w(...planDomainNames[d])}
            </TabsTrigger>
          ))}
        </TabsList>
        {impl.domains.map((domain) => {
          const allGroups = impl.assignments.filter((a) => a.domain === domain);
          const included = (ids: string[]) =>
            !focusedFinding ||
            ids.some((id) => focusedFinding.asset_ids.includes(id));
          const groups = allGroups.filter((a) => included(a.asset_ids));
          const applicable =
            impl.domain_scopes?.[domain] || impl.target_asset_ids;
          const missing = applicable.filter(
            (id) =>
              included([id]) &&
              !allGroups.some((a) => a.asset_ids.includes(id)),
          ).length;
          return (
            <TabsContent
              value={domain}
              key={domain}
              className="overflow-hidden rounded-xl border bg-card"
            >
              <div className="flex items-center justify-between border-b bg-muted/15 px-5 py-4">
                <h3 className="font-medium">{w(...planDomainNames[domain])}</h3>
                <span className="text-xs text-muted-foreground">
                  {applicable.length}
                  {w(" 台适用设备", " applicable devices")}
                </span>
              </div>
              <div className="divide-y">
                {groups.map((a) => {
                  const source = profiles.get(
                    `${a.profile_id}:${a.profile_revision}`,
                  );
                  const effective = source
                    ? planningProfile(source, a)
                    : undefined;
                  const fields = effective
                    ? configurationFields(effective, w)
                    : [];
                  const context =
                    impl.network_context?.groups.filter((g) =>
                      g.asset_ids.some((id) => a.asset_ids.includes(id)),
                    ) || [];
                  const roles = [...new Set(context.flatMap((g) => g.roles))]
                    .map((role) => roleName(role, w))
                    .join(" / ");
                  const models = [
                    ...new Set(
                      context.map((g) => g.model_name).filter(Boolean),
                    ),
                  ].join(" / ");
                  const planes = [
                    ...new Set(
                      context.map((g) => g.plane_name).filter(Boolean),
                    ),
                  ].join(" / ");
                  const advice = impl.advice.find(
                    (v) => v.decision_key === a.decision_key,
                  );
                  const choices =
                    candidate?.decisions.find(
                      (d) => d.decision_key === a.decision_key,
                    )?.options || [];
                  const hasTarget =
                    fields.length > 0 ||
                    a.hostname_from_device_name ||
                    a.device_targets?.some((t) => t.configuration);
                  return (
                    <article key={a.decision_key} className="p-5">
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div>
                          <p className="text-sm font-medium">
                            {planes && `${planes} · `}
                            {roles ||
                              w("适用设备", "Applicable devices")} ·{" "}
                            {a.asset_ids.length}
                            {w(" 台", " devices")}
                          </p>
                          {models && (
                            <p className="mt-1 text-xs text-muted-foreground">
                              {models}
                            </p>
                          )}
                        </div>
                        {can && source && (
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() => setEditing(a.decision_key)}
                          >
                            <Settings2 className="size-3.5" />
                            {w("编辑参数", "Edit parameters")}
                          </Button>
                        )}
                      </div>
                      {hasTarget ? (
                        <dl className="mt-4 grid gap-x-8 gap-y-3 sm:grid-cols-2 xl:grid-cols-3">
                          {a.hostname_from_device_name && (
                            <div>
                              <dt className="text-xs text-muted-foreground">
                                {w("主机名", "Hostname")}
                              </dt>
                              <dd className="mt-1 text-sm">
                                {w(
                                  "采用各设备登记名",
                                  "Use each registered device name",
                                )}
                              </dd>
                            </div>
                          )}
                          {fields.map((field, i) => (
                            <div key={i}>
                              <dt className="text-xs text-muted-foreground">
                                {field.label}
                              </dt>
                              <dd className="mt-1 break-words text-sm font-medium">
                                {field.value}
                              </dd>
                            </div>
                          ))}
                          {!!a.device_targets?.length && (
                            <div>
                              <dt className="text-xs text-muted-foreground">
                                {w("逐设备参数", "Device overrides")}
                              </dt>
                              <dd className="mt-1 text-sm">
                                {a.device_targets.length}
                                {w(
                                  " 台已单独设置",
                                  " devices configured individually",
                                )}
                              </dd>
                            </div>
                          )}
                        </dl>
                      ) : (
                        <p className="mt-3 text-sm text-warning">
                          {w(
                            "待补充本组实施参数",
                            "Implementation parameters are needed for this group",
                          )}
                        </p>
                      )}
                      {a.port_selection_source === "confirmed_connections" && (
                        <p className="mt-3 text-xs text-muted-foreground">
                          {w(
                            "应用端口：已登记端接的本地端口",
                            "Ports: local endpoints of registered connections",
                          )}
                        </p>
                      )}
                      {advice && (
                        <details className="mt-4 text-xs text-muted-foreground">
                          <summary className="w-fit cursor-pointer">
                            {w("方案建议与依据", "Recommendation & rationale")}
                          </summary>
                          <p className="mt-2 max-w-4xl leading-relaxed">
                            {advice.recommendation}
                          </p>
                          {impl.references
                            .filter((ref) =>
                              advice.knowledge_chunk_ids.includes(ref.chunk_id),
                            )
                            .map((ref) => (
                              <p key={ref.chunk_id} className="mt-1">
                                {ref.title}
                                {ref.section && ` · ${ref.section}`}
                              </p>
                            ))}
                        </details>
                      )}
                      <details className="mt-3 text-xs text-muted-foreground">
                        <summary className="w-fit cursor-pointer">
                          {w("配置来源", "Configuration source")}
                        </summary>
                        <div className="mt-2 flex flex-wrap items-center gap-3">
                          <span>
                            {source?.name || a.profile_name} · r
                            {a.profile_revision}
                          </span>
                          {can && candidate && choices.length > 1 && (
                            <Select
                              value={`${a.profile_id}:${a.profile_revision}`}
                              onValueChange={(v) => choose(a.decision_key, v)}
                            >
                              <SelectTrigger className="w-72">
                                <SelectValue />
                              </SelectTrigger>
                              <SelectContent>
                                {choices.map((p) => (
                                  <SelectItem
                                    key={`${p.profile_id}:${p.revision}`}
                                    value={`${p.profile_id}:${p.revision}`}
                                  >
                                    {p.name} · r{p.revision}
                                  </SelectItem>
                                ))}
                              </SelectContent>
                            </Select>
                          )}
                        </div>
                      </details>
                    </article>
                  );
                })}
                {candidate?.decisions
                  .filter(
                    (d) =>
                      d.domain === domain &&
                      d.applicability !== "not_applicable" &&
                      included(d.asset_ids) &&
                      !allGroups.some((a) => a.decision_key === d.decision_key),
                  )
                  .map((d) => (
                    <article key={d.decision_key} className="space-y-3 p-5">
                      <p className="text-sm font-medium">
                        {roleName(d.role, w)} ·{" "}
                        {d.model_name || w("型号未登记", "Model not recorded")}{" "}
                        · {d.asset_ids.length}
                        {w(" 台", " devices")}
                      </p>
                      {d.options.length > 0 ? (
                        <Select
                          disabled={!can}
                          onValueChange={(v) => choose(d.decision_key, v)}
                        >
                          <SelectTrigger
                            className="max-w-md"
                            aria-label={w(
                              "选择配置方案",
                              "Choose configuration strategy",
                            )}
                          >
                            <SelectValue
                              placeholder={w(
                                "选择配置方案",
                                "Choose configuration strategy",
                              )}
                            />
                          </SelectTrigger>
                          <SelectContent>
                            {d.options.map((p) => (
                              <SelectItem
                                key={`${p.profile_id}:${p.revision}`}
                                value={`${p.profile_id}:${p.revision}`}
                              >
                                {p.name} · r{p.revision}
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      ) : (
                        <p className="text-sm text-warning">
                          {w(
                            "当前没有兼容的配置方案",
                            "No compatible configuration strategy is available",
                          )}
                        </p>
                      )}
                      {d.requirements.length > 0 && (
                        <ul className="space-y-1 text-sm text-muted-foreground">
                          {d.requirements.map((r, i) => (
                            <li key={i}>{r}</li>
                          ))}
                        </ul>
                      )}
                    </article>
                  ))}
                {missing > 0 && (
                  <p className="px-5 py-4 text-sm text-warning">
                    {missing}
                    {w(
                      " 台设备尚未确定本类配置方案",
                      " devices have no strategy for this module",
                    )}
                  </p>
                )}
                {!applicable.length && (
                  <p className="p-5 text-sm text-muted-foreground">
                    {w(
                      "当前设备范围不适用",
                      "Not applicable to the current device scope",
                    )}
                  </p>
                )}
              </div>
            </TabsContent>
          );
        })}
      </Tabs>
      {!candidate && (
        <div className="flex justify-end">
          <Button asChild>
            <Link to={configurationLink()}>
              {w("编制设备命令", "Prepare device commands")}
              <ChevronRight className="size-4" />
            </Link>
          </Button>
        </div>
      )}
      <Sheet
        open={!!assignment && !!editProfile}
        onOpenChange={(v) => {
          if (!v) setEditing(null);
        }}
      >
        <SheetContent className="overflow-y-auto sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle>
              {assignment ? w(...planDomainNames[assignment.domain]) : ""}
            </SheetTitle>
            <SheetDescription>
              {assignment?.asset_ids.length}
              {w(" 台设备", " devices")}
            </SheetDescription>
          </SheetHeader>
          {assignment && editProfile && (
            <div className="p-6">
              <PlanTargetEditor
                key={assignment.decision_key}
                assignment={assignment}
                profile={editProfile}
                plan={active as S["FabricPlan"]}
                queryKey={queryKey}
                w={w}
                onSave={(value) => {
                  updateAssignment(value);
                  setEditing(null);
                }}
              />
            </div>
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
