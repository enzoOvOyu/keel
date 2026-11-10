import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("Bulk retirement preserves success and retries only stale assets", async ({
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
  const stamp = new Date().toISOString(),
    suffix = randomUUID().slice(0, 8),
    assets = [];
  for (let i = 0; i < 2; i++) {
    const response = await context.request.post(base + "/api/v1/cmdb/assets", {
      headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
      data: {
        display_name: `Workbench ${suffix} ${i}`,
        asset_type: "server",
        fact_state: "planned",
        provenance: [
          {
            source_system: "manual",
            source_revision_id: "workbench-fixture",
            evidence_ref: "fixture:workbench",
            observed_at: stamp,
            received_at: stamp,
            authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
          },
        ],
      },
    });
    expect(response.status(), await response.text()).toBe(201);
    assets.push((await response.json()).data);
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(
    base + "/cmdb/assets?q=" + encodeURIComponent("Workbench " + suffix),
  );
  await page
    .getByRole("checkbox", { name: "选择本页设备", exact: true })
    .click();
  await page.getByRole("button", { name: "批量退役", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("button", { name: "确认退役" })).toBeDisabled();
  await dialog.getByRole("textbox").fill("工程设备退役，保留来源历史");
  const changed = await context.request.patch(
    base + "/api/v1/cmdb/assets/" + assets[1].asset_id,
    {
      headers: { "X-CSRF-Token": f.csrf, "If-Match": "1" },
      data: { display_name: "Concurrent retirement change" },
    },
  );
  expect(changed.status(), await changed.text()).toBe(200);
  await dialog.getByRole("button", { name: "确认退役" }).click();
  await expect(dialog.getByRole("status")).toContainText("1");
  await dialog
    .getByRole("button", { name: "重新读取失败项后编辑", exact: true })
    .click();
  await expect(
    dialog.getByText("Concurrent retirement change", { exact: true }),
  ).toBeVisible();
  await expect(dialog.getByRole("textbox")).toHaveValue(
    "工程设备退役，保留来源历史",
  );
  await dialog.getByRole("button", { name: "确认退役" }).click();
  await expect(
    dialog.getByRole("button", { name: "重新读取失败项后编辑" }),
  ).toHaveCount(0);
  for (const a of assets) {
    const current = (
      await (
        await context.request.get(base + "/api/v1/cmdb/assets/" + a.asset_id)
      ).json()
    ).data;
    expect(current.lifecycle_state).toBe("retired");
    expect(current.fact_state).toBe("planned");
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() =>
      page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    )
    .toBe(true);
});
