/* global require,console,process */
/* eslint @typescript-eslint/no-require-imports: "off" -- explicit browser acceptance */
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { randomUUID } = require("node:crypto"),
  { chromium } = require("@playwright/test");
const s = JSON.parse(
    fs.readFileSync("/tmp/keel-lifecycle-qa-session.json", "utf8"),
  ),
  base = "http://127.0.0.1:5192",
  out = "docs/qa/flows/execution-lifecycle";
(async () => {
  const browser = await chromium.launch();
  let id;
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
  });
  await ctx.addCookies([
    { name: "keel_session", value: s.token, domain: "127.0.0.1", path: "/" },
  ]);
  const headers = { "X-Project-ID": s.project, "X-CSRF-Token": s.csrf };
  const call = async (method, path, data) => {
    const r = await ctx.request.fetch(base + "/api/v1" + path, {
      method,
      headers: { ...headers, "Idempotency-Key": randomUUID() },
      data,
    });
    assert(r.ok(), `${method} ${path}: ${r.status()}`);
    return r.json();
  };
  try {
    const envs = await call("GET", "/flows/workbench/execution-environments");
    const image = envs.items.find(
      (e) => e.environment_id.startsWith("ubuntu-") && e.available,
    ).image_ref;
    const flow = "qa_browser_live_" + randomUUID().slice(0, 8);
    const source = JSON.stringify({
      id: flow,
      namespace: "keel.p" + s.project.replaceAll("-", ""),
      tasks: [
        {
          id: "script",
          type: "io.kestra.plugin.scripts.shell.Commands",
          containerImage: image,
          taskRunner: {
            type: "io.kestra.plugin.scripts.runner.docker.Docker",
            pullPolicy: "NEVER",
            networkMode: "none",
            cpu: { cpus: 1 },
            memory: { memory: "512MB" },
          },
          commands: [
            "echo KEEL_BROWSER_LIVE_FIRST; sleep 8; echo KEEL_BROWSER_LIVE_SECOND; sleep 60",
          ],
        },
      ],
    });
    const saved = await call("POST", "/flows/workbench/flows", { source });
    const receipt = await call("POST", "/flows/workbench/executions", {
      flow_id: flow,
      flow_revision: saved.revision,
      inputs: {},
    });
    id = receipt.execution_id;
    const page = await ctx.newPage();
    page.setDefaultTimeout(30000);
    let follows = 0;
    page.on("request", (r) => {
      if (r.url().includes("/logs/follow")) follows++;
    });
    await page.goto(`${base}/projects/${s.project}/flows/runs/${id}`);
    await page.getByText("KEEL_BROWSER_LIVE_FIRST", { exact: true }).waitFor();
    await page.getByText("KEEL_BROWSER_LIVE_SECOND", { exact: true }).waitFor();
    assert(follows >= 1);
    await page.screenshot({
      path: out + "/logs-live-1440.png",
      fullPage: true,
    });
    await page.getByRole("button", { name: "终止", exact: true }).click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "终止", exact: true })
      .click();
    await page.getByRole("dialog").waitFor({ state: "hidden" });
    await page.getByText("已终止", { exact: true }).first().waitFor();
    await page.getByRole("tab", { name: "执行过程", exact: true }).click();
    await page.getByText("执行状态变化", { exact: true }).waitFor();
    await page.screenshot({
      path: out + "/terminated-lifecycle-1440.png",
      fullPage: true,
    });
    fs.writeFileSync(
      out + "/live-browser-result.json",
      JSON.stringify(
        {
          passed: true,
          execution_id: id,
          follows,
          checks: [
            "real live SSE through preview proxy",
            "two outputs eight seconds apart without reload",
            "terminate from UI",
            "actual terminal histories",
          ],
        },
        null,
        2,
      ),
    );
    console.log("live browser passed");
  } finally {
    if (id) {
      try {
        const d = await call("GET", "/flows/workbench/executions/" + id);
        if (["CREATED", "RUNNING", "PAUSED"].includes(d.summary.native_state))
          await call("POST", "/flows/workbench/executions/" + id + "/actions", {
            action: "kill",
          });
      } catch {
        /* best effort only for this test-owned run */
      }
    }
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
