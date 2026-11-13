import { test, expect } from "@playwright/test";
import fs from "node:fs";

test("recognition presents engineering fields and keeps one scoped adoption flow", async ({
  page,
  context,
}) => {
  test.setTimeout(60000);
  test.skip(
    !process.env.KICKOFF_READONLY_UI_FIXTURE,
    "existing project and temporary read-only browser session required",
  );
  const fixture = JSON.parse(
    fs.readFileSync(process.env.KICKOFF_READONLY_UI_FIXTURE!, "utf8"),
  );
  const root = `/projects/${fixture.project}/kickoff`;
  await context.addCookies([
    {
      name: "keel_session",
      value: fixture.token,
      url: "http://localhost:5174",
    },
  ]);
  const errors: string[] = [],
    writes: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  page.on("request", (request) => {
    if (request.url().includes("/api/v1/") && request.method() !== "GET")
      writes.push(request.method());
  });
  await page.goto(`${root}/results/${fixture.import_id}?view=records`);
  await expect(
    page.getByRole("columnheader", { name: "待入库信息", exact: true }),
  ).toBeVisible();
  await expect(page.getByLabel("采用操作", { exact: true })).toHaveCount(1);
  await expect(
    page.getByRole("columnheader", { name: "风险", exact: true }),
  ).toHaveCount(0);
  const row = page.getByRole("row").nth(1);
  await expect(row).toBeVisible();
  await row.getByRole("checkbox").check();
  await expect(
    page.getByRole("button", { name: "确认所选 1 条候选并匹配", exact: true }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "识别概览", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "确认候选并匹配", exact: true }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "工程数据", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "确认所选 1 条候选并匹配", exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "所选操作", exact: true }).click();
  await page
    .getByRole("menuitem", { name: "忽略本次候选", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(1);
  await page.getByRole("button", { name: "返回", exact: true }).click();
  await page.getByRole("button", { name: "取消选择", exact: true }).click();
  await page.getByRole("combobox", { name: "处理状态", exact: true }).click();
  await page.getByRole("option", { name: "已忽略", exact: true }).click();
  await expect(page).toHaveURL(/status=rejected/);
  await page.reload();
  await expect(
    page.getByRole("combobox", { name: "处理状态", exact: true }),
  ).toContainText("已忽略");
  await page.getByRole("button", { name: "清除筛选", exact: true }).click();
  await expect(page).not.toHaveURL(/status=/);
  await expect(page.getByRole("row").nth(1)).toBeVisible();
  await page
    .getByRole("row")
    .nth(1)
    .getByRole("button", { name: "查看详情", exact: true })
    .click();
  await expect(page.getByRole("dialog")).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("button", { name: "批量匹配型号", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await page.getByRole("tab", { name: "来源与修正", exact: true }).click();
  await expect(page.getByLabel("采用操作", { exact: true })).toHaveCount(0);
  await expect(page.getByText("项目资料", { exact: true })).toBeVisible();
  await page.getByRole("tab", { name: "识别概览", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "浏览工程数据", exact: true }),
  ).toBeVisible();
  for (const [width, height] of [
    [1440, 900],
    [1920, 1080],
  ]) {
    await page.setViewportSize({ width, height });
    for (const [tab, name] of [
      ["识别概览", "overview"],
      ["工程数据", "records"],
    ]) {
      await page.getByRole("tab", { name: tab, exact: true }).click();
      await expect(
        page.getByRole("tab", { name: tab, exact: true }),
      ).toHaveAttribute("data-state", "active");
      if (name === "records")
        await expect(
          page.getByRole("columnheader", { name: "待入库信息", exact: true }),
        ).toBeVisible();
      else
        await expect(
          page.getByRole("button", { name: "浏览工程数据", exact: true }),
        ).toBeVisible();
      await page.screenshot({
        animations: "disabled",
        path: `${fixture.screenshots}/${name}-${width}.png`,
      });
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBe(true);
    }
  }
  await page
    .getByRole("navigation", { name: "开局导航", exact: true })
    .getByRole("link", { name: "任务记录", exact: true })
    .click();
  await expect(page).toHaveURL(new RegExp(`${root}/tasks`));
  expect(errors).toEqual([]);
  expect(writes).toEqual([]);
});

test("one selected candidate is matched, explicitly frozen and explicitly committed through the shared flow", async ({
  page,
  context,
}) => {
  test.skip(
    !process.env.KICKOFF_P4_UI_FIXTURE || !process.env.KICKOFF_REVIEW_API_URL,
    "isolated PostgreSQL-backed API required",
  );
  test.setTimeout(60000);
  const file = process.env.KICKOFF_P4_UI_FIXTURE!;
  const f = JSON.parse(fs.readFileSync(file, "utf8"));
  const apiBase = process.env.KICKOFF_REVIEW_API_URL!;
  const base = process.env.UI_BASE_URL || "http://localhost:5174";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await context.route("**/api/v1/**", async (route) => {
    const u = new URL(route.request().url());
    const response = await route.fetch({
      url: apiBase + u.pathname + u.search,
      headers: {
        ...route.request().headers(),
        host: "keel.test",
        origin: "http://keel.test",
      },
    });
    await route.fulfill({ response });
  });
  const root = `${base}/projects/${f.project}/kickoff/results/${f.import_id}`;
  await page.goto(root + "?view=records");
  await page.getByRole("row").nth(1).getByRole("checkbox").check();
  await page
    .getByRole("button", { name: "确认所选 1 条候选并匹配", exact: true })
    .click();
  await page.getByRole("button", { name: "确认采用", exact: true }).waitFor();
  await page.getByRole("button", { name: "取消本次选择", exact: true }).click();
  await page
    .getByRole("button", { name: "确认所选 1 条候选并匹配", exact: true })
    .click();
  await page.getByRole("button", { name: "确认采用", exact: true }).click();
  await page.getByRole("button", { name: "入库 CMDB", exact: true }).waitFor();
  const headers = {
    Host: "keel.test",
    "X-Project-ID": f.project,
    Cookie: `keel_session=${f.token}`,
  };
  const taskResponse = await context.request.get(
    `${apiBase}/api/v1/kickoff/imports/${f.import_id}/review-tasks`,
    { headers },
  );
  expect(taskResponse.status()).toBe(200);
  const batch = (await taskResponse.json()).items[0];
  expect(batch.state).toBe("frozen");
  expect(batch.total).toBe(1);
  expect(batch.committed).toBe(0);
  // 切换页面后仍使用同一持久冻结批次，只有显式入库才写CMDB。
  await page.getByRole("tab", { name: "识别概览", exact: true }).click();
  await page.getByRole("button", { name: "入库 CMDB", exact: true }).click();
  await expect(
    page.getByText("上次操作：已确认 1 · 已入库 1 · 保留待处理 0", {
      exact: true,
    }),
  ).toBeVisible({ timeout: 20000 });
  await page.getByRole("tab", { name: "工程数据", exact: true }).click();
  await expect(
    page.getByRole("link", { name: "查看资产", exact: true }),
  ).toBeVisible();
  const candidates = await context.request.get(
    `${apiBase}/api/v1/kickoff/imports/${f.import_id}/candidates`,
    { headers },
  );
  const record = (await candidates.json()).items[0];
  expect(record.committed_at).toBeTruthy();
  expect(record.result_ci_id).toBeTruthy();
  await expect(
    page.getByText(`CI · ${record.result_ci_id}`, { exact: true }),
  ).toBeVisible();
  expect(errors).toEqual([]);
  await context.unrouteAll({ behavior: "wait" });
  fs.writeFileSync(file + ".done", "done");
});
