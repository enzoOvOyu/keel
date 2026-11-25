import { csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";

export type S = components["schemas"];
export type Target = S["ProvisionInstallTarget"];
export type Batch = S["ProvisionBatch"];
export type Manifest = S["ProvisionManifest"];
export type Surface = "pxe" | "os-gpu" | "handover";
export type Action = "arm" | "cancel" | "collect" | "reconcile" | "record";
export type Words = (zh: string, en: string) => string;
export type Scope = {
  project: string;
  deployment?: string;
  permissions: string[];
};

export const executeHeaders = (key: string) => ({
  ...csrfHeaders(),
  "Idempotency-Key": key,
});
export const short = (value: string) => value.slice(0, 8);

export function hasRecordableBaseline(baseline?: S["ProvisionBaselineRecord"]) {
  return (
    !!baseline?.collected_at &&
    !baseline.observation_batch_id &&
    (baseline.state === "passed" || baseline.state === "mismatch")
  );
}

export const statusText = {
  prepared: ["待引导", "Ready for boot"],
  armed: ["已授权引导", "Boot authorized"],
  installing: ["安装中", "Installing"],
  installed: ["已安装", "Installed"],
  failed: ["失败", "Failed"],
  cancelled: ["已取消", "Cancelled"],
  pending: ["待回采", "Awaiting collection"],
  mismatch: ["基线有差异", "Baseline differs"],
  passed: ["核验通过", "Verified"],
  recorded: ["已记录工程事实", "Facts recorded"],
  delivered: ["已交付", "Delivered"],
  noBaseline: ["未采集", "Not collected"],
} as const;

export function State({
  value,
  w,
}: {
  value: keyof typeof statusText;
  w: Words;
}) {
  return (
    <Badge
      variant={
        value === "failed" || value === "mismatch"
          ? "destructive"
          : ["installed", "passed", "recorded", "delivered"].includes(value)
            ? "secondary"
            : "outline"
      }
    >
      {w(statusText[value][0], statusText[value][1])}
    </Badge>
  );
}
