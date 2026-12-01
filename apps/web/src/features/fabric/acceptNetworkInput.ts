import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";

type S = components["schemas"];

export async function acceptNetworkInput(
  project: string,
  deployment: string | undefined,
  preparedRevision: string,
  current?: S["FabricWorkspace"],
  matched?: S["network_input"],
) {
  let chosen = matched;

  const draft = unwrap(
    await api.GET("/kickoff/scenarios/{scenarioKey}", {
      params: {
        path: { scenarioKey: "fabric" },
        query: { project_id: project, deployment_id: deployment },
      },
    }),
  );
  if (!chosen || draft.current_release_id !== chosen.release_id) {
    const check = unwrap(
      await api.POST("/kickoff/scenarios/{scenarioKey}/validate", {
        params: {
          path: { scenarioKey: "fabric" },
          query: { project_id: project, deployment_id: deployment },
          header: {
            ...csrfHeaders(),
            "Idempotency-Key": crypto.randomUUID(),
          },
        },
        body: {
          expected_revision: draft.revision,
          cmdb_revision_id: preparedRevision,
        },
      }),
    );
    const published = unwrap(
      await api.POST("/kickoff/scenarios/{scenarioKey}/releases", {
        params: {
          path: { scenarioKey: "fabric" },
          query: { project_id: project, deployment_id: deployment },
          header: {
            ...csrfHeaders(),
            "Idempotency-Key": crypto.randomUUID(),
          },
        },
        body: {
          expected_revision: draft.revision,
          readiness_id: check.readiness_id,
          scenario_revision_id: check.scenario_revision_id,
          cmdb_revision_id: preparedRevision,
          ip_plan_revision_id: null,
          acknowledged_warning_ids: [],
          reason: "Accept confirmed engineering inputs for Fabric",
        },
      }),
    );
    if (published.release_type !== "network_input")
      throw new Error("Unexpected release type");
    chosen = published;
  }
  return unwrap(
    await api.PUT("/fabric/workspace", {
      body: {
        kickoff_release_id: chosen.release_id,
        cmdb_revision_id: chosen.cmdb_revision_id,
        ip_plan_revision_id: chosen.payload.ip_plan_revision_id,
        expected_revision: current?.revision || 0,
      },
    }),
  );
}
