import {
  Route,
  Routes,
  Navigate,
  NavLink,
  useSearchParams,
  useWorkspaceLocation,
} from "@/routing";
import { ClipboardCheck, History, Signature } from "lucide-react";
import { cn } from "@keel/ui/lib/utils";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { DeliveryWorkspace, withDeliveryScope } from "./Delivery";
import { ComparisonForm } from "./ComparisonForm";
import { FindingDetail } from "./FindingDetail";
import { AcceptanceIndex, AcceptanceDetail } from "./Acceptance";
import {
  Overview,
  RunIndex,
  RunDetail,
  FindingIndex,
  Profiles,
} from "./Results";
import {
  acceptancePath,
  EmptyState,
  lifecyclePath,
  QueryMessage,
  Surface,
  useCopy,
  ValidationScope,
} from "./shared";

const sections = [
  [lifecyclePath, "deliveryWorkbench", ClipboardCheck],
  [lifecyclePath + "/runs", "deliveryHistory", History],
  [acceptancePath, "acceptance", Signature],
] as const;

export function ValidationWorkspace() {
  const t = useCopy();
  const { session } = useSession();
  const { projectId, deploymentId } = useWorkspaceLocation();
  const [params] = useSearchParams();
  const context = useEngineering();

  if (!projectId)
    return (
      <Surface>
        <EmptyState title={t("projectRequired")} />
      </Surface>
    );
  if (context.isPending || context.isError) {
    return (
      <QueryMessage
        pending={context.isPending}
        error={context.error}
        retry={() => void context.refetch()}
      />
    );
  }
  const permissions = context.data?.permissions ?? [];
  if (!permissions.includes("validation.read")) {
    return (
      <Surface>
        <EmptyState title={t("permissionDenied")} />
      </Surface>
    );
  }

  return (
    <ValidationScope.Provider
      key={projectId + "/" + (deploymentId ?? "")}
      value={{
        project: projectId,
        deployment: deploymentId,
        permissions,
        key: [
          "validation",
          session?.user.user_id,
          session?.tenant_id,
          projectId,
          deploymentId,
        ],
      }}
    >
      <div className="mx-auto w-full min-w-0 max-w-[100rem] space-y-5">
        <nav
          aria-label={t("title")}
          className="flex flex-wrap gap-x-3 border-b"
        >
          {sections.map(([path, name, Icon]) => (
            <NavLink
              key={path}
              to={withDeliveryScope(path, params)}
              end={path === lifecyclePath}
              className={({ isActive }) =>
                cn(
                  "mb-px inline-flex items-center gap-2 border-b-2 border-transparent px-2.5 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:rounded-sm focus-visible:outline-2 focus-visible:outline-ring",
                  isActive && "border-primary text-primary",
                )
              }
            >
              <Icon className="size-4 shrink-0" aria-hidden />
              {t(name)}
            </NavLink>
          ))}
        </nav>
        <Routes>
          <Route index element={<Navigate replace to={lifecyclePath} />} />
          <Route path="lifecycle" element={<DeliveryWorkspace />} />
          <Route path="lifecycle/analysis" element={<Overview />} />
          <Route path="lifecycle/runs" element={<RunIndex />} />
          <Route path="lifecycle/runs/new" element={<ComparisonForm />} />
          <Route path="lifecycle/runs/:runId" element={<RunDetail />} />
          <Route path="lifecycle/findings" element={<FindingIndex />} />
          <Route
            path="lifecycle/findings/:findingId"
            element={<FindingDetail />}
          />
          <Route
            path="lifecycle/remediation"
            element={<FindingIndex remediation />}
          />
          <Route path="lifecycle/profiles" element={<Profiles />} />
          <Route path="acceptance" element={<AcceptanceIndex />} />
          <Route
            path="acceptance/:acceptanceId"
            element={<AcceptanceDetail />}
          />
          <Route path="*" element={<Navigate replace to={lifecyclePath} />} />
        </Routes>
      </div>
    </ValidationScope.Provider>
  );
}
