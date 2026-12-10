import type { components } from "@keel/api-client/schema";

type Issue = components["schemas"]["KickoffPlanningIssue"];
type Group = components["schemas"]["KickoffInteractiveDeviceGroup"];
type Copy = [string, string];
export type PlanningInputFocus =
  | "room"
  | "rack-layout"
  | "rack"
  | "devices"
  | "model"
  | "placement"
  | "network"
  | "requirements"
  | "customer-notes"
  | "power-reserve"
  | "cabling"
  | "site";
export type PlanningInputTarget = {
  focus: PlanningInputFocus;
  subject?: string;
};
type Tab = "room" | "devices" | "connections" | "cables";
type Rule = {
  tab: Tab;
  impact?: Copy;
  focus?: PlanningInputFocus;
  advisory?: true;
};

const sizing: Rule = {
  tab: "connections",
  focus: "devices",
  impact: [
    "缺少对应端接。核对该网络的交换机用途、角色、型号端口和数量，保存后重新生成。",
    "Some links are missing. Review switch purpose, role, model ports and quantity for this network, then regenerate.",
  ],
};
const modelPorts: Rule = {
  tab: "connections",
  focus: "model",
  impact: [
    "相关端接未完整生成。核对设备组所选型号配置中的端口用途、速率和拆分模式，再重新生成。",
    "Affected links are incomplete. Check port purposes, speeds and breakout modes in the selected model revision, then regenerate.",
  ],
};
const placement: Rule = {
  tab: "room",
  focus: "placement",
  impact: [
    "相关落位可能未满足限制。核对固定机柜、排、起始 U 位及客户限制，再重新生成。",
    "Some placements may not honor the constraint. Check fixed rack, row, start U and customer requirements, then regenerate.",
  ],
};
const room: Rule = {
  tab: "room",
  focus: "room",
  impact: [
    "调整机房布局、可用 U 位或供电容量，再重新生成。",
    "Adjust the room layout, available rack space or power capacity, then regenerate.",
  ],
};
const rack: Rule = {
  tab: "room",
  focus: "rack",
  impact: [
    "核对该柜的型号、可用 U 位和供电资料，再重新生成。",
    "Check the rack model, available U positions and supply data, then regenerate.",
  ],
};
const routes: Rule = {
  tab: "cables",
  focus: "room",
  impact: [
    "相关线缆长度尚未确定。补齐机柜间距、通道和桥架路径，再重新生成。",
    "Affected cable lengths are open. Complete rack spacing, aisles and tray routes, then regenerate.",
  ],
};
const network: Rule = {
  tab: "connections",
  focus: "network",
  impact: [
    "相关网络未完整生成。核对所需网络和计算网络技术，再重新生成。",
    "Affected networks are incomplete. Check required networks and compute technology, then regenerate.",
  ],
};

