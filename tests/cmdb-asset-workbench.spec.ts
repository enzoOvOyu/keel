import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("Asset workbench edits selected assets and recovers version conflicts", async ({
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
  const stamp = new Date().toISOString(),
    suffix = randomUUID().slice(0, 8),
    assets = [];
  for (let i = 0; i < 2; i++) {
    const response = await context.request.post(base + "/api/v1/cmdb/assets", {
      headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
      data: {
        display_name: `Workbench ${suffix} ${i}`,
        asset_type: "server",
        fact_state: "planned",
        provenance: [
          {
            source_system: "manual",
            source_revision_id: "workbench-fixture",
            evidence_ref: "fixture:workbench",
            observed_at: stamp,
            received_at: stamp,
            authority_policy_revision: "14ec8826-7a61-5f34-8d75-d6847ed5d260",
          },
        ],
      },
    });
    expect(response.status(), await response.text()).toBe(201);
    assets.push((await response.json()).data);
  }
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(
    base + "/cmdb/assets?q=" + encodeURIComponent("Workbench " + suffix),
  );
  await page
    .getByRole("checkbox", { name: "选择本页设备", exact: true })
    .click();
  await page.getByRole("button", { name: "批量编辑", exact: true }).click();
  const dialog = page.getByRole("dialog");
  const first = dialog.getByRole("textbox").nth(0);
  await first.fill("");
  await first.pressSequentially("Renamed engineering server");
  await expect(first).toHaveValue("Renamed engineering server");
  await dialog.getByLabel("设备子类 1", { exact: true }).fill("training");
  const concurrent = await context.request.patch(
    base + "/api/v1/cmdb/assets/" + assets[1].asset_id,
    {
      headers: { "X-CSRF-Token": f.csrf, "If-Match": "1" },
      data: { display_name: "Concurrent engineering change" },
    },
  );
  expect(concurrent.status(), await concurrent.text()).toBe(200);
  await dialog.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(dialog.getByRole("status")).toContainText("1");
  await expect(
    dialog.getByRole("button", { name: "重新读取失败项后编辑", exact: true }),
  ).toBeVisible();
  await dialog
    .getByRole("button", { name: "重新读取失败项后编辑", exact: true })
    .click();
  await expect(dialog.getByRole("textbox").nth(0)).toHaveValue(
    "Concurrent engineering change",
  );
  await dialog.getByRole("textbox").nth(0).fill("Resolved engineering server");
  await dialog.getByRole("button", { name: "保存变更", exact: true }).click();
  await expect(
    dialog.getByRole("button", { name: "重新读取失败项后编辑", exact: true }),
  ).toHaveCount(0);
  for (const a of assets) {
    const r = await context.request.get(
      base + "/api/v1/cmdb/assets/" + a.asset_id,
    );
    expect((await r.json()).data.fact_state).toBe("planned");
  }
  await page.goto(base + "/cmdb/assets/" + assets[0].asset_id);
  const summary = page.getByRole("region", {
    name: "工程结构摘要",
    exact: true,
  });
  await expect(
    summary.getByText("已登记物理组件", { exact: true }),
  ).toBeVisible();
  await expect(summary.getByText("未知", { exact: true })).toBeVisible();
  await page.screenshot({
    path: "/tmp/keel-workbench-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "/tmp/keel-workbench-mobile.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  const post = async (path: string, data: unknown, status: number) => {
    const response = await context.request.post(base + "/api/v1" + path, {
      headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
      data,
    });
    expect(response.status(), await response.text()).toBe(status);
    return response.json();
  };
  await post(
    "/cmdb/ci/" + assets[0].asset_id + "/project-assignments",
    { project_id: f.project, valid_from: new Date().toISOString() },
    201,
  );
  const captured = (
    await post(
      "/cmdb/revisions",
      {
        project_id: f.project,
        asset_ids: [assets[0].asset_id],
        valid_at: new Date().toISOString(),
        source_revision_ids: ["workbench-fixture"],
      },
      201,
    )
  ).data;
  const current = (
    await (
      await context.request.get(
        base + "/api/v1/cmdb/assets/" + assets[0].asset_id,
      )
    ).json()
  ).data;
  const changed = await context.request.patch(
    base + "/api/v1/cmdb/assets/" + assets[0].asset_id,
    {
      headers: { "X-CSRF-Token": f.csrf, "If-Match": String(current.revision) },
      data: { display_name: "Name after snapshot" },
    },
  );
  expect(changed.status(), await changed.text()).toBe(200);
  await page.goto(
    base +
      "/cmdb/overview?cmdb_revision_id=" +
      captured.cmdb_revision.revision_id,
  );
  await page.getByText("查看版本内资产", { exact: true }).click();
  await expect(
    page
      .locator("details")
      .filter({ has: page.getByText("查看版本内资产", { exact: true }) })
      .getByRole("cell", { name: "Renamed engineering server", exact: true }),
  ).toBeVisible();
  await expect(
    page
      .locator("details")
      .filter({ has: page.getByText("查看版本内资产", { exact: true }) })
      .getByRole("cell", { name: "Name after snapshot", exact: true }),
  ).toHaveCount(0);
  await page.reload();
  await page.getByText("查看版本内资产", { exact: true }).click();
  await expect(
    page
      .locator("details")
      .filter({ has: page.getByText("查看版本内资产", { exact: true }) })
      .getByRole("cell", { name: "Renamed engineering server", exact: true }),
  ).toBeVisible();
});
