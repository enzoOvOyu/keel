import i18n from "i18next";
const words: Record<string, [string, string]> = {
  copied: ["快照链接已复制", "Snapshot link copied"],
  copyFailed: [
    "复制失败，可从地址栏复制链接",
    "Copy failed. Copy the link from the address bar.",
  ],
  noPermission: ["需要资产编辑权限", "Asset update permission required"],
  title: ["工程快照", "Engineering snapshot"],
  help: [
    "保存某一时刻的项目资产、型号与关系，供后续读取同一版本。资产清单仍展示当前记录。",
    "Preserve project assets, exact models and relationships at a point in time. The asset inventory continues to show current records.",
  ],
  capture: ["保存当前快照", "Save current snapshot"],
  empty: [
    "尚未选择工程快照。保存后可通过快照链接重新读取同一份资产与关系。",
    "No engineering snapshot selected. Save one and use its link to read the same assets and relationships later.",
  ],
  valid: ["工程有效时间", "Effective at"],
  known: ["记录截止时间", "Knowledge cut"],
  immutable: ["固定快照", "Fixed snapshot"],
  reference: ["快照明细与技术标识", "Snapshot details and references"],
  copyLink: ["复制快照链接", "Copy snapshot link"],
  description: [
    "保存当前项目已关联资产及其工程事实，后续修改不会覆盖此快照。",
    "Save the assigned assets and facts in the current project. Later changes do not overwrite this snapshot.",
  ],
  validOptional: [
    "工程有效时间（留空为当前）",
    "Effective time (current if blank)",
  ],
  boundary: [
    "这只保存已有数据，不执行入库、发布或验收。待关联资产不进入快照。",
    "This only captures existing data; it does not import, publish or accept delivery. Unassigned assets are excluded.",
  ],
  scopeMismatch: [
    "此快照属于其他工程范围，请切换对应项目或部署后查看。",
    "This revision belongs to another engineering scope. Select its project or deployment.",
  ],
};
const sections: Record<string, [string, string]> = {
  assets: ["资产", "Assets"],
  assignments: ["项目归属", "Assignments"],
  bindings: ["型号绑定", "Model bindings"],
  components: ["登记组件", "Registered components"],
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
const compute: Record<string, [string, string]> = {
  title: ["计算架构与端接追踪", "Compute fabric and link tracing"],
  units: ["计算单元", "Scalable units"],
  planes: ["计算网络平面", "Compute fabric planes"],
  members: ["SU 设备与机柜资源", "SU devices and rack resources"],
  trace: ["规划端接路径", "Planned link path"],
  nodes: ["节点", "nodes"],
  gpuReference: ["GPU 参考索引", "GPU reference index"],
  gpuSlot: ["GPU 槽位", "GPU slot"],
  counts: [
    "{{links}} 条端接 · {{switches}} 台交换机",
    "{{links}} links · {{switches}} switches",
  ],
  sharedCounts: [
    "共用 {{switches}} 台交换机、{{racks}} 个机柜、{{domains}} 个故障域",
    "{{switches}} shared switches, {{racks}} racks, {{domains}} domains",
  ],
  hostNicMapping: [
    "{{count}} 个本机网卡分别接入 A/B 平面",
    "{{count}} local NICs connect to both A and B",
  ],
  shared: ["存在共用设施", "Shared infrastructure"],
  separate_registered_switch_domains: [
    "已登记的交换机故障域分离",
    "Registered switch domains separated",
  ],
  incomplete: ["故障域待补", "Domain coverage incomplete"],
  unknownDomains: [
    "另有 {{count}} 台交换机未登记故障域",
    "{{count}} switches have no registered fault domain",
  ],
  single_plane: ["单计算平面", "Single compute plane"],
  noUnits: ["该快照未登记 SU。", "No SU membership captured in this snapshot."],
  noPlanes: [
    "该快照未登记计算网络平面。",
    "No compute plane captured in this snapshot.",
  ],
  noTrace: [
    "该设备在此快照没有可追踪的计算端接。",
    "No traceable compute links for this device in the snapshot.",
  ],
  access: ["主机 → Leaf", "Host → Leaf"],
  leaf_spine: ["Leaf → Spine", "Leaf → Spine"],
  spine_core: ["Spine → Core", "Spine → Core"],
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
        compute: Object.fromEntries(
          Object.entries(compute).map(([k, v]) => [k, v[index]]),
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
    "未找到此工程快照，不会改为读取最新数据。",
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
