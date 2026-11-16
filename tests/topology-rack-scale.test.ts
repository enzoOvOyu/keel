import { test } from "node:test";
import assert from "node:assert/strict";
import {
  nvl72Systems,
  assemblyMembers,
  assemblyGeometry,
  type RackNode,
} from "../apps/web/src/features/topology/rack-scale.ts";
const node = (id: string, kind: string, parent?: string, platform?: string) =>
  ({
    asset: {
      asset_id: id,
      asset_type: kind,
      parent_asset_id: parent,
      display_name: id,
      assembly_template_path: id,
    },
    model: platform
      ? {
          specification: {
            infrastructure: { compute_platform: platform },
            u_height: 48,
            width_mm: 600,
            depth_mm: 1068,
            height_mm: 2236,
          },
        }
      : undefined,
    placement: null,
  }) as unknown as RackNode;
test("NVL display requires canonical system type and platform; names cannot activate it", () => {
  const rows = [
    node("GB300 NVL72", "server", undefined, "gb300"),
    node("rack", "rack"),
    node("system", "rack_scale_system", undefined, "gb300"),
    node("H200", "rack_scale_system", undefined, "h200"),
  ];
  assert.deepEqual(
    nvl72Systems(rows).map((n) => n.asset.asset_id),
    ["system"],
  );
});
test("Composition follows explicit parent IDs and leaves unknown U positions unknown", () => {
  const root = node("system", "rack_scale_system", undefined, "gb200"),
    a = node("tray2", "compute_tray", "system"),
    b = node("tray1", "switch_tray", "system"),
    nested = node("child", "other", "tray1"),
    other = node("system-tray3", "compute_tray", "another-system");
  const rows = assemblyMembers([root, a, b, nested, other], "system");
  assert.equal(rows.length, 3);
  assert(!rows.includes(other));
  assert.equal(assemblyGeometry(root, rows).placed, false);
  assert(rows.every((n) => n.placement === null));
  const placed = rows.map(
    (n, i) =>
      ({ ...n, placement: { u_start: i + 1, u_height: 1 } }) as RackNode,
  );
  assert.equal(assemblyGeometry(root, placed).placed, true);
  assert.equal(
    assemblyGeometry(root, [
      ...placed,
      { ...a, placement: { u_start: 49, u_height: 1 } } as RackNode,
    ]).placed,
    false,
  );
});
