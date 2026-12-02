import type { S, Target, Words } from "./ExecutionShared";

export function pendingDeliveryIdentity(
  baseline?: S["ProvisionBaselineRecord"],
) {
  return (
    baseline?.observations?.some(
      (item) =>
        (item.item_id === "identity/serial" ||
          item.item_id.startsWith("gpu/")) &&
        ["candidate", "conflict", "rejected"].includes(item.status),
    ) ?? false
  );
}

export function isSimulation(target: Target) {
  return [target.message, target.baseline?.message].some(
    (message) =>
      message?.startsWith("[SIMULATED / 模拟]") ||
      message?.startsWith("SIM DEMO "),
  );
}

export function alignmentState(target: Target) {
  if (
    isSimulation(target) &&
    !target.baseline?.collection_id &&
    (!target.installed_management_address || !target.installed_serial_number)
  )
    return "simulated";
  if (target.delivered_revision_id) return "delivered";
  if (target.state !== "installed") return "preinstall";
  if (
    !target.baseline &&
    (!target.installed_management_address || !target.installed_serial_number)
  )
    return "noAccess";
  if (
    target.baseline?.state === "passed" &&
    target.baseline.observation_batch_id
  )
    return "recordIssues";
  return target.baseline?.state ?? "uncollected";
}

export function canCollectAlignment(target: Target) {
  return (
    !!target.installed_management_address &&
    !!target.installed_serial_number &&
    [
      "uncollected",
      "failed",
      "mismatch",
      "recordIssues",
      "passed",
      "recorded",
    ].includes(alignmentState(target))
  );
}

export function settingLabel(
  setting: S["ProvisionAlignmentSetting"],
  w: (zh: string, en: string) => string,
) {
  if (setting.kind === "host_roce_version")
    return [w("RDMA CM 默认协议", "RDMA CM default protocol"), "RoCEv2"];
  if (setting.kind !== "host_network" && setting.kind !== "host_roce")
    return [setting.name || w("系统时区", "Time zone"), setting.value];
  try {
    const spec = JSON.parse(setting.value);
    if (setting.kind === "host_roce")
      return [
        spec.group || spec.purpose,
        [
          "RoCE",
          spec.traffic_mark &&
            `${spec.traffic_mark.field.toUpperCase()} ${spec.traffic_mark.value} → ${spec.traffic_mark.priority}`,
          spec.priority != null ? "PFC " + spec.priority : null,
          spec.ecn != null ? "ECN " + (spec.ecn ? "✓" : "−") : null,
          spec.mac || w("网口 MAC 待绑定", "Port MAC pending"),
        ]
          .filter(Boolean)
          .join(" · "),
      ];
    const { policy, expected_members } = spec;
    return [
      policy.network_group || policy.purpose,
      [
        ...(policy.addresses ?? []).map(
          (a: {
            cidr: string;
            gateway?: string;
            source_cidr?: string;
            route_table?: number;
            rule_priority?: number;
          }) =>
            [
              a.cidr + (a.gateway ? " → " + a.gateway : ""),
              a.route_table != null && w("路由表 ", "Table ") + a.route_table,
              a.rule_priority != null &&
                w("优先级 ", "Priority ") + a.rule_priority,
              a.source_cidr && w("源前缀 ", "Source ") + a.source_cidr,
            ]
              .filter(Boolean)
              .join(" · "),
        ),
        policy.bond_name,
        policy.bond_mode,
        policy.mtu && "MTU " + policy.mtu,
        policy.vlan_id && "VLAN " + policy.vlan_id,
        w(expected_members + " 个端口", expected_members + " ports"),
      ]
        .filter(Boolean)
        .join(" · "),
    ];
  } catch {
    return [
      w("主机网络", "Host network"),
      w("目标格式无法读取", "Unreadable target"),
    ];
  }
}

export type AlignmentMode = "collect" | "preview" | "apply";

export function nextAlignmentAction(targets: Target[]): AlignmentMode {
  const preview = targets[0]?.baseline?.collection_id;
  if (
    preview &&
    targets.every(
      (t) =>
        t.baseline?.collection_id === preview &&
        t.baseline.alignment_mode === "preview",
    ) &&
    targets.some((t) =>
      t.baseline?.alignment_results?.some(
        (r) => r.status === "drift" && r.command,
      ),
    )
  )
    return "apply";
  if (
    targets.length &&
    targets.every(
      (t) => t.approved_settings?.length && t.baseline?.collected_at,
    )
  )
    return "preview";
  return "collect";
}

export function actionLabel(mode: AlignmentMode, w: Words) {
  return mode === "collect"
    ? w("采集并核对", "Collect and compare")
    : mode === "preview"
      ? w("预览变更", "Preview changes")
      : w("执行已选变更", "Apply selected changes");
}

export function differenceGroup(key: string, w: Words) {
  if (key.startsWith("alignment/host_")) return w("主机网络", "Host network");
  if (/gpu_inventory|serial|hardware|bios|firmware/.test(key))
    return w("硬件", "Hardware");
  if (/driver|cuda|nccl|ofed|doca/.test(key))
    return w("驱动与运行时", "Drivers and runtimes");
  if (/package|service/.test(key))
    return w("软件与服务", "Software and services");
  return w("系统", "System");
}
