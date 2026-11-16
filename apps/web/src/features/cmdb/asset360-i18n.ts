import i18n from "i18next";
const words: Record<string, [string, string]> = {
  alias_serial_number: ["序列号", "Serial numbers"],
  alias_gpu_uuid: ["GPU UUID", "GPU UUID"],
  alias_mig_uuid: ["MIG UUID", "MIG UUID"],
  alias_pci_bdf: ["主机 PCI BDF", "Host-local PCI BDF"],
  alias_mac: ["MAC 地址", "MAC addresses"],
  alias_hostname: ["主机名", "Hostnames"],
  alias_dcgm_id: ["DCGM 运行时标识", "DCGM runtime identifiers"],
  unknownDevice: ["设备名称未登记", "Device name unavailable"],
  connection_verified: ["已核实", "Verified"],
  connection_unverified: ["无核验结论", "No verification result"],
  connection_rejected: ["核验未通过", "Verification rejected"],
  connection_conflict: ["存在冲突", "Conflict"],
  connection_unknown: ["核验信息未提供", "Verification unavailable"],
  openCable: ["查看线缆", "View cable"],
  openTopology: ["在 Topology 中查看", "Open in Topology"],
  tree: ["层级", "Hierarchy"],
  table: ["列表", "Table"],
  expand: ["展开子组件", "Expand components"],
  collapse: ["折叠子组件", "Collapse components"],
  treePage: [
    "按当前页已登记的父子关系展开；父组件不在本页时保留其归属名称。",
    "Hierarchy follows recorded relationships on this page; parent context is retained when the parent is on another page.",
  ],
};
for (const [lng, index] of [
  ["zh", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    lng,
    "translation",
    {
      cm360: Object.fromEntries(
        Object.entries(words).map(([key, values]) => [key, values[index]]),
      ),
    },
    true,
    true,
  );
