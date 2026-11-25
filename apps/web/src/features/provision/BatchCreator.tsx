import { useMemo, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { ArrowUpRight } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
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
import { BmcState, prepareBmcBatch } from "./BatchBmcPreparation";
import { executeHeaders, short } from "./ExecutionShared";
import type { Manifest, S, Scope, Words } from "./ExecutionShared";
import { isBootMAC } from "./PxeBoot";
import { PlanTargetKind, supportsNetworkBoot } from "./TargetKind";

type Release = Extract<
  S["KickoffRelease"],
  { release_type: "provision_input" }
>;
export type PxeSetupReceipt = {
  bmcPending: number;
};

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
  complete: (id: string, receipt?: PxeSetupReceipt) => void;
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
      <header className="border-b px-4 py-3">
        <h2 id="create-install-batch" className="font-semibold">
          {w("创建装机批次", "Create installation batch")}
        </h2>
        <p className="mt-1 text-sm text-muted-foreground">
          {w(
            "确认工程版本和设备范围，可同时准备已就绪设备的引导许可。",
            "Review the engineering revision and targets, and prepare boot authorization for ready devices.",
          )}
        </p>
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
            preparationHref={preparationHref}
            close={close}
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
  preparationHref,
  close,
  complete,
  onBusyChange,
}: {
  w: Words;
  scope: Scope;
  cacheKey: unknown[];
  releaseID: string;
  revision: string;
  manifest?: Manifest | null;
  preparationHref: string;
  close: () => void;
  complete: (id: string, receipt?: PxeSetupReceipt) => void;
  onBusyChange: (busy: boolean) => void;
}) {
  const cache = useQueryClient();
  const [ids, setIDs] = useState<string[]>([]);
  const [macs, setMacs] = useState<Record<string, string>>({});
  const [prepareBoot, setPrepareBoot] = useState(true);
  const [verifyBmc, setVerifyBmc] = useState(false);
  const [bmcUser, setBmcUser] = useState("");
  const [bmcPassword, setBmcPassword] = useState("");
  const [bmcOverrides, setBmcOverrides] = useState<
    Record<string, { endpoint?: string; expected_serial?: string }>
  >({});
  const request = useRef<{ hash: string; key: string } | null>(null);
  const targets = useInfiniteQuery({
    queryKey: [...cacheKey, "preflight", releaseID, revision],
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
  const chosen = useMemo(() => new Set(ids), [ids]);
  const canFreeze = scope.permissions.includes("provision.plan.write");
  const canConfirm = scope.permissions.includes("provision.approve");
  const canManageBmc = scope.permissions.includes("provision.oob.manage");
  const canSubmit =
    (!!manifest || canFreeze) && (!!manifest?.confirmed_at || canConfirm);
  const needsApproval = !manifest?.confirmed_at && !canConfirm;
  const needsBmc = (target: S["ProvisionPreflightTarget"]) =>
    canManageBmc &&
    chosen.has(target.asset_id) &&
    target.production_network_boot &&
    target.bmc?.state !== "ready";
  const bmcTargets = records.filter(needsBmc);
  const runBmc = verifyBmc && bmcTargets.length > 0;
  const bootTargets = records.flatMap((target) => {
    const mac = (macs[target.asset_id] ?? target.boot_mac ?? "").trim();
    return chosen.has(target.asset_id) &&
      supportsNetworkBoot(target.boot_method) &&
      isBootMAC(mac)
      ? [{ asset_id: target.asset_id, boot_mac: mac }]
      : [];
  });
  const invalidMac = records.some((target) => {
    const mac = (macs[target.asset_id] ?? target.boot_mac ?? "").trim();
    return chosen.has(target.asset_id) && !!mac && !isBootMAC(mac);
  });
  const canSave = canSubmit
    ? ids.length > 0 &&
      !invalidMac &&
      (!runBmc || !!bmcUser.trim() === !!bmcPassword)
    : !manifest && canFreeze;
  const invalidate = () =>
    cache.invalidateQueries({ queryKey: [...cacheKey, "workspace"] });
  const save = useMutation({
    mutationFn: async () => {
      let pinned = manifest;
      if (!pinned) {
        pinned = unwrap(
          await api.POST("/provision/manifests", {
            params: {
              header: executeHeaders("provision-manifest:" + releaseID),
            },
            body: { release_id: releaseID, cmdb_revision_id: revision },
          }),
        );
      }
      if (needsApproval) return undefined;
      if (!pinned.confirmed_at) {
        pinned = unwrap(
          await api.POST("/provision/manifests/{manifest_id}/confirm", {
            params: {
              path: { manifest_id: pinned.manifest_id },
              header: csrfHeaders(),
            },
          }),
        );
      }
      const boot = prepareBoot && bootTargets.length ? bootTargets : undefined;
      const body = {
        manifest_id: pinned.manifest_id,
        asset_ids: ids,
        boot_targets: boot,
      };
      const hash = JSON.stringify(body);
      if (request.current?.hash !== hash)
        request.current = { hash, key: newPlanningID() };
      const batch = unwrap(
        await api.POST("/provision/batches", {
          params: { header: executeHeaders(request.current!.key) },
          body,
        }),
      );
      if (!runBmc) return { batch };
      const receipt: PxeSetupReceipt = { bmcPending: bmcTargets.length };
      try {
        await prepareBmcBatch(
          batch.batch_id,
          {
            targets: bmcTargets.map(({ asset_id }) => ({
              asset_id,
              endpoint: bmcOverrides[asset_id]?.endpoint?.trim() || undefined,
              expected_serial:
                bmcOverrides[asset_id]?.expected_serial?.trim() || undefined,
            })),
            credential:
              bmcUser.trim() && bmcPassword
                ? { username: bmcUser.trim(), password: bmcPassword }
                : undefined,
          },
          (items) => {
            receipt.bmcPending -= items.filter(
              (item) => item.state === "ready",
            ).length;
          },
        );
      } catch {
        // 批次已经创建。未核验目标保留在同一批次中继续处理。
      }
      return { batch, receipt };
    },
    onMutate: () => onBusyChange(true),
    onSettled: () => {
      onBusyChange(false);
      setBmcPassword("");
      void invalidate();
    },
    onSuccess: (result) => {
      if (result) complete(result.batch.batch_id, result.receipt);
    },
  });
  const allVisible =
    !!records.length && records.every((target) => chosen.has(target.asset_id));
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        if (canSave && !save.isPending) save.mutate();
      }}
      className="space-y-4"
    >
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 rounded-md border bg-muted/40 px-3 py-2 text-sm">
        <span>
          {w("规划版本", "Planning revision")} <code>{short(revision)}</code>
        </span>
        <span>
          {w("发布", "Release")} <code>{short(releaseID)}</code>
        </span>
        <strong className="ml-auto tabular-nums">
          {w(`已选 ${ids.length} 台`, `${ids.length} selected`)}
        </strong>
      </div>
      {needsApproval && manifest && (
        <p className="text-sm text-muted-foreground">
          {w(
            "清单已冻结，等待具备审批权限的人员确认。",
            "The manifest is frozen and awaiting approval.",
          )}
        </p>
      )}
      {!manifest && !canFreeze && (
        <p className="text-sm text-muted-foreground">
          {w(
            "需要具备计划编制权限的人员冻结此发布。",
            "A planner must freeze this release.",
          )}
        </p>
      )}
      {bmcTargets.length > 0 && canSubmit && (
        <fieldset
          className="grid gap-2 rounded-md border p-3"
          disabled={save.isPending}
        >
          <label className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={verifyBmc}
              onCheckedChange={(checked) => setVerifyBmc(checked === true)}
            />
            {w(
              `同时核验 ${bmcTargets.length} 台生产网络目标的带外连接`,
              `Also verify BMC access for ${bmcTargets.length} production-network targets`,
            )}
          </label>
          {verifyBmc && (
            <div className="grid gap-2 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label htmlFor="batch-bmc-user">
                  {w("共用 BMC 账户", "Shared BMC account")}
                </Label>
                <Input
                  id="batch-bmc-user"
                  autoComplete="off"
                  value={bmcUser}
                  onChange={(event) => setBmcUser(event.target.value)}
                  maxLength={200}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="batch-bmc-password">
                  {w("共用 BMC 密码", "Shared BMC password")}
                </Label>
                <Input
                  id="batch-bmc-password"
                  type="password"
                  autoComplete="new-password"
                  value={bmcPassword}
                  onChange={(event) => setBmcPassword(event.target.value)}
                  maxLength={512}
                />
              </div>
              <p className="text-xs text-muted-foreground sm:col-span-2">
                {w(
                  "已有凭据可继续使用。仅为缺少证据的设备补充地址或序列号。",
                  "Existing credentials are reused. Enter addresses or serial numbers for devices that need them.",
                )}
              </p>
            </div>
          )}
        </fieldset>
      )}
      <ErrorNotice error={targets.error} retry={() => targets.refetch()} />
      {targets.isPending ? (
        <Skeleton className="h-28" />
      ) : (
        <div className="max-h-[42vh] overflow-auto rounded-lg border">
          <Table className="table-fixed">
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">
                  <Checkbox
                    aria-label={w("选择已加载设备", "Select loaded devices")}
                    checked={
                      allVisible ||
                      (records.some((item) => chosen.has(item.asset_id))
                        ? "indeterminate"
                        : false)
                    }
                    disabled={save.isPending || !records.length}
                    onCheckedChange={(checked) =>
                      setIDs(
                        checked === true
                          ? [
                              ...new Set([
                                ...ids,
                                ...records.map((item) => item.asset_id),
                              ]),
                            ].slice(0, 200)
                          : ids.filter(
                              (id) =>
                                !records.some((item) => item.asset_id === id),
                            ),
                      )
                    }
                  />
                </TableHead>
                <TableHead className="w-[34%] whitespace-normal">
                  {w("设备", "Device")}
                </TableHead>
                <TableHead className="w-[35%] whitespace-normal">
                  {w("引导条件", "Boot inputs")}
                </TableHead>
                <TableHead className="whitespace-normal">
                  {w("启动网卡 MAC", "Boot NIC MAC")}
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {records.map((target) => {
                const selected = chosen.has(target.asset_id);
                const mac = macs[target.asset_id] ?? target.boot_mac ?? "";
                return (
                  <TableRow key={target.asset_id}>
                    <TableCell>
                      <Checkbox
                        aria-label={target.display_name}
                        checked={selected}
                        disabled={
                          save.isPending || (ids.length >= 200 && !selected)
                        }
                        onCheckedChange={(checked) =>
                          setIDs((old) =>
                            checked === true
                              ? [...old, target.asset_id]
                              : old.filter((id) => id !== target.asset_id),
                          )
                        }
                      />
                    </TableCell>
                    <TableCell className="whitespace-normal break-words">
                      <div className="space-y-1">
                        <p className="font-medium">{target.display_name}</p>
                        <PlanTargetKind target={target} />
                      </div>
                    </TableCell>
                    <TableCell className="whitespace-normal break-words">
                      <div className="flex flex-wrap items-center gap-2">
                        {target.boot_method}
                        {target.production_network_boot && (
                          <BmcState
                            bmc={target.bmc}
                            required={target.requires_bmc}
                            w={w}
                          />
                        )}
                      </div>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {[target.profile_name, target.target_disk]
                          .filter(Boolean)
                          .join(" · ")}
                      </p>
                      <code
                        className="text-xs text-muted-foreground"
                        title={target.image_digest}
                      >
                        {w("镜像", "Image")} {short(target.image_digest)}
                      </code>
                      {runBmc &&
                        needsBmc(target) &&
                        (!target.bmc?.endpoint || !target.serial_number) && (
                          <details className="mt-2 text-xs text-muted-foreground">
                            <summary className="cursor-pointer">
                              {w("补充带外证据", "Provide BMC evidence")}
                            </summary>
                            <div className="mt-2 space-y-2">
                              {!target.bmc?.endpoint && (
                                <Input
                                  aria-label={w(
                                    `${target.display_name} 的带外地址`,
                                    `BMC endpoint for ${target.display_name}`,
                                  )}
                                  placeholder="https://…"
                                  inputMode="url"
                                  maxLength={512}
                                  disabled={save.isPending}
                                  value={
                                    bmcOverrides[target.asset_id]?.endpoint ??
                                    ""
                                  }
                                  onChange={(event) =>
                                    setBmcOverrides((previous) => ({
                                      ...previous,
                                      [target.asset_id]: {
                                        ...previous[target.asset_id],
                                        endpoint: event.target.value,
                                      },
                                    }))
                                  }
                                />
                              )}
                              {!target.serial_number && (
                                <Input
                                  aria-label={w(
                                    `${target.display_name} 的序列号`,
                                    `Serial for ${target.display_name}`,
                                  )}
                                  placeholder={w(
                                    "已核实序列号",
                                    "Verified serial",
                                  )}
                                  maxLength={200}
                                  disabled={save.isPending}
                                  value={
                                    bmcOverrides[target.asset_id]
                                      ?.expected_serial ?? ""
                                  }
                                  onChange={(event) =>
                                    setBmcOverrides((previous) => ({
                                      ...previous,
                                      [target.asset_id]: {
                                        ...previous[target.asset_id],
                                        expected_serial: event.target.value,
                                      },
                                    }))
                                  }
                                />
                              )}
                            </div>
                          </details>
                        )}
                    </TableCell>
                    <TableCell>
                      {selected && supportsNetworkBoot(target.boot_method) ? (
                        <Input
                          aria-label={w(
                            `${target.display_name} 的启动 MAC`,
                            `Boot MAC for ${target.display_name}`,
                          )}
                          className="min-w-0 font-mono"
                          value={mac}
                          maxLength={17}
                          aria-invalid={!!mac && !isBootMAC(mac)}
                          onChange={(event) =>
                            setMacs((old) => ({
                              ...old,
                              [target.asset_id]: event.target.value,
                            }))
                          }
                          placeholder={w(
                            "可在批次中补录",
                            "Can be entered later",
                          )}
                          disabled={save.isPending}
                        />
                      ) : (
                        <span className="text-muted-foreground">
                          {mac || "—"}
                        </span>
                      )}
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      )}
      {targets.hasNextPage && (
        <Button
          variant="outline"
          size="sm"
          type="button"
          disabled={targets.isFetchingNextPage || save.isPending}
          onClick={() => void targets.fetchNextPage()}
        >
          {w("加载更多设备", "Load more devices")}
        </Button>
      )}
      {bootTargets.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          <Checkbox
            id="batch-create-prepare-boot"
            checked={prepareBoot}
            disabled={save.isPending}
            onCheckedChange={(checked) => setPrepareBoot(checked === true)}
          />
          <Label htmlFor="batch-create-prepare-boot">
            {w(
              `同时准备 ${bootTargets.length} 台已就绪设备的引导`,
              `Also prepare boot for ${bootTargets.length} ready devices`,
            )}
          </Label>
        </div>
      )}
      {invalidMac && (
        <p className="text-sm text-destructive" role="alert">
          {w(
            "请修正选中设备格式无效的启动网卡 MAC。",
            "Correct the invalid boot NIC MAC addresses on selected devices.",
          )}
        </p>
      )}
      {prepareBoot && ids.length > bootTargets.length && (
        <p className="text-xs text-muted-foreground">
          {w(
            `${ids.length - bootTargets.length} 台设备的引导可在批次内继续准备。`,
            `Boot for ${ids.length - bootTargets.length} devices can be prepared inside the batch.`,
          )}
        </p>
      )}
      <ErrorNotice error={save.error} />
      <div className="sticky bottom-0 z-10 flex flex-wrap justify-end gap-2 border-t bg-card py-3">
        <Button
          type="button"
          variant="outline"
          disabled={save.isPending}
          onClick={close}
        >
          {w("关闭", "Close")}
        </Button>
        {!canSubmit && manifest && (
          <Button type="button" variant="outline" asChild>
            <Link to={preparationHref}>
              {w("查看装机清单", "Review manifest")}
            </Link>
          </Button>
        )}
        <Button type="submit" disabled={save.isPending || !canSave}>
          {save.isPending
            ? w("正在保存…", "Saving…")
            : !canSubmit
              ? w("冻结清单供审批", "Freeze manifest for approval")
              : prepareBoot && bootTargets.length
                ? w("创建批次并准备引导", "Create batch and prepare boot")
                : w("创建装机批次", "Create installation batch")}
        </Button>
      </div>
    </form>
  );
}
