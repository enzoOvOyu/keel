import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID, createHash } from "node:crypto";

test("CMDB captured MIG hierarchy review preserves generations and historical identity", async ({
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
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + `/cmdb/assets/${host.ci_id}?tab=hardware`);
  await page.getByRole("button", { name: "MIG 层级", exact: true }).click();
  const panel = page.getByRole("region", { name: "MIG 动态资源", exact: true });
  await expect(
    panel.getByText("尚无已审核的 MIG 层级，不代表设备未启用 MIG。", {
      exact: true,
    }),
  ).toBeVisible();
  await panel.getByRole("tab", { name: "观察与审核", exact: true }).click();
  await panel
    .getByRole("button", { name: "登记 MIG 证据来源", exact: true })
    .click();
  let dialog = page.getByRole("dialog");
  const collector = "Captured MIG " + randomUUID().slice(0, 8);
  await dialog.getByLabel("来源名称", { exact: true }).fill(collector);
  await dialog.getByLabel("来源证据", { exact: true }).fill(evidence);
  await dialog.getByRole("button", { name: "批准并登记", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  const stampA =
    new Date(Date.now() - 120000).toISOString().slice(0, 16) + ":00";
  const record = async (gen: string, groups: number, stamp: string) => {
    await panel
      .getByRole("button", { name: "录入 MIG 采集快照", exact: true })
      .click();
    dialog = page.getByRole("dialog");
    await dialog
      .getByRole("combobox", { name: "来源名称", exact: true })
      .click();
    await page.getByRole("option", { name: collector, exact: true }).click();
    await dialog.getByLabel("配置代际", { exact: true }).fill(gen);
    await dialog.getByLabel("采集时间", { exact: true }).fill(stamp);
    await dialog
      .getByRole("checkbox", { name: "完整快照", exact: true })
      .check();
    for (let i = 0; i < groups; i++) {
      await dialog
        .getByRole("button", { name: "添加 GI", exact: true })
        .click();
      const gi = dialog
        .getByRole("group", { name: "GPU Instance (GI)", exact: true })
        .nth(i);
      await gi.getByLabel("GI ID", { exact: true }).fill(String(i));
      await gi
        .getByLabel("采集的 Profile", { exact: true })
        .fill("captured.gi.profile");
      await dialog
        .getByRole("button", { name: "添加 CI", exact: true })
        .click();
      const ci = dialog
        .getByRole("group", { name: "Compute Instance (CI)", exact: true })
        .nth(i);
      await ci.getByLabel("GI ID", { exact: true }).fill(String(i));
      await ci.getByLabel("CI ID", { exact: true }).fill("0");
      await ci
        .getByLabel("采集的 Profile", { exact: true })
        .fill("captured.ci.profile");
    }
    await dialog
      .getByRole("button", { name: "保存为观察候选", exact: true })
      .click();
    await expect(dialog).not.toBeVisible();
    const row = panel.getByRole("row").filter({ hasText: gen });
    await row
      .getByRole("button", { name: "审核 MIG 层级", exact: true })
      .click();
    dialog = page.getByRole("dialog");
    await dialog
      .getByLabel("审核说明", { exact: true })
      .fill("Captured driver hierarchy verified against approved evidence");
    await dialog.getByRole("button", { name: "确认审核", exact: true }).click();
    await expect(dialog).not.toBeVisible();
    await expect(row.getByText("已采纳", { exact: true })).toBeVisible();
  };
  await record("browser-config-a", 2, stampA);
  const old = (
    await (
      await context.request.get(
        base + `/api/v1/cmdb/gpus/${item.ci_id}/mig-resources`,
      )
    ).json()
  ).items;
  expect(old).toHaveLength(4);
  const knownA = new Date().toISOString();
  await panel.getByRole("tab", { name: "GI / CI 层级", exact: true }).click();
  await expect(panel.getByText("GI 0 / CI 0", { exact: true })).toBeVisible();
  await expect(panel.getByText("GI 1 / CI 0", { exact: true })).toBeVisible();
  await panel.getByRole("tab", { name: "观察与审核", exact: true }).click();
  await record(
    "browser-config-b",
    1,
    new Date(Date.now() - 30000).toISOString().slice(0, 19),
  );
  await panel.getByRole("tab", { name: "GI / CI 层级", exact: true }).click();
  await expect(
    panel.getByText("配置代际: browser-config-b", { exact: true }),
  ).toBeVisible();
  const now = (
    await (
      await context.request.get(
        base + `/api/v1/cmdb/gpus/${item.ci_id}/mig-resources`,
      )
    ).json()
  ).items;
  expect(now).toHaveLength(2);
  expect(
    now.some((n: { resource: { resource_ci_id: string } }) =>
      old.some(
        (o: { resource: { resource_ci_id: string } }) =>
          o.resource.resource_ci_id === n.resource.resource_ci_id,
      ),
    ),
  ).toBe(false);
  const history = await context.request.get(
    base +
      `/api/v1/cmdb/gpus/${item.ci_id}/mig-resources?valid_at=${stampA}Z&known_at=${knownA}`,
  );
  expect(history.status()).toBe(200);
  expect((await history.json()).items).toHaveLength(4);
  await panel.getByText("查询历史关联", { exact: true }).click();
  await panel
    .getByLabel("事实有效时间", { exact: true })
    .fill(stampA.slice(0, 16));
  await panel.getByRole("button", { name: "查询历史", exact: true }).click();
  await expect(
    panel.getByText("配置代际: browser-config-a", { exact: true }),
  ).toBeVisible();
  await expect(panel.getByText("GI 1 / CI 0", { exact: true })).toBeVisible();
  await panel.getByRole("button", { name: "返回当前", exact: true }).click();
  await panel.scrollIntoViewIfNeeded();
  await page.screenshot({ path: "/tmp/keel-mig-desktop.png" });
  await page.setViewportSize({ width: 390, height: 844 });
  await panel.scrollIntoViewIfNeeded();
  await page.screenshot({ path: "/tmp/keel-mig-mobile.png" });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  expect(errors).toEqual([]);
});
