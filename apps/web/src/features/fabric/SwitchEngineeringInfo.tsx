import { useState, type ReactNode } from "react";
import { useInfiniteQuery, useQueries, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, APIError } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { roleName } from "./planPresentation";
import {
  isManagementInterface,
  isLoopbackInterface,
  targetNos,
  collectedDevice,
} from "./switchPresentation";
type S = components["schemas"];
export function SwitchEngineeringInfo({
  device,
  preparation,
  plan,
  activities,
  queryKey,
}: {
  device: S["CmdbAsset"];
  preparation?: S["FabricDevicePreparation"];
  plan?: S["FabricPlan"];
  activities: S["FabricDeviceActivity"][];
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w = (z: string, e: string) => (i18n.language.startsWith("en") ? e : z);
  const id = device.ci_id;
  const [addressInterface, setAddressInterface] = useState<string | null>(null);
  const interfaces = useInfiniteQuery({
    queryKey: [...queryKey, "switch-interfaces", id],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/assets/{assetId}/interfaces", {
          signal,
          params: {
            path: { assetId: id },
            query: { limit: 50, cursor: pageParam },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const identities = useInfiniteQuery({
    queryKey: [...queryKey, "switch-identities", id],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/ci/{ciId}/external-refs", {
          signal,
          params: {
            path: { ciId: id },
            query: { limit: 50, cursor: pageParam },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const ports = interfaces.data?.pages.flatMap((p) => p.items) || [];
  const management = ports.filter(isManagementInterface);
  const loopbacks = ports.filter(isLoopbackInterface);
  const refs = identities.data?.pages.flatMap((p) => p.items) || [];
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
  const target = targetNos(profiles.flatMap((p) => (p.data ? [p.data] : [])));
  const executionId = activities.find((a) => a.execution_id)?.execution_id;
  const execution = useQuery({
    queryKey: [...queryKey, "device-latest-execution", executionId],
    enabled: !!executionId,
    queryFn: ({ signal }) =>
      api
        .GET("/auto-jobs/executions/{execution_id}", {
          signal,
          params: { path: { execution_id: executionId! } },
        })
        .then(unwrap),
    retry: false,
  });
  const observed = collectedDevice(execution.data?.outputs, id);
  const unknown = w("未登记", "Not recorded");
  const values = (
    items: S["CmdbInterface"][],
    kind: "ip" | "mac",
  ): ReactNode => {
    if (kind === "mac")
      return (
        items
          .flatMap((p) =>
            p.mac_address ? [`${p.name} · ${p.mac_address}`] : [],
          )
          .join("\n") || unknown
      );
    return items.length ? (
      <div className="space-y-2">
        {items.map((p) => (
          <div key={p.interface_id}>
            <span className="text-xs text-muted-foreground">{p.name}</span>
            <InterfaceAddresses
              interfaceId={p.interface_id}
              queryKey={queryKey}
            />
          </div>
        ))}
      </div>
    ) : interfaces.isPending ? (
      w("读取中…", "Loading…")
    ) : interfaces.hasNextPage ? (
      w("继续加载接口查看", "Load more interfaces")
    ) : (
      unknown
    );
  };
  const identityMac = [
    ...new Set(
      refs
        .filter(
          (r) =>
            r.ci_id === id &&
            r.identifier_type === "mac_address" &&
            !r.scope_ci_id &&
            !r.valid_to,
        )
        .map((r) => r.identifier_value),
    ),
  ].join("\n");
  const fields: [string, ReactNode][] = [
    [w("型号", "Model"), device.model_name || unknown],
    [
      "SN",
      device.primary_serial ||
        refs
          .filter((r) => r.identifier_type === "serial_number" && !r.valid_to)
          .map((r) => r.identifier_value)
          .join(" / ") ||
        unknown,
    ],
    [
      w("角色 / 网络平面", "Role / network plane"),
      [roleName(roles, w), planes].filter(Boolean).join(" · "),
    ],
    [
      w("机柜 / U位", "Rack / U"),
      device.locations
        ?.map((p) => `${p.rack_name} · U${p.u_start}`)
        .join(" / ") || unknown,
    ],
    [
      w("管理地址", "Management address"),
      preparation?.management_host || unknown,
    ],
    [w("设备 MAC", "Device MAC"), identityMac || unknown],
    [w("管理 IP", "Management IP"), values(management, "ip")],
    [w("管理 MAC", "Management MAC"), values(management, "mac")],
    [w("回环地址", "Loopback address"), values(loopbacks, "ip")],
    [
      w("当前 NOS", "Current NOS"),
      [observed?.nos_name, observed?.nos_version].filter(Boolean).join(" ") ||
        w("尚无成功回采结果", "No successful readback"),
    ],
    [
      w("实施目标 NOS", "Implementation NOS"),
      target.name ||
        w("尚未选择实施方案", "No implementation strategy selected"),
    ],
    [
      w("安装镜像 / 版本", "Installation image / version"),
      w("尚未指定", "Not specified"),
    ],
    [
      w("配置兼容版本", "Configuration compatibility"),
      target.versions.join(" / ") || unknown,
    ],
  ];
  return (
    <div className="space-y-5">
      <ErrorNotice
        error={
          interfaces.error ||
          identities.error ||
          profiles.find((p) => p.error)?.error ||
          execution.error
        }
      />
      <dl className="grid grid-cols-2 gap-x-6 gap-y-4 rounded-lg border bg-card p-4 xl:grid-cols-3">
        {fields.map(([label, value]) => (
          <div key={label} className="min-w-0">
            <dt className="text-xs text-muted-foreground">{label}</dt>
            <dd className="mt-1 whitespace-pre-line break-words font-mono text-sm leading-6">
              {value}
            </dd>
          </div>
        ))}
      </dl>
      <section className="overflow-hidden rounded-lg border bg-card">
        <div className="flex items-center justify-between border-b px-4 py-3">
          <h3 className="text-sm font-semibold">
            {w("接口与 IP 地址", "Interfaces & IP addresses")}
          </h3>
          <span className="text-xs text-muted-foreground">
            {ports.length}
            {interfaces.hasNextPage ? "+" : ""}
            {w(" 个接口", " interfaces")}
          </span>
        </div>
        {interfaces.isPending ? (
          <Skeleton className="m-4 h-32" />
        ) : (
          <div className="max-h-80 overflow-auto">
            <table className="w-full text-left text-xs">
              <thead className="sticky top-0 bg-muted">
                <tr>
                  {[
                    w("接口", "Interface"),
                    w("类型", "Type"),
                    "MAC",
                    w("IP / 前缀", "IP / prefix"),
                  ].map((h) => (
                    <th className="px-4 py-2 font-medium" key={h}>
                      {h}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {ports.map((p) => {
                  return (
                    <tr
                      key={p.interface_id}
                      className="border-t hover:bg-muted/30"
                    >
                      <td className="px-4 py-2.5 font-mono">
                        {p.name}
                        <Badge variant="outline" className="ml-2 text-[10px]">
                          {p.fact_state === "planned"
                            ? w("规划", "Planned")
                            : p.fact_state === "expected"
                              ? w("预期", "Expected")
                              : w("实际", "Actual")}
                        </Badge>
                      </td>
                      <td className="px-4 py-2.5">
                        {isLoopbackInterface(p)
                          ? "Loopback"
                          : isManagementInterface(p)
                            ? w("管理", "Management")
                            : p.interface_kind}
                      </td>
                      <td className="px-4 py-2.5 font-mono">
                        {p.mac_address || "—"}
                      </td>
                      <td className="px-4 py-2.5">
                        {isManagementInterface(p) ||
                        isLoopbackInterface(p) ||
                        addressInterface === p.interface_id ? (
                          <InterfaceAddresses
                            interfaceId={p.interface_id}
                            queryKey={queryKey}
                          />
                        ) : (
                          <Button
                            variant="ghost"
                            size="sm"
                            className="h-6 px-1 text-xs"
                            onClick={() => setAddressInterface(p.interface_id)}
                          >
                            {w("查看地址", "Show addresses")}
                          </Button>
                        )}
                      </td>
                    </tr>
                  );
                })}
                {!ports.length && (
                  <tr>
                    <td colSpan={4} className="p-4 text-muted-foreground">
                      {w("尚未登记接口", "No interfaces recorded")}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        )}
        {(interfaces.hasNextPage || identities.hasNextPage) && (
          <div className="flex gap-2 border-t p-3">
            {interfaces.hasNextPage && (
              <Button
                size="sm"
                variant="outline"
                disabled={interfaces.isFetchingNextPage}
                onClick={() => interfaces.fetchNextPage()}
              >
                {w("加载更多接口", "Load more interfaces")}
              </Button>
            )}
            {identities.hasNextPage && (
              <Button
                size="sm"
                variant="outline"
                disabled={identities.isFetchingNextPage}
                onClick={() => identities.fetchNextPage()}
              >
                {w("加载更多身份信息", "Load more identities")}
              </Button>
            )}
          </div>
        )}
      </section>
    </div>
  );
}

function InterfaceAddresses({
  interfaceId,
  queryKey,
}: {
  interfaceId: string;
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w = (z: string, e: string) => (i18n.language.startsWith("en") ? e : z);
  const query = useInfiniteQuery({
    queryKey: [...queryKey, "switch-interface-addresses", interfaceId],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/ipam/interfaces/{interfaceId}/assignments", {
          signal,
          params: {
            path: { interfaceId },
            query: { limit: 50, cursor: pageParam },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    staleTime: 30000,
    retry: false,
  });
  const items =
    query.data?.pages
      .flatMap((p) => p.items)
      .filter((a) => a.assignment_state !== "released") || [];
  if (query.error instanceof APIError && query.error.status === 404)
    return (
      <span className="text-xs text-muted-foreground">
        {w("地址查询尚未接通", "Address query not connected")}
      </span>
    );
  return (
    <div className="space-y-1">
      <ErrorNotice error={query.error} />
      {query.isPending
        ? w("读取中…", "Loading…")
        : items.map((a) => (
            <div className="break-all font-mono text-xs" key={a.assignment_id}>
              {a.ip_address}/{a.prefix_length}
              {a.fact_state === "planned" && w("（规划）", " (planned)")}
            </div>
          ))}
      {!query.isPending && !query.error && !items.length && "—"}
      {query.hasNextPage && (
        <Button
          size="sm"
          variant="ghost"
          disabled={query.isFetchingNextPage}
          onClick={() => query.fetchNextPage()}
        >
          {w("更多地址", "More addresses")}
        </Button>
      )}
    </div>
  );
}
