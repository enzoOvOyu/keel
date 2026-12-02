import { useRef, useState } from "react";
import {
  useInfiniteQuery,
  useQueries,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Loader2, Network } from "lucide-react";
import { ErrorNotice } from "../admin/common";
import { useCommandHeaders } from "../cmdb/api";
import { selectStyle } from "./WorkbenchControls";
import type { S, Scope, Words } from "./ExecutionShared";

export type PoolRule = S["ProvisionImplementationAddressRule"];
export type Family = "ipv4" | "ipv6";
type Port = S["ProvisionImplementationNetworkInput"];
type Prefix = S["CmdbPrefix"];
type Domain = S["CmdbAddressDomain"];

function RegisterSubnet({
  domain,
  scope,
  family,
  name,
  done,
  cancel,
  w,
}: {
  domain?: Domain;
  scope: Scope;
  family: Family;
  name: string;
  done: (p: Prefix) => void;
  cancel: () => void;
  w: Words;
}) {
  const [label, setLabel] = useState(name);
  const [cidr, setCidr] = useState("");
  const [gateway, setGateway] = useState("");
  const [created, setCreated] = useState<Domain>();
  const headers = useCommandHeaders();
  const cache = useQueryClient();
  const existing = domain ?? created;
  const save = useMutation({
    mutationFn: async () => {
      const net = cidr.trim();
      if (
        !net.includes("/") ||
        (net.includes(":") ? "ipv6" : "ipv4") !== family
      )
        throw new Error(
          w(
            "请填写当前地址族的网络 CIDR。",
            "Enter a network CIDR in the selected address family.",
          ),
        );
      let id = existing?.address_domain_id;
      if (!id) {
        const body = {
          scope_type: "project" as const,
          project_id: scope.project,
          name: label.trim(),
        };
        const result = unwrap(
          await api.POST("/ipam/address-domains", {
            body,
            params: { header: headers(body) },
          }),
        ).data;
        setCreated(result);
        id = result.address_domain_id;
        await cache.invalidateQueries({
          queryKey: ["provision", "address-domains", scope.project],
        });
      }
      const body = {
        address_domain_id: id,
        prefix: net,
        gateway_ip: gateway.trim() || undefined,
      };
      return unwrap(
        await api.POST("/ipam/prefixes", {
          body,
          params: { header: headers(body) },
        }),
      ).data;
    },
    onSuccess: async (p) => {
      await Promise.all([
        cache.invalidateQueries({
          queryKey: [
            "provision",
            "address-prefixes",
            scope.project,
            p.address_domain_id,
          ],
        }),
        cache.invalidateQueries({ queryKey: ["cmdb"] }),
      ]);
      done(p);
    },
  });
  return (
    <div className="space-y-3 border-s-2 border-primary/60 ps-3">
      <div className="flex flex-wrap items-end gap-3">
        {!existing && (
          <label className="grid gap-1 text-xs">
            {w("项目地址域名称", "Project address domain")}
            <Input value={label} onChange={(e) => setLabel(e.target.value)} />
          </label>
        )}
        <label className="grid flex-1 gap-1 text-xs">
          {w("网络 CIDR", "Network CIDR")}
          <Input
            className="font-mono"
            autoFocus
            placeholder={
              family === "ipv4" ? "10.40.0.0/20" : "2001:db8:100::/56"
            }
            value={cidr}
            onChange={(e) => setCidr(e.target.value)}
          />
        </label>
        <label className="grid flex-1 gap-1 text-xs">
          {w("网关（如已规划）", "Gateway (if planned)")}
          <Input
            className="font-mono"
            value={gateway}
            onChange={(e) => setGateway(e.target.value)}
          />
        </label>
        <Button
          size="sm"
          disabled={
            save.isPending || !cidr.trim() || (!existing && !label.trim())
          }
          onClick={() => save.mutate()}
        >
          {w("登记并使用网段", "Register & use subnet")}
        </Button>
        <Button variant="ghost" size="sm" onClick={cancel}>
          {w("取消", "Cancel")}
        </Button>
      </div>
      <ErrorNotice error={save.error} />
    </div>
  );
}

