import type { components } from "@keel/api-client/schema";
import type { NetworkWords } from "./network-demand";

export const planningLineRate = (gbps: number) =>
  gbps >= 1000 ? `${gbps / 1000} Tbps` : `${gbps} Gbps`;

type Solution = components["schemas"]["KickoffPlanningSolution"];

function groupedNetworks(solution: Solution) {
  return (solution.compute_access_review ?? []).filter(
    (group) =>
      group.selected_group_nodes === solution.compute_access_group_nodes,
  );
}

export function ComputeWiringChoice({
  solutions,
  chosen,
  locked,
  onChoose,
  w,
}: {
  solutions: Solution[];
  chosen?: string;
  locked: boolean;
  onChoose: (key: string) => void;
  w: NetworkWords;
}) {
  const groups = groupedNetworks(solutions[0]);
  return (
    <fieldset className="min-w-0 border-t px-5 pb-4" disabled={locked}>
      <legend className="px-1 text-sm font-semibold">
        {w("选择计算网接线方案", "Choose compute wiring")}
      </legend>
      <p className="mt-1 text-sm text-muted-foreground">
        {w(
          "两份接线共用本期设备和柜位。选中后可核对端接明细和线缆清单。",
          "Both alternatives use the same devices and rack positions. Select one to review its port pairs and cable list.",
        )}
      </p>
      <div className="mt-3 grid gap-3 lg:grid-cols-2">
        {solutions.map((solution) => {
          const size = solution.compute_access_group_nodes!;
          const active = chosen === solution.solution_key;
          return (
            <label
              key={solution.solution_key}
              className={`min-w-0 rounded-md border p-3 focus-within:ring-2 focus-within:ring-ring ${locked ? "" : "cursor-pointer"} ${active ? "border-primary bg-primary/5" : "border-border"}`}
            >
              <span className="flex items-center gap-2 text-sm font-semibold">
                <input
                  type="radio"
                  name="compute-wiring"
                  aria-label={w(
                    `选择每组 ${size} 台接法`,
                    `Select ${size}-node wiring`,
                  )}
                  checked={active}
                  className="size-4 accent-primary"
                  onChange={() => onChoose(solution.solution_key)}
                />
                {w(`每组 ${size} 台`, `${size} nodes per group`)}
                {active && (
                  <span className="ml-auto text-xs text-primary">
                    {locked ? w("已选用", "Adopted") : w("已选择", "Selected")}
                  </span>
                )}
              </span>
              {groupedNetworks(solution).map((group) => {
                const option = group.options.find(
                  (o) => o.group_nodes === size,
                );
                const peers =
                  group.min_leaf_peers_per_node ===
                  group.max_leaf_peers_per_node
                    ? group.max_leaf_peers_per_node
                    : `${group.min_leaf_peers_per_node}–${group.max_leaf_peers_per_node}`;
                return (
                  <span
                    key={group.network_group}
                    className="mt-2 block space-y-1 text-xs leading-relaxed tabular-nums"
                  >
                    <span className="block font-medium">
                      {group.network_group && group.network_group + " · "}
                      {w(
                        `${option?.group_count ?? 0} 个接入组 · ${group.fully_connected_nodes}/${group.planned_nodes} 台完整接入`,
                        `${option?.group_count ?? 0} access groups · ${group.fully_connected_nodes}/${group.planned_nodes} servers fully connected`,
                      )}
                    </span>
                    <span className="block">
                      {w(
                        `${group.access_links.toLocaleString()} 条接入端接 · 每台服务器连接 ${peers} 台 Leaf`,
                        `${group.access_links.toLocaleString()} access links · ${peers} Leaf peers per server`,
                      )}
                    </span>
                    {group.access_links > 0 && (
                      <span className="block text-muted-foreground">
                        {w(
                          `单台 Leaf 故障最多影响 ${group.max_affected_nodes} 台服务器，每台最多损失 ${planningLineRate(group.node_loss_gbps)} 单向线速。`,
                          `One Leaf failure affects up to ${group.max_affected_nodes} servers, costing up to ${planningLineRate(group.node_loss_gbps)} of one-way line rate per server.`,
                        )}
                      </span>
                    )}
                  </span>
                );
              })}
            </label>
          );
        })}
      </div>
      {groups.map((group) => {
        const wide = group.options.find((o) => o.group_nodes === 64);
        const network = solutions[0].compute_networks?.find(
          (n) => n.network_group === group.network_group,
        );
        const compact =
          group.planned_nodes < 32 &&
          network?.reference_id === "dgx-b300-spectrum";
        const explain = compact
          ? w(
              "当前规模沿用缩编接线，两份保留相同的物理端接。",
              "At this size both groups retain the compact physical wiring.",
            )
          : wide?.block_nodes === 32
            ? w(
                "64 台组由两个最多 32 台的独立布线块组成。改变交付分组时，物理接线保持一致。",
                "A 64-node group combines two independent wiring blocks of up to 32 nodes each. The physical cabling is the same.",
              )
            : network?.reference_id === "dgx-b300-spectrum"
              ? w(
                  "32 台接法在同一平面内将两条 Rail 配到一台 Leaf；64 台接法在每个平面为每条 Rail 独配一台 Leaf。",
                  "The 32-node layout pairs rails on each Leaf within a plane. The 64-node layout dedicates a Leaf to each rail on each plane.",
                )
              : null;
        return (
          explain && (
            <p
              key={group.network_group}
              className="mt-2 text-xs text-muted-foreground"
            >
              {group.network_group && group.network_group + " · "}
              {explain}
            </p>
          )
        );
      })}
    </fieldset>
  );
}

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
