import { useEffect, useRef, useMemo } from "react";
import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components, paths } from "@keel/api-client/schema";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { useSearchParams } from "@/routing";
import { scopedTopologyQuery } from "./query-scope";
import { subgraphViewModel, connectionViewModel } from "./view-model";
export type S = components["schemas"];
export type Source = NonNullable<
  paths["/topology/subgraph"]["get"]["parameters"]["query"]
>;
export function useTopologySource() {
  const [params, setParams] = useSearchParams();
  const context = useEngineering();
  const cache = useQueryClient();
  const { session } = useSession();
  const scenario = useQuery({
    queryKey: [
      "topology-source",
      session?.user.user_id,
      context.data?.tenant_id,
      context.data?.project_id,
      context.data?.deployment_id,
      context.data?.revision,
      context.data?.permissions,
    ],
    enabled:
      !!context.data?.project_id &&
      !!context.data?.permissions.includes("kickoff.scenario.read"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}", {
          params: {
            path: { scenarioKey: "topology" },
            query: {
              project_id: context.data!.project_id!,
              deployment_id: context.data?.deployment_id ?? undefined,
            },
          },
          signal,
        }),
      ),
    retry: false,
  });
  const requestedRevision =
    params.get("revision") ?? params.get("cmdb_revision");
  const defaultRevision =
    scenario.isSuccess && !scenario.isFetching
      ? scenario.data.cmdb_revision_id
      : null;
  const revision = requestedRevision ?? defaultRevision ?? "";
  useEffect(() => {
    if (!requestedRevision && defaultRevision)
      setParams(
        (old) => {
          if (old.get("revision") || old.get("cmdb_revision")) return old;
          const next = new URLSearchParams(old);
          next.set("revision", defaultRevision);
          return next;
        },
        { replace: true },
      );
  }, [requestedRevision, defaultRevision, setParams]);
  const stage =
    (["planning", "network_implementation", "installed"] as const).find(
      (value) => value === params.get("stage"),
    ) ?? "planning";
  const installed = stage === "installed";
  const planning = stage === "planning";
  const explicitRelease = params.get("release") ?? params.get("release_id");
  const canReadReleases = !!context.data?.permissions.includes(
    "kickoff.scenario.read",
  );
  const release = useQuery({
    queryKey: [
      "topology-snapshot-release",
      session?.user.user_id,
      context.data?.tenant_id,
      context.data?.project_id,
      context.data?.deployment_id,
      context.data?.revision,
      context.data?.permissions,
      revision,
    ],
    enabled:
      !!revision &&
      !!context.data?.project_id &&
      canReadReleases &&
      planning &&
      !explicitRelease,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}/releases", {
          params: {
            path: { scenarioKey: "topology" },
            query: {
              project_id: context.data!.project_id!,
              deployment_id: context.data?.deployment_id ?? undefined,
              cmdb_revision_id: revision,
              limit: 1,
            },
          },
          signal,
        }),
      ),
    staleTime: 30_000,
    retry: false,
  });
  const published = release.data?.items.find(
    (r) => r.cmdb_revision_id === revision,
  );
  const releaseId = planning
    ? (explicitRelease ?? published?.release_id)
    : undefined;
  // 发布引用一旦选定就固定到URL；旧请求不得给新快照写回Release。
  useEffect(() => {
    if (!planning || !published || explicitRelease) return;
    setParams(
      (old) => {
        if (
          (old.get("revision") ?? old.get("cmdb_revision")) !== revision ||
          (old.has("stage") && old.get("stage") !== "planning") ||
          old.get("release") ||
          old.get("release_id")
        )
          return old;
        const next = new URLSearchParams(old);
        next.set("release", published.release_id);
        return next;
      },
      { replace: true },
    );
  }, [planning, published, explicitRelease, revision, setParams]);
  const source: Source = {
    project_id: context.data?.project_id ?? "",
    deployment_id: context.data?.deployment_id ?? undefined,
    scope_type: context.data?.deployment_id ? "deployment" : "project",
    cmdb_revision_id: revision,
    stage,
    release_id: releaseId,
    fabric_delivery_id:
      stage === "network_implementation"
        ? params.get("fabric_delivery_id") || undefined
        : undefined,
    provision_delivery_id: installed
      ? params.get("provision_delivery_id") || undefined
      : undefined,
    detail: "summary",
    network_scope: params.get("network") || undefined,
    root_id: params.get("root") || undefined,
  };
  const authorization = JSON.stringify([
    session?.permissions,
    context.data?.permissions,
    context.data?.revision,
  ]);
  const keyJSON = JSON.stringify([
    "topology",
    session?.user.user_id,
    context.data?.tenant_id,
    source.project_id,
    source.deployment_id,
    authorization,
    source,
    "topology.v1.4.cabling-trace",
  ]);
  const key = useMemo<unknown[]>(() => JSON.parse(keyJSON), [keyJSON]);
  const previous = useRef({ authorization, key });
  useEffect(() => {
    const old = previous.current;
    if (old.authorization !== authorization) {
      void cache.cancelQueries({
        predicate: (q) =>
          q.queryKey[0] === "topology" && q.queryKey[5] !== authorization,
      });
      cache.removeQueries({
        predicate: (q) =>
          q.queryKey[0] === "topology" && q.queryKey[5] !== authorization,
      });
    }
    previous.current = { authorization, key };
  }, [authorization, cache, key]);
  useEffect(
    () => () => {
      void cache.cancelQueries({ queryKey: key });
    },
    [cache, key],
  );
  return {
    source,
    key,
    enabled:
      !!revision &&
      !!source.project_id &&
      (!planning ||
        !canReadReleases ||
        !!explicitRelease ||
        !release.isPending),
    context,
    params,
    scenario,
    release,
    canReadReleases,
  };
}
export function useTopologyContext(
  source: ReturnType<typeof useTopologySource>,
  includeNetworks = true,
) {
  return useQuery({
    queryKey: [
      ...source.key.slice(0, 6),
      "context-v1.5",
      includeNetworks,
      source.source.project_id,
      source.source.deployment_id,
      source.source.cmdb_revision_id,
      source.source.stage,
      source.source.release_id,
      source.source.fabric_delivery_id,
      source.source.provision_delivery_id,
    ],
    enabled: source.enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/context", {
          params: {
            query: {
              include_networks: includeNetworks,
              project_id: source.source.project_id,
              scope_type: source.source.scope_type,
              cmdb_revision_id: source.source.cmdb_revision_id,
              stage: source.source.stage,
              deployment_id: source.source.deployment_id,
              release_id: source.source.release_id,
              fabric_delivery_id: source.source.fabric_delivery_id,
              provision_delivery_id: source.source.provision_delivery_id,
            },
          },
          signal,
        }),
      ),
    staleTime: 60_000,
    refetchInterval: includeNetworks ? false : 30_000,
    retry: false,
  });
}
export function useSubgraph(
  source: ReturnType<typeof useTopologySource>,
  query: Partial<Source>,
  enabled = true,
) {
  const result = useQuery({
    queryKey: [...source.key, "subgraph", query],
    enabled: source.enabled && enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/subgraph", {
          params: { query: scopedTopologyQuery(source.source, query) },
          signal,
        }),
      ),
    staleTime: 60_000,
    retry: false,
  });
  return {
    ...result,
    viewModel: result.data ? subgraphViewModel(result.data) : undefined,
  };
}
export type MemberQuery = NonNullable<
  paths["/topology/connections"]["get"]["parameters"]["query"]
