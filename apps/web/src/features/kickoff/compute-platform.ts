import type { components } from "@keel/api-client/schema";
type Input = components["schemas"]["KickoffInteractiveInput"];
const isComputeGroup = (group: Input["device_groups"][number]) =>
  ["server", "rack_scale_system", "compute_tray"].includes(group.asset_type) &&
  ![
    "cpu_compute",
    "cpu_server",
    "management_server",
    "storage_server",
  ].includes(group.role ?? "") &&
  (["", "compute", "training", "inference"].includes(group.purpose) ||
    group.role === "gpu_compute");
export const computePlatforms = [
  "h100",
  "h200",
  "b200",
  "b300",
  "gb200",
  "gb300",
] as const;
export type ComputePlatform = (typeof computePlatforms)[number];
export const platformName = (p: string) =>
  p === "gb200" || p === "gb300" ? `${p.toUpperCase()} NVL72` : p.toUpperCase();
export const rackScale = (p?: string) => p === "gb200" || p === "gb300";
export function hasB300Compute(input: Input) {
  return (
    input.equipment_profiles.includes("b300") ||
    input.device_groups.some(
      (group) => isComputeGroup(group) && group.platform === "b300",
    )
  );
}
export function clearUnsupportedComputeNetwork(input: Input): Input {
  if (!hasB300Compute(input)) return input;
  if (input.network_technology === "infiniband")
    return {
      ...input,
      network_technology: "recommend",
      compute_pattern: undefined,
    };
  if (input.compute_pattern === "ib-rail-leaf-spine")
    return { ...input, compute_pattern: undefined };
  return input;
}
export function computeProfiles(input: Input): Input {
  const groups = input.device_groups.filter(isComputeGroup);
  const profiles = [
    ...new Set(groups.flatMap((g) => (g.platform ? [g.platform] : []))),
  ];
  return {
    ...input,
    equipment_profiles:
      profiles.length || !groups.some((g) => g.model_revision_id && !g.platform)
        ? profiles
        : input.equipment_profiles,
  };
}
export function computeSummary(input: Input, zh: boolean): string {
  const systems = input.device_groups
    .filter((g) => g.asset_type === "rack_scale_system")
    .reduce((n, g) => n + g.quantity, 0);
  const devices = input.device_groups
    .filter((g) => g.asset_type !== "rack_scale_system")
    .reduce((n, g) => n + g.quantity, 0);
  return [
    systems ? `${systems} ${zh ? "柜整柜系统" : "rack-scale systems"}` : "",
    devices ? `${devices} ${zh ? "台独立设备" : "standalone devices"}` : "",
  ]
    .filter(Boolean)
    .join(" · ");
}
