import {
  Cpu,
  Network,
  HardDrive,
  SlidersHorizontal,
  ChevronLeft,
  ChevronRight,
  Server,
  Database,
  Layers3,
  Microchip,
  MonitorCog,
  Boxes,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { Words } from "./ExecutionShared";

export const stageInfo = {
  os: {
    label: ["内核、驱动与软件", "Kernel, drivers & software"],
    title: "OS",
    Icon: Cpu,
  },
  network: { label: ["网络", "Network"], title: "Network", Icon: Network },
  disk: { label: ["数据卷", "Volumes"], title: "Disk", Icon: HardDrive },
  post: {
    label: ["系统配置", "System configuration"],
    title: "Post",
    Icon: SlidersHorizontal,
  },
} as const;
export type Stage = keyof typeof stageInfo;
export const stages: Stage[] = ["os", "network", "disk", "post"];
export const selectStyle =
  "h-9 max-w-full min-w-0 rounded-md border bg-background px-2 text-sm focus-visible:outline-ring";
export function roleIcon(kind: string) {
  return (
    {
      gpuServer: Cpu,
      computeTray: Layers3,
      storageServer: Database,
      managementServer: MonitorCog,
      cpuServer: Microchip,
      storageAppliance: Boxes,
    }[kind] ?? Server
  );
}
export function SegmentNav({
  value,
  select,
  count,
  navLabel,
  disabled,
  w,
}: {
  value: Stage;
  select: (s: Stage) => void;
  count?: (s: Stage) => number | undefined;
  navLabel?: string;
  disabled?: boolean;
  w: Words;
}) {
  return (
    <nav
      aria-label={
        navLabel ?? w("服务器实施阶段", "Server implementation stages")
      }
      className="flex flex-wrap gap-1 border-b px-3 pt-2"
    >
      {stages.map((id) => {
        const { Icon, label } = stageInfo[id];
        return (
          <button
            type="button"
            key={id}
            value={id}
            disabled={disabled}
            aria-current={value === id ? "step" : undefined}
            onClick={() => select(id)}
            className={
              "flex items-center gap-2 border-b-2 px-3 py-3 text-sm transition-colors focus-visible:outline-ring " +
              (value === id
                ? "border-primary font-semibold text-primary"
                : "border-transparent text-muted-foreground hover:bg-muted hover:text-foreground")
            }
          >
            <Icon className="size-4" />
            {w(label[0], label[1])}
            {count && (
              <span className="font-mono text-xs tabular-nums">
                {count(id) ?? "—"}
              </span>
            )}
          </button>
        );
      })}
    </nav>
  );
}
export function PageControls({
  page,
  total,
  size,
  change,
  w,
}: {
  page: number;
  total: number;
  size: number;
  change: (p: number) => void;
  w: Words;
}) {
  if (total <= size) return null;
  return (
    <div className="flex items-center justify-end gap-2 border-t pt-2 text-xs text-muted-foreground tabular-nums">
      <span>
        {page * size + 1}–{Math.min(total, (page + 1) * size)} / {total}
      </span>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={w("上一页", "Previous page")}
        disabled={page === 0}
        onClick={() => change(page - 1)}
      >
        <ChevronLeft />
      </Button>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        aria-label={w("下一页", "Next page")}
        disabled={(page + 1) * size >= total}
        onClick={() => change(page + 1)}
      >
        <ChevronRight />
      </Button>
    </div>
  );
}
export function phaseLabel(state: string, w: Words) {
  const terms: Record<string, [string, string]> = {
    queued: ["排队中", "Queued"],
    pending: ["待开始", "Pending"],
    submitted: ["已派发", "Submitted"],
    dispatching: ["派发中", "Dispatching"],
    running: ["实施中", "Running"],
    waiting_reconnect: ["等待重连", "Awaiting reconnect"],
    waiting_reboot: ["等待重启", "Awaiting reboot"],
    cutover: ["核对新管理地址", "Verify new management address"],
    cutover_pending: [
      "等待管理网切换核验",
      "Awaiting management cutover verification",
    ],
    cutover_rollback: [
      "核对原管理路径恢复",
      "Verify original management path restored",
    ],
    reconnecting: ["重新连接", "Reconnecting"],
    paused: ["已暂停", "Paused"],
    blocked: ["需处理", "Blocked"],
    drift: ["回读不符", "Drift"],
    partial: ["部分完成", "Partially completed"],
    candidate: ["待审核", "Pending review"],
    conflict: ["存在冲突", "Conflict"],
    rejected: ["未接受", "Rejected"],
    failed: ["失败", "Failed"],
    passed: ["核验通过", "Verified"],
    verified: ["核验通过", "Verified"],
    aligned: ["已符合", "Aligned"],
    succeeded: ["已完成", "Succeeded"],
    completed: ["已完成", "Completed"],
    skipped: ["无需变更", "Skipped"],
    applied: ["已应用", "Applied"],
    collecting: ["回采中", "Collecting"],
    approval_required: ["待确认登记", "Awaiting approval"],
    recording: ["登记中", "Recording"],
    mismatch: ["回采结果不符", "Inventory mismatch"],
    recorded: ["已登记", "Recorded"],
    needs_attention: ["需处理", "Needs attention"],
    waiting_prior_wave: ["等待前批恢复", "Waiting for previous batch"],
    recover: ["恢复连接", "Recover connection"],
    unchanged: ["已符合", "Unchanged"],
    changed: ["已变更", "Changed"],
    unavailable: ["暂不可用", "Unavailable"],
    legacy: ["历史记录", "Historical"],
    draft: ["草稿", "Draft"],
    confirmed: ["已确认", "Confirmed"],
    apply: ["实施", "Apply"],
    reboot: ["重启", "Reboot"],
    verify: ["回读", "Verify"],
    probe: ["探测", "Probe"],
    waiting: ["等待", "Waiting"],
  };
  return terms[state] ? w(...terms[state]) : state;
}
