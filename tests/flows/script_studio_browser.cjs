/* global require, process, console, URL, document */
/* eslint @typescript-eslint/no-require-imports: "off" -- opt-in real browser acceptance */
// Creates one clearly named QA Flow, validates and saves it; never launches an execution.
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { chromium } = require("@playwright/test"),
  YAML = require("yaml");
const s = {
  token: process.env.KEEL_SESSION_TOKEN,
  project: process.env.KEEL_PROJECT_ID,
};
assert(s.token && s.project, "Supply an authorized Flows QA project session");
const base = process.env.KEEL_WEB_URL || "http://127.0.0.1:5185",
  out = "docs/qa/flows/script-studio";
fs.mkdirSync(out, { recursive: true });
(async () => {
  const b = await chromium.launch();
  const errors = [],
    apiErrors = [],
    steps = [];
  let flow;
  const c = await b.newContext({ viewport: { width: 1440, height: 900 } });
  await c.addCookies([
    { name: "keel_session", value: s.token, domain: "127.0.0.1", path: "/" },
  ]);
  const p = await c.newPage();
  p.setDefaultTimeout(30000);
  p.on("pageerror", (e) => errors.push(e.message));
  p.on("response", (r) => {
    if (r.status() >= 400 && r.url().includes("/api/"))
      apiErrors.push({ status: r.status(), path: new URL(r.url()).pathname });
  });
  function step(v) {
    steps.push(v);
    console.log(v);
  }
  async function source() {
    const r = await c.request.get(
      `${base}/api/v1/flows/workbench/flows/${flow}/source`,
      { headers: { "X-Project-ID": s.project } },
    );
    assert.equal(r.status(), 200);
    return r.json();
  }
  async function canvas() {
    await p.getByRole("tab", { name: "画布", exact: true }).click();
    await p.locator(".react-flow__node").first().waitFor();
  }
  try {
    await p.goto(`${base}/projects/${s.project}/flows/studio/new`);
    await p.getByRole("button", { name: "新增任务", exact: true }).waitFor();
    step("New Studio loaded");
    const id = "qa_script_canvas_" + Date.now();
    await p.getByLabel("流程 ID", { exact: true }).fill(id);
    await p.getByRole("button", { name: "新增任务", exact: true }).click();
    await p
      .getByRole("dialog")
      .getByRole("button", { name: /Python/ })
      .click();
    await p.getByLabel("任务", { exact: true }).waitFor();
    const python = await p.getByLabel("任务", { exact: true }).inputValue();
    assert.notEqual(python, "script");
    step("Python added and selected: " + python);
    await p.locator(".monaco-editor textarea").first().waitFor();
    await p.locator(".monaco-editor").first().click();
    await p.keyboard.press("Control+a");
    await p.keyboard.insertText('print("KEEL_SCRIPT_STUDIO_QA")\n');
    step("Python code edited");
    await canvas();
    await p
      .getByRole("button", { name: "启用脚本依赖编排", exact: true })
      .click();
    await p
      .locator(".react-flow__node")
      .filter({ hasText: python })
      .first()
      .waitFor();
    step("Root script sequence converted to Kestra Dag");
    // Existing sequential order is preserved as a real dependency; select and remove the edge.
    await p.waitForTimeout(500);
    const attrs = await p.locator(".react-flow__edge").evaluateAll((es) =>
      es.map((e) => ({
        id: e.getAttribute("data-id"),
        text: e.getAttribute("aria-label"),
      })),
    );
    console.log("Edges", JSON.stringify(attrs));
    // Find the dependency via its actual endpoint IDs in the rendered edge aria label.
    let depId;
    for (const item of attrs) {
      const label = item.text || "";
      if (
        label.includes(".script") &&
        label.includes("." + python) &&
        !label.includes(".root-") &&
        !label.includes(".end-")
      ) {
        depId = item.id;
        break;
      }
    }
    assert(depId, "Exact script dependency is rendered");
    await p
      .locator(`.react-flow__edge[data-id="${depId}"]`)
      .click({ force: true });
    await p.getByRole("button", { name: /移除依赖/ }).click();
    step("Canvas dependency removed");
    await p
      .locator(".react-flow__node")
      .filter({ hasText: python })
      .first()
      .waitFor();
    await p.waitForTimeout(500);
    const shellNode = p.locator(
      '.react-flow__node-default[data-id="root.script_graph.script"]',
    );
    const pythonNode = p
      .locator(".react-flow__node-default")
      .filter({ hasText: python })
      .first();
    const start = await shellNode
        .locator(".react-flow__handle.source")
        .boundingBox(),
      end = await pythonNode
        .locator(".react-flow__handle.target")
        .boundingBox();
    assert(start && end, "Script handles exist");
    await p.mouse.move(start.x + start.width / 2, start.y + start.height / 2);
    await p.mouse.down();
    await p.mouse.move(end.x + end.width / 2, end.y + end.height / 2, {
      steps: 20,
    });
    await p.mouse.up();
    step("Canvas script dependency connected");
    await p.getByRole("button", { name: "校验", exact: true }).click();
    await p.getByText("校验通过", { exact: true }).first().waitFor();
    step("Real Kestra validation passed");
    await p.waitForFunction(
      () => document.querySelectorAll(".react-flow__node-default").length === 2,
    );
    await p.waitForTimeout(250);
    await p.screenshot({ path: out + "/canvas-1440.png", fullPage: true });
    await p.getByRole("button", { name: "审阅并保存", exact: true }).click();
    const saving = p.waitForResponse(
      (r) =>
        r.request().method() === "POST" &&
        new URL(r.url()).pathname === "/api/v1/flows/workbench/flows",
    );
    await p
      .getByRole("dialog")
      .getByRole("button", { name: "保存新版本", exact: true })
      .click();
    const r = await saving,
      doc = await r.json();
    assert.equal(r.status(), 201, JSON.stringify(doc));
    flow = doc.flow_id;
    await p.waitForURL((u) => u.pathname.endsWith("/flows/studio/" + flow));
    const saved = YAML.parse((await source()).source);
    assert.equal(saved.tasks[0].type, "io.kestra.plugin.core.flow.Dag");
    const tasks = saved.tasks[0].tasks;
    assert.equal(tasks[1].task.script, 'print("KEEL_SCRIPT_STUDIO_QA")\n');
    assert.deepEqual(tasks[1].dependsOn, ["script"]);
    step("Saved real Flow with code and dependency");
    await p.reload();
    await p.getByRole("tab", { name: "画布", exact: true }).click();
    await p
      .locator(".react-flow__node")
      .filter({ hasText: python })
      .first()
      .click();
    await p.getByRole("tab", { name: "脚本", exact: true }).click();
    await p.locator(".monaco-editor").first().waitFor();
    await p.screenshot({ path: out + "/script-1440.png", fullPage: true });
    step("Reload and canvas/script selection synchronized");
    await p.setViewportSize({ width: 1920, height: 1080 });
    await canvas();
    await p.screenshot({ path: out + "/canvas-1920.png", fullPage: true });
    assert.equal(errors.length, 0, errors.join());
    assert.equal(apiErrors.length, 0, JSON.stringify(apiErrors));
    fs.writeFileSync(
      out + "/result.json",
      JSON.stringify(
        {
          project_id: s.project,
          flow_id: flow,
          steps,
          page_errors: errors,
          api_errors: apiErrors,
          device_execution: false,
        },
        null,
        2,
      ),
    );
  } catch (e) {
    await p.screenshot({ path: out + "/failure.png", fullPage: true });
    console.error("BODY", (await p.locator("body").innerText()).slice(-4000));
    throw e;
  } finally {
    await b.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
