import i18n from "i18next";
const words: Record<string, [string, string]> = {
  assetIdentity: ["设备身份", "Device identity"],
  currentIdentity: ["确认关联当前资产", "Confirm this existing asset"],
  assetIdentityHelp: [
    "保留当前规划 CI。相同制造商与设备类别内的序列号冲突不能自动合并；更正保留旧标识历史。",
    "Keep the existing planned CI. Serial conflicts within a manufacturer/device category cannot merge assets; corrections retain prior identity history.",
  ],
  review: ["审核身份候选", "Review identity candidate"],
  title: ["历史与来源", "History & sources"],
  changes: ["资产变更", "Asset changes"],
  sources: ["来源记录", "Source receipts"],
  change: ["变更内容", "Change"],
  valid: ["事实有效时间", "Fact effective time"],
  recorded: ["记录时间", "Recorded time"],
  observed: ["来源观测时间", "Source observed time"],
  received: ["入库时间", "Received time"],
  sourceRevision: ["来源版本", "Source revision"],
  accepted: ["已接受", "Accepted"],
  unknown: ["未记录", "Not recorded"],
  timeHelp: [
    "展示资产自身的版本变更；未记录的事实有效时间保持未知，位置、连接和组件的双时态详情在对应分区查询。",
    "Asset revision changes. Unrecorded effective times remain unknown; inspect the relevant section for temporal placement, connection and component facts.",
  ],
  sourceHelp: [
    "来源受理与审核结果分别显示。候选、冲突和拒绝记录不代表已写入正式事实。",
    "Intake and review outcomes are separate. Candidate, conflicting and rejected receipts are not accepted engineering facts.",
  ],
  empty: [
    "尚无来源记录。规划资产可先建立，后续逐步富化。",
    "No source receipts yet. Planned assets can be enriched progressively.",
  ],
  assertion: ["查看来源断言", "View source assertion"],
  candidate: ["候选", "Candidate"],
  historical: ["历史来源", "Historical"],
  rejected: ["已拒绝", "Rejected"],
  conflict: ["冲突", "Conflict"],
  pending: ["待审核", "Pending review"],
  resolved: ["已处理", "Resolved"],
};
for (const [lang, index] of [
  ["zh", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      activity: {
        ...Object.fromEntries(
          Object.entries(words).map(([k, v]) => [k, v[index]]),
        ),
        events:
          lang === "zh"
            ? {
                AssetCreated: "创建规划资产",
                AssetRetired: "资产退役",
                AssetUpdated: "更新基础信息",
                ProjectAssigned: "关联工程项目",
                ProjectAssignmentClosed: "结束工程归属",
                ModelBound: "绑定型号版本",
                CableProfileRecorded: "登记线缆规格",
              }
            : {},
        fields:
          lang === "zh"
            ? {
                "hardware.inventory": "硬件清单",
                "identity.external_ref": "外部身份",
                "gpu.mig_hierarchy": "MIG 层级",
                "topology.relationship": "拓扑关系",
                "software.installed": "已安装软件",
                "runtime.allocation": "运行时分配",
              }
            : {},
      },
    },
    true,
    true,
  );
