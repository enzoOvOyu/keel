import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Cable,
  Cpu,
  Database,
  Network,
  RadioTower,
  Server,
} from "lucide-react";
import { ErrorNotice } from "../admin/common";
import { InstalledInterfaces, PlanPortBinding } from "./InstalledInterfaces";
import {
  NetworkAddressPool,
  useRuleFamilies,
  type Family,
  type PoolRule,
} from "./NetworkAddressPool";
import type { Scope, S, Target, Words } from "./ExecutionShared";
import { PageControls, selectStyle } from "./WorkbenchControls";

type Group = S["ProvisionImplementationGroup"];
type Source = S["ProvisionImplementationTargetInput"];
type Port = Source["networks"][number];
type Link = NonNullable<Source["host_links"]>[number];
type Address = Group["addresses"][number];
type Review = S["ProvisionImplementationAddressScope"];
type Allocation = S["ProvisionImplementationAddressAllocation"];
type Row = {
  source: Source;
  label: string;
  port: Port;
  links: Link[];
  management?: string;
};
type Props = {
  group: Group;
  groups: Group[];
  releasedTargets: ReadonlySet<string>;
  sources: Source[];
  readOnly: boolean;
  targets: Target[];
  scope: Scope;
  batch: S["ProvisionBatch"];
  cacheKey: unknown[];
  patch: (values: Partial<Group>) => void;
  w: Words;
};
const familyOf = (ip: string): Family => (ip.includes(":") ? "ipv6" : "ipv4");
const networkKey = (purpose: string, name: string) =>
  JSON.stringify([purpose, name]);
const rowKey = (target: string, port: string) => target + "/" + port;
const pageSize = 20;
export const addressPreviewKey = (workspace: unknown[], group?: string) => [
  ...workspace,
  "address-preview",
  group,
];
const networkInfo = (p: string, w: Words) =>
  (
    ({
      compute: [w("计算网", "Compute"), Cpu, 0],
      gpu_compute: [w("计算网", "Compute"), Cpu, 0],
      storage: [w("存储前端", "Storage front end"), Database, 1],
      management: [w("带内管理", "In-band management"), Network, 2],
      inband: [w("带内管理", "In-band management"), Network, 2],
      oob: [w("带外管理", "Out-of-band management"), RadioTower, 3],
      storage_backend: [
        w("存储私有后端", "Private storage back end"),
        Database,
        4,
      ],
    }) as const
  )[p] ?? ([p, Cable, 5] as const);
const sameScope = (a: Review, b: Review) =>
  a.group_name === b.group_name &&
  a.purpose === b.purpose &&
  a.network_group === b.network_group &&
  a.address_family === b.address_family;

function FixedAddress({
  row,
  family,
  current,
  apply,
  cancel,
  w,
}: {
  row: Row;
  family: Family;
  current?: Address;
  apply: (a?: Address) => void;
  cancel: () => void;
  w: Words;
}) {
  const [cidr, setCidr] = useState(current?.cidr ?? "");
  const [route, setRoute] = useState<Partial<Address>>(current ?? {});
  const [invalid, setInvalid] = useState(false);
  return (
    <div className="space-y-2 border-s-2 border-primary/60 p-3">
      <h4 className="text-sm font-medium">
        {w("指定固定地址", "Set fixed address")} · {row.label} /{" "}
        {row.port.bond_name ?? row.port.port_name}
      </h4>
      <div className="flex flex-wrap items-end gap-2">
        <label className="grid gap-1 text-xs">
          IP/CIDR
          <Input
            autoFocus
            value={cidr}
            onChange={(e) => {
              setCidr(e.target.value);
              setInvalid(false);
            }}
          />
        </label>
        {(
          ["gateway", "source_cidr", "route_table", "rule_priority"] as const
        ).map((k, i) => (
          <label className="grid w-28 gap-1 text-xs" key={k}>
            {
              [
                w("网关", "Gateway"),
                w("源 CIDR", "Source CIDR"),
                w("路由表", "Route table"),
                w("优先级", "Priority"),
              ][i]
            }
            <Input
              value={route[k] ?? ""}
              type={i > 1 ? "number" : "text"}
              onChange={(e) =>
                setRoute({
                  ...route,
                  [k]: e.target.value
                    ? i > 1
                      ? Number(e.target.value)
                      : e.target.value
                    : undefined,
                })
              }
            />
          </label>
        ))}
        <Button
          size="sm"
          onClick={() => {
            const ip = cidr.trim();
            if (ip && (!ip.includes("/") || familyOf(ip) !== family)) {
              setInvalid(true);
              return;
            }
            apply(
              ip
                ? {
                    ...route,
                    cidr: ip,
                    target_id: row.source.target_id,
                    connection_id: row.port.connection_id,
                  }
                : undefined,
            );
          }}
        >
          {w("应用", "Apply")}
        </Button>
        <Button size="sm" variant="ghost" onClick={cancel}>
          {w("取消", "Cancel")}
        </Button>
      </div>
      {invalid && (
        <p role="alert" className="text-xs text-destructive">
          {w(
            "请填入所选地址族的主机 IP/CIDR。",
            "Enter a host CIDR in the selected address family.",
          )}
        </p>
      )}
    </div>
  );
}

