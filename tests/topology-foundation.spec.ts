import { test, expect } from "@playwright/test";
import { scopedTopologyQuery } from "../apps/web/src/features/topology/query-scope";
import {
  safeTopologyReturnTo,
  topologySelection,
  topologySnapshotChange,
} from "../apps/web/src/features/topology/state-model";
import type { Source } from "../apps/web/src/features/topology/query";

test("view filters cannot replace authorized scope or pinned revision", () => {
  const scope: Source = {
    project_id: "project-a",
    scope_type: "project",
    cmdb_revision_id: "revision-a",
    stage: "planning",
  };
  const result = scopedTopologyQuery(scope, {
    project_id: "project-b",
    deployment_id: "deployment-b",
    cmdb_revision_id: "revision-b",
    stage: "installed",
    q: "switch",
    root_id: "rack-a",
  });
  expect(result).toMatchObject({
    project_id: "project-a",
    deployment_id: undefined,
    cmdb_revision_id: "revision-a",
    stage: "planning",
    q: "switch",
    root_id: "rack-a",
  });
});
test("selection survives URL roundtrip and return target stays in project", () => {
  const params = new URLSearchParams({
    selected: "asset-id",
    selected_kind: "asset",
    rack: "rack-id",
    port: "port-id",
    cable: "cable-id",
    revision: "revision-id",
  });
  expect(
    topologySelection(new URLSearchParams(params.toString())),
  ).toMatchObject({
    asset_id: "asset-id",
    rack_id: "rack-id",
    port_id: "port-id",
    cable_id: "cable-id",
  });
  expect(safeTopologyReturnTo("/projects/a/topology?view=cabling", "a")).toBe(
    "/projects/a/topology?view=cabling",
  );
  for (const target of [
    "https://example.com",
    "//example.com",
    "/projects/b/topology",
    "/projects/a/../b/topology",
    "/projects/a/%2e%2e/b/topology",
  ])
    expect(safeTopologyReturnTo(target, "a")).toBeNull();
});

test("network columns keep explicit roles without inferring a plane from names", async () => {
  const { networkViewModel } =
    await import("../apps/web/src/features/topology/network-view-model");
  const group = (label: string, role: string | null) => ({
    group_id: label,
    label,
    role,
    kind: "role_group" as const,
    ci_id: null,
    parent_group_id: null,
    asset_count: 1,
    rack_count: 0,
    location_state: "not_applicable" as const,
    expandable: true,
  });
  expect(
    networkViewModel({
      groups: [
        group("spine-leaf-roce-nvlink", null),
        group("IB adapters", "hca"),
        group("NVSwitch domain", "nvswitch"),
      ],
      boundary_groups: [],
      bundles: [],
    }).columns.map((column) => column.role),
  ).toEqual(["hca", "nvswitch", "unclassified"]);
});

test("location grouping uses captured ancestors and never names or boundary-only racks", async () => {
  const { locationClusters, compoundLocationLayout } =
    await import("../apps/web/src/features/topology/global-structure");
  type G = Parameters<typeof locationClusters>[0][number];
  const location = (
    group_id: string,
    kind: G["kind"],
    level: G["location_level"],
    parent: string | null,
  ): G => ({
    group_id,
    kind,
    location_level: level,
    parent_group_id: parent,
    label: group_id,
    ci_id: group_id,
    role: null,
    asset_count: 1,
    rack_count: kind === "rack" ? 1 : 0,
    location_state: "recorded",
    expandable: true,
  });
  const dc = location("dc", "location", "datacenter", null),
    pod = location("pod", "location", "pod", "dc");
  const rack = location("rack", "rack", "rack", "pod");
  const unknown = location("name-looks-like-pod", "rack", "rack", null);
  const result = locationClusters(
    [rack, unknown],
    [dc, pod, location("outside-window", "rack", "rack", "pod")],
  );
  expect(
    result.find((c) => c.id === "pod")?.racks.map((r) => r.group_id),
  ).toEqual(["rack"]);
  expect(
    result.find((c) => c.upperUnknown)?.racks.map((r) => r.group_id),
  ).toEqual([unknown.group_id]);
  const boxes = compoundLocationLayout(result, false);
  expect(boxes.find((box) => box.id === "pod")?.parentId).toBe(
    "location-frame:dc",
  );
});

