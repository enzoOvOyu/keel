import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { paths } from "@keel/api-client/schema";
import type { QuerySource } from "./CablingTraceShared";
import type { S } from "./query";
import { scopedTopologyQuery } from "./query-scope";
type G = NonNullable<paths["/topology/global"]["get"]["parameters"]["query"]>;
type N = NonNullable<paths["/topology/network"]["get"]["parameters"]["query"]>;
export function useGlobalOverview(
  source: QuerySource,
  query: Partial<G> = {},
  enabled = true,
) {
  return useQuery({
    queryKey: [...source.key, "global.v1.5", query],
    enabled: source.enabled && enabled,
    staleTime: 60_000,
    retry: false,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/global", {
          params: {
            query: {
              ...scopedTopologyQuery(source.source, query),
              view: query.view ?? "summary",
            },
          },
          signal,
        }),
      ),
  });
}
export function useNetworkOverview(
  source: QuerySource,
  query: Partial<N> = {},
  enabled = true,
) {
  return useQuery<S["TopologySubgraph"]>({
    queryKey: [...source.key, "network.v1.5", query],
    placeholderData:
      query.view === "atlas"
        ? (previous, lastQuery) => {
            if (!lastQuery) return undefined;
            const base = lastQuery.queryKey.slice(0, source.key.length);
            return JSON.stringify(base) === JSON.stringify(source.key)
              ? previous
              : undefined;
          }
        : undefined,
    enabled: source.enabled && enabled,
    staleTime: 60_000,
    retry: false,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/network", {
          params: {
            query: {
              ...scopedTopologyQuery(source.source, query),
              view: query.view ?? "fabric",
              group_by: query.group_by ?? "role_summary",
            },
          },
          signal,
        }),
      ),
  });
}
