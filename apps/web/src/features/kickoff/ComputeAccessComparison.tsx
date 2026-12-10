import { architecturePresentation } from "./architecture-presentation";
import type { components } from "@keel/api-client/schema";
import type { NetworkWords } from "./network-demand";
import { computeReferenceName } from "./compute-reference";

type Solution = components["schemas"]["KickoffPlanningSolution"];
type Access = components["schemas"]["KickoffComputeAccessReview"];

export const planningLineRate = (gbps: number) =>
  gbps >= 1000 ? `${gbps / 1000} Tbps` : `${gbps} Gbps`;

export function solutionTitle(solution: Solution, w: NetworkWords) {
  if (solution.compute_access_group_nodes) {
    return w(`历史接线 · 每组 ${solution.compute_access_group_nodes} 台`,
      `Previous wiring · ${solution.compute_access_group_nodes} nodes per group`);
  }
  const networks = solution.compute_networks ?? [];
  const titles = networks.map(n => {
    const requirement = solution.effective_network_requirements?.find(r => r.network_group === n.network_group && r.plane === "compute");
    const choice = solution.compute_reference_choices?.find(group => group.network_group === n.network_group)
      ?.choices.find(choice => choice.architecture_id === requirement?.compute_architecture_id);
    if(choice?.hgx_ncp_sizing) return [n.network_group, `HGX ${choice.reference.platforms[0]?.toUpperCase() ?? ""} NVL8`, architecturePresentation(choice,w).title].filter(Boolean).join(" · ");
    const reference = choice?.reference_sizing;
    if (reference) return [networks.length > 1 && n.network_group, reference.implementation,
      w(`${reference.racks_per_su} 柜/SU`, `${reference.racks_per_su} racks/SU`),
      w(`每 Leaf ASIC ${reference.uplinks_per_leaf} 条上联 Lane`, `${reference.uplinks_per_leaf} uplink lanes per leaf ASIC`)]
      .filter(Boolean).join(" · ");
    const unit = solution.compute_units?.find(u => u.network_group === n.network_group && u.reference_id === n.reference_id);
    const rack = ["gb200-nvl72", "gb300-nvl72", "dgx-gb300-xdr"].includes(n.reference_id);
    const su = unit && w(`${unit.reference_nodes} ${rack ? "柜" : "台"}/SU`, `${unit.reference_nodes} ${rack ? "racks" : "nodes"}/SU`);
    let wiring = "";
    if (requirement?.access_wiring === "paired_rails") {
      const size = requirement.access_group_nodes;
      wiring = w(`工程接线 · 每 ${size} 台一块，双 Rail 共用 Leaf`, `Project wiring · ${size}-node blocks, two rails per Leaf`);
    } else if (requirement?.access_wiring === "basepod_ndr") {
      wiring = w("BasePOD 接线 · 双 QM9700，节点按 4＋4 接入", "BasePOD wiring · dual QM9700, 4+4 links per node");
    }
    return [networks.length > 1 && n.network_group, computeReferenceName(n.reference_id), su, wiring].filter(Boolean).join(" · ");
  });
  return titles.join(" / ") || w("本期工程方案", "Current engineering plan");
}

function leafImpact(r: Access, w: NetworkWords) {
  const f = r.leaf_failures?.[0];
  if (!f) return null;
  const loss = f.losses.map(b => w(
    `${b.nodes} 台各损失 ${planningLineRate(b.lost_gbps)}，剩余 ${planningLineRate(b.remaining_gbps)}`,
    `${b.nodes} lose ${planningLineRate(b.lost_gbps)} each, retaining ${planningLineRate(b.remaining_gbps)}`,
  )).join(" / ");
  return w(`失联 ${f.disconnected_nodes} 台，降速 ${f.degraded_nodes} 台 · ${loss}`,
    `${f.disconnected_nodes} disconnected, ${f.degraded_nodes} degraded · ${loss}`);
}

function endpointShortages(solution: Solution, w: NetworkWords) {
  const names: Record<string, string> = {
    oob: w("带外管理", "OOB"), management: w("带内管理", "In-band"),
    compute: w("计算网", "Compute"), storage: w("存储网", "Storage"),
  };
  const shortages = solution.issues.filter(issue => issue.code === "ENDPOINT_CAPACITY_GAP" && issue.detail?.required != null && issue.detail.available != null);
  const entries = shortages.map(issue => {
    const { plane, required, available, network_group } = issue.detail!;
    return [network_group, names[plane ?? ""] ?? plane,
      w(`需要 ${required} 个端口，已接 ${available} 个，缺 ${issue.count} 个`,
        `${required} ports needed, ${available} connected, ${issue.count} missing`)].filter(Boolean).join(" · ");
  });
  const remaining = (solution.unconnected_endpoints ?? 0) - shortages.reduce((sum, issue) => sum + issue.count, 0);
  if (remaining > 0) entries.push(w(`${remaining} 项端口或接线缺口`, `${remaining} other endpoint or wiring gaps`));
  return entries.join("；");
}

