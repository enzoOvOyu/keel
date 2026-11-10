import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID, createHash } from "node:crypto";

test("CMDB evidence-backed hardware relationships preserve identity and history", async ({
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
  const peer = structuredClone(item);
  peer.ci_id = randomUUID();
  peer.item_id = randomUUID();
  peer.value.external_refs[0].identifier_value = "GPU-" + randomUUID();
  const receipt2 = await post("/cmdb/observations/bulk", {
    source_system: "manual",
    collector_id: source,
    collector_version: "fixture.v1",
    observed_at: at,
    source_revision_id: randomUUID(),
    source_sequence: null,
    evidence_ref: evidence,
    items: [peer],
    payload_hash: createHash("sha256")
      .update(JSON.stringify([peer]))
      .digest("hex"),
    schema_version: "cmdb.observation.v1",
    project_id: f.project,
    deployment_id: null,
    authority_policy_revision: policy.authority_policy_revision,
  });
  await post(
    "/cmdb/identity/conflicts/" +
      receipt2.items[0].observation_id +
      "/decision",
    {
      decision: "separate_ci",
      reason: "Synthetic physical peer reviewed",
      evidence_refs: [evidence],
    },
  );
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + `/cmdb/assets/${host.ci_id}?tab=hardware`);
  const row = page.getByRole("row").filter({ hasText: gpuUUID });
  await row.getByRole("button", { name: "查看互连", exact: true }).click();
  const panel = page.getByRole("region", { name: "硬件互连", exact: true });
  await expect(
    panel.getByText("尚无已审核的互连事实。可录入采集证据后审核。"),
  ).toBeVisible();
  await panel.getByRole("tab", { name: "观察与审核", exact: true }).click();
  await panel
    .getByRole("button", { name: "批准关系来源", exact: true })
    .click();
  let dialog = page.getByRole("dialog");
  const collector = "Relation capture " + randomUUID().slice(0, 8);
  await dialog.getByLabel("来源名称", { exact: true }).fill(collector);
  await dialog.getByLabel("来源证据", { exact: true }).fill(evidence);
  await dialog.getByRole("button", { name: "批准并登记", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  const start = new Date(Date.now() - 120000).toISOString().slice(0, 19);
  const end = new Date(Date.now() - 30000).toISOString().slice(0, 19);
  const record = async (close: boolean) => {
    await panel
      .getByRole("button", { name: "录入关系观察", exact: true })
      .click();
    dialog = page.getByRole("dialog");
    await dialog
      .getByRole("combobox", { name: "工程关系", exact: true })
      .click();
    await page
      .getByRole("option", { name: "NVLink 连接（双向）", exact: true })
      .click();
    await dialog
      .getByRole("combobox", { name: "对端物理组件", exact: true })
      .click();
    await page
      .getByRole("option")
      .filter({ hasText: peer.value.external_refs[0].identifier_value })
      .click();
    await dialog.getByLabel("生效时间", { exact: true }).fill(start);
    await dialog
      .getByLabel("采集时间", { exact: true })
      .fill(close ? end : start);
    if (close)
      await dialog
        .getByLabel("结束时间（仅明确结束时填写）", { exact: true })
        .fill(end);
    await dialog
      .getByRole("combobox", { name: "来源名称", exact: true })
      .click();
    await page.getByRole("option", { name: collector, exact: true }).click();
    await dialog
      .getByRole("combobox", { name: "来源证据", exact: true })
      .click();
    await page.getByRole("option", { name: evidence, exact: true }).click();
    await dialog
      .getByRole("button", { name: "录入关系观察", exact: true })
      .click();
    await expect(dialog).not.toBeVisible();
    await panel.getByRole("button", { name: "审核关系", exact: true }).click();
    dialog = page.getByRole("dialog");
    await dialog
      .getByLabel("审核说明", { exact: true })
      .fill(
        close
          ? "Explicit observed link end"
          : "Captured engineering interconnect",
      );
    await dialog
      .getByRole("button", { name: "采纳关系事实", exact: true })
      .click();
    await expect(dialog).not.toBeVisible();
  };
  await record(false);
  await panel.getByRole("tab", { name: "已审核关系", exact: true }).click();
  await expect(
    panel.getByText("NVLink 连接（双向）", { exact: true }),
  ).toBeVisible();
  const live = await (
    await context.request.get(
      base + `/api/v1/cmdb/ci/${item.ci_id}/relationships`,
    )
  ).json();
  const identity = live.items.find(
    (r: { relationship_type: string }) =>
      r.relationship_type === "nvlink_connected_to",
  ).relationship_id;
  await page.screenshot({ path: "/tmp/keel-rel-desktop.png", fullPage: true });
  await panel.getByRole("tab", { name: "观察与审核", exact: true }).click();
  await record(true);
  await panel.getByRole("tab", { name: "已审核关系", exact: true }).click();
  await expect(
    panel.getByText("尚无已审核的互连事实。可录入采集证据后审核。"),
  ).toBeVisible();
  await panel.locator("summary").click();
  await panel.getByLabel("事实有效时间", { exact: true }).fill(start);
  await panel.getByRole("button", { name: "查询历史", exact: true }).click();
  await expect(
    panel.getByText("NVLink 连接（双向）", { exact: true }),
  ).toBeVisible();
  const historical = await (
    await context.request.get(
      base +
        `/api/v1/cmdb/ci/${item.ci_id}/relationships?valid_at=${encodeURIComponent(start + "Z")}`,
    )
  ).json();
  expect(
    historical.items.some(
      (r: { relationship_id: string }) => r.relationship_id === identity,
    ),
  ).toBe(true);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(
    panel.getByText("NVLink 连接（双向）", { exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({ path: "/tmp/keel-rel-mobile.png", fullPage: true });
  expect(errors).toEqual([]);
});