const rules: Record<string, Rule> = {
  MATERIAL_DEMAND_SHORTAGE: {
    tab: "cables",
    focus: "devices",
    impact: [
      "在设备需求的「线缆与光模块需求」核对该 SKU 的数量。方案用量超过录入数量时，该 SKU 没有备件。",
      "Review the SKU quantity under Cable and optic demand. A SKU with usage above entered demand has no spares.",
    ],
  },
  SITE_STORAGE_APPLIANCE_LINK_MISSING: modelPorts,
  SITE_STORAGE_APPLIANCE_MISSING: sizing,
  SITE_STORAGE_CLUSTER_SIZE: sizing,
  SITE_STORAGE_HOST_UNREACHABLE: {
    tab: "connections",
    focus: "site",
    impact: [
      "核对主机接入、存储交换机互联及阵列端口，再生成端到端路径。",
      "Review host access, switch interconnects and appliance ports, then regenerate the paths.",
    ],
  },
  SITE_STORAGE_HOST_PORT_MODE: {
    tab: "connections",
    focus: "site",
    impact: [
      "回到工程输入核对支持的存储口与对端要求。若允许单路径，可改用 1 个对端。双路径需要两个相容端口和两个可达的独立对端。",
      "Review the supported storage ports and peer requirement in Engineering Input. Choose one peer if a single path is acceptable. Dual paths need two compatible ports and two distinct reachable peers.",
    ],
  },
  SITE_STORAGE_CONCURRENT_CUT: {
    ...network,
    focus: "site",
    impact: [
      "核对并发读写目标、存储设备侧端口和独立对端，结合文件系统实测验收。",
      "Review concurrent read/write targets, appliance ports and peer diversity. Verify filesystem throughput separately.",
    ],
  },
  SITE_STORAGE_CONCURRENT_UNRESOLVED: {
    ...network,
    focus: "site",
    impact: [
      "补齐存储接入对端与容量后，再核对聚合读写目标。",
      "Confirm storage handoff peers and capacity to assess aggregate read and write demand.",
    ],
  },
  SITE_REQUIREMENT_SHARED_SU_CAPACITY: {
    ...network,
    impact: [
      "核对此平面的共享 Spine 或 Core 上联容量及跨 SU 超售目标。",
      "Review shared Spine or Core uplink capacity and the cross-SU oversubscription target.",
    ],
  },
  DUPLICATE_RACK: rack,
  U_OUT_OF_RANGE: rack,
  U_OVERLAP: rack,
  FEED_CONFLICT: rack,
  PDU_FEED_MISSING: rack,
  RACK_GEOMETRY_UNKNOWN: rack,
  FEED_BASELINE_UNKNOWN: rack,
  ROOM_LAYOUT_INVALID: room,
  ROOM_MODEL_GEOMETRY_UNKNOWN: room,
  ROOM_BOUNDS_EXCEEDED: room,
  ROOM_SPACING_UNKNOWN: {
    ...room,
    impact: [
      "布局仍可查看。补齐间距可获得精确跨柜布线长度。",
      "The layout is available. Complete clearances for precise inter-rack cable lengths.",
    ],
  },
  PLACEMENT_GAP: {
    ...room,
    impact: [
      "部分设备尚未落位。先核对柜内连续 U 位和供电容量，再检查设备组落位限制。",
      "Some devices are unplaced. Check contiguous rack space and power, then review device-group placement constraints.",
    ],
  },
  PLACEMENT_UNAVAILABLE: room,
  PLACEMENT_U_CAPACITY_GAP: placement,
  PLACEMENT_GROUP_DENSITY_LIMIT: placement,
  PLACEMENT_COMPUTE_PLANE_RACK_CONFLICT: placement,
  PLACEMENT_SUPPLY_LIMIT: rack,
  RACK_EXPANSION_RECOMMENDED: {
    tab: "room",
    focus: "rack-layout",
    impact: [
      "数量按当前待落位设备试排。请在机房布局确认新增柜位及可用供电，再重新生成。",
      "The count is based on a trial placement of the remaining equipment. Confirm space and power for the new cabinets, then regenerate.",
    ],
  },
  RACK_EXPANSION_SHARED_POWER_SHORTFALL: { tab: "room", focus: "room" },
  RACK_EXPANSION_SUPPLY_REQUIRED: { tab: "room", focus: "room" },
  DEVICE_HEIGHT_UNKNOWN: { ...modelPorts, tab: "room" },
  DEVICE_DEPTH_EXCEEDS_RACK: { ...modelPorts, tab: "room" },
  ASSEMBLY_FOOTPRINT_EXCEEDS_POSITION: room,
  SINGLE_CONNECTED_PSU: rack,
  PLACEMENT_POWER_LIMIT: {
    tab: "room",
    focus: "power-reserve",
    impact: [
      "核对现场单柜可用功率和预留比例，或调整该设备组的机柜安排，再重新生成。",
      "Check rack supply and reserve, or adjust the device group's placement, then regenerate.",
    ],
  },
  ASSEMBLY_POSITION_REQUIRED: room,
  ASSEMBLY_POWER_EXCEEDS_SITE: room,
  RACK_ROW_CONFLICT: placement,
  PLACEMENT_CONSTRAINT_UNRESOLVED: placement,
  PLACEMENT_CONSTRAINT_CONFLICT: placement,
  MODEL_REQUIRED: {
    tab: "devices",
    focus: "model",
    impact: [
      "选择已发布的正式型号配置，补齐落位和端口所需数据。",
      "Select a published model revision to supply placement and port data.",
    ],
  },
  POWER_UNKNOWN: {
    tab: "room",
    focus: "model",
    impact: [
      "这些设备尚未计入负载。请核对已选型号版本。型号库有新版时重新选择，缺资料时补齐型号功耗后再生成。",
      "These devices are missing from the load calculation. Review the selected revision. Choose an updated version or complete its catalog power data, then regenerate.",
    ],
  },
  SITE_FACILITY_CAPACITY_UNKNOWN: {
    tab: "room",
    focus: "room",
    impact: [
      "在机房资源核对分区容量。涉及供电单路失效时，补充失效后的可用容量。",
      "Review zone capacity in Room Resources. If feed loss is in scope, enter the available capacity after failure.",
    ],
  },
  SITE_POWER_ZONE_UNCONFIRMED: {
    tab: "room",
    focus: "room",
    advisory: true,
    impact: [
      "已按单柜上限做落位。上游配电容量明确后，可在机房电力补填分区总容量。",
      "Placement uses rack limits. Once the upstream capacity is confirmed, enter it under Room power.",
    ],
  },
  RUBIN_NCP_PHYSICAL_WIRING_REQUIRED: {
    tab: "connections", focus: "site",
    impact: ["在计算网的配线表入口导入面板料号、通道和两端光纤，再重新生成。", "Import the panel, channel mapping and fiber SKUs under Compute fabric, then regenerate."],
  },
  ASSEMBLY_TEMPLATE_REQUIRED: modelPorts,
  ASSEMBLY_OOB_UPLINK_UNKNOWN: modelPorts,
  ASSEMBLY_RACK_GEOMETRY_UNKNOWN: {
    tab: "devices",
    focus: "model",
    impact: [
      "核对所用整柜型号的柜高、宽度和深度。目录缺项时按该柜的厂商资料补录。",
      "Check the integrated rack height, width and depth. Use the vendor specification for missing catalog dimensions.",
    ],
  },
  HOST_MANAGEMENT_PORT_UNKNOWN: modelPorts,
  OOB_MANAGEMENT_PORT_UNKNOWN: modelPorts,
  ENDPOINT_SPEED_UNKNOWN: modelPorts,
  REFERENCE_RAIL_PORT_UNMAPPED: modelPorts,
  PORT_MODE_NOT_IN_MODEL: modelPorts,
  PORT_MODE_GROUP_UNKNOWN: {
    tab: "connections",
    impact: [
      "架构候选引用了不存在的设备组，相关端口模式未应用。请由平台检查候选生成规则。",
      "The proposal referenced a missing group, so its port mode was not applied. Ask the platform team to check proposal generation.",
    ],
  },
  COMPUTE_PATTERN_CONFLICT: network,
  OVERLAPPING_NETWORK_PATTERN: {
    tab: "connections",
    advisory: true,
    impact: [
      "已按首个模式保留现有端接；重叠候选未重复配线。",
      "The first pattern supplies the current links; overlaps were not wired twice.",
    ],
  },
  COMPUTE_REFERENCE_SCOPE_CONFLICT: sizing,
  STORAGE_TECHNOLOGY_CONFLICT: sizing,
  STORAGE_BOND_MEMBER_UNKNOWN: modelPorts,
  SWITCH_ROLE_PENDING: {
    ...sizing,
    tab: "devices",
    impact: [
      "这些交换机仍保留在设备清单中。若希望参与配线，请在设备需求中明确用途或 Leaf / Spine 角色。",
      "These switches stay in the inventory. Assign a purpose or Leaf / Spine role in Device Demand to include them in cabling.",
    ],
  },
  SWITCH_QUANTITY_RECOMMENDED: { ...sizing, tab: "devices" },
  COMPUTE_SWITCH_MODEL_REQUIRED: { ...sizing, tab: "devices" },
  COMPUTE_SU_DEVICE_SHORTFALL: {
    tab: "devices",
    focus: "devices",
    advisory: true,
    impact: [
      "可保留本期规模，或在设备需求补齐计算设备。",
      "Keep the current scale or add compute devices in Device Demand.",
    ],
  },
  MANAGEMENT_SWITCH_SPARES: { tab: "devices", advisory: true, impact: ["确认入库后自动登记为项目备件。", "Recorded as project spares on approval."] },
  COMPUTE_SWITCH_SPARES: {
    tab: "devices",
    advisory: true,
    impact: [
      "确认入库后，多余的交换机按项目备件登记。",
      "Plan approval records excess switches as project spares.",
    ],
  },
  UPLINK_CAPACITY_GAP: sizing,
  OOB_UPLINK_CAPACITY_GAP: sizing,
  SPINE_GROUP_REQUIRED: sizing,
  ENDPOINT_CAPACITY_GAP: sizing,
  PATH_INVALID: routes,
  PATH_NODE_DISCONNECTED: routes,
  PATH_OR_INTERNAL_ESTIMATE_REQUIRED: routes,
  LAYOUT_DIMENSIONS_REQUIRED: routes,
  CABLE_QUALIFICATION_REQUIRED: {
    tab: "cables",
    advisory: true,
    focus: "cabling",
    impact: [
      "端接已保留。核对物料 BOM 的料号、两端端口和所需标准长度。",
      "Links are retained. Review the material BOM, both port specifications and the required cable length.",
    ],
  },
  CABLE_COMPATIBILITY_UNAVAILABLE: {
    tab: "cables",
    advisory: true,
    focus: "cabling",
    impact: [
      "按当前两端端口模式核对可用线缆或模块组合。",
      "Check the available cable or transceiver assembly for both selected port modes.",
    ],
  },
  CABLE_CATALOG_LENGTH_UNAVAILABLE: {
    tab: "cables",
    advisory: true,
    focus: "cabling",
    impact: [
      "按路径上限核对可采购的标准长度和介质。",
      "Check orderable standard lengths and media against the required upper range.",
    ],
  },
  CABLE_ASSEMBLY_DRAFT_ONLY: {
    tab: "cables",
    advisory: true,
    impact: [
      "采购表按成套型号计数，分支端接详见规划导出。",
      "The BOM counts physical assemblies. Branch endpoints are available in the planning export.",
    ],
  },
  COMPUTE_NODE_LINK_DEFICIT: modelPorts,
  COMPUTE_PLANE_UNWIRED: sizing,
  COMPUTE_NODE_LINK_BUDGET: {
    tab: "connections",
    advisory: true,
    impact: [
      "按端点和对端均支持的单向线速计算；GPU 有效吞吐与现场线缆另行核验。",
      "Uses one-way rates supported by both ends. Validate application throughput and the installed optics separately.",
    ],
  },
  REFERENCE_DETAILED_WIRING_EXCEEDED: {
    ...network,
    impact: [
      "核对跨 SU 的上联层级与端口余量、故障域、跨组互连和存储容量。",
      "Review inter-SU tiers and port headroom, fault domains, inter-group paths and storage capacity.",
    ],
  },
  REFERENCE_PUBLISHED_SCALE_EXCEEDED: {
    ...network,
    impact: [
      "按项目适配核查现有端接，参考图和采购数量表均不覆盖当前规模。",
      "Review the captured links as a project adaptation beyond the published wiring and component counts.",
    ],
  },
  REFERENCE_CORE_TIER_CAPACITY: {
    ...sizing,
    impact: [
      "逐层核对 Spine/Core 的独立端口及容量，参考数量用于比较。",
      "Check distinct Spine/Core ports and capacity. Reference quantities are a comparison point.",
    ],
  },
  REFERENCE_VENDOR_REVIEW: {
    tab: "connections",
    advisory: true,
    impact: [
      "由厂商复核逐层容量与实际布线方案。",
      "Have the vendor review tier capacities and the implemented wiring plan.",
    ],
  },
  COMPUTE_HOST_PATH_UNVERIFIED: {
    tab: "connections",
    advisory: true,
    impact: [
      "在实施验收核实 NIC/PCIe 速率、NUMA 亲和及实际应用吞吐。",
      "Validate NIC/PCIe rate, NUMA locality and actual application throughput during acceptance.",
    ],
  },
  REFERENCE_SCALE_ADAPTED: {
    tab: "connections",
    advisory: true,
    impact: [
      "端接已按项目规模生成，可继续核查。",
      "Links have been sized for this project and are ready for review.",
    ],
  },
  REFERENCE_TWIN_PLANAR_SHARED_ENDPOINT: {
    tab: "connections",
    advisory: true,
    impact: [
      "分别核查交换机故障和本机 NIC 故障；更换单 NIC 会影响其两个通道。",
      "Evaluate a switch failure separately from a local NIC failure. Replacing one NIC affects both channels.",
    ],
  },
  REFERENCE_DUAL_PLANE_ADAPTED: {
    tab: "connections",
    advisory: true,
    impact: [
      "双平面端接已生成，可继续核查。",
      "Dual-plane links are ready for review.",
    ],
  },
  REFERENCE_PORT_RULE_UNAVAILABLE: {
    tab: "connections",
    advisory: true,
    impact: [
      "规划端接已按目录容量生成，实施时需核对厂商逐端口配置。",
      "Planning uses catalog capacities. Verify vendor port assignments during implementation.",
    ],
  },
  FAILURE_DOMAIN_UNEVALUATED: {
    tab: "connections",
    advisory: true,
    impact: [
      "已生成的端接仍可核查；现场故障域独立性需在实施中确认。",
      "Generated links are ready for review. Confirm independent failure domains during implementation.",
    ],
  },
  FAILURE_DOMAIN_SHARED: {
    tab: "connections",
    focus: "rack",
    impact: [
      "核对 A/B 交换机落柜和现场故障域，再生成配线。",
      "Review A/B switch placement and site failure domains, then regenerate.",
    ],
  },
  REFERENCE_IB_UFM_UNPLANNED: {
    tab: "connections",
    advisory: true,
    impact: [
      "计算端接和 SU 上联可继续使用；UFM 管理链路在实施时按实际节点确认。",
      "Compute and SU uplinks are available. Confirm UFM management links against actual nodes during implementation.",
    ],
  },
  NVL72_CONTRACT_GAP: {
    tab: "connections",
    advisory: true,
    impact: [
      "现场外部端接可继续核查，厂内连接按厂商交付资料核对。",
      "Field links are ready for review. Check factory links against vendor delivery records.",
    ],
  },
  PDU_PLACEMENT_NOT_PROVIDED: {
    tab: "room",
    advisory: true,
    impact: [
      "PDU 已保留在机柜清单，安装位置在实施时核对。",
      "PDUs remain in the rack inventory. Confirm mounting positions during implementation.",
    ],
  },
  REDUNDANCY_UNEVALUATED: {
    ...rack,
    impact: [
      "现有规划负载可核查。若要求 N−1，请补齐两路独立 Feed、已有负载和预留。",
      "Planning load is available. To evaluate N−1, enter both independent feeds, existing loads and reservations.",
    ],
  },
};

