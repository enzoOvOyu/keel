import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { ErrorNotice } from "../admin/common";
import type { Target, Words } from "./ExecutionShared";

export function useAlignmentLinks(target: Target, cacheKey: unknown[]) {
  return useQuery({
    queryKey: [...cacheKey, "network-plan", target.target_id],
    enabled: !!target.host_link_count,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/targets/{target_id}/network-plan", {
          params: { path: { target_id: target.target_id } },
          signal,
        })
        .then(unwrap),
  });
}

export function AlignmentNetworkPlan({
  target,
  match,
  cacheKey,
  w,
}: {
  target: Target;
  match?: string;
  cacheKey: unknown[];
  w: Words;
}) {
  const links = useAlignmentLinks(target, cacheKey);
  if (!target.host_link_count) return null;
  return (
    <section>
      <h3 className="font-semibold">
        {match
          ? w("关联端接", "Related connections")
          : w("已交接的网络端口", "Released network ports") +
            " · " +
            target.host_link_count}
      </h3>
      <ErrorNotice error={links.error} retry={() => links.refetch()} />
      {links.isLoading && (
        <p role="status">{w("读取端口…", "Loading ports…")}</p>
      )}
      <div className="max-h-72 overflow-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr>
              {[
                w("本端", "Host port"),
                w("对端设备 / 端口", "Peer / port"),
                w("网络组", "Network group"),
                "SU / Plane / Rail",
                w("规划线速", "Planned rate"),
                "Bond / RoCE",
              ].map((h) => (
                <th className="py-2 pr-3" key={h}>
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {links.data
              ?.filter(
                (l) =>
                  !match ||
                  [l.local_port_id, l.connection_id, l.bond_id].includes(match),
              )
              .sort(
                (a, b) =>
                  (a.fabric_type || a.purpose || "").localeCompare(
                    b.fabric_type || b.purpose || "",
                  ) ||
                  (a.local_port_name || "").localeCompare(
                    b.local_port_name || "",
                    undefined,
                    { numeric: true },
                  ),
              )
              .map((l) => (
                <tr className="border-t" key={l.connection_id}>
                  <td title={l.local_port_id}>
                    {l.local_port_name || l.local_port_id || "—"}
                  </td>
                  <td title={l.peer_asset_id}>
                    {l.peer_name || l.peer_asset_id} /{" "}
                    {l.peer_port_name || l.peer_port_id || "—"}
                  </td>
                  <td>
                    {[l.fabric_type, l.network_group || l.purpose]
                      .filter(Boolean)
                      .join(" · ") || "—"}
                  </td>
                  <td>
                    {[l.unit, l.plane, l.rail].filter(Boolean).join(" / ") ||
                      "—"}
                  </td>
                  <td>
                    {l.line_rate_bps ? l.line_rate_bps / 1e9 + " Gb/s" : "—"}
                  </td>
                  <td title={l.bond_id}>
                    {[
                      l.bond_id && "Bond × " + (l.bond_member_count ?? "?"),
                      l.roce_version === 2 && "RoCEv2",
                      l.roce_mode,
                      l.pfc_priorities?.length
                        ? "PFC " + l.pfc_priorities.join(", ")
                        : l.pfc_priority != null && "PFC " + l.pfc_priority,
                      l.ecn_enabled != null &&
                        "ECN " + (l.ecn_enabled ? "✓" : "−"),
                    ]
                      .filter(Boolean)
                      .join(" · ") || "—"}
                  </td>
                </tr>
              ))}
          </tbody>
        </table>
      </div>
    </section>
  );
}
