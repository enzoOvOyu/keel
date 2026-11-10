import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID, createHash } from "node:crypto";

test("CMDB expectation association and physical replacement preserve history", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "isolated CMDB fixture required");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  if (!/^keel_cmdb_ui_[a-f0-9]+$/.test(f.database))
    throw new Error("isolated database required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const post = async (
    path: string,
    data: unknown,
    status = 200,
    etag = "1",
  ) => {
    const response = await context.request.post(base + "/api/v1" + path, {
      headers: {
        "X-CSRF-Token": f.csrf,
        "Idempotency-Key": randomUUID(),
        "If-Match": etag,
      },
      data,
    });
    expect(response.status(), await response.text()).toBe(status);
    return response.json();
  };
  const policy = await (
    await context.request.get(base + "/api/v1/cmdb/authority-policy")
  ).json();
  const at = new Date(Date.now() - 3600000).toISOString();
  const evidence = "urn:keel:synthetic:navigation:" + randomUUID();
  const source = "Workspace fixture " + randomUUID().slice(0, 8);
  const hostName = "Navigation Host " + randomUUID().slice(0, 8);
  const host = (
    await post(
      "/cmdb/assets",
      {
        display_name: hostName,
        asset_type: "server",
        fact_state: "planned",
        provenance: [
          {
            source_system: "manual",
            source_revision_id: randomUUID(),
            evidence_ref: evidence,
            observed_at: at,
            received_at: at,
            authority_policy_revision: policy.authority_policy_revision,
          },
        ],
      },
      201,
    )
  ).data;
  await post("/cmdb/observation-producers", {
    project_id: f.project,
    deployment_id: null,
    collector_id: source,
    approved_evidence_refs: [evidence],
  });
  const gpuUUID = "GPU-" + randomUUID();
  const item = {
    item_id: randomUUID(),
    ci_id: randomUUID(),
    field_path: "hardware.inventory",
    value_state: "VALUE",
    fact_state: "observed",
    observed_at: at,
    evidence_ref: evidence,
    value: {
      component_type: "gpu",
      parent_ci_id: host.ci_id,
      model_revision_id: null,
      slot_id: null,
      external_refs: [
        {
          provider: "manual",
          provider_instance: null,
          entity_family: "gpu",
          identifier_type: "gpu_uuid",
          identifier_value: gpuUUID,
          scope_ci_id: null,
          generation: null,
          parent_external_ref_id: null,
        },
      ],
    },
  };
  const receipt = await post("/cmdb/observations/bulk", {
    source_system: "manual",
    collector_id: source,
    collector_version: "fixture.v1",
    observed_at: at,
    source_revision_id: randomUUID(),
    source_sequence: null,
    evidence_ref: evidence,
    items: [item],
    payload_hash: createHash("sha256")
      .update(JSON.stringify([item]))
      .digest("hex"),
    schema_version: "cmdb.observation.v1",
    project_id: f.project,
    deployment_id: null,
    authority_policy_revision: policy.authority_policy_revision,
  });
  await post(
    "/cmdb/identity/conflicts/" + receipt.items[0].observation_id + "/decision",
    {
      decision: "separate_ci",
      reason: "Synthetic reviewed physical inventory",
      evidence_refs: [evidence],
    },
  );
  const model = (
    await post(
      "/cmdb/models",
      {
        manufacturer_id: "49c601c7-f2f0-510f-93e5-1c9fe9cf184c",
        model_type: "server",
        model_name: "Hardware fixture " + randomUUID().slice(0, 8),
        catalog_scope: "tenant",
      },
      201,
    )
  ).data;
  const variant = (
    await post(
      `/cmdb/models/${model.model_id}/variants`,
      { name: "Single GPU chassis", entity_scope: "server_system" },
      201,
    )
  ).data;
  const revision = (
    await post(
      `/cmdb/models/${model.model_id}/revisions`,
      {
        variant_id: variant.variant_id,
        revision_label: "R1",
        specification: { u_height: 2 },
        component_templates: [
          { template_path: "gpu", component_type: "gpu", quantity: 1 },
        ],
        source_evidence: [
          "specification.u_height",
          "component_templates.gpu",
        ].map((field_path) => ({
          field_path,
          source_url: evidence,
          source_title: "Synthetic reviewed specification",
          source_revision: "fixture-r1",
          applicable_variant_id: variant.variant_id,
          captured_at: at,
          review_state: "approved",
        })),
      },
      201,
    )
  ).data;
  const rp = `/cmdb/models/${model.model_id}/revisions/${revision.model_revision_id}`;
  const detail = await context.request.get(base + "/api/v1" + rp);
  await post(
    rp + "/transitions",
    { action: "publish", confirmed: true, approve_evidence: true },
    200,
    detail.headers().etag,
  );
  await post(`/cmdb/assets/${host.ci_id}/model-binding`, {
    model_revision_id: revision.model_revision_id,
  });
  const secondUUID = "GPU-" + randomUUID();
  const secondItem = {
    ...item,
    item_id: randomUUID(),
    ci_id: randomUUID(),
    value: {
      ...item.value,
      external_refs: [
        { ...item.value.external_refs[0], identifier_value: secondUUID },
      ],
    },
  };
  const secondReceipt = await post("/cmdb/observations/bulk", {
    source_system: "manual",
    collector_id: source,
    collector_version: "fixture.v1",
    observed_at: at,
    source_revision_id: randomUUID(),
    source_sequence: null,
    evidence_ref: evidence,
    items: [secondItem],
    payload_hash: createHash("sha256")
      .update(JSON.stringify([secondItem]))
      .digest("hex"),
    schema_version: "cmdb.observation.v1",
    project_id: f.project,
    deployment_id: null,
    authority_policy_revision: policy.authority_policy_revision,
  });
  await post(
    `/cmdb/identity/conflicts/${secondReceipt.items[0].observation_id}/decision`,
    {
      decision: "separate_ci",
      reason: "Synthetic spare GPU reviewed",
      evidence_refs: [evidence],
    },
  );
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + `/cmdb/assets/${host.ci_id}?tab=hardware`);
  await expect(
    page.getByRole("heading", { name: "预期与实物对账", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "关联实际组件", exact: true }).click();
  let dialog = page.getByRole("dialog");
  await dialog.getByRole("combobox", { name: "实际组件", exact: true }).click();
  await page
    .getByRole("option", { name: "GPU · " + gpuUUID, exact: true })
    .click();
  await dialog
    .getByLabel("关联说明", { exact: true })
    .fill("Reviewed BOM correspondence");
  await dialog.getByLabel("来源证据", { exact: true }).fill(evidence);
  await dialog
    .getByRole("button", { name: "关联实际组件", exact: true })
    .click();
  await expect(dialog).not.toBeVisible();
  await expect(
    page.getByRole("heading", { name: "已确认的实物关联", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "解除关联", exact: true }).click();
  dialog = page.getByRole("dialog");
  await dialog
    .getByLabel("关联说明", { exact: true })
    .fill("Retain physical identity; close correspondence");
  await dialog.getByLabel("来源证据", { exact: true }).fill(evidence);
  await dialog.getByRole("button", { name: "解除关联", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  await page.getByRole("button", { name: "记录物理槽位", exact: true }).click();
  dialog = page.getByRole("dialog");
  await dialog.getByLabel("槽位名称", { exact: true }).fill("GPU Bay 1");
  await dialog.getByPlaceholder("PCIe / SXM / DIMM").fill("SXM");
  await dialog
    .getByLabel("位置标记", { exact: true })
    .fill("Mainboard / GPU 1");
  await dialog.getByLabel("来源证据", { exact: true }).fill(evidence);
  await dialog
    .getByRole("button", { name: "记录物理槽位", exact: true })
    .click();
  await expect(dialog).not.toBeVisible();
  await page.getByRole("button", { name: "安装 / 替换", exact: true }).click();
  dialog = page.getByRole("dialog");
  await dialog.getByRole("combobox", { name: "实际组件", exact: true }).click();
  await page
    .getByRole("option", { name: "GPU · " + gpuUUID, exact: true })
    .click();
  await dialog.getByLabel("来源证据", { exact: true }).fill(evidence);
  await dialog
    .getByRole("button", { name: "确认安装 / 替换", exact: true })
    .click();
  await expect(dialog).not.toBeVisible();
  const installedAt = new Date().toISOString();
  await page.getByRole("button", { name: "安装 / 替换", exact: true }).click();
  dialog = page.getByRole("dialog");
  await expect(
    dialog.getByText("确认替换当前组件", { exact: false }),
  ).toContainText(gpuUUID);
  await dialog.getByRole("combobox", { name: "实际组件", exact: true }).click();
  await page
    .getByRole("option", { name: "GPU · " + secondUUID, exact: true })
    .click();
  await dialog.getByLabel("来源证据", { exact: true }).fill(evidence);
  await dialog
    .getByRole("button", { name: "确认安装 / 替换", exact: true })
    .click();
  await expect(dialog).not.toBeVisible();
  const history = await context.request.get(
    base +
      `/api/v1/cmdb/assets/${host.ci_id}/component-installations?valid_at=${installedAt}&known_at=${installedAt}`,
  );
  expect(history.status()).toBe(200);
  expect((await history.json()).items[0].component_id).toBe(item.ci_id);
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.screenshot({
    path: "/tmp/keel-hardware-desktop.png",
    fullPage: true,
  });
  await page.getByRole("button", { name: "移除安装关系", exact: true }).click();
  dialog = page.getByRole("dialog");
  await dialog
    .getByLabel("关联说明", { exact: true })
    .fill("Synthetic installation ended");
  await dialog.getByLabel("来源证据", { exact: true }).fill(evidence);
  await dialog
    .getByRole("button", { name: "移除安装关系", exact: true })
    .click();
  await expect(dialog).not.toBeVisible();
  await expect(
    page.getByText("所选时间没有安装记录，不代表物理设备没有组件。", {
      exact: true,
    }),
  ).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.evaluate(() => window.scrollTo(0, 0));
  await page.screenshot({
    path: "/tmp/keel-hardware-mobile.png",
    fullPage: true,
  });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  expect(errors).toEqual([]);
});
