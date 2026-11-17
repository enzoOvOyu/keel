import type { components } from "@keel/api-client/schema";
type S = components["schemas"];
export const isLoopbackInterface = (
  i: Pick<S["CmdbInterface"], "interface_kind" | "network_purpose">,
) => i.interface_kind === "loopback";
export const isManagementInterface = (
  i: Pick<S["CmdbInterface"], "interface_kind" | "network_purpose">,
) =>
  i.interface_kind === "management" ||
  [
    "management",
    "out_of_band_management",
    "inband_management",
    "in_band_management",
    "oob_management",
  ].includes(i.network_purpose);
export function targetNos(
  profiles: Pick<S["FabricConfigProfile"], "adapter" | "nos_version_prefix">[],
) {
  const cumulus = profiles.filter((p) => p.adapter === "cumulus-nvue-5.16.v1");
  return {
    name: cumulus.length ? "Cumulus Linux" : "",
    versions: [
      ...new Set(cumulus.map((p) => p.nos_version_prefix).filter(Boolean)),
    ],
  };
}

export function collectedDevice(
  output: unknown,
  assetId: string,
): S["FabricCollectedDevice"] | undefined {
  if (!output || typeof output !== "object") return undefined;
  const result =
    "targets" in output
      ? output
      : "result" in output
        ? output.result
        : undefined;
  if (
    !result ||
    typeof result !== "object" ||
    !("targets" in result) ||
    !Array.isArray(result.targets)
  )
    return undefined;
  return (result.targets as S["FabricCollectedDevice"][]).find(
    (d) => d.asset_id === assetId && d.status === "success",
  );
}
