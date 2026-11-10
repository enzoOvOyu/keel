import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID, createHash } from "node:crypto";

test("CMDB HCA endpoints and physical connections preserve identity and history", async ({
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
  const gpuUUID = "HCA-" + randomUUID();
  const item = {
    item_id: randomUUID(),
    ci_id: randomUUID(),
    field_path: "hardware.inventory",
    value_state: "VALUE",
    fact_state: "observed",
    observed_at: at,
    evidence_ref: evidence,
    value: {
      component_type: "hca",
      parent_ci_id: host.ci_id,
      model_revision_id: null,
      slot_id: null,
      external_refs: [
        {
          provider: "manual",
          provider_instance: null,
          entity_family: "hca",
          identifier_type: "serial_number",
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

  await post(
    "/cmdb/ci/" + host.ci_id + "/project-assignments",
    {
      project_id: f.project,
      deployment_id: null,
      valid_from: at,
    },
    201,
  );
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + `/cmdb/assets/${host.ci_id}?tab=network`);
  const panel = page.getByRole("region", { name: "接口与端口", exact: true });
  const start = new Date(Date.now() - 180000).toISOString().slice(0, 19);
  const middle =
    new Date(Date.now() - 120000).toISOString().slice(0, 16) + ":00";
  const end = new Date(Date.now() - 30000).toISOString().slice(0, 19);
  const select = async (label: string, option: string) => {
    await page
      .getByRole("dialog")
      .getByRole("combobox", { name: label, exact: true })
      .click();
    await page.getByRole("option").filter({ hasText: option }).click();
  };
  const recordPort = async (name: string, guid: string) => {
    await panel.getByRole("button", { name: "登记端口", exact: true }).click();
    const d = page.getByRole("dialog");
    await d.getByLabel("端点名称", { exact: true }).fill(name);
    await select("端点类型", "InfiniBand");
    await select("所属组件", gpuUUID);
    await d
      .getByLabel("支持速率（bit/s，逗号分隔；未知留空）", { exact: true })
      .fill("400000000000");
    await d.getByLabel("IB Port GUID（可选）", { exact: true }).fill(guid);
    await d.getByLabel("生效时间", { exact: true }).fill(start);
    await d.getByLabel("来源证据", { exact: true }).fill(evidence);
    await d.getByRole("button", { name: "登记端口", exact: true }).click();
    await expect(d).not.toBeVisible();
    await expect(
      panel.getByRole("row").filter({ hasText: name }),
    ).toBeVisible();
  };
  await recordPort("IB-1", "1122334455667788");
  await recordPort("IB-2", "1122334455667799");
  await panel.getByRole("tab", { name: "网络接口", exact: true }).click();
  await panel.getByRole("button", { name: "登记接口", exact: true }).click();
  let d = page.getByRole("dialog");
  await d.getByLabel("端点名称", { exact: true }).fill("ib0");
  await select("所属组件", gpuUUID);
  await select("承载物理端口", "IB-1");
  await d.getByLabel("网络用途", { exact: true }).fill("compute");
  await d
    .getByLabel("MAC 地址（可选）", { exact: true })
    .fill("02:11:22:33:44:55");
  await d.getByLabel("生效时间", { exact: true }).fill(start);
  await d.getByLabel("来源证据", { exact: true }).fill(evidence);
  await d.getByRole("button", { name: "登记接口", exact: true }).click();
  await expect(d).not.toBeVisible();
  await panel
    .getByRole("row")
    .filter({ hasText: "ib0" })
    .getByRole("button", { name: "更正事实", exact: true })
    .click();
  d = page.getByRole("dialog");
  await d.getByLabel("端点名称", { exact: true }).fill("ib-primary");
  await d.getByLabel("生效时间", { exact: true }).fill(middle);
  await d.getByLabel("来源证据", { exact: true }).fill(evidence);
  await d.getByRole("button", { name: "更正事实", exact: true }).click();
  await expect(d).not.toBeVisible();
  await expect(panel.getByText("ib-primary", { exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "连接关系", exact: true }).click();
  const connections = page.getByRole("region", {
    name: "连接关系",
    exact: true,
  });
  await connections
    .getByRole("button", { name: "登记物理连接", exact: true })
    .click();
  d = page.getByRole("dialog");
  await select("本端端口", "IB-1");
  await d.getByRole("combobox", { name: "选择设备", exact: true }).click();
  await page.getByRole("option").filter({ hasText: hostName }).click();
  await select("对端端口", "IB-2");
  await d.getByLabel("生效时间", { exact: true }).fill(middle);
  await d.getByLabel("来源证据", { exact: true }).fill(evidence);
  await d.getByRole("button", { name: "登记物理连接", exact: true }).click();
  await expect(d).not.toBeVisible();
  await expect(
    connections.getByText("未经连通性验证", { exact: true }),
  ).toBeVisible();
  await page.screenshot({
    path: "/tmp/keel-endpoints-desktop.png",
    fullPage: true,
  });
  const before = await (
    await context.request.get(
      base + `/api/v1/cmdb/connections?asset_id=${host.ci_id}`,
    )
  ).json();
  expect(before.items).toHaveLength(1);
  const identity = before.items[0].connection_id;
  await connections
    .getByRole("button", { name: "结束连接", exact: true })
    .click();
  d = page.getByRole("dialog");
  await d.getByLabel("结束时间", { exact: true }).fill(end);
  await d.getByLabel("来源证据", { exact: true }).fill(evidence);
  await d.getByRole("button", { name: "结束连接", exact: true }).click();
  await expect(d).not.toBeVisible();
  await expect(
    connections.getByText("当前条件下没有已登记的物理连接，不代表链路未连接。"),
  ).toBeVisible();
  await connections
    .getByLabel("事实有效时间", { exact: true })
    .fill(middle.slice(0, 16));
  await connections
    .getByRole("button", { name: "查询关系", exact: true })
    .click();
  await expect(
    connections.getByText("未经连通性验证", { exact: true }),
  ).toBeVisible();
  const historical = await (
    await context.request.get(
      base +
        `/api/v1/cmdb/connections?asset_id=${host.ci_id}&valid_at=${encodeURIComponent(middle + "Z")}`,
    )
  ).json();
  expect(historical.items[0].connection_id).toBe(identity);
  await page.getByRole("tab", { name: "接口与端口", exact: true }).click();
  await expect(panel.getByText("ib-primary", { exact: true })).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "/tmp/keel-endpoints-mobile.png",
    fullPage: true,
  });
  expect(errors).toEqual([]);
});
