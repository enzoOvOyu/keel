import { useState } from "react";
import type { ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowUpRight } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Link } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import {
  executeHeaders,
  hasRecordableBaseline,
  short,
  State,
} from "./ExecutionShared";
import type {
  Action,
  Batch,
  S,
  Scope,
  Surface,
  Target,
  Words,
} from "./ExecutionShared";
import { RelatedFlows } from "./ExecutionEvidence";
import { usePinnedProvisionTarget, useProvisionBaseline } from "./Execution";
import { InventoryEvidence } from "./InventoryEvidence";
import { PlanTargetKind, supportsNetworkBoot } from "./TargetKind";
function Fields({ children }: { children: ReactNode }) {
  return (
    <dl className="grid grid-cols-[minmax(7rem,auto)_1fr] gap-x-4 gap-y-2 rounded-lg border bg-card p-4 text-sm">
      {children}
    </dl>
  );
}
function Field({ name, children }: { name: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-muted-foreground">{name}</dt>
      <dd className="min-w-0 break-words font-medium">{children ?? "—"}</dd>
    </>
  );
}

export function TargetSheet({
  target,
  batch,
  surface,
  scope,
  cacheKey,
  w,
  close,
  refresh,
  initialAction,
  pinnedPlan,
}: {
  target: Target;
  batch: Batch;
  surface: Surface;
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
  close: () => void;
  refresh: () => void;
  initialAction?: Action;
  pinnedPlan?: S["ProvisionPreflightTarget"];
}) {
  const [mac, setMac] = useState(target.boot_mac ?? "");
  const [profile, setProfile] = useState("");
  const [username, setUsername] = useState("");
  const [port, setPort] = useState("22");
  const [reservation, setReservation] =
    useState<S["ProvisionBootReservation"]>();
  const baseline = target.baseline;
  const simulated =
    target.message?.startsWith("[SIMULATED / 模拟]") ||
    baseline?.message?.startsWith("[SIMULATED / 模拟]");
  const canExecute =
    scope.permissions.includes("provision.execute") && !simulated;
  const canApprove =
    scope.permissions.includes("provision.approve") && !simulated;
  const canRecord = canApprove && hasRecordableBaseline(baseline);
  const canReadFlows = scope.permissions.includes("autojobs.execution.read");
  const [action, setAction] = useState<Action | undefined>(() => {
    if (surface !== "os-gpu" || target.state !== "installed") return undefined;
    if (
      initialAction === "collect" &&
      canExecute &&
      baseline?.state !== "pending" &&
      baseline?.state !== "recorded"
    )
      return initialAction;
    if (
      initialAction === "reconcile" &&
      canExecute &&
      baseline?.state === "pending"
    )
      return initialAction;
    if (initialAction === "record" && canRecord) return initialAction;
  });
  const [requestKey, setRequestKey] = useState(newPlanningID);
  const options = useQuery({
    queryKey: [...cacheKey, "ssh-options"],
    enabled: action === "collect" && scope.permissions.includes("flows.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": scope.project } },
        })
        .then(unwrap),
  });
  const planned = usePinnedProvisionTarget(
    cacheKey,
    batch,
    pinnedPlan ? undefined : target.asset_id,
  );
  const baselineDetails = useProvisionBaseline(
    cacheKey,
    surface !== "pxe" && baseline?.collected_at
      ? baseline.baseline_id
      : undefined,
  );
  const targetPlan = pinnedPlan ?? planned.data;
  const requested = targetPlan?.baseline ?? {};
  const baselineKeys = Array.from(
    new Set([
      ...Object.keys(requested),
      ...Object.keys(baseline?.actual ?? {}),
      ...Object.keys(baseline?.differences ?? {}),
    ]),
  );
  const execute = useMutation({
    mutationFn: async (operation: Action) => {
      const path = { target_id: target.target_id };
      const header = executeHeaders(requestKey);
      if (operation === "arm") {
        const result = unwrap(
          await api.POST("/provision/targets/{target_id}/arm", {
            params: { path, header },
            body: { boot_mac: mac.trim() },
          }),
        );
        setReservation(result);
      } else if (operation === "cancel") {
        unwrap(
          await api.POST("/provision/targets/{target_id}/cancel", {
            params: { path, header: csrfHeaders() },
          }),
        );
        setReservation(undefined);
      } else if (operation === "collect") {
        unwrap(
          await api.POST("/provision/targets/{target_id}/baseline", {
            params: { path, header },
            body: {
              credential_ref: profile,
              username: username.trim(),
              port: Number(port),
            },
          }),
        );
      } else if (operation === "reconcile") {
        unwrap(
          await api.POST("/provision/baselines/{baseline_id}/reconcile", {
            params: {
              path: { baseline_id: baseline!.baseline_id },
              header: csrfHeaders(),
            },
          }),
        );
      } else {
        unwrap(
          await api.POST("/provision/baselines/{baseline_id}/record-facts", {
            params: {
              path: { baseline_id: baseline!.baseline_id },
              header: csrfHeaders(),
            },
          }),
        );
      }
    },
    onSuccess: () => {
      setAction(undefined);
      refresh();
    },
  });
  const start = (operation: Action) => {
    execute.reset();
    setRequestKey(newPlanningID());
    setAction(operation);
  };
  const labels: Record<Action, string> = {
    arm:
      target.state === "failed"
        ? w("重试引导", "Retry boot")
        : w("生成引导许可", "Authorize boot"),
    cancel: w("撤销目标引导", "Withdraw boot"),
    collect: w("发起只读采集", "Start read-only collection"),
    reconcile: w("核对采集结果", "Reconcile collection"),
    record: w("审核并记录观测", "Review and record observations"),
  };
  const descriptions: Record<Action, string> = {
    arm: w(
      "确认启动网卡 MAC 后生成限时引导许可；启动控制在现场进行。",
      "Confirm the boot NIC MAC to create an expiring authorization. Boot control takes place at the site.",
    ),
    cancel: w(
      "撤销尚未开始的装机许可。",
      "Withdraw authorization before installation begins.",
    ),
    collect: w(
      "通过项目的 Flows 执行配置读取本机实际版本及硬件信息。",
      "Use the project’s Flows execution profile to collect actual software and hardware information from this device.",
    ),
    reconcile: w(
      "读取现有任务结果并逐项比较目标基线。",
      "Read the existing task output and compare it against the target baseline.",
    ),
    record:
      baseline?.state === "mismatch"
        ? w(
            "提交本次实际观测给 CMDB。设备仍有配置差异，处理后重新核对才能交付。",
            "Submit the collected observations to CMDB. Resolve the baseline differences and check again before delivery.",
          )
        : w(
            "确认本次实际观测后交由 CMDB 处理，逐项裁决将显示在本设备内。",
            "Confirm these actual observations for CMDB processing. Per-item dispositions will appear here.",
          ),
  };
  const needsBoot = target.state === "prepared" || target.state === "failed";
  const canArm = needsBoot && supportsNetworkBoot(targetPlan?.boot_method);
  const canCancel = ["prepared", "armed"].includes(target.state);
  const validMAC = /^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$/i.test(mac.trim());
  const validProfile =
    !!profile &&
    !!username.trim() &&
    Number.isInteger(Number(port)) &&
    Number(port) > 0 &&
    Number(port) <= 65535;
  const factLabel = (key: string) =>
    ({
      os: w("操作系统", "Operating system"),
      os_version: w("操作系统", "Operating system"),
      kernel: w("内核", "Kernel"),
      bios: "BIOS",
      nvidia_driver: w("GPU 驱动", "GPU driver"),
      nvidia_container_toolkit: "NVIDIA Container Toolkit",
      cuda: "CUDA",
      ofed: "OFED",
      dcgm: "DCGM",
      kernel_version: w("内核", "Kernel"),
      bios_version: w("BIOS 版本", "BIOS version"),
      gpu_driver: w("GPU 驱动", "GPU driver"),
      gpu_count: w("GPU 数量", "GPU count"),
      gpu_inventory: w("GPU 盘点", "GPU inventory"),
      cuda_version: "CUDA",
      ofed_version: "OFED",
      dcgm_version: "DCGM",
      firmware_version: w("固件", "Firmware"),
    })[key] ?? key;
  return (
    <>
      <Sheet
        open
        onOpenChange={(open) => {
          if (!open) close();
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
          <SheetHeader className="border-b">
            <SheetTitle>{target.display_name}</SheetTitle>
            <SheetDescription>
              {w("装机批次", "Installation batch")} · {short(batch.batch_id)} ·{" "}
              {w("尝试", "Attempt")} {target.attempt}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-5 px-4 pb-6">
            <div className="flex flex-wrap items-center gap-2">
              <PlanTargetKind target={targetPlan ?? target} />
              <State w={w} value={target.state} />
              {baseline && <State w={w} value={baseline.state} />}
              <Button variant="ghost" size="sm" asChild>
                <Link to={"/cmdb/assets/" + target.asset_id}>
                  {w("资产详情", "Asset details")} <ArrowUpRight />
                </Link>
              </Button>
            </div>
            {target.message && (
              <p
                className="rounded-lg border bg-muted/45 px-3 py-2 text-sm"
                role="status"
              >
                {target.message}
              </p>
            )}
            <Fields>
              <Field name={w("启动网卡 MAC", "Boot NIC MAC")}>
                {target.boot_mac}
              </Field>
              <Field name={w("规划版本", "Planning revision")}>
                <code>{batch.cmdb_revision_id}</code>
              </Field>
              <Field name={w("最近更新", "Last updated")}>
                <DateValue value={target.updated_at} />
              </Field>
              {target.delivered_revision_id && (
                <Field name={w("实际交付版本", "Delivered revision")}>
                  <code>{target.delivered_revision_id}</code>
                </Field>
              )}
              {targetPlan?.asset_type === "compute_tray" &&
                targetPlan.parent_asset_id && (
                  <Field name={w("所属整柜系统", "Parent rack system")}>
                    <Link
                      className="text-primary underline-offset-4 hover:underline"
                      to={`/cmdb/assets/${targetPlan.parent_asset_id}`}
                    >
                      {short(targetPlan.parent_asset_id)}
                    </Link>
                  </Field>
                )}
            </Fields>
            <ErrorNotice
              error={planned.error}
              retry={() => planned.refetch()}
            />
            {surface === "pxe" && !pinnedPlan && planned.isPending && (
              <Skeleton className="h-16" />
            )}
            {surface === "pxe" && targetPlan && (
              <Fields>
                <Field name={w("设备型号", "Device model")}>
                  {targetPlan.model_name}
                </Field>
                <Field name={w("启动方式", "Boot method")}>
                  {targetPlan.boot_method}
                </Field>
                <Field name={w("启动网络", "Boot network")}>
                  {targetPlan.boot_network}
                </Field>
                <Field name={w("目标磁盘", "Target disk")}>
                  {targetPlan.target_disk}
                </Field>
                <Field name={w("镜像摘要", "Image digest")}>
                  <code className="break-all">{targetPlan.image_digest}</code>
                </Field>
              </Fields>
            )}
            {surface === "pxe" && target.state === "installed" && (
              <Button asChild variant="outline" size="sm">
                <Link
                  to={`/provision/os-gpu?batch_id=${batch.batch_id}&target_id=${target.target_id}`}
                >
                  {w("进入配置拉齐", "Open configuration alignment")}{" "}
                  <ArrowUpRight />
                </Link>
              </Button>
            )}
            {surface === "pxe" && needsBoot && targetPlan && !canArm && (
              <p className="text-sm text-muted-foreground">
                {w(
                  "此目标的启动方式需由现场操作。",
                  "This target uses an on-site boot procedure.",
                )}
              </p>
            )}
            {surface === "pxe" && canExecute && (canArm || canCancel) && (
              <div className="flex flex-wrap gap-2">
                {canArm && (
                  <Button onClick={() => start("arm")}>{labels.arm}</Button>
                )}
                {canCancel && (
                  <Button variant="outline" onClick={() => start("cancel")}>
                    {labels.cancel}
                  </Button>
                )}
              </div>
            )}
            {reservation && (
              <section className="rounded-lg border bg-muted/40 p-3 text-sm">
                <h3 className="mb-2 font-medium">
                  {w("限时引导地址", "Expiring boot URL")}
                </h3>
                <code className="block select-all break-all">
                  {reservation.boot_url}
                </code>
                <p className="mt-2 text-muted-foreground">
                  <DateValue value={reservation.expires_at} />
                </p>
                {reservation.kea_reservation && (
                  <details className="mt-3">
                    <summary>
                      {w("Kea DHCP 预留", "Kea DHCP reservation")}
                    </summary>
                    <pre className="mt-2 overflow-auto rounded bg-background p-2 text-xs">
                      {JSON.stringify(reservation.kea_reservation, null, 2)}
                    </pre>
                  </details>
                )}
              </section>
            )}
            {surface !== "pxe" && (
              <section className="space-y-3">
                <h3 className="font-semibold">
                  {w("装机后核验", "Post-installation verification")}
                </h3>
                {baseline ? (
                  <>
                    {baseline.message && (
                      <p className="text-sm text-muted-foreground">
                        {baseline.message}
                      </p>
                    )}
                    <p className="text-sm text-muted-foreground">
                      {w("采集时间", "Collected")} ·{" "}
                      <DateValue value={baseline.collected_at} />
                    </p>
                    <InventoryEvidence
                      baseline={baselineDetails.data ?? baseline}
                      expectedGPUCount={targetPlan?.expected_gpu_count}
                      full={
                        !!baselineDetails.data ||
                        baseline.inventory !== undefined
                      }
                    />
                    {baselineDetails.isEnabled && baselineDetails.isPending && (
                      <Skeleton className="h-16" />
                    )}
                    <ErrorNotice
                      error={baselineDetails.error}
                      retry={() => baselineDetails.refetch()}
                    />
                    {baselineKeys.length > 0 && (
                      <div className="overflow-auto rounded-lg border bg-card">
                        <table className="w-full text-left text-sm">
                          <thead className="border-b bg-muted/40">
                            <tr>
                              <th scope="col" className="px-3 py-2 font-medium">
                                {w("项目", "Item")}
                              </th>
                              <th scope="col" className="px-3 py-2 font-medium">
                                {w("目标基线", "Target baseline")}
                              </th>
                              <th scope="col" className="px-3 py-2 font-medium">
                                {w("采集结果", "Collected")}
                              </th>
                            </tr>
                          </thead>
                          <tbody className="divide-y">
                            {baselineKeys.map((key) => (
                              <tr key={key}>
                                <th
                                  scope="row"
                                  className="px-3 py-2 font-medium"
                                >
                                  {factLabel(key)}
                                </th>
                                <td className="px-3 py-2 text-muted-foreground">
                                  {requested[key] ??
                                    (key === "gpu_count"
                                      ? baseline.expected_gpu_count
                                      : undefined) ??
                                    "—"}
                                </td>
                                <td className="px-3 py-2">
                                  {baseline.differences[key] === "not_observed"
                                    ? w("未观测", "Not observed")
                                    : (baseline.actual[key] ??
                                      baseline.differences[key] ??
                                      "—")}{" "}
                                  {key in baseline.differences && (
                                    <Badge variant="destructive">
                                      {w("差异", "Difference")}
                                    </Badge>
                                  )}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}
                    {!!baseline.observations?.length && (
                      <>
                        <h4 className="text-sm font-semibold">
                          {w("CMDB 裁决", "CMDB dispositions")}
                        </h4>
                        <ul className="space-y-2 text-sm">
                          {baseline.observations.map((item) => (
                            <li key={item.item_id}>
                              <Badge variant="outline">{item.status}</Badge>{" "}
                              {item.message}
                            </li>
                          ))}
                        </ul>
                      </>
                    )}
                  </>
                ) : (
                  <p className="text-sm text-muted-foreground">
                    {w(
                      "该设备尚无基线采集记录。",
                      "No baseline has been collected for this target.",
                    )}
                  </p>
                )}
                <div className="flex flex-wrap gap-2">
                  {canExecute &&
                    target.state === "installed" &&
                    baseline?.state !== "pending" &&
                    baseline?.state !== "recorded" && (
                      <Button onClick={() => start("collect")}>
                        {labels.collect}
                      </Button>
                    )}
                  {canExecute && baseline?.state === "pending" && (
                    <Button onClick={() => start("reconcile")}>
                      {labels.reconcile}
                    </Button>
                  )}
                  {canRecord && (
                    <Button variant="outline" onClick={() => start("record")}>
                      {labels.record}
                    </Button>
                  )}
                </div>
              </section>
            )}
            {canReadFlows && baseline?.flow_batch_id && (
              <Button variant="outline" size="sm" asChild>
                <Link
                  to={
                    "/flows/jobs/" +
                    baseline.flow_batch_id +
                    "?device=" +
                    target.asset_id
                  }
                >
                  {w("查看采集任务和日志", "View collection task and logs")}{" "}
                  <ArrowUpRight />
                </Link>
              </Button>
            )}
            {canReadFlows && surface === "pxe" && (
              <RelatedFlows
                project={scope.project}
                cacheKey={cacheKey}
                text="PXE 安装回报"
                label={w("装机回报", "Installation reports")}
                timeline
                batch={batch.batch_id}
                device={target.asset_id}
                w={w}
              />
            )}
            {canReadFlows && surface === "os-gpu" && (
              <RelatedFlows
                project={scope.project}
                cacheKey={cacheKey}
                text="RoCE"
                label={w("RoCE 验证任务", "RoCE verification tasks")}
                batch={batch.batch_id}
                suffix="/nic-roce-verification-simulation"
                device={target.asset_id}
                w={w}
              />
            )}
          </div>
        </SheetContent>
      </Sheet>
      <Dialog
        open={!!action}
        onOpenChange={(open) => {
          if (!open && !execute.isPending) setAction(undefined);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{action && labels[action]}</DialogTitle>
            <DialogDescription>
              {action && descriptions[action]}
            </DialogDescription>
          </DialogHeader>
          <p className="text-sm font-medium">{target.display_name}</p>
          {action === "arm" && (
            <div className="space-y-2">
              <Label htmlFor="provision-boot-mac">
                {w("启动网卡 MAC", "Boot NIC MAC")}
              </Label>
              <Input
                id="provision-boot-mac"
                value={mac}
                onChange={(event) => setMac(event.target.value)}
                placeholder="00:11:22:33:44:55"
              />
            </div>
          )}
          {action === "collect" && (
            <div className="space-y-3">
              <div className="space-y-2">
                <Label htmlFor="provision-ssh-profile">
                  {w("SSH 执行配置", "SSH execution profile")}
                </Label>
                <Select value={profile} onValueChange={setProfile}>
                  <SelectTrigger id="provision-ssh-profile" className="w-full">
                    <SelectValue
                      placeholder={w("选择配置", "Select profile")}
                    />
                  </SelectTrigger>
                  <SelectContent>
                    {options.data?.profiles.map((item) => (
                      <SelectItem
                        key={item.credential_ref}
                        value={item.credential_ref}
                      >
                        {item.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                {options.isFetching && <Skeleton className="h-5" />}
                {!options.isFetching &&
                  !options.data?.profiles.length &&
                  !options.error && (
                    <p className="text-sm text-muted-foreground">
                      {w(
                        "当前权限范围内没有 SSH 执行配置。",
                        "No SSH execution profiles are available in this scope.",
                      )}
                    </p>
                  )}
                <ErrorNotice
                  error={options.error}
                  retry={() => options.refetch()}
                />
              </div>
              <div className="grid grid-cols-[1fr_7rem] gap-3">
                <div className="space-y-2">
                  <Label htmlFor="provision-ssh-user">
                    {w("SSH 用户", "SSH username")}
                  </Label>
                  <Input
                    id="provision-ssh-user"
                    value={username}
                    onChange={(event) => setUsername(event.target.value)}
                  />
                </div>
                <div className="space-y-2">
                  <Label htmlFor="provision-ssh-port">
                    {w("端口", "Port")}
                  </Label>
                  <Input
                    id="provision-ssh-port"
                    type="number"
                    min="1"
                    max="65535"
                    value={port}
                    onChange={(event) => setPort(event.target.value)}
                  />
                </div>
              </div>
            </div>
          )}
          <ErrorNotice error={execute.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={execute.isPending}
              onClick={() => setAction(undefined)}
            >
              {w("返回", "Back")}
            </Button>
            <Button
              variant={action === "cancel" ? "destructive" : "default"}
              disabled={
                !action ||
                execute.isPending ||
                (action === "arm" && !validMAC) ||
                (action === "collect" && !validProfile)
              }
              onClick={() => action && execute.mutate(action)}
            >
              {action && labels[action]}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
