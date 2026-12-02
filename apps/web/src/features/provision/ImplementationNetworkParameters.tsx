import { useMemo, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Cable, Plus, Trash2, Eye } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { InstalledInterfaces, PlanPortBinding } from "./InstalledInterfaces";
import { DomainForm, PrefixForm } from "../cmdb/AddressSpace";
import { ErrorNotice } from "../admin/common";
import { ImplementationParameters } from "../kickoff/ImplementationParameters";
import type { Scope, S, Target, Words } from "./ExecutionShared";
import { PageControls, selectStyle } from "./WorkbenchControls";

type Group = S["ProvisionImplementationGroup"];
type Source = S["ProvisionImplementationTargetInput"];
type Rule = NonNullable<Group["address_rules"]>[number];
type Port = Source["networks"][number];
type Row = { id: string; label: string; port: Port };
const familyOf = (v: string) => (v.includes(":") ? "IPv6" : "IPv4");
function ruleKey(n: {
  purpose: string;
  group?: string;
  network_group?: string;
}) {
  return JSON.stringify([n.purpose, n.group ?? n.network_group ?? ""]);
}
const purposeLabel = (p: string, w: Words) =>
  ({
    compute: w("计算网", "Compute"),
    gpu_compute: w("计算网", "Compute"),
    storage: w("存储前端", "Storage front end"),
    management: w("带内管理", "In-band"),
    oob: w("带外管理 · BMC", "Out-of-band · BMC"),
    inband: w("带内管理", "In-band"),
    storage_backend: w("存储私有后端", "Private storage back end"),
  })[p] ?? p;