>;
export function useConnections(
  source: ReturnType<typeof useTopologySource>,
  query: Partial<MemberQuery>,
  enabled = true,
) {
  const result = useQuery({
    placeholderData: query.view === "biofabric" ? keepPreviousData : undefined,
    queryKey: [...source.key, "connections", query],
    enabled: source.enabled && enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/connections", {
          params: {
            query: {
              ...scopedTopologyQuery(source.source, query),
              view: query.view,
            },
          },
          signal,
        }),
      ),
    staleTime: 60_000,
    retry: false,
  });
  return {
    ...result,
    viewModel: result.data?.items.map((item) =>
      connectionViewModel(result.data!.context, item),
    ),
  };
}

export type MatrixQuery = NonNullable<
  paths["/topology/matrix"]["get"]["parameters"]["query"]
>;
export function useTopologyMatrix(
  source: ReturnType<typeof useTopologySource>,
  query: Partial<MatrixQuery>,
  enabled = true,
) {
  return useQuery({
    queryKey: [...source.key, "matrix", query],
    enabled: source.enabled && enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/matrix", {
          params: { query: scopedTopologyQuery(source.source, query) },
          signal,
        }),
      ),
    staleTime: 60_000,
    retry: false,
  });
}
export function useTopologyTrace(
  source: ReturnType<typeof useTopologySource>,
  body: NonNullable<
    paths["/topology/trace"]["post"]["requestBody"]
  >["content"]["application/json"],
  query: { cursor?: string; limit?: number; detail?: "summary" | "full" } = {},
  enabled = true,
) {
  const { session } = useSession();
  return useQuery({
    queryKey: [...source.key, "trace", body, query],
    enabled: source.enabled && enabled && !!body.from_port_id,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST("/topology/trace", {
          params: {
            query: { ...source.source, ...query },
            header: { "X-CSRF-Token": session?.csrf_token ?? "" },
          },
          body,
          signal,
        }),
      ),
    staleTime: 60_000,
    retry: false,
  });
}

export function useRevisionSection(
  source: ReturnType<typeof useTopologySource>,
  section: "components" | "relationships",
  enabled = true,
) {
  const cursor = source.params.get(`hardware_${section}_cursor`) ?? undefined;
  return useQuery({
    queryKey: [...source.key, "canonical-engineering", section, cursor],
    enabled: source.enabled && enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          params: {
            path: { revisionId: source.source.cmdb_revision_id },
            query: { section, limit: 100, cursor },
          },
          signal,
        }),
      ),
    retry: false,
  });
}
