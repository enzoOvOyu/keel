/* global require,process,console,URL,navigator */
/* eslint @typescript-eslint/no-require-imports: "off" -- opt-in real browser acceptance */
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { chromium } = require("@playwright/test"),
  YAML = require("yaml");
const token = process.env.KEEL_SESSION_TOKEN,
  project = process.env.KEEL_PROJECT_ID,
  base = process.env.KEEL_WEB_URL || "http://127.0.0.1:5188",
  out = process.env.KEEL_EVIDENCE_DIR || "docs/qa/flows/container-dry-run";
assert(token && project);
fs.mkdirSync(out, { recursive: true });
(async () => {
  const b = await chromium.launch(),
    errors = [],
    apiErrors = [],
    steps = [];
  let page;
  try {
    const c = await b.newContext({ viewport: { width: 1440, height: 900 } });
    await c.addCookies([
      {
        name: "keel_session",
        value: token,
        domain: new URL(base).hostname,
        path: "/",
      },
    ]);
    await c.grantPermissions(["clipboard-read", "clipboard-write"]);
    const p = (page = await c.newPage());
    p.setDefaultTimeout(40000);
    p.on("pageerror", (e) => errors.push(e.message));
    p.on("response", (r) => {
      if (r.status() >= 400 && r.url().includes("/api/"))
        apiErrors.push({ path: new URL(r.url()).pathname, status: r.status() });
    });
    const headers = { "X-Project-ID": project };
    const catalog = await (
      await c.request.get(
        base + "/api/v1/flows/workbench/execution-environments",
        { headers },
      )
    ).json();
    const ubuntu = catalog.items.find(
      (e) => e.environment_id === "ubuntu-26.10-gpu-r1",
    );
    assert(ubuntu?.available);
    assert(ubuntu.image_ref.startsWith("sha256:"));
    const name = "qa_dryrun_ui_" + Date.now(),
      namespace = "keel.p" + project.replaceAll("-", "");
    const source = YAML.stringify({
      id: name,
      namespace,
      inputs: [
        { id: "message", type: "STRING", required: true, defaults: "DEFAULT" },
      ],
      tasks: [
        {
          id: "script",
          type: "io.kestra.plugin.scripts.shell.Commands",
          containerImage: ubuntu.image_ref,
          taskRunner: {
            type: "io.kestra.plugin.scripts.runner.docker.Docker",
            pullPolicy: "NEVER",
          },
          env: { MESSAGE: "{{ inputs.message }}" },
          outputFiles: ["result.json"],
          commands: [
            'printf "VALUE=%s\\n" "$MESSAGE"\nprintf "TRIAL_STDERR\\n" >&2\ncat data.txt\nprintf \'{"trial":true}\\n\' > result.json\nexit 7',
          ],
        },
      ],
    });
    await p.goto(`${base}/projects/${project}/flows/studio/new?mode=yaml`);
    await p.locator(".monaco-editor").first().waitFor();
    await p.locator(".monaco-editor").first().click();
    await p.keyboard.press("ControlOrMeta+A");
    await p.evaluate((text) => navigator.clipboard.writeText(text), source);
    await p.keyboard.press("ControlOrMeta+V");
    await p.waitForTimeout(400);
    await p.getByRole("tab", { name: "脚本", exact: true }).click();
    await p.getByRole("combobox", { name: "执行镜像", exact: true }).waitFor();
    await p.screenshot({ path: out + "/environment-1440.png", fullPage: true });
    steps.push(
      "Pinned execution image explicitly visible in script configuration",
    );
    await p
      .getByRole("button", { name: "容器试运行（Dry-run）", exact: true })
      .click();
    const d = p.getByRole("dialog");
    await d.getByLabel("message *", { exact: true }).fill("UI_TRIAL_VALUE");
    await d.locator("summary").filter({ hasText: "测试文件" }).click();
    await d
      .getByLabel("测试文件", { exact: true })
      .fill(JSON.stringify({ "data.txt": "TRIAL_FILE_CONTENT\n" }));
    await d
      .getByLabel("stdout 应包含（可选）", { exact: true })
      .fill("UI_TRIAL_VALUE");
    await p.screenshot({ path: out + "/parameters-1440.png", fullPage: true });
    async function launch(button) {
      const wait = p.waitForResponse(
        (r) =>
          r.request().method() === "POST" &&
          new URL(r.url()).pathname === "/api/v1/flows/workbench/script-trials",
      );
      await d.getByRole("button", { name: button, exact: true }).click();
      const r = await wait;
      assert.equal(r.status(), 202);
      const receipt = await r.json();
      assert.equal(
        receipt.dispatch_state,
        "dispatched",
        JSON.stringify(receipt),
      );
      return receipt;
    }
    const first = await launch("开始试运行");
    console.log("First trial dispatched", first.execution_id);
    await d.getByText("不符合预期", { exact: true }).waitFor();
    assert.match(
      await d.getByLabel("stdout", { exact: true }).innerText(),
      /VALUE=UI_TRIAL_VALUE/,
    );
    assert.match(
      await d.getByLabel("stdout", { exact: true }).innerText(),
      /TRIAL_FILE_CONTENT/,
    );
    assert.match(await d.getByRole("status").innerText(), /实际退出码: 7/);
    await p.screenshot({
      path: out + "/exit-mismatch-1440.png",
      fullPage: true,
    });
    await d.getByRole("tab", { name: "stderr", exact: true }).click();
    assert.match(
      await d.getByLabel("stderr", { exact: true }).innerText(),
      /TRIAL_STDERR/,
    );
    await d.getByRole("tab", { name: "输出文件", exact: true }).click();
    await d.getByRole("button", { name: "result.json", exact: true }).waitFor();
    steps.push(
      "Unsaved Shell draft executed with parameters and files; exit 7 is reported as mismatch, stdout/stderr and output files verified",
    );
    await d.getByLabel("预期退出码", { exact: true }).fill("7");
    const second = await launch("重新试运行");
    assert.notEqual(second.execution_id, first.execution_id);
    await d.getByText("符合预期", { exact: true }).waitFor();
    await d.getByRole("tab", { name: "stdout", exact: true }).click();
    await p.setViewportSize({ width: 1920, height: 1080 });
    await p.screenshot({ path: out + "/matches-1920.png", fullPage: true });
    steps.push(
      "Run again creates a new execution; expected exit 7 matches actual result",
    );
    const list = await (
      await c.request.get(base + "/api/v1/flows/workbench/flows?q=" + name, {
        headers,
      })
    ).json();
    assert.equal(list.items.length, 0);
    steps.push(
      "Original draft was not saved and internal trial definitions stay out of normal Flow catalog",
    );
    await d.getByRole("button", { name: "关闭", exact: true }).first().click();
    const nvue = catalog.items.find(
      (e) => e.environment_id === "cumulus-nvue-5.18.3-r1",
    );
    assert(nvue?.available);
    const nvueSource = YAML.stringify({
      id: name + "_nvue",
      namespace,
      tasks: [
        {
          id: "script",
          type: "io.kestra.plugin.scripts.shell.Commands",
          containerImage: nvue.image_ref,
          taskRunner: {
            type: "io.kestra.plugin.scripts.runner.docker.Docker",
            pullPolicy: "NEVER",
            entryPoint: nvue.entry_point,
          },
          commands: [
            "nv set system hostname keel-browser-check\nnv config diff",
          ],
        },
      ],
    });
    await p.goto(`${base}/projects/${project}/flows/studio/new?mode=yaml`);
    await p.locator(".monaco-editor").first().click();
    await p.keyboard.press("ControlOrMeta+A");
    await p.evaluate((text) => navigator.clipboard.writeText(text), nvueSource);
    await p.keyboard.press("ControlOrMeta+V");
    await p.waitForTimeout(400);
    await p.getByRole("tab", { name: "脚本", exact: true }).click();
    await p
      .getByRole("button", { name: "容器试运行（Dry-run）", exact: true })
      .click();
    await d.getByLabel("预期退出码", { exact: true }).fill("1");
    await d
      .getByLabel("stdout 应包含（可选）", { exact: true })
      .fill("keel-browser-check");
    const nvueReceipt = await launch("开始试运行");
    await d.getByText("符合预期", { exact: true }).waitFor({ timeout: 120000 });
    assert.match(
      await d.getByLabel("stdout", { exact: true }).innerText(),
      /keel-browser-check/,
    );
    await p.setViewportSize({ width: 1280, height: 800 });
    await p.screenshot({ path: out + "/nvue-1280.png", fullPage: true });
    steps.push(
      "Genuine NVUE candidate configuration executed through Kestra Docker; native diff exit 1 and hostname verified at 1280px",
    );
    await d.getByRole("button", { name: "关闭", exact: true }).first().click();
    await p.getByText("English", { exact: true }).click();
    await p
      .getByRole("button", { name: "Container dry-run", exact: true })
      .click();
    await p
      .getByRole("dialog")
      .getByRole("button", { name: "Start trial", exact: true })
      .waitFor();
    await p.screenshot({ path: out + "/english-1920.png", fullPage: true });
    steps.push("English UI verified");
    assert.deepEqual(errors, []);
    assert.deepEqual(apiErrors, []);
    fs.writeFileSync(
      out + "/browser-result.json",
      JSON.stringify(
        {
          project,
          steps,
          first,
          second,
          nvue: nvueReceipt,
          environment: ubuntu.environment_id,
          image: ubuntu.image_ref,
          pageErrors: errors,
          apiErrors,
          originalFlowSaved: false,
          deviceCommands: false,
        },
        null,
        2,
      ) + "\n",
    );
    console.log("Container dry-run browser acceptance passed");
  } catch (e) {
    if (page) {
      await page.screenshot({ path: out + "/failure.png", fullPage: true });
      fs.writeFileSync(
        out + "/failure.json",
        JSON.stringify(
          { errors, apiErrors, text: await page.locator("body").innerText() },
          null,
          2,
        ),
      );
    }
    console.error(e);
    process.exitCode = 1;
  } finally {
    await b.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