export function NetworkParameters(props: Props) {
  const { sources, targets, w } = props;
  const [selected, select] = useState("");
  const [inspect, setInspect] = useState(false);
  const networks = useMemo(() => {
    const sections = new Map<string, Row[]>();
    const byId = new Map(targets.map((t) => [t.target_id, t]));
    for (const source of sources) {
      const byAttachment = new Map<string, Link[]>();
      for (const l of source.host_links ?? []) {
        const id =
          l.bond_id && l.bond_owner_id === source.asset_id
            ? l.bond_id
            : l.connection_id;
        const members = byAttachment.get(id) ?? [];
        members.push(l);
        byAttachment.set(id, members);
      }
      const target = byId.get(source.target_id);
      for (const port of source.networks) {
        const key = networkKey(port.purpose, port.group);
        const rows = sections.get(key) ?? [];
        rows.push({
          source,
          port,
          label: target?.display_name ?? source.label ?? source.target_id,
          links: byAttachment.get(port.connection_id) ?? [],
          management: target?.installed_management_address,
        });
        sections.set(key, rows);
      }
    }
    return [...sections].sort(
      ([, a], [, b]) =>
        networkInfo(a[0].port.purpose, w)[2] -
          networkInfo(b[0].port.purpose, w)[2] ||
        Number(b.some((v) => v.port.technology === "RoCEv2")) -
          Number(a.some((v) => v.port.technology === "RoCEv2")) ||
        a[0].port.group.localeCompare(b[0].port.group),
    );
  }, [sources, targets, w]);
  const section = networks.find(([key]) => key === selected) ?? networks[0];
  return (
    <div className="min-w-0 space-y-4">
      <div
        className="flex flex-wrap items-center gap-1.5"
        role="group"
        aria-label={w("交接网络", "Released networks")}
      >
        {networks.map(([key, rows]) => {
          const p = rows[0].port;
          const [label, Icon] = networkInfo(p.purpose, w);
          return (
            <Button
              key={key}
              size="sm"
              variant={!inspect && key === section?.[0] ? "secondary" : "ghost"}
              aria-pressed={!inspect && key === section?.[0]}
              onClick={() => {
                select(key);
                setInspect(false);
              }}
            >
              <Icon />
              {label}
              {p.group && p.group !== p.purpose && (
                <span className="text-xs opacity-75">{p.group}</span>
              )}
            </Button>
          );
        })}
        <Button
          className="ms-auto"
          size="sm"
          variant={inspect ? "secondary" : "ghost"}
          aria-pressed={inspect}
          onClick={() => setInspect(!inspect)}
        >
          <Server />
          {w("网卡回采", "NIC inventory")}
        </Button>
      </div>
      {inspect ? (
        <InstalledInterfaces
          sources={sources}
          targets={targets}
          batch={props.batch.batch_id}
          scope={props.scope}
          cacheKey={props.cacheKey}
          w={w}
        />
      ) : section ? (
        <NetworkSection key={section[0]} rows={section[1]} {...props} />
      ) : (
        <p className="text-sm text-muted-foreground">
          {w(
            "本组尚未交接主机网络接口。",
            "No host interfaces were released for this group.",
          )}
        </p>
      )}
    </div>
  );
}

