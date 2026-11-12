import { useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components, paths } from "@keel/api-client/schema";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { useSearchParams } from "@/routing";
export type S = components["schemas"];
export type Source = NonNullable<
  paths["/topology/subgraph"]["get"]["parameters"]["query"]
>;
export function useTopologySource() {
  const [params, setParams] = useSearchParams();
  const context = useEngineering();
  const { session } = useSession();
  const scenario = useQuery({
    queryKey: [
      "topology-source",
      session?.user.user_id,
      context.data?.tenant_id,
      context.data?.project_id,
      context.data?.deployment_id,
    ],
    enabled:
      !!context.data?.project_id &&
      !(params.get("revision") || params.get("cmdb_revision")),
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
  const revision =
    params.get("revision") ??
    params.get("cmdb_revision") ??
    scenario.data?.cmdb_revision_id ??
    "";
  useEffect(() => {
    if (
      !(params.get("revision") || params.get("cmdb_revision")) &&
      scenario.data?.cmdb_revision_id
    )
      setParams(
        (old) => {
          const next = new URLSearchParams(old);
          next.set("revision", scenario.data.cmdb_revision_id!);
          return next;
        },
        { replace: true },
      );
  }, [params, scenario.data?.cmdb_revision_id, setParams]);
  const source: Source = {
    project_id: context.data?.project_id ?? "",
    deployment_id: context.data?.deployment_id ?? undefined,
    scope_type: context.data?.deployment_id ? "deployment" : "project",
    cmdb_revision_id: revision,
    stage:
      (["planning", "network_implementation", "installed"] as const).find(
        (stage) => stage === params.get("stage"),
      ) ?? "planning",
    release_id: params.get("release") ?? params.get("release_id") ?? undefined,
    detail: "summary",
    network_scope: params.get("network") || undefined,
    root_id: params.get("root") || undefined,
  };
  const key = [
    "topology",
    session?.user.user_id,
    context.data?.tenant_id,
    source.project_id,
    source.deployment_id,
    context.data?.revision,
    source,
  ];
  return {
    source,
    key,
    enabled: !!revision && !!source.project_id,
    context,
    params,
    scenario,
  };
}
export function useSubgraph(
  source: ReturnType<typeof useTopologySource>,
  query: Partial<Source>,
  enabled = true,
) {
  return useQuery({
    queryKey: [...source.key, "subgraph", query],
    enabled: source.enabled && enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/subgraph", {
          params: { query: { ...source.source, ...query } },
          signal,
        }),
      ),
    retry: false,
  });
}
export type MemberQuery = NonNullable<
  paths["/topology/connections"]["get"]["parameters"]["query"]
>;
export function useConnections(
  source: ReturnType<typeof useTopologySource>,
  query: Partial<MemberQuery>,
  enabled = true,
) {
  return useQuery({
    queryKey: [...source.key, "connections", query],
    enabled: source.enabled && enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/connections", {
          params: { query: { ...source.source, ...query, view: query.view } },
          signal,
        }),
      ),
    retry: false,
  });
}
