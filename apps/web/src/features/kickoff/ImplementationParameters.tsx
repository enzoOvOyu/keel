import { useState, useDeferredValue } from "react";
import {
  useMutation,
  useQuery,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { SlidersHorizontal, Plus, Trash2 } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogHeader,
  DialogFooter,
} from "@keel/ui/components/dialog";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { newPlanningID } from "./interactive-api";

type Doc = components["schemas"]["KickoffImplementationParameters"];
type W = (zh: string, en: string) => string;
const selectClass = "h-9 min-w-0 rounded-md border bg-background px-2 text-sm";

function TargetSelector({
  revision,
  value,
  change,
  w,
}: {
  revision: string;
  value: string;
  change: (id: string) => void;
  w: W;
}) {
  const [term, setTerm] = useState("");
  const query = useDeferredValue(term.trim());
  const result = useQuery({
    queryKey: ["kickoff", "implementation-targets", revision, query],
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/revisions/{revisionId}/assets", {
          signal,
          params: {
            path: { revisionId: revision },
            query: {
              limit: 25,
              provision_targets: true,
              target_search: query || undefined,
            },
          },
        })
        .then(unwrap),
  });
  const items = result.data?.items ?? [];
  return (
    <div className="grid gap-1">
      <Input
        aria-label={w("搜索规划设备", "Find a planned device")}
        placeholder={w("按规划设备名称或编号搜索", "Find device by name or ID")}
        value={term}
        onChange={(e) => setTerm(e.target.value)}
      />
      <select
        aria-label={w("规划设备", "Planned device")}
        required
        className={selectClass}
        value={value}
        onChange={(e) => change(e.target.value)}
      >
        <option value="">{w("选择设备", "Select device")}</option>
        {value && !items.some((a) => a.asset_id === value) && (
          <option value={value}>{value}</option>
        )}
        {items.map((a) => (
          <option key={a.asset_id} value={a.asset_id}>
            {a.display_name} · {a.asset_id.slice(0, 8)}
          </option>
        ))}
      </select>
      <ErrorNotice error={result.error} />
    </div>
  );
}

type HostNetwork = NonNullable<Doc["host_networks"]>[number];
type Address = NonNullable<HostNetwork["addresses"]>[number];
type RoceSetting = Doc["networks"][number];

function hostNetworkPurpose(link: components["schemas"]["CmdbConnection"]) {
  const labels = [
    link.planning_fabric_type,
    link.planning_plane,
    link.planning_network_purpose,
  ].map((value) => (value ?? "").trim().toLowerCase().replaceAll("-", "_"));
  const [, plane, purpose] = labels;
  if (
    labels.some(
      (v) =>
        v === "bmc" ||
        v === "oob" ||
        v.startsWith("oob_") ||
        v === "out_of_band" ||
        v === "out_of_band_management",
    )
  )
    return;
  if (labels.includes("storage_backend")) return;
  if (purpose === "storage_inband") return "storage";
  for (const label of labels) {
    if (
      ["compute", "gpu_compute", "infiniband", "roce", "rocev2"].includes(label)
    )
      return "gpu_compute";
    if (["storage", "storage_frontend"].includes(label)) return "storage";
    if (
      [
        "management",
        "host_management",
        "inband",
        "in_band",
        "inband_management",
        "in_band_management",
      ].includes(label)
    )
      return "inband";
  }
  if (plane === "a" || plane === "b") return "gpu_compute";
}

function pfcPriorities(setting: RoceSetting) {
  return (
    setting.pfc_priorities ??
    (setting.pfc_priority == null ? [] : [setting.pfc_priority])
  );
}

function ecnPriorityLabel(setting: RoceSetting, w: W) {
  const levels = pfcPriorities(setting);
  const level =
    setting.traffic_mark?.priority ??
    (levels.length === 1 ? levels[0] : undefined);
  return level == null
    ? w("待指定流量映射", "Traffic mapping needed")
    : w(`优先级 ${level}`, `Priority ${level}`);
}

