import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useEngineering } from "../project/context";

export function useKickoffMode() {
  const scope = useEngineering();
  const project = scope.data?.project_id;
  const canRead = !!scope.data?.permissions.includes("kickoff.import.read");
  const queryKey = ["kickoff", project, "project-mode"];
  const query = useQuery({
    queryKey,
    enabled: !!project && canRead,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/mode", {
          params: { header: { "X-Project-ID": project! } },
        }),
      ),
    staleTime: 0,
    retry: false,
  });
  return {
    query,
    queryKey,
    scope,
    canRead,
    canSelect: !!scope.data?.permissions.includes("kickoff.import.create"),
  };
}
