import { useId, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Label } from "@keel/ui/components/label";
import { Input } from "@keel/ui/components/input";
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
type Assignment = S["FabricPlanAssignment"];
type Switchport = S["FabricSwitchportIntent"];
type SwitchportForm = {
  mode: Switchport["mode"] | "keep";
  bridge: string;
  access: string;
  allowed: string;
  native: string;
};
type PortEdits = {
  ids: string[];
  physical?: S["FabricPortSettings"];
  layer2: Record<string, SwitchportForm>;
  bonds: Record<string, string>;
};

const hasRoutingInputs = (routing: S["FabricRoutingConfig"] | undefined) =>
  !!routing?.local_asn && !!routing.router_id.trim() && !!routing.vrf.trim();

const vlan = (input: string) => {
  const value = Number(input.trim());
  return /^\d{1,4}$/.test(input.trim()) && value >= 1 && value <= 4094
    ? value
    : undefined;
};

function readSwitchport(value?: Switchport): SwitchportForm {
  return {
    mode: value?.mode || "keep",
    bridge: value?.bridge_name || "",
    access: value?.access_vlan?.toString() || "",
    allowed: value?.allowed_vlans?.join(", ") || "",
    native: value?.native_vlan?.toString() || "",
  };
}

function writeSwitchport(value: SwitchportForm): Switchport | undefined | null {
  if (value.mode === "keep") return;
  const bridge_name = value.bridge.trim() || "br_default";
  if (!/^[A-Za-z][A-Za-z0-9_.-]{0,14}$/.test(bridge_name)) return null;
  if (value.mode === "access") {
    const access_vlan = vlan(value.access);
    return access_vlan ? { bridge_name, mode: "access", access_vlan } : null;
  }
  const tags = value.allowed
    .trim()
    .split(/[\s,，]+/)
    .map(vlan);
  const allowed_vlans = tags.filter((tag) => tag !== undefined);
  const native_vlan = vlan(value.native);
  if (
    !allowed_vlans.length ||
    allowed_vlans.length !== tags.length ||
    new Set(allowed_vlans).size !== allowed_vlans.length ||
    (value.native.trim() &&
      (!native_vlan || allowed_vlans.includes(native_vlan)))
  )
    return null;
  return { bridge_name, mode: "trunk", allowed_vlans, native_vlan };
}

