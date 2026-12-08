import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { Batch, S, Target } from "./ExecutionShared";

const batchKey = (cacheKey: unknown[]) => [...cacheKey, "batches"];
export function useProvisionBatches(cacheKey: unknown[], enabled = true) {
  return useInfiniteQuery({
    queryKey: batchKey(cacheKey),
    enabled,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/provision/batches", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
}

export function useProvisionDeliveries(cacheKey: unknown[], enabled = true) {
  return useInfiniteQuery({
    queryKey: [...cacheKey, "deliveries"],
    enabled,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/provision/deliveries", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
}

export function useProvisionBatch(
  cacheKey: unknown[],
  batchID?: string,
  poll = true,
) {
  return useQuery({
    queryKey: [...cacheKey, "batch", batchID],
    enabled: !!batchID,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/batches/{batch_id}", {
          signal,
          params: { path: { batch_id: batchID! } },
        })
        .then(unwrap),
    refetchInterval: (query) =>
      poll &&
      query.state.data?.targets.some(
        (target) =>
          (target.state === "armed" &&
            (!target.boot_expires_at ||
              Date.parse(target.boot_expires_at) > Date.now())) ||
          target.state === "installing" ||
          target.discovery_state === "pending" ||
          target.boot_preparation_state === "queued" ||
          target.boot_preparation_state === "running" ||
          (target.baseline?.state === "pending" &&
            !!target.baseline.collection_id),
      )
        ? 6000
        : false,
  });
}

export function useProvisionBaseline(
  cacheKey: unknown[],
  baselineID?: string,
  headers?: Record<string, string>,
) {
  return useQuery({
    queryKey: [...cacheKey, "baseline", baselineID, headers],
    enabled: !!baselineID,
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/baselines/{baseline_id}", {
          signal,
          headers,
          params: { path: { baseline_id: baselineID! } },
        })
        .then(unwrap),
  });
}

export function useProvisionTargetEvents(
  cacheKey: unknown[],
  target: Target,
  enabled = true,
) {
  return useQuery({
    queryKey: [
      ...cacheKey,
      "target-events",
      target.target_id,
      target.attempt,
      target.state,
    ],
    enabled,
    refetchInterval:
      enabled && ["armed", "installing"].includes(target.state) ? 6000 : false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/targets/{target_id}/events", {
          signal,
          params: { path: { target_id: target.target_id } },
        })
        .then(unwrap),
  });
}

export function usePinnedProvisionTarget(
  cacheKey: unknown[],
  batch?: Batch,
  assetID?: string,
) {
  return useQuery({
    queryKey: [
      ...cacheKey,
      "pinned-target",
      batch?.release_id,
      batch?.cmdb_revision_id,
      assetID,
    ],
    enabled: !!batch && !!assetID,
    queryFn: async ({ signal }) => {
      let cursor: string | undefined;
      do {
        const page: S["ProvisionPreflight"] = unwrap(
          await api.GET("/provision/preflight", {
            signal,
            params: {
              query: {
                release_id: batch!.release_id,
                cmdb_revision_id: batch!.cmdb_revision_id,
                limit: 100,
                cursor,
              },
            },
          }),
        );
        const found = page.items.find((item) => item.asset_id === assetID);
        if (found) return found;
        cursor = page.next_cursor ?? undefined;
      } while (cursor);
      return null;
    },
    staleTime: 60_000,
  });
}
