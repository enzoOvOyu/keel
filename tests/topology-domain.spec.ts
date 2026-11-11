import { test, expect } from "@playwright/test";
import {
  fixture,
  occupiedU,
  members,
  endpoint,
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
