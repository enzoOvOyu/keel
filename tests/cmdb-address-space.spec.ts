import { test, expect } from "@playwright/test";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
test("CMDB scoped address space and IPv4 IPv6 prefix workflow", async ({
  page,
  context,
}) => {
  test.skip(!process.env.CMDB_UI_FIXTURE, "isolated fixture required");
  const f = JSON.parse(fs.readFileSync(process.env.CMDB_UI_FIXTURE!, "utf8"));
  if (!/^keel_cmdb_ui_[a-f0-9]+$/.test(f.database))
    throw Error("isolated fixture required");
  const base = process.env.UI_BASE_URL || "http://localhost:15176";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const name = "Engineering address space " + randomUUID().slice(0, 8);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto(base + "/cmdb/relationships?view=address-space");
  await expect(
    page.getByRole("tab", { name: "地址空间", exact: true }),
  ).toHaveAttribute("data-state", "active");
  const section = page.getByRole("region", { name: "地址空间", exact: true });
  await section
    .getByRole("button", { name: "新建地址域", exact: true })
    .click();
  let dialog = page.getByRole("dialog");
  await dialog.getByLabel("地址域名称", { exact: true }).fill(name);
  await dialog
    .getByLabel("VRF 引用（可选）", { exact: true })
    .fill("management");
  await dialog
    .getByLabel("说明", { exact: true })
    .fill("Synthetic engineering acceptance");
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  await section.getByRole("button", { name, exact: true }).click();
  await expect(
    section.getByRole("heading", { name, exact: true }),
  ).toBeVisible();
  await section.getByRole("button", { name: "登记前缀", exact: true }).click();
  dialog = page.getByRole("dialog");
  await dialog
    .getByLabel("网络前缀（CIDR）", { exact: true })
    .fill("10.20.30.42/24");
  await dialog.getByLabel("网关（可选）", { exact: true }).fill("10.20.31.1");
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(
    dialog.getByText("网关必须与前缀同地址族，且位于前缀范围内。", {
      exact: true,
    }),
  ).toBeVisible();
  await expect(
    dialog.getByLabel("网络前缀（CIDR）", { exact: true }),
  ).toHaveValue("10.20.30.42/24");
  await dialog.getByLabel("网关（可选）", { exact: true }).fill("10.20.30.1");
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  await expect(
    section.getByText("10.20.30.0/24", { exact: true }),
  ).toBeVisible();
  await section.getByRole("button", { name: "登记前缀", exact: true }).click();
  dialog = page.getByRole("dialog");
  await dialog
    .getByLabel("网络前缀（CIDR）", { exact: true })
    .fill("10.20.30.99/24");
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(
    dialog.getByText(/此规范化前缀已在当前地址域登记/),
  ).toBeVisible();
  await dialog
    .getByLabel("网络前缀（CIDR）", { exact: true })
    .fill("2001:db8:1::42/64");
  await dialog.getByRole("button", { name: "保存", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  await expect(
    section.getByText("2001:db8:1::/64", { exact: true }),
  ).toBeVisible();
  await expect(
    section
      .getByRole("row")
      .filter({ hasText: "2001:db8:1::/64" })
      .getByText("未登记", { exact: true }),
  ).toBeVisible();
  const current = new URL(page.url());
  expect(current.searchParams.get("address_domain_id")).toBeTruthy();
  await page.reload();
  await expect(
    section.getByRole("heading", { name, exact: true }),
  ).toBeVisible();
  await expect(
    section.getByText("10.20.30.0/24", { exact: true }),
  ).toBeVisible();
  await page.screenshot({ path: "/tmp/keel-ipam-desktop.png", fullPage: true });
  const response = await context.request.get(
    base +
      "/api/v1/ipam/prefixes?address_domain_id=" +
      current.searchParams.get("address_domain_id"),
  );
  expect(response.status()).toBe(200);
  const data = await response.json();
  expect(data.items).toHaveLength(2);
  expect(
    data.items.find(
      (p: { address_family: string }) => p.address_family === "ipv6",
    ).gateway_ip,
  ).toBeNull();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({ path: "/tmp/keel-ipam-mobile.png", fullPage: true });
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
});
