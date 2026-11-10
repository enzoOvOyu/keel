import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("Bulk model binding keeps item failures and retries only exceptions", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "isolated fixture required");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  if (!/^keel_cmdb_ui_[a-f0-9]+$/.test(f.database))
    throw Error("isolated database required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const post = async (path: string, data: unknown, status = 201, tag = "1") => {
    const r = await context.request.post(base + "/api/v1" + path, {
      headers: {
        "X-CSRF-Token": f.csrf,
        "Idempotency-Key": randomUUID(),
        "If-Match": tag,
      },
      data,
    });
    expect(r.status(), await r.text()).toBe(status);
    return r.json();
  };
  const suffix = randomUUID().slice(0, 8),
    name = "Batch platform " + suffix,
    now = new Date().toISOString();
  const model = (
    await post("/cmdb/models", {
      manufacturer_id: "49c601c7-f2f0-510f-93e5-1c9fe9cf184c",
      model_type: "server",
      model_name: name,
      catalog_scope: "tenant",
    })
  ).data;
  const variant = (
    await post(`/cmdb/models/${model.model_id}/variants`, {
      name: "Standard",
      entity_scope: "server_system",
    })
  ).data;
  const revision = (
    await post(`/cmdb/models/${model.model_id}/revisions`, {
      variant_id: variant.variant_id,
      revision_label: "R1",
      specification: { u_height: 2 },
      component_templates: [
        { template_path: "hardware/cpu", component_type: "cpu", quantity: 2 },
      ],
      source_evidence: [
        "specification.u_height",
        "component_templates.hardware/cpu",
      ].map((field_path) => ({
        field_path,
        source_url: "urn:keel:test:bulk",
        source_title: "Synthetic batch BOM",
        source_revision: "R1",
        applicable_variant_id: variant.variant_id,
        captured_at: now,
        review_state: "pending_review",
      })),
    })
  ).data;
  const rp = `/cmdb/models/${model.model_id}/revisions/${revision.model_revision_id}`;
  for (const action of ["submit_review", "publish"]) {
    const r = await context.request.get(base + "/api/v1" + rp);
    await post(
      rp + "/transitions",
      { action, confirmed: true, approve_evidence: true },
      200,
      r.headers().etag,
    );
  }
  const assets = [];
  for (const index of [1, 2])
    assets.push(
      (
        await post("/cmdb/assets", {
          display_name: `Batch ${suffix} ${index}`,
          asset_type: "server",
          fact_state: "planned",
          provenance: [
            {
              source_system: "manual",
              source_revision_id: "batch-fixture",
              evidence_ref: "fixture:batch",
              observed_at: now,
              received_at: now,
              authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
            },
          ],
        })
      ).data,
    );
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(
    base + "/cmdb/assets?q=" + encodeURIComponent("Batch " + suffix),
  );
  await page
    .getByRole("checkbox", { name: "选择本页设备", exact: true })
    .click();
  await expect(
    page.getByText("已选择 2 台（可跨页）", { exact: true }),
  ).toBeVisible();
  const downloadPromise = page.waitForEvent("download");
  await page.getByRole("button", { name: "导出所选", exact: true }).click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toBe("keel-assets.csv");
  await page.getByRole("button", { name: "批量绑定型号", exact: true }).click();
  const sheet = page.getByRole("dialog");
  await sheet.getByRole("tab", { name: "租户目录", exact: true }).click();
  await sheet.getByRole("button", { name, exact: true }).click();
  await sheet.getByRole("combobox", { name: "选择版本", exact: true }).click();
  await page
    .getByRole("option", { name: "Standard · R1 · 已发布", exact: true })
    .click();
  await expect(
    sheet.getByRole("button", { name: "确认绑定", exact: true }),
  ).toBeEnabled();
  const changed = await context.request.patch(
    base + "/api/v1/cmdb/assets/" + assets[1].asset_id,
    {
      headers: { "X-CSRF-Token": f.csrf, "If-Match": "1" },
      data: { display_name: `Batch ${suffix} 2 updated` },
    },
  );
  expect(changed.status()).toBe(200);
  await sheet.getByRole("button", { name: "确认绑定", exact: true }).click();
  await expect(sheet.getByRole("status")).toHaveText("成功 1 台，失败 1 台");
  await sheet
    .getByRole("button", { name: "刷新失败设备并重试", exact: true })
    .click();
  await expect(
    sheet.getByRole("button", { name: "确认绑定", exact: true }),
  ).toBeEnabled();
  await sheet.getByRole("button", { name: "确认绑定", exact: true }).click();
  await expect(sheet.getByRole("status")).toHaveText("成功 1 台，失败 0 台");
  for (const asset of assets) {
    const r = await context.request.get(
      base + "/api/v1/cmdb/assets/" + asset.asset_id,
    );
    expect((await r.json()).data.model_revision_id).toBe(
      revision.model_revision_id,
    );
  }
  await page.screenshot({ path: "/tmp/keel-bulk-desktop.png", fullPage: true });
  await sheet
    .getByRole("button", { name: "关闭", exact: true })
    .first()
    .click();
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({ path: "/tmp/keel-bulk-mobile.png", fullPage: true });
});