test("network device lanes retain OOB roles and route through empty row gaps", async () => {
  const { networkTierRoute, networkViewModel } =
    await import("../apps/web/src/features/topology/network-view-model");
  expect(networkTierRoute(98, 124, 262, 324, false, 0)).toBe(
    "M 98 124 V 130 H 1024 V 318 H 262 V 324",
  );
  expect(networkTierRoute(172, 92, 336, 92, true, 0)).toBe(
    "M 172 92 H 180 V 130 H 1024 V 54 H 344 V 92 H 336",
  );
  const group = (role: string) => ({
    group_id: role,
    ci_id: role,
    label: role,
    role,
    kind: "device" as const,
    parent_group_id: null,
    asset_count: 1,
    rack_count: 0,
    location_state: "recorded" as const,
    expandable: false,
  });
  const model = networkViewModel({
    groups: [group("oob-leaf"), group("leaf switch"), group("oob-spine")],
    boundary_groups: [],
    bundles: [],
  });
  expect(model.columns.map((tier) => tier.role)).toEqual([
    "leaf switch",
    "oob-spine",
    "oob-leaf",
  ]);
  expect(model.positioned).toHaveLength(3);
});

test("typed network planes adapt roles without renaming canonical devices", async () => {
  const { networkViewModel, networkOverviewLayout } =
    await import("../apps/web/src/features/topology/network-view-model");
  type G = Parameters<typeof networkViewModel>[0]["groups"];
  const groups = [
    {
      group_id: "switch",
      ci_id: "switch",
      label: "do-not-infer-roce-from-name",
      role: "leaf switch",
      kind: "device",
      parent_group_id: null,
      asset_count: 1,
      rack_count: 0,
      location_state: "recorded",
      expandable: false,
    },
    {
      group_id: "host",
      ci_id: "host",
      label: "host",
      role: "GPU compute server",
      kind: "device",
      parent_group_id: null,
      asset_count: 1,
      rack_count: 0,
      location_state: "recorded",
      expandable: false,
    },
  ] as NonNullable<G>;
  type N = Parameters<typeof networkViewModel>[1];
  const inventory = [
    { asset: { ci_id: "switch", asset_type: "switch" } },
    { asset: { ci_id: "host", asset_type: "server" } },
  ] as N;
  const data = { groups, boundary_groups: [], bundles: [] };
  expect(
    networkViewModel(data, inventory, "infiniband").columns.map((v) => v.role),
  ).toEqual(["ib_switch", "ib_host"]);
  expect(
    networkViewModel(data, inventory, "out_of_band_management").columns.map(
      (v) => v.role,
    ),
  ).toEqual(["managed_endpoint"]);
  expect(groups[0].role).toBe("leaf switch");
  const a = networkOverviewLayout(groups, [], "unknown"),
    b = networkOverviewLayout([...groups].reverse(), [], "unknown");
  expect([...a.placements]).toEqual([...b.placements]);
});

test("snapshot switch retains display preferences but clears old scope and evidence references", () => {
  const params = new URLSearchParams({
    revision: "old",
    cmdb_revision: "legacy",
    release: "old-release",
    release_id: "old-alias",
    q: "gpu24",
    mode: "dual",
    face: "rear",
    root: "old-rack",
    rack: "old-rack",
    network: "old-plane",
    global_rack: "old-rack",
    network_group: "old-role-group",
    selected: "old-port",
    selected_kind: "port",
    port: "old-port",
    owner: "old-asset",
    cable: "old-cable",
    bundle: "old-bundle",
    member: "old-ref",
    member_root: "old-rack",
    row: "old-row",
    col: "old-column",
    bio_member_cursor: "old-cursor",
    global_rows_old: "old-position",
    stage: "installed",
    return_to: "/projects/a/topology/racks?revision=old",
  });
  const change = topologySnapshotChange(params, "new");
  for (const [key, value] of Object.entries(change)) {
    if (value === null) params.delete(key);
    else params.set(key, value);
  }
  expect(Object.fromEntries(params)).toEqual({
    revision: "new",
    q: "gpu24",
    mode: "dual",
    face: "rear",
    stage: "planning",
  });
});
