import i18n from "i18next";
const words: Record<string, [string, string]> = {
  moduleStage: ["CMDB · 分阶段实施中", "CMDB · Phased implementation"],
  overview: ["资产总览", "Asset overview"],
  assets: ["资产清单", "Asset inventory"],
  spares: ["备件库", "Spare inventory"],
  models: ["型号目录", "Model catalog"],
  relationships: ["关系与位置", "Relationships & placement"],
  intro: [
    "从工程资产、型号基线和真实硬件关系开始工作。规划、预期与实测事实保持独立。",
    "Work with engineering assets, model baselines and physical relationships. Planned, expected and observed facts remain distinct.",
  ],
  recent: ["最近更新的资产", "Recently updated assets"],
  recentHelp: [
    "当前项目中有权读取的资产，按更新时间排序，最多展示 8 项。",
    "Up to 8 authorized assets in the current project, ordered by update time.",
  ],
  assetsHelp: [
    "查找资产、建立规划身份，进入资产 360。",
    "Find assets, create planned identities and open Asset 360.",
  ],
  modelsHelp: [
    "查看、审核和复用精确型号配置版本。",
    "Inspect, review and reuse exact model configuration revisions.",
  ],
  relationshipsHelp: [
    "按设备查看有来源的组件归属及其历史。",
    "Inspect source-backed component containment and its history by device.",
  ],
  viewAssets: ["查看资产", "View assets"],
  open: ["打开工作区", "Open workspace"],
  topology: ["Topology 工作区", "Topology workspace"],
  relationIntro: [
    "查询组件归属、物理连接、机柜位置与地址空间。各领域保留自己的事实层和历史语义。",
    "Inspect containment, physical connections, rack placement and address space. Each domain preserves its fact layers and history semantics.",
  ],
  components: ["组件归属", "Component containment"],
  connections: ["端口连接", "Port connections"],
  placements: ["机柜位置", "Rack placement"],
  later: ["该领域能力尚未开放", "This domain capability is not available yet"],
  choose: ["选择设备", "Select a device"],
  chooseHelp: [
    "搜索当前项目资产后选择设备；不会根据型号模板推测实际组件或位置。",
    "Search and select an asset in the current project. Actual components and placement are never inferred from model templates.",
  ],
  chooseFirst: [
    "选择设备以查询真实关系",
    "Select a device to query its relationships",
  ],
  search: ["搜索设备名称或标识", "Search device name or identifier"],
  noAssets: ["没有匹配的设备", "No matching devices"],
  component: ["物理组件", "Physical component"],
  parent: ["所属设备", "Containing device"],
  containment: ["组件属于设备", "Component belongs to device"],
  kind: ["关系", "Relationship"],
  allFacts: ["全部事实状态", "All fact states"],
  empty: [
    "所选设备、时间和事实状态下没有可读取的关系。未观测不代表没有硬件或连接。",
    "No readable relations for this device, time and fact state. Missing observations do not imply missing hardware or connectivity.",
  ],
  unknownIdentity: ["身份信息暂不可用", "Identity information unavailable"],
  query: ["查询关系", "Query relationships"],
  current: ["查询当前关系", "Query current relationships"],
  detail: ["打开资产 360", "Open Asset 360"],
  interval: ["有效区间", "Valid interval"],
  recorded: ["记录区间", "Recorded interval"],
  ongoing: ["至今", "Open-ended"],
  source: ["来源与证据", "Source & evidence"],
};
for (const [language, index] of [
  ["zh-CN", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    language,
    "translation",
    {
      cmw: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