function HostAddressEditor({
  revision,
  network,
  row,
  change,
  remove,
  w,
}: {
  revision: string;
  network: HostNetwork;
  row: Address;
  change: (patch: Partial<Address>) => void;
  remove: () => void;
  w: W;
}) {
  const links = useInfiniteQuery({
    queryKey: ["kickoff", "address-links", revision, row.asset_id],
    enabled: !!row.asset_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) => {
      const page = unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          signal,
          params: {
            path: { revisionId: revision },
            query: {
              asset_id: row.asset_id,
              section: "connections",
              limit: 100,
              cursor: pageParam,
            },
          },
        }),
      );
      if (page.section !== "connections")
        throw Error(w("未返回规划端接", "Unexpected connection response"));
      return page;
    },
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const ports = new Map<string, string>();
  for (const page of links.data?.pages ?? [])
    for (const link of page.items) {
      if (
        link.fact_state !== "planned" ||
        link.technology !== "ethernet" ||
        (link.planning_network_group ?? "") !== network.network_group ||
        hostNetworkPurpose(link) !== network.purpose
      )
        continue;
      const localA = link.owner_asset_a_id === row.asset_id;
      if (!localA && link.owner_asset_b_id !== row.asset_id) continue;
      const bond =
        link.planning_bond_owner_id === row.asset_id && link.planning_bond_id;
      const name = localA ? link.endpoint_a_name : link.endpoint_b_name;
      ports.set(
        bond || link.connection_id,
        [bond ? "Bond" : null, name, link.planning_plane, link.planning_rail]
          .filter(Boolean)
          .join(" · ") || link.connection_id,
      );
    }
  return (
    <div className="grid gap-2 border-t py-3 md:grid-cols-3">
      <TargetSelector
        revision={revision}
        value={row.asset_id}
        change={(asset_id) => change({ asset_id, attachment_id: "" })}
        w={w}
      />
      <label>
        {w("规划端口 / Bond", "Planned port / bond")}
        <select
          required
          className={selectClass + " w-full"}
          value={row.attachment_id}
          onChange={(e) => change({ attachment_id: e.target.value })}
        >
          <option value="" />
          {row.attachment_id && !ports.has(row.attachment_id) && (
            <option value={row.attachment_id} disabled>
              {row.attachment_id}
            </option>
          )}
          {[...ports].map(([id, name]) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </select>
      </label>
      <label>
        IP / CIDR
        <Input
          required
          value={row.cidr}
          placeholder="192.0.2.10/24"
          onChange={(e) => change({ cidr: e.target.value.trim() })}
        />
      </label>
      <label>
        {w("网关", "Gateway")}
        <Input
          value={row.gateway ?? ""}
          onChange={(e) =>
            change({ gateway: e.target.value.trim() || undefined })
          }
        />
      </label>
      <label>
        {w("源地址路由表", "Source routing table")}
        <Input
          type="number"
          min={1}
          max={4294967295}
          value={row.route_table ?? ""}
          onChange={(e) =>
            change({
              route_table: e.target.value ? Number(e.target.value) : undefined,
            })
          }
        />
      </label>
      <label>
        {w("源地址匹配 CIDR", "Source match CIDR")}
        <Input
          value={row.source_cidr ?? ""}
          placeholder={w("默认仅本机 IP", "Defaults to host IP")}
          onChange={(e) =>
            change({ source_cidr: e.target.value.trim() || undefined })
          }
        />
      </label>
      <label>
        {w("路由规则优先级", "Rule priority")}
        <Input
          type="number"
          min={1}
          max={4294967295}
          value={row.rule_priority ?? ""}
          onChange={(e) =>
            change({
              rule_priority: e.target.value
                ? Number(e.target.value)
                : undefined,
            })
          }
        />
      </label>
      <ErrorNotice error={links.error} />
      {links.hasNextPage && (
        <Button
          type="button"
          variant="ghost"
          onClick={() => void links.fetchNextPage()}
        >
          {w("更多端口", "More ports")}
        </Button>
      )}
      <Button type="button" variant="ghost" onClick={remove}>
        {w("移除地址", "Remove address")}
      </Button>
    </div>
  );
}

export function ImplementationParameters({
  input,
}: {
  input: {
    import_id?: string;
    generation_id?: string;
    cmdb_revision_id?: string;
  };
}) {
  const [open, setOpen] = useState(false);
  const { i18n } = useTranslation();
  const w: W = (z, e) => (i18n.language.startsWith("zh") ? z : e);
  const scope = useEngineering().data;
  const query = {
    project_id: scope?.project_id ?? "",
    deployment_id: scope?.deployment_id ?? undefined,
    ...input,
  };
  const cache = useQueryClient();
  const options = useQuery({
    queryKey: ["kickoff", "implementation-parameters", query],
    enabled: open && !!scope,
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/implementation-parameters", {
          params: { query },
          signal,
        })
        .then(unwrap),
  });
  const save = useMutation({
    mutationFn: (doc: Doc) =>
      api
        .PUT("/kickoff/implementation-parameters", {
          params: {
            query,
            header: { ...csrfHeaders(), "Idempotency-Key": newPlanningID() },
          },
          body: doc,
        })
        .then(unwrap),
    onSuccess: async () => {
      setOpen(false);
      await Promise.all(
        ["kickoff", "provision", "fabric"].map((key) =>
          cache.invalidateQueries({ queryKey: [key] }),
        ),
      );
    },
  });
  return (
    <>
      <Button
        variant="outline"
        onClick={() => {
          save.reset();
          setOpen(true);
        }}
      >
        <SlidersHorizontal />
        {w("实施参数", "Implementation parameters")}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>
              {w("项目实施参数", "Project implementation parameters")}
            </DialogTitle>
          </DialogHeader>
          <ErrorNotice error={options.error} retry={() => options.refetch()} />
          {options.isPending && (
            <p>{w("读取已确认规划…", "Reading committed plan…")}</p>
          )}
          {options.data && (
            <ParameterForm
              key={options.data.revision_id ?? options.data.cmdb_revision_id}
              doc={options.data}
              w={w}
              busy={save.isPending}
              editable={
                !!scope?.permissions.includes("kickoff.release.publish")
              }
              save={(doc) => save.mutate(doc)}
            />
          )}
          <ErrorNotice error={save.error} />
        </DialogContent>
      </Dialog>
    </>
  );
}

