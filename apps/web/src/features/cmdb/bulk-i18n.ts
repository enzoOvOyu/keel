import i18n from "i18next";
const words: Record<string, [string, string]> = {
  bindTitle: [
    "批量绑定型号 · {{count}} 台设备",
    "Bind model · {{count}} assets",
  ],
  bindHelp: [
    "选择一个已发布的精确型号版本，统一生成预期结构。预览以首台设备为参考，每台设备仍独立检查类型、权限与版本；只处理失败的例外。",
    "Choose one published model revision to generate expected structures. Preview uses the first asset; type, authorization and revision are checked independently for each target.",
  ],
  targets: ["查看 {{count}} 台目标设备", "View {{count}} target assets"],
  selected: [
    "已选择 {{count}} 台（可跨页）",
    "{{count}} selected (across pages)",
  ],
  selectAll: ["选择本页设备", "Select assets on this page"],
  select: ["选择 {{name}}", "Select {{name}}"],
  bind: ["批量绑定型号", "Bind model"],
  clear: ["清空选择", "Clear selection"],
  export: ["导出所选", "Export selection"],
  limit: [
    "每批最多 200 台，请减少选择。",
    "Select at most 200 assets per batch.",
  ],
  sameType: [
    "请选择同一设备类型进行批量型号绑定。",
    "Select assets of the same type for model binding.",
  ],
  result: [
    "成功 {{success}} 台，失败 {{failed}} 台",
    "{{success}} succeeded, {{failed}} failed",
  ],
  status: ["处理结果", "Result"],
  succeeded: ["绑定成功", "Bound"],
  failed: ["未完成", "Not completed"],
  close: ["关闭", "Close"],
  retryFailed: ["刷新失败设备并重试", "Refresh failed assets to retry"],
};
for (const [i, locale] of ["zh-CN", "en-US"].entries())
  i18n.addResourceBundle(
    locale,
    "translation",
    {
      bulk: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[i]]),
      ),
    },
    true,
    true,
  );
