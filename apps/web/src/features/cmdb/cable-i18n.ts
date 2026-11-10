import i18n from "i18next";
const words: Record<string, [string, string]> = {
  title: ["线缆规格", "Cable specifications"],
  help: [
    "规划与现场规格分别记录，未知值可后续富化；规格登记不代表连通性验收。",
    "Record planned and observed specifications separately. Enrich unknowns later; recording specifications does not verify connectivity.",
  ],
  record: ["登记 / 更正规格", "Record / correct specifications"],
  fact: ["事实层", "Fact layer"],
  history: ["历史查询", "Historical query"],
  valid_at: ["有效时间", "Effective time"],
  known_at: ["获知时间", "Known at"],
  current: ["返回当前", "Return to current"],
  empty: [
    "此事实层与时间尚未登记线缆规格。",
    "No cable profile recorded for this fact layer and time.",
  ],
  unknown: ["未知", "Unknown"],
  cable_type: ["线缆类型", "Cable type"],
  media_type: ["介质类型", "Media"],
  connector_a_type: ["A 端连接器", "Connector A"],
  connector_b_type: ["B 端连接器", "Connector B"],
  part_number: ["部件号（可选）", "Part number (optional)"],
  length_mm: ["长度（mm，可选）", "Length (mm, optional)"],
  rated_speed_bps: ["额定速率（bit/s，可选）", "Rated speed (bit/s, optional)"],
  evidence: ["来源证据", "Source evidence"],
};
for (const [i, locale] of ["zh-CN", "en-US"].entries()) {
  i18n.addResourceBundle(
    locale,
    "translation",
    {
      cable: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[i]]),
      ),
      cm: {
        cable: i ? "Cable" : "线缆",
        bmc_or_manager: i ? "Management controller" : "管理控制器",
      },
      cmr: { sections: { cables: i ? "Cable profiles" : "线缆规格" } },
    },
    true,
    true,
  );
}

const errors: Record<string, [string, string]> = {
  CABLE_VALIDITY_CONFLICT: [
    "更正时间必须晚于该事实层上次登记的生效时间。",
    "Correction must take effect after the previous profile.",
  ],
  CABLE_ASSET_REQUIRED: [
    "仅线缆资产可以登记此规格。",
    "Cable specifications require a cable asset.",
  ],
  OBSERVATION_IN_FUTURE: [
    "观测事实不能登记在未来时间。",
    "Observed facts cannot have a future effective time.",
  ],
};
for (const [i, locale] of ["zh-CN", "en-US"].entries())
  i18n.addResourceBundle(
    locale,
    "translation",
    {
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[i]]),
      ),
    },
    true,
    true,
  );
