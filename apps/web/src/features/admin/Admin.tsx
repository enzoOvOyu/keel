import { Navigate, Route, Routes } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useSession } from "../auth/session";
import { Tenants, TenantDetail, Users, UserDetail, Roles } from "./Identity";
import { Settings, Storage, OIDCProviders, Audit, Logs } from "./Configuration";
import { AI } from "./AI";
export const adminNavigation = [
  ["tenants", "/admin/tenants", "platform.tenants.read"],
  ["users", "/admin/users", "platform.users.read"],
  ["roles", "/admin/roles", "platform.roles.read"],
  ["authProviders", "/admin/auth/providers", "platform.auth.providers.read"],
  ["audit", "/admin/audit", "platform.audit.read"],
  ["platformLogs", "/admin/logs", "platform.logs.read"],
  ["settings", "/admin/settings", "platform.settings.read"],
  ["objectStorage", "/admin/storage", "platform.storage.read"],
  ["aiProviders", "/admin/ai/providers", "platform.ai.providers.read"],
] as const;
export function Admin() {
  const { session } = useSession();
  const { t } = useTranslation();
  const permissions = session?.permissions || [];
  const first =
    adminNavigation.find((n) => permissions.includes(n[2]))?.[1] ||
    (session?.tenant_id ? `/admin/tenants/${session.tenant_id}` : "/403");
  return (
    <Routes>
      <Route index element={<Navigate to={first} replace />} />
      {permissions.includes("platform.tenants.read") && (
        <Route path="tenants" element={<Tenants />} />
      )}
      <Route path="tenants/:tenantId" element={<TenantDetail />} />
      {permissions.includes("platform.users.read") && (
        <>
          <Route path="users" element={<Users />} />
          <Route path="users/:userId" element={<UserDetail />} />
        </>
      )}
      {permissions.includes("platform.roles.read") && (
        <Route path="roles" element={<Roles />} />
      )}{" "}
      {permissions.includes("platform.auth.providers.read") && (
        <Route path="auth/providers" element={<OIDCProviders />} />
      )}{" "}
      {permissions.includes("platform.audit.read") && (
        <Route path="audit" element={<Audit />} />
      )}{" "}
      {permissions.includes("platform.logs.read") && (
        <Route path="logs" element={<Logs />} />
      )}{" "}
      {permissions.includes("platform.settings.read") && (
        <Route path="settings" element={<Settings />} />
      )}{" "}
      {permissions.includes("platform.storage.read") && (
        <Route path="storage" element={<Storage />} />
      )}{" "}
      {permissions.includes("platform.ai.providers.read") && (
        <Route path="ai/providers" element={<AI />} />
      )}
      <Route path="*" element={<p role="alert">{t("notAllowed")}</p>} />
    </Routes>
  );
}
