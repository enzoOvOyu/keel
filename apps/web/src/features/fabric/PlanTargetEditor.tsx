import { useId, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Label } from "@keel/ui/components/label";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { ErrorNotice } from "../admin/common";
import { ConfigurationFields } from "./Configuration";
import { planningProfile, type W } from "./planPresentation";

type S = components["schemas"];

const hasRoutingInputs = (routing: S["FabricRoutingConfig"] | undefined) =>
  !!routing?.local_asn && !!routing.router_id.trim() && !!routing.vrf.trim();

export function PlanTargetEditor({
  assignment,
  initialAsset,
  profile,
  queryKey,
  plan,
  w,
  onSave,
}: {
  assignment: S["FabricPlanAssignment"];
  initialAsset?: string;
  profile: S["FabricConfigProfile"];
  plan: S["FabricPlan"] | S["FabricPlanWrite"];
  queryKey: unknown[];
  w: W;
  onSave: (value: S["FabricPlanAssignment"]) => void;
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const deviceControl = useId();
  const [draft, setDraft] = useState(assignment);
  const [asset, setAsset] = useState(
    initialAsset && assignment.asset_ids.includes(initialAsset)
      ? initialAsset
      : assignment.domain === "routing"
        ? assignment.asset_ids[0]
        : "group",
  );
  const pageSize = 40;
  const [page, setPage] = useState(
    asset === "group"
      ? 0
      : Math.floor(assignment.asset_ids.indexOf(asset) / pageSize),
  );
  const pageIds = assignment.asset_ids.slice(
    page * pageSize,
    (page + 1) * pageSize,
  );
  const devices = useQuery({
    queryKey: [...queryKey, "plan-target-devices", pageIds],
    enabled: pageIds.length > 0,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: pageIds.join(","), limit: pageSize } },
        })
        .then(unwrap),
    retry: false,
  });
  const [target, setTarget] = useState(
    planningProfile(profile, assignment, asset === "group" ? undefined : asset)
      .target,
  );
  const portDefaults = (current: S["FabricPlanAssignment"], id: string) =>
    current.device_targets?.find((target) => target.asset_id === id)
      ?.configuration?.ports?.[0] ||
    current.port_defaults ||
    (current.inherit_profile_parameters === false
      ? undefined
      : profile.port_defaults) ||
    {};
  const targetPorts = (current: S["FabricPlanAssignment"], id: string) =>
    current.device_targets?.find((target) => target.asset_id === id)
      ?.port_ids ||
    plan.port_intents
      ?.filter((port) => port.asset_id === id)
      .map((port) => port.port_id) ||
    [];
  const [defaults, setDefaults] = useState(portDefaults(assignment, asset));
  const [portIds, setPortIds] = useState(targetPorts(assignment, asset));
  const [dirty, setDirty] = useState(false);
  const [useNames, setUseNames] = useState(
    !!assignment.hostname_from_device_name,
  );
  const ports = useInfiniteQuery({
    queryKey: [...queryKey, "plan-target-ports", asset],
    enabled: assignment.domain === "port" && asset !== "group",
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/assets/{assetId}/ports", {
          signal,
          params: {
            path: { assetId: asset },
            query: { fact_state: "observed", limit: 50, cursor: pageParam },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const stage = (): S["FabricPlanAssignment"] => {
    if (!dirty) return draft;
    const configuration =
      assignment.domain !== "port" && target[assignment.domain]
        ? target
        : undefined;
    if (asset === "group")
      return {
        ...draft,
        ...(assignment.domain === "baseline"
          ? { hostname_from_device_name: useNames }
          : {}),
        ...(assignment.domain === "port"
          ? { port_defaults: defaults }
          : { configuration }),
      };
    const device: S["FabricPlanDeviceTarget"] =
      assignment.domain === "port"
        ? {
            asset_id: asset,
            port_ids: portIds,
            configuration: {
              ports: portIds.map((port_id) => ({ ...defaults, port_id })),
            },
          }
        : { asset_id: asset, configuration };
    return {
      ...draft,
      device_targets: [
        ...(draft.device_targets || []).filter((t) => t.asset_id !== asset),
        device,
      ],
    };
  };
  const select = (id: string) => {
    const next = stage();
    setDraft(next);
    setAsset(id);
    setDirty(false);
    setUseNames(!!next.hostname_from_device_name);
    setTarget(
      planningProfile(profile, next, id === "group" ? undefined : id).target,
    );
    setDefaults(portDefaults(next, id));
    setPortIds(targetPorts(next, id));
  };
  const invalidRoute =
    assignment.domain === "routing" && !hasRoutingInputs(target.routing);
  const invalidOtherRoute =
    assignment.domain === "routing" &&
    draft.device_targets?.some(
      (device) =>
        device.asset_id !== asset &&
        !!device.configuration?.routing &&
        !hasRoutingInputs(device.configuration?.routing),
    );
  const listedPorts = ports.data?.pages.flatMap((p) => p.items) || [];
  const devicePages = Math.ceil(assignment.asset_ids.length / pageSize);
  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex-1 space-y-4 overflow-y-auto px-5 py-4">
        <div className="space-y-2">
          <Label htmlFor={deviceControl}>{t("configure")}</Label>
          <Select value={asset} onValueChange={select}>
            <SelectTrigger id={deviceControl} className="w-full sm:max-w-sm">
              <SelectValue placeholder={t("selectDevices")} />
            </SelectTrigger>
            <SelectContent>
              {assignment.domain !== "routing" && (
                <SelectItem value="group">{t("sharedSettings")}</SelectItem>
              )}
              {asset !== "group" &&
                !devices.data?.items.some(
                  (device) => device.ci_id === asset,
                ) && (
                  <SelectItem value={asset}>
                    {t(devices.isLoading ? "loadingDevices" : "currentDevice")}
                  </SelectItem>
                )}
              {devices.data?.items.map((device) => (
                <SelectItem key={device.ci_id} value={device.ci_id}>
                  {device.display_name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {devicePages > 1 && (
            <div className="flex items-center gap-2 text-xs text-muted-foreground tabular-nums">
              <Button
                size="sm"
                variant="ghost"
                disabled={!page}
                onClick={() => setPage((p) => p - 1)}
              >
                {t("previous")}
              </Button>
              {page + 1} / {devicePages}
              <Button
                size="sm"
                variant="ghost"
                disabled={page + 1 >= devicePages}
                onClick={() => setPage((p) => p + 1)}
              >
                {t("next")}
              </Button>
            </div>
          )}
        </div>
        <ErrorNotice
          error={devices.error}
          retry={() => void devices.refetch()}
        />
        {asset === "group" && assignment.domain === "baseline" && (
          <label className="flex items-center gap-3 text-sm">
            <Checkbox
              checked={useNames}
              onCheckedChange={(value) => {
                setUseNames(value === true);
                setDirty(true);
              }}
            />
            {t("namesAsHostnames")}
          </label>
        )}
        <ConfigurationFields
          domain={assignment.domain}
          target={target}
          setTarget={(value) => {
            setTarget(value);
            setDirty(true);
          }}
          defaults={defaults}
          setDefaults={(value) => {
            setDefaults(value);
            setDirty(true);
          }}
          hideHostname={asset === "group" && assignment.asset_ids.length > 1}
          w={w}
        />
        {assignment.domain === "port" && asset !== "group" && (
          <section className="space-y-2 rounded-lg border px-3 py-2.5">
            <h4 className="text-sm font-medium">
              {t("targetPorts")} · {portIds.length}
            </h4>
            <ErrorNotice
              error={ports.error}
              retry={() => void ports.refetch()}
            />
            {ports.isLoading ? (
              <p role="status" className="text-sm text-muted-foreground">
                {t("loadingPorts")}
              </p>
            ) : !!ports.data && !listedPorts.length ? (
              <p className="text-sm text-muted-foreground">
                {t("noTargetPorts")}
              </p>
            ) : (
              <div className="grid max-h-64 grid-cols-2 gap-1 overflow-auto">
                {listedPorts.map((port) => (
                  <label
                    key={port.ci_id}
                    className="flex items-center gap-2 rounded px-1.5 py-2 text-sm hover:bg-muted/30"
                  >
                    <Checkbox
                      checked={portIds.includes(port.ci_id)}
                      onCheckedChange={(value) => {
                        setPortIds((ids) =>
                          value === true
                            ? [...new Set([...ids, port.ci_id])]
                            : ids.filter((id) => id !== port.ci_id),
                        );
                        setDirty(true);
                      }}
                    />
                    {port.name}
                  </label>
                ))}
              </div>
            )}
            {ports.hasNextPage && (
              <Button
                size="sm"
                variant="ghost"
                disabled={ports.isFetchingNextPage}
                onClick={() => void ports.fetchNextPage()}
              >
                {t("morePorts")}
              </Button>
            )}
          </section>
        )}
      </div>
      <div className="flex flex-wrap items-center justify-end gap-3 border-t px-5 py-4">
        {(invalidRoute || invalidOtherRoute) && (
          <p role="status" className="mr-auto text-xs text-muted-foreground">
            {t(invalidRoute ? "routeRequired" : "otherRouteRequired")}
          </p>
        )}
        <Button
          size="sm"
          disabled={invalidRoute || invalidOtherRoute}
          onClick={() => onSave(stage())}
        >
          {t("applyParameters")}
        </Button>
      </div>
    </div>
  );
}
