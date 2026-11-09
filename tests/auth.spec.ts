import { expect, test } from "@playwright/test";

for (const width of [1440, 1024]) {
  test(`unauthenticated admin redirects to login at ${width}px`, async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.setViewportSize({ width, height: 900 });
    await page.goto("/admin/users");
    await expect(page).toHaveURL(/\/login$/);
    await expect(page.getByLabel("用户名", { exact: true })).toBeVisible();
    await expect(page.getByLabel("密码", { exact: true })).toHaveAttribute(
      "type",
      "password",
    );
    await expect(
      page.getByRole("button", { name: "登录", exact: true }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBeTruthy();
    expect(errors).toEqual([]);
  });
}

test("invalid credentials remain on login without exposing account details", async ({
  page,
}) => {
  await page.goto("/login");
  await page
    .getByLabel("用户名", { exact: true })
    .fill("nonexistent-protocol-test");
  await page
    .getByLabel("密码", { exact: true })
    .fill("synthetic-invalid-password");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page.getByRole("alert")).toBeVisible();
  await expect(page).toHaveURL(/\/login$/);
  expect(
    await page.evaluate(() => localStorage.getItem("csrf_token")),
  ).toBeNull();
});

test("security rejection explains access policy instead of blaming credentials", async ({
  page,
}) => {
  await page.route("**/api/v1/auth/login", (route) =>
    route.fulfill({
      status: 403,
      json: {
        code: "FORBIDDEN",
        message: "FORBIDDEN",
        details: {},
        request_id: "origin-regression",
      },
    }),
  );
  await page.goto("/login");
  await page.getByLabel("用户名", { exact: true }).fill("synthetic-user");
  await page.getByLabel("密码", { exact: true }).fill("synthetic-password");
  await page.getByRole("button", { name: "登录", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("安全策略拒绝");
});
