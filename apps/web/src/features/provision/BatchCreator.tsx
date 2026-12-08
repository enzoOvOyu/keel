import { useDeferredValue, useEffect, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { ArrowUpRight } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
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
import { Link } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import { executeHeaders, short } from "./ExecutionShared";
import type { Manifest, S, Scope, Words } from "./ExecutionShared";
import { hasImageDigest, isBootMAC, normalizeBootMAC } from "./PxeBoot";
import {
  PlanTargetKind,
  TargetFilters,
  type InstallationKind,
  supportsNetworkBoot,
} from "./TargetKind";

import {
  PxeManagementInputs,
  pxeManagementPayload,
  type ManagementInputs,
} from "./PxeManagementInputs";

const batchLimit = 200;
export function BatchTargets({
  w,
  scope,
  cacheKey,
  releaseID,
  revision,
  manifest,
  bootService,
  preparationHref,
  complete,
  initialSelection,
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
  initialSelection?: string[];
}) {
  const cache = useQueryClient();
  const [management, setManagement] = useState<ManagementInputs>({
    managed: true,
    credential: "",
    username: "keel",
    usePool: false,
    domain: "",
    prefix: "",
    start: "",
  });
  const [ids, setIDs] = useState<string[]>(initialSelection ?? []);
  const [macs, setMacs] = useState<Record<string, string>>({});
  const [kind, setKind] = useState<InstallationKind | "">("");
  const selectedRecords = useRef(
    new Map<string, S["ProvisionPreflightTarget"]>(),
  );
  const [search, setSearch] = useState("");
  const term = useDeferredValue(search.trim());
  const request = useRef<{ hash: string; key: string } | null>(null);
  const preflightKey = [
    ...cacheKey,
    "preflight",
    releaseID,
    revision,
    initialSelection?.length ? batchLimit : 50,
    term,
    kind,
  ];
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
              limit: initialSelection?.length ? batchLimit : 50,
              target_search: term || undefined,
              target_kind: kind || undefined,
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

  const chosen = new Set(ids);
  const toRow = (target: S["ProvisionPreflightTarget"]) => {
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
  };
  const visible = records.map(toRow);
  const loaded = new Map(records.map((t) => [t.asset_id, t]));
  const selected = ids.flatMap((id) => {
    const t = loaded.get(id) ?? selectedRecords.current.get(id);
    return t ? [toRow(t)] : [];
  });
  useEffect(() => {
    for (const page of targets.data?.pages ?? []) {
      for (const target of page.items)
        if (ids.includes(target.asset_id))
          selectedRecords.current.set(target.asset_id, target);
    }
  }, [ids, targets.data]);
  function choose(next: string[]) {
    for (const id of next) {
      const t = loaded.get(id);
      if (t) selectedRecords.current.set(id, t);
    }
    setIDs(next);
  }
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
    ((!management.managed && !management.credential) ||
      (management.credential &&
        (!management.managed || management.username.trim() !== "root") &&
        /^[a-z_][a-z0-9_-]{0,30}$/.test(management.username.trim()) &&
        (!management.usePool || (management.prefix && management.domain)))) &&
    canCreate &&
    selected.length === ids.length &&
    ids.length > 0 &&
    !activeSelected &&
    !duplicateMAC &&
    !invalidMAC;

  const save = useMutation({
    mutationFn: async (queueBoot: boolean) => {
      const bootTargets = (
        queueBoot ? selected.filter((row) => row.ready) : selectedMACs
      )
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
        ...pxeManagementPayload(management),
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

    onSuccess: () => {
      void cache.invalidateQueries({ queryKey: [...cacheKey, "batches"] });
    },
    onSettled: () => {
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
      choose(ids.filter((id) => !visibleIDs.has(id)));
    } else if (!limitExceeded) {
      choose(Array.from(new Set([...ids, ...selectableIDs])));
    }
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (canSave && !save.isPending)
          save.mutate(false, {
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
          <TargetFilters
            search={search}
            kind={kind}
            onSearch={setSearch}
            onKind={setKind}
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
                  choose(Array.from(new Set([...ids, ...readyIDs])))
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
                    {term || kind
                      ? w(
                          "当前筛选没有匹配设备。",
                          "No targets match these filters.",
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
                          choose(
                            value === true
                              ? [...ids, target.asset_id]
                              : ids.filter((id) => id !== target.asset_id),
                          )
                        }
                      />
                    </TableCell>
                    <TableCell className="whitespace-normal break-words py-3 align-top">
                      <p className="mb-1 font-medium">{target.display_name}</p>
                      <PlanTargetKind target={target} />
                      {target.model_name && (
                        <span className="text-xs text-muted-foreground">
                          {target.model_name}
                        </span>
                      )}
                      {target.asset_type === "compute_tray" &&
                        target.parent_asset_id && (
                          <Button
                            type="button"
                            variant="link"
                            size="sm"
                            onClick={() => setSearch(target.parent_asset_id!)}
                          >
                            {w("同柜托盘", "Sibling trays")}
                          </Button>
                        )}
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
                        {[
                          target.profile_name || target.boot_method,
                          target.architecture,
                        ]
                          .filter(Boolean)
                          .join(" · ")}{" "}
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
      <PxeManagementInputs
        value={management}
        update={(v) => setManagement((old) => ({ ...old, ...v }))}
        project={scope.project}
        w={w}
      />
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
          {limitExceeded && !allVisible && (
            <p className="text-xs text-muted-foreground">
              {w(
                "当前结果全选会超过批次上限，请单独勾选。",
                "Selecting every result would exceed the batch limit. Select devices individually.",
              )}
            </p>
          )}
        </div>
        <div className="flex gap-2">
          <Button
            variant="outline"
            type="submit"
            disabled={save.isPending || !canSave}
          >
            {w("保存批次", "Save batch")}
          </Button>
          <Button
            type="button"
            disabled={
              save.isPending || !canSave || !bootConfigured || !readySelected
            }
            onClick={() =>
              save.mutate(true, {
                onSuccess: (batch) => complete(batch.batch_id),
              })
            }
          >
            {w("创建并准备引导", "Create and prepare boot")} · {readySelected}
          </Button>
        </div>
      </div>
    </form>
  );
}
