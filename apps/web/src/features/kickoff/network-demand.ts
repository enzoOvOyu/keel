import type { components } from "@keel/api-client/schema";

type Input = components["schemas"]["KickoffInteractiveInput"];
type Group = Input["device_groups"][number];
export type NetworkArea = "compute" | "access" | "oob" | "cabling";
export type NetworkWords = (zh: string, en: string) => string;

export function isNetworkHost(g: Group) {
  return [
    "server",
    "rack_scale_system",
    "storage",
    "storage_appliance",
  ].includes(g.asset_type);
}

export function reconcileStorageScopes(next: Input, current: Input): Input {
  const storage = next.site_constraints?.storage_groups;
  if (!storage?.length || next.device_groups === current.device_groups)
    return next;
  const hostScopes = (groups: Group[]) =>
    new Set(
      groups.filter(isNetworkHost).map((group) => group.network_group ?? ""),
    );
  const before = hostScopes(current.device_groups);
  const after = hostScopes(next.device_groups);
  const retained = storage.filter(
    (row) => !before.has(row.network_group) || after.has(row.network_group),
  );
  if (retained.length === storage.length) return next;
  return {
    ...next,
    site_constraints: { ...next.site_constraints, storage_groups: retained },
  };
}

export function networkDemand(groups: Group[]) {
  const switches = groups.filter((g) => g.asset_type === "switch");
  const hosts = groups.filter(isNetworkHost);
  const accessHost = (g: Group) =>
    g.asset_type.startsWith("storage") ||
    (g.role
      ? [
          "cpu_compute",
          "cpu_server",
          "management_server",
          "storage_server",
        ].includes(g.role)
      : ["cpu_compute", "management", "storage"].includes(g.purpose));
  const hasRole = (g: Group, roles: string[], purpose: string) =>
    g.role && g.role !== "unassigned"
      ? roles.includes(g.role)
      : g.purpose === purpose;
  return {
    hosts,
    compute: hosts.filter((g) => !accessHost(g)),
    computeSwitches: switches.filter((g) =>
      hasRole(g, ["leaf", "spine", "compute_leaf", "compute_spine"], "compute"),
    ),
    access: hosts.filter(accessHost),
    management: switches.filter((g) =>
      hasRole(g, ["management_switch"], "management"),
    ),
    storage: switches.filter((g) => hasRole(g, ["storage_switch"], "storage")),
    oob: switches.filter((g) => hasRole(g, ["oob_switch"], "oob")),
    oobAggregation: switches.filter((g) => g.role === "oob_aggregation"),
    oobClients: switches.filter(
      (g) => !hasRole(g, ["oob_switch", "oob_aggregation"], "oob"),
    ),
  };
}
export type NetworkDemand = ReturnType<typeof networkDemand>;

export function deviceCount(groups: Group[]) {
  return groups.reduce((total, group) => total + group.quantity, 0);
}

export function storageMode(input: Input, group: string) {
  return (
    input.site_constraints?.storage_groups?.find(
      (row) => row.network_group === group,
    )?.mode ?? (input.include_storage ? "dedicated" : "none")
  );
}

export function networkGroupLabel(group: string, w: NetworkWords) {
  return group || w("默认网络组", "Default network group");
}
