export function safeTopologyReturnTo(
  value: string | null,
  project: string,
): string | null {
  if (
    !value ||
    !value.startsWith(`/projects/${project}/`) ||
    value.includes("\\") ||
    /[\r\n]/.test(value)
  )
    return null;
  const url = new URL(value, "https://keel.invalid");
  return url.origin === "https://keel.invalid" &&
    url.pathname.startsWith(`/projects/${project}/`)
    ? url.pathname + url.search + url.hash
    : null;
}
export function topologySelection(params: URLSearchParams) {
  const id = params.get("selected");
  const kind = params.get("selected_kind") ?? "asset";
  return {
    id,
    kind,
    asset_id: kind === "asset" ? id : null,
    port_id: params.get("port"),
    cable_id: params.get("cable"),
    rack_id: params.get("rack"),
  } as const;
}

// 快照切换只改变查看范围。清除旧成员、游标、对象与Release，保留搜索和画布显示偏好。
export function topologySnapshotChange(
  params: URLSearchParams,
  revision: string,
) {
  const keys = [
    "cmdb_revision",
    "release",
    "release_id",
    "root",
    "scope",
    "network",
    "selected",
    "selected_kind",
    "owner",
    "asset",
    "rack",
    "port",
    "cable",
    "connection",
    "start_port",
    "end_port",
    "candidate",
    "bundle",
    "member",
    "member_root",
    "member_query_ref",
    "matrix_su",
    "matrix_plane",
    "matrix_rail",
    "row",
    "col",
    "group",
    "group_id",
    "global_rack",
    "global_cluster",
    "global_pod",
    "global_detail",
    "global_focus",
    "network_group",
    "atlas_plane",
    "atlas_pod",
    "atlas_unit",
    "atlas_neighbor",
    "atlas_neighbor_cursor",
    "atlas_peer_link_cursor",
    "atlas_rail",
    "atlas_focus",
    "graph_device",
    "network_asset",
    "network_tier",
    "bio_column",
    "bio_node",
    "bio_rack",
    "focus",
    "return_to",
    "fabric_delivery_id",
    "provision_delivery_id",
    "preferred_provision_delivery_id",
  ];
  for (const key of params.keys()) {
    if (
      key.endsWith("cursor") ||
      key.startsWith("nvl_") ||
      key.startsWith("global_rows_") ||
      key.startsWith("global_columns_")
    )
      keys.push(key);
  }
  return {
    ...Object.fromEntries(keys.map((key) => [key, null])),
    revision,
    stage: "planning",
  };
}