function NetworkSection(props: Props & { rows: Row[] }) {
  const { rows, group, w } = props;
  const p = rows[0].port;
  const savedFamily = group.address_rules?.find(
    (r) => r.network_group === p.group && r.purpose === p.purpose,
  )?.address_family;
  const families = new Set(
    rows.flatMap((r) => r.port.published_cidrs.map(familyOf)),
  );
  const [family, setFamily] = useState<Family>(
    savedFamily ??
      (families.size === 1 && families.has("ipv6") ? "ipv6" : "ipv4"),
  );
  const roce = rows.some((r) => r.port.technology === "RoCEv2");
  return (
    <>
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="font-semibold">
            {roce ? "RoCEv2 " : ""}
            {networkInfo(p.purpose, w)[0]}
          </h3>
          <p className="mt-1 text-xs text-muted-foreground">
            {new Set(rows.map((r) => r.source.target_id)).size}{" "}
            {w("台服务器", "servers")} · {rows.length}{" "}
            {w("个规划接口", "planned interfaces")}
          </p>
        </div>
        {rows.some((r) => r.port.allow_address) && (
          <div
            role="group"
            aria-label={w("地址族", "Address family")}
            className="inline-flex rounded-md border p-0.5"
          >
            {(["ipv4", "ipv6"] as const).map((f) => (
              <Button
                key={f}
                size="xs"
                variant={family === f ? "secondary" : "ghost"}
                onClick={() => setFamily(f)}
                aria-pressed={f === family}
              >
                {f === "ipv4" ? "IPv4" : "IPv6"}
              </Button>
            ))}
          </div>
        )}
      </header>
      <AddressWorkspace key={family} {...props} family={family} />
    </>
  );
}

