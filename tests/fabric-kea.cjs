/* global require, process, console, localStorage */
/* eslint @typescript-eslint/no-require-imports: off */
const fs = require("node:fs");
const assert = require("node:assert/strict");
const { chromium } = require("@playwright/test");
(async () => {
  const auth = JSON.parse(
    fs.readFileSync(process.env.KEEL_FABRIC_AUTH_FILE, "utf8"),
  );
  const browser = await chromium.launch({ headless: true });
  const context = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await context.addCookies([
    { name: "keel_session", value: auth.token, domain: "127.0.0.1", path: "/" },
  ]);
  const page = await context.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const root = `http://127.0.0.1:5174/projects/${auth.project}/fabric/ztp`;
  try {
    await page.goto(root);
    await page
      .getByRole("heading", { name: "ZTP 引导接入", exact: true })
      .waitFor();
    await page.getByLabel("管理网段 *", { exact: true }).waitFor();
    await page
      .getByRole("button", { name: "探活 Kea DHCP", exact: true })
      .click();
    await page
      .getByText("服务与项目 DHCP 配置已就绪", { exact: true })
      .waitFor();
    await page.screenshot({
      path: "docs/qa/fabric-kea/environment-1440.png",
      fullPage: true,
    });
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.screenshot({
      path: "docs/qa/fabric-kea/environment-1920.png",
      fullPage: true,
    });
    await page.getByText("已有脚本与接入批次", { exact: true }).click();
    await page
      .getByRole("heading", { name: "ZTP / Onboarding", exact: true })
      .waitFor();
    await page.reload();
    assert.equal(
      await page.getByLabel("管理网段 *", { exact: true }).inputValue(),
      "198.18.75.0/24",
    );
    await page.evaluate(() => localStorage.setItem("keel.locale", "en-US"));
    await page.reload();
    await page
      .getByRole("heading", { name: "ZTP onboarding", exact: true })
      .waitFor();
    await page
      .getByRole("button", { name: "Probe Kea DHCP", exact: true })
      .click();
    await page
      .getByText("Service and project DHCP configuration ready", {
        exact: true,
      })
      .waitFor();
    await page.screenshot({
      path: "docs/qa/fabric-kea/environment-en-1920.png",
      fullPage: true,
    });
    assert.deepEqual(errors, []);
    fs.writeFileSync(
      "docs/qa/fabric-kea/browser.json",
      JSON.stringify(
        {
          project_id: auth.project,
          checks: [
            "real native Kea probe",
            "project network restored after refresh",
            "legacy batch UI retained",
            "Chinese and English",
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
