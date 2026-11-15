import { test, expect } from "@playwright/test";
import fs from "node:fs";

test("type-first model, B300 configuration editing and global reuse", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "requires isolated database");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(base + "/cmdb/models?catalog=tenant");
  await page.getByRole("button", { name: "新建型号", exact: true }).click();
  await page.getByRole("combobox", { name: "型号类型", exact: true }).click();
  await page.getByRole("option", { name: "服务器", exact: true }).click();
  const name = "B300 flow " + Date.now();
  await page.getByRole("dialog").getByLabel("型号", { exact: true }).fill(name);
  await page.getByRole("combobox", { name: "厂商", exact: true }).click();
  await page.getByRole("option", { name: "NVIDIA", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByLabel("首个配置名称", { exact: true })
    .fill("AC reference");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "新建型号", exact: true })
    .click();
  let editor = page.getByRole("region", {
    name: "型号配置编辑器",
    exact: true,
  });
  await expect(
    editor.getByRole("heading", { name: "完善规格与结构", exact: true }),
  ).toBeVisible();
  await editor
    .locator("summary")
    .filter({ hasText: "从平台已发布型号复制配置" })
    .click();
  await editor
    .getByRole("combobox", { name: "从平台已发布型号复制配置", exact: true })
    .click();
  await page
    .getByRole("option")
    .filter({ hasText: "DGX B300" })
    .first()
    .click();
  await expect(
    editor.getByLabel("设备占用高度 (U)", { exact: true }),
  ).toHaveValue("10");
  const quantities = await editor
    .getByLabel("预期数量", { exact: true })
    .evaluateAll((inputs) =>
      inputs.map((input) => (input as HTMLInputElement).value),
    );
  expect(quantities).toContain("8");
  await editor.getByLabel("版本", { exact: true }).fill("R1");
  await editor.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(
    page.getByRole("region", { name: "型号配置编辑器", exact: true }),
  ).toHaveCount(0);
  const originalURL = page.url();
  const revisionId = new URL(originalURL).searchParams.get("revision");
  await page.getByRole("button", { name: "编辑配置", exact: true }).click();
  editor = page.getByRole("region", { name: "型号配置编辑器", exact: true });
  await expect(
    editor.getByLabel("设备占用高度 (U)", { exact: true }),
  ).toHaveValue("10");
  await editor.getByLabel("版本", { exact: true }).fill("R1-reviewed");
  await editor.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(
    page.getByRole("region", { name: "型号配置编辑器", exact: true }),
  ).toHaveCount(0);
  expect(new URL(page.url()).searchParams.get("revision")).toBe(revisionId);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({
    path: "/tmp/keel-model-type-detail.png",
    fullPage: true,
  });
  const seed = JSON.parse(
    fs.readFileSync(
      "keel-v2-master-spec/04-cmdb/catalog-seed/official-model-configurations.json",
      "utf8",
    ),
  ).find((v: { key: string }) => v.key === "dgx-b300");
  await page.goto(
    base + `/cmdb/models/${seed.model_id}?revision=${seed.model_revision_id}`,
  );
  await expect(
    page.getByText("Intel Xeon Platinum 6776P", { exact: true }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "复制为自定义配置", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "编辑配置", exact: true }),
  ).toBeVisible();
  expect(new URL(page.url()).pathname).not.toContain(seed.model_id);
  expect(errors).toEqual([]);
});
