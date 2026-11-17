import test from "node:test";
import assert from "node:assert/strict";
import { commandModules } from "../apps/web/src/features/fabric/commandModules.ts";
test("module navigation follows actual edited lines, including noncontiguous commands", () => {
  const source =
    "# device commands\nnv set system hostname leaf01\nnv set interface swp1 link mtu 9216\nnv set qos roce mode lossless\nnv set interface swp2 link mtu 9216\nnv config apply --assume-yes";
  assert.deepEqual(
    commandModules(source).find((m) => m.domain === "port")?.lines,
    [3, 5],
  );
  assert.deepEqual(
    commandModules("nv show system\n" + source).find((m) => m.domain === "port")
      ?.lines,
    [4, 6],
  );
  assert.deepEqual(
    commandModules(source).find((m) => m.domain === "roce")?.lines,
    [4],
  );
});
test("comments are not commands and actual layer2 edits remain visible", () => {
  assert.deepEqual(commandModules("# nv set qos roce mode lossless\n\n"), []);
  assert.deepEqual(
    commandModules(
      "nv set interface bond0 bond member swp1\nnv set bridge domain br_default vlan 10",
    ).map((m) => [m.domain, m.lines]),
    [["layer2", [1, 2]]],
  );
});
test("IP and VRF interface commands have a dedicated address section", () => {
  const groups = commandModules(
    "nv set interface eth0 ipv4 address 192.0.2.10/24\nnv set interface lo type loopback\nnv set interface swp1 link mtu 9216",
  );
  assert.deepEqual(
    groups.find((v) => v.domain === "addressing")?.lines,
    [1, 2],
  );
  assert.deepEqual(groups.find((v) => v.domain === "port")?.lines, [3]);
});
