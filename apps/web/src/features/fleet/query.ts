import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useSession } from "../auth/session";

export function useFleetScopes() {
  const { session } = useSession();
  return useQuery({
    queryKey: ["fleet", "scopes", session?.user.user_id],
    enabled: !!session,
    queryFn: ({ signal }) => api.GET("/fleet/scopes", { signal }).then(unwrap),
    staleTime: 30_000,
    retry: false,
  });
}
