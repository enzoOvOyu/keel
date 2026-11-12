import i18n from "../../i18n";
const copy: Record<string, [string, string]> = {
  roleIndex: ["登记角色与设备数量", "Registered roles and device counts"],
  deviceScope: ["查看设备连接", "Inspect device connections"],
  servers: ["服务器", "Servers"],
  inventoryCount: [
    "当前范围：{{servers}} 台服务器 · {{switches}} 台交换机",
    "Scope: {{servers}} servers · {{switches}} switches",
  ],
  inventoryPartial: ["设备列表仍有后续窗口", "More device windows available"],
  inspectBundle: ["连接束", "Connection bundle"],
  inspectPairs: ["核查双端", "Inspect endpoint pairs"],
  records: ["条连接", "connections"],
  attribution: [
    "网络归属未登记 · 用途筛选 ≠ Fabric",
    "Fabric attribution unavailable · purpose filter ≠ Fabric",
  ],
  attributionDetail: [
    "用途与角色不是 Fabric 身份；下图不证明这些记录属于同一 Fabric。IB / NVLink 专用结构尚缺类型化投影。",
    "Purpose and role do not establish Fabric identity. This diagram does not assert common Fabric membership. Typed IB / NVLink projections are unavailable.",
  ],
  bundleDirectory: [
    "连接束目录 / 键盘选择",
    "Bundle directory / keyboard selection",
  ],
  structure: ["物理结构", "Physical structure"],
  flow: ["结构总览", "Structure"],
  local: ["展开成员 ≤24", "Member links ≤24"],
  bipartite: ["双端配对 · 12/页", "Endpoint pairs · 12/page"],
  inventory: ["成员清单", "Member inventory"],
  expand: ["展开 {{count}} 台设备", "Expand {{count}} devices"],
  deviceGroup: ["设备集合 · {{count}} 台", "Device set · {{count}} devices"],
  boundary: ["范围边界", "Scope boundary"],
  overview: ["收回角色展开", "Collapse role expansion"],
  selection: [
    "已选 {{count}} 条 Connection · {{cables}} 条 Cable",
    "Selected: {{count}} Connections · {{cables}} Cables",
  ],
  selectionFallback: ["已选服务端连接集合", "Selected server connection set"],
  clear: ["取消束选择", "Clear bundle selection"],
  groupWindow: ["对象窗口", "Object window"],
  bundleWindow: ["连接束窗口", "Bundle window"],
  memberWindow: ["成员窗口", "Member window"],
  countLegend: [
    "选择连接束查看双端；虚线为规划，点线为预期",
    "Select a bundle to inspect endpoints; dashed = planned, dotted = expected",
  ],
  pairLegend: [
    "A / B 为原始端点顺序，不表示流向；每一条线对应一条真实 Connection",
    "A / B is stored endpoint order, not traffic direction. Each line is one actual Connection.",
  ],
  currentPage: [
    "当前页 {{count}} 条 · 束总数 {{total}} · 未绘制成员仍可分页查询",
    "{{count}} records on this page · {{total}} in the bundle · remaining members are available through pagination",
  ],
  unknownEndpoint: ["端点未登记", "Endpoint not recorded"],
  unknownRole: ["角色未登记", "Role not recorded"],
  "role_spine switch": ["Spine 交换机", "Spine switches"],
  "role_leaf switch": ["Leaf 交换机", "Leaf switches"],
  "role_oob-spine": ["OOB Spine", "OOB Spine"],
  "role_oob-leaf": ["OOB Leaf", "OOB Leaf"],
  role_spine: ["Spine", "Spine"],
  role_leaf: ["Leaf", "Leaf"],
  role_host: ["计算 / 主机组", "Compute / host groups"],
  internal: [
    "组内 {{count}} 条 · {{media}}",
    "Internal: {{count}} · {{media}}",
  ],
  visible: [
    "当前对象窗口 {{count}} 个对象 · {{bundles}} 束",
    "Object window: {{count}} objects · {{bundles}} bundles",
  ],
  unresolved: [
    "{{count}} 束端点暂不可解析；请查询精确成员",
    "{{count}} bundles have unresolved display endpoints; inspect exact members",
  ],
  endpoint: ["端口 {{name}}", "Port {{name}}"],
  directory: ["设备目录 / 搜索命中", "Device directory / search matches"],
  searchHint: [
    "搜索仅高亮，保留完整结构上下文",
    "Search highlights results while preserving structural context",
  ],
  missing: ["未登记", "Not recorded"],
  reset: ["首窗", "First"],
  next: ["下一窗", "Next"],
  noStructure: [
    "当前范围没有可显示的规划设备或连接组；检查范围或规划数据。",
    "No planning devices or connection groups in this scope. Check scope or planning data.",
  ],
  memberEmpty: [
    "当前成员窗口无记录；可返回首窗或重新选择连接束。",
    "No records in this member window. Return to the first window or select a bundle.",
  ],
  retry: ["重新读取", "Retry"],
  planned: ["规划", "Planned"],
  expected: ["预期", "Expected"],
  observed: ["已观测", "Observed"],
  verified: ["已核验", "Verified"],
};
for (const [lang, index] of [
  ["zh-CN", 0],
  ["en-US", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      network: Object.fromEntries(
        Object.entries(copy).map(([key, value]) => [key, value[index]]),
      ),
    },
    true,
    true,
  );
