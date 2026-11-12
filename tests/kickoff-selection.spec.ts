import { test, expect } from "@playwright/test";
import fs from "node:fs";
test("adoption is exclusive, inline, cancellable and respects separate freeze and commit steps", async ({
  page,
  context,
}) => {
  test.skip(
    !process.env.KICKOFF_P4_UI_FIXTURE,
    "isolated import fixture required",
  );
  test.setTimeout(60000);
  const file = process.env.KICKOFF_P4_UI_FIXTURE!,
    f = JSON.parse(fs.readFileSync(file, "utf8")),
    base = process.env.UI_BASE_URL || "http://127.0.0.1:5174",
    apiBase = process.env.KICKOFF_REVIEW_API_URL;
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  if (apiBase)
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
  const root = `${base}/projects/${f.project}/kickoff`,
    url = `${root}/results/${f.import_id}`;
  await page.goto(url);
  await page
    .getByRole("button", { name: "确认候选并匹配", exact: true })
    .click();
  await page.getByRole("button", { name: "确认采用", exact: true }).waitFor();
  const duplicate = await context.request.post(
    `${apiBase}/api/v1/kickoff/imports/${f.import_id}/review-tasks`,
    {
      headers: {
        Host: "keel.test",
        Origin: "http://keel.test",
        "X-CSRF-Token": f.csrf,
        "X-Project-ID": f.project,
        "Idempotency-Key": "conflicting-adoption",
      },
      data: { filters: {} },
    },
  );
  expect(duplicate.status()).toBe(409);
  expect((await duplicate.json()).code).toBe("ADOPTION_IN_PROGRESS");
  await page.getByRole("button", { name: "取消本次选择", exact: true }).click();
  await page
    .getByRole("button", { name: "确认候选并匹配", exact: true })
    .click();
  await page.getByRole("button", { name: "确认采用", exact: true }).click();
  await page.getByRole("button", { name: "入库 CMDB", exact: true }).waitFor();
  const frozen = await context.request.get(
    `${apiBase}/api/v1/kickoff/imports/${f.import_id}/review-tasks`,
    { headers: { Host: "keel.test", "X-Project-ID": f.project } },
  );
  const batch = (await frozen.json()).items[0];
  expect(batch.state).toBe("frozen");
  expect(batch.committed).toBe(0);
  expect(batch.frozen_at).toBeTruthy();
  const candidates = await context.request.get(
    `${apiBase}/api/v1/kickoff/imports/${f.import_id}/candidates`,
    { headers: { Host: "keel.test", "X-Project-ID": f.project } },
  );
  const row = (await candidates.json()).items[0];
  expect(row.review_state).toBe("accepted");
  expect(row.committed_at).toBeNull();
  await page.getByRole("button", { name: "入库 CMDB", exact: true }).click();
  await expect(
    page.getByRole("tab", { name: "识别概览", exact: true }),
  ).toHaveAttribute("data-state", "active");
  await expect(
    page.getByText("上次操作：已确认 1 · 已入库 1 · 保留待处理 0"),
  ).toBeVisible({ timeout: 20000 });
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByText("后台采用任务", { exact: true })).toHaveCount(0);
  await page
    .getByRole("navigation", { name: "开局导航" })
    .getByRole("link", { name: "任务记录", exact: true })
    .click();
  await page.goto(`${root}/tasks?import=${f.import_id}`);
  await page.getByRole("heading", { name: "采用记录", exact: true }).waitFor();
  await expect(page.getByText(/已取消 · 1/)).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await context.unrouteAll({ behavior: "wait" });
  fs.writeFileSync(file + ".done", "done");
});
