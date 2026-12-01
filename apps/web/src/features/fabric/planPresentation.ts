import type { components } from "@keel/api-client/schema";
type S = components["schemas"];
export type W = (zh: string, en: string) => string;
export const planDomainNames: Record<
  S["FabricPlanDecision"]["domain"],
  [string, string]
> = {
  baseline: ["基础初始化", "Baseline"],
  port: ["端口与链路设置", "Ports and links"],
  routing: ["IP / Underlay 路由", "IP / underlay routing"],
  roce: ["RoCEv2 / 无损网络", "RoCEv2 / lossless network"],
};
export function roleName(value: string | undefined | null, w: W) {
  if (!value) return w("角色未登记", "Role not recorded");
  const map: Record<string, [string, string]> = {
    spine: ["Spine 骨干", "Spine"],
    leaf: ["Leaf 接入", "Leaf"],
    oob_management: ["带外管理", "Out-of-band management"],
    oob_switch: ["带外交换机", "Out-of-band switch"],
    management: ["管理交换", "Management"],
    management_switch: ["管理交换机", "Management switch"],
    storage: ["存储交换", "Storage"],
    storage_switch: ["存储交换机", "Storage switch"],
    border: ["边界交换", "Border"],
    super_spine: ["Super Spine", "Super Spine"],
  };
  return value
    .split(" / ")
    .map((v) => (map[v] ? w(...map[v]) : v))
    .join(" / ");
}
export function configurationFields(
  p: Pick<S["FabricConfigProfile"], "target" | "port_defaults">,
  w: W,
) {
  const out: { label: string; value: string }[] = [];
  const add = (label: string, v: unknown) => {
    if (v === undefined || v === null) return;
    if (Array.isArray(v)) {
      out.push({
        label,
        value: v.length ? v.join(", ") : w("清空列表", "Clear list"),
      });
    } else
      out.push({
        label,
        value:
          typeof v === "boolean"
            ? v
              ? w("启用", "Enabled")
              : w("关闭", "Disabled")
            : String(v),
      });
  };
  const c = p.target,
    b = c.baseline,
    r = c.routing,
    q = c.roce;
  if (b) {
    add(w("设备名", "Hostname"), b.hostname);
    add(w("时区", "Timezone"), b.timezone);
    add("DNS", b.dns_servers);
    add("NTP", b.ntp_servers);
  }
  const port = (v: S["FabricPortSettings"], prefix = "") => {
    add(prefix + w("管理状态", "Admin state"), v.admin_state);
    add(prefix + w("速率", "Speed"), v.speed);
    add(prefix + "MTU", v.mtu);
    add(prefix + "FEC", v.fec);
    add(prefix + "Breakout", v.breakout);
    add(prefix + w("描述", "Description"), v.description);
    add(prefix + "LAG", v.bond_name);
  };
  if (p.port_defaults)
    port(p.port_defaults, w("端口策略 · ", "Port policy · "));
  for (const v of c.ports || []) {
    const prefix = w("指定端口 · ", "Explicit port · ");
    port(v, prefix);
    if (v.switchport) {
      const target = v.switchport;
      const vlans =
        target.mode === "access"
          ? `Access VLAN ${target.access_vlan}`
          : [
              `Trunk · VLAN ${target.allowed_vlans?.join(", ")}`,
              target.native_vlan
                ? `Native VLAN ${target.native_vlan}`
                : undefined,
            ]
              .filter(Boolean)
              .join(" · ");
      add(
        prefix + w("二层交换", "Layer 2 switching"),
        [target.bridge_name, vlans].filter(Boolean).join(" · "),
      );
    }
  }
  if (r) {
    add("VRF", r.vrf);
    add(w("本地 ASN", "Local ASN"), r.local_asn);
    add("Router ID", r.router_id);
    add("ECMP", r.ecmp_paths);
    add(w("IPv4 单播", "IPv4 unicast"), r.ipv4_unicast_enabled);
    add(w("IPv6 单播", "IPv6 unicast"), r.ipv6_unicast_enabled);
    add(
      w("IPv4 宣告前缀", "IPv4 advertised prefixes"),
      r.advertised_ipv4_prefixes?.join(", "),
    );
    add(
      w("IPv6 宣告前缀", "IPv6 advertised prefixes"),
      r.advertised_ipv6_prefixes?.join(", "),
    );
    for (const peer of r.peers) {
      add(w("BGP 邻居", "BGP peer"), `${peer.peer} · AS${peer.remote_asn}`);
      add("BFD", peer.bfd);
      add(w("入方向路由策略", "Inbound route policy"), peer.route_policy_in);
      add(w("出方向路由策略", "Outbound route policy"), peer.route_policy_out);
      add("BFD Profile", peer.bfd_profile);
    }
    for (const bfd of r.bfd_profiles || [])
      add(
        "BFD " + bfd.name,
        `${bfd.detect_multiplier} × ${bfd.min_tx_interval_ms}/${bfd.min_rx_interval_ms} ms`,
      );
  }
  if (q) {
    add(w("RoCE 模式", "RoCE mode"), q.mode);
    add("PFC Priority", q.pfc_priorities);
    add("PFC RX", q.pfc_rx_enabled);
    add("PFC TX", q.pfc_tx_enabled);
    add("ECN", q.ecn_enabled);
    add(
      w("ECN 最小阈值", "ECN min threshold"),
      q.ecn_min_bytes === undefined ? undefined : `${q.ecn_min_bytes} B`,
    );
    add(
      w("ECN 最大阈值", "ECN max threshold"),
      q.ecn_max_bytes === undefined ? undefined : `${q.ecn_max_bytes} B`,
    );
    for (const m of q.traffic_mapping || [])
      add(
        w("优先级 → TC", "Priority → TC"),
        `${m.priority} → ${m.traffic_class}`,
      );
    add("RoCE Queue", q.roce_queue);
    add("CNP Queue", q.cnp_queue);
    add("Buffer Pool", q.buffer_pool);
    add(
      "Buffer",
      q.buffer_bytes === undefined ? undefined : `${q.buffer_bytes} B`,
    );
    for (const pool of q.buffer_pools || []) {
      add(
        "Buffer " + pool.name,
        `${pool.allocation_value ?? ""} ${pool.allocation_unit}`,
      );
      add(
        pool.name + " · " + w("交换优先级", "Switch priorities"),
        pool.switch_priorities,
      );
      add(pool.name + " · TC", pool.traffic_classes);
    }
  }
  return out;
}
export function profileSummary(p: S["FabricConfigProfile"], w: W) {
  const fields = configurationFields(p, w);
  return (
    fields
      .slice(0, 3)
      .map((v) => `${v.label}: ${v.value}`)
      .join(" · ") || w("尚未定义具体目标参数", "No concrete target parameters")
  );
}
export function decisionGaps(
  d: S["FabricPlanDecision"],
  p: S["FabricConfigProfile"] | undefined,
  w: W,
  configured: { ports?: boolean; hostname?: boolean; routerId?: boolean } = {},
) {
  const out: string[] = [];
  if (d.applicability === "not_applicable") return out;
  if (!p && d.selected_profile_id)
    return [
      w(
        "已确认的目标参数未能读取，请检查提示后重试",
        "The confirmed target could not be read. Check the error and retry.",
      ),
    ];
  if (!p) {
    out.push(
      d.options.length
        ? w(
            "存在多个实施方案，请比较目标参数后选择",
            "Compare the target parameters and choose a strategy",
          )
        : w(
            "尚未定义此组设备的实施目标，需先补充对应配置",
            "No implementation target is defined for this device group",
          ),
    );
    return out;
  }
  if (
    !configurationFields(p, w).length &&
    !(p.domain === "baseline" && configured.hostname)
  )
    out.push(w("尚未定义具体目标参数", "No concrete target parameters"));
  if (p.domain === "port" && p.port_defaults && !configured.ports)
    out.push(
      w(
        "需选择要应用策略的实际端口，尚未应用到任何端口",
        "Select the actual ports to receive this policy; none are assigned yet",
      ),
    );
  if (
    p.domain === "routing" &&
    d.asset_ids.length > 1 &&
    p.target.routing?.router_id &&
    !configured.routerId
  )
    out.push(
      w(
        "Router ID 为单一值；进入配置前需逐设备确认，不能整组复用",
        "Confirm the Router ID per device before configuration; do not reuse one ID across the group",
      ),
    );
  if (
    p.domain === "baseline" &&
    d.asset_ids.length > 1 &&
    p.target.baseline?.hostname &&
    !configured.hostname
  )
    out.push(
      w(
        "设备名为单一值；进入配置前需逐设备确认",
        "Confirm hostnames per device before configuration",
      ),
    );
  return out;
}

export function mergePlanConfiguration(
  base: S["FabricNetworkConfiguration"],
  override?: S["FabricNetworkConfiguration"],
): S["FabricNetworkConfiguration"] {
  if (!override) return base;
  return {
    ...base,
    ...override,
    ...(override.baseline
      ? { baseline: { ...base.baseline, ...override.baseline } }
      : {}),
    ...(override.routing
      ? { routing: { ...base.routing, ...override.routing } }
      : {}),
    ...(override.roce ? { roce: { ...base.roce, ...override.roce } } : {}),
  };
}
export function planningProfile(
  profile: S["FabricConfigProfile"],
  assignment?: S["FabricPlanAssignment"],
  assetId?: string,
): S["FabricConfigProfile"] {
  let target = mergePlanConfiguration(
    assignment?.inherit_profile_parameters === false ? {} : profile.target,
    assignment?.configuration,
  );
  if (assetId)
    target = mergePlanConfiguration(
      target,
      assignment?.device_targets?.find((t) => t.asset_id === assetId)
        ?.configuration,
    );
  return {
    ...profile,
    target,
    port_defaults:
      assignment?.port_defaults ||
      (assignment?.inherit_profile_parameters === false
        ? undefined
        : profile.port_defaults),
  };
}
