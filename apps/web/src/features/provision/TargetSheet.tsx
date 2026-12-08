import type { ReactNode } from "react";
import { ArrowUpRight } from "lucide-react";
import { Button } from "@keel/ui/components/button";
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
import { isSimulation } from "./AlignmentModel";
import { BootState, pxeStatus } from "./PxeBoot";
import { hasInstallationHandoff, State } from "./ExecutionShared";
import type { Batch, S, Target, Words } from "./ExecutionShared";
import {
  usePinnedProvisionTarget,
  useProvisionTargetEvents,
} from "./Execution";
import { BmcState } from "./BatchBmcPreparation";
import { PlanTargetKind } from "./TargetKind";

function Field({ name, children }: { name: string; children?: ReactNode }) {
  if (!children) return null;
  return (
    <>
      <dt className="text-muted-foreground">{name}</dt>
      <dd className="min-w-0 break-words font-medium">{children}</dd>
    </>
  );
}

export function TargetSheet({
  target,
  batch,
  cacheKey,
  w,
  now,
  close,
  pinnedPlan,
}: {
  target: Target;
  batch: Batch;
  cacheKey: unknown[];
  w: Words;
  now: number;
  close: () => void;
  pinnedPlan?: S["ProvisionPreflightTarget"];
}) {
  const planned = usePinnedProvisionTarget(
    cacheKey,
    batch,
    pinnedPlan ? undefined : target.asset_id,
  );
  const plan = pinnedPlan ?? planned.data;
  const bmc = target.bmc ?? plan?.bmc;
  const requiresBmc = target.requires_bmc ?? plan?.requires_bmc;
  const events = useProvisionTargetEvents(cacheKey, target);
  const installed = target.state === "installed";
  const description = installed
    ? w(
        "实际安装结果与本次设备回报",
        "Installed configuration and device reports",
      )
    : w("引导条件与本次设备回报", "Boot requirements and device reports");
  const reports = events.data?.items ?? [];
  const firstBoot = reports.find(
    ({ report }) => report.stage === "installed",
  )?.report;
  const problem =
    target.boot_preparation_message ??
    target.discovery_message ??
    (target.state === "failed" ||
    (target.state === "installing" && target.first_boot_reported_at)
      ? target.message
      : undefined);

  return (
    <Sheet
      open
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
        <SheetHeader className="border-b">
          <SheetTitle>{target.display_name}</SheetTitle>
          <SheetDescription>{description}</SheetDescription>
        </SheetHeader>
        <div className="space-y-4 px-4 pb-6">
          <div className="flex flex-wrap items-center gap-2">
            <PlanTargetKind target={plan ?? target} />
            {isSimulation(target) ? (
              <span className="rounded-md bg-muted px-2 py-1 text-xs">
                {w("模拟", "Simulation")}
              </span>
            ) : (
              <BootState
                w={w}
                status={pxeStatus(
                  target,
                  now,
                  target.boot_method ?? plan?.boot_method,
                  target.boot_mac ?? plan?.boot_mac,
                  target.target_disk ?? plan?.target_disk,
                  target.image_digest ?? plan?.image_digest,
                )}
              />
            )}
            {hasInstallationHandoff(target) && (
              <Button asChild size="sm" variant="outline" className="ml-auto">
                <Link
                  to={`/provision/workbench/plan?batch_id=${batch.batch_id}&target_id=${target.target_id}`}
                >
                  {w("编制实施方案", "Open implementation plan")}{" "}
                  <ArrowUpRight />
                </Link>
              </Button>
            )}
          </div>
          {problem && (
            <p
              role="status"
              className="rounded-md border border-destructive/25 p-3 text-sm"
            >
              {problem}
            </p>
          )}
          <dl className="grid grid-cols-[minmax(7rem,auto)_1fr] gap-x-4 gap-y-2 rounded-lg border p-3 text-sm">
            <Field name={w("设备型号", "Device model")}>
              {target.model_name ?? plan?.model_name}
            </Field>
            <Field name={w("设备序列号", "Serial number")}>
              {target.installed_serial_number ??
                firstBoot?.serial_number ??
                plan?.serial_number}
            </Field>
            <Field name={w("管理地址", "Management address")}>
              {target.installed_management_address ?? firstBoot?.management_ip}
            </Field>
            <Field name={w("装机镜像架构", "Installation image architecture")}>
              {target.image_architecture || plan?.architecture}
            </Field>
            {target.discovery_state && (
              <Field name={w("装机后采集任务", "Post-install discovery")}>
                {(
                  {
                    pending: w("采集中", "Collecting"),
                    passed: w("已回采", "Collected"),
                    recorded: w("已登记", "Recorded"),
                    mismatch: w(
                      "已回采，存在基线差异",
                      "Collected with baseline differences",
                    ),
                    failed: w("失败", "Failed"),
                  } as Record<string, string>
                )[target.discovery_state] ?? target.discovery_state}
                {target.discovery_message && (
                  <span className="block text-muted-foreground">
                    {target.discovery_message}
                  </span>
                )}
              </Field>
            )}
            {target.first_boot_reported_at && (
              <Field name={w("首次首启回报", "First boot report received")}>
                <DateValue value={target.first_boot_reported_at} />
              </Field>
            )}
            {target.first_boot_nic_count != null && (
              <Field name={w("首启物理网卡", "First-boot physical NICs")}>
                {target.first_boot_nic_count}
              </Field>
            )}
            <Field name={w("操作系统", "Operating system")}>
              {firstBoot?.os_version}
            </Field>
            <Field name={w("内核", "Kernel")}>
              {firstBoot?.kernel_version}
            </Field>
            <Field name={w("启动网卡 MAC", "Boot NIC MAC")}>
              {target.boot_mac ?? plan?.boot_mac}
            </Field>
            <Field name={w("目标盘", "Target disk")}>
              {target.target_disk ?? plan?.target_disk}
            </Field>
            {!installed && (
              <Field name={w("装机配置", "Installation profile")}>
                {target.profile_name ?? plan?.profile_name}
              </Field>
            )}
            {!installed && (
              <Field name={w("启动网络", "Boot network")}>
                {target.boot_network ?? plan?.boot_network}
              </Field>
            )}
            {target.state === "armed" && target.boot_expires_at && (
              <Field name={w("引导许可到期", "Boot authorization expires")}>
                <DateValue value={target.boot_expires_at} />
              </Field>
            )}
            {(bmc || requiresBmc) && (
              <Field name={w("带外连接", "BMC access")}>
                <span className="flex flex-wrap items-center gap-2">
                  <BmcState bmc={bmc} required={requiresBmc} w={w} />
                  {bmc?.endpoint}
                </span>
              </Field>
            )}
          </dl>
          <ErrorNotice error={planned.error} retry={() => planned.refetch()} />
          <section className="rounded-lg border p-3">
            <h3 className="font-semibold">{w("设备回报", "Device reports")}</h3>
            <ErrorNotice error={events.error} retry={() => events.refetch()} />
            {events.isPending && <Skeleton className="mt-2 h-14" />}
            {events.isSuccess && !reports.length && (
              <p className="mt-2 text-sm text-muted-foreground">
                {w("尚未收到设备回报。", "No report received yet.")}
              </p>
            )}
            {!!reports.length && (
              <ol className="mt-2 divide-y">
                {reports.map(({ report, received_at, attempt }) => (
                  <li key={report.event_id} className="space-y-1 py-2 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                      <State value={report.stage} w={w} />
                      <span className="text-muted-foreground">
                        {w("第", "Attempt")} {attempt}
                        {w(" 次", "")} · <DateValue value={received_at} />
                      </span>
                    </div>
                    {report.message && (
                      <p className="break-words text-muted-foreground">
                        {report.message}
                      </p>
                    )}
                  </li>
                ))}
              </ol>
            )}
          </section>
          <Button asChild variant="link" className="px-0">
            <Link to={"/cmdb/assets/" + target.asset_id}>
              {w("查看 CMDB 资产", "View CMDB asset")} <ArrowUpRight />
            </Link>
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  );
}
