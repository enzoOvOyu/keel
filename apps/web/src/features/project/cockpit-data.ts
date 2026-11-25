import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useSession } from "../auth/session";
import { planningProvisionDeliveryQuery } from "../provision/delivery-query";
import { projectSummaryQuery } from "./context";

export function useCockpit(projectId: string, deployment?: string) {
  const { session } = useSession();
  const scope = [
    "engineering-cockpit",
    session?.user.user_id,
    projectId,
    deployment,
  ];
  const headers = {
    "X-Project-ID": projectId,
    ...(deployment ? { "X-Deployment-ID": deployment } : {}),
  };
  const path = { project_id: projectId };
  const query = { project_id: projectId, deployment_id: deployment };
  const read = { staleTime: 30_000, retry: false } as const;
  const project = useQuery(projectSummaryQuery(projectId, deployment));
  const overview = useQuery({
    ...read,
    queryKey: [...scope, "delivery"],
    enabled: !!project.data,
    queryFn: ({ signal }) =>
      api
        .GET("/projects/{project_id}/delivery-overview", {
          signal,
          headers,
          params: { path, query: { deployment_id: deployment } },
        })
        .then(unwrap),
  });
  const can = (permission: string) =>
    !!overview.data?.context.permissions.includes(permission);

  const mode = useQuery({
    ...read,
    queryKey: [...scope, "mode"],
    enabled: can("kickoff.import.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/mode", {
          signal,
          headers,
          params: { header: headers },
        })
        .then(unwrap),
  });
  const imports = useQuery({
    ...read,
    queryKey: [...scope, "imports"],
    enabled: can("kickoff.import.read") && mode.data?.mode === "source_import",
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/imports", {
          signal,
          headers,
          params: { query: { ...query, limit: 1 } },
        })
        .then(unwrap),
  });
  const plans = useQuery({
    ...read,
    queryKey: [...scope, "plans"],
    enabled:
      can("kickoff.import.read") &&
      mode.data?.mode === "interactive_engineering",
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/interactive/plans", {
          signal,
          headers,
          params: { header: headers, query: { limit: 1 } },
        })
        .then(unwrap),
  });
  const plan = plans.data?.items[0];
  const planImport = useQuery({
    ...read,
    queryKey: [...scope, "plan-import", plan?.import_id],
    enabled: !!plan?.import_id && !!plan.proposal,
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/imports/{importId}", {
          signal,
          headers,
          params: { path: { importId: plan!.import_id } },
        })
        .then(unwrap),
  });
  const inventory = useQuery({
    ...read,
    queryKey: [...scope, "inventory"],
    enabled: can("cmdb.assets.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/overview", {
          signal,
          headers,
          params: { query },
        })
        .then(unwrap),
  });
  const network = useQuery({
    ...read,
    queryKey: [...scope, "network"],
    enabled: can("cmdb.assets.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/projects/{projectId}/delivery-progress", {
          signal,
          headers,
          params: { path: { projectId }, query: { deployment_id: deployment } },
        })
        .then(unwrap),
  });
  const planning = useQuery({
    ...read,
    queryKey: [...scope, "planning-topology"],
    enabled:
      can("kickoff.scenario.read") &&
      (can("topology.read") || can("provision.read")),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}", {
          signal,
          headers,
          params: { path: { scenarioKey: "topology" }, query },
        })
        .then(unwrap),
  });
  const fabricInput = useQuery({
    ...read,
    queryKey: [...scope, "fabric-input"],
    enabled: can("kickoff.scenario.read") && can("fabric.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/releases", {
          signal,
          headers,
          params: {
            path: { scenarioKey: "fabric" },
            query: { ...query, limit: 1 },
          },
        })
        .then(unwrap),
  });
  const revision = planning.data?.cmdb_revision_id;
  const canReadTopology = can("topology.read") && can("cmdb.assets.read");
  const topologyContext = useQuery({
    ...read,
    queryKey: [...scope, "topology-context", revision],
    enabled: !!revision && canReadTopology,
    queryFn: ({ signal }) =>
      api
        .GET("/topology/context", {
          signal,
          headers,
          params: {
            query: {
              ...query,
              cmdb_revision_id: revision!,
              scope_type: deployment ? "deployment" : "project",
              include_networks: false,
            },
          },
        })
        .then(unwrap),
  });
  const deliveries = useQuery({
    ...read,
    queryKey: [...scope, "fabric-delivery"],
    enabled:
      can("fabric.read") &&
      (!canReadTopology ||
        !can("kickoff.scenario.read") ||
        (planning.isFetched && !revision)),
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/deliveries", {
          signal,
          headers,
          params: { query: { limit: 1 } },
        })
        .then(unwrap),
  });
  const provisionPlanningRevision =
    revision ?? deliveries.data?.items[0]?.planning_cmdb_revision_id;
  const provision = useQuery(
    planningProvisionDeliveryQuery({
      projectId,
      deploymentId: deployment,
      planningRevision: provisionPlanningRevision,
      authorization: [
        session?.user.user_id,
        overview.data?.context.permissions.join("|"),
      ],
      enabled: can("provision.read"),
    }),
  );
  const provisionID = provision.data?.delivery_id;
  const acceptance = useQuery({
    ...read,
    queryKey: [...scope, "acceptance", provisionID],
    enabled: !!provisionID && can("validation.read"),
    queryFn: async ({ signal }) => {
      const result = unwrap(
        await api.GET("/validation/acceptance", {
          signal,
          headers,
          params: { query: { limit: 10 } },
        }),
      );
      return (
        result.items.find((report) => {
          const baselines =
            report.qualification?.baselines ?? report.run.delivery_baselines;
          return (
            (report.qualification?.phase ?? report.run.delivery_phase) ===
              "installed" &&
            baselines?.planning?.revision_id === provisionPlanningRevision &&
            baselines?.provision?.id === provisionID
          );
        }) ?? null
      );
    },
  });
  const batches = useQuery({
    ...read,
    queryKey: [...scope, "batches"],
    enabled: can("autojobs.execution.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches", {
          signal,
          headers,
          params: { header: headers, query: { limit: 4 } },
        })
        .then(unwrap),
    refetchInterval: ({ state }) =>
      state.data?.items.some(
        (task) =>
          task.dispatch_state === "accepted" ||
          task.runtime?.status === "pending" ||
          task.runtime?.status === "running",
      )
        ? 10_000
        : false,
    refetchIntervalInBackground: false,
  });

  return {
    scope,
    can,
    project,
    overview,
    mode,
    imports,
    plans,
    plan,
    planImport,
    inventory,
    network,
    planning,
    topologyContext,
    fabricInput,
    deliveries,
    batches,
    provision,
    acceptance,
  };
}
