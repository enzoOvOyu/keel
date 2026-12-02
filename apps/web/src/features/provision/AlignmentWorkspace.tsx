import { ImplementationParameters } from "../kickoff/ImplementationParameters";
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowRight,
  ClipboardCheck,
  ListFilter,
  Play,
  Search,
} from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Link, useSearchParams } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { AlignmentNetworkPlan } from "./AlignmentNetworkPlan";
import { AlignmentRelease } from "./AlignmentRelease";
import { AlignmentPlan } from "./AlignmentPlan";
import { AlignmentCommands } from "./AlignmentCommands";
import { AlignmentComparison } from "./AlignmentComparison";
import { AlignmentCollection } from "./AlignmentCollection";
import { AlignmentDelivery } from "./AlignmentDelivery";
import { AlignmentExecution } from "./AlignmentExecution";
import {
  nextAlignmentAction,
  actionLabel,
  differenceGroup,
  type AlignmentMode,
  alignmentState,
  canCollectAlignment,
  isSimulation,
  pendingDeliveryIdentity,
} from "./AlignmentModel";
import {
  useProvisionBaseline,
  useProvisionBatch,
  useProvisionBatches,
  useProvisionTargetEvents,
} from "./Execution";
import { hasRecordableBaseline } from "./ExecutionShared";
import type { Scope, Target, Words } from "./ExecutionShared";
import { InventoryEvidence } from "./InventoryEvidence";
import { TargetKind } from "./TargetKind";

const statuses = {
  mismatch: ["有差异", "Differences"],
  failed: ["采集失败", "Collection failed"],
  noAccess: ["缺少首启信息", "Missing first-boot information"],
  uncollected: ["待采集", "Ready to collect"],
  pending: ["采集中", "Collecting"],
  passed: ["待写入 CMDB", "Ready to record"],
  recordIssues: ["观测待处理", "Observation issues"],
  recorded: ["基线已写入", "Baseline recorded"],
  delivered: ["已交付", "Delivered"],
  simulated: ["模拟", "Simulation"],
  preinstall: ["待装机", "Awaiting installation"],
} as const;

function statusLabel(state: keyof typeof statuses, w: Words) {
  return w(statuses[state][0], statuses[state][1]);
}

