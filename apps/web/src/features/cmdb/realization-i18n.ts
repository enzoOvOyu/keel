import i18n from "i18next";
const words: Record<string, [string, string]> = {
  title: ["预期与实物对账", "Expected and physical hardware"],
  help: [
    "型号模板定义预期，已审核硬件保留独立身份。待关联表示尚未确认对应关系，不代表物理设备缺失。",
    "Model templates define expectations; reviewed hardware retains its identity. Unlinked means the correspondence is unconfirmed, not missing hardware.",
  ],
  history: ["查询历史关联", "Historical associations"],
  current: ["返回当前", "Return to current"],
  template: ["预期组件", "Expected component"],
  expected: ["预期数量", "Expected"],
  linked: ["已关联实物", "Associated"],
  unlinked: ["待关联", "Unlinked"],
  action: ["操作", "Actions"],
  readonly: [
    "历史视图或无修改权限时只读",
    "Read-only for history or without update permission",
  ],
  connect: ["关联实际组件", "Associate hardware"],
  disconnect: ["解除关联", "Close association"],
  empty: [
    "当前没有型号组件预期。先绑定已发布且包含组件模板的型号配置。",
    "No component expectations. Bind a published model configuration with component templates.",
  ],
  links: ["已确认的实物关联", "Confirmed hardware associations"],
  since: ["关联生效时间", "Effective since"],
  closeHelp: [
    "解除只结束预期对应关系，保留硬件身份及历史，不执行物理移除。",
    "Ends the expectation association and preserves identity and history. Does not physically remove hardware.",
  ],
  connectHelp: [
    "选择同一设备中已审核、类型与指定型号匹配的组件，记录关联依据。此操作不创建硬件、不代表安装或验收。",
    "Select reviewed hardware from this device with matching type and specified model. Record evidence; this creates no hardware and does not imply installation or verification.",
  ],
  loading: ["加载中…", "Loading…"],
  unavailable: ["组件详情暂不可用", "Component details unavailable"],
  saved: ["关联已更新", "Association updated"],
  remaining: ["当前待关联：{{count}}", "Currently unlinked: {{count}}"],
  hardware: ["实际组件", "Physical component"],
  select: ["选择实际组件", "Select hardware"],
  noMatch: [
    "已加载记录中没有类型和指定型号匹配的组件。可继续加载，或先在下方完成观察审核。",
    "No matching type and specified model in loaded records. Load more or review inventory below.",
  ],
  reason: ["关联说明", "Reason"],
  refresh: ["刷新资产版本后重试", "Refresh asset revision and retry"],
};
for (const [lang, index] of [
  ["zh-CN", 0],
  ["en-US", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      real: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
for (const [lang, entries] of Object.entries({
  "zh-CN": {
    EXPECTATION_FULL: "预期数量已全部关联，请刷新对账结果。",
    COMPONENT_EXPECTATION_MISMATCH: "组件类型或精确型号版本不匹配。",
  },
  "en-US": {
    EXPECTATION_FULL:
      "Expected quantity is fully associated. Refresh the comparison.",
    COMPONENT_EXPECTATION_MISMATCH:
      "Component type or exact model revision does not match.",
  },
}))
  i18n.addResourceBundle(lang, "translation", { errors: entries }, true, true);
