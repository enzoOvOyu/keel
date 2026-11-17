/* global require,process,console,URL,URLSearchParams */
/* eslint @typescript-eslint/no-require-imports: "off" -- opt-in real browser acceptance */
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { chromium } = require("@playwright/test");
const base = process.env.KEEL_WEB_URL || "http://127.0.0.1:5190",
  token = process.env.KEEL_SESSION_TOKEN,
  project = process.env.KEEL_PROJECT_ID;
const out = process.env.KEEL_EVIDENCE_DIR || "docs/qa/flows/execution-center";
fs.mkdirSync(out, { recursive: true });
assert(token && project);
(async () => {
  const browser = await chromium.launch(),
    errors = [],
    apiErrors = [],
    requests = [];
  let page;
  try {
    const ctx = await browser.newContext({
      viewport: { width: 1440, height: 900 },
    });
    await ctx.addCookies([
      {
        name: "keel_session",
        value: token,
        domain: new URL(base).hostname,
        path: "/",
      },
    ]);
    page = await ctx.newPage();
    page.setDefaultTimeout(30000);
    page.on("pageerror", (e) => errors.push(e.message));
    page.on("request", (r) => {
      if (r.url().includes("/api/v1/"))
        requests.push(new URL(r.url()).pathname);
    });
    page.on("response", (r) => {
      if (r.status() >= 400 && r.url().includes("/api/"))
        apiErrors.push({ path: new URL(r.url()).pathname, status: r.status() });
    });
    const headers = { "X-Project-ID": project };
    const history = await (
      await ctx.request.get(
        base + "/api/v1/flows/workbench/executions?limit=40",
        { headers },
      )
    ).json();
    const candidate = history.items.find(
      (r) => r.dispatch?.target_count >= 2 && r.origin === "auto_job",
    );
    assert(candidate, "Use a real project with submitted business jobs");
    await page.goto(`${base}/projects/${project}/flows/runs`);
    await page.getByText("提交时间", { exact: true }).first().waitFor();
    await page.getByText("引擎开始时间", { exact: true }).first().waitFor();
    await page
      .getByRole("link")
      .filter({ hasText: candidate.execution_id })
      .first()
      .waitFor();
    assert(
      !requests.some((p) => p.endsWith("/graph")),
      "List must not load graphs",
    );
    await page.screenshot({ path: out + "/history-1440.png", fullPage: true });
    const before = new Date(new Date(candidate.started_at).getTime() + 60000),
      after = new Date(new Date(candidate.started_at).getTime() - 60000);
    const filtered = await (
      await ctx.request.get(
        base +
          "/api/v1/flows/workbench/executions?" +
          new URLSearchParams({
            flow_id: candidate.flow_id,
            started_after: after.toISOString(),
            started_before: before.toISOString(),
            limit: "40",
          }),
        { headers },
      )
    ).json();
    assert(
      filtered.items.some((r) => r.execution_id === candidate.execution_id),
    );
    assert(
      filtered.items.every(
        (r) =>
          new Date(r.started_at) >= after && new Date(r.started_at) <= before,
      ),
    );
    const dateInputs = page.locator('input[type="datetime-local"]');
    await dateInputs.first().fill("2026-11-18T00:00");
    await dateInputs.nth(1).fill("2026-11-17T00:00");
    await page.getByRole("button", { name: "搜索", exact: true }).click();
    await page
      .getByRole("alert")
      .filter({ hasText: "结束时间不能早于开始时间" })
      .waitFor();
    await page.getByRole("button", { name: "清除筛选", exact: true }).click();
    await page.goto(
      `${base}/projects/${project}/flows/runs/${candidate.execution_id}`,
    );
    await page.getByRole("tab", { name: "范围与时间", exact: true }).waitFor();
    await page.locator('a[href*="/cmdb/assets/"]').first().waitFor();
    assert(
      !requests.some((p) => p.endsWith("/graph")),
      "Default detail must not fetch the graph",
    );
    const original = await (
      await ctx.request.get(
        base + "/api/v1/auto-jobs/executions/" + candidate.keel_execution_id,
        { headers },
      )
    ).json();
    for (const id of [...new Set(original.request.target_assets)].slice(0, 10))
      await page.locator('a[href$="/cmdb/assets/' + id + '"]').waitFor();
    await page.screenshot({ path: out + "/scope-1440.png", fullPage: true });
    await page.reload();
    await page.getByRole("tab", { name: "范围与时间", exact: true }).waitFor();
    await page
      .locator(
        'a[href$="/cmdb/assets/' + original.request.target_assets[0] + '"]',
      )
      .waitFor();
    await page.getByRole("tab", { name: "任务与时间线", exact: true }).click();
    await page
      .locator('[role="tab"][data-state="active"]')
      .filter({ hasText: "任务与时间线" })
      .waitFor();
    await page.screenshot({
      path: out + "/task-timeline-1440.png",
      fullPage: true,
    });
    await page.getByRole("tab", { name: "范围与时间", exact: true }).click();
    await page
      .locator('[role="tab"][data-state="active"]')
      .filter({ hasText: "范围与时间" })
      .waitFor();
    await page
      .locator(
        'a[href$="/cmdb/assets/' + original.request.target_assets[0] + '"]',
      )
      .waitFor();
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.screenshot({ path: out + "/scope-1920.png", fullPage: true });
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.screenshot({ path: out + "/scope-1280.png", fullPage: true });
    await page.getByText("English", { exact: true }).click();
    await page
      .getByRole("tab", { name: "Scope & time", exact: true })
      .waitFor();
    await page.screenshot({ path: out + "/scope-en-1280.png", fullPage: true });
    // Read a real local trial; collector SUCCESS must not hide a script's exit code.
    const qa = process.env.KEEL_TRIAL_PROJECT_ID;
    if (qa) {
      const trials = await (
        await ctx.request.get(
          base + "/api/v1/flows/workbench/executions?limit=40",
          { headers: { "X-Project-ID": qa } },
        )
      ).json();
      const trial = trials.items.find(
        (r) => r.dispatch?.scope_kind === "local_container",
      );
      assert(trial);
      await page.goto(
        `${base}/projects/${qa}/flows/runs/${trial.execution_id}`,
      );
      await page
        .getByText("Local container · no device dispatch", { exact: true })
        .waitFor();
      await page
        .getByRole("status")
        .filter({ hasText: "Script exit code" })
        .waitFor();
      await page.screenshot({
        path: out + "/local-trial-1280.png",
        fullPage: true,
      });
    }
    assert.deepEqual(errors, []);
    assert.deepEqual(apiErrors, []);
    fs.writeFileSync(
      out + "/browser-result.json",
      JSON.stringify(
        {
          project,
          execution_id: candidate.execution_id,
          keel_execution_id: candidate.keel_execution_id,
          target_count: new Set(original.request.target_assets).size,
          pageErrors: errors,
          apiErrors,
          graphLoadedByDefault: false,
          realSubmissionScope: true,
          timeFilterVerified: true,
          deepLinkRefresh: true,
          viewports: [1440, 1920, 1280],
          deviceCommands: false,
        },
        null,
        2,
      ) + "\n",
    );
    console.log("Execution center browser acceptance passed");
  } catch (e) {
    if (page) {
      await page.screenshot({ path: out + "/failure.png", fullPage: true });
      fs.writeFileSync(
        out + "/failure.json",
        JSON.stringify(
          {
            error: String(e),
            errors,
            apiErrors,
            text: await page.locator("body").innerText(),
          },
          null,
          2,
        ),
      );
    }
    throw e;
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exitCode = 1;
});
