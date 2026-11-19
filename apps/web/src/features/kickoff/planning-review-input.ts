import type { components } from "@keel/api-client/schema";

type PlanningInput = components["schemas"]["KickoffInteractiveInput"];

export function computeQuantityConflict(input?: PlanningInput) {
  if (
    !input ||
    input.device_groups.some(
      (group) => group.asset_type === "rack_scale_system",
    )
  )
    return undefined;

  const quantities = new Map<number, string>();
  for (const objective of input.objectives) {
    for (const clause of objective.split(/[；;。！？\n]/)) {
      // Compare explicit project-wide quantities only. Free-form constraints stay with the planning Skill.
      const text = clause.trim();
      const match =
        text.match(
          /^(?:(?:本次|本项目|项目)\s*)?(?:(?:仅)?(?:规划|部署|需要|要求|计划|配置)\s*)?(\d+|\d{1,3}(?:,\d{3})+)\s*台\s*(?:GPU\s*)?计算服务器(?=$|[，,])/iu,
        ) ??
        text.match(
          /^(?:(?:this project (?:will )?)?(?:plans? (?:for )?|deploys? |requires? |needs? ))?(\d+|\d{1,3}(?:,\d{3})+)\s+(?:GPU\s+)?compute servers?(?=$|[,.!?])/i,
        );
      if (match)
        quantities.set(Number(match[1].replaceAll(",", "")), objective);
    }
  }
  if (quantities.size !== 1) return undefined;
  const [[target, objective]] = quantities;
  const demand = input.device_groups
    .filter(
      (group) => group.asset_type === "server" && group.purpose === "compute",
    )
    .reduce((sum, group) => sum + group.quantity, 0);
  return target !== demand ? { target, demand, objective } : undefined;
}