export function AlignmentWorkspace({
  scope,
  cacheKey,
}: {
  scope: Scope;
  cacheKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w: Words = (zh, en) => (i18n.language.startsWith("zh") ? zh : en);
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const list = useProvisionBatches(cacheKey);
  const batches = list.data?.pages.flatMap((page) => page.items) ?? [];
  const batchID = params.get("batch_id") || batches[0]?.batch_id;
  const detail = useProvisionBatch(cacheKey, batchID);
  const batch = detail.data?.batch;
  const delivery = params.get("section") === "delivery";
  const patch = (values: Record<string, string | undefined>, replace = false) =>
    setParams(
      (previous) => {
        const next = new URLSearchParams(previous);
        for (const [key, value] of Object.entries(values)) {
          if (value) next.set(key, value);
          else next.delete(key);
        }
        return next;
      },
      { replace },
    );
  const refresh = () => void cache.invalidateQueries({ queryKey: cacheKey });

  return (
    <div className="mx-auto max-w-[100rem] min-w-0 space-y-4">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">
          {w("配置拉齐", "Configuration alignment")}
        </h1>
        <Button
          variant={delivery ? "secondary" : "outline"}
          size="sm"
          onClick={() =>
            patch({
              section: delivery ? undefined : "delivery",
              batch_id: batchID,
            })
          }
        >
          {delivery ? <ListFilter /> : <ClipboardCheck />}
          {delivery
            ? w("返回设备核验", "Back to devices")
            : w("交付设备", "Deliver devices")}
        </Button>
      </header>
      {(batches.length > 0 || batchID) && (
        <div className="flex flex-wrap items-center gap-3 border-b pb-3">
          <label htmlFor="alignment-batch" className="text-sm font-medium">
            {w("装机批次", "Installation batch")}
          </label>
          <Select
            value={batchID}
            onValueChange={(id) =>
              patch({
                batch_id: id,
                target_id: undefined,
                alignment_state: undefined,
                issue: undefined,
                q: undefined,
              })
            }
          >
            <SelectTrigger id="alignment-batch" className="min-w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {batchID &&
                !batches.some((item) => item.batch_id === batchID) && (
                  <SelectItem value={batchID}>
                    {w("当前批次", "Current batch")}
                  </SelectItem>
                )}
              {batches.map((item) => (
                <SelectItem key={item.batch_id} value={item.batch_id}>
                  <DateValue value={item.created_at} /> · {item.target_count}{" "}
                  {w("台", "devices")}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <div className="ml-auto flex flex-wrap items-start gap-2">
            {batch && scope.permissions.includes("provision.plan.write") && (
              <AlignmentRelease
                key={batch.batch_id}
                scope={scope}
                batch={batch.batch_id}
                revision={batch.cmdb_revision_id}
                current={
                  detail.data?.targets.find((t) => !t.delivered_revision_id)
                    ?.alignment_release_id ?? batch.release_id
                }
                refresh={refresh}
                w={w}
              />
            )}
            {batch && (
              <span className="text-xs text-muted-foreground">
                {w("项目规划目标", "Project planning targets")}
              </span>
            )}{" "}
            {batch?.cmdb_revision_id && (
              <ImplementationParameters
                input={{ cmdb_revision_id: batch.cmdb_revision_id }}
              />
            )}
          </div>
          {list.hasNextPage && (
            <Button
              size="sm"
              variant="ghost"
              disabled={list.isFetchingNextPage}
              onClick={() => void list.fetchNextPage()}
            >
              {w("更多批次", "More batches")}
            </Button>
          )}
        </div>
      )}
      <ErrorNotice error={list.error} retry={() => list.refetch()} />
      <ErrorNotice error={detail.error} retry={() => detail.refetch()} />
      {(list.isPending && !batchID) || (batchID && detail.isPending) ? (
        <Skeleton className="h-72" />
      ) : batch && detail.data ? (
        delivery ? (
          <AlignmentDelivery
            key={batch.batch_id}
            scope={scope}
            cacheKey={cacheKey}
            batch={batch}
            targets={detail.data.targets}
            loading={false}
            refresh={refresh}
            w={w}
          />
        ) : (
          <AlignmentReview
            key={batch.batch_id}
            scope={scope}
            cacheKey={cacheKey}
            batchID={batch.batch_id}
            targets={detail.data.targets}
            refresh={refresh}
            w={w}
          />
        )
      ) : !batchID && !list.isError ? (
        <section className="rounded-xl border bg-card p-6">
          <h2 className="font-semibold">
            {w("暂无装机批次", "No installation batches")}
          </h2>
          <Button variant="link" className="mt-1 px-0" asChild>
            <Link to="/provision/pxe">
              {w("前往 PXE 装机", "Go to PXE installation")} <ArrowRight />
            </Link>
          </Button>
        </section>
      ) : null}
    </div>
  );
}

function AlignmentReview({
  scope,
  cacheKey,
  batchID,
  targets,
  refresh,
  w,
}: {
  scope: Scope;
  cacheKey: unknown[];
  batchID: string;
  targets: Target[];
  refresh: () => void;
  w: Words;
}) {
  const [params, setParams] = useSearchParams();
  const [selected, setSelected] = useState<string[]>([]);
  const [collection, setCollection] = useState<{
    ids: string[];
    mode: AlignmentMode;
    suggestedKeys?: string[];
  }>();
  const query = params.get("q") ?? "";
  const filter = params.get("alignment_state") ?? "all";
  const id = params.get("target_id");
  const term = query.trim().toLowerCase();
  const counts = new Map<string, number>();
  for (const item of targets) {
    const state = alignmentState(item);
    counts.set(state, (counts.get(state) ?? 0) + 1);
  }
  const stage = params.get("stage") || "plan";
  const issue = params.get("issue");
  const rows = targets.filter(
    (item) =>
      (!issue || issue in (item.baseline?.differences ?? {})) &&
      (filter === "all" || alignmentState(item) === filter) &&
      [
        item.display_name,
        item.asset_id,
        item.target_id,
        item.installed_management_address,
        item.installed_serial_number,
      ].some((value) => value?.toLowerCase().includes(term)),
  );
  const target =
    rows.find((item) => item.target_id === id) ??
    ["mismatch", "failed", "noAccess", "recordIssues", "uncollected", "passed"]
      .map((state) => rows.find((item) => alignmentState(item) === state))
      .find(Boolean) ??
    rows[0];
  const canExecute = scope.permissions.includes("provision.execute");
  const selectable = rows.filter(canCollectAlignment);
  const selectableIDs = new Set(selectable.map((item) => item.target_id));
  const chosen = selected.filter((key) => selectableIDs.has(key));
  const chosenIDs = new Set(chosen);
  const groupTargets = selectable.filter((t) => chosenIDs.has(t.target_id));
  const groupAction = nextAlignmentAction(groupTargets);
  const allSelected =
    selectable.length > 0 && chosen.length === selectable.length;
  const update = (key: string, value?: string) =>
    setParams(
      (previous) => {
        const next = new URLSearchParams(previous);
        next.set("batch_id", batchID);
        if (value) next.set(key, value);
        else next.delete(key);
        if (key !== "target_id" && key !== "stage") next.delete("target_id");
        if (key === "alignment_state") next.delete("issue");
        return next;
      },
      { replace: key === "q" },
    );

  return (
    <>
      <nav
        aria-label={w("实施工作台", "Implementation workbench")}
        className="flex gap-1 border-b"
      >
        {[
          ["plan", w("方案编制", "Plan")],
          ["commands", w("命令实施", "Commands")],
          ["results", w("实施结果", "Results")],
        ].map(([key, title]) => (
          <Button
            key={key}
            size="sm"
            variant="ghost"
            aria-pressed={stage === key}
            className={
              stage === key
                ? "rounded-none border-b-2 border-primary text-primary"
                : ""
            }
            onClick={() => {
              setSelected([]);
              update("stage", key);
            }}
          >
            {title}
          </Button>
        ))}
      </nav>
      <div className="flex flex-wrap items-center gap-2">
        {issue && (
          <Button
            size="sm"
            variant="outline"
            onClick={() => update("issue", undefined)}
          >
            {differenceGroup(issue, w)} ×
          </Button>
        )}
        {(["all", ...Object.keys(statuses)] as const)
          .filter(
            (state) => state === "all" || state === filter || counts.has(state),
          )
          .map((state) => (
            <Button
              key={state}
              size="sm"
              variant={filter === state ? "secondary" : "ghost"}
              aria-pressed={filter === state}
              onClick={() =>
                update("alignment_state", state === "all" ? undefined : state)
              }
            >
              {state === "all"
                ? w("全部设备", "All devices")
                : statusLabel(state as keyof typeof statuses, w)}
              <span className="tabular-nums text-muted-foreground">
                {state === "all" ? targets.length : (counts.get(state) ?? 0)}
              </span>
            </Button>
          ))}
      </div>
      <div className="grid min-w-0 items-start gap-4 lg:grid-cols-[minmax(17rem,0.8fr)_minmax(0,2fr)]">
        <section
          className="min-w-0 overflow-hidden rounded-xl border bg-card"
          aria-label={w("装机设备", "Installation devices")}
        >
          <div className="grid gap-3 border-b p-3">
            <div className="relative">
              <Search className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground" />
              <Input
                type="search"
                className="pl-8"
                aria-label={w("搜索设备", "Search devices")}
                placeholder={w(
                  "搜索设备、序列号或管理地址",
                  "Search device, serial or address",
                )}
                value={query}
                onChange={(event) => update("q", event.target.value)}
              />
            </div>
            {stage === "commands" && canExecute && selectable.length > 0 && (
              <div className="flex flex-wrap items-center justify-between gap-2">
                <label className="flex items-center gap-2 text-xs font-medium">
                  <Checkbox
                    checked={
                      allSelected || (chosen.length > 0 && "indeterminate")
                    }
                    onCheckedChange={(checked) =>
                      setSelected(checked === true ? [...selectableIDs] : [])
                    }
                  />
                  {w("选择本组设备", "Select eligible devices")}
                </label>
                {chosen.length > 0 && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => setSelected([])}
                  >
                    {w("清除选择", "Clear")}
                  </Button>
                )}
              </div>
            )}
          </div>
          <ul className="max-h-[34rem] divide-y overflow-y-auto">
            {rows.map((item) => (
              <li
                key={item.target_id}
                className="flex min-w-0 items-center gap-2 px-3 py-2.5 has-[button[aria-pressed=true]]:bg-primary/5"
              >
                {stage === "commands" &&
                  canExecute &&
                  canCollectAlignment(item) && (
                    <Checkbox
                      aria-label={w("选中 ", "Select ") + item.display_name}
                      checked={selected.includes(item.target_id)}
                      onCheckedChange={(checked) =>
                        setSelected((current) =>
                          checked === true
                            ? [...current, item.target_id]
                            : current.filter((key) => key !== item.target_id),
                        )
                      }
                    />
                  )}
                <button
                  type="button"
                  aria-pressed={
                    !chosen.length && target?.target_id === item.target_id
                  }
                  onClick={() => {
                    setSelected([]);
                    update("target_id", item.target_id);
                  }}
                  className="min-w-0 flex-1 rounded-md p-1 text-left hover:bg-muted/60 focus-visible:outline-2 focus-visible:outline-ring"
                >
                  <span
                    className="block truncate text-sm font-medium"
                    title={item.display_name}
                  >
                    {item.display_name}
                  </span>
                  <TargetKind
                    assetType={item.asset_type}
                    role={item.device_role}
                    expectedGPUCount={item.baseline?.expected_gpu_count}
                  />
                  <span
                    className={`mt-0.5 block text-xs ${["failed", "mismatch"].includes(alignmentState(item)) ? "text-destructive" : "text-muted-foreground"}`}
                  >
                    {statusLabel(alignmentState(item), w)}
                    {Object.keys(item.baseline?.differences ?? {}).length > 0 &&
                      " · " +
                        differenceGroup(
                          Object.keys(item.baseline!.differences)[0],
                          w,
                        )}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          {!rows.length && (
            <p className="p-4 text-sm text-muted-foreground">
              {w("没有符合条件的设备。", "No matching devices.")}
            </p>
          )}
        </section>
        {stage === "commands" && chosen.length > 0 ? (
          <section className="min-w-0 rounded-xl border bg-card p-4">
            <header className="flex flex-wrap items-center justify-between gap-3 border-b pb-3">
              <h2 className="text-lg font-semibold">
                {w("已选设备", "Selected devices")} · {chosen.length}
              </h2>
              <Button
                size="sm"
                onClick={() =>
                  setCollection({ ids: chosen, mode: groupAction })
                }
              >
                <Play />
                {actionLabel(groupAction, w)}
              </Button>
            </header>
            <div className="flex flex-wrap gap-3 py-3 text-sm">
              {Array.from(
                new Set(
                  groupTargets.flatMap((t) =>
                    Object.keys(t.baseline?.differences ?? {}).map((key) =>
                      differenceGroup(key, w),
                    ),
                  ),
                ),
              ).map((group) => (
                <span key={group}>
                  {group} ·{" "}
                  {
                    groupTargets.filter((t) =>
                      Object.keys(t.baseline?.differences ?? {}).some(
                        (key) => differenceGroup(key, w) === group,
                      ),
                    ).length
                  }{" "}
                  {w("台", "devices")}
                </span>
              ))}
            </div>
            <ul className="max-h-[58vh] divide-y overflow-auto">
              {groupTargets.map((t) => (
                <li key={t.target_id}>
                  <button
                    className="flex w-full items-center justify-between gap-2 px-2 py-3 text-left text-sm hover:bg-muted"
                    onClick={() => {
                      setSelected([]);
                      update("target_id", t.target_id);
                    }}
                  >
                    <strong>{t.display_name}</strong>
                    <span>
                      {statusLabel(alignmentState(t), w)} ·{" "}
                      {w("查看设备", "Inspect")} →
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          </section>
        ) : (
          target && (
            <AlignmentDevice
              key={target.target_id}
              target={target}
              cacheKey={cacheKey}
              scope={scope}
              w={w}
              refresh={refresh}
              collect={(mode, suggestedKeys) =>
                setCollection({ ids: [target.target_id], mode, suggestedKeys })
              }
              deliver={() =>
                setParams((previous) => {
                  const next = new URLSearchParams(previous);
                  next.set("batch_id", batchID);
                  next.set("section", "delivery");
                  return next;
                })
              }
            />
          )
        )}
      </div>
      {collection && (
        <AlignmentCollection
          scope={scope}
          cacheKey={cacheKey}
          batchID={batchID}
          targets={targets.filter((item) =>
            collection.ids.includes(item.target_id),
          )}
          mode={collection.mode}
          suggestedKeys={collection.suggestedKeys}
          onClose={() => setCollection(undefined)}
          onSubmitted={() => {
            update(
              "stage",
              collection.mode === "preview" ? "commands" : "results",
            );
            setCollection(undefined);
            setSelected([]);
            refresh();
          }}
          w={w}
        />
      )}
    </>
  );
}

function AlignmentDevice({
  target,
  cacheKey,
  scope,
  w,
  refresh,
  collect,
  deliver,
}: {
  target: Target;
  cacheKey: unknown[];
  scope: Scope;
  w: Words;
  refresh: () => void;
  collect: (mode: AlignmentMode, suggestedKeys?: string[]) => void;
  deliver: () => void;
}) {
  const state = alignmentState(target);
  const simulated = isSimulation(target);
  const [recordOpen, setRecordOpen] = useState(false);
  const [showComponents, setShowComponents] = useState(false);
  const baseline = target.baseline;
  const [params] = useSearchParams();
  const stage = params.get("stage") || "plan";
  const nextAction = nextAlignmentAction([target]);
  const inventory = useProvisionBaseline(
    cacheKey,
    stage === "results" && showComponents ? baseline?.baseline_id : undefined,
  );
  const boot = useProvisionTargetEvents(
    cacheKey,
    target,
    target.state === "installed" && !baseline?.collected_at,
  );
  const firstBoot = boot.data?.items.find(
    ({ report, attempt }) =>
      attempt === target.attempt && report.stage === "installed",
  )?.report;
  const observed = baseline?.collected_at
    ? baseline.actual
    : ({
        ...(firstBoot?.os_version ? { os: firstBoot.os_version } : null),
        ...(firstBoot?.kernel_version
          ? { kernel: firstBoot.kernel_version }
          : null),
      } as Record<string, string>);
  const pendingObservations =
    baseline?.observations?.filter((item) =>
      ["candidate", "conflict", "rejected"].includes(item.status),
    ).length ?? 0;
  const mayExecute = scope.permissions.includes("provision.execute");
  const mayApprove = scope.permissions.includes("provision.approve");
  const canRecord = !simulated && mayApprove && hasRecordableBaseline(baseline);
  const canReconcileLegacy =
    !simulated &&
    mayExecute &&
    baseline?.state === "pending" &&
    !baseline.collection_id;
  const action = useMutation({
    mutationFn: (kind: "record" | "reconcile") => {
      const params = {
        path: { baseline_id: baseline!.baseline_id },
        header: csrfHeaders(),
      };
      return kind === "record"
        ? api
            .POST("/provision/baselines/{baseline_id}/record-facts", { params })
            .then(unwrap)
        : api
            .POST("/provision/baselines/{baseline_id}/reconcile", { params })
            .then(unwrap);
    },
    onSuccess: () => {
      setRecordOpen(false);
      refresh();
    },
  });

  return (
    <section className="min-w-0 overflow-hidden rounded-xl border bg-card">
      <header className="flex flex-wrap items-start justify-between gap-3 border-b p-4">
        <div className="min-w-0">
          <h2 className="break-words text-lg font-semibold">
            {target.display_name}
          </h2>
          <div className="mt-1.5 flex flex-wrap items-center gap-2">
            <TargetKind
              assetType={target.asset_type}
              role={target.device_role}
              expectedGPUCount={baseline?.expected_gpu_count}
              assemblyPath={target.assembly_template_path}
            />
            <Badge
              variant={
                state === "failed" || state === "mismatch"
                  ? "destructive"
                  : "secondary"
              }
            >
              {statusLabel(state, w)}
            </Badge>
            {simulated && (
              <span className="text-xs text-muted-foreground">
                {w("模拟设备", "Simulated target")}
              </span>
            )}
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          {stage === "commands" &&
            mayExecute &&
            canCollectAlignment(target) && (
              <Button
                size="sm"
                variant={
                  canRecord && state === "passed" ? "outline" : "default"
                }
                onClick={() => collect(nextAction)}
              >
                <Play /> {actionLabel(nextAction, w)}
              </Button>
            )}
          {stage === "commands" &&
            nextAction !== "collect" &&
            mayExecute &&
            canCollectAlignment(target) && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => collect("collect")}
              >
                {w("重新采集", "Collect again")}
              </Button>
            )}
          {stage === "results" && canReconcileLegacy && (
            <Button
              size="sm"
              variant="outline"
              disabled={action.isPending}
              onClick={() => action.mutate("reconcile")}
            >
              {w("同步早期任务结果", "Sync earlier task result")}
            </Button>
          )}
          {stage === "results" && canRecord && (
            <Button
              size="sm"
              variant={state === "passed" ? "default" : "outline"}
              onClick={() => setRecordOpen(true)}
            >
              {w("确认写入 CMDB", "Confirm and record in CMDB")}
            </Button>
          )}
          {!simulated &&
            state === "recorded" &&
            mayApprove &&
            !pendingDeliveryIdentity(baseline) && (
              <Button size="sm" onClick={deliver}>
                {w("进入交付", "Review delivery")}
              </Button>
            )}
        </div>
      </header>
      <div className="space-y-4 p-4">
        <div className="flex flex-wrap gap-x-5 gap-y-1 text-xs text-muted-foreground">
          {target.installed_management_address && (
            <span>
              IP <code>{target.installed_management_address}</code>
            </span>
          )}
          {target.installed_serial_number && (
            <span>
              SN <code>{target.installed_serial_number}</code>
            </span>
          )}
          {target.installed_at && (
            <span>
              {w("安装完成", "Installed")}{" "}
              <DateValue value={target.installed_at} />
            </span>
          )}
        </div>
        {stage === "commands" && (
          <AlignmentCommands
            key={target.target_id + "/" + baseline?.baseline_id}
            target={target}
            mayExecute={mayExecute}
            reviewSelection={(keys) => collect("apply", keys)}
            w={w}
          />
        )}
        {stage === "plan" && (
          <>
            {state === "pending" && (
              <p role="status" className="text-sm text-muted-foreground">
                {w(
                  "正在后台采集，完成后自动更新核验结果。",
                  "Collection runs in the background. Verification updates automatically.",
                )}
              </p>
            )}
            {baseline?.message &&
              ["mismatch", "failed"].includes(baseline.state) && (
                <p
                  role="status"
                  className="rounded-lg border border-destructive/25 p-3 text-sm"
                >
                  {baseline.message}
                </p>
              )}
            {state === "preinstall" && (
              <p className="text-sm text-muted-foreground">
                {w(
                  "首次启动回报后可发起采集。",
                  "Collection starts after the first boot report.",
                )}
              </p>
            )}
            {state === "noAccess" && (
              <p className="text-sm text-muted-foreground">
                {w(
                  "核对 PXE 的首次启动回报，确认管理地址和设备序列号后再采集。",
                  "Check the PXE first-boot report for the management address and serial number before collecting.",
                )}
              </p>
            )}
            <ErrorNotice error={boot.error} retry={() => boot.refetch()} />
            <AlignmentPlan target={target} cacheKey={cacheKey} w={w} />
          </>
        )}
        {stage === "plan" && !!target.host_link_count && (
          <>
            <AlignmentNetworkPlan target={target} cacheKey={cacheKey} w={w} />
          </>
        )}
        {stage === "results" && (
          <AlignmentExecution
            cacheKey={cacheKey}
            scope={scope}
            target={target}
            w={w}
          />
        )}
        {stage === "results" && (
          <AlignmentComparison
            target={target}
            observed={observed}
            cacheKey={cacheKey}
            w={w}
          />
        )}
        {stage === "results" &&
          !!Object.keys(baseline?.host_network ?? {}).length && (
            <section>
              <h3 className="font-semibold">
                {w("实测 Bond 与 VLAN", "Observed bonds and VLANs")}
              </h3>
              {Object.entries(baseline?.host_network ?? {}).map(([k, v]) => (
                <div
                  key={k}
                  className="flex justify-between border-b py-1 text-sm"
                >
                  <span>{k}</span>
                  <code>{v}</code>
                </div>
              ))}
            </section>
          )}
        {stage === "results" && baseline?.collected_at && (
          <div className="space-y-2">
            <InventoryEvidence
              baseline={inventory.data ?? baseline}
              full={showComponents && !!inventory.data}
            />
            <ErrorNotice
              error={inventory.error}
              retry={() => inventory.refetch()}
            />
            <Button
              size="sm"
              variant="ghost"
              aria-expanded={showComponents}
              onClick={() => setShowComponents(!showComponents)}
            >
              {showComponents
                ? w("收起部件清单", "Hide hardware components")
                : w("查看部件清单", "Show hardware components")}
            </Button>
          </div>
        )}
        {stage === "results" &&
          !simulated &&
          baseline?.observation_batch_id && (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-3 text-sm">
              <span>
                {pendingObservations
                  ? w(
                      `CMDB 有 ${pendingObservations} 项待处理`,
                      `${pendingObservations} unresolved observations in CMDB`,
                    )
                  : w(
                      "实际配置已提交给 CMDB",
                      "Actual configuration submitted to CMDB",
                    )}
              </span>
              {scope.permissions.includes("cmdb.read") && (
                <Button asChild variant="link" size="sm" className="px-0">
                  <Link to={`/cmdb/assets/${target.asset_id}?tab=hardware`}>
                    {pendingObservations
                      ? w("查看待处理项", "Review observations")
                      : w("查看设备资产", "View asset")}
                  </Link>
                </Button>
              )}
            </div>
          )}
        <ErrorNotice error={action.error} />
      </div>
      <Dialog open={recordOpen} onOpenChange={setRecordOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {w("确认实际配置", "Confirm installed configuration")}
            </DialogTitle>
            <DialogDescription>
              {w(
                "把此设备已采集的软件和硬件数据提交给 CMDB。配置差异仍需处理后复核。",
                "Submit the device's collected software and hardware to CMDB. Resolve configuration differences and verify them again.",
              )}
            </DialogDescription>
          </DialogHeader>
          <ErrorNotice error={action.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={action.isPending}
              onClick={() => setRecordOpen(false)}
            >
              {w("取消", "Cancel")}
            </Button>
            <Button
              disabled={action.isPending}
              onClick={() => action.mutate("record")}
            >
              {w("确认写入", "Record in CMDB")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