export const inputAnchors: Record<PlanningInputFocus, string> = {
  room: "interactive-room-resources",
  "rack-layout": "interactive-room-resources",
  rack: "interactive-room-resources",
  devices: "interactive-device-demand",
  model: "interactive-device-demand",
  placement: "interactive-device-demand",
  network: "interactive-network",
  requirements: "interactive-resilience",
  "customer-notes": "interactive-customer-notes",
  "power-reserve": "interactive-room-resources",
  cabling: "interactive-device-demand",
  site: "interactive-room-resources",
};

export const inputAction: Record<PlanningInputFocus, Copy> = {
  room: ["修改机房资源", "Edit room resources"],
  "rack-layout": ["调整机柜数量", "Change rack quantity"],
  rack: ["修改机柜条件", "Edit rack conditions"],
  devices: ["修改设备需求", "Edit device demand"],
  model: ["核对型号配置", "Review model configuration"],
  placement: ["修改落位限制", "Edit placement constraints"],
  network: ["修改网络要求", "Edit network requirements"],
  requirements: ["修改工程约束", "Edit engineering requirements"],
  "customer-notes": ["核对历史目标", "Review prior objectives"],
  "power-reserve": ["核对电力预留", "Review power reserve"],
  cabling: ["核对物料 BOM", "Review material BOM"],
  site: ["修改现场条件", "Edit site conditions"],
};

