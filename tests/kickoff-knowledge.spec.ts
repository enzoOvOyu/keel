import { test, expect } from "@playwright/test";
import fs from "node:fs";
test("official knowledge review uses real API and remains responsive", async ({
  page,
  context,
}) => {
  test.skip(
    !process.env.KNOWLEDGE_UI_FIXTURE,
    "isolated knowledge fixture required",
  );
  const f = JSON.parse(
    fs.readFileSync(process.env.KNOWLEDGE_UI_FIXTURE!, "utf8"),
  );
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + "/admin/ai/providers?tab=knowledge");
  await expect(
    page.getByRole("heading", { name: "可追溯的工程知识" }),
  ).toBeVisible();
  await expect(
    page.getByText("B300 synthetic retrieval fixture", { exact: true }),
  ).toBeVisible();
  await page.screenshot({
    path: "/tmp/keel-knowledge-desktop.png",
    fullPage: true,
  });
  await page.getByRole("button", { name: "上传官方资料", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog
    .locator('input[name="file"]')
    .setInputFiles({
      name: "review.md",
      mimeType: "text/markdown",
      buffer: Buffer.from(
        "# Power\nSynthetic B200 power supply redundancy reference.\n",
      ),
    });
  for (const [name, value] of Object.entries({
    title: "B200 browser review fixture",
    publisher: "Synthetic QA",
    canonical_url: "https://example.com/browser-fixture",
    document_version: "fixture-v1",
    applicability: "synthetic only",
    domain_tags: "hardware,power",
    license_note: "Test fixture, not official evidence",
  }))
    await dialog.locator(`[name="${name}"]`).fill(value);
  await dialog.getByRole("button", { name: "保存为待扫描来源" }).click();
  await expect(
    page.getByRole("heading", { name: "B200 browser review fixture" }),
  ).toBeVisible();
  await dialog.locator("textarea").fill("Scan synthetic browser fixture");
  await dialog.getByRole("button", { name: "扫描并提取" }).click();
  await expect(dialog.getByText("待人工审核", { exact: true })).toBeVisible({
    timeout: 25000,
  });
  await expect(
    dialog.getByText(/Synthetic B200 power supply redundancy/),
  ).toBeVisible();
  await dialog
    .locator("textarea")
    .fill("Reviewed synthetic text, no real engineering approval");
  await dialog.getByRole("button", { name: "批准此来源" }).click();
  await expect(dialog.getByText("已批准", { exact: true })).toBeVisible();
  await page.keyboard.press("Escape");
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(
    page.getByRole("heading", { name: "可追溯的工程知识" }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({
    path: "/tmp/keel-knowledge-mobile.png",
    fullPage: true,
  });
  expect(errors).toEqual([]);
});
