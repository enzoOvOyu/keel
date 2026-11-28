import { useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Link } from "@/routing";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice, DateValue } from "../admin/common";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@keel/ui/components/table";
import { fabricDeviceDestination } from "./navigation";
import type { W } from "./planPresentation";

type S = components["schemas"];
type DeviceEvidenceProps = {
  id: string;
  observed?: S["FabricCollectedDevice"];
  queryKey: unknown[];
  w: W;
};

const speed = (bps?: number | null) =>
  bps == null ? "—" : `${bps / 1e9} Gbps`;

function topologyLink(workspace: S["FabricWorkspace"], id: string) {
  const params = new URLSearchParams({
    revision: workspace.cmdb_revision_id,
    selected: id,
    selected_kind: "asset",
    network_asset: id,
    return_to: window.location.pathname + window.location.search,
  });
  if (workspace.deployment_id)
    params.set("deployment_id", workspace.deployment_id);
  return `/topology/fabric?${params}`;
}

export function DeviceInterfaces({
  id,
  observed,
  target,
  queryKey,
  w,
}: DeviceEvidenceProps & { target?: S["FabricConfigTarget"] }) {
  const [state, setState] = useState("");
  const [rate, setRate] = useState("");
  const [purpose, setPurpose] = useState("");
  const [visible, setVisible] = useState(40);
  const observedAt = observed?.field_observed_at?.interfaces;
  const endpoints = useInfiniteQuery({
    queryKey: [...queryKey, "device-observed-interfaces", id, observedAt],
    enabled: !!observed?.interfaces.length,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/assets/{assetId}/interfaces", {
          signal,
          params: {
            path: { assetId: id },
            query: {
              fact_state: "observed",
              valid_at: observedAt,
              limit: 100,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    retry: false,
  });
  const indexed = new Map<string, S["CmdbInterface"][]>();
  for (const endpoint of endpoints.data?.pages.flatMap((page) => page.items) ??
    []) {
    indexed.set(endpoint.name, [
      ...(indexed.get(endpoint.name) ?? []),
      endpoint,
    ]);
  }
  const interfaces = observed?.interfaces ?? [];
  const rates = [
    ...new Set(
      interfaces
        .map((item) => item.oper_speed_bps)
        .filter((value): value is number => typeof value === "number"),
    ),
  ].sort((a, b) => a - b);
  const purposes = [
    ...new Set(
      [...indexed.values()]
        .flat()
        .map((item) => item.network_purpose)
        .filter(Boolean),
    ),
  ];
  const rows = interfaces.filter(
    (item) =>
      (!state || item.oper_state === state) &&
      (!rate || String(item.oper_speed_bps) === rate) &&
      (!purpose ||
        indexed
          .get(item.name)
          ?.some((endpoint) => endpoint.network_purpose === purpose)),
  );
  return (
    <section className="space-y-3 rounded-xl border bg-card p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">
          {w("观测接口", "Observed interfaces")}
        </h3>
        {observed?.field_observed_at?.interfaces && (
          <p className="text-xs text-muted-foreground">
            {w("采集时间", "Observed at")} ·{" "}
            <DateValue value={observed.field_observed_at.interfaces} />
          </p>
        )}
      </div>
      <ErrorNotice
        error={endpoints.error}
        retry={() => void endpoints.refetch()}
      />
      {!!interfaces.length && endpoints.isPending && (
        <Skeleton className="h-16" />
      )}
      {!interfaces.length ? (
        <p className="text-sm text-muted-foreground">
          {w("暂无可用接口观测。", "No interface observations available.")}
        </p>
      ) : (
        <>
          <div className="flex flex-wrap gap-3">
            {[
              {
                label: w("运行状态", "Operational state"),
                value: state,
                set: setState,
                values: [
                  ["up", w("正常", "Up")],
                  ["down", w("断开", "Down")],
                  ["unknown", w("未知", "Unknown")],
                ],
              },
              {
                label: w("运行速率", "Operating speed"),
                value: rate,
                set: setRate,
                values: rates.map((v) => [String(v), speed(v)]),
              },
              {
                label: w("接口用途", "Interface purpose"),
                value: purpose,
                set: setPurpose,
                values: purposes.map((v) => [v, v]),
              },
            ].map((filter) => (
              <label
                className="text-xs text-muted-foreground"
                key={filter.label}
              >
                {filter.label}
                <select
                  className="ml-2 h-9 rounded-md border bg-background px-2 text-sm text-foreground"
                  value={filter.value}
                  onChange={(e) => {
                    filter.set(e.target.value);
                    setVisible(40);
                  }}
                >
                  <option value="">{w("全部", "All")}</option>
                  {filter.values.map(([value, label]) => (
                    <option value={value} key={value}>
                      {label}
                    </option>
                  ))}
                </select>
              </label>
            ))}
          </div>
          <Table>
            <TableHeader>
              <TableRow>
                {[
                  w("接口", "Interface"),
                  w("状态与速率", "State and speed"),
                  w("MAC 与 IP", "MAC and IP"),
                  w("CMDB 与配置证据", "CMDB and configuration"),
                ].map((title) => (
                  <TableHead key={title}>{title}</TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.slice(0, visible).map((item) => {
                const matches = indexed.get(item.name) ?? [];
                const endpoint = matches.length === 1 ? matches[0] : undefined;
                const wanted = target?.configuration.ports?.find(
                  (port) => port.port_id === endpoint?.port_id,
                );
                const actual = target?.observed_configuration?.ports?.find(
                  (port) => port.port_id === endpoint?.port_id,
                );
                const values = (config?: S["FabricPortConfig"]) =>
                  config
                    ? [
                        config.admin_state,
                        config.speed,
                        config.mtu && `MTU ${config.mtu}`,
                        config.switchport?.mode,
                      ]
                        .filter(Boolean)
                        .join(" · ")
                    : "—";
                return (
                  <TableRow key={item.name}>
                    <TableCell>
                      <span className="font-mono">{item.name}</span>
                      <p className="text-xs text-muted-foreground">
                        {endpoint?.network_purpose || item.kind}
                      </p>
                    </TableCell>
                    <TableCell>
                      {item.oper_state} · {speed(item.oper_speed_bps)}
                    </TableCell>
                    <TableCell className="text-xs">
                      <span className="font-mono">
                        {item.mac_address || "—"}
                      </span>
                      <p>{item.ip_addresses?.join(" · ") || "—"}</p>
                    </TableCell>
                    <TableCell>
                      <details>
                        <summary className="cursor-pointer text-xs">
                          {endpoint
                            ? w("查看接口证据", "Inspect interface evidence")
                            : matches.length > 1
                              ? w("关联存在歧义", "Ambiguous matches")
                              : w("接口待关联", "Unresolved interface")}
                        </summary>
                        {endpoint && (
                          <dl className="mt-2 space-y-1 break-all text-xs">
                            <div>
                              Interface CI ·{" "}
                              <code>{endpoint.interface_id}</code>
                            </div>
                            {endpoint.port_id && (
                              <div>
                                Port CI · <code>{endpoint.port_id}</code>
                              </div>
                            )}
                            <div>
                              {w("目标", "Target")} · {values(wanted)}
                            </div>
                            <div>
                              {w("实际回采", "Observed configuration")} ·{" "}
                              {values(actual)}
                              {actual && target?.observed_at && (
                                <>
                                  {" "}
                                  · <DateValue value={target.observed_at} />
                                </>
                              )}
                            </div>
                          </dl>
                        )}
                      </details>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
          {!rows.length && (
            <p className="text-sm text-muted-foreground">
              {w("没有匹配的接口。", "No interfaces match these filters.")}
            </p>
          )}
          <div className="flex flex-wrap gap-2">
            {rows.length > visible && (
              <Button
                size="sm"
                variant="outline"
                onClick={() => setVisible((n) => n + 40)}
              >
                {w("更多接口", "More interfaces")}
              </Button>
            )}
            {endpoints.hasNextPage && (
              <Button
                size="sm"
                variant="outline"
                disabled={endpoints.isFetchingNextPage}
                onClick={() => void endpoints.fetchNextPage()}
              >
                {w("加载更多 CMDB 端点", "Load more CMDB endpoints")}
              </Button>
            )}
          </div>
        </>
      )}
    </section>
  );
}

export function DeviceNeighbors({
  id,
  observed,
  workspace,
  plan,
  queryKey,
  w,
}: DeviceEvidenceProps & {
  workspace: S["FabricWorkspace"];
  plan?: S["FabricPlan"];
}) {
  const planned = useInfiniteQuery({
    queryKey: [
      ...queryKey,
      "device-plan-neighbors",
      id,
      workspace.kickoff_release_id,
      workspace.cmdb_revision_id,
    ],
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/projects/{projectId}/fabric-input", {
          signal,
          params: {
            path: { projectId: workspace.project_id },
            query: {
              asset_id: id,
              section: "connections",
              cmdb_revision_id: workspace.cmdb_revision_id,
              kickoff_release_id: workspace.kickoff_release_id,
              ip_plan_revision_id: workspace.ip_plan_revision_id || undefined,
              deployment_id: workspace.deployment_id || undefined,
              cursor: pageParam,
              limit: 50,
            },
          },
        })
        .then(unwrap),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    retry: false,
  });
  const latestAttempt = useQuery({
    queryKey: [...queryKey, "device-last-discovery", id],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices/{asset_id}/history", {
          signal,
          params: {
            path: { asset_id: id },
            query: { kind: "discovery", limit: 1 },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const timestamp = observed?.field_observed_at?.neighbors;
  const adjacency = useInfiniteQuery({
    queryKey: [...queryKey, "device-adjacency", id, timestamp],
    enabled: !!timestamp && !!observed?.neighbors.length,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/assets/{assetId}/observations", {
          signal,
          params: {
            path: { assetId: id },
            query: {
              field_path: "network.adjacency",
              limit: 100,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    retry: false,
  });
  const connections =
    planned.data?.pages.flatMap((page) =>
      page.section === "connections" ? page.items : [],
    ) ?? [];
  const latest = latestAttempt.data?.items[0];
  const attemptFailed =
    latest &&
    ["failed", "unsupported", "identity_conflict"].includes(latest.status) &&
    (!observed?.neighbor_attempt_at ||
      Date.parse(latest.observed_at ?? latest.created_at) >
        Date.parse(observed.neighbor_attempt_at));
  const coverage = attemptFailed
    ? latest.status
    : observed?.neighbor_collection;
  const sameSample =
    adjacency.data?.pages
      .flatMap((page) => page.items ?? [])
      .filter(
        ({ status, assertion }) =>
          String(status) === "accepted" &&
          Date.parse(assertion.observed_at) === Date.parse(timestamp ?? ""),
      )
      .flatMap(({ assertion }) => {
        const value = assertion.value as {
          local_port_id?: unknown;
          remote_port_id?: unknown;
        } | null;
        return typeof value?.local_port_id === "string" &&
          typeof value.remote_port_id === "string"
          ? [{ local: value.local_port_id, remote: value.remote_port_id }]
          : [];
      }) ?? [];
  const normalized = connections.map((item) => {
    const a = item.owner_asset_a_id === id;
    return {
      id: item.connection_id,
      local: a ? item.endpoint_a_id : item.endpoint_b_id,
      remote: a ? item.endpoint_b_id : item.endpoint_a_id,
      localName: a ? item.endpoint_a_name : item.endpoint_b_name,
      remoteName: a ? item.endpoint_b_name : item.endpoint_a_name,
      peerId: a ? item.owner_asset_b_id : item.owner_asset_a_id,
      peerName: a ? item.asset_b_name : item.asset_a_name,
      plane: item.planning_plane,
      rail: item.planning_rail,
      unit: item.planning_unit,
      speed: item.planning_line_rate_bps,
      assembly: item.planning_optical_assembly,
      affinity: a ? item.planning_endpoint_a_affinity : undefined,
    };
  });
  return (
    <section className="space-y-4 rounded-xl border bg-card p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="font-semibold">
          {w("规划端接与设备邻居", "Planned terminations and device neighbors")}
        </h3>
        <Button asChild variant="outline" size="sm">
          <Link to={topologyLink(workspace, id)}>
            {w("打开固定版本拓扑", "Open pinned topology")}
          </Link>
        </Button>
      </div>
      <div className="space-y-1 text-sm text-muted-foreground">
        <p>
          {w("邻居采集", "Neighbor collection")} ·{" "}
          {coverage === "collected"
            ? w("已采集", "Collected")
            : coverage === "unsupported"
              ? w("采集器不支持", "Collector unsupported")
              : coverage === "failed"
                ? w("采集失败", "Collection failed")
                : coverage === "identity_conflict"
                  ? w("设备身份待核验", "Device identity needs verification")
                  : w("无采集记录", "No recorded collection")}
        </p>
        {timestamp && (
          <p>
            {w("保留观测时间", "Retained observation")} ·{" "}
            <DateValue value={timestamp} />
          </p>
        )}
        {(latestAttempt.isPending || planned.isPending) && (
          <Skeleton className="mt-2 h-12" />
        )}
        <ErrorNotice
          error={planned.error || latestAttempt.error || adjacency.error}
          retry={() => {
            void planned.refetch();
            void latestAttempt.refetch();
            if (timestamp && observed?.neighbors.length)
              void adjacency.refetch();
          }}
        />
      </div>
      {observed?.neighbors.length ? (
        <Table>
          <TableHeader>
            <TableRow>
              {[
                w("本地端口", "Local port"),
                w("实际邻居", "Observed neighbor"),
                w("规划核对", "Planning check"),
              ].map((title) => (
                <TableHead key={title}>{title}</TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {observed.neighbors.map((neighbor, index) => {
              const candidates = normalized.filter(
                (item) => item.localName === neighbor.local_interface,
              );
              const verified = candidates.filter(
                (item) =>
                  item.remoteName === neighbor.remote_port_name &&
                  sameSample.some(
                    (link) =>
                      link.local === item.local && link.remote === item.remote,
                  ),
              );
              const sameLabels = observed.neighbors.filter(
                (item) =>
                  item.local_interface === neighbor.local_interface &&
                  item.remote_port_name === neighbor.remote_port_name,
              );
              const match =
                verified.length === 1 && sameLabels.length === 1
                  ? verified[0]
                  : undefined;
              const peer = match?.peerId
                ? plan?.devices.some((item) => item.asset_id === match.peerId)
                : false;
              const status = match
                ? w("已核对规划端接", "Matches planned termination")
                : sameLabels.length > 1 ||
                    verified.length > 1 ||
                    candidates.length > 1
                  ? w("存在多个候选", "Multiple candidates")
                  : candidates.length === 1 &&
                      candidates[0].remoteName !== neighbor.remote_port_name
                    ? w("端口标签不匹配", "Port labels differ")
                    : w("对端身份待核验", "Neighbor identity unverified");
              return (
                <TableRow
                  key={`${neighbor.local_interface}:${neighbor.remote_chassis_id}:${neighbor.remote_port_name}:${index}`}
                >
                  <TableCell className="font-mono">
                    {neighbor.local_interface}
                  </TableCell>
                  <TableCell>
                    <p>
                      {neighbor.remote_system_name ||
                        neighbor.remote_chassis_id}{" "}
                      · {neighbor.remote_port_name}
                    </p>
                    <p className="text-xs text-muted-foreground">
                      {neighbor.protocol} · {neighbor.remote_chassis_id}
                    </p>
                  </TableCell>
                  <TableCell>
                    {status}
                    {match?.peerId && (
                      <p>
                        <Link
                          className="text-primary hover:underline"
                          to={
                            peer
                              ? fabricDeviceDestination(
                                  match.peerId,
                                  new URLSearchParams(),
                                  window.location.pathname +
                                    window.location.search,
                                )
                              : `/cmdb/assets/${match.peerId}`
                          }
                        >
                          {match.peerName || match.peerId}
                        </Link>
                      </p>
                    )}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      ) : (
        coverage === "collected" && (
          <p className="text-sm text-muted-foreground">
            {w(
              "最近成功的采集未发现邻居。",
              "The last successful collection reported no neighbors.",
            )}
          </p>
        )
      )}
      <details className="border-t pt-3 text-sm">
        <summary className="cursor-pointer font-medium">
          {w("固定规划端接", "Pinned planned terminations")}
        </summary>
        <ul className="mt-2 divide-y text-muted-foreground">
          {normalized.map((item) => (
            <li className="py-2" key={item.id}>
              {item.localName || item.local} → {item.peerName || item.peerId} ·{" "}
              {item.remoteName || item.remote}
              <div className="flex flex-wrap gap-x-3 text-xs">
                {item.plane && (
                  <span>
                    {w("平面", "Plane")} {item.plane}
                  </span>
                )}
                {item.rail && <span>Rail {item.rail}</span>}
                {item.unit && <span>{item.unit}</span>}
                {!!item.speed && <span>{item.speed / 1e9} Gbps</span>}
                {item.assembly && (
                  <span>
                    {item.assembly.assembly_key} ·{" "}
                    {item.assembly.standard_length_mm / 1000} m
                  </span>
                )}
                {item.affinity && (
                  <span>
                    GPU {item.affinity.gpu_slot} ↔ {item.affinity.nic_label}
                  </span>
                )}
              </div>
            </li>
          ))}
        </ul>
        {!normalized.length && planned.isSuccess && (
          <p className="mt-2 text-muted-foreground">
            {w(
              "此固定版本没有登记端接。",
              "No terminations are registered in this revision.",
            )}
          </p>
        )}
      </details>
      <div className="flex flex-wrap gap-2">
        {planned.hasNextPage && (
          <Button
            size="sm"
            variant="outline"
            disabled={planned.isFetchingNextPage}
            onClick={() => void planned.fetchNextPage()}
          >
            {w("更多规划端接", "More planned terminations")}
          </Button>
        )}
        {adjacency.hasNextPage && (
          <Button
            size="sm"
            variant="outline"
            disabled={adjacency.isFetchingNextPage}
            onClick={() => void adjacency.fetchNextPage()}
          >
            {w("更多邻接证据", "More adjacency evidence")}
          </Button>
        )}
      </div>
    </section>
  );
}
