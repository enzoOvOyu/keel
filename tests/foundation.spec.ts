import { expect, test } from "@playwright/test";

test("foundation remains available and removed identity/admin routes are not exposed", async ({
  request,
}) => {
  const ready = await request.get("/api/v1/readiness");
  expect(ready.status()).toBe(200);
  expect((await ready.json()).capabilities.database).toBe("available");
  for (const path of [
    "/api/v1/auth/session",
    "/api/v1/admin/users",
    "/api/v1/admin/ai/providers",
  ])
    expect((await request.get(path)).status()).toBe(404);
});
