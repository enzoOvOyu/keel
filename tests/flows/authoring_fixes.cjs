/* global require, process, Buffer, console, URL, fetch */
/* eslint @typescript-eslint/no-require-imports: "off" -- opt-in desktop browser acceptance */
// Creates a safe local Docker echo Flow and test files in the supplied non-production project.
const fs = require("fs"),
  assert = require("node:assert/strict"),
  crypto = require("node:crypto");
const { chromium } = require("@playwright/test");
(async () => {
  const s = {
    token: process.env.KEEL_SESSION_TOKEN,
    csrf: process.env.KEEL_CSRF_TOKEN,
  };
  const project = process.env.KEEL_PROJECT_ID;
  assert(
    project && s.token && s.csrf,
    "Supply an authorized non-production project session",
  );
  const apiBase =
    (process.env.KEEL_BASE_URL || "http://127.0.0.1:8082") + "/api/v1";
  async function seed(method, path, body, expected = 200) {
    const r = await fetch(apiBase + path, {
      method,
      headers: {
        Cookie: "keel_session=" + s.token,
        "X-CSRF-Token": s.csrf,
        "X-Project-ID": project,
        "Idempotency-Key": crypto.randomUUID(),
        "Content-Type": "application/json",
      },
      body: body ? JSON.stringify(body) : undefined,
    });
    const value = await r.json();
    assert.equal(r.status, expected, JSON.stringify(value));
    return value;
  }
  const configuration = await seed("GET", "/flows/workbench/context");
  const tag = crypto.randomUUID().slice(0, 8);
  const d = {
    project_id: project,
    flow_id: "keel_fix_" + tag,
    directory: "/qa_fix_" + tag,
    memory_marker: "QA_MEMORY_" + tag,
  };
  for (const [name, bytes] of [
    ["a.sh", Buffer.from("echo FILE_ORIGINAL_A\n")],
    ["b.sh", Buffer.from("echo FILE_ORIGINAL_B\n")],
    [
      "driver.bin",
      Buffer.from(Array.from({ length: 4096 }, (_, i) => i % 256)),
    ],
  ])
    await seed("PUT", "/flows/workbench/namespace-files", {
      path: d.directory + "/" + name,
      directory: false,
      content_base64: bytes.toString("base64"),
      expected_etag: null,
    });
  await seed(
    "POST",
    "/flows/workbench/flows",
    {
      source: `id: ${d.flow_id}\nnamespace: ${configuration.namespace}\ntasks:\n  - id: shell\n    type: io.kestra.plugin.scripts.shell.Script\n    containerImage: keel-flows-ssh-anchor:stage1\n    taskRunner:\n      type: io.kestra.plugin.scripts.runner.docker.Docker\n      pullPolicy: NEVER\n    script: |\n      echo FLOW_OLD\n`,
    },
    201,
  );
  const out = "docs/qa/flows/authoring-fixes";
  const b = await chromium.launch({ headless: true });
  const context = await b.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await context.addCookies([
    {
      name: "keel_session",
      value: s.token,
      domain: new URL(process.env.KEEL_WEB_URL || "http://127.0.0.1:5174")
        .hostname,
      path: "/",
    },
  ]);
  const p = await context.newPage();
  const errors = [],
    failures = [],
    external = [],
    aiRequests = [];
  p.on("pageerror", (e) => {
    errors.push(e.message);
    console.log("ERROR", e.message);
  });
  p.on("response", (r) => {
    if (r.status() >= 400) {
      failures.push({ path: new URL(r.url()).pathname, status: r.status() });
      console.log("HTTP", r.status(), new URL(r.url()).pathname);
    }
  });
  p.on("request", (r) => {
    const u = new URL(r.url());
    if (
      ["http:", "https:"].includes(u.protocol) &&
      !["127.0.0.1", "localhost"].includes(u.hostname)
    )
      external.push(u.origin);
    if (u.pathname.endsWith("/flows/assistant") && r.method() === "POST")
      aiRequests.push(r.postDataJSON());
  });
  const root =
    (process.env.KEEL_WEB_URL || "http://127.0.0.1:5174") +
    "/projects/" +
    d.project_id;
  async function saved() {
    const r = await fetch(
      apiBase + "/flows/workbench/flows/" + d.flow_id + "/source",
      {
        headers: {
          Cookie: "keel_session=" + s.token,
          "X-Project-ID": d.project_id,
        },
      },
    );
    assert.equal(r.status, 200);
    return r.json();
  }
  async function editor(text) {
    await p.locator(".monaco-editor .view-line").first().waitFor();
    await p.locator(".monaco-editor .view-lines").first().click();
    await p.keyboard.press("Control+a");
    await p.keyboard.insertText(text);
  }
  try {
    await p.goto(root + "/flows/library");
    await p
      .getByRole("button", { name: d.directory.slice(1), exact: true })
      .click();
    await p.getByRole("button", { name: "a.sh", exact: true }).click();
    await editor("echo FILE_DRAFT_PRESERVED\n");
    await p.getByRole("button", { name: "b.sh", exact: true }).click();
    await p.getByRole("button", { name: "a.sh", exact: true }).click();
    await p
      .locator(".view-line")
      .filter({ hasText: "FILE_DRAFT_PRESERVED" })
      .first()
      .waitFor();
    await p.reload();
    await p
      .locator(".view-line")
      .filter({ hasText: "FILE_DRAFT_PRESERVED" })
      .first()
      .waitFor();
    await p.screenshot({ path: out + "/file-draft-1440.png", fullPage: true });
    console.log("draft switching/reload passed");
    await p.getByRole("button", { name: "driver.bin", exact: true }).click();
    await p.getByText("二进制文件", { exact: true }).waitFor();
    const downloadEvent = p.waitForEvent("download");
    await p.getByRole("button", { name: /^下载$|^Download$/ }).click();
    const download = await downloadEvent;
    const bytes = fs.readFileSync(await download.path());
    const expected = Buffer.from(
      Array.from({ length: 4096 }, (_, i) => i % 256),
    );
    assert.deepEqual(bytes, expected);
    await p.screenshot({
      path: out + "/binary-download-1440.png",
      fullPage: true,
    });
    console.log("binary bytes passed");
    await p.goto(root + "/flows/studio/" + d.flow_id);
    await editor("echo FLOW_NEW_REVISION\n");
    await p.getByRole("button", { name: "选择运行版本", exact: true }).click();
    await p.getByRole("menuitem", { name: /运行已保存的 r1/ }).click();
    await p.getByText(/未保存修改不会参与执行/).waitFor();
    await p.getByRole("button", { name: "取消", exact: true }).click();
    await p.getByRole("button", { name: "保存并运行", exact: true }).click();
    await p.locator(".monaco-diff-editor").waitFor();
    await p.getByRole("button", { name: "保存新版本", exact: true }).click();
    await p
      .getByRole("button", { name: "运行此版本", exact: true })
      .waitFor({ timeout: 30000 });
    const v2 = await saved();
    assert.equal(v2.revision, 2);
    assert(v2.source.includes("FLOW_NEW_REVISION"));
    assert(!v2.source.includes("commands:"));
    await p.getByRole("button", { name: "运行此版本", exact: true }).click();
    await p.waitForURL(/\/flows\/runs\//, { timeout: 40000 });
    await p
      .getByText("FLOW_NEW_REVISION", { exact: false })
      .first()
      .waitFor({ timeout: 40000 });
    await p
      .getByText(/执行成功\s*SUCCESS/)
      .first()
      .waitFor({ timeout: 40000 });
    const executionURL = p.url();
    console.log("save/run real revision passed");
    await p.goto(root + "/flows/studio/" + d.flow_id);
    await p.locator(".monaco-editor .view-line").first().waitFor();
    await p.getByRole("button", { name: "AI 助手", exact: true }).click();
    await p.getByText("一起完成下一步", { exact: true }).waitFor();
    await p.screenshot({
      path: out + "/copilot-start-1440.png",
      fullPage: true,
    });
    await p
      .getByRole("textbox", { name: "描述你的需求…", exact: true })
      .fill(
        "记住本次验收标记 " +
          d.memory_marker +
          "。请简要解释当前脚本，不要修改代码，也不要执行任何操作。",
      );
    await p.getByRole("button", { name: "发送", exact: true }).click();
    await p.getByTestId("copilot-answer").first().waitFor({ timeout: 180000 });
    await p
      .getByRole("button", { name: "发送", exact: true })
      .waitFor({ timeout: 180000 });
    assert.equal((await saved()).revision, 2);
    await p.getByRole("tab", { name: "修改", exact: true }).click();
    await p
      .getByRole("textbox", { name: "描述你的需求…", exact: true })
      .fill(
        "保持原有命令，再追加一行 echo，输出上一轮对话里我让你记住的验收标记。返回修改后的脚本，不要保存或运行。",
      );
    await p.getByRole("button", { name: "发送", exact: true }).click();
    await p
      .getByRole("button", { name: "查看变更", exact: true })
      .waitFor({ timeout: 180000 });
    assert.equal(aiRequests.length, 2);
    assert.equal(aiRequests[1].messages.length, 2);
    assert(aiRequests[1].messages[0].content.includes(d.memory_marker));
    await p.setViewportSize({ width: 1920, height: 1080 });
    await p.screenshot({
      path: out + "/copilot-conversation-1920.png",
      fullPage: true,
    });
    await p.getByRole("button", { name: "查看变更", exact: true }).click();
    await p.locator(".monaco-diff-editor").waitFor();
    await p.screenshot({
      path: out + "/copilot-diff-1920.png",
      fullPage: true,
    });
    await p.getByRole("button", { name: "应用到草稿", exact: true }).click();
    await p.getByRole("dialog").waitFor({ state: "hidden" });
    await p.getByText("未保存修改", { exact: true }).waitFor();
    const proposalText = await p
      .locator(".monaco-editor .view-lines")
      .first()
      .innerText();
    assert(proposalText.includes(d.memory_marker), proposalText);
    assert.equal((await saved()).revision, 2);
    await p.getByRole("button", { name: "撤销应用", exact: true }).click();
    await p.getByText("已保存", { exact: true }).first().waitFor();
    await p.getByRole("button", { name: "关闭 AI 面板", exact: true }).click();
    await p.getByRole("button", { name: "AI 助手", exact: true }).click();
    assert.equal(await p.getByTestId("copilot-turn").count(), 2);
    console.log(
      "AI conversation, actual follow-up, Diff, apply/undo and reopen passed",
    );
    assert.deepEqual(errors, []);
    assert.deepEqual(failures, []);
    assert.deepEqual(external, []);
    const report = {
      project_id: d.project_id,
      flow_id: d.flow_id,
      executed_revision: 2,
      execution_url: executionURL,
      binary_sha256: crypto.createHash("sha256").update(bytes).digest("hex"),
      binary_byte_exact: true,
      file_draft_switching_and_reload: true,
      shell_script_field: "script",
      old_revision_explicit: true,
      save_then_run: true,
      ai_real_turns: 2,
      ai_history_received: true,
      ai_diff_apply_undo: true,
      ai_reopen_history: true,
      ai_auto_saved: false,
      ai_auto_executed: false,
      errors,
      failures,
      external,
    };
    fs.writeFileSync(
      out + "/browser.json",
      JSON.stringify(report, null, 2) + "\n",
    );
    console.log(JSON.stringify(report));
  } finally {
    await b.close();
  }
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
