import { useEffect, useRef } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { APIError, api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { useTranslation } from "react-i18next";
import { RefreshCw } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { planningProvisionDeliveryQuery } from "../provision/delivery-query";
import { snapshotPublication } from "./SnapshotSwitcher";
import { useTopologyContext, type S, type useTopologySource } from "./query";
import type { SetView } from "./shared";
import { topologySnapshotChange } from "./state-model";
import { ErrorNotice } from "../admin/common";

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
      : (context?.working_view?.planning_revision_id ??
        pinnedInstallation?.planning_revision_id ??
        context?.fabric_delivery?.planning_cmdb_revision_id);
  const planningContext = useTopologyContext(
    {
      ...source,
      enabled: source.enabled && !!planningRevision,
      source: {
        ...pin,
        stage: "planning",
        cmdb_revision_id: planningRevision ?? "",
        provision_delivery_id: undefined,
        fabric_delivery_id: undefined,
        release_id: pin.stage === "planning" ? pin.release_id : undefined,
      },
    },
    false,
  );
  const networkContext =
    planningContext.data ?? (pin.stage === "installed" ? undefined : context);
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
      enabled:
        canDiscover && (pin.stage !== "installed" || !!context?.working_view),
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
  const installationAvailability = networkContext?.stage_availability?.find(
    (item) => item.stage === "installed",
  );
  const controller = useRef<AbortController>(null);
  useEffect(
    () => () => controller.current?.abort(),
    [pin.project_id, pin.deployment_id, pin.cmdb_revision_id, pin.stage],
  );
  const selectRevision = (
    stage: "planning" | "network_implementation" | "installed",
    revision: string,
    delivery?: string,
  ) => {
    set({
      ...topologySnapshotChange(source.params, revision),
      stage,
      fabric_delivery_id:
        stage === "network_implementation" ? (delivery ?? null) : null,
      provision_delivery_id: stage === "installed" ? (delivery ?? null) : null,
      preferred_provision_delivery_id:
        pinnedInstallation?.delivery_id ?? preferredInstallation,
      return_to: returnTo,
    });
  };
  const working = useMutation({
    mutationFn: async (stage: "network_implementation" | "installed") => {
      controller.current?.abort();
      const attempt = new AbortController();
      controller.current = attempt;
      const result = unwrap(
        await api.POST("/topology/working-revisions", {
          params: { header: csrfHeaders() },
          body: { stage, planning_revision_id: planningRevision! },
          signal: attempt.signal,
        }),
      );
      if (
        !attempt.signal.aborted &&
        (pin.stage !== stage ||
          pin.cmdb_revision_id !== result.cmdb_revision_id)
      ) {
        selectRevision(stage, result.cmdb_revision_id);
      }
    },
  });
  const stages = [
    {
      id: "planning",
      label: "planning",
      revision: planningRevision,
      delivery: undefined,
      observed: 0,
      state:
        pin.stage === "planning"
          ? snapshotPublication(source, context)
          : undefined,
    },
    {
      id: "network_implementation",
      label: "stageNetwork",
      revision: network?.cmdb_revision.revision_id,
      delivery: network?.delivery_id,
      observed: networkAvailability?.working_asset_count ?? 0,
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
      delivery: installation?.delivery_id,
      observed: installationAvailability?.working_asset_count ?? 0,
      state: installationState,
    },
  ] as const;

  return (
    <nav
      aria-label={t("topo.stageSelection")}
      className="topo-lifecycle flex flex-wrap items-center gap-2 border-b bg-surface px-4 py-1 text-xs md:px-6"
    >
      {stages.map(({ id, label, revision, state, delivery, observed }) => {
        const active = id === pin.stage;
        const activeWorking = active && !!context?.working_view;
        const canOpenWorking =
          id !== "planning" && !!planningRevision && observed > 0;
        const workingState =
          id === "installed" ? "installationInProgress" : "networkInProgress";
        const opening = working.isPending && working.variables === id;
        const displayedState =
          activeWorking || (canOpenWorking && !revision) ? workingState : state;
        return (
          <div key={id} className="flex items-center gap-1">
            <Button
              size="sm"
              variant={active ? "secondary" : "ghost"}
              aria-pressed={active}
              aria-busy={opening}
              disabled={
                working.isPending || (!active && !revision && !canOpenWorking)
              }
              title={
                id === "network_implementation"
                  ? (networkAvailability?.reason ?? undefined)
                  : undefined
              }
              onClick={() => {
                if (active) return;
                if (revision) selectRevision(id, revision, delivery);
                else if (canOpenWorking) working.mutate(id);
              }}
            >
              {t("topo." + label)}
              {opening && <RefreshCw className="size-3 animate-spin" />}
              {displayedState && (
                <span className="text-xs text-muted-foreground">
                  {t("topo." + displayedState)}
                  {activeWorking &&
                    " · " +
                      t("topo.observedCoverage", {
                        count: context.working_view!.observed_asset_count,
                      })}
                </span>
              )}
            </Button>
            {canOpenWorking && (active || revision) && (
              <Button
                variant="ghost"
                size="sm"
                disabled={working.isPending}
                onClick={() => working.mutate(id)}
              >
                {t(
                  opening
                    ? "topo.workingLoading"
                    : activeWorking
                      ? "topo.refreshWorkingView"
                      : "topo.openWorkingView",
                )}
              </Button>
            )}
            {activeWorking && revision && delivery && (
              <Button
                variant="ghost"
                size="sm"
                disabled={working.isPending}
                onClick={() => selectRevision(id, revision, delivery)}
              >
                {t("topo.openDeliveredView")}
              </Button>
            )}
          </div>
        );
      })}
      {!controller.current?.signal.aborted && (
        <ErrorNotice error={working.error} />
      )}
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
