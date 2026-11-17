import test from "node:test";
import assert from "node:assert/strict";
import {
  isManagementInterface,
  isLoopbackInterface,
  targetNos,
  collectedDevice,
} from "../apps/web/src/features/fabric/switchPresentation.ts";
test("management and loopback use registered interface semantics", () => {
  assert.equal(
    isManagementInterface({
      interface_kind: "ethernet",
      network_purpose: "management",
    }),
    true,
  );
  assert.equal(
    isManagementInterface({
      interface_kind: "management",
      network_purpose: "other",
    }),
    true,
  );
  assert.equal(
    isManagementInterface({
      interface_kind: "ethernet",
      network_purpose: "other",
    }),
    false,
  );
  assert.equal(
    isLoopbackInterface({
      interface_kind: "loopback",
      network_purpose: "other",
    }),
    true,
  );
  assert.equal(
    isLoopbackInterface({
      interface_kind: "ethernet",
      network_purpose: "other",
    }),
    false,
  );
});
test("Cumulus configuration compatibility does not invent an installation version", () => {
  assert.deepEqual(
    targetNos([
      { adapter: "cumulus-nvue-5.16.v1", nos_version_prefix: "5.16" },
      { adapter: "cumulus-nvue-5.16.v1", nos_version_prefix: "5.16" },
    ]),
    { name: "Cumulus Linux", versions: ["5.16"] },
  );
  assert.deepEqual(targetNos([]), { name: "", versions: [] });
});

test("NOS reads canonical direct outputs and legacy result by exact CI", () => {
  const target = {
    asset_id: "ci-a",
    status: "success",
    nos_name: "Cumulus Linux",
    nos_version: "5.16.0",
  };
  assert.equal(
    collectedDevice({ targets: [target] }, "ci-a")?.nos_version,
    "5.16.0",
  );
  assert.equal(
    collectedDevice({ result: { targets: [target] } }, "ci-a")?.nos_name,
    "Cumulus Linux",
  );
  assert.equal(collectedDevice({ targets: [target] }, "ci-b"), undefined);
  assert.equal(
    collectedDevice({ targets: [{ ...target, status: "failed" }] }, "ci-a"),
    undefined,
  );
});
