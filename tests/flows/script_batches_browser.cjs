/* global require, console, process, Buffer, document, innerWidth */
/* eslint @typescript-eslint/no-require-imports: "off" -- opt-in real application browser acceptance */
const fs = require("node:fs"),
  assert = require("node:assert/strict"),
  { chromium } = require("@playwright/test");
const session = JSON.parse(
  fs.readFileSync(
    process.env.KEEL_SCRIPT_SESSION_FILE || "/tmp/keel-scripts-session.json",
    "utf8",
  ),
);
const base = process.env.KEEL_WEB_URL || "http://127.0.0.1:5196",
  out = "docs/qa/flows/script-batches";
(async () => {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext({
      viewport: { width: 1440, height: 1000 },
    });
    await context.addCookies([
      {
        name: "keel_session",
        value: session.token,
        domain: "127.0.0.1",
        path: "/",
      },
    ]);
    const p = await context.newPage(),
      errors = [];
    p.setDefaultTimeout(30000);
    p.on("pageerror", (e) => errors.push(e.message));
    const batchName =
      "Browser SSH script batch " + new Date().toISOString().slice(11, 19);
    const url = base + "/projects/" + session.project + "/flows/jobs";
    await p.goto(url);
    await p.getByRole("button", { name: "新建执行", exact: true }).click();
    const dialog = p.getByRole("dialog");
    await dialog
      .getByText("Local SSH anchor · strict host keys", { exact: true })
      .first()
      .waitFor();
    await dialog.getByLabel("批次名称", { exact: true }).fill(batchName);
    await dialog
      .getByPlaceholder("SSH username", { exact: true })
      .fill("keeltest");
    await dialog.locator("input[type=file]").setInputFiles({
      name: "acceptance.sh",
      mimeType: "text/plain",
      buffer: Buffer.from(
        'printf "BROWSER_SSH_OK %s %s\\n" "$MESSAGE" "$1"\necho BROWSER_STDERR >&2\nsleep 5\n',
      ),
    });
    await dialog.locator(".monaco-editor").waitFor();
    await dialog.getByRole("checkbox").first().check();
    const host = dialog.getByRole("textbox", { name: /IP \/ 主机名/ }).first();
    await host.fill("keel-v2-dev-script-target-1");
    await dialog.locator("summary").click();
    await dialog.getByRole("button", { name: "添加参数", exact: true }).click();
    await dialog.getByRole("button", { name: "添加参数", exact: true }).click();
    await dialog
      .getByRole("button", { name: "删除参数 2", exact: true })
      .click();
    assert.equal(
      await dialog.getByRole("button", { name: /删除参数/ }).count(),
      1,
    );
    await dialog.getByLabel("变量名 1", { exact: true }).fill("MESSAGE");
    await dialog
      .getByLabel("变量值 1", { exact: true })
      .fill("browser parameter");
    await dialog
      .getByLabel("位置参数（每行一个）", { exact: true })
      .fill("browser argument");
    await dialog.screenshot({ path: out + "/create-script-1440.png" });
    const response = p.waitForResponse(
      (r) =>
        r.url().endsWith("/flows/script-batches") &&
        r.request().method() === "POST",
    );
    await dialog
      .getByRole("button", { name: "向所选节点执行", exact: true })
      .click();
    const r = await response;
    assert.equal(r.status(), 202, await r.text());
    const receipt = await r.json();
    await p.waitForURL("**/flows/jobs/" + receipt.batch_id);
    await p
      .getByTestId("batch-completion")
      .filter({ hasText: "1/1" })
      .waitFor({ timeout: 90000 });
    await p
      .getByRole("button", { name: "keel-v2-dev-script-target-1", exact: true })
      .click();
    await p
      .getByText("BROWSER_SSH_OK browser parameter browser argument", {
        exact: false,
      })
      .first()
      .waitFor();
    await p.getByText("BROWSER_STDERR", { exact: false }).first().waitFor();
    await p.screenshot({
      path: out + "/script-output-1440.png",
      fullPage: true,
    });
    assert(!(await p.locator("main").last().innerText()).includes("lc."));
    await p.reload();
    await p
      .getByText("BROWSER_SSH_OK browser parameter browser argument", {
        exact: false,
      })
      .first()
      .waitFor();
    for (const [width, height] of [
      [1920, 1080],
      [1280, 800],
    ]) {
      await p.setViewportSize({ width, height });
      await p.screenshot({
        path: out + "/script-output-" + width + ".png",
        fullPage: true,
      });
      assert(
        await p.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      );
    }
    await p.goto(url);
    await p.getByText(batchName, { exact: true }).waitFor();
    await p
      .getByRole("textbox", { name: "搜索批次名称", exact: true })
      .fill("Browser SSH");
    await p.getByRole("button", { name: "搜索", exact: true }).click();
    await p.getByText(batchName, { exact: true }).waitFor();
    await p.getByRole("cell", { name: "1/1", exact: true }).first().waitFor();
    await p.setViewportSize({ width: 1440, height: 1000 });
    await p.screenshot({ path: out + "/history-1440.png", fullPage: true });
    await p.getByText("English", { exact: true }).click();
    await p
      .getByRole("button", { name: "New execution", exact: true })
      .waitFor();
    assert.deepEqual(errors, []);
    fs.writeFileSync(
      out + "/browser-result.json",
      JSON.stringify(
        {
          batch_id: receipt.batch_id,
          execution_id: receipt.execution_id,
          local_script_import: true,
          removable_parameters: true,
          real_form_submit: true,
          ssh_output: true,
          deep_link_refresh: true,
          history_search: true,
          viewports: [1440, 1920, 1280],
          bilingual: true,
          page_errors: errors,
        },
        null,
        2,
      ) + "\n",
    );
    console.log("Direct script browser acceptance passed", receipt.batch_id);
  } finally {
    await browser.close();
  }
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
