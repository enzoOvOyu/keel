import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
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
  const [cursors, setCursors] = useState<(string | undefined)[]>([undefined]);
  const cursor = cursors[cursors.length - 1];
  const section = tab === "connections" ? "connections" : "ports";
  const source = useQuery({
    queryKey: [
      ...queryKey,
      "plan-device",
      workspace.cmdb_revision_id,
      workspace.kickoff_release_id,
      device.ci_id,
      section,
      cursor,
    ],
    enabled: tab !== "settings",
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/projects/{projectId}/fabric-input", {
          signal,
          params: {
            path: { projectId: workspace.project_id },
            query: {
              section,
              asset_id: device.ci_id,
              cmdb_revision_id: workspace.cmdb_revision_id,
              kickoff_release_id: workspace.kickoff_release_id,
              ip_plan_revision_id: workspace.ip_plan_revision_id || undefined,
              deployment_id: workspace.deployment_id || undefined,
              cursor,
              limit: 40,
            },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const ports = source.data?.section === "ports" ? source.data.items : [];
  const connections =
    source.data?.section === "connections" ? source.data.items : [];
  const handoffs = siteHandoffs(device);
  return (
    <Tabs
      value={tab}
      onValueChange={(v) => {
        setTab(v);
        setCursors([undefined]);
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
        {source.isPending ? (
          <Skeleton className="h-40" />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{w("端口", "Port")}</TableHead>
                <TableHead>{w("用途", "Purpose")}</TableHead>
                <TableHead>{w("已登记速率", "Registered speed")}</TableHead>
                <TableHead>{w("本次目标", "Proposed target")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {ports.map((port) => {
                const exact = profiles
                  .flatMap((p) => p.target.ports || [])
                  .find(
                    (v) =>
                      v.port_id === port.port_id || v.port_id === port.ci_id,
                  );
                const purpose = plan?.port_intents?.find(
                  (v) =>
                    v.asset_id === device.ci_id &&
                    (v.port_id === port.port_id || v.port_id === port.ci_id),
                )?.purpose;
                return (
                  <TableRow key={port.port_id}>
                    <TableCell>{port.name}</TableCell>
                    <TableCell>
                      {purpose || w("未登记", "Not recorded")}
                    </TableCell>
                    <TableCell>
                      {port.configured_speed_bps
                        ? `${port.configured_speed_bps / 1e9}G`
                        : w("未登记", "Not recorded")}
                    </TableCell>
                    <TableCell>
                      {exact
                        ? [
                            exact.speed,
                            exact.mtu ? `MTU ${exact.mtu}` : "",
                            exact.fec ? `FEC ${exact.fec}` : "",
                            exact.admin_state,
                          ]
                            .filter(Boolean)
                            .join(" · ") ||
                          w(
                            "已指定端口，参数待确认",
                            "Port selected; settings pending",
                          )
                        : w(
                            "未为此端口指定目标",
                            "No target assigned to this port",
                          )}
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
                return (
                  <TableRow key={c.connection_id}>
                    <TableCell>
                      {(a ? c.endpoint_a_name : c.endpoint_b_name) ||
                        w("已登记端接点", "Registered termination")}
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
                    </TableCell>
                    <TableCell>
                      {c.fact_state === "planned"
                        ? w("规划连接", "Planned connection")
                        : c.fact_state}
                      <details className="mt-1 text-xs">
                        <summary className="cursor-pointer text-muted-foreground">
                          {w("连接标识", "Connection ID")}
                        </summary>
                        <code>{c.connection_id}</code>
                      </details>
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
              onClick={() => setCursors((v) => v.slice(0, -1))}
            >
              {w("上一页", "Previous")}
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={!source.data.has_more}
              onClick={() =>
                setCursors((v) => [...v, source.data?.next_cursor || undefined])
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