type RequirementFinding = {
  code: string;
  scope: string;
  reason: Copy;
  satisfied: boolean;
  critical: boolean;
  optional?: boolean;
  target: PlanningInputTarget;
  actionLabel?: Copy;
};

function isEngineeringRequirement(issue: Issue) {
  return (
    issue.code.startsWith("SITE_REQUIREMENT_") ||
    issue.code.startsWith("SITE_STORAGE_CONCURRENT_") ||
    issue.code === "SITE_STORAGE_CAPACITY" ||
    issue.code === "SITE_FACILITY_CAPACITY_UNKNOWN" ||
    issue.code === "SITE_POWER_ZONE_UNCONFIRMED"
  );
}

export function issueReason(message: string): Copy {
  const separator = message.search(/ \/ (?=[A-Za-z])(?=[^\u3400-\u9fff]*$)/);
  return separator < 0 || !/[\u3400-\u9fff]/.test(message.slice(0, separator))
    ? [message, message]
    : [message.slice(0, separator), message.slice(separator + 3)];
}

export function engineeringRequirementFindings(
  issues: Issue[],
): RequirementFinding[] {
  return issues.filter(isEngineeringRequirement).map((issue) => {
    const subject = issue.detail?.network_group ?? "";
    const plane = issue.detail?.plane;
    let target: PlanningInputTarget;
    switch (issue.code) {
      case "SITE_REQUIREMENT_RACK_DENSITY":
        target = {
          focus: "placement",
          subject: issue.detail?.group_keys?.[0],
        };
        break;
      case "SITE_REQUIREMENT_REUSE_EXCLUDED":
        target = { focus: "model", subject: issue.detail?.group_keys?.[0] };
        break;
      case "SITE_REQUIREMENT_CABLE_MATERIALS":
        target = { focus: "cabling" };
        break;
      case "SITE_REQUIREMENT_COMPUTE_DOMAINS":
        target = {
          focus: "rack-layout",
          subject: issue.detail?.rack_keys?.[0],
        };
        break;
      case "SITE_REQUIREMENT_COMPUTE_PLANE_MISSING":
        target = {
          focus: "site",
          subject: `network_requirements:compute:${subject}`,
        };
        break;
      case "SITE_REQUIREMENT_COMPUTE_ACCESS":
      case "SITE_REQUIREMENT_COMPUTE_SURVIVAL":
        target =
          issue.detail?.available == null
            ? { focus: "rack-layout" }
            : {
                focus: "site",
                subject: `network_requirements:compute:${subject}`,
              };
        break;
      case "SITE_POWER_ZONE_UNCONFIRMED":
      case "SITE_FACILITY_CAPACITY_UNKNOWN":
        target = { focus: "room" };
        break;
      default:
        target = issue.code.startsWith("SITE_STORAGE_")
          ? {
              focus: "site",
              subject: `network_requirements:storage:${subject || (issue.code === "SITE_STORAGE_CAPACITY" ? issue.subject : "")}`,
            }
          : plane
            ? {
                focus: "site",
                subject: `network_requirements:${plane}:${subject}`,
              }
            : { focus: "network" };
    }
    return {
      code: issue.code,
      scope: issue.code.startsWith("SITE_STORAGE_CONCURRENT_")
        ? subject
        : issue.subject,
      reason: issueReason(issue.message),
      critical:
        issue.severity === "error" ||
        issue.code === "SITE_REQUIREMENT_COMPUTE_PLANE_MISSING" ||
        (issue.code === "SITE_REQUIREMENT_COMPUTE_DOMAINS" &&
          !!issue.detail?.rack_keys?.length) ||
        (issue.detail?.required != null &&
          issue.detail.available != null &&
          issue.detail.available < issue.detail.required),
      satisfied:
        issue.severity === "info" &&
        issue.code !== "SITE_POWER_ZONE_UNCONFIRMED",
      optional: issue.code === "SITE_POWER_ZONE_UNCONFIRMED",
      target,
      actionLabel:
        issue.code === "SITE_REQUIREMENT_COMPUTE_DOMAINS"
          ? ["核对交换机落位", "Review switch placement"]
          : undefined,
    };
  });
}

