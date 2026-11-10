import i18n from "i18next";
const words: Record<string, [string, string]> = {
  queryHistory: ["查询历史", "Query history"],
  reviewReason: ["审核说明", "Review reason"],
  reviewState: ["审核状态", "Review state"],
  sourceApproval: [
    "确认已核对采集证据，授权当前项目的人工 MIG 层级观察。不会启用 DCGM / NVML 采集器。",
    "Approve captured evidence for manual MIG hierarchy observations in this project. No DCGM/NVML collector is enabled.",
  ],
  title: ["MIG 动态资源", "MIG dynamic resources"],
  open: ["MIG 层级", "MIG hierarchy"],
  close: ["关闭 MIG 详情", "Close MIG details"],
  help: [
    "物理 GPU 保持原有身份，GI / CI 是带配置代际的动态资源。这里只记录有来源的工程事实，不配置 GPU 或调度任务。",
    "The physical GPU retains its identity. GI/CI are dynamic resources scoped to a configuration generation. This records sourced facts; it does not configure GPUs or schedule workloads.",
  ],
  hierarchy: ["GI / CI 层级", "GI / CI hierarchy"],
  observations: ["观察与审核", "Observations and review"],
  generation: ["配置代际", "Configuration generation"],
  sourceState: [
    "已观测 · 未接入实时采集器时不推断新鲜度",
    "Observed · No inferred freshness without a configured collector",
  ],
  profile: ["采集的 Profile", "Captured profile"],
  empty: [
    "该时间的已审核快照没有有效 GI / CI 实例。",
    "The reviewed snapshot has no active GI/CI instances at this time.",
  ],
  unknown: [
    "尚无已审核的 MIG 层级，不代表设备未启用 MIG。",
    "No reviewed MIG hierarchy. This does not imply MIG is disabled.",
  ],
  source: ["登记 MIG 证据来源", "Register MIG evidence source"],
  capture: ["录入 MIG 采集快照", "Record captured MIG snapshot"],
  observationHelp: [
    "采集内容先保存为候选，经人工核对后成为已观测事实。UNKNOWN 和部分快照不会删除原有实例。",
    "Captured data is retained as a candidate and becomes observed facts after review. UNKNOWN and partial snapshots never delete existing instances.",
  ],
  coverage: ["采集范围", "Coverage"],
  complete: ["完整快照", "Complete snapshot"],
  partial: ["部分采集", "Partial collection"],
  pending: ["待审核", "Pending review"],
  accepted: ["已采纳", "Accepted"],
  rejected: ["已拒绝", "Rejected"],
  noObservations: ["尚无 MIG 观察记录。", "No MIG observations yet."],
  review: ["审核 MIG 层级", "Review MIG hierarchy"],
  sourceHelp: [
    "批准来源标识和已采集证据，仅授权 gpu.mig_hierarchy，不扩大其他来源的权限。",
    "Approve a collector identity and captured evidence for gpu.mig_hierarchy only; existing registrations are not broadened.",
  ],
  captureHelp: [
    "按驱动 / DCGM / NVML 的采集证据填写真实 GI / CI 和 Profile；新配置代际必须是完整快照。资源身份由系统处理，无需填写内部 UUID。",
    "Enter real GI/CI identifiers and profiles from captured driver/DCGM/NVML evidence. A new generation requires a complete snapshot. Internal resource UUIDs are managed by the system.",
  ],
  completeImpact: [
    "完整快照会结束同一 GPU 下未保留的旧实例；新代际会结束旧层级。只有确认采集完整时才勾选。",
    "A complete snapshot ends unretained instances on this GPU; a new generation ends the old hierarchy. Select only when collection is complete.",
  ],
  decision: ["审核结论", "Review decision"],
  accept: ["采纳为已观测层级", "Accept as observed hierarchy"],
  reject: ["拒绝候选", "Reject candidate"],
  confirmReview: ["确认审核", "Confirm review"],
  reviewed: ["MIG 审核已保存", "MIG review saved"],
  zeroSnapshot: [
    "当前快照包含 0 个实例。仅完整快照经审核后才能结束原有全部实例。",
    "This snapshot contains 0 instances. Only a reviewed complete snapshot can end all existing instances.",
  ],
  parentRequired: [
    "CI 必须关联本快照的 GI，或同代际已有的有效 GI。",
    "CI requires a GI in this snapshot or an existing active GI of the same generation.",
  ],
  notCandidate: [
    "该观察未成为可审核候选，请检查来源和时间。",
    "Observation is not an eligible candidate. Check source and time.",
  ],
  captured: ["MIG 快照已保存，等待审核", "MIG snapshot saved for review"],
  selectSource: ["选择已批准的 MIG 来源", "Select approved MIG source"],
  noSource: [
    "请先登记 MIG 证据来源，或继续加载已有来源。",
    "Register a MIG evidence source first, or load more sources.",
  ],
  selectEvidence: ["选择已批准的采集证据", "Select approved captured evidence"],
  generationPlaceholder: [
    "使用采集来源的配置代际标识",
    "Use the source configuration epoch",
  ],
  observedAt: ["采集时间", "Observed at"],
  addGI: ["添加 GI", "Add GI"],
  addCI: ["添加 CI", "Add CI"],
  removeRow: ["移除此行", "Remove row"],
  loadExisting: ["继续读取同代际资源", "Load more existing resources"],
  submit: ["保存为观察候选", "Save observation candidate"],
};
const errors: Record<string, [string, string]> = {
  MIG_IDENTITY_INVALID: [
    "GI/CI 身份重复或与 GPU、配置代际不一致。",
    "GI/CI identity is duplicated or mismatches GPU/generation.",
  ],
  MIG_IDENTITY_IMMUTABLE: [
    "实例身份和 Profile 不可原位改写；重建请使用新配置代际。",
    "Instance identity/profile is immutable. Reconfiguration requires a new generation.",
  ],
  MIG_PARENT_MISMATCH: [
    "CI 的父 GI 必须属于同一 GPU 和代际，并在完整快照中保留。",
    "Parent GI must belong to the same GPU/generation and be retained in a complete snapshot.",
  ],
  MIG_COMPLETE_REQUIRED: [
    "首次或新代际必须提交完整快照。",
    "First or new generation requires a complete snapshot.",
  ],
  MIG_GENERATION_CLOSED: [
    "旧配置代际已结束，不能重新打开。",
    "The old configuration generation has ended and cannot be reopened.",
  ],
  MIG_STALE_SNAPSHOT: [
    "较旧或同一时间的快照保留为证据，不能覆盖当前层级。",
    "Older or equal-time snapshots remain evidence and cannot overwrite the current hierarchy.",
  ],
  MIG_ALREADY_REVIEWED: [
    "该观察已审核，请刷新。",
    "Observation has already been reviewed. Refresh.",
  ],
};
for (const [lang, index] of [
  ["zh-CN", 0],
  ["en-US", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      mig: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