export function NetworkAddressPool({
  rule,
  ports,
  scope,
  family,
  update,
  allocate,
  pending,
  canInherit,
  w,
}: {
  rule: PoolRule;
  ports: Port[];
  scope: Scope;
  family: Family;
  update: (r: PoolRule) => void;
  allocate: (rule?: PoolRule) => void;
  pending: boolean;
  canInherit: boolean;
  w: Words;
}) {
  const [register, setRegister] = useState(false);
  const domainInput = useRef<HTMLSelectElement>(null);
  const prefixInput = useRef<HTMLSelectElement>(null);
  const [extra, setExtra] = useState(false);
  const domains = useInfiniteQuery({
    queryKey: ["provision", "address-domains", scope.project, scope.deployment],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/ipam/address-domains", {
          params: {
            query: { project_id: scope.project, limit: 100, cursor: pageParam },
          },
          signal,
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor ?? undefined,
  });
  const options =
    domains.data?.pages
      .flatMap((p) => p.items)
      .filter(
        (d) => !d.deployment_id || d.deployment_id === scope.deployment,
      ) ?? [];
  const domainId =
    rule.address_domain_id ||
    (!domains.hasNextPage && options.length === 1
      ? options[0].address_domain_id
      : undefined);
  const prefixes = useInfiniteQuery({
    queryKey: ["provision", "address-prefixes", scope.project, domainId],
    enabled: !!domainId,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/ipam/prefixes", {
          params: {
            query: {
              address_domain_id: domainId,
              limit: 100,
              cursor: pageParam,
            },
          },
          signal,
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor ?? undefined,
  });
  const pools =
    prefixes.data?.pages
      .flatMap((p) => p.items)
      .filter(
        (p) =>
          p.address_family === family &&
          (!p.valid_from || Date.parse(p.valid_from) <= Date.now()),
      ) ?? [];
  const prefix = pools.find((p) => p.prefix_id === rule.prefix_id);
  const effective: PoolRule = {
    ...rule,
    address_family: family,
    address_domain_id: domainId,
    prefix_id: rule.prefix_id ?? prefix?.prefix_id,
    subnet_by: rule.subnet_by,
    gateway: rule.subnet_by
      ? undefined
      : (rule.gateway ?? prefix?.gateway_ip ?? undefined),
  };
  const set = (values: Partial<PoolRule>) =>
    update({ ...effective, ...values });
  const manage = scope.permissions.includes("cmdb.ipam.manage");
  const planes = ports.length > 0 && ports.every((p) => p.plane),
    rails = ports.length > 0 && ports.every((p) => p.rail),
    vlans = ports.length > 0 && ports.every((p) => p.vlan_id);
  const noDomain = domains.isSuccess && !options.length;
  const noPrefix = prefixes.isSuccess && !pools.length;
  return (
    <div className="space-y-3 border-y bg-muted/20 px-3 py-3">
      <div className="flex flex-wrap items-end gap-x-4 gap-y-2">
        <label className="grid min-w-32 flex-1 gap-1.5 text-xs text-muted-foreground">
          {w("地址域 / VRF", "Address domain / VRF")}
          <select
            ref={domainInput}
            className={selectStyle}
            value={domainId ?? ""}
            onChange={(e) => {
              set({
                address_domain_id: e.target.value || undefined,
                prefix_id: undefined,
                gateway: undefined,
              });
              setRegister(false);
            }}
          >
            <option value="">
              {noDomain
                ? w("尚未登记", "No domain registered")
                : w("选择地址域", "Select domain")}
            </option>
            {options.map((d) => (
              <option key={d.address_domain_id} value={d.address_domain_id}>
                {d.name}
                {d.vrf_name ? " · " + d.vrf_name : ""}
              </option>
            ))}
          </select>
        </label>
        <label className="grid min-w-36 flex-1 gap-1.5 text-xs text-muted-foreground">
          {w("分配网段 / CIDR", "Address pool / CIDR")}
          <select
            ref={prefixInput}
            className={selectStyle + " font-mono"}
            value={effective.prefix_id ?? ""}
            disabled={!domainId}
            onChange={(e) => {
              const p = pools.find((p) => p.prefix_id === e.target.value);
              set({
                prefix_id: p?.prefix_id,
                gateway: p?.gateway_ip ?? undefined,
              });
            }}
          >
            <option value="">
              {noPrefix
                ? w("尚未登记此地址族的网段", "No subnet for this family")
                : w("选择网段", "Select subnet")}
            </option>
            {pools.map((p) => (
              <option value={p.prefix_id} key={p.prefix_id}>
                {p.prefix}
              </option>
            ))}
            {effective.prefix_id &&
              !pools.some((p) => p.prefix_id === effective.prefix_id) && (
                <option value={effective.prefix_id}>
                  {w("已选网段", "Selected subnet")}
                </option>
              )}
          </select>
        </label>
        <label className="grid min-w-32 flex-1 gap-1.5 text-xs text-muted-foreground">
          {w("子网划分", "Subnet layout")}
          <select
            className={selectStyle}
            value={rule.subnet_by ?? ""}
            onChange={(e) =>
              set({
                subnet_by: (e.target.value ||
                  undefined) as PoolRule["subnet_by"],
                gateway: undefined,
                start_address: undefined,
              })
            }
          >
            <option value="">{w("共用所选子网", "Use selected subnet")}</option>
            {(vlans || rule.subnet_by === "vlan") && (
              <option value="vlan">
                {w("按规划 VLAN 分配子网", "Subnet per planned VLAN")}
              </option>
            )}
            {(planes || rule.subnet_by === "plane") && (
              <option value="plane">
                {w("每个平面一个子网", "Subnet per plane")}
              </option>
            )}
            {(rails || rule.subnet_by === "rail") && (
              <option value="rail">
                {w("每条 Rail 一个子网", "Subnet per rail")}
              </option>
            )}
            {((planes && rails) || rule.subnet_by === "plane_rail") && (
              <option value="plane_rail">
                {w("各平面的每条 Rail 一个子网", "Subnet per plane and rail")}
              </option>
            )}
          </select>
        </label>
        <Button
          size="sm"
          disabled={pending}
          onClick={() => {
            if (!effective.prefix_id && !canInherit) {
              if (manage && (noDomain || noPrefix)) {
                setRegister(true);
                return;
              }
              (domainId ? prefixInput : domainInput).current?.focus();
            }
            allocate(effective.prefix_id ? effective : undefined);
          }}
        >
          {pending ? <Loader2 className="animate-spin" /> : <Network />}
          {w("自动配址", "Allocate addresses")}
        </Button>
      </div>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
        {manage && !register && (
          <Button
            variant="link"
            size="xs"
            className="px-0"
            onClick={() => setRegister(true)}
          >
            {w("登记网段", "Register subnet")}
          </Button>
        )}
        {!rule.subnet_by && (
          <Button
            variant="link"
            size="xs"
            className="px-0"
            aria-expanded={extra}
            onClick={() => setExtra(!extra)}
          >
            {w("起始地址与路由选项", "Start address & routing")}
          </Button>
        )}
        {canInherit && (
          <span className="text-xs text-muted-foreground">
            {w(
              "已有规划地址会保留。",
              "Existing planned addresses are retained.",
            )}
          </span>
        )}
        {domains.hasNextPage && (
          <Button
            variant="link"
            size="xs"
            onClick={() => domains.fetchNextPage()}
          >
            {w("更多地址域", "More domains")}
          </Button>
        )}
        {prefixes.hasNextPage && (
          <Button
            variant="link"
            size="xs"
            onClick={() => prefixes.fetchNextPage()}
          >
            {w("更多网段", "More subnets")}
          </Button>
        )}
      </div>
      {register && (
        <RegisterSubnet
          scope={scope}
          family={family}
          name={rule.network_group || w("服务器网络", "Server network")}
          domain={options.find((d) => d.address_domain_id === domainId)}
          w={w}
          cancel={() => setRegister(false)}
          done={(p) => {
            set({
              address_domain_id: p.address_domain_id,
              prefix_id: p.prefix_id,
              gateway: p.gateway_ip ?? undefined,
            });
            setRegister(false);
          }}
        />
      )}
      {extra && !rule.subnet_by && (
        <div className="grid grid-cols-2 gap-2 lg:grid-cols-5">
          {(
            [
              "start_address",
              "gateway",
              "source_cidr",
              "route_table",
              "rule_priority",
            ] as const
          ).map((k, i) => (
            <label key={k} className="grid gap-1 text-xs text-muted-foreground">
              {
                [
                  w("起始地址", "Start address"),
                  w("网关", "Gateway"),
                  w("源 CIDR", "Source CIDR"),
                  w("路由表", "Route table"),
                  w("优先级", "Priority"),
                ][i]
              }
              <Input
                className="font-mono"
                type={i > 2 ? "number" : "text"}
                value={effective[k] ?? ""}
                onChange={(e) =>
                  set({
                    [k]: e.target.value
                      ? i > 2
                        ? Number(e.target.value)
                        : e.target.value
                      : undefined,
                  })
                }
              />
            </label>
          ))}
        </div>
      )}
      <ErrorNotice error={domains.error ?? prefixes.error} />
    </div>
  );
}

