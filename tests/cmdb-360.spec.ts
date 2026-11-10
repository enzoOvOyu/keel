import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("Asset 360 history uses real changes and explicit unknown valid time", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "isolated fixture required");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  if (!/^keel_cmdb_ui_[a-f0-9]+$/.test(f.database))
    throw Error("isolated database required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const now = new Date().toISOString();
  const made = await context.request.post(base + "/api/v1/cmdb/assets", {
    headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
    data: {
      display_name: "360 history fixture",
      asset_type: "server",
      fact_state: "planned",
      provenance: [
        {
          source_system: "manual",
          source_revision_id: "360-fixture",
          evidence_ref: "fixture:360",
          observed_at: now,
          received_at: now,
          authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
        },
      ],
    },
  });
  expect(made.status(), await made.text()).toBe(201);
  const a = (await made.json()).data;
  const changed = await context.request.patch(
    base + "/api/v1/cmdb/assets/" + a.asset_id,
    {
      headers: { "X-CSRF-Token": f.csrf, "If-Match": "1" },
      data: { display_name: "360 changed fixture" },
    },
  );
  expect(changed.status()).toBe(200);
  const read = await context.request.get(
    base + "/api/v1/cmdb/assets/" + a.asset_id + "/360",
  );
  expect(read.status(), await read.text()).toBe(200);
  expect((await read.json()).sections.history.items).toHaveLength(2);
  await page.goto(base + "/cmdb/assets/" + a.asset_id);
  await expect(
    page.getByRole("region", { name: "工程结构摘要", exact: true }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "历史与来源", exact: true }).click();
  await expect(
    page.getByRole("cell", {
      name: "更新基础信息 display_name, device_subtype",
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "未记录", exact: true }),
  ).toHaveCount(2);
  await expect(
    page.getByText("尚无来源记录。规划资产可先建立，后续逐步富化。", {
      exact: true,
    }),
  ).toBeVisible();
  await page.reload();
  await expect(
    page.getByRole("tab", { name: "历史与来源", exact: true }),
  ).toHaveAttribute("data-state", "active");
  await page.screenshot({ path: "/tmp/keel-360-desktop.png", fullPage: true });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({ path: "/tmp/keel-360-mobile.png", fullPage: true });
});
