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
    page.getByRole("dialog").getByRole("heading", {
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

test("CMDB catalog evidence, publish and expected model binding", async ({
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
  const post = async (path: string, data: unknown) => {
    const response = await context.request.post(base + "/api/v1" + path, {
      data,
      headers: {
        "X-CSRF-Token": fixture.csrf,
        "Idempotency-Key": crypto.randomUUID(),
      },
    });
    expect(response.ok(), await response.text()).toBeTruthy();
    return (await response.json()).data;
  };
  const modelName = "Acceptance GPU platform " + Date.now();
  const now = new Date().toISOString();
  await page.goto(base + "/cmdb/models?catalog=tenant");
  await page.getByRole("button", { name: "新建型号", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByLabel("型号", { exact: true })
    .fill(modelName);
  await page.getByRole("combobox", { name: "厂商", exact: true }).click();
  await page.getByRole("option", { name: "Generic", exact: true }).click();
  await page
    .getByLabel("产品系列", { exact: true })
    .fill("Engineering acceptance");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "新建型号", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: modelName, exact: true }),
  ).toBeVisible();
  const model = { model_id: page.url().split("/").at(-1)! };
  await page.getByRole("button", { name: "新增变体", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByLabel("变体", { exact: true })
    .fill("8 GPU fixture");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "新增变体", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("button", { name: "新建草稿版本", exact: true }).click();
  await page.getByRole("combobox", { name: "变体", exact: true }).click();
  await page
    .getByRole("option", { name: "8 GPU fixture", exact: true })
    .click();
  await page.getByRole("dialog").getByLabel("版本", { exact: true }).fill("R1");
  await page.getByLabel("占用高度（U）", { exact: true }).fill("2");
  await page.getByRole("button", { name: "添加组件", exact: true }).click();
  await page.getByLabel("模板位置", { exact: true }).fill("hardware/gpu");
  await page.getByLabel("预期数量", { exact: true }).fill("8");
  await page
    .getByLabel("资料名称", { exact: true })
    .fill("Synthetic acceptance BOM");
  await page
    .getByLabel("资料地址或引用 URI", { exact: true })
    .fill("urn:keel:acceptance:fixture");
  await page.getByLabel("资料版本", { exact: true }).fill("R1");
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("tab", { name: "预期结构", exact: true }).click();
  await expect(
    page.getByRole("cell", { name: "hardware/gpu", exact: true }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "来源证据", exact: true }).click();
  await expect(
    page.getByText("Synthetic acceptance BOM").first(),
  ).toBeVisible();
  await page.getByRole("button", { name: "确认并发布", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "确认并发布", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "停用此版本", exact: true }),
  ).toBeVisible();
  const policy = await (
    await context.request.get(base + "/api/v1/cmdb/authority-policy")
  ).json();
  const asset = await post("/cmdb/assets", {
    display_name: "Catalog binding acceptance",
    asset_type: "server",
    fact_state: "planned",
    provenance: [
      {
        source_system: "manual",
        source_revision_id: "fixture-plan",
        evidence_ref: "urn:keel:acceptance:plan",
        observed_at: now,
        received_at: now,
        authority_policy_revision: policy.authority_policy_revision,
      },
    ],
  });
  await page.goto(base + "/cmdb/assets/" + asset.asset_id);
  await page.getByRole("button", { name: "绑定型号", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("tab", { name: "租户目录", exact: true }).click();
  await sheet.getByRole("button", { name: modelName, exact: true }).click();
  await sheet.getByRole("combobox", { name: "选择版本", exact: true }).click();
  await page
    .getByRole("option", { name: "8 GPU fixture · R1 · 已发布", exact: true })
    .click();
  await expect(
    sheet.getByRole("cell", { name: "新增", exact: true }),
  ).toBeVisible();
  await sheet.getByRole("button", { name: "确认绑定", exact: true }).click();
  await expect(sheet).toHaveCount(0);
  const bound = await (
    await context.request.get(base + "/api/v1/cmdb/assets/" + asset.asset_id)
  ).json();
  expect(bound.data.model_revision_id).toBeTruthy();
  await page.goto(base + "/cmdb/models/" + model.model_id);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page.getByRole("button", { name: "复制为新版本", exact: true }).click();
  await expect(
    page.getByRole("dialog").getByLabel("模板位置", { exact: true }),
  ).toHaveValue("hardware/gpu");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "取消", exact: true })
    .click();
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole("button", { name: "切换语言", exact: true }).click();
  await expect(
    page.getByRole("tab", { name: "Specifications", exact: true }),
  ).toBeVisible();
  expect(errors).toEqual([]);
});
