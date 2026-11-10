import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("CMDB rack placement conflict correction removal and history", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "isolated fixture required");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  if (!/^keel_cmdb_ui_[a-f0-9]+$/.test(f.database))
    throw Error("isolated fixture required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const post = async (
    path: string,
    data: unknown,
    status = 201,
    revision = "1",
  ) => {
    const r = await context.request.post(base + "/api/v1" + path, {
      headers: {
        "X-CSRF-Token": f.csrf,
        "Idempotency-Key": randomUUID(),
        "If-Match": revision,
      },
      data,
    });
    expect(r.status(), await r.text()).toBe(status);
    return r.json();
  };
  const get = async (path: string) => {
    const r = await context.request.get(base + "/api/v1" + path);
    expect(r.status(), await r.text()).toBe(200);
    return r;
  };
  const at = new Date(Date.now() - 3600000).toISOString(),
    suffix = randomUUID().slice(0, 8),
    evidence = "fixture:rack:" + suffix;
  const policy = await (await get("/cmdb/authority-policy")).json();
  const provenance = [
    {
      source_system: "manual",
      source_revision_id: randomUUID(),
      evidence_ref: evidence,
      observed_at: at,
      received_at: at,
      authority_policy_revision: policy.authority_policy_revision,
    },
  ];
  const rack = (
    await post("/cmdb/assets", {
      display_name: "Rack 52U " + suffix,
      asset_type: "rack",
      fact_state: "planned",
      provenance,
    })
  ).data;
  const device = (
    await post("/cmdb/assets", {
      display_name: "Rack server " + suffix,
      asset_type: "server",
      fact_state: "planned",
      provenance,
    })
  ).data;
  const peer = (
    await post("/cmdb/assets", {
      display_name: "Rack peer " + suffix,
      asset_type: "server",
      fact_state: "planned",
      provenance,
    })
  ).data;
  const sample = JSON.parse(
    fs.readFileSync(
      "keel-v2-master-spec/04-cmdb/catalog-seed/infrastructure-model-examples.json",
      "utf8",
    ),
  ).rack52u;
  const model = (
    await post("/cmdb/models", {
      manufacturer_id: "49c601c7-f2f0-510f-93e5-1c9fe9cf184c",
      model_type: "rack",
      model_name: "Rack geometry " + suffix,
      catalog_scope: "tenant",
    })
  ).data;
  const variant = (
    await post(`/cmdb/models/${model.model_id}/variants`, {
      name: "52U",
      entity_scope: "rack",
    })
  ).data;
  const fields: string[] = [];
  for (const key of Object.keys(sample.specification))
    if (key === "infrastructure") {
      for (const sub of Object.keys(sample.specification.infrastructure))
        if (sub !== "schema_version")
          fields.push("specification.infrastructure." + sub);
    } else fields.push("specification." + key);
  const source = sample.sources[0];
  const revision = (
    await post(`/cmdb/models/${model.model_id}/revisions`, {
      variant_id: variant.variant_id,
      revision_label: "R1",
      initial_state: "candidate",
      origin_project_id: f.project,
      specification: sample.specification,
      source_evidence: fields.map((field_path) => ({
        field_path,
        source_url: source.url,
        source_title: source.title,
        source_revision: source.revision,
        applicable_variant_id: variant.variant_id,
        captured_at: new Date().toISOString(),
        review_state: "pending_review",
      })),
    })
  ).data;
  const path = `/cmdb/models/${model.model_id}/revisions/${revision.model_revision_id}`;
  for (const action of ["submit_review", "publish"]) {
    const res = await get(path);
    await post(
      path + "/transitions",
      { action, confirmed: true, approve_evidence: true },
      200,
      res.headers().etag,
    );
  }
  await post(
    `/cmdb/assets/${rack.ci_id}/model-binding`,
    { model_revision_id: revision.model_revision_id, effective_at: at },
    200,
  );
  const start = new Date(Date.now() - 600000).toISOString().slice(0, 23),
    correct = new Date(Date.now() - 300000).toISOString().slice(0, 23),
    end = new Date(Date.now() - 60000).toISOString().slice(0, 23);
  await page.goto(base + `/cmdb/assets/${rack.ci_id}?tab=placements`);
  const section = page.getByRole("region", { name: "机柜位置", exact: true });
  await expect(section.getByText(/型号可用容量/)).toBeVisible();
  await section.getByRole("button", { name: "登记上架", exact: true }).click();
  let d = page.getByRole("dialog");
  await d.getByRole("combobox", { name: "选择设备", exact: true }).click();
  await page
    .getByRole("option")
    .filter({ hasText: device.display_name })
    .click();
  await d.getByLabel("占用高度（U）", { exact: true }).fill("2");
  await d.getByRole("combobox", { name: "安装面", exact: true }).click();
  await page.getByRole("option", { name: "前面", exact: true }).click();
  await d.getByLabel("生效时间", { exact: true }).fill(start);
  await d.getByLabel("来源证据", { exact: true }).fill(evidence);
  await d.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(d).not.toBeVisible();
  const first = (
    await (await get(`/cmdb/assets/${device.ci_id}/placements`)).json()
  ).items[0];
  expect(first.dimension_evaluation).toBe("not_evaluable");
  await section.getByRole("button", { name: "登记上架", exact: true }).click();
  d = page.getByRole("dialog");
  await d.getByLabel("占用高度（U）", { exact: true }).fill("1");
  await d.getByRole("combobox", { name: "选择设备", exact: true }).click();
  await page.getByRole("option").filter({ hasText: peer.display_name }).click();
  await d.getByRole("combobox", { name: "安装面", exact: true }).click();
  await page.getByRole("option", { name: "双面", exact: true }).click();
  await d.getByLabel("生效时间", { exact: true }).fill(start);
  await d.getByLabel("来源证据", { exact: true }).fill(evidence);
  await d.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(d.getByText(/所选 U 位/)).toBeVisible();
  await expect(d.getByText(device.display_name, { exact: true })).toBeVisible();
  await d.getByLabel("起始 U", { exact: true }).fill("6");
  await d.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(d).not.toBeVisible();
  const row = section.getByRole("row").filter({ hasText: device.display_name });
  await row.getByRole("button", { name: "更正位置", exact: true }).click();
  d = page.getByRole("dialog");
  await d.getByLabel("起始 U", { exact: true }).fill("3.5");
  await d.getByLabel("生效时间", { exact: true }).fill(correct);
  await d.getByLabel("来源证据", { exact: true }).fill(evidence);
  await d.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(d).not.toBeVisible();
  await expect(row.getByText("U 3.5 · 2 U")).toBeVisible();
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.screenshot({
    path: "/tmp/keel-placement-desktop.png",
    fullPage: true,
  });
  await row.getByRole("button", { name: "登记下架", exact: true }).click();
  d = page.getByRole("dialog");
  await d.getByLabel("下架时间", { exact: true }).fill(end);
  await d.getByLabel("来源证据", { exact: true }).fill(evidence);
  await d.getByRole("button", { name: "登记下架", exact: true }).click();
  await expect(d).not.toBeVisible();
  await expect(row).toHaveCount(0);
  const old = (
    await (
      await get(
        `/cmdb/assets/${device.ci_id}/placements?valid_at=${encodeURIComponent(start + "Z")}&known_at=${encodeURIComponent(first.recorded_from)}`,
      )
    ).json()
  ).items[0];
  expect(old.placement_id).toBe(first.placement_id);
  expect(old.u_start).toBe(1);
  await page.goto(
    base +
      `/cmdb/assets/${device.ci_id}?tab=placements&placement_valid_at=${encodeURIComponent(start + "Z")}&placement_known_at=${encodeURIComponent(first.recorded_from)}`,
  );
  await expect(page.getByText("U 1 · 2 U", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("button", { name: "登记下架", exact: true }),
  ).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({
    path: "/tmp/keel-placement-mobile.png",
    fullPage: true,
  });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.goto(
    base + `/cmdb/relationships?view=placements&rack_id=${rack.ci_id}`,
  );
  await expect(
    page.getByRole("tab", { name: "机柜位置", exact: true }),
  ).toHaveAttribute("data-state", "active");
  await expect(
    page
      .getByRole("region", { name: "机柜位置", exact: true })
      .getByText(peer.display_name, { exact: true }),
  ).toBeVisible();
});
