import { expect, test } from "@playwright/test";

for (const width of [1440, 1280, 1024, 390]) {
  test(`login visual ${width}`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/login");
    await expect(page.getByLabel("用户名", { exact: true })).toHaveValue("");
    await expect(page.getByLabel("密码", { exact: true })).toHaveValue("");
    await expect(
      page.getByRole("heading", { name: "欢迎回到 Keel", exact: true }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBeTruthy();
    await page.screenshot({
      path: `test-results/design/login-${width}-zh.png`,
      fullPage: true,
    });
    await page.getByRole("button", { name: "显示密码", exact: true }).click();
    await expect(page.getByLabel("密码", { exact: true })).toHaveAttribute(
      "type",
      "text",
    );
    await page.getByRole("button", { name: "隐藏密码", exact: true }).click();
    await expect(page.getByLabel("密码", { exact: true })).toHaveAttribute(
      "type",
      "password",
    );
    await page.getByRole("button", { name: "切换语言", exact: true }).click();
    await expect(
      page.getByRole("heading", { name: "Welcome to Keel", exact: true }),
    ).toBeVisible();
    await page.screenshot({
      path: `test-results/design/login-${width}-en.png`,
      fullPage: true,
    });
  });
}

test.describe("workspace visual baseline", () => {
  test.use({ storageState: ".keys/ui-session.json" });
  for (const width of [1440, 1280, 1024, 390]) {
    test(`overview visual ${width}`, async ({ page }) => {
      await page.setViewportSize({ width, height: 1000 });
      await page.goto("/");
      await expect(page.getByText("可用", { exact: true })).toHaveCount(4);
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= innerWidth,
        ),
      ).toBeTruthy();
      await page.screenshot({
        path: `test-results/design/overview-${width}-zh.png`,
        fullPage: true,
      });
      await page.getByRole("button", { name: "切换语言", exact: true }).click();
      await expect(
        page.getByRole("heading", { name: "Overview", exact: true }),
      ).toBeVisible();
      await page.screenshot({
        path: `test-results/design/overview-${width}-en.png`,
        fullPage: true,
      });
      if (width === 390) {
        await page
          .getByRole("button", { name: "Toggle sidebar", exact: true })
          .click();
        await expect(page.getByRole("dialog")).toBeVisible();
        await page.screenshot({
          path: "test-results/design/sidebar-mobile.png",
          fullPage: true,
        });
        await page.keyboard.press("Escape");
      }
    });
  }
  test("page finder, notification state and user menu", async ({ page }) => {
    await page.goto("/");
    await page.getByRole("button", { name: "查找页面", exact: true }).click();
    await page
      .getByRole("textbox", { name: "查找页面", exact: true })
      .fill("用户");
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "用户", exact: true })
      .click();
    await expect(page).toHaveURL(/\/admin\/users$/);
    await page.getByRole("button", { name: "通知", exact: true }).click();
    await expect(
      page.getByRole("heading", { name: "通知中心尚未接入" }),
    ).toBeVisible();
    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: "用户菜单", exact: true }).click();
    await expect(
      page.getByRole("menuitem", { name: "修改密码" }),
    ).toBeVisible();
    await expect(
      page.getByRole("menuitem", { name: "退出登录" }),
    ).toBeVisible();
  });
  test("loading and unavailable states remain honest", async ({ page }) => {
    let release: () => void = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    await page.route("**/api/v1/readiness", async (route) => {
      await held;
      await route.fulfill({
        status: 503,
        json: {
          code: "DEPENDENCY_UNAVAILABLE",
          message: "unavailable",
          details: {},
          request_id: "visual-state",
        },
      });
    });
    await page.goto("/");
    await expect(page.locator('[data-slot="skeleton"]').first()).toBeVisible();
    await page.screenshot({
      path: "test-results/design/overview-loading.png",
      fullPage: true,
    });
    release();
    await expect(page.getByRole("alert")).toBeVisible();
    await expect(page.getByText("状态未知", { exact: true })).toHaveCount(4);
    await page.screenshot({
      path: "test-results/design/overview-error.png",
      fullPage: true,
    });
  });
});
