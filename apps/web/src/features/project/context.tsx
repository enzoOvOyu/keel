import { useQuery, useMutation } from "@tanstack/react-query";
import { useNavigate, useLocation, projectFromURL } from "@/routing";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { useSession } from "../auth/session";
import { Choice } from "../admin/Choice";
import { ErrorNotice } from "../admin/common";
import { Button } from "@keel/ui/components/button";
export function useEngineering() {
  const { session } = useSession();
  const location = useLocation();
  const project = projectFromURL();
  const deployment = new URLSearchParams(location.search).get("deployment_id");
  return useQuery({
    queryKey: [
      "engineering-context",
      session?.tenant_id,
      project,
      deployment,
    ],
    queryFn: async () => unwrap(await api.GET("/auth/engineering-context")),
    enabled: !!session,
    retry: false,
  });
}
export function useSwitchEngineering() {
  const navigate = useNavigate();
  return useMutation({
    mutationFn: async (v: {
      project_id: string | null;
      deployment_id: string | null;
    }) => {
      navigate(
        v.project_id
          ? `/projects/${v.project_id}${v.deployment_id ? `?deployment_id=${v.deployment_id}` : ""}`
          : "/projects",
      );
      return v;
    },
  });
}
export function EngineeringSelectors() {
  const { t } = useTranslation();
  const context = useEngineering();
  const change = useSwitchEngineering();
  const navigate = useNavigate();
  const id = context.data?.project_id;
  const dep = context.data?.deployment_id;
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
  const deployment = useQuery({
    queryKey: ["project", "selected-deployment", id, dep],
    enabled: !!dep,
    queryFn: async () =>
      unwrap(
        await api.GET("/deployments/{deployment_id}", {
          params: { path: { deployment_id: dep! } },
        }),
      ),
    retry: false,
  });
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-2">
      <div className="w-40">
        <Choice
          kind="projects"
          value={id || ""}
          label={project.data?.name || t("p2.selectProject")}
          disabled={context.isPending || change.isPending}
          onChange={(project_id) =>
            change.mutate(
              { project_id, deployment_id: null },
              { onSuccess: () => navigate("/projects/" + project_id) },
            )
          }
        />
      </div>
      {id && (
        <>
          <div className="w-40">
            <Choice
              kind="deployments"
              project={id}
              value={dep || ""}
              label={deployment.data?.name || t("p2.selectDeployment")}
              disabled={change.isPending}
              onChange={(deployment_id) =>
                change.mutate(
                  { project_id: id, deployment_id },
                  { onSuccess: () => navigate("/projects/" + id) },
                )
              }
            />
          </div>
          {dep && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() =>
                change.mutate({ project_id: id, deployment_id: null })
              }
            >
              {t("p2.selectDeployment")}
            </Button>
          )}
        </>
      )}
      <ErrorNotice error={change.error} />
    </div>
  );
}
