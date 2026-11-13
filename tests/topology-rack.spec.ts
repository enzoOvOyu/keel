import { test, expect, type Page, type BrowserContext } from "@playwright/test";
import fs from "node:fs";
import type { components } from "../packages/api-client/src/schema";
type S = components["schemas"];
type Fixture = { token: string; project_id: string; cmdb_revision_id: string };
const base = process.env.UI_BASE_URL || "http://localhost:5174";
test.use({
  launchOptions: {
    args: ["--use-angle=swiftshader", "--enable-unsafe-swiftshader"],
  },
});
async function setup(page: Page, context: BrowserContext) {
  test.skip(
    !process.env.TOPOLOGY_UI_FIXTURE,
    "read-only project/session fixture required",
  );
  const f: Fixture = JSON.parse(
    fs.readFileSync(process.env.TOPOLOGY_UI_FIXTURE!, "utf8"),
  );
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const root = `${base}/projects/${f.project_id}/topology/racks`;
  const route = (params: Record<string, string> = {}) =>
    root +
    "?" +
    new URLSearchParams({ revision: f.cmdb_revision_id, ...params });
  const response = await context.request.get(
    base +
      "/api/v1/topology/subgraph?" +
      new URLSearchParams({
        project_id: f.project_id,
        cmdb_revision_id: f.cmdb_revision_id,
        scope_type: "project",
        stage: "planning",
        view: "racks",
        limit: "24",
      }),
    { headers: { "X-Project-ID": f.project_id } },
  );
  expect(response.status()).toBe(200);
  const gallery: S["TopologySubgraph"] = await response.json();
  return { f, route, racks: gallery.rack_summaries ?? [] };
}

