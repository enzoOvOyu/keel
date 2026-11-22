import type { components } from "@keel/api-client/schema";

export type ReviewLane = components["schemas"]["KickoffReviewLane"];
export const sourceEndpointGroup = "source_endpoint_review";

export function reviewLaneLabels(w: (zh: string, en: string) => string) {
  return {
    attention: w("需要判断", "Decision needed"),
    ready: w("可采用", "Ready to adopt"),
    dependency: w("系统待关联", "Pending association"),
    reference: w("工程参考", "Engineering reference"),
    processing: w("识别未完成", "Recognition incomplete"),
    closed: w("已处理", "Processed"),
  } satisfies Record<ReviewLane, string>;
}
