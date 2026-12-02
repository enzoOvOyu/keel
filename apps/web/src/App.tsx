const FleetWorkspace = lazy(() =>
  import("./features/fleet/Workspace").then((m) => ({
    default: m.FleetWorkspace,
  })),
);
const HardwareWorkspace = lazy(() =>
  import("./features/provision/HardwareWorkspace").then((m) => ({
    default: m.HardwareWorkspace,
  })),
);
const ProvisionWorkspace = lazy(() =>
  import("./features/provision/Workspace").then((m) => ({
    default: m.ProvisionWorkspace,
  })),
);
const ValidationWorkspace = lazy(() =>
  import("./features/validation/Workspace").then((m) => ({
    default: m.ValidationWorkspace,
  })),
);
const FabricWorkspace = lazy(() =>
  import("./features/fabric/Workspace").then((m) => ({
    default: m.FabricWorkspace,
  })),
);
const FlowsWorkspace = lazy(() =>
  import("./features/flows/Workspace").then((m) => ({
    default: m.FlowsWorkspace,
  })),
);
const KickoffTaskHistory = lazy(() =>
  import("./features/kickoff/TaskHistory").then((m) => ({
    default: m.KickoffTaskHistory,
  })),
);
const KickoffScenarios = lazy(() =>
  import("./features/kickoff/Scenarios").then((m) => ({
    default: m.KickoffScenarios,
  })),
);
const TopologyPreparation = lazy(() =>
  import("./features/kickoff/Scenarios").then((m) => ({
    default: m.SourceTopologyPreparation,
  })),
);
import { lazy, Suspense } from "react";
const TopologyWorkspace = lazy(() =>
  import("./features/topology/Workspace").then((m) => ({
    default: m.TopologyWorkspace,
  })),
);
const KickoffWorkspace = lazy(() =>
  import("./features/kickoff/Workspace").then((m) => ({
    default: m.KickoffWorkspace,
  })),
);
const InteractiveKickoff = lazy(() =>
  import("./features/kickoff/Interactive").then((m) => ({
    default: m.InteractiveKickoff,
  })),
);
const PlanningTaskHistory = lazy(() =>
  import("./features/kickoff/PlanningHistory").then((m) => ({
    default: m.PlanningTaskHistory,
  })),
);
const InteractiveScenarios = lazy(() =>
  import("./features/kickoff/InteractiveScenarios").then((m) => ({
    default: m.InteractiveScenarios,
  })),
);
const InteractiveTopologyPreparation = lazy(() =>
  import("./features/kickoff/InteractiveScenarios").then((m) => ({
    default: m.InteractiveTopologyPreparation,
  })),
);
const KickoffEntry = lazy(() =>
  import("./features/kickoff/Entry").then((m) => ({ default: m.KickoffEntry })),
);
const CMDBOverview = lazy(() =>
  import("./features/cmdb/Overview").then((m) => ({ default: m.CMDBOverview })),
);
const ModelCatalog = lazy(() =>
  import("./features/cmdb/Catalog").then((m) => ({ default: m.ModelCatalog })),
);
const ModelDetail = lazy(() =>
  import("./features/cmdb/Catalog").then((m) => ({ default: m.ModelDetail })),
);
const Assets = lazy(() =>
  import("./features/cmdb/Assets").then((m) => ({ default: m.Assets })),
);
const SpareInventory = lazy(() =>
  import("./features/cmdb/SpareInventory").then((m) => ({
    default: m.SpareInventory,
  })),
);
const AssetDetail = lazy(() =>
  import("./features/cmdb/Detail").then((m) => ({ default: m.AssetDetail })),
);
const EngineeringHome = lazy(() =>
  import("./features/project/Dashboard").then((m) => ({
    default: m.EngineeringHome,
  })),
);
const ProjectDashboard = lazy(() =>
  import("./features/project/Dashboard").then((m) => ({
    default: m.ProjectDashboard,
  })),
);
const ProjectLanding = lazy(() =>
  import("./features/project/Dashboard").then((m) => ({
    default: m.ProjectLanding,
  })),
);
import {
  Projects,
  ProjectDetail,
  LegacyProjectDetail,
} from "./features/project/Projects";
import { Route, Routes, useLocation } from "react-router-dom";
import { Navigate } from "./routing";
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
import { Users, UserDetail } from "./features/admin/Identity";
import { UserPermissions } from "./features/admin/UserPermissions";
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
  if (
    /^\/(cmdb|kickoff|topology|fabric|provision|flows|validation)(\/|$)/.test(
      pathname,
    )
  )
    return <Navigate to="/projects" replace />;
  const first = adminPages.find((x) => can(x[2]))?.[1] || "/";
  return (
    <Workspace>
      <Suspense fallback={<Skeleton className="h-96" />}>
        <Routes>
          <Route path="/" element={<EngineeringHome />} />
          <Route path="/admin/overview" element={<Overview />} />
          <Route
            path="/projects/:workspaceProjectId/cmdb"
            element={<Navigate to="/cmdb/overview" replace />}
          />
          <Route
            path="/projects/:workspaceProjectId/cmdb/overview"
            element={<CMDBOverview />}
          />
          <Route
            path="/projects/:workspaceProjectId/cmdb/models"
            element={<ModelCatalog />}
          />
          <Route
            path="/projects/:workspaceProjectId/cmdb/models/:modelId"
            element={<ModelDetail />}
          />
          <Route
            path="/projects/:workspaceProjectId/cmdb/assets"
            element={<Assets />}
          />
          <Route
            path="/projects/:workspaceProjectId/cmdb/spares"
            element={<SpareInventory />}
          />
          <Route
            path="/projects/:workspaceProjectId/cmdb/assets/:assetId"
            element={<AssetDetail />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/scenarios/topology"
            element={<TopologyPreparation />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/tasks"
            element={<KickoffTaskHistory />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/scenarios"
            element={<KickoffScenarios />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff"
            element={<KickoffEntry />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/interactive/tasks"
            element={<PlanningTaskHistory />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/interactive/scenarios"
            element={<InteractiveScenarios />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/interactive/scenarios/topology"
            element={<InteractiveTopologyPreparation />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/interactive"
            element={<InteractiveKickoff />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/sources"
            element={<KickoffWorkspace />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/imports"
            element={<KickoffWorkspace />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/results"
            element={<KickoffWorkspace />}
          />
          <Route
            path="/projects/:workspaceProjectId/kickoff/results/:importId"
            element={<KickoffWorkspace />}
          />
          <Route
            path="/projects/:workspaceProjectId/topology"
            element={
              <Suspense fallback={<Skeleton className="h-96" />}>
                <TopologyWorkspace />
              </Suspense>
            }
          />
          <Route
            path="/projects/:workspaceProjectId/topology/:workspace"
            element={
              <Suspense fallback={<Skeleton className="h-96" />}>
                <TopologyWorkspace />
              </Suspense>
            }
          />
          <Route
            path="/projects/:workspaceProjectId/fabric"
            element={<FabricWorkspace />}
          >
            <Route index element={<></>} />
            <Route path="devices" element={<></>} />
            <Route path="devices/:assetId" element={<></>} />
            <Route path="workbench" element={<></>} />
            <Route path="workbench/:view" element={<></>} />
            <Route path="ztp" element={<></>} />
            <Route path="plan" element={<></>} />
            <Route path="configuration" element={<></>} />
            <Route path="architecture" element={<></>} />
            <Route path="tasks" element={<></>} />
          </Route>
          <Route
            path="/projects/:workspaceProjectId/provision"
            element={<ProvisionWorkspace />}
          >
            <Route index element={<></>} />
            <Route path="overview" element={<></>} />
            <Route path="preflight" element={<></>} />
            <Route path="pxe" element={<></>} />
            <Route path="os-gpu" element={<></>} />
            <Route path="workbench/*" element={<></>} />
            <Route path="handover" element={<></>} />
          </Route>
          <Route
            path="/projects/:workspaceProjectId/flows/*"
            element={<FlowsWorkspace />}
          />
          <Route
            path="/projects/:workspaceProjectId/validation/*"
            element={<ValidationWorkspace />}
          />
          <Route path="/fleet" element={<FleetWorkspace />} />
          <Route path="/fleet/:view" element={<FleetWorkspace />} />
          <Route path="/fleet/servers/:assetId" element={<FleetWorkspace />} />
          <Route
            path="/projects/:workspaceProjectId/provision/hardware"
            element={<HardwareWorkspace />}
          />
          <Route
            path="/projects/:workspaceProjectId/provision/hardware/:assetId"
            element={<HardwareWorkspace />}
          />
          <Route
            path="/projects/:workspaceProjectId/provision/hardware/operations/:operationId"
            element={<HardwareWorkspace />}
          />
          <Route path="/projects" element={<Projects />} />
          <Route path="/projects/:projectId" element={<ProjectLanding />} />
          <Route
            path="/projects/:projectId/overview"
            element={<ProjectDashboard />}
          />
          <Route
            path="/projects/:projectId/manage"
            element={<LegacyProjectDetail />}
          />
          <Route
            path="/admin/projects"
            element={
              <Gate permission="platform.projects.delete">
                <ProjectDetail />
              </Gate>
            }
          />
          <Route path="/admin" element={<Navigate to={first} replace />} />
          <Route
            path="/admin/tenants/*"
            element={<Navigate to="/admin/users" replace />}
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
            path="/admin/user-permissions"
            element={
              <Gate permission="platform.users.read">
                <UserPermissions />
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
      </Suspense>
    </Workspace>
  );
}