export function reviewFindings(
  issues: Issue[],
  groups: Group[] = [],
  racks: string[] = [],
) {
  const isLegacyFacilityLoad = (issue: Issue) =>
    issue.code === "SITE_FACILITY_CAPACITY_UNKNOWN" &&
    (issue.message.includes("缺少可用于核算的功耗") ||
      issue.message.includes("lack usable power data"));
  const hasDevicePowerFinding = issues.some(
    (issue) => issue.code === "POWER_UNKNOWN",
  );
  return issues
    .filter(
      (issue) =>
        !isEngineeringRequirement(issue) &&
        !issue.code.startsWith("SITE_BOOT_") &&
        !(hasDevicePowerFinding && isLegacyFacilityLoad(issue)) &&
        ![
          "POWER_REFERENCE_ESTIMATE",
          "PLACEMENT_TEXT_APPLIED",
        ].includes(issue.code),
    )
    .map((issue) => {
      const siteSection = issue.code === "RUBIN_NCP_PHYSICAL_WIRING_REQUIRED" ? "optical_shuffle_routes" : issue.code.startsWith("SITE_HANDOFF")
        ? "external_links"
        : issue.code.startsWith("SITE_STORAGE")
          ? "storage_groups"
          : issue.code.startsWith("SITE_FACILITY")
            ? "facility_groups"
            : undefined;
      const rule: Rule =
        (isLegacyFacilityLoad(issue)
          ? rules.POWER_UNKNOWN
          : rules[issue.code]) ??
        (issue.code === "SITE_STORAGE_SWITCH_CAPABILITY"
          ? sizing
          : undefined) ??
        (issue.code.startsWith("SITE_COOLING")
          ? {
              tab: "room",
              advisory: true,
              impact: [
                "对照已登记的场地制冷方案核查。",
                "Review against the recorded site cooling design.",
              ],
            }
          : undefined) ??
        (siteSection
          ? {
              tab:
                issue.scope === "cable"
                  ? "cables"
                  : issue.scope === "network"
                    ? "connections"
                    : "room",
              focus: "site",
              advisory: issue.severity === "info" || undefined,
              impact: [
                "按当前对象修正输入后重新生成。",
                "Update the affected project input, then regenerate.",
              ],
            }
          : {
              tab:
                issue.scope === "cable"
                  ? "cables"
                  : issue.scope === "network"
                    ? "connections"
                    : "room",
              advisory: issue.severity === "info" || undefined,
            });
      const fields = issue.subject.split(/\s+\/\s+|\//);
      const exactGroup = groups.find(
        (group) => group.group_key === issue.subject,
      );
      const role = fields.at(-1);
      const networkGroup = fields.length === 2 ? fields[0] : undefined;
      const switches =
        issue.code === "SWITCH_QUANTITY_RECOMMENDED"
          ? groups.filter(
              (g) =>
                g.asset_type === "switch" &&
                g.role === role &&
                (g.network_group || undefined) === networkGroup,
            )
          : [];
      const rackKey =
        rule.focus === "rack" && racks.find((key) => fields.includes(key));
      const matches = groups.filter((group) =>
        fields.some(
          (field) =>
            field === group.group_key ||
            field === group.model_description ||
            issue.subject === group.model_description ||
            (/^\d{5}$/.test(field.slice(group.group_key.length + 1)) &&
              field.startsWith(group.group_key + "-")),
        ),
      );
      const subject =
        ((rule.focus === "rack" || rule.focus === "rack-layout") &&
        issue.detail?.rack_keys?.length === 1
          ? issue.detail.rack_keys[0]
          : undefined) ||
        (rule.focus !== "rack" && issue.detail?.group_keys?.length === 1
          ? issue.detail.group_keys[0]
          : undefined) ||
        rackKey ||
        exactGroup?.group_key ||
        (switches.length === 1 ? switches[0].group_key : undefined) ||
        (matches.length === 1 ? matches[0].group_key : undefined);
      const target: PlanningInputTarget | undefined = rule.focus
        ? {
            focus: rule.focus,
            subject:
              (rule.focus === "site" ? siteSection : undefined) ??
              (issue.scope === "cable" && issue.code.startsWith("SITE_")
                ? "paths"
                : subject),
          }
        : undefined;
      if (
        target?.focus === "model" &&
        !groups.some((group) => group.group_key === target.subject)
      ) {
        target.focus = "devices";
        target.subject = undefined;
      }
      return { issue, ...rule, target, reason: issueReason(issue.message) };
    });
}
