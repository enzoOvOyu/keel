import { test, expect } from "@playwright/test";
import { scopedTopologyQuery } from "../apps/web/src/features/topology/query-scope";
import {
  safeTopologyReturnTo,
  topologySelection,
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

test("network orthogonal routing stays in corridors and bypasses skipped tiers", async () => {
  const { networkBundleRoute } =
    await import("../apps/web/src/features/topology/network-view-model");
  // Nodes occupy x=24..234, 394..604, 764..974. Center anchor y=110.
  expect(networkBundleRoute(234, 110, 394, 198, false, false)).toBe(
    "M 234 110 H 314 V 198 H 394",
  );
  expect(networkBundleRoute(234, 110, 764, 110, false, true)).toBe(
    "M 234 110 H 274 V -24 H 724 V 110 H 764",
  );
  expect(networkBundleRoute(234, 110, 234, 286, true, false)).toBe(
    "M 234 110 H 274 V 286 H 234",
  );
  expect(networkBundleRoute(234, 110, 394, 198, false, false, 1)).not.toEqual(
    networkBundleRoute(234, 110, 394, 198, false, false, 0),
  );
});
