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
import { BmcState } from "./BatchBmcPreparation";
import { PlanTargetKind } from "./TargetKind";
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
  const [profile, setProfile] = useState("");
  const [username, setUsername] = useState("");
  const [port, setPort] = useState("22");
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
      if (operation === "collect") {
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
    collect: w("发起只读采集", "Start read-only collection"),
    reconcile: w("核对采集结果", "Reconcile collection"),
    record: w("审核并记录观测", "Review and record observations"),
  };
  const descriptions: Record<Action, string> = {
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
  const bmc = target.bmc ?? targetPlan?.bmc;
  const requiresBmc = target.requires_bmc ?? targetPlan?.requires_bmc;
  const events = useQuery({
    queryKey: [...cacheKey, "target-events", target.target_id],
    enabled: surface === "pxe",
    refetchInterval: ["armed", "installing"].includes(target.state)
      ? 6_000
      : false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/targets/{target_id}/events", {
          signal,
          params: { path: { target_id: target.target_id } },
        })
        .then(unwrap),
  });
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
            {(target.boot_preparation_message || target.message) && (
              <p
                className="rounded-lg border bg-muted/45 px-3 py-2 text-sm"
                role="status"
              >
                {target.boot_preparation_message ?? target.message}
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
              {surface === "pxe" && target.boot_expires_at && (
                <Field name={w("引导许可到期", "Boot authorization expires")}>
                  <DateValue value={target.boot_expires_at} />
                </Field>
              )}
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
            {surface === "pxe" && (target.boot_method || targetPlan) && (
              <Fields>
                <Field name={w("装机配置", "Installation profile")}>
                  {target.profile_name ?? targetPlan?.profile_name}
                </Field>
                <Field name={w("设备型号", "Device model")}>
                  {targetPlan?.model_name}
                </Field>
                <Field name={w("启动方式", "Boot method")}>
                  {target.boot_method ?? targetPlan?.boot_method}
                </Field>
                <Field name={w("启动网络", "Boot network")}>
                  {target.boot_network ?? targetPlan?.boot_network}
                </Field>
                <Field name={w("目标磁盘", "Target disk")}>
                  {target.target_disk ?? targetPlan?.target_disk}
                </Field>
                <Field name={w("镜像摘要", "Image digest")}>
                  <code className="break-all">
                    {target.image_digest ?? targetPlan?.image_digest}
                  </code>
                </Field>
              </Fields>
            )}
            {surface === "pxe" && (bmc || requiresBmc) && (
              <section className="space-y-2 rounded-lg border bg-card p-3 text-sm">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h3 className="font-medium">{w("带外连接", "BMC access")}</h3>
                  <BmcState bmc={bmc} required={requiresBmc} w={w} />
                </div>
                {bmc?.endpoint && (
                  <p className="break-all font-mono text-xs text-muted-foreground">
                    {bmc.endpoint}
                  </p>
                )}
                {bmc?.message && (
                  <p className="text-muted-foreground">{bmc.message}</p>
                )}
              </section>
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
            {surface === "pxe" && (
              <section className="space-y-3 rounded-lg border bg-card p-3">
                <h3 className="font-medium">
                  {w("安装回报", "Installation reports")}
                </h3>
                <ErrorNotice
                  error={events.error}
                  retry={() => events.refetch()}
                />
                {events.isPending && <Skeleton className="h-12" />}
                {events.isSuccess && !events.data.items.length && (
                  <p className="text-sm text-muted-foreground">
                    {w(
                      "还没有设备回传安装事件。",
                      "The device has not sent an installation event.",
                    )}
                  </p>
                )}
                {!!events.data?.items.length && (
                  <ol className="divide-y">
                    {events.data.items.map(
                      ({ report, received_at, attempt }) => (
                        <li
                          key={report.event_id}
                          className="space-y-1 py-2 text-sm"
                        >
                          <div className="flex flex-wrap items-center gap-2">
                            <State value={report.stage} w={w} />
                            <span className="text-muted-foreground">
                              {w("尝试", "Attempt")} {attempt} ·{" "}
                              <DateValue value={received_at} />
                            </span>
                          </div>
                          {report.message && <p>{report.message}</p>}
                          <p className="break-words text-xs text-muted-foreground">
                            {[
                              report.serial_number,
                              report.target_disk,
                              report.os_version,
                              report.kernel_version,
                              report.management_ip,
                            ]
                              .filter(Boolean)
                              .join(" · ")}
                          </p>
                        </li>
                      ),
                    )}
                  </ol>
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
              disabled={
                !action ||
                execute.isPending ||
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
