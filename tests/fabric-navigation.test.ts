import test from "node:test";
import assert from "node:assert/strict";
import {
  fabricCanonicalLocation,
  fabricDestination,
  fabricDeviceDestination,
  fabricSection,
} from "../apps/web/src/features/fabric/navigation.ts";
const params = (s = "") => new URLSearchParams(s);
test("legacy workbench links retain artifact, task and selected CI", () => {
  const q = params("changeset=artifact&config_asset=ci&configuration_task=job");
  assert.equal(
    fabricCanonicalLocation("/fabric/configuration", q),
    "/fabric/workbench/commands?" + q,
  );
  assert.equal(
    fabricCanonicalLocation("/fabric/plan", q),
    "/fabric/workbench/plan?" + q,
  );
  q.set("configuration_view", "results");
  assert.equal(
    fabricDestination("configuration", q),
    "/fabric/workbench/results?changeset=artifact&config_asset=ci&configuration_task=job",
  );
  assert.match(
    fabricDestination("configuration", params("config_tab=execution")),
    /^\/fabric\/workbench\/results/,
  );
});
test("canonical subroutes survive normalization without stripping device identity", () => {
  for (const view of ["plan", "commands", "results"]) {
    const path = `/fabric/workbench/${view}`;
    assert.equal(
      fabricCanonicalLocation(path, params("config_asset=ci")),
      path + "?config_asset=ci",
    );
  }
  assert.equal(
    fabricCanonicalLocation(
      "/fabric/workbench/results",
      params("config_tab=execution&configuration_view=results&config_asset=ci"),
    ),
    "/fabric/workbench/results?config_asset=ci",
  );
  assert.equal(
    fabricCanonicalLocation(
      "/fabric/workbench/commands",
      params("configuration_view=generate&configuration_task=job"),
    ),
    "/fabric/workbench/commands?configuration_view=generate&configuration_task=job",
  );
  assert.equal(
    fabricCanonicalLocation("/fabric/devices/ci", params()),
    "/fabric/devices/ci",
  );
  assert.equal(
    fabricCanonicalLocation("/fabric/devices", params("device=ci&task=job")),
    "/fabric/devices/ci?task=job",
  );
  assert.equal(
    fabricCanonicalLocation("/fabric/workbench", params()),
    "/fabric/workbench/plan",
  );
  assert.equal(
    fabricCanonicalLocation("/fabric/workbench/unknown", params()),
    "/fabric/workbench/plan",
  );
});
test("device links preserve exact return context and discard stale drawer state", () => {
  const path = fabricDeviceDestination(
    "ci-id",
    params("changeset=fixed&connection=old&device_view=ports"),
    "/fabric/workbench/commands?config_asset=ci-id",
  );
  const url = new URL(path, "http://keel.local");
  assert.equal(url.pathname, "/fabric/devices/ci-id");
  assert.equal(
    url.searchParams.get("return_to"),
    "/fabric/workbench/commands?config_asset=ci-id",
  );
  assert.equal(url.searchParams.get("changeset"), "fixed");
  assert.equal(url.searchParams.has("connection"), false);
  assert.equal(url.searchParams.has("device_view"), false);
  assert.equal(fabricSection(url.pathname, url.searchParams), "devices");
  assert.equal(
    fabricSection("/fabric/workbench/commands", params()),
    "configuration",
  );
});
