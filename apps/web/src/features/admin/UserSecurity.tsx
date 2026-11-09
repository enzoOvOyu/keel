import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import { usePermission } from "../auth/session";
import { DataGrid, Confirm } from "./common";
import { Audit } from "./Configuration";

export function UserSecurity({ userId }: { userId: string }) {
  const { t } = useTranslation();
  const canManage = usePermission("platform.users.manage");
  const canAudit = usePermission("platform.audit.read");
  const [tenantCursor, setTenantCursor] = useState<string>();
  const [sessionCursor, setSessionCursor] = useState<string>();
  const tenants = useQuery({
    queryKey: ["user-tenants", userId, tenantCursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}/tenants", {
          params: {
            path: { user_id: userId },
            query: { cursor: tenantCursor },
          },
        }),
      ),
  });
  const sessions = useQuery({
    queryKey: ["user-sessions", userId, sessionCursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}/sessions", {
          params: {
            path: { user_id: userId },
            query: { cursor: sessionCursor },
          },
        }),
      ),
  });
  return (
    <div className="mt-6 space-y-6">
      <section>
        <h2>{t("tenants")}</h2>
        <DataGrid
          items={tenants.data?.items || []}
          loading={tenants.isPending}
          error={tenants.error}
          next={tenants.data?.has_more}
          onNext={() => setTenantCursor(tenants.data?.next_cursor || undefined)}
          onRefresh={() => {
            setTenantCursor(undefined);
            void tenants.refetch();
          }}
          columns={[
            { accessorKey: "name", header: t("name") },
            { accessorKey: "code", header: t("code") },
            { accessorKey: "status", header: t("status") },
          ]}
        />
      </section>
      <section>
        <h2>{t("sessions")}</h2>
        {canManage && (
          <Confirm
            label="revokeSessions"
            run={async () => {
              unwrap(
                await api.POST("/admin/users/{user_id}/sessions/revoke", {
                  params: { path: { user_id: userId }, header: csrfHeaders() },
                }),
              );
              await sessions.refetch();
            }}
          />
        )}
        <DataGrid
          items={sessions.data?.items || []}
          loading={sessions.isPending}
          error={sessions.error}
          next={sessions.data?.has_more}
          onNext={() =>
            setSessionCursor(sessions.data?.next_cursor || undefined)
          }
          onRefresh={() => {
            setSessionCursor(undefined);
            void sessions.refetch();
          }}
          columns={[
            { accessorKey: "created_at", header: t("createdAt") },
            { accessorKey: "expires_at", header: t("expiresAt") },
            {
              accessorKey: "current",
              header: t("currentSession"),
              cell: ({ row }) => t(row.original.current ? "yes" : "no"),
            },
          ]}
        />
      </section>
      {canAudit && <Audit actorId={userId} />}
    </div>
  );
}
