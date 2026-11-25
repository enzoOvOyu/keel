import { useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { ArrowUpRight } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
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
import { Link } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import { executeHeaders, short } from "./ExecutionShared";
import type { Manifest, S, Scope, Words } from "./ExecutionShared";
import { hasImageDigest, isBootMAC, normalizeBootMAC } from "./PxeBoot";
import { PlanTargetKind, supportsNetworkBoot } from "./TargetKind";

type Release = Extract<
  S["KickoffRelease"],
  { release_type: "provision_input" }
>;
const batchLimit = 200;

export function BatchCreator({
  w,
  scope,
  cacheKey,
  close,
  complete,
  releaseID,
  preparationHref,
}: {
  w: Words;
  scope: Scope;
  cacheKey: unknown[];
  close: () => void;
  complete: (id: string) => void;
  releaseID?: string;
  preparationHref: string;
}) {
  const [choice, setChoice] = useState(releaseID);
  const releases = useInfiniteQuery({
    queryKey: [...cacheKey, "releases"],
    enabled: scope.permissions.includes("kickoff.scenario.read"),
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/releases", {
          signal,
          params: {
            path: { scenarioKey: "provisioning" },
            query: {
              project_id: scope.project,
              deployment_id: scope.deployment,
              limit: 25,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const available = (
    releases.data?.pages.flatMap((page) => page.items) ?? []
  ).filter((item): item is Release => item.release_type === "provision_input");
  const selectedID = choice ?? available[0]?.release_id;
  const workspace = useQuery({
    queryKey: [...cacheKey, "workspace", selectedID],
    queryFn: ({ signal }) =>
      api
        .GET("/provision/workspace", {
          signal,
          params: { query: { release_id: selectedID } },
        })
        .then(unwrap),
  });
  const manifest = selectedID
    ? workspace.data?.selected_manifest
    : workspace.data?.latest_manifest;
  const selectedRelease = available.find(
    (item) => item.release_id === selectedID,
  );
  const loadedRelease = useQuery({
    queryKey: [...cacheKey, "release", selectedID],
    enabled:
      !!selectedID &&
      !manifest &&
      !selectedRelease &&
      releases.isEnabled &&
      !workspace.isPending,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/releases/{releaseId}", {
          signal,
          params: { path: { releaseId: selectedID! } },
        }),
      ),
  });
  const fallback =
    loadedRelease.data?.release_type === "provision_input" &&
    loadedRelease.data.project_id === scope.project &&
    (loadedRelease.data.deployment_id ?? undefined) === scope.deployment
      ? loadedRelease.data
      : undefined;
  const source = selectedRelease ?? fallback;
  const revision = manifest?.cmdb_revision_id ?? source?.cmdb_revision_id;
  const effectiveID = manifest?.release_id ?? source?.release_id;
  const [busy, setBusy] = useState(false);
  const choices =
    fallback && !selectedRelease ? [...available, fallback] : available;
  return (
    <section
      className="rounded-xl border bg-card"
      aria-labelledby="create-install-batch"
    >
      <header className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
        <h2 id="create-install-batch" className="font-semibold">
          {w("创建装机批次", "Create installation batch")}
        </h2>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={busy}
          onClick={close}
        >
          {w("返回批次", "Back to batches")}
        </Button>
      </header>
      <div className="space-y-4 p-4">
        {!!choices.length && (
          <div className="space-y-1.5">
            <Label htmlFor="batch-input-release">
              {w("装机输入发布", "Installation release")}
            </Label>
            <div className="flex flex-wrap items-center gap-2">
              <Select
                value={selectedID ?? ""}
                onValueChange={setChoice}
                disabled={busy}
              >
                <SelectTrigger id="batch-input-release" className="min-w-52">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {choices.map((item) => (
                    <SelectItem key={item.release_id} value={item.release_id}>
                      <DateValue value={item.created_at} /> ·{" "}
                      {short(item.release_id)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {releases.hasNextPage && (
                <Button
                  variant="outline"
                  size="sm"
                  disabled={releases.isFetchingNextPage}
                  onClick={() => void releases.fetchNextPage()}
                >
                  {w("查看更多发布", "Load more releases")}
                </Button>
              )}
            </div>
          </div>
        )}
        <ErrorNotice
          error={workspace.error || releases.error || loadedRelease.error}
          retry={() => {
            if (workspace.error) void workspace.refetch();
            if (releases.error) void releases.refetch();
            if (loadedRelease.error) void loadedRelease.refetch();
          }}
        />
        {workspace.isPending ||
        (releases.isEnabled && releases.isPending) ||
        (loadedRelease.isEnabled && loadedRelease.isPending) ? (
          <Skeleton className="h-40" />
        ) : effectiveID && revision ? (
          <BatchTargets
            key={effectiveID}
            w={w}
            scope={scope}
            cacheKey={cacheKey}
            releaseID={effectiveID}
            revision={revision}
            manifest={manifest}
            bootService={workspace.data?.boot_service}
            preparationHref={preparationHref}
            complete={complete}
            onBusyChange={setBusy}
          />
        ) : (
          <div className="rounded-lg border p-4">
            <p className="text-sm text-muted-foreground">
              {w(
                "暂无可用装机输入。请在开局发布设备清单和装机配置。",
                "No installation input is available. Publish the device list and installation profiles in Kickoff.",
              )}
            </p>
            <Button variant="link" className="mt-2 px-0" asChild>
              <Link to={preparationHref}>
                {w("查看装机准备", "Review installation preparation")}{" "}
                <ArrowUpRight />
              </Link>
            </Button>
          </div>
        )}
      </div>
    </section>
  );
}

function BatchTargets({
  w,
  scope,
  cacheKey,
  releaseID,
  revision,
  manifest,
  bootService,
  preparationHref,
  complete,
  onBusyChange,
}: {
  w: Words;
  scope: Scope;
  cacheKey: unknown[];
  releaseID: string;
  revision: string;
  manifest?: Manifest | null;
  bootService?: S["ProvisionBootService"];
  preparationHref: string;
  complete: (id: string) => void;
  onBusyChange: (busy: boolean) => void;
}) {
  const cache = useQueryClient();
  const [ids, setIDs] = useState<string[]>([]);
  const [macs, setMacs] = useState<Record<string, string>>({});
  const [prepareBoot, setPrepareBoot] = useState(true);
  const [search, setSearch] = useState("");
  const request = useRef<{ hash: string; key: string } | null>(null);
  const preflightKey = [...cacheKey, "preflight", releaseID, revision];
  const targets = useInfiniteQuery({
    queryKey: preflightKey,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/provision/preflight", {
          signal,
          params: {
            query: {
              release_id: releaseID,
              cmdb_revision_id: revision,
              limit: 50,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const records = targets.data?.pages.flatMap((page) => page.items) ?? [];
  const bootConfigured = bootService?.configured === true;
  const canFreeze = scope.permissions.includes("provision.plan.write");
  const canApprove = scope.permissions.includes("provision.approve");
  const canCreate =
    !!manifest?.confirmed_at || ((!!manifest || canFreeze) && canApprove);
  const approvalLink = new URL(preparationHref, window.location.origin);
  approvalLink.searchParams.set("release_id", releaseID);
  const query = search.trim().toLocaleLowerCase();
  const chosen = new Set(ids);
  const rows = records.map((target) => {
    const enteredMac = macs[target.asset_id] ?? target.boot_mac ?? "";
    const mac = normalizeBootMAC(enteredMac);
    const active = !!target.active_install_batch_id;
    const networkBoot = supportsNetworkBoot(target.boot_method);
    const validMAC = isBootMAC(mac);
    const disk = target.target_disk?.trim();
    const validImage = hasImageDigest(target.image_digest);
    return {
      target,
      enteredMac,
      mac,
      active,
      networkBoot,
      validMAC,
      disk,
      validImage,
      ready: !active && networkBoot && !!disk && validImage && validMAC,
      selected: chosen.has(target.asset_id),
    };
  });
  const visible = rows.filter(
    ({ target }) =>
      !query ||
      `${target.display_name} ${target.serial_number ?? ""}`
        .toLocaleLowerCase()
        .includes(query),
  );
  const selected = rows.filter((row) => row.selected);
  const selectedMACs = selected.filter(
    (row) => row.networkBoot && row.validMAC,
  );
  const duplicateMAC =
    new Set(selectedMACs.map((row) => row.mac)).size !== selectedMACs.length;
  const invalidMAC = selected.some(
    (row) => row.networkBoot && !!row.mac && !row.validMAC,
  );
  const activeSelected = selected.some((row) => row.active);
  const readySelected = selected.filter((row) => row.ready).length;
  const missingMAC = selected.filter(
    (row) => row.networkBoot && !row.validMAC,
  ).length;
  const missingProfile = selected.filter(
    (row) => row.networkBoot && (!row.disk || !row.validImage),
  ).length;
  const queueBoot = bootConfigured && prepareBoot && readySelected > 0;
  const selectable = visible.filter((row) => !row.active);
  const selectableIDs = selectable.map(({ target }) => target.asset_id);
  const readyIDs = selectable
    .filter((row) => row.ready)
    .map(({ target }) => target.asset_id);
  const allVisible =
    selectable.length > 0 && selectable.every((row) => row.selected);
  const combinedCount = (next: string[]) => new Set([...ids, ...next]).size;
  const limitExceeded = combinedCount(selectableIDs) > batchLimit;
  const canSave =
    canCreate &&
    ids.length > 0 &&
    !activeSelected &&
    !duplicateMAC &&
    !invalidMAC;

  const save = useMutation({
    mutationFn: async () => {
      const bootTargets = selectedMACs
        .map(({ target, mac }) => ({
          asset_id: target.asset_id,
          boot_mac: mac,
        }))
        .sort((a, b) => a.asset_id.localeCompare(b.asset_id));
      const body = {
        ...(manifest?.confirmed_at
          ? { manifest_id: manifest.manifest_id }
          : { release_id: releaseID, cmdb_revision_id: revision }),
        asset_ids: [...ids].sort(),
        boot_targets: bootTargets,
        prepare_boot: queueBoot,
      };
      const hash = JSON.stringify(body);
      if (request.current?.hash !== hash)
        request.current = { hash, key: newPlanningID() };
      return unwrap(
        await api.POST("/provision/batches", {
          params: { header: executeHeaders(request.current.key) },
          body,
        }),
      );
    },
    onMutate: () => onBusyChange(true),
    onSettled: () => {
      onBusyChange(false);
      void cache.invalidateQueries({ queryKey: [...cacheKey, "workspace"] });
      void cache.invalidateQueries({ queryKey: preflightKey });
    },
  });

  if (!canCreate)
    return (
      <div className="space-y-3 rounded-lg border bg-muted/30 p-4">
        <p className="text-sm">
          {manifest || canFreeze
            ? w(
                "清单需要由有审批权限的人员确认。",
                "An approver needs to confirm this manifest.",
              )
            : w(
                "请由有编制权限的人员固定装机清单。",
                "A planner needs to freeze this installation manifest.",
              )}
        </p>
        <Button variant="outline" asChild>
          <Link to={approvalLink.pathname + approvalLink.search}>
            {w("查看装机清单", "Review manifest")}
            <ArrowUpRight />
          </Link>
        </Button>
      </div>
    );

  function toggleVisible() {
    if (allVisible) {
      const visibleIDs = new Set(selectableIDs);
      setIDs((old) => old.filter((id) => !visibleIDs.has(id)));
    } else if (!limitExceeded) {
      setIDs((old) => Array.from(new Set([...old, ...selectableIDs])));
    }
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (canSave && !save.isPending)
          save.mutate(undefined, {
            onSuccess: (batch) => complete(batch.batch_id),
          });
      }}
    >
      {!bootConfigured && (
        <div
          className="rounded-lg border bg-muted/30 px-3 py-2 text-sm"
          role="status"
        >
          <p className="font-medium">
            {bootService
              ? w("引导服务尚未配置", "Boot service is not configured")
              : w("引导服务状态待确认", "Boot service status is unknown")}
          </p>
          <p className="mt-1 text-muted-foreground">
            {w(
              "可先保存批次及启动 MAC。部署人员需配置可达的 HTTP 引导地址、工件目录和缓存。",
              "Save the batch and boot MACs now. The site operator needs to configure the reachable HTTP boot origin, artifact root and cache.",
            )}
          </p>
          {bootService?.message && (
            <p className="text-xs text-muted-foreground">
              {bootService.message}
            </p>
          )}
        </div>
      )}
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h3 className="text-sm font-semibold">
            {w("设备与启动参数", "Devices and boot inputs")}
          </h3>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Input
            className="w-44"
            aria-label={w("搜索已加载的设备", "Search loaded devices")}
            placeholder={w("搜索设备或序列号", "Search device or serial")}
            value={search}
            onChange={(event) => setSearch(event.target.value)}
          />
          {readyIDs.length > 0 &&
            combinedCount(readyIDs) <= batchLimit &&
            readyIDs.some((id) => !chosen.has(id)) && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={save.isPending}
                onClick={() =>
                  setIDs((old) => Array.from(new Set([...old, ...readyIDs])))
                }
              >
                {w("选择已有引导参数的设备", "Select devices with boot inputs")}
              </Button>
            )}
        </div>
      </div>
      <ErrorNotice error={targets.error} retry={() => targets.refetch()} />
      {targets.isPending ? (
        <Skeleton className="h-28" />
      ) : (
        <div className="max-h-[48vh] overflow-auto rounded-lg border">
          <Table className="table-fixed">
            <TableHeader className="sticky top-0 z-10 bg-card">
              <TableRow>
                <TableHead className="w-10">
                  <Checkbox
                    aria-label={w(
                      "选择当前结果中的可用设备",
                      "Select available devices in these results",
                    )}
                    checked={
                      allVisible ||
                      (selectable.some((row) => row.selected)
                        ? "indeterminate"
                        : false)
                    }
                    disabled={
                      save.isPending ||
                      !selectable.length ||
                      (!allVisible && limitExceeded)
                    }
                    onCheckedChange={toggleVisible}
                  />
                </TableHead>
                <TableHead className="w-[27%] whitespace-normal">
                  {w("设备", "Device")}
                </TableHead>
                <TableHead className="w-[34%] whitespace-normal">
                  {w("装机配置与目标盘", "Install profile and target disk")}
                </TableHead>
                <TableHead className="whitespace-normal">
                  {w("启动网卡 MAC", "Boot NIC MAC")}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {!visible.length && (
                <TableRow>
                  <TableCell
                    colSpan={4}
                    className="py-8 text-center text-muted-foreground"
                  >
                    {query
                      ? w(
                          "已加载的设备中没有匹配项。",
                          "No matching loaded devices.",
                        )
                      : w(
                          "当前发布没有装机目标。",
                          "This release has no installation targets.",
                        )}
                  </TableCell>
                </TableRow>
              )}
              {visible.map(
                ({
                  target,
                  enteredMac,
                  mac,
                  active,
                  networkBoot,
                  validMAC,
                  disk,
                  validImage,
                  selected: checked,
                }) => (
                  <TableRow
                    key={target.asset_id}
                    data-state={checked ? "selected" : undefined}
                  >
                    <TableCell className="align-top py-3">
                      <Checkbox
                        aria-label={target.display_name}
                        checked={checked}
                        disabled={
                          save.isPending ||
                          (!checked && (active || ids.length >= batchLimit))
                        }
                        onCheckedChange={(value) =>
                          setIDs((previous) =>
                            value === true
                              ? [...previous, target.asset_id]
                              : previous.filter((id) => id !== target.asset_id),
                          )
                        }
                      />
                    </TableCell>
                    <TableCell className="whitespace-normal break-words py-3 align-top">
                      <p className="mb-1 font-medium">{target.display_name}</p>
                      <PlanTargetKind target={target} />
                      {target.active_install_batch_id && (
                        <Link
                          className="mt-1 inline-flex items-center gap-1 text-xs text-primary underline-offset-4 hover:underline"
                          to={`/provision/pxe?batch_id=${target.active_install_batch_id}`}
                        >
                          {w("已有进行中批次", "In an active batch")}
                          <ArrowUpRight className="size-3" />
                        </Link>
                      )}
                    </TableCell>
                    <TableCell className="whitespace-normal break-words py-3 align-top">
                      <p>
                        {target.profile_name || target.boot_method}{" "}
                        {validImage && (
                          <span
                            className="text-xs text-muted-foreground"
                            title={target.image_digest}
                          >
                            · {w("镜像", "Image")} {short(target.image_digest)}
                          </span>
                        )}
                      </p>
                      {disk && (
                        <code className="text-xs text-muted-foreground">
                          {disk}
                        </code>
                      )}
                      {networkBoot && (!disk || !validImage) && (
                        <div className="mt-1 flex flex-wrap items-center gap-1 text-xs text-muted-foreground">
                          <Badge variant="outline">
                            {w("配置有缺项", "Incomplete profile")}
                          </Badge>
                          {!disk && (
                            <span>{w("缺目标盘", "Missing disk")}</span>
                          )}
                          {!validImage && (
                            <span>
                              {w(
                                "缺有效镜像摘要",
                                "Missing valid image digest",
                              )}
                            </span>
                          )}
                        </div>
                      )}
                    </TableCell>
                    <TableCell className="whitespace-normal py-3 align-top">
                      {!networkBoot ? (
                        <span className="text-muted-foreground">
                          {w(
                            "此配置不使用 PXE 引导",
                            "PXE is not used for this profile",
                          )}
                        </span>
                      ) : active ? (
                        <code>{mac || "—"}</code>
                      ) : (
                        <>
                          <Input
                            aria-label={w(
                              `${target.display_name} 的启动 MAC`,
                              `Boot MAC for ${target.display_name}`,
                            )}
                            className="min-w-0 font-mono"
                            value={enteredMac}
                            maxLength={17}
                            aria-invalid={!!mac && !validMAC}
                            onChange={(event) =>
                              setMacs((old) => ({
                                ...old,
                                [target.asset_id]: event.target.value,
                              }))
                            }
                            placeholder="00:11:22:33:44:55"
                            disabled={save.isPending || !checked}
                          />
                          {checked && mac && !validMAC && (
                            <p className="mt-1 text-xs text-destructive">
                              {w("MAC 格式无效", "Invalid MAC format")}
                            </p>
                          )}
                        </>
                      )}
                    </TableCell>
                  </TableRow>
                ),
              )}
            </TableBody>
          </Table>
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
        <span>
          {w(
            `已加载 ${records.length} / ${targets.data?.pages[0]?.target_count ?? records.length} 台 · 每批最多 ${batchLimit} 台`,
            `${records.length} of ${targets.data?.pages[0]?.target_count ?? records.length} loaded · ${batchLimit} per batch`,
          )}
        </span>
        {targets.hasNextPage && (
          <Button
            variant="outline"
            size="sm"
            type="button"
            disabled={targets.isFetchingNextPage || save.isPending}
            onClick={() => void targets.fetchNextPage()}
          >
            {targets.isFetchingNextPage
              ? w("加载中…", "Loading…")
              : w("加载更多设备", "Load more devices")}
          </Button>
        )}
      </div>
      {activeSelected && (
        <p className="text-sm text-destructive" role="alert">
          {w(
            "部分已选设备进入了其他批次，请取消勾选后重试。",
            "Some selected devices are now part of another batch. Uncheck them to continue.",
          )}
        </p>
      )}
      {duplicateMAC && (
        <p className="text-sm text-destructive" role="alert">
          {w(
            "选中的装机设备之间有重复的启动 MAC。",
            "Selected devices share a boot MAC address.",
          )}
        </p>
      )}
      <ErrorNotice error={save.error} />
      <div className="sticky bottom-0 z-20 flex flex-wrap items-center justify-between gap-3 border-t bg-card py-3">
        <div className="space-y-1 text-sm">
          <p className="font-medium" aria-live="polite">
            {w(
              `已选 ${ids.length} 台 · ${readySelected} 台具备引导参数`,
              `${ids.length} selected · ${readySelected} with boot inputs`,
            )}
          </p>
          {(missingMAC > 0 || missingProfile > 0) && (
            <p className="text-xs text-muted-foreground">
              {[
                missingMAC &&
                  w(
                    `${missingMAC} 台需补启动 MAC`,
                    `${missingMAC} need a boot MAC`,
                  ),
                missingProfile &&
                  w(
                    `${missingProfile} 台需补镜像或目标盘`,
                    `${missingProfile} need an image or disk`,
                  ),
              ]
                .filter(Boolean)
                .join(" · ")}
            </p>
          )}
          {readySelected > 0 && bootConfigured && (
            <label className="flex items-center gap-2 text-xs text-muted-foreground">
              <Checkbox
                checked={prepareBoot}
                disabled={save.isPending}
                onCheckedChange={(checked) => setPrepareBoot(checked === true)}
              />
              {w(
                "创建后准备具备参数的设备",
                "Prepare configured targets after creation",
              )}
            </label>
          )}
          {limitExceeded && !allVisible && (
            <p className="text-xs text-muted-foreground">
              {w(
                "当前结果全选会超过批次上限，请单独勾选。",
                "Selecting every result would exceed the batch limit. Select devices individually.",
              )}
            </p>
          )}
        </div>
        <Button type="submit" disabled={save.isPending || !canSave}>
          {save.isPending
            ? w("正在创建…", "Creating…")
            : queueBoot
              ? w("创建并准备引导", "Create and prepare boot")
              : w("创建装机批次", "Create installation batch")}
        </Button>
      </div>
    </form>
  );
}
