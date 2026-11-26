import { queryOptions } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";

type ProvisionDelivery = components["schemas"]["ProvisionDelivery"];

export function planningProvisionDeliveryQuery({
  projectId,
  deploymentId,
  planningRevision,
  preferredDeliveryId,
  authorization,
  enabled = true,
}: {
  projectId: string;
  deploymentId?: string | null;
  planningRevision?: string | null;
  preferredDeliveryId?: string | null;
  authorization: unknown;
  enabled?: boolean;
}) {
  return queryOptions({
    queryKey: [
      "planning-provision-delivery",
      projectId,
      deploymentId ?? null,
      planningRevision ?? null,
      preferredDeliveryId ?? null,
      authorization,
    ],
    enabled: enabled && !!projectId && !!planningRevision,
    queryFn: async ({ signal }) => {
      const headers = new Headers({ "X-Project-ID": projectId });
      if (deploymentId) headers.set("X-Deployment-ID", deploymentId);
      let matched: ProvisionDelivery | null = null;
      let cursor: string | undefined;
      // 交付列表按 UUID 分页，需按交付时间从同一规划版本选择可读回执。
      do {
        const page: components["schemas"]["ProvisionDeliveryPage"] = unwrap(
          await api.GET("/provision/deliveries", {
            headers,
            params: { query: { cursor, limit: 100 } },
            signal,
          }),
        );
        for (const delivery of page.items) {
          if (delivery.planning_revision_id !== planningRevision) continue;
          if (delivery.delivery_id === preferredDeliveryId) return delivery;
          if (
            !matched ||
            Date.parse(delivery.delivered_at) > Date.parse(matched.delivered_at)
          )
            matched = delivery;
        }
        cursor = page.next_cursor ?? undefined;
      } while (cursor);
      return matched;
    },
    staleTime: 30_000,
    retry: false,
  });
}
