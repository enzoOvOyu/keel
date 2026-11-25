import { expect, test } from "@playwright/test";
import { signInTestAdmin } from "./fixtures/admin-session";

test("project creation, scoped deployment, member access and archive", async ({
  page,
  browser,
}, testInfo) => {
  test.setTimeout(90000);
  test.skip(
    !process.env.UI_TEST_USERNAME || !process.env.UI_TEST_PASSWORD,
    "Requires disposable acceptance credentials",
  );
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  const stamp = Date.now();
  const projectName = `GPU delivery ${stamp}`;
  let { headers, session } = await signInTestAdmin(page.request);
  if (!session.tenant_id) {
    // The CI bootstrap account starts without an internal project workspace.
    const workspace = await page.request.post("/api/v1/admin/tenants", {
      headers,
      data: {
        name: `Project acceptance ${stamp}`,
        code: `p2-${stamp}`,
        admin_user_id: session.user.user_id,
      },
    });
    await expect(workspace).toBeOK();
    ({ headers, session } = await signInTestAdmin(page.request));
    expect(session.tenant_id).toBe((await workspace.json()).tenant_id);
  }

  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/projects");
  await page.getByRole("button", { name: "新建项目", exact: true }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("项目名称", { exact: true }).fill(projectName);
  await dialog.getByLabel("项目编码", { exact: true }).fill(`gpu-${stamp}`);
  await dialog.getByRole("button", { name: "创建项目", exact: true }).click();
  await expect(page).toHaveURL(/\/projects\/[0-9a-f-]+\/overview$/);
  await expect(
    page.getByText(projectName, { exact: true }).first(),
  ).toBeVisible();
  const [, , projectId] = new URL(page.url()).pathname.split("/");
  const projectPath = `/projects/${projectId}`;
  const projectHeaders = { "X-Project-ID": projectId };
  await page.screenshot({
    path: testInfo.outputPath("project-overview.png"),
    fullPage: true,
  });

  const deployment = {
    code: "cluster-a",
    name: "GPU cluster A",
    target_architecture: "HGX B200",
  };
  const createDeployment = await page.request.post(
    `/api/v1${projectPath}/deployments`,
    { headers: { ...headers, ...projectHeaders }, data: deployment },
  );
  await expect(createDeployment).toBeOK();
  const { deployment_id: deploymentId } = await createDeployment.json();

  const contextResponse = page.waitForResponse(async (response) => {
    if (new URL(response.url()).pathname !== "/api/v1/auth/engineering-context")
      return false;
    const requestHeaders = await response.request().allHeaders();
    return (
      requestHeaders["x-project-id"] === projectId &&
      requestHeaders["x-deployment-id"] === deploymentId
    );
  });
  // Legacy project URLs redirect to the cockpit with the deployment intact.
  await page.goto(`${projectPath}?deployment_id=${deploymentId}`);
  await expect(page).toHaveURL(
    new RegExp(`${projectPath}/overview\\?deployment_id=${deploymentId}$`),
  );
  const context = await contextResponse;
  expect(context.status()).toBe(200);
  expect(await context.json()).toMatchObject({
    project_id: projectId,
    deployment_id: deploymentId,
  });
  const globalContext = await page.request.get(
    "/api/v1/auth/engineering-context",
  );
  await expect(globalContext).toBeOK();
  expect(await globalContext.json()).toMatchObject({
    project_id: null,
    deployment_id: null,
  });
  await expect(page.getByText("当前部署", { exact: true })).toBeVisible();

  const username = `p2-reader-${stamp}`;
  const guestName = `P2 reader ${stamp}`;
  const password = "Project-reader-acceptance-2026";
  const invite = await page.request.post("/api/v1/admin/users/invitations", {
    headers,
    data: {
      username,
      display_name: guestName,
      email: `${username}@example.com`,
      tenant_id: null,
      role_id: null,
    },
  });
  await expect(invite).toBeOK();
  const { invitation_url: invitationPath } = await invite.json();
  const token = new URL(invitationPath, page.url()).hash.slice(1);
  const guest = await browser.newContext({
    baseURL: new URL(page.url()).origin,
  });
  try {
    const activation = await guest.request.post(
      "/api/v1/auth/invitations/accept",
      {
        data: { token, password },
      },
    );
    await expect(activation).toBeOK();
    const login = await guest.request.post("/api/v1/auth/login", {
      data: { username, password },
    });
    await expect(login).toBeOK();
    const scopedContext = () =>
      guest.request.get("/api/v1/auth/engineering-context", {
        headers: projectHeaders,
      });
    expect((await scopedContext()).status()).toBe(403);

    await page.goto("/admin/user-permissions");
    const choiceSearch = page
      .getByRole("combobox")
      .and(page.getByPlaceholder("搜索名称或关键词…"));
    await page.getByLabel("选择要管理的用户", { exact: true }).click();
    await choiceSearch.fill(username);
    await page
      .getByRole("option", { name: `${guestName} · ${username}`, exact: true })
      .click();
    await page.getByLabel("选择要管理的项目", { exact: true }).click();
    await choiceSearch.fill(projectName);
    await page.getByRole("option", { name: projectName, exact: true }).click();

    const projectAccess = page.locator("section").filter({
      has: page.getByRole("heading", { name: "项目权限", exact: true }),
    });
    await expect(
      projectAccess.getByText("此用户尚未获得该项目的权限。"),
    ).toBeVisible();
    await projectAccess
      .getByRole("combobox")
      .filter({ hasText: "请选择…" })
      .click();
    await choiceSearch.fill("Observer");
    await page.getByRole("option", { name: "Observer", exact: true }).click();
    await projectAccess
      .getByRole("button", { name: "授予角色", exact: true })
      .click();
    await expect(
      projectAccess.getByText("Observer", { exact: true }),
    ).toBeVisible();

    const grantedContext = await scopedContext();
    await expect(grantedContext).toBeOK();
    const { permissions } = await grantedContext.json();
    expect(permissions).toContain("project.read");
    expect(permissions).not.toContain("project.update");

    await page.goto(`${projectPath}?tab=deployments`);
    await expect(page).toHaveURL(
      new RegExp(`/admin/projects\\?project=${projectId}$`),
    );
    await expect(page.getByLabel("项目名称", { exact: true })).toHaveValue(
      projectName,
    );
    await page.getByRole("button", { name: "已归档", exact: true }).click();
    await page.getByRole("button", { name: "保存状态", exact: true }).click();
    await expect(
      page.getByText("历史数据保留，切换为进行中可恢复工程。"),
    ).toBeVisible();

    const archived = await page.request.get(`/api/v1${projectPath}`, {
      headers: projectHeaders,
    });
    expect((await archived.json()).status).toBe("archived");
    expect(
      (
        await page.request.post(`/api/v1${projectPath}/deployments`, {
          headers: { ...headers, ...projectHeaders },
          data: { ...deployment, code: "after-archive" },
        })
      ).status(),
    ).toBe(409);
    const history = await guest.request.get(`/api/v1${projectPath}`, {
      headers: projectHeaders,
    });
    await expect(history).toBeOK();
    expect((await history.json()).status).toBe("archived");
  } finally {
    await guest.close();
  }

  await page.goto(`${projectPath}/overview`);
  for (const [width, height] of [
    [1920, 1080],
    [1280, 800],
    [390, 844],
  ]) {
    await page.setViewportSize({ width, height });
    await expect(
      page.getByRole("heading", { name: "工程驾驶舱" }),
    ).toBeVisible();
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= innerWidth,
      ),
    ).toBe(true);
  }
  expect(errors).toEqual([]);
});
