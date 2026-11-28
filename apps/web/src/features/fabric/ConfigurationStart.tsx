import { useEffect, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Loader2, Terminal, ChevronRight, CircleAlert } from "lucide-react";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { planDomainNames, roleName, type W } from "./planPresentation";
import type { ConfigurationProps } from "./ConfigurationWorkbench";
import "./plan-i18n";
type S = components["schemas"];
type Domain = S["FabricConfigurationPlanRequest"]["domains"][number];

export function ConfigurationStart({
  activeId,
  view,
  onOpen,
  actions,
  w,
  ...props
}: ConfigurationProps & {
  activeId: string | null;
  view: "configure" | "results";
  onOpen: (id: string, task?: { scopeKey?: string }) => void;
  actions: ReactNode;
  w: W;
}) {
  const [params, setParams] = useSearchParams();
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const cache = useQueryClient();
  const engineering = useEngineering();
  const canWrite = !!engineering.data?.permissions.includes("fabric.configure");
  const missingConfigure = engineering.isSuccess && !canWrite;
  const confirmedScopes = (props.plan?.scope_plans || []).filter(
    (scope) =>
      scope.implementation.cmdb_revision_id ===
      props.workspace.cmdb_revision_id,
  );
  const requestedScope = params.get("plan_scope");
  const selectedAsset = params.get("config_asset");
  const selectedScope = requestedScope
    ? confirmedScopes.find((scope) => scope.scope_key === requestedScope)
    : (selectedAsset &&
        confirmedScopes.find((scope) =>
          scope.implementation.target_asset_ids.includes(selectedAsset),
        )) ||
      confirmedScopes.find((scope) => scope.scope) ||
      confirmedScopes[0];
  const scopeKey = selectedScope?.scope_key;
  const implementation =
    selectedScope?.implementation ||
    (!confirmedScopes.length && (!requestedScope || requestedScope === "legacy")
      ? props.plan?.implementation
      : undefined);
  const domains: Domain[] = props.plan?.implementation?.domains || [];
  const scopeLabel = (entry: S["FabricScopedImplementation"]) =>
    entry.scope
      ? entry.scope.plane_name || t(entry.scope.purpose)
      : w("先前确认的设备", "Previously confirmed devices");
  const selectScope = (next: string) =>
    setParams((current) => {
      current.set("plan_scope", next);
      current.set("configuration_view", "generate");
      for (const key of [
        "configuration_task",
        "changeset",
        "config_asset",
        "config_tab",
      ])
        current.delete(key);
      return current;
    });
  const requestedTask = params.get("configuration_task");
  const records = useQuery({
    queryKey: [
      ...props.queryKey,
      "configuration-latest-generation",
      props.workspace.revision,
      scopeKey,
    ],
    enabled: view === "configure" && !!implementation && !requestedTask,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/task-records", {
          signal,
          params: {
            query: {
              kind: "configuration_preview",
              workspace_revision: props.workspace.revision,
              scope_key: scopeKey,
              limit: 1,
            },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const taskId =
    requestedTask ||
    (view === "configure" ? records.data?.items[0]?.task_id : undefined);
  const task = useQuery({
    queryKey: [...props.queryKey, "configuration-generation", taskId],
    enabled: !!taskId,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/background-tasks/{task_id}", {
          signal,
          params: { path: { task_id: taskId! } },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      ["queued", "running"].includes(q.state.data?.state || "") ? 1500 : false,
    retry: false,
  });
  const activeTask =
    requestedTask ||
    !scopeKey ||
    task.data?.request?.configuration_plan?.scope_key === scopeKey
      ? task.data
      : undefined;
  const result = activeTask?.configuration_result;
  const showResult = !result?.changeset_id || (view !== "results" && !activeId);
  const firstChange =
    result?.changeset_id ||
    result?.groups.find((group) => group.changeset_id)?.changeset_id ||
    activeTask?.changeset_id;
  // 新版生成结果是一整批命令；旧版按配置域生成的任务仍由操作者选组。
  const automaticChange =
    view === "results" || (requestedTask && !params.has("configuration_view"))
      ? firstChange
      : requestedTask
        ? result?.changeset_id
        : undefined;
  const taskScope = activeTask?.request?.configuration_plan?.scope_key;
  useEffect(() => {
    if (!activeId && automaticChange)
      onOpen(automaticChange, { scopeKey: taskScope });
  }, [activeId, automaticChange, onOpen, taskScope]);
  const running = ["queued", "running"].includes(activeTask?.state || "");
  const generate = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/background-tasks", {
          params: { header: csrfHeaders() },
          body: {
            kind: "configuration_preview",
            request_id: crypto.randomUUID(),
            configuration_plan: {
              workspace_revision: props.workspace.revision,
              plan_revision: props.planRevision,
              domains,
              scope_key: scopeKey,
            },
          },
        })
        .then(unwrap),
    onSuccess: (value) => {
      cache.setQueryData(
        [...props.queryKey, "configuration-generation", value.task_id],
        value,
      );
      setParams((p) => {
        p.set("configuration_task", value.task_id);
        p.delete("changeset");
        p.delete("config_asset");
        p.delete("config_tab");
        p.set("configuration_view", "generate");
        return p;
      });
      void cache.invalidateQueries({
        queryKey: [...props.queryKey, "task-records"],
      });
    },
  });
  const groups = confirmedScopes.length
    ? confirmedScopes.flatMap(
        (entry) => entry.implementation.network_context?.groups || [],
      )
    : implementation?.network_context?.groups || [];
  const describe = (key: string) => {
    const assignment = props.plan?.implementation?.assignments.find(
      (a) => a.decision_key === key,
    );
    if (!assignment) return "";
    const ids = new Set(assignment.asset_ids);
    const matched = groups.filter((g) => g.asset_ids.some((id) => ids.has(id)));
    return [
      ...new Set(
        matched.flatMap((g) =>
          [
            g.plane_name,
            ...g.roles.map((role) => roleName(role, w)),
            g.model_name,
          ].filter(Boolean),
        ),
      ),
    ].join(" · ");
  };
  // 首页只读取摘要；设备级命令/端口/差异在选择配置组后按页加载。
  return (
    <div className="space-y-4">
      {view !== "results" && (
        <section className="overflow-hidden rounded-xl border bg-card">
          <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3">
            <h2 className="font-semibold">
              {w("配置范围与生成", "Scope & generation")}
            </h2>
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="outline">
                {w("规划", "Plan")} r{props.planRevision} ·{" "}
                {implementation?.target_asset_ids.length || 0}
                {w(" 台设备", " devices")}
              </Badge>{" "}
              <Button
                size="sm"
                aria-describedby={
                  missingConfigure ? "fabric-command-permission" : undefined
                }
                disabled={
                  !canWrite ||
                  !implementation ||
                  !domains.length ||
                  generate.isPending ||
                  running
                }
                onClick={() => generate.mutate()}
              >
                {generate.isPending || running ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Terminal className="size-4" />
                )}
                {w("生成设备命令", "Generate device commands")}
              </Button>
              {actions}
            </div>
          </div>
          {missingConfigure && (
            <p
              id="fabric-command-permission"
              className="px-4 pb-3 text-sm text-muted-foreground"
            >
              {w(
                "当前账号没有本项目的配置权限。",
                "Your account does not have configuration access for this project.",
              )}
            </p>
          )}
          {confirmedScopes.length > 0 && (
            <div className="flex flex-wrap items-center gap-2 border-t px-4 py-2">
              {confirmedScopes.map((entry) => (
                <Button
                  key={entry.scope_key}
                  variant={entry.scope_key === scopeKey ? "secondary" : "ghost"}
                  size="sm"
                  aria-pressed={entry.scope_key === scopeKey}
                  onClick={() => {
                    if (entry.scope_key !== scopeKey)
                      selectScope(entry.scope_key);
                  }}
                >
                  {scopeLabel(entry)}
                  <span className="text-xs text-muted-foreground tabular-nums">
                    {entry.implementation.target_asset_ids.length}
                  </span>
                </Button>
              ))}
              {!selectedScope && (
                <p className="basis-full text-sm text-muted-foreground">
                  {w(
                    "先确认该网络的实施方案",
                    "Confirm the implementation plan for this network first",
                  )}
                </p>
              )}
            </div>
          )}
        </section>
      )}
      <ErrorNotice error={task.error} />
      {view !== "results" && <ErrorNotice error={generate.error} />}
      {view !== "results" && !activeId && !result && firstChange && (
        <Button variant="outline" onClick={() => onOpen(firstChange)}>
          {w("检查与编辑设备命令", "Review device commands")}
          <ChevronRight className="size-4" />
        </Button>
      )}
      {running && (
        <div
          role="status"
          className="flex items-center gap-3 rounded-lg border bg-card p-4"
        >
          <Loader2 className="size-4 animate-spin text-primary" />
          <span className="text-sm">
            {w(
              "正在后台展开各设备配置，切换页面不会中断。",
              "Generating device configurations in the background; navigation does not interrupt it.",
            )}
          </span>
        </div>
      )}
      {activeTask?.state === "failed" && (
        <p
          role="alert"
          className="rounded-lg border border-destructive/30 p-4 text-sm text-destructive"
        >
          {activeTask.message}
        </p>
      )}
      {result && showResult && (
        <section className="rounded-xl border bg-card">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-3">
            <h3 className="font-medium">
              {w("实施配置", "Implementation configurations")} ·{" "}
              {w("规划", "Plan")} r{result.plan_revision}
            </h3>
            {result.plan_revision !== props.planRevision && (
              <Badge variant="outline">
                {w("历史规划版本", "Historical plan")}
              </Badge>
            )}
          </div>
          {result.changeset_id ? (
            <div className="flex flex-wrap items-center justify-between gap-3 p-5">
              <div>
                <p className="text-sm font-medium">
                  {result.target_count}
                  {w(
                    " 台交换机 · 一个批量配置任务",
                    " switches · one batch configuration",
                  )}
                </p>
                <p className="mt-1 text-xs text-muted-foreground">
                  {domains.map((d) => w(...planDomainNames[d])).join(" / ")}
                </p>
              </div>
              <Button onClick={() => onOpen(result.changeset_id!)}>
                {w("检查与编辑设备命令", "Review device commands")}
                <ChevronRight className="size-4" />
              </Button>
            </div>
          ) : (
            <div className="flex flex-wrap gap-2 p-4">
              {result.groups.map((g) => (
                <button
                  key={g.decision_key}
                  disabled={!g.changeset_id}
                  onClick={() => g.changeset_id && onOpen(g.changeset_id)}
                  className={`max-w-full rounded-lg border px-4 py-3 text-left text-sm transition-colors focus-visible:outline focus-visible:outline-ring ${activeId === g.changeset_id ? "border-primary bg-primary/5" : "hover:bg-muted/40"} disabled:cursor-default disabled:bg-muted/15`}
                >
                  <span className="flex items-center gap-2 font-medium">
                    {g.state !== "generated" && (
                      <CircleAlert className="size-4 text-warning" />
                    )}
                    {w(...planDomainNames[g.domain])} · {g.target_count}
                    {w(" 台设备", " devices")}
                    {g.changeset_id && (
                      <ChevronRight className="ml-auto size-4" />
                    )}
                  </span>
                  {describe(g.decision_key) && (
                    <span className="mt-1 block max-w-96 text-xs text-muted-foreground">
                      {describe(g.decision_key)}
                    </span>
                  )}
                  {g.ready_count !== undefined && (
                    <span className="mt-2 block text-xs text-muted-foreground">
                      {w("待配置", "Needs configuration")} {g.ready_count} ·{" "}
                      {w("已一致", "Matches target")} {g.unchanged_count} ·{" "}
                      {w("需处理", "Needs attention")} {g.attention_count}
                    </span>
                  )}
                  {g.message && (
                    <span className="mt-2 block max-w-96 text-xs text-destructive">
                      {g.message}
                    </span>
                  )}
                </button>
              ))}
            </div>
          )}
        </section>
      )}
    </div>
  );
}
