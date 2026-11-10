import { test, expect } from "@playwright/test";
import fs from "node:fs";

test("Planning batch and engineering list remain usable through real APIs", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "isolated fixture required");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  if (!/^keel_cmdb_ui_[a-f0-9]+$/.test(f.database))
    throw Error("isolated fixture required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const api = "http://127.0.0.1:18082/api/v1";
  const headers = { Cookie: "keel_session=" + f.token, "X-CSRF-Token": f.csrf };
  const policy = await (
    await page.request.get(api + "/cmdb/authority-policy", { headers })
  ).json();
  const revision = policy.authority_policy_revision;
  const now = new Date().toISOString();
  const body = {
    project_id: f.project,
    items: [
      {
        item_id: "switch",
        asset: {
          display_name: "Kickoff Review Switch",
          asset_type: "switch",
          planned_asset_key: "review-switch-"+Date.now(),
          fact_state: "planned",
          provenance: [
            {
              source_system: "manual",
              source_revision_id: "review-plan",
              evidence_ref: "engineering:review-plan",
              observed_at: now,
              received_at: now,
              authority_policy_revision: revision,
            },
          ],
        },
      },
    ],
  };
  const response = await page.request.post(api + "/cmdb/assets/bulk-create", {
    headers: { ...headers, "Idempotency-Key": "browser-plan-" + Date.now() },
    data: body,
  });
  expect(response.status(), await response.text()).toBe(200);
  const outcome = await response.json();
  expect(outcome.result.succeeded_count).toBe(1);
  const id = outcome.result.items[0].result_ref;
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(base + "/cmdb/assets?q=Kickoff%20Review%20Switch");
  await expect(
    page.getByRole("link", { name: "Kickoff Review Switch", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("columnheader", { name: "型号 / 配置", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("columnheader", { name: "序列号 / 身份", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("未登记 SN", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "更多筛选", exact: true }).click();
  await page.getByRole("combobox", { name: "生命周期", exact: true }).click();
  await page.getByRole("option", { name: "已退役", exact: true }).click();
  await expect(page.getByText("没有匹配的资产", { exact: true })).toBeVisible();
  await page.reload();
  expect(new URL(page.url()).searchParams.get("lifecycle_state")).toBe(
    "retired",
  );
  await page.goto(base + "/cmdb/assets/" + id + "?tab=hardware");
  await expect(page.getByRole("tab", { name: /硬件/ })).toHaveAttribute(
    "data-state",
    "active",
  );
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() =>
      page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    )
    .toBe(true);
  await page.goto(base + "/cmdb/assets?q=Kickoff%20Review%20Switch");
  await expect(
    page.getByRole("link", { name: "Kickoff Review Switch", exact: true }),
  ).toBeVisible();
  await expect
    .poll(() =>
      page.evaluate(() => document.documentElement.scrollWidth <= innerWidth),
    )
    .toBe(true);
  expect(errors).toEqual([]);
});
