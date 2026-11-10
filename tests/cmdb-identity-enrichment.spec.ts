import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("Shared identity review enriches an existing planned asset", async ({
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
  const suffix = randomUUID(),
    serial = "SN-" + suffix.slice(0, 8),
    evidence = "fixture:arrival:" + suffix,
    now = new Date().toISOString();
  const post = async (path: string, data: unknown, status: number) => {
    const response = await context.request.post(base + "/api/v1" + path, {
      headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
      data,
    });
    expect(response.status(), await response.text()).toBe(status);
    return response.json();
  };
  const a = (
    await post(
      "/cmdb/assets",
      {
        display_name: "Planned identity " + suffix.slice(0, 8),
        asset_type: "server",
        fact_state: "planned",
        provenance: [
          {
            source_system: "manual",
            source_revision_id: "arrival-plan",
            evidence_ref: evidence,
            observed_at: now,
            received_at: now,
            authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
          },
        ],
      },
      201,
    )
  ).data;
  await post(
    "/cmdb/observation-producers",
    {
      project_id: f.project,
      deployment_id: null,
      collector_id: suffix,
      approved_evidence_refs: [evidence],
      field_paths: ["identity.external_ref"],
    },
    200,
  );
  await post(
    "/cmdb/observations/bulk",
    {
      project_id: f.project,
      deployment_id: null,
      source_system: "manual",
      collector_id: suffix,
      collector_version: "fixture.v1",
      source_revision_id: suffix,
      source_sequence: null,
      observed_at: now,
      evidence_ref: evidence,
      payload_hash: "a".repeat(64),
      schema_version: "cmdb.observation.v1",
      authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
      items: [
        {
          item_id: suffix,
          ci_id: a.ci_id,
          field_path: "identity.external_ref",
          value_state: "VALUE",
          fact_state: "observed",
          observed_at: now,
          evidence_ref: evidence,
          value: {
            provider: "oem",
            provider_instance: null,
            entity_family: "server",
            identifier_type: "serial_number",
            identifier_value: serial,
            manufacturer_id: "49c601c7-f2f0-510f-93e5-1c9fe9cf184c",
            scope_ci_id: null,
            generation: null,
            parent_external_ref_id: null,
          },
        },
      ],
    },
    200,
  );
  await page.goto(base + "/cmdb/assets/" + a.asset_id + "?tab=history");
  await page.getByRole("button", { name: "审核身份候选", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByText(serial, { exact: true })).toBeVisible();
  await expect(dialog.getByText(/Generic/)).toBeVisible();
  await expect(dialog.getByRole("combobox")).toContainText("确认关联当前资产");
  await dialog
    .getByLabel("审核依据", { exact: true })
    .fill("核对现场标签与到货记录，确认属于当前规划资产");
  await dialog
    .getByRole("button", { name: "确认身份并入库", exact: true })
    .click();
  await expect(dialog).not.toBeVisible();
  await expect(
    page.getByRole("button", { name: "审核身份候选", exact: true }),
  ).toHaveCount(0);
  await page.getByRole("tab", { name: "身份与来源", exact: true }).click();
  await expect(page.getByText(serial, { exact: true })).toBeVisible();
  const current = (
    await (
      await context.request.get(base + "/api/v1/cmdb/assets/" + a.asset_id)
    ).json()
  ).data;
  expect(current.ci_id).toBe(a.ci_id);
  expect(current.fact_state).toBe("planned");
  expect(current.revision).toBe(2);
  await page.reload();
  await expect(page.getByText(serial, { exact: true })).toBeVisible();
  await page.screenshot({
    path: "/tmp/keel-identity-enrichment-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "/tmp/keel-identity-enrichment-mobile.png",
    fullPage: true,
  });
});
