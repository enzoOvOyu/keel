import { Badge } from "@keel/ui/components/badge";
import { useTranslation } from "react-i18next";
import type { S } from "./ExecutionShared";

export function targetKind(
  assetType?: string,
  role?: string | null,
  expectedGPUCount?: number | null,
) {
  if (assetType === "compute_tray") return "computeTray";
  if (assetType === "storage_appliance") return "storageAppliance";
  if (assetType === "storage" || role === "storage_server")
    return "storageServer";
  if (assetType === "management_server" || role === "management_server")
    return "managementServer";
  if (assetType === "server") {
    if (role === "gpu_compute" || (expectedGPUCount ?? 0) > 0)
      return "gpuServer";
    if (role === "cpu_compute" || expectedGPUCount === 0) return "cpuServer";
    return "server";
  }
  return undefined;
}

export function supportsNetworkBoot(method?: string) {
  return method === "pxe" || method === "ipxe";
}

export function TargetKind({
  assetType,
  role,
  expectedGPUCount,
  assemblyPath,
}: {
  assetType?: string;
  role?: string | null;
  expectedGPUCount?: number | null;
  assemblyPath?: string | null;
}) {
  const { t } = useTranslation();
  const kind = targetKind(assetType, role, expectedGPUCount);
  if (!kind) return null;
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
      <Badge variant="outline">{t("provisionUI." + kind)}</Badge>
      {kind === "computeTray" && assemblyPath && (
        <span className="break-words text-xs text-muted-foreground">
          {assemblyPath}
        </span>
      )}
    </div>
  );
}

export function PlanTargetKind({
  target,
}: {
  target?: S["ProvisionPreflightTarget"] | S["ProvisionInstallTarget"] | null;
}) {
  if (!target) return null;
  return (
    <TargetKind
      assetType={target.asset_type}
      role={target.device_role}
      expectedGPUCount={
        "expected_gpu_count" in target ? target.expected_gpu_count : undefined
      }
      assemblyPath={target.assembly_template_path}
    />
  );
}