test("rack history, draft persistence, dual-side selection and actual endpoint navigation", async ({
  page,
  context,
}, testInfo) => {
  test.setTimeout(120000);
  const { f, route, racks } = await setup(page, context),
    serverRack = [...racks]
      .sort((a, b) =>
        a.name.localeCompare(b.name, undefined, { numeric: true }),
      )
      .find((r) => r.server_count > 0)!;
  expect(serverRack).toBeTruthy();
  const failures: string[] = [],
    errors: string[] = [],
    writes: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("response", (r) => {
    if (r.url().includes("/api/v1/topology/") && r.status() >= 400)
      failures.push(`${r.status()} ${r.url()}`);
  });
  page.on("request", (r) => {
    if (r.url().includes("/api/v1/cmdb/") && r.method() !== "GET")
      writes.push(r.url());
  });
  await page.goto(route({ mode: "gallery" }));
  await page.locator("[data-rack-gallery]").first().waitFor();
  const search = page.getByRole("textbox", { name: /搜索机柜/ });
  await search.fill(serverRack.name);
  await page.waitForURL(
    (u) => u.searchParams.get("rack_q") === serverRack.name,
  );
  await page.goBack();
  await expect(search).toHaveValue("");
  // Let the old debounce interval elapse: it must not overwrite browser Back.
  await page.waitForTimeout(350);
  expect(new URL(page.url()).searchParams.get("rack_q")).toBeNull();

  await page.goto(route({ mode: "front" }));
  await page.locator("[data-rack-tree]").first().waitFor();
  const asset = await page
    .locator("[data-rack-tree]")
    .first()
    .getAttribute("data-rack-tree");
  const device = page.locator(`g[data-rack-asset="${asset}"]`).first(),
    before = Number(await device.getAttribute("data-u"));
  await page.getByRole("button", { name: "安装草稿", exact: true }).click();
  await page.getByRole("button", { name: "上移0.5U", exact: true }).click();
  await expect(device).toHaveAttribute("data-u", String(before + 0.5));
  await device.locator(".sr-device-body").click();
  await page.waitForURL(
    (u) => u.searchParams.get("rack") === serverRack.rack_id,
  );
  await expect(device).toHaveAttribute("data-u", String(before + 0.5));
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await page.getByRole("button", { name: "撤销", exact: true }).click();
  await expect(device).toHaveAttribute("data-u", String(before));
  await expect(
    page.getByRole("button", { name: "保存草稿", exact: true }),
  ).toBeEnabled();
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await page.reload();
  await expect(
    page.locator(`g[data-rack-asset="${asset}"]`).first(),
  ).toHaveAttribute("data-u", String(before), { timeout: 30000 });
  const staleOwner = await page
    .locator("[data-rack-tree]")
    .nth(1)
    .getAttribute("data-rack-tree");
  await page.goto(
    route({
      rack: serverRack.rack_id,
      mode: "front",
      selected: asset!,
      selected_kind: "asset",
      owner: staleOwner!,
    }),
  );
  await expect(
    page.locator(`g[data-rack-asset="${asset}"]`).first(),
  ).toHaveAttribute("aria-pressed", "true", { timeout: 30000 });
  const draftKey = `keel.topology.rack-draft.${f.project_id}.${f.cmdb_revision_id}.${serverRack.rack_id}`;
  await page.evaluate((key) => localStorage.setItem(key, "null"), draftKey);
  await page.reload();
  await page.locator("[data-rack-tree]").first().waitFor();
  await page.getByRole("button", { name: "安装草稿", exact: true }).click();
  await page
    .locator(`g[data-rack-asset="${asset}"]`)
    .first()
    .locator(".sr-device-body")
    .click();
  await expect(
    page.getByRole("button", { name: "撤销", exact: true }),
  ).toBeDisabled();
  await page.getByRole("tab", { name: "双面", exact: true }).click();
  await expect(page.locator("[data-rack-side]")).toHaveCount(2);
  await page
    .locator(
      `[data-rack-side="rear"] g[data-rack-asset="${asset}"] .sr-device-body`,
    )
    .click();
  await expect(
    page.getByRole("tab", { name: "端接", exact: true }),
  ).toHaveAttribute("aria-selected", "true");
  await page.getByRole("button", { name: "安装草稿", exact: true }).click();
  const information = page.getByRole("complementary", {
    name: "查看详情",
    exact: true,
  });
  for (const name of ["资产", "组成", "安装", "容量", "电力", "依据", "端接"]) {
    await information.getByRole("tab", { name, exact: true }).click();
    await expect(
      information.getByRole("tab", { name, exact: true }),
    ).toHaveAttribute("aria-selected", "true");
    await expect(information.locator('[data-slot="skeleton"]')).toHaveCount(0, {
      timeout: 30000,
    });
    await expect(information.getByRole("alert")).toHaveCount(0);
  }
  await page.locator("button[data-rack-port]").first().waitFor();
  await page
    .locator("button[data-rack-port]")
    .filter({ hasText: /OSFP/ })
    .first()
    .click();
  await page.locator("[data-rack-connection]").waitFor();
  const connection = await page
    .locator("[data-rack-connection]")
    .getAttribute("data-rack-connection");
  await page.locator("[data-rack-connection]").press("Enter");
  await page.waitForURL(
    (u) => u.searchParams.get("selected_kind") === "connection",
  );
  expect(new URL(page.url()).searchParams.get("selected")).toBe(connection);
  await page.locator(".sr-remote-endpoint").click();
  await page.waitForURL(
    (u) => u.searchParams.get("rack") !== serverRack.rack_id,
  );
  const remotePort = new URL(page.url()).searchParams.get("port");
  await page.locator("button[data-rack-port]").first().waitFor();
  const portPages = page.getByRole("group", {
    name: "登记端口分页",
    exact: true,
  });
  await portPages.waitFor({ timeout: 30000 });
  await portPages.getByRole("button", { name: "下一页", exact: true }).click();
  await page.waitForURL((u) => !!u.searchParams.get("port_cursor"));
  expect(new URL(page.url()).searchParams.get("port")).toBe(remotePort);
  await expect(page.locator("[data-rack-connection]")).toHaveAttribute(
    "data-rack-connection",
    connection!,
  );
  await portPages
    .getByRole("button", { name: "重置视图", exact: true })
    .click();
  await page.waitForURL((u) => !u.searchParams.get("port_cursor"));
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "导出 SVG", exact: true }).click();
  expect((await download).suggestedFilename()).toMatch(/\.svg$/);
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.screenshot({
    path: testInfo.outputPath("rack-1920.png"),
    timeout: 30000,
    animations: "disabled",
  });
  await page.getByRole("button", { name: "追踪", exact: true }).first().click();
  await page.waitForURL((u) => u.pathname.endsWith("/topology/trace"));
  expect(new URL(page.url()).searchParams.get("port")).toBe(remotePort);
  const neighbor = [...racks]
    .sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }))
    .find((r) => r.rack_id !== serverRack.rack_id && r.device_count > 0)!;
  await page.goto(route({ mode: "front", rack: serverRack.rack_id }));
  const objectSearch = page.getByRole("textbox", {
    name: "柜内对象",
    exact: true,
  });
  await objectSearch.waitFor();
  await objectSearch.fill("no-device-matches-this-search");
  await page.getByRole("button", { name: neighbor.name, exact: true }).click();
  await page.waitForURL((u) => u.searchParams.get("rack") === neighbor.rack_id);
  await expect(objectSearch).toHaveValue("");
  await page.locator("[data-rack-tree]").first().waitFor();
  expect(writes).toEqual([]);
  expect(errors).toEqual([]);
  expect(failures).toEqual([]);
});

