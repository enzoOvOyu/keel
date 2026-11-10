import i18n from "i18next";
const words: Record<string, [string, string]> = {
  current: ["当前身份", "Current identities"],
  all: ["全部历史", "All history"],
  allHelp: [
    "包含已失效和已更正的记录，请结合有效及获知时间判断；历史记录不是当前身份。",
    "Includes expired and superseded records. Read both time ranges; historical records are not current identities.",
  ],
  cutHelp: [
    "仅显示所选有效时间与获知时间下成立的身份；未核实的来源标识不会自动成为已验证事实。",
    "Identities at the selected effective and known times. Unverified source identifiers do not become verified facts automatically.",
  ],
  query: ["按历史时间查询", "Query historical time"],
  valid: ["有效时间", "Effective time"],
  known: ["获知时间", "Known time"],
  apply: ["查询", "Apply"],
  open: ["无结束时间", "Open-ended"],
  unverified: ["未核实", "Unverified"],
  candidate: ["候选", "Candidate"],
  verified: ["已验证", "Verified"],
  rejected: ["已拒绝", "Rejected"],
};
for (const [language, index] of [
  ["zh", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    language,
    "translation",
    {
      identityHistory: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
