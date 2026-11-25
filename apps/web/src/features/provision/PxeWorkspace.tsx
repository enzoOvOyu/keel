import { useRef } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowRight,
  ChevronLeft,
  ChevronRight,
  ClipboardCheck,
  ListChecks,
  Plus,
  RefreshCw,
  Search,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";
import { cn } from "@keel/ui/lib/utils";
import { Link, useSearchParams } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { BatchCreator } from "./BatchCreator";
import { useProvisionBatch, useProvisionBatches } from "./Execution";
import { short, State, statusText } from "./ExecutionShared";
import type { Batch, S, Scope, Target, Words } from "./ExecutionShared";
import { TargetSheet } from "./TargetSheet";
import { PlanTargetKind } from "./TargetKind";

const buckets = [
  { state: "failed", color: "bg-destructive" },
  { state: "cancelled", color: "bg-muted-foreground/50" },
  { state: "installing", color: "bg-primary" },
  { state: "armed", color: "bg-primary/50" },
  { state: "prepared", color: "bg-warning/70" },
  { state: "installed", color: "bg-success" },
] as const;
const targetPageSize = 12;

function useBatchPlan(
  cacheKey: unknown[],
  batch: Batch | undefined,
  targets: Target[] | undefined,
) {
  return useQuery({
    queryKey: [...cacheKey, "batch-plan", batch?.batch_id],
    enabled: !!batch && !!targets?.length,
    staleTime: Infinity,
    queryFn: async ({ signal }) => {
      const pending = new Set(targets!.map((target) => target.asset_id));
      const plans = new Map<string, S["ProvisionPreflightTarget"]>();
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
        for (const item of page.items) {
          if (pending.delete(item.asset_id)) plans.set(item.asset_id, item);
        }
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
  const dateFormat = new Intl.DateTimeFormat(i18n.language, {
    dateStyle: "medium",
    timeStyle: "short",
  });
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const list = useProvisionBatches(cacheKey);
  const batches = list.data?.pages.flatMap((page) => page.items) ?? [];
  const batchID = params.get("batch_id") || batches[0]?.batch_id;
  const detail = useProvisionBatch(cacheKey, batchID);
  const active = detail.data?.batch;
  const targets = detail.data?.targets ?? [];
  const plan = useBatchPlan(cacheKey, active, detail.data?.targets);
  const canExecute = scope.permissions.includes("provision.execute");
  const create = canExecute && params.get("new") === "1";
  const createRelease = params.get("release_id") || undefined;
  const targetID = params.get("target_id");
  const selected = targets.find((target) => target.target_id === targetID);
  const query = params.get("q") ?? "";
  const requestedState = params.get("state");
  const state = buckets.some((bucket) => bucket.state === requestedState)
    ? requestedState
    : requestedState === "attention"
      ? "attention"
      : null;
  const groups = buckets.map((bucket) => ({
    ...bucket,
    members: targets
      .filter((target) => target.state === bucket.state)
      .sort((first, second) =>
        second.updated_at.localeCompare(first.updated_at),
      ),
  }));
  const installed = groups.find((group) => group.state === "installed")!.members
    .length;
  const failed = groups.find((group) => group.state === "failed")!.members
    .length;
  const ranked = groups.flatMap((group) => group.members);
  const needle = query.trim().toLowerCase();
  const filtered = ranked.filter(
    (target) =>
      (!state ||
        state === target.state ||
        (state === "attention" && target.state === "failed")) &&
      (!needle ||
        [target.display_name, target.boot_mac, target.asset_id].some((value) =>
          value?.toLowerCase().includes(needle),
        )),
  );
  const lastPage = Math.max(1, Math.ceil(filtered.length / targetPageSize));
  const inputPage = Number(params.get("page")) || 1;
  const page = Math.min(lastPage, Math.max(1, Math.floor(inputPage)));
  const pageStart = (page - 1) * targetPageSize;
  const visible = filtered.slice(pageStart, pageStart + targetPageSize);
  const planRows = Array.from(plan.data?.values() ?? []);
  const imageDigests = Array.from(
    new Set(planRows.map((row) => row.image_digest)),
  );
  const bootMethods = Array.from(
    new Set(planRows.map((row) => row.boot_method)),
  );
  const networks = Array.from(
    new Set(planRows.map((row) => row.boot_network).filter(Boolean)),
  );
  const disks = Array.from(
    new Set(planRows.map((row) => row.target_disk).filter(Boolean)),
  );
  const simulated = targets.some((target) =>
    target.message?.startsWith("[SIMULATED / 模拟]"),
  );
  const queueSearch = useRef<HTMLInputElement>(null);
  const targetTrigger = useRef<HTMLButtonElement>(null);
  const createTrigger = useRef<HTMLButtonElement>(null);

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
    change({ batch_id: id, target_id: null, q: null, state: null, page: null });
  }

  function refresh() {
    void cache.invalidateQueries({ queryKey: [...cacheKey, "batches"] });
    void cache.invalidateQueries({ queryKey: [...cacheKey, "batch"] });
  }

  function prepareHref(releaseID?: string) {
    const next = new URLSearchParams(params);
    next.delete("new");
    next.set("prepare", "1");
    if (releaseID) next.set("release_id", releaseID);
    else next.delete("release_id");
    return "/provision/pxe?" + next;
  }

  const railBatches =
    active && !batches.some((batch) => batch.batch_id === active.batch_id)
      ? [active, ...batches]
      : batches;

  return (
    <main className="mx-auto max-w-[100rem] space-y-5">
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {t("provisionUI.pxe")}
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            {w(
              "跟进设备引导与安装回报，处理失败后接续系统核验。",
              "Track device boots and installation reports, then continue to system verification.",
            )}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="outline" size="sm" onClick={refresh}>
            <RefreshCw />
            {w("刷新", "Refresh")}
          </Button>
          <Button variant="outline" size="sm" asChild>
            <Link to={prepareHref(createRelease)}>
              <ClipboardCheck />
              {t("provisionUI.preflight")}
            </Link>
          </Button>
          {canExecute && (
            <Button
              ref={createTrigger}
              size="sm"
              onClick={() => change({ new: "1", release_id: null })}
            >
              <Plus />
              {w("创建装机批次", "Create installation batch")}
            </Button>
          )}
        </div>
      </header>

      <div className="grid items-start gap-5 lg:grid-cols-[15rem_minmax(0,1fr)] xl:grid-cols-[17rem_minmax(0,1fr)]">
        <aside
          aria-labelledby="pxe-batch-list"
          className="min-w-0 rounded-xl border bg-card"
        >
          <div className="flex items-center gap-2 border-b px-4 py-3">
            <ListChecks
              className="size-4 text-muted-foreground"
              aria-hidden="true"
            />
            <h2 id="pxe-batch-list" className="text-sm font-semibold">
              {w("项目批次", "Project batches")}
            </h2>
          </div>
          {list.error && (
            <div className="p-3">
              <ErrorNotice error={list.error} retry={() => list.refetch()} />
            </div>
          )}
          {list.isPending ? (
            <div className="space-y-2 p-3">
              <Skeleton className="h-16" />
              <Skeleton className="h-16" />
            </div>
          ) : railBatches.length ? (
            <ul className="max-h-[17rem] space-y-1 overflow-y-auto p-2 lg:max-h-[calc(100dvh-15rem)]">
              {railBatches.map((batch) => (
                <li key={batch.batch_id}>
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    aria-current={
                      batchID === batch.batch_id ? "true" : undefined
                    }
                    onClick={() => openBatch(batch.batch_id)}
                    className={cn(
                      "h-auto w-full justify-between gap-2 whitespace-normal px-3 py-2.5 text-left",
                      batchID === batch.batch_id &&
                        "bg-primary/10 text-primary hover:bg-primary/15 hover:text-primary",
                    )}
                  >
                    <span className="min-w-0">
                      <time
                        className="block font-medium"
                        dateTime={batch.created_at}
                      >
                        {dateFormat.format(new Date(batch.created_at))}
                      </time>
                      <span className="mt-1 flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
                        {t("provisionUI.devices", {
                          count: batch.target_count,
                        })}
                        <span className="font-mono" title={batch.batch_id}>
                          {short(batch.batch_id)}
                        </span>
                      </span>
                    </span>
                    <ChevronRight aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
          ) : !list.error ? (
            <p className="px-4 py-4 text-sm text-muted-foreground">
              {t("provisionUI.noBatch")}
            </p>
          ) : null}
          {list.hasNextPage && (
            <div className="border-t p-2">
              <Button
                variant="ghost"
                size="sm"
                className="w-full"
                disabled={list.isFetchingNextPage}
                onClick={() => void list.fetchNextPage()}
              >
                {w("加载较早的批次", "Load earlier batches")}
              </Button>
            </div>
          )}
        </aside>

        <div className="min-w-0 space-y-4">
          <ErrorNotice error={detail.error} retry={() => detail.refetch()} />
          {batchID && detail.isPending && <Skeleton className="h-72" />}
          {!active && !batchID && !list.isPending && !list.error && (
            <section className="rounded-xl border bg-card p-6">
              <h2 className="font-semibold">{t("provisionUI.noBatch")}</h2>
              <p className="mt-1 text-sm text-muted-foreground">
                {w(
                  "确认装机清单后，从中选择设备创建首个批次。",
                  "Confirm an installation manifest, then select devices for the first batch.",
                )}
              </p>
              <Button variant="link" asChild className="mt-2 px-0">
                <Link to={prepareHref(createRelease)}>
                  {t("provisionUI.openPreparation")}
                  <ArrowRight />
                </Link>
              </Button>
            </section>
          )}
          {active && (
            <>
              <section
                aria-labelledby="pxe-progress"
                className="overflow-hidden rounded-xl border bg-card"
              >
                <div className="space-y-4 p-4 sm:p-5">
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div>
                      <h2 id="pxe-progress" className="font-semibold">
                        {w("装机进度", "Installation progress")}
                      </h2>
                      <p
                        className="mt-1 text-sm text-muted-foreground"
                        role="status"
                      >
                        <strong className="font-semibold text-foreground">
                          {installed} / {active.target_count}
                        </strong>{" "}
                        {w("台已安装", "installed")}
                        {failed > 0 && (
                          <span className="ms-3 font-medium text-destructive">
                            {w(`${failed} 台失败`, `${failed} failed`)}
                          </span>
                        )}
                      </p>
                    </div>
                    {installed > 0 && (
                      <Button variant="outline" size="sm" asChild>
                        <Link
                          to={
                            "/provision/os-gpu?" +
                            new URLSearchParams({ batch_id: active.batch_id })
                          }
                        >
                          {w("继续系统核验", "Continue to system verification")}
                          <ArrowRight />
                        </Link>
                      </Button>
                    )}
                  </div>
                  <div
                    className="flex h-2 overflow-hidden rounded-full bg-muted"
                    aria-hidden="true"
                  >
                    {groups
                      .filter((group) => group.members.length > 0)
                      .map((group) => (
                        <span
                          key={group.state}
                          className={group.color}
                          style={{
                            width: `${(100 * group.members.length) / active.target_count}%`,
                          }}
                        />
                      ))}
                  </div>
                  <div
                    aria-label={w(
                      "按装机状态筛选",
                      "Filter by installation state",
                    )}
                    role="group"
                    className="flex flex-wrap gap-1.5"
                  >
                    {groups.map((group) => (
                      <Button
                        key={group.state}
                        variant={state === group.state ? "secondary" : "ghost"}
                        type="button"
                        size="sm"
                        className="h-7 gap-1.5 px-2 text-xs"
                        aria-pressed={state === group.state}
                        disabled={
                          group.members.length === 0 && state !== group.state
                        }
                        onClick={() =>
                          change({
                            state: state === group.state ? null : group.state,
                            page: null,
                          })
                        }
                      >
                        <span
                          className={cn("size-2 rounded-full", group.color)}
                          aria-hidden="true"
                        />
                        {w(
                          statusText[group.state][0],
                          statusText[group.state][1],
                        )}
                        <span className="tabular-nums text-muted-foreground">
                          {group.members.length}
                        </span>
                      </Button>
                    ))}
                  </div>
                  {simulated && (
                    <p className="rounded-md bg-warning-subtle px-3 py-2 text-xs text-warning">
                      {w(
                        "进度中含带「模拟」标记的设备记录。",
                        "Progress includes device records marked as simulated.",
                      )}
                    </p>
                  )}
                </div>
                <details className="group border-t bg-muted/25">
                  <summary className="flex cursor-pointer list-none flex-wrap items-center gap-x-4 gap-y-2 rounded-b-xl px-4 py-3 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring/50 sm:px-5 [&::-webkit-details-marker]:hidden">
                    <span className="flex items-center gap-2 font-medium">
                      <ChevronRight
                        className="size-4 text-muted-foreground group-open:rotate-90"
                        aria-hidden="true"
                      />
                      {w("固定装机输入", "Pinned installation inputs")}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {w("清单", "Manifest")}{" "}
                      <code>{short(active.manifest_id)}</code>
                      <span className="mx-2" aria-hidden="true">
                        ·
                      </span>
                      {w("发布", "Release")}{" "}
                      <code>{short(active.release_id)}</code>
                    </span>
                    {imageDigests.length > 0 && (
                      <span className="text-xs text-muted-foreground">
                        {imageDigests.length === 1 ? (
                          <>
                            {w("镜像", "Image")}{" "}
                            <code>{short(imageDigests[0])}</code>
                          </>
                        ) : (
                          w(
                            `${imageDigests.length} 个镜像`,
                            `${imageDigests.length} images`,
                          )
                        )}
                      </span>
                    )}
                  </summary>
                  <div className="border-t px-4 py-4 sm:px-5">
                    <dl className="grid gap-x-8 gap-y-3 text-sm md:grid-cols-2">
                      <div>
                        <dt className="text-xs text-muted-foreground">
                          {w("装机清单", "Manifest")}
                        </dt>
                        <dd>
                          <code className="break-all text-xs">
                            {active.manifest_id}
                          </code>
                        </dd>
                      </div>
                      <div>
                        <dt className="text-xs text-muted-foreground">
                          {w("装机输入发布", "Installation release")}
                        </dt>
                        <dd>
                          <code className="break-all text-xs">
                            {active.release_id}
                          </code>
                        </dd>
                      </div>
                      <div>
                        <dt className="text-xs text-muted-foreground">
                          {w("规划快照", "Planning revision")}
                        </dt>
                        <dd>
                          <code className="break-all text-xs">
                            {active.cmdb_revision_id}
                          </code>
                        </dd>
                      </div>
                      <div>
                        <dt className="text-xs text-muted-foreground">
                          {w("引导方式", "Boot method")}
                        </dt>
                        <dd>{bootMethods.join(" · ") || "—"}</dd>
                      </div>
                      <div>
                        <dt className="text-xs text-muted-foreground">
                          {w("启动网络", "Boot network")}
                        </dt>
                        <dd className="break-words">
                          {networks.join(" · ") || "—"}
                        </dd>
                      </div>
                      <div>
                        <dt className="text-xs text-muted-foreground">
                          {w("计划目标磁盘", "Planned target disks")}
                        </dt>
                        <dd className="break-words">
                          {disks.join(" · ") || "—"}
                        </dd>
                      </div>
                      <div className="md:col-span-2">
                        <dt className="text-xs text-muted-foreground">
                          {w("镜像 SHA-256", "Image SHA-256")}
                        </dt>
                        <dd className="break-all text-xs">
                          {imageDigests.map((digest) => (
                            <code key={digest} className="block">
                              {digest}
                            </code>
                          ))}
                          {!imageDigests.length && "—"}
                        </dd>
                      </div>
                    </dl>
                    <ErrorNotice
                      error={plan.error}
                      retry={() => plan.refetch()}
                    />
                    {plan.isFetching && !plan.data && (
                      <Skeleton className="mt-3 h-5" />
                    )}
                    {plan.data && plan.data.size < targets.length && (
                      <p className="mt-3 text-xs text-warning">
                        {w(
                          `仅 ${plan.data.size} / ${targets.length} 台设备有可读取的固定配置。`,
                          `Pinned configuration is available for ${plan.data.size} of ${targets.length} devices.`,
                        )}
                      </p>
                    )}
                  </div>
                </details>
              </section>

              <section
                aria-labelledby="pxe-target-queue"
                className="overflow-hidden rounded-xl border bg-card"
              >
                <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 sm:px-5">
                  <div>
                    <h2 id="pxe-target-queue" className="font-semibold">
                      {w("装机目标队列", "Installation target queue")}
                    </h2>
                    <p className="mt-0.5 text-xs text-muted-foreground">
                      {state
                        ? w("已按状态筛选", "Filtered by status")
                        : w("失败设备优先", "Failed devices first")}
                    </p>
                  </div>
                  <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
                    <div className="relative w-full sm:w-56">
                      <Search
                        className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
                        aria-hidden="true"
                      />
                      <Input
                        ref={queueSearch}
                        type="search"
                        className="h-8 ps-8 text-sm"
                        aria-label={w(
                          "搜索装机设备或 MAC",
                          "Search devices or MAC address",
                        )}
                        placeholder={w("设备名称或 MAC", "Device name or MAC")}
                        value={query}
                        onChange={(event) =>
                          change({ q: event.target.value, page: null }, true)
                        }
                      />
                    </div>
                    {(state || query) && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() =>
                          change({ q: null, state: null, page: null })
                        }
                      >
                        {w("清除筛选", "Clear filters")}
                      </Button>
                    )}
                  </div>
                </div>
                {targetID && !selected && (
                  <div
                    role="status"
                    className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-sm text-muted-foreground"
                  >
                    {w(
                      "此批次中找不到所选目标。",
                      "The selected target is unavailable in this batch.",
                    )}
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => change({ target_id: null }, true)}
                    >
                      {w("清除目标", "Clear target")}
                    </Button>
                  </div>
                )}
                {visible.length ? (
                  <>
                    <div className="hidden grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto] gap-4 border-y bg-muted/35 px-4 py-2 text-xs font-medium text-muted-foreground md:grid sm:px-5">
                      <span>{w("设备与回报", "Device and report")}</span>
                      <span>{w("装机状态", "Installation status")}</span>
                      <span>{w("操作", "Action")}</span>
                    </div>
                    <ul className="divide-y border-t md:border-t-0">
                      {visible.map((target) => {
                        const pinned = plan.data?.get(target.asset_id);
                        return (
                          <li
                            key={target.target_id}
                            className={cn(
                              "grid grid-cols-[minmax(0,1fr)_auto] items-start gap-x-4 gap-y-2 px-4 py-3 sm:px-5 md:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_auto] md:items-center",
                              target.state === "failed" && "bg-destructive/5",
                            )}
                          >
                            <div className="min-w-0">
                              <p
                                title={target.display_name}
                                className="truncate text-sm font-medium"
                              >
                                {target.display_name}
                              </p>
                              <div className="mt-1">
                                <PlanTargetKind target={pinned ?? target} />
                              </div>
                              <p
                                title={target.message}
                                className="mt-0.5 break-words text-xs text-muted-foreground md:line-clamp-2"
                              >
                                {target.message ||
                                  pinned?.boot_method ||
                                  target.boot_mac ||
                                  "—"}
                              </p>
                            </div>
                            <div className="col-start-1 row-start-2 flex flex-wrap items-center gap-x-2 gap-y-1 md:col-start-2 md:row-start-1">
                              <State value={target.state} w={w} />
                              {target.attempt > 0 && (
                                <span className="text-xs text-muted-foreground">
                                  {w("尝试", "Attempt")} {target.attempt}
                                </span>
                              )}
                              <DateValue value={target.updated_at} />
                            </div>
                            <div className="col-start-2 row-span-2 row-start-1 self-center md:col-start-3 md:row-span-1">
                              <Button
                                type="button"
                                variant="outline"
                                size="sm"
                                className="h-8"
                                aria-label={w(
                                  `查看 ${target.display_name} 的装机详情`,
                                  `View installation details for ${target.display_name}`,
                                )}
                                onClick={(event) => {
                                  targetTrigger.current = event.currentTarget;
                                  change({
                                    batch_id: active.batch_id,
                                    target_id: target.target_id,
                                  });
                                }}
                              >
                                {w("详情", "Details")}
                                <ChevronRight aria-hidden="true" />
                              </Button>
                            </div>
                          </li>
                        );
                      })}
                    </ul>
                    <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2 text-xs text-muted-foreground sm:px-5">
                      <span role="status">
                        {w(
                          `第 ${pageStart + 1}–${pageStart + visible.length} 台，共 ${filtered.length} 台`,
                          `Devices ${pageStart + 1}–${pageStart + visible.length} of ${filtered.length}`,
                        )}
                      </span>
                      {lastPage > 1 && (
                        <div className="flex items-center gap-1">
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            disabled={page === 1}
                            aria-label={w("上一页", "Previous page")}
                            onClick={() =>
                              change({
                                page: page === 2 ? null : String(page - 1),
                              })
                            }
                          >
                            <ChevronLeft />
                          </Button>
                          <span className="tabular-nums">
                            {page} / {lastPage}
                          </span>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            disabled={page === lastPage}
                            aria-label={w("下一页", "Next page")}
                            onClick={() => change({ page: String(page + 1) })}
                          >
                            <ChevronRight />
                          </Button>
                        </div>
                      )}
                    </div>
                  </>
                ) : (
                  <p className="border-t px-4 py-6 text-sm text-muted-foreground sm:px-5">
                    {w(
                      "没有符合条件的目标。",
                      "No matching installation targets.",
                    )}
                  </p>
                )}
              </section>
            </>
          )}
        </div>
      </div>
      {create && (
        <BatchCreator
          cacheKey={cacheKey}
          releaseID={createRelease}
          preparationHref={prepareHref(createRelease)}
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
                target_id: null,
              },
              true,
            );
            refresh();
          }}
        />
      )}
      {active && selected && !create && (
        <TargetSheet
          key={selected.target_id}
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
            requestAnimationFrame(() => {
              (targetTrigger.current?.isConnected
                ? targetTrigger.current
                : queueSearch.current
              )?.focus();
            });
          }}
        />
      )}
    </main>
  );
}
