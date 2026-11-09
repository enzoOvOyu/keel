import { useQuery, useInfiniteQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { useSession } from "../auth/session";
import { useEngineering } from "../project/context";
export type Model = components["schemas"]["CmdbModel"];
export type Revision = components["schemas"]["CmdbModelRevision"];
export function useCatalogScope() {
  const { session } = useSession();
  const engineering = useEngineering();
  return [
    session?.tenant_id,
    engineering.data?.project_id,
    engineering.data?.deployment_id,
  ];
}
export function useRevisions(modelId?: string, published = false) {
  const scope = useCatalogScope();
  return useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "revisions", modelId, published],
    enabled: !!modelId,
    initialPageParam: undefined as string | undefined,
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}/revisions", {
          params: {
            path: { modelId: modelId! },
            query: {
              cursor: pageParam,
              limit: 50,
              ...(published ? { state: "published" as const } : {}),
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
}
export function useRevision(modelId?: string, revisionId?: string) {
  const scope = useCatalogScope();
  return useQuery({
    queryKey: ["cmdb", ...scope, "revision", modelId, revisionId],
    enabled: !!modelId && !!revisionId,
    retry: false,
    queryFn: async () => {
      const result = await api.GET(
        "/cmdb/models/{modelId}/revisions/{revisionId}",
        { params: { path: { modelId: modelId!, revisionId: revisionId! } } },
      );
      return {
        data: unwrap(result).data,
        etag: result.response.headers.get("ETag") || "",
      };
    },
  });
}
export function usePreview(
  modelId?: string,
  revisionId?: string,
  assetId?: string,
  assetRevision?: number,
) {
  const scope = useCatalogScope();
  return useInfiniteQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "model-preview",
      modelId,
      revisionId,
      assetId,
      assetRevision,
    ],
    enabled: !!modelId && !!revisionId,
    initialPageParam: undefined as string | undefined,
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}/revisions/{revisionId}/preview", {
          params: {
            path: { modelId: modelId!, revisionId: revisionId! },
            query: { asset_id: assetId, cursor: pageParam, limit: 100 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
}
export function useVariants(modelId?: string) {
  const scope = useCatalogScope();
  return useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "variants", modelId],
    enabled: !!modelId,
    initialPageParam: undefined as string | undefined,
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}/variants", {
          params: {
            path: { modelId: modelId! },
            query: { cursor: pageParam, limit: 100 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
}
