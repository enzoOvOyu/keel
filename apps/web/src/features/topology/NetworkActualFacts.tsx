import { useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import { ErrorNotice } from "../admin/common";
import { useEngineeringCopy, type QuerySource } from "./CablingTraceShared";
type S = components["schemas"];
const sections = [
  "network_baselines",
  "network_addressing",
  "network_port_configurations",
  "network_routing",
  "network_roce",
  "network_software",
  "network_adjacencies",
] as const;
export function NetworkActualFacts({ source }: { source: QuerySource }) {
  const c = useEngineeringCopy();
  const [open, setOpen] = useState(false);
  const [section, setSection] =
    useState<(typeof sections)[number]>("network_baselines");
  const facts = useInfiniteQuery({
    queryKey: [...source.key, "actual-network-facts", section],
    initialPageParam: undefined as string | undefined,
    enabled:
      open &&
      source.enabled &&
      source.source.stage === "network_implementation",
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          signal,
          params: {
            path: { revisionId: source.source.cmdb_revision_id ?? "" },
            query: { section, limit: 25, cursor: pageParam },
          },
        }),
      ) as S["CmdbRevisionNetworkFactsPage"],
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  if (source.source.stage !== "network_implementation") return null;
  const label = (v: string) =>
    ({
      network_baselines: c("基础配置", "Baseline"),
      network_addressing: c("接口地址", "Interface addresses"),
      network_port_configurations: c("实际端口配置", "Actual ports"),
      network_routing: c("路由与 BFD", "Routing & BFD"),
      network_roce: "RoCE / PFC / ECN",
      network_software: "NOS",
      network_adjacencies: "LLDP / IB",
    })[v];
  function summary(v: S["CmdbPinnedNetworkRecord"]) {
    const x = v.configuration;
    if (x?.addressing)
      return x.addressing
        .map((address) =>
          [
            address.interface_name,
            address.addresses.join(", "),
            address.vrf && `VRF ${address.vrf}`,
            address.gateway && `${c("网关", "Gateway")} ${address.gateway}`,
          ]
            .filter(Boolean)
            .join(" · "),
        )
        .join("; ");
    if (x?.baseline)
      return [x.baseline.hostname, x.baseline.timezone]
        .filter(Boolean)
        .join(" · ");
    if (x?.ports)
      return x.ports
        .map((p) =>
          [
            p.admin_state,
            p.mtu != null ? `MTU ${p.mtu}` : null,
            p.speed,
            p.fec,
            p.description,
          ]
            .filter(Boolean)
            .join(" · "),
        )
        .join("; ");
    if (x?.routing)
      return `VRF ${x.routing.vrf} · AS ${x.routing.local_asn} · ${x.routing.peers.length} ${c("邻居", "peers")}`;
    if (x?.roce)
      return `${x.roce.mode ?? "—"} · PFC ${x.roce.pfc_priorities?.join(",") ?? "—"} · ECN ${x.roce.ecn_enabled === true ? c("启用", "enabled") : x.roce.ecn_enabled === false ? c("禁用", "disabled") : "—"}`;
    if (v.version) return `${v.software_family} ${v.version}`;
    return [v.protocol, v.local_port_id, v.remote_port_id]
      .filter(Boolean)
      .join(" · ");
  }
  return (
    <section className="space-y-3 border-t bg-surface p-4">
      <Button
        variant="ghost"
        size="sm"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {c("实际配置与观测", "Actual configuration & observations")}
      </Button>
      {open && (
        <>
          <h2 className="text-sm font-semibold">
            {c("已固定的实际网络事实", "Pinned actual network facts")}
          </h2>
          <Tabs
            value={section}
            onValueChange={(v) => setSection(v as typeof section)}
          >
            <TabsList>
              {sections.map((v) => (
                <TabsTrigger key={v} value={v}>
                  {label(v)}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
          <ErrorNotice error={facts.error} />
          {facts.isLoading ? (
            <p className="text-sm text-muted-foreground">
              {c("加载中…", "Loading…")}
            </p>
          ) : (
            <div className="divide-y">
              {facts.data?.pages
                .flatMap((p) => p.items)
                .map((v) => (
                  <div
                    key={v.period_id}
                    className="grid grid-cols-[minmax(10rem,1fr)_minmax(0,3fr)_auto] gap-4 py-2 text-sm"
                  >
                    <span className="truncate font-medium">
                      {v.display_name}
                    </span>
                    <span className="break-words">{summary(v)}</span>
                    <span className="text-xs text-muted-foreground">
                      {new Date(v.valid_from).toLocaleString()}
                    </span>
                  </div>
                ))}
              {!facts.data?.pages.some((p) => p.items.length) && (
                <p className="py-3 text-sm text-muted-foreground">
                  {c(
                    "此快照没有该类实际记录；规划信息仍可在 Planning 查看。",
                    "This snapshot has no actual records of this kind. Planning remains available separately.",
                  )}
                </p>
              )}
            </div>
          )}
          {facts.hasNextPage && (
            <Button
              variant="outline"
              size="sm"
              disabled={facts.isFetchingNextPage}
              onClick={() => void facts.fetchNextPage()}
            >
              {c("加载更多", "Load more")}
            </Button>
          )}
        </>
      )}
    </section>
  );
}
