import "./rack-i18n";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import {
  ArrowRight,
  Cable,
  ChevronRight,
  Network,
  Server,
  Box,
  X,
} from "lucide-react";
import { CopyValue, DateValue } from "../admin/common";
import { QueryState, Pager } from "./QueryShared";
import { type S, type useTopologySource, useConnections } from "./query";
import { type SetView } from "./shared";
import { rackPlanningPower, rackPowerSettings } from "./rackPlanningPower";
type Source = ReturnType<typeof useTopologySource>;
export const speed = (n: number | null | undefined) =>
  n == null || n === 0
    ? "—"
    : n >= 1e9
      ? `${n / 1e9}G`
      : n >= 1e6
        ? `${n / 1e6}M`
        : `${n} bps`;
export function RackInformation({
  source,
  rackId,
  node,
  rackNode,
  tab,
  setTab,
  set,
  embedded = false,
}: {
  source: Source;
  rackId: string;
  node?: S["TopologyNode"];
  rackNode: S["TopologyNode"];
  tab: string;
  setTab: (tab: string) => void;
  set: SetView;
  embedded?: boolean;
}) {
  const { t, i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const w = (a: string, b: string) => (zh ? a : b);
  const p = source.params,
    id = node?.asset.asset_id,
    port = p.get("port");
  const spec = node?.model?.specification;
  const rackSpec = rackNode.model?.specification;
  const rackPower = rackNode.asset.source_details;
  const plannedLoad = rackPlanningPower("planned_load", rackPower);
  const availablePower = rackPlanningPower("capacity", rackPower);
  const sourceDimensions =
    source.source.stage === "planning" ? node?.asset.source_details : undefined;
  const height =
    node?.placement?.u_height ?? sourceDimensions?.u_height ?? spec?.u_height;
  const heightLabel = node?.placement
    ? t("rack.uHeight")
    : sourceDimensions?.u_height != null
      ? w("资料占高", "Source height")
      : spec?.u_height != null
        ? w("型号占高", "Model height")
        : t("rack.uHeight");
  const mountingFace =
    node?.placement?.mounting_face ?? sourceDimensions?.mounting_face;
  const portQuery = useConnections(
    source,
    {
      view: "ports",
      asset_id: id,
      limit: 48,
      cursor: p.get("port_cursor") ?? undefined,
    },
    !!id && tab === "cabling",
  );
  const selectedPortQuery = useConnections(
    source,
    { view: "ports", asset_id: id, port_id: port ?? undefined, limit: 1 },
    !!id &&
      !!port &&
      tab === "cabling" &&
      !portQuery.data?.ports?.some((x) => x.port_id === port),
  );
  const selectedPort =
    portQuery.data?.ports?.find((x) => x.port_id === port) ??
    selectedPortQuery.data?.ports?.[0];
  const connections = useConnections(
    source,
    {
      root_id: undefined,
      asset_id: id,
      port_id: port ?? undefined,
      limit: 12,
      cursor: p.get("member_cursor") ?? undefined,
    },
    !!id && tab === "cabling",
  );
  const section = (p.get("rack_mapping") ??
    "expected_components") as S["TopologyRackMapping"]["section"];
  const mapping = useQuery({
    queryKey: [
      ...source.key,
      "rack-composition",
      rackId,
      id,
      section,
      p.get("mapping_cursor"),
    ],
    enabled: !!id && tab === "composition",
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/racks/{rack_id}/detail", {
          params: {
            path: { rack_id: rackId },
            query: {
              ...source.source,
              view: section,
              asset_id: id,
              limit: 24,
              cursor: p.get("mapping_cursor") ?? undefined,
            },
          },
          signal,
        }),
      ),
    staleTime: 60_000,
    retry: false,
  });
  const full = useQuery({
    queryKey: [...source.key, "rack-evidence", id],
    enabled: !!id && tab === "evidence",
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/subgraph", {
          params: {
            query: {
              ...source.source,
              root_id: id,
              view: "assets",
              q: id,
              detail: "full",
              limit: 1,
            },
          },
          signal,
        }),
      ),
    staleTime: 60_000,
    retry: false,
  });
  const displayPorts = portQuery.data?.ports ?? [];
  const portMeta = portQuery.data?.port_summaries ?? [];
  const selectedMeta =
    portMeta.find((x) => x.port_id === port) ??
    selectedPortQuery.data?.port_summaries?.[0];
  const selectedInterfaces = [
    ...new Map(
      [
        ...(portQuery.data?.interfaces ?? []),
        ...(selectedPortQuery.data?.interfaces ?? []),
      ].map((entry) => [entry.interface_id, entry]),
    ).values(),
  ].filter((entry) => selectedMeta?.interface_ids.includes(entry.interface_id));
  const macs = [
    ...new Set(
      selectedInterfaces.flatMap((entry) =>
        entry.mac_address ? [entry.mac_address] : [],
      ),
    ),
  ];
  const purposeLabels: Record<string, string> = {
    compute: w("高速计算网", "Compute network"),
    storage: w("存储网", "Storage"),
    management: w("主机管理", "Host management"),
    in_band: w("主机管理", "Host management"),
    inband: w("主机管理", "Host management"),
    oob: w("带外管理", "Out-of-band"),
    bmc: "BMC",
    nvlink: "NVLink",
    power_management: w("电源管理", "Power management"),
  };
  const interfaces = new Map(
    (portQuery.data?.interfaces ?? []).map((x) => [x.interface_id, x]),
  );
  const portGroups = new Map<string, S["CmdbPort"][]>();
  for (const entry of displayPorts) {
    const purposes = (
      portMeta.find((x) => x.port_id === entry.port_id)?.interface_ids ?? []
    ).flatMap((id) => {
      const purpose = interfaces.get(id)?.network_purpose;
      const label = purpose ? purposeLabels[purpose] : undefined;
      return label ? [label] : [];
    });
    const label = embedded
      ? [...new Set(purposes)].join(" / ") ||
        w("用途未登记", "Purpose unrecorded")
      : "";
    const group = portGroups.get(label) ?? [];
    group.push(entry);
    portGroups.set(label, group);
  }
  const pickPort = (v: string | null) =>
    set({
      port: v,
      owner: id ?? null,
      selected: v ?? id ?? null,
      selected_kind: v ? "port" : "asset",
      member_cursor: null,
    });
  const componentLabel = (kind: string) =>
    ({
      gpu: "GPU",
      cpu: "CPU",
      memory: t("rack.memory"),
      nic: "NIC",
      hca: "HCA",
      dpu: "DPU",
      nvswitch: "NVSwitch",
      psu: "PSU",
      drive: "NVMe / Drive",
      optic: "Optic",
    })[kind] ?? kind;
  const metric = (label: string, value: unknown, unit = "") => (
    <div key={label} className="flex items-start justify-between gap-4 py-2">
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 text-right font-medium tabular-nums">
        {value == null || value === "" ? (
          <span className="font-normal text-muted-foreground">
            {t("rack.unknown")}
          </span>
        ) : (
          String(value) + (unit ? " " + unit : "")
        )}
      </dd>
    </div>
  );
  const powerRows = (s?: S["CmdbModelSpecification"]) =>
    [
      ["rack.ratedPower", s?.power_w, "W"],
      ["rack.typicalPower", s?.infrastructure?.typical_power_w, "W"],
      ["rack.maximumPower", s?.infrastructure?.maximum_power_w, "W"],
      ["rack.apparentPower", s?.infrastructure?.rated_power_va, "VA"],
      ["rack.outlets", s?.infrastructure?.outlet_count, ""],
      ["rack.weight", s?.weight_kg, "kg"],
    ]
      .filter(([, value]) => value != null)
      .map(([label, v, u]) => metric(t(String(label)), v, String(u)));
  const fact = (v: string) => t("topo." + v);
  return (
    <aside
      className={
        embedded
          ? "flex min-h-0 min-w-0 flex-col"
          : "flex min-h-0 min-w-0 flex-col border-t bg-surface xl:border-l xl:border-t-0"
      }
      aria-label={embedded ? undefined : t("rack.details")}
    >
      {!embedded && (
        <>
          <header className="shrink-0 px-4 pt-4 pb-3">
            <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
              {node?.asset.asset_type === "server" ? (
                <Server className="size-3.5" />
              ) : (
                <Network className="size-3.5" />
              )}
              {node?.asset.device_role ??
                node?.asset.device_subtype ??
                node?.asset.asset_type ??
                t("rack.selectDevice")}
            </div>
            <h3 className="break-words text-base font-semibold leading-snug">
              {node?.asset.display_name ?? t("rack.selectDevice")}
            </h3>
            <p
              className="mt-1 truncate text-xs text-muted-foreground"
              title={node?.asset.model_name ?? undefined}
            >
              {node?.asset.model_name ??
                t("rack.model") + " " + t("rack.unknown")}
            </p>
          </header>
          <Tabs
            value={tab}
            onValueChange={setTab}
            className="min-w-0 shrink-0 border-b"
          >
            <TabsList className="h-auto w-full justify-start overflow-x-auto rounded-none bg-transparent px-3 pb-2">
              {[
                "assets",
                "cabling",
                "composition",
                "installation",
                "capacity",
                "power",
                "evidence",
              ].map((k) => (
                <TabsTrigger
                  key={k}
                  value={k}
                  className="h-8 shrink-0 px-2 text-xs"
                >
                  {t("rack.tab_" + k)}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
        </>
      )}
      <div className="min-h-0 flex-1 overflow-auto text-[13px]">
        {!node ? (
          <p className="p-5 text-muted-foreground">{t("rack.emptyRack")}</p>
        ) : (
          <>
            {tab === "assets" && (
              <div className="space-y-5 p-4">
                <div className="grid grid-cols-3 divide-x border-b pb-4">
                  {[
                    [
                      node.placement?.u_start != null
                        ? "U" + node.placement.u_start
                        : node.asset.source_details?.u_start != null
                          ? "U" + node.asset.source_details.u_start
                          : "—",
                      !node.placement &&
                      node.asset.source_details?.u_start != null
                        ? t("rack.sourceU")
                        : t("rack.knownPosition"),
                    ],
                    [height != null ? height + "U" : "—", heightLabel],
                    [node.port_count ?? "—", t("rack.ports")],
                  ].map(([value, label]) => (
                    <div className="px-2 first:pl-0" key={String(label)}>
                      <div className="text-xl font-semibold tabular-nums">
                        {value}
                      </div>
                      <div className="mt-1 text-xs text-muted-foreground">
                        {label}
                      </div>
                    </div>
                  ))}
                </div>
                <section>
                  <h4 className="mb-2 font-medium">
                    {t("rack.assets")} / {t("rack.composition")}
                  </h4>
                  <dl className="divide-y">
                    {metric(t("rack.type"), node.asset.asset_type)}
                    {metric(t("rack.role"), node.asset.device_role)}
                    {metric(t("rack.expectedGPU"), node.expected_gpu_count)}
                    {node.component_counts?.map((x) =>
                      metric(
                        componentLabel(x.component_type) +
                          " · " +
                          t("rack.registered"),
                        x.count,
                      ),
                    )}
                    {metric(t("rack.sourceName"), fact(node.asset.fact_state))}
                  </dl>
                </section>
                <Button
                  variant="outline"
                  className="w-full justify-between"
                  size="sm"
                  onClick={() => setTab("composition")}
                >
                  <Box className="size-4" />
                  {t("rack.composition")}
                  <ChevronRight className="size-4" />
                </Button>
                <details className="border-t pt-3">
                  <summary className="cursor-pointer text-xs text-muted-foreground">
                    {t("rack.identity")}
                  </summary>
                  <div className="mt-2 break-all">
                    <CopyValue value={node.asset.asset_id} />
                  </div>
                </details>
                <Button
                  size="sm"
                  variant="ghost"
                  className="w-full justify-between"
                  onClick={() =>
                    set({
                      view: "global",
                      global_focus: rackId,
                      root: null,
                      network: null,
                      selected: id ?? null,
                      selected_kind: "asset",
                    })
                  }
                >
                  {t("rack.openGlobal")}
                  <ArrowRight className="size-4" />
                </Button>
              </div>
            )}
            {tab === "cabling" && (
              <div className="space-y-4 p-4">
                <div className="flex items-center justify-between">
                  <h4 className="font-medium">{t("rack.portDetails")}</h4>
                  <span className="text-xs tabular-nums text-muted-foreground">
                    {portQuery.data?.coverage.total ?? "—"} {t("rack.ports")}
                  </span>
                </div>
                <QueryState query={portQuery} />
                {[...portGroups].map(([label, entries]) => (
                  <section key={label}>
                    {label && (
                      <h5 className="mb-2 text-xs font-medium text-muted-foreground">
                        {label}
                      </h5>
                    )}
                    <div className="grid grid-cols-3 gap-1.5">
                      {entries.map((x) => {
                        const meta = portMeta.find(
                          (m) => m.port_id === x.port_id,
                        );
                        return (
                          <Button
                            data-rack-port={x.port_id}
                            key={x.port_id}
                            variant={
                              port === x.port_id ? "secondary" : "outline"
                            }
                            className="h-auto min-w-0 flex-col items-start gap-1 px-2 py-2"
                            title={x.name}
                            onClick={() =>
                              pickPort(port === x.port_id ? null : x.port_id)
                            }
                          >
                            <span className="w-full truncate font-mono text-xs">
                              {x.name}
                            </span>
                            <span className="text-xs font-normal text-muted-foreground">
                              {meta?.connection_count ?? "—"}{" "}
                              {t("rack.connections")}
                            </span>
                          </Button>
                        );
                      })}
                    </div>
                  </section>
                ))}
                {portQuery.data && !displayPorts.length && (
                  <p className="text-muted-foreground">{t("rack.noPorts")}</p>
                )}
                <span className="block text-xs text-muted-foreground">
                  {t("rack.index")}
                </span>
                {portQuery.data && (
                  <div role="group" aria-label={t("rack.portPaging")}>
                    <Pager
                      more={portQuery.data.has_more}
                      cursor={portQuery.data.next_cursor}
                      name="port_cursor"
                      set={set}
                    />
                  </div>
                )}
                <QueryState
                  query={
                    selectedPortQuery.isEnabled
                      ? selectedPortQuery
                      : { isPending: false, error: null }
                  }
                />
                {selectedPort && (
                  <section className="rounded-lg border bg-surface-subtle px-3 py-2">
                    <div className="flex items-center justify-between font-mono">
                      <strong>{selectedPort.name}</strong>
                      <Button
                        size="icon"
                        className="size-6"
                        variant="ghost"
                        aria-label={t("rack.allPorts")}
                        onClick={() => pickPort(null)}
                      >
                        <X className="size-3.5" />
                      </Button>
                    </div>
                    <dl className="divide-y">
                      {metric(
                        t("rack.component"),
                        selectedPort.component_display_name,
                      )}
                      {metric(
                        t("rack.interface"),
                        selectedInterfaces
                          .map((entry) => entry.name)
                          .join(" / "),
                      )}
                      {embedded &&
                        macs.length > 0 &&
                        metric("MAC", macs.join(" / "))}
                      {metric(
                        t("rack.supported"),
                        selectedPort.supported_speed_bps.map(speed).join(" / "),
                      )}
                      {metric(
                        t("rack.configured"),
                        speed(selectedPort.configured_speed_bps),
                      )}
                      {metric(
                        t("rack.operational"),
                        speed(selectedPort.oper_speed_bps),
                      )}
                    </dl>
                  </section>
                )}
                <div className="flex items-center justify-between border-t pt-3">
                  <h4 className="font-medium">
                    {port ? selectedPort?.name : t("rack.allPorts")}
                  </h4>
                  <span className="text-xs text-muted-foreground">
                    {connections.data?.coverage.total ?? "—"}{" "}
                    {t("rack.connections")}
                  </span>
                </div>
                <QueryState query={connections} />
                {connections.data?.items.map((m) => {
                  const peerLocation =
                    m.asset_a?.asset_id === id ? m.location_b : m.location_a;
                  const peerScope = peerLocation?.rack_id
                    ? peerLocation.rack_id === rackId
                      ? w("柜内接入", "In-rack connection")
                      : w("出柜连接", "External connection")
                    : null;
                  return (
                    <div
                      key={m.connection.connection_id}
                      className={
                        "rounded-lg border p-3 " +
                        (p.get("selected") === m.connection.connection_id
                          ? "border-primary"
                          : "")
                      }
                    >
                      {embedded && peerScope && (
                        <p className="mb-1 text-xs text-muted-foreground">
                          {peerScope}
                        </p>
                      )}
                      <Button
                        variant="link"
                        className="mb-2 h-auto max-w-full justify-start p-0 text-xs"
                        onClick={() =>
                          set({
                            selected: m.connection.connection_id,
                            selected_kind: "connection",
                            owner: id ?? null,
                          })
                        }
                      >
                        <Cable className="size-3.5" />
                        {m.cable?.part_number ??
                          (m.cable
                            ? "Cable " + m.cable.cable_id.slice(0, 8)
                            : t("rack.noCable"))}
                      </Button>
                      {(["a", "b"] as const).map((side) => {
                        const a = m[`asset_${side}`],
                          pt = m[`endpoint_${side}`],
                          location = m[`location_${side}`];
                        return (
                          <div
                            key={side}
                            className="mb-1 flex items-start gap-2"
                          >
                            <span className="w-3 shrink-0 text-xs text-muted-foreground">
                              {side.toUpperCase()}
                            </span>
                            <div className="min-w-0 flex-1">
                              <button
                                className="block max-w-full truncate text-left text-xs font-medium hover:underline"
                                title={a?.display_name}
                                onClick={() =>
                                  a &&
                                  set({
                                    selected: a.asset_id,
                                    selected_kind: "asset",
                                    owner: a.asset_id,
                                    rack: location?.rack_id ?? rackId,
                                    view: location?.rack_id
                                      ? "racks"
                                      : "cabling",
                                    mode: location?.rack_id
                                      ? "spatial"
                                      : "panel",
                                    port: null,
                                    member_cursor: null,
                                    mapping_cursor: null,
                                    port_cursor: null,
                                  })
                                }
                              >
                                {a?.display_name ?? t("rack.noPeer")}
                              </button>
                              <span className="font-mono text-xs text-muted-foreground">
                                {pt?.name ?? "—"}
                              </span>
                            </div>
                            {location?.rack_id && (
                              <Button
                                size="sm"
                                variant="ghost"
                                className="h-6 shrink-0 px-1 text-xs"
                                onClick={() =>
                                  set({
                                    rack: location.rack_id!,
                                    mode: "spatial",
                                    selected: a?.asset_id ?? null,
                                    selected_kind: "asset",
                                    owner: a?.asset_id ?? null,
                                    port: pt?.port_id ?? null,
                                    member_cursor: null,
                                    port_cursor: null,
                                    mapping_cursor: null,
                                  })
                                }
                              >
                                {location.rack_name ?? t("rack.rack")} · U
                                {location.u_start ?? "?"}
                              </Button>
                            )}
                          </div>
                        );
                      })}
                      <div className="mt-2 flex items-center gap-2 border-t pt-2 text-xs text-muted-foreground">
                        <span>
                          {m.cable?.media_type ?? "—"}
                          {m.cable?.length_mm != null
                            ? " · " + m.cable.length_mm / 1000 + " m"
                            : ""}
                        </span>
                        <Badge variant="outline" className="ml-auto text-xs">
                          {fact(m.connection.fact_state)}
                        </Badge>
                        <Button
                          variant="ghost"
                          size="sm"
                          className="h-6 px-1 text-xs"
                          onClick={() =>
                            set({
                              view: "trace",
                              mode: "physical",
                              port:
                                port ??
                                (m.asset_a?.asset_id === id
                                  ? m.endpoint_a?.port_id
                                  : m.endpoint_b?.port_id) ??
                                null,
                              candidate: m.connection.connection_id,
                              branch_cursor: null,
                              network: null,
                              selected: null,
                              member: null,
                              root: null,
                            })
                          }
                        >
                          {t("rack.trace")}
                          <ArrowRight className="size-3" />
                        </Button>
                      </div>
                    </div>
                  );
                })}
                {connections.data && !connections.data.items.length && (
                  <p className="py-4 text-muted-foreground">
                    {t("rack.noConnections")}
                  </p>
                )}
                {connections.data && (
                  <div role="group" aria-label={t("rack.connectionPaging")}>
                    <Pager
                      more={connections.data.has_more}
                      cursor={connections.data.next_cursor}
                      name="member_cursor"
                      set={set}
                    />
                  </div>
                )}
                <Button
                  size="sm"
                  variant="outline"
                  className="w-full"
                  onClick={() =>
                    set({
                      view: "cabling",
                      mode: "panel",
                      network: null,
                      owner: id ?? null,
                      member: null,
                      member_cursor: null,
                      root: null,
                    })
                  }
                >
                  {t("rack.openCabling")}
                  <ArrowRight className="size-3.5" />
                </Button>
              </div>
            )}
            {tab === "composition" && (
              <div className="space-y-4 p-4">
                <Tabs
                  value={section}
                  onValueChange={(v) =>
                    set({ rack_mapping: v, mapping_cursor: null })
                  }
                >
                  <TabsList className="h-auto w-full flex-wrap justify-start">
                    {[
                      ["expected_components", "expected"],
                      ["components", "actual"],
                      ["slots", "slot"],
                      ["realizations", "realization"],
                    ].map(([v, k]) => (
                      <TabsTrigger className="text-xs" key={v} value={v}>
                        {t("rack." + k)}
                      </TabsTrigger>
                    ))}
                  </TabsList>
                </Tabs>
                <QueryState query={mapping} />
                {mapping.data?.mapping && (
                  <>
                    <div className="text-xs text-muted-foreground">
                      {mapping.data.coverage.total} {t("rack.count")}
                    </div>
                    <div className="divide-y">
                      {mapping.data.mapping.expected_components?.map((x) => (
                        <div className="py-3" key={x.expectation_id}>
                          <div className="flex justify-between font-medium">
                            <span>{componentLabel(x.component_type)}</span>
                            <span>× {x.quantity}</span>
                          </div>
                          <p className="mt-1 break-all font-mono text-xs text-muted-foreground">
                            {x.template_path}
                          </p>
                          <p className="mt-1 text-xs text-muted-foreground">
                            {x.realized_count} {t("rack.confirmed")} ·{" "}
                            {x.unlinked_count} {t("rack.unlinked")}
                          </p>
                        </div>
                      ))}
                      {mapping.data.mapping.components?.map((x) => (
                        <div key={x.ci_id} className="py-3">
                          <button
                            className="text-left font-medium text-primary hover:underline"
                            onClick={() =>
                              set({
                                selected: x.ci_id,
                                selected_kind: "component",
                                owner: id ?? null,
                              })
                            }
                          >
                            {x.display_name}
                          </button>
                          <p className="mt-1 text-xs text-muted-foreground">
                            {componentLabel(x.component_type)} ·{" "}
                            {fact(x.fact_state)} ·{" "}
                            {x.slot_name ?? t("rack.unknown")}
                          </p>
                          {p.get("selected") === x.ci_id && (
                            <div className="mt-2 text-xs">
                              <CopyValue value={x.ci_id} />
                              <p className="mt-2">
                                {t("rack.parent")}:{" "}
                                {x.parent_display_name ??
                                  node.asset.display_name}
                              </p>
                              <p>
                                {t("rack.model")}:{" "}
                                {x.model_revision_id ?? t("rack.unknown")}
                              </p>
                            </div>
                          )}
                        </div>
                      ))}
                      {mapping.data.mapping.slots?.map((x) => (
                        <div className="py-3" key={x.ci_id}>
                          <p className="font-medium">{x.slot_name}</p>
                          <p className="text-xs text-muted-foreground">
                            {x.slot_type} ·{" "}
                            {x.supported_component_types.join(" / ")}
                          </p>
                        </div>
                      ))}
                      {mapping.data.mapping.realizations?.map((x) => (
                        <div className="py-3" key={x.realization_id}>
                          <p>{x.component_display_name ?? x.component_id}</p>
                          <p className="text-xs text-muted-foreground">
                            {t("rack.realization")} · {fact(x.fact_state)}
                          </p>
                        </div>
                      ))}
                    </div>
                    {mapping.data.coverage.total === 0 && (
                      <p className="py-6 text-muted-foreground">
                        {section === "components"
                          ? t("rack.noPhysical")
                          : t("rack.noMatch")}
                      </p>
                    )}
                    <Pager
                      more={mapping.data.has_more}
                      cursor={mapping.data.next_cursor}
                      name="mapping_cursor"
                      set={set}
                    />
                  </>
                )}
              </div>
            )}
            {tab === "installation" && (
              <dl className="divide-y p-4">
                {metric(t("rack.rack"), rackNode.asset.display_name)}
                {node.placement || sourceDimensions?.u_start == null
                  ? metric(t("rack.uStart"), node.placement?.u_start, "U")
                  : metric(t("rack.sourceU"), sourceDimensions.u_start, "U")}
                {metric(heightLabel, height, "U")}
                {metric(
                  !node.placement && mountingFace
                    ? w("资料安装面", "Source mounting face")
                    : t("rack.face"),
                  mountingFace
                    ? (
                        {
                          front: t("rack.front"),
                          rear: t("rack.rear"),
                          both: t("rack.dual"),
                        } as Record<string, string>
                      )[mountingFace]
                    : null,
                )}
                {metric(t("rack.width"), spec?.width_mm, "mm")}
                {metric(t("rack.depth"), spec?.depth_mm, "mm")}
                {metric(
                  t("rack.usableDepth"),
                  rackSpec?.infrastructure?.usable_depth_mm,
                  "mm",
                )}
                {metric(
                  t("rack.railMin"),
                  rackSpec?.infrastructure?.rail_depth_min_mm,
                  "mm",
                )}
                {metric(
                  t("rack.railMax"),
                  rackSpec?.infrastructure?.rail_depth_max_mm,
                  "mm",
                )}
                <p className="pt-4 text-xs text-muted-foreground">
                  {t("rack.fitUnknown")}
                </p>
              </dl>
            )}
            {tab === "power" && (
              <div className="space-y-5 p-4">
                <h4 className="font-medium">{node.asset.display_name}</h4>
                <dl className="divide-y">{powerRows(spec)}</dl>
                <h4 className="border-t pt-4 font-medium">
                  {rackNode.asset.display_name}
                </h4>
                <dl className="divide-y">
                  {availablePower &&
                    metric(
                      w("单柜可用功率", "Available rack power"),
                      availablePower.value,
                      availablePower.unit,
                    )}
                  {rackPowerSettings(rackPower, w).flatMap(([label, value]) =>
                    value ? [metric(label, value)] : [],
                  )}
                  {plannedLoad &&
                    metric(
                      plannedLoad.basis === "reference_estimate"
                        ? w("参考功耗估算", "Estimated planning load")
                        : w("规划负载", "Planned load"),
                      plannedLoad.value,
                      plannedLoad.unit,
                    )}
                  {powerRows(rackSpec)}
                  {metric(
                    t("rack.staticLoad"),
                    rackSpec?.infrastructure?.static_load_kg,
                    "kg",
                  )}
                  {metric(
                    t("rack.dynamicLoad"),
                    rackSpec?.infrastructure?.dynamic_load_kg,
                    "kg",
                  )}
                  {metric(
                    t("rack.mountingWidth"),
                    rackSpec?.infrastructure?.mounting_width_inches,
                    "in",
                  )}
                </dl>
                <p className="text-xs text-muted-foreground">
                  {t("rack.powerUnknown")}
                </p>
              </div>
            )}
            {tab === "capacity" && (
              <dl className="divide-y p-4">
                {metric(t("rack.rack"), rackNode.asset.display_name)}
                {metric(
                  t("rack.uHeight"),
                  rackNode.model?.specification.infrastructure?.rack_height_u,
                  "U",
                )}
                {metric(
                  t("rack.uHeight") + " / " + t("rack.assets"),
                  node.placement?.u_height,
                  "U",
                )}
                {metric(t("rack.expectedGPU"), node.expected_gpu_count)}
                {metric(t("rack.ports"), node.port_count)}
                <p className="pt-4 text-xs text-muted-foreground">
                  {t("rack.capacityNote")}
                </p>
              </dl>
            )}
            {tab === "evidence" && (
              <div className="space-y-4 p-4">
                <QueryState query={full} />
                <CopyValue value={node.asset.asset_id} />
                <p className="text-xs text-muted-foreground">
                  {t("rack.revision")}{" "}
                  <CopyValue value={source.source.cmdb_revision_id} />
                </p>
                {(
                  full.data?.nodes[0]?.asset.provenance ?? node.asset.provenance
                ).map((x, i) => (
                  <dl
                    key={x.evidence_ref + i}
                    className="divide-y border-t pt-2"
                  >
                    {metric(t("rack.source"), x.source_system)}
                    {metric(t("rack.revision"), x.source_revision_id)}
                    <div className="py-2">
                      <DateValue value={x.observed_at} />
                    </div>
                    <div className="break-all py-2 font-mono text-xs">
                      <CopyValue value={x.evidence_ref} />
                    </div>
                  </dl>
                ))}
              </div>
            )}
          </>
        )}
      </div>
    </aside>
  );
}
