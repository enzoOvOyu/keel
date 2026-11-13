import { test, expect } from "@playwright/test";
import fs from "node:fs";
import type { components } from "../packages/api-client/src/schema";
type S = components["schemas"];
test("cabling modes share exact members; physical trace and rack links preserve identities and revision", async ({
  page,
  context,
}, testInfo) => {
  test.setTimeout(120000);
  test.skip(
    !process.env.TOPOLOGY_UI_FIXTURE,
    "read-only project/session fixture required",
  );
  const f = JSON.parse(
    fs.readFileSync(process.env.TOPOLOGY_UI_FIXTURE!, "utf8"),
  );
  const base = process.env.UI_BASE_URL || "http://localhost:5174";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  expect(
    (await context.request.get(`${base}/api/v1/auth/session`)).status(),
  ).toBe(200);
  const root = `${base}/projects/${f.project_id}/topology`;
  const errors: string[] = [],
    failed: string[] = [],
    requests: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (r.url().includes("/api/v1/topology/")) requests.push(r.url());
  });
  page.on("response", (r) => {
    if (r.url().includes("/api/v1/topology/") && r.status() >= 400)
      failed.push(`${r.status()} ${r.url()}`);
  });
  await page.goto(`${root}/cabling?revision=${f.cmdb_revision_id}`);
  const cell = page.locator(".cabling-matrix .has-members").first();
  await cell.waitFor();
  await page.screenshot({
    path: testInfo.outputPath("cabling-1440.png"),
    animations: "disabled",
  });
  await cell.click();
  const memberRequest = await page.waitForResponse(
    (r) =>
      r.url().includes("/topology/connections?") &&
      r.url().includes("member_query_ref="),
  );
  const members: S["TopologyConnections"] = await memberRequest.json();
  expect(members.items.length).toBeGreaterThan(0);
  const member = members.items[0];
  const selectedRef = new URL(page.url()).searchParams.get("member");
  await page.getByRole("tab", { name: "BioFabric", exact: true }).click();
  await expect(
    page.getByRole("img", { name: "BioFabric", exact: true }),
  ).toBeVisible();
  expect(new URL(page.url()).searchParams.get("member")).toBe(selectedRef);
  await page.screenshot({
    path: testInfo.outputPath("biofabric-1440.png"),
    animations: "disabled",
  });
  const beforeInventory = requests.length;
  await page.getByRole("tab", { name: "Cable Inventory", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "链路追踪", exact: true }).first(),
  ).toBeVisible();
  expect(
    requests
      .slice(beforeInventory)
      .filter((url) => url.includes("/topology/matrix?")),
  ).toHaveLength(0);
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "导出范围", exact: true }).click();
  expect((await download).suggestedFilename()).toMatch(/\.csv$/);
  await page
    .getByRole("button", { name: "链路追踪", exact: true })
    .first()
    .click();
  await page.waitForURL((u) => u.pathname.endsWith("/topology/trace"));
  await page.locator("[data-trace-route]").waitFor();
  expect(new URL(page.url()).searchParams.get("port")).toBe(
    (member.endpoint_a ?? member.endpoint_b)!.port_id,
  );
  expect(new URL(page.url()).searchParams.get("revision")).toBe(
    f.cmdb_revision_id,
  );
  await expect(page.locator(".trace-station")).toHaveCount(3);
  await page.screenshot({
    path: testInfo.outputPath("trace-1440.png"),
    animations: "disabled",
  });
  await page.reload();
  await expect(page.locator(".trace-station")).toHaveCount(3);
  await page.getByRole("button", { name: "定位布线记录", exact: true }).click();
  await page.waitForURL((u) => u.pathname.endsWith("/topology/cabling"));
  expect(new URL(page.url()).searchParams.get("connection")).toBe(
    member.connection.connection_id,
  );
  await expect(
    page.getByRole("button", { name: "链路追踪", exact: true }),
  ).toHaveCount(1);
  await page.getByRole("link", { name: "返回上一工作区", exact: true }).click();
  await page.waitForURL((u) => u.pathname.endsWith("/topology/trace"));
  await page.locator(".trace-location-strip").waitFor();
  const rackLink = page
    .locator(".trace-location-strip")
    .getByRole("button")
    .filter({ has: page.locator("svg.lucide-arrow-up-right") })
    .first();
  await rackLink.click();
  await page.waitForURL((u) => u.pathname.endsWith("/topology/racks"));
  expect(new URL(page.url()).searchParams.get("revision")).toBe(
    f.cmdb_revision_id,
  );
  await page.getByRole("link", { name: "返回上一工作区", exact: true }).click();
  await page.waitForURL((u) => u.pathname.endsWith("/topology/trace"));
  await page.locator("[data-trace-route]").waitFor();
  await expect(page.locator(".trace-station")).toHaveCount(3);
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.screenshot({
    path: testInfo.outputPath("trace-1920.png"),
    animations: "disabled",
  });
  await page.goto(`${root}/cabling?revision=${f.cmdb_revision_id}`);
  await page.locator(".cabling-matrix .has-members").first().waitFor();
  await page.screenshot({
    path: testInfo.outputPath("cabling-1920.png"),
    animations: "disabled",
  });
  await page.getByRole("tab", { name: "Port Panel", exact: true }).click();
  await page.getByRole("combobox", { name: "设备", exact: true }).click();
  await page
    .getByRole("combobox", { name: "查找设备 / SN", exact: true })
    .fill(member.asset_a!.display_name);
  await page
    .getByRole("option", { name: member.asset_a!.display_name, exact: true })
    .click();
  await page.locator(".cabling-port").first().waitFor();
  await page.locator(".cabling-port").first().click();
  await expect(
    page.getByRole("button", { name: "链路追踪", exact: true }).first(),
  ).toBeVisible();
  await page.screenshot({
    path: testInfo.outputPath("ports-1920.png"),
    animations: "disabled",
  });
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test("query windows, exact Cable/Port filters and trace origin stay scoped to the captured revision", async ({
  context,
}) => {
  test.skip(
    !process.env.TOPOLOGY_UI_FIXTURE,
    "read-only project/session fixture required",
  );
  const f = JSON.parse(
    fs.readFileSync(process.env.TOPOLOGY_UI_FIXTURE!, "utf8"),
  );
  const base = process.env.UI_BASE_URL || "http://localhost:5174";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const query = {
    project_id: f.project_id,
    cmdb_revision_id: f.cmdb_revision_id,
    scope_type: "project",
    stage: "planning",
    detail: "summary",
  };
  const headers = { "X-Project-ID": f.project_id };
  const url = (path: string, values: Record<string, string> = {}) =>
    `${base}/api/v1/topology/${path}?${new URLSearchParams({ ...query, ...values })}`;
  const firstResponse = await context.request.get(
    url("matrix", {
      axes: "server_switch",
      row_limit: "1",
      column_limit: "4",
      order_by: "position",
    }),
    { headers },
  );
  expect(firstResponse.status()).toBe(200);
  const first: S["TopologyMatrix"] = await firstResponse.json();
  expect(first.coverage.included + first.coverage.excluded).toBe(
    first.coverage.total,
  );
  expect(first.rows?.items[0].sort_key).toBeDefined();
  if (first.rows?.next_cursor) {
    const next = await context.request.get(
      url("matrix", {
        axes: "server_switch",
        row_limit: "1",
        column_limit: "4",
        order_by: "position",
        row_cursor: first.rows.next_cursor,
      }),
      { headers },
    );
    expect(next.status()).toBe(200);
    const second: S["TopologyMatrix"] = await next.json();
    expect(second.rows?.items[0].id).not.toBe(first.rows.items[0].id);
    expect(second.columns).toEqual(first.columns);
    expect(second.context.cmdb_revision).toEqual(first.context.cmdb_revision);
    const mismatch = await context.request.get(
      url("matrix", {
        axes: "server_switch",
        row_limit: "1",
        column_limit: "4",
        order_by: "name",
        row_cursor: first.rows.next_cursor,
      }),
      { headers },
    );
    expect(mismatch.status()).toBe(409);
  }
  const inventoryResponse = await context.request.get(
    url("connections", { limit: "1" }),
    { headers },
  );
  expect(inventoryResponse.status()).toBe(200);
  const inventory: S["TopologyConnections"] = await inventoryResponse.json(),
    member = inventory.items[0],
    port = member.endpoint_a ?? member.endpoint_b;
  expect(port).toBeTruthy();
  const portResponse = await context.request.get(
    url("connections", {
      view: "ports",
      asset_id: port!.owner_asset_id,
      port_id: port!.port_id,
      limit: "1",
    }),
    { headers },
  );
  expect(portResponse.status()).toBe(200);
  const ports: S["TopologyConnections"] = await portResponse.json();
  expect(ports.ports?.map((p) => p.port_id)).toEqual([port!.port_id]);
  const connections = await context.request.get(
    url("connections", { port_id: port!.port_id, limit: "1" }),
    { headers },
  );
  expect((await connections.json()).coverage.total).toBe(
    ports.port_summaries?.[0].connection_count,
  );
  if (member.cable) {
    const cableResponse = await context.request.get(
      url("connections", { cable_id: member.cable.cable_id, limit: "25" }),
      { headers },
    );
    expect(cableResponse.status()).toBe(200);
    const cable: S["TopologyConnections"] = await cableResponse.json();
    expect(cable.items.length).toBeGreaterThan(0);
    expect(
      cable.items.every((m) => m.cable?.cable_id === member.cable!.cable_id),
    ).toBe(true);
  }
  const session = await (
    await context.request.get(`${base}/api/v1/auth/session`)
  ).json();
  const traceResponse = await context.request.post(url("trace"), {
    headers: { ...headers, "X-CSRF-Token": session.csrf_token },
    data: {
      mode: "physical",
      from_port_id: port!.port_id,
      candidate_connection_id: member.connection.connection_id,
    },
  });
  expect(traceResponse.status()).toBe(200);
  const trace: S["TopologyTrace"] = await traceResponse.json();
  expect(trace.origin?.port.port_id).toBe(port!.port_id);
  expect(trace.origin?.asset.asset_id).toBe(port!.owner_asset_id);
  expect(trace.context.cmdb_revision.revision_id).toBe(f.cmdb_revision_id);
  expect(trace.items.map((m) => m.connection.connection_id)).toEqual([
    member.connection.connection_id,
  ]);
  const absent = "00000000-0000-4000-8000-000000000001";
  const missing = await context.request.post(url("trace"), {
    headers: { ...headers, "X-CSRF-Token": session.csrf_token },
    data: { mode: "physical", from_port_id: absent },
  });
  expect(missing.status()).toBe(404);
  const wrongProject = await context.request.get(
    url("connections", { project_id: absent }),
    { headers },
  );
  expect(wrongProject.status()).toBe(404);
});
