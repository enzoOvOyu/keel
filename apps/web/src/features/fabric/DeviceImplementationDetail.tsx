import { useState } from "react";
import { useQuery, useQueries } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowLeft, ArrowRight, Settings2 } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams, projectFromURL } from "@/routing";
import { Button } from "@keel/ui/components/button";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice, DateValue } from "../admin/common";
import { DeliveryBadge } from "../cmdb/DeliveryProgress";
import { CodeEditor } from "../flows/CodeEditor";
import { PreparationForm, issueName } from "./Preparation";
import { PlanDeviceDetails } from "./PlanDeviceDetails";
import { ExecutionResults } from "./ConfigurationWorkbench";
import { TargetResult } from "./Configuration";
import { activityLabel } from "./DeviceWorkbench";
import {
  configurationFields,
  planningProfile,
  planDomainNames,
  roleName,
} from "./planPresentation";
import { fabricDestination } from "./navigation";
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
  const [edit, setEdit] = useState(false);
  const view = params.get("device_view") || "overview";
  const detail = useQuery({
    queryKey: [...queryKey, "device", workspace.revision, id],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: id, limit: 1 } },
        })
        .then(unwrap),
    retry: false,
  });
  const device = detail.data?.items.find((v) => v.ci_id === id);
  const preparation = detail.data?.preparation?.find((v) => v.asset_id === id);
  const activities =
    detail.data?.activities.filter((v) => v.asset_id === id) || [];
  const intents = plan?.devices.filter((d) => d.asset_id === id) || [];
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
      "device-detail-latest-generation",
      workspace.revision,
    ],
    enabled: !params.get("changeset"),
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/task-records", {
          signal,
          params: {
            query: {
              kind: "configuration_preview",
              workspace_revision: workspace.revision,
              limit: 1,
            },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const task = recent.data?.items[0]?.task_id;
  const generation = useQuery({
    queryKey: [...queryKey, "background-task", task],
    enabled: !!task,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/background-tasks/{task_id}", {
          signal,
          params: { path: { task_id: task! } },
        })
        .then(unwrap),
    retry: false,
  });
  const changeId =
    params.get("changeset") ||
    generation.data?.configuration_result?.changeset_id ||
    generation.data?.changeset_id ||
    activities.find((a) => a.kind !== "discovery")?.reference_id;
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
    retry: false,
  });
  const targets = useQuery({
    queryKey: [...queryKey, "device-artifact-target", changeId, id],
    enabled: !!changeId,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/targets", {
          signal,
          params: {
            path: { changeset_id: changeId! },
            query: { q: id, limit: 1 },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const target = targets.data?.items.find((t) => t.asset_id === id);
  const commands = useQuery({
    queryKey: [
      ...queryKey,
      "device-artifact-commands",
      changeId,
      id,
      change.data?.command_revision,
    ],
    enabled: !!changeId && !!target && view === "configuration",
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
  const executionId = activities.find((v) => v.execution_id)?.execution_id;
  const execution = useQuery({
    queryKey: [...queryKey, "device-latest-execution", executionId],
    enabled: !!executionId,
    queryFn: ({ signal }) =>
      api
        .GET("/auto-jobs/executions/{execution_id}", {
          signal,
          params: { path: { execution_id: executionId! } },
        })
        .then(unwrap),
    retry: false,
  });
  const output = execution.data?.outputs?.result;
  const observed =
    output &&
    typeof output === "object" &&
    "targets" in output &&
    Array.isArray(output.targets)
      ? (output as S["FabricCollectionOutput"]).targets.find(
          (v) => v.asset_id === id,
        )
      : undefined;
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
          <Button variant="outline" onClick={() => setEdit(true)}>
            <Settings2 className="size-4" />
            {w("连接参数", "Connection settings")}
          </Button>
          <Button asChild>
            <Link to={fabricDestination("configuration", commandParams)}>
              {w("打开实施工作台", "Open workbench")}
              <ArrowRight className="size-4" />
            </Link>
          </Button>
        </div>
      </header>
      <div className="grid gap-4 rounded-xl border bg-card p-5 sm:grid-cols-3">
        <div>
          <p className="text-xs text-muted-foreground">
            {w("管理地址", "Management address")}
          </p>
          <p className="mt-1 text-sm font-medium">
            {preparation?.management_host || w("待补充", "Not provided")}
          </p>
        </div>
        <div>
          <p className="text-xs text-muted-foreground">
            {w("实际 NOS", "Observed NOS")}
          </p>
          <p className="mt-1 text-sm font-medium">
            {observed?.nos_version ||
              w("尚无可用回采版本", "No collected version available")}
          </p>
        </div>
        <div>
          <p className="text-xs text-muted-foreground">
            {w("最近实施活动", "Latest implementation activity")}
          </p>
          <p className="mt-1 text-sm">
            {activities[0] ? (
              <>
                {activityLabel(activities[0].status, w)} ·{" "}
                <DateValue value={activities[0].updated_at} />
              </>
            ) : (
              w("尚未执行", "Not executed")
            )}
          </p>
        </div>
      </div>
      <Tabs
        value={view}
        onValueChange={(v) =>
          setParams((p) => {
            p.set("device_view", v);
            return p;
          })
        }
      >
        <TabsList>
          <TabsTrigger value="overview">
            {w("实施概况", "Implementation")}
          </TabsTrigger>
          <TabsTrigger value="ports">
            {w("端口与连接", "Ports & connections")}
          </TabsTrigger>
          <TabsTrigger value="configuration">
            {w("配置与结果", "Commands & results")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="overview" className="space-y-4">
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
                    {["management_host", "ssh_username"].includes(
                      issue.field,
                    ) ? (
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => setEdit(true)}
                      >
                        {w("连接参数", "Connection settings")}
                      </Button>
                    ) : (
                      <Button size="sm" variant="ghost" asChild>
                        <Link
                          to={
                            ["ports", "connections"].includes(issue.field)
                              ? `/cmdb/assets/${id}`
                              : fabricDestination("plan", params)
                          }
                        >
                          {w("查看相关内容", "View related details")}
                        </Link>
                      </Button>
                    )}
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
        <TabsContent value="ports">
          {plan && (
            <section className="rounded-xl border bg-card p-5">
              <PlanDeviceDetails
                device={device}
                workspace={workspace}
                profiles={[]}
                plan={plan}
                queryKey={queryKey}
                w={w}
                showSettings={false}
              />
            </section>
          )}
        </TabsContent>
        <TabsContent value="configuration" className="space-y-4">
          <ErrorNotice
            error={
              change.error || targets.error || commands.error || execution.error
            }
          />
          {targets.isPending && changeId ? (
            <Skeleton className="h-64" />
          ) : target ? (
            <>
              <section className="rounded-xl border bg-card">
                <div className="flex items-center justify-between border-b p-4">
                  <h3 className="font-medium">
                    {w("设备命令", "Device commands")} · {w("规划", "Plan")} r
                    {change.data?.plan_revision}
                  </h3>
                  <span className="text-xs text-muted-foreground">
                    {commands.data?.targets.length
                      ? w("已保存", "Saved")
                      : w("生成结果", "Generated")}
                  </span>
                </div>
                <div className="h-[440px] overflow-hidden">
                  <CodeEditor
                    value={script}
                    language="shell"
                    options={{
                      readOnly: true,
                      ariaLabel: w("设备命令详情", "Device command details"),
                    }}
                  />
                </div>
              </section>
              {target.execution_id && change.data ? (
                <section className="rounded-xl border bg-card p-5">
                  <TargetResult
                    embedded
                    target={target}
                    state={(s) => activityLabel(s, w)}
                    w={w}
                  />
                  <details className="mt-4">
                    <summary className="cursor-pointer text-sm">
                      {w("任务日志与原始输出", "Task logs & raw output")}
                    </summary>
                    <ExecutionResults
                      change={change.data}
                      target={target}
                      w={w}
                      queryKey={queryKey}
                    />
                  </details>
                </section>
              ) : (
                <p className="rounded-lg border p-4 text-sm text-muted-foreground">
                  {w(
                    "该设备配置尚未提交实施",
                    "This device configuration has not been submitted",
                  )}
                </p>
              )}
            </>
          ) : (
            <p className="rounded-xl border p-6 text-sm text-muted-foreground">
              {changeId
                ? w(
                    "当前配置批次未包含此设备",
                    "This device is not included in the current configuration batch",
                  )
                : w(
                    "尚无该设备的配置工件",
                    "No configuration artifact is available",
                  )}
            </p>
          )}
          {!!activities.length && (
            <section className="rounded-xl border bg-card p-5">
              <h3 className="mb-3 font-medium">
                {w("已有实施记录", "Available implementation records")}
              </h3>
              {activities.map((a) => (
                <div
                  key={`${a.kind}:${a.reference_id}`}
                  className="flex flex-wrap justify-between gap-3 border-t py-3 text-sm"
                >
                  <span>
                    {a.kind === "discovery"
                      ? w("设备发现", "Device discovery")
                      : w("配置实施", "Configuration")}{" "}
                    · {activityLabel(a.status, w)}
                    {a.message && (
                      <p className="mt-1 text-muted-foreground">{a.message}</p>
                    )}
                  </span>
                  <DateValue value={a.updated_at} />
                </div>
              ))}
            </section>
          )}
        </TabsContent>
      </Tabs>
      <Sheet open={edit} onOpenChange={setEdit}>
        <SheetContent className="sm:max-w-lg">
          <SheetHeader>
            <SheetTitle>{w("连接参数", "Connection settings")}</SheetTitle>
            <SheetDescription>{device.display_name}</SheetDescription>
          </SheetHeader>
          <div className="p-6">
            {preparation && (
              <PreparationForm
                key={`${id}:${preparation.revision}`}
                workspace={workspace}
                value={preparation}
                queryKey={queryKey}
              />
            )}
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
