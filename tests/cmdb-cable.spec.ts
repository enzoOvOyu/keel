import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("Cable specifications preserve planned and observed profiles", async ({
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
  const stamp = new Date().toISOString();
  const response = await context.request.post(base + "/api/v1/cmdb/assets", {
    headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
    data: {
      display_name: "Cable browser fixture",
      asset_type: "cable",
      fact_state: "planned",
      provenance: [
        {
          source_system: "manual",
          source_revision_id: "cable-browser",
          evidence_ref: "fixture:cable",
          observed_at: stamp,
          received_at: stamp,
          authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
        },
      ],
    },
  });
  expect(response.status(), await response.text()).toBe(201);
  const asset = (await response.json()).data;
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + "/cmdb/assets/" + asset.ci_id);
  const section = page.getByRole("region", { name: "线缆规格", exact: true });
  await section
    .getByRole("button", { name: "登记 / 更正规格", exact: true })
    .click();
  let dialog = page.getByRole("dialog");
  await dialog.getByLabel("线缆类型", { exact: true }).fill("DAC");
  await dialog.getByLabel("介质类型", { exact: true }).fill("copper");
  await dialog.getByLabel("A 端连接器", { exact: true }).fill("QSFP");
  await dialog.getByLabel("B 端连接器", { exact: true }).fill("QSFP");
  await dialog.getByLabel("长度（mm，可选）", { exact: true }).fill("2000");
  await dialog
    .getByLabel("来源证据", { exact: true })
    .fill("fixture:cable-plan");
  await dialog.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  await expect(section.getByText("2000", { exact: true })).toBeVisible();
  await section.getByRole("combobox").click();
  await page.getByRole("option", { name: "观测", exact: true }).click();
  await section
    .getByRole("button", { name: "登记 / 更正规格", exact: true })
    .click();
  dialog = page.getByRole("dialog");
  await expect(
    dialog.getByLabel("长度（mm，可选）", { exact: true }),
  ).toHaveValue("");
  await dialog.getByLabel("线缆类型", { exact: true }).fill("DAC");
  await dialog
    .getByLabel("来源证据", { exact: true })
    .fill("fixture:cable-observation");
  await dialog.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  await expect(
    section.getByText("未知", { exact: true }).first(),
  ).toBeVisible();
  await page.reload();
  await expect(section.getByText("DAC", { exact: true })).toBeVisible();
  await page.screenshot({
    path: "/tmp/keel-cable-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({ path: "/tmp/keel-cable-mobile.png", fullPage: true });
});
