import { useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowRight,
  ArrowUpRight,
  CheckCircle2,
  ChevronRight,
  CircleAlert,
  ClipboardCheck,
  GitCompareArrows,
  RefreshCw,
  Search,
  Server,
} from "lucide-react";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Link, useSearchParams } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { AlignmentDelivery } from "./AlignmentDelivery";
import { AlignmentExecution } from "./AlignmentExecution";
import { isSimulation } from "./AlignmentModel";
import {
  usePinnedProvisionTarget,
  useProvisionBatch,
  useProvisionBatches,
} from "./Execution";
import { hasRecordableBaseline, short, State } from "./ExecutionShared";
import type { Action, Batch, Scope, Target, Words } from "./ExecutionShared";
import { TargetSheet } from "./TargetSheet";
import { InventoryEvidence } from "./InventoryEvidence";
import { PlanTargetKind } from "./TargetKind";

const fields = {
  os: ["操作系统", "Operating system"],
  os_version: ["操作系统版本", "OS version"],
  kernel: ["内核", "Kernel"],
  kernel_version: ["内核版本", "Kernel version"],
  bios: ["BIOS", "BIOS"],
  bios_version: ["BIOS 版本", "BIOS version"],
  nvidia_driver: ["GPU 驱动", "GPU driver"],
  gpu_driver: ["GPU 驱动", "GPU driver"],
  gpu_count: ["GPU 数量", "GPU count"],
  gpu_inventory: ["GPU 盘点", "GPU inventory"],
  nvidia_container_toolkit: [
    "NVIDIA Container Toolkit",
    "NVIDIA Container Toolkit",
  ],
  cuda: ["CUDA", "CUDA"],
  cuda_version: ["CUDA 版本", "CUDA version"],
  ofed: ["OFED", "OFED"],
  ofed_version: ["OFED 版本", "OFED version"],
  dcgm: ["DCGM", "DCGM"],
  dcgm_version: ["DCGM 版本", "DCGM version"],
  firmware_version: ["固件版本", "Firmware version"],
} satisfies Record<string, [string, string]>;

const groupLabels = {
  failed: ["采集失败", "Collection failed"],
  pending: ["等待采集或核对", "Awaiting collection or reconciliation"],
  noBaseline: ["待采集", "Ready to collect"],
  passed: ["基线已核验", "Baseline verified"],
  recorded: ["工程事实已记录", "Facts recorded"],
  delivered: ["已正式交付", "Delivered"],
  preinstall: ["等待安装完成", "Awaiting installation"],
} satisfies Record<string, [string, string]>;

type Group = {
  id: string;
  difference?: [string, string];
  status: keyof typeof groupLabels | "mismatch";
  targets: Target[];
};

function fieldName(key: string, w: Words) {
  const name = fields[key as keyof typeof fields];
  return name ? w(...name) : key;
}

function actualValue(value: string | undefined, w: Words) {
  if (value === undefined) return "—";
  return value === "not_observed" ? w("未观测", "Not observed") : value;
}

function makeGroups(targets: Target[]) {
  const groups = new Map<string, Group>();
  const add = (
    target: Target,
    status: Group["status"],
    difference?: [string, string],
  ) => {
    const id = difference ? JSON.stringify(difference) : status;
    const group = groups.get(id);
    if (group) group.targets.push(target);
    else groups.set(id, { id, status, difference, targets: [target] });
  };
  for (const target of targets) {
    if (target.delivered_revision_id) {
      add(target, "delivered");
      continue;
    }
    const baseline = target.baseline;
    const differences = Object.entries(baseline?.differences ?? {});
    if (baseline?.state === "mismatch" && differences.length) {
      for (const difference of differences) add(target, "mismatch", difference);
    } else {
      add(
        target,
        baseline?.state ??
          (target.state === "installed" ? "noBaseline" : "preinstall"),
      );
    }
  }
  const order: Group["status"][] = [
    "mismatch",
    "failed",
    "pending",
    "noBaseline",
    "passed",
    "recorded",
    "delivered",
    "preinstall",
  ];
  return [...groups.values()].sort(
    (a, b) =>
      order.indexOf(a.status) - order.indexOf(b.status) ||
      b.targets.length - a.targets.length,
  );
}

