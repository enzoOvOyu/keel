import { expect, test } from "@playwright/test";
test("P2 project, deployment, membership and archive workflow", async ({
  page,
}) => {
  test.setTimeout(90000);
  test.skip(
    !process.env.UI_TEST_USERNAME || !process.env.UI_TEST_PASSWORD,
    "Requires disposable acceptance credentials",
  );
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const login = await page.request.post("/api/v1/auth/login", {
    data: {
      username: process.env.UI_TEST_USERNAME,
      password: process.env.UI_TEST_PASSWORD,
    },
  });
  expect(login.status()).toBe(200);
  const session = await login.json();
  const headers = { "X-CSRF-Token": session.csrf_token };
  if (session.user.must_change_password)
    expect(
      (
        await page.request.post("/api/v1/auth/password/change", {
          headers,
          data: {
            current_password: process.env.UI_TEST_PASSWORD,
            new_password: process.env.UI_TEST_PASSWORD,
          },
        })
      ).status(),
    ).toBe(200);
  const stamp = Date.now();
  const tenant = await page.request.post("/api/v1/admin/tenants", {
    headers,
    data: {
      name: `P2 tenant ${stamp}`,
      code: `p2-${stamp}`,
      admin_user_id: session.user.user_id,
    },
  });
  expect(tenant.status()).toBe(200);
  const tenantId = (await tenant.json()).tenant_id;
  expect(
    (
      await page.request.post("/api/v1/auth/tenant/switch", {
        headers,
        data: { tenant_id: tenantId },
      })
    ).status(),
  ).toBe(200);
  const invite = await page.request.post("/api/v1/admin/users/invitations", {
    headers,
    data: {
      username: `p2-reader-${stamp}`,
      display_name: `P2 reader ${stamp}`,
      email: `p2-${stamp}@example.com`,
      tenant_id: tenantId,
      role_id: null,
    },
  });
  expect(invite.status()).toBe(200);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/projects");
  await page
    .getByRole("button", { name: "创建项目", exact: true })
    .first()
    .click();
  const dialog = page.getByRole("dialog");
  await dialog
    .getByLabel("项目名称", { exact: true })
    .fill(`GPU delivery ${stamp}`);
  await dialog.getByLabel("项目编码", { exact: true }).fill(`gpu-${stamp}`);
  await dialog.getByLabel("客户", { exact: true }).fill("Engineering Lab");
  await dialog.getByRole("button", { name: "保存更改", exact: true }).click();
  await expect(page).toHaveURL(/\/projects\/[0-9a-f-]+$/);
  await expect(
    page.getByRole("heading", { name: `GPU delivery ${stamp}`, exact: true }),
  ).toBeVisible();
  const projectId = page.url().split("/").at(-1)!;
  await expect(page.getByText("状态未知", { exact: true })).toHaveCount(5);
  await page.screenshot({ path: "/tmp/keel-p2-overview.png", fullPage: true });
  await page.getByRole("tab", { name: "部署", exact: true }).click();
  await page
    .getByRole("button", { name: "添加部署", exact: true })
    .first()
    .click();
  await dialog.getByLabel("部署名称", { exact: true }).fill("GPU cluster A");
  await dialog.getByLabel("部署编码", { exact: true }).fill("cluster-a");
  await dialog.getByLabel("目标架构", { exact: true }).fill("HGX B200");
  await dialog.getByRole("button", { name: "保存更改", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(
    page.getByRole("button", { name: "GPU cluster A", exact: true }),
  ).toBeVisible();
  await page
    .getByRole("row")
    .filter({ hasText: "GPU cluster A" })
    .getByRole("button", { name: "操作", exact: true })
    .click();
  await page
    .getByRole("menuitem", { name: "切换到此部署", exact: true })
    .click();
  await expect
    .poll(async () => {
      const r = await page.request.get("/api/v1/auth/engineering-context");
      return (await r.json()).deployment_id;
    })
    .not.toBeNull();
  await page.getByRole("tab", { name: "成员", exact: true }).click();
  await page.getByRole("button", { name: "添加成员", exact: true }).click();
  await dialog.getByRole("combobox", { name: "成员", exact: true }).click();
  await page
    .getByPlaceholder("搜索名称或关键词…")
    .last()
    .fill(`p2-reader-${stamp}`);
  await page
    .getByRole("option")
    .filter({ hasText: `P2 reader ${stamp}` })
    .click();
  await dialog.getByRole("combobox", { name: "项目角色", exact: true }).click();
  await page.getByRole("option", { name: "Observer", exact: true }).click();
  await dialog.getByRole("button", { name: "保存更改", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(
    page.getByRole("row").filter({ hasText: `P2 reader ${stamp}` }),
  ).toBeVisible();
  await expect(page.getByText("待接受邀请", { exact: true })).toBeVisible();
  for (const [width, height] of [
    [1920, 1080],
    [1280, 800],
    [390, 844],
  ]) {
    await page.setViewportSize({ width, height });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
  }
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.getByRole("tab", { name: "交付概览", exact: true }).click();
  await page.getByRole("button", { name: "归档项目", exact: true }).click();
  await dialog.getByRole("button", { name: "归档项目", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(
    page.getByText("项目已归档，历史记录可查看，修改操作已关闭。", {
      exact: true,
    }),
  ).toBeVisible();
  await page.getByRole("tab", { name: "部署", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "添加部署", exact: true }),
  ).toHaveCount(0);
  const archived = await page.request.get(`/api/v1/projects/${projectId}`);
  expect((await archived.json()).status).toBe("archived");
  expect(errors).toEqual([]);
});
