import i18n from "i18next";
const words: Record<string, [string, string]> = {
  inventory: ["实际硬件组成", "Observed hardware"],
  distinction: [
    "这里展示有来源的物理组件。型号预期结构保持独立，尚未观测不代表数量为零或已移除。",
    "Source-backed physical components. Model expectations remain separate; missing observations do not mean zero hardware or removal.",
  ],
  empty: [
    "尚无可读取的实际硬件记录；型号模板不会自动生成物理组件。",
    "No physical inventory records are available. Model templates do not create physical components.",
  ],
  observed: ["已观测", "Observed"],
  verified: ["已核验", "Verified"],
  evidence: ["来源证据", "Evidence"],
  lookup: ["GPU 身份查询", "GPU identity lookup"],
  lookupHelp: [
    "从 GPU UUID 查询稳定 CI、物理主机和所选时间的身份关系。",
    "Resolve a GPU UUID to its stable CI, physical host and identity context at a selected time.",
  ],
  validAt: ["事实有效时间", "Valid at"],
  knownAt: ["系统获知时间", "Known at"],
  timeHelp: [
    "留空查询当前状态；输入时间按浏览器本地时区转换为 UTC。权限始终按当前授权检查。",
    "Leave blank for current state. Entered times use the browser time zone and are sent as UTC. Current authorization always applies.",
  ],
  search: ["查询身份", "Resolve identity"],
  MATCHED: ["精确匹配", "Exact match"],
  UNRESOLVED: ["未解析", "Unresolved"],
  CANDIDATE: ["存在多个候选", "Multiple candidates"],
  CONFLICT: ["身份冲突", "Identity conflict"],
  NEW_PLANNED: ["规划身份", "Planned identity"],
  host: ["该时间的物理主机", "Physical host at this time"],
  exactModel: ["组件精确型号版本引用", "Exact component model revision"],
  epoch: ["作用域代际", "Scope generation"],
  relationship: ["时态归属与来源", "Temporal ownership & evidence"],
  aliasHelp: [
    "仅展示所选时间有效且有权读取的标识。DCGM 索引与 PCI BDF 不是全局身份。",
    "Only authorized aliases effective at the selected time are shown. DCGM indices and PCI BDF are not global identities.",
  ],
  unresolvedHelp: [
    "当前授权范围与所选时间内没有唯一匹配。不会自动合并候选或推测主机。",
    "No unique match in the authorized scope and selected time. Candidates are never automatically merged and hosts are not inferred.",
  ],
};
for (const [language, index] of [
  ["zh-CN", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    language,
    "translation",
    {
      hw: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
