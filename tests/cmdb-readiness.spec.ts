import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { createHash } from "node:crypto";

test("Five CMDB workspaces use real data, preserve navigation and recover errors", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "isolated scale fixture required");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  if (!/^keel_cmdb_ui_[a-f0-9]+$/.test(f.database))
    throw Error("isolated fixture required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const raw = createHash("md5").update("cmdb-perf-asset-1").digest("hex");
  const id = [
    raw.slice(0, 8),
    raw.slice(8, 12),
    raw.slice(12, 16),
    raw.slice(16, 20),
    raw.slice(20),
  ].join("-");
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  for (const [path, title] of [
    ["/cmdb/overview", "资产总览"],
    ["/cmdb/assets?q=Perf%20server%20000001", "资产清单"],
    ["/cmdb/assets/" + id, "Perf server 000001"],
    ["/cmdb/models?catalog_scope=global", "型号目录"],
    ["/cmdb/relationships?asset_id=" + id, "关系与位置"],
  ]) {
    await page.setViewportSize({ width: 1440, height: 1000 });
    await page.goto(base + path);
    await expect(
      page.getByRole("heading", { name: title, exact: true, level: 1 }),
    ).toBeVisible();
    await expect(page.locator("main [data-slot=skeleton]")).toHaveCount(0);
    if (path.includes("relationships"))
      await expect(
        page.getByText("Synthetic GPU 1", { exact: true }),
      ).toBeVisible();
    await page.reload();
    await expect(
      page.getByRole("heading", { name: title, exact: true, level: 1 }),
    ).toBeVisible();
    await page.setViewportSize({ width: 390, height: 844 });
    await expect
      .poll(() =>
        page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
      )
      .toBe(true);
  }
  await page.goto(base + "/cmdb/assets?q=unmatched-readiness-query");
  await expect(page.getByText("没有匹配的资产", { exact: true })).toBeVisible();
  await page.route(
    "**/api/v1/cmdb/assets?**",
    (route) =>
      route.fulfill({
        status: 503,
        contentType: "application/json",
        body: JSON.stringify({
          code: "TEST_TEMPORARY_FAILURE",
          message: "Temporary fixture failure",
          request_id: "fixture",
          details: {},
        }),
      }),
    { times: 1 },
  );
  await page.goto(base + "/cmdb/assets?q=Perf%20server%20000001");
  await expect(
    page.getByRole("button", { name: "重试", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "重试", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "Perf server 000001", exact: true }),
  ).toBeVisible();
  expect(errors).toEqual([]);
});
