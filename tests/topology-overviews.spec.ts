import { test, expect } from "@playwright/test";
import fs from "node:fs";
import type { components } from "../packages/api-client/src/schema";
type S = components["schemas"];
test("location overview and role flow preserve exact members, scope and fixed revision", async ({
  page,
  context,
}, info) => {
  test.setTimeout(120000);
  test.skip(
    !process.env.TOPOLOGY_UI_FIXTURE,
    "read-only representative project required",
  );
  const f = JSON.parse(
    fs.readFileSync(process.env.TOPOLOGY_UI_FIXTURE!, "utf8"),
  );
  const base = process.env.UI_BASE_URL || "http://localhost:5174";
  await context.addCookies([
    { name: "keel_session", value: f.token, url: base },
  ]);
  const scope = {
    project_id: f.project_id,
    scope_type: "project",
    cmdb_revision_id: f.cmdb_revision_id,
  };
  const metrics: object[] = [];
  const browserMetrics = async (view: string) => {
    metrics.push(
      await page.evaluate(async (view) => {
        await new Promise<void>((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
        );
        const memory = (
          performance as Performance & { memory?: { usedJSHeapSize: number } }
        ).memory;
        return {
          view,
          domElements: document.getElementsByTagName("*").length,
          heapBytes: memory?.usedJSHeapSize ?? null,
          svgObjects: document.querySelectorAll(
            "[data-global-rack],[data-network-role],[data-network-bundle]",
          ).length,
        };
      }, view),
    );
  };
  const get = async (
    path: string,
    params: Record<string, string | number> = {},
  ) => {
    const start = performance.now();
    const response = await context.request.get(
      `${base}/api/v1/topology/${path}`,
      {
        params: { ...scope, ...params },
        headers: { "X-Project-ID": f.project_id },
      },
    );
    expect(response.status(), await response.text()).toBe(200);
    metrics.push({
      path,
      params,
      ms: Math.round(performance.now() - start),
      bytes: (await response.body()).length,
    });
    return response.json();
  };
  const global: S["TopologySubgraph"] = await get("global");
  expect(global.groups?.length).toBeGreaterThan(0);
  expect(global.nodes).toHaveLength(0);
  expect(global.bundles).toHaveLength(0);
  const first: S["TopologySubgraph"] = await get("global", { limit: 2 });
  const second: S["TopologySubgraph"] = await get("global", {
    limit: 2,
    cursor: first.next_cursor!,
  });
  expect(
    first.groups?.some((a) =>
      second.groups?.some((b) => b.group_id === a.group_id),
    ),
  ).toBe(false);
  const network: S["TopologySubgraph"] = await get("network");
  expect(network.bundles?.length).toBeGreaterThan(0);
  for (const bundle of network.bundles!) {
    const members: S["TopologyConnections"] = await get("connections", {
      network_scope: network.resolved_network_scope!,
      member_query_ref: bundle.member_query_ref,
      detail: "summary",
      limit: 12,
    });
    expect(members.coverage.total).toBe(bundle.connection_count);
    expect(members.items.length).toBeGreaterThan(0);
  }
  const architecture: S["TopologySubgraph"] = await get("network", {
    group_by: "architecture",
  });
  expect(architecture.coverage.included).toBe(network.coverage.included);
  expect(architecture.connection_coverage?.total).toBe(
    network.connection_coverage?.total,
  );
  const unsupported: S["TopologySubgraph"] = await get("network", {
    layer: "logical",
  });
  expect(unsupported.support_state).toBe("unsupported");
  expect(unsupported.bundles).toHaveLength(0);
  const errors: string[] = [],
    failed: string[] = [],
    requests: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (r.url().includes("/api/v1/topology/")) requests.push(r.url());
  });
  page.on("response", (r) => {
    if (r.url().includes("/api/v1/topology/") && r.status() >= 400)
      failed.push(`${r.status()} ${r.url()}`);
  });
  const root = `${base}/projects/${f.project_id}/topology`;
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`${root}/global?revision=${f.cmdb_revision_id}`);
  await page.locator("[data-global-rack]").first().waitFor();
  expect(
    requests.some((url) =>
      /\/(subgraph|matrix|connections|network)\?/.test(url),
    ),
  ).toBe(false);
  await browserMetrics("global-1440");
  await page.screenshot({ path: info.outputPath("global-1440.png") });
  const rack = global.groups!.find((g) => g.server_count && g.ci_id)!;
  await page.locator(`[data-global-rack="${rack.ci_id}"]`).click();
  await page.locator(".topo-matrix .has-members").first().waitFor();
  const memberResponse = page.waitForResponse(
    (r) =>
      r.url().includes("/topology/connections?") &&
      r.url().includes("member_query_ref="),
  );
  await page.locator(".topo-matrix .has-members").first().click();
  expect((await memberResponse).status()).toBe(200);
  await page.getByRole("link", { name: "网络架构", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Bipartite", exact: true }),
  ).toBeVisible();
  await page.getByRole("link", { name: "全局拓扑", exact: true }).click();
  await page.locator(".topo-matrix .has-members").first().waitFor();

  await page.getByRole("button", { name: "位置关联", exact: true }).click();
  await page.locator(".overview-location-link").first().waitFor();
  await page.screenshot({
    path: info.outputPath("global-local-1440.png"),
    fullPage: true,
  });
  await page.locator(".overview-location-link").first().click();
  await page.waitForResponse(
    (r) => r.url().includes("/topology/connections?") && r.status() === 200,
  );
  await page.setViewportSize({ width: 1920, height: 1080 });
  await expect
    .poll(async () => page.locator(".overview-map svg").getAttribute("width"))
    .not.toBe("1100");
  await page.screenshot({
    path: info.outputPath("global-1920.png"),
    fullPage: true,
  });
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto(`${root}/fabric?revision=${f.cmdb_revision_id}`);
  await page.locator("[data-network-role]").first().waitFor();
  await browserMetrics("network-1440");
  await page.screenshot({ path: info.outputPath("network-1440.png") });
  await page.locator("[data-network-bundle]").first().click();
  await expect(
    page.getByText(
      "A / B 为原始端点顺序，不表示流向；每一条线对应一条真实 Connection",
      { exact: true },
    ),
  ).toBeVisible();
  const ref = new URL(page.url()).searchParams.get("member");
  await page.reload();
  await page.locator("[data-network-role]").first().waitFor();
  expect(new URL(page.url()).searchParams.get("member")).toBe(ref);
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.screenshot({ path: info.outputPath("network-members-1920.png") });
  await page
    .getByRole("button", { name: "按机柜展开", exact: true })
    .first()
    .click();
  await page.locator("[data-network-group]").first().waitFor();
  await browserMetrics("network-racks-1920");
  await page.screenshot({ path: info.outputPath("network-racks-1920.png") });
  const oob = network.context.network_scopes?.find((s) => s.key === "role:oob");
  if (oob) {
    await page.getByRole("combobox", { name: "网络平面", exact: true }).click();
    await page
      .getByRole("option")
      .filter({ hasText: /带外|Out-of-band/ })
      .click();
    await page.locator('[data-network-role="oob-leaf"]').waitFor();
    await page.screenshot({ path: info.outputPath("network-oob-1920.png") });
    expect(new URL(page.url()).searchParams.get("member")).toBeNull();
  }
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
  fs.writeFileSync(
    info.outputPath("metrics.json"),
    JSON.stringify(metrics, null, 2),
  );
});