function RuleEditor({
  rule,
  rows,
  domains,
  manageIPAM,
  cacheKey,
  set,
  remove,
  w,
}: {
  rule: Rule;
  rows: Row[];
  domains: S["CmdbAddressDomain"][];
  manageIPAM: boolean;
  cacheKey: unknown[];
  set: (p: Partial<Rule>) => void;
  remove: () => void;
  w: Words;
}) {
  const cache = useQueryClient();
  const [create, setCreate] = useState<"domain" | "prefix">();
  const [advanced, setAdvanced] = useState(
    !!(rule.source_cidr || rule.route_table || rule.rule_priority),
  );
  const prefixes = useInfiniteQuery({
    queryKey: [...cacheKey, "ipam-prefixes", rule.address_domain_id],
    enabled: !!rule.address_domain_id,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/ipam/prefixes", {
          signal,
          params: {
            query: {
              address_domain_id: rule.address_domain_id,
              limit: 100,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor ?? undefined,
  });
  const options = prefixes.data?.pages.flatMap((p) => p.items) ?? [];
  const planes = [
    ...new Set(rows.map((r) => r.port.plane).filter((v): v is string => !!v)),
  ].sort();
  const rails = [
    ...new Set(
      rows
        .filter((r) => !rule.plane || r.port.plane === rule.plane)
        .map((r) => r.port.rail)
        .filter((v): v is string => !!v),
    ),
  ].sort((a, b) => a.localeCompare(b, undefined, { numeric: true }));
  const count = rows.filter(
    (r) =>
      (!rule.plane || rule.plane === r.port.plane) &&
      (!rule.rail || rule.rail === r.port.rail),
  ).length;
  return (
    <div className="space-y-3 border-t py-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-sm font-medium">
          {rule.network_group || purposeLabel(rule.purpose, w)}
        </span>
        {!!planes.length && (
          <select
            className={selectStyle}
            aria-label={w("目标平面", "Target plane")}
            value={rule.plane ?? ""}
            onChange={(e) =>
              set({ plane: e.target.value || undefined, rail: undefined })
            }
          >
            <option value="">{w("所有平面", "All planes")}</option>
            {planes.map((p) => (
              <option key={p}>{p}</option>
            ))}
          </select>
        )}
        {!!rails.length && (
          <select
            className={selectStyle}
            aria-label="Rail"
            value={rule.rail ?? ""}
            onChange={(e) => set({ rail: e.target.value || undefined })}
          >
            <option value="">{w("所有 Rail", "All rails")}</option>
            {rails.map((r) => (
              <option key={r}>{r}</option>
            ))}
          </select>
        )}
        <span className="ms-auto text-xs text-muted-foreground">
          {count} {w("个接口", "interfaces")}
        </span>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={w("移除地址规则", "Remove address rule")}
          onClick={remove}
        >
          <Trash2 />
        </Button>
      </div>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        <label className="grid gap-1 text-sm">
          {w("地址域 / VRF", "Address domain / VRF")}
          <select
            className={selectStyle}
            value={rule.address_domain_id ?? ""}
            onChange={(e) =>
              set({
                address_domain_id: e.target.value || undefined,
                prefix_id: undefined,
              })
            }
          >
            <option value="">{w("选择地址域", "Select domain")}</option>
            {domains.map((d) => (
              <option key={d.address_domain_id} value={d.address_domain_id}>
                {d.name}
                {d.vrf_name ? " · " + d.vrf_name : ""}
              </option>
            ))}
          </select>
        </label>
        <label className="grid gap-1 text-sm">
          {w("分配前缀", "Source prefix")}
          <select
            className={selectStyle}
            value={rule.prefix_id ?? ""}
            disabled={!rule.address_domain_id}
            onChange={(e) => {
              const p = options.find((p) => p.prefix_id === e.target.value);
              set({
                prefix_id: e.target.value || undefined,
                gateway: p?.gateway_ip ?? undefined,
              });
            }}
          >
            <option value="">{w("选择前缀", "Select prefix")}</option>
            {options.map((p) => (
              <option key={p.prefix_id} value={p.prefix_id}>
                {p.prefix}
              </option>
            ))}
          </select>
        </label>
        <label className="grid gap-1 text-sm">
          {w("起始地址（可选）", "Starting address (optional)")}
          <Input
            className="font-mono"
            value={rule.start_address ?? ""}
            onChange={(e) =>
              set({ start_address: e.target.value || undefined })
            }
          />
        </label>
      </div>
      {manageIPAM && (
        <div className="flex flex-wrap gap-2">
          <Button variant="link" size="xs" onClick={() => setCreate("domain")}>
            {w("登记地址域", "Register address domain")}
          </Button>
          {rule.address_domain_id && (
            <Button
              variant="link"
              size="xs"
              onClick={() => setCreate("prefix")}
            >
              {w("登记前缀", "Register prefix")}
            </Button>
          )}
        </div>
      )}
      <Dialog
        open={!!create}
        onOpenChange={(open) => {
          if (!open) setCreate(undefined);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {create === "domain"
                ? w("登记地址域", "Register address domain")
                : w("登记前缀", "Register prefix")}
            </DialogTitle>
          </DialogHeader>
          {create === "domain" ? (
            <DomainForm
              done={async (d) => {
                set({
                  address_domain_id: d.address_domain_id,
                  prefix_id: undefined,
                  gateway: undefined,
                });
                setCreate(undefined);
                await Promise.all([
                  cache.invalidateQueries({
                    queryKey: [...cacheKey, "ipam-domains"],
                  }),
                  cache.invalidateQueries({ queryKey: ["cmdb"] }),
                ]);
              }}
            />
          ) : (
            create === "prefix" &&
            rule.address_domain_id && (
              <PrefixForm
                domainId={rule.address_domain_id}
                done={async (p) => {
                  set({
                    prefix_id: p.prefix_id,
                    gateway: p.gateway_ip || undefined,
                  });
                  setCreate(undefined);
                  await Promise.all([
                    cache.invalidateQueries({
                      queryKey: [
                        ...cacheKey,
                        "ipam-prefixes",
                        rule.address_domain_id,
                      ],
                    }),
                    cache.invalidateQueries({ queryKey: ["cmdb"] }),
                  ]);
                }}
              />
            )
          )}
        </DialogContent>
      </Dialog>
      <ErrorNotice error={prefixes.error} />
      {prefixes.hasNextPage && (
        <Button
          size="sm"
          variant="link"
          onClick={() => prefixes.fetchNextPage()}
        >
          {w("加载更多前缀", "Load more prefixes")}
        </Button>
      )}
      <div className="flex flex-wrap items-end gap-3">
        <label className="grid min-w-48 gap-1 text-xs text-muted-foreground">
          {w("网关（可选）", "Gateway (optional)")}
          <Input
            value={rule.gateway ?? ""}
            onChange={(e) => set({ gateway: e.target.value || undefined })}
          />
        </label>
        <Button
          variant="ghost"
          size="sm"
          aria-pressed={advanced}
          onClick={() => setAdvanced(!advanced)}
        >
          {w("源策略路由", "Source policy routing")}
        </Button>
      </div>
      {advanced && (
        <div className="grid gap-2 sm:grid-cols-3">
          {(["source_cidr", "route_table", "rule_priority"] as const).map(
            (field, i) => (
              <label
                key={field}
                className="grid gap-1 text-xs text-muted-foreground"
              >
                {
                  [
                    w("源网段", "Source CIDR"),
                    w("路由表", "Route table"),
                    w("规则优先级", "Rule priority"),
                  ][i]
                }
                <Input
                  type={i > 0 ? "number" : "text"}
                  value={rule[field] ?? ""}
                  onChange={(e) =>
                    set({
                      [field]: e.target.value
                        ? i > 0
                          ? Number(e.target.value)
                          : e.target.value
                        : undefined,
                    })
                  }
                />
              </label>
            ),
          )}
        </div>
      )}
    </div>
  );
}
export function NetworkParameters({
  group,
  groups,
  sources,
  allSources,
  readOnly,
  targets,
  scope,
  batch,
  cacheKey,
  patch,
  w,
}: {
  group: Group;
  groups: Group[];
  sources: Source[];
  allSources: Source[];
  readOnly: boolean;
  targets: Target[];
  scope: Scope;
  batch: S["ProvisionBatch"];
  cacheKey: unknown[];
  patch: (p: Partial<Group>) => void;
  w: Words;
}) {
  const writable =
    !readOnly && scope.permissions.includes("provision.plan.write");
  const [selected, setSelected] = useState("");
  const [af, setAF] = useState("IPv4");
  const [page, setPage] = useState(0);
  const [previewPage, setPreviewPage] = useState(0);
  const labels = useMemo(
    () => new Map(targets.map((t) => [t.target_id, t.display_name])),
    [targets],
  );
  const portsByConnection = useMemo(() => {
    const map = new Map<string, Port>();
    for (const target of allSources)
      for (const port of target.networks)
        map.set(target.target_id + "/" + port.connection_id, port);
    return map;
  }, [allSources]);
  const sourcesById = useMemo(
    () => new Map(sources.map((s) => [s.target_id, s])),
    [sources],
  );
  const releasedLinks = useMemo(() => {
    const map = new Map<string, NonNullable<Source["host_links"]>>();
    for (const target of sources)
      for (const link of target.host_links ?? []) {
        const id =
          link.bond_id && link.bond_owner_id === target.asset_id
            ? link.bond_id
            : link.connection_id;
        const k = target.target_id + "/" + id;
        const group = map.get(k);
        if (group) group.push(link);
        else map.set(k, [link]);
      }
    return map;
  }, [sources]);
  const sections = useMemo(() => {
    const m = new Map<string, Row[]>();
    for (const s of sources)
      for (const port of s.networks) {
        const key = ruleKey(port),
          row = {
            id: s.target_id,
            label: labels.get(s.target_id) ?? s.label ?? s.target_id,
            port,
          };
        const list = m.get(key);
        if (list) list.push(row);
        else m.set(key, [row]);
      }
    return m;
  }, [sources, labels]);
  const key = sections.has(selected) ? selected : sections.keys().next().value;
  const rows = key ? (sections.get(key) ?? []) : [];
  const port = rows[0]?.port;
  const domains = useInfiniteQuery({
    queryKey: [...cacheKey, "ipam-domains"],
    enabled: !!port,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/ipam/address-domains", {
          signal,
          params: {
            query: { project_id: scope.project, limit: 100, cursor: pageParam },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor ?? undefined,
  });
  const availableDomains = domains.data?.pages.flatMap((p) => p.items) ?? [];
  const rules = group.address_rules ?? [];
  const addrMap = useMemo(
    () =>
      new Map(
        group.addresses.map((a) => [
          [a.target_id, a.connection_id, familyOf(a.cidr)].join("/"),
          a,
        ]),
      ),
    [group.addresses],
  );
  const [editing, setEditing] = useState<Row>();
  const [address, setAddress] = useState("");
  const [routing, setRouting] = useState<
    Pick<
      Group["addresses"][number],
      "gateway" | "source_cidr" | "route_table" | "rule_priority"
    >
  >({});
  const [invalid, setInvalid] = useState("");
  const editable = rows.filter((r) => r.port.allow_address);
  const assigned = editable.filter(
    (r) =>
      r.port.published_cidrs.some((c) => familyOf(c) === af) ||
      addrMap.has([r.id, r.port.connection_id, af].join("/")),
  ).length;
  const preview = useMutation({
    mutationFn: ({
      groups: input,
      offset,
    }: {
      groups: Group[];
      offset: number;
    }) =>
      api
        .POST("/provision/batches/{batch_id}/workbench/addresses", {
          params: {
            path: { batch_id: batch.batch_id },
            query: { limit: 20, offset },
            header: csrfHeaders(),
          },
          body: { groups: input, action: "draft" },
        })
        .then(unwrap),
  });

  function show(p: number) {
    setPreviewPage(p);

    preview.mutate({ groups, offset: p * 20 });
  }
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold">
          {w("交接网络", "Released networks")}
        </h3>
        <ImplementationParameters
          input={{ cmdb_revision_id: batch.cmdb_revision_id }}
        />
      </div>
      <InstalledInterfaces
        sources={sources}
        targets={targets}
        batch={batch.batch_id}
        scope={scope}
        cacheKey={cacheKey}
        w={w}
      />
      {!port ? (
        <p className="text-sm text-muted-foreground">
          {w(
            "本组未交接主机网络接口。",
            "No host network interfaces were released for this group.",
          )}
        </p>
      ) : (
        <>
          <div className="flex flex-wrap gap-2">
            {[...sections].map(([k, entries]) => {
              const l = entries[0].port;
              return (
                <Button
                  variant={k === key ? "secondary" : "outline"}
                  size="sm"
                  key={k}
                  aria-pressed={k === key}
                  onClick={() => {
                    setSelected(k);
                    setPage(0);
                    setEditing(undefined);
                  }}
                >
                  <Cable />
                  {purposeLabel(l.purpose, w)}
                  {l.group && " · " + l.group}{" "}
                  <span className="font-mono text-xs">{entries.length}</span>
                </Button>
              );
            })}
          </div>
          {editable.length > 0 && (
            <section className="space-y-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-sm font-semibold">
                  {w("地址分配规则", "Address allocation rules")}
                </h3>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!editable.length || !writable}
                  onClick={() =>
                    patch({
                      address_rules: [
                        ...rules,
                        {
                          purpose: port.purpose,
                          network_group: port.group,
                          address_domain_id:
                            availableDomains.length === 1
                              ? availableDomains[0].address_domain_id
                              : undefined,
                        },
                      ],
                    })
                  }
                >
                  <Plus />
                  {w("新增规则", "Add rule")}
                </Button>
              </div>
              {!rules.some((r) => ruleKey(r) === key) && (
                <p className="text-sm text-muted-foreground">
                  {editable.length
                    ? w(
                        assigned === editable.length
                          ? "此网络已有逐机地址。"
                          : "可按网段、平面或 Rail 为未分配接口批量配址。",
                        assigned === editable.length
                          ? "Addresses are assigned for this network."
                          : "Allocate missing addresses by subnet, plane or rail.",
                      )
                    : w(
                        "此网络由其专用管理流程配置。",
                        "This network is configured through its own management plane.",
                      )}
                </p>
              )}
              {rules.map(
                (rule, i) =>
                  ruleKey(rule) === key && (
                    <fieldset key={i} disabled={!writable}>
                      <RuleEditor
                        rule={rule}
                        rows={editable}
                        domains={availableDomains}
                        manageIPAM={scope.permissions.includes(
                          "cmdb.ipam.manage",
                        )}
                        cacheKey={cacheKey}
                        set={(change) =>
                          patch({
                            address_rules: rules.map((r, j) =>
                              i === j ? { ...r, ...change } : r,
                            ),
                          })
                        }
                        remove={() =>
                          patch({
                            address_rules: rules.filter((_, j) => i !== j),
                          })
                        }
                        w={w}
                      />
                    </fieldset>
                  ),
              )}
              {domains.hasNextPage && (
                <Button
                  size="sm"
                  variant="link"
                  onClick={() => domains.fetchNextPage()}
                >
                  {w("更多地址域", "More address domains")}
                </Button>
              )}
              <ErrorNotice error={domains.error} />
            </section>
          )}
          <section className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-sm font-semibold">
                {w("逐机接口与固定地址", "Interfaces & fixed addresses")}
              </h3>
              <select
                className={selectStyle}
                aria-label={w("地址族", "Address family")}
                value={af}
                onChange={(e) => {
                  setAF(e.target.value);
                  setEditing(undefined);
                }}
              >
                <option>IPv4</option>
                <option>IPv6</option>
              </select>
            </div>
            <p className="text-xs text-muted-foreground">
              {[
                new Set(rows.map((r) => r.id)).size +
                  " " +
                  w("台服务器", "servers"),
                editable.length +
                  " " +
                  w("个可配地址接口", "addressable interfaces"),
                af +
                  " " +
                  w("已指定", "assigned") +
                  " " +
                  assigned +
                  " / " +
                  editable.length,
              ].join(" · ")}
            </p>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-sm">
                <thead className="text-xs text-muted-foreground">
                  <tr>
                    {[
                      w("服务器", "Server"),
                      w("接口", "Interface"),
                      "Plane / Rail",
                      w("地址 / CIDR", "Address / CIDR"),
                      "",
                    ].map((t, i) => (
                      <th className="py-2 pe-3 font-medium" key={i}>
                        {t}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {rows.slice(page * 12, page * 12 + 12).map((r) => {
                    const a = r.port;
                    const links =
                      releasedLinks.get(r.id + "/" + a.connection_id) ?? [];
                    const members = links
                      .map((l) => l.local_port_name)
                      .filter(Boolean);
                    const isBond = links.some(
                      (l) => l.bond_id === a.connection_id,
                    );
                    const linkFlags = new Set<string>();
                    for (const link of links) {
                      if (link.line_rate_bps)
                        linkFlags.add(
                          (link.line_rate_bps / 1e9).toLocaleString() + " Gb/s",
                        );
                      if (link.roce_version === 2) linkFlags.add("RoCEv2");
                      const priorities =
                        link.pfc_priorities ??
                        (link.pfc_priority == null ? [] : [link.pfc_priority]);
                      if (priorities.length)
                        linkFlags.add("PFC " + priorities.join(","));
                      if (link.ecn_enabled != null)
                        linkFlags.add(
                          "ECN " +
                            (link.ecn_enabled ? w("开", "on") : w("关", "off")),
                        );
                    }
                    const published = a.published_cidrs.filter(
                      (c) => familyOf(c) === af,
                    );
                    const fixed = addrMap.get(
                      [r.id, a.connection_id, af].join("/"),
                    );
                    return (
                      <tr key={r.id + "/" + a.connection_id}>
                        <td className="py-2 pe-3">{r.label}</td>
                        <td className="pe-3">
                          {isBond
                            ? "Bond · " + members.join(" + ")
                            : (a.port_name ?? "—")}
                          <small className="ms-1 text-muted-foreground">
                            {[
                              ...new Set(
                                [a.technology, ...linkFlags].filter(Boolean),
                              ),
                            ].join(" · ")}
                          </small>
                          {links.map(
                            (l) =>
                              l.local_port_id &&
                              sourcesById.has(r.id) && (
                                <PlanPortBinding
                                  key={l.connection_id}
                                  portId={l.local_port_id}
                                  source={sourcesById.get(r.id)!}
                                  choices={group.port_bindings ?? []}
                                  change={(port_bindings) =>
                                    patch({ port_bindings })
                                  }
                                  writable={writable}
                                  w={w}
                                />
                              ),
                          )}
                        </td>
                        <td className="pe-3 font-mono">
                          {[a.plane, a.rail].filter(Boolean).join(" / ") || "—"}
                        </td>
                        <td className="pe-3 font-mono">
                          {published.join(", ") || fixed?.cidr || "—"}
                        </td>
                        <td className="text-right">
                          {writable && !published.length && a.allow_address && (
                            <Button
                              variant="link"
                              size="sm"
                              onClick={() => {
                                setEditing(r);
                                setAddress(fixed?.cidr ?? "");
                                setRouting({
                                  gateway: fixed?.gateway,
                                  source_cidr: fixed?.source_cidr,
                                  route_table: fixed?.route_table,
                                  rule_priority: fixed?.rule_priority,
                                });
                                setInvalid("");
                              }}
                            >
                              {fixed ? w("修改", "Edit") : w("指定", "Set")}
                            </Button>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <PageControls
              page={page}
              size={12}
              total={rows.length}
              change={setPage}
              w={w}
            />
            {editing && (
              <div className="flex flex-wrap items-center gap-2 rounded-md border p-3 text-sm">
                <label className="grid gap-1">
                  {editing.label} ·{" "}
                  {editing.port.port_name || editing.port.rail} · {af}
                  <Input
                    className="font-mono"
                    aria-label="CIDR"
                    value={address}
                    onChange={(e) => setAddress(e.target.value)}
                  />
                </label>
                {(
                  [
                    "gateway",
                    "source_cidr",
                    "route_table",
                    "rule_priority",
                  ] as const
                ).map((field, i) => (
                  <label
                    key={field}
                    className="grid min-w-28 flex-1 gap-1 text-xs"
                  >
                    {
                      [
                        w("网关", "Gateway"),
                        w("源网段", "Source CIDR"),
                        w("路由表", "Route table"),
                        w("规则优先级", "Rule priority"),
                      ][i]
                    }
                    <Input
                      value={routing[field] ?? ""}
                      type={i > 1 ? "number" : "text"}
                      onChange={(e) =>
                        setRouting({
                          ...routing,
                          [field]: e.target.value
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
                    const cidr = address.trim();
                    if (
                      cidr &&
                      (!cidr.includes("/") || familyOf(cidr) !== af)
                    ) {
                      setInvalid(
                        w(
                          "请填写当前地址族的 CIDR。",
                          "Enter a CIDR in the selected address family.",
                        ),
                      );
                      return;
                    }
                    const retained = group.addresses.filter(
                      (a) =>
                        !(
                          a.target_id === editing.id &&
                          a.connection_id === editing.port.connection_id &&
                          familyOf(a.cidr) === af
                        ),
                    );
                    patch({
                      addresses: cidr
                        ? [
                            ...retained,
                            {
                              ...addrMap.get(
                                [
                                  editing.id,
                                  editing.port.connection_id,
                                  af,
                                ].join("/"),
                              ),
                              ...routing,
                              target_id: editing.id,
                              connection_id: editing.port.connection_id,
                              cidr,
                            },
                          ]
                        : retained,
                    });
                    setEditing(undefined);
                  }}
                >
                  {w("应用", "Apply")}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setEditing(undefined)}
                >
                  {w("取消", "Cancel")}
                </Button>
                {invalid && <span role="alert">{invalid}</span>}
              </div>
            )}
          </section>
          {!!groups.some(
            (g) =>
              g.address_rules?.length ||
              g.addresses.length ||
              allSources.some(
                (s) =>
                  g.target_ids.includes(s.target_id) &&
                  s.networks.some((n) => n.published_cidrs.length),
              ),
          ) && (
            <Button
              variant="outline"
              size="sm"
              disabled={preview.isPending}
              onClick={() => show(0)}
            >
              <Eye />
              {w("预览方案地址分配", "Preview plan addresses")}
            </Button>
          )}
          <ErrorNotice error={preview.error} />
          {preview.data && preview.variables?.groups === groups && (
            <section className="space-y-2 border-t pt-3" aria-live="polite">
              <h3 className="text-sm font-semibold">
                {w("本方案地址预览", "Plan address preview")} ·{" "}
                {preview.data.total}
              </h3>
              <div className="divide-y">
                {preview.data.allocations.map((a, i) => {
                  const net = portsByConnection.get(
                    a.target_id + "/" + a.connection_id,
                  );
                  return (
                    <div
                      key={i}
                      className="grid gap-1 py-2 text-sm sm:grid-cols-[1fr_1fr_1fr]"
                    >
                      <span>
                        {labels.get(a.target_id) ?? a.target_id}
                        <small className="block text-muted-foreground">
                          {net
                            ? [net.port_name, net.group, net.plane, net.rail]
                                .filter(Boolean)
                                .join(" · ")
                            : a.connection_id}
                        </small>
                      </span>
                      <span className="font-mono">
                        {a.cidr || "—"}
                        {a.cidr && !a.reason && (
                          <small className="block text-muted-foreground">
                            {[
                              a.route_table
                                ? w("路由表 ", "Table ") + a.route_table
                                : w("主路由表", "Main table"),
                              a.source_cidr,
                              a.rule_priority
                                ? w("优先级 ", "priority ") + a.rule_priority
                                : "",
                              a.gateway
                                ? w("网关 ", "gateway ") + a.gateway
                                : "",
                            ]
                              .filter(Boolean)
                              .join(" · ")}
                          </small>
                        )}
                      </span>
                      <span>{a.reason || a.status}</span>
                    </div>
                  );
                })}
              </div>
              <PageControls
                page={previewPage}
                size={20}
                total={preview.data.total}
                change={show}
                w={w}
              />
            </section>
          )}
        </>
      )}
    </div>
  );
}
