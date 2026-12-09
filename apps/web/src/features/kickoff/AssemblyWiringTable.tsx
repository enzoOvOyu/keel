import type { components } from "@keel/api-client/schema";

type Line = components["schemas"]["KickoffAssemblyWiringLine"];
type Words = (zh: string, en: string) => string;

export function AssemblyWiringTable({ rows, w }: { rows?: Line[]; w: Words }) {
  if (!rows?.length) return null;
  const destinations: Record<string, string> = {
    "@row": w("行尾管理交换机", "End-of-row management switch"),
    "@aggregation": w("带外汇聚交换机", "OOB aggregation switch"),
  };
  const peer = (path: string) => destinations[path] ?? path;
  return (
    <section
      className="min-w-0 border-t px-4 py-3"
      aria-label={w("整柜管理配线", "Rack management wiring")}
    >
      <h4 className="mb-2 text-sm font-semibold">
        {w("整柜管理配线", "Rack management wiring")}
      </h4>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm tabular-nums">
          <thead className="text-xs text-muted-foreground">
            <tr>
              {[
                w("端口或随柜物料", "Port or included material"),
                w("接入位置", "Destination"),
                w("速率", "Rate"),
                w("每柜", "Per rack"),
                w("本期", "Total"),
              ].map((label) => (
                <th className="px-2 py-1 font-medium" key={label}>
                  {label}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => (
              <tr
                className="border-t"
                key={JSON.stringify([row.group_key, row.source, row.target])}
              >
                <td className="px-2 py-1.5">{peer(row.source)}</td>
                <td className="px-2">
                  {row.included_material
                    ? w("柜内随附", "Included in rack")
                    : peer(row.target)}
                </td>
                <td className="px-2">
                  {row.rate_bps ? `${row.rate_bps / 1e9}G` : "—"}
                </td>
                <td className="px-2">{row.per_rack}</td>
                <td className="px-2">{row.quantity.toLocaleString()}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
