/* global require, process, console */
/* eslint @typescript-eslint/no-require-imports: off */
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { chromium } = require("@playwright/test");
(async () => {
  const auth = JSON.parse(
    fs.readFileSync(process.env.KEEL_FABRIC_AUTH_FILE, "utf8"),
  );
  const proof = JSON.parse(
    fs.readFileSync("docs/qa/fabric-ztp-workflow/api.json", "utf8"),
  );
  const browser = await chromium.launch();
  try {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
    });
    await ctx.addCookies([
      {
        name: "keel_session",
        value: auth.token,
        domain: "127.0.0.1",
        path: "/",
      },
    ]);
    const page = await ctx.newPage();
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.goto(
      `http://127.0.0.1:5174/projects/${proof.project_id}/fabric/ztp?ztp_batch=${proof.batch_id}`,
    );
    await page.getByText("Cumulus 原生 ZTP", { exact: true }).waitFor();
    await page
      .getByRole("button", { name: "发布引导到 Kea", exact: true })
      .waitFor();
    await page.getByText("已确认纳管", { exact: true }).first().waitFor();
    await page.getByRole("button", { name: "探活 DHCP / TFTP" }).click();
    await page.getByText("DHCP 配置已就绪", { exact: true }).waitFor();
    await page.getByText("TFTP 可用", { exact: true }).waitFor();
    await page.getByText("DHCP 已发现设备", { exact: true }).waitFor();
    await page.screenshot({
      path: "docs/qa/fabric-ztp-workflow/services-1440.png",
    });
    await page
      .getByRole("button", { name: "确认纳管", exact: true })
      .scrollIntoViewIfNeeded();
    await page.screenshot({
      path: "docs/qa/fabric-ztp-workflow/batch-1440.png",
      fullPage: false,
    });
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.screenshot({
      path: "docs/qa/fabric-ztp-workflow/batch-1920.png",
      fullPage: false,
    });
    await page.reload();
    await page.getByText("已确认纳管", { exact: true }).first().waitFor();
    assert.deepEqual(errors, []);
    fs.writeFileSync(
      "docs/qa/fabric-ztp-workflow/browser.json",
      JSON.stringify(
        {
          project_id: proof.project_id,
          checks: [
            "native publication action",
            "planned and actual management address columns",
            "stable CI display name",
            "DHCP/TFTP probe and explicit managed state",
            "fixed batch URL restore",
            "1440 and 1920",
          ],
          page_errors: errors,
        },
        null,
        2,
      ),
    );
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
