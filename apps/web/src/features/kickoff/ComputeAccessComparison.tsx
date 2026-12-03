import type { components } from "@keel/api-client/schema";
import type { NetworkWords } from "./network-demand";

export const planningLineRate = (gbps: number) =>
  gbps >= 1000 ? `${gbps / 1000} Tbps` : `${gbps} Gbps`;

export function ComputeAccessComparison({
  review,
  w,
}: {
  review: components["schemas"]["KickoffComputeAccessReview"];
  w: NetworkWords;
}) {
  const expected = review.options[0]?.links_per_node;
  const selected = review.selected_group_nodes;
  const wider = review.options.find((option) => option.group_nodes === 64);
  const smaller = review.options.find((option) => option.group_nodes === 32);
  return (
    <div className="space-y-2 pt-2">
      <p className="text-sm font-medium">
        {w("计算网接入分组比较", "Compute access group comparison")}
      </p>
      <div className="overflow-x-auto">
        <table className="w-full text-left text-xs tabular-nums">
          <thead className="text-muted-foreground">
            <tr>
              {[
                w("接入组 / 物理块", "Group / wiring blocks"),
                w("本网络 Leaf 预算", "Leaf budget for network"),
                w("每节点连接的 Leaf", "Leaf peers per node"),
                w(
                  "单台 Leaf 故障影响上限",
                  "Maximum impact of one Leaf failure",
                ),
              ].map((label) => (
                <th
                  scope="col"
                  key={label}
                  className="border-b px-2 py-1.5 font-medium first:pl-0"
                >
                  {label}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {review.options.map((option) => (
              <tr
                key={option.group_nodes}
                className={
                  selected === option.group_nodes
                    ? "bg-muted/50 font-medium"
                    : ""
                }
              >
                <th scope="row" className="border-b px-2 py-2 pl-0 font-medium">
                  {w(
                    `${option.group_nodes} 台 / 组 · ${option.group_count} 组`,
                    `${option.group_nodes} per group · ${option.group_count} groups`,
                  )}
                  {option.block_nodes < option.group_nodes && (
                    <span className="block text-muted-foreground">
                      {w(
                        `每满组 ${option.group_nodes / option.block_nodes} × ${option.block_nodes} 台`,
                        `${option.group_nodes / option.block_nodes} × ${option.block_nodes} per full group`,
                      )}
                    </span>
                  )}
                  {selected === option.group_nodes && (
                    <span className="ml-1 text-primary">
                      {w("本期", "Selected")}
                    </span>
                  )}
                  {review.planned_nodes % option.group_nodes > 0 && (
                    <span className="block font-normal text-muted-foreground">
                      {w(
                        `末组 ${review.planned_nodes % option.group_nodes} 台`,
                        `Final group: ${review.planned_nodes % option.group_nodes} nodes`,
                      )}
                    </span>
                  )}
                </th>
                <td className="border-b px-2">{option.leaf_count}</td>
                <td className="border-b px-2">{option.leaves_per_node}</td>
                <td className="border-b px-2">
                  {w(
                    `${option.max_affected_nodes} 台，每台损失 ${planningLineRate(option.node_loss_gbps)}`,
                    `${option.max_affected_nodes} nodes, ${planningLineRate(option.node_loss_gbps)} lost per node`,
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {wider && smaller && (
        <p className="text-xs text-muted-foreground">
          {wider.block_nodes < wider.group_nodes
            ? w(
                "64 台组沿用两个独立的 32 台布线块。合并交付分组后，每台服务器的接线和单 Leaf 故障影响相同。",
                "A 64-node group retains two independent 32-node wiring blocks. Cabling per server and the impact of a single Leaf failure stay the same.",
              )
            : smaller.leaves_per_node < wider.leaves_per_node
              ? w(
                  "DGX B300 的 64 台参考接法为每条 Rail 在每个平面独占一台 Leaf。32 台项目接法采用 HGX 的同面双 Rail 配对。",
                  "DGX B300 reference wiring gives each rail a dedicated Leaf on each plane at 64 nodes. The 32-node project option uses HGX rail pairs per plane.",
                )
              : w(
                  "本项目双平面将八条计算链路按 4+4 分配。64 台组允许单台 Leaf 连接更多服务器。",
                  "This project splits the eight compute links 4+4 across two planes. A 64-node group allows more servers per Leaf.",
                )}
        </p>
      )}
      <p className="text-xs">
        {selected
          ? w("本期规划端接", "Planned access links")
          : w(
              "本期规划端接（按型号参考）",
              "Planned access links (model reference)",
            )}
        {" · "}
        {w(
          `${review.access_links.toLocaleString()} 条`,
          `${review.access_links.toLocaleString()} links`,
        )}
        {expected !== undefined &&
          ` / ${(expected * review.planned_nodes).toLocaleString()}`}
        {" · "}
        {review.fully_connected_nodes == null
          ? w(
              `${review.connected_nodes}/${review.planned_nodes} 台服务器有端接`,
              `${review.connected_nodes}/${review.planned_nodes} servers with links`,
            )
          : w(
              `${review.fully_connected_nodes}/${review.planned_nodes} 台服务器完整接入`,
              `${review.fully_connected_nodes}/${review.planned_nodes} servers fully connected`,
            )}
        {review.fully_connected_nodes != null &&
          review.connected_nodes > review.fully_connected_nodes &&
          w(
            `，另有 ${review.connected_nodes - review.fully_connected_nodes} 台部分接入`,
            `, ${review.connected_nodes - review.fully_connected_nodes} partially connected`,
          )}
        {" · "}
        {w(
          `实接 ${review.connected_leaves} 台 Leaf`,
          `${review.connected_leaves} connected Leaf switches`,
        )}
      </p>
      {review.access_links > 0 && (
        <p className="text-xs text-muted-foreground">
          {w(
            `按本期逐端口接线，失去一台 Leaf 最多影响 ${review.max_affected_nodes} 台服务器，单台最多损失 ${planningLineRate(review.node_loss_gbps)} 单向线速。`,
            `The planned port pairs put at most ${review.max_affected_nodes} hosts on one Leaf, with up to ${planningLineRate(review.node_loss_gbps)} of one-way line rate per affected host.`,
          )}
        </p>
      )}
    </div>
  );
}
