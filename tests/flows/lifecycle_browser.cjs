/* global require,process,console */
/* eslint @typescript-eslint/no-require-imports: "off" -- explicit browser acceptance */
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { chromium } = require("@playwright/test");
const base = "http://127.0.0.1:5192",
  s = JSON.parse(
    fs.readFileSync("/tmp/keel-lifecycle-qa-session.json", "utf8"),
  ),
  out = "docs/qa/flows/execution-lifecycle";
(async () => {
  const browser = await chromium.launch();
  const errors = [];
  try {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
      acceptDownloads: true,
    });
    await ctx.addCookies([
      { name: "keel_session", value: s.token, domain: "127.0.0.1", path: "/" },
    ]);
    const page = await ctx.newPage();
    page.on("pageerror", (e) => errors.push(e.message));
    page.setDefaultTimeout(20000);
    await page.goto(
      `${base}/projects/${s.project}/flows/runs/3MdE5xtdL66llHhQJItnoX`,
    );
    await page.getByTestId("execution-logs").waitFor();
    await page.getByText("TRIAL_STDERR", { exact: true }).waitFor();
    assert.equal(
      await page.getByText("范围与时间", { exact: true }).count(),
      0,
    );
    await page.screenshot({
      path: out + "/logs-grouped-1440.png",
      fullPage: true,
    });
    console.log("grouped rendered");
    await page.getByRole("button", { name: "时间顺序", exact: true }).click();
    await page.getByRole("button", { name: "下一个错误", exact: true }).click();
    await page.screenshot({
      path: out + "/logs-temporal-1440.png",
      fullPage: true,
    });
    await page
      .getByRole("textbox", { name: "搜索日志", exact: true })
      .fill("TRIAL_STDERR");
    await page.getByRole("button", { name: "搜索", exact: true }).click();
    await page.getByText("TRIAL_STDERR", { exact: true }).waitFor();
    await page.waitForTimeout(500);
    assert.equal(
      await page.getByText("TRIAL_FILE_CONTENT", { exact: true }).count(),
      0,
    );
    const downloadPromise = page.waitForEvent("download");
    await page.getByRole("button", { name: "下载日志", exact: true }).click();
    const download = await downloadPromise;
    await download.saveAs(out + "/filtered-log.txt");
    const text = fs.readFileSync(out + "/filtered-log.txt", "utf8");
    assert(text.includes("TRIAL_STDERR"));
    assert(!text.includes("TRIAL_FILE_CONTENT"));
    console.log("server search/download passed");
    await page.getByRole("tab", { name: "执行过程", exact: true }).click();
    await page.getByText("执行状态变化", { exact: true }).waitFor();
    await page.screenshot({
      path: out + "/lifecycle-1440.png",
      fullPage: true,
    });
    await page.goto(
      `${base}/projects/6273789a-1f92-48db-9b45-10402741c46a/flows/runs`,
    );
    await page.getByText("发起时间", { exact: true }).waitFor();
    assert.equal(
      await page.getByText("引擎开始时间", { exact: true }).count(),
      0,
    );
    await page.screenshot({ path: out + "/history-1440.png", fullPage: true });
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.screenshot({ path: out + "/history-1920.png", fullPage: true });
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto(
      `${base}/projects/${s.project}/flows/runs/3MdE5xtdL66llHhQJItnoX`,
    );
    await page.getByText("TRIAL_STDERR", { exact: true }).waitFor();
    await page.screenshot({ path: out + "/logs-1280.png", fullPage: true });
    assert.deepEqual(errors, []);
    fs.writeFileSync(
      out + "/browser-result.json",
      JSON.stringify(
        {
          passed: true,
          errors,
          checks: [
            "grouped",
            "temporal",
            "error navigation",
            "server search",
            "filtered download",
            "actual histories",
            "single list timestamp",
            "1440/1920/1280 viewports",
          ],
        },
        null,
        2,
      ),
    );
    console.log("browser passed");
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
