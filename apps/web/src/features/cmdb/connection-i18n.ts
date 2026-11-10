import i18n from "i18next";
const words: Record<string, [string, string]> = {
  title: ["连接关系", "Connections"],
  record: ["登记物理连接", "Record physical connection"],
  help: [
    "记录明确的点到点端接事实。规划与观测分层；登记不等于连通性、健康或验收通过。未登记线缆时保留未知。",
    "Record explicit point-to-point terminations. Planned and observed facts remain separate. Registration is not connectivity, health or acceptance proof; unregistered cables remain unknown.",
  ],
  a: ["本端端口", "Local port"],
  b: ["对端端口", "Peer port"],
  peer: ["对端设备", "Peer asset"],
  end: ["结束连接", "End connection"],
  endAt: ["结束时间", "End time"],
  closeHelp: [
    "确认连接已结束并记录证据；不会删除旧连接，端口占用与历史在同一事务更新。",
    "Record the evidenced end. The old connection remains in history and port occupancy is updated atomically.",
  ],
  empty: [
    "当前条件下没有已登记的物理连接，不代表链路未连接。",
    "No registered physical connections match this query; this does not imply disconnection.",
  ],
  unknownCable: ["线缆尚未登记", "Cable not registered"],
  cable: ["线缆", "Cable"],
  saved: ["连接事实已记录", "Connection facts recorded"],
  ended: ["连接已结束，历史已保留", "Connection ended; history retained"],
  unverified: ["未经连通性验证", "Connectivity not verified"],
  portHelp: [
    "选择已登记的 Ethernet / InfiniBand 端口。缺少端口时先到“接口与端口”登记，不能输入未知端点补齐。",
    "Select registered Ethernet / InfiniBand ports. Record missing ports in Interfaces & ports first; unknown endpoints cannot be fabricated.",
  ],
};
const errors: Record<string, [string, string]> = {
  CONNECTION_PORT_REQUIRED: [
    "该端点没有所选时间下的物理端口或映射，请核对端口事实。",
    "No evidenced physical port or mapping at this time.",
  ],
  CONNECTION_PORT_OCCUPIED: [
    "端口或线缆在该事实层和时间区间内已占用，请先核对并结束原连接。",
    "Port or cable is occupied in this fact layer and interval. Review and end the prior connection first.",
  ],
  CONNECTION_ENDPOINT_INVALID: [
    "端点类型、技术、事实层或线缆身份不匹配，请核对。",
    "Check endpoint types, technology, fact layers and cable identity.",
  ],
  CONNECTION_SCOPE_REQUIRED: [
    "两端必须属于同一获授权项目；跨项目共享尚未启用。",
    "Both endpoints must belong to the same authorized project.",
  ],
  CONNECTION_TIME_INVALID: [
    "请核对连接的生效和结束时间，不能记录未来的结束。",
    "Check the effective/end times; future ends cannot be recorded.",
  ],
  CONNECTION_ALREADY_ENDED: [
    "连接已结束，请刷新列表。",
    "Connection has already ended. Refresh the list.",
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
      conn: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[i]]),
      ),
      errors: Object.fromEntries(
        Object.entries(errors).map(([k, v]) => [k, v[i]]),
      ),
      rel: { connected_to: i === 0 ? "物理连接" : "Physical connection" },
    },
    true,
    true,
  );
