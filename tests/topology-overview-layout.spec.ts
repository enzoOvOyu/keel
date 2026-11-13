import { test, expect } from "@playwright/test";
import {
  networkRoleLayout,
  rackMapLayout,
} from "../apps/web/src/features/topology/overview-layout";
import type { components } from "../packages/api-client/src/schema";
type S = components["schemas"];
const group = (id: string, role: string, type: string) =>
  ({
    group_id: id,
    kind: "role_group",
    label: role,
    role,
    asset_type: type,
    asset_count: 8,
    rack_count: 2,
    ci_id: null,
    parent_group_id: null,
    expandable: true,
  }) as S["TopologyGroup"];
const bundle = (id: string, source: string, target: string, media: string) =>
  ({
    bundle_id: id,
    source_group_id: source,
    target_group_id: target,
    internal: false,
    network_scope: "purpose:storage",
    fact_state: "planned",
    media_type: media,
    technology: "ethernet",
    connection_count: 24,
    cable_count: 24,
    member_query_ref: `ref-${id}`,
  }) as S["TopologyBundle"];
test("role layout retains non-Spine–Leaf identities and separates semantic categories", () => {
  const groups = [
    group("storage", "storage server", "server"),
    group("fabric", "IB switch", "switch"),
    group("same-role", "storage server", "storage"),
  ];
  const bundles = [
    bundle("fiber", "fabric", "storage", "fiber"),
    bundle("copper", "fabric", "storage", "copper"),
  ];
  const a = networkRoleLayout(groups, bundles),
    b = networkRoleLayout([...groups].reverse(), bundles);
  expect(a.roles.map((r) => r.key)).toEqual(b.roles.map((r) => r.key));
  expect(a.roles.flatMap((r) => r.items.map((g) => g.group_id)).sort()).toEqual(
    groups.map((g) => g.group_id).sort(),
  );
  expect(a.edges.map((e) => e.bundle.member_query_ref).sort()).toEqual(
    bundles.map((b) => b.member_query_ref).sort(),
  );
  expect(new Set(a.edges.map((e) => `${e.x}:${e.y}`)).size).toBe(2);
  expect(a.edges.every((e) => !/[CQ]/.test(e.path))).toBe(true);
  expect(a.roles.some((r) => r.role?.includes("Spine"))).toBe(false);
});
test("location presentation retains unknown location rather than fabricating parent groups", () => {
  const groups = [
    { ...group("rack:x", "rack", "rack"), kind: "rack" as const },
    { ...group("unplaced", "", "server"), kind: "unplaced" as const },
  ];
  const model = rackMapLayout(groups, 1000);
  expect(model.items.map((i) => i.group.group_id)).toEqual([
    "rack:x",
    "unplaced",
  ]);
  expect(
    model.items.every((i) => Number.isFinite(i.x) && Number.isFinite(i.y)),
  ).toBe(true);
  expect(rackMapLayout(groups, 1000)).toEqual(model);
});
