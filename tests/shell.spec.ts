import { expect, test } from "@playwright/test";
test.use({ storageState: ".keys/ui-session.json" });
for (const width of [1440, 1280, 1024]) {
  test(`shell ${width}px and language persistence`, async ({ page }) => {
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/");
    await expect(
      page.getByRole("heading", { name: "概览", exact: true }),
    ).toBeVisible();
    await expect(page.getByText("可用", { exact: true })).toHaveCount(4);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBeTruthy();
    await page.screenshot({
      path: `test-results/shell-${width}-zh.png`,
      fullPage: true,
    });
    await page.getByRole("button", { name: "切换语言", exact: true }).click();
    await expect(
      page.getByRole("heading", { name: "Overview", exact: true }),
    ).toBeVisible();
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("lang", "en-US");
    await page
      .getByRole("button", { name: "Toggle sidebar", exact: true })
      .click();
    await expect(
      page.getByRole("heading", { name: "Overview", exact: true }),
    ).toBeVisible();
    await expect(page.locator('[data-slot="sidebar-container"]')).toHaveCSS(
      "width",
      "64px",
    );
    await page.screenshot({
      path: `test-results/shell-${width}-en.png`,
      fullPage: true,
    });
    expect(errors).toEqual([]);
  });
}
test("service error and retry", async ({ page }) => {
  await page.route("**/api/v1/readiness", (route) =>
    route.fulfill({
      status: 503,
      json: {
        code: "DEPENDENCY_UNAVAILABLE",
        message: "Service unavailable",
        details: {},
        request_id: "test",
      },
    }),
  );
  await page.goto("/");
  await expect(page.getByRole("alert")).toBeVisible();
  await page.unroute("**/api/v1/readiness");
  await page.getByRole("button", { name: "重新检查" }).click();
  await expect(page.getByText("可用", { exact: true })).toHaveCount(4);
});
