import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
import { execFileSync } from "node:child_process";

test("Identity view separates current aliases from historical evidence", async ({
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
  const stamp = new Date().toISOString();
  const response = await page.request.post(base + "/api/v1/cmdb/assets", {
    headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
    data: {
      display_name: "Identity history fixture",
      asset_type: "server",
      fact_state: "planned",
      provenance: [
        {
          source_system: "manual",
          source_revision_id: "identity-fixture",
          evidence_ref: "fixture:identity",
          observed_at: stamp,
          received_at: stamp,
          authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
        },
      ],
    },
  });
  expect(response.status(), await response.text()).toBe(201);
  const asset = (await response.json()).data;
  for (const id of [f.tenant, asset.ci_id])
    if (!/^[0-9a-f-]{36}$/.test(id)) throw Error("invalid fixture ID");
  // Read-side fixture only; this test does not claim an arrival registration workflow.
  const sql = `INSERT INTO cmdb.external_ref(external_ref_id,tenant_id,ci_id,provider,entity_family,identifier_type,normalized_value,raw_value,valid_from,valid_to,recorded_from,first_seen_at,last_seen_at) VALUES
 ('${randomUUID()}','${f.tenant}','${asset.ci_id}','fixture:${asset.ci_id}','server','external_id','OLD-TAG','OLD-TAG',now()-interval '2 hours',now()-interval '1 hour',now()-interval '2 hours',now()-interval '2 hours',now()-interval '1 hour'),
 ('${randomUUID()}','${f.tenant}','${asset.ci_id}','fixture:${asset.ci_id}','server','external_id','CURRENT-TAG','CURRENT-TAG',now()-interval '1 hour',NULL,now()-interval '1 hour',now()-interval '1 hour',now());`;
  execFileSync(
    "docker",
    [
      "exec",
      "-i",
      "keel-v2-dev-postgres",
      "sh",
      "-c",
      'exec psql -U "$POSTGRES_USER" -d "$1" -v ON_ERROR_STOP=1',
      "sh",
      f.database,
    ],
    { input: sql },
  );
  await page.goto(base + "/cmdb/assets/" + asset.ci_id);
  await expect(page.getByText("CURRENT-TAG", { exact: true })).toBeVisible();
  await expect(page.getByText("OLD-TAG", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "全部历史", exact: true }).click();
  await expect(page.getByText("OLD-TAG", { exact: true })).toBeVisible();
  await page.reload();
  await expect(page.getByText("OLD-TAG", { exact: true })).toBeVisible();
  await page.getByText("按历史时间查询", { exact: true }).click();
  const past = new Date(Date.now() - 90 * 60 * 1000);
  const local = new Date(past.getTime() - past.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 19);
  await page.getByLabel("有效时间", { exact: true }).fill(local);
  await page.getByRole("button", { name: "查询", exact: true }).click();
  await expect(page.getByText("OLD-TAG", { exact: true })).toBeVisible();
  await expect(page.getByText("CURRENT-TAG", { exact: true })).toHaveCount(0);
  await page.getByRole("button", { name: "当前身份", exact: true }).click();
  await expect(page.getByLabel("有效时间", { exact: true })).toHaveValue("");
  await expect(page.getByText("CURRENT-TAG", { exact: true })).toBeVisible();
  await expect(page.getByText("OLD-TAG", { exact: true })).toHaveCount(0);
  await page.screenshot({
    path: "/tmp/keel-identity-history-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(
    page.getByRole("button", { name: "当前身份", exact: true }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "/tmp/keel-identity-history-mobile.png",
    fullPage: true,
  });
});
