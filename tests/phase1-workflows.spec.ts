import { expect, test } from "@playwright/test";

test("administrators configure a provider, define a role, create a tenant and invite a user", async ({
  page,
  browser,
}) => {
  test.setTimeout(90000);
  test.skip(
    !process.env.UI_TEST_USERNAME || !process.env.UI_TEST_PASSWORD,
    "Use disposable acceptance credentials",
  );
  const signIn = await page.request.post("/api/v1/auth/login", {
    data: {
      username: process.env.UI_TEST_USERNAME,
      password: process.env.UI_TEST_PASSWORD,
    },
  });
  expect(signIn.status()).toBe(200);
  const session = await signIn.json();
  if (session.user.must_change_password) {
    const changed = await page.request.post("/api/v1/auth/password/change", {
      headers: { "X-CSRF-Token": session.csrf_token },
      data: {
        current_password: process.env.UI_TEST_PASSWORD,
        new_password: process.env.UI_TEST_PASSWORD,
      },
    });
    expect(changed.status()).toBe(200);
  }
  const stamp = Date.now();
  const providerName = `Acceptance provider ${stamp}`;
  await page.goto("/admin/ai/providers/new");
  await page.getByLabel("名称", { exact: true }).fill(providerName);
  await page
    .getByLabel("API 地址", { exact: true })
    .fill("https://api.example.com/v1");
  await page
    .getByLabel("API Key", { exact: true })
    .fill("acceptance-placeholder-key");
  await page.getByRole("button", { name: "保存更改", exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/ai\/providers$/);
  await page.getByRole("link", { name: providerName, exact: true }).click();
  await expect(page.getByLabel("API Key", { exact: true })).toHaveValue("");
  const providerID = page.url().split("/").at(-1)!;
  const stored = await page.request.get(
    `/api/v1/admin/ai/providers/${providerID}`,
  );
  expect((await stored.json()).enabled).toBe(false);
  expect(await stored.text()).not.toContain("acceptance-placeholder-key");
  await page
    .getByLabel("名称", { exact: true })
    .fill(providerName + " updated");
  await page.getByRole("button", { name: "保存更改", exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/ai\/providers$/);
  expect(
    (
      await (
        await page.request.get(`/api/v1/admin/ai/providers/${providerID}`)
      ).json()
    ).secret_configured,
  ).toBe(true);
  expect(
    (
      await page.request.post(
        `/api/v1/admin/ai/providers/${providerID}/enable`,
        { headers: { "X-CSRF-Token": session.csrf_token } },
      )
    ).status(),
  ).toBe(409);

  await page.goto("/admin/roles/new");
  await page.getByLabel("角色名称", { exact: true }).fill(`Reader ${stamp}`);
  await page.getByRole("checkbox", { name: /platform.users.read/ }).check();
  await page.getByRole("button", { name: "保存更改", exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/roles$/);
  await expect(
    page.getByRole("link", { name: `Reader ${stamp}`, exact: true }),
  ).toBeVisible();

  await page.goto("/admin/tenants/new");
  await page
    .getByLabel("名称", { exact: true })
    .fill(`Acceptance tenant ${stamp}`);
  await page.getByLabel("编码", { exact: true }).fill(`acceptance-${stamp}`);
  await page.getByRole("combobox", { name: "初始租户管理员" }).click();
  await page
    .getByPlaceholder("搜索名称或关键词…")
    .fill(process.env.UI_TEST_USERNAME!);
  await page.getByRole("option").filter({ hasText: "Administrator" }).click();
  await page.getByRole("button", { name: "保存更改", exact: true }).click();
  await expect(page).toHaveURL(/\/admin\/tenants$/);
  await page
    .getByRole("link", { name: new RegExp(`Acceptance tenant ${stamp}`) })
    .click();
  await expect(
    page.getByText("Administrator", { exact: true }).first(),
  ).toBeVisible();

  await page.goto("/admin/users");
  await page.getByRole("button", { name: "邀请用户", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("用户名", { exact: true }).fill(`invited-${stamp}`);
  await dialog.getByLabel("名称", { exact: true }).fill(`Invited ${stamp}`);
  await dialog
    .getByLabel("邮箱", { exact: true })
    .fill(`invited-${stamp}@example.com`);
  await dialog.getByRole("button", { name: "邀请用户", exact: true }).click();
  const invitation = dialog.locator("input[readonly]");
  await expect(invitation).toBeVisible();
  const invitationURL = await invitation.inputValue();
  const guest = await browser.newContext();
  const accept = await guest.newPage();
  await accept.goto(invitationURL);
  await accept
    .getByLabel("新密码", { exact: true })
    .fill("Invited-acceptance-password-2026");
  await accept.getByRole("button", { name: "接受邀请", exact: true }).click();
  await expect(accept).toHaveURL(/\/login$/);
  await guest.close();
  expect(
    (
      await page.request.post("/api/v1/auth/invitations/accept", {
        data: {
          token: new URL(invitationURL).hash.slice(1),
          password: "Invited-acceptance-password-2026",
        },
      })
    ).status(),
  ).toBe(400);
});
