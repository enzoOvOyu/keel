import i18n from "i18next";
const words: Record<string, [string, string]> = {
  modelFilter: ["选择型号", "Choose model"],
  modelSelected: ["已选择型号", "Model selected"],
  modelFilterHelp: [
    "搜索目录中的真实型号，选择后筛选资产。",
    "Select a real catalog model to filter assets.",
  ],
  model: ["型号 / 配置", "Model / configuration"],
  serial: ["序列号 / 身份", "Serial / identity"],
  composition: ["组件：登记 / 预期", "Components: registered / expected"],
  location: ["机柜 / U 位", "Rack / U position"],
  registeredExpected: [
    "{{registered}} / {{expected}}",
    "{{registered}} / {{expected}}",
  ],
  filters: ["更多筛选", "More filters"],
  all: ["全部", "All"],
  identity_unknown: ["未登记 SN", "No recorded serial"],
  identity_unverified: ["身份未核实", "Identity unverified"],
  identity_verified: ["身份已核实", "Identity verified"],
  identity_conflict: ["多个 SN 待核查", "Multiple serials need review"],
  pinnedAssets: ["查看版本内资产", "View captured assets"],
  pinnedHelp: [
    "这里读取保存时的资产版本。打开当前资产会进入实时详情，不会修改此快照。",
    "These are captured asset versions. Opening a current asset shows live details without changing this snapshot.",
  ],
  currentAsset: ["打开当前资产", "Open current asset"],
  unknown: ["未知", "Unknown"],
  batchEdit: ["批量编辑", "Bulk edit"],
  batchHelp: [
    "修改选中资产的名称与设备子类。身份、型号、事实层级不变；冲突按项返回。",
    "Edit selected asset names and device subtypes. Identity, model and fact layers remain unchanged; conflicts are reported per asset.",
  ],
  subtype: ["设备子类", "Device subtype"],
  saved: ["已保存", "Saved"],
  refreshFailed: ["重新读取失败项后编辑", "Reload failed items to edit"],
  summary: ["工程结构摘要", "Engineering structure summary"],
  actual: ["已登记物理组件", "Registered physical components"],
  expected: ["型号预期组件", "Expected components"],
  interfaces: ["已登记接口", "Registered interfaces"],
  connections: ["可见连接", "Visible connections"],
  summaryHelp: [
    "数量来自当前有效记录；已登记数量不代表完整发现或验收通过。预期结构与实际组件分别统计。",
    "Counts reflect current records, not discovery completeness or acceptance. Expected and physical components are counted separately.",
  ],
};
for (const [lang, index] of [
  ["zh", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      assetWork: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
