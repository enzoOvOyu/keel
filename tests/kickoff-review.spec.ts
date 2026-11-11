import { test, expect } from "@playwright/test";
import fs from "node:fs";

test("Kickoff review, evidence, atomic commit and CMDB result", async ({
  page,
  context,
}) => {
  test.skip(!process.env.KICKOFF_P4_UI_FIXTURE, "isolated P4 fixture required");
  const fixture = JSON.parse(
    fs.readFileSync(process.env.KICKOFF_P4_UI_FIXTURE!, "utf8"),
  );
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: fixture.token, url: base },
  ]);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(`${base}/kickoff/imports?import=${fixture.import_id}`);
  await expect(
    page.getByRole("heading", { name: "GPU cluster BOM" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "证据与差异" }).click();
  await expect(
    page.getByRole("heading", { name: "记录与来源证据" }),
  ).toBeVisible();
  await expect(page.getByRole("heading", { name: "拟执行变更" })).toBeVisible();
  await page
    .getByRole("button")
    .filter({ hasText: "gpu-node-01" })
    .first()
    .click();
  await expect(page.getByRole("heading", { name: "原始证据" })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByRole("checkbox", { name: "选择 gpu-node-01" }).check();
  await page.getByRole("button", { name: "预览并确认" }).click();
  await expect(page.getByRole("dialog")).toContainText("创建规划资产");
  await page
    .getByLabel("审核说明", { exact: true })
    .fill("已核对 BOM 原始资料，批准创建规划资产并关联当前项目");
  await page.getByRole("button", { name: "确认决定", exact: true }).click();
  await expect(
    page
      .getByRole("row")
      .filter({ hasText: "gpu-node-01" })
      .getByText("已确认", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "预览入库" }).click();
  await page.getByRole("button", { name: "提交入库", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "查看资产", exact: true }),
  ).toBeVisible({ timeout: 20000 });
  await page.screenshot({
    path: "/tmp/keel-p4-review-desktop.png",
    fullPage: true,
  });
  await page.reload();
  await expect(page.getByText("已入库", { exact: true })).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(page.getByRole("button", { name: "预览入库" })).toBeDisabled();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "/tmp/keel-p4-review-mobile.png",
    fullPage: true,
  });
  await page.getByRole("link", { name: "查看资产", exact: true }).click();
  await expect(page).toHaveURL(/cmdb\/assets\//);
  await expect(page.getByText("gpu-node-01").first()).toBeVisible();
  expect(errors).toEqual([]);
});
