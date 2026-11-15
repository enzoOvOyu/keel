import type { components } from "@keel/api-client/schema";
export type ModelType = components["schemas"]["CmdbModelType"];
export const modelTypes: ModelType[] = [
  "server",
  "switch",
  "rack",
  "gpu",
  "baseboard",
  "rack_scale_system",
  "pdu",
  "ups",
  "storage",
  "cable",
  "optic",
  "adapter",
  "power_shelf",
  "patch_panel",
  "cpu",
  "memory",
  "nic",
  "hca",
  "dpu",
  "nvswitch",
  "pcie_switch",
  "drive",
  "storage_controller",
  "psu",
  "fan",
  "board",
  "tray_module",
  "other",
];
export const modelScope = (type: ModelType) =>
  (
    ({
      server: "server_system",
      gpu: "gpu_component",
      switch: "switch_system",
    }) as Record<string, string>
  )[type] || type;
export const modelTypeLabel: Record<ModelType, [string, string]> = {
  server: ["服务器", "Server"],
  switch: ["交换机", "Switch"],
  rack: ["机柜", "Rack"],
  gpu: ["GPU 组件", "GPU component"],
  baseboard: ["GPU 基板", "GPU baseboard"],
  rack_scale_system: ["机柜级系统", "Rack-scale system"],
  pdu: ["配电单元", "PDU"],
  ups: ["不间断电源", "UPS"],
  storage: ["存储设备", "Storage"],
  cable: ["线缆", "Cable"],
  optic: ["光模块", "Optical transceiver"],
  adapter: ["接口转接器", "Adapter"],
  power_shelf: ["电源框", "Power shelf"],
  patch_panel: ["配线架", "Patch panel"],
  cpu: ["CPU", "CPU"],
  memory: ["内存（DIMM）", "Memory (DIMM)"],
  nic: ["网卡（NIC）", "NIC"],
  hca: ["主机通道适配器（HCA）", "HCA"],
  dpu: ["数据处理器（DPU）", "DPU"],
  nvswitch: ["NVSwitch 组件", "NVSwitch component"],
  pcie_switch: ["PCIe 交换组件", "PCIe switch"],
  drive: ["存储盘", "Drive"],
  storage_controller: ["存储控制器", "Storage controller"],
  psu: ["电源模块（PSU）", "PSU"],
  fan: ["风扇模块", "Fan"],
  board: ["板卡", "Board"],
  tray_module: ["托盘组件", "Tray module"],
  other: ["其他设备／组件", "Other device/component"],
};

// Existing typed infrastructure profiles cover enclosure/power geometry. Product
// classification is always model_type; interconnect details use governed specs.
export function infrastructureCategory(
  type: ModelType,
): components["schemas"]["CmdbInfrastructureProfile"]["category"] {
  switch (type) {
    case "storage":
    case "cable":
    case "optic":
    case "adapter":
    case "power_shelf":
    case "patch_panel":
    case "cpu":
    case "memory":
    case "nic":
    case "hca":
    case "dpu":
    case "nvswitch":
    case "pcie_switch":
    case "drive":
    case "storage_controller":
    case "psu":
    case "fan":
    case "board":
    case "tray_module":
      return "other";
    default:
      return type;
  }
}
