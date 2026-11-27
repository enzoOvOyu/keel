import type { S } from "./query";
type Plane = S["TopologyAtlasPlane"];
const names: Record<Plane["network_kind"], [string, string]> = {
  compute: ["GPU 计算", "Compute"],
  cpu: ["CPU 网络", "CPU network"],
  storage: ["存储", "Storage"],
  storage_shared: ["存储与带内共网", "Shared storage / in-band"],
  inband: ["带内管理", "In-band management"],
  oob: ["带外管理", "Out-of-band management"],
  ethernet: ["Ethernet", "Ethernet"],
  infiniband: ["InfiniBand", "InfiniBand"],
  nvlink: ["NVLink", "NVLink"],
  other: ["其他网络", "Other network"],
  unclassified: ["未分类", "Unclassified"],
};

export function atlasName(plane: Plane, c: (zh: string, en: string) => string) {
  if (plane.fabric_id || plane.plane) {
    const label =
      plane.plane === "A" || plane.plane === "B"
        ? c(`${plane.plane} 面`, `Plane ${plane.plane}`)
        : c(...names[plane.network_kind]);
    const group = plane.fabric_id
      ? plane.label
      : plane.plane && plane.label !== plane.plane
        ? plane.label.slice(0, -(plane.plane.length + 3))
        : "";
    return group ? `${group} · ${label}` : label;
  }
  return [
    "cpu",
    "compute",
    "ethernet",
    "infiniband",
    "nvlink",
    "storage",
    "storage_shared",
    "inband",
    "oob",
    "unclassified",
  ].includes(plane.network_kind)
    ? c(...names[plane.network_kind])
    : plane.label;
}

export function atlasTechnology(technology: string) {
  return (
    (
      {
        ethernet: "Ethernet",
        infiniband: "InfiniBand",
        nvlink: "NVLink",
      } as Record<string, string>
    )[technology] ?? technology
  );
}
