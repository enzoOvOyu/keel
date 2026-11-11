import { test, expect } from "@playwright/test";
import fs from "node:fs";

test("durable adoption survives navigation and unknown model does not block", async ({
  page,
  context,
}) => {
  test.skip(
    !process.env.KICKOFF_P4_UI_FIXTURE,
    "isolated import fixture required",
  );
  test.setTimeout(45000);
  const file = process.env.KICKOFF_P4_UI_FIXTURE!;
  const f = JSON.parse(fs.readFileSync(file, "utf8"));
  const base = process.env.UI_BASE_URL || "http://127.0.0.1:5174";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  if (process.env.KICKOFF_REVIEW_API_URL)
    await context.route("**/api/v1/**", async (route) => {
      const u = new URL(route.request().url());
      const response = await route.fetch({
        url: process.env.KICKOFF_REVIEW_API_URL + u.pathname + u.search,
        headers: {
          ...route.request().headers(),
          host: "keel.test",
          origin: "http://keel.test",
        },
      });
      await route.fulfill({ response });
    });
  const url = `${base}/kickoff/results/${f.import_id}?view=records`;
  await page.goto(url);
  await page
    .getByRole("button", { name: "全选当前筛选结果", exact: true })
    .click();
  await expect(
    page.getByText("已保存后台任务，离开页面后仍会继续。"),
  ).toBeVisible();
  await page.goto(`${base}/kickoff`);
  await page.goto(url);
  await page.getByRole("button", { name: "预览并采用", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("可采用 1");
  await expect(dialog).toContainText("型号可后补 1");
  await page.getByRole("button", { name: /采用并继续/ }).click();
  await expect(dialog).toHaveCount(0);
  await page.goto(`${base}/kickoff`);
  await page.goto(url);
  await expect(page.getByText("已采用 1 · 其余记录保留 0")).toBeVisible({
    timeout: 15000,
  });
  await page.getByRole("tab", { name: "审阅与入库", exact: true }).click();
  await page.getByRole("button", { name: "预览入库", exact: true }).click();
  await page.getByRole("button", { name: "提交入库", exact: true }).click();
  await page.getByRole("tab", { name: "识别结果", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "查看资产", exact: true }),
  ).toBeVisible({ timeout: 15000 });
  await context.unrouteAll({ behavior: "wait" });
  fs.writeFileSync(file + ".done", "done");
});
