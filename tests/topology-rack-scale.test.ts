import { test } from "node:test";
import assert from "node:assert/strict";
import { topologySnapshotChange } from "../apps/web/src/features/topology/state-model.ts";
import {
  nvl72Systems,
  assemblyMembers,
  assemblyGeometry,
  assemblyPosition,
  recordedRackPositions,
  assemblyProjectionWidth,
  selectedAssemblyAsset,
  assemblyPortPreview,
  assemblyConnectionSides,
  assemblyExpectedGPUs,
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
  assert(rows.every((n) => assemblyPosition(n, 48) === null));
  const placed = rows.map(
    (n, i) =>
      ({ ...n, placement: { u_start: i + 1, u_height: 1 } }) as RackNode,
  );
  assert(placed.every((n) => assemblyPosition(n, 48) !== null));
  assert.equal(
    assemblyPosition(
      { ...placed[0], placement: { ...placed[0].placement!, u_start: 49 } },
      48,
    ),
    null,
  );
});

test("Explicit asset selection wins over an old port owner; port and Cable selections retain owner", () => {
  const q = new URLSearchParams(
    "selected=tray2&owner=tray1&selected_kind=asset",
  );
  assert.equal(selectedAssemblyAsset(q), "tray2");
  q.set("selected_kind", "port");
  q.set("selected", "port2");
  assert.equal(selectedAssemblyAsset(q), "tray1");
});
test("A selected port remains in the bounded canvas preview even past the first four", () => {
  const ports = Array.from({ length: 64 }, (_, i) => ({
    port_id: "p" + i,
    name: "port" + i,
  }));
  const preview = assemblyPortPreview(
    ports as Parameters<typeof assemblyPortPreview>[0],
    "p63",
  );
  assert.equal(preview.length, 4);
  assert.equal(preview[0].port_id, "p63");
  assert.equal(new Set(preview.map((x) => x.port_id)).size, 4);
});
test("Connection anchors follow the selected owner and preserve A/B recorded endpoint semantics", () => {
  const connection = {
    asset_a: { asset_id: "a" },
    asset_b: { asset_id: "b" },
    endpoint_a: { port_id: "pa" },
    endpoint_b: { port_id: "pb" },
  } as Parameters<typeof assemblyConnectionSides>[0];
  const sides = assemblyConnectionSides(connection, "b", new Set(["a", "b"]));
  assert.equal(sides?.local?.asset_id, "b");
  assert.equal(sides?.other?.asset_id, "a");
  assert.equal(sides?.remotePort?.port_id, "pa");
  assert.equal(assemblyConnectionSides(connection, "x", new Set(["x"])), null);
});
test("Missing GPU templates and invalid U heights remain unknown rather than zero or a valid placement", () => {
  const root = node("root", "rack_scale_system", undefined, "gb300");
  root.model!.component_templates = [];
  assert.equal(assemblyExpectedGPUs(root), null);
  root.expected_gpu_count = 72;
  assert.equal(assemblyExpectedGPUs(root), 72);
  const tray = {
    ...node("tray", "compute_tray", "root"),
    placement: { u_start: 1, u_height: -1 },
  } as RackNode;
  assert.equal(assemblyPosition(tray, 48), null);
});

test("Section projection uses depth, while front uses width; missing depth is not substituted by width", () => {
  const root = node("root", "rack_scale_system", undefined, "gb300");
  const geo = assemblyGeometry(root, []);
  assert.equal(assemblyProjectionWidth(geo, 2236, false), 600);
  assert.equal(assemblyProjectionWidth(geo, 2236, true), 1068);
  assert.equal(
    assemblyProjectionWidth({ ...geo, depth: undefined }, 2236, true),
    284,
  );
});

test("Source planning scale positions only explicit planned members and never creates physical placements", () => {
  const root = node("system", "rack_scale_system", undefined, "gb300");
  root.asset.fact_state = "planned";
  root.model!.specification.u_height = undefined;
  const tray = node("tray", "compute_tray", "system");
  tray.asset.fact_state = "planned";
  tray.asset.source_details = {
    entity_type: "device",
    u_start: 5,
    u_height: 2,
  };
  const unknown = node("unknown", "switch_tray", "system");
  const geo = assemblyGeometry(root, [tray, unknown], {
    plannedHeightU: 52,
    planning: true,
  });
  assert.equal(geo.heightU, 52);
  assert.equal(geo.plannedScale, true);
  assert.equal(geo.sourceScale, true);
  assert.deepEqual(assemblyPosition(tray, geo.heightU, geo.plannedScale), {
    u_start: 5,
    u_height: 2,
  });
  assert.equal(assemblyPosition(unknown, geo.heightU, geo.plannedScale), null);
  assert.equal(tray.placement, null);
  assert.equal(assemblyPosition(tray, 52, false), null);
  tray.asset.fact_state = "observed";
  assert.equal(assemblyPosition(tray, 52, true), null);
  tray.asset.fact_state = "planned";
  assert.equal(assemblyPosition(tray, 5, true), null);
});

