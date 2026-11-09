import { test, expect } from "@playwright/test";
import fs from "node:fs";

test("CMDB planned identity, assignment, edit and scoped inventory", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "requires isolated CMDB fixture");
  const fixture = JSON.parse(
    fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"),
  );
  const base = process.env.UI_BASE_URL || "http://localhost:5174";
  await context.addCookies([
    { name: "keel_session", value: fixture.token, url: base },
  ]);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(base + "/cmdb/assets");
  await expect(
    page.getByRole("heading", { name: "资产清单", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "创建规划资产", exact: true }).click();
  await page
    .getByLabel("资产名称", { exact: true })
    .fill("Engineering server A");
  await page
    .getByLabel("规划依据", { exact: true })
    .fill("Reviewed engineering inventory · CMDB browser acceptance");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "创建规划资产", exact: true })
    .click();
  await expect(page).toHaveURL(/\/cmdb\/assets\/[0-9a-f-]+$/);
  const assetURL = page.url();
  const id = assetURL.split("/").at(-1)!;
  await expect(
    page.getByRole("heading", { name: "Engineering server A", exact: true }),
  ).toBeVisible();
  await expect(page.getByText(id, { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "编辑基础信息", exact: true }).click();
  await page
    .getByLabel("资产名称", { exact: true })
    .fill("Engineering server renamed");
  await page.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(
    page.getByRole("heading", {
      name: "Engineering server renamed",
      exact: true,
    }),
  ).toBeVisible();
  await expect(page).toHaveURL(assetURL);
  await page.getByRole("link", { name: "资产清单", exact: true }).click();
  await page.getByRole("button", { name: "快速预览", exact: true }).click();
  await expect(
    page
      .getByRole("dialog")
      .getByRole("heading", {
        name: "Engineering server renamed",
        exact: true,
      }),
  ).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByLabel("搜索资产名称或 CI 标识").fill("does-not-exist");
  await expect(
    page.getByRole("heading", { name: "没有匹配的资产" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "清除筛选" }).click();
  await expect(
    page.getByRole("link", { name: "Engineering server renamed" }),
  ).toBeVisible();
  for (const width of [1440, 390]) {
    await page.setViewportSize({ width, height: 900 });
    await expect(
      page.getByRole("heading", { name: "资产清单", exact: true }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBeTruthy();
  }
  await page.evaluate(() => localStorage.setItem("keel.locale", "en-US"));
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Asset inventory", exact: true }),
  ).toBeVisible();
  expect(errors).toEqual([]);
});
