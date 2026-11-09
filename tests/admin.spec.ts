import { expect, test } from "@playwright/test";
import { readFileSync } from "node:fs";
test.use({ storageState: ".keys/ui-session.json" });

test("admin pages load real collections and configuration", async ({
  page,
}) => {
  const failures: string[] = [];
  page.on("pageerror", (e) => failures.push(e.message));
  page.on("response", (r) => {
    if (r.url().includes("/api/v1/") && r.status() >= 400)
      failures.push(`${r.status()} ${new URL(r.url()).pathname}`);
  });
  for (const path of [
    "tenants",
    "users",
    "roles",
    "auth/providers",
    "audit",
    "settings",
    "storage",
    "ai/providers",
    "logs",
  ]) {
    await page.goto(`/admin/${path}`);
    await expect(page.locator("h1")).toBeVisible();
    await expect(page.getByRole("alert")).toHaveCount(0);
    await page.waitForLoadState("networkidle");
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBeTruthy();
  }
  await page.goto("/admin/users");
  await page.getByRole("link", { name: "admin", exact: true }).first().click();
  await expect(
    page.getByRole("heading", { name: "活动会话", exact: true }),
  ).toBeVisible();
  await page.waitForLoadState("networkidle");
  await expect(page.getByRole("alert")).toHaveCount(0);
  expect(failures).toEqual([]);
});

test("tenant create, detail and scoped roles", async ({ page }) => {
  const suffix = Date.now().toString(36);
  await page.goto("/admin/tenants");
  await page.getByRole("button", { name: "创建", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("名称", { exact: true }).fill(`UI tenant ${suffix}`);
  await dialog.getByLabel("编码", { exact: true }).fill(`ui-${suffix}`);
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await page
    .getByRole("link", { name: `UI tenant ${suffix}`, exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: `UI tenant ${suffix}`, exact: true }),
  ).toBeVisible();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await page.screenshot({
    path: "test-results/tenant-admin.png",
    fullPage: true,
  });
  await expect(
    page.getByRole("cell", { name: "Tenant Admin", exact: true }).last(),
  ).toBeVisible();
  await page.getByRole("button", { name: "创建", exact: true }).click();
  await dialog.getByLabel("名称", { exact: true }).fill(`UI role ${suffix}`);
  await dialog
    .getByRole("checkbox", { name: "tenant.members.read", exact: true })
    .check();
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  const row = page.getByRole("row").filter({
    has: page.getByRole("cell", { name: `UI role ${suffix}`, exact: true }),
  });
  await row.getByRole("button", { name: "授予角色", exact: true }).click();
  await dialog.getByRole("combobox", { name: "用户", exact: true }).click();
  await page.getByRole("option").filter({ hasText: "admin" }).first().click();
  await dialog.getByRole("button", { name: "确认", exact: true }).click();
  await expect(dialog).toHaveCount(0);
  await row.getByRole("button", { name: "角色绑定", exact: true }).click();
  await dialog.getByRole("button", { name: "撤销角色", exact: true }).click();
  await page
    .getByRole("dialog")
    .last()
    .getByRole("button", { name: "确认", exact: true })
    .click();
  await expect(
    page.getByRole("button", { name: "撤销角色", exact: true }),
  ).toHaveCount(0);
});

test("logout clears the visible session and survives reload", async ({
  page,
  baseURL,
}) => {
  // 独立会话避免退出时撤销其他并发页面测试共享的 fixture。
  const credentials = Object.fromEntries(
    readFileSync("infra/dev/.env.bootstrap", "utf8")
      .trim()
      .split("\n")
      .map((line) => {
        const i = line.indexOf("=");
        return [line.slice(0, i), line.slice(i + 1)];
      }),
  );
  const response = await page.context().request.post("/api/v1/auth/login", {
    headers: { Origin: baseURL! },
    data: {
      username: credentials.KEEL_BOOTSTRAP_USERNAME,
      password: credentials.KEEL_BOOTSTRAP_PASSWORD,
    },
  });
  expect(response.ok()).toBeTruthy();
  await page.goto("/");
  await page.getByRole("button", { name: "用户菜单", exact: true }).click();
  await page.getByRole("menuitem", { name: "退出登录", exact: true }).click();
  await expect(page).toHaveURL(/\/login$/);
  await page.reload();
  await expect(page).toHaveURL(/\/login$/);
  await expect(
    page.getByRole("button", { name: "登录", exact: true }),
  ).toBeVisible();
});
