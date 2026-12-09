import i18n from "i18next";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Field } from "../admin/common";
import type { ModelType } from "./model-types";
import type { Revision } from "./catalog-api";

type Specification = components["schemas"]["CmdbModelSpecification"];
type ProfileField = {
  path: string;
  words: [string, string];
  scale?: number;
  unit?: string;
  options?: string[];
  numeric?: boolean;
};
const f = (
  path: string,
  zh: string,
  en: string,
  unit?: string,
  scale?: number,
): ProfileField => ({ path, words: [zh, en], unit, scale, numeric: !!unit });
const x = (
  key: string,
  zh: string,
  en: string,
  unit?: string,
  scale?: number,
) => f("extensions." + key, zh, en, unit, scale);
const p = (
  key: string,
  zh: string,
  en: string,
  unit?: string,
  scale?: number,
) => f("infrastructure." + key, zh, en, unit, scale);
const geometry = [
  f("u_height", "设备占用高度", "Device height", "U"),
  f("width_mm", "宽度", "Width", "mm"),
  f("depth_mm", "深度", "Depth", "mm"),
  f("height_mm", "外形高度", "Physical height", "mm"),
  f("weight_kg", "重量", "Weight", "kg"),
];
const power = [
  p("typical_power_w", "典型功耗", "Typical power", "W"),
  p("maximum_power_w", "最大功耗", "Maximum power", "W"),
  f("power_w", "功耗参考值", "Reference power", "W"),
  p("power_condition", "功耗适用条件", "Power conditions"),
];
const optic = [
  x("electrical_connector", "电接口封装", "Electrical form factor"),
  x("aggregate_speed_bps", "总标称速率", "Aggregate rated rate", "Gb/s", 1e9),
  x("optical_connector", "光接口", "Optical connector"),
  x("optical_port_count", "独立光口数", "Optical port count", "ports"),
  x(
    "per_optical_port_speed_bps",
    "每光口速率",
    "Per optical port rate",
    "Gb/s",
    1e9,
  ),
  x("fiber_mode", "光纤模式", "Fiber mode"),
  x("wavelength_nm", "波长", "Wavelength", "nm"),
  x("reach_m", "传输距离上限", "Maximum reach", "m"),
  x("reach_condition", "距离适用条件", "Reach conditions"),
  x("cooling_shell", "散热外形", "Cooling shell"),
  x("standard", "接口标准", "Standard"),
  x("protocols", "支持协议", "Supported protocols"),
];
const cable = [
  x("length_m", "标称长度", "Nominal length", "m"),
  x("connector_a", "A端接头", "Connector A"),
  x("connector_b", "B端接头", "Connector B"),
  x("cable_construction", "线缆构造", "Cable construction"),
  x("cable_topology", "连接结构", "Cable topology"),
  x("fiber_mode", "光纤模式", "Fiber mode"),
  x("fiber_count", "纤芯总数", "Fiber count", "fibers"),
  x("active_fiber_count", "有效纤芯数", "Active fibers", "fibers"),
  x("polarity", "极性", "Polarity"),
  x("jacket", "护套等级", "Jacket"),
  x("port_capability_notes", "等级与选型说明", "Grade and applicability notes"),
  x(
    "aggregate_speed_bps",
    "标称速率（有源／铜缆）",
    "Rated rate (active / copper)",
    "Gb/s",
    1e9,
  ),
  x("branch_count", "分支数", "Branch count", "branches"),
  x("branch_speed_bps", "每分支速率", "Per branch rate", "Gb/s", 1e9),
];
const adapter = [
  x("electrical_connector", "接口／封装", "Connector / form factor"),
  x("aggregate_speed_bps", "适配速率上限", "Adapter rated rate", "Gb/s", 1e9),
  x("protocols", "支持协议", "Supported protocols"),
  x("port_capability_notes", "端口与通道限制", "Port and lane restrictions"),
];
const supply = [
  p("input_voltage_min_v", "最小输入电压", "Minimum input voltage", "V"),
  p("input_voltage_max_v", "最大输入电压", "Maximum input voltage", "V"),
  p("phase_count", "相数", "Phases", "phases"),
  p("rated_power_va", "额定视在功率", "Rated apparent power", "VA"),
  p("output_power_w", "输出功率", "Output power", "W"),
  p("outlet_count", "插座数量", "Outlet count", "outlets"),
  p("outlet_type", "插座类型", "Outlet type"),
];
const gpu = [
  f("gpu_memory_bytes", "每GPU显存", "Memory per GPU", "GB", 1e9),
  f("gpu_form_factor", "GPU形态", "GPU form factor"),
  { ...f("mig_capable", "支持MIG", "MIG capable"), options: ["true", "false"] },
  x("memory_technology", "显存技术", "Memory technology"),
  x(
    "memory_bandwidth_bytes_per_second",
    "显存带宽",
    "Memory bandwidth",
    "TB/s",
    1e12,
  ),
];
const groups: Partial<Record<ModelType, ProfileField[]>> = {
  server: [
    ...geometry,
    x("cpu_model", "处理器型号", "CPU model"),
    x("system_memory_bytes", "系统内存", "System memory", "GB", 1e9),
    x(
      "gpu_memory_total_bytes",
      "系统GPU显存总量",
      "System GPU memory",
      "GB",
      1e9,
    ),
    x("cooling", "冷却方式", "Cooling"),
    ...power,
  ],
  switch: [
    p("switch_asic", "交换芯片", "Switch ASIC"),
    p("switch_capacity_bps", "交换容量", "Switch capacity", "Tb/s", 1e12),
    x("data_cage_count", "数据端口笼数量", "Data cage count", "cages"),
    x("logical_link_count", "逻辑链路容量", "Logical link capacity", "links"),
    p("airflow", "气流方向", "Airflow"),
    x("airflow", "型号气流规格", "Product airflow"),
    ...geometry,
    ...power,
  ],
  rack: [
    p("rack_height_u", "可用容量", "Usable capacity", "U"),
    ...geometry.filter((v) => v.path !== "u_height"),
    p("mounting_width_inches", "安装宽度", "Mounting width", "inch"),
    p("usable_depth_mm", "可用安装深度", "Usable depth", "mm"),
    p("rail_depth_min_mm", "最小导轨深度", "Minimum rail depth", "mm"),
    p("rail_depth_max_mm", "最大导轨深度", "Maximum rail depth", "mm"),
    p("static_load_kg", "静态承重", "Static load", "kg"),
    p("dynamic_load_kg", "动态承重", "Dynamic load", "kg"),
    x("maximum_device_depth_mm", "设备深度限制", "Device depth limit", "mm"),
  ],
  gpu: [...gpu, ...power],
  baseboard: [...geometry, ...power],
  rack_scale_system: [
    x("cooling", "冷却方式", "Cooling"),
    ...geometry,
    x("power_shelf_count", "电源框数量", "Power shelf count", "shelves"),
    x("power_redundancy", "供电冗余规格", "Power redundancy specification"),
    ...power,
  ],
  cable,
  optic: [...optic, p("maximum_power_w", "最大功耗", "Maximum power", "W")],
  adapter,
  dpu: [...adapter, ...geometry, ...power],
  nic: [
    ...adapter,
    x("pcie_generation", "PCIe代际", "PCIe generation"),
    x("pcie_lane_count", "PCIe通道数", "PCIe lanes", "lanes"),
  ],
  hca: [
    ...adapter,
    x("pcie_generation", "PCIe代际", "PCIe generation"),
    x("pcie_lane_count", "PCIe通道数", "PCIe lanes", "lanes"),
  ],
  pdu: supply,
  ups: [...supply, ...geometry],
  power_shelf: [
    x(
      "power_shelf_rated_output_w",
      "电源框额定输出",
      "Shelf rated output",
      "W",
    ),
    x("power_shelf_supply_count", "电源模块数量", "Supply count", "modules"),
    p("input_voltage_min_v", "最小输入电压", "Minimum input voltage", "V"),
    p("input_voltage_max_v", "最大输入电压", "Maximum input voltage", "V"),
    ...geometry,
    ...power,
  ],
  storage: [...geometry, ...power],
  psu: [
    p("input_voltage_min_v", "最小输入电压", "Minimum input voltage", "V"),
    p("input_voltage_max_v", "最大输入电压", "Maximum input voltage", "V"),
    x("power_supply_rated_output_w", "额定输出功率", "Rated output power", "W"),
    ...power,
  ],
  cpu: [
    x("cpu_model", "处理器型号", "CPU model"),
    x("cpu_socket", "插槽类型", "Socket"),
    x("cpu_core_count", "核心数量", "Core count", "cores"),
    x("cpu_thread_count", "线程数量", "Thread count", "threads"),
    x("cpu_base_clock_hz", "基础频率", "Base clock", "GHz", 1e9),
    x("tdp_w", "热设计功耗", "TDP", "W"),
  ],
  drive: [
    x("drive_media", "介质类型", "Media type"),
    x("storage_capacity_bytes", "容量", "Capacity", "TB", 1e12),
    x("storage_interface", "接口协议", "Storage interface"),
    x("form_factor", "外形规格", "Form factor"),
  ],
  storage_controller: [
    x("storage_interface", "接口协议", "Storage interface"),
    x("form_factor", "外形规格", "Form factor"),
    x("pcie_generation", "PCIe代际", "PCIe generation"),
    x("pcie_lane_count", "PCIe通道数", "PCIe lanes", "lanes"),
  ],
  nvswitch: [
    x("interconnect_generation", "互联代际", "Interconnect generation"),
    x("data_cage_count", "接口数量", "Interface count", "ports"),
    x(
      "aggregate_speed_bps",
      "互联标称速率",
      "Rated interconnect rate",
      "Tb/s",
      1e12,
    ),
    ...power,
  ],
  pcie_switch: [
    x("pcie_generation", "PCIe代际", "PCIe generation"),
    x("pcie_lane_count", "PCIe通道数", "PCIe lanes", "lanes"),
    ...power,
  ],
  fan: [
    x("fan_rpm", "标称转速", "Rated fan speed", "rpm"),
    x("airflow_cfm", "标称风量", "Rated airflow", "CFM"),
    ...geometry,
  ],
  board: [x("form_factor", "板卡形态", "Board form factor"), ...geometry],
  tray_module: [
    x("form_factor", "托盘类型", "Tray form factor"),
    ...geometry,
    ...power,
  ],
  patch_panel: [
    f("u_height", "设备占用高度", "Device height", "U"),
    x("data_cage_count", "适配端口数", "Adapter port count", "ports"),
    x("connector_a", "接口类型", "Connector"),
    ...geometry.slice(1),
  ],
  memory: [
    x("memory_capacity_bytes", "单条容量", "Module capacity", "GB", 1e9),
    x("memory_speed_mts", "传输速率", "Memory data rate", "MT/s"),
    x("form_factor", "模块形态", "Module form factor"),
    x("memory_technology", "内存技术", "Memory technology"),
    ...geometry,
  ],
};
const choices: Record<string, string[]> = {
  "extensions.fiber_mode": ["single_mode", "multimode"],
  "extensions.cable_topology": ["point_to_point", "splitter"],
  "extensions.cable_construction": [
    "passive_fiber",
    "passive_copper_dac",
    "active_optical_aoc",
  ],
  "extensions.cooling_shell": ["flat_top", "finned_top"],
  gpu_form_factor: ["sxm", "pcie", "other"],
};
const common = [
  x("manufacturer_part_number", "厂商料号", "Manufacturer part number"),
  x("legacy_opn", "订货型号", "Ordering part number"),
];
const words: Record<string, [string, string]> = {
  preset: [
    "从平台已发布型号复制配置",
    "Copy a published platform configuration",
  ],
  editor: ["型号配置编辑器", "Model configuration editor"],
  backToModel: ["返回型号详情", "Back to model"],
  keySpecs: ["关键规格", "Key specifications"],
  additional: ["其他已登记规格", "Additional specifications"],
  unknown: ["尚未提供", "Not provided"],
  more: ["展开其他规格", "Show additional specifications"],
  expected: ["预期组成", "Expected composition"],
  none: ["未填写关键规格", "Key specifications not yet provided"],
  allTypes: ["全部类型", "All types"],
  allManufacturers: ["全部厂商", "All manufacturers"],
  specifications: ["关键参数", "Key parameters"],
  basic: ["标准配置", "Standard configuration"],
  advanced: ["高级规格与扩展", "Advanced specifications"],
  structure: ["组件、槽位与端口模板", "Component, slot and port templates"],
  evidence: ["资料来源", "Source references"],
  optionalEvidence: [
    "可先保存草稿；填写来源后再提交审核与发布。",
    "Save a draft first; add source references before review and publication.",
  ],
  configurationName: ["首个配置名称", "Initial configuration name"],
  published: ["已发布", "Published"],
  allStates: ["全部状态", "All states"],
  reviewed: ["资料审核", "Source review"],
};
const labelKey = (field: ProfileField) =>
  field.path.replaceAll(".", "_") +
  "_" +
  field.words[1].replace(/[^a-zA-Z0-9]/g, "_");
