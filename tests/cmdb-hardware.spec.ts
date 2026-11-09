import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";

test("GPU identity read projection, temporal query and physical inventory", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "requires isolated CMDB database");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  if (!/^keel_cmdb_ui_[a-f0-9]+$/.test(f.database))
    throw new Error("isolated database required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const policy = await (
    await context.request.get(base + "/api/v1/cmdb/authority-policy")
  ).json();
  const now = new Date().toISOString();
  const provenance = [
    {
      source_system: "manual",
      source_revision_id: randomUUID(),
      evidence_ref:
        "Synthetic hardware identity browser fixture — not OEM evidence",
      observed_at: now,
      received_at: now,
      authority_policy_revision: policy.authority_policy_revision,
    },
  ];
  const response = await context.request.post(base + "/api/v1/cmdb/assets", {
    headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
    data: {
      display_name: "GPU identity acceptance host",
      asset_type: "server",
      fact_state: "planned",
      provenance,
    },
  });
  expect(response.status()).toBe(201);
  const host = (await response.json()).data;
  const gpu = randomUUID(),
    alias = "GPU-" + randomUUID();
  // Read-side acceptance uses preexisting resolved observations in an isolated DB.
  // This is not a substitute for the later Observation ingestion acceptance.
  const sql = `INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name,lifecycle_state) VALUES('${gpu}','${f.tenant}','gpu','Physical GPU acceptance fixture','inventoried');
 INSERT INTO cmdb.hardware_component(tenant_id,ci_id,component_type) VALUES('${f.tenant}','${gpu}','gpu');
 INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,fact_state,provenance,valid_from) VALUES('${randomUUID()}','${f.tenant}','${gpu}','${host.ci_id}','${host.ci_id}','observed','${JSON.stringify(provenance)}',now());
 INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,first_seen_at,last_seen_at) VALUES('${randomUUID()}','${f.tenant}','${gpu}','nvml','gpu','gpu_uuid','${alias}','${alias}',now(),now(),now());`;
  execFileSync(
    "docker",
    [
      "exec",
      "-i",
      "keel-v2-dev-postgres",
      "sh",
      "-c",
      'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$1"',
      "sh",
      f.database,
    ],
    { input: sql, stdio: ["pipe", "pipe", "pipe"] },
  );
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(base + "/cmdb/assets");
  await page.getByRole("button", { name: "GPU 身份查询", exact: true }).click();
  await page.getByLabel("GPU UUID", { exact: true }).fill(alias);
  await page.getByRole("button", { name: "查询身份", exact: true }).click();
  await expect(page.getByText("精确匹配", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("heading", { name: "Physical GPU acceptance fixture" }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "GPU identity acceptance host" }),
  ).toBeVisible();
  await page
    .getByLabel("系统获知时间", { exact: true })
    .fill("2020-01-01T00:00");
  await page.getByRole("button", { name: "查询身份", exact: true }).click();
  await expect(page.getByText("未解析", { exact: true })).toBeVisible();
  await page.getByLabel("系统获知时间", { exact: true }).fill("");
  await page.getByRole("button", { name: "查询身份", exact: true }).click();
  await expect(page.getByText("精确匹配", { exact: true })).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page
    .getByRole("link", { name: "GPU identity acceptance host" })
    .click();
  await page.getByRole("tab", { name: "实际硬件组成", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "实际硬件组成", exact: true }),
  ).toBeVisible();
  await expect(
    page.getByRole("cell", {
      name: "Physical GPU acceptance fixture",
      exact: true,
    }),
  ).toBeVisible();
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.screenshot({
    path: "/tmp/keel-hardware-acceptance.png",
    fullPage: true,
  });
  expect(errors).toEqual([]);
});
