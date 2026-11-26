import { useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import {
  type W,
  configurationFields,
  planDomainNames,
} from "./planPresentation";
type S = components["schemas"];
type SiteHandoff = {
  port: string;
  label: string;
  network: string;
  minimum_gbps?: number;
};

function siteHandoffs(device: S["CmdbAsset"]): SiteHandoff[] {
  const value = device.source_details?.engineering?.["network.site_handoffs"];
  if (!value) return [];
  try {
    return JSON.parse(value) as SiteHandoff[];
  } catch {
    return [];
  }
}

function purposeName(purpose: string, w: W) {
  switch (purpose) {
    case "roce":
    case "rocev2":
      return "RoCE";
    case "compute":
    case "gpu_compute":
      return w("计算网", "Compute");
    case "management":
      return w("管理", "Management");
    case "host_management":
    case "inband":
      return w("带内管理", "In-band management");
    case "storage":
      return w("存储", "Storage");
    case "storage_inband":
      return w("存储与带内共网", "Shared storage and in-band");
    case "oob":
    case "bmc":
    case "out_of_band_management":
      return w("带外管理", "Out-of-band management");
    default:
      return purpose;
  }
}

function factLabel(fact: S["CmdbFactState"], w: W) {
  switch (fact) {
    case "planned":
      return w("规划", "Planned");
    case "observed":
      return w("观测", "Observed");
    case "verified":
      return w("核验", "Verified");
    case "expected":
      return w("型号预期", "Model expectation");
  }
}

const rate = (bps: number) => `${bps / 1e9} Gb/s`;

export function PlanDeviceDetails({
  device,
  workspace,
  profiles,
  plan,
  queryKey,
  w,
  showSettings = true,
}: {
  device: S["CmdbAsset"];
  workspace: S["FabricWorkspace"];
  profiles: S["FabricConfigProfile"][];
  plan?: S["FabricPlan"] | S["FabricPlanWrite"];
  queryKey: unknown[];
  w: W;
  showSettings?: boolean;
}) {
  const [tab, setTab] = useState(showSettings ? "settings" : "ports");
  const inputScope = {
    asset_id: device.ci_id,
    cmdb_revision_id: workspace.cmdb_revision_id,
    kickoff_release_id: workspace.kickoff_release_id,
    ip_plan_revision_id: workspace.ip_plan_revision_id ?? undefined,
    deployment_id: workspace.deployment_id ?? undefined,
  };
  const inputKey = [
    ...queryKey,
    "plan-device",
    workspace.project_id,
    inputScope,
  ];
  const collection = JSON.stringify([...inputKey, tab]);
  const [pagination, setPagination] = useState<{
    collection: string;
    cursors: (string | undefined)[];
  }>({ collection, cursors: [undefined] });
  const cursors =
    pagination.collection === collection ? pagination.cursors : [undefined];
  const cursor = cursors[cursors.length - 1];
  const section = tab === "connections" ? "connections" : "ports";
  const source = useQuery({
    queryKey: [...inputKey, section, cursor],
    enabled: tab !== "settings",
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/projects/{projectId}/fabric-input", {
          signal,
          params: {
            path: { projectId: workspace.project_id },
            query: {
              ...inputScope,
              section,
              cursor,
              limit: 40,
            },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const interfaces = useInfiniteQuery({
    queryKey: [...inputKey, "interfaces"],
    enabled: tab === "ports",
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) => {
      const page = unwrap(
        await api.GET("/cmdb/projects/{projectId}/fabric-input", {
          signal,
          params: {
            path: { projectId: workspace.project_id },
            query: {
              ...inputScope,
              section: "interfaces",
              cursor: pageParam,
              limit: 100,
            },
          },
        }),
      );
      if (page.section !== "interfaces")
        throw new Error("Unexpected interface response");
      return page;
    },
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    staleTime: 60_000,
    retry: false,
  });
  const purposesByPort = new Map<string, string[]>();
  for (const page of interfaces.data?.pages ?? []) {
    for (const entry of page.items) {
      const networkPurpose =
        entry.interface_kind === "bmc" ? "bmc" : entry.network_purpose;
      if (!entry.port_id || !networkPurpose || networkPurpose === "unknown")
        continue;
      const purpose = `${factLabel(entry.fact_state, w)} · ${purposeName(networkPurpose, w)}`;
      const entries = purposesByPort.get(entry.port_id) ?? [];
      if (!entries.includes(purpose)) entries.push(purpose);
      purposesByPort.set(entry.port_id, entries);
    }
  }
  const ports = source.data?.section === "ports" ? source.data.items : [];
  const connections =
    source.data?.section === "connections" ? source.data.items : [];
  const profilePorts = profiles.flatMap(
    (profile) => profile.target.ports ?? [],
  );
  const portIntents =
    plan?.port_intents?.filter((intent) => intent.asset_id === device.ci_id) ??
    [];
  const unknownPurpose = interfaces.isPending
    ? w("读取中", "Loading")
    : interfaces.isSuccess && !interfaces.hasNextPage
      ? w("未登记", "Not recorded")
      : "—";
  const implementations =
    plan && "scope_plans" in plan && plan.scope_plans?.length
      ? plan.scope_plans.map((scope) => scope.implementation)
      : plan?.implementation
        ? [plan.implementation]
        : [];
  const confirmedPorts = new Set(
    implementations
      .filter(
        (implementation) =>
          implementation.cmdb_revision_id === workspace.cmdb_revision_id,
      )
      .flatMap(
        (implementation) =>
          implementation.scoped_port_ids?.[device.ci_id] ?? [],
      ),
  );
  const handoffs = siteHandoffs(device);
  return (
    <Tabs
      value={tab}
      onValueChange={(v) => {
        setTab(v);
        setPagination({ collection: "", cursors: [undefined] });
      }}
    >
      <TabsList>
        {showSettings && (
          <TabsTrigger value="settings">
            {w("目标设置", "Target settings")}
          </TabsTrigger>
        )}
        <TabsTrigger value="ports">
          {w("登记端口", "Registered ports")}
        </TabsTrigger>
        <TabsTrigger value="connections">
          {w("登记连接", "Registered connections")}
        </TabsTrigger>
      </TabsList>
      {handoffs.length > 0 && (
        <div className="my-3 divide-y rounded-md border">
          {handoffs.map((handoff) => (
            <div
              key={handoff.port}
              className="flex flex-wrap items-baseline gap-x-3 gap-y-1 px-3 py-2 text-sm"
            >
              <span className="font-mono font-medium">{handoff.port}</span>
              <span>{handoff.label}</span>
              {handoff.minimum_gbps != null && (
                <span>{handoff.minimum_gbps} Gb/s</span>
              )}
              <span className="text-muted-foreground">
                {w("已预留 · 对端待确认", "Reserved · peer pending")}
              </span>
            </div>
          ))}
        </div>
      )}
      <TabsContent value="settings" className="space-y-4">
        {profiles.length ? (
          profiles.map((p) => (
            <section
              key={`${p.profile_id}:${p.revision}`}
              className="rounded-lg border p-4"
            >
              <h3 className="text-sm font-semibold">
                {w(...planDomainNames[p.domain])}
              </h3>
              <dl className="mt-3 space-y-3">
                {configurationFields(p, w).map((f, i) => (
                  <div
                    key={i}
                    className="grid grid-cols-[minmax(100px,1fr)_2fr] gap-4 text-sm"
                  >
                    <dt className="text-muted-foreground">{f.label}</dt>
                    <dd className="break-words font-medium">{f.value}</dd>
                  </div>
                ))}
              </dl>
            </section>
          ))
        ) : (
          <p className="p-4 text-sm text-muted-foreground">
            {w("尚未选择实施目标", "No implementation target selected")}
          </p>
        )}
        <p className="text-xs text-muted-foreground">
          {w(
            "以上为规划目标；当前配置与目标差异将在配置核查中读取实际设备数据后确认。",
            "These are planned targets. Configuration review compares them against actual device data.",
          )}
        </p>
      </TabsContent>
      <TabsContent value="ports">
        <ErrorNotice error={source.error} />
        <ErrorNotice error={interfaces.error} />
        {source.isPending ? (
          <Skeleton className="h-40" />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{w("端口", "Port")}</TableHead>
                <TableHead>{w("用途", "Purpose")}</TableHead>
                <TableHead>{w("端口速率", "Port speed")}</TableHead>
                <TableHead>{w("本次目标", "Proposed target")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {ports.map((port) => {
                const exact = profilePorts.find(
                  (v) => v.port_id === port.port_id,
                );
                const intent = portIntents.find(
                  (v) => v.port_id === port.port_id,
                )?.purpose;
                const purposes = purposesByPort.get(port.port_id) ?? [];
                const speedFacts = [
                  [
                    w("配置", "Configured"),
                    port.configured_speed_bps == null
                      ? ""
                      : rate(port.configured_speed_bps),
                  ],
                  [
                    w("运行", "Operational"),
                    port.oper_speed_bps == null
                      ? ""
                      : rate(port.oper_speed_bps),
                  ],
                  [
                    w("能力", "Capability"),
                    port.supported_speed_bps.map(rate).join(" / "),
                  ],
                ].filter(([, value]) => value);
                return (
                  <TableRow key={`${port.port_id}:${port.fact_state}`}>
                    <TableCell>
                      {port.name}
                      <p className="text-xs text-muted-foreground">
                        {factLabel(port.fact_state, w)}
                      </p>
                    </TableCell>
                    <TableCell>
                      {purposes.map((purpose) => (
                        <div key={purpose}>{purpose}</div>
                      ))}
                      {intent && (
                        <div className="text-muted-foreground">
                          {w("编制", "Fabric intent")} ·{" "}
                          {purposeName(intent, w)}
                        </div>
                      )}
                      {!purposes.length && !intent && unknownPurpose}
                    </TableCell>
                    <TableCell>
                      {speedFacts.length
                        ? speedFacts.map(([label, value]) => (
                            <div key={label}>
                              {label} · {value}
                            </div>
                          ))
                        : w("未登记", "Not recorded")}
                    </TableCell>
                    <TableCell>
                      {confirmedPorts.has(port.port_id) && (
                        <p>
                          {w("已纳入确认范围", "Included in confirmed scope")}
                        </p>
                      )}
                      {exact && (
                        <p className="text-xs text-muted-foreground">
                          {w("模板参数", "Profile settings")} ·{" "}
                          {[
                            exact.speed,
                            exact.mtu ? `MTU ${exact.mtu}` : "",
                            exact.fec ? `FEC ${exact.fec}` : "",
                            exact.admin_state,
                          ]
                            .filter(Boolean)
                            .join(" · ") || w("已指定端口", "Port selected")}
                        </p>
                      )}
                      {!exact && !confirmedPorts.has(port.port_id) ? "—" : null}
                    </TableCell>
                  </TableRow>
                );
              })}
              {!ports.length && !source.error && (
                <TableRow>
                  <TableCell
                    colSpan={4}
                    className="py-8 text-center text-muted-foreground"
                  >
                    {w(
                      "该固定规划版本尚未登记端口",
                      "No ports registered in this fixed planning revision",
                    )}
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        )}
        {interfaces.hasNextPage && (
          <Button
            variant="ghost"
            size="sm"
            disabled={interfaces.isFetchingNextPage}
            onClick={() => void interfaces.fetchNextPage()}
          >
            {w("加载更多接口用途", "Load more interface purposes")}
          </Button>
        )}
      </TabsContent>
      <TabsContent value="connections">
        <ErrorNotice error={source.error} />
        {source.isPending ? (
          <Skeleton className="h-40" />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{w("本端", "Local endpoint")}</TableHead>
                <TableHead>{w("对端", "Remote endpoint")}</TableHead>
                <TableHead>{w("关系", "Connection")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {connections.map((c) => {
                const a = c.owner_asset_a_id === device.ci_id;
                const uses = a ? c.endpoint_a_purposes : c.endpoint_b_purposes;
                const peerUses = a
                  ? c.endpoint_b_purposes
                  : c.endpoint_a_purposes;
                const wiring = [
                  c.planning_network_group,
                  c.planning_plane &&
                    `${w("平面", "Plane")} ${c.planning_plane}`,
                  c.planning_rail && `Rail ${c.planning_rail}`,
                ]
                  .filter(Boolean)
                  .join(" · ");
                return (
                  <TableRow key={`${c.connection_id}:${c.fact_state}`}>
                    <TableCell>
                      {(a ? c.endpoint_a_name : c.endpoint_b_name) ||
                        w("已登记端接点", "Registered termination")}
                      {uses?.length ? (
                        <p className="text-xs text-muted-foreground">
                          {uses
                            .map((value) => purposeName(value, w))
                            .join(" / ")}
                        </p>
                      ) : null}
                    </TableCell>
                    <TableCell>
                      <p>
                        {(a ? c.asset_b_name : c.asset_a_name) ||
                          w("对端设备已登记", "Remote device registered")}
                      </p>
                      <p className="text-xs text-muted-foreground">
                        {(a ? c.endpoint_b_name : c.endpoint_a_name) ||
                          w("端口名称未提供", "Port name unavailable")}
                      </p>
                      {peerUses?.length ? (
                        <p className="text-xs text-muted-foreground">
                          {peerUses
                            .map((value) => purposeName(value, w))
                            .join(" / ")}
                        </p>
                      ) : null}
                    </TableCell>
                    <TableCell>
                      {factLabel(c.fact_state, w)}
                      {wiring && <p className="text-xs">{wiring}</p>}
                      {c.planning_bond_id && (
                        <p className="text-xs text-muted-foreground">
                          {c.planning_bond_owner_id === device.ci_id
                            ? w("本端计划 Bond", "Local planned bond")
                            : c.planning_bond_owner_id ===
                                (a ? c.owner_asset_b_id : c.owner_asset_a_id)
                              ? w("对端计划 Bond", "Peer planned bond")
                              : w("计划 Bond", "Planned bond")}
                          {c.planning_bond_member_count != null &&
                            w(
                              ` · 要求 ${c.planning_bond_member_count} 成员`,
                              ` · ${c.planning_bond_member_count} requested members`,
                            )}
                        </p>
                      )}
                      <code className="mt-1 block break-all text-xs text-muted-foreground">
                        {c.connection_id}
                      </code>
                    </TableCell>
                  </TableRow>
                );
              })}
              {!connections.length && !source.error && (
                <TableRow>
                  <TableCell
                    colSpan={3}
                    className="py-8 text-center text-muted-foreground"
                  >
                    {w(
                      "该固定规划版本尚未登记连接",
                      "No connections registered in this fixed planning revision",
                    )}
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        )}
      </TabsContent>
      {tab !== "settings" && source.data && (
        <div className="mt-4 flex items-center justify-between gap-3 text-sm">
          <span className="text-muted-foreground">
            {w("共", "Total")} {source.data.total}{" "}
            {w("条登记记录", "registered records")}
          </span>
          <div className="flex gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={cursors.length === 1}
              onClick={() =>
                setPagination({ collection, cursors: cursors.slice(0, -1) })
              }
            >
              {w("上一页", "Previous")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={!source.data.has_more}
              onClick={() =>
                setPagination({
                  collection,
                  cursors: [...cursors, source.data?.next_cursor ?? undefined],
                })
              }
            >
              {w("下一页", "Next")}
            </Button>
          </div>
        </div>
      )}
    </Tabs>
  );
}
