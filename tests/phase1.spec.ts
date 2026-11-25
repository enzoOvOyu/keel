import { expect, test } from "@playwright/test";

test("P1 sign-in, configuration, navigation, responsive layout and sign-out", async ({
  page,
}, testInfo) => {
  test.setTimeout(90000);
  test.skip(
    !process.env.UI_TEST_USERNAME || !process.env.UI_TEST_PASSWORD,
    "Use disposable acceptance credentials",
  );
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/login");
  await expect(page.getByLabel("用户名", { exact: true })).toHaveValue("");
  await expect(page.getByLabel("密码", { exact: true })).toHaveValue("");
  await page
    .getByLabel("用户名", { exact: true })
    .fill(process.env.UI_TEST_USERNAME!);
  await page
    .getByLabel("密码", { exact: true })
    .fill(process.env.UI_TEST_PASSWORD!);
  await page.getByRole("button", { name: "登录工作空间" }).click();
  await expect(page.getByLabel("用户名", { exact: true })).toBeHidden();
  if (await page.getByLabel("当前密码", { exact: true }).isVisible()) {
    await page
      .getByLabel("当前密码", { exact: true })
      .fill(process.env.UI_TEST_PASSWORD!);
    await page
      .getByLabel("新密码", { exact: true })
      .fill(process.env.UI_TEST_PASSWORD!);
    await page.getByRole("button", { name: "保存更改", exact: true }).click();
  }
  await expect(
    page.locator("header").getByRole("button", { name: "账号" }),
  ).toBeVisible();
  await page.screenshot({
    path: testInfo.outputPath("overview.png"),
    fullPage: true,
  });
  for (const route of [
    "/admin/users",
    "/admin/user-permissions",
    "/admin/roles",
    "/admin/auth/providers",
    "/admin/ai/providers",
    "/admin/settings",
    "/admin/storage",
    "/admin/audit",
    "/admin/logs",
  ]) {
    await page.goto(route);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);
  }
  for (const width of [1920, 1440, 1280, 390]) {
    await page.setViewportSize({
      width,
      height:
        width === 390
          ? 844
          : width === 1920
            ? 1080
            : width === 1280
              ? 800
              : 900,
    });
    await page.goto("/");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    if (width === 390)
      await page.screenshot({
        path: testInfo.outputPath("mobile.png"),
        fullPage: true,
      });
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole("button", { name: "账号" }).click();
  await page.getByRole("menuitem", { name: "退出登录" }).click();
  await expect(page).toHaveURL(/\/login$/);
  await expect(page.getByLabel("用户名", { exact: true })).toHaveValue("");
  expect(errors).toEqual([]);
});
