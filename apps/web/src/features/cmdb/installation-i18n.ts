import i18n from "i18next";
const words: Record<string, [string, string]> = {
  type: ["槽位类型", "Slot type"],
  title: ["槽位与安装", "Slots and installations"],
  help: [
    "记录有现场依据的物理槽位，再确认安装或替换。预期槽位不会自动成为真实槽位；替换保留旧组件及历史。",
    "Record evidenced physical slots, then confirm installation or replacement. Expected slots never automatically become physical slots; replacement preserves old identities and history.",
  ],
  slot: ["记录物理槽位", "Record physical slot"],
  name: ["槽位名称", "Slot name"],
  position: ["位置标记", "Position"],
  supported: ["支持的组件类型", "Supported component types"],
  install: ["安装 / 替换", "Install / replace"],
  empty: [
    "尚无物理槽位。根据设备标记或已审核资料记录一个独立安装位置。",
    "No physical slots. Record an individual mounting position from device markings or reviewed evidence.",
  ],
  records: ["安装记录", "Installation records"],
  since: ["安装时间", "Installed at"],
  remove: ["移除安装关系", "Remove installation"],
  noInstall: [
    "所选时间没有安装记录，不代表物理设备没有组件。",
    "No installations at the selected time; this does not imply no hardware.",
  ],
  formHelp: [
    "操作作用于当前设备内的真实组件，每个物理位置独占。安装事实保持已观测；移除关系不会删除组件或自动退役。",
    "Acts on physical hardware in this device; each physical position is exclusive. Facts remain observed; removal does not delete or retire the component.",
  ],
  saved: ["硬件结构已更新", "Hardware structure updated"],
  parent: ["槽位所属设备 / 组件", "Slot owner"],
  replacing: ["确认替换当前组件", "Confirm replacement of current component"],
  loadOccupants: ["继续读取安装记录", "Load more installations"],
  confirm: ["确认安装 / 替换", "Confirm installation / replacement"],
};
for (const [lang, index] of [
  ["zh-CN", 0],
  ["en-US", 1],
] as const)
  i18n.addResourceBundle(
    lang,
    "translation",
    {
      inst: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
const errors: Record<string, [string, string]> = {
  SLOT_OCCUPIED: [
    "槽位已占用，请刷新并确认替换对象。",
    "Slot occupied. Refresh and confirm the component to replace.",
  ],
  SLOT_OCCUPANT_CHANGED: [
    "槽位中的组件已变化，请刷新。",
    "Slot occupant changed. Refresh before proceeding.",
  ],
  SLOT_TYPE_MISMATCH: [
    "该槽位不支持所选组件类型。",
    "This slot does not support the selected component type.",
  ],
  SLOT_PARENT_MISMATCH: [
    "请选择当前设备内的实际组件。",
    "Select physical hardware within this device.",
  ],
  COMPONENT_CYCLE: [
    "不能将组件安装到自身或其子级。",
    "Cannot install a component below itself.",
  ],
  INSTALLATION_TIME_CONFLICT: [
    "安装时间与现有硬件事实冲突，或已有核验事实需要其对应审核流程。",
    "Installation time conflicts with inventory, or verified facts require their authority workflow.",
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
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );
