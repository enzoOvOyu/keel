import { useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowUpRight, ChevronRight, RefreshCw, Search } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { Link, useSearchParams } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import { BatchCreator } from "./BatchCreator";
import { HandoverPreviews } from "./ExecutionEvidence";
import { executeHeaders, short, State, statusText } from "./ExecutionShared";
import type { Scope, Surface, Target, Words } from "./ExecutionShared";
import { TargetSheet } from "./TargetSheet";

const batchKey = (cacheKey: unknown[]) => [...cacheKey, "batches"];
export function useProvisionBatches(cacheKey: unknown[], enabled = true) {
  return useInfiniteQuery({
    queryKey: batchKey(cacheKey),
    enabled,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/provision/batches", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
}

export function useProvisionDeliveries(cacheKey: unknown[], enabled = true) {
  return useInfiniteQuery({
    queryKey: [...cacheKey, "deliveries"],
    enabled,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/provision/deliveries", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
}

export function ExecutionWorkspace({
  surface,
  scope,
  cacheKey,
}: {
  surface: Surface;
  scope: Scope;
  cacheKey: unknown[];
}) {
  const { i18n, t } = useTranslation();
  const w: Words = (zh, en) => (i18n.language.startsWith("zh") ? zh : en);
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const change = (values: Record<string, string | null>, replace = false) =>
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
  const list = useProvisionBatches(cacheKey);
  const batches = list.data?.pages.flatMap((p) => p.items) ?? [];
  const batchID = params.get("batch_id") || batches[0]?.batch_id;
  const detail = useQuery({
    queryKey: [...cacheKey, "batch", batchID],
    enabled: !!batchID,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/batches/{batch_id}", {
          signal,
          params: { path: { batch_id: batchID! } },
        })
        .then(unwrap),
    refetchInterval: (query) =>
      query.state.data?.targets.some(
        (target) =>
          ["armed", "installing"].includes(target.state) ||
          target.baseline?.state === "pending",
      )
        ? 6000
        : false,
  });
  const deliveries = useProvisionDeliveries(cacheKey, surface === "handover");
  const canExecute = scope.permissions.includes("provision.execute");
  const canApprove = scope.permissions.includes("provision.approve");
  const canReadFlows = scope.permissions.includes("autojobs.execution.read");
  const [create, setCreate] = useState(false);
  const [review, setReview] = useState(false);
  const [selection, setSelection] = useState<{ batch?: string; ids: string[] }>(
    { ids: [] },
  );
  const [published, setPublished] = useState<string>();
  const query = params.get("q") || "";
  const filter = params.get("state") || "all";
  const targets = detail.data?.targets ?? [];
  const selected = targets.find(
    (target) => target.target_id === params.get("target_id"),
  );
  const deliveryReady = targets.filter(
    (target) =>
      target.state === "installed" &&
      target.baseline?.state === "recorded" &&
      !target.delivered_revision_id,
  );
  const chosen =
    selection.batch === batchID
      ? deliveryReady.filter((target) =>
          selection.ids.includes(target.target_id),
        )
      : [];
  const status = (target: Target) =>
    surface === "pxe"
      ? target.state
      : target.delivered_revision_id
        ? "delivered"
        : (target.baseline?.state ?? "noBaseline");
  const eligible = targets.filter(
    (target) =>
      surface !== "os-gpu" || target.state === "installed" || target.baseline,
  );
  const rows = eligible.filter(
    (target) =>
      target.display_name.toLowerCase().includes(query.trim().toLowerCase()) &&
      (filter === "all" ||
        (filter === "attention"
          ? ["failed", "mismatch"].includes(status(target))
          : status(target) === filter)),
  );
  const refresh = () => {
    void cache.invalidateQueries({ queryKey: cacheKey });
  };
  const publish = useMutation({
    mutationFn: ({
      batch,
      ids,
      key,
    }: {
      batch: string;
      ids: string[];
      key: string;
    }) =>
      api
        .POST("/provision/deliveries", {
          params: { header: executeHeaders(key) },
          body: { batch_id: batch, target_ids: ids },
        })
        .then(unwrap),
    onSuccess: (delivery) => {
      setReview(false);
      setSelection({ ids: [] });
      setPublished(delivery.cmdb_revision_id);
      refresh();
    },
  });
  const [publishKey, setPublishKey] = useState("");
  const activeBatch = detail.data?.batch;
  const installed = targets.filter(
    (target) => target.state === "installed",
  ).length;
  const attention = eligible.filter((target) =>
    ["failed", "mismatch"].includes(status(target)),
  ).length;
  const installLabel = w("装机批次", "Installation batch");

  return (
    <main className="mx-auto max-w-7xl space-y-5">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">
            {t("provisionUI." + surface)}
          </h1>
          {activeBatch && (
            <p className="mt-1 text-sm text-muted-foreground">
              {installLabel} · {short(activeBatch.batch_id)} ·{" "}
              <DateValue value={activeBatch.created_at} />
            </p>
          )}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant="outline"
            onClick={refresh}
            disabled={detail.isFetching && !detail.data}
          >
            <RefreshCw />
            {w("刷新", "Refresh")}
          </Button>
          {surface === "pxe" && canExecute && (
            <Button onClick={() => setCreate(true)}>
              {w("创建装机批次", "Create install batch")}
            </Button>
          )}
          {surface === "handover" && canApprove && chosen.length > 0 && (
            <Button
              onClick={() => {
                publish.reset();
                setPublishKey(newPlanningID());
                setReview(true);
              }}
            >
              {w("审核并发布", "Review and publish")} · {chosen.length}
            </Button>
          )}
        </div>
      </header>
      {detail.error && (
        <ErrorNotice error={detail.error} retry={() => detail.refetch()} />
      )}
      {list.error && (
        <ErrorNotice error={list.error} retry={() => list.refetch()} />
      )}
      {list.isPending || (batchID && detail.isPending) ? (
        <Skeleton className="h-64" />
      ) : !activeBatch && !detail.error && !list.error ? (
        <section className="rounded-xl border bg-card p-6">
          <h2 className="font-semibold">
            {w("暂无装机批次", "No installation batches yet")}
          </h2>
          <Button asChild variant="link" className="mt-2 px-0">
            <Link to="/provision/preflight">
              {w("查看装机准备", "Open installation preparation")}{" "}
              <ArrowUpRight />
            </Link>
          </Button>
        </section>
      ) : (
        activeBatch && (
          <section className="overflow-hidden rounded-xl border bg-card">
            <div className="flex flex-wrap items-center gap-x-6 gap-y-2 border-b px-4 py-3 text-sm">
              <span>
                {w("目标", "Targets")}{" "}
                <strong>{activeBatch.target_count}</strong>
              </span>
              <span className="text-muted-foreground">
                {w("已安装", "Installed")}{" "}
                <strong className="text-foreground">{installed}</strong>
              </span>
              <span className="text-muted-foreground">
                {w("需处理", "Needs attention")}{" "}
                <strong className="text-foreground">{attention}</strong>
              </span>
              {surface === "handover" && (
                <span className="text-muted-foreground">
                  {w("待发布", "Ready to publish")}{" "}
                  <strong className="text-foreground">
                    {deliveryReady.length}
                  </strong>
                </span>
              )}
              <Link
                className="ml-auto inline-flex items-center gap-1 text-muted-foreground hover:text-foreground"
                to={"/provision/preflight?release_id=" + activeBatch.release_id}
              >
                {w("固定装机发布", "Pinned installation release")} ·{" "}
                {short(activeBatch.cmdb_revision_id)}{" "}
                <ArrowUpRight className="size-3" />
              </Link>
            </div>
            <div className="flex flex-wrap items-center gap-2 px-4 py-3">
              <Select
                value={batchID}
                onValueChange={(value) =>
                  change({ batch_id: value, target_id: null })
                }
              >
                <SelectTrigger
                  className="w-full sm:w-60"
                  aria-label={installLabel}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {!batches.some(
                    (batch) => batch.batch_id === activeBatch.batch_id,
                  ) && (
                    <SelectItem value={activeBatch.batch_id}>
                      {installLabel} · {short(activeBatch.batch_id)}
                    </SelectItem>
                  )}
                  {batches.map((batch) => (
                    <SelectItem key={batch.batch_id} value={batch.batch_id}>
                      {short(batch.batch_id)} · {batch.target_count}{" "}
                      {w("台", "targets")} ·{" "}
                      {new Intl.DateTimeFormat(i18n.language, {
                        dateStyle: "short",
                        timeStyle: "short",
                      }).format(new Date(batch.created_at))}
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
              <div className="relative min-w-44 flex-1 sm:flex-none">
                <Search className="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
                <Input
                  className="pl-9"
                  aria-label={w("搜索设备", "Search devices")}
                  placeholder={w("搜索设备", "Search devices")}
                  value={query}
                  onChange={(e) => change({ q: e.target.value }, true)}
                />
              </div>
              <Select
                value={filter}
                onValueChange={(value) =>
                  change({ state: value === "all" ? null : value })
                }
              >
                <SelectTrigger
                  className="w-40"
                  aria-label={w("筛选状态", "Filter status")}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">
                    {w("全部状态", "All statuses")}
                  </SelectItem>
                  <SelectItem value="attention">
                    {w("需处理", "Needs attention")}
                  </SelectItem>
                  {(surface === "pxe"
                    ? ([
                        "prepared",
                        "armed",
                        "installing",
                        "installed",
                        "cancelled",
                      ] as const)
                    : ([
                        "noBaseline",
                        "pending",
                        "passed",
                        "recorded",
                        "delivered",
                      ] as const)
                  ).map((value) => (
                    <SelectItem key={value} value={value}>
                      {w(statusText[value][0], statusText[value][1])}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <span className="ml-auto text-xs text-muted-foreground">
                {rows.length} / {eligible.length}
              </span>
            </div>
            {surface === "handover" && !deliveryReady.length && (
              <p className="border-t px-4 py-3 text-sm text-muted-foreground">
                {w(
                  "本批没有待发布的设备。实际观测完成核验并写入 CMDB 后，可选择合格设备发布。",
                  "No targets in this batch are ready to publish. Verified observations must be recorded in CMDB before delivery.",
                )}
              </p>
            )}
            <Table>
              <TableHeader>
                <TableRow>
                  {surface === "handover" && canApprove && (
                    <TableHead className="w-10">
                      <span className="sr-only">{w("选择", "Select")}</span>
                    </TableHead>
                  )}
                  <TableHead>{w("设备", "Device")}</TableHead>
                  <TableHead>{w("状态", "Status")}</TableHead>
                  <TableHead>
                    {surface === "pxe"
                      ? w("引导尝试", "Boot attempt")
                      : w("基线采集", "Collected")}
                  </TableHead>
                  <TableHead>{w("最近更新", "Updated")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((target) => (
                  <TableRow
                    key={target.target_id}
                    data-state={
                      selected?.target_id === target.target_id
                        ? "selected"
                        : undefined
                    }
                  >
                    {surface === "handover" && canApprove && (
                      <TableCell>
                        <Checkbox
                          aria-label={target.display_name}
                          disabled={!deliveryReady.includes(target)}
                          checked={chosen.includes(target)}
                          onCheckedChange={(checked) =>
                            setSelection({
                              batch: batchID,
                              ids: checked
                                ? [
                                    ...chosen.map((item) => item.target_id),
                                    target.target_id,
                                  ]
                                : chosen
                                    .filter((item) => item !== target)
                                    .map((item) => item.target_id),
                            })
                          }
                        />
                      </TableCell>
                    )}
                    <TableCell>
                      <Button
                        variant="link"
                        className="h-auto px-0 py-1 text-foreground"
                        onClick={() => change({ target_id: target.target_id })}
                      >
                        {target.display_name} <ChevronRight />
                      </Button>
                    </TableCell>
                    <TableCell>
                      <State w={w} value={status(target)} />
                    </TableCell>
                    <TableCell>
                      {surface === "pxe" ? (
                        target.attempt || "—"
                      ) : (
                        <DateValue value={target.baseline?.collected_at} />
                      )}
                    </TableCell>
                    <TableCell>
                      <DateValue value={target.updated_at} />
                    </TableCell>
                  </TableRow>
                ))}
                {rows.length === 0 && (
                  <TableRow>
                    <TableCell
                      colSpan={surface === "handover" && canApprove ? 5 : 4}
                      className="h-24 text-center text-muted-foreground"
                    >
                      {w(
                        "当前筛选没有匹配的设备",
                        "No devices match this filter",
                      )}
                    </TableCell>
                  </TableRow>
                )}
              </TableBody>
            </Table>
          </section>
        )
      )}
      {surface === "handover" && (
        <section className="rounded-xl border bg-card p-4">
          <h2 className="mb-3 text-sm font-semibold">
            {w("正式交付", "Published deliveries")}
          </h2>
          {published && (
            <p role="status" className="mb-3 text-sm">
              {w("已发布实际工程快照", "Actual engineering snapshot published")}{" "}
              · {short(published)}
            </p>
          )}
          {deliveries.error && (
            <ErrorNotice
              error={deliveries.error}
              retry={() => deliveries.refetch()}
            />
          )}
          {deliveries.isPending ? (
            <Skeleton className="h-12" />
          ) : (
            <div className="divide-y">
              {deliveries.data?.pages
                .flatMap((page) => page.items)
                .map((item) => (
                  <div
                    key={item.delivery_id}
                    className="flex flex-wrap items-center justify-between gap-2 py-3 text-sm"
                  >
                    <div className="space-x-3">
                      <strong>
                        {item.asset_ids.length} / {item.planned_target_count}{" "}
                        {w("台", "devices")}
                      </strong>
                      <DateValue value={item.delivered_at} />
                    </div>
                    <Button variant="ghost" asChild>
                      <Link
                        to={
                          "/topology/global?stage=installed&revision=" +
                          item.cmdb_revision_id
                        }
                      >
                        {w(
                          "查看实际工程快照",
                          "View actual engineering snapshot",
                        )}{" "}
                        · {short(item.cmdb_revision_id)} <ArrowUpRight />
                      </Link>
                    </Button>
                  </div>
                ))}
              {deliveries.data?.pages.every(
                (page) => page.items.length === 0,
              ) && (
                <p className="text-sm text-muted-foreground">
                  {w("暂无正式交付", "No published deliveries yet")}
                </p>
              )}
            </div>
          )}
          {deliveries.hasNextPage && (
            <Button
              variant="ghost"
              onClick={() => void deliveries.fetchNextPage()}
              disabled={deliveries.isFetchingNextPage}
            >
              {w("加载更多", "Load more")}
            </Button>
          )}
        </section>
      )}
      {surface === "handover" && canReadFlows && (
        <HandoverPreviews project={scope.project} cacheKey={cacheKey} w={w} />
      )}
      {selected && activeBatch && (
        <TargetSheet
          key={selected.target_id + surface}
          target={selected}
          batch={activeBatch}
          surface={surface}
          cacheKey={cacheKey}
          scope={scope}
          w={w}
          close={() => change({ target_id: null })}
          refresh={refresh}
        />
      )}
      {create && (
        <BatchCreator
          w={w}
          cacheKey={cacheKey}
          close={() => setCreate(false)}
          complete={(id) => {
            setCreate(false);
            change({ batch_id: id, target_id: null, q: null, state: null });
            refresh();
          }}
        />
      )}
      <Dialog
        open={review}
        onOpenChange={(open) => {
          if (!publish.isPending) setReview(open);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {w("确认正式交付", "Confirm official handover")}
            </DialogTitle>
            <DialogDescription>
              {w(
                "仅发布本次选定的已核验设备，并固定实际工程版本。",
                "Publish only the selected verified devices and pin the actual engineering revision.",
              )}
            </DialogDescription>
          </DialogHeader>
          <ul className="max-h-44 space-y-1 overflow-auto text-sm">
            {chosen.map((item) => (
              <li key={item.target_id}>{item.display_name}</li>
            ))}
          </ul>
          <ErrorNotice error={publish.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={publish.isPending}
              onClick={() => setReview(false)}
            >
              {w("取消", "Cancel")}
            </Button>
            <Button
              disabled={!batchID || !chosen.length || publish.isPending}
              onClick={() =>
                publish.mutate({
                  batch: batchID!,
                  ids: chosen.map((item) => item.target_id),
                  key: publishKey,
                })
              }
            >
              {w("发布交付", "Publish handover")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </main>
  );
}
