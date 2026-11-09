import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";

test("manual source → observation → reviewed physical GPU, entirely through real APIs and UI", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "isolated database required");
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
  const at = new Date(Date.now() - 3600000).toISOString();
  const evidence = "urn:keel:synthetic:browser-inventory:" + randomUUID();
  const response = await context.request.post(base + "/api/v1/cmdb/assets", {
    headers: { "X-CSRF-Token": f.csrf, "Idempotency-Key": randomUUID() },
    data: {
      display_name: "Reconciliation browser Host",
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
  });
  expect(response.status()).toBe(201);
  const host = (await response.json()).data;
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(base + "/cmdb/assets/" + host.ci_id);
  await page.getByRole("tab", { name: "实际硬件组成", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "观察与身份审核" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "登记人工来源", exact: true }).click();
  const source = "Browser inventory " + randomUUID().slice(0, 8);
  await page.getByLabel("来源名称", { exact: true }).fill(source);
  await page.getByLabel("来源证据", { exact: true }).fill(evidence);
  await page.getByRole("button", { name: "批准并登记", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("button", { name: "记录硬件观察", exact: true }).click();
  await page.getByRole("dialog").getByRole("combobox").first().click();
  await page.getByRole("option", { name: source, exact: true }).click();
  const gpuUUID = "GPU-" + randomUUID();
  await page.getByLabel("GPU UUID", { exact: true }).fill(gpuUUID);
  await page.getByLabel("事实有效时间", { exact: true }).fill(at.slice(0, 16));
  await page.getByText("运行时标识（可选）", { exact: true }).click();
  await page.getByLabel("PCI BDF", { exact: true }).fill("0000:41:00.0");
  await page.getByLabel("作用域代际", { exact: true }).fill("browser-boot-1");
  // Lose the response after the server commits; the visible retry must reuse the command.
  let lostResponse = false;
  await page.route("**/api/v1/cmdb/observations/bulk", async (route) => {
    if (!lostResponse) {
      lostResponse = true;
      const response = await route.fetch();
      expect(response.status()).toBe(200);
      await route.abort("failed");
    } else await route.continue();
  });
  await page
    .getByRole("button", { name: "提交待审核观察", exact: true })
    .click();
  await expect(page.getByRole("dialog").getByRole("alert")).toBeVisible();
  await page
    .getByRole("button", { name: "提交待审核观察", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByText("待审核", { exact: true })).toBeVisible();
  // Submission alone must not materialize a CI.
  let inventory = await (
    await context.request.get(
      base + "/api/v1/cmdb/assets/" + host.ci_id + "/components",
    )
  ).json();
  expect(inventory.items).toHaveLength(0);
  const observations = await (
    await context.request.get(
      base + "/api/v1/cmdb/assets/" + host.ci_id + "/observations",
    )
  ).json();
  expect(observations.items).toHaveLength(1);
  await page.getByRole("button", { name: "审核身份", exact: true }).click();
  await page
    .getByLabel("审核依据", { exact: true })
    .fill("Synthetic evidence confirmed for browser acceptance");
  await page
    .getByRole("button", { name: "确认身份并入库", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByText("已入库", { exact: true })).toBeVisible();
  inventory = await (
    await context.request.get(
      base + "/api/v1/cmdb/assets/" + host.ci_id + "/components",
    )
  ).json();
  expect(inventory.items).toHaveLength(1);
  expect(inventory.items[0].fact_state).toBe("observed");
  const lookup = await (
    await context.request.get(
      base +
        "/api/v1/cmdb/identity/lookup?identifier_type=gpu_uuid&value=" +
        gpuUUID,
    )
  ).json();
  expect(lookup.outcome).toBe("MATCHED");
  expect(lookup.gpu.host_ci_id).toBe(host.ci_id);
  // GPU UUID is preferred, not a hard dependency: reviewed serial + Host context is supported.
  await page.getByRole("button", { name: "记录硬件观察", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("combobox", { name: "来源名称", exact: true })
    .click();
  await page.getByRole("option", { name: source, exact: true }).click();
  await page.getByRole("combobox", { name: "身份依据", exact: true }).click();
  await page
    .getByRole("option", { name: "板卡序列号 + 当前物理主机", exact: true })
    .click();
  await page
    .getByLabel("组件序列号", { exact: true })
    .fill("SYNTHETIC-BOARD-" + randomUUID().slice(0, 8));
  await page.getByLabel("事实有效时间", { exact: true }).fill(at.slice(0, 16));
  await page
    .getByRole("button", { name: "提交待审核观察", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("button", { name: "审核身份", exact: true }).click();
  await page
    .getByLabel("审核依据", { exact: true })
    .fill("Synthetic board serial and Host independently confirmed");
  await page
    .getByRole("button", { name: "确认身份并入库", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  inventory = await (
    await context.request.get(
      base + "/api/v1/cmdb/assets/" + host.ci_id + "/components",
    )
  ).json();
  expect(inventory.items).toHaveLength(2);
  await expect(page.locator("[data-sonner-toast]")).toHaveCount(0, {
    timeout: 10000,
  });
  await page.setViewportSize({ width: 1440, height: 1000 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page.screenshot({
    path: "/tmp/keel-cmdb-reconciliation-desktop.png",
    fullPage: true,
  });
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBeTruthy();
  await page.screenshot({
    path: "/tmp/keel-cmdb-reconciliation-mobile.png",
    fullPage: true,
  });
  expect(errors).toEqual([]);
});
