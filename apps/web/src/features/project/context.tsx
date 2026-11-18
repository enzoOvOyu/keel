import { useQuery } from "@tanstack/react-query";
import { useNavigate, useLocation, projectFromURL } from "@/routing";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { useSession } from "../auth/session";
import { Choice } from "../admin/Choice";
export function useEngineering() {
  const { session } = useSession();
  const location = useLocation();
  const project = projectFromURL();
  const deployment = new URLSearchParams(location.search).get("deployment_id");
  return useQuery({
    queryKey: ["engineering-context", session?.tenant_id, project, deployment],
    queryFn: async () => unwrap(await api.GET("/auth/engineering-context")),
    enabled: !!session,
    retry: false,
  });
}
export function EngineeringSelectors() {
  const { t } = useTranslation();
  const context = useEngineering();
  const navigate = useNavigate();
  const id = context.data?.project_id;
  const project = useQuery({
    queryKey: ["project", "selected", id],
    enabled: !!id,
    queryFn: async () =>
      unwrap(
        await api.GET("/projects/{project_id}", {
          params: { path: { project_id: id! } },
        }),
      ),
    retry: false,
  });
  return (
    <div className="w-40 min-w-0 max-w-full">
      <Choice
        kind="projects"
        value={id || ""}
        label={project.data?.name || t("p2.selectProject")}
        disabled={context.isPending}
        onChange={(projectId) => navigate(`/projects/${projectId}/overview`)}
      />
    </div>
  );
}
