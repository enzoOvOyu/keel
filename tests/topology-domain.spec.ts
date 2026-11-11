import { test, expect } from "@playwright/test";
import {
  fixture,
  occupiedU,
  members,
  endpoint,
  connectionMatrix,
  between,
} from "../apps/web/src/features/topology/model";
test("topology fixture keeps exact cross-view identity and incomplete evidence", () => {
  const s = fixture();
  expect(s.devices).toHaveLength(42);
  expect(s.cables).toHaveLength(81);
  for (const c of s.cables) {
    expect(endpoint(s, c.a).device).toBeTruthy();
    if (c.b) expect(endpoint(s, c.b).device).toBeTruthy();
    expect(c.fact_state).toBe("planned");
    expect(c.verification_state).toBe("unverified");
  }
  expect(s.cables.filter((c) => !c.b)).toHaveLength(1);
  const server = s.devices.find((d) => d.device_role === "compute")!,
    leaf = s.devices.find((d) => d.device_role === "leaf")!;
  expect(
    members(s, server.asset_id, leaf.asset_id).map((c) => c.cable_id),
  ).toEqual([s.cables[0].cable_id, s.cables[1].cable_id]);
  expect(members(s, server.asset_id)).toHaveLength(3);
});
test("rack capacity uses interval union, retains half U and ignores invalid ranges", () => {
  const s = fixture(),
    r = s.racks[0],
    d = s.devices.find(
      (d) => d.rack_id === r.rack_id && d.device_role === "compute",
    )!;
  expect(occupiedU(r, s.devices)).toBe(28);
  expect(
    occupiedU(r, [...s.devices, { ...d, asset_id: "duplicate-interval" }]),
  ).toBe(28);
  expect(
    occupiedU(r, [
      {
        ...d,
        placement: { u_start: 1, u_height: 0.5, mounting_face: "front" },
      },
      { ...d, placement: { u_start: 52, u_height: 2, mounting_face: "front" } },
    ]),
  ).toBe(0.5);
});

test("matrix preserves exact members across A/B reversal, rack aggregation and exclusions", () => {
  const s = fixture();
  const reversed = s.cables.map((c) => (c.b ? { ...c, a: c.b, b: c.a } : c));
  const matrix = connectionMatrix(s, s.cables, "rackLeaf");
  const reverseMatrix = connectionMatrix(s, reversed, "rackLeaf");
  expect(matrix.included).toBe(64);
  expect(matrix.left).toHaveLength(8);
  expect(reverseMatrix.left).toEqual(matrix.left);
  for (const a of matrix.left)
    for (const b of matrix.right) {
      expect(
        reverseMatrix.members(a.id, b.id).map((c) => c.connection_id),
      ).toEqual(matrix.members(a.id, b.id).map((c) => c.connection_id));
    }
  expect(connectionMatrix(s, s.cables, "spines").included).toBe(16);
  const cable = s.cables[0],
    a = endpoint(s, cable.a).device!,
    b = endpoint(s, cable.b).device!;
  expect(
    between(
      s,
      { ...cable, a: cable.b!, b: cable.a },
      (d) => d.asset_id === a.asset_id,
      (d) => d.asset_id === b.asset_id,
    ),
  ).toBe(true);
  expect(
    matrix.included + connectionMatrix(s, s.cables, "spines").included,
  ).toBe(s.cables.length - 1);
});
