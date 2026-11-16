/* global require, process, console, URL, window */
/* eslint @typescript-eslint/no-require-imports: off */
// Actual local API + fixed Flows file revisions; credentials supplied only through a private temporary file.
const fs = require("node:fs");
const assert = require("node:assert/strict");
const { chromium } = require("@playwright/test");
(async () => {
  const auth = JSON.parse(
    fs.readFileSync(process.env.KEEL_FABRIC_AUTH_FILE, "utf8"),
  );
  const proof = JSON.parse(
    fs.readFileSync(process.env.KEEL_FABRIC_ZTP_FILE, "utf8"),
  );
  const out = "docs/qa/fabric-ztp";
  fs.mkdirSync(out, { recursive: true });
  const browser = await chromium.launch({ headless: true });
  const errors = [],
    failures = [];
  try {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 900 },
    });
    await context.addCookies([
      {
        name: "keel_session",
        value: auth.token,
        domain: "127.0.0.1",
        path: "/",
      },
    ]);
    const page = await context.newPage();
    page.on("pageerror", (e) => errors.push(e.message));
    page.on("response", (r) => {
      if (r.url().includes("/api/v1/") && r.status() >= 400)
        failures.push({ path: new URL(r.url()).pathname, status: r.status() });
    });
    const root =
      "http://127.0.0.1:5174/projects/" + proof.project_id + "/fabric";
    await page.goto(root + "?tab=ztp");
    await page.getByRole("heading", { name: "ZTP / Onboarding" }).waitFor();
    await page
      .getByText("QA stateful Cumulus bootstrap", { exact: true })
      .first()
      .waitFor();
    await page.screenshot({ path: out + "/batches-1440.png", fullPage: true });
    await page
      .getByRole("button", { name: "新增脚本配置", exact: true })
      .click();
    await page.getByRole("dialog").waitFor();
    await page
      .getByRole("dialog")
      .getByRole("button")
      .filter({ hasText: /fabric-ztp-.*\.sh/ })
      .first()
      .click();
    await page.getByRole("dialog").getByRole("combobox").click();
    await page.getByRole("option", { name: "r1", exact: true }).click();
    await page.screenshot({
      path: out + "/fixed-file-1440.png",
      fullPage: true,
    });
    await page.keyboard.press("Escape");
    await page.getByRole("dialog").waitFor({ state: "hidden" });
    await page.goto(root + "?tab=ztp&ztp_batch=" + proof.batch_id);
    await page.getByText("设备时间线", { exact: true }).waitFor();
    await page.getByText("已接入", { exact: true }).waitFor();
    await page.reload();
    await page.getByText("已接入", { exact: true }).waitFor();
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.screenshot({
      path: out + "/timeline-1920.png",
      fullPage: true,
      mask: [page.locator("pre")],
    });
    assert.equal(
      await page
        .locator("body")
        .evaluate((e) => e.scrollWidth > window.innerWidth),
      false,
    );
    assert.deepEqual(errors, []);
    assert.deepEqual(failures, []);
    fs.writeFileSync(
      out + "/browser.json",
      JSON.stringify(
        {
          checks: [
            "project scoped ZTP entry",
            "fixed native file revision selector",
            "Escape and focus panel close",
            "durable URL and refresh",
            "per-device result and timeline",
          ],
          viewports: ["1440x900", "1920x1080"],
          page_errors: errors,
          api_errors: failures,
        },
        null,
        2,
      ) + "\n",
    );
    console.log(
      "ZTP browser passed; screenshots saved (credential manifest masked).",
    );
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