test("Captured rack positions render independently of assembly and retain an unknown cabinet height", () => {
  const root = node("system", "rack_scale_system", undefined, "gb300");
  root.model!.specification.u_height = undefined;
  const sourcePosition = (
    id: string,
    rack_id: string,
    fact_state: "planned" | "observed",
  ) => ({
    ...node(id, "compute_tray").asset,
    fact_state,
    source_details: { entity_type: "device" as const, rack_id, u_start: 37 },
  });
  const tray = {
    ...node("local", "compute_tray"),
    asset: sourcePosition("local", "rack", "planned"),
  };
  const other = {
    ...tray,
    asset: sourcePosition("remote", "other-rack", "planned"),
  };
  const observed = {
    ...tray,
    asset: sourcePosition("observed", "rack", "observed"),
  };
  const moved = {
    ...tray,
    placement: { rack_id: "other-rack", u_start: 4, u_height: 1 },
  } as RackNode;
  const positioned = recordedRackPositions(
    [root, tray, other, observed, moved],
    "rack",
  );
  assert.deepEqual(positioned, [tray]);
  assert.deepEqual(assemblyMembers(positioned, "system"), []);
  assert.equal(assemblyPosition(tray, 52, true), null);
  const partial = assemblyGeometry(root, positioned, { planning: true });
  assert.equal(partial.heightU, 37);
  assert.equal(partial.partialScale, true);
  const registered = assemblyGeometry(root, positioned, {
    planning: true,
    rackHeightU: 48,
  });
  assert.equal(registered.heightU, 48);
  assert.equal(registered.partialScale, false);
  assert.equal(registered.sourceScale, false);
});

test("An identified tray in a single-system rack may use its pinned template height", () => {
  const root = node("system", "rack_scale_system", undefined, "gb300");
  root.model!.assembly_templates = [
    {
      template_path: "compute-trays",
      asset_type: "compute_tray",
      quantity: 18,
      u_height: 1,
    },
  ];
  const tray = node("tray", "compute_tray");
  tray.asset.assembly_template_path = undefined;
  tray.asset.fact_state = "planned";
  tray.asset.source_details = {
    entity_type: "device",
    rack_id: "rack",
    u_start: 23,
  };
  assert.equal(assemblyPosition(tray, 52, true, root), null);
  assert.equal(assemblyPosition(tray, 52, true, root, "other-rack"), null);
  assert.deepEqual(assemblyPosition(tray, 52, true, root, "rack"), {
    u_start: 23,
    u_height: 1,
  });
  assert.equal(tray.asset.parent_asset_id, undefined);
  assert.equal(tray.placement, null);
  tray.asset.source_details.u_height = 2;
  assert.deepEqual(assemblyPosition(tray, 52, true, root, "rack"), {
    u_start: 23,
    u_height: 2,
  });
  tray.asset.source_details.u_height = undefined;
  root.model!.assembly_templates.push({
    template_path: "alternate",
    asset_type: "compute_tray",
    quantity: 1,
    u_height: 2,
  });
  assert.equal(assemblyPosition(tray, 52, true, root, "rack"), null);
});

test("Planning height may use only the bound root's matching direct-member template", () => {
  const root = node("system", "rack_scale_system", undefined, "gb300");
  root.model!.assembly_templates = [
    {
      template_path: "compute-trays",
      asset_type: "compute_tray",
      quantity: 18,
      u_height: 1,
    },
  ];
  const tray = node("tray", "compute_tray", "system");
  tray.asset.fact_state = "planned";
  tray.asset.assembly_template_path = "compute-trays/source-member";
  tray.asset.source_details = { entity_type: "device", u_start: 33 };
  assert.deepEqual(assemblyPosition(tray, 52, true, root), {
    u_start: 33,
    u_height: 1,
  });
  tray.asset.assembly_template_path = "compute-trays-unrelated/source-member";
  assert.equal(assemblyPosition(tray, 52, true, root), null);
  tray.asset.assembly_template_path = "compute-trays/source-member";
  tray.asset.parent_asset_id = "other";
  assert.equal(assemblyPosition(tray, 52, true, root), null);
});

test("Snapshot switching clears NVL72 system, member and group references with their cursor", () => {
  const p = new URLSearchParams(
    "nvl_rack=old-rack&nvl_system_id=old-system&nvl_system=old-system:old-revision&nvl_owner=old-member&nvl_group=compute_pa&nvl_cursor=old-cursor",
  );
  const update = topologySnapshotChange(p, "new-revision");
  for (const key of p.keys()) assert.equal(update[key], null);
  assert.equal(update.revision, "new-revision");
  assert.equal(update.stage, "planning");
});