const switchReference = [
  x("switch_asic_count", "交换 ASIC 数", "Switch ASIC count"),
  x("asic_capacity_bps", "单 ASIC 容量", "Capacity per ASIC", "Tb/s", 1e12),
  x("reference_portfolio_ports", "产品组合页端口口径", "Portfolio port view"),
  x("reference_platform_ports", "平台页端口口径", "Platform diagram port view"),
  x("hardware_port_inventory", "硬件接口构成", "Hardware interfaces"),
  x("switch_optics", "光学形态", "Switch optics"),
  x("cooling", "冷却方式", "Cooling"),
  x("supply_kind", "供电方式", "Power supply"),
  x("reference_ga_month", "参考文档 GA 月份", "GA month in reference"),
  x("reference_network_use", "参考架构用途", "Reference architecture use"),
];
const registeredFields = [
  ...switchReference,
  ...Object.values(groups).flatMap((v) => v || []),
  ...common,
];
for (const field of registeredFields) words[labelKey(field)] = field.words;
const nestedLabels: Record<string, [string, string]> = {
  condition: ["适用条件", "Condition"],
  power_w: ["功率（W）", "Power (W)"],
  basis: ["功率口径", "Power basis"],
  connector: ["接口", "Connector"],
  quantity: ["数量", "Quantity"],
  device_family: ["设备系列", "Device family"],
  software_context: ["软件／固件范围", "Software / firmware context"],
  restriction: ["适用限制", "Restrictions"],
  source_url: ["资料地址", "Source URL"],
};
const values: Record<string, [string, string]> = {
  pluggable: ["可插拔光模块", "Pluggable optics"],
  front_pluggable_with_backplane: ["前置可插拔光口与机柜背板", "Front pluggables and rack backplane"],
  single_asic_cpo: ["单 ASIC CPO", "Single-ASIC CPO"],
  multi_asic_cpo: ["多 ASIC CPO", "Multi-ASIC CPO"],
  air: ["风冷", "Air cooled"],
  liquid: ["液冷", "Liquid cooled"],
  primary_ethernet: ["主以太网交换平台", "Primary Ethernet switch"],
  border_leaf: ["边界 Leaf", "Border leaf"],
  oob_spine: ["带外 Spine", "OOB spine"],
  legacy_control_data_lake: ["现有控制面／数据湖接入", "Legacy control plane / data lake"],
  oob_management: ["带外管理", "Out-of-band management"],
  "passive copper DAC": ["无源铜缆（DAC）", "Passive copper DAC"],
  "active optical cable": ["有源光缆（AOC）", "Active optical cable"],
  "Cat6 UTP copper": ["Cat6 UTP铜缆", "Cat6 UTP copper"],
  modules: ["个", "modules"],
  fibers: ["芯", "fibers"],
  ports: ["个", "ports"],
  branches: ["支", "branches"],
  phases: ["相", "phases"],
  shelves: ["个", "shelves"],
  cages: ["个", "cages"],
  links: ["条", "links"],
  cores: ["核", "cores"],
  threads: ["线程", "threads"],
  lanes: ["通道", "lanes"],

  single_mode: ["单模", "Single-mode"],
  multimode: ["多模", "Multimode"],
  flat_top: ["平顶", "Flat-top"],
  finned_top: ["鳍片顶", "Finned-top"],
  point_to_point: ["点到点", "Point-to-point"],
  splitter: ["分支线", "Splitter"],
  passive_fiber: ["无源光纤", "Passive fiber"],
  passive_copper_dac: ["无源铜缆（DAC）", "Passive copper (DAC)"],
  active_optical_aoc: ["有源光缆（AOC）", "Active optical (AOC)"],
  cpu: ["CPU", "CPU"],
  gpu: ["GPU", "GPU"],
  memory: ["内存", "Memory"],
  nic: ["NIC", "NIC"],
  hca: ["HCA", "HCA"],
  dpu: ["DPU", "DPU"],
  nvswitch: ["NVSwitch", "NVSwitch"],
  psu: ["电源模块", "PSU"],
  tray_module: ["托盘组件", "Tray module"],
  drive: ["存储盘", "Drive"],
  board: ["板卡", "Board"],
};
for (const [i, locale] of ["zh-CN", "en"].entries())
  i18n.addResourceBundle(
    locale,
    "translation",
    {
      modelProfile: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[i]]),
      ),
      modelNested: Object.fromEntries(
        Object.entries(nestedLabels).map(([key, value]) => [key, value[i]]),
      ),
      modelValues: Object.fromEntries(
        Object.entries(values).map(([k, v]) => [k, v[i]]),
      ),
    },
    true,
    true,
  );
