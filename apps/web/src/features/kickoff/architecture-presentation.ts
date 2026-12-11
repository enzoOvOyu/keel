import type { components } from "@keel/api-client/schema";
import { computeReferenceName } from "./compute-reference";

export function architecturePresentation(choice: components["schemas"]["KickoffComputeArchitectureChoice"], w: (zh: string, en: string) => string) {
  const ncp = choice.hgx_ncp_sizing;
  if (ncp) {
    const rails = ncp.rails_per_leaf === 2 ? w("双 Rail 分组", "Paired rails") : w("Rail 隔离", "Isolated rails");
    const path = ncp.access_shuffle ? w("接入经 Shuffle", "Shuffle access") : w("接入直连", "Direct access");
    const perHostLoss = ncp.rails_per_leaf * ncp.lane_gbps;
    return {
      title: w(`${ncp.tiers} 层 ${ncp.planes} 平面 · ${rails}`, `${ncp.tiers} tiers · ${ncp.planes} planes · ${rails}`),
      detail: (ncp.published_scale_point === false ? w("按本期规模推算 · ", "Project sizing · ") : "") + w(`本期 ${ncp.nodes} 台 · ${ncp.su_count} 个 SU · 每 SU 定容 ${ncp.nodes_per_su} 台 · ${path} · ${ncp.lane_gbps}G／Lane`, `${ncp.nodes} nodes · ${ncp.su_count} SUs · capacity ${ncp.nodes_per_su} nodes/SU · ${path} · ${ncp.lane_gbps}G/lane`),
      explanation: w(`单台 Leaf 故障最多影响 ${Math.min(ncp.nodes, ncp.nodes_per_su)} 台节点，每台损失 ${perHostLoss} Gb/s 单向接入能力。`, `One leaf outage affects up to ${Math.min(ncp.nodes, ncp.nodes_per_su)} nodes, each losing ${perHostLoss} Gb/s of one-way access capacity.`),
    };
  }
  const s = choice.reference_sizing;
  if (s) {
    const optics = s.optical_technology === "multi_asic_cpo" ? w("多 ASIC CPO", "Multi-ASIC CPO")
      : s.optical_technology === "single_asic_cpo" ? w("单 ASIC CPO", "Single-ASIC CPO")
      : s.optical_technology === "pluggable" ? w("光模块＋光纤", "Pluggable optics + fiber") : "";
    const path = s.access_shuffle
      ? w("托盘光模块经外部 Shuffle 配线后接入 Leaf。", "Tray optics connect to the leaf through an external shuffle panel.")
      : w("托盘光模块经光纤直达 Leaf。", "Fiber connects tray optics directly to the leaf.");
    return {
      title: [s.implementation, optics].filter(Boolean).join(" · "),
      detail: w(`${s.leaf_count} 台 Leaf、${s.spine_count} 台 Spine；每 Leaf ASIC 上联 ${s.uplinks_per_leaf} 条 Lane。`, `${s.leaf_count} leaf and ${s.spine_count} spine switches; ${s.uplinks_per_leaf} uplink lanes per leaf ASIC.`),
      explanation: [path, w(`${s.racks} 柜跨 ${s.unit_count} 个 SU，柜间采用 Spectrum-X，按 ${s.planes} 个平面、每平面 ${s.rails} 条 Rail 接入。`, `${s.racks} racks in ${s.unit_count} SU use Spectrum-X across ${s.planes} planes with ${s.rails} rails per plane.`),
        s.planes_per_switch && w(`单台 ${s.implementation} 故障会影响该机箱上 ${s.planes_per_switch} 个平面的端口。`, `Losing one ${s.implementation} affects its ports on ${s.planes_per_switch} plane(s).`)].filter(Boolean).join(" "),
    };
  }
  const title = computeReferenceName(choice.reference.reference_id);
  if (choice.access_wiring === "paired_rails") return {title: `${title} · ${w("同面双 Rail", "Paired rails")}`, detail: w("每 32 台组成一个接线块。", "32 servers per wiring block."), explanation: w("单台 Leaf 故障影响的节点较少；受影响节点在该平面损失两条 Rail。", "A leaf failure affects fewer nodes; each affected node loses two rails on that plane.")};
  if (choice.access_wiring === "basepod_ndr") return {title: `${title} · ${w("双交换机互联", "Dual-switch fabric")}`, detail: "2 × QM9700", explanation: w("节点分接两台交换机，交换机互联及 UFM 占用的端口计入定容。", "Nodes connect to both switches. Inter-switch and UFM ports are included in the port budget.")};
  const layout = choice.reference_layout;
  const detail = layout ? w(`${layout.tiers} 层 · ${layout.planes} 平面`, `${layout.tiers} tiers · ${layout.planes} planes`)
    : [choice.technology === "roce" ? "RoCEv2" : choice.technology === "infiniband" ? "InfiniBand" : "Ethernet",
      choice.reference.scalable_unit_size > 0 && w(`每 SU ${choice.reference.scalable_unit_size} ${choice.reference.form_factor === "rack_scale_system" ? "柜" : "台"}`, `${choice.reference.scalable_unit_size} ${choice.reference.form_factor === "rack_scale_system" ? "racks" : "servers"} per SU`)].filter(Boolean).join(" · ");
  return {title, detail, explanation: layout ? w("按本期托盘、Leaf 与 Spine 的已绑定端口表接线。", "Wiring follows this project's bound tray, leaf and spine port map.") : w("节点接入和交换机上联按该参考架构展开，图中线速取自本期配置。", "Node access and switch uplinks follow this reference. The diagram uses the project configurations.")};
}
