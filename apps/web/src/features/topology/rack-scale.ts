import type { S } from "./query";
export type RackNode = S["TopologyNode"];
export function nvl72Systems(nodes: RackNode[]) {
  return nodes.filter(
    (n) =>
      n.asset.asset_type === "rack_scale_system" &&
      ["gb200", "gb300"].includes(
        n.model?.specification.infrastructure?.compute_platform ?? "",
      ),
  );
}
// 显式父链提供组成，不从名称或相邻设备推断成员。
export function assemblyMembers(nodes: RackNode[], root: string) {
  const children = new Map<string, RackNode[]>();
  for (const n of nodes) {
    const parent = n.asset.parent_asset_id;
    if (parent) children.set(parent, [...(children.get(parent) ?? []), n]);
  }
  const out: RackNode[] = [];
  const visit = (id: string) => {
    for (const child of children.get(id) ?? []) {
      out.push(child);
      visit(child.asset.asset_id);
    }
  };
  visit(root);
  // Source U may order the directory without asserting drawable placement.
  const orderU = (node: RackNode) =>
    node.placement?.u_start ?? node.asset.source_details?.u_start ?? Infinity;
  return out.sort(
    (a, b) =>
      orderU(a) - orderU(b) ||
      a.asset.display_name.localeCompare(b.asset.display_name, undefined, {
        numeric: true,
      }) ||
      a.asset.asset_id.localeCompare(b.asset.asset_id),
  );
}
export const assemblyOrder = [
  "compute_tray",
  "switch_tray",
  "power_shelf",
  "switch",
  "other",
];
export function assemblySections(nodes: RackNode[]) {
  const types = [...new Set(nodes.map((n) => n.asset.asset_type))];
  return types
    .sort((a, b) => {
      const rank = (k: string) => {
        const i = assemblyOrder.indexOf(k);
        return i < 0 ? assemblyOrder.length : i;
      };
      return rank(a) - rank(b) || a.localeCompare(b);
    })
    .map((kind) => ({
      kind,
      members: nodes.filter((n) => n.asset.asset_type === kind),
    }));
}
export function assemblyGeometry(root: RackNode, members: RackNode[]) {
  const spec = root.model?.specification;
  const heightU = spec?.u_height;
  const placed =
    !!heightU &&
    members.length > 0 &&
    members.every(
      (n) =>
        n.placement &&
        n.placement.u_start >= 1 &&
        n.placement.u_height > 0 &&
        n.placement.u_start + n.placement.u_height <= heightU + 1,
    );
  return {
    heightU,
    placed,
    width: spec?.width_mm,
    depth: spec?.depth_mm,
    height: spec?.height_mm,
  };
}

export function selectedAssemblyAsset(params: Pick<URLSearchParams, "get">) {
  return (params.get("selected_kind") ?? "asset") === "asset"
    ? params.get("selected")
    : (params.get("owner") ?? params.get("selected"));
}

// 小画布预览仍保留当前端口；完整分页列表由原详情组件展示。
export function assemblyPortPreview(
  ports: S["CmdbPort"][],
  selected?: string | null,
) {
  const current = ports.find((p) => p.port_id === selected);
  return current
    ? [current, ...ports.filter((p) => p.port_id !== current.port_id)].slice(
        0,
        4,
      )
    : ports.slice(0, 4);
}

export function assemblyConnectionSides(
  connection: S["TopologyConnectionMember"],
  selected: string,
  memberIds: Set<string>,
) {
  const sides = ["a", "b"] as const;
  const localSide =
    sides.find(
      (side) =>
        connection[`asset_${side}`]?.asset_id === selected &&
        memberIds.has(selected),
    ) ??
    sides.find((side) =>
      memberIds.has(connection[`asset_${side}`]?.asset_id ?? ""),
    );
  if (!localSide) return null;
  const otherSide = localSide === "a" ? "b" : "a";
  return {
    local: connection[`asset_${localSide}`],
    other: connection[`asset_${otherSide}`],
    remotePort: connection[`endpoint_${otherSide}`],
    remoteLocation: connection[`location_${otherSide}`],
  };
}

export function assemblyExpectedGPUs(root: RackNode) {
  const templates = root.model?.component_templates?.filter(
    (t) => t.component_type === "gpu",
  );
  return templates?.length
    ? templates.reduce((n, t) => n + t.quantity, 0)
    : (root.expected_gpu_count ?? null);
}

export function assemblyProjectionWidth(
  geometry: ReturnType<typeof assemblyGeometry>,
  frameHeight: number,
  section: boolean,
) {
  const dimension = section ? geometry.depth : geometry.width;
  return dimension && geometry.height
    ? (frameHeight * dimension) / geometry.height
    : 284;
}
