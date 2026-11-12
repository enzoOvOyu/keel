import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { ChevronRight, Loader2 } from "lucide-react";
import { Badge } from "@keel/ui/components/badge";

export function useTaskLabels() {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const labels: Record<string, string> = {
    preparing: w("整理中", "Preparing"),
    ready: w("等待确认", "Awaiting confirmation"),
    running: w("执行中", "Running"),
    frozen: w("已冻结 · 待入库", "Frozen · awaiting commit"),
    committing: w("入库中", "Committing"),
    succeeded: w("已完成", "Completed"),
    completed: w("已完成", "Completed"),
    failed: w("失败", "Failed"),
    cancelled: w("已取消", "Cancelled"),
    pending: w("待处理", "Pending"),
    queued: w("排队中", "Queued"),
    skipped: w("已跳过", "Skipped"),
    scope: w("读取项目事实", "Read project facts"),
    members: w("整理消费范围", "Collect members"),
    capture: w("固定工程版本", "Pin revision"),
    calculate: w("计算补充信息", "Calculate gaps"),
    complete: w("计算完成", "Complete"),
    scan: w("安全扫描", "Security scan"),
    scanning: w("安全扫描", "Security scan"),
    inspect: w("结构识别", "Structure recognition"),
    inspecting: w("结构识别", "Structure recognition"),
    extract: w("信息提取", "Extraction"),
    extracting: w("信息提取", "Extraction"),
    normalize: w("字段标准化", "Normalization"),
    normalizing: w("字段标准化", "Normalization"),
    resolve: w("工程关联", "Engineering associations"),
    resolving: w("工程关联", "Engineering associations"),
    validate: w("规则校验", "Validation"),
    validating: w("规则校验", "Validation"),
    commit: w("入库执行", "Commit execution"),
  };
  return {
    w,
    label: (value: string) => labels[value] || value,
    date: (value?: string | null) =>
      value ? new Date(value).toLocaleString(i18n.language) : "—",
  };
}
export function TaskRecord({
  title,
  state,
  progress,
  time,
  children,
}: {
  title: string;
  state: string;
  progress: ReactNode;
  time: string;
  children: ReactNode;
}) {
  const { label } = useTaskLabels();
  return (
    <details className="group border-b last:border-b-0 open:bg-muted/15">
      <summary className="grid cursor-pointer list-none items-center gap-3 px-4 py-4 text-sm transition-colors hover:bg-muted/30 focus-visible:outline-ring sm:grid-cols-[minmax(0,1fr)_150px_180px] [&::-webkit-details-marker]:hidden">
        <span className="flex min-w-0 items-center gap-3">
          <ChevronRight className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-90" />
          <span className="min-w-0">
            <span className="block font-medium">{title}</span>
            <span className="mt-1 block text-xs text-muted-foreground">
              {time}
            </span>
          </span>
        </span>
        <Badge
          variant="outline"
          className={`w-fit gap-1.5 font-normal ${state === "failed" ? "border-destructive/30 text-destructive" : ""}`}
        >
          {["running", "preparing", "committing"].includes(state) && (
            <Loader2 className="size-3 animate-spin" />
          )}
          {label(state)}
        </Badge>
        <span className="text-xs tabular-nums text-muted-foreground">
          {progress}
        </span>
      </summary>
      <div className="space-y-3 border-t px-4 py-4 text-sm sm:pl-11">
        {children}
      </div>
    </details>
  );
}
