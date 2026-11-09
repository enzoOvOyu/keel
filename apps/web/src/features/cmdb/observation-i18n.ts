import i18n from "i18next";
const words: Record<string, [string, string]> = {
  identityEvidence: ["身份依据", "Identity evidence"],
  boardSerial: [
    "板卡序列号 + 当前物理主机",
    "Board serial + current physical Host",
  ],
  UNKNOWN: ["未知", "Unknown"],
  NOT_OBSERVED: ["未观测到", "Not observed"],
  SOURCE_UNAVAILABLE: ["来源不可用", "Source unavailable"],
  EXPLICIT_CLEAR: ["明确清除请求", "Explicit clear request"],
  title: ["观察与身份审核", "Observations & identity review"],
  help: [
    "采集结果先保留为候选。审核身份后才写入实际组成；缺失观察不会删除组件，型号预期保持独立。",
    "Observations are retained as candidates. Identity review creates actual inventory; missing observations never remove components or change model expectations.",
  ],
  register: ["登记人工来源", "Register manual source"],
  record: ["记录硬件观察", "Record hardware observation"],
  review: ["审核身份", "Review identity"],
  empty: [
    "尚未收到该主机的硬件观察。先登记有证据的人工来源，或接入已获授权的采集器。",
    "No hardware observations for this Host. Register an evidence-backed manual source or connect an authorized collector.",
  ],
  registerHelp: [
    "批准当前用户在当前项目中的人工硬件来源和证据。不会开通 DCGM 或其他外部采集器。",
    "Approve a manual hardware source and evidence for your current project. This does not enable DCGM or another external collector.",
  ],
  recordHelp: [
    "提交有证据的真实硬件信息。提交不会直接改变规范事实，需继续审核身份。",
    "Record evidence-backed physical hardware. Submission preserves an assertion; identity review is required before canonical inventory changes.",
  ],
  collector: ["来源名称", "Source name"],
  evidencePlaceholder: [
    "工单、盘点记录或证据引用",
    "Ticket, inventory record or evidence reference",
  ],
  approval: [
    "确认你已审核该证据，并授权此来源在当前项目提交人工硬件观察。普通资产编辑权限不能登记来源。",
    "Confirm you reviewed this evidence and authorize manual hardware observations in this project. Asset editing alone cannot register a source.",
  ],
  approveSource: ["批准并登记", "Approve & register"],
  registered: ["人工来源已登记", "Manual source registered"],
  selectSource: ["选择已获授权的来源", "Select an authorized source"],
  noSource: [
    "当前用户在此项目没有已登记的人工来源。请由拥有来源管理权限的用户登记后操作。",
    "No registered manual source for you in this project. Source management permission is required to register one.",
  ],
  serial: ["组件序列号", "Component serial number"],
  runtime: ["运行时标识（可选）", "Runtime identifiers (optional)"],
  runtimeHelp: [
    "BDF 和 DCGM 索引仅在当前主机、实例和代际内有效，不能替代物理身份。填写这些字段需提供采集记录中的真实代际。",
    "BDF and DCGM indices are scoped to this Host, instance and epoch. They cannot replace physical identity. Supply the actual collection epoch when entering them.",
  ],
  unknownModel: [
    "组件型号和槽位本次保持未知；不会从主机的预期模板推断实际配置。",
    "Component model and slot remain unknown in this entry; actual configuration is not inferred from the Host template.",
  ],
  submit: ["提交待审核观察", "Submit for review"],
  recorded: [
    "观察已保留，请继续审核身份",
    "Observation retained. Continue with identity review.",
  ],
  retained: [
    "已保留提交回执，请查看状态",
    "Receipt retained. Check the observation status.",
  ],
  candidate: ["待审核", "Pending review"],
  historical: ["历史观察", "Historical"],
  rejected: ["已拒绝", "Rejected"],
  conflict: ["来源冲突", "Source conflict"],
  resolved: ["已入库", "Reconciled"],
  reviewHelp: [
    "确认来源证据与物理身份。审核只确认身份关联，实际硬件仍标记为 observed，不会伪造 verified 状态。",
    "Confirm evidence and physical identity. Review verifies the identity association; hardware facts remain observed, not verified.",
  ],
  match: ["身份处理", "Identity action"],
  newCI: ["建立新的物理组件", "Create a physical component"],
  existingHelp: [
    "发现精确匹配。请选择现有组件保持稳定 CI；矛盾身份不会被强制合并。",
    "An exact match exists. Select the existing component to preserve its CI. Contradictory identities cannot be forced to merge.",
  ],
  newHelp: [
    "未找到当前可见的匹配。提交时会再次校验身份唯一性与权限。",
    "No visible match found. Identity uniqueness and authorization are checked again on submission.",
  ],
  reason: ["审核依据", "Review rationale"],
  accept: ["确认身份并入库", "Confirm identity & reconcile"],
  reject: ["拒绝候选", "Reject candidate"],
  reviewed: ["身份审核已记录", "Identity review recorded"],
  notLoaded: [
    "当前页未找到候选，可加载后续页；若已被他人审核，请关闭后刷新。",
    "Candidate not found on this page. Load more, or close and refresh if another reviewer handled it.",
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
      obs: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
const errors: Record<string, [string, string]> = {
  IDENTITY_CONFLICT: [
    "身份标识存在冲突，不能建立重复组件或强制合并。请核对来源证据。",
    "Conflicting identities cannot be duplicated or merged. Check the source evidence.",
  ],
  IDENTITY_ALREADY_EXISTS: [
    "该物理身份已经存在，请刷新并选择有权访问的匹配组件。",
    "This physical identity already exists. Refresh and select an authorized matching component.",
  ],
  STALE_OBSERVATION: [
    "该观察早于当前事实，已保留为证据但不能覆盖当前组件。",
    "This observation predates current facts. It remains evidence and cannot overwrite inventory.",
  ],
  GPU_UUID_IMMUTABLE: [
    "GPU UUID 与已有物理身份矛盾，请拒绝候选并核实原始记录。",
    "GPU UUID contradicts the physical identity. Reject the candidate and verify the source.",
  ],
  STABLE_IDENTITY_REQUIRED: [
    "需要物理身份依据：优先 GPU UUID，或序列号与主机上下文；不能只用位置或运行时索引。",
    "Physical identity evidence is required: prefer GPU UUID, or serial plus Host context; not only position or runtime indices.",
  ],
  OBSERVATION_PRODUCER_NOT_REGISTERED: [
    "当前用户、来源和项目范围未登记，请检查工程上下文及来源授权。",
    "This actor, source and scope are not registered. Check the engineering context and source authorization.",
  ],
  OBSERVATION_EVIDENCE_NOT_APPROVED: [
    "该证据未在人工来源登记中获得批准。",
    "This evidence has not been approved for the manual source.",
  ],
  OBSERVATION_PRODUCER_DISABLED: [
    "来源已被停用，请联系来源负责人确认。",
    "The source is disabled. Contact its owner.",
  ],
  IDENTITY_EPOCH_CONFLICT: [
    "同一代际内的运行时标识矛盾，请核实采集实例和代际。",
    "Contradictory runtime identifiers within one epoch. Verify the collector instance and epoch.",
  ],
  OBSERVATION_SCHEMA_INVALID: [
    "观察字段不符合数据契约，请核对标识、代际、来源和时间。",
    "Observation fields do not match the contract. Check identifiers, epochs, source and timestamps.",
  ],
  VERIFIED_FACT_LOCKED: [
    "已核验事实受保护，普通观察不能覆盖。",
    "Verified facts cannot be overwritten by an observation.",
  ],
  FUTURE_OBSERVATION: [
    "观察时间不能晚于当前时间。",
    "Observation time cannot be in the future.",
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
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
