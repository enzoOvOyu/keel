import { useState, useRef } from "react";
import { useQuery, useQueries } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { ErrorNotice, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { roleName } from "./planPresentation";
import { targetNos, collectedDevice } from "./switchPresentation";
import { AddressEditor } from "./AddressEditor";
type S = components["schemas"];
export function SwitchEngineeringInfo({
  device,
  preparation,
  plan,
  activities,
  queryKey,
  workspace,
  observed: retained,
  showInterfaces = true,
  editAddress = false,
}: {
  device: S["CmdbAsset"];
  preparation?: S["FabricDevicePreparation"];
  plan?: S["FabricPlan"];
  activities: S["FabricDeviceActivity"][];
  queryKey: unknown[];
  workspace: S["FabricWorkspace"];
  observed?: S["FabricCollectedDevice"];
  showInterfaces?: boolean;
  editAddress?: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (z: string, e: string) => (i18n.language.startsWith("en") ? e : z);
  const id = device.ci_id;
  const [editing, setEditing] = useState(editAddress);
  const root = useRef<HTMLDivElement>(null);
  const finishEditing = () => {
    setEditing(false);
    requestAnimationFrame(() =>
      root.current
        ?.querySelector<HTMLButtonElement>("[data-edit-address]")
        ?.focus(),
    );
  };
  const [visiblePorts, setVisiblePorts] = useState(25);
  const engineering = useEngineering();
  const canEditAddress = engineering.data?.permissions.includes(
    "fabric.blueprint.write",
  );
  const assigned = [
    ...new Map(
      (
        plan?.implementation?.assignments.filter((a) =>
          a.asset_ids.includes(id),
        ) || []
      ).map((a) => [`${a.profile_id}:${a.profile_revision}`, a]),
    ).values(),
  ];
  const profiles = useQueries({
    queries: assigned.map((a) => ({
      queryKey: [
        ...queryKey,
        "fixed-plan-profile",
        a.profile_id,
        a.profile_revision,
      ],
      queryFn: ({ signal }: { signal: AbortSignal }) =>
        api
          .GET("/fabric/configuration/profiles/{profile_id}", {
            signal,
            params: {
              path: { profile_id: a.profile_id },
              query: { revision: a.profile_revision },
            },
          })
          .then(unwrap),
      retry: false,
    })),
  });
  const nos = targetNos(profiles.flatMap((p) => (p.data ? [p.data] : [])));
  const executionId = activities.find((a) => a.execution_id)?.execution_id;
  const execution = useQuery({
    queryKey: [...queryKey, "device-latest-execution", executionId],
    enabled: !retained && !!executionId,
    queryFn: ({ signal }) =>
      api
        .GET("/auto-jobs/executions/{execution_id}", {
          signal,
          params: { path: { execution_id: executionId! } },
        })
        .then(unwrap),
    retry: false,
  });
  const observed = retained?.details_deferred
    ? undefined
    : retained || collectedDevice(execution.data?.outputs, id);
  const intents = plan?.devices.filter((d) => d.asset_id === id) || [];
  const roles =
    preparation?.inherited_role ||
    device.device_role ||
    [...new Set(intents.map((d) => d.role))].join(" / ");
  const planes =
    preparation?.inherited_plane ||
    [
      ...new Set(
        intents.flatMap(
          (d) =>
            plan?.planes
              .filter((p) => p.plane_id === d.plane_id)
              .map((p) => p.name) || [],
        ),
      ),
    ].join(" / ");
  const targets = preparation?.addressing || [];
  const plannedIPs = (purpose: string) =>
    targets
      .filter((v) => v.purpose === purpose)
      .flatMap((v) =>
        v.addresses.map(
          (a) => `${v.interface_name} · ${a}${v.vrf ? ` · ${v.vrf}` : ""}`,
        ),
      )
      .sort()
      .join("\n");
  const actualIPs = (purpose: string) =>
    observed?.addressing
      ?.filter((v) => v.purpose === purpose)
      .flatMap((v) =>
        v.addresses.map(
          (a) => `${v.interface_name} · ${a}${v.vrf ? ` · ${v.vrf}` : ""}`,
        ),
      )
      .sort()
      .join("\n") || "";
  const managementName = observed?.addressing?.find(
    (v) => v.purpose === "management",
  )?.interface_name;
  const actualMAC =
    observed?.interfaces
      .filter(
        (v) =>
          v.name === managementName ||
          (!managementName &&
            observed.nos_name?.toLowerCase().includes("cumulus") &&
            v.name === "eth0"),
      )
      .map((v) => v.mac_address)
      .filter(Boolean)
      .join(" / ") || "";
  const source = device.source_details?.engineering;
  const rows = [
    {
      label: w("设备名称", "Hostname"),
      planned: device.display_name,
      actual: observed?.hostname || "",
      compare: true,
    },
    {
      label: w("型号 / SN", "Model / SN"),
      planned: [device.model_name, device.primary_serial]
        .filter(Boolean)
        .join(" · "),
      actual: [observed?.model, observed?.serial_number]
        .filter(Boolean)
        .join(" · "),
      compare: false,
    },
    {
      label: w("角色 / 平面", "Role / plane"),
      planned: [roleName(roles, w), planes].filter(Boolean).join(" · "),
      actual: "",
      compare: false,
    },
    {
      label: w("机柜 / U位", "Rack / U"),
      planned:
        device.locations
          ?.map((p) => `${p.rack_name} · U${p.u_start}`)
          .join(" / ") || "",
      actual: "",
      compare: false,
    },
    {
      label: w("管理 IP/前缀", "Management IP/prefix"),
      planned: plannedIPs("management"),
      actual: actualIPs("management"),
      compare: true,
    },
    {
      label: w("管理 MAC", "Management MAC"),
      planned: source?.management_mac || "",
      actual: actualMAC,
      compare: true,
    },
    {
      label: w("Loopback IP/前缀", "Loopback IP/prefix"),
      planned: plannedIPs("loopback"),
      actual: actualIPs("loopback"),
      compare: true,
    },
    {
      label: w("网关", "Gateway"),
      planned: targets
        .flatMap((v) =>
          v.gateway ? [`${v.interface_name} · ${v.gateway}`] : [],
        )
        .join("\n"),
      actual:
        observed?.addressing
          ?.flatMap((v) =>
            v.gateway ? [`${v.interface_name} · ${v.gateway}`] : [],
          )
          .join("\n") || "",
      compare: true,
    },
    {
      label: w("NOS 平台 / 版本", "NOS platform / version"),
      planned: nos.name
        ? [
            nos.name,
            nos.versions.join(" / ") +
              w("（配置兼容）", " (configuration compatibility)"),
          ].join(" · ")
        : "",
      actual: [observed?.nos_name, observed?.nos_version]
        .filter(Boolean)
        .join(" "),
      compare: false,
    },
  ];
  return (
    <div ref={root} className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <div className="text-xs text-muted-foreground">
          {w("当前接入地址", "Current access address")}{" "}
          <span className="ml-2 font-mono text-foreground">
            {preparation?.management_host || "—"}
          </span>
        </div>
        {canEditAddress && !editing && (
          <Button
            size="sm"
            variant="outline"
            data-edit-address
            onClick={() => setEditing(true)}
          >
            {w("编辑规划信息", "Edit planned information")}
          </Button>
        )}
      </div>
      <ErrorNotice
        error={execution.error || profiles.find((p) => p.error)?.error}
      />
      <div className="grid gap-x-4 gap-y-0 md:grid-cols-2">
        {(["planned", "actual"] as const).map((column) => (
          <section
            key={column}
            className="grid overflow-hidden rounded-xl border bg-card"
            style={{ gridRow: "span 10", gridTemplateRows: "subgrid" }}
          >
            <header className="flex items-center justify-between border-b bg-muted/20 px-4 py-3">
              <h3 className="text-sm font-semibold">
                {column === "planned"
                  ? w("规划信息", "Planned information")
                  : w("实际信息", "Observed information")}
              </h3>
              <span className="text-xs text-muted-foreground">
                {column === "planned" ? (
                  "Kickoff / Fabric"
                ) : observed ? (
                  <DateValue value={observed.observed_at} />
                ) : retained?.details_deferred ? (
                  w("读取实际信息…", "Loading observations…")
                ) : (
                  w("尚无成功回采", "No successful collection")
                )}
              </span>
            </header>
            <dl className="contents">
              {rows.map((r, index) => {
                const difference =
                  r.compare && r.planned && r.actual && r.planned !== r.actual;
                return (
                  <div
                    key={r.label}
                    className="grid min-h-12 grid-cols-[100px_minmax(0,1fr)] items-start gap-3 border-b px-4 py-2.5 last:border-b-0"
                  >
                    <dt className="pt-0.5 text-xs text-muted-foreground">
                      {r.label}
                    </dt>
                    <dd
                      title={
                        column === "actual" &&
                        observed?.field_observed_at?.[
                          [
                            "hostname",
                            "serial_number",
                            "",
                            "",
                            "addressing",
                            "interfaces",
                            "addressing",
                            "addressing",
                            "nos_version",
                          ][index]
                        ]
                          ? new Date(
                              observed.field_observed_at[
                                [
                                  "hostname",
                                  "serial_number",
                                  "",
                                  "",
                                  "addressing",
                                  "interfaces",
                                  "addressing",
                                  "addressing",
                                  "nos_version",
                                ][index]
                              ],
                            ).toLocaleString(i18n.language)
                          : undefined
                      }
                      className="min-w-0 whitespace-pre-line break-words font-mono text-xs leading-5"
                    >
                      {r[column] || (
                        <span className="font-sans text-muted-foreground">
                          {column === "planned"
                            ? w("未填写", "Not provided")
                            : retained?.details_deferred
                              ? w("读取中…", "Loading…")
                              : w("未回采此项", "Not collected")}
                        </span>
                      )}
                      {difference && (
                        <Badge
                          variant="outline"
                          className="ml-2 border-warning/40 text-[10px] text-warning"
                        >
                          {w("不同", "Different")}
                        </Badge>
                      )}
                    </dd>
                  </div>
                );
              })}
            </dl>
          </section>
        ))}
      </div>
      {editing && canEditAddress && (
        <div className="rounded-xl border bg-card p-4">
          <AddressEditor
            ids={[id]}
            workspace={workspace}
            queryKey={queryKey}
            onSaved={finishEditing}
            onCancel={finishEditing}
          />
        </div>
      )}
      {targets.some((v) => v.purpose === "interface") && (
        <section className="rounded-lg border p-4">
          <h3 className="mb-2 text-sm font-medium">
            {w("接口地址规划", "Planned interface addresses")}
          </h3>
          <div className="grid gap-2 text-xs">
            {targets
              .filter((v) => v.purpose === "interface")
              .map((v) => (
                <div
                  className="grid grid-cols-[100px_1fr] gap-3 font-mono"
                  key={v.interface_name}
                >
                  <span>{v.interface_name}</span>
                  <span>
                    {v.addresses.join("; ")} {v.vrf && `· ${v.vrf}`}
                  </span>
                </div>
              ))}
          </div>
        </section>
      )}
      {showInterfaces && (
        <details className="rounded-lg border bg-card">
          <summary className="cursor-pointer px-4 py-3 text-sm font-medium">
            {w("实际接口详情", "Observed interface details")} ·{" "}
            {observed?.interfaces.length || 0}
          </summary>
          <div className="max-h-80 overflow-auto border-t">
            <table className="w-full text-left text-xs">
              <thead className="sticky top-0 bg-muted">
                <tr>
                  {[w("接口", "Interface"), w("类型", "Type"), "MAC", "IP"].map(
                    (h) => (
                      <th key={h} className="px-4 py-2 font-medium">
                        {h}
                      </th>
                    ),
                  )}
                </tr>
              </thead>
              <tbody>
                {observed?.interfaces.slice(0, visiblePorts).map((p) => (
                  <tr className="border-t hover:bg-muted/30" key={p.name}>
                    <td className="px-4 py-2 font-mono">{p.name}</td>
                    <td className="px-4 py-2">{p.kind}</td>
                    <td className="px-4 py-2 font-mono">
                      {p.mac_address || "—"}
                    </td>
                    <td className="px-4 py-2 font-mono">
                      {p.ip_addresses?.join("; ") || "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {observed && observed.interfaces.length > visiblePorts && (
              <Button
                size="sm"
                variant="ghost"
                className="m-2"
                onClick={() => setVisiblePorts((n) => n + 25)}
              >
                {w("加载更多接口", "More interfaces")}
              </Button>
            )}
          </div>
        </details>
      )}
    </div>
  );
}
