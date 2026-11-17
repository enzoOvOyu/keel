/* global require, process, console, URL */
/* eslint @typescript-eslint/no-require-imports: "off" -- opt-in browser acceptance */
// Creates an isolated QA definition and optionally runs only its local echo/print tasks.
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { chromium } = require("@playwright/test"),
  YAML = require("yaml");
const token = process.env.KEEL_SESSION_TOKEN,
  project = process.env.KEEL_PROJECT_ID;
assert(token && project, "Supply an authorized QA session and project");
const base = process.env.KEEL_WEB_URL || "http://127.0.0.1:5186",
  out = "docs/qa/flows/studio-controls";
fs.mkdirSync(out, { recursive: true });
(async () => {
  const b = await chromium.launch();
  const steps = [],
    errors = [],
    apiErrors = [];
  let flow;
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
    const p = await c.newPage();
    p.setDefaultTimeout(30000);
    p.on("pageerror", (e) => errors.push(e.message));
    p.on("response", (r) => {
      if (r.status() >= 400 && r.url().includes("/api/"))
        apiErrors.push({ path: new URL(r.url()).pathname, status: r.status() });
    });
    function step(s) {
      steps.push(s);
      console.log(s);
    }
    async function choose(name) {
      const d = p.getByRole("dialog");
      await d.getByRole("button", { name, exact: true }).click();
      await d.waitFor({ state: "hidden" });
    }
    async function closeDialog() {
      await p
        .getByRole("dialog")
        .getByRole("button", { name: "关闭", exact: true })
        .click();
    }
    async function save() {
      await p.getByRole("button", { name: "校验", exact: true }).click();
      await p.getByText("校验通过", { exact: true }).first().waitFor();
      await p.getByRole("button", { name: "审阅并保存", exact: true }).click();
      const response = p.waitForResponse(
        (r) =>
          r.request().method() === "POST" &&
          new URL(r.url()).pathname === "/api/v1/flows/workbench/flows",
      );
      await p
        .getByRole("dialog")
        .getByRole("button", { name: "保存新版本", exact: true })
        .click();
      const r = await response;
      assert.equal(r.status(), 201);
      flow = (await r.json()).flow_id;
      await p.waitForURL((u) => u.pathname.endsWith("/flows/studio/" + flow));
    }
    await p.goto(`${base}/projects/${project}/flows/studio/new`);
    await p.getByRole("button", { name: "新增任务", exact: true }).waitFor();
    const flowId = "qa_studio_controls_" + Date.now();
    await p.getByLabel("流程 ID", { exact: true }).fill(flowId);
    await p.getByRole("button", { name: "新增任务", exact: true }).click();
    for (const name of [
      "Shell / Bash",
      "Python",
      "顺序执行",
      "并行执行",
      "条件分支",
      "遍历循环",
      "条件循环",
      "子流程",
      "依赖编排",
    ])
      await p
        .getByRole("dialog")
        .getByRole("button", { name, exact: true })
        .waitFor();
    await p.screenshot({ path: out + "/task-picker-1440.png", fullPage: true });
    await closeDialog();
    step("Installed script and control task choices available");
    await p.getByRole("button", { name: "流程设置", exact: true }).click();
    const settings = p.getByRole("dialog");
    await settings
      .getByRole("button", { name: "添加输入参数", exact: true })
      .click();
    await settings.getByLabel("参数名", { exact: true }).fill("message");
    await settings.getByLabel("默认值", { exact: true }).fill("QA_BINDING");
    await settings
      .getByRole("button", { name: "应用输入定义", exact: true })
      .click();
    await settings
      .getByRole("button", { name: "添加输入参数", exact: true })
      .click();
    await settings.getByLabel("参数名", { exact: true }).nth(1).fill("targets");
    await settings.getByLabel("类型", { exact: true }).nth(1).click();
    await p.getByRole("option", { name: "ARRAY", exact: true }).click();
    await settings
      .getByLabel("默认值", { exact: true })
      .nth(1)
      .fill('["one","two"]');
    await settings
      .getByRole("button", { name: "应用输入定义", exact: true })
      .click();
    await settings
      .getByRole("button", { name: "添加定时触发器", exact: true })
      .click();
    assert.equal(
      await settings.getByLabel("启用", { exact: true }).isChecked(),
      false,
    );
    await settings
      .getByRole("button", { name: "应用触发器配置", exact: true })
      .click();
    await p.screenshot({
      path: out + "/flow-settings-1440.png",
      fullPage: true,
    });
    await closeDialog();
    step("Typed flow inputs and disabled schedule configured");
    await p.getByRole("button", { name: "新增任务", exact: true }).click();
    await choose("遍历循环");
    const loop = await p.getByLabel("任务", { exact: true }).inputValue();
    await p
      .getByLabel("遍历数据 *", { exact: true })
      .fill("{{ inputs.targets }}");
    await p.getByRole("button", { name: "内部任务", exact: true }).click();
    await choose("条件分支");
    const condition = await p.getByLabel("任务", { exact: true }).inputValue();
    await p
      .getByLabel("条件表达式 *", { exact: true })
      .fill("{{ item.value == 'one' }}");
    await p.getByRole("button", { name: "条件成立", exact: true }).click();
    await choose("Python");
    const python = await p.getByLabel("任务", { exact: true }).inputValue();
    step("Loop contains an If branch with a Python script");
    assert.equal(await p.getByLabel("执行镜像", { exact: true }).count(), 0);
    assert.equal(
      await p.getByLabel("任务运行环境 *", { exact: true }).count(),
      0,
    );
    await p.locator(".monaco-editor").first().click();
    await p.keyboard.press("ControlOrMeta+A");
    await p.keyboard.insertText(
      'import os\nprint("KEEL_CONTROLS_QA", os.environ["MESSAGE"], os.environ["TARGET"])\n',
    );
    await p.getByRole("button", { name: "添加环境变量", exact: true }).click();
    await p.getByLabel("环境变量名", { exact: true }).fill("MESSAGE");
    await p
      .getByRole("combobox", { name: "引用流程输入", exact: true })
      .click();
    await p.getByRole("option", { name: "message", exact: true }).click();
    await p.getByRole("button", { name: "添加环境变量", exact: true }).click();
    await p.getByLabel("环境变量名", { exact: true }).nth(1).fill("TARGET");
    await p
      .getByRole("combobox", { name: "引用流程输入", exact: true })
      .nth(1)
      .click();
    await p.getByRole("option", { name: "当前循环项", exact: true }).click();
    await p.getByRole("button", { name: "应用环境变量", exact: true }).click();
    step("Flow input and loop item bound as script environment variables");
    await p.getByLabel("添加可选参数", { exact: true }).click();
    await p.getByRole("option", { name: "failFast", exact: true }).click();
    await p
      .getByRole("combobox", {
        name: "Fail the task on the first command with a non-zero status.",
        exact: true,
      })
      .click();
    await p.getByRole("option", { name: "启用", exact: true }).click();
    // Optional boolean value is explicitly set, then removed from the serialized source.
    const remove = p.getByRole("button", {
      name: "移除 failFast 配置",
      exact: true,
    });
    await remove.waitFor();
    await remove.click();
    await p.getByLabel("添加可选参数", { exact: true }).click();
    await p.getByRole("option", { name: "failFast", exact: true }).waitFor();
    await p.keyboard.press("Escape");
    step("Optional field can be removed and added again");
    await p.screenshot({ path: out + "/bindings-1440.png", fullPage: true });
    // Fill the false branch with a native Log task so either loop item has explicit behavior.
    await p
      .locator("aside")
      .first()
      .getByRole("button")
      .filter({ hasText: condition })
      .first()
      .click();
    await p.getByRole("button", { name: "条件不成立", exact: true }).click();
    await choose("日志");
    await p
      .getByLabel("日志内容 *", { exact: true })
      .fill("QA_FALSE_BRANCH {{ item.value }}");
    await p.getByRole("tab", { name: "画布", exact: true }).click();
    await p.locator(".react-flow__node-default").first().waitFor();
    await p.waitForTimeout(700);
    await p.screenshot({
      path: out + "/control-canvas-1440.png",
      fullPage: true,
    });
    await save();
    const r = await c.request.get(
      `${base}/api/v1/flows/workbench/flows/${flow}/source`,
      { headers: { "X-Project-ID": project } },
    );
    assert.equal(r.status(), 200);
    const saved = YAML.parse((await r.json()).source);
    const loopTask = saved.tasks.find((t) => t.id === loop),
      ifTask = loopTask.tasks.find((t) => t.id === condition),
      script = ifTask.then.find((t) => t.id === python);
    assert.equal(script.env.MESSAGE, "{{ inputs['message'] }}");
    assert.equal(script.env.TARGET, "{{ item.value }}");
    assert.ok(!("failFast" in script));
    assert.equal(saved.triggers[0].disabled, true);
    assert.equal(saved.inputs[1].itemType, "STRING");
    step("Real Kestra validation and save preserve control flow and bindings");
    await p.reload();
    await p.locator(".react-flow__node-default").first().waitFor();
    await p.setViewportSize({ width: 1920, height: 1080 });
    await p.waitForTimeout(750);
    await p.screenshot({
      path: out + "/control-canvas-1920.png",
      fullPage: true,
    });
    await p
      .locator("aside")
      .first()
      .getByRole("button")
      .filter({ hasText: python })
      .first()
      .click();
    await p.getByRole("tab", { name: "脚本", exact: true }).click();
    await p.locator(".monaco-editor").first().waitFor();
    assert.equal(await p.getByLabel("环境变量名", { exact: true }).count(), 2);
    step("Reload restores nested tasks and parameter bindings");
    let execution;
    if (process.env.KEEL_RUN_LOCAL_QA === "1") {
      await p.getByRole("button", { name: "运行", exact: true }).click();
      await p
        .getByRole("dialog")
        .getByLabel("message *", { exact: true })
        .fill("QA_BROWSER_PARAMETER");
      const launch = p.waitForResponse(
        (r) =>
          r.request().method() === "POST" &&
          new URL(r.url()).pathname === "/api/v1/flows/workbench/executions",
      );
      await p
        .getByRole("dialog")
        .getByRole("button", { name: "运行此版本", exact: true })
        .click();
      const launched = await launch;
      assert.equal(launched.status(), 202);
      const receipt = await launched.json();
      assert(receipt.execution_id, JSON.stringify(receipt));
      const executionId = receipt.execution_id;
      let state;
      for (let i = 0; i < 90; i++) {
        const response = await c.request.get(
          `${base}/api/v1/flows/workbench/executions/${executionId}`,
          { headers: { "X-Project-ID": project } },
        );
        assert.equal(response.status(), 200);
        const detail = await response.json();
        state = detail.summary.native_state;
        if (["SUCCESS", "FAILED", "KILLED", "WARNING"].includes(state)) break;
        await p.waitForTimeout(1000);
      }
      assert.equal(state, "SUCCESS");
      const children = await (
        await c.request.get(
          `${base}/api/v1/flows/workbench/executions?parent_execution_id=${executionId}&limit=100`,
          { headers: { "X-Project-ID": project } },
        )
      ).json();
      assert.equal(children.items.length, 2);
      const logs = [];
      for (const child of children.items) {
        const data = await (
          await c.request.get(
            `${base}/api/v1/flows/workbench/executions/${child.execution_id}/logs?limit=100`,
            { headers: { "X-Project-ID": project } },
          )
        ).json();
        logs.push(...data.items.map((l) => l.message));
      }
      assert(
        logs.some((message) =>
          message.includes("KEEL_CONTROLS_QA QA_BROWSER_PARAMETER one"),
        ),
        JSON.stringify(logs),
      );
      assert(
        logs.some((message) => message.includes("QA_FALSE_BRANCH two")),
        JSON.stringify(logs),
      );
      execution = {
        executionId,
        state,
        children: children.items.map((v) => ({
          id: v.execution_id,
          state: v.native_state,
          item: v.iteration_value,
        })),
        verifiedMessages: logs.filter((m) =>
          /KEEL_CONTROLS_QA|QA_FALSE_BRANCH/.test(m),
        ),
      };
      step(
        "Real local execution: runtime input reaches Python, Loop selects both If branches",
      );
      await p.screenshot({ path: out + "/execution-1920.png", fullPage: true });
    }
    assert.deepEqual(errors, []);
    assert.deepEqual(apiErrors, []);
    fs.writeFileSync(
      out + "/result.json",
      JSON.stringify(
        {
          project,
          flow,
          steps,
          pageErrors: errors,
          apiErrors,
          executionStarted: !!execution,
          execution,
        },
        null,
        2,
      ) + "\n",
    );
  } catch (e) {
    console.error(e);
    process.exitCode = 1;
  } finally {
    await b.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