export function profileFields(
  type: ModelType,
  spec?: Specification,
): ProfileField[] {
  let fields = [...(groups[type] || geometry), ...common];
  if (type === "cable" && spec) {
    const ext = spec.extensions || {};
    if (ext.cable_construction === "passive_fiber")
      fields = fields.filter(
        (f) => f.path !== "extensions.aggregate_speed_bps",
      );
    if (ext.cable_topology !== "splitter" && ext.branch_count == null)
      fields = fields.filter((f) => !f.path.startsWith("extensions.branch_"));
  }
  return fields.map((f) => ({
    ...f,
    numeric: f.numeric || f.path === "extensions.pcie_generation",
    options: f.options || choices[f.path],
  }));
}
export function profileValue(spec: Specification, path: string): unknown {
  return path
    .split(".")
    .reduce<unknown>(
      (obj, key) =>
        obj && typeof obj === "object"
          ? (obj as Record<string, unknown>)[key]
          : undefined,
      spec,
    );
}
export function displayProfileValue(
  value: unknown,
  field?: ProfileField,
): string {
  if (value == null) return i18n.t("modelProfile.unknown");
  if (Array.isArray(value))
    return value.map((v) => displayProfileValue(v)).join(" · ");
  if (typeof value === "boolean")
    return i18n.t(value ? "catalog.yes" : "catalog.no");
  if (typeof value === "number")
    return (
      (value / (field?.scale || 1)).toLocaleString(undefined, {
        maximumFractionDigits: 3,
      }) +
      (field?.unit
        ? " " +
          i18n.t("modelValues." + field.unit, { defaultValue: field.unit })
        : "")
    );
  return i18n.t("modelValues." + value, { defaultValue: String(value) });
}
export function CatalogKeySpecs({
  type,
  spec,
}: {
  type: ModelType;
  spec?: Specification;
}) {
  const { t } = useTranslation();
  const fields = profileFields(type, spec)
    .filter((f) => profileValue(spec || {}, f.path) != null)
    .slice(0, 4);
  return fields.length ? (
    <div className="flex max-w-md flex-wrap gap-x-3 gap-y-1 text-xs leading-5">
      {fields.map((f) => (
        <span key={f.path}>
          <span className="mr-1 text-muted-foreground">
            {t("modelProfile." + labelKey(f))}
          </span>
          <span className="font-medium">
            {displayProfileValue(profileValue(spec || {}, f.path), f)}
          </span>
        </span>
      ))}
    </div>
  ) : (
    <span className="text-xs text-muted-foreground">
      {t("modelProfile.none")}
    </span>
  );
}
function DetailValue({ value }: { value: unknown }) {
  if (Array.isArray(value))
    return (
      <div className="space-y-2">
        {value.map((v, i) => (
          <div key={i}>
            <DetailValue value={v} />
          </div>
        ))}
      </div>
    );
  if (value && typeof value === "object")
    return (
      <dl className="space-y-2">
        {Object.entries(value).map(([k, v]) => (
          <div key={k}>
            <dt className="text-xs text-muted-foreground">
              {i18n.t("modelNested." + k, {
                defaultValue: k.replaceAll("_", " "),
              })}
            </dt>
            <dd className="mt-1 break-words text-sm">
              <DetailValue value={v} />
            </dd>
          </div>
        ))}
      </dl>
    );
  return <>{displayProfileValue(value)}</>;
}
export function ModelSpecification({
  type,
  data,
}: {
  type: ModelType;
  data: Revision;
}) {
  const { t } = useTranslation();
  const fields = profileFields(type, data.specification);
  if (type === "switch") {
    fields.push(...switchReference.filter(field => profileValue(data.specification, field.path) != null));
  }
  const known = new Set(fields.map((f) => f.path));
  const all = Object.entries(data.specification).flatMap(([k, v]) =>
    k === "extension_schema_id"
      ? []
      : k === "infrastructure" || k === "extensions"
        ? Object.entries(v || {})
            .filter(
              ([name]) =>
                !["schema_version", "category", "product_kind"].includes(name),
            )
            .map(([name, val]) => [k + "." + name, val] as const)
        : [[k, v] as const],
  );
  const extra = all.filter(([k]) => !known.has(k));
  const components = new Map<string, number>();
  for (const c of data.component_templates || [])
    components.set(
      c.component_type,
      (components.get(c.component_type) || 0) + c.quantity,
    );
  return (
    <div className="space-y-6">
      {components.size > 0 && (
        <section className="space-y-3">
          <h3 className="text-sm font-semibold">
            {t("modelProfile.expected")}
          </h3>
          <div className="flex flex-wrap gap-2">
            {[...components].map(([kind, n]) => (
              <Badge variant="secondary" key={kind}>
                {displayProfileValue(kind)}{" "}
                <span className="ml-2 font-mono">× {n}</span>
              </Badge>
            ))}
          </div>
        </section>
      )}
      <section className="rounded-xl border bg-surface">
        <h3 className="border-b px-5 py-4 text-sm font-semibold">
          {t("modelProfile.keySpecs")}
        </h3>
        <dl className="grid gap-x-8 gap-y-5 p-5 sm:grid-cols-2 xl:grid-cols-3">
          {fields.map((field) => (
            <div key={field.path}>
              <dt className="text-xs text-muted-foreground">
                {t("modelProfile." + labelKey(field))}
              </dt>
              <dd className="mt-1.5 break-words text-sm font-medium leading-6">
                {displayProfileValue(
                  profileValue(data.specification, field.path),
                  field,
                )}
              </dd>
            </div>
          ))}
        </dl>
      </section>
      {extra.length > 0 && (
        <details className="rounded-xl border bg-surface p-5">
          <summary className="cursor-pointer text-sm font-medium">
            {t("modelProfile.additional")}{" "}
            <span className="ml-2 text-muted-foreground">{extra.length}</span>
          </summary>
          <dl className="mt-5 grid gap-6 md:grid-cols-2">
            {extra.map(([key, value]) => (
              <div key={key}>
                <dt className="text-xs text-muted-foreground">
                  {registeredFields.find((f) => f.path === key)
                    ? t(
                        "modelProfile." +
                          labelKey(
                            registeredFields.find((f) => f.path === key)!,
                          ),
                      )
                    : t("modelProfile." + key.replaceAll(".", "_"), {
                        defaultValue: t(
                          "catalog.ext_" + key.split(".").at(-1),
                          {
                            defaultValue: key
                              .split(".")
                              .at(-1)!
                              .replaceAll("_", " "),
                          },
                        ),
                      })}
                </dt>
                <dd className="mt-2 text-sm">
                  <DetailValue value={value} />
                </dd>
              </div>
            ))}
          </dl>
        </details>
      )}
    </div>
  );
}
export function ModelProfileEditor({
  type,
  value,
  onChange,
}: {
  type: ModelType;
  value: Specification;
  onChange: (v: Specification) => void;
}) {
  const { t } = useTranslation();
  const update = (field: ProfileField, text: string) => {
    const next = structuredClone(value) as Record<string, unknown>;
    const parts = field.path.split(".");
    let obj = next;
    for (const part of parts.slice(0, -1)) {
      obj[part] ??= {};
      obj = obj[part] as Record<string, unknown>;
    }
    const key = parts.at(-1)!;
    if (text === "") delete obj[key];
    else
      obj[key] = field.path.endsWith("protocols")
        ? text
            .split(",")
            .map((v) => v.trim())
            .filter(Boolean)
        : field.path === "mig_capable"
          ? text === "true"
          : field.numeric
            ? Number(text) * (field.scale || 1)
            : text;
    onChange(next as Specification);
  };
  return (
    <section className="space-y-4">
      <h3 className="text-sm font-semibold">{t("modelProfile.keySpecs")}</h3>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {profileFields(type, value).map((field) => {
          const v = profileValue(value, field.path);
          const text =
            v == null
              ? ""
              : Array.isArray(v)
                ? v.join(", ")
                : typeof v === "number"
                  ? String(v / (field.scale || 1))
                  : String(v);
          const label =
            t("modelProfile." + labelKey(field)) +
            (field.unit
              ? " (" +
                i18n.t("modelValues." + field.unit, {
                  defaultValue: field.unit,
                }) +
                ")"
              : "");
          return (
            <Field key={field.path} label={label}>
              {field.path === "extensions.protocols" ? (
                <div className="flex flex-wrap gap-4 rounded-md border p-2.5">
                  {["Ethernet", "InfiniBand"].map((protocol) => (
                    <label
                      className="inline-flex items-center gap-2 text-sm"
                      key={protocol}
                    >
                      <Checkbox
                        checked={Array.isArray(v) && v.includes(protocol)}
                        onCheckedChange={(checked) => {
                          const next = Array.isArray(v)
                            ? v.filter((p) => p !== protocol)
                            : [];
                          if (checked) next.push(protocol);
                          update(field, next.join(","));
                        }}
                      />
                      {protocol}
                    </label>
                  ))}
                </div>
              ) : field.options ? (
                <Select
                  value={text || "unknown"}
                  onValueChange={(v) => update(field, v === "unknown" ? "" : v)}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="unknown">
                      {t("modelProfile.unknown")}
                    </SelectItem>
                    {[
                      ...new Set([...field.options, ...(text ? [text] : [])]),
                    ].map((v) => (
                      <SelectItem value={v} key={v}>
                        {field.path === "mig_capable"
                          ? v === "true"
                            ? t("catalog.yes")
                            : t("catalog.no")
                          : displayProfileValue(v)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              ) : (
                <Input
                  type={field.numeric ? "number" : "text"}
                  min={field.numeric ? 0 : undefined}
                  step={field.path === "u_height" ? "0.5" : "any"}
                  value={text}
                  placeholder={t("modelProfile.unknown")}
                  onChange={(e) => update(field, e.target.value)}
                />
              )}
            </Field>
          );
        })}
      </div>
    </section>
  );
}
