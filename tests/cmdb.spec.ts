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
  const assetName = `Engineering server ${Date.now()}`;
  const renamed = assetName + " renamed";
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(base + "/cmdb/assets");
  await expect(
    page.getByRole("heading", { name: "资产清单", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "创建规划资产", exact: true }).click();
  await page.getByLabel("资产名称", { exact: true }).fill(assetName);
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
    page.getByRole("heading", { name: assetName, exact: true }),
  ).toBeVisible();
  await expect(page.getByText(id, { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "编辑基础信息", exact: true }).click();
  await page.getByLabel("资产名称", { exact: true }).fill(renamed);
  await page.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(
    page.getByRole("heading", {
      name: renamed,
      exact: true,
    }),
  ).toBeVisible();
  await expect(page).toHaveURL(assetURL);
  await page
    .locator("main")
    .last()
    .getByRole("link", { name: "资产清单", exact: true })
    .click();
  await page
    .getByRole("row")
    .filter({ has: page.getByRole("link", { name: renamed, exact: true }) })
    .getByRole("button", { name: "快速预览", exact: true })
    .click();
  await expect(
    page.getByRole("dialog").getByRole("heading", {
      name: renamed,
      exact: true,
    }),
  ).toBeVisible();
  await page.keyboard.press("Escape");
  await page.getByLabel("搜索资产名称或 CI 标识").fill("does-not-exist");
  await expect(
    page.getByRole("heading", { name: "没有匹配的资产" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "清除筛选" }).click();
  await expect(page.getByRole("link", { name: renamed })).toBeVisible();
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
  await page.getByRole("combobox", { name: "型号类型", exact: true }).click();
  await page.getByRole("option", { name: "服务器", exact: true }).click();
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
    page
      .getByRole("dialog")
      .getByRole("heading", { name: "新增配置", exact: true }),
  ).toBeVisible();
  const model = { model_id: new URL(page.url()).pathname.split("/").at(-1)! };

  await page
    .getByRole("dialog")
    .getByLabel("配置", { exact: true })
    .fill("8 GPU fixture");
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "新增配置", exact: true })
    .click();
  await expect(
    page.getByRole("dialog").getByLabel("版本", { exact: true }),
  ).toBeVisible();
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
  const editor = page.getByRole("dialog");
  await editor.getByLabel("宽度（mm）", { exact: true }).fill("482");
  await editor.getByLabel("深度（mm）", { exact: true }).fill("850");
  await editor.getByLabel("重量（kg）", { exact: true }).fill("32");
  await editor.getByLabel("功耗（W）", { exact: true }).fill("6000");
  await editor.getByRole("button", { name: "添加组件", exact: true }).click();
  await editor
    .getByLabel("模板位置", { exact: true })
    .nth(1)
    .fill("hardware/hca");
  await editor.getByLabel("预期数量", { exact: true }).nth(1).fill("2");
  await editor
    .getByRole("combobox", { name: "结构类型", exact: true })
    .nth(1)
    .click();
  await page.getByRole("option", { name: "HCA", exact: true }).click();
  await editor.getByRole("button", { name: "添加槽位", exact: true }).click();
  const slot = editor
    .locator("section")
    .filter({ has: page.getByRole("heading", { name: "槽位", exact: true }) });
  await slot.getByLabel("模板位置", { exact: true }).fill("slots/gpu");
  await slot.getByLabel("名称", { exact: true }).fill("GPU bays");
  await slot.getByLabel("类型", { exact: true }).fill("SXM");
  await slot.getByLabel("容量", { exact: true }).fill("8");
  await slot.getByRole("checkbox", { name: "GPU", exact: true }).check();
  await editor
    .getByRole("combobox", { name: "关联槽位模板", exact: true })
    .first()
    .click();
  await page.getByRole("option", { name: "slots/gpu", exact: true }).click();
  await editor.getByRole("button", { name: "添加接口", exact: true }).click();
  const iface = editor
    .locator("section")
    .filter({ has: page.getByRole("heading", { name: "接口", exact: true }) });
  await iface.getByLabel("模板位置", { exact: true }).fill("interfaces/ib");
  await iface.getByLabel("名称", { exact: true }).fill("ib0");
  await iface.getByLabel("结构类型", { exact: true }).fill("infiniband");
  await iface.getByLabel("网络用途", { exact: true }).fill("compute");
  await iface
    .getByRole("combobox", { name: "所属组件模板", exact: true })
    .click();
  await page.getByRole("option", { name: "hardware/hca", exact: true }).click();
  await editor.getByRole("button", { name: "添加端口", exact: true }).click();
  const port = editor
    .locator("section")
    .filter({ has: page.getByRole("heading", { name: "端口", exact: true }) });
  await port.getByLabel("模板位置", { exact: true }).fill("ports/ib");
  await port.getByLabel("名称", { exact: true }).fill("IB port 1");
  await port.getByLabel("结构类型", { exact: true }).fill("infiniband");
  await port
    .getByLabel("支持速率（Gbps，逗号分隔）", { exact: true })
    .fill("200,400");
  await port
    .getByRole("combobox", { name: "所属组件模板", exact: true })
    .click();
  await page.getByRole("option", { name: "hardware/hca", exact: true }).click();
  await editor
    .getByRole("button", { name: "添加逐字段来源或兼容性引用", exact: true })
    .click();
  await editor
    .getByLabel("适用字段路径", { exact: true })
    .fill("compatibility.vendor_matrix");
  await editor
    .getByLabel("资料名称", { exact: true })
    .last()
    .fill("Fixture support matrix");
  await editor
    .getByLabel("资料地址或引用 URI", { exact: true })
    .last()
    .fill("urn:keel:acceptance:compatibility");
  await editor.getByLabel("资料版本", { exact: true }).last().fill("R1");
  await editor
    .getByRole("checkbox", {
      name: "我已核对这些来源适用于本次选择的配置与模板",
      exact: true,
    })
    .check();
  await page.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("tab", { name: "预期结构", exact: true }).click();
  await expect(
    page.getByRole("cell", { name: "hardware/gpu", exact: true }).first(),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "GPU bays", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "compute", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "200 / 400", exact: true }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "能力摘要", exact: true }).click();
  await expect(
    page.getByRole("cell", { name: "HCA", exact: true }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "兼容性引用", exact: true }).click();
  await expect(
    page.getByRole("cell", { name: "Fixture support matrix", exact: true }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "来源证据", exact: true }).click();
  await expect(
    page.getByText("Synthetic acceptance BOM").first(),
  ).toBeVisible();
  await page.getByRole("button", { name: "提交审核", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "提交审核", exact: true })
    .click();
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
    sheet.getByRole("cell", { name: "新增", exact: true }).first(),
  ).toBeVisible();
  await sheet.getByRole("button", { name: "确认绑定", exact: true }).click();
  await expect(sheet).toHaveCount(0);
  const bound = await (
    await context.request.get(base + "/api/v1/cmdb/assets/" + asset.asset_id)
  ).json();
  expect(bound.data.model_revision_id).toBeTruthy();
  await page.goto(
    base +
      "/cmdb/models?catalog=tenant&models_q=" +
      encodeURIComponent(modelName),
  );
  await expect(
    page.getByRole("columnheader", { name: "厂商", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", { name: "Generic", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "1", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "1", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "Catalog binding acceptance", exact: true }),
  ).toBeVisible();

  await page.goto(base + "/cmdb/models/" + model.model_id);
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page.getByRole("button", { name: "复制为新版本", exact: true }).click();
  await expect(
    page.getByRole("dialog").getByLabel("模板位置", { exact: true }).first(),
  ).toHaveValue("hardware/gpu");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  const copied = page.getByRole("dialog");
  await copied.getByRole("combobox", { name: "配置", exact: true }).click();
  await page
    .getByRole("option", { name: "8 GPU fixture", exact: true })
    .click();
  await copied.getByLabel("版本", { exact: true }).fill("R2");
  await copied.getByLabel("预期数量", { exact: true }).first().fill("4");
  const evidencePaths = copied.getByLabel("适用字段路径", { exact: true });
  for (let i = 0; i < (await evidencePaths.count()); i++) {
    if (
      (await evidencePaths.nth(i).inputValue()) ===
      "component_templates.hardware/gpu"
    ) {
      const source = evidencePaths
        .nth(i)
        .locator('xpath=ancestor::div[contains(@class,"rounded-lg")][1]');
      await source
        .getByLabel("资料名称", { exact: true })
        .fill("Revised synthetic GPU BOM");
      await source.getByLabel("资料版本", { exact: true }).fill("R2");
    }
  }
  await copied
    .getByRole("checkbox", {
      name: "我已核对这些来源适用于本次选择的配置与模板",
      exact: true,
    })
    .check();
  await copied.getByRole("button", { name: "保存草稿", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  const revision2 = new URL(page.url()).searchParams.get("revision");
  expect(revision2).toBeTruthy();
  await page.getByRole("button", { name: "提交审核", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "提交审核", exact: true })
    .click();
  await page.getByRole("button", { name: "确认并发布", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "确认并发布", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.goto(base + "/cmdb/assets/" + asset.asset_id);
  await page.getByRole("button", { name: "绑定型号", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("tab", { name: "租户目录", exact: true })
    .click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: modelName, exact: true })
    .click();
  await page.getByRole("combobox", { name: "选择版本", exact: true }).click();
  await page
    .getByRole("option", { name: "8 GPU fixture · R2 · 已发布", exact: true })
    .click();
  const gpuDiff = page
    .getByRole("dialog")
    .getByRole("row")
    .filter({
      has: page.getByRole("cell", { name: "hardware/gpu", exact: true }),
    });
  await expect(
    gpuDiff.getByRole("cell", { name: "更新", exact: true }),
  ).toBeVisible();
  await expect(
    gpuDiff.getByRole("cell", { name: "4", exact: true }),
  ).toBeVisible();
  await expect(
    gpuDiff.getByRole("cell", { name: "8", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "确认绑定", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  const upgraded = await (
    await context.request.get(base + "/api/v1/cmdb/assets/" + asset.asset_id)
  ).json();
  expect(upgraded.data.model_revision_id).toEqual(revision2);
  const old = await (
    await context.request.get(
      base +
        `/api/v1/cmdb/models/${model.model_id}/revisions/${bound.data.model_revision_id}`,
    )
  ).json();
  expect(
    old.data.component_templates.find(
      (c: { template_path: string }) => c.template_path === "hardware/gpu",
    ).quantity,
  ).toEqual(8);
  await page.goto(
    base + "/cmdb/models/" + model.model_id + "?revision=" + revision2,
  );
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole("button", { name: "切换语言", exact: true }).click();
  await expect(
    page.getByRole("tab", { name: "Specifications", exact: true }),
  ).toBeVisible();
  expect(errors).toEqual([]);
});
