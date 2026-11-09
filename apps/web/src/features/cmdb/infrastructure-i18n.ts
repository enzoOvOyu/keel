import i18n from "i18next";
const words: Record<string, [string, string]> = {
  scope_switch_system: ["交换机系统", "Switch system"],
  scope_rack: ["机柜", "Rack"],
  scope_pdu: ["配电单元", "PDU"],
  scope_ups: ["不间断电源", "UPS"],
  reviewReason: ["审核说明（可选）", "Review note (optional)"],
  extensions: ["版本化扩展规格", "Versioned specification extensions"],
  exampleHelp: [
    "样例只填有依据的能力，载入会替换本表单的规格、端口和来源。保存为候选后仍需人工审核。",
    "Examples contain sourced capabilities only. Loading replaces this form's specifications, ports and evidence. Human review is required before publication.",
  ],
  projectOrigin: [
    "记录当前项目为来源（仅限租户型号，不限制后续租户内复用）",
    "Record current project as origin (tenant models only; reusable within tenant)",
  ],
  connector: ["物理连接器", "Physical connector"],
  submit_review: ["提交审核", "Submit for review"],
  return_to_draft: ["退回草稿", "Return to draft"],
  publish: ["确认并发布", "Review and publish"],
  deprecate: ["停用此版本", "Deprecate revision"],
  submit_reviewHelp: [
    "检查类型、模板结构和来源覆盖后，将候选提交人工审核。",
    "Validate types, template structure and evidence coverage before human review.",
  ],
  return_to_draftHelp: [
    "保留审核记录。需要修正内容时复制为新版本，重新提交审核。",
    "Keep review history. Copy to a new revision to correct content, then submit again.",
  ],
  publishHelp: [
    "确认当前精确版本和字段来源；发布后工程内容不可修改。",
    "Confirm this exact revision and its field evidence. Published content is immutable.",
  ],
  deprecateHelp: [
    "停止新绑定，保留既有绑定和历史事实。",
    "Stop new bindings while preserving existing bindings and history.",
  ],
};
for (const [lang, i] of [
  ["zh-CN", 0],
  ["en", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      infra: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[i]]),
      ),
      errors: {
        EXTENSION_SCHEMA_INVALID: i
          ? "Invalid extension JSON Schema"
          : "扩展 JSON Schema 无效",
        EXTENSION_VALUE_INVALID: i
          ? "Extension values do not match the selected schema"
          : "扩展数据不符合选定 Schema",
        MODEL_PROFILE_INVALID: i
          ? "Invalid infrastructure profile or breakout capability"
          : "基础设施规格或 Breakout 能力无效",
        MODEL_REVIEW_REQUIRED: i
          ? "Submit for human review before publication"
          : "请先提交人工审核再发布",
        MODEL_CATEGORY_MISMATCH: i
          ? "Model category does not match asset"
          : "型号类别与资产不匹配",
      },
    },
    true,
    true,
  );
