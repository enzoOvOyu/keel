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
// 来源U坐标仅用于已明确规划刻度，不生成Placement或物理占用。
export function sourceAssemblyStart(node: RackNode) {
  const start = node.asset.source_details?.u_start;
  return node.asset.fact_state === "planned" && start != null && start >= 1
    ? start
    : undefined;
}

export function recordedRackPositions(
  nodes: RackNode[],
  rackId: string,
): RackNode[] {
  return nodes.filter(
    (node) =>
      node.asset.asset_type !== "rack_scale_system" &&
      (node.placement?.rack_id === rackId ||
        (!node.placement &&
          node.asset.source_details?.rack_id === rackId &&
          sourceAssemblyStart(node) != null)),
  );
}

export function assemblyTemplateFor(node: RackNode, root?: RackNode) {
  return root?.model?.assembly_templates?.find(
    (t) =>
      t.asset_type === node.asset.asset_type &&
      node.asset.parent_asset_id === root.asset.asset_id &&
      (node.asset.assembly_template_path === t.template_path ||
        node.asset.assembly_template_path?.startsWith(t.template_path + "/")),
  );
}

function expectedAssemblyHeight(
  node: RackNode,
  root?: RackNode,
  rackId?: string,
) {
  const exact =
    node.model?.specification.u_height ??
    assemblyTemplateFor(node, root)?.u_height;
  if (exact != null) return exact;

  const { asset } = node;
  // 已审核的托盘类型和同柜位置可引用唯一整柜模板的占高，装配关系仍独立确认。
  if (
    !rackId ||
    asset.source_details?.rack_id !== rackId ||
    asset.parent_asset_id ||
    asset.assembly_template_path ||
    !["compute_tray", "switch_tray", "power_shelf"].includes(asset.asset_type)
  )
    return undefined;
  const templates = root?.model?.assembly_templates?.filter(
    (t) => t.asset_type === asset.asset_type,
  );
  return templates?.length === 1 ? templates[0].u_height : undefined;
}

export function assemblyPosition(
  node: RackNode,
  heightU?: number | null,
  planned = false,
  root?: RackNode,
  templateRackId?: string,
) {
  const source =
    planned && node.asset.fact_state === "planned"
      ? node.asset.source_details
      : undefined;
  const position =
    node.placement ??
    (source
      ? {
          u_start: sourceAssemblyStart(node),
          u_height:
            source.u_height ??
            expectedAssemblyHeight(node, root, templateRackId),
        }
      : undefined);
  if (
    !position?.u_start ||
    !position.u_height ||
    position.u_height <= 0 ||
    position.u_start < 1 ||
    (heightU != null && position.u_start + position.u_height > heightU + 1)
  )
    return null;
  return { u_start: position.u_start, u_height: position.u_height };
}
export function assemblyGeometry(
  root: RackNode,
  members: RackNode[],
  {
    plannedHeightU,
    planning = false,
    rackHeightU,
    templateRackId,
  }: {
    plannedHeightU?: number | null;
    planning?: boolean;
    rackHeightU?: number | null;
    templateRackId?: string;
  } = {},
) {
  const spec = root.model?.specification;
  const modelHeightU = spec?.u_height;
  const plannedScale =
    planning &&
    (!!plannedHeightU || members.some((n) => sourceAssemblyStart(n) != null));
  const sourceHeightU = planning ? plannedHeightU : rackHeightU;
  const cabinetHeightU =
    sourceHeightU ?? (planning ? rackHeightU : plannedHeightU) ?? modelHeightU;
  // 历史快照可能只保留成员位置。标尺只到已知位置，不把该上界当成整柜柜高。
  const recordedExtent = planning
    ? members.reduce((max, n) => {
        const position = assemblyPosition(
          n,
          undefined,
          plannedScale,
          root,
          templateRackId,
        );
        const start = sourceAssemblyStart(n);
        return Math.max(
          max,
          position ? Math.ceil(position.u_start + position.u_height - 1) : 0,
          start ? Math.ceil(start) : 0,
        );
      }, 0)
    : 0;
  return {
    heightU: cabinetHeightU ?? (recordedExtent || undefined),
    partialScale: !cabinetHeightU && recordedExtent > 0,
    plannedScale,
    sourceScale: plannedHeightU != null && (planning || rackHeightU == null),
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
