import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID, createHash } from "node:crypto";

test("CMDB navigation, overview and temporal relationship workbench use real scoped facts", async ({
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
  const post = async (path: string, data: unknown, status = 200) => {
    const response = await context.request.post(base + "/api/v1" + path, {
      headers: {
        "X-CSRF-Token": f.csrf,
        "Idempotency-Key": randomUUID(),
        "If-Match": "1",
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
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(base + "/cmdb");
  await expect(page).toHaveURL(/\/cmdb\/overview$/);
  await expect(
    page.getByRole("heading", { name: "资产总览", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: hostName, exact: true }),
  ).toBeVisible();
  const sidebar = page.locator('[data-slot="sidebar-content"]');
  await expect(
    sidebar.getByRole("link", { name: "资产总览", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await sidebar.getByRole("link", { name: "关系与位置", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "关系与位置", exact: true }),
  ).toBeVisible();
  await page.getByRole("combobox", { name: "选择设备", exact: true }).click();
  await page.getByPlaceholder("搜索设备名称或标识").fill(hostName);
  await page.getByRole("option").filter({ hasText: hostName }).click();
  await expect(
    page.getByText("GPU · " + gpuUUID, { exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("tab", { name: "端口连接", exact: true }),
  ).toBeDisabled();
  await expect(
    page.getByRole("tab", { name: "机柜位置", exact: true }),
  ).toBeDisabled();
  await page.getByRole("combobox", { name: "事实状态", exact: true }).click();
  await page.getByRole("option", { name: "核验", exact: true }).click();
  await expect(
    page.getByText(
      "所选设备、时间和事实状态下没有可读取的组件归属。未观测不代表设备没有硬件。",
      { exact: true },
    ),
  ).toBeVisible();
  await page.getByRole("combobox", { name: "事实状态", exact: true }).click();
  await page.getByRole("option", { name: "全部事实状态", exact: true }).click();
  await expect(
    page.getByText("GPU · " + gpuUUID, { exact: true }),
  ).toBeVisible();
  await page
    .getByLabel("系统获知时间", { exact: true })
    .fill("2020-01-01T00:00");
  await page.getByRole("button", { name: "查询关系", exact: true }).click();
  await expect(
    page.getByText(
      "所选设备、时间和事实状态下没有可读取的组件归属。未观测不代表设备没有硬件。",
      { exact: true },
    ),
  ).toBeVisible();
  await page.reload();
  await expect(page.getByLabel("系统获知时间", { exact: true })).toHaveValue(
    "2020-01-01T00:00",
  );
  await page.getByRole("button", { name: "查询当前关系", exact: true }).click();
  await expect(
    page.getByText("GPU · " + gpuUUID, { exact: true }),
  ).toBeVisible();
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({
    path: "/tmp/keel-cmdb-relationships.png",
    fullPage: true,
  });
  await page.getByRole("link", { name: "打开资产 360", exact: true }).click();
  await expect(
    sidebar.getByRole("link", { name: "资产清单", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await page.locator('[data-sidebar="trigger"]').click();
  await page.getByRole("button", { name: "CMDB", exact: true }).click();
  await page.getByRole("menuitem", { name: "型号目录", exact: true }).click();
  await expect(page).toHaveURL(/\/cmdb\/models$/);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.locator('[data-sidebar="trigger"]').click();
  await page
    .getByRole("dialog")
    .getByRole("link", { name: "资产总览", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(
    page.getByRole("heading", { name: "资产总览", exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page.screenshot({
    path: "/tmp/keel-cmdb-overview-mobile.png",
    fullPage: true,
  });
  expect(errors).toEqual([]);
});
