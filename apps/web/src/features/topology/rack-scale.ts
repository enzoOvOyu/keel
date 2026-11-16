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
  return out.sort(
    (a, b) =>
      (a.asset.assembly_template_path ?? "").localeCompare(
        b.asset.assembly_template_path ?? "",
        undefined,
        { numeric: true },
      ) || a.asset.asset_id.localeCompare(b.asset.asset_id),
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
