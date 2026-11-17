import { useState } from "react";
import { useQueries, useQuery } from "@tanstack/react-query";
import {
  ArrowRight,
  Check,
  ChevronRight,
  Network,
  Settings2,
  Sparkles,
  TriangleAlert,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { PlanTargetEditor } from "./PlanTargetEditor";
import { PlanDeviceDetails } from "./PlanDeviceDetails";
import {
  configurationFields,
  planningProfile,
  mergePlanConfiguration,
  decisionGaps,
  planDomainNames,
  profileSummary,
  roleName,
  type W,
} from "./planPresentation";
type S = components["schemas"];
type Profile = S["FabricConfigProfile"];
type Decision = S["FabricPlanDecision"];
export function PlanResult({
  workspace,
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
  configurationLink: (id?: string, revision?: number, group?: string) => string;
}) {
  const active = candidate?.plan || plan;
  const impl = active?.implementation;
  const [tab, setTab] = useState("targets");
  const [adopted, setAdopted] = useState<string[]>([]);
  const [group, setGroup] = useState("");
  const [page, setPage] = useState(0);
  const [selection, setSelection] = useState<
    | { device: S["CmdbAsset"] }
    | { decision: Decision }
    | { target: Decision }
    | null
  >(null);
  const refs = [
    ...new Map(
      (candidate?.decisions.length ? [] : impl?.assignments || []).map((a) => [
        `${a.profile_id}:${a.profile_revision}`,
        a,
      ]),
    ).values(),
  ];
  const profiles = useQueries({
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
  const profileMap = new Map<string, Profile>();
  for (const d of candidate?.decisions || [])
    for (const p of d.options)
      profileMap.set(`${p.profile_id}:${p.revision}`, p);
  for (const q of profiles)
    if (q.data)
      profileMap.set(`${q.data.profile_id}:${q.data.revision}`, q.data);
  const profileFor = (id?: string | null, rev?: number | null) =>
    profileMap.get(`${id}:${rev}`);
  const contextByAsset = new Map<string, S["FabricPlanNetworkGroup"][]>();
  for (const g of impl?.network_context?.groups || [])
    for (const id of g.asset_ids) {
      const memberships = contextByAsset.get(id) || [];
      memberships.push(g);
      contextByAsset.set(id, memberships);
    }
  const decisions: Decision[] =
    (candidate?.decisions.length ? candidate.decisions : undefined) ||
    impl?.assignments.map((a) => {
      const memberships = a.asset_ids.flatMap(
        (id) => contextByAsset.get(id) || [],
      );
      const roles = [...new Set(memberships.flatMap((g) => g.roles))];
      const models = [
        ...new Set(memberships.map((g) => g.model_name).filter(Boolean)),
      ];
      const p = profileFor(a.profile_id, a.profile_revision);
      return {
        decision_key: a.decision_key,
        domain: a.domain,
        asset_ids: a.asset_ids,
        model_name: models.join(" / ") || null,
        role: roles.join(" / ") || null,
        options: p ? [p] : [],
        selected_profile_id: a.profile_id,
        selected_profile_revision: a.profile_revision,
        selection_source: "user",
        requirements: [],
      };
    }) ||
    [];
  const ids = [
    ...(impl?.network_context?.groups.find((g) => g.group_ref === group)
      ?.asset_ids ||
      impl?.target_asset_ids ||
      []),
  ].sort();
  const pageIds = ids.slice(page * 40, (page + 1) * 40);
  const sameInput =
    !!active &&
    active.workspace_revision === workspace.revision &&
    impl?.cmdb_revision_id === workspace.cmdb_revision_id;
  const devices = useQuery({
    queryKey: [
      ...queryKey,
      "network-plan-result-devices",
      workspace.cmdb_revision_id,
      pageIds,
    ],
    enabled: sameInput && pageIds.length > 0,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: pageIds.join(","), limit: 40 } },
        })
        .then(unwrap),
    retry: false,
  });
  const exactDevices =
    devices.data?.workspace_revision === active?.workspace_revision
      ? devices.data
      : undefined;
  if (!impl || !active) return null;
  const groups = impl.network_context?.groups;
  const selectedProfile = (d: Decision, assetId?: string) => {
    const p = profileFor(d.selected_profile_id, d.selected_profile_revision);
    return p
      ? planningProfile(
          p,
          impl.assignments.find((a) => a.decision_key === d.decision_key),
          assetId,
        )
      : undefined;
  };
  const targetText = (d: Decision, assetId?: string) => {
    const p = selectedProfile(d, assetId);
    const assignment = impl.assignments.find(
      (a) => a.decision_key === d.decision_key,
    );
    if (d.applicability === "not_applicable")
      return w("此网络无需该配置", "Not applicable to this network");
    if (assignment?.hostname_from_device_name && !p?.target.baseline?.hostname)
      return assetId && exactDevices?.items.find((a) => a.ci_id === assetId)
        ? `${w("主机名", "Hostname")}: ${exactDevices.items.find((a) => a.ci_id === assetId)!.display_name}`
        : w("各设备登记名 → 主机名", "Registered name → hostname");
    return p
      ? profileSummary(p, w)
      : d.selected_profile_id
        ? resolving
          ? w("正在读取固定目标参数", "Reading pinned target settings")
          : w("目标参数未能读取", "Target settings could not be read")
        : w("尚未确定目标设置", "Target settings not selected");
  };
  const resolving = profiles.some((p) => p.isPending);
  const missing = (resolving ? [] : decisions).flatMap((d) => {
    const a = impl.assignments.find((a) => a.decision_key === d.decision_key);
    const own = new Map(a?.device_targets?.map((t) => [t.asset_id, t]) || []);
    const portAssets = new Set(
      active.port_intents?.map((p) => p.asset_id) || [],
    );
    return decisionGaps(d, selectedProfile(d), w, {
      ports:
        a?.port_selection_source === "confirmed_connections" ||
        d.asset_ids.every(
          (id) =>
            own.get(id)?.port_ids?.length ||
            own.get(id)?.configuration?.ports?.length ||
            portAssets.has(id),
        ),
      hostname:
        !!a?.hostname_from_device_name ||
        d.asset_ids.every(
          (id) => !!own.get(id)?.configuration?.baseline?.hostname,
        ),
      routerId: d.asset_ids.every(
        (id) => !!own.get(id)?.configuration?.routing?.router_id,
      ),
    }).map((message) => ({ key: d.decision_key, message, decision: d }));
  });
  const unassigned = impl.domains.flatMap((domain) => {
    const assigned = new Set(
      impl.assignments
        .filter((a) => a.domain === domain)
        .flatMap((a) => a.asset_ids),
    );
    const count = (
      impl.domain_scopes?.[domain] || impl.target_asset_ids
    ).filter((id) => !assigned.has(id)).length;
    return count ? [{ domain, count }] : [];
  });
  const targetsByAsset = new Map<string, Decision[]>();
  for (const d of decisions)
    for (const id of d.asset_ids) {
      const values = targetsByAsset.get(id) || [];
      values.push(d);
      targetsByAsset.set(id, values);
    }
  const groupsByAsset = new Map<string, NonNullable<typeof groups>[number]>();
  for (const g of groups || [])
    for (const id of g.asset_ids) groupsByAsset.set(id, g);
  const targetFor = (id: string) => targetsByAsset.get(id) || [];
  const decisionTitle = (d: Decision) =>
    `${w(...planDomainNames[d.domain])} · ${d.model_name || roleName(d.role, w)} · ${d.asset_ids.length} ${w("台", "devices")}`;
  return (
    <section className="space-y-5">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="mb-1 flex items-center gap-2">
            <Badge variant={candidate ? "outline" : "secondary"}>
              {candidate
                ? w("待确认", "Awaiting confirmation")
                : w("已确认", "Confirmed")}
            </Badge>
            {!candidate && plan && (
              <span className="text-xs text-muted-foreground">
                r{plan.revision}
              </span>
            )}
          </div>
          <h2 className="text-xl font-semibold">
            {w("网络实施方案", "Network implementation plan")}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {impl.target_asset_ids.length} {w("台设备", "devices")} ·{" "}
            {impl.domains.map((d) => w(...planDomainNames[d])).join(" / ")}
          </p>
        </div>
        <Button variant="outline" onClick={() => setTab("decisions")}>
          <TriangleAlert className="size-4" />
          {w("需要决定", "Decisions")}{" "}
          {missing.length + (candidate ? 0 : unassigned.length)}
        </Button>
      </header>
      {impl.ai_status === "unavailable" && (
        <p
          role="status"
          className="rounded-lg border border-warning/30 bg-warning/5 px-4 py-3 text-sm"
        >
          {impl.ai_message ||
            w(
              "AI建议未完成，已保留确定的工程信息和目标。",
              "AI advice unavailable; confirmed inputs and targets are retained.",
            )}
        </p>
      )}
      {!!impl.advice.length && (
        <section className="rounded-xl border bg-card p-5">
          <h3 className="mb-3 flex items-center gap-2 text-sm font-semibold">
            <Sparkles className="size-4 text-primary" />
            {w("AI 实施建议", "AI implementation proposals")}
          </h3>
          <div className="space-y-3">
            {impl.advice.map((advice) => {
              const a = impl.assignments.find(
                (a) => a.decision_key === advice.decision_key,
              );
              const source = a
                ? profileFor(a.profile_id, a.profile_revision)
                : undefined;
              const prepared =
                !!a &&
                (!advice.configuration_suggestion ||
                  JSON.stringify(
                    mergePlanConfiguration(
                      a.configuration || {},
                      advice.configuration_suggestion,
                    ),
                  ) === JSON.stringify(a.configuration || {})) &&
                (!advice.port_defaults_suggestion ||
                  Object.entries(advice.port_defaults_suggestion).every(
                    ([key, value]) =>
                      JSON.stringify(
                        a.port_defaults?.[key as keyof S["FabricPortSettings"]],
                      ) === JSON.stringify(value),
                  )) &&
                (!advice.hostname_from_device_name_suggestion ||
                  !!a.hostname_from_device_name) &&
                (!advice.port_selection_source_suggestion ||
                  a.port_selection_source ===
                    advice.port_selection_source_suggestion);
              const fields = source
                ? configurationFields(
                    {
                      ...source,
                      target: advice.configuration_suggestion || {},
                      port_defaults: advice.port_defaults_suggestion,
                    },
                    w,
                  )
                : [];
              return (
                <div
                  key={advice.decision_key}
                  className="flex flex-wrap items-start justify-between gap-3 border-t pt-3"
                >
                  <div className="min-w-0 flex-1">
                    <p className="text-sm">{advice.recommendation}</p>
                    {fields.length > 0 && (
                      <p className="mt-2 text-xs text-muted-foreground">
                        {fields
                          .map((f) => `${f.label}: ${f.value}`)
                          .join(" · ")}
                      </p>
                    )}
                  </div>
                  {prepared &&
                    (advice.configuration_suggestion ||
                      advice.port_defaults_suggestion ||
                      advice.hostname_from_device_name_suggestion ||
                      advice.port_selection_source_suggestion) && (
                      <span className="text-xs text-muted-foreground">
                        {w("已编入规划", "Included in plan")}
                      </span>
                    )}
                  {can &&
                    !prepared &&
                    a &&
                    (advice.configuration_suggestion ||
                      advice.port_defaults_suggestion ||
                      advice.hostname_from_device_name_suggestion ||
                      advice.port_selection_source_suggestion) && (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={adopted.includes(advice.decision_key)}
                        onClick={() => {
                          updateAssignment({
                            ...a,
                            inherit_profile_parameters: false,
                            ...(advice.hostname_from_device_name_suggestion
                              ? { hostname_from_device_name: true }
                              : {}),
                            ...(advice.port_selection_source_suggestion
                              ? {
                                  port_selection_source:
                                    advice.port_selection_source_suggestion,
                                }
                              : {}),
                            ...(advice.configuration_suggestion
                              ? {
                                  configuration: mergePlanConfiguration(
                                    a.configuration || {},
                                    advice.configuration_suggestion,
                                  ),
                                }
                              : {}),
                            ...(advice.port_defaults_suggestion
                              ? {
                                  port_defaults:
                                    advice.port_defaults_suggestion,
                                }
                              : {}),
                          });
                          setAdopted((ids) => [...ids, advice.decision_key]);
                        }}
                      >
                        {adopted.includes(advice.decision_key)
                          ? w("已加入规划", "Added to plan")
                          : w("采用参数建议", "Adopt proposed settings")}
                      </Button>
                    )}
                </div>
              );
            })}
          </div>
        </section>
      )}
      <section className="overflow-hidden rounded-xl border bg-card">
        <div className="flex items-center gap-2 border-b px-5 py-3">
          <Network className="size-4 text-primary" />
          <h3 className="text-sm font-semibold">
            {w("已有网络组织", "Inherited network organization")}
          </h3>
          <span className="ml-auto text-xs text-muted-foreground">
            {w("仅列当前实施范围", "Current implementation scope")}
          </span>
        </div>
        <div className="divide-y">
          {groups?.length ? (
            groups.map((g) => (
              <button
                type="button"
                key={g.group_ref}
                onClick={() => {
                  setGroup(group === g.group_ref ? "" : g.group_ref);
                  setPage(0);
                  setTab("targets");
                }}
                className={`flex w-full flex-wrap items-center gap-x-5 gap-y-2 px-5 py-3 text-left transition-colors hover:bg-accent/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${group === g.group_ref ? "bg-primary/5" : ""}`}
              >
                <span className="min-w-36 text-sm font-medium">
                  {g.plane_name ||
                    w("网络平面未登记", "Network plane not recorded")}
                </span>
                <span className="min-w-28 text-sm">
                  {roleName(g.roles.join(" / "), w)}
                </span>
                <span className="text-xs text-muted-foreground">
                  {g.model_name || w("型号未关联", "Model not bound")}
                </span>
                <span className="ml-auto flex items-center gap-4 text-xs">
                  <strong>
                    {g.asset_ids.length} {w("台", "devices")}
                  </strong>
                  <span>
                    {g.registered_ports} {w("登记端口", "ports")}
                  </span>
                  <span>
                    {g.connection_endpoint_count}{" "}
                    {w("连接端点", "endpoint incidences")}
                  </span>
                  <ChevronRight className="size-4" />
                </span>
              </button>
            ))
          ) : (
            <div className="px-5 py-4 text-sm text-muted-foreground">
              {w(
                "此历史方案未保存范围分组汇总；下方设备明细仍读取原固定输入，不凭名称重建网络。",
                "This historical plan has no saved grouping summary. Device details still use its fixed input; networks are not inferred from names.",
              )}
            </div>
          )}
        </div>
        {group && (
          <div className="border-t px-5 py-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setGroup("");
                setPage(0);
              }}
            >
              {w("显示全部实施设备", "Show all implementation devices")}
            </Button>
          </div>
        )}
      </section>
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList>
          <TabsTrigger value="targets">
            {w("设备与目标", "Devices and targets")}
          </TabsTrigger>
          <TabsTrigger value="decisions">
            {w("需要决定", "Decisions")}
          </TabsTrigger>
          <TabsTrigger value="next">
            {w("下一步实施", "Next steps")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="targets" className="space-y-4">
          <ErrorNotice error={devices.error} />
          {profiles.map((p, i) => (
            <ErrorNotice key={i} error={p.error} />
          ))}
          {!sameInput ? (
            <p className="rounded-lg border border-warning/30 p-4 text-sm">
              {w(
                "此方案属于早前工程输入，已保留目标配置；设备端口详情不会混用当前版本。",
                "This plan belongs to an earlier input. Targets are retained; device/port details will not mix revisions.",
              )}
            </p>
          ) : (
            <div className="overflow-hidden rounded-xl border bg-card">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="min-w-52">
                      {w("实施设备", "Device")}
                    </TableHead>
                    <TableHead>{w("网络 / 角色", "Network / role")}</TableHead>
                    <TableHead className="min-w-72">
                      {w("将采用的设置", "Proposed settings")}
                    </TableHead>
                    <TableHead>{w("后续动作", "Next action")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {devices.isPending ? (
                    <TableRow>
                      <TableCell colSpan={4}>
                        <Skeleton className="h-32" />
                      </TableCell>
                    </TableRow>
                  ) : (
                    exactDevices?.items.map((device) => {
                      const ds = targetFor(device.ci_id);
                      const prep = exactDevices.preparation?.find(
                        (p) => p.asset_id === device.ci_id,
                      );
                      const g = groups?.find((g) =>
                        g.asset_ids.includes(device.ci_id),
                      );
                      return (
                        <TableRow key={device.ci_id}>
                          <TableCell>
                            <button
                              onClick={() => setSelection({ device })}
                              className="text-left font-medium text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                            >
                              {device.display_name}
                            </button>
                            <p className="mt-1 text-xs text-muted-foreground">
                              {device.model_name ||
                                w("型号未关联", "Model not bound")}
                              {device.locations?.[0]?.rack_name
                                ? ` · ${device.locations[0].rack_name}`
                                : ""}
                            </p>
                          </TableCell>
                          <TableCell>
                            <p className="text-sm">
                              {g?.plane_name ||
                                prep?.inherited_plane ||
                                w("网络平面未登记", "Plane not recorded")}
                            </p>
                            <p className="mt-1 text-xs text-muted-foreground">
                              {roleName(
                                g?.roles.join(" / ") ||
                                  [
                                    ...new Set(
                                      ds.map((d) => d.role).filter(Boolean),
                                    ),
                                  ].join(" / ") ||
                                  prep?.inherited_role ||
                                  device.device_role,
                                w,
                              )}
                            </p>
                          </TableCell>
                          <TableCell className="space-y-2">
                            {ds.map((d) => {
                              return (
                                <div key={d.decision_key} className="text-sm">
                                  <span className="mr-2 font-medium">
                                    {w(...planDomainNames[d.domain])}
                                  </span>
                                  <span className="text-muted-foreground">
                                    {targetText(d, device.ci_id)}
                                  </span>
                                </div>
                              );
                            })}
                            {!ds.length && (
                              <span className="text-sm text-muted-foreground">
                                {w(
                                  "尚未确定本设备的目标设置",
                                  "No target settings selected for this device",
                                )}
                              </span>
                            )}
                          </TableCell>
                          <TableCell>
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => setSelection({ device })}
                            >
                              {w("查看端口与参数", "Ports and parameters")}
                              <ArrowRight className="size-3" />
                            </Button>
                          </TableCell>
                        </TableRow>
                      );
                    })
                  )}
                  {exactDevices && !exactDevices.items.length && (
                    <TableRow>
                      <TableCell
                        colSpan={4}
                        className="py-8 text-center text-muted-foreground"
                      >
                        {w(
                          "当前页没有可见设备",
                          "No visible devices on this page",
                        )}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
              <div className="flex items-center justify-between border-t px-4 py-3 text-xs text-muted-foreground">
                <span>
                  {w("本次实施范围", "Implementation scope")} {ids.length}{" "}
                  {w("台设备", "devices")} · {page * 40 + 1}–
                  {Math.min((page + 1) * 40, ids.length)}
                </span>
                <div className="flex gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={!page}
                    onClick={() => setPage((v) => v - 1)}
                  >
                    {w("上一页", "Previous")}
                  </Button>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={(page + 1) * 40 >= ids.length}
                    onClick={() => setPage((v) => v + 1)}
                  >
                    {w("下一页", "Next")}
                  </Button>
                </div>
              </div>
            </div>
          )}
          <div className="space-y-3 rounded-xl border bg-card p-5">
            <h3 className="text-sm font-semibold">
              {w("按用途组织的目标设置", "Targets by engineering purpose")}
            </h3>
            {decisions.map((d) => {
              const p = selectedProfile(d);
              return (
                <div
                  key={d.decision_key}
                  className="flex flex-wrap items-center justify-between gap-3 border-t pt-3"
                >
                  <div className="min-w-0">
                    <p className="text-sm font-medium">
                      {w(...planDomainNames[d.domain])} ·{" "}
                      {d.role
                        ? roleName(d.role, w)
                        : w("适用设备组", "Device group")}{" "}
                      · {d.asset_ids.length} {w("台", "devices")}
                    </p>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {p
                        ? profileSummary(p, w)
                        : w("目标待确认", "Target pending")}
                    </p>
                  </div>
                  <div className="flex gap-2">
                    {can && p && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => setSelection({ target: d })}
                      >
                        <Settings2 className="size-3.5" />
                        {w("编制实施参数", "Edit implementation settings")}
                      </Button>
                    )}
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setSelection({ decision: d })}
                    >
                      {w("方案依据", "Strategy reference")}
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        </TabsContent>
        <TabsContent value="decisions" className="space-y-3">
          {missing.map((item, i) => (
            <article
              key={`${item.key}:${i}`}
              className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-5"
            >
              <div>
                <h3 className="text-sm font-semibold">
                  {w(...planDomainNames[item.decision.domain])} ·{" "}
                  {item.decision.asset_ids.length} {w("台设备", "devices")}
                </h3>
                <p className="mt-2 text-sm">{item.message}</p>
              </div>
              <Button
                variant="outline"
                size="sm"
                onClick={() => setSelection({ decision: item.decision })}
              >
                {w("查看并决定", "Review and decide")}
              </Button>
            </article>
          ))}
          {!candidate &&
            unassigned.map((v) => (
              <article
                key={v.domain}
                className="rounded-xl border bg-card p-5 text-sm"
              >
                {w(...planDomainNames[v.domain])} · {v.count}{" "}
                {w(
                  "台设备尚未确定目标设置；可重新生成后确认。",
                  "devices have no target settings; regenerate and confirm.",
                )}
              </article>
            ))}
          {!!impl.network_context?.unclassified_plane_count && (
            <p className="rounded-lg border p-4 text-sm">
              {impl.network_context.unclassified_plane_count}{" "}
              {w(
                "台设备的网络平面尚未登记。基础初始化可继续；按平面实施前需补齐原规划。",
                "devices have no registered plane. Baseline can proceed; plane-specific implementation needs the original planning data.",
              )}
            </p>
          )}
          {impl.domains.includes("routing") &&
            !workspace.ip_plan_revision_id && (
              <p className="rounded-lg border p-4 text-sm">
                {w(
                  "当前输入未关联正式 IP 规划。需要 IP 地址/接口绑定的路由实施需先补齐该项，不影响其他配置域。",
                  "No formal IP plan is linked. Routing operations that require addresses/interface bindings need that input; other domains remain usable.",
                )}
              </p>
            )}
          {!missing.length && !unassigned.length && (
            <div className="rounded-xl border bg-card p-5 text-sm">
              <Check className="mb-2 size-5 text-success" />
              {w(
                "已确定方案来源；编制实施参数并确认后可生成设备命令。",
                "Strategy selected. Complete and confirm implementation settings to generate device commands.",
              )}
            </div>
          )}
        </TabsContent>
        <TabsContent value="next" className="space-y-3">
          {candidate ? (
            <div className="rounded-xl border bg-card p-5 text-sm">
              {w(
                "先确认下方实施方案，再进入设备差异核查。确认不会向设备下发配置。",
                "Confirm the plan below before preparing device differences. Confirmation sends no device commands.",
              )}
            </div>
          ) : (
            impl.assignments.map((a) => {
              const p = profileFor(a.profile_id, a.profile_revision);
              return (
                <article
                  key={a.decision_key}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-5"
                >
                  <div>
                    <h3 className="text-sm font-semibold">
                      {w(...planDomainNames[a.domain])} · {a.asset_ids.length}{" "}
                      {w("台设备", "devices")}
                    </h3>
                    <p className="mt-1 text-sm text-muted-foreground">
                      {p
                        ? profileSummary(p, w)
                        : w(
                            "正在读取固定目标设置",
                            "Reading pinned target settings",
                          )}
                    </p>
                    <p className="mt-2 text-xs text-muted-foreground">
                      {w(
                        "进入差异核查，不直接下发。",
                        "Prepare a difference review; no direct deployment.",
                      )}
                    </p>
                  </div>
                  {sameInput ? (
                    <Button variant="outline" asChild>
                      <Link
                        to={configurationLink(
                          a.profile_id,
                          a.profile_revision,
                          a.decision_key,
                        )}
                      >
                        {w("生成实施命令", "Generate implementation commands")}
                        <ArrowRight className="size-4" />
                      </Link>
                    </Button>
                  ) : (
                    <Button variant="outline" disabled>
                      {w("输入版本已变化", "Input version changed")}
                    </Button>
                  )}
                </article>
              );
            })
          )}
        </TabsContent>
      </Tabs>
      <Sheet
        open={!!selection}
        onOpenChange={(open) => {
          if (!open) setSelection(null);
        }}
      >
        <SheetContent className="overflow-y-auto sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle>
              {selection && "device" in selection
                ? selection.device.display_name
                : selection && "decision" in selection
                  ? decisionTitle(selection.decision)
                  : selection && "target" in selection
                    ? decisionTitle(selection.target)
                    : w("方案详情", "Plan details")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "查看已有登记信息、目标参数和需要决定的差异。",
                "Inspect registered inputs, target parameters and decisions.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-5 p-6">
            {selection &&
              "target" in selection &&
              (() => {
                const a = impl.assignments.find(
                  (a) => a.decision_key === selection.target.decision_key,
                );
                const p = profileFor(
                  selection.target.selected_profile_id,
                  selection.target.selected_profile_revision,
                );
                return a && p ? (
                  <PlanTargetEditor
                    key={a.decision_key}
                    assignment={a}
                    profile={p}
                    plan={active}
                    queryKey={queryKey}
                    w={w}
                    onSave={updateAssignment}
                  />
                ) : null;
              })()}
            {selection && "device" in selection && (
              <PlanDeviceDetails
                key={selection.device.ci_id}
                device={selection.device}
                workspace={workspace}
                profiles={targetFor(selection.device.ci_id)
                  .map((d) => selectedProfile(d, selection.device.ci_id))
                  .filter((p): p is Profile => !!p)}
                plan={active}
                queryKey={queryKey}
                w={w}
              />
            )}
            {selection &&
              "decision" in selection &&
              (() => {
                const d = selection.decision;
                const advice = impl.advice.find(
                  (a) => a.decision_key === d.decision_key,
                );
                return (
                  <>
                    <p className="text-sm text-muted-foreground">
                      {roleName(d.role, w)} · {d.asset_ids.length}{" "}
                      {w("台设备", "devices")}
                    </p>
                    {advice && (
                      <p className="flex gap-2 rounded-lg bg-primary/5 p-4 text-sm">
                        <Sparkles className="mt-0.5 size-4 shrink-0 text-primary" />
                        {advice.recommendation}
                      </p>
                    )}
                    {d.options.map((p) => (
                      <section
                        key={`${p.profile_id}:${p.revision}`}
                        className={`space-y-4 rounded-xl border p-4 ${p.profile_id === d.selected_profile_id && p.revision === d.selected_profile_revision ? "border-primary/40 bg-primary/5" : ""}`}
                      >
                        <div className="flex items-center justify-between gap-3">
                          <h3 className="text-sm font-semibold">
                            {w(...planDomainNames[d.domain])}
                          </h3>
                          {p.profile_id === d.selected_profile_id &&
                          p.revision === d.selected_profile_revision ? (
                            <Badge variant="secondary">
                              <Check className="mr-1 size-3" />
                              {w("当前目标", "Selected target")}
                            </Badge>
                          ) : (
                            candidate && (
                              <Button
                                variant="outline"
                                size="sm"
                                disabled={!can}
                                onClick={() => {
                                  choose(
                                    d.decision_key,
                                    `${p.profile_id}:${p.revision}`,
                                  );
                                  setSelection(null);
                                }}
                              >
                                {w("采用这组设置", "Use these settings")}
                              </Button>
                            )
                          )}
                        </div>
                        <dl className="space-y-3">
                          {configurationFields(p, w).map((field, i) => (
                            <div
                              key={i}
                              className="grid grid-cols-[minmax(100px,1fr)_2fr] gap-4 text-sm"
                            >
                              <dt className="text-muted-foreground">
                                {field.label}
                              </dt>
                              <dd className="break-words font-medium">
                                {field.value}
                              </dd>
                            </div>
                          ))}
                        </dl>
                        <details className="border-t pt-3 text-xs text-muted-foreground">
                          <summary className="cursor-pointer">
                            {w(
                              "配置依据与版本",
                              "Configuration reference and version",
                            )}
                          </summary>
                          <p className="mt-2">
                            {p.name} · r{p.revision} · {p.adapter} · NOS{" "}
                            {p.nos_version_prefix}
                          </p>
                        </details>
                      </section>
                    ))}
                    {!d.options.length && (
                      <p className="rounded-lg border p-4 text-sm">
                        {w(
                          "此配置域尚无适用的已发布目标。请在配置与核查中补充目标设置，再重新生成本方案。",
                          "No compatible published target exists. Define the target in Configuration, then regenerate this plan.",
                        )}
                      </p>
                    )}
                    <Button variant="outline" asChild>
                      <Link to={configurationLink()}>
                        {w("管理目标配置", "Manage target configurations")}
                        <ArrowRight className="size-4" />
                      </Link>
                    </Button>
                  </>
                );
              })()}
          </div>
        </SheetContent>
      </Sheet>
    </section>
  );
}
