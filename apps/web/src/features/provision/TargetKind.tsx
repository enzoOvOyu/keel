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
  if (
    assetType === "storage" ||
    ["storage_server", "storage_compute", "storage"].includes(role ?? "")
  )
    return "storageServer";
  if (
    assetType === "management_server" ||
    ["management_server", "management"].includes(role ?? "")
  )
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

export type InstallationKind = NonNullable<ReturnType<typeof targetKind>>;
export function TargetFilters({
  search,
  kind,
  onSearch,
  onKind,
}: {
  search: string;
  kind: InstallationKind | "";
  onSearch: (v: string) => void;
  onKind: (v: InstallationKind | "") => void;
}) {
  const { t, i18n } = useTranslation(),
    zh = i18n.language.startsWith("zh");
  return (
    <div className="flex flex-wrap items-center gap-2">
      <input
        className="h-9 rounded-md border bg-background px-3 text-sm"
        type="search"
        aria-label={zh ? "搜索装机目标" : "Search targets"}
        placeholder={zh ? "名称、型号或 CI" : "Name, model or CI"}
        value={search}
        onChange={(e) => onSearch(e.target.value)}
      />
      <select
        aria-label={zh ? "设备类别" : "Device category"}
        className="h-9 rounded-md border bg-background px-2 text-sm"
        value={kind}
        onChange={(e) => onKind(e.target.value as InstallationKind | "")}
      >
        <option value="">{zh ? "全部类别" : "All types"}</option>
        {(
          [
            "gpuServer",
            "computeTray",
            "cpuServer",
            "managementServer",
            "storageServer",
            "storageAppliance",
            "server",
          ] as const
        ).map((k) => (
          <option key={k} value={k}>
            {t("provisionUI." + k)}
          </option>
        ))}
      </select>
    </div>
  );
}