function AddressWorkspace({
  rows,
  group,
  groups,
  releasedTargets,
  scope,
  batch,
  cacheKey,
  patch,
  readOnly,
  family,
  w,
}: Props & { rows: Row[]; family: Family }) {
  const port = rows[0].port;
  const writable =
    !readOnly && scope.permissions.includes("provision.plan.write");
  const editable = useMemo(
    () => rows.filter((r) => r.port.allow_address),
    [rows],
  );
  const scopeKey: Review = {
    group_name: group.name,
    purpose: port.purpose,
    network_group: port.group,
    address_family: family,
  };
  const relevant = (rule: PoolRule) =>
    rule.network_group === port.group && rule.purpose === port.purpose;
  const stored = group.address_rules ?? [];
  const legacyFamilies = useRuleFamilies(
    stored.filter(relevant),
    scope.project,
  );
  const active = stored.filter(
    (r) =>
      relevant(r) &&
      (r.address_family ?? legacyFamilies[r.prefix_id ?? ""]) === family,
  );
  const coverageKey = (r: { plane?: string; rail?: string }) =>
    JSON.stringify([r.plane ?? "", r.rail ?? ""]);
  const boundaries = new Map<string, { plane?: string; rail?: string }>();
  boundaries.set(coverageKey({}), {});
  for (const { port: p } of editable) {
    for (const item of [
      p.plane ? { plane: p.plane } : undefined,
      p.rail ? { rail: p.rail } : undefined,
      p.plane && p.rail ? { plane: p.plane, rail: p.rail } : undefined,
    ]) {
      if (item) boundaries.set(coverageKey(item), item);
    }
  }
  const [coverage, setCoverage] = useState(() => coverageKey(active[0] ?? {}));
  const boundary = boundaries.get(coverage) ?? {};
  const slot = active.find((r) => coverageKey(r) === coverage);
  const defaultRule: PoolRule = {
    purpose: port.purpose,
    network_group: port.group,
    address_family: family,
    ...boundary,
  };
  const allTagged =
    editable.length > 0 && editable.every((r) => r.port.vlan_id);
  if (allTagged && new Set(editable.map((r) => r.port.vlan_id)).size > 1)
    defaultRule.subnet_by = "vlan";
  const [editingRule, setEditingRule] = useState<PoolRule>();
  const rule = editingRule ?? slot ?? defaultRule;
  const [page, setPage] = useState(0);
  const [fixed, setFixed] = useState<Row>();
  const [notice, setNotice] = useState("");
  const [display, setDisplay] =
    useState<S["ProvisionImplementationAddressPreview"]>();
  const seq = useRef(0);
  const controller = useRef<AbortController | undefined>(undefined);
  useEffect(
    () => () => {
      seq.current++;
      controller.current?.abort();
    },
    [],
  );
  const reset = () => {
    seq.current++;
    controller.current?.abort();
    setDisplay(undefined);
    setPage(0);
    setNotice("");
  };
  const oldReviews = () =>
    group.address_reviews?.filter((r) => !sameScope(r, scopeKey));
  const baseRules = (r?: PoolRule) => {
    const kept = stored
      .filter((v) => !r || v !== slot)
      .map((v) =>
        v.address_family || !legacyFamilies[v.prefix_id ?? ""]
          ? v
          : { ...v, address_family: legacyFamilies[v.prefix_id!] },
      );
    return r ? [...kept, r] : kept;
  };
  const updateRule = (r: PoolRule) => {
    reset();
    setEditingRule(r);
    if (r.prefix_id && r.address_domain_id)
      patch({ address_rules: baseRules(r), address_reviews: oldReviews() });
    else if (slot)
      patch({
        address_rules: stored.filter((v) => v !== slot),
        address_reviews: oldReviews(),
      });
  };
  const [activeDoc, setActiveDoc] = useState<Group[]>();
  const run = useMutation({
    mutationKey: addressPreviewKey(cacheKey, group.name),
    mutationFn: async ({
      doc,
      p,
      request,
      signal,
    }: {
      doc: Group[];
      p: number;
      request: number;
      signal: AbortSignal;
    }) => {
      const data = unwrap(
        await api.POST("/provision/batches/{batch_id}/workbench/addresses", {
          params: {
            path: { batch_id: batch.batch_id },
            query: { limit: pageSize, offset: p * pageSize },
            header: csrfHeaders(),
          },
          signal,
          body: { groups: doc, action: "draft", address_scope: scopeKey },
        }),
      );
      return { data, request, p };
    },
    onSuccess: ({ data, request, p }) => {
      if (seq.current !== request) return;
      setDisplay(data);
      setPage(p);
      if (!p && data.review?.digest && writable) {
        patch({ address_reviews: [...(oldReviews() ?? []), data.review] });
      }
    },
  });
  const fixedMap = useMemo(
    () =>
      new Map(
        group.addresses
          .filter((a) => familyOf(a.cidr) === family)
          .map((a) => [rowKey(a.target_id, a.connection_id), a]),
      ),
    [group.addresses, family],
  );
  const byId = useMemo(
    () =>
      new Map(
        rows.map((r) => [rowKey(r.source.target_id, r.port.connection_id), r]),
      ),
    [rows],
  );
  const released = editable.some((r) =>
    r.port.published_cidrs.some((c) => familyOf(c) === family),
  );
  const load = (doc: Group[], p: number) => {
    controller.current?.abort();
    controller.current = new AbortController();
    run.mutate({
      doc,
      p,
      request: ++seq.current,
      signal: controller.current.signal,
    });
  };
  function allocate(r?: PoolRule) {
    reset();
    if (!r && !active.length && !released && !fixedMap.size) {
      setNotice(
        w(
          "为这个网络选择分配网段，或在这里登记 CIDR。",
          "Choose an address pool for this network, or register its CIDR here.",
        ),
      );
      return;
    }
    const rules = baseRules(r);
    const revised = {
      ...group,
      address_rules: rules,
      address_reviews: oldReviews(),
    };
    const domains = new Set(
      rules.filter(relevant).map((v) => v.address_domain_id),
    );
    const doc = groups.flatMap((g) => {
      const item = g === group ? revised : g;
      const applicable = (item.address_rules ?? []).filter(
        (v) => g === group || !domains.size || domains.has(v.address_domain_id),
      );
      const targetIds =
        g === group ||
        applicable.length ||
        item.addresses.length ||
        item.address_reviews?.length
          ? item.target_ids
          : item.target_ids.filter((id) => releasedTargets.has(id));
      if (!targetIds.length) return [];
      return [
        {
          name: item.name,
          kind: item.kind,
          target_ids: targetIds,
          packages: [],
          services: [],
          addresses: item.addresses,
          address_rules: applicable,
          address_reviews: item.address_reviews,
        },
      ];
    });
    if (r) {
      patch({ address_rules: rules, address_reviews: revised.address_reviews });
      setEditingRule(undefined);
    }
    setActiveDoc(doc);
    load(doc, 0);
  }
  const pending = new Map<string, { total: number; missing: number }>();
  for (const row of editable) {
    const plane = row.port.plane ?? "";
    const count = pending.get(plane) ?? { total: 0, missing: 0 };
    count.total++;
    if (
      !row.port.published_cidrs.some((v) => familyOf(v) === family) &&
      !fixedMap.has(rowKey(row.source.target_id, row.port.connection_id))
    )
      count.missing++;
    pending.set(plane, count);
  }
  const listed: { row: Row; result?: Allocation }[] = display
    ? display.allocations.flatMap((a) => {
        const row = byId.get(rowKey(a.target_id, a.connection_id));
        return row ? [{ row, result: a }] : [];
      })
    : rows
        .slice(page * pageSize, (page + 1) * pageSize)
        .map((row) => ({ row }));
  const status = (a?: Allocation) =>
    a
      ? ({
          proposed: w("拟分配", "Proposed"),
          planned: w("沿用规划", "Retain planned"),
          allocated: w("IPAM 已分配", "IPAM assigned"),
          conflict: w("待处理", "Needs attention"),
          unmapped: w("待选网段", "Choose a subnet"),
        }[a.status] ?? a.status)
      : "";
  const outcomes = display?.allocations.reduce(
    (counts, row) => {
      const state =
        row.status === "planned" || row.status === "allocated"
          ? "retained"
          : row.status;
      counts[state] = (counts[state] ?? 0) + 1;
      return counts;
    },
    {} as Record<string, number>,
  );
  const changePage = (p: number) => {
    if (display && activeDoc) load(activeDoc, p);
    else setPage(p);
  };
  return (
    <div className="space-y-3">
      {editable.length > 0 && (
        <div className="flex flex-wrap gap-x-5 gap-y-1 text-xs tabular-nums">
          {display?.review?.digest && (
            <strong role="status">
              {w(
                "已预览，确认方案时写入 IPAM",
                "Preview ready · saved to IPAM on plan confirmation",
              )}
            </strong>
          )}
          {[...pending]
            .sort(([a], [b]) => a.localeCompare(b))
            .map(([plane, c]) => (
              <span key={plane}>
                {plane && (
                  <strong>
                    {w("平面", "Plane")} {plane} ·{" "}
                  </strong>
                )}
                {display ? (
                  <>
                    {c.total} {w("个接口", "interfaces")}
                  </>
                ) : (
                  <>
                    {c.missing} / {c.total}{" "}
                    {w("口待配址", "ports without an address")}
                  </>
                )}
              </span>
            ))}
        </div>
      )}
      {!!editable.length && writable && (
        <>
          {boundaries.size > 1 && (
            <label className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
              {w("网段适用范围", "Apply pool to")}
              <select
                className={selectStyle}
                value={coverage}
                onChange={(e) => {
                  setCoverage(e.target.value);
                  setEditingRule(undefined);
                  reset();
                }}
              >
                {[...boundaries].map(([key, v]) => (
                  <option key={key} value={key}>
                    {[
                      v.plane && w("平面 ", "Plane ") + v.plane,
                      v.rail && "Rail " + v.rail,
                    ]
                      .filter(Boolean)
                      .join(" / ") || w("整个网络组", "Entire network group")}
                    {active.some((r) => coverageKey(r) === key)
                      ? " · " + w("已设置", "Configured")
                      : ""}
                  </option>
                ))}
              </select>
              {slot && (
                <Button
                  variant="link"
                  size="xs"
                  onClick={() => {
                    reset();
                    setEditingRule(undefined);
                    patch({
                      address_rules: stored.filter((r) => r !== slot),
                      address_reviews: oldReviews(),
                    });
                  }}
                >
                  {w("清除网段设置", "Clear pool selection")}
                </Button>
              )}
            </label>
          )}
          <NetworkAddressPool
            rule={rule}
            ports={editable
              .filter(
                ({ port: p }) =>
                  (!boundary.plane || p.plane === boundary.plane) &&
                  (!boundary.rail || p.rail === boundary.rail),
              )
              .map((r) => r.port)}
            scope={scope}
            family={family}
            w={w}
            pending={run.isPending}
            canInherit={released}
            update={updateRule}
            allocate={allocate}
          />
          {notice && (
            <p role="status" className="text-sm text-muted-foreground">
              {notice}
            </p>
          )}
          <ErrorNotice error={run.error} />
        </>
      )}
      {display && outcomes && (
        <p className="text-xs text-muted-foreground" role="status">
          <strong className="text-foreground">
            {display.total > display.allocations.length
              ? w("本页预览", "This page")
              : w("分配预览", "Allocation preview")}
          </strong>
          {Object.entries({
            proposed: w("拟分配", "proposed"),
            retained: w("沿用", "retained"),
            unmapped: w("待选网段", "need a subnet"),
            conflict: w("需处理", "need attention"),
          })
            .filter(([state]) => outcomes[state])
            .map(([state, label]) => (
              <span key={state}>
                {" "}
                · {label} {outcomes[state]}
              </span>
            ))}
        </p>
      )}
      {display?.shortages &&
        Object.entries(display.shortages).map(([cidr, n]) => (
          <p
            key={cidr}
            role="alert"
            className="text-sm font-medium text-destructive"
          >
            {cidr} · {w("还缺", "Short by")} {n}{" "}
            {w("个可用地址", "available addresses")}
          </p>
        ))}
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="border-b text-xs text-muted-foreground">
            <tr>
              {[
                w("服务器", "Server"),
                w("规划接口", "Planned interface"),
                "Plane / Rail",
                w("现有地址", "Existing address"),
                ...(editable.length
                  ? [w("分配结果 / CIDR", "Allocation / CIDR"), ""]
                  : []),
              ].map((v, i) => (
                <th className="whitespace-nowrap px-2 py-2 font-medium" key={i}>
                  {v}
                </th>
              ))}
            </tr>
          </thead>
          <tbody className="divide-y">
            {listed.map(({ row, result }) => {
              const p = row.port,
                id = rowKey(row.source.target_id, p.connection_id);
              const fixedA = fixedMap.get(id);
              const pub = p.published_cidrs.filter(
                (ip) => familyOf(ip) === family,
              );
              const original =
                pub.join(", ") ||
                fixedA?.cidr ||
                (result?.status === "allocated" ? result.cidr : undefined);
              const policy = [
                p.mtu && "MTU " + p.mtu,
                p.vlan_id && "VLAN " + p.vlan_id,
                ...new Set(
                  row.links
                    .flatMap((l) => [
                      l.line_rate_bps ? l.line_rate_bps / 1e9 + " Gb/s" : "",
                      l.pfc_priorities?.length
                        ? "PFC " + l.pfc_priorities.join(",")
                        : l.pfc_priority != null
                          ? "PFC " + l.pfc_priority
                          : "",
                      l.ecn_enabled != null
                        ? "ECN " +
                          (l.ecn_enabled ? w("开", "on") : w("关", "off"))
                        : "",
                    ])
                    .filter(Boolean),
                ),
              ]
                .filter(Boolean)
                .join(" · ");
              return (
                <tr
                  key={id + (result?.prefix_id ?? "")}
                  className="align-top hover:bg-muted/30"
                >
                  <td className="px-2 py-2 font-medium">
                    {row.label}
                    {p.purpose === "management" && row.management && (
                      <small className="block font-mono text-muted-foreground">
                        {w("PXE 管理 IP", "PXE management IP")} {row.management}
                      </small>
                    )}
                  </td>
                  <td className="px-2 py-2">
                    <span className="font-mono">
                      {p.bond_name ?? p.port_name ?? "—"}
                    </span>
                    {p.bond_name && (
                      <small className="block text-muted-foreground">
                        {row.links
                          .map((l) => l.local_port_name)
                          .filter(Boolean)
                          .join(" + ")}
                      </small>
                    )}
                    {policy && (
                      <small className="block text-muted-foreground">
                        {policy}
                      </small>
                    )}
                    {row.links.map(
                      (l) =>
                        l.local_port_id && (
                          <PlanPortBinding
                            key={l.connection_id}
                            portId={l.local_port_id}
                            source={row.source}
                            choices={group.port_bindings ?? []}
                            change={(port_bindings) => patch({ port_bindings })}
                            writable={writable}
                            w={w}
                          />
                        ),
                    )}
                  </td>
                  <td className="px-2 py-2 font-mono">
                    {[p.plane, p.rail].filter(Boolean).join(" / ") || "—"}
                  </td>
                  <td className="px-2 py-2 font-mono">
                    {original || "—"}
                    {fixedA && !pub.length && (
                      <small className="block font-sans text-muted-foreground">
                        {w("指定地址", "Fixed address")}
                      </small>
                    )}
                  </td>
                  {!!editable.length && (
                    <>
                      <td className="px-2 py-2">
                        <span className="font-mono">{result?.cidr ?? "—"}</span>
                        {result && (
                          <small
                            className={
                              result.status === "conflict"
                                ? "block text-destructive"
                                : "block text-muted-foreground"
                            }
                          >
                            {result.reason || status(result)}
                          </small>
                        )}
                        {result?.route_table && (
                          <small className="block text-muted-foreground">
                            {w("源路由表", "Source table")} {result.route_table}
                            {result.gateway ? " · " + result.gateway : ""}
                          </small>
                        )}
                      </td>
                      <td className="px-1 py-2 text-right">
                        {writable && p.allow_address && !pub.length && (
                          <Button
                            variant="link"
                            size="xs"
                            onClick={() => setFixed(row)}
                          >
                            {w("指定地址", "Set address")}
                          </Button>
                        )}
                      </td>
                    </>
                  )}
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      <PageControls
        page={page}
        size={pageSize}
        total={display?.total ?? rows.length}
        change={changePage}
        w={w}
      />
      {fixed && (
        <FixedAddress
          row={fixed}
          family={family}
          current={fixedMap.get(
            rowKey(fixed.source.target_id, fixed.port.connection_id),
          )}
          w={w}
          cancel={() => setFixed(undefined)}
          apply={(a) => {
            reset();
            const kept = group.addresses.filter(
              (x) =>
                x.target_id !== fixed.source.target_id ||
                x.connection_id !== fixed.port.connection_id ||
                familyOf(x.cidr) !== family,
            );
            patch({
              addresses: a ? [...kept, a] : kept,
              address_reviews: oldReviews(),
            });
            setFixed(undefined);
          }}
        />
      )}
      {port.purpose === "oob" && (
        <p className="text-xs text-muted-foreground">
          {w(
            "BMC 地址沿用带外管理。",
            "BMC addresses are managed out of band.",
          )}
        </p>
      )}
    </div>
  );
}
