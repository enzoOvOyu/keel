import { createContext, useContext, type ReactNode } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { api, setCSRF, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
type Session = components["schemas"]["Session"];
const SessionContext = createContext<{
  session: Session | undefined;
  pending: boolean;
  replace: (s?: Session) => Promise<void>;
}>({ session: undefined, pending: true, replace: async () => {} });
export function SessionProvider({ children }: { children: ReactNode }) {
  const client = useQueryClient();
  const state = useQuery({
    queryKey: ["session"],
    queryFn: async () => {
      const result = await api.GET("/auth/session");
      if (result.response.status === 401) {
        setCSRF("");
        return null;
      }
      const data = unwrap(result);
      setCSRF(data.csrf_token);
      return data;
    },
    retry: false,
    refetchOnWindowFocus: true,
  });
  async function replace(session?: Session) {
    await client.cancelQueries();
    client.removeQueries({
      predicate: (query) => query.queryKey[0] !== "session",
    });
    setCSRF(session?.csrf_token || "");
    client.setQueryData(["session"], session || null);
  }
  return (
    <SessionContext
      value={{
        session: state.data || undefined,
        pending: state.isPending,
        replace,
      }}
    >
      {children}
    </SessionContext>
  );
}
export function useSession() {
  return useContext(SessionContext);
}
export function usePermission(code: string) {
  return useSession().session?.permissions.includes(code) || false;
}
