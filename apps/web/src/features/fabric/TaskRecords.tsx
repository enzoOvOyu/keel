import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { RefreshCw, Loader2, ArrowRight, ListChecks } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { planDomainNames } from "./planPresentation";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams } from "@/routing";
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
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice, DateValue } from "../admin/common";
import { fabricDestination } from "./navigation";
type S = components["schemas"];
type Kind = S["FabricTaskRecord"]["kind"];
export const taskNames: Record<Kind, [string, string]> = {
  plan_generation: ["网络规划核查", "Network planning review"],
  device_review: ["实施信息核查", "Device input review"],
  configuration_commands: ["AI 命令建议", "AI command suggestion"],
  configuration_preview: ["交换机配置生成", "Switch configuration generation"],
  discovery: ["设备发现与回采", "Device discovery"],
  ztp: ["ZTP / 设备接入", "ZTP / onboarding"],
  configuration_execution: ["配置变更与执行", "Configuration execution"],
  configuration_readback: ["配置回采核查", "Configuration readback"],
  plan_import: ["历史规划导入", "Legacy plan import"],
};
const states: Record<string, [string, string]> = {
  managed: ["已确认纳管", "Managed"],
  awaiting_management: ["待核查管理通道", "Awaiting management check"],
  queued: ["等待处理", "Queued"],
  running: ["正在处理", "Running"],
  succeeded: ["已完成", "Completed"],
  failed: ["失败", "Failed"],
  preview: ["待确认", "Preview"],
  submitted: ["执行中", "Executing"],
  approved: ["已批准", "Approved"],
  verified: ["已核查", "Verified"],
  reconciled: ["已回写", "Reconciled"],
  needs_attention: ["需处理", "Needs attention"],
  published: ["等待设备接入", "Awaiting onboarding"],
};
export function TaskState({ state }: { state: string }) {
  const { i18n } = useTranslation();
  return (
    <Badge
      variant={
        ["failed", "needs_attention"].includes(state)
          ? "destructive"
          : "outline"
      }
    >
      {["queued", "running", "submitted"].includes(state) && (
        <Loader2 className="mr-1 size-3 animate-spin" />
      )}
      {states[state]?.[i18n.language.startsWith("en") ? 1 : 0] || state}
    </Badge>
  );
}
function sourceLink(
  kind: Kind,
  id: string,
  params: URLSearchParams,
  state?: string,
  scopeKey?: string,
) {
  const q = new URLSearchParams(params);
  q.delete("activity");
  q.delete("activity_kind");
  q.delete("kind");
  q.delete("changeset");
  q.delete("configuration_task");
  q.delete("configuration_view");
  q.delete("config_asset");
  if (scopeKey) q.set("plan_scope", scopeKey);
  if (kind === "discovery") {
    q.set("task", id);
    return fabricDestination("devices", q);
  }
  if (kind === "ztp") {
    q.set("ztp_batch", id);
    return fabricDestination("ztp", q);
  }
  if (kind === "configuration_execution" || kind === "configuration_readback") {
    q.set("changeset", id);
    if (state !== "preview" && state !== "approved")
      q.set("configuration_view", "results");
    return fabricDestination("configuration", q);
  }
  if (kind === "configuration_preview") {
    q.set("configuration_task", id);
    return fabricDestination("configuration", q);
  }
  return fabricDestination(kind === "device_review" ? "devices" : "plan", q);
}
export function TaskRecords({ queryKey }: { queryKey: unknown[] }) {
  const { i18n } = useTranslation();
  const w = (z: string, e: string) => (i18n.language.startsWith("en") ? e : z);
  const [params, setParams] = useSearchParams();
  const kind = (params.get("kind") || "all") as Kind | "all";
  const [cursors, setCursors] = useState<(string | undefined)[]>([undefined]);
  const cursor = cursors[cursors.length - 1];
  const records = useQuery({
    queryKey: [...queryKey, "task-records", kind, cursor],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/task-records", {
          signal,
          params: {
            query: {
              kind: kind === "all" ? undefined : kind,
              limit: 25,
              cursor,
            },
          },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      q.state.data?.items.some((t) =>
        ["queued", "running", "submitted", "published"].includes(t.state),
      )
        ? 5000
        : false,
    retry: false,
  });
  const id = params.get("activity");
  const selectedKind = params.get("activity_kind") || kind;
  const isBackground = [
    "plan_generation",
    "device_review",
    "configuration_preview",
    "configuration_commands",
  ].includes(selectedKind);
  const task = useQuery({
    queryKey: [...queryKey, "background-task", id],
    enabled: !!id && isBackground,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/background-tasks/{task_id}", {
          signal,
          params: { path: { task_id: id! } },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      ["queued", "running"].includes(q.state.data?.state || "") ? 1500 : false,
    retry: false,
  });
  const open = (row: S["FabricTaskRecord"]) =>
    setParams((p) => {
      p.set("activity", row.task_id);
      p.set("activity_kind", row.kind);
      return p;
    });
  const selected = records.data?.items.find(
    (v) => v.task_id === id && v.kind === selectedKind,
  );
  const detail = task.data;
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 text-lg font-semibold">
            <ListChecks className="size-5 text-primary" />
            {w("任务列表", "Tasks")}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {w(
              "统一查看核查、设备接入和配置任务；后台任务不随页面切换中断。",
              "Review checks, onboarding and configuration tasks. Background work continues across pages.",
            )}
          </p>
        </div>
        <div className="flex gap-2">
          <Select
            value={kind}
            onValueChange={(value) => {
              setCursors([undefined]);
              setParams((p) => {
                p.set("kind", value);
                p.delete("activity");
                p.delete("activity_kind");
                return p;
              });
            }}
          >
            <SelectTrigger
              className="w-52"
              aria-label={w("任务类型", "Task type")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{w("全部任务", "All tasks")}</SelectItem>
              {Object.entries(taskNames).map(([k, n]) => (
                <SelectItem key={k} value={k}>
                  {w(...n)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button
            variant="outline"
            size="icon"
            aria-label={w("刷新任务", "Refresh tasks")}
            onClick={() => records.refetch()}
          >
            <RefreshCw
              className={`size-4 ${records.isFetching ? "animate-spin" : ""}`}
            />
          </Button>
        </div>
      </div>
      <ErrorNotice error={records.error} retry={() => records.refetch()} />
      <div className="rounded-xl border bg-card">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{w("任务", "Task")}</TableHead>
              <TableHead>{w("状态", "Status")}</TableHead>
              <TableHead>{w("设备 / 记录", "Targets / records")}</TableHead>
              <TableHead>{w("创建时间", "Created")}</TableHead>
              <TableHead>{w("操作", "Action")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {records.isPending ? (
              <TableRow>
                <TableCell colSpan={5}>
                  <Skeleton className="h-24" />
                </TableCell>
              </TableRow>
            ) : (
              records.data?.items.map((row) => (
                <TableRow
                  key={`${row.kind}:${row.task_id}`}
                  className={
                    id === row.task_id && selectedKind === row.kind
                      ? "bg-primary/5"
                      : ""
                  }
                >
                  <TableCell>
                    <span className="font-medium">
                      {w(...taskNames[row.kind])}
                    </span>
                    <span className="mt-1 block text-xs text-muted-foreground">
                      {w("输入版本", "Input")} r{row.workspace_revision}
                    </span>
                  </TableCell>
                  <TableCell>
                    <TaskState state={row.state} />
                  </TableCell>
                  <TableCell className="tabular-nums">
                    {row.target_count}
                  </TableCell>
                  <TableCell>
                    <DateValue value={row.created_at} />
                  </TableCell>
                  <TableCell>
                    <Button variant="ghost" size="sm" onClick={() => open(row)}>
                      {w("查看详情", "View details")}
                      <ArrowRight className="size-3" />
                    </Button>
                  </TableCell>
                </TableRow>
              ))
            )}
            {records.data && !records.data.items.length && (
              <TableRow>
                <TableCell
                  colSpan={5}
                  className="h-32 text-center text-muted-foreground"
                >
                  {w("尚无此类任务", "No tasks of this type yet")}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
        <div className="flex justify-end gap-2 border-t p-3">
          <Button
            variant="outline"
            size="sm"
            disabled={cursors.length === 1}
            onClick={() => setCursors((v) => v.slice(0, -1))}
          >
            {w("上一页", "Previous")}
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={!records.data?.has_more}
            onClick={() => setCursors((v) => [...v, records.data?.next_cursor])}
          >
            {w("下一页", "Next")}
          </Button>
        </div>
      </div>
      <Sheet
        open={!!id}
        onOpenChange={(value) => {
          if (!value)
            setParams(
              (p) => {
                p.delete("activity");
                p.delete("activity_kind");
                return p;
              },
              { replace: true },
            );
        }}
      >
        <SheetContent className="overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>
              {taskNames[selectedKind as Kind]
                ? w(...taskNames[selectedKind as Kind])
                : w("任务详情", "Task details")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "任务状态和结果保存在当前项目，不因切页丢失。",
                "Task status and results stay with this project.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-5 p-6">
            <ErrorNotice error={task.error} />
            {isBackground && task.isPending ? (
              <Skeleton className="h-32" />
            ) : (
              <>
                <TaskState
                  state={detail?.state || selected?.state || "queued"}
                />
                {detail?.message && (
                  <p
                    role="alert"
                    className="rounded-lg border border-destructive/30 p-3 text-sm text-destructive"
                  >
                    {detail.message}
                  </p>
                )}
                {detail?.configuration_result && (
                  <div className="space-y-3">
                    <p className="text-sm font-medium">
                      {w("规划", "Plan")} r
                      {detail.configuration_result.plan_revision} ·{" "}
                      {detail.configuration_result.target_count}
                      {w(" 台设备", " devices")}
                    </p>
                    {detail.configuration_result.groups.map((g) => (
                      <div
                        key={g.decision_key}
                        className="rounded-lg border p-3 text-sm"
                      >
                        <p>
                          {w(...planDomainNames[g.domain])} · {g.target_count}
                          {w(" 台设备", " devices")}
                        </p>
                        {g.message && (
                          <p className="mt-1 text-muted-foreground">
                            {g.message}
                          </p>
                        )}
                      </div>
                    ))}
                  </div>
                )}
                {detail?.command_suggestion && (
                  <div className="space-y-3 rounded-lg border p-4">
                    <p className="font-medium">
                      {detail.command_suggestion.summary}
                    </p>
                    <pre className="max-h-96 overflow-auto whitespace-pre-wrap text-xs leading-6">
                      {detail.command_suggestion.script}
                    </pre>
                    <p className="text-xs text-muted-foreground">
                      {w(
                        "命令建议未自动保存或执行。",
                        "Suggestion was not automatically saved or executed.",
                      )}
                    </p>
                  </div>
                )}
                {detail?.planning_result && (
                  <>
                    <p className="font-medium">
                      {detail.planning_result.plan.implementation?.summary}
                    </p>
                    {detail.planning_result.decisions.map((d) => (
                      <div
                        key={d.decision_key}
                        className="rounded-lg border p-4 text-sm"
                      >
                        <p className="font-medium">
                          {d.model_name ||
                            w("型号未登记", "Model not recorded")}{" "}
                          · {d.role} · {d.asset_ids.length}
                          {w("台", " devices")}
                        </p>
                        <p className="mt-2 text-muted-foreground">
                          {d.options.find(
                            (p) =>
                              p.profile_id === d.selected_profile_id &&
                              p.revision === d.selected_profile_revision,
                          )?.name ||
                            w("待选择适用配置", "Select a compatible profile")}
                        </p>
                        {detail.planning_result?.plan.implementation?.advice
                          .filter((a) => a.decision_key === d.decision_key)
                          .map((a) => (
                            <p key={a.decision_key} className="mt-2">
                              {a.recommendation}
                            </p>
                          ))}
                      </div>
                    ))}
                  </>
                )}
                {detail?.preparation_result?.preparation_review && (
                  <>
                    <p>
                      {detail.preparation_result.preparation_review.summary}
                    </p>
                    {detail.preparation_result.preparation_review.advice.map(
                      (a) => (
                        <div
                          key={a.group_ref}
                          className="rounded-lg border p-4 text-sm"
                        >
                          <p className="font-medium">{a.finding}</p>
                          <p className="mt-2 text-muted-foreground">
                            {a.recommendation}
                          </p>
                        </div>
                      ),
                    )}
                  </>
                )}
                {detail?.changeset_id ||
                detail?.command_suggestion?.changeset_id ? (
                  <Button asChild>
                    <Link
                      to={sourceLink(
                        "configuration_execution",
                        (detail.changeset_id ||
                          detail.command_suggestion!.changeset_id)!,
                        params,
                        "preview",
                        detail.request?.configuration_plan?.scope_key,
                      )}
                    >
                      {w("查看配置核查结果", "Open configuration result")}
                      <ArrowRight className="size-4" />
                    </Link>
                  </Button>
                ) : (
                  <Button variant="outline" asChild>
                    <Link
                      to={sourceLink(
                        selectedKind as Kind,
                        id!,
                        params,
                        selected?.state,
                        detail?.request?.planning?.scope_key,
                      )}
                    >
                      {w("打开业务工作区", "Open workspace")}
                      <ArrowRight className="size-4" />
                    </Link>
                  </Button>
                )}
                <p className="text-xs text-muted-foreground">
                  {w(
                    "执行日志及设备级结果沿原业务详情查看。",
                    "Native execution logs and device outcomes remain in the original task detail.",
                  )}
                </p>
              </>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
