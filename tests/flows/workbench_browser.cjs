/* global require, process, console, URL, fetch */
/* eslint @typescript-eslint/no-require-imports: "off" -- standalone Node acceptance script */
// Real desktop acceptance. Uses an explicit temporary project session; no credentials in artifacts.
const fs = require("node:fs");
const path = require("node:path");
const assert = require("node:assert/strict");
const { chromium } = require("@playwright/test");
const project = process.env.KEEL_PROJECT_ID;
const output = path.resolve("docs/qa/flows/stage3");
const proof = JSON.parse(
  fs.readFileSync(path.join(output, "workbench-api.json")),
);
const base = process.env.KEEL_BASE_URL || "http://127.0.0.1:8082";
const web = process.env.KEEL_WEB_URL || "http://127.0.0.1:5174";
const root = web + "/projects/" + project;
async function source() {
  const r = await fetch(
    base + "/api/v1/flows/workbench/flows/" + proof.flow_id + "/source",
    {
      headers: {
        Cookie: "keel_session=" + process.env.KEEL_SESSION_TOKEN,
        "X-Project-ID": project,
      },
    },
  );
  assert.equal(r.status, 200);
  return r.json();
}
(async () => {
  const browser = await chromium.launch({ headless: true });
  try {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 900 },
    });
    await context.addCookies([
      {
        name: "keel_session",
        value: process.env.KEEL_SESSION_TOKEN,
        domain: new URL(web).hostname,
        path: "/",
      },
    ]);
    const page = await context.newPage();
    const errors = [],
      failures = [],
      external = [],
      nativeUI = [];
    page.on("pageerror", (e) => errors.push(e.message));
    page.on("response", (r) => {
      if (r.status() >= 400)
        failures.push({ status: r.status(), path: new URL(r.url()).pathname });
    });
    page.on("request", (r) => {
      const url = new URL(r.url());
      if (
        ["http:", "https:"].includes(url.protocol) &&
        !["127.0.0.1", "localhost"].includes(url.hostname)
      )
        external.push(url.origin);
      if (
        /flows-native|flows-workbench\/assets|\/flows\/native\//.test(
          url.pathname,
        )
      )
        nativeUI.push(url.pathname);
    });
    await page.goto(root + "/flows/studio");
    await page
      .getByRole("link", { name: new RegExp(proof.flow_id) })
      .first()
      .waitFor();
    await page.screenshot({
      path: path.join(output, "studio-list-1440.png"),
      fullPage: true,
    });
    await page
      .getByRole("link", { name: new RegExp(proof.flow_id) })
      .first()
      .click();
    await page.locator(".monaco-editor .view-line").first().waitFor();
    const before = await source();
    await page.getByRole("button", { name: /AI 助手|AI Copilot/ }).click();
    await page.getByRole("combobox", { name: /AI 助手|AI Copilot/ }).click();
    await page.getByRole("option", { name: /^修改$|^Edit$/ }).click();
    await page
      .getByRole("textbox", { name: /描述你的需求|Describe your request/ })
      .fill(
        'Prepend the single command echo "KEEL_AI_CONFIRMED_STAGE3" to the selected shell task script. Explain this change. Preserve every existing command, heredoc, indentation, file name, credential reference, SSH option and output. Do not modify any other Flow property. Return the complete modified script using script output.',
      );
    await page.getByRole("button", { name: /^发送$|^Send$/ }).click();
    await page
      .getByRole("button", { name: /^预览$|^Preview$/ })
      .waitFor({ timeout: 180000 });
    assert.equal(
      (await source()).revision,
      before.revision,
      "AI must not save",
    );
    await page.getByRole("button", { name: /^预览$|^Preview$/ }).click();
    await page.locator(".monaco-diff-editor").waitFor();
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.screenshot({
      path: path.join(output, "ai-reviewed-1920.png"),
      fullPage: true,
    });
    await page
      .getByRole("button", { name: /应用到草稿|Apply to draft/ })
      .click();
    await page.getByRole("dialog").waitFor({ state: "hidden" });
    await page.getByText(/未保存修改|Unsaved changes/).waitFor();
    assert.equal(
      (await source()).revision,
      before.revision,
      "Applying draft must not save",
    );
    await page.getByRole("button", { name: /^校验$|^Validate$/ }).click();
    await page
      .getByText(/校验通过|Validation passed/)
      .first()
      .waitFor();
    await page
      .getByRole("button", { name: /审阅并保存|Review & save/ })
      .click();
    await page.getByRole("dialog").waitFor();
    await page.locator(".monaco-diff-editor").waitFor();
    await page
      .getByRole("button", { name: /保存新版本|Save revision/ })
      .click();
    await page.getByRole("dialog").waitFor({ state: "hidden", timeout: 30000 });
    const saved = await source();
    assert(
      saved.revision > before.revision &&
        saved.source.includes("KEEL_AI_CONFIRMED_STAGE3"),
    );
    await page.getByRole("button", { name: /^运行$|^Run$/ }).click();
    await page
      .getByRole("button", { name: /运行此版本|Run this revision/ })
      .click();
    await page.waitForURL(/\/flows\/runs\//, { timeout: 40000 });
    await page
      .getByText("KEEL_AI_CONFIRMED_STAGE3", { exact: false })
      .first()
      .waitFor({ timeout: 50000 });
    await page
      .getByText(/执行成功\s*SUCCESS|Succeeded\s*SUCCESS/)
      .first()
      .waitFor({ timeout: 50000 });
    await page.locator(".react-flow__node").first().waitFor();
    const executionURL = page.url();
    await page.screenshot({
      path: path.join(output, "ssh-execution-1920.png"),
      fullPage: true,
    });
    await page.getByRole("tab", { name: /设备结果|Target results/ }).click();
    await page
      .getByText("keel-flows-ssh-test-target", { exact: true })
      .waitFor();
    await page.screenshot({
      path: path.join(output, "target-results-1920.png"),
      fullPage: true,
    });
    const replayRequest = page.waitForRequest(
      (r) => r.method() === "POST" && r.url().endsWith("/actions"),
    );
    await page.getByRole("button", { name: /^重放$|^Replay$/ }).click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: /^重放$|^Replay$/ })
      .click();
    const dispatchedAction = await replayRequest;
    await page.waitForURL(
      (url) =>
        url.pathname.includes("/flows/runs/") &&
        url.pathname !== new URL(executionURL).pathname,
      { timeout: 40000 },
    );
    await page
      .getByText(/执行成功\s*SUCCESS|Succeeded\s*SUCCESS/)
      .first()
      .waitFor({ timeout: 50000 });
    const replayURL = page.url();
    const replayResponse = await fetch(dispatchedAction.url(), {
      method: "POST",
      headers: {
        Cookie: "keel_session=" + process.env.KEEL_SESSION_TOKEN,
        "X-Project-ID": project,
        "X-CSRF-Token": process.env.KEEL_CSRF_TOKEN,
        "Content-Type": "application/json",
        "Idempotency-Key": dispatchedAction.headers()["idempotency-key"],
      },
      body: dispatchedAction.postData(),
    });
    assert.equal(replayResponse.status, 202);
    assert.equal(
      (await replayResponse.json()).result_execution_id,
      new URL(replayURL).pathname.split("/").pop(),
    );
    await page.getByRole("tab", { name: /设备结果|Target results/ }).click();
    await page
      .getByText("keel-flows-ssh-test-target", { exact: true })
      .waitFor();
    // Replay can retain multiple TaskRuns; select a concrete instance before testing URL restoration.
    await page
      .getByRole("button", { name: /ssh_check/ })
      .last()
      .click();
    const selectedURL = page.url();
    assert(
      selectedURL.includes("task_run_id="),
      "Stable TaskRun selection must survive refresh",
    );
    await page.reload();
    await page.getByRole("tab", { name: /设备结果|Target results/ }).click();
    await page
      .getByText("keel-flows-ssh-test-target", { exact: true })
      .waitFor();
    assert.equal(page.url(), selectedURL);
    const viewer = await browser.newContext({
      viewport: { width: 1440, height: 900 },
    });
    await viewer.addCookies([
      {
        name: "keel_session",
        value: process.env.KEEL_VIEWER_TOKEN,
        domain: new URL(web).hostname,
        path: "/",
      },
    ]);
    const readPage = await viewer.newPage();
    await readPage.goto(root + "/flows/studio/" + proof.flow_id);
    await readPage.locator(".monaco-editor .view-line").first().waitFor();
    assert.equal(
      await readPage
        .getByRole("button", { name: /审阅并保存|Review & save/ })
        .count(),
      0,
    );
    assert.equal(
      await readPage.getByRole("button", { name: /^运行$|^Run$/ }).isDisabled(),
      true,
    );
    await readPage.screenshot({
      path: path.join(output, "readonly-1440.png"),
      fullPage: true,
    });
    assert.deepEqual(errors, []);
    assert.deepEqual(failures, []);
    assert.deepEqual(external, []);
    assert.deepEqual(nativeUI, []);
    const report = {
      project_id: project,
      flow_id: proof.flow_id,
      before_revision: before.revision,
      approved_revision: saved.revision,
      execution_url: executionURL,
      replay_url: replayURL,
      replay_idempotent: true,
      stable_selection_url: selectedURL,
      ai_diff_confirmed: true,
      native_validation: true,
      explicit_save_and_run: true,
      readonly_ui: true,
      errors,
      failures,
      external_requests: external,
      native_ui_requests: nativeUI,
    };
    fs.writeFileSync(
      path.join(output, "browser.json"),
      JSON.stringify(report, null, 2) + "\n",
    );
    console.log(JSON.stringify(report));
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
