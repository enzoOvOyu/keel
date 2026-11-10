import i18n from "i18next";
const words: Record<string, [string, string]> = {
  copied: ["版本链接已复制", "Revision link copied"],
  copyFailed: [
    "复制失败，可从地址栏复制链接",
    "Copy failed. Copy the link from the address bar.",
  ],
  noPermission: ["需要资产编辑权限", "Asset update permission required"],
  title: ["工程事实版本", "Engineering fact revision"],
  help: [
    "将已关联资产、精确型号与时态关系固定为可追溯的工程事实版本。实时资产工作区继续展示当前数据。",
    "Pin assigned assets, exact models and temporal relationships to a traceable engineering revision. The live asset workspace continues to show current data.",
  ],
  capture: ["保存事实版本", "Capture revision"],
  empty: [
    "尚未选择事实版本。保存后可通过此页面链接重新读取同一份版本清单。",
    "No revision selected. Capture a revision and use this page link to read the same manifest later.",
  ],
  valid: ["工程有效时间", "Effective at"],
  known: ["记录截止时间", "Knowledge cut"],
  immutable: ["不可变版本", "Immutable revision"],
  reference: ["版本引用与校验值", "Reference and checksum"],
  copyLink: ["复制版本链接", "Copy revision link"],
  description: [
    "保存当前工程范围内已授权、已关联的资产及其事实。后续变更不会覆盖此版本。",
    "Capture authorized, assigned assets and facts in the current engineering scope. Later changes do not overwrite this revision.",
  ],
  validOptional: [
    "工程有效时间（留空为当前）",
    "Effective time (current if blank)",
  ],
  boundary: [
    "待关联资产不进入版本。此操作不创建 Kickoff Release，也不执行 IP 分配或设备验收。",
    "Pending assets are excluded. This does not create a Kickoff Release, allocate IP addresses or verify hardware.",
  ],
  scopeMismatch: [
    "此版本属于其他工程范围，请切换对应项目或部署后查看。",
    "This revision belongs to another engineering scope. Select its project or deployment.",
  ],
};
const sections: Record<string, [string, string]> = {
  assets: ["资产", "Assets"],
  assignments: ["项目归属", "Assignments"],
  bindings: ["型号绑定", "Model bindings"],
  components: ["实际组件", "Components"],
  slots: ["物理槽位", "Physical slots"],
  installations: ["组件安装", "Installations"],
  realizations: ["预期对账关联", "Realizations"],
  ports: ["端口", "Ports"],
  interfaces: ["接口", "Interfaces"],
  connections: ["物理连接", "Connections"],
  placements: ["机柜位置", "Placements"],
  hardware_relations: ["硬件互连", "Hardware relations"],
  mig_configurations: ["MIG 代际", "MIG configurations"],
  mig_resources: ["MIG 实例", "MIG instances"],
  external_refs: ["外部身份", "External identities"],
  observations: ["观测证据", "Observations"],
  expected_components: ["预期组件", "Expected components"],
  expected_slots: ["预期槽位", "Expected slots"],
  expected_interfaces: ["预期接口", "Expected interfaces"],
  expected_ports: ["预期端口", "Expected ports"],
  models: ["型号版本", "Model revisions"],
};
for (const [index, locale] of ["zh-CN", "en-US"].entries())
  i18n.addResourceBundle(
    locale,
    "translation",
    {
      cmr: {
        ...Object.fromEntries(
          Object.entries(words).map(([k, v]) => [k, v[index]]),
        ),
        sections: Object.fromEntries(
          Object.entries(sections).map(([k, v]) => [k, v[index]]),
        ),
      },
    },
    true,
    true,
  );

const errors: Record<string, [string, string]> = {
  REVISION_CAPTURE_RETRY: [
    "存在并发保存，请重试；重复请求将读取已保存的版本。",
    "A concurrent capture completed. Retry to recover the saved revision.",
  ],
  REVISION_NOT_FOUND: [
    "未找到此工程事实版本，不会改为读取最新数据。",
    "Engineering revision not found. No latest-data fallback is used.",
  ],
  REVISION_ASSET_SCOPE_MISMATCH: [
    "所选资产必须已关联到指定工程范围，并具有编辑权限。",
    "Selected assets must be assigned to the requested scope and editable.",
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
