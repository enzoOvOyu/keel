import { request, type FullConfig } from "@playwright/test";
import { readFileSync, writeFileSync, mkdirSync, chmodSync } from "node:fs";
import { randomBytes } from "node:crypto";

export default async function setup(config: FullConfig) {
  const file = "infra/dev/.env.bootstrap";
  const values = Object.fromEntries(
    readFileSync(file, "utf8")
      .trim()
      .split("\n")
      .map((line) => {
        const pos = line.indexOf("=");
        return [line.slice(0, pos), line.slice(pos + 1)];
      }),
  );
  const baseURL = config.projects[0].use.baseURL!;
  const client = await request.newContext({
    baseURL,
    extraHTTPHeaders: { Origin: baseURL },
  });
  const login = async () => {
    const response = await client.post("/api/v1/auth/login", {
      data: {
        username: values.KEEL_BOOTSTRAP_USERNAME,
        password: values.KEEL_BOOTSTRAP_PASSWORD,
      },
    });
    if (!response.ok())
      throw new Error(`UI bootstrap login failed: ${response.status()}`);
    return response.json();
  };
  let session = await login();
  if (session.user.must_change_password) {
    const password = randomBytes(24).toString("base64url");
    const response = await client.post("/api/v1/auth/password/change", {
      headers: { "X-CSRF-Token": session.csrf_token },
      data: {
        current_password: values.KEEL_BOOTSTRAP_PASSWORD,
        new_password: password,
      },
    });
    if (!response.ok())
      throw new Error(`UI bootstrap rotation failed: ${response.status()}`);
    values.KEEL_BOOTSTRAP_PASSWORD = password;
    writeFileSync(
      file,
      Object.entries(values)
        .map(([k, v]) => `${k}=${v}\n`)
        .join(""),
      { mode: 0o600 },
    );
    session = await login();
  }
  if (!session.permissions.includes("platform.roles.manage"))
    throw new Error("UI admin fixture lacks required permission");
  mkdirSync(".keys", { recursive: true, mode: 0o700 });
  await client.storageState({ path: ".keys/ui-session.json" });
  chmodSync(".keys/ui-session.json", 0o600);
  await client.dispose();
}
