import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { bioFabricModel } from "../apps/web/src/features/topology/biofabric-model";
import type { components } from "../packages/api-client/src/schema";
type S = components["schemas"];
const uid = (n: number) =>
  `00000000-0000-4000-8000-${String(n).padStart(12, "0")}`;
function port(id: number): S["CmdbPort"] {
  return {
    ci_id: uid(id),
    port_id: uid(id),
    owner_asset_id: uid(99),
    component_id: null,
    name: "same-name",
    port_kind: "unknown",
    supported_speed_bps: [],
    configured_speed_bps: null,
    oper_speed_bps: null,
    fact_state: "planned",
    provenance: [],
  };
}
function member(
  id: number,
  a: S["CmdbPort"] | null,
  b: S["CmdbPort"] | null,
): S["TopologyConnectionMember"] {
  return {
    connection: {
      connection_id: uid(id),
      cable_id: uid(50),
      endpoint_a_id: a?.port_id ?? uid(97),
      endpoint_b_id: b?.port_id ?? uid(98),
      connection_kind: "physical",
      fact_state: "planned",
      verification_state: "unverified",
      valid_from: "2026-01-01T00:00:00Z",
      valid_to: null,
      recorded_from: "2026-01-01T00:00:00Z",
      recorded_to: null,
      revision: 1,
      provenance: [],
    },
    endpoint_a: a,
    endpoint_b: b,
    asset_a: null,
    asset_b: null,
    cable: null,
    integrity: a && b ? "complete" : "incomplete",
    details_deferred: true,
  };
}
function column(n: number): S["TopologyCableColumn"] {
  return {
    column_id: uid(50),
    cable_id: uid(50),
    connection_id: null,
    connection_count: n,
    member_count: Math.min(n, 4),
    members_partial: n > 4,
  };
}
test("BioFabric is indexed by Cable identity, preserves distinct same-name ports and never joins inconsistent pairs", () => {
  const m = bioFabricModel({
    items: [member(1, port(10), port(11)), member(2, port(10), port(12))],
    cable_columns: [column(2)],
  });
  expect(m.columns).toHaveLength(1);
  expect(m.rows).toHaveLength(3);
  expect(m.columns[0].coherent).toBe(false);
  expect(m.columns[0].members).toHaveLength(2);
  const reverse = bioFabricModel({
    items: [member(1, port(10), port(11)), member(2, port(11), port(10))],
    cable_columns: [column(2)],
  });
  expect(reverse.columns[0].coherent).toBe(true);
  expect(reverse.columns[0].endpoints).toHaveLength(2);
  const missing = bioFabricModel({
    items: [member(1, port(10), null)],
    cable_columns: [column(1)],
  });
  expect(missing.rows).toHaveLength(1);
  expect(missing.columns[0].endpoints).toEqual([uid(10)]);
  const partial = bioFabricModel({
    items: [member(1, port(10), port(11))],
    cable_columns: [column(8)],
  });
  expect(partial.columns[0].coherent).toBe(false);
});
test("real Cable window, sticky port labels, endpoint selection and exact column members", async ({
  page,
  context,
}, info) => {
  test.setTimeout(60000);
  test.skip(
    !process.env.TOPOLOGY_UI_FIXTURE,
    "read-only session fixture required",
  );
  const f = JSON.parse(
      fs.readFileSync(process.env.TOPOLOGY_UI_FIXTURE!, "utf8"),
    ),
    base = process.env.UI_BASE_URL || "http://localhost:5174";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const failed: string[] = [],
    errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("response", (r) => {
    if (r.url().includes("/api/v1/topology/") && r.status() >= 400)
      failed.push(r.url());
  });
  const reference = await context.request.get(
    `${base}/api/v1/topology/connections?` +
      new URLSearchParams({
        project_id: f.project_id,
        cmdb_revision_id: f.cmdb_revision_id,
        scope_type: "project",
        detail: "summary",
        limit: "24",
      }),
    { headers: { "X-Project-ID": f.project_id } },
  );
  expect(reference.status()).toBe(200);
  const inventory: S["TopologyConnections"] = await reference.json();
  const device = inventory.items
    .flatMap((m) => [m.asset_a, m.asset_b])
    .find((a) => a?.asset_type === "switch")!;
  const response = page.waitForResponse(
    (r) =>
      r.url().includes("/topology/connections?") &&
      new URL(r.url()).searchParams.get("view") === "cables",
  );
  await page.goto(
    `${base}/projects/${f.project_id}/topology/cabling?` +
      new URLSearchParams({
        revision: f.cmdb_revision_id,
        mode: "bio",
        owner: device.asset_id,
      }),
  );
  const data: S["TopologyConnections"] = await (await response).json();
  await expect(page.locator("[data-bio-cable]")).toHaveCount(
    data.cable_columns!.length,
  );
  expect(new Set(data.cable_columns!.map((c) => c.column_id)).size).toBe(
    data.cable_columns!.length,
  );
  expect(data.cable_columns!.length).toBeLessThanOrEqual(24);
  const label = page.locator(".bio-port-label").first(),
    before = (await label.boundingBox())!;
  await page.locator(".bio-index-scroll").evaluate((el) => {
    el.scrollLeft = 220;
  });
  await expect
    .poll(async () => Math.round((await label.boundingBox())!.x))
    .toBe(Math.round(before.x));
  const endpoint = page.locator("[data-bio-endpoint]").first(),
    id = await endpoint.getAttribute("data-bio-endpoint");
  await endpoint.click();
  await page.waitForURL((u) => u.searchParams.get("selected") === id);
  expect(new URL(page.url()).searchParams.get("owner")).toBe(device.asset_id);
  expect(new URL(page.url()).searchParams.get("port")).toBeNull();
  await expect(page.locator("[data-bio-cable]")).toHaveCount(
    data.cable_columns!.length,
  );
  const first = data.cable_columns![0];
  const selectedMembers = page.waitForResponse(
    (r) =>
      r.url().includes("/topology/connections?") &&
      new URL(r.url()).searchParams.get("cable_id") === first.cable_id &&
      new URL(r.url()).searchParams.get("view") === "connections",
  );
  await page.locator(`[data-bio-column="${first.column_id}"]`).click();
  const exact: S["TopologyConnections"] = await (await selectedMembers).json();
  expect(exact.coverage.total).toBe(first.connection_count);
  expect(
    exact.items.every((m) => m.connection.cable_id === first.cable_id),
  ).toBe(true);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.screenshot({
    path: info.outputPath("biofabric-fixed-1440.png"),
    animations: "disabled",
  });
  await page.reload();
  await expect(
    page.locator(`[data-bio-column="${first.column_id}"]`),
  ).toHaveClass(/active/);
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});
