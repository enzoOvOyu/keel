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
    .getByRole("button", { name: "新建型号", exact: true })
    .click();
  await expect(
    page
      .getByRole("dialog")
      .getByRole("heading", { name: "新增配置", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("combobox", { name: "型号类型", exact: true }),
  ).toBeDisabled();
  await page
    .getByRole("dialog")
    .getByLabel("配置", { exact: true })
    .fill("AC reference");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "新增配置", exact: true })
    .click();
  let editor = page.getByRole("dialog");
  await expect(
    editor.getByRole("heading", { name: "完善规格与结构", exact: true }),
  ).toBeVisible();
  await expect(
    editor.getByRole("button", { name: "NVIDIA SN5610", exact: true }),
  ).toBeDisabled();
  await editor.getByRole("button", { name: "DGX B300", exact: true }).click();
  await expect(editor.getByLabel("占用高度（U）", { exact: true })).toHaveValue(
    "10",
  );
  await expect(
    editor.getByLabel("预期数量", { exact: true }).first(),
  ).toHaveValue("8");
  await editor.getByLabel("版本", { exact: true }).fill("R1");
  await editor
    .getByRole("checkbox", {
      name: "我已核对这些来源适用于本次选择的配置与模板",
    })
    .check();
  await editor.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  const originalURL = page.url();
  const revisionId = new URL(originalURL).searchParams.get("revision");
  await page.getByRole("button", { name: "编辑配置", exact: true }).click();
  editor = page.getByRole("dialog");
  await expect(editor.getByLabel("占用高度（U）", { exact: true })).toHaveValue(
    "10",
  );
  await editor.getByLabel("版本", { exact: true }).fill("R1-reviewed");
  await editor
    .getByRole("checkbox", {
      name: "我已核对这些来源适用于本次选择的配置与模板",
    })
    .check();
  await editor.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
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
    .getByRole("button", { name: "复制到租户并完善", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "编辑配置", exact: true }),
  ).toBeVisible();
  expect(new URL(page.url()).pathname).not.toContain(seed.model_id);
  expect(errors).toEqual([]);
});
