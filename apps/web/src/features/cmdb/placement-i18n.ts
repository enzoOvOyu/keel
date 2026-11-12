import i18n from "i18next";
const words: Record<string, [string, string]> = {
  title: ["机柜位置", "Rack placement"],
  record: ["登记上架", "Record placement"],
  correct: ["更正位置", "Correct position"],
  end: ["登记下架", "End placement"],
  help: [
    "位置属于设备与机柜之间的时态关系。规划与观测分别保存，更正和下架均保留历史。",
    "Placement is a temporal relationship between asset and rack. Planned and observed facts stay separate; corrections and removal retain history.",
  ],
  rack: ["机柜", "Rack"],
  device: ["设备", "Asset"],
  start: ["起始 U", "Start U"],
  height: ["占用高度（U）", "Occupied height (U)"],
  face: ["安装面", "Mounting face"],
  front: ["前面", "Front"],
  rear: ["后面", "Rear"],
  both: ["双面", "Both"],
  chooseFace: ["选择安装面", "Select mounting face"],
  fact: ["事实层", "Fact layer"],
  planned: ["规划", "Planned"],
  observed: ["已观测", "Observed"],
  all: ["全部事实层", "All fact layers"],
  time: ["生效时间", "Effective time"],
  endTime: ["下架时间", "Removal time"],
  evidence: ["来源证据", "Source evidence"],
  exception: ["高度例外说明（如需要）", "Height exception reason (if needed)"],
  more: ["型号高度例外", "Model height exception"],
  saved: ["位置事实已保存，历史已保留", "Placement saved; history retained"],
  empty: [
    "此查询下没有已登记位置。可登记有证据的规划或实际位置。",
    "No placements match this query. Record an evidenced planned or observed location.",
  ],
  capacity: ["型号可用容量", "Model usable capacity"],
  unknownGeometry: [
    "尚无可用机柜容量。可保存有证据的规划位置，容量校验暂不可评估；观测位置需先绑定已发布的机柜型号。",
    "Rack capacity is unknown. Evidenced planned positions can be saved without capacity validation; observed positions require a published rack model.",
  ],
  geometryHelp: [
    "容量来自精确绑定的型号版本；物理尺寸、导轨和门体干涉尚不能完整评估。",
    "Capacity comes from the exact bound model revision. Physical fit, rails and door clearance cannot yet be fully evaluated.",
  ],
  fit: ["物理适配", "Physical fit"],
  notEvaluable: ["无法完整评估", "Not fully evaluable"],
  uPassed: ["U 位校验通过", "U position validated"],
  endHelp: [
    "记录明确的下架时间与证据，释放位置占用，不删除设备及历史。",
    "Record explicit removal time and evidence. Release occupancy without deleting the asset or history.",
  ],
  chooseRack: ["选择机柜查看位置", "Choose a rack to inspect placements"],
  position: ["U 位 / 安装面", "U position / face"],
  unknown: ["未知", "Unknown"],
  history: ["历史查询", "History"],
  dimensions: ["尺寸未充分确认", "Dimensions not fully confirmed"],
  conflictHelp: [
    "请查看机柜现有位置并调整 U 位或安装面；不会自动覆盖占用。",
    "Inspect existing rack placements and adjust U or face; occupied positions are never overwritten.",
  ],
  inspect: ["查看机柜位置", "Inspect rack placements"],
};
const errors: Record<string, [string, string]> = {
  PLACEMENT_OCCUPIED: [
    "所选 U 位、安装面或设备在该事实层和时间段已有占用，请调整位置。",
    "The U/face or asset is already occupied in this fact layer and interval. Adjust the position.",
  ],
  PLACEMENT_INVALID: [
    "位置不符合机柜容量、设备型号高度或归属规则，请检查输入；高度不同需填写例外说明。",
    "Placement violates capacity, model height or ownership rules. Check inputs and document any height exception.",
  ],
  RACK_GEOMETRY_REQUIRED: [
    "生效时间点没有可用的机柜型号容量，请先绑定型号并检查生效时间。",
    "No rack model capacity exists at the effective time. Bind a model and check the time.",
  ],
  PLACEMENT_TIME_INVALID: [
    "生效时间必须晚于当前记录。",
    "Effective time must follow the current record.",
  ],
  PLACEMENT_ENDED: ["位置已结束，请刷新。", "Placement has ended. Refresh."],
  PLACEMENT_RACK_REQUIRED: ["请选择机柜类型资产。", "Choose a rack asset."],
};
for (const [i, lng] of ["zh-CN", "en-US"].entries())
  i18n.addResourceBundle(
    lng,
    "translation",
    {
      rel: { mounted_at: i === 0 ? "上架位置" : "Rack placement" },
      place: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[i]]),
      ),
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[i]]),
      ),
    },
    true,
    true,
  );
