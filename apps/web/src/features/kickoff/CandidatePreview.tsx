import { Cable, Server, MapPin, FileText } from "lucide-react";
import type { components } from "@keel/api-client/schema";

type Candidate = components["schemas"]["KickoffCandidate"];
type Words = (zh: string, en: string) => string;

const scalar = (value: unknown): string | undefined =>
  typeof value === "string" && value.trim()
    ? value
    : typeof value === "number" || typeof value === "boolean"
      ? String(value)
      : undefined;

export const candidateModelRevisionId = (c: Candidate) =>
  c.model_revision_id || c.model_enrichment?.model_revision.model_revision_id;

export function candidateName(candidate: Candidate) {
  const a = candidate.content.attributes;
  const engineering = a.engineering as Record<string, unknown> | undefined;
  return (
    scalar(a.display_name) ||
    scalar(a.serial_number) ||
    (a.endpoint_a && a.endpoint_b
      ? `${a.endpoint_a} ↔ ${a.endpoint_b}`
      : undefined) ||
    scalar(a.source_note) ||
    scalar(engineering?.["power.device_name"]) ||
    scalar(engineering?.["power.device_asset_number"]) ||
    scalar(engineering?.["location.rack"]) ||
    scalar(engineering?.["location.layout_grid_label"]) ||
    scalar(engineering?.["route.reference"]) ||
    scalar(engineering?.["device.model"]) ||
    scalar(engineering?.["material.model"]) ||
    "—"
  );
}

export function candidateType(candidate: Candidate, w: Words) {
  const a = candidate.content.attributes;
  const labels: Record<string, [string, string]> = {
    power_wiring: ["供电接线规划", "Power wiring plan"],
    rack_power: ["机柜供电", "Rack power"],
    equipment_power: ["设备功率", "Equipment power"],
    power_summary: ["电力汇总", "Power summary"],
    rack_layout: ["机柜布局", "Rack layout"],
    rack_grid: ["机柜点位", "Rack grid position"],
    rack_elevation: ["机柜立面", "Rack elevation"],
    rack_planning_scale: ["机柜规划", "Rack planning"],
    grid_parameter: ["布局参数", "Layout parameter"],
    equipment_dimensions: ["设备尺寸", "Equipment dimensions"],
    distance_diagram_labels: ["距离图标注", "Distance diagram label"],
    route_estimate: ["走线估算", "Route estimate"],
    special_route_estimates: ["特殊走线估算", "Special route estimate"],
    cable_plan: ["线缆规格规划", "Cable specification plan"],
    cable_workload: ["线缆用量", "Cable quantity"],
    material_bill: ["物料清单", "Bill of materials"],
    spare_cable: ["备线", "Spare cabling"],
    connection_reference: ["端接方案参考", "Connection reference"],
    server: ["服务器", "Server"],
    switch: ["交换机", "Switch"],
    rack: ["机柜", "Rack"],
    storage: ["存储设备", "Storage"],
    management_server: ["管理服务器", "Management server"],
    pdu: ["PDU", "PDU"],
    ups: ["UPS", "UPS"],
    power_shelf: ["电源框", "Power shelf"],
    cable: ["线缆", "Cable"],
    gpu: ["GPU", "GPU"],
    nic: ["网卡", "NIC"],
    hca: ["HCA", "HCA"],
    physical_connection: ["端接关系", "Connection"],
    rack_placement: ["机柜落位", "Placement"],
    interface: ["接口", "Interface"],
    port: ["端口", "Port"],
    ip_assignment: ["IP 规划", "IP plan"],
    material_summary: ["物料参考", "Material reference"],
    engineering_evidence: ["工程参考", "Engineering reference"],
    device: ["设备", "Device"],
  };
  const declared = (a.engineering as Record<string, unknown> | undefined)?.[
    "source.record_kind"
  ];
  const key = String(
    (declared && labels[String(declared)] ? declared : undefined) ||
      a.asset_type ||
      candidate.content.entity_type,
  );
  return labels[key] ? w(...labels[key]) : key;
}

// 只适配服务端已有候选、差异和型号快照，不从设备名推断位置或生成工程事实。
export function CandidateIdentity({
  candidate: c,
  w,
}: {
  candidate: Candidate;
  w: Words;
}) {
  const a = c.content.attributes;
  const engineering = a.engineering as Record<string, unknown> | undefined;
  const isCable = c.content.entity_type === "physical_connection";
  const Icon = isCable
    ? Cable
    : c.content.entity_type === "rack_placement"
      ? MapPin
      : c.content.entity_type === "device"
        ? Server
        : FileText;
  const id = c.result_ci_id || c.target_ci_id;
  return (
    <div className="flex gap-2.5">
      <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
      <div className="min-w-0 space-y-1.5">
        {isCable ? (
          <div className="space-y-1">
            {(["a", "b"] as const).map((side) => {
              const device = scalar(a[`endpoint_${side}_device`]);
              const port = scalar(a[`endpoint_${side}_port`]);
              const slot = scalar(engineering?.[`endpoint_${side}.slot`]);
              const channel = scalar(
                engineering?.[`endpoint_${side}.breakout_channel`],
              );
              return (
                <div key={side} className="flex items-start gap-2">
                  <span className="mt-0.5 text-xs font-medium text-muted-foreground">
                    {side.toUpperCase()}
                  </span>
                  <span className="min-w-0 break-words font-medium leading-5">
                    {device ||
                      scalar(a[`endpoint_${side}`]) ||
                      w("端点未提供", "Endpoint missing")}
                    {device && port && (
                      <span className="ml-1.5 inline-block rounded bg-muted px-1.5 font-mono text-xs font-normal">
                        {port}
                      </span>
                    )}
                    {(slot || channel) && (
                      <span className="block text-xs font-normal text-muted-foreground">
                        {[
                          slot && w(`槽位 ${slot}`, `Slot ${slot}`),
                          channel &&
                            w(`分支 ${channel}`, `Breakout ${channel}`),
                        ]
                          .filter(Boolean)
                          .join(" · ")}
                      </span>
                    )}
                  </span>
                </div>
              );
            })}
          </div>
        ) : (
          <p className="break-all font-medium leading-5">{candidateName(c)}</p>
        )}
        <p className="text-xs text-muted-foreground">{candidateType(c, w)}</p>
        {id && (
          <p
            className="break-all font-mono text-[11px] text-muted-foreground"
            title={id}
          >
            CI · {id}
          </p>
        )}
      </div>
    </div>
  );
}