function ParameterForm({
  doc,
  w,
  busy,
  editable,
  save,
}: {
  doc: Doc;
  w: W;
  busy: boolean;
  editable: boolean;
  save: (doc: Doc) => void;
}) {
  const [hosts, setHosts] = useState(doc.host_settings);
  const [paths, setPaths] = useState(doc.host_networks ?? []);
  const [nets, setNets] = useState(doc.networks);
  const host = (i: number, patch: Partial<Doc["host_settings"][number]>) =>
    setHosts((rows) =>
      rows.map((row, j) => (j === i ? { ...row, ...patch } : row)),
    );
  const options = doc.available_networks ?? [];
  return (
    <form
      className="grid gap-5"
      onSubmit={(e) => {
        e.preventDefault();
        save({
          ...doc,
          approved_network_profiles: undefined,
          available_networks: undefined,
          available_roles: undefined,
          available_host_networks: undefined,
          host_networks: paths,
          host_settings: hosts,
          networks: nets,
        });
      }}
    >
      <fieldset disabled={!editable || busy} className="space-y-3">
        <legend className="font-semibold">
          {w("系统、驱动与软件", "System, drivers and software")}
        </legend>
        {hosts.map((row, i) => (
          <div className="grid gap-2 border-b pb-3 sm:grid-cols-2" key={i}>
            <label>
              {w("应用范围", "Scope")}
              <select
                className={selectClass + " w-full"}
                value={
                  row.asset_id !== undefined ? "ci" : (row.device_role ?? "")
                }
                onChange={(e) =>
                  host(i, {
                    asset_id: e.target.value === "ci" ? "" : undefined,
                    device_role: ["", "ci"].includes(e.target.value)
                      ? undefined
                      : e.target.value,
                  })
                }
              >
                <option value="">
                  {w("所有选定装机目标", "All installation targets")}
                </option>
                {[
                  ...(doc.available_roles ?? []),
                  ...(row.device_role ? [row.device_role] : []),
                ]
                  .filter((v, i, a) => a.indexOf(v) === i)
                  .map((v) => (
                    <option key={v}>{v}</option>
                  ))}
                <option value="ci">{w("单个 CI", "Individual CI")}</option>
              </select>
            </label>
            <label>
              {w("配置项", "Setting")}
              <select
                className={selectClass + " w-full"}
                value={row.kind}
                onChange={(e) =>
                  host(i, {
                    kind: e.target.value as typeof row.kind,
                    name: "",
                    value: "",
                  })
                }
              >
                <option value="timezone">{w("系统时区", "Time zone")}</option>
                <option value="runtime_version">
                  {w("运行版本核对", "Runtime version check")}
                </option>
                <option value="service_state">
                  {w("服务运行状态", "Service state")}
                </option>
                <option value="driver_package">
                  {w("驱动包", "Driver package")}
                </option>
                <option value="software_package">
                  {w("软件包", "Software package")}
                </option>
              </select>
            </label>
            {row.asset_id !== undefined && (
              <TargetSelector
                revision={doc.cmdb_revision_id}
                value={row.asset_id}
                change={(asset_id) => host(i, { asset_id })}
                w={w}
              />
            )}
            {row.kind !== "timezone" && (
              <label>
                {row.kind === "runtime_version"
                  ? w("运行组件", "Runtime component")
                  : row.kind === "service_state"
                    ? w("systemd 服务名", "systemd unit")
                    : w("APT 包名", "APT package")}
                {row.kind === "runtime_version" ? (
                  <select
                    required
                    className={selectClass + " w-full"}
                    value={row.name}
                    onChange={(e) => host(i, { name: e.target.value })}
                  >
                    <option value="" />
                    {[
                      "os",
                      "kernel",
                      "gpu_driver",
                      "nccl",
                      "cuda",
                      "ofed",
                      "doca",
                      "bios",
                      "container_runtime",
                      "container_toolkit",
                      "cuda_toolkit",
                      "ucx",
                      "mpi",
                      "nvme_cli",
                      "multipath_tools",
                      "nfs_client",
                      "chrony",
                      "lldpd",
                      "iproute2",
                      "dcgm",
                    ].map((k) => (
                      <option key={k}>{k}</option>
                    ))}
                  </select>
                ) : (
                  <Input
                    required
                    value={row.name}
                    onChange={(e) => host(i, { name: e.target.value })}
                  />
                )}
              </label>
            )}
            <label>
              {row.kind === "timezone"
                ? w("IANA 时区", "IANA time zone")
                : row.kind === "service_state"
                  ? w("服务目标状态", "Service target state")
                  : w("批准版本", "Approved version")}
              {row.kind === "service_state" ? (
                <select
                  required
                  value={row.value}
                  className={selectClass + " w-full"}
                  onChange={(e) => host(i, { value: e.target.value })}
                >
                  <option value="" />
                  <option>active</option>
                  <option>inactive</option>
                </select>
              ) : (
                <Input
                  required
                  placeholder={
                    row.kind === "runtime_version"
                      ? w(
                          "精确版本或范围，如 13.1..13.2",
                          "Exact version or range, e.g. 13.1..13.2",
                        )
                      : undefined
                  }
                  value={row.value}
                  onChange={(e) => host(i, { value: e.target.value })}
                />
              )}
            </label>
            <Button
              type="button"
              variant="ghost"
              className="justify-self-end self-end"
              aria-label={w("删除此项", "Remove setting")}
              onClick={() => setHosts((rows) => rows.filter((_, j) => i !== j))}
            >
              <Trash2 />
            </Button>
          </div>
        ))}
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() =>
            setHosts([
              ...hosts,
              { kind: "software_package", name: "", value: "" },
            ])
          }
        >
          <Plus />
          {w("补定配置项", "Add setting")}
        </Button>
      </fieldset>
      <fieldset disabled={!editable || busy} className="space-y-3">
        <legend className="font-semibold">
          {w("主机网络", "Host network")}
        </legend>
        {(doc.available_host_networks ?? []).map((g) => {
          const i = paths.findIndex(
            (n) =>
              n.purpose === g.purpose && n.network_group === g.network_group,
          );
          const row = paths[i];
          const patch = (v: Partial<typeof g>) =>
            setPaths((rows) =>
              rows.map((item, n) => (n === i ? { ...item, ...v } : item)),
            );
          return (
            <div key={g.purpose + g.network_group} className="border-b pb-2">
              <strong>
                {
                  (
                    {
                      storage: w("存储网络", "Storage"),
                      inband: w("带内管理", "In-band management"),
                      gpu_compute: w("GPU 计算网", "GPU compute"),
                    } as Record<string, string>
                  )[g.purpose]
                }{" "}
                · {g.network_group || w("默认组", "Default group")}
              </strong>
              {row ? (
                <div className="flex flex-wrap items-end gap-2">
                  <label>
                    MTU
                    <Input
                      className="w-24"
                      type="number"
                      min={576}
                      max={9216}
                      value={row.mtu ?? ""}
                      onChange={(e) =>
                        patch({
                          mtu: e.target.value
                            ? Number(e.target.value)
                            : undefined,
                        })
                      }
                    />
                  </label>
                  <label>
                    VLAN ID
                    <Input
                      className="w-24"
                      type="number"
                      min={1}
                      max={4094}
                      value={row.vlan_id ?? ""}
                      onChange={(e) =>
                        patch({
                          vlan_id: e.target.value
                            ? Number(e.target.value)
                            : undefined,
                        })
                      }
                    />
                  </label>
                  <label>
                    Bond
                    <Input
                      className="w-28"
                      placeholder={w("可选", "Optional")}
                      value={row.bond_name ?? ""}
                      onChange={(e) =>
                        patch({
                          bond_name: e.target.value || undefined,
                          bond_mode: e.target.value ? row.bond_mode : undefined,
                        })
                      }
                    />
                  </label>
                  {row.bond_name && (
                    <select
                      required
                      aria-label="Bond mode"
                      className={selectClass}
                      value={row.bond_mode ?? ""}
                      onChange={(e) =>
                        patch({
                          bond_mode: e.target.value as
                            "802.3ad" | "active-backup",
                        })
                      }
                    >
                      <option value="">{w("选择模式", "Select mode")}</option>
                      <option>active-backup</option>
                      <option>802.3ad</option>
                    </select>
                  )}
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() =>
                      setPaths((rows) => rows.filter((_, j) => i !== j))
                    }
                  >
                    {w("移除补值", "Remove override")}
                  </Button>
                </div>
              ) : (
                <Button
                  type="button"
                  variant="ghost"
                  onClick={() => setPaths((rows) => [...rows, g])}
                >
                  {w("补定主机参数", "Set host parameters")}
                </Button>
              )}
              {row && (
                <div>
                  {row.addresses?.map((address, index) => (
                    <HostAddressEditor
                      key={index}
                      revision={doc.cmdb_revision_id}
                      network={row}
                      row={address}
                      w={w}
                      change={(values) =>
                        patch({
                          addresses: row.addresses?.map((v, j) =>
                            j === index ? { ...v, ...values } : v,
                          ),
                        })
                      }
                      remove={() =>
                        patch({
                          addresses: row.addresses?.filter(
                            (_, j) => j !== index,
                          ),
                        })
                      }
                    />
                  ))}
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      patch({
                        addresses: [
                          ...(row.addresses ?? []),
                          { asset_id: "", attachment_id: "", cidr: "" },
                        ],
                      })
                    }
                  >
                    {w("添加服务器 IP / CIDR", "Add server IP / CIDR")}
                  </Button>
                </div>
              )}
            </div>
          );
        })}
      </fieldset>
      <fieldset disabled={!editable || busy} className="space-y-3">
        <legend className="font-semibold">
          {w("RoCEv2 网络组", "RoCEv2 network groups")}
        </legend>
        {!options.length && (
          <p className="text-sm text-muted-foreground">
            {w(
              "本次规划没有已确认的 RoCEv2 网络组。",
              "No confirmed RoCE groups in this plan.",
            )}
          </p>
        )}
        {options.map((g) => {
          const i = nets.findIndex(
            (n) =>
              n.purpose === g.purpose && n.network_group === g.network_group,
          );
          const n = nets[i];
          const priorities = n ? pfcPriorities(n) : [];
          const update = (p: Partial<Doc["networks"][number]>) =>
            setNets((rows) =>
              rows.map((v, j) =>
                j === i ? { ...v, source_profile: undefined, ...p } : v,
              ),
            );
          return (
            <div
              key={g.purpose + g.network_group}
              className="space-y-2 border-b pb-3"
            >
              <div className="flex items-center justify-between">
                <strong>
                  {
                    (
                      {
                        storage: w("存储网络", "Storage"),
                        inband: w("带内管理", "In-band management"),
                        gpu_compute: w("GPU 计算网", "GPU compute"),
                      } as Record<string, string>
                    )[g.purpose]
                  }{" "}
                  · {g.network_group || w("默认组", "Default group")}
                </strong>
                {g.planned_mode && <span>{g.planned_mode}</span>}
              </div>
              {(doc.approved_network_profiles ?? [])
                .filter(
                  (o) =>
                    o.purpose === g.purpose &&
                    o.network_group === g.network_group &&
                    o.source_profile,
                )
                .map((option) => (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    key={
                      option.source_profile!.asset_id +
                      option.source_profile!.scope_key +
                      option.source_profile!.profile_id
                    }
                    onClick={() =>
                      setNets((rows) => [
                        ...rows.filter(
                          (v) =>
                            v.network_group !== g.network_group ||
                            v.purpose !== g.purpose,
                        ),
                        option,
                      ])
                    }
                  >
                    {w("沿用 Fabric 方案", "Use Fabric plan")} r
                    {option.source_profile!.plan_revision} · {option.mode} · PFC{" "}
                    {pfcPriorities(option).join(", ") || "—"} · ECN{" "}
                    {option.ecn_enabled == null
                      ? "—"
                      : `${option.ecn_enabled ? w("开启", "On") : w("关闭", "Off")} · ${ecnPriorityLabel(option, w)}`}
                  </Button>
                ))}
              {n ? (
                <div className="flex flex-wrap items-end gap-2">
                  <label>
                    {w("模式", "Mode")}
                    <select
                      className={selectClass + " block"}
                      disabled={!!g.planned_mode}
                      value={n.mode}
                      onChange={(e) =>
                        update({
                          mode: e.target.value as typeof n.mode,
                          pfc_priority: undefined,
                          pfc_priorities: undefined,
                        })
                      }
                    >
                      <option>lossless</option>
                      <option>lossy</option>
                    </select>
                  </label>
                  {n.mode === "lossless" && (
                    <fieldset>
                      <legend>{w("PFC 优先级", "PFC priorities")}</legend>
                      <div className="flex flex-wrap gap-x-2">
                        {[0, 1, 2, 3, 4, 5, 6, 7].map((level) => (
                          <label
                            key={level}
                            className="flex min-h-9 items-center gap-1"
                          >
                            <Checkbox
                              checked={priorities.includes(level)}
                              onCheckedChange={(checked) => {
                                const next =
                                  checked === true
                                    ? [...priorities, level].sort(
                                        (a, b) => a - b,
                                      )
                                    : priorities.filter((p) => p !== level);
                                update({
                                  pfc_priorities: next.length
                                    ? next
                                    : undefined,
                                  pfc_priority:
                                    next.length === 1 ? next[0] : undefined,
                                });
                              }}
                            />
                            {level}
                          </label>
                        ))}
                      </div>
                    </fieldset>
                  )}
                  <label>
                    {w("流量标记", "Traffic marking")}
                    <select
                      className={selectClass + " block"}
                      value={n.traffic_mark?.field ?? ""}
                      onChange={(e) =>
                        update({
                          traffic_mark: e.target.value
                            ? {
                                field: e.target.value as "dscp" | "pcp",
                                value: 0,
                                priority:
                                  n.traffic_mark?.priority ??
                                  (priorities.length === 1 ? priorities[0] : 0),
                              }
                            : undefined,
                        })
                      }
                    >
                      <option value="">{w("未指定", "Unspecified")}</option>
                      <option value="dscp">DSCP</option>
                      <option value="pcp">PCP</option>
                    </select>
                  </label>
                  {n.traffic_mark &&
                    (["value", "priority"] as const).map((key) => (
                      <label key={key}>
                        {key === "priority"
                          ? w("目标优先级", "Target priority")
                          : n.traffic_mark!.field.toUpperCase()}
                        <Input
                          className="w-20"
                          type="number"
                          min={0}
                          max={
                            key === "value" && n.traffic_mark!.field === "dscp"
                              ? 63
                              : 7
                          }
                          value={n.traffic_mark![key]}
                          onChange={(e) =>
                            update({
                              traffic_mark: {
                                ...n.traffic_mark!,
                                [key]: Number(e.target.value),
                              },
                            })
                          }
                        />
                      </label>
                    ))}
                  <label>
                    ECN{n.ecn_enabled != null && ` · ${ecnPriorityLabel(n, w)}`}
                    <select
                      className={selectClass + " block"}
                      value={String(n.ecn_enabled ?? "")}
                      onChange={(e) =>
                        update({
                          ecn_enabled:
                            e.target.value === ""
                              ? undefined
                              : e.target.value === "true",
                        })
                      }
                    >
                      <option value="">{w("未指定", "Unspecified")}</option>
                      <option value="true">{w("开启", "On")}</option>
                      <option value="false">{w("关闭", "Off")}</option>
                    </select>
                  </label>
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() =>
                      setNets((rows) => rows.filter((_, j) => j !== i))
                    }
                  >
                    {w("移除补值", "Remove override")}
                  </Button>
                </div>
              ) : (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    setNets([
                      ...nets,
                      {
                        purpose: g.purpose as "storage" | "gpu_compute",
                        network_group: g.network_group,
                        mode: g.planned_mode === "lossy" ? "lossy" : "lossless",
                      },
                    ])
                  }
                >
                  {w("设置实施参数", "Configure group")}
                </Button>
              )}
            </div>
          );
        })}
      </fieldset>
      {editable && (
        <DialogFooter>
          <span className="mr-auto text-xs text-muted-foreground">
            {w(
              "在装机准备发布方案后，可在配置拉齐选择“更新批次方案”采用。",
              "Publish the installation input, then use Update batch plan in Configuration alignment.",
            )}
          </span>
          <Button disabled={busy}>
            {w("确认并发布参数", "Confirm and publish")}
          </Button>
        </DialogFooter>
      )}
    </form>
  );
}