function groupName(group: Group, w: Words) {
  if (group.difference) return fieldName(group.difference[0], w);
  if (group.status === "mismatch") return w("基线有差异", "Baseline differs");
  return w(...groupLabels[group.status]);
}

function targetStatus(target: Target) {
  return target.delivered_revision_id
    ? "delivered"
    : (target.baseline?.state ??
        (target.state === "installed" ? "noBaseline" : target.state));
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
  const queryClient = useQueryClient();
  const [params, setParams] = useSearchParams();
  const delivery = params.get("section") === "delivery";
  const list = useProvisionBatches(cacheKey);
  const batches = list.data?.pages.flatMap((page) => page.items) ?? [];
  const batchID = params.get("batch_id") || batches[0]?.batch_id;
  const detail = useProvisionBatch(cacheKey, batchID);
  const batch = detail.data?.batch;
  const targets = detail.data?.targets ?? [];
  const search = params.get("q") ?? "";
  const needle = search.trim().toLowerCase();
  const attention = targets.filter(
    (target) =>
      target.baseline?.state === "mismatch" ||
      target.baseline?.state === "failed",
  ).length;
  const simulated = targets.filter(isSimulation).length;
  const filtered = targets.filter((target) =>
    [target.display_name, target.asset_id, target.target_id].some((value) =>
      value.toLowerCase().includes(needle),
    ),
  );
  const groups = makeGroups(filtered);
  const targetID = params.get("target_id");
  const requested = params.get("issue");
  const group =
    (requested &&
      groups.find(
        (item) =>
          item.id === requested &&
          (!targetID ||
            item.targets.some((target) => target.target_id === targetID)),
      )) ||
    (targetID &&
      groups.find((item) =>
        item.targets.some((target) => target.target_id === targetID),
      )) ||
    groups[0];
  const target =
    group?.targets.find((item) => item.target_id === targetID) ??
    group?.targets[0];
  const [sheet, setSheet] = useState<{ targetID: string; action?: Action }>();
  const sheetTrigger = useRef<HTMLElement | null>(null);
  const change = (patch: Record<string, string | undefined>, replace = false) =>
    setParams(
      (previous) => {
        const next = new URLSearchParams(previous);
        for (const [key, value] of Object.entries(patch)) {
          if (value) next.set(key, value);
          else next.delete(key);
        }
        return next;
      },
      { replace },
    );
  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: cacheKey });
  };
  const selectTarget = (item: Target) =>
    change({
      batch_id: batchID,
      issue: group?.id,
      target_id: item.target_id,
    });
  function openTarget(item: Target, action?: Action) {
    sheetTrigger.current =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    setSheet({ targetID: item.target_id, action });
    selectTarget(item);
  }
  function closeTarget() {
    setSheet(undefined);
    requestAnimationFrame(() => sheetTrigger.current?.focus());
  }
  const reviewingTarget =
    sheet && targets.find((item) => item.target_id === sheet.targetID);

  return (
    <main className="mx-auto max-w-[100rem] min-w-0 space-y-4">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold tracking-tight">
            {w("配置拉齐", "Configuration alignment")}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {w(
              "核对装机后的实际配置，处理差异并发布符合条件的设备。",
              "Compare installed configuration, review differences, and deliver eligible devices.",
            )}
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          onClick={refresh}
          disabled={list.isFetching || detail.isFetching}
        >
          <RefreshCw /> {w("刷新", "Refresh")}
        </Button>
      </header>

      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-card px-3 py-2.5">
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <label htmlFor="alignment-batch" className="text-sm font-medium">
            {w("装机批次", "Installation batch")}
          </label>
          <Select
            value={batchID}
            disabled={!batches.length && !batchID}
            onValueChange={(id) => {
              setSheet(undefined);
              change({
                batch_id: id,
                issue: undefined,
                target_id: undefined,
                state: undefined,
                q: undefined,
              });
            }}
          >
            <SelectTrigger id="alignment-batch" className="min-w-40">
              <SelectValue placeholder={w("选择批次", "Select a batch")} />
            </SelectTrigger>
            <SelectContent>
              {batchID &&
                !batches.some((item) => item.batch_id === batchID) && (
                  <SelectItem value={batchID}>{short(batchID)}</SelectItem>
                )}
              {batches.map((item) => (
                <SelectItem key={item.batch_id} value={item.batch_id}>
                  {short(item.batch_id)} · <DateValue value={item.created_at} />{" "}
                  · {item.target_count}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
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
        {batch && (
          <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
            <span title={batch.cmdb_revision_id}>
              {w("规划版本", "Planning revision")}{" "}
              <code>{short(batch.cmdb_revision_id)}</code>
            </span>
            <span>
              {targets.length} {w("台设备", "devices")}
            </span>
            {attention > 0 && (
              <span className="text-destructive">
                {attention} {w("台待处理", "need attention")}
              </span>
            )}
            {simulated > 0 && (
              <Badge variant="outline">
                {simulated} {w("台模拟", "simulated")}
              </Badge>
            )}
          </div>
        )}
      </div>
      <ErrorNotice error={list.error} retry={() => list.refetch()} />
      <ErrorNotice error={detail.error} retry={() => detail.refetch()} />

      <nav
        aria-label={w("配置拉齐视图", "Alignment views")}
        className="flex flex-wrap gap-2 border-b"
      >
        <Button
          variant="ghost"
          size="sm"
          aria-current={delivery ? undefined : "page"}
          className={
            !delivery
              ? "rounded-b-none border-b-2 border-primary text-primary"
              : undefined
          }
          onClick={() => change({ section: undefined, batch_id: batchID })}
        >
          <GitCompareArrows /> {w("问题与核验", "Issues and verification")}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          aria-current={delivery ? "page" : undefined}
          className={
            delivery
              ? "rounded-b-none border-b-2 border-primary text-primary"
              : undefined
          }
          onClick={() => change({ section: "delivery", batch_id: batchID })}
        >
          <ClipboardCheck /> {w("正式交付", "Formal delivery")}
        </Button>
      </nav>

      {delivery ? (
        <AlignmentDelivery
          key={batchID}
          scope={scope}
          cacheKey={cacheKey}
          batch={batch}
          targets={targets}
          loading={!!batchID && detail.isPending}
          refresh={refresh}
          w={w}
        />
      ) : (list.isPending && !batchID) || (batchID && detail.isPending) ? (
        <Skeleton className="h-72" />
      ) : !batchID && !list.isError ? (
        <section className="rounded-lg border bg-card p-6 text-sm">
          <h2 className="font-semibold">
            {w("暂无装机批次", "No installation batches")}
          </h2>
          <Button variant="link" className="mt-1 px-0" asChild>
            <Link to="/provision/pxe">
              {w("前往 PXE 装机", "Go to PXE installation")} <ArrowRight />
            </Link>
          </Button>
        </section>
      ) : (
        batch && (
          <div className="grid min-w-0 items-start gap-3 lg:grid-cols-[minmax(12rem,0.75fr)_minmax(0,1.65fr)] xl:grid-cols-[minmax(12rem,0.8fr)_minmax(0,1.7fr)_minmax(14rem,0.95fr)]">
            <section
              className="min-w-0 overflow-hidden rounded-lg border bg-card"
              aria-labelledby="alignment-groups"
            >
              <div className="border-b px-3 py-3">
                <div className="flex items-center justify-between gap-2">
                  <h2 id="alignment-groups" className="font-semibold">
                    {w("问题分组", "Issue groups")}
                  </h2>
                  <span className="text-sm tabular-nums text-muted-foreground">
                    {groups.length}
                  </span>
                </div>
                <div className="relative mt-2">
                  <Search className="pointer-events-none absolute left-2.5 top-2.5 size-4 text-muted-foreground" />
                  <Input
                    type="search"
                    value={search}
                    aria-label={w("搜索设备", "Search devices")}
                    placeholder={w("搜索设备", "Search devices")}
                    className="h-9 pl-8"
                    onChange={(event) =>
                      change({ q: event.target.value, batch_id: batchID }, true)
                    }
                  />
                </div>
              </div>
              <div className="max-h-72 divide-y overflow-y-auto lg:max-h-[32rem]">
                {groups.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    aria-pressed={item.id === group?.id}
                    className="flex w-full items-start gap-2 border-l-2 border-transparent px-3 py-2.5 text-left text-sm hover:bg-muted/50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring aria-pressed:border-primary aria-pressed:bg-primary/5"
                    onClick={() =>
                      change({
                        batch_id: batchID,
                        issue: item.id,
                        target_id: item.targets[0]?.target_id,
                      })
                    }
                  >
                    {item.status === "mismatch" || item.status === "failed" ? (
                      <CircleAlert className="mt-0.5 size-4 shrink-0 text-destructive" />
                    ) : ["passed", "recorded", "delivered"].includes(
                        item.status,
                      ) ? (
                      <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-success" />
                    ) : (
                      <Server className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
                    )}
                    <span className="min-w-0 flex-1">
                      <span className="block font-medium">
                        {groupName(item, w)}
                      </span>
                      {item.difference && (
                        <span className="block break-words text-xs text-muted-foreground">
                          {w("采集值", "Collected value")} ·{" "}
                          {actualValue(item.difference[1], w)}
                        </span>
                      )}
                    </span>
                    <span className="tabular-nums text-muted-foreground">
                      {item.targets.length}
                    </span>
                  </button>
                ))}
                {!groups.length && (
                  <p className="p-3 text-sm text-muted-foreground">
                    {w("没有匹配的设备。", "No matching devices.")}
                  </p>
                )}
              </div>
            </section>
            {group && target && (
              <>
                <AlignmentComparison
                  cacheKey={cacheKey}
                  scope={scope}
                  batch={batch}
                  group={group}
                  target={target}
                  selectTarget={selectTarget}
                  openTarget={openTarget}
                  w={w}
                />
                <AlignmentExecution
                  key={
                    target.target_id +
                    ":" +
                    (target.baseline?.flow_batch_id ?? "")
                  }
                  cacheKey={cacheKey}
                  scope={scope}
                  batch={batch}
                  target={target}
                  targets={filtered}
                  w={w}
                />
              </>
            )}
          </div>
        )
      )}

      {reviewingTarget && batch && !delivery && (
        <TargetSheet
          key={reviewingTarget.target_id}
          initialAction={sheet?.action}
          target={reviewingTarget}
          batch={batch}
          surface="os-gpu"
          scope={scope}
          cacheKey={cacheKey}
          w={w}
          close={closeTarget}
          refresh={refresh}
        />
      )}
    </main>
  );
}