// 旧草稿只保存前缀 ID。按该前缀的实际地址族恢复其规则，避免切换双栈时覆盖另一族。
export function useRuleFamilies(rules: PoolRule[], project: string) {
  const domains = new Map<string, Set<string>>();
  for (const r of rules) {
    if (r.address_family || !r.address_domain_id || !r.prefix_id) continue;
    const needed = domains.get(r.address_domain_id) ?? new Set<string>();
    needed.add(r.prefix_id);
    domains.set(r.address_domain_id, needed);
  }
  const queries = useQueries({
    queries: [...domains].map(([domain, ids]) => ({
      queryKey: [
        "provision",
        "legacy-address-families",
        project,
        domain,
        [...ids].sort(),
      ],
      staleTime: Infinity,
      queryFn: async ({ signal }: { signal: AbortSignal }) => {
        let cursor: string | undefined;
        const families: Record<string, Family> = {};
        do {
          const page = unwrap(
            await api.GET("/ipam/prefixes", {
              signal,
              params: {
                query: { address_domain_id: domain, limit: 100, cursor },
              },
            }),
          );
          for (const p of page.items)
            if (ids.has(p.prefix_id)) families[p.prefix_id] = p.address_family;
          cursor = page.next_cursor ?? undefined;
        } while (cursor && Object.keys(families).length < ids.size);
        return families;
      },
    })),
  });
  const result: Record<string, Family> = {};
  for (const q of queries) Object.assign(result, q.data);
  return result;
}
