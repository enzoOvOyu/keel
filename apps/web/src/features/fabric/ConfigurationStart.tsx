import { useEffect, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Loader2, Terminal, ChevronRight, CircleAlert } from "lucide-react";
import { ErrorNotice, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { planDomainNames, roleName, type W } from "./planPresentation";
import { TaskState } from "./TaskRecords";
import type { ConfigurationProps } from "./ConfigurationWorkbench";
type S = components["schemas"];
type Domain = S["FabricConfigurationPlanRequest"]["domains"][number];

export function ConfigurationStart({
  activeId,
  view,
  onOpen,
  w,
  ...props
}: ConfigurationProps & {
  activeId: string | null;
  view: "generate" | "configure" | "results";
  onOpen: (id: string) => void;
  w: W;
}) {
  const [params, setParams] = useSearchParams();
  const cache = useQueryClient();
  const engineering = useEngineering();
  const canWrite = !!engineering.data?.permissions.includes("fabric.configure");
  const implementation = props.plan?.implementation;
  const available = (implementation?.domains || []) as Domain[];
  const [picked, setPicked] = useState<Domain[] | null>(null);
  const domains = (picked || available).filter((d) => available.includes(d));
  const records = useQuery({
    queryKey: [
      ...props.queryKey,
      "configuration-latest-generation",
      props.workspace.revision,
    ],
    enabled: !params.get("configuration_task"),
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/task-records", {
          signal,
          params: {
            query: {
              kind: "configuration_preview",
              workspace_revision: props.workspace.revision,
              limit: 1,
            },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const taskId =
    params.get("configuration_task") || records.data?.items[0]?.task_id;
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
  const result = task.data?.configuration_result;
  const firstChange =
    result?.changeset_id ||
    result?.groups.find((group) => group.changeset_id)?.changeset_id ||
    task.data?.changeset_id;
  useEffect(() => {
    if (view !== "generate" && !activeId && firstChange) onOpen(firstChange);
  }, [view, activeId, firstChange, onOpen]);
  const running = ["queued", "running"].includes(task.data?.state || "");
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
  const [historyOpen, setHistoryOpen] = useState(false);
  const history = useInfiniteQuery({
    queryKey: [
      ...props.queryKey,
      "configuration-artifacts",
      task.data?.updated_at,
    ],
    enabled: historyOpen,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/configuration/changesets", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const groups = implementation?.network_context?.groups || [];
  const describe = (key: string) => {
    const assignment = implementation?.assignments.find(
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
      {view === "generate" && (
        <section className="overflow-hidden rounded-xl border bg-card">
          <div className="flex flex-wrap items-start justify-between gap-4 border-b p-5">
            <div>
              <h2 className="text-lg font-semibold">
                {w("配置范围与生成", "Scope & generation")}
              </h2>
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <Badge variant="outline">
                {w("规划", "Plan")} r{props.planRevision} ·{" "}
                {implementation?.target_asset_ids.length || 0}
                {w(" 台设备", " devices")}
              </Badge>{" "}
              <Button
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
            </div>
          </div>
          <div className="space-y-5 p-5">
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
              {available.map((domain) => {
                const count = new Set(
                  implementation?.assignments
                    .filter((a) => a.domain === domain)
                    .flatMap((a) => a.asset_ids),
                ).size;
                return (
                  <label
                    key={domain}
                    className={`flex cursor-pointer items-start gap-3 rounded-lg border p-4 transition-colors hover:bg-muted/30 ${domains.includes(domain) ? "border-primary/40 bg-primary/5" : ""}`}
                  >
                    <Checkbox
                      className="mt-0.5"
                      checked={domains.includes(domain)}
                      disabled={running || generate.isPending}
                      onCheckedChange={(v) =>
                        setPicked(
                          v === true
                            ? [...domains, domain]
                            : domains.filter((d) => d !== domain),
                        )
                      }
                    />
                    <div>
                      <p className="text-sm font-medium">
                        {w(...planDomainNames[domain])}
                      </p>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {count}
                        {w(
                          " 台已确认配置目标",
                          " devices with confirmed targets",
                        )}
                      </p>
                    </div>
                  </label>
                );
              })}
            </div>
            {groups.length > 0 && (
              <details className="rounded-lg border">
                <summary className="cursor-pointer px-4 py-3 text-sm">
                  {w("查看设备范围", "View device scope")}
                </summary>
                <div className="overflow-x-auto border-t">
                  <table className="w-full text-left text-sm">
                    <thead className="bg-muted/25 text-xs text-muted-foreground">
                      <tr>
                        <th className="px-4 py-3 font-medium">
                          {w("网络 / 设备", "Network / devices")}
                        </th>
                        <th className="px-4 py-3 font-medium">
                          {w("型号与角色", "Model & role")}
                        </th>
                        <th className="px-4 py-3 font-medium">
                          {w("实施范围", "Implementation scope")}
                        </th>
                        <th className="px-4 py-3 text-right font-medium">
                          {w("设备数", "Devices")}
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {groups.map((g) => (
                        <tr key={g.group_ref} className="border-t">
                          <td className="px-4 py-3">
                            {g.plane_name ||
                              w("未登记网络", "Network not recorded")}
                          </td>
                          <td className="px-4 py-3">
                            <p>
                              {g.model_name ||
                                w("型号未登记", "Model not recorded")}
                            </p>
                            <p className="mt-1 text-xs text-muted-foreground">
                              {g.roles.map((r) => roleName(r, w)).join(" / ") ||
                                "—"}
                            </p>
                          </td>
                          <td className="px-4 py-3">
                            {domains
                              .filter((d) =>
                                implementation?.assignments.some(
                                  (a) =>
                                    a.domain === d &&
                                    a.asset_ids.some((id) =>
                                      g.asset_ids.includes(id),
                                    ),
                                ),
                              )
                              .map((d) => w(...planDomainNames[d]))
                              .join(" / ") ||
                              w("待明确配置目标", "Targets not defined")}
                          </td>
                          <td className="px-4 py-3 text-right tabular-nums">
                            {g.asset_ids.length}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </details>
            )}
            {!implementation && (
              <p className="rounded-lg border border-dashed p-4 text-sm text-muted-foreground">
                {w(
                  "尚无已确认的网络规划，请先在网络规划确认实施目标。",
                  "Confirm the implementation targets in Network Plan first.",
                )}
              </p>
            )}
            <ErrorNotice error={generate.error || records.error} />
          </div>
        </section>
      )}
      <ErrorNotice error={task.error} />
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
      {task.data?.state === "failed" && (
        <p
          role="alert"
          className="rounded-lg border border-destructive/30 p-4 text-sm text-destructive"
        >
          {task.data.message}
        </p>
      )}
      {result && (!result.changeset_id || view === "generate") && (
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
      {(view === "generate" || !activeId) && (
        <details
          className="rounded-xl border bg-card"
          onToggle={(e) => setHistoryOpen(e.currentTarget.open)}
        >
          <summary className="cursor-pointer px-5 py-4 text-sm font-medium">
            {w(
              "已有配置与实施记录",
              "Existing configurations & implementations",
            )}
          </summary>
          <ErrorNotice error={history.error} />
          {history.data?.pages
            .flatMap((p) => p.items)
            .map((c) => (
              <button
                key={c.changeset_id}
                onClick={() => onOpen(c.changeset_id)}
                className="flex w-full items-center gap-3 border-t px-5 py-3 text-left text-sm hover:bg-muted/30"
              >
                <div className="flex-1">
                  <p>
                    {c.target_count}
                    {w(" 台设备", " devices")} · {c.profile_name}
                  </p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {w("规划", "Plan")} r{c.plan_revision} ·{" "}
                    <DateValue value={c.created_at} />
                  </p>
                </div>
                <TaskState state={c.state} />
                <ChevronRight className="size-4" />
              </button>
            ))}
          {history.data?.pages[0]?.items.length === 0 && (
            <p className="px-5 pb-4 text-sm text-muted-foreground">
              {w("尚无生成配置。", "No configurations yet.")}
            </p>
          )}
          {history.hasNextPage && (
            <Button
              className="m-3"
              variant="ghost"
              disabled={history.isFetchingNextPage}
              onClick={() => history.fetchNextPage()}
            >
              {w("更多配置", "More configurations")}
            </Button>
          )}
        </details>
      )}
    </div>
  );
}
