import { TopologyPreparation } from "./features/kickoff/TopologyPreparation";
import { lazy, Suspense } from "react";
const TopologyWorkspace = lazy(() =>
  import("./features/topology/Workspace").then((m) => ({
    default: m.TopologyWorkspace,
  })),
);
import { KickoffWorkspace } from "./features/kickoff/Workspace";
import { CMDBOverview } from "./features/cmdb/Overview";
import { Relationships } from "./features/cmdb/Relationships";
import { ModelCatalog, ModelDetail } from "./features/cmdb/Catalog";
import { Assets } from "./features/cmdb/Assets";
import { AssetDetail } from "./features/cmdb/Detail";
import { Projects, ProjectDetail } from "./features/project/Projects";
import { Navigate, Route, Routes, useLocation } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { Skeleton } from "@keel/ui/components/skeleton";
import { useSession, useCan } from "./features/auth/session";
import { Login, CredentialPage } from "./features/auth/Login";
import {
  Workspace,
  Overview,
  Planned,
  adminPages,
} from "./features/admin/Workspace";
import {
  Tenants,
  TenantCreate,
  TenantDetail,
  Users,
  UserDetail,
} from "./features/admin/Identity";
import { Roles, RoleEditor } from "./features/admin/Roles";
import {
  Providers,
  ProviderEditor,
  Settings,
  Storage,
} from "./features/admin/Config";
import { Activity } from "./features/admin/Activity";
import { ErrorNotice } from "./features/admin/common";
function Gate({
  permission,
  children,
}: {
  permission: string;
  children: React.ReactNode;
}) {
  const can = useCan();
  const { t } = useTranslation();
  return can(permission) ? children : <p role="alert">{t("p1.notAllowed")}</p>;
}
export function App() {
  const { session, pending, error } = useSession();
  const { pathname } = useLocation();
  const can = useCan();
  if (pathname === "/accept-invitation") return <CredentialPage />;
  if (pending)
    return (
      <div className="p-8">
        <Skeleton className="h-12 w-56" />
        <Skeleton className="mt-6 h-48" />
      </div>
    );
  if (error)
    return (
      <div className="p-8">
        <ErrorNotice error={error} retry={() => window.location.reload()} />
      </div>
    );
  if (!session)
    return pathname === "/login" ? <Login /> : <Navigate to="/login" replace />;
  if (session.user.must_change_password || pathname === "/change-password")
    return <CredentialPage />;
  if (pathname === "/login") return <Navigate to="/" replace />;
  const first = adminPages.find((x) => can(x[2]))?.[1] || "/";
  return (
    <Workspace>
      <Routes>
        <Route path="/" element={<Overview />} />
        <Route
          path="/cmdb"
          element={<Navigate to="/cmdb/overview" replace />}
        />
        <Route path="/cmdb/overview" element={<CMDBOverview />} />
        <Route path="/cmdb/relationships" element={<Relationships />} />
        <Route path="/cmdb/models" element={<ModelCatalog />} />
        <Route path="/cmdb/models/:modelId" element={<ModelDetail />} />
        <Route path="/cmdb/assets" element={<Assets />} />
        <Route path="/cmdb/assets/:assetId" element={<AssetDetail />} />
        <Route path="/kickoff/scenarios" element={<TopologyPreparation />} />
        <Route path="/kickoff" element={<KickoffWorkspace />} />
        <Route path="/kickoff/imports" element={<KickoffWorkspace />} />
        <Route path="/kickoff/results" element={<KickoffWorkspace />} />
        <Route
          path="/kickoff/results/:importId"
          element={<KickoffWorkspace />}
        />
        <Route
          path="/topology"
          element={
            <Suspense fallback={<Skeleton className="h-96" />}>
              <TopologyWorkspace />
            </Suspense>
          }
        />
        <Route
          path="/topology/:workspace"
          element={
            <Suspense fallback={<Skeleton className="h-96" />}>
              <TopologyWorkspace />
            </Suspense>
          }
        />
        <Route path="/projects" element={<Projects />} />
        <Route path="/projects/:projectId" element={<ProjectDetail />} />
        <Route path="/admin" element={<Navigate to={first} replace />} />
        <Route
          path="/admin/tenants"
          element={
            <Gate permission="platform.tenants.read">
              <Tenants />
            </Gate>
          }
        />
        <Route
          path="/admin/tenants/new"
          element={
            <Gate permission="platform.tenants.manage">
              <TenantCreate />
            </Gate>
          }
        />
        <Route path="/admin/tenants/:tenantId" element={<TenantDetail />} />
        <Route
          path="/admin/tenants/:tenantId/roles/:roleId"
          element={
            <Gate permission="tenant.roles.read">
              <RoleEditor />
            </Gate>
          }
        />
        <Route
          path="/admin/users"
          element={
            <Gate permission="platform.users.read">
              <Users />
            </Gate>
          }
        />
        <Route
          path="/admin/users/:userId"
          element={
            <Gate permission="platform.users.read">
              <UserDetail />
            </Gate>
          }
        />
        <Route
          path="/admin/roles"
          element={
            <Gate permission="platform.roles.read">
              <Roles />
            </Gate>
          }
        />
        <Route
          path="/admin/roles/:roleId"
          element={
            <Gate permission="platform.roles.read">
              <RoleEditor />
            </Gate>
          }
        />
        <Route
          path="/admin/auth/providers"
          element={
            <Gate permission="platform.auth.providers.read">
              <Providers oidc />
            </Gate>
          }
        />
        <Route
          path="/admin/auth/providers/:providerId"
          element={
            <Gate permission="platform.auth.providers.read">
              <ProviderEditor oidc />
            </Gate>
          }
        />
        <Route
          path="/admin/ai/providers"
          element={
            <Gate permission="platform.ai.providers.read">
              <Providers />
            </Gate>
          }
        />
        <Route
          path="/admin/ai/providers/:providerId"
          element={
            <Gate permission="platform.ai.providers.read">
              <ProviderEditor />
            </Gate>
          }
        />
        <Route
          path="/admin/settings"
          element={
            <Gate permission="platform.settings.read">
              <Settings />
            </Gate>
          }
        />
        <Route
          path="/admin/storage"
          element={
            <Gate permission="platform.storage.read">
              <Storage />
            </Gate>
          }
        />
        <Route
          path="/admin/audit"
          element={
            <Gate permission="platform.audit.read">
              <Activity />
            </Gate>
          }
        />
        <Route
          path="/admin/logs"
          element={
            <Gate permission="platform.logs.read">
              <Activity logs />
            </Gate>
          }
        />
        <Route path="*" element={<Planned />} />
      </Routes>
    </Workspace>
  );
}
