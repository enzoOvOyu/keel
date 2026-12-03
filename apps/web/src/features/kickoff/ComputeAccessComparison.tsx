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
  const titles = [...new Set(networks.map(network => {
    const unit = solution.compute_units?.find(u => u.network_group === network.network_group && u.reference_id === network.reference_id);
    const label = computeReferenceName(network.reference_id);
    if (!unit) return label;
    const rack = (solution.effective_device_groups ?? []).some(g => g.network_group === network.network_group && g.asset_type === "rack_scale_system")
      || ["gb200-nvl72", "gb300-nvl72", "dgx-gb300-xdr"].includes(network.reference_id);
    return `${label} · ${w(`${unit.reference_nodes} ${rack ? "柜" : "台"}/SU`, `${unit.reference_nodes} ${rack ? "racks" : "nodes"}/SU`)}`;
  }))].filter(Boolean);
  return titles.join(" + ") || w("本期工程方案", "Current engineering plan");
}

export function ComputeWiringChoice({solutions, selected, staged, onChoose, w}: {
  solutions: Solution[]; selected: string; staged?: string | null;
  onChoose: (key: string) => void; w: NetworkWords;
}) {
  return (
    <fieldset className="min-w-0 border-t px-5 py-3">
      <legend className="px-1 text-sm font-semibold">{w("本期 SU 方案", "SU design for this project")}</legend>
      <div className="flex flex-wrap gap-2">
        {solutions.map(s => (
          <label key={s.solution_key} className={`inline-flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm focus-within:ring-2 focus-within:ring-ring ${selected === s.solution_key ? "border-primary bg-primary/5 font-medium" : "border-border"}`}>
            <input className="size-4 accent-primary" type="radio" name="compute-wiring"
              checked={selected === s.solution_key} onChange={() => onChoose(s.solution_key)} />
            {solutionTitle(s,w)}
            {staged === s.solution_key && <span className="text-xs text-primary">{w("已采用", "Adopted")}</span>}
          </label>
        ))}
      </div>
    </fieldset>
  );
}

export function ComputeAccessComparison({review: r, w}: { review: Access; w: NetworkWords }) {
  const min = r.min_leaf_peers_per_node, max = r.max_leaf_peers_per_node;
  const peers = min === max ? min : `${min}–${max}`;
  return (
    <p className="text-sm tabular-nums">
      {[
        w(`${r.access_links.toLocaleString()} 条接入端接`, `${r.access_links.toLocaleString()} access links`),
        r.fully_connected_nodes != null && w(`${r.fully_connected_nodes}/${r.planned_nodes} 台接齐全部 Rail`, `${r.fully_connected_nodes}/${r.planned_nodes} servers with all rails connected`),
        min != null && max != null && w(`每台连接 ${peers} 台 Leaf`, `${peers} Leaf peers per server`),
      ].filter(Boolean).join(" · ")}
    </p>
  );
}
