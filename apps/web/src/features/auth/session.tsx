import { createContext, useContext, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap, setCSRF } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
type Session = components["schemas"]["Session"];
const Context = createContext<{
  session: Session | null;
  pending: boolean;
  error: unknown;
  replace: (session: Session | null) => void;
}>({ session: null, pending: true, error: null, replace: () => {} });
export function SessionProvider({
  children,
  projectId,
  deploymentId,
}: {
  children: ReactNode;
  projectId?: string;
  deploymentId?: string;
}) {
  const cache = useQueryClient();
  const query = useQuery({
    queryKey: ["session"],
    queryFn: async ({ signal }) => {
      const headers = new Headers();
      if (projectId) headers.set("X-Project-ID", projectId);
      if (deploymentId) headers.set("X-Deployment-ID", deploymentId);
      const result = await api.GET("/auth/session", { headers, signal });
      if (result.response.status === 401) {
        setCSRF("");
        return null;
      }
      const session = unwrap(result);
      setCSRF(session.csrf_token);
      return session;
    },
    retry: false,
    staleTime: 60000,
  });
  return (
    <Context.Provider
      value={{
        session: query.data || null,
        pending: query.isPending,
        error: query.error,
        replace: (session) => {
          setCSRF(session?.csrf_token || "");
          cache.setQueryData(["session"], session);
          cache.removeQueries({
            predicate: (q) => q.queryKey[0] !== "session",
          });
        },
      }}
    >
      {children}
    </Context.Provider>
  );
}
export const useSession = () => useContext(Context);
export const useCan = () => {
  const { session } = useSession();
  return (permission: string) => !!session?.permissions.includes(permission);
};
