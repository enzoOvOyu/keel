import { useState } from "react";
import { useQuery, useQueries } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowLeft, ArrowRight } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams, projectFromURL } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice, DateValue } from "../admin/common";
import { DeliveryBadge } from "../cmdb/DeliveryProgress";
import { CodeEditor } from "../flows/CodeEditor";
import { issueName } from "./Preparation";
import { PlanDeviceDetails } from "./PlanDeviceDetails";
import { ExecutionResults } from "./ConfigurationResults";
import { activityLabel } from "./DeviceWorkbench";
import {
  configurationFields,
  planningProfile,
  planDomainNames,
  roleName,
} from "./planPresentation";
import { fabricDestination } from "./navigation";
import { SwitchEngineeringInfo } from "./SwitchEngineeringInfo";
import { DeviceInterfaces, DeviceNeighbors } from "./DeviceNetworkEvidence";
import { DeviceHistory } from "./DeviceHistory";
type S = components["schemas"];
export function DeviceImplementationDetail({
  id,
  workspace,
  plan,
  queryKey,
}: {
  id: string;
  workspace: S["FabricWorkspace"];
  plan?: S["FabricPlan"];
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("en") ? en : zh;
  const [params, setParams] = useSearchParams();
  const [showCommands, setShowCommands] = useState(false);
  const active = params.get("device_view") || "overview";
  const view = [
    "overview",
    "ports",
    "neighbors",
    "configuration",
    "routing",
    "health",
    "execution",
    "history",
  ].includes(active)
    ? active
    : "overview";
  const detail = useQuery({
    queryKey: [
      ...queryKey,
      "device",
      workspace.revision,
      id,
      "observed-details",
    ],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: {
            query: { asset_ids: id, limit: 1, include_observed_details: true },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const device = detail.data?.items.find((v) => v.ci_id === id);
  const preparation = detail.data?.preparation?.find((v) => v.asset_id === id);
  const activities =
    detail.data?.activities.filter((v) => v.asset_id === id) || [];
  const intents = plan?.devices.filter((d) => d.asset_id === id) || [];
  const confirmedScopes =
    plan?.scope_plans?.filter((scope) =>
      scope.implementation.target_asset_ids.includes(id),
    ) || [];
  const role =
    preparation?.inherited_role ||
    [...new Set(intents.map((d) => d.role))].join(" / ");
  const plane =
    preparation?.inherited_plane ||
    [
      ...new Set(
        intents.flatMap(
          (d) =>
            plan?.planes
              .filter((p) => p.plane_id === d.plane_id)
              .map((p) => p.name) || [],
        ),
      ),
    ].join(" / ");
  const assignments =
    plan?.implementation?.assignments.filter((a) => a.asset_ids.includes(id)) ||
    [];
  const refs = [
    ...new Map(
      assignments.map((a) => [`${a.profile_id}:${a.profile_revision}`, a]),
    ).values(),
  ];
  const profileQueries = useQueries({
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
  const profiles = new Map(
    profileQueries.flatMap((q) =>
      q.data
        ? [[`${q.data.profile_id}:${q.data.revision}`, q.data] as const]
        : [],
    ),
  );
  const recent = useQuery({
    queryKey: [
      ...queryKey,
      "device-history",
      id,
      workspace.revision,
      plan?.revision,
    ],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices/{asset_id}/history", {
          signal,
          params: { path: { asset_id: id }, query: { limit: 1 } },
        })
        .then(unwrap),
    enabled: !!device,
    retry: false,
  });
  const selectedChange = params.get("changeset");
  const changeId = selectedChange || recent.data?.latest_changeset_id;
  const readback = recent.data?.latest_configuration_readback;
  const separateReadback =
    !selectedChange && readback?.changeset_id !== changeId
      ? readback
      : undefined;
  const change = useQuery({
    queryKey: [...queryKey, "device-artifact", changeId],
    enabled: !!changeId,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}", {
          signal,
          params: {
            path: { changeset_id: changeId! },
            query: { include_targets: false },
          },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      q.state.data?.state === "submitted" ? 2500 : false,
    retry: false,
  });
  const targets = useQuery({
    queryKey: [
      ...queryKey,
      "device-artifact-target",
      changeId,
      id,
      change.data?.state,
    ],
    enabled: !!changeId && change.isSuccess,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/targets", {
          signal,
          params: {
            path: { changeset_id: changeId! },
            query: { asset_id: id, limit: 1 },
          },
        })
        .then(unwrap),
    refetchInterval: change.data?.state === "submitted" ? 2500 : false,
    retry: false,
  });
  const target = targets.data?.items.find((t) => t.asset_id === id);
  const lastActual = useQuery({
    queryKey: [
      ...queryKey,
      "device-artifact-target",
      separateReadback?.changeset_id,
      id,
      "readback",
    ],
    enabled:
      !!separateReadback && ["ports", "routing", "health"].includes(view),
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/targets", {
          signal,
          params: {
            path: { changeset_id: separateReadback!.changeset_id },
            query: { asset_id: id, limit: 1 },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const actualTarget = separateReadback
    ? lastActual.data?.items.find((t) => t.asset_id === id)
    : target;
  const loadingArtifact =
    (!params.get("changeset") && recent.isPending) ||
    (!!changeId &&
      (change.isPending || (change.isSuccess && targets.isPending)));
  const artifactError =
    change.error || targets.error || (!params.get("changeset") && recent.error);

  const observed = detail.data?.observed_devices?.find(
    (item) => item.asset_id === id,
  );
  const latest = activities[0];
  const executionParams = new URLSearchParams(params);
  executionParams.set("device_view", "execution");
  const readbackParams = new URLSearchParams(params);
  if (separateReadback)
    readbackParams.set("changeset", separateReadback.changeset_id);
  readbackParams.set("device_view", "configuration");
  const readbackLink = separateReadback && (
    <Link
      className="text-sm text-primary hover:underline"
      to={`?${readbackParams}`}
    >
      {w("最近配置回采", "Latest configuration readback")} ·{" "}
      {w("输入", "Input")} r{separateReadback.workspace_revision} ·{" "}
      {w("方案", "Plan")} r{separateReadback.plan_revision}
      {separateReadback.observed_at && (
        <>
          {" "}
          · <DateValue value={separateReadback.observed_at} />
        </>
      )}
    </Link>
  );
  const commandSubmitted = !!(
    target?.command_execution ||
    target?.flows_batch_id ||
    change.data?.submitted_asset_ids?.includes(id)
  );
  const commands = useQuery({
    queryKey: [
      ...queryKey,
      "device-artifact-commands",
      changeId,
      id,
      change.data?.command_revision,
    ],
    enabled: !!changeId && !!target && view === "configuration" && showCommands,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/commands", {
          signal,
          params: {
            path: { changeset_id: changeId! },
            query: { asset_id: id },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const back = params.get("return_to");
  const project = projectFromURL();
  const backTo =
    back &&
    (back.startsWith(`/projects/${project}/fabric/`) ||
      back.startsWith("/fabric/"))
      ? back
      : "/fabric/devices";
  const commandParams = new URLSearchParams(params);
  commandParams.delete("device_view");
  commandParams.delete("return_to");
  commandParams.set("config_asset", id);
  if (changeId) commandParams.set("changeset", changeId);
  commandParams.set("configuration_view", "configure");
  const script =
    commands.data?.targets.find((t) => t.asset_id === id)?.script ||
    target?.commands
      .map((v) =>
        v
          .map((x) =>
            /^[a-zA-Z0-9_./:=,@+%-]+$/.test(x) ? x : JSON.stringify(x),
          )
          .join(" "),
      )
      .join("\n") ||
    "";
  if (detail.isPending) return <Skeleton className="h-96" />;
  if (detail.error) return <ErrorNotice error={detail.error} />;
  if (!device)
    return (
      <p className="rounded-xl border p-6">
        {w(
          "当前工程输入中没有这台设备",
          "This device is not in the accepted input",
        )}
      </p>
    );
  return (
    <div className="space-y-5">
      <Link
        to={backTo}
        className="inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft className="size-4" />
        {w("返回", "Back")}
      </Link>
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="text-2xl font-semibold">{device.display_name}</h2>
            <DeliveryBadge progress={device.delivery_progress || undefined} />
          </div>
          <p className="mt-2 text-sm text-muted-foreground">
            {device.model_name || w("型号未登记", "Model not recorded")} ·{" "}
            {roleName(role, w)} ·{" "}
            {plane || w("网络平面未登记", "Plane not recorded")}
          </p>
        </div>
        <div className="flex gap-2">
          <Button asChild>
            <Link to={fabricDestination("configuration", commandParams)}>
              {w("打开实施工作台", "Open workbench")}
              <ArrowRight className="size-4" />
            </Link>
          </Button>
        </div>
      </header>
      <Tabs
        value={view}
        onValueChange={(v) =>
          setParams((p) => {
            p.set("device_view", v);
            return p;
          })
        }
      >
        <TabsList className="h-auto max-w-full flex-wrap justify-start">
          <TabsTrigger value="overview">{w("概况", "Overview")}</TabsTrigger>
          <TabsTrigger value="ports">
            {w("接口与端接", "Interfaces")}
          </TabsTrigger>
          <TabsTrigger value="neighbors">{w("邻居", "Neighbors")}</TabsTrigger>
          <TabsTrigger value="configuration">
            {w("配置与核对", "Configuration")}
          </TabsTrigger>
          <TabsTrigger value="routing">
            {w("路由与 QoS", "Routing & QoS")}
          </TabsTrigger>
          <TabsTrigger value="health">{w("健康", "Health")}</TabsTrigger>
          <TabsTrigger value="execution">{w("执行", "Execution")}</TabsTrigger>
          <TabsTrigger value="history">{w("历史", "History")}</TabsTrigger>
        </TabsList>
        <TabsContent value="overview" className="space-y-4">
          <SwitchEngineeringInfo
            key={params.get("edit_address") || "overview"}
            device={device}
            preparation={preparation}
            plan={plan}
            activities={activities}
            queryKey={queryKey}
            workspace={workspace}
            observed={observed}
            showInterfaces={false}
            editAddress={params.get("edit_address") === "1"}
          />
          <section className="grid gap-3 rounded-xl border bg-card p-5 sm:grid-cols-3">
            <div>
              <p className="text-xs text-muted-foreground">
                {w("设备可达性", "Reachability")}
              </p>
              <p className="mt-1 text-sm">
                {w("无独立探测来源", "No dedicated reachability source")}
              </p>
            </div>
            <div>
              <p className="text-xs text-muted-foreground">
                {w("硬件健康", "Hardware health")}
              </p>
              <p className="mt-1 text-sm">
                {w("无已接入的传感器读数", "No connected sensor readings")}
              </p>
            </div>
            <div>
              <p className="text-xs text-muted-foreground">
                {w("配置核对", "Configuration verification")}
              </p>
              <p className="mt-1 text-sm">
                {separateReadback ? (
                  readbackLink
                ) : loadingArtifact ? (
                  <Skeleton className="h-4 w-24" />
                ) : target?.observed_configuration ? (
                  activityLabel(target.status, w)
                ) : (
                  w("暂无实际配置回采", "No actual configuration readback")
                )}
              </p>
            </div>
            {latest && (
              <Link
                className="text-sm text-primary hover:underline sm:col-span-3"
                to={`?${executionParams}`}
              >
                {w("最近实施记录", "Recent implementation")} ·{" "}
                {activityLabel(latest.status, w)} ·{" "}
                <DateValue value={latest.updated_at} />
              </Link>
            )}
          </section>
          <details className="rounded-xl border bg-card p-4 text-sm">
            <summary className="cursor-pointer font-medium">
              {w("工程范围与版本", "Engineering scope and revisions")}
            </summary>
            <dl className="mt-3 grid gap-3 text-xs text-muted-foreground sm:grid-cols-2">
              <div>
                <dt>Asset CI</dt>
                <dd className="break-all font-mono">{id}</dd>
              </div>
              <div>
                <dt>{w("序列号", "Serial number")}</dt>
                <dd>
                  {observed?.serial_number || device.primary_serial || "—"}
                </dd>
              </div>
              <div>
                <dt>{w("项目", "Project")}</dt>
                <dd className="break-all font-mono">{workspace.project_id}</dd>
              </div>
              <div>
                <dt>{w("部署", "Deployment")}</dt>
                <dd className="break-all font-mono">
                  {workspace.deployment_id ||
                    w("项目工作区", "Project workspace")}
                </dd>
              </div>
              <div>
                <dt>{w("输入发布", "Input release")}</dt>
                <dd className="break-all font-mono">
                  {workspace.kickoff_release_id}
                </dd>
              </div>
              <div>
                <dt>CMDB Revision</dt>
                <dd className="break-all font-mono">
                  {workspace.cmdb_revision_id}
                </dd>
              </div>
              <div>
                <dt>Fabric Plan</dt>
                <dd>{plan ? `r${plan.revision}` : "—"}</dd>
              </div>
              {!!confirmedScopes.length && (
                <div>
                  <dt>{w("已确认网络范围", "Confirmed network scopes")}</dt>
                  <dd className="flex flex-wrap gap-x-3 gap-y-1">
                    {confirmedScopes.map((scope) => (
                      <Link
                        key={scope.scope_key}
                        className="text-primary hover:underline"
                        to={fabricDestination(
                          "plan",
                          new URLSearchParams({ plan_scope: scope.scope_key }),
                        )}
                      >
                        {scope.scope?.plane_name || scope.scope_key} · r
                        {scope.plan_revision}
                      </Link>
                    ))}
                  </dd>
                </div>
              )}
            </dl>
          </details>
          <ErrorNotice error={profileQueries.find((q) => q.error)?.error} />
          <div className="overflow-hidden rounded-xl border bg-card">
            <h3 className="border-b px-5 py-4 font-medium">
              {w("本次实施内容", "Planned implementation")} · r
              {plan?.revision || 0}
            </h3>
            {assignments.map((a) => {
              const source = profiles.get(
                `${a.profile_id}:${a.profile_revision}`,
              );
              const effective = source
                ? planningProfile(source, a, id)
                : undefined;
              const fields = effective ? configurationFields(effective, w) : [];
              return (
                <section
                  key={a.decision_key}
                  className="border-b p-5 last:border-b-0"
                >
                  <h4 className="text-sm font-semibold">
                    {w(...planDomainNames[a.domain])}
                  </h4>
                  <dl className="mt-3 grid gap-4 sm:grid-cols-3">
                    {a.hostname_from_device_name &&
                      !effective?.target.baseline?.hostname && (
                        <div>
                          <dt className="text-xs text-muted-foreground">
                            {w("主机名", "Hostname")}
                          </dt>
                          <dd className="mt-1 text-sm">
                            {device.display_name}
                          </dd>
                        </div>
                      )}
                    {fields.map((f, i) => (
                      <div key={i}>
                        <dt className="text-xs text-muted-foreground">
                          {f.label}
                        </dt>
                        <dd className="mt-1 break-words text-sm">{f.value}</dd>
                      </div>
                    ))}
                  </dl>
                  {!fields.length && !a.hostname_from_device_name && (
                    <p className="mt-2 text-sm text-warning">
                      {w(
                        "实施参数尚未确定",
                        "Implementation parameters not defined",
                      )}
                    </p>
                  )}
                </section>
              );
            })}
            {!assignments.length && (
              <p className="p-5 text-sm text-muted-foreground">
                {w(
                  "尚未编制该设备的实施方案",
                  "No implementation plan for this device yet",
                )}
              </p>
            )}
          </div>
          {(!!preparation?.issues.length ||
            !!target?.module_issues?.length) && (
            <section className="rounded-xl border bg-card p-5">
              <h3 className="mb-3 font-medium">
                {w("待处理事项", "Action needed")}
              </h3>
              <ul className="space-y-3 text-sm">
                {preparation?.issues.map((issue, i) => (
                  <li
                    key={`input:${i}`}
                    className="flex items-center justify-between gap-3"
                  >
                    <span>{issueName(issue.field, w)}</span>
                    <span className="text-xs text-muted-foreground">
                      {issue.action}
                    </span>
                  </li>
                ))}
                {target?.module_issues?.map((issue, i) => (
                  <li key={`module:${i}`}>
                    <p className="font-medium">
                      {w(...planDomainNames[issue.domain])}
                    </p>
                    <p className="mt-1 text-muted-foreground">
                      {issue.message}
                    </p>
                  </li>
                ))}
              </ul>
            </section>
          )}
          <details className="rounded-lg border p-4 text-sm text-muted-foreground">
            <summary className="w-fit cursor-pointer">
              {w("资产与位置", "Asset & placement")}
            </summary>
            <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
              <span>
                {device.locations
                  ?.map((l) => `${l.rack_name} · U${l.u_start}`)
                  .join(" / ") || w("位置未登记", "Placement not recorded")}
              </span>
              <Link
                className="text-primary hover:underline"
                to={`/cmdb/assets/${id}`}
              >
                {w("资产360", "Asset 360")}
              </Link>
            </div>
          </details>
        </TabsContent>
        <TabsContent value="ports" className="space-y-4">
          {readbackLink}
          <ErrorNotice error={lastActual.error} />
          <DeviceInterfaces
            id={id}
            observed={observed}
            target={actualTarget}
            queryKey={queryKey}
            w={w}
          />
          <section className="rounded-xl border bg-card p-5">
            <PlanDeviceDetails
              device={device}
              workspace={workspace}
              profiles={[...profiles.values()]}
              plan={plan}
              queryKey={queryKey}
              w={w}
              showSettings={false}
            />
          </section>
        </TabsContent>
        <TabsContent value="neighbors">
          <DeviceNeighbors
            id={id}
            observed={observed}
            workspace={workspace}
            plan={plan}
            queryKey={queryKey}
            w={w}
          />
        </TabsContent>
        <TabsContent value="configuration" className="space-y-4">
          {readbackLink}
          <ErrorNotice
            error={
              recent.error || change.error || targets.error || commands.error
            }
          />
          {loadingArtifact ? (
            <Skeleton className="h-44" />
          ) : target && change.data ? (
            <>
              <section className="space-y-4 rounded-xl border bg-card p-5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="font-semibold">
                    {w("设备配置证据", "Device configuration evidence")}
                  </h3>
                  <Badge variant="outline">
                    {activityLabel(target.status, w)}
                  </Badge>
                </div>
                <dl className="grid gap-3 text-sm sm:grid-cols-2 xl:grid-cols-4">
                  <div>
                    <dt className="text-xs text-muted-foreground">
                      {w("目标", "Desired")}
                    </dt>
                    <dd>Plan r{change.data.plan_revision}</dd>
                  </div>
                  <div>
                    <dt className="text-xs text-muted-foreground">
                      {w("生成命令", "Rendered")}
                    </dt>
                    <dd>
                      {change.data.command_revision
                        ? w(
                            `已保存命令 r${change.data.command_revision}`,
                            `Saved commands r${change.data.command_revision}`,
                          )
                        : w("未保存命令版本", "No saved command revision")}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-xs text-muted-foreground">
                      {w("应用后回采", "Applied configuration")}
                    </dt>
                    <dd>
                      {target.observed_configuration ? (
                        <DateValue value={target.observed_at} />
                      ) : (
                        w("无应用后回采证据", "No post-apply observation")
                      )}
                    </dd>
                  </div>
                  <div>
                    <dt className="text-xs text-muted-foreground">
                      {w("运行核对", "Operational checks")}
                    </dt>
                    <dd>
                      {target.operational_checks?.length ? (
                        <DateValue value={target.operational_observed_at} />
                      ) : (
                        w("未采集", "Not collected")
                      )}
                    </dd>
                  </div>
                </dl>
                {target.message && (
                  <p className="text-sm text-muted-foreground">
                    {target.message}
                  </p>
                )}
                <p className="break-all font-mono text-xs text-muted-foreground">
                  ChangeSet · {changeId} ·{" "}
                  {change.data.risk === "high"
                    ? w("高风险", "High risk")
                    : w("低风险", "Low risk")}
                </p>
                {target.readback_evidence_ref && (
                  <p className="break-all font-mono text-xs text-muted-foreground">
                    {w("回采证据", "Readback evidence")} ·{" "}
                    {target.readback_evidence_ref}
                  </p>
                )}
              </section>
              <section className="overflow-hidden rounded-xl border bg-card">
                <h3 className="border-b p-4 font-medium">
                  {w("配置字段核对", "Configuration field checks")}
                </h3>
                {target.diff.length ? (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        {[
                          w("字段", "Field"),
                          w("回采或已知值", "Observed or known value"),
                          w("目标", "Target"),
                          w("结论", "Result"),
                        ].map((label) => (
                          <TableHead key={label}>{label}</TableHead>
                        ))}
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {target.diff.map((item, index) => (
                        <TableRow key={`${item.path}:${index}`}>
                          <TableCell className="font-mono text-xs">
                            {item.path}
                          </TableCell>
                          <TableCell className="max-w-80 break-all font-mono text-xs">
                            {displayValue(item.current)}
                          </TableCell>
                          <TableCell className="max-w-80 break-all font-mono text-xs">
                            {displayValue(item.target)}
                          </TableCell>
                          <TableCell>
                            {item.status === "change"
                              ? w("有差异", "Different")
                              : item.status === "not_collected"
                                ? w("未采集", "Not collected")
                                : w("一致", "Matches")}
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                ) : (
                  <p className="p-4 text-sm text-muted-foreground">
                    {w("没有可展示的字段核对。", "No field checks available.")}
                  </p>
                )}
              </section>
              <details
                className="overflow-hidden rounded-xl border bg-card"
                open={showCommands}
                onToggle={(event) => setShowCommands(event.currentTarget.open)}
              >
                <summary className="cursor-pointer p-4 font-medium">
                  {w("查看原始设备命令", "View device commands")}
                </summary>
                {showCommands && (
                  <div className="h-[360px] overflow-hidden border-t">
                    {commands.isPending ? (
                      <Skeleton className="m-4 h-20" />
                    ) : (
                      <CodeEditor
                        value={script}
                        language="shell"
                        options={{
                          readOnly: true,
                          ariaLabel: w(
                            "设备命令详情",
                            "Device command details",
                          ),
                        }}
                      />
                    )}
                  </div>
                )}
              </details>
            </>
          ) : (
            <p className="rounded-xl border p-6 text-sm text-muted-foreground">
              {changeId
                ? w(
                    "所选变更没有该设备的记录。",
                    "The selected ChangeSet has no record for this device.",
                  )
                : w(
                    "当前确认方案没有该设备的配置工件。",
                    "No device configuration artifact exists for the current confirmed plan.",
                  )}
            </p>
          )}
        </TabsContent>
        <TabsContent value="routing" className="space-y-4">
          {readbackLink}
          <ErrorNotice
            error={separateReadback ? lastActual.error : artifactError}
          />
          {(separateReadback ? lastActual.isPending : loadingArtifact) ? (
            <Skeleton className="h-32" />
          ) : (
            <OperationalEvidence target={actualTarget} w={w} routing />
          )}
        </TabsContent>
        <TabsContent value="health" className="space-y-4">
          {readbackLink}
          <ErrorNotice
            error={separateReadback ? lastActual.error : artifactError}
          />
          {(separateReadback ? lastActual.isPending : loadingArtifact) ? (
            <Skeleton className="h-32" />
          ) : (
            <OperationalEvidence target={actualTarget} w={w} />
          )}
        </TabsContent>
        <TabsContent value="execution" className="space-y-4">
          <ErrorNotice error={artifactError} />
          {change.data &&
            target &&
            (commandSubmitted || target.execution_id) && (
              <ExecutionResults
                change={change.data}
                target={target}
                w={w}
                queryKey={queryKey}
                showTarget={false}
                showReadback={false}
              />
            )}
          <DeviceHistory id={id} queryKey={queryKey} execution w={w} />
        </TabsContent>
        <TabsContent value="history">
          <DeviceHistory id={id} queryKey={queryKey} execution={false} w={w} />
        </TabsContent>
      </Tabs>
    </div>
  );
}

function displayValue(value: unknown) {
  if (value == null) return "—";
  return typeof value === "string" ? value : JSON.stringify(value);
}

function OperationalEvidence({
  target,
  routing = false,
  w,
}: {
  target?: S["FabricConfigTarget"];
  routing?: boolean;
  w: (zh: string, en: string) => string;
}) {
  const configuration = target?.observed_configuration;
  const fields =
    routing && configuration
      ? configurationFields(
          {
            target: {
              routing: configuration.routing,
              roce: configuration.roce,
              ports: configuration.ports?.filter((port) => !!port.switchport),
            },
          },
          w,
        )
      : [];
  const checks =
    target?.operational_checks?.filter((item) =>
      routing ? item.code !== "port_link" && item.code !== "ib_line_rate" : item.code === "port_link" || item.code === "ib_line_rate",
    ) ?? [];
  const names: Record<S["FabricOperationalCheck"]["code"], [string, string]> = {
    ib_line_rate: ["IB 链路线速", "IB negotiated line rate"],
    port_link: ["端口链路", "Port links"],
    bgp_session: ["BGP 会话", "BGP sessions"],
    roce_counters: ["RoCE 计数器覆盖", "RoCE counter coverage"],
    switchport_vlan: ["端口 VLAN", "Switchport VLAN"],
  };
  return (
    <section className="space-y-4 rounded-xl border bg-card p-5">
      <h3 className="font-semibold">
        {routing
          ? w("路由和 QoS 回采", "Routing and QoS readback")
          : w("设备健康证据", "Device health evidence")}
      </h3>
      {!routing && (
        <p className="text-sm text-muted-foreground">
          {w(
            "当前未接入硬件传感器与光模块 DDM 来源。",
            "Hardware sensor and optical DDM sources are not connected.",
          )}
        </p>
      )}
      {!fields.length && !checks.length && (
        <p className="text-sm text-muted-foreground">
          {routing
            ? w(
                "暂无适用协议的实际回采。",
                "No readback for applicable protocols.",
              )
            : w("暂无端口状态核对。", "No operational port checks available.")}
        </p>
      )}
      {!!checks.length && (
        <div className="divide-y">
          {checks.map((item) => (
            <div className="py-3 text-sm" key={item.code}>
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium">{w(...names[item.code])}</span>
                <Badge variant="outline">
                  {item.status === "pass"
                    ? w("通过", "Pass")
                    : item.status === "attention"
                      ? w("需关注", "Attention")
                      : w("未采集", "Not collected")}
                </Badge>
                {item.status !== "not_collected" && (
                  <span className="text-muted-foreground">
                    {item.passed} / {item.checked}
                  </span>
                )}
              </div>
              {item.detail && (
                <p className="mt-1 text-xs text-muted-foreground">
                  {item.detail}
                </p>
              )}
            </div>
          ))}
          <p className="pt-3 text-xs text-muted-foreground">
            {w("来源", "Source")} · Fabric ·{" "}
            {w("运行观测时间", "Operational observation")} ·{" "}
            <DateValue value={target?.operational_observed_at} />
          </p>
        </div>
      )}
      {!!fields.length && (
        <dl className="grid gap-3 border-t pt-3 text-sm sm:grid-cols-3">
          {fields.map((field, index) => (
            <div key={`${field.label}:${index}`}>
              <dt className="text-xs text-muted-foreground">{field.label}</dt>
              <dd>{field.value}</dd>
            </div>
          ))}
        </dl>
      )}
    </section>
  );
}
