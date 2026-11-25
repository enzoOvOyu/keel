import { useQuery } from "@tanstack/react-query";
import {
  projectOverviewPath,
  useNavigate,
  useWorkspaceLocation,
} from "@/routing";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { useSession } from "../auth/session";
import { Choice } from "../admin/Choice";
export function useEngineering() {
  const { session } = useSession();
  const { projectId, deploymentId } = useWorkspaceLocation();
  return useQuery({
    queryKey: [
      "engineering-context",
      session?.user.user_id,
      session?.tenant_id,
      projectId,
      deploymentId,
    ],
    queryFn: async ({ signal }) => {
      const headers = new Headers();
      if (projectId) headers.set("X-Project-ID", projectId);
      if (deploymentId) headers.set("X-Deployment-ID", deploymentId);
      return unwrap(
        await api.GET("/auth/engineering-context", { signal, headers }),
      );
    },
    enabled: !!session,
    staleTime: 30_000,
    retry: false,
  });
}
export function projectSummaryQuery(
  projectId: string | undefined,
  deploymentId?: string,
) {
  return {
    queryKey: ["project", "summary", projectId, deploymentId],
    enabled: !!projectId,
    staleTime: 30_000,
    retry: false as const,
    queryFn: async ({ signal }: { signal: AbortSignal }) =>
      unwrap(
        await api.GET("/projects/{project_id}", {
          signal,
          params: { path: { project_id: projectId! } },
        }),
      ),
  };
}

export function EngineeringSelectors() {
  const { t } = useTranslation();
  const context = useEngineering();
  const navigate = useNavigate();
  const id = context.data?.project_id;
  const { deploymentId } = useWorkspaceLocation();
  const project = useQuery(projectSummaryQuery(id || undefined, deploymentId));
  return (
    <div className="w-40 min-w-0 max-w-full">
      <Choice
        kind="projects"
        value={id || ""}
        label={project.data?.name || t("p2.selectProject")}
        disabled={context.isPending}
        onChange={(projectId) => navigate(projectOverviewPath(projectId))}
      />
    </div>
  );
}
