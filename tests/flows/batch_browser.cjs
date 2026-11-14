/* global require, process, console, URL, URLSearchParams, fetch */
/* eslint @typescript-eslint/no-require-imports: "off" -- standalone Node acceptance script */
const fs = require("fs"),
  assert = require("node:assert/strict");
const { chromium } = require("@playwright/test");
(async () => {
  const s = {
      token: process.env.KEEL_SESSION_TOKEN,
      project: process.env.KEEL_PROJECT_ID,
    },
    p = JSON.parse(fs.readFileSync("docs/qa/flows/stage3/batch.json"));
  const base = "http://127.0.0.1:8082/api/v1",
    h = { Cookie: "keel_session=" + s.token, "X-Project-ID": s.project };
  const query = new URLSearchParams({
    parent_execution_id: p.execution_id,
    limit: 1,
  });
  const one = await (
    await fetch(base + "/flows/workbench/executions?" + query, { headers: h })
  ).json();
  assert(one.has_more);
  query.set("cursor", one.next_cursor);
  const two = await (
    await fetch(base + "/flows/workbench/executions?" + query, { headers: h })
  ).json();
  assert.equal(two.items.length, 1);
  assert.notEqual(one.items[0].execution_id, two.items[0].execution_id);
  assert(!two.has_more);
  p.cursor_verified = true;
  fs.writeFileSync(
    "docs/qa/flows/stage3/batch.json",
    JSON.stringify(p, null, 2) + "\n",
  );
  const b = await chromium.launch({ headless: true });
  try {
    const c = await b.newContext({ viewport: { width: 1920, height: 1080 } });
    await c.addCookies([
      { name: "keel_session", value: s.token, domain: "127.0.0.1", path: "/" },
    ]);
    const page = await c.newPage(),
      errors = [],
      failures = [];
    page.on("pageerror", (e) => errors.push(e.message));
    page.on("response", (r) => {
      if (r.status() >= 400)
        failures.push({ status: r.status(), path: new URL(r.url()).pathname });
    });
    const root = "http://127.0.0.1:5174/projects/" + s.project;
    await page.goto(root + "/flows/runs/" + p.execution_id);
    await page
      .getByRole("link", { name: "keel-flows-ssh-test-target-2", exact: true })
      .waitFor({ timeout: 30000 });
    await page.locator(".react-flow__node").first().waitFor();
    await page.getByRole("button", { name: /^targets/ }).first().waitFor();
    await page.screenshot({
      path: "docs/qa/flows/stage3/batch-parent-1920.png",
      fullPage: true,
    });
    await page
      .getByRole("link", { name: "keel-flows-ssh-test-target-2", exact: true })
      .click();
    await page.getByRole("tab", { name: /设备结果|Target results/ }).click();
    await page
      .getByText("keel-flows-ssh-test-target-2", { exact: true })
      .waitFor();
    await page.screenshot({
      path: "docs/qa/flows/stage3/batch-child-1920.png",
      fullPage: true,
    });
    const sourceTab = page.getByRole("tab", { name: /^源文$|^Source$/ });
    await sourceTab.click();
    await page.locator(".monaco-editor .view-line").first().waitFor();
    assert.deepEqual(errors, []);
    assert.deepEqual(failures, []);
    const report = {
      parent_execution_id: p.execution_id,
      child_execution_id: p.results.find((x) => x.value.endsWith("-2"))
        .execution_id,
      parent_child_navigation: true,
      child_result_visible: true,
      fixed_source_visible: true,
      parent_pagination: true,
      errors,
      failures,
    };
    fs.writeFileSync(
      "docs/qa/flows/stage3/batch-browser.json",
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