export function PlanTargetEditor({
  assignment,
  initialAsset,
  profile,
  plannedBonds,
  queryKey,
  plan,
  workspace,
  w,
  onSave,
}: {
  assignment: Assignment;
  initialAsset?: string;
  profile: S["FabricConfigProfile"];
  plannedBonds?: S["FabricPlannedBond"][];
  plan: S["FabricPlan"] | S["FabricPlanWrite"];
  workspace: S["FabricWorkspace"];
  queryKey: unknown[];
  w: W;
  onSave: (value: Assignment) => void;
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const deviceControl = useId();
  const [draft, setDraft] = useState(assignment);
  const [asset, setAsset] = useState(
    initialAsset && assignment.asset_ids.includes(initialAsset)
      ? initialAsset
      : assignment.domain === "routing" ||
          (assignment.domain === "port" && assignment.asset_ids.length === 1)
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
  const [dirty, setDirty] = useState(false);
  const [useNames, setUseNames] = useState(
    !!assignment.hostname_from_device_name,
  );
  const [portEdits, setPortEdits] = useState<Record<string, PortEdits>>({});
  const [layer2Port, setLayer2Port] = useState("");
  const [bondDraft, setBondDraft] = useState<{ id: string; name: string }>();
  const scopedPorts = plan.implementation?.scoped_port_ids;
  const inScope = scopedPorts ? new Set(scopedPorts[asset] || []) : undefined;
  const isPort = assignment.domain === "port";
  const isDevice = asset !== "group";
  const propsPorts = useInfiniteQuery({
    queryKey: [
      ...queryKey,
      "plan-target-ports",
      workspace.cmdb_revision_id,
      workspace.kickoff_release_id,
      !!scopedPorts,
      asset,
    ],
    enabled: isPort && isDevice && (!inScope || inScope.size > 0),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) => {
      if (scopedPorts) {
        const result = unwrap(
          await api.GET("/cmdb/projects/{projectId}/fabric-input", {
            signal,
            params: {
              path: { projectId: workspace.project_id },
              query: {
                section: "ports",
                asset_id: asset,
                cmdb_revision_id: workspace.cmdb_revision_id,
                kickoff_release_id: workspace.kickoff_release_id,
                ip_plan_revision_id: workspace.ip_plan_revision_id || undefined,
                deployment_id: workspace.deployment_id || undefined,
                limit: 100,
                cursor: pageParam,
              },
            },
          }),
        );
        return {
          items: result.section === "ports" ? result.items : [],
          next: result.has_more ? result.next_cursor || undefined : undefined,
        };
      }
      const result = unwrap(
        await api.GET("/cmdb/assets/{assetId}/ports", {
          signal,
          params: {
            path: { assetId: asset },
            query: { fact_state: "observed", limit: 100, cursor: pageParam },
          },
        }),
      );
      return {
        items: result.items,
        next: result.has_more ? result.next_cursor || undefined : undefined,
      };
    },
    getNextPageParam: (p) => p.next,
    retry: false,
  });
  const portsById = new Map(
    (propsPorts.data?.pages || [])
      .flatMap((p) => p.items)
      .flatMap((port) => {
        const id = inScope?.has(port.port_id) ? port.port_id : port.ci_id;
        return !inScope || inScope.has(id) ? [[id, port.name] as const] : [];
      }),
  );
  const effectiveForDevice = (current: Assignment, id: string) =>
    planningProfile(profile, current, id);
  const deviceTargets = draft.device_targets?.find(
    (target) => target.asset_id === asset,
  );
  const activePortTarget = effectiveForDevice(draft, asset);
  const inheritedPorts =
    draft.port_selection_source === "confirmed_connections" && scopedPorts
      ? scopedPorts[asset] || []
      : plan.port_intents
          ?.filter((port) => port.asset_id === asset)
          .map((port) => port.port_id) || [];
  const activePorts: PortEdits = portEdits[asset] || {
    ids: (deviceTargets?.port_ids || inheritedPorts).filter(
      (id) => !inScope || inScope.has(id),
    ),
    layer2: {},
    bonds: {},
  };
  const deviceBonds = (plannedBonds || []).filter((bond) =>
    bond.members.some((member) => member.peer_asset_id === asset),
  );
  const patchPorts = (value: Partial<PortEdits>) =>
    setPortEdits((values) => ({
      ...values,
      [asset]: { ...activePorts, ...value },
    }));
  const stage = (): Assignment => {
    if (!dirty || isPort) return draft;
    if (!isDevice)
      return {
        ...draft,
        ...(assignment.domain === "baseline"
          ? { hostname_from_device_name: useNames }
          : {}),
        configuration: target,
      };
    return {
      ...draft,
      device_targets: [
        ...(draft.device_targets || []).filter((t) => t.asset_id !== asset),
        { asset_id: asset, configuration: target },
      ],
    };
  };
  const select = (id: string) => {
    const next = stage();
    setDraft(next);
    setAsset(id);
    setDirty(false);
    setLayer2Port("");
    setBondDraft(undefined);
    setUseNames(!!next.hostname_from_device_name);
    setTarget(
      planningProfile(profile, next, id === "group" ? undefined : id).target,
    );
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
  const invalidLayer2 = Object.values(portEdits).some((edit) =>
    edit.ids.some(
      (id) => edit.layer2[id] && writeSwitchport(edit.layer2[id]) === null,
    ),
  );
  const apply = () => {
    const next = stage();
    if (!isPort || !Object.keys(portEdits).length) {
      onSave(next);
      return;
    }
    const device_targets = new Map(
      (next.device_targets || []).map((target) => [target.asset_id, target]),
    );
    for (const [assetId, edits] of Object.entries(portEdits)) {
      const effective = effectiveForDevice(next, assetId);
      const existing = new Map(
        (effective.target.ports || []).map((port) => [port.port_id, port]),
      );
      const ports = edits.ids.map((port_id) => {
        const current = existing.get(port_id);
        const fields = edits.physical || {
          ...effective.port_defaults,
          ...current,
        };
        const form = edits.layer2[port_id];
        return {
          ...fields,
          port_id,
          bond_name:
            edits.bonds[port_id] || current?.bond_name || fields.bond_name,
          switchport: form
            ? writeSwitchport(form) || undefined
            : current?.switchport,
        };
      });
      device_targets.set(assetId, {
        asset_id: assetId,
        port_ids: edits.ids,
        configuration: { ...device_targets.get(assetId)?.configuration, ports },
      });
    }
    onSave({ ...next, device_targets: [...device_targets.values()] });
  };
  const devicePages = Math.ceil(assignment.asset_ids.length / pageSize);
  const layer2Choices = [...portsById].filter(([id]) =>
    activePorts.ids.includes(id),
  );
  const layer2Current =
    layer2Port && activePorts.ids.includes(layer2Port)
      ? activePorts.layer2[layer2Port] ||
        readSwitchport(
          activePortTarget.target.ports?.find(
            (port) => port.port_id === layer2Port,
          )?.switchport,
        )
      : undefined;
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
              {isDevice &&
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
          {isPort && !isDevice && (
            <p className="text-xs text-muted-foreground">
              {t("selectDeviceForLayer2")}
            </p>
          )}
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
        {!isDevice && assignment.domain === "baseline" && (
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
          defaults={
            isDevice
              ? activePorts.physical ||
                activePortTarget.target.ports?.[0] ||
                activePortTarget.port_defaults
              : activePortTarget.port_defaults
          }
          setDefaults={(value) => {
            if (isDevice) patchPorts({ physical: value });
            else
              setDraft((previous) => ({ ...previous, port_defaults: value }));
          }}
          hideHostname={!isDevice && assignment.asset_ids.length > 1}
          w={w}
        />
        {isPort && isDevice && (
          <section className="space-y-2 rounded-lg border px-3 py-2.5">
            <h4 className="text-sm font-medium">
              {t("targetPorts")} · {activePorts.ids.length}
            </h4>
            {deviceBonds.length > 0 && (
              <div className="divide-y border-y">
                {deviceBonds.map((bond) => {
                  const members = bond.members.filter(
                    (m) =>
                      m.peer_asset_id === asset &&
                      (!inScope || inScope.has(m.peer_port_id)),
                  );
                  const ids = [...new Set(members.map((m) => m.peer_port_id))];
                  const complete =
                    ids.length === bond.expected_member_count &&
                    ids.length === bond.members.length;
                  const active = bondDraft?.id === bond.bond_id;
                  const name = active ? bondDraft.name : "";
                  const configured = (port: string) =>
                    activePorts.bonds[port] ||
                    activePortTarget.target.ports?.find(
                      (v) => v.port_id === port,
                    )?.bond_name;
                  const bound = ids.length ? configured(ids[0]) : undefined;
                  const nameInUse =
                    !!name &&
                    [
                      ...Object.entries(activePorts.bonds),
                      ...(activePortTarget.target.ports ?? []).map(
                        (port) => [port.port_id, port.bond_name] as const,
                      ),
                    ].some(
                      ([port, current]) =>
                        current === name && !ids.includes(port),
                    );
                  return (
                    <div key={bond.bond_id} className="space-y-2 py-2">
                      <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
                        <div>
                          <span className="font-medium">
                            {bond.owner_name || bond.owner_asset_id}
                          </span>
                          <span className="ml-2 text-muted-foreground">
                            {ids.length}/{bond.expected_member_count}{" "}
                            {w("个成员", "members")}
                          </span>
                          {bound &&
                            ids.every((port) => configured(port) === bound) && (
                              <span className="ml-2 font-mono">{bound}</span>
                            )}
                        </div>
                        {ids.length > 0 && (
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            onClick={() =>
                              patchPorts({
                                ids: [...new Set([...activePorts.ids, ...ids])],
                              })
                            }
                          >
                            {w("加入本组端口", "Include this group's ports")}
                          </Button>
                        )}
                      </div>
                      {complete &&
                        profile.adapter === "cumulus-nvue-5.16.v1" && (
                          <div className="flex flex-wrap items-center gap-2">
                            <Input
                              className="w-40"
                              aria-label={w(
                                "交换机 Bond 名称",
                                "Switch bond name",
                              )}
                              placeholder="bond1"
                              value={name}
                              onChange={(event) =>
                                setBondDraft({
                                  id: bond.bond_id,
                                  name: event.target.value,
                                })
                              }
                            />
                            <Button
                              type="button"
                              variant="outline"
                              size="sm"
                              disabled={
                                !/^bond[0-9]{1,11}$/.test(name) || nameInUse
                              }
                              onClick={() => {
                                patchPorts({
                                  ids: [
                                    ...new Set([...activePorts.ids, ...ids]),
                                  ],
                                  bonds: {
                                    ...activePorts.bonds,
                                    ...Object.fromEntries(
                                      ids.map((port) => [port, name]),
                                    ),
                                  },
                                });
                                setBondDraft(undefined);
                              }}
                            >
                              {w(
                                "确认交换机 Bond 成员",
                                "Confirm switch bond members",
                              )}
                            </Button>
                            {nameInUse && (
                              <span className="text-xs text-warning">
                                {w(
                                  "该名称已用于其他端口",
                                  "This name is used by other ports",
                                )}
                              </span>
                            )}
                          </div>
                        )}
                      {!complete && (
                        <p className="text-xs text-muted-foreground">
                          {w(
                            "本设备范围内未包含完整成员。可单独选择端口，跨设备聚合需先确定实施方案。",
                            "This device scope contains only part of the bond. Select its ports individually; cross-device aggregation requires a confirmed design.",
                          )}
                        </p>
                      )}
                    </div>
                  );
                })}
              </div>
            )}

            <ErrorNotice
              error={propsPorts.error}
              retry={() => void propsPorts.refetch()}
            />
            {propsPorts.isLoading ? (
              <p role="status" className="text-sm text-muted-foreground">
                {t("loadingPorts")}
              </p>
            ) : !portsById.size &&
              !propsPorts.hasNextPage &&
              !propsPorts.error ? (
              <p className="text-sm text-muted-foreground">
                {t(inScope ? "noScopedPorts" : "noTargetPorts")}
              </p>
            ) : (
              <div className="grid max-h-52 grid-cols-2 gap-1 overflow-auto">
                {[...portsById].map(([id, name]) => (
                  <label
                    key={id}
                    className="flex items-center gap-2 rounded px-1.5 py-2 text-sm hover:bg-muted/30"
                  >
                    <Checkbox
                      checked={activePorts.ids.includes(id)}
                      onCheckedChange={(value) => {
                        const ids =
                          value === true
                            ? [...new Set([...activePorts.ids, id])]
                            : activePorts.ids.filter(
                                (existing) => existing !== id,
                              );
                        patchPorts({ ids });
                        if (value !== true && id === layer2Port)
                          setLayer2Port("");
                      }}
                    />
                    {name}
                  </label>
                ))}
              </div>
            )}
            {propsPorts.hasNextPage &&
              (!inScope || portsById.size < inScope.size) && (
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={propsPorts.isFetchingNextPage}
                  onClick={() => void propsPorts.fetchNextPage()}
                >
                  {t("morePorts")}
                </Button>
              )}
          </section>
        )}
        {isPort && isDevice && layer2Choices.length > 0 && (
          <section className="space-y-3 rounded-lg border px-3 py-2.5">
            <div className="space-y-2">
              <Label htmlFor={`${deviceControl}-port`}>{t("layer2Port")}</Label>
              <Select value={layer2Port} onValueChange={setLayer2Port}>
                <SelectTrigger
                  id={`${deviceControl}-port`}
                  className="w-full sm:max-w-sm"
                >
                  <SelectValue placeholder={t("chooseLayer2Port")} />
                </SelectTrigger>
                <SelectContent>
                  {layer2Choices.map(([id, name]) => (
                    <SelectItem key={id} value={id}>
                      {name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
            {layer2Current && (
              <SwitchportFields
                value={layer2Current}
                onChange={(value) =>
                  patchPorts({
                    layer2: { ...activePorts.layer2, [layer2Port]: value },
                  })
                }
              />
            )}
          </section>
        )}
      </div>
      <div className="flex flex-wrap items-center justify-end gap-3 border-t px-5 py-4">
        {(invalidRoute || invalidOtherRoute || invalidLayer2) && (
          <p role="status" className="mr-auto text-xs text-muted-foreground">
            {t(
              invalidLayer2
                ? "layer2Invalid"
                : invalidRoute
                  ? "routeRequired"
                  : "otherRouteRequired",
            )}
          </p>
        )}
        <Button
          size="sm"
          disabled={
            invalidRoute ||
            invalidOtherRoute ||
            invalidLayer2 ||
            (!dirty && draft === assignment && !Object.keys(portEdits).length)
          }
          onClick={apply}
        >
          {t("applyParameters")}
        </Button>
      </div>
    </div>
  );
}

function SwitchportFields({
  value,
  onChange,
}: {
  value: SwitchportForm;
  onChange: (value: SwitchportForm) => void;
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const id = useId();
  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <div className="space-y-2">
        <Label htmlFor={`${id}-mode`}>{t("layer2Mode")}</Label>
        <Select
          value={value.mode}
          onValueChange={(mode: SwitchportForm["mode"]) =>
            onChange({ ...value, mode })
          }
        >
          <SelectTrigger id={`${id}-mode`}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="keep">{t("layer2Keep")}</SelectItem>
            <SelectItem value="access">Access</SelectItem>
            <SelectItem value="trunk">Trunk</SelectItem>
          </SelectContent>
        </Select>
      </div>
      {value.mode !== "keep" && (
        <div className="space-y-2">
          <Label htmlFor={`${id}-bridge`}>{t("layer2Bridge")}</Label>
          <Input
            id={`${id}-bridge`}
            placeholder="br_default"
            maxLength={15}
            value={value.bridge}
            onChange={(e) => onChange({ ...value, bridge: e.target.value })}
          />
        </div>
      )}
      {value.mode === "access" && (
        <div className="space-y-2">
          <Label htmlFor={`${id}-access`}>Access VLAN</Label>
          <Input
            id={`${id}-access`}
            inputMode="numeric"
            value={value.access}
            required
            onChange={(e) => onChange({ ...value, access: e.target.value })}
          />
        </div>
      )}
      {value.mode === "trunk" && (
        <>
          <div className="space-y-2">
            <Label htmlFor={`${id}-tagged`}>{t("layer2Tagged")}</Label>
            <Input
              id={`${id}-tagged`}
              value={value.allowed}
              required
              onChange={(e) => onChange({ ...value, allowed: e.target.value })}
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor={`${id}-native`}>{t("layer2Native")}</Label>
            <Input
              id={`${id}-native`}
              inputMode="numeric"
              placeholder={t("layer2NativePlaceholder")}
              value={value.native}
              onChange={(e) => onChange({ ...value, native: e.target.value })}
            />
          </div>
        </>
      )}
    </div>
  );
}