test("no racks reaches an empty state, and failed authorized queries expose errors", async ({
  page,
  context,
}) => {
  const { route } = await setup(page, context);
  await context.route("**/api/v1/topology/subgraph?**", async (r) => {
    const response = await r.fetch();
    const data = await response.json();
    if (new URL(r.request().url()).searchParams.get("view") === "racks") {
      data.rack_summaries = [];
      data.nodes = [];
      data.has_more = false;
      data.next_cursor = null;
      data.coverage = {
        total: 0,
        included: 0,
        excluded: 0,
        visible: 0,
        unit: "rack",
        partial: false,
      };
    }
    await r.fulfill({ response, json: data });
  });
  await page.goto(route());
  await expect(
    page.getByText("当前项目尚未登记机柜", { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByTestId("rack-workspace").locator('[data-slot="skeleton"]'),
  ).toHaveCount(0);
  await context.unroute("**/api/v1/topology/subgraph?**");
  await context.route("**/api/v1/topology/**", (r) =>
    r.fulfill({
      status: 403,
      json: {
        code: "FORBIDDEN",
        message: "Rack permission regression fixture",
      },
    }),
  );
  await page.reload();
  await expect(page.getByRole("alert").first()).toBeVisible();
  await expect(
    page.getByTestId("rack-workspace").locator('[data-slot="skeleton"]'),
  ).toHaveCount(0);
});

test.describe("Rack Room high DPI", () => {
  test.use({
    deviceScaleFactor: 2,
  });
  test("canvas CSS size, selection URL and camera scene remain consistent", async ({
    page,
    context,
  }, testInfo) => {
    test.setTimeout(90000);
    const { route, racks } = await setup(page, context);
    const target = [...racks].sort((a, b) =>
      a.name.localeCompare(b.name, undefined, { numeric: true }),
    )[1];
    await page.goto(route({ mode: "room" }));
    const canvas = page.locator("canvas");
    await canvas.waitFor();
    const sizing = await canvas.evaluate((el) => ({
      css: el.getBoundingClientRect().width,
      host: el.parentElement!.clientWidth,
      buffer: el.width,
      dpr: devicePixelRatio,
    }));
    expect(sizing.dpr).toBe(2);
    expect(sizing.css).toBeCloseTo(sizing.host, 0);
    expect(sizing.buffer).toBeCloseTo(sizing.host * 2, 0);
    const handle = await canvas.elementHandle();
    await page.getByRole("button", { name: target.name, exact: true }).click();
    await page.waitForURL((u) => u.searchParams.get("rack") === target.rack_id);
    await expect(
      page.getByRole("heading", { name: target.name, exact: true }),
    ).toBeVisible();
    expect(await handle!.evaluate((el) => el.isConnected)).toBe(true);
    await page.reload();
    await canvas.waitFor();
    await expect(
      page.getByRole("heading", { name: target.name, exact: true }),
    ).toBeVisible();
    await page.screenshot({ path: testInfo.outputPath("rack-room-dpr2.png") });
    await page.getByRole("button", { name: "空间工作台", exact: true }).click();
    await expect(page.getByTestId("rack-spatial-workspace")).toBeVisible();
    await expect(canvas).toHaveCount(0);
  });
});
