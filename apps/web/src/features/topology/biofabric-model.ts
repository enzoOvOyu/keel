import type { S } from "./query";
// 只索引正式响应；同名端口不合并，多组端点不连成一根虚构的线。
export function bioFabricModel(
  data: Pick<S["TopologyConnections"], "items" | "cable_columns">,
) {
  const ports = new Map<string, { port: S["CmdbPort"]; owner: string }>();
  const groups = new Map<string, S["TopologyConnectionMember"][]>();
  for (const member of data.items) {
    const id = member.connection.cable_id ?? member.connection.connection_id;
    groups.set(id, [...(groups.get(id) ?? []), member]);
    for (const side of ["a", "b"] as const) {
      const port = member[`endpoint_${side}`];
      if (port)
        ports.set(port.port_id, {
          port,
          owner: member[`asset_${side}`]?.display_name ?? "—",
        });
    }
  }
  const rows = [...ports.values()].sort(
    (a, b) =>
      a.owner.localeCompare(b.owner) ||
      a.port.name.localeCompare(b.port.name, undefined, { numeric: true }) ||
      a.port.port_id.localeCompare(b.port.port_id),
  );
  const rowIndex = new Map(rows.map((row, i) => [row.port.port_id, i]));
  const columns = (data.cable_columns ?? []).map((column) => {
    const members = groups.get(column.column_id) ?? [];
    const pairs = new Set(
      members.map((m) =>
        [m.endpoint_a?.port_id ?? "?", m.endpoint_b?.port_id ?? "?"]
          .sort()
          .join(":"),
      ),
    );
    return {
      ...column,
      members,
      coherent: !column.members_partial && pairs.size === 1,
      endpoints: [
        ...new Set(
          members
            .flatMap((m) => [m.endpoint_a?.port_id, m.endpoint_b?.port_id])
            .filter((v): v is string => !!v),
        ),
      ],
    };
  });
  return { rows, rowIndex, columns };
}
