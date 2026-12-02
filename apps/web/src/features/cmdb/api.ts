import { newPlanningID } from "../kickoff/interactive-api";
import { useRef } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { useSession } from "../auth/session";
import { useEngineering } from "../project/context";
export type Asset = components["schemas"]["CmdbAsset"];
export const assetTypes = [
  "server",
  "switch",
  "router",
  "storage_appliance",
  "rack_scale_system",
  "compute_tray",
  "switch_tray",
  "power_shelf",
  "rack",
  "pdu",
  "ups",
  "bmc_or_manager",
  "cable",
  "other",
];
export function useAsset(id?: string) {
  const { session } = useSession();
  const scope = useEngineering();
  return useQuery({
    queryKey: [
      "cmdb",
      session?.tenant_id,
      scope.data?.project_id,
      scope.data?.deployment_id,
      "asset",
      id,
    ],
    enabled: !!id && (!!scope.data?.project_id || !!session?.tenant_id),
    retry: false,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}", {
          signal,
          params: { path: { assetId: id! } },
        }),
      ).data,
  });
}

export function useCommandHeaders() {
  const attempt = useRef<{ signature: string; key: string } | null>(null);
  return (body: unknown) => {
    const signature = JSON.stringify(body);
    if (attempt.current?.signature !== signature)
      attempt.current = { signature, key: newPlanningID() };
    return { ...csrfHeaders(), "Idempotency-Key": attempt.current.key };
  };
}
