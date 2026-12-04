import { usePreparationParameters } from "./Preparation";
import type { ReactNode } from "react";
import { fabricDestination } from "./navigation";
import { useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Play,
  Loader2,
  Check,
  ArrowUpRight,
  Workflow,
  Radio,
  RefreshCw,
} from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";

type S = components["schemas"];
const key = "fabric.switch_collect.v1";
export function ImplementationTasks({
  planRevision,
  workspace,
  selected,
  devices,
  queryKey,
  children,
  compact = false,
}: {
  planRevision: number;
  workspace: S["FabricWorkspace"];
  selected: string[];
  devices: S["CmdbAsset"][];
  queryKey: unknown[];
  children?: ReactNode;
  compact?: boolean;
}) {
  const { i18n } = useTranslation();
  const en = i18n.language.startsWith("en");
  const w = (zh: string, english: string) => (en ? english : zh);
  const context = useEngineering();
  const can = context.data?.permissions.includes("fabric.configure");
  const [open, setOpen] = useState(false);
  const [params, setParams] = useSearchParams();
  const taskId = params.get("task");
  const devicesById = new Map(devices.map((a) => [a.ci_id, a]));
  const applicable = selected.filter((id) => {
    const a = devicesById.get(id);
    return !a || ["switch", "router"].includes(a.asset_type);
  });
  const tasks = useInfiniteQuery({
    queryKey: [...queryKey, "tasks"],
    enabled: !compact || !!taskId,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/tasks", {
          signal,
          params: { query: { cursor: pageParam, limit: 20 } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    refetchInterval: (q) =>
      q.state.data?.pages.some((p) =>
        p.items.some((t) => t.state === "submitted"),
      )
        ? 3000
        : false,
    retry: false,
  });
  const detail = useQuery({
    queryKey: [...queryKey, "task", taskId],
    enabled: !!taskId,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/tasks/{task_id}", {
          signal,
          params: { path: { task_id: taskId! } },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      q.state.data?.state === "submitted" ? 3000 : false,
    retry: false,
  });
  const name = (id: string) =>
    devices.find((d) => d.ci_id === id)?.display_name || id;
  const state = (s: string) =>
    ({
      preview: w("待确认执行", "Ready to launch"),
      submitted: w("后台执行中", "Running in background"),
      reconciled: w("回采已入库", "Facts reconciled"),
      needs_attention: w("部分设备需处理", "Some devices need attention"),
      pending: w("待回采", "Pending"),
      collected: w("回采已入库", "Facts reconciled"),
      failed: w("执行失败", "Failed"),
      identity_conflict: w("设备身份冲突", "Identity conflict"),
      unsupported: w("设备暂不支持", "Unsupported device"),
    })[s] || s;
  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card px-5 py-4">
        <div className="flex items-center gap-3">
          <span className="rounded-lg bg-primary/10 p-2 text-primary">
            <Radio className="size-4" />
          </span>
          <div>
            <h2 className="font-semibold">
              {compact
                ? w("设备发现", "Device discovery")
                : w("实施操作", "Implementation actions")}
            </h2>
            {!compact && (
              <p className="mt-1 text-xs text-muted-foreground">
                {w(
                  "确认目标后后台持续执行，逐设备关联原 CI 并回写实际事实。",
                  "Runs persistently in the background; each device retains its original CI.",
                )}
              </p>
            )}
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          {!compact && (
            <>
              {" "}
              <Button variant="outline" asChild>
                <Link to={fabricDestination("plan", params)}>
                  {w("网络规划", "Network plan")}
                </Link>
              </Button>
              <Button variant="outline" asChild>
                <Link to={fabricDestination("ztp", params)}>
                  {w("ZTP 接入", "ZTP onboarding")}
                </Link>
              </Button>
              <Button variant="outline" asChild>
                <Link to={fabricDestination("configuration", params)}>
                  {w("配置实施", "Configure devices")}
                  {selected.length > 0 && ` · ${selected.length}`}
                </Link>
              </Button>
            </>
          )}{" "}
          {can && (
            <Button onClick={() => setOpen(true)} disabled={!selected.length}>
              <Play className="size-4" />
              {w("发现接入", "Discover devices")}
              <span className="tabular-nums">{selected.length || ""}</span>
            </Button>
          )}
        </div>
      </div>
      {children}
      <details
        hidden={compact && !taskId}
        className="rounded-xl border bg-card"
        open={taskId ? true : undefined}
      >
        <summary className="cursor-pointer px-5 py-4 text-sm font-semibold">
          {w("设备发现任务记录", "Discovery task history")} ·{" "}
          {tasks.data?.pages.flatMap((p) => p.items).length || 0}
        </summary>
        <ErrorNotice error={tasks.error} retry={() => tasks.refetch()} />
        <div className="divide-y">
          {tasks.data?.pages
            .flatMap((p) => p.items)
            .map((t) => (
              <button
                key={t.task_id}
                onClick={() =>
                  setParams(
                    (p) => {
                      p.set("task", t.task_id);
                      return p;
                    },
                    { replace: true },
                  )
                }
                className={`flex w-full items-center gap-4 px-5 py-4 text-left transition-colors hover:bg-accent/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring ${taskId === t.task_id ? "bg-primary/5" : ""}`}
              >
                <Workflow className="size-4 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <span className="text-sm font-medium">
                    {w("网络设备发现", "Network device discovery")}
                  </span>
                  <span className="ml-3 text-xs text-muted-foreground">
                    <DateValue value={t.created_at} />
                  </span>
                </div>
                <span className="text-xs tabular-nums">
                  {t.collected_count}/{t.target_count}{" "}
                  {w("台已入库", "reconciled")}
                  {t.failed_count > 0 &&
                    ` · ${t.failed_count} ${w("台需处理", "need attention")}`}
                </span>
                <Badge variant="outline">
                  {t.state === "submitted" && (
                    <Loader2 className="mr-1 size-3 animate-spin" />
                  )}
                  {state(t.state)}
                </Badge>
              </button>
            ))}
        </div>
        {tasks.data?.pages[0].items.length === 0 && (
          <p className="px-5 py-7 text-sm text-muted-foreground">
            {w(
              "选择交换机或路由器，创建首个只读发现任务。",
              "Select switches or routers to start read-only discovery.",
            )}
          </p>
        )}
        {tasks.hasNextPage && (
          <Button
            variant="ghost"
            className="m-3"
            onClick={() => tasks.fetchNextPage()}
            disabled={tasks.isFetchingNextPage}
          >
            {w("更多任务", "More tasks")}
          </Button>
        )}
        {taskId && (
          <div className="border-t bg-muted/15 px-5 py-4">
            <div className="mb-4 flex items-center justify-between">
              <h3 className="text-sm font-semibold">
                {w("逐设备结果", "Per-device results")}
              </h3>
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  setParams(
                    (p) => {
                      p.delete("task");
                      return p;
                    },
                    { replace: true },
                  )
                }
              >
                {w("收起", "Collapse")}
              </Button>
            </div>
            <ErrorNotice error={detail.error} />
            {detail.data?.message && (
              <p role="status" className="mb-3 text-sm text-destructive">
                {detail.data.message}
              </p>
            )}
            {detail.data && (
              <>
                <div className="mb-3 flex flex-wrap gap-3 text-xs text-muted-foreground">
                  <span>
                    Flow {detail.data.flow_id} · r{detail.data.flow_revision}
                  </span>
                  <span>
                    {detail.data.batches.length} {w("批次", "batches")}
                  </span>
                  {detail.data.batches.map(
                    (batch, i) =>
                      batch.execution_id && (
                        <Link
                          key={batch.batch_id}
                          to={`/flows/executions/${batch.execution_id}`}
                          className="inline-flex items-center gap-1 text-primary"
                        >
                          {w("批次", "Batch")} {i + 1} {w("日志", "logs")}
                          <ArrowUpRight className="size-3" />
                        </Link>
                      ),
                  )}
                </div>
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{w("设备", "Device")}</TableHead>
                      <TableHead>{w("结果", "Result")}</TableHead>
                      <TableHead>{w("入库事实", "Facts")}</TableHead>
                      <TableHead>{w("说明", "Details")}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {detail.data.targets.map((v) => (
                      <TableRow key={v.asset_id}>
                        <TableCell>
                          <Link
                            to={`/cmdb/assets/${v.asset_id}`}
                            className="hover:text-primary"
                          >
                            {name(v.asset_id)}
                          </Link>
                        </TableCell>
                        <TableCell>
                          <Badge variant="outline">{state(v.status)}</Badge>
                        </TableCell>
                        <TableCell>{v.fact_count}</TableCell>
                        <TableCell className="max-w-lg whitespace-normal text-xs text-muted-foreground">
                          {v.message || "—"}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </>
            )}
          </div>
        )}
      </details>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>
              {w("创建设备发现任务", "Create discovery task")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "只读发现，不下发配置；成功关联原设备后进入网络实施中。",
                "Read-only discovery; successful CI association starts network implementation.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="px-6 pb-6">
            {applicable.length !== selected.length && (
              <div className="mb-4 rounded-lg bg-muted p-3 text-sm">
                <p>
                  {w(
                    `本次发现适用 ${applicable.length} 台交换机/路由器；其余已选设备保留为工程上下文，不要求管理地址。`,
                    `Discovery applies to ${applicable.length} switches/routers. Other selected devices remain project context and need no management endpoint.`,
                  )}
                </p>
                <ul className="mt-2 list-disc pl-5">
                  {selected
                    .filter((id) => !applicable.includes(id))
                    .map((id) => (
                      <li key={id}>
                        {name(id)} ·{" "}
                        {w(
                          "不是交换机或路由器，不执行只读采集",
                          "Not a switch/router; discovery is not applicable",
                        )}
                      </li>
                    ))}
                </ul>
              </div>
            )}
            <TaskComposer
              workspace={workspace}
              selected={applicable}
              planRevision={planRevision}
              name={name}
              queryKey={queryKey}
              previousTaskId={
                tasks.data?.pages
                  .flatMap((p) => p.items)
                  .find((t) => t.state !== "preview")?.task_id
              }
              done={(id) => {
                setOpen(false);
                setParams(
                  (p) => {
                    p.set("task", id);
                    return p;
                  },
                  { replace: true },
                );
                tasks.refetch();
              }}
            />
          </div>
        </SheetContent>
      </Sheet>
    </section>
  );
}
function TaskComposer({
  planRevision,
  workspace,
  selected,
  name,
  queryKey,
  done,
  previousTaskId,
}: {
  planRevision: number;
  workspace: S["FabricWorkspace"];
  selected: string[];
  name: (id: string) => string;
  queryKey: unknown[];
  done: (id: string) => void;
  previousTaskId?: string;
}) {
  const { i18n } = useTranslation();
  const en = i18n.language.startsWith("en");
  const w = (a: string, b: string) => (en ? b : a);
  const cache = useQueryClient();
  const prepared = usePreparationParameters(workspace, selected, queryKey);
  const context = useEngineering();
  const canManage = context.data?.permissions.includes("flows.manage");
  const previous = useQuery({
    queryKey: [...queryKey, "task", previousTaskId],
    enabled: !!previousTaskId,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/tasks/{task_id}", {
          signal,
          params: { path: { task_id: previousTaskId! } },
        })
        .then(unwrap),
    retry: false,
  });
  const previousParameters = previous.data?.parameters as
    S["FabricCollectParameters"] | undefined;
  const [secretOverride, setSecret] = useState<string | null>(null);
  const secret =
    secretOverride ?? previousParameters?.ssh_private_key_secret ?? "";
  const [userOverride, setUsername] = useState<string | null>(null);
  const username =
    userOverride ??
    prepared.data?.[selected[0]]?.ssh_username ??
    previousParameters?.targets[0]?.username ??
    "cumulus";
  const [portOverride, setSSHPort] = useState<number | null>(null);
  const sshPort =
    portOverride ??
    prepared.data?.[selected[0]]?.ssh_port ??
    previousParameters?.targets[0]?.port ??
    22;
  const [batch, setBatch] = useState(20);
  const [hosts, setHosts] = useState<Record<string, string>>({});
  const hostFor = (id: string) =>
    hosts[id] ??
    prepared.data?.[id]?.management_host ??
    previousParameters?.targets.find((t) => t.asset_id === id)?.host ??
    "";
  const [preview, setPreview] = useState<S["FabricTask"] | null>(null);
  const bindings = useQuery({
    queryKey: [...queryKey, "bindings"],
    queryFn: ({ signal }) =>
      api.GET("/flows/bindings", { signal }).then(unwrap),
    retry: false,
  });
  const binding = bindings.data?.items.find((b) => b.task_key === key);
  const setup = useMutation({
    mutationFn: async () => {
      const blueprint = unwrap(
        await api.GET("/flows/workbench/blueprints/{blueprint_id}", {
          params: {
            path: { blueprint_id: "keel_fabric_switch_collect_v1" },
            header: { "X-Project-ID": workspace.project_id },
          },
        }),
      );
      const source = blueprint.source.replace(
        /^id:.*$/m,
        `id: fabric_collect_${crypto.randomUUID().slice(0, 8)}`,
      );
      const saved = unwrap(
        await api.POST("/flows/workbench/flows", {
          params: {
            header: {
              "X-Project-ID": workspace.project_id,
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: { source },
        }),
      );
      return unwrap(
        await api.PUT("/flows/bindings", {
          params: { header: { "If-Match": "0" } },
          body: {
            task_key: key,
            flow_id: saved.flow_id,
            flow_revision: saved.revision!,
          },
        }),
      );
    },
    onSuccess: () => bindings.refetch(),
  });
  const create = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/tasks", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            task_key: key,
            input_schema_version: "fabric.collection.input.v1",
            workspace_revision: workspace.revision,
            plan_revision: planRevision,
            batch_size: batch,
            target_assets: selected,
            parameters: {
              ssh_private_key_secret: secret,
              targets: selected.map((id) => ({
                asset_id: id,
                host: hostFor(id).trim(),
                username:
                  userOverride?.trim() ??
                  prepared.data?.[id]?.ssh_username ??
                  previousParameters?.targets.find((t) => t.asset_id === id)
                    ?.username ??
                  username.trim(),
                port:
                  portOverride ??
                  prepared.data?.[id]?.ssh_port ??
                  previousParameters?.targets.find((t) => t.asset_id === id)
                    ?.port ??
                  sshPort,
              })),
            } satisfies S["FabricCollectParameters"],
          },
        })
        .then(unwrap),
    onSuccess: setPreview,
  });
  const launch = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/tasks/{task_id}/launch", {
          params: {
            path: { task_id: preview!.task_id },
            header: csrfHeaders(),
          },
          body: { expected_state: "preview" },
        })
        .then(unwrap),
    onSuccess: async (value) => {
      await cache.invalidateQueries({ queryKey: [...queryKey, "tasks"] });
      done(value.task_id);
    },
  });
  return (
    <div className="space-y-5">
      <div className="rounded-lg border bg-muted/20 p-4">
        <div className="flex items-center justify-between gap-3">
          <span className="text-sm font-medium">
            {w("Cumulus Linux 只读采集", "Cumulus Linux read-only collection")}
          </span>
          {binding ? (
            <Badge variant="outline">
              <Check className="mr-1 size-3" />
              Flow r{binding.flow_revision}
            </Badge>
          ) : canManage ? (
            <Button
              size="sm"
              variant="outline"
              onClick={() => setup.mutate()}
              disabled={setup.isPending}
            >
              {setup.isPending ? (
                <Loader2 className="size-3 animate-spin" />
              ) : (
                <Workflow className="size-3" />
              )}
              {w("配置采集 Flow", "Set up collector Flow")}
            </Button>
          ) : (
            <Link to="/flows/jobs" className="text-sm text-primary">
              {w("请配置项目 Flow Binding", "Configure a project Flow Binding")}
            </Link>
          )}
        </div>
        {binding && (
          <p className="mt-2 text-xs text-muted-foreground">
            {binding.flow_id} · Binding r{binding.binding_revision}
          </p>
        )}
      </div>
      {preview ? (
        <div className="space-y-4">
          <div className="rounded-lg border border-primary/20 bg-primary/5 p-5">
            <h3 className="font-medium">
              {w("执行预览", "Execution preview")}
            </h3>
            <p className="mt-3 text-sm">
              {selected.length} {w("台设备", "devices")} ·{" "}
              {preview.batches.length} {w("个批次", "batches")} · Flow r
              {preview.flow_revision}
            </p>
            <p className="mt-2 text-xs text-muted-foreground">
              {w(
                "仅执行只读采集。切换页面后任务继续，结果留在设备实施。",
                "Read-only collection. The task continues after leaving this page.",
              )}
            </p>
          </div>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{w("目标设备", "Device")}</TableHead>
                <TableHead>{w("适用情况", "Applicability")}</TableHead>
                <TableHead>{w("说明", "Details")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {preview.targets.map((target) => (
                <TableRow key={target.asset_id}>
                  <TableCell>{name(target.asset_id)}</TableCell>
                  <TableCell>
                    {w(
                      target.status === "pending" ? "可执行" : "不适用",
                      target.status === "pending"
                        ? "Applicable"
                        : "Not applicable",
                    )}
                  </TableCell>
                  <TableCell className="whitespace-normal text-xs">
                    {target.message ||
                      w(
                        "只读发现，不下发配置",
                        "Read-only discovery; no configuration changes",
                      )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <Button
            className="w-full"
            onClick={() => launch.mutate()}
            disabled={launch.isPending}
          >
            {launch.isPending ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <Play className="size-4" />
            )}
            {w("确认执行", "Confirm and launch")}
          </Button>
          <Button variant="ghost" onClick={() => setPreview(null)}>
            {w("返回参数", "Back to parameters")}
          </Button>
        </div>
      ) : (
        <>
          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label htmlFor="fabric-secret">
                {w(
                  "已有 SSH 私钥 Secret 名称",
                  "Existing SSH private-key secret name",
                )}
              </Label>
              <Input
                id="fabric-secret"
                value={secret}
                onChange={(e) => setSecret(e.target.value)}
                placeholder="KEEL_SSH_PRIVATE_KEY"
                autoComplete="off"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="fabric-user">
                {w("设备登录用户", "Device login user")}
              </Label>
              <Input
                id="fabric-user"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
              />
            </div>
          </div>
          <div className="flex items-center justify-between">
            <Label htmlFor="fabric-ssh-port">SSH {w("端口", "port")}</Label>
            <Input
              id="fabric-ssh-port"
              type="number"
              className="w-24"
              min={1}
              max={65535}
              value={sshPort}
              onChange={(e) => setSSHPort(Number(e.target.value))}
            />
          </div>
          <div className="max-h-80 overflow-y-auto rounded-lg border">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{w("目标设备", "Target device")}</TableHead>
                  <TableHead>
                    {`${w("管理地址 · SSH", "Management address · SSH")} ${sshPort}`}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {selected.map((id) => (
                  <TableRow key={id}>
                    <TableCell className="max-w-56 truncate" title={name(id)}>
                      {name(id)}
                    </TableCell>
                    <TableCell>
                      <Input
                        aria-label={`${name(id)} ${w("管理地址", "management address")}`}
                        value={hostFor(id)}
                        onChange={(e) =>
                          setHosts({ ...hosts, [id]: e.target.value })
                        }
                        placeholder="192.0.2.10"
                      />
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          <div className="flex items-center justify-between">
            <Label htmlFor="fabric-batch">
              {w("每批设备数", "Devices per batch")}
            </Label>
            <Input
              id="fabric-batch"
              className="w-24"
              type="number"
              min={1}
              max={200}
              value={batch}
              onChange={(e) => setBatch(Number(e.target.value))}
            />
          </div>
          <Button
            className="w-full"
            onClick={() => create.mutate()}
            disabled={
              create.isPending ||
              !binding ||
              !secret.trim() ||
              !username.trim() ||
              selected.some((id) => !hostFor(id).trim())
            }
          >
            {create.isPending ? (
              <Loader2 className="size-4 animate-spin" />
            ) : (
              <Play className="size-4" />
            )}
            {w("预览任务与批次", "Preview task and batches")}
          </Button>
        </>
      )}
      <ErrorNotice error={prepared.error} />
      <ErrorNotice error={previous.error} />
      <ErrorNotice error={bindings.error} />
      <ErrorNotice error={setup.error} />
      <ErrorNotice error={create.error} />
      <ErrorNotice error={launch.error} />
      <Button variant="ghost" size="sm" onClick={() => bindings.refetch()}>
        <RefreshCw className="size-3" />
        {w("刷新任务绑定", "Refresh task binding")}
      </Button>
    </div>
  );
}
