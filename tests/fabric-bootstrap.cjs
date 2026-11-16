/* global require, process, console, URL */
/* eslint @typescript-eslint/no-require-imports: off */
// Explicit QA project only. Authentication is loaded from a private temporary file and never saved in artifacts.
const fs = require("node:fs");
const path = require("node:path");
const assert = require("node:assert/strict");
const { chromium } = require("@playwright/test");
const auth = JSON.parse(
  fs.readFileSync(process.env.KEEL_FABRIC_AUTH_FILE, "utf8"),
);
const proof = JSON.parse(
  fs.readFileSync("docs/qa/fabric-bootstrap/api-setup.json", "utf8"),
);
const output = "docs/qa/fabric-bootstrap";
(async () => {
  const browser = await chromium.launch({ headless: true });
  const context = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await context.addCookies([
    { name: "keel_session", value: auth.token, domain: "127.0.0.1", path: "/" },
  ]);
  const page = await context.newPage();
  const errors = [],
    failures = [],
    requests = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("response", (r) => {
    if (
      r.url().includes("/api/v1/") &&
      r.status() >= 400 &&
      !(r.status() === 404 && r.url().endsWith("/fabric/workspace"))
    )
      failures.push({ url: new URL(r.url()).pathname, status: r.status() });
  });
  page.on("requestfinished", (r) => {
    if (r.url().includes("/api/v1/"))
      requests.push({
        path: new URL(r.url()).pathname,
        method: r.method(),
        duration_ms: r.timing().responseEnd,
      });
  });
  try {
    await page.goto(
      "http://127.0.0.1:5174/projects/" + proof.project_id + "/fabric",
    );
    await page
      .getByRole("heading", { name: "网络实施", exact: true })
      .waitFor();
    await page.getByRole("heading", { name: "尚未接收网络实施输入" }).waitFor();
    await page.screenshot({
      path: path.join(output, "empty-1440.png"),
      fullPage: true,
    });
    await page
      .getByRole("button", { name: "选择工程快照", exact: true })
      .click();
    await page
      .getByRole("button")
      .filter({ hasText: proof.cmdb_revision_id.slice(0, 8) })
      .click();
    await page
      .getByRole("button", { name: "发布网络输入并进入工作区", exact: true })
      .click();
    await page.getByText("QA-R01-Leaf01", { exact: true }).waitFor();
    await page.getByText("QA-R02-GPU02", { exact: true }).waitFor();
    await page.getByRole("checkbox", { name: "选择本页", exact: true }).check();
    await page.screenshot({
      path: path.join(output, "devices-1440.png"),
      fullPage: true,
    });
    await page.getByRole("tab", { name: "网络规划", exact: true }).click();
    await page.getByRole("button", { name: "新增网络平面" }).click();
    await page.getByLabel("平面名称", { exact: true }).fill("Compute Ethernet");
    await page
      .getByLabel("变更说明", { exact: true })
      .fill("Explicit QA network intent; no device execution");
    await page
      .getByRole("combobox")
      .filter({ hasText: "选择网络平面" })
      .click();
    await page
      .getByRole("option", { name: "Compute Ethernet", exact: true })
      .click();
    await page
      .getByPlaceholder("例如 leaf、spine、oob_management")
      .fill("engineering_review");
    await page.getByRole("button", { name: /将所选设备加入平面 · 6/ }).click();
    await page
      .getByRole("button", { name: "保存方案版本", exact: true })
      .click();
    await page.getByText("网络方案已保存", { exact: true }).waitFor();
    await page.reload();
    await page.getByLabel("平面名称", { exact: true }).waitFor();
    assert.equal(
      await page.getByLabel("平面名称", { exact: true }).inputValue(),
      "Compute Ethernet",
    );
    await page.screenshot({
      path: path.join(output, "plan-1440.png"),
      fullPage: true,
    });
    await page.getByRole("button", { name: "工程建议", exact: true }).click();
    await page
      .getByLabel("需要分析的工程问题", { exact: true })
      .fill(
        "请检查已提供的网络平面意图还缺哪些实施信息。没有设备能力和端口证据时不要假定任何配置参数；只给工程建议，不执行任何操作。",
      );
    const aiResponse = page.waitForResponse(
      (r) => r.url().endsWith("/fabric/assistant"),
      { timeout: 130000 },
    );
    await page
      .getByRole("button", { name: "生成工程建议", exact: true })
      .click();
    const response = await aiResponse;
    const advice = await response.json();
    assert.equal(response.status(), 200, JSON.stringify(advice));
    assert.ok(advice.summary);
    assert.equal(advice.cmdb_revision_id, proof.cmdb_revision_id);
    fs.writeFileSync(
      path.join(output, "ai-result.json"),
      JSON.stringify(advice, null, 2),
    );
    await page.getByText(advice.summary, { exact: true }).waitFor();
    await page.screenshot({
      path: path.join(output, "ai-1440.png"),
      fullPage: true,
    });
    await page.keyboard.press("Escape");
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.getByRole("tab", { name: "实施设备", exact: true }).click();
    await page.screenshot({
      path: path.join(output, "devices-1920.png"),
      fullPage: true,
    });
    await page.getByRole("link", { name: "查看网络架构", exact: true }).click();
    await page.waitForURL(/\/topology\/fabric/);
    await page.goBack();
    await page
      .getByRole("heading", { name: "网络实施", exact: true })
      .waitFor();
    assert.deepEqual(errors, []);
    assert.deepEqual(failures, []);
    fs.writeFileSync(
      path.join(output, "browser.json"),
      JSON.stringify(
        {
          project_id: proof.project_id,
          errors,
          failures,
          requests,
          viewports: ["1440x900", "1920x1080"],
          ai_real_provider: true,
          hardware_executed: false,
        },
        null,
        2,
      ),
    );
    console.log(
      "Fabric fixed input, plan, real AI and cross-module navigation passed",
    );
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
