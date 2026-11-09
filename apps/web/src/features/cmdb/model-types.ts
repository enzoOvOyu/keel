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
  other: ["其他设备／组件", "Other device/component"],
};
