import { useQuery } from "@tanstack/react-query";
import { APIError } from "@keel/api-client/index";
import { useTranslation } from "react-i18next";
import { RefreshCw } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { planningProvisionDeliveryQuery } from "../provision/delivery-query";
import { snapshotPublication } from "./SnapshotSwitcher";
import { useTopologyContext, type S, type useTopologySource } from "./query";
import type { SetView } from "./shared";
import { topologySnapshotChange } from "./state-model";

export function LifecycleStrip({
  source,
  context,
  returnTo,
  set,
}: {
  source: ReturnType<typeof useTopologySource>;
  context?: S["TopologyContext"];
  returnTo: string | null;
  set: SetView;
}) {
  const { t } = useTranslation();
  const pin = source.source;
  const preferredInstallation = source.params.get(
    "preferred_provision_delivery_id",
  );
  const pinnedInstallation = context?.provision_delivery;
  const planningRevision =
    pin.stage === "planning"
      ? context?.cmdb_revision.revision_id
      : (pinnedInstallation?.planning_revision_id ??
        context?.fabric_delivery?.planning_cmdb_revision_id);
  const planningContext = useTopologyContext(
    {
      ...source,
      enabled:
        source.enabled && pin.stage === "installed" && !!planningRevision,
      source: {
        ...pin,
        stage: "planning",
        cmdb_revision_id: planningRevision ?? "",
        provision_delivery_id: undefined,
        fabric_delivery_id: undefined,
        release_id: undefined,
      },
    },
    false,
  );
  const networkContext =
    pin.stage === "installed" ? planningContext.data : context;
  const network = networkContext?.fabric_delivery;
  const canDiscover =
    !!source.context.data?.permissions.includes("provision.read");
  const discovery = useQuery(
    planningProvisionDeliveryQuery({
      projectId: pin.project_id,
      deploymentId: pin.deployment_id,
      planningRevision,
      authorization: source.key.slice(1, 6),
      preferredDeliveryId: preferredInstallation,
      enabled: canDiscover && pin.stage !== "installed",
    }),
  );
  const denied =
    !canDiscover ||
    (discovery.error instanceof APIError && discovery.error.status === 403);
  const installation = pinnedInstallation ?? (denied ? null : discovery.data);
  let installationState = "deliveryUnconfirmed";
  if (installation) {
    installationState =
      installation.asset_ids.length < installation.planned_target_count
        ? "partialDelivery"
        : "availableDelivery";
  } else if (context && pin.stage !== "installed") {
    if (denied) installationState = "deliveryAccessRequired";
    else if (discovery.isPending) installationState = "deliveryChecking";
    else if (discovery.isSuccess) installationState = "notDelivered";
  }
  const networkAvailability = networkContext?.stage_availability?.find(
    (item) => item.stage === "network_implementation",
  );
  const stages = [
    {
      id: "planning",
      label: "planning",
      revision: planningRevision,
      state:
        pin.stage === "planning"
          ? snapshotPublication(source, context)
          : undefined,
    },
    {
      id: "network_implementation",
      label: "stageNetwork",
      revision: network?.cmdb_revision.revision_id,
      state: network
        ? networkAvailability?.state === "partial"
          ? "partialDelivery"
          : "availableDelivery"
        : networkContext
          ? "notDelivered"
          : "deliveryUnconfirmed",
    },
    {
      id: "installed",
      label: "stageInstalled",
      revision: installation?.cmdb_revision_id,
      state: installationState,
    },
  ] as const;

  return (
    <nav
      aria-label={t("topo.stageSelection")}
      className="topo-lifecycle flex flex-wrap items-center gap-2 border-b bg-surface px-4 py-1 text-xs md:px-6"
    >
      {stages.map(({ id, label, revision, state }) => {
        const active = id === pin.stage;
        return (
          <Button
            key={id}
            size="sm"
            variant={active ? "secondary" : "ghost"}
            aria-pressed={active}
            disabled={!active && !revision}
            title={
              id === "network_implementation"
                ? (networkAvailability?.reason ?? undefined)
                : undefined
            }
            onClick={() => {
              if (active || !revision) return;
              set({
                ...topologySnapshotChange(source.params, revision),
                stage: id,
                fabric_delivery_id:
                  id === "network_implementation"
                    ? (network?.delivery_id ?? null)
                    : null,
                provision_delivery_id:
                  id === "installed"
                    ? (installation?.delivery_id ?? null)
                    : null,
                // A view change may remount the workspace. Keep the last explicit
                // installation choice in the URL, separate from the active stage.
                preferred_provision_delivery_id:
                  pinnedInstallation?.delivery_id ?? preferredInstallation,
                return_to: returnTo,
              });
            }}
          >
            {t("topo." + label)}
            {state && (
              <span className="text-xs text-muted-foreground">
                {t("topo." + state)}
              </span>
            )}
          </Button>
        );
      })}
      {pin.stage !== "installed" &&
        discovery.isError &&
        !denied &&
        !installation && (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("topo.deliveryRetry")}
            title={t("topo.deliveryRetry")}
            disabled={discovery.isFetching}
            onClick={() => void discovery.refetch()}
          >
            <RefreshCw />
          </Button>
        )}
    </nav>
  );
}
