import i18n from "i18next";
const words: Record<string, [string, string]> = {
  readOnly: [
    "当前权限仅可查看关系，录入和审核需要资产更新权限。",
    "Read-only access. Capturing and reviewing relations requires asset update permission.",
  ],
  sourcePermission: [
    "批准来源需要来源管理权限。",
    "Approving a source requires source management permission.",
  ],
  from: ["起点组件", "Source component"],
  to: ["对端组件", "Peer component"],
  component_of: ["组成归属", "Component of"],
  title: ["硬件互连", "Hardware interconnects"],
  open: ["查看互连", "View interconnects"],
  help: [
    "记录有证据的 PCIe 父级和 NVLink 连接，不代表链路健康或实际吞吐。未观测到关系不等于未连接。",
    "Evidence-backed PCIe parents and NVLink connections, not health or measured throughput. No observation does not mean disconnected.",
  ],
  empty: [
    "尚无已审核的互连事实。可录入采集证据后审核。",
    "No reviewed interconnect facts. Capture evidence and review it.",
  ],
  capture: ["录入关系观察", "Capture relationship"],
  source: ["批准关系来源", "Approve relation source"],
  sourceApproval: [
    "确认已核对证据，授权当前项目的人工关系观察；不会自动建立正式关系。",
    "Approve evidence for manual relationship observations in this project; this does not create canonical relations.",
  ],
  pcie_parent: ["PCIe 父级（子 → 父）", "PCIe parent (child → parent)"],
  nvlink_connected_to: [
    "NVLink 连接（双向）",
    "NVLink connection (bidirectional)",
  ],
  peer: ["对端物理组件", "Peer physical component"],
  type: ["工程关系", "Engineering relation"],
  bandwidth: [
    "来源声明带宽（bit/s，可留空）",
    "Source-declared bandwidth (bit/s, optional)",
  ],
  bandwidthColumn: ["声明带宽", "Declared bandwidth"],
  validFrom: ["生效时间", "Valid from"],
  validTo: ["结束时间（仅明确结束时填写）", "Valid until (explicit end only)"],
  observed: ["采集时间", "Captured at"],
  sourceEmpty: [
    "没有已批准的关系来源。请先批准来源，或加载更多。",
    "No approved relationship source. Approve one or load more.",
  ],
  peerEmpty: [
    "选择对端设备，再选择已登记物理组件。",
    "Select a peer asset and its registered physical component.",
  ],
  closeHint: [
    "结束已有关系时，保留其原生效时间并填写结束时间；属性变化使用新的生效时间。",
    "To end a relation, retain its original start and supply an end. Changed attributes use a new start.",
  ],
  scope: ["对端设备", "Peer asset"],
  updated: ["关系事实已更新", "Relationship facts updated"],
  captured: ["观察已保存，等待审核", "Observation saved for review"],
  accept: ["采纳关系事实", "Accept relationship"],
  reject: ["拒绝观察", "Reject observation"],
  review: ["审核关系", "Review relationship"],
  factHelp: [
    "审核后仍为 observed；不会修改规划关系或产生 verified 验收结果。",
    "Accepted facts remain observed; planning and verified facts are not modified.",
  ],
  close: ["关闭互连详情", "Close interconnect details"],
  relations: ["已审核关系", "Reviewed relationships"],
};
const errors: Record<string, [string, string]> = {
  RELATION_INVARIANT_VIOLATION: [
    "关系未满足工程约束：请核对端点类型、同主机 PCIe 路径和环路。",
    "Check endpoint types, same-host PCIe scope and cycles.",
  ],
  RELATION_TEMPORAL_CONFLICT: [
    "该有效区间内已有 PCIe 父级或关系。请核对现有关系及结束时间。",
    "A PCIe parent or relation already occupies this interval. Review the existing relation and end time.",
  ],
  RELATION_STALE_OBSERVATION: [
    "旧或重叠观察已保留为证据，不能回退正式关系。",
    "Older or overlapping evidence cannot roll back canonical relations.",
  ],
  RELATION_VALIDITY_CONFLICT: [
    "关系属性变化需要新的生效时间；结束关系须保留原起点和属性。",
    "Changed attributes need a new start. Ending a relation must preserve its original start and attributes.",
  ],
  RELATION_TIME_INVALID: [
    "请核对生效、结束与采集时间；结束须晚于生效，且不能晚于采集时间。",
    "Check validity and capture times: the end must follow the start and not exceed capture time.",
  ],
  RELATION_ENDPOINT_INVALID: [
    "请选择两个不同的已登记物理组件。",
    "Choose two distinct registered physical components.",
  ],
  RELATION_ALREADY_REVIEWED: [
    "该观察已审核，请刷新列表。",
    "This observation has been reviewed. Refresh the list.",
  ],
  RELATION_TYPE_UNAVAILABLE: [
    "该关系尚需对应端口或域的领域能力。",
    "This relation requires its port or domain capability.",
  ],
};
for (const [lang, index] of [
  ["zh-CN", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[index]]),
      ),
      rel: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
