import { test, expect } from "@playwright/test";
import fs from "node:fs";
test("Infrastructure candidates: SN5610 ports, 52U geometry, review and exact binding", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "requires isolated CMDB database");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const post = async (path: string, data: unknown) => {
    const r = await context.request.post(base + "/api/v1" + path, {
      data,
      headers: {
        "X-CSRF-Token": f.csrf,
        "Idempotency-Key": crypto.randomUUID(),
      },
    });
    expect(r.ok(), await r.text()).toBeTruthy();
    return (await r.json()).data;
  };
  for (const sample of ["NVIDIA SN5610", "52U"]) {
    const model = await post("/cmdb/models", {
      manufacturer_id:
        sample === "52U"
          ? "49c601c7-f2f0-510f-93e5-1c9fe9cf184c"
          : "8f8b27d8-b932-5bce-961f-06302b9c1ce2",
      model_type: sample === "52U" ? "rack" : "switch",
      model_name: sample + " acceptance " + Date.now(),
      catalog_scope: "tenant",
    });
    await post(`/cmdb/models/${model.model_id}/variants`, {
      name: "Source-backed example",
      entity_scope: sample === "52U" ? "rack" : "switch_system",
    });
    await page.goto(base + `/cmdb/models/${model.model_id}`);
    await page
      .getByRole("button", { name: "完善规格与结构", exact: true })
      .click();
    await page.getByRole("button", { name: sample, exact: true }).click();
    await page.getByRole("combobox", { name: "配置", exact: true }).click();
    await page
      .getByRole("option", { name: "Source-backed example", exact: true })
      .click();
    await page
      .getByRole("dialog")
      .getByLabel("版本", { exact: true })
      .fill("C1");
    await page
      .getByRole("checkbox", {
        name: "记录当前项目为来源（仅限租户型号，不限制后续租户内复用）",
      })
      .check();
    if (sample === "52U") {
      await expect(page.getByLabel("可用机架高度 (U)")).toHaveValue("52");
      await expect(page.getByLabel("可用安装深度 (mm)")).toHaveValue("");
      await page
        .getByRole("button", { name: "注册租户扩展 Schema", exact: true })
        .click();
      const dialog = page.getByRole("dialog").last();
      await dialog
        .getByLabel("名称", { exact: true })
        .fill("Finish " + Date.now());
      await dialog.getByLabel("版本", { exact: true }).fill("1");
      await dialog
        .getByLabel("来源引用", { exact: true })
        .fill("Synthetic finish evidence");
      await dialog.getByLabel("JSON Schema", { exact: true }).fill(
        JSON.stringify({
          type: "object",
          additionalProperties: false,
          properties: { paint_finish: { type: "string" } },
          required: ["paint_finish"],
        }),
      );
      await dialog
        .getByRole("button", { name: "注册不可变版本", exact: true })
        .click();
      await expect(page.getByRole("dialog")).toHaveCount(1);
      await page
        .getByLabel("扩展数据（JSON）", { exact: true })
        .fill('{"paint_finish":"synthetic acceptance finish"}');
    }
    await page
      .getByRole("checkbox", {
        name: "我已核对这些来源适用于本次选择的配置与模板",
        exact: true,
      })
      .check();
    await page.getByRole("button", { name: "保存草稿", exact: true }).click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page.getByRole("button", { name: "提交审核", exact: true }).click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "提交审核", exact: true })
      .click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await page.getByRole("button", { name: "确认并发布", exact: true }).click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "确认并发布", exact: true })
      .click();
    await expect(page.getByRole("dialog")).toHaveCount(0);
    const revId = new URL(page.url()).searchParams.get("revision");
    expect(revId).toBeTruthy();
    const detail = await (
      await context.request.get(
        base + `/api/v1/cmdb/models/${model.model_id}/revisions/${revId}`,
      )
    ).json();
    if (sample === "NVIDIA SN5610") {
      expect(detail.data.port_templates).toHaveLength(66);
      expect(
        detail.data.port_templates.find(
          (p: { template_path: string }) => p.template_path === "ports/65",
        ).breakout_modes || [],
      ).toHaveLength(0);
      await page.getByRole("tab", { name: "预期结构", exact: true }).click();
      await expect(
        page.getByRole("cell", { name: "2x400G", exact: true }).first(),
      ).toBeVisible();
    } else {
      expect(detail.data.specification.infrastructure.rack_height_u).toBe(52);
      expect(
        detail.data.specification.infrastructure.usable_depth_mm,
      ).toBeUndefined();
      expect(detail.data.specification.extensions.paint_finish).toBe(
        "synthetic acceptance finish",
      );
    }
    const policy = await (
      await context.request.get(base + "/api/v1/cmdb/authority-policy")
    ).json();
    const now = new Date().toISOString();
    const asset = await post("/cmdb/assets", {
      display_name: sample + " project asset",
      asset_type: sample === "52U" ? "rack" : "switch",
      fact_state: "planned",
      provenance: [
        {
          source_system: "manual",
          source_revision_id: crypto.randomUUID(),
          evidence_ref: "Synthetic infrastructure project fixture",
          observed_at: now,
          received_at: now,
          authority_policy_revision: policy.authority_policy_revision,
        },
      ],
    });
    const bind = await context.request.post(
      base + `/api/v1/cmdb/assets/${asset.asset_id}/model-binding`,
      {
        data: { model_revision_id: revId },
        headers: {
          "X-CSRF-Token": f.csrf,
          "Idempotency-Key": crypto.randomUUID(),
          "If-Match": "1",
        },
      },
    );
    expect(bind.ok(), await bind.text()).toBeTruthy();
    await page.setViewportSize({ width: 390, height: 844 });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBeTruthy();
    await page.setViewportSize({ width: 1440, height: 1000 });
    await page.screenshot({
      path:
        sample === "52U"
          ? "/tmp/keel-rack-model.png"
          : "/tmp/keel-switch-model.png",
      fullPage: true,
    });
  }
  expect(errors).toEqual([]);
});
