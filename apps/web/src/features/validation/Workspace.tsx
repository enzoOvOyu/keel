import {
  Route,
  Routes,
  Navigate,
  useSearchParams,
  useWorkspaceLocation,
} from "@/routing";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { withDeliveryScope } from "./delivery-api";
import {
  FacilitiesWorkspace,
  NetworkQualificationWorkspace,
  BaselineQualificationWorkspace,
} from "./EngineeringWorkspaces";
import {
  GpuCommunicationWorkspace,
  LoadStabilityWorkspace,
} from "./SpecialistWorkspaces";
import { QualificationWorkspace } from "./QualificationWorkspace";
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
  EmptyState,
  QueryMessage,
  Surface,
  useCopy,
  ValidationScope,
} from "./shared";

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
        <Routes>
          <Route
            index
            element={
              <Navigate
                replace
                to={withDeliveryScope("/validation/facilities", params)}
              />
            }
          />
          <Route path="facilities" element={<FacilitiesWorkspace />} />
          <Route path="network" element={<NetworkQualificationWorkspace />} />
          <Route path="baseline" element={<BaselineQualificationWorkspace />} />
          <Route
            path="gpu-communication"
            element={<GpuCommunicationWorkspace />}
          />
          <Route path="stability" element={<LoadStabilityWorkspace />} />
          <Route
            path="lifecycle"
            element={
              <Navigate
                replace
                to={withDeliveryScope("/validation/facilities", params)}
              />
            }
          />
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
          <Route path="acceptance" element={<QualificationWorkspace />} />
          <Route
            path="acceptance/history"
            element={<AcceptanceIndex historyOnly />}
          />
          <Route
            path="acceptance/:acceptanceId"
            element={<AcceptanceDetail />}
          />
          <Route
            path="*"
            element={
              <Navigate
                replace
                to={withDeliveryScope("/validation/facilities", params)}
              />
            }
          />
        </Routes>
      </div>
    </ValidationScope.Provider>
  );
}
