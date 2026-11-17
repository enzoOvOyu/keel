import { useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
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

export function PlanTargetEditor({
  assignment,
  profile,
  queryKey,
  plan,
  w,
  onSave,
}: {
  assignment: S["FabricPlanAssignment"];
  profile: S["FabricConfigProfile"];
  plan: S["FabricPlan"] | S["FabricPlanWrite"];
  queryKey: unknown[];
  w: W;
  onSave: (value: S["FabricPlanAssignment"]) => void;
}) {
  const [draft, setDraft] = useState(assignment);
  const [asset, setAsset] = useState(
    assignment.domain === "routing" ? assignment.asset_ids[0] : "group",
  );
  const [page, setPage] = useState(0);
  const pageIds = assignment.asset_ids.slice(page * 40, (page + 1) * 40);
  const devices = useQuery({
    queryKey: [...queryKey, "plan-target-devices", pageIds],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: pageIds.join(","), limit: 40 } },
        })
        .then(unwrap),
  });
  const [target, setTarget] = useState(
    planningProfile(profile, assignment, asset === "group" ? undefined : asset)
      .target,
  );
  const [defaults, setDefaults] = useState(
    assignment.port_defaults ||
      (assignment.inherit_profile_parameters === false
        ? {}
        : profile.port_defaults) ||
      {},
  );
  const inheritedPorts = (id: string) =>
    plan.port_intents?.filter((p) => p.asset_id === id).map((p) => p.port_id) ||
    [];
  const [portIds, setPortIds] = useState<string[]>(
    assignment.device_targets?.find((t) => t.asset_id === asset)?.port_ids ||
      inheritedPorts(asset),
  );
  const [saved, setSaved] = useState(false);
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
  });
  const stage = (force = false) => {
    if (!dirty && !force) return draft;
    if (asset === "group")
      return {
        ...draft,
        ...(assignment.domain === "baseline"
          ? { hostname_from_device_name: useNames }
          : {}),
        ...(assignment.domain === "port"
          ? { port_defaults: defaults }
          : { configuration: target }),
      };
    const config =
      assignment.domain === "port"
        ? { ports: portIds.map((port_id) => ({ ...defaults, port_id })) }
        : target;
    const device: S["FabricPlanDeviceTarget"] = {
      asset_id: asset,
      configuration: config,
      ...(assignment.domain === "port" ? { port_ids: portIds } : {}),
    };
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
    setSaved(false);
    setDirty(false);
    const effective = planningProfile(
      profile,
      next,
      id === "group" ? undefined : id,
    );
    setTarget(effective.target);
    const ownPorts = next.device_targets?.find((t) => t.asset_id === id);
    const ownSettings = ownPorts?.configuration?.ports?.[0];
    setDefaults(
      ownSettings ||
        next.port_defaults ||
        (next.inherit_profile_parameters === false
          ? {}
          : profile.port_defaults) ||
        {},
    );
    setPortIds(ownPorts?.port_ids || inheritedPorts(id));
  };
  const invalidRoute =
    assignment.domain === "routing" &&
    (!target.routing?.local_asn ||
      !target.routing.router_id.trim() ||
      !target.routing.vrf.trim());
  return (
    <div className="space-y-5">
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-sm font-semibold">
          {w("实施参数", "Implementation parameters")}
        </h3>
        <Button
          size="sm"
          disabled={invalidRoute}
          onClick={() => {
            const next = stage(true);
            setDraft(next);
            onSave(next);
            setSaved(true);
            setDirty(false);
          }}
        >
          {w("应用到规划", "Apply to plan")}
        </Button>
      </div>
      <div className="space-y-2">
        <Label>{w("配置对象", "Configure")}</Label>
        <Select value={asset} onValueChange={select}>
          <SelectTrigger>
            <SelectValue placeholder={w("选择设备", "Select device")} />
          </SelectTrigger>
          <SelectContent>
            {assignment.domain !== "routing" && (
              <SelectItem value="group">
                {w("整组共享参数", "Shared group settings")}
              </SelectItem>
            )}
            {asset !== "group" && !pageIds.includes(asset) && (
              <SelectItem value={asset}>
                {w("当前设备", "Current device")}
              </SelectItem>
            )}
            {devices.data?.items.map((d) => (
              <SelectItem key={d.ci_id} value={d.ci_id}>
                {d.display_name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {assignment.asset_ids.length > 40 && (
        <div className="flex items-center justify-between">
          <Button
            size="sm"
            variant="ghost"
            disabled={!page}
            onClick={() => setPage((p) => p - 1)}
          >
            {w("上一页设备", "Previous devices")}
          </Button>
          <span className="text-xs text-muted-foreground">
            {page + 1}/{Math.ceil(assignment.asset_ids.length / 40)}
          </span>
          <Button
            size="sm"
            variant="ghost"
            disabled={(page + 1) * 40 >= assignment.asset_ids.length}
            onClick={() => setPage((p) => p + 1)}
          >
            {w("下一页设备", "Next devices")}
          </Button>
        </div>
      )}
      <ErrorNotice error={devices.error || ports.error} />
      {asset === "group" &&
        assignment.domain === "baseline" &&
        assignment.asset_ids.length > 1 && (
          <p className="text-xs text-muted-foreground">
            {w(
              "DNS、NTP 可整组设置；主机名请切换到具体设备填写。",
              "Set shared DNS/NTP here; select a device for its hostname.",
            )}
          </p>
        )}
      {asset === "group" && assignment.domain === "baseline" && (
        <label className="flex items-center gap-3 rounded-lg border p-3 text-sm">
          <Checkbox
            checked={useNames}
            onCheckedChange={(v) => {
              setUseNames(v === true);
              setDirty(true);
              setSaved(false);
            }}
          />
          {w(
            "采用各设备登记名称作为主机名",
            "Use each registered device name as its hostname",
          )}
        </label>
      )}
      <ConfigurationFields
        domain={assignment.domain}
        target={target}
        setTarget={(v) => {
          setTarget(v);
          setSaved(false);
          setDirty(true);
        }}
        defaults={defaults}
        setDefaults={(v) => {
          setDefaults(v);
          setSaved(false);
          setDirty(true);
        }}
        hideHostname={asset === "group" && assignment.asset_ids.length > 1}
        w={w}
      />
      {assignment.domain === "port" && asset !== "group" && (
        <section className="space-y-3 rounded-lg border p-4">
          <h4 className="text-sm font-medium">
            {w("应用端口", "Target ports")} · {portIds.length}
          </h4>
          <div className="max-h-64 overflow-auto">
            {ports.data?.pages
              .flatMap((p) => p.items)
              .map((p) => (
                <label
                  key={p.ci_id}
                  className="flex items-center gap-3 px-2 py-2 text-sm hover:bg-muted/30"
                >
                  <Checkbox
                    checked={portIds.includes(p.ci_id)}
                    onCheckedChange={(v) => {
                      setPortIds((ids) =>
                        v === true
                          ? [...new Set([...ids, p.ci_id])]
                          : ids.filter((id) => id !== p.ci_id),
                      );
                      setSaved(false);
                      setDirty(true);
                    }}
                  />
                  {p.name}
                </label>
              ))}
          </div>
          {ports.hasNextPage && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => ports.fetchNextPage()}
            >
              {w("更多端口", "More ports")}
            </Button>
          )}
        </section>
      )}
      {invalidRoute && (
        <p role="status" className="text-sm text-muted-foreground">
          {w(
            "填写该设备的 VRF、本地 ASN 和 Router ID。邻居采用实际规划值。",
            "Enter this device's VRF, local ASN and Router ID; use explicitly planned peers.",
          )}
        </p>
      )}
      {saved && (
        <p role="status" className="text-sm text-success">
          {w(
            "已加入待确认规划，确认方案后生效。",
            "Added to the draft; confirm the plan to save it.",
          )}
        </p>
      )}
    </div>
  );
}
