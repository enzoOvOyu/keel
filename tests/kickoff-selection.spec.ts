import { test, expect } from "@playwright/test";
import fs from "node:fs";

test("real import: lightweight selection, dependency preview and filter reset", async ({
  page,
  context,
}) => {
  test.skip(
    !process.env.KICKOFF_SELECTION_FIXTURE,
    "authorized read-only import session required",
  );
  test.setTimeout(60000);
  const f = JSON.parse(
    fs.readFileSync(process.env.KICKOFF_SELECTION_FIXTURE!, "utf8"),
  );
  const base = process.env.UI_BASE_URL || "http://127.0.0.1:5174";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(`${base}/kickoff/results/${f.import_id}?view=records`);
  await page.getByRole("button", { name: "全选已加载", exact: true }).click();
  await page.getByRole("button", { name: "预览并确认", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("暂未就绪");
  await expect(
    page.getByRole("button", { name: "处理型号与关联依赖", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "返回", exact: true }).click();
  let detailReads = 0,
    selectionReads = 0;
  page.on("request", (r) => {
    if (r.url().includes("/candidate-selection?")) selectionReads++;
    else if (r.url().includes("/candidates?")) detailReads++;
  });
  const start = Date.now();
  await page
    .getByRole("button", { name: "全选当前筛选结果", exact: true })
    .click();
  await expect(page.getByText("已选择 8153 条", { exact: false })).toBeVisible({
    timeout: 30000,
  });
  console.log(
    JSON.stringify({
      allSelectionMs: Date.now() - start,
      selectionReads,
      detailReads,
    }),
  );
  expect(detailReads).toBe(0);
  await page.getByRole("button", { name: "预览并确认", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("已选 8153");
  await expect(
    page.getByRole("button", { name: "确认决定", exact: true }),
  ).toBeDisabled();
  await page
    .getByRole("button", { name: "处理型号与关联依赖", exact: true })
    .click();
  await expect(
    page.getByRole("tab", { name: "识别摘要", exact: true }),
  ).toHaveAttribute("data-state", "active");
  await page.getByRole("tab", { name: "识别结果", exact: true }).click();
  await page.getByRole("combobox", { name: "结果分类" }).click();
  await page.getByRole("option", { name: "入库依赖", exact: true }).click();
  await page.getByRole("combobox", { name: "问题分组" }).click();
  await page.getByRole("option").filter({ hasText: "mm-GPU" }).click();
  await page
    .getByRole("button", { name: "全选当前筛选结果", exact: true })
    .click();
  await expect(page.getByText("已选择 324 条", { exact: false })).toBeVisible();
  await page.getByRole("button", { name: "全部记录", exact: true }).click();
  await expect(page.getByText("已选择 324 条", { exact: false })).toHaveCount(
    0,
  );
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  expect(errors).toEqual([]);
});

test("ready import: select, approve, commit through real APIs", async ({
  page,
  context,
}) => {
  test.skip(
    !process.env.KICKOFF_P4_UI_FIXTURE,
    "isolated review fixture required",
  );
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
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(`${base}/kickoff/results/${f.import_id}?view=records`);
  await page.getByRole("button", { name: "全选已加载", exact: true }).click();
  await page.getByRole("button", { name: "预览并确认", exact: true }).click();
  await expect(page.getByRole("dialog")).toContainText("可确认 1");
  await page.getByRole("button", { name: "确认决定", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page.getByRole("row").filter({ hasText: "gpu-node-01" }),
  ).toContainText("已确认");
  await page.getByRole("tab", { name: "审阅与入库", exact: true }).click();
  await page.getByRole("button", { name: "预览入库", exact: true }).click();
  await page.getByRole("button", { name: "提交入库", exact: true }).click();
  await page.getByRole("tab", { name: "识别结果", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "查看资产", exact: true }),
  ).toBeVisible({ timeout: 20000 });
  expect(errors).toEqual([]);
  await context.unrouteAll({ behavior: "wait" });
  fs.writeFileSync(file + ".done", "done");
});
