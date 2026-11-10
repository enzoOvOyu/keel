import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("CMDB captures immutable fact revision and restores its link", async ({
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
  const post = async (path: string, data: unknown, status = 201) => {
    const response = await context.request.post(base + "/api/v1" + path, {
      headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
      data,
    });
    expect(response.status(), await response.text()).toBe(status);
    return response.json();
  };
  const now = new Date().toISOString();
  const asset = (
    await post("/cmdb/assets", {
      display_name: "Revision fixture",
      asset_type: "server",
      fact_state: "planned",
      provenance: [
        {
          source_system: "manual",
          source_revision_id: "revision-browser",
          evidence_ref: "fixture:revision",
          observed_at: now,
          received_at: now,
          authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
        },
      ],
    })
  ).data;
  await post("/cmdb/ci/" + asset.ci_id + "/project-assignments", {
    project_id: f.project,
    valid_from: now,
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + "/cmdb/overview");
  await page.getByRole("button", { name: "保存事实版本", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "保存事实版本", exact: true })
    .click();
  await expect(page.getByRole("dialog")).not.toBeVisible();
  await expect(page.getByText("不可变版本", { exact: true })).toBeVisible();
  const url = page.url();
  expect(new URL(url).searchParams.get("cmdb_revision_id")).toBeTruthy();
  const read = await context.request.get(
    base +
      "/api/v1/cmdb/revisions/" +
      new URL(url).searchParams.get("cmdb_revision_id"),
  );
  expect(read.status()).toBe(200);
  const m = (await read.json()).data;
  expect(
    m.sections.find((s: { section: string }) => s.section === "assets").count,
  ).toBeGreaterThan(0);
  await page.reload();
  await expect(page.getByText("不可变版本", { exact: true })).toBeVisible();
  await page.screenshot({
    path: "/tmp/keel-revision-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "/tmp/keel-revision-mobile.png",
    fullPage: true,
  });
});
