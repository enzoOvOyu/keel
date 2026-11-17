/* global require,console,process */
/* eslint @typescript-eslint/no-require-imports: "off" -- opt-in real batch browser verification */
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { randomUUID } = require("node:crypto"),
  { chromium } = require("@playwright/test");
const s = JSON.parse(fs.readFileSync("/tmp/keel-batch-session.json", "utf8")),
  base = "http://127.0.0.1:5194",
  out = "docs/qa/flows/batch-log";
(async () => {
  const b = await chromium.launch();
  try {
    const ctx = await b.newContext({ viewport: { width: 1440, height: 1000 } });
    await ctx.addCookies([
      { name: "keel_session", value: s.token, domain: "127.0.0.1", path: "/" },
    ]);
    const p = await ctx.newPage();
    p.setDefaultTimeout(30000);
    const errors = [];
    p.on("pageerror", (e) => errors.push(e.message));
    await p.goto(
      base +
        "/projects/6273789a-1f92-48db-9b45-10402741c46a/flows/runs/5kXL4XCS3e9XXlI9FeOYCs",
    );
    await p.getByTestId("batch-execution-log").waitFor();
    await p
      .getByText(
        "IDENTITY_CONFLICT: collected serial differs from the approved original CI",
        { exact: true },
      )
      .waitFor();
    assert(
      (await p.getByTestId("batch-completion").innerText()).includes("1/1"),
    );
    await p
      .getByRole("button", { name: "keel-fabric-switch-01", exact: true })
      .click();
    await p.getByText("configure", { exact: true }).first().waitFor();
    await p
      .getByText("该任务未记录文本输出；执行时间、状态及返回结果见上方。", {
        exact: true,
      })
      .waitFor();
    await p.screenshot({
      path: out + "/historical-failure-1440.png",
      fullPage: true,
    });
    await p.setViewportSize({ width: 1920, height: 1080 });
    await p.screenshot({
      path: out + "/historical-failure-1920.png",
      fullPage: true,
    });
    const report = JSON.parse(
      fs.readFileSync(out + "/api-result.json", "utf8"),
    );
    await p.setViewportSize({ width: 1440, height: 1000 });
    await p.goto(
      base + "/projects/" + s.project + "/flows/runs/" + report.execution_id,
    );
    await p.getByRole("button", { name: "qa-node-b", exact: true }).waitFor();
    await p.getByRole("button", { name: "qa-node-b", exact: true }).click();
    await p.getByText("EXPECTED_FAILURE", { exact: true }).waitFor();
    await p.getByRole("button", { name: "return.txt", exact: true }).click();
    await p.getByText("FILE_RETURN_qa-node-b", { exact: true }).waitFor();
    await p.screenshot({
      path: out + "/batch-command-output-1440.png",
      fullPage: true,
    });
    // Launch only the same test-owned, offline Docker flow. Observe progress without reload.
    const headers = {
      "X-Project-ID": s.project,
      "X-CSRF-Token": s.csrf,
      "Idempotency-Key": randomUUID(),
    };
    const r = await ctx.request.post(
      base + "/api/v1/flows/workbench/executions",
      {
        headers,
        data: {
          flow_id: report.flow_id,
          flow_revision: 1,
          inputs: {
            targets: ["a", "b", "c"].map((x) => ({
              target_id: "qa-node-" + x,
              host: "qa-node-" + x,
            })),
          },
        },
      },
    );
    assert.equal(r.status(), 202);
    const receipt = await r.json();
    assert.equal(receipt.dispatch_state, "dispatched");
    await p.goto(
      base + "/projects/" + s.project + "/flows/runs/" + receipt.execution_id,
    );
    await p.getByRole("button", { name: "qa-node-a", exact: true }).waitFor();
    await p.getByRole("button", { name: "qa-node-a", exact: true }).click();
    await p.getByText("START_qa-node-a", { exact: true }).waitFor();
    await p.screenshot({
      path: out + "/batch-running-1440.png",
      fullPage: true,
    });
    await p
      .getByTestId("batch-completion")
      .filter({ hasText: "3/3" })
      .waitFor({ timeout: 60000 });
    assert(
      (await p.getByTestId("batch-counts").innerText()).includes("失败 1"),
    );
    await p.screenshot({
      path: out + "/batch-finished-1440.png",
      fullPage: true,
    });
    await p.setViewportSize({ width: 1280, height: 800 });
    await p.screenshot({
      path: out + "/batch-finished-1280.png",
      fullPage: true,
    });
    assert.deepEqual(errors, []);
    fs.writeFileSync(
      out + "/browser-result.json",
      JSON.stringify(
        {
          passed: true,
          errors,
          live_execution_id: receipt.execution_id,
          checks: [
            "historical engine success versus device failure",
            "empty stdout does not hide lifecycle",
            "batch total and completion",
            "per-device failure output",
            "output file content",
            "live batch progress reaches terminal without reload",
            "1440/1920/1280",
          ],
        },
        null,
        2,
      ),
    );
    console.log("Batch browser passed");
  } finally {
    await b.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
