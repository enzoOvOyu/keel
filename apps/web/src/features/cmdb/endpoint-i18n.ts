import i18n from "i18next";
const words: Record<string, [string, string]> = {
  title: ["接口与端口", "Interfaces & ports"],
  ports: ["物理端口", "Physical ports"],
  interfaces: ["网络接口", "Network interfaces"],
  recordPort: ["登记端口", "Record port"],
  recordInterface: ["登记接口", "Record interface"],
  correct: ["更正事实", "Correct facts"],
  help: [
    "物理端口、网络功能接口和 HCA 身份分别保留。能力、配置与运行速率独立；没有观测时显示未知。型号预期不自动生成实物。",
    "Physical ports, network interfaces and HCA identities remain distinct. Capability, configured and operational speeds are independent. Missing observations stay unknown; templates do not create hardware.",
  ],
  evidenceHelp: [
    "确认所填内容及来源后登记。更正保留稳定身份和历史，不修改所属设备、组件或已确认的 IB Port GUID；未知 GUID 可补录。",
    "Confirm these facts and their evidence before recording. Corrections preserve identity and history; physical parent and known IB Port GUID remain unchanged; unknown GUIDs may be enriched.",
  ],
  name: ["端点名称", "Endpoint name"],
  kind: ["端点类型", "Endpoint kind"],
  component: ["所属组件", "Physical component"],
  device: ["设备本体", "Device itself"],
  purpose: ["网络用途", "Network purpose"],
  port: ["承载物理端口", "Backing physical port"],
  unmapped: ["尚未确认映射", "Mapping not established"],
  guid: ["IB Port GUID（可选）", "IB Port GUID (optional)"],
  mac: ["MAC 地址（可选）", "MAC address (optional)"],
  speeds: [
    "支持速率（bit/s，逗号分隔；未知留空）",
    "Supported speeds (bit/s, comma separated; blank if unknown)",
  ],
  capability: ["支持速率", "Supported speeds"],
  configured: ["配置速率", "Configured speed"],
  operational: ["运行速率", "Operational speed"],
  valid: ["生效时间", "Valid from"],
  source: ["来源证据", "Evidence"],
  fact: ["事实层", "Fact layer"],
  planned: ["规划", "Planned"],
  observed: ["已观测", "Observed"],
  saved: ["端点事实已记录", "Endpoint facts recorded"],
  empty: [
    "当前条件下没有已登记的端点。可登记规划接口或有证据的实际端口。",
    "No registered endpoints match this query. Record planned interfaces or evidenced ports.",
  ],
  identity: ["稳定身份", "Stable identity"],
  readOnly: [
    "当前权限只允许查看，登记和更正需要资产更新权限。",
    "Read-only access. Recording and correcting requires asset update permission.",
  ],
  physical: ["物理接口", "Physical interface"],
  bond: ["聚合接口", "Bond interface"],
  vlan: ["VLAN 接口", "VLAN interface"],
  loopback: ["Loopback", "Loopback"],
  ethernet: ["Ethernet", "Ethernet"],
  infiniband: ["InfiniBand", "InfiniBand"],
  management: ["管理", "Management"],
  other: ["其他", "Other"],
  unknown: ["未知", "Unknown"],
};
const errors: Record<string, [string, string]> = {
  ENDPOINT_SCOPE_INVALID: [
    "端点的组件、端口映射或事实层不匹配，请核对所属设备和来源。",
    "Check the component, port mapping, fact layer and owning asset.",
  ],
  ENDPOINT_IDENTITY_IMMUTABLE: [
    "所属设备、组件和 IB Port GUID 是稳定身份的一部分，不能通过普通更正替换。",
    "Physical parent and IB Port GUID cannot be replaced by a fact correction.",
  ],
  ENDPOINT_VALIDITY_CONFLICT: [
    "更正须使用更晚的生效时间，并保留原事实层。",
    "Use a newer effective time and retain the original fact layer.",
  ],
  ENDPOINT_TIME_INVALID: [
    "生效时间不能晚于当前时间。",
    "Effective time cannot be in the future.",
  ],
};
for (const [lang, i] of [
  ["zh-CN", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      ep: Object.fromEntries(Object.entries(words).map(([k, v]) => [k, v[i]])),
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[i]]),
      ),
      rel: { hca_port: i === 0 ? "HCA → 物理端口" : "HCA → physical port" },
    },
    true,
    true,
  );
