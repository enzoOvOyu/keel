import { useFabricBackgroundTask } from "./background";
import { usePreparationParameters } from "./Preparation";
import { useEffect, useId, useRef, useState } from "react";
import { useInfiniteQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Plus, ArrowLeft, Loader2, X } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { ErrorNotice } from "../admin/common";
import { AssetModelFilter } from "../cmdb/AssetListControls";
import { useRevisions, type Model } from "../cmdb/catalog-api";
import { publicationLabel, revisionChoiceOrder } from "../cmdb/catalog-version";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Textarea } from "@keel/ui/components/textarea";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
type S = components["schemas"];
type Config = S["FabricNetworkConfiguration"];
type Profile = S["FabricConfigProfile"];
type Domain = S["FabricConfigProfileWrite"]["domain"];
type W = (zh: string, en: string) => string;
const domainNames = {
  baseline: ["基础初始化", "Baseline"],
  port: ["端口配置", "Ports"],
  routing: ["Underlay / 路由", "Underlay / Routing"],
  roce: ["RoCE / 无损网络", "RoCE / Lossless"],
} satisfies Record<Domain, [string, string]>;
const words = (text: string) =>
  text
    .split(/[,\s]+/)
    .map((v) => v.trim())
    .filter(Boolean);
function Field({
  label,
  children,
}: {
  label: string;
  children: React.ReactElement<{ id?: string }>;
}) {
  const id = useId();
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <div>
        {/* The native/shared controls receive their own stable accessible name. */}
        {children.type === Input ? (
          <Input {...children.props} id={id} aria-label={label} />
        ) : (
          children
        )}
      </div>
    </div>
  );
}
export function TargetResult({
  target,
  state,
  w,
}: {
  target: S["FabricConfigTarget"];
  state: (s: string) => string;
  w: W;
}) {
  const [showAll, setShowAll] = useState(false);
  const changed = target.diff.filter((d) => d.status !== "unchanged").length;
  const visible =
    showAll || changed === 0
      ? target.diff
      : target.diff.filter((d) => d.status !== "unchanged");
  const groups = new Map<string, typeof visible>();
  for (const field of visible) {
    const section = field.path.split(".", 1)[0];
    const group = groups.get(section) || [];
    group.push(field);
    groups.set(section, group);
  }
  const fieldLabel = (path: string) => {
    const labels: Record<string, string> = {
      hostname: w("主机名", "Hostname"),
      timezone: w("时区", "Timezone"),
      dns_servers: "DNS",
      ntp_servers: "NTP",
      admin_state: w("管理状态", "Admin state"),
      speed: w("速率", "Speed"),
      fec: "FEC",
      mtu: "MTU",
      breakout: "Breakout",
      description: w("端口描述", "Port description"),
      bond_name: "LAG",
      addresses: w("接口地址", "Interface address"),
      gateway: w("网关", "Gateway"),
      interface_name: w("接口", "Interface"),
      purpose: w("用途", "Purpose"),
      vrf: "VRF",
      local_asn: w("本地 ASN", "Local ASN"),
      router_id: "Router ID",
      remote_asn: w("对端 ASN", "Remote ASN"),
      bfd: "BFD",
      bfd_profile: "BFD Profile",
      mode: "RoCE Mode",
      pfc_priorities: "PFC Priority",
      ecn_enabled: "ECN",
      ecn_min_bytes: w("ECN 最小阈值（字节）", "ECN min threshold (bytes)"),
      ecn_max_bytes: w("ECN 最大阈值（字节）", "ECN max threshold (bytes)"),
      traffic_mapping: w("流量类别映射", "Traffic class mapping"),
      buffer_pools: w("Buffer Pools", "Buffer pools"),
    };
    const parts = path.split(".");
    if (parts[0] === "ports") {
      const switching: Record<string, string> = {
        switchport: w("二层交换", "Layer 2 switching"),
        bridge_name: w("网桥", "Bridge"),
        mode: w("接入模式", "Switchport mode"),
        access_vlan: "Access VLAN",
        allowed_vlans: w("Tagged VLAN", "Tagged VLANs"),
        native_vlan: "Native VLAN",
      };
      const field =
        parts[2] === "switchport"
          ? switching[parts[3] || parts[2]] || switching.switchport
          : labels[parts[2]] || parts[2];
      return `${target.port_names?.[parts[1]] || w("端口", "Port")} · ${field}`;
    }
    if (parts[0] === "addressing" && parts.length >= 3) {
      const field = parts.findIndex(
        (part, index) =>
          index > 1 &&
          ["addresses", "gateway", "interface_name", "purpose", "vrf"].includes(
            part,
          ),
      );
      if (field > 0)
        return `${parts.slice(1, field).join(".")} · ${labels[parts[field]]}`;
    }
    if (path.startsWith("baseline.dns_servers."))
      return "DNS · " + path.slice(21);
    if (path.startsWith("baseline.ntp_servers."))
      return "NTP · " + path.slice(21);
    const key = path.slice(path.lastIndexOf(".") + 1);
    return labels[key] || path;
  };
  const value = (v: unknown) =>
    v === null || v === undefined
      ? "—"
      : Array.isArray(v)
        ? v.join(", ")
        : typeof v === "object"
          ? JSON.stringify(v)
          : String(v);
  const checkLabels: Record<
    S["FabricOperationalCheck"]["code"],
    [string, string]
  > = {
    ib_line_rate: ["IB 链路线速", "IB negotiated line rate"],
    port_link: ["物理端口链路", "Physical port link"],
    bgp_session: ["BGP 邻居会话", "BGP sessions"],
    roce_counters: ["RoCE 计数器回采", "RoCE counter collection"],
    switchport_vlan: ["端口 VLAN 核对", "Switchport VLAN verification"],
  };
  const checks = target.operational_checks || [];
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <header className="flex items-center justify-between gap-3 bg-muted/20 p-4">
        <h3 className="text-sm font-semibold">
          {w(
            "配置核对与运行证据",
            "Configuration verification and operational evidence",
          )}
        </h3>
        <Badge
          variant={
            ["failed", "conflict"].includes(target.status)
              ? "destructive"
              : "secondary"
          }
        >
          {state(target.status)}
        </Badge>
      </header>
      <div className="space-y-3 border-t p-4">
        {!target.message && !checks.length && !target.diff.length && (
          <p className="text-sm text-muted-foreground">
            {w(
              "暂无配置核对或运行证据。",
              "No configuration verification or operational evidence yet.",
            )}
          </p>
        )}
        {target.message && (
          <p className="rounded-lg bg-muted/50 p-3 text-sm">{target.message}</p>
        )}
        {checks.length > 0 && (
          <section
            aria-label={w("运行证据", "Operational evidence")}
            className="space-y-2"
          >
            <h4 className="text-sm font-medium">
              {w("运行证据", "Operational evidence")}
            </h4>
            <ul className="grid gap-2 lg:grid-cols-2">
              {checks.map((check) => (
                <li
                  key={check.code}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-lg border px-3 py-2 text-sm"
                >
                  <span>{w(...checkLabels[check.code])}</span>
                  <Badge
                    variant={
                      check.status === "attention" ? "destructive" : "outline"
                    }
                  >
                    {check.status === "not_collected"
                      ? w("待回采", "Pending collection")
                      : check.status === "attention"
                        ? w("需排查", "Needs attention")
                        : check.code === "roce_counters"
                          ? w("已读取", "Collected")
                          : w("正常", "OK")}
                    {check.checked > 0 && ` · ${check.passed}/${check.checked}`}
                  </Badge>
                </li>
              ))}
            </ul>
          </section>
        )}
        {target.diff.length > 0 && (
          <div>
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <h4 className="text-sm font-medium">
                {w("目标与回采对照", "Target and readback comparison")}
                <span className="ml-2 text-xs font-normal text-muted-foreground">
                  {changed
                    ? `${changed} ${w("项需核查", "to review")}`
                    : `${target.diff.length} ${w("项一致", "matched")}`}
                </span>
              </h4>
              {changed > 0 && changed < target.diff.length && (
                <Button
                  size="sm"
                  variant="ghost"
                  aria-pressed={showAll}
                  onClick={() => setShowAll(!showAll)}
                >
                  {showAll
                    ? w("只看需核查", "Show changes")
                    : w("查看全部配置", "Show all settings")}
                </Button>
              )}
            </div>
            <div className="max-h-[27rem] overflow-auto rounded-lg border">
              <Table>
                <TableHeader className="sticky top-0 z-10 bg-card">
                  <TableRow>
                    <TableHead>{w("配置项", "Setting")}</TableHead>
                    <TableHead>{w("回采值", "Collected value")}</TableHead>
                    {changed > 0 && (
                      <>
                        <TableHead>{w("目标", "Target")}</TableHead>
                        <TableHead>{w("核查结果", "Review result")}</TableHead>
                      </>
                    )}
                  </TableRow>
                </TableHeader>
                {[...groups].map(([section, fields]) => (
                  <TableBody key={section}>
                    <TableRow className="bg-muted/35 hover:bg-muted/35">
                      <TableCell
                        className="py-2 text-xs font-semibold"
                        colSpan={changed > 0 ? 4 : 2}
                      >
                        {section === "addressing"
                          ? w("接口与地址", "Interfaces & addressing")
                          : section === "ports"
                            ? w(...domainNames.port)
                            : section === "baseline" ||
                                section === "routing" ||
                                section === "roce"
                              ? w(...domainNames[section])
                              : w("其他配置", "Other settings")}
                      </TableCell>
                    </TableRow>
                    {fields.map((d) => (
                      <TableRow key={d.path}>
                        <TableCell className="py-2 text-sm">
                          {fieldLabel(d.path)}
                        </TableCell>
                        <TableCell className="py-2 font-mono text-xs">
                          {value(d.current)}
                        </TableCell>
                        {changed > 0 && (
                          <>
                            <TableCell className="py-2 font-mono text-xs">
                              {value(d.target)}
                            </TableCell>
                            <TableCell className="py-2">
                              <Badge variant="outline">
                                {d.status === "unchanged"
                                  ? w("一致", "Matches")
                                  : d.status === "not_collected"
                                    ? w("尚未采集", "Not collected")
                                    : w("需要调整", "Change")}
                              </Badge>
                            </TableCell>
                          </>
                        )}
                      </TableRow>
                    ))}
                  </TableBody>
                ))}
              </Table>
            </div>
          </div>
        )}
      </div>
    </section>
  );
}
export function ProfileForm({
  initial,
  w,
  onSaved,
}: {
  initial?: Profile;
  w: W;
  onSaved: () => void;
}) {
  const { i18n } = useTranslation();
  const [name, setName] = useState(initial?.name || "");
  const [domain, setDomain] = useState<Domain>(initial?.domain || "baseline");
  const [adapter, setAdapter] = useState<
    S["FabricConfigProfileWrite"]["adapter"]
  >(initial?.adapter || "cumulus-nvue-5.16.v1");
  const [prefix, setPrefix] = useState(initial?.nos_version_prefix || "5.16");
  const [note, setNote] = useState("");
  const [roles, setRoles] = useState(initial?.roles.join(", ") || "");
  const [models, setModels] = useState(initial?.model_revision_ids || []);
  const [target, setTarget] = useState<Config>(
    initial?.target || { baseline: {} },
  );
  const [defaults, setDefaults] = useState<S["FabricPortSettings"]>(
    initial?.port_defaults || {},
  );
  const [pickModel, setPickModel] = useState<Model | null>(null);
  const [browse, setBrowse] = useState(false);
  const revisions = useRevisions(pickModel?.model_id, true);
  const save = useMutation({
    mutationFn: () => {
      const body: S["FabricConfigProfileWrite"] = {
        name,
        domain,
        adapter,
        nos_version_prefix: prefix,
        model_revision_ids: models,
        roles: words(roles),
        target: domain === "port" ? { ports: [] } : target,
        change_note: note,
        expected_revision: initial?.revision || 0,
        ...(domain === "port" ? { port_defaults: defaults } : {}),
      };
      return (
        initial
          ? api.PUT("/fabric/configuration/profiles/{profile_id}", {
              params: {
                path: { profile_id: initial.profile_id },
                header: csrfHeaders(),
              },
              body,
            })
          : api.POST("/fabric/configuration/profiles", {
              params: { header: csrfHeaders() },
              body,
            })
      ).then(unwrap);
    },
    onSuccess: onSaved,
  });
  return (
    <div className="mt-6 space-y-5">
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={w("策略名称", "Profile name")}>
          <Input value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <div className="space-y-2">
          <Label>{w("配置类型", "Domain")}</Label>
          <Select
            value={domain}
            disabled={!!initial}
            onValueChange={(v) => {
              setDomain(v as Domain);
              setTarget(
                v === "baseline"
                  ? { baseline: {} }
                  : v === "routing"
                    ? {
                        routing: {
                          vrf: "default",
                          local_asn: 0,
                          router_id: "",
                          peers: [],
                        },
                      }
                    : v === "roce"
                      ? { roce: { mode: "lossless" } }
                      : { ports: [] },
              );
            }}
          >
            <SelectTrigger aria-label={w("配置类型", "Domain")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {(Object.keys(domainNames) as Domain[])
                .filter(
                  (d) =>
                    adapter === "cumulus-nvue-5.16.v1" ||
                    d === "baseline" ||
                    d === "port",
                )
                .map((d) => (
                  <SelectItem key={d} value={d}>
                    {w(...domainNames[d])}
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
        </div>
        <Field label={w("设备适配器", "Device adapter")}>
          <Select
            value={adapter}
            disabled={!!initial}
            onValueChange={(value) => {
              const next = value as typeof adapter;
              setAdapter(next);
              setPrefix(
                next === "cisco-nxos-10.4.v1"
                  ? "10.4"
                  : next === "nvidia-mlnxos-3.12.v1"
                    ? "3.12"
                    : "5.16",
              );
              if (
                next !== "cumulus-nvue-5.16.v1" &&
                domain !== "baseline" &&
                domain !== "port"
              ) {
                setDomain("baseline");
                setTarget({ baseline: {} });
              }
            }}
          >
            <SelectTrigger aria-label={w("设备适配器", "Device adapter")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="cumulus-nvue-5.16.v1">
                NVIDIA Cumulus 5.16
              </SelectItem>
              <SelectItem value="cisco-nxos-10.4.v1">
                Cisco NX-OS 10.4
              </SelectItem>
              <SelectItem value="nvidia-mlnxos-3.12.v1">
                NVIDIA MLNX-OS 3.12
              </SelectItem>
            </SelectContent>
          </Select>
        </Field>
        <Field label={w("适用 NOS 版本前缀", "NOS version prefix")}>
          <Input
            value={prefix}
            onChange={(e) => setPrefix(e.target.value)}
            placeholder="5.16"
          />
        </Field>
        <Field label={w("适用角色（选填）", "Roles (optional)")}>
          <Input
            value={roles}
            onChange={(e) => setRoles(e.target.value)}
            placeholder="leaf, spine"
          />
        </Field>
      </div>
      <section className="space-y-3 rounded-lg border p-4">
        <div className="flex items-center justify-between">
          <Label>
            {w("适用型号配置", "Applicable model revisions")}
            {domain === "roce" ? " *" : ""}
          </Label>
          <Button variant="ghost" size="sm" onClick={() => setBrowse(!browse)}>
            <Plus className="size-3.5" />
            {w("从型号库选择", "Choose from catalog")}
          </Button>
        </div>
        <div className="flex flex-wrap gap-2">
          {models.map((id) => (
            <Badge key={id} variant="outline">
              {id.slice(0, 8)}
              <button
                className="ml-2 rounded hover:bg-muted"
                aria-label={w("移除型号配置", "Remove model revision")}
                onClick={() => setModels((p) => p.filter((x) => x !== id))}
              >
                <X className="size-3" />
              </button>
            </Badge>
          ))}
        </div>
        {browse && (
          <div className="space-y-3">
            {!pickModel ? (
              <AssetModelFilter
                assetType="switch"
                publishedOnly
                onSelect={setPickModel}
              />
            ) : (
              <>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setPickModel(null)}
                >
                  <ArrowLeft className="size-3" />
                  {pickModel.model_name}
                </Button>
                <ErrorNotice error={revisions.error} />
                {revisions.data?.pages
                  .flatMap((p) => p.items)
                  .sort(revisionChoiceOrder)
                  .map((r) => (
                    <label
                      key={r.model_revision_id}
                      className="flex cursor-pointer items-center gap-3 rounded-md p-2 text-sm hover:bg-muted"
                    >
                      <Checkbox
                        checked={models.includes(r.model_revision_id)}
                        onCheckedChange={(checked) =>
                          setModels((p) =>
                            checked
                              ? [...new Set([...p, r.model_revision_id])]
                              : p.filter((id) => id !== r.model_revision_id),
                          )
                        }
                      />
                      {pickModel.model_name} ·{" "}
                      {publicationLabel(r, i18n.language)}
                      {r.specification.infrastructure?.switch_asic && (
                        <span className="ml-auto text-xs text-muted-foreground">
                          {r.specification.infrastructure.switch_asic}
                        </span>
                      )}
                    </label>
                  ))}
                {revisions.hasNextPage && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => void revisions.fetchNextPage()}
                  >
                    {w("更多版本", "More revisions")}
                  </Button>
                )}
              </>
            )}
          </div>
        )}
      </section>
      <ConfigurationFields
        domain={domain}
        target={target}
        setTarget={setTarget}
        defaults={defaults}
        setDefaults={setDefaults}
        w={w}
      />
      <div className="space-y-2">
        <Label htmlFor="fabric-profile-note">
          {w("变更说明", "Change note")}
        </Label>
        <Textarea
          id="fabric-profile-note"
          value={note}
          onChange={(e) => setNote(e.target.value)}
        />
      </div>
      <ErrorNotice error={save.error} />
      <Button
        className="w-full"
        disabled={
          save.isPending ||
          !name.trim() ||
          !note.trim() ||
          (domain === "roce" && !models.length)
        }
        onClick={() => save.mutate()}
      >
        {save.isPending && <Loader2 className="size-4 animate-spin" />}
        {w("保存草稿版本", "Save draft revision")}
      </Button>
    </div>
  );
}
export function ConfigurationFields({
  domain,
  target,
  setTarget,
  defaults = {},
  setDefaults,
  hideHostname = false,
  w,
}: {
  domain: Domain;
  target: Config;
  setTarget: (value: Config) => void;
  defaults?: S["FabricPortSettings"];
  setDefaults: (value: S["FabricPortSettings"]) => void;
  hideHostname?: boolean;
  w: W;
}) {
  const baseline = target.baseline || {};
  const routing = target.routing || {
    vrf: "default",
    local_asn: 0,
    router_id: "",
    peers: [],
  };
  const roce = target.roce || { mode: "lossless" };
  return (
    <div className="space-y-4">
      {domain === "baseline" && (
        <div className="grid gap-4 sm:grid-cols-2">
          {!hideHostname && (
            <Field
              label={w(
                "主机名（可按设备覆盖）",
                "Hostname (per-device override available)",
              )}
            >
              <Input
                value={baseline.hostname || ""}
                onChange={(e) =>
                  setTarget({
                    baseline: {
                      ...baseline,
                      hostname: e.target.value || undefined,
                    },
                  })
                }
              />
            </Field>
          )}

          <Field label={w("DNS 服务器", "DNS servers")}>
            <Input
              value={baseline.dns_servers?.join(", ") || ""}
              onChange={(e) =>
                setTarget({
                  baseline: { ...baseline, dns_servers: words(e.target.value) },
                })
              }
              placeholder="192.0.2.53"
            />
          </Field>
          <Field label={w("NTP 服务器", "NTP servers")}>
            <Input
              value={baseline.ntp_servers?.join(", ") || ""}
              onChange={(e) =>
                setTarget({
                  baseline: { ...baseline, ntp_servers: words(e.target.value) },
                })
              }
            />
          </Field>
        </div>
      )}
      {domain === "baseline" && (
        <details className="rounded-lg border px-4 py-3">
          <summary className="cursor-pointer text-sm">
            {w("其他基础参数", "Other baseline settings")}
          </summary>
          <div className="mt-3">
            {" "}
            <Field label={w("时区", "Timezone")}>
              <Input
                value={baseline.timezone || ""}
                onChange={(e) =>
                  setTarget({
                    baseline: {
                      ...baseline,
                      timezone: e.target.value || undefined,
                    },
                  })
                }
                placeholder="Asia/Shanghai"
              />
            </Field>
          </div>
        </details>
      )}
      {domain === "port" && (
        <PortSettings value={defaults} onChange={setDefaults} w={w} />
      )}
      {domain === "routing" && (
        <div className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="VRF">
              <Input
                value={routing.vrf}
                onChange={(e) =>
                  setTarget({ routing: { ...routing, vrf: e.target.value } })
                }
              />
            </Field>
            <Field label={w("本地 ASN", "Local ASN")}>
              <Input
                type="number"
                value={routing.local_asn || ""}
                onChange={(e) =>
                  setTarget({
                    routing: { ...routing, local_asn: Number(e.target.value) },
                  })
                }
              />
            </Field>
            <Field label="Router ID">
              <Input
                value={routing.router_id}
                onChange={(e) =>
                  setTarget({
                    routing: { ...routing, router_id: e.target.value },
                  })
                }
                placeholder="192.0.2.1"
              />
            </Field>
            <Field label={w("ECMP 路径数（选填）", "ECMP paths (optional)")}>
              <Input
                type="number"
                value={routing.ecmp_paths || ""}
                onChange={(e) =>
                  setTarget({
                    routing: {
                      ...routing,
                      ecmp_paths: e.target.value
                        ? Number(e.target.value)
                        : undefined,
                    },
                  })
                }
              />
            </Field>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            {(["ipv4", "ipv6"] as const).map((family) => {
              const label = family === "ipv4" ? "IPv4" : "IPv6";
              const state = `${family}_unicast_enabled` as const;
              const prefixes = `advertised_${family}_prefixes` as const;
              const value = routing[prefixes]?.join("\n") || "";
              return (
                <section className="space-y-3" key={family}>
                  <Field label={w(`${label} 单播`, `${label} unicast`)}>
                    <Select
                      value={
                        routing[state] === undefined
                          ? "preserve"
                          : String(routing[state])
                      }
                      onValueChange={(v) =>
                        setTarget({
                          routing: {
                            ...routing,
                            [state]:
                              v === "preserve" ? undefined : v === "true",
                          },
                        })
                      }
                    >
                      <SelectTrigger
                        aria-label={w(`${label} 单播`, `${label} unicast`)}
                      >
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="preserve">
                          {w("沿用设备配置", "Use device setting")}
                        </SelectItem>
                        <SelectItem value="true">
                          {w("启用", "Enabled")}
                        </SelectItem>
                        <SelectItem value="false">
                          {w("禁用", "Disabled")}
                        </SelectItem>
                      </SelectContent>
                    </Select>
                  </Field>
                  <Field
                    label={w(
                      `${label} 宣告前缀`,
                      `${label} advertised prefixes`,
                    )}
                  >
                    <Textarea
                      aria-label={w(
                        `${label} 宣告前缀`,
                        `${label} advertised prefixes`,
                      )}
                      rows={2}
                      key={value}
                      defaultValue={value}
                      placeholder={
                        family === "ipv4" ? "192.0.2.0/24" : "2001:db8::/48"
                      }
                      onBlur={(event) => {
                        const entries = event.target.value
                          .trim()
                          .split(/[\s,;，；]+/)
                          .filter(Boolean);
                        if (entries.join("\n") !== value)
                          setTarget({
                            routing: {
                              ...routing,
                              [prefixes]: entries.length ? entries : undefined,
                            },
                          });
                      }}
                    />
                  </Field>
                </section>
              );
            })}
          </div>
          <div className="space-y-3 rounded-lg border p-3">
            <div className="flex items-center justify-between">
              <Label>{w("BFD 配置（选填）", "BFD profiles (optional)")}</Label>
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  setTarget({
                    routing: {
                      ...routing,
                      bfd_profiles: [
                        ...(routing.bfd_profiles || []),
                        {
                          name: "",
                          detect_multiplier: 3,
                          min_tx_interval_ms: 300,
                          min_rx_interval_ms: 300,
                        },
                      ],
                    },
                  })
                }
              >
                {w("新增 BFD 配置", "Add BFD profile")}
              </Button>
            </div>
            {(routing.bfd_profiles || []).map((profile, index) => (
              <div key={index} className="grid gap-3 sm:grid-cols-2">
                {(
                  [
                    ["name", w("配置名称", "Profile name")],
                    ["detect_multiplier", w("检测倍数", "Detect multiplier")],
                    [
                      "min_tx_interval_ms",
                      w("发送间隔（ms）", "Transmit interval (ms)"),
                    ],
                    [
                      "min_rx_interval_ms",
                      w("接收间隔（ms）", "Receive interval (ms)"),
                    ],
                  ] as const
                ).map(([key, label]) => (
                  <Field key={key} label={label}>
                    <Input
                      type={key === "name" ? "text" : "number"}
                      value={profile[key]}
                      onChange={(e) =>
                        setTarget({
                          routing: {
                            ...routing,
                            bfd_profiles: routing.bfd_profiles!.map(
                              (item, i) =>
                                i === index
                                  ? {
                                      ...item,
                                      [key]:
                                        key === "name"
                                          ? e.target.value
                                          : Number(e.target.value),
                                    }
                                  : item,
                            ),
                          },
                        })
                      }
                    />
                  </Field>
                ))}
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    setTarget({
                      routing: {
                        ...routing,
                        bfd_profiles: routing.bfd_profiles!.filter(
                          (_, i) => i !== index,
                        ),
                      },
                    })
                  }
                >
                  {w("移除此配置", "Remove profile")}
                </Button>
              </div>
            ))}
          </div>
          <div className="flex items-center justify-between">
            <Label>{w("明确的 BGP 邻居", "Explicit BGP peers")}</Label>
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                setTarget({
                  routing: {
                    ...routing,
                    peers: [...routing.peers, { peer: "", remote_asn: 0 }],
                  },
                })
              }
            >
              <Plus className="size-3.5" />
              {w("新增邻居", "Add peer")}
            </Button>
          </div>
          {routing.peers.map((peer, index) => (
            <div
              key={index}
              className="grid gap-3 rounded-lg border p-3 sm:grid-cols-2"
            >
              <Input
                aria-label={w("邻居地址或接口", "Peer address or interface")}
                placeholder={w(
                  "邻居 IP 或 unnumbered 接口",
                  "Peer IP or unnumbered interface",
                )}
                value={peer.peer}
                onChange={(e) =>
                  setTarget({
                    routing: {
                      ...routing,
                      peers: routing.peers.map((v, i) =>
                        i === index ? { ...v, peer: e.target.value } : v,
                      ),
                    },
                  })
                }
              />
              <Input
                aria-label={w("对端 ASN", "Remote ASN")}
                placeholder="Remote ASN"
                type="number"
                value={peer.remote_asn || ""}
                onChange={(e) =>
                  setTarget({
                    routing: {
                      ...routing,
                      peers: routing.peers.map((v, i) =>
                        i === index
                          ? { ...v, remote_asn: Number(e.target.value) }
                          : v,
                      ),
                    },
                  })
                }
              />
              <Input
                aria-label="BFD Profile"
                placeholder={w(
                  "BFD Profile（选填，必须现场已存在）",
                  "BFD profile (optional; must exist on device)",
                )}
                value={peer.bfd_profile || ""}
                onChange={(e) =>
                  setTarget({
                    routing: {
                      ...routing,
                      peers: routing.peers.map((v, i) =>
                        i === index
                          ? {
                              ...v,
                              bfd_profile: e.target.value || undefined,
                              bfd: e.target.value ? true : undefined,
                            }
                          : v,
                      ),
                    },
                  })
                }
              />
              <Button
                size="sm"
                variant="ghost"
                onClick={() =>
                  setTarget({
                    routing: {
                      ...routing,
                      peers: routing.peers.filter((_, i) => i !== index),
                    },
                  })
                }
              >
                {w("移除邻居", "Remove peer")}
              </Button>
            </div>
          ))}
        </div>
      )}
      {domain === "roce" && (
        <div className="space-y-4 rounded-lg border p-4">
          <Label>RoCE Mode</Label>
          <Select
            value={roce.mode}
            onValueChange={(v) =>
              setTarget({
                roce: {
                  ...roce,
                  mode: v as NonNullable<Config["roce"]>["mode"],
                },
              })
            }
          >
            <SelectTrigger aria-label="RoCE mode">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="lossless">Lossless · PFC + ECN</SelectItem>
              <SelectItem value="lossless-single-ipool">
                Lossless · Single shared ingress pool
              </SelectItem>
              <SelectItem value="lossy">Lossy · ECN</SelectItem>
            </SelectContent>
          </Select>
          <p className="text-xs leading-5 text-muted-foreground">
            {w(
              "由 NVUE 按型号 ASIC 生成配置；核查实际 PFC、ECN、队列映射和 Buffer，不把模式启用等同于端到端性能通过。",
              "NVUE derives configuration for the model ASIC. Verify actual PFC, ECN, queue mappings and buffers; mode enablement is not end-to-end performance acceptance.",
            )}
          </p>
        </div>
      )}
    </div>
  );
}
function PortSettings({
  value,
  onChange,
  w,
}: {
  value: S["FabricPortSettings"];
  onChange: (v: S["FabricPortSettings"]) => void;
  w: W;
}) {
  const pick = (
    key: "admin_state" | "speed" | "fec" | "breakout",
    choices: string[],
    label: string,
  ) => (
    <div className="space-y-2">
      <Label>{label}</Label>
      <Select
        value={value[key] || "keep"}
        onValueChange={(v) =>
          onChange({ ...value, [key]: v === "keep" ? undefined : v })
        }
      >
        <SelectTrigger aria-label={label}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="keep">{w("保持原值", "Keep existing")}</SelectItem>
          {choices.map((v) => (
            <SelectItem key={v} value={v}>
              {v}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      {pick("admin_state", ["up", "down"], w("管理状态", "Admin state"))}
      {pick(
        "speed",
        [
          "auto",
          "1G",
          "10G",
          "25G",
          "40G",
          "50G",
          "100G",
          "200G",
          "400G",
          "800G",
        ],
        w("端口速率", "Port speed"),
      )}
      {pick("fec", ["auto", "off", "rs", "baser"], "FEC")}
      {pick("breakout", ["disabled", "2x", "4x", "8x"], "Breakout")}
      <Field label="MTU">
        <Input
          type="number"
          min={576}
          max={9216}
          value={value.mtu || ""}
          onChange={(e) =>
            onChange({
              ...value,
              mtu: e.target.value ? Number(e.target.value) : undefined,
            })
          }
        />
      </Field>
      <Field label={w("接口描述", "Interface description")}>
        <Input
          value={value.description || ""}
          onChange={(e) =>
            onChange({ ...value, description: e.target.value || undefined })
          }
        />
      </Field>
    </div>
  );
}
export function PrepareChange({
  compact = false,
  profile,
  planRevision,
  workspace,
  selected,
  devices,
  queryKey,
  w,
  onCreated,
}: {
  compact?: boolean;
  profile: Profile;
  planRevision: number;
  workspace: S["FabricWorkspace"];
  selected: string[];
  devices: S["CmdbAsset"][];
  w: W;
  onCreated: (id: string) => void;
  queryKey: unknown[];
}) {
  const prepared = usePreparationParameters(workspace, selected, queryKey);
  const connection = (id: string) =>
    connections[id] ?? {
      host: prepared.data?.[id]?.management_host || "",
      username: prepared.data?.[id]?.ssh_username || "cumulus",
      port: prepared.data?.[id]?.ssh_port ?? 22,
      portIds: [] as string[],
    };
  const [expanded, setExpanded] = useState(!compact);
  const [page, setPage] = useState(0);
  const [secret, setSecret] = useState("");
  const [connections, setConnections] = useState<
    Record<
      string,
      {
        host: string;
        port: number;
        username: string;
        hostname?: string;
        portIds: string[];
      }
    >
  >({});
  const [portsFor, setPortsFor] = useState("");
  const [draftIds, setDraftIds] = useState<string[]>([]);
  const ports = useInfiniteQuery({
    queryKey: [
      ...queryKey,
      "configuration-port-selection",
      portsFor,
      "observed",
    ],
    enabled: !!portsFor,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/assets/{assetId}/ports", {
          signal,
          params: {
            path: { assetId: portsFor },
            query: { fact_state: "observed", cursor: pageParam, limit: 50 },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const update = (id: string, v: Partial<(typeof connections)[string]>) =>
    setConnections((p) => ({
      ...p,
      [id]: {
        ...(p[id] ?? connection(id)),
        ...v,
      },
    }));
  const background = useFabricBackgroundTask(
    "configuration_preview",
    workspace,
    queryKey,
    (task) => {
      const input = task.request?.configuration;
      return (
        input?.profile_id === profile.profile_id &&
        input.profile_revision === profile.revision &&
        JSON.stringify(input.targets.map((t) => t.asset_id).sort()) ===
          JSON.stringify([...selected].sort())
      );
    },
  );
  const requestedFrom = useRef<string | null>(null);
  useEffect(() => {
    const task = background.task;
    if (
      requestedFrom.current !== null &&
      task?.changeset_id &&
      task.task_id !== requestedFrom.current
    ) {
      requestedFrom.current = null;
      onCreated(task.changeset_id);
    }
  }, [background.task, onCreated]);
  const create = {
    isPending: background.running,
    error: background.error,
    mutate: () =>
      background.start({
        configuration: {
          profile_id: profile.profile_id,
          profile_revision: profile.revision,
          workspace_revision: workspace.revision,
          plan_revision: planRevision,
          ssh_private_key_secret: secret,
          targets: selected.map((id) => ({
            asset_id: id,
            host: connection(id).host,
            port: connection(id).port,
            username: connection(id).username,
            ...(profile.domain === "port"
              ? { port_ids: connections[id]?.portIds || [] }
              : {}),
            ...(profile.domain === "baseline" && connections[id]?.hostname
              ? {
                  configuration: {
                    baseline: {
                      ...profile.target.baseline,
                      hostname: connections[id].hostname,
                    },
                  },
                }
              : {}),
          })),
        },
      }),
  };
  const name = (id: string) =>
    devices.find((d) => d.ci_id === id)?.display_name ||
    prepared.data?.[id]?.display_name ||
    id;
  return (
    <div className="mt-6 space-y-5">
      {!selected.length ? (
        <div className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
          {w(
            "请先在实施设备中选择目标设备。",
            "Select target devices in Implementation first.",
          )}
        </div>
      ) : (
        <>
          <ErrorNotice error={prepared.error} />
          {(!compact ||
            profile.domain === "port" ||
            profile.domain === "baseline") && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => setExpanded(!expanded)}
            >
              {expanded
                ? w("收起设备参数", "Collapse device settings")
                : profile.domain === "port"
                  ? w(
                      "选择应用策略的设备端口",
                      "Select device ports for this policy",
                    )
                  : w("按设备补充主机名", "Set device hostnames")}
            </Button>
          )}
          {expanded && (
            <>
              {!compact && (
                <Field
                  label={w(
                    "部署凭据引用（执行前填写）",
                    "Credential reference (before execution)",
                  )}
                >
                  <Input
                    value={secret}
                    onChange={(e) => setSecret(e.target.value)}
                  />
                </Field>
              )}
              <div className="space-y-4">
                {selected.slice(page * 40, page * 40 + 40).map((id) => (
                  <div key={id} className="space-y-3 rounded-lg border p-4">
                    <h4 className="font-medium">{name(id)}</h4>
                    {!compact && (
                      <div className="grid gap-3 sm:grid-cols-[1fr_90px_130px]">
                        <Input
                          aria-label={w("管理地址", "Management host")}
                          placeholder={w(
                            "管理 IP 或 DNS",
                            "Management IP or DNS",
                          )}
                          value={connection(id).host}
                          onChange={(e) => update(id, { host: e.target.value })}
                        />
                        <Input
                          aria-label="SSH port"
                          type="number"
                          value={connection(id).port}
                          onChange={(e) =>
                            update(id, { port: Number(e.target.value) })
                          }
                        />
                        <Input
                          aria-label="SSH username"
                          value={connection(id).username}
                          onChange={(e) =>
                            update(id, { username: e.target.value })
                          }
                        />
                      </div>
                    )}
                    {profile.domain === "baseline" && (
                      <Input
                        aria-label={w(
                          "本设备主机名覆盖",
                          "Device hostname override",
                        )}
                        placeholder={w(
                          "本设备主机名（选填）",
                          "Device hostname override (optional)",
                        )}
                        value={connections[id]?.hostname || ""}
                        onChange={(e) =>
                          update(id, { hostname: e.target.value })
                        }
                      />
                    )}{" "}
                    {profile.domain === "port" && (
                      <>
                        <Button
                          size="sm"
                          variant="outline"
                          onClick={() => {
                            setPortsFor(portsFor === id ? "" : id);
                            setDraftIds(connections[id]?.portIds || []);
                          }}
                        >
                          {w("选择登记端口", "Select registered ports")} ·{" "}
                          {connections[id]?.portIds.length || 0}
                        </Button>
                        {portsFor === id && (
                          <div className="space-y-3 rounded-md bg-muted/30 p-3">
                            <ErrorNotice error={ports.error} />
                            <div className="max-h-52 space-y-1 overflow-auto">
                              {ports.data?.pages
                                .flatMap((p) => p.items)
                                .map((port) => (
                                  <label
                                    key={port.ci_id}
                                    className="flex items-center gap-3 rounded px-2 py-1.5 text-sm hover:bg-muted"
                                  >
                                    <Checkbox
                                      checked={draftIds.includes(port.ci_id)}
                                      onCheckedChange={(checked) =>
                                        setDraftIds((p) =>
                                          checked
                                            ? [...p, port.ci_id]
                                            : p.filter(
                                                (id) => id !== port.ci_id,
                                              ),
                                        )
                                      }
                                    />
                                    {port.name}
                                    <span className="ml-auto text-xs text-muted-foreground">
                                      {port.port_kind}
                                    </span>
                                  </label>
                                ))}
                            </div>
                            <div className="flex justify-between">
                              {ports.hasNextPage ? (
                                <Button
                                  variant="ghost"
                                  size="sm"
                                  onClick={() => void ports.fetchNextPage()}
                                >
                                  {w("更多端口", "More ports")}
                                </Button>
                              ) : (
                                <span />
                              )}
                              <Button
                                size="sm"
                                onClick={() => {
                                  update(id, { portIds: draftIds });
                                  setPortsFor("");
                                }}
                              >
                                {w("使用所选端口", "Use selected ports")}
                              </Button>
                            </div>
                          </div>
                        )}
                      </>
                    )}
                  </div>
                ))}
              </div>
              {selected.length > 40 && (
                <div className="flex gap-3">
                  <Button
                    variant="ghost"
                    disabled={page === 0}
                    onClick={() => setPage(page - 1)}
                  >
                    ←
                  </Button>
                  <span>
                    {page + 1} / {Math.ceil(selected.length / 40)}
                  </span>
                  <Button
                    variant="ghost"
                    disabled={(page + 1) * 40 >= selected.length}
                    onClick={() => setPage(page + 1)}
                  >
                    →
                  </Button>
                </div>
              )}
            </>
          )}
          <ErrorNotice error={create.error} />
          {background.task?.state === "failed" && (
            <p role="alert" className="text-sm text-destructive">
              {background.task.message}
            </p>
          )}
          {background.task?.changeset_id && (
            <Button
              variant="outline"
              onClick={() => onCreated(background.task!.changeset_id!)}
            >
              {w(
                "检查并编辑生成的配置",
                "Review & edit generated configuration",
              )}
            </Button>
          )}
          {background.running && (
            <p role="status" className="text-sm text-muted-foreground">
              {w(
                "正在后台生成设备配置与差异，切换页面后继续执行，可在任务记录恢复。",
                "Generating device configuration and differences in the background. Resume from Task Records after leaving this page.",
              )}
            </p>
          )}

          <Button
            className="w-full"
            disabled={create.isPending || !selected.length}
            onClick={() => {
              requestedFrom.current = background.task?.task_id || "";
              create.mutate();
            }}
          >
            {create.isPending && <Loader2 className="size-4 animate-spin" />}
            {w("生成本组交换机配置", "Generate switch configuration")}
          </Button>
        </>
      )}
    </div>
  );
}
