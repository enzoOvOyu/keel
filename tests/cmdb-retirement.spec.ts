import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("Asset retirement preserves identity and exposes decision history", async ({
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
  const suffix = randomUUID(),
    evidence = "fixture:arrival:" + suffix,
    now = new Date().toISOString();
  const post = async (path: string, data: unknown, status: number) => {
    const response = await context.request.post(base + "/api/v1" + path, {
      headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
      data,
    });
    expect(response.status(), await response.text()).toBe(status);
    return response.json();
  };
  const a = (
    await post(
      "/cmdb/assets",
      {
        display_name: "Planned identity " + suffix.slice(0, 8),
        asset_type: "server",
        fact_state: "planned",
        provenance: [
          {
            source_system: "manual",
            source_revision_id: "arrival-plan",
            evidence_ref: evidence,
            observed_at: now,
            received_at: now,
            authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
          },
        ],
      },
      201,
    )
  ).data;
  await page.goto(base + "/cmdb/assets/" + a.asset_id);
  await page.getByRole("button", { name: "退役资产", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await expect(sheet.getByRole("button", { name: "确认退役" })).toBeDisabled();
  await sheet.getByRole("textbox").fill("设备退出工程服务，保留历史");
  await sheet.getByRole("button", { name: "确认退役" }).click();
  await expect(sheet).toBeHidden();
  const current = (
    await (
      await context.request.get(base + "/api/v1/cmdb/assets/" + a.asset_id)
    ).json()
  ).data;
  expect(current.lifecycle_state).toBe("retired");
  expect(current.ci_id).toBe(a.ci_id);
  expect(current.fact_state).toBe("planned");
  await page.getByRole("tab", { name: "历史与来源" }).click();
  await expect(page.getByText("设备退出工程服务，保留历史")).toBeVisible();
  await page.reload();
  await expect(page.getByText("设备退出工程服务，保留历史")).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() =>
      page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    )
    .toBe(true);
});
