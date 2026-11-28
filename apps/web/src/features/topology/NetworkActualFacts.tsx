import { useId, useRef, useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@keel/ui/components/tabs";
import { ArrowRight, Network, X } from "lucide-react";
import { ErrorNotice } from "../admin/common";
import { useEngineeringCopy, type QuerySource } from "./CablingTraceShared";

type S = components["schemas"];
type Fact = S["CmdbPinnedNetworkRecord"];
type Copy = ReturnType<typeof useEngineeringCopy>;
type Field = readonly [
  label: string,
  value: string | number | null | undefined,
];
type Group = { heading: string; fields: Field[] };
const sections = [
  "network_baselines",
  "network_addressing",
  "network_interface_states",
  "network_port_configurations",
  "network_routing",
  "network_roce",
  "network_software",
  "network_adjacencies",
] as const;
type Section = (typeof sections)[number];

function label(section: Section, c: Copy) {
  return {
    network_baselines: c("基础配置", "Baseline"),
    network_addressing: c("接口地址", "Interface addresses"),
    network_interface_states: c("接口状态", "Interface state"),
    network_port_configurations: c("端口配置", "Port configuration"),
    network_routing: c("路由与 BFD", "Routing & BFD"),
    network_roce: "RoCE",
    network_software: "NOS",
    network_adjacencies: c("发现邻接", "Discovered neighbors"),
  }[section];
}

function enabled(value: boolean | undefined, c: Copy) {
  return value == null
    ? undefined
    : value
      ? c("启用", "Enabled")
      : c("禁用", "Disabled");
}

function portState(value: string | undefined, c: Copy) {
  if (value === "up") return c("已启用", "Up");
  if (value === "down") return c("已关闭", "Down");
  if (value === "unknown") return c("未知", "Unknown");
}

function operState(value: string | undefined, c: Copy) {
  if (value === "up") return c("运行中", "Up");
  if (value === "down") return c("未运行", "Down");
  if (value === "unknown") return c("未知", "Unknown");
}

function rate(bps?: number | null) {
  if (bps == null) return undefined;
  if (bps >= 1e9) return `${bps / 1e9} Gbps`;
  if (bps >= 1e6) return `${bps / 1e6} Mbps`;
  return `${bps} bps`;
}

function timestamp(value: string) {
  return new Date(value).toLocaleString();
}

function factFields(
  v: Fact,
  c: Copy,
  expanded = false,
): { summary: Field[]; details: Group[] } {
  const x = v.configuration;
  const groups: Group[] = [];
  if (x?.addressing?.length) {
    for (const a of expanded ? x.addressing : []) {
      groups.push({
        heading: a.interface_name,
        fields: [
          [
            c("用途", "Purpose"),
            {
              management: c("管理", "Management"),
              loopback: c("回环", "Loopback"),
              interface: c("接口", "Interface"),
            }[a.purpose],
          ],
          ["CIDR", a.addresses.join(", ")],
          ["VRF", a.vrf],
          [c("网关", "Gateway"), a.gateway],
        ],
      });
    }
    return {
      summary: [
        [
          c("接口", "Interface"),
          x.addressing.map((a) => a.interface_name).join(", "),
        ],
        ["CIDR", x.addressing.flatMap((a) => a.addresses).join(", ")],
      ],
      details: groups,
    };
  }
  if (x?.baseline) {
    const { hostname, timezone, dns_servers, ntp_servers } = x.baseline;
    const summary: Field[] = [
      [c("主机名", "Hostname"), hostname],
      [c("时区", "Time zone"), timezone],
    ];
    return {
      summary,
      details: [
        {
          heading: c("系统设置", "System settings"),
          fields: [
            ...summary,
            ["DNS", dns_servers?.join(", ")],
            ["NTP", ntp_servers?.join(", ")],
          ],
        },
      ],
    };
  }
  if (x?.ports?.length) {
    for (const p of expanded ? x.ports : []) {
      groups.push({
        heading: v.port_name || c("已采集配置", "Captured configuration"),
        fields: [
          [c("端口 ID", "Port ID"), p.port_id],
          [c("管理状态", "Administrative state"), portState(p.admin_state, c)],
          [c("配置速率", "Configured speed"), p.speed],
          ["MTU", p.mtu],
          ["FEC", p.fec],
          ["Breakout", p.breakout],
          ["Bond", p.bond_name],
          [c("交换模式", "Switchport mode"), p.switchport?.mode],
          [c("网桥", "Bridge"), p.switchport?.bridge_name],
          ["Access VLAN", p.switchport?.access_vlan],
          ["Native VLAN", p.switchport?.native_vlan],
          [
            c("放行 VLAN", "Allowed VLANs"),
            p.switchport?.allowed_vlans?.join(", "),
          ],
          [c("描述", "Description"), p.description],
        ],
      });
    }
    const p = x.ports[0];
    const allowed = p.switchport?.allowed_vlans;
    return {
      summary: [
        [c("端口", "Port"), v.port_name],
        [c("管理状态", "Admin state"), portState(p.admin_state, c)],
        [c("配置速率", "Configured speed"), p.speed],
        ["MTU", p.mtu],
        ["Breakout", p.breakout],
        ["Bond", p.bond_name],
        ["VLAN", p.switchport?.access_vlan ?? p.switchport?.native_vlan],
        ...(allowed?.length
          ? [[c("放行 VLAN", "Allowed VLANs"), allowed.length] satisfies Field]
          : []),
      ],
      details: groups,
    };
  }
  if (x?.routing) {
    const r = x.routing;
    const summary: Field[] = [
      ["VRF", r.vrf],
      [c("本地 ASN", "Local ASN"), r.local_asn],
    ];
    return {
      summary: [
        ...summary,
        [c("已配置邻居", "Configured peers"), r.peers.length],
      ],
      details: expanded
        ? [
            {
              heading: c("路由配置", "Routing configuration"),
              fields: [
                ...summary,
                ["Router ID", r.router_id],
                [c("ECMP 路径数", "ECMP paths"), r.ecmp_paths],
                [
                  c("IPv4 单播", "IPv4 unicast"),
                  enabled(r.ipv4_unicast_enabled, c),
                ],
                [
                  c("IPv6 单播", "IPv6 unicast"),
                  enabled(r.ipv6_unicast_enabled, c),
                ],
                [
                  c("IPv4 宣告前缀", "IPv4 advertised prefixes"),
                  r.advertised_ipv4_prefixes?.join(", "),
                ],
                [
                  c("IPv6 宣告前缀", "IPv6 advertised prefixes"),
                  r.advertised_ipv6_prefixes?.join(", "),
                ],
              ],
            },
            ...r.peers.map((peer) => ({
              heading: peer.peer,
              fields: [
                [c("远端 ASN", "Remote ASN"), peer.remote_asn],
                ["BFD", enabled(peer.bfd, c)],
                [c("BFD 配置", "BFD profile"), peer.bfd_profile],
                [c("入站策略", "Inbound policy"), peer.route_policy_in],
                [c("出站策略", "Outbound policy"), peer.route_policy_out],
              ] satisfies Field[],
            })),
            ...(r.bfd_profiles ?? []).map((profile) => ({
              heading: profile.name,
              fields: [
                [
                  c("最短发送间隔", "Minimum TX interval"),
                  `${profile.min_tx_interval_ms} ms`,
                ],
                [
                  c("最短接收间隔", "Minimum RX interval"),
                  `${profile.min_rx_interval_ms} ms`,
                ],
                [
                  c("检测倍数", "Detection multiplier"),
                  profile.detect_multiplier,
                ],
              ] satisfies Field[],
            })),
          ]
        : [],
    };
  }
  if (x?.roce) {
    const r = x.roce;
    const summary: Field[] = [
      [c("模式", "Mode"), r.mode],
      [c("PFC 优先级", "PFC priorities"), r.pfc_priorities?.join(", ")],
      ["ECN", enabled(r.ecn_enabled, c)],
    ];
    return {
      summary,
      details: expanded
        ? [
            {
              heading: c("拥塞控制", "Congestion control"),
              fields: [
                ...summary,
                [c("PFC 接收", "PFC RX"), enabled(r.pfc_rx_enabled, c)],
                [c("PFC 发送", "PFC TX"), enabled(r.pfc_tx_enabled, c)],
                [
                  c("ECN 最低阈值", "ECN minimum threshold"),
                  r.ecn_min_bytes == null ? undefined : `${r.ecn_min_bytes} B`,
                ],
                [
                  c("ECN 最高阈值", "ECN maximum threshold"),
                  r.ecn_max_bytes == null ? undefined : `${r.ecn_max_bytes} B`,
                ],
                [c("RoCE 队列", "RoCE queue"), r.roce_queue],
                [c("CNP 队列", "CNP queue"), r.cnp_queue],
                [c("缓冲池", "Buffer pool"), r.buffer_pool],
                [
                  c("缓冲大小", "Buffer size"),
                  r.buffer_bytes == null ? undefined : `${r.buffer_bytes} B`,
                ],
              ],
            },
            {
              heading: c("流量映射", "Traffic mapping"),
              fields: (r.traffic_mapping ?? []).map((item) => [
                `${c("优先级", "Priority")} ${item.priority}`,
                `TC ${item.traffic_class}`,
              ]),
            },
            ...(r.buffer_pools ?? []).map((pool) => ({
              heading: pool.name,
              fields: [
                [c("缓冲分配", "Allocation"), bufferAllocation(pool, c)],
                [
                  c("交换优先级", "Switch priorities"),
                  pool.switch_priorities?.join(", "),
                ],
                [
                  c("流量类别", "Traffic classes"),
                  pool.traffic_classes?.join(", "),
                ],
              ] satisfies Field[],
            })),
          ]
        : [],
    };
  }
  if (v.kind === "network_interface_states") {
    const summary: Field[] = [
      [c("接口", "Interface"), v.interface_name],
      [c("运行状态", "Operational state"), operState(v.oper_state, c)],
      [c("协商速率", "Negotiated speed"), rate(v.oper_speed_bps)],
    ];
    return {
      summary,
      details: [
        {
          heading: c("接口观测", "Interface observation"),
          fields: [
            ...summary,
            [c("端口", "Port"), v.port_name],
            ["MAC", v.mac_address],
            [c("端口 ID", "Port ID"), v.port_id],
          ],
        },
      ],
    };
  }
  if (v.kind === "network_adjacencies") {
    const summary: Field[] = [
      [c("本端端口", "Local port"), v.local_port_name],
      [c("邻接设备", "Neighbor device"), v.remote_display_name],
      [c("对端端口", "Remote port"), v.remote_port_name],
      [
        c("发现协议", "Discovery protocol"),
        v.protocol === "ib_discovery"
          ? c("InfiniBand 发现", "InfiniBand discovery")
          : v.protocol?.toUpperCase(),
      ],
    ];
    return {
      summary,
      details: [
        {
          heading: c("邻接端点", "Neighbor endpoints"),
          fields: [
            ...summary,
            [c("本端端口 ID", "Local port ID"), v.local_port_id],
            [c("对端端口 ID", "Remote port ID"), v.remote_port_id],
            [c("对端设备 CI", "Remote device CI"), v.remote_asset_id],
          ],
        },
      ],
    };
  }
  const summary: Field[] = [
    [c("软件", "Software"), v.software_family],
    [c("版本", "Version"), v.version],
  ];
  return {
    summary,
    details: [{ heading: c("设备软件", "Device software"), fields: summary }],
  };
}

function bufferAllocation(pool: S["CmdbNetworkRoCEBufferPool"], c: Copy) {
  if (pool.allocation_unit === "unlimited") return c("无上限", "Unlimited");
  if (pool.allocation_value == null) return undefined;
  if (pool.allocation_unit === "bytes") return `${pool.allocation_value} B`;
  if (pool.allocation_unit === "percent") return `${pool.allocation_value}%`;
}

function populated(fields: Field[]) {
  return fields.filter(([, value]) => value != null && value !== "");
}

function DetailFields({ fields }: { fields: Field[] }) {
  return (
    <dl className="divide-y">
      {populated(fields).map(([name, value]) => (
        <div
          key={name}
          className="grid grid-cols-[minmax(7rem,1fr)_minmax(0,2fr)] gap-4 py-2 text-sm"
        >
          <dt className="text-muted-foreground">{name}</dt>
          <dd className="break-words tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

export function NetworkActualFacts({ source }: { source: QuerySource }) {
  const { stage, cmdb_revision_id, fabric_delivery_id } = source.source;
  if (
    stage !== "network_implementation" ||
    !cmdb_revision_id ||
    !fabric_delivery_id
  )
    return null;
  return (
    <ActualFactsPanel
      key={`${source.source.project_id}/${cmdb_revision_id}/${fabric_delivery_id}`}
      source={source}
      revision={cmdb_revision_id}
      delivery={fabric_delivery_id}
    />
  );
}

function ActualFactsPanel({
  source,
  revision,
  delivery,
}: {
  source: QuerySource;
  revision: string;
  delivery: string;
}) {
  const c = useEngineeringCopy();
  const panelId = useId();
  const [open, setOpen] = useState(false);
  const [section, setSection] = useState<Section>("network_baselines");
  const [device, setDevice] = useState<{ id: string; name: string }>();
  const [selected, setSelected] = useState<Fact>();
  const detailTrigger = useRef<HTMLButtonElement | null>(null);
  const facts = useInfiniteQuery({
    queryKey: [...source.key, "actual-network-facts", section, device?.id],
    initialPageParam: undefined as string | undefined,
    enabled: open && source.enabled,
    queryFn: async ({ signal, pageParam }) => {
      const result = unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          signal,
          params: {
            path: { revisionId: revision },
            query: {
              section,
              asset_id: device?.id,
              fabric_delivery_id: delivery,
              limit: 25,
              cursor: pageParam,
            },
          },
        }),
      );
      if (result.section !== section)
        throw new Error(
          c("实际记录类型不匹配", "Unexpected actual record section"),
        );
      return result;
    },
    getNextPageParam: (page) => page.next_cursor || undefined,
    retry: false,
    staleTime: 60_000,
  });
  const rows = facts.data?.pages.flatMap((page) => page.items) ?? [];
  const details = selected ? factFields(selected, c, true).details : [];
  return (
    <section className="rounded-xl border bg-surface">
      <Button
        variant="ghost"
        className="w-full justify-start gap-2 px-4 text-left"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen(!open)}
      >
        <Network className="size-4 text-primary" />
        {c("实际配置与观测", "Actual configuration & observations")}
      </Button>
      <div id={panelId} hidden={!open}>
        {open && (
          <Tabs
            className="space-y-3 border-t px-4 pb-4 pt-3"
            value={section}
            onValueChange={(value) => setSection(value as Section)}
          >
            <div className="flex flex-wrap items-center gap-2">
              <TabsList className="h-auto flex-wrap justify-start">
                {sections.map((item) => (
                  <TabsTrigger key={item} value={item}>
                    {label(item, c)}
                  </TabsTrigger>
                ))}
              </TabsList>
              {device && (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setDevice(undefined)}
                  aria-label={c(
                    `清除设备筛选 ${device.name}`,
                    `Clear device filter ${device.name}`,
                  )}
                  className="ml-auto"
                >
                  {device.name}
                  <X className="size-3.5" />
                </Button>
              )}
            </div>
            <TabsContent value={section} className="space-y-3">
              <ErrorNotice error={facts.error} />
              {facts.isPending ? (
                <p role="status" className="py-4 text-sm text-muted-foreground">
                  {c("正在读取交付快照…", "Loading delivery snapshot…")}
                </p>
              ) : (
                <div className="divide-y">
                  {rows.map((record) => {
                    const fields = populated(factFields(record, c).summary);
                    return (
                      <div
                        key={record.period_id}
                        data-actual-fact={record.period_id}
                        className="grid items-start gap-x-4 gap-y-2 py-2 text-sm md:grid-cols-[minmax(8rem,1fr)_minmax(0,3fr)_auto]"
                      >
                        <Button
                          variant="ghost"
                          size="sm"
                          className="h-auto min-w-0 justify-start truncate px-2 text-left font-medium"
                          aria-label={c(
                            `筛选设备 ${record.display_name}`,
                            `Filter by device ${record.display_name}`,
                          )}
                          disabled={device?.id === record.asset_id}
                          onClick={() =>
                            setDevice({
                              id: record.asset_id,
                              name: record.display_name,
                            })
                          }
                        >
                          <span className="truncate">
                            {record.display_name}
                          </span>
                        </Button>
                        <div className="flex min-w-0 flex-wrap gap-x-4 gap-y-1 py-1.5">
                          {fields.map(([name, value]) => (
                            <span key={name} className="break-words">
                              <span className="mr-1.5 text-xs text-muted-foreground">
                                {name}
                              </span>
                              <span className="font-medium tabular-nums">
                                {value}
                              </span>
                            </span>
                          ))}
                        </div>
                        <div className="flex items-center gap-3 justify-self-end">
                          <time
                            dateTime={record.valid_from}
                            className="text-xs tabular-nums text-muted-foreground"
                          >
                            {timestamp(record.valid_from)}
                          </time>
                          <Button
                            variant="ghost"
                            size="sm"
                            aria-label={c(
                              `查看 ${record.display_name} 的记录`,
                              `Inspect record for ${record.display_name}`,
                            )}
                            onClick={(event) => {
                              detailTrigger.current = event.currentTarget;
                              setSelected(record);
                            }}
                          >
                            {c("查看", "Inspect")}
                            <ArrowRight className="size-3.5" />
                          </Button>
                        </div>
                      </div>
                    );
                  })}
                  {!facts.isError && !rows.length && (
                    <p className="py-3 text-sm text-muted-foreground">
                      {device
                        ? c(
                            "该设备没有此类固定观测。",
                            "This device has no captured observations of this type.",
                          )
                        : c(
                            "本次交付尚无此类固定观测。",
                            "This delivery has no captured observations of this type.",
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
            </TabsContent>
          </Tabs>
        )}
      </div>
      <Sheet
        open={!!selected}
        onOpenChange={(value) => {
          if (!value) setSelected(undefined);
        }}
      >
        {selected && (
          <SheetContent
            className="w-full gap-0 overflow-y-auto sm:max-w-xl"
            onCloseAutoFocus={(event) => {
              if (!detailTrigger.current?.isConnected) return;
              event.preventDefault();
              detailTrigger.current.focus();
            }}
          >
            <SheetHeader className="border-b px-6 pb-4">
              <SheetTitle className="break-words pr-6">
                {selected.display_name}
              </SheetTitle>
              <SheetDescription className="flex flex-wrap items-center gap-2">
                {label(selected.kind, c)}
                <Badge variant="outline">{c("现场观测", "Observed")}</Badge>
              </SheetDescription>
            </SheetHeader>
            <div className="space-y-5 px-6 py-4">
              {details
                .filter((g) => populated(g.fields).length)
                .map((group) => (
                  <section key={group.heading}>
                    <h3 className="text-sm font-semibold">{group.heading}</h3>
                    <DetailFields fields={group.fields} />
                  </section>
                ))}
              <section>
                <h3 className="text-sm font-semibold">
                  {c("快照记录", "Snapshot record")}
                </h3>
                <DetailFields
                  fields={[
                    [c("设备 CI", "Device CI"), selected.asset_id],
                    [c("接口 ID", "Interface ID"), selected.interface_id],
                    [
                      c("生效时间", "Effective time"),
                      timestamp(selected.valid_from),
                    ],
                    ["CMDB Revision", revision],
                    [c("记录 ID", "Record ID"), selected.period_id],
                  ]}
                />
              </section>
              {selected.provenance.length > 0 && (
                <section>
                  <h3 className="text-sm font-semibold">
                    {c("观测证据", "Observation evidence")}
                  </h3>
                  {selected.provenance.map((p, i) => (
                    <div
                      key={p.evidence_ref + i}
                      className="border-b py-2 last:border-0"
                    >
                      <DetailFields
                        fields={[
                          [c("来源", "Source"), p.source_system],
                          [
                            c("观测时间", "Observed at"),
                            timestamp(p.observed_at),
                          ],
                          [
                            c("来源版本", "Source revision"),
                            p.source_revision_id,
                          ],
                          [c("来源记录", "Source object"), p.source_object_id],
                          [c("证据引用", "Evidence reference"), p.evidence_ref],
                        ]}
                      />
                    </div>
                  ))}
                </section>
              )}
            </div>
          </SheetContent>
        )}
      </Sheet>
    </section>
  );
}