function AlignmentComparison({
  cacheKey,
  scope,
  batch,
  group,
  target,
  selectTarget,
  openTarget,
  w,
}: {
  cacheKey: unknown[];
  scope: Scope;
  batch: Batch;
  group: Group;
  target: Target;
  selectTarget: (target: Target) => void;
  openTarget: (target: Target, action?: Action) => void;
  w: Words;
}) {
  const planned = usePinnedProvisionTarget(cacheKey, batch, target.asset_id);
  const desired = planned.data?.baseline ?? {};
  const baseline = target.baseline;
  const actual = baseline?.actual ?? {};
  const differences = baseline?.differences ?? {};
  const focus = group.difference?.[0];
  const keys = [
    ...new Set(
      focus
        ? [
            focus,
            ...Object.keys(differences),
            ...Object.keys(desired),
            ...Object.keys(actual),
          ]
        : [
            ...Object.keys(differences),
            ...Object.keys(desired),
            ...Object.keys(actual),
          ],
    ),
  ];
  const simulation = isSimulation(target);
  const canExecute = scope.permissions.includes("provision.execute");
  const canApprove = scope.permissions.includes("provision.approve");
  const canReadFlows = scope.permissions.includes("autojobs.execution.read");
  let next: { action: Action; text: string } | undefined;
  if (!simulation && !target.delivered_revision_id) {
    if (baseline?.state === "pending" && canExecute)
      next = {
        action: "reconcile",
        text: w("核对采集结果", "Reconcile collection"),
      };
    else if (hasRecordableBaseline(baseline) && canApprove)
      next = {
        action: "record",
        text: w("审核并记录观测", "Review and record observations"),
      };
    else if (
      target.state === "installed" &&
      (!baseline ||
        baseline.state === "failed" ||
        baseline.state === "mismatch") &&
      canExecute
    )
      next = {
        action: "collect",
        text: baseline
          ? w("重新发起只读采集", "Collect again (read-only)")
          : w("发起只读采集", "Start read-only collection"),
      };
  }

  return (
    <section
      className="min-w-0 overflow-hidden rounded-lg border bg-card"
      aria-labelledby="alignment-scope"
    >
      <header className="border-b px-4 py-3">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <h2 id="alignment-scope" className="font-semibold">
              {groupName(group, w)}
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {w("问题范围", "Issue scope")} · {group.targets.length}{" "}
              {w("台设备", "devices")}
            </p>
          </div>
          {group.difference && <State value="mismatch" w={w} />}
        </div>
        <div className="mt-3 flex flex-wrap items-center gap-2">
          <label htmlFor="alignment-target" className="text-sm font-medium">
            {w("核对设备", "Device to review")}
          </label>
          <Select
            value={target.target_id}
            onValueChange={(value) => {
              const selected = group.targets.find(
                (item) => item.target_id === value,
              );
              if (selected) selectTarget(selected);
            }}
          >
            <SelectTrigger
              id="alignment-target"
              className="max-w-full min-w-36"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {group.targets.map((item) => (
                <SelectItem key={item.target_id} value={item.target_id}>
                  {item.display_name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Button variant="ghost" size="sm" onClick={() => openTarget(target)}>
            {w("设备记录", "Device record")} <ChevronRight />
          </Button>
        </div>
      </header>

      <div className="space-y-3 px-4 py-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="font-semibold">
            {w("基线对照", "Baseline comparison")}
          </h3>
          <div className="flex flex-wrap items-center gap-2">
            <PlanTargetKind target={planned.data ?? target} />
            <State w={w} value={targetStatus(target)} />
            {simulation && (
              <Badge variant="outline">{w("模拟", "Simulated")}</Badge>
            )}
          </div>
        </div>
        {baseline?.message && (
          <p
            className="break-words text-sm text-muted-foreground"
            role="status"
          >
            {baseline.message}
          </p>
        )}
        {baseline?.collected_at && (
          <p className="text-sm text-muted-foreground">
            {w("采集时间", "Collected")} ·{" "}
            <DateValue value={baseline.collected_at} />
          </p>
        )}
        {baseline?.state === "mismatch" && baseline.observation_batch_id && (
          <p className="text-sm text-muted-foreground">
            {w(
              "观测已提交给 CMDB。处理配置差异后可重新采集和核对。",
              "Observations were submitted to CMDB. Collect and check again after resolving the differences.",
            )}
          </p>
        )}
        <ErrorNotice error={planned.error} retry={() => planned.refetch()} />
        {planned.isPending && <Skeleton className="h-16" />}
        {planned.isSuccess && planned.data === null && (
          <p className="text-sm text-muted-foreground">
            {w(
              "固定规划版本中未找到该设备的基线。",
              "This device has no baseline in the pinned planning revision.",
            )}
          </p>
        )}
        {baseline && (
          <InventoryEvidence
            baseline={baseline}
            expectedGPUCount={planned.data?.expected_gpu_count}
          />
        )}
        {keys.length > 0 && (
          <div className="overflow-x-auto rounded-md border">
            <table className="w-full table-fixed text-left text-sm">
              <thead className="border-b bg-muted/50">
                <tr>
                  <th scope="col" className="w-[30%] px-2 py-2 font-medium">
                    {w("项目", "Item")}
                  </th>
                  <th scope="col" className="w-[32%] px-2 py-2 font-medium">
                    {w("固定目标", "Pinned target")}
                  </th>
                  <th scope="col" className="px-2 py-2 font-medium">
                    {w("实际采集", "Collected")}
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y">
                {keys.map((key) => (
                  <tr
                    key={key}
                    className={
                      key in differences ? "bg-destructive/5" : undefined
                    }
                  >
                    <th
                      scope="row"
                      className="break-words px-2 py-2 align-top font-medium"
                    >
                      {fieldName(key, w)}
                    </th>
                    <td className="break-words px-2 py-2 align-top text-muted-foreground">
                      {desired[key] ??
                        (key === "gpu_count"
                          ? baseline?.expected_gpu_count
                          : undefined) ??
                        "—"}
                    </td>
                    <td className="break-words px-2 py-2 align-top">
                      {actualValue(actual[key] ?? differences[key], w)}
                      {key in differences && (
                        <span className="block text-xs text-destructive">
                          {w("差异", "Difference")}
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        {!baseline && (
          <p className="text-sm text-muted-foreground">
            {target.state === "installed"
              ? w(
                  "尚无只读采集记录。",
                  "No read-only collection has been recorded.",
                )
              : w(
                  "首次启动回报后可发起采集。",
                  "Collection becomes available after a first-boot report.",
                )}
          </p>
        )}
        {!!baseline?.observations?.length && (
          <details className="rounded-md border px-3 py-2 text-sm">
            <summary className="cursor-pointer font-medium">
              {w("CMDB 观测裁决", "CMDB observation dispositions")} ·{" "}
              {baseline.observations.length}
            </summary>
            <ul className="mt-2 divide-y">
              {baseline.observations.map((item) => (
                <li key={item.item_id} className="break-words py-2">
                  <Badge variant="outline">{item.status}</Badge> {item.message}
                </li>
              ))}
            </ul>
          </details>
        )}
        {canReadFlows && baseline?.flow_batch_id && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border px-3 py-2">
            <span className="text-sm font-medium">
              {w("已提交的只读采集", "Submitted read-only collection")}
            </span>
            <Button size="sm" variant="ghost" asChild>
              <Link
                to={
                  "/flows/jobs/" +
                  baseline.flow_batch_id +
                  "?device=" +
                  encodeURIComponent(target.asset_id)
                }
              >
                {w("查看脚本和输入", "Review script and inputs")}{" "}
                <ArrowUpRight />
              </Link>
            </Button>
          </div>
        )}
      </div>
      <footer className="flex flex-wrap items-center justify-between gap-2 border-t bg-muted/25 px-4 py-3">
        {next ? (
          <Button size="sm" onClick={() => openTarget(target, next.action)}>
            {next.text}
          </Button>
        ) : !simulation &&
          target.state === "installed" &&
          ((!canExecute &&
            !target.delivered_revision_id &&
            baseline?.state !== "recorded") ||
            (baseline?.state === "passed" && !canApprove)) ? (
          <span className="text-sm text-muted-foreground">
            {w(
              "当前账号仅可查看此设备的结果。",
              "Your access to this device result is read-only.",
            )}
          </span>
        ) : null}
        {scope.permissions.includes("cmdb.read") && (
          <Button variant="ghost" size="sm" asChild>
            <Link to={"/cmdb/assets/" + target.asset_id}>
              {w("CMDB 资产", "CMDB asset")} <ArrowUpRight />
            </Link>
          </Button>
        )}
      </footer>
    </section>
  );
}
