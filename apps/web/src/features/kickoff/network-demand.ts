import type { components } from "@keel/api-client/schema";

type Input = components["schemas"]["KickoffInteractiveInput"];
type Group = Input["device_groups"][number];
export type NetworkArea = "compute" | "access" | "storage" | "oob" | "cabling";
export type StorageIntent = NonNullable<
  components["schemas"]["KickoffSiteStorageGroup"]["intent"]
>;
export const storageSolutions = {
  custom: {
    label: "自定义",
    english: "Custom",
    transport: "ethernet",
    link_gbps: 100,
  },
  ddn_ai400x3: {
    label: "DDN AI400X3",
    english: "DDN AI400X3",
    transport: "roce",
    link_gbps: 200,
  },
  vast_dase: {
    label: "VAST DASE",
    english: "VAST DASE",
    transport: "ethernet",
    link_gbps: 200,
  },
  dell_powerscale_f710: {
    label: "Dell PowerScale F710",
    english: "Dell PowerScale F710",
    transport: "ethernet",
    link_gbps: 100,
  },
} satisfies Record<
  StorageIntent["solution"],
  {
    label: string;
    english: string;
    transport: StorageIntent["transport"];
    link_gbps: number;
  }
>;

export const storageTransports = {
  ethernet: "Ethernet",
  roce: "Ethernet / RoCE",
  infiniband: "InfiniBand",
} satisfies Record<StorageIntent["transport"], string>;

export function defaultStorageIntent(
  solution: StorageIntent["solution"] = "custom",
): StorageIntent {
  const { transport, link_gbps } = storageSolutions[solution];
  return { solution, transport, link_gbps };
}

function storageAppliance(group: Group) {
  return (
    group.asset_type.startsWith("storage") ||
    group.role === "storage_server" ||
    group.purpose === "storage"
  );
}
export type NetworkWords = (zh: string, en: string) => string;

export function isNetworkHost(g: Group) {
  return [
    "server",
    "rack_scale_system",
    "storage",
    "storage_appliance",
  ].includes(g.asset_type);
}

export function supportsRackAccessGroups(compute: Group[]): boolean {
  return (
    compute.length > 0 &&
    compute.every(
      (group) =>
        group.asset_type === "server" &&
        ["h100", "h200", "b200", "b300"].includes(group.platform ?? ""),
    )
  );
}

export function reconcileNetworkScopes(next: Input, current: Input): Input {
  if (next.device_groups === current.device_groups) return next;
  const storage = next.site_constraints?.storage_groups;
  const requirements = next.site_constraints?.network_requirements;
  const obsolete = requirements?.filter(
    (r) =>
      r.access_group_nodes &&
      !supportsRackAccessGroups(
        networkDemand(
          next.device_groups.filter(
            (g) => (g.network_group ?? "") === r.network_group,
          ),
        ).compute,
      ),
  );
  if (obsolete?.length) {
    next = {
      ...next,
      site_constraints: {
        ...next.site_constraints,
        network_requirements: requirements?.flatMap((r) => {
          if (!obsolete.includes(r)) return [r];
          const { network_group, plane, ...other } = r;
          delete other.access_group_nodes;
          return Object.values(other).some((v) => v !== undefined)
            ? [{ network_group, plane, ...other }]
            : [];
        }),
      },
    };
  }
  if (!storage?.length) return next;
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
          "fabric_manager",
          "storage_server",
        ].includes(g.role)
      : ["cpu_compute", "management", "storage", "fabric_management"].includes(
          g.purpose,
        ));
  const hasRole = (g: Group, roles: string[], purpose: string) =>
    g.role && g.role !== "unassigned"
      ? roles.includes(g.role)
      : g.purpose === purpose;
  return {
    hosts,
    compute: hosts.filter((g) => !accessHost(g)),
    computeSwitches: switches.filter((g) =>
      hasRole(
        g,
        ["leaf", "spine", "compute_leaf", "compute_spine", "super_spine"],
        "compute",
      ),
    ),
    access: hosts.filter((host) => accessHost(host) && !storageAppliance(host)),
    storageSystems: hosts.filter(storageAppliance),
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

type EngineeringReference =
  components["schemas"]["KickoffEngineeringReference"];

export function computeReferences(
  groups: Group[],
  references: EngineeringReference[],
  models: components["schemas"]["CmdbModelRevision"][],
  pattern?: string,
) {
  const modelIDs = new Map(
    models.map((model) => [model.model_revision_id, model.model_id]),
  );
  const sizes = new Map<
    string,
    { reference: EngineeringReference; quantity: number }
  >();
  for (const group of networkDemand(groups).compute) {
    const model = modelIDs.get(group.model_revision_id ?? "");
    const applicable = references.filter(
      (ref) =>
        ref.form_factor === group.asset_type &&
        ref.platforms.includes(group.platform ?? "") &&
        (!pattern || ref.pattern_ids.includes(pattern)),
    );
    const reference =
      applicable.find(
        (ref) => model && ref.preferred_model_ids?.includes(model),
      ) ?? applicable.find((ref) => !ref.preferred_model_ids?.length);
    if (!reference || (pattern && !reference.pattern_ids.includes(pattern)))
      continue;
    const prior = sizes.get(reference.reference_id);
    sizes.set(reference.reference_id, {
      reference,
      quantity: (prior?.quantity ?? 0) + group.quantity,
    });
  }
  return [...sizes.values()];
}
export function deviceCount(groups: Group[]) {
  return groups.reduce((total, group) => total + group.quantity, 0);
}

export function storageMode(input: Input, group: string) {
  const plans = input.site_constraints?.storage_groups;
  return (
    plans?.find((row) => row.network_group === group)?.mode ??
    (!plans?.length && input.include_storage ? "dedicated" : "none")
  );
}

export function networkGroupLabel(group: string, w: NetworkWords) {
  return group || w("默认网络组", "Default network group");
}
