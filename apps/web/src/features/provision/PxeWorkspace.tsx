import { useEffect, useRef, useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowRight,
  ChevronLeft,
  ChevronRight,
  ClipboardCheck,
  Download,
  ListChecks,
  Plug,
  Plus,
  RefreshCw,
  Search,
} from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { cn } from "@keel/ui/lib/utils";
import { Link, useSearchParams } from "@/routing";
import { Confirm, DateValue, ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import { isSimulation } from "./AlignmentModel";
import { BatchBmcPreparation, BmcState } from "./BatchBmcPreparation";
import { BatchCreator } from "./BatchCreator";
import { useProvisionBatch, useProvisionBatches } from "./Execution";
import { executeHeaders, short } from "./ExecutionShared";
import type { Batch, S, Scope, Target, Words } from "./ExecutionShared";
import {
  BootState,
  downloadBootReport,
  expiredBoot,
  isBootMAC,
  PxeHandoff,
  pxeStatus,
} from "./PxeBoot";
import { TargetSheet } from "./TargetSheet";
import { PlanTargetKind, supportsNetworkBoot } from "./TargetKind";

type Plan = S["ProvisionPreflightTarget"];
const pageSize = 12;

function useBatchPlan(
  cacheKey: unknown[],
  batch: Batch | undefined,
  targets: Target[] | undefined,
) {
  return useQuery({
    queryKey: [...cacheKey, "batch-plan", batch?.batch_id],
    enabled: !!batch && !!targets?.some((target) => !target.boot_method),
    staleTime: Infinity,
    queryFn: async ({ signal }) => {
      const pending = new Set(targets!.map((target) => target.asset_id));
      const plans = new Map<string, Plan>();
      let cursor: string | undefined;
      do {
        const page: S["ProvisionPreflight"] = unwrap(
          await api.GET("/provision/preflight", {
            signal,
            params: {
              query: {
                release_id: batch!.release_id,
                cmdb_revision_id: batch!.cmdb_revision_id,
                limit: 200,
                cursor,
              },
            },
          }),
        );
        for (const item of page.items)
          if (pending.delete(item.asset_id)) plans.set(item.asset_id, item);
        cursor = page.next_cursor ?? undefined;
      } while (cursor && pending.size > 0);
      return plans;
    },
  });
}

export function PxeWorkspace({
  scope,
  cacheKey,
}: {
  scope: Scope;
  cacheKey: unknown[];
}) {
  const { t, i18n } = useTranslation();
  const w: Words = (zh, en) => (i18n.language.startsWith("zh") ? zh : en);
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const list = useProvisionBatches(cacheKey);
  const batches = list.data?.pages.flatMap((page) => page.items) ?? [];
  const batchID = params.get("batch_id") || batches[0]?.batch_id;
  const detail = useProvisionBatch(cacheKey, batchID);
  const active = detail.data?.batch;
  const targets = detail.data?.targets ?? [];
  const plan = useBatchPlan(cacheKey, active, detail.data?.targets);
  const autoRefresh = targets.some(
    (target) => target.state === "armed" || target.state === "installing",
  );
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!autoRefresh) return;
    const timer = setInterval(() => setNow(Date.now()), 10_000);
    return () => clearInterval(timer);
  }, [autoRefresh]);
  const canExecute = scope.permissions.includes("provision.execute");
  const canManageBmc =
    canExecute && scope.permissions.includes("provision.oob.manage");
  const bmcTargets = targets.filter((target) => {
    const pinned = plan.data?.get(target.asset_id);
    return (
      canManageBmc &&
      !isSimulation(target) &&
      (["prepared", "failed"].includes(target.state) ||
        expiredBoot(target, now)) &&
      target.boot_preparation_state !== "queued" &&
      target.boot_preparation_state !== "running" &&
      (target.requires_bmc ||
        pinned?.requires_bmc ||
        supportsNetworkBoot(target.boot_method ?? pinned?.boot_method))
    );
  });
  const pendingBmc = bmcTargets.filter(
    (target) =>
      (target.bmc ?? plan.data?.get(target.asset_id)?.bmc)?.state !== "ready",
  ).length;
  const installed = targets.filter(
    (target) => target.state === "installed",
  ).length;
  const activeBootCount = targets.filter(
    (target) =>
      (target.state === "armed" || target.state === "installing") &&
      !!target.boot_expires_at &&
      Date.parse(target.boot_expires_at) > now,
  ).length;
  const bootService = detail.data?.boot_service;
  const simulated = targets.length > 0 && targets.every(isSimulation);
  const create = canExecute && params.get("new") === "1";
  const createRelease = params.get("release_id") || undefined;
  const prepareBmc = canManageBmc && params.get("panel") === "bmc";
  const selected = targets.find(
    (target) => target.target_id === params.get("target_id"),
  );
  const targetTrigger = useRef<HTMLButtonElement>(null);
  const createTrigger = useRef<HTMLButtonElement>(null);
  const bmcTrigger = useRef<HTMLButtonElement>(null);

  function change(values: Record<string, string | null>, replace = false) {
    setParams(
      (old) => {
        const next = new URLSearchParams(old);
        for (const [key, value] of Object.entries(values)) {
          if (value) next.set(key, value);
          else next.delete(key);
        }
        return next;
      },
      { replace },
    );
  }

  function openBatch(id: string) {
    change({
      batch_id: id,
      new: null,
      release_id: null,
      panel: null,
      target_id: null,
      q: null,
      state: null,
      page: null,
    });
  }

  function refresh() {
    void cache.invalidateQueries({ queryKey: [...cacheKey, "batches"] });
    void cache.invalidateQueries({ queryKey: [...cacheKey, "batch"] });
    void cache.invalidateQueries({ queryKey: [...cacheKey, "boot-handoff"] });
  }

  const preparation = new URLSearchParams(params);
  preparation.delete("new");
  preparation.delete("panel");
  preparation.delete("target_id");
  preparation.set("prepare", "1");
  if (active) preparation.set("batch_id", active.batch_id);
  const preparationHref = "/provision/pxe?" + preparation;
  const rail =
    active && !batches.some((batch) => batch.batch_id === active.batch_id)
      ? [active, ...batches]
      : batches;
  const next = new URLSearchParams(active ? { batch_id: active.batch_id } : {});

  return (
    <main className="mx-auto max-w-[100rem] space-y-5">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {t("provisionUI.pxe")}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {w(
              "在同一批次准备设备、交接引导和查看安装回报。",
              "Prepare devices, hand off boot authorization, and read installation reports in one batch.",
            )}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="ghost" size="sm" onClick={refresh}>
            <RefreshCw />
            {w("刷新", "Refresh")}
          </Button>
          {!canExecute && (
            <Button variant="outline" size="sm" asChild>
              <Link to={preparationHref}>
                <ClipboardCheck />
                {t("provisionUI.preflight")}
              </Link>
            </Button>
          )}
          {canExecute && (
            <Button
              ref={createTrigger}
              size="sm"
              disabled={create}
              onClick={() =>
                change({
                  batch_id: active?.batch_id ?? batchID ?? null,
                  new: "1",
                  release_id: null,
                  panel: null,
                  target_id: null,
                })
              }
            >
              <Plus />
              {w("创建装机批次", "Create installation batch")}
            </Button>
          )}
        </div>
      </header>

      <div className="grid items-start gap-4 lg:grid-cols-[14rem_minmax(0,1fr)] xl:grid-cols-[17rem_minmax(0,1fr)]">
        <aside
          className="min-w-0 rounded-xl border bg-card"
          aria-label={w("装机批次", "Installation batches")}
        >
          <h2 className="flex items-center gap-2 border-b px-4 py-3 text-sm font-semibold">
            <ListChecks className="size-4 text-muted-foreground" />
            {w("装机批次", "Installation batches")}
          </h2>
          <ErrorNotice error={list.error} retry={() => list.refetch()} />
          {list.isPending ? (
            <Skeleton className="m-3 h-28" />
          ) : rail.length ? (
            <ul className="max-h-[54vh] space-y-1 overflow-auto p-2">
              {rail.map((batch) => (
                <li key={batch.batch_id}>
                  <button
                    type="button"
                    aria-current={
                      batch.batch_id === batchID ? "true" : undefined
                    }
                    className={cn(
                      "w-full rounded-md px-3 py-2 text-start text-sm outline-none hover:bg-muted/55 focus-visible:ring-2 focus-visible:ring-ring",
                      batch.batch_id === batchID && "bg-muted",
                    )}
                    onClick={() => openBatch(batch.batch_id)}
                  >
                    <span className="block font-medium">
                      <DateValue value={batch.created_at} />
                    </span>
                    <span className="mt-1 block text-xs text-muted-foreground">
                      {t("provisionUI.devices", { count: batch.target_count })}{" "}
                      · {short(batch.batch_id)}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          ) : (
            <p className="p-4 text-sm text-muted-foreground">
              {t("provisionUI.noBatch")}
            </p>
          )}
          {list.hasNextPage && (
            <div className="border-t p-2">
              <Button
                variant="ghost"
                size="sm"
                className="w-full"
                disabled={list.isFetchingNextPage}
                onClick={() => void list.fetchNextPage()}
              >
                {w("加载更多批次", "Load more batches")}
              </Button>
            </div>
          )}
        </aside>

        <div
          key={create ? "create-batch" : "batch-detail"}
          className="min-w-0 space-y-4"
        >
          {create ? (
            <BatchCreator
              cacheKey={cacheKey}
              scope={scope}
              releaseID={createRelease}
              preparationHref={preparationHref}
              w={w}
              close={() => {
                change({ new: null, release_id: null }, true);
                requestAnimationFrame(() => createTrigger.current?.focus());
              }}
              complete={(id) => {
                change(
                  {
                    batch_id: id,
                    new: null,
                    release_id: null,
                    q: null,
                    state: null,
                    page: null,
                    panel: null,
                    target_id: null,
                  },
                  true,
                );
                refresh();
              }}
            />
          ) : (
            <>
              <ErrorNotice
                error={detail.error}
                retry={() => detail.refetch()}
              />
              {batchID && detail.isPending && <Skeleton className="h-72" />}
              {!batchID && !list.isPending && !list.error && (
                <section className="rounded-xl border bg-card p-6">
                  <h2 className="font-semibold">{t("provisionUI.noBatch")}</h2>
                  <p className="mt-1 text-sm text-muted-foreground">
                    {w(
                      "创建批次时选择已发布的装机输入和设备。",
                      "Select a published installation input and devices when creating the first batch.",
                    )}
                  </p>
                </section>
              )}
              {active && (
                <>
                  <section className="rounded-xl border bg-card p-4">
                    <div className="flex flex-wrap items-center justify-between gap-3">
                      <div>
                        <h2 className="font-semibold">
                          {w("批次", "Batch")}{" "}
                          <code className="text-sm">
                            {short(active.batch_id)}
                          </code>
                        </h2>
                        <p className="mt-1 text-xs text-muted-foreground">
                          {w("发布", "Release")} {short(active.release_id)} ·{" "}
                          {w("快照", "Revision")}{" "}
                          {short(active.cmdb_revision_id)}
                        </p>
                      </div>
                      <div className="flex flex-wrap items-center gap-2">
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() =>
                            downloadBootReport(active.batch_id, targets, now, w)
                          }
                        >
                          <Download />
                          {w("下载装机结果", "Download installation report")}
                        </Button>
                        {installed > 0 && (
                          <Button variant="outline" size="sm" asChild>
                            <Link to={"/provision/os-gpu?" + next}>
                              {w(
                                "继续系统核验",
                                "Continue to system verification",
                              )}
                              <ArrowRight />
                            </Link>
                          </Button>
                        )}
                      </div>
                    </div>
                    {simulated ? (
                      <p className="mt-3 border-t pt-3 text-sm text-muted-foreground">
                        {w(
                          "模拟批次 · 可查看安装记录和下载结果",
                          "Simulation batch · inspect and export installation records",
                        )}
                      </p>
                    ) : (
                      bootService?.configured === false &&
                      targets.some(
                        (target) =>
                          target.state !== "installed" &&
                          target.state !== "cancelled",
                      ) && (
                        <p className="mt-3 border-t pt-3 text-sm text-muted-foreground">
                          {w(
                            "站点引导服务尚未配置。仍可保存启动 MAC，服务就绪后可直接准备引导。",
                            "Site boot service is unconfigured. Save boot MACs now and prepare boot once the service is configured.",
                          )}
                        </p>
                      )
                    )}
                    <ErrorNotice
                      error={plan.error}
                      retry={() => plan.refetch()}
                    />
                  </section>
                  {canExecute && activeBootCount > 0 && (
                    <PxeHandoff
                      key={`handoff:${active.batch_id}`}
                      batchID={active.batch_id}
                      cacheKey={cacheKey}
                      activeCount={activeBootCount}
                      w={w}
                      now={now}
                    />
                  )}
                  <PxeTargetQueue
                    key={`targets:${active.batch_id}`}
                    targets={targets}
                    batchID={active.batch_id}
                    plans={plan.data}
                    canExecute={canExecute}
                    bootConfigured={bootService?.configured !== false}
                    now={now}
                    w={w}
                    q={params.get("q") ?? ""}
                    filter={params.get("state") ?? ""}
                    requestedPage={Number(params.get("page")) || 1}
                    change={change}
                    refresh={refresh}
                    show={(target, trigger) => {
                      targetTrigger.current = trigger;
                      change({
                        batch_id: active.batch_id,
                        panel: null,
                        target_id: target.target_id,
                      });
                    }}
                    bmcAction={
                      pendingBmc > 0 ? (
                        <Button
                          ref={bmcTrigger}
                          type="button"
                          variant="outline"
                          size="sm"
                          onClick={() =>
                            change({
                              batch_id: active.batch_id,
                              panel: "bmc",
                              target_id: null,
                            })
                          }
                        >
                          <Plug />
                          {w("准备带外", "Prepare BMC")} · {pendingBmc}
                        </Button>
                      ) : undefined
                    }
                  />
                </>
              )}
            </>
          )}
        </div>
      </div>
      {active &&
        !create &&
        (prepareBmc ? (
          <BatchBmcPreparation
            key={`bmc:${active.batch_id}`}
            batchID={active.batch_id}
            targets={bmcTargets}
            plans={plan.data}
            w={w}
            refresh={refresh}
            close={() => {
              change({ panel: null, target_id: null }, true);
              requestAnimationFrame(() =>
                (bmcTrigger.current ?? createTrigger.current)?.focus(),
              );
            }}
          />
        ) : selected ? (
          <TargetSheet
            key={`target:${selected.target_id}`}
            target={selected}
            batch={active}
            surface="pxe"
            scope={scope}
            cacheKey={cacheKey}
            pinnedPlan={plan.data?.get(selected.asset_id)}
            w={w}
            refresh={refresh}
            close={() => {
              change({ target_id: null }, true);
              requestAnimationFrame(() =>
                (targetTrigger.current ?? createTrigger.current)?.focus(),
              );
            }}
          />
        ) : null)}
    </main>
  );
}

function PxeTargetQueue({
  targets,
  batchID,
  plans,
  canExecute,
  bootConfigured,
  now,
  w,
  q,
  filter,
  requestedPage,
  change,
  refresh,
  show,
  bmcAction,
}: {
  targets: Target[];
  batchID: string;
  plans?: Map<string, Plan>;
  canExecute: boolean;
  bootConfigured: boolean;
  now: number;
  w: Words;
  q: string;
  filter: string;
  requestedPage: number;
  change: (values: Record<string, string | null>, replace?: boolean) => void;
  refresh: () => void;
  show: (target: Target, trigger: HTMLButtonElement) => void;
  bmcAction?: ReactNode;
}) {
  const [chosen, setChosen] = useState(new Set<string>());
  const [macs, setMacs] = useState<Record<string, string>>({});
  const [withdrawTarget, setWithdrawTarget] = useState<Target>();
  const request = useRef<{ hash: string; key: string } | undefined>(undefined);
  const rows = targets.map((target) => {
    const plan = plans?.get(target.asset_id);
    const expired = expiredBoot(target, now);
    const queued =
      target.boot_preparation_state === "queued" ||
      target.boot_preparation_state === "running";
    const boot = target.boot_method ?? plan?.boot_method;
    const requiresBmc = target.requires_bmc ?? plan?.requires_bmc;
    const bmc = target.bmc ?? plan?.bmc;
    const mac =
      macs[target.target_id] ?? target.boot_mac ?? plan?.boot_mac ?? "";
    const status = pxeStatus(
      target,
      now,
      boot,
      target.boot_mac ?? plan?.boot_mac,
      target.target_disk ?? plan?.target_disk,
    );
    const problem = [
      "missing_mac",
      "unknown",
      "failed",
      "preparation_failed",
      "expired",
    ].includes(status);
    const armable =
      canExecute &&
      !isSimulation(target) &&
      !queued &&
      supportsNetworkBoot(boot) &&
      !!(target.target_disk ?? plan?.target_disk) &&
      (["prepared", "failed"].includes(target.state) || expired);
    return {
      target,
      plan,
      queued,
      problem,
      requiresBmc,
      bmc,
      armable,
      mac,
      status,
    };
  });
  const selected = rows.filter(
    (row) => row.armable && chosen.has(row.target.target_id),
  );
  const valid =
    selected.length > 0 && selected.every((row) => isBootMAC(row.mac));
  const dirty = selected.some(
    ({ target, mac }) => mac.trim() !== (target.boot_mac ?? ""),
  );
  const hasActions = rows.some((row) => row.armable);
  const arm = useMutation({
    mutationFn: async (prepareBoot: boolean) => {
      const body = {
        prepare_boot: prepareBoot,
        targets: selected.map(({ target, mac }) => ({
          target_id: target.target_id,
          boot_mac: mac.trim(),
        })),
      };
      const hash = JSON.stringify(body);
      if (request.current?.hash !== hash)
        request.current = { hash, key: newPlanningID() };
      return unwrap(
        await api.POST("/provision/batches/{batch_id}/arm", {
          params: {
            path: { batch_id: batchID },
            header: executeHeaders(request.current!.key),
          },
          body,
        }),
      );
    },
    onSuccess: (result) => {
      request.current = undefined;
      setChosen(
        new Set(
          result.items
            .filter((item) => item.state === "failed")
            .map((item) => item.target_id),
        ),
      );
      refresh();
    },
  });
  const withdraw = useMutation({
    mutationFn: (targetID: string) =>
      api
        .POST("/provision/targets/{target_id}/cancel", {
          params: { path: { target_id: targetID }, header: csrfHeaders() },
        })
        .then(unwrap),
    onSuccess: () => {
      setWithdrawTarget(undefined);
      refresh();
    },
  });
  const needle = q.trim().toLowerCase();
  const stages = [
    { id: "", label: w("全部设备", "All devices"), count: rows.length },
    {
      id: "attention",
      label: w("待处理", "Needs attention"),
      count: rows.filter((row) => row.problem).length,
    },
    {
      id: "ready",
      label: w("待准备", "Ready"),
      count: rows.filter((row) => row.status === "ready").length,
    },
    {
      id: "preparing",
      label: w("准备中", "Preparing"),
      count: rows.filter((row) => row.queued).length,
    },
    {
      id: "waiting",
      label: w("等待启动", "Waiting for boot"),
      count: rows.filter((row) => row.status === "waiting").length,
    },
    {
      id: "installing",
      label: w("安装中", "Installing"),
      count: rows.filter((row) => row.status === "installing").length,
    },
    {
      id: "installed",
      label: w("已安装", "Installed"),
      count: rows.filter((row) => row.status === "installed").length,
    },
  ];
  const filtered = rows
    .filter(
      ({ target, problem, queued, mac, status }) =>
        (!filter ||
          (filter === "attention" && problem) ||
          (filter === "preparing" && queued) ||
          (filter === "working" && (queued || status === "installing")) ||
          (filter !== "preparing" && filter === status)) &&
        [target.display_name, target.asset_id, mac].some((value) =>
          value.toLowerCase().includes(needle),
        ),
    )
    .sort(
      (a, b) =>
        Number(b.problem) - Number(a.problem) ||
        Number(b.queued) - Number(a.queued) ||
        a.target.display_name.localeCompare(b.target.display_name),
    );
  const pageCount = Math.max(1, Math.ceil(filtered.length / pageSize));
  const page = Math.min(pageCount, Math.max(1, Math.floor(requestedPage)));
  const visible = filtered.slice((page - 1) * pageSize, page * pageSize);
  const selectable = visible.filter((row) => row.armable);
  const all =
    selectable.length > 0 &&
    selectable.every((row) => chosen.has(row.target.target_id));
  const setSelection = (ids: string[], checked: boolean) =>
    setChosen((previous) => {
      const updated = new Set(previous);
      for (const id of ids) {
        if (checked) updated.add(id);
        else updated.delete(id);
      }
      return updated;
    });
  const notices =
    arm.data?.items.filter((item) => item.state === "failed") ?? [];
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <div className="flex flex-wrap items-center justify-between gap-3 p-4">
        <h2 className="font-semibold">
          {w("装机目标", "Installation targets")}
        </h2>
        <div className="flex flex-wrap items-center gap-2">
          {bmcAction}
          <div className="relative">
            <Search className="pointer-events-none absolute start-2.5 top-2.5 size-4 text-muted-foreground" />
            <Input
              aria-label={w("搜索装机目标", "Search installation targets")}
              className="h-9 ps-8"
              value={q}
              onChange={(event) =>
                change({ q: event.target.value, page: null }, true)
              }
            />
          </div>
        </div>
      </div>
      <div
        className="flex flex-wrap gap-1 border-t px-3 py-2"
        role="group"
        aria-label={w("按安装阶段筛选", "Filter by installation stage")}
      >
        {stages
          .filter(
            (stage) => !stage.id || stage.count > 0 || stage.id === filter,
          )
          .map((stage) => (
            <Button
              key={stage.id}
              type="button"
              variant={filter === stage.id ? "secondary" : "ghost"}
              size="sm"
              aria-pressed={filter === stage.id}
              onClick={() => change({ state: stage.id || null, page: null })}
            >
              {stage.label}{" "}
              <span className="tabular-nums text-muted-foreground">
                {stage.count}
              </span>
            </Button>
          ))}
      </div>
      <ErrorNotice error={arm.error} />
      {!!notices.length && (
        <ul className="space-y-1 border-y px-4 py-2 text-sm text-destructive">
          {notices.map((item) => (
            <li key={item.target_id}>
              {
                targets.find((target) => target.target_id === item.target_id)
                  ?.display_name
              }{" "}
              · {item.message ?? w("引导准备失败", "Boot preparation failed")}
            </li>
          ))}
        </ul>
      )}
      {selected.length > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-y bg-muted/40 px-4 py-2 text-sm">
          <span>
            {w(`已选 ${selected.length} 台`, `${selected.length} selected`)}
          </span>
          {!valid && (
            <span className="text-muted-foreground">
              {w(
                "补齐选中设备的启动 MAC",
                "Enter a boot MAC for each selected device",
              )}
            </span>
          )}
          <div className="flex flex-wrap items-center gap-2">
            {dirty && (
              <Button
                variant={bootConfigured ? "outline" : "default"}
                size="sm"
                type="button"
                disabled={!valid || arm.isPending}
                onClick={() => arm.mutate(false)}
              >
                {w("保存启动 MAC", "Save boot MACs")}
              </Button>
            )}
            {bootConfigured && (
              <Button
                size="sm"
                type="button"
                disabled={!valid || arm.isPending}
                onClick={() => arm.mutate(true)}
              >
                {arm.isPending
                  ? w("正在提交…", "Submitting…")
                  : w(
                      "准备选中设备的引导",
                      "Prepare boot for selected devices",
                    )}
              </Button>
            )}
          </div>
        </div>
      )}
      <Table>
        <TableHeader>
          <TableRow>
            {hasActions && (
              <TableHead className="w-10">
                <Checkbox
                  aria-label={w(
                    "选择本页可准备的设备",
                    "Select ready devices on this page",
                  )}
                  checked={
                    all ||
                    (selectable.some(({ target }) =>
                      chosen.has(target.target_id),
                    )
                      ? "indeterminate"
                      : false)
                  }
                  disabled={!selectable.length || arm.isPending}
                  onCheckedChange={(checked) =>
                    setSelection(
                      selectable.map(({ target }) => target.target_id),
                      checked === true,
                    )
                  }
                />
              </TableHead>
            )}
            <TableHead>{w("设备 / 装机配置", "Device / profile")}</TableHead>
            <TableHead>{w("启动网卡 MAC", "Boot NIC MAC")}</TableHead>
            <TableHead>{w("状态与回报", "Status and report")}</TableHead>
            <TableHead className="text-right">{w("记录", "Record")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {visible.map(
            ({
              target,
              plan,
              problem,
              requiresBmc,
              bmc,
              armable,
              queued,
              mac,
              status,
            }) => (
              <TableRow
                key={target.target_id}
                data-state={
                  chosen.has(target.target_id) ? "selected" : undefined
                }
                className={problem ? "bg-destructive/5" : undefined}
              >
                {hasActions && (
                  <TableCell>
                    <Checkbox
                      aria-label={target.display_name}
                      checked={armable && chosen.has(target.target_id)}
                      disabled={!armable || arm.isPending}
                      onCheckedChange={(checked) =>
                        setSelection([target.target_id], checked === true)
                      }
                    />
                  </TableCell>
                )}
                <TableCell className="min-w-40 whitespace-normal">
                  <p className="font-medium">{target.display_name}</p>
                  <PlanTargetKind target={plan ?? target} />
                  <p className="mt-1 text-xs text-muted-foreground">
                    {[
                      target.profile_name ?? plan?.profile_name,
                      target.target_disk ?? plan?.target_disk,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </p>
                </TableCell>
                <TableCell>
                  {armable && chosen.has(target.target_id) ? (
                    <Input
                      aria-label={w(
                        `${target.display_name} 的启动 MAC`,
                        `Boot MAC for ${target.display_name}`,
                      )}
                      className="h-8 min-w-40 font-mono"
                      value={mac}
                      maxLength={17}
                      aria-invalid={!!mac && !isBootMAC(mac)}
                      disabled={arm.isPending}
                      onChange={(event) =>
                        setMacs((previous) => ({
                          ...previous,
                          [target.target_id]: event.target.value,
                        }))
                      }
                    />
                  ) : (
                    <code>{mac || "—"}</code>
                  )}
                </TableCell>
                <TableCell className="min-w-44 whitespace-normal">
                  <div className="flex flex-wrap items-center gap-1">
                    <BootState status={status} w={w} />
                    {!isSimulation(target) &&
                      ["prepared", "failed", "armed"].includes(target.state) &&
                      (requiresBmc ||
                        plan?.production_network_boot ||
                        bmc?.state === "ready") && (
                        <BmcState bmc={bmc} required={requiresBmc} w={w} />
                      )}
                  </div>
                  {(target.boot_preparation_message || target.message) && (
                    <p className="mt-1 break-words text-xs text-muted-foreground">
                      {target.boot_preparation_message ?? target.message}
                    </p>
                  )}
                  {target.state === "armed" && target.boot_expires_at && (
                    <p className="mt-1 text-xs text-muted-foreground">
                      {w("到期", "Expires")} ·{" "}
                      <DateValue value={target.boot_expires_at} />
                    </p>
                  )}
                </TableCell>
                <TableCell className="text-right">
                  {canExecute &&
                    !queued &&
                    !isSimulation(target) &&
                    ["prepared", "armed"].includes(target.state) && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        disabled={arm.isPending}
                        onClick={() => {
                          withdraw.reset();
                          setWithdrawTarget(target);
                        }}
                      >
                        {w("撤销", "Withdraw")}
                      </Button>
                    )}
                  <Button
                    variant="ghost"
                    size="sm"
                    aria-label={w(
                      `查看 ${target.display_name} 的装机记录`,
                      `View installation record for ${target.display_name}`,
                    )}
                    onClick={(event) => show(target, event.currentTarget)}
                  >
                    {w("详情", "Details")}
                    <ChevronRight />
                  </Button>
                </TableCell>
              </TableRow>
            ),
          )}
          {!visible.length && (
            <TableRow>
              <TableCell
                colSpan={hasActions ? 5 : 4}
                className="py-6 text-muted-foreground"
              >
                {w("没有符合条件的目标。", "No matching installation targets.")}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
      {!!visible.length && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs text-muted-foreground">
          <span>
            {w(
              `第 ${page} 页 · 共 ${filtered.length} 台`,
              `Page ${page} · ${filtered.length} devices`,
            )}
          </span>
          {pageCount > 1 && (
            <div className="flex items-center gap-2">
              <Button
                variant="ghost"
                size="icon-sm"
                disabled={page === 1}
                aria-label={w("上一页", "Previous page")}
                onClick={() => change({ page: String(page - 1) })}
              >
                <ChevronLeft />
              </Button>
              <span>
                {page} / {pageCount}
              </span>
              <Button
                variant="ghost"
                size="icon-sm"
                disabled={page === pageCount}
                aria-label={w("下一页", "Next page")}
                onClick={() => change({ page: String(page + 1) })}
              >
                <ChevronRight />
              </Button>
            </div>
          )}
        </div>
      )}
      <Confirm
        open={!!withdrawTarget}
        title={w("撤销装机目标", "Withdraw installation target")}
        description={w(
          `将撤销 ${withdrawTarget?.display_name ?? ""} 尚未启动的装机。`,
          `Withdraw installation for ${withdrawTarget?.display_name ?? ""} before it starts.`,
        )}
        pending={withdraw.isPending}
        error={withdraw.error}
        onClose={() => setWithdrawTarget(undefined)}
        onConfirm={() => {
          if (withdrawTarget) withdraw.mutate(withdrawTarget.target_id);
        }}
      />
    </section>
  );
}
