import { expect, type APIRequestContext } from "@playwright/test";

export async function signInTestAdmin(request: APIRequestContext) {
  const password = process.env.UI_TEST_PASSWORD;
  const login = await request.post("/api/v1/auth/login", {
    data: {
      username: process.env.UI_TEST_USERNAME,
      password,
    },
  });
  await expect(login).toBeOK();
  const session = await login.json();
  const headers = { "X-CSRF-Token": session.csrf_token as string };
  if (session.user.must_change_password) {
    const change = await request.post("/api/v1/auth/password/change", {
      headers,
      data: { current_password: password, new_password: password },
    });
    await expect(change).toBeOK();
  }
  return { headers, session };
}
