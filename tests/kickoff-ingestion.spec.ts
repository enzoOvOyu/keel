import { test, expect } from "@playwright/test";
import fs from "node:fs";
test("Kickoff source workspace uses real ingestion and evidence on desktop and mobile", async ({
  page,
  context,
}) => {
  test.skip(!process.env.KICKOFF_UI_FIXTURE, "isolated fixture required");
  const f = JSON.parse(
    fs.readFileSync(process.env.KICKOFF_UI_FIXTURE!, "utf8"),
  );
  if (!/^keel_kickoff_/.test(f.database))
    throw Error("isolated fixture required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + "/kickoff/imports");
  await expect(
    page.getByRole("heading", { name: "把资料交给 Keel" }),
  ).toBeVisible();
  await page.screenshot({
    path: "/tmp/keel-kickoff-desktop.png",
    fullPage: true,
  });
  await page.getByLabel("上传项目资料").setInputFiles({
    name: "switch-inventory.csv",
    mimeType: "text/csv",
    buffer: Buffer.from(
      "Device label,机柜,SN\nleaf-01,R02,00015\nleaf-02,R02,00016\n",
    ),
  });
  await page.getByRole("button", { name: "开始解析", exact: true }).click();
  await expect(page).toHaveURL(/import=/);
  await expect(
    page.getByRole("button", { name: "返回导入列表" }),
  ).toBeVisible();
  await expect(page.getByText("解析完成", { exact: true })).toBeVisible({
    timeout: 30000,
  });
  await expect(
    page.getByRole("button", { name: /00015/ }).first(),
  ).toBeVisible();
  await page.getByRole("button", { name: /00015/ }).first().click();
  await expect(
    page.getByRole("heading", { name: "记录与来源证据" }),
  ).toBeVisible();
  await page.getByRole("button", { name: /^Device label/ }).click();
  await expect(page.getByRole("heading", { name: "原始证据" })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByRole("button", { name: "调整字段映射" }).click();
  await page.getByRole("combobox", { name: "映射规则", exact: true }).click();
  await page
    .getByRole("option", { name: "Rack inventory columns · v1" })
    .click();
  await page.getByRole("button", { name: "保存并重新解析" }).click();
  await expect(
    page.getByText("当前没有需要补充的字段", { exact: true }),
  ).toBeVisible({ timeout: 30000 });
  await page.getByRole("button", { name: "全部记录", exact: true }).click();
  await expect(page.getByRole("button", { name: /leaf-01/ })).toBeVisible();
  await page.screenshot({
    path: "/tmp/keel-kickoff-results.png",
    fullPage: true,
  });
  await page.reload();
  await expect(page.getByText("解析完成", { exact: true })).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({
    path: "/tmp/keel-kickoff-mobile.png",
    fullPage: true,
  });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.getByRole("button", { name: "切换语言" }).click();
  await page.goto(base + "/kickoff");
  await expect(
    page.getByRole("heading", { name: "Begin with your project sources" }),
  ).toBeVisible();
  expect(errors).toEqual([]);
});