export function ComputeWiringChoice({ solutions, selected, staged, onChoose, w }: {
  solutions: Solution[]; selected: string; staged?: string | null;
  onChoose: (key: string) => void; w: NetworkWords;
}) {
  const selectable = solutions.length > 1;
  const Row = selectable ? "label" : "div";
  return (
    <fieldset className="min-w-0 px-4 pb-3">
      <legend className="sr-only">{w("本期网络方案", "Project network designs")}</legend>
      <div aria-hidden="true" className="py-3 text-sm font-medium">{solutions.length === 1 ? w("已确认的计算架构","Confirmed compute architecture") : w("本期候选", "Project designs")}</div>
      <div className="divide-y rounded-md border">
        {solutions.map(s => (
          <Row key={s.solution_key} className={`flex items-start gap-3 p-3 ${selectable ? "cursor-pointer focus-within:ring-2 focus-within:ring-inset focus-within:ring-ring" : ""} ${selected === s.solution_key ? "bg-primary/5" : "hover:bg-muted/40"}`}>
            {solutions.length > 1 && <input className="mt-0.5 size-4 shrink-0 accent-primary" type="radio" name="compute-wiring"
              checked={selected === s.solution_key} onChange={() => onChoose(s.solution_key)} />}
            <span className="min-w-0 space-y-1 text-sm">
              <span className="block font-medium">{solutionTitle(s, w)} {staged === s.solution_key && <span className="text-primary">{w("已采用", "Adopted")}</span>}</span>
              {s.solution_key === (staged ?? solutions[0]?.solution_key) && !staged && solutions.length > 1 &&
                <span className="block text-xs text-muted-foreground">{w("默认候选", "Default design")}</span>}
              <span className="block text-xs text-muted-foreground tabular-nums">
                {w(`${s.device_count.toLocaleString()} 台设备 · ${s.rack_count.toLocaleString()} 柜 · 已选型线缆 ${s.cable_count.toLocaleString()} 根`,
                  `${s.device_count.toLocaleString()} devices · ${s.rack_count.toLocaleString()} racks · ${s.cable_count.toLocaleString()} selected cables`)}
              </span>
              {(s.compute_access_review ?? []).map(r => {
                const impact = leafImpact(r, w);
                return impact && <span key={r.network_group} className="block text-muted-foreground tabular-nums">
                  {(s.compute_access_review?.length ?? 0) > 1 && `${r.network_group} · `}
                  {w("单台 Leaf 故障，按失联台数优先", "Single Leaf failure, ranked by disconnected nodes")} · {impact}
                </span>;
              })}
              {!!s.reference_connection_count && <span className="block text-xs text-warning">
                {w(`${s.reference_connection_count.toLocaleString()}  条参考 Lane`,
                  `${s.reference_connection_count.toLocaleString()} reference lanes`)}
              </span>}
              {(!!s.unplaced_count || !!s.unconnected_endpoints || !!s.unselected_cables) &&
                <span className="block text-xs text-warning">{[
                  s.unplaced_count > 0 && w(`${s.unplaced_count} 台待落位`, `${s.unplaced_count} unplaced`),
                  !!s.unconnected_endpoints && endpointShortages(s, w),
                  !!s.unselected_cables && w(`${s.unselected_cables} 条线缆待选型`, `${s.unselected_cables} cables to select`),
                ].filter(Boolean).join(" · ")}</span>}
            </span>
          </Row>
        ))}
      </div>
    </fieldset>
  );
}

export function ComputeAccessComparison({review: r, w}: { review: Access; w: NetworkWords }) {
  const min = r.min_leaf_peers_per_node, max = r.max_leaf_peers_per_node;
  const peers = min === max ? min : `${min}–${max}`;
  const unit = r.node_kind === "compute_tray" ? w("计算托盘", "compute trays") : w("服务器", "servers");
  const up = r.critical_uplink;
  return (
    <div className="space-y-1 text-sm tabular-nums">
      <p>{[
        w(`${r.access_links.toLocaleString()} 条接入端接`, `${r.access_links.toLocaleString()} access links`),
        r.fully_connected_nodes != null && w(`${r.fully_connected_nodes}/${r.planned_nodes} 台${unit}接齐 Rail`, `${r.fully_connected_nodes}/${r.planned_nodes} ${unit} with all rails connected`),
        min != null && max != null && w(`每台连接 ${peers} 台 Leaf`, `${peers} Leaf peers per node`),
      ].filter(Boolean).join(" · ")}</p>
      {up && <p className="break-words text-muted-foreground">{w("单条上联断开，容量损失比例最大的 Leaf", "Leaf with the largest fractional loss from one uplink")}
        {" · "}{up.leaf_key}/{up.leaf_port} ↔ {up.spine_key}/{up.spine_port}
        {" · "}{w(`该 Leaf 的单向上联 ${planningLineRate(up.lost_gbps + up.remaining_gbps)} → ${planningLineRate(up.remaining_gbps)}`,
        `One-way Leaf uplink capacity ${planningLineRate(up.lost_gbps + up.remaining_gbps)} → ${planningLineRate(up.remaining_gbps)}`)}</p>}
    </div>
  );
}
