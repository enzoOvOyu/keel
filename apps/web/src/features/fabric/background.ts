import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
type S = components["schemas"];
export function useFabricBackgroundTask(
  kind: S["FabricBackgroundTaskRequest"]["kind"],
  workspace: S["FabricWorkspace"],
  queryKey: unknown[],
  matches?: (task: S["FabricBackgroundTask"]) => boolean,
  scopeKey?: string,
) {
  const cache = useQueryClient();
  const key = [
    ...queryKey,
    "background-latest",
    workspace.revision,
    kind,
    scopeKey,
  ];
  const latest = useQuery({
    queryKey: key,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/task-records", {
          signal,
          params: {
            query: {
              kind,
              workspace_revision: workspace.revision,
              scope_key: scopeKey,
              limit: 1,
            },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const id = latest.data?.items[0]?.task_id;
  const detail = useQuery({
    queryKey: [...queryKey, "background-task", id],
    enabled: !!id,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/background-tasks/{task_id}", {
          signal,
          params: { path: { task_id: id! } },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      ["queued", "running"].includes(q.state.data?.state || "") ? 1500 : false,
    retry: false,
  });
  const create = useMutation({
    mutationFn: (
      input: Omit<S["FabricBackgroundTaskRequest"], "kind" | "request_id">,
    ) =>
      api
        .POST("/fabric/background-tasks", {
          params: { header: csrfHeaders() },
          body: { ...input, kind, request_id: crypto.randomUUID() },
        })
        .then(unwrap),
    onSuccess: async (task) => {
      await cache.cancelQueries({ queryKey: key });
      cache.setQueryData(key, { items: [task], has_more: false });
      cache.setQueryData([...queryKey, "background-task", task.task_id], task);
      void cache.invalidateQueries({ queryKey: [...queryKey, "task-records"] });
    },
  });
  const task =
    detail.data && (!matches || matches(detail.data)) ? detail.data : undefined;
  return {
    start: create.mutate,
    task,
    running:
      create.isPending || ["queued", "running"].includes(task?.state || ""),
    loading: latest.isPending,
    error: create.error || latest.error || detail.error,
  };
}