export function CandidateFields({
  candidate: c,
  w,
}: {
  candidate: Candidate;
  w: Words;
}) {
  const a = c.content.attributes;
  const engineering = (a.engineering || {}) as Record<string, unknown>;
  const proposed = new Map(
    c.diff?.map((d) => [d.field_path, d.proposed_value]),
  );
  const read = (...keys: string[]) => {
    for (const key of keys) {
      const v =
        scalar(proposed.get(key)) ?? scalar(a[key]) ?? scalar(engineering[key]);
      if (v !== undefined) return v;
    }
  };
  const fields: [string, string | undefined][] = [];
  const field = (zh: string, en: string, ...keys: string[]) =>
    fields.push([w(zh, en), read(...keys)]);
  const entity = c.content.entity_type;
  const sourceKind = String(engineering["source.record_kind"] || "");
  if (entity === "physical_connection") {
    field(
      "线缆型号",
      "Cable model",
      "cable_model",
      "cable.model",
      "model_name",
    );
    field("介质", "Medium", "medium", "cable.media", "cable.medium");
    field(
      "线缆类型",
      "Cable type",
      "cable.reported_type",
      "cable_type",
      "cable.type",
    );
    const length = Number(read("length_mm"));
    if (length > 0)
      fields.push([w("线缆长度", "Cable length"), `${length / 1000} m`]);
    else
      field(
        "长度（原表）",
        "Length (source)",
        "length",
        "cable_length",
        "cable.length",
      );
    field("网络平面", "Network plane", "network.plane_label");
    field("规划速率", "Planned rate", "cable.speed");
    field("A 端模块", "A optic", "endpoint_a.module.model");
    field("B 端模块", "B optic", "endpoint_b.module.model");
    field("A 端标签", "A label", "endpoint_a.label");
    field("B 端标签", "B label", "endpoint_b.label");
  } else if (entity === "device" || entity === "rack_placement") {
    field("型号", "Model", "model_name", "device.model");
    field("序列号", "Serial number", "serial_number", "device.serial_number");
    field("机柜", "Rack", "rack_name", "location.rack");
    field("起始 U", "Start U", "u_start", "location.u_start");
    field("高度（U）", "Height (U)", "u_height", "location.u_height");
    field("安装面", "Face", "face", "mounting_face");
    field("角色", "Role", "device_role", "role", "device.role");
    field("管理 IP", "Management IP", "network.management_ip");
    field("Loopback IP", "Loopback IP", "network.loopback_ip");
    const roles = a.engineering_roles as
      { roles?: unknown[]; basis?: string } | undefined;
    if (!read("device_role", "role", "device.role") && roles?.roles?.length) {
      fields.push([
        roles.basis?.includes("inferred")
          ? w("候选角色", "Proposed role")
          : w("角色", "Role"),
        roles.roles.map(scalar).filter(Boolean).join(" · "),
      ]);
    }
    field(
      "厂商",
      "Manufacturer",
      "manufacturer_name",
      "manufacturer",
      "device.manufacturer",
    );
  } else if (["port", "interface", "ip_assignment"].includes(entity)) {
    field("设备", "Device", "device_name", "hostname", "device.name");
    field(
      "接口 / 端口",
      "Interface / port",
      "port_name",
      "interface_name",
      "interface.name",
    );
    field("IP 地址", "IP address", "ip_address", "address", "ip.address");
    field("子网", "Subnet", "subnet", "cidr", "ip.subnet");
    field("MAC", "MAC", "mac_address", "mac");
    field("端口类型", "Port kind", "port_kind", "interface_kind");
    field("连接器", "Connector", "connector", "connector_type");
    if (Array.isArray(a.supported_speed_bps)) {
      fields.push([
        w("支持速率（bps）", "Supported speeds (bps)"),
        (a.supported_speed_bps as unknown[])
          .map(scalar)
          .filter(Boolean)
          .join(" / "),
      ]);
    }
  } else if (sourceKind === "power_wiring") {
    field("机柜", "Rack", "location.rack");
    field("起始 U", "Start U", "location.u_start");
    field("电源槽位", "PSU slot", "power.psu_slot");
    field("配电单元", "PDU", "power.pdu");
    field("插孔", "Outlet", "power.outlet");
    field("回路", "Circuit", "power.circuit");
    field("相位", "Phase", "power.phase");
  } else if (
    ["rack_power", "equipment_power", "power_summary"].includes(sourceKind)
  ) {
    field("机柜", "Rack", "location.rack");
    field("设备型号", "Equipment model", "device.model");
    field(
      "单台规划功率（kW）",
      "Planned power per unit (kW)",
      "power.planned_unit_load",
    );
    field("规划负载（kW）", "Planned load (kW)", "power.planned_load");
    field("容量（kW）", "Capacity (kW)", "power.capacity");
    field("余量（kW）", "Headroom (kW)", "power.headroom");
    field("统计项", "Metric", "power.metric");
    field("统计值（kW）", "Value (kW)", "power.value");
  } else if (
    ["cable_plan", "route_estimate", "special_route_estimates"].includes(
      sourceKind,
    )
  ) {
    field("A 端点位", "A-side location", "route.from");
    field("B 端点位", "B-side location", "route.to");
    field("网络平面", "Network plane", "network.plane_label");
    field("路径估算长度", "Estimated route length", "route.estimated_length");
    field("计划采购线长", "Planned cable length", "material.length");
    field("线缆型号", "Cable model", "material.model");
    field("规划速率", "Planned rate", "cable.speed");
    field("数量", "Quantity", "material.quantity");
  } else if (sourceKind === "equipment_dimensions") {
    field("设备高度（U）", "Equipment height (U)", "location.u_height");
    field("数量", "Quantity", "material.quantity");
  } else if (sourceKind === "grid_parameter") {
    field("参数", "Parameter", "layout.parameter");
    field("值", "Value", "layout.value");
  } else if (
    ["rack_layout", "rack_grid", "rack_elevation"].includes(sourceKind)
  ) {
    field("机柜", "Rack", "location.rack");
    field("图中位置", "Grid position", "location.layout_grid_label");
    field("图上设备", "Equipment label", "location.layout_device_label");
    field("图上行", "Grid row", "location.grid_row");
    field("图上列", "Grid column", "location.grid_column");
    field("U 位标记", "U position label", "location.layout_u_anchor");
  } else if (["spare_cable", "connection_reference"].includes(sourceKind)) {
    field(
      "A 端设备",
      "A-side device",
      "endpoint_a.device_label",
      "endpoint_a.device",
    );
    field(
      "Z 端设备",
      "Z-side device",
      "endpoint_b.device_label",
      "endpoint_b.device",
    );
    field("A 端备线号", "A-side spare ID", "endpoint_a.spare_line_number");
    field("Z 端备线号", "Z-side spare ID", "endpoint_b.spare_line_number");
    field("线长（原文）", "Length (source)", "cable.length");
  } else {
    field("内容", "Content", "source_note", "description");
    field("物料型号", "Material model", "material.model", "model_name");
    field("数量", "Quantity", "quantity", "material.quantity");
    field("单位", "Unit", "unit", "material.unit");
    field("线缆规格长度", "Cable specification length", "material.length");
    field(
      "含备件需求",
      "Quantity with spares",
      "material.quantity_with_spares",
    );
  }
  const visible = fields.filter(([, v]) => v !== undefined && v !== "/");
  const matched = c.model_enrichment?.model_revision;
  return (
    <div className="space-y-2">
      {visible.length ? (
        <dl className="grid grid-cols-2 gap-x-5 gap-y-1.5">
          {visible.map(([label, v]) => (
            <div key={label} className="min-w-0 text-xs leading-5">
              <dt className="inline text-muted-foreground">
                {label} <span aria-hidden>· </span>
              </dt>
              <dd className="inline break-words text-foreground">{v}</dd>
            </div>
          ))}
        </dl>
      ) : (
        <p className="text-xs text-muted-foreground">
          {w(
            "暂无可展示的工程字段，打开详情查看原文。",
            "No engineering fields available. Open details to inspect the source.",
          )}
        </p>
      )}
      {matched && (
        <p className="text-xs text-primary">
          {w("已关联型号配置", "Model configuration linked")} ·{" "}
          {w("预期规格", "Expected specifications")}
        </p>
      )}
      {c.rule_results.some(
        (r) =>
          r.rule_id === "NAMING_INFERENCE_CONFIRMATION_REQUIRED" &&
          r.status !== "pass",
      ) && (
        <p className="text-xs text-warning">
          {w(
            "位置含命名推断，待批量确认",
            "Location includes name-derived values awaiting confirmation",
          )}
        </p>
      )}
    </div>
  );
}
