import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import type { components } from "@keel/api-client/schema";

type S = components["schemas"];
type Site = S["KickoffSitePlanningConstraints"];
type Draft = S["KickoffInteractiveInput"];
const sections = {
  external_links: ["客户外联", "External handoffs"],
  facility_groups: ["共享供电与液冷", "Shared power and cooling"],
} as const;
type Section = keyof typeof sections;
type Row = NonNullable<Site[Section]>[number];

const columns: Record<Section, string[]> = {
  external_links: [
    "label",
    "network",
    "local_device",
    "local_port",
    "remote_device",
    "remote_port",
    "minimum_gbps",
  ],
  facility_groups: [
    "label",
    "kind",
    "rack_keys",
    "available_kw",
    "available_after_failure_kw",
  ],
};

const labels: Record<string, [string, string]> = {
  label: ["名称", "Name"],
  network: ["网络", "Network"],
  local_device: ["本端设备", "Local device"],
  local_port: ["本端型号端口路径", "Local port template path"],
  remote_device: ["对端设备", "Peer device"],
  remote_port: ["对端型号端口路径", "Peer port template path"],
  minimum_gbps: ["最低速率 Gbps", "Minimum Gbps"],
  kind: ["资源类型", "Resource type"],
  rack_keys: ["适用柜位", "Covered racks"],
  available_kw: ["项目可用 kW", "Available kW"],
  available_after_failure_kw: ["故障后可用 kW", "Failover kW"],
  dhcp: ["DHCP", "DHCP"],
  dns: ["DNS", "DNS"],
  ntp: ["NTP", "NTP"],
  image_origin: ["镜像服务编号或名称", "Image service reference"],
};
const options: Record<string, string[]> = {
  kind: ["power", "liquid_cooling"],
  network: ["management", "storage", "oob"],
};
const names: Record<string, [string, string]> = {
  dedicated: ["独立存储网", "Dedicated"],
  converged: ["与带内共网", "Converged"],
  existing: ["接入已有存储", "Existing storage"],
  project: ["项目内存储", "Project storage"],
  none: ["暂不接入", "No storage"],
  power: ["供电", "Power"],
  liquid_cooling: ["液冷", "Liquid cooling"],
  management: ["带内管理", "In-band management"],
  storage: ["存储", "Storage"],
  oob: ["带外管理", "OOB management"],
};

function fields(row: Row): Record<string, string> {
  if ("local" in row)
    return {
      label: row.label,
      network: row.network,
      local_device: row.local.device,
      local_port: row.local.port,
      remote_device: row.remote?.device ?? "",
      remote_port: row.remote?.port ?? "",
      minimum_gbps: row.minimum_gbps?.toString() ?? "",
    };
  return {
    label: row.label,
    kind: row.kind,
    rack_keys: row.rack_keys.join(", "),
    available_kw: row.available_w == null ? "" : String(row.available_w / 1000),
    available_after_failure_kw:
      row.available_after_failure_w == null
        ? ""
        : String(row.available_after_failure_w / 1000),
  };
}

function rowFrom(
  section: Section,
  vals: Record<string, string>,
  value: Draft,
): Row {
  const cell = (key: string) => vals[key]?.trim() ?? "";
  const require = (key: string) => {
    const v = cell(key);
    if (!v) throw Error(key);
    return v;
  };
  const number = (key: string, min: number, integer = false) => {
    const v = cell(key);
    if (!v) return undefined;
    const n = Number(v);
    if (!Number.isFinite(n) || n < min || (integer && !Number.isInteger(n)))
      throw Error(key);
    return n;
  };
  switch (section) {
    case "external_links": {
      const network = require("network");
      if (
        network !== "management" &&
        network !== "storage" &&
        network !== "oob"
      )
        throw Error("network");
      const local = {
        device: require("local_device"),
        port: require("local_port"),
      };
      const remote =
        cell("remote_device") || cell("remote_port")
          ? { device: require("remote_device"), port: require("remote_port") }
          : undefined;
      return {
        label: require("label"),
        network,
        local,
        remote,
        minimum_gbps: number("minimum_gbps", 0.000001),
      };
    }
    case "facility_groups": {
      const kind = require("kind");
      if (kind !== "power" && kind !== "liquid_cooling") throw Error("kind");
      const rack_keys = [
        ...new Set(
          require("rack_keys")
            .split(/[,，]/)
            .map((k) => k.trim())
            .filter(Boolean),
        ),
      ];
      if (
        !rack_keys.length ||
        rack_keys.some(
          (k) => !value.resources.some((r) => r.resource_key === k),
        )
      )
        throw Error("rack_keys");
      const cap = number("available_kw", 0),
        failover = number("available_after_failure_kw", 0);
      return {
        label: require("label"),
        kind,
        rack_keys,
        available_w: cap == null ? undefined : cap * 1000,
        available_after_failure_w:
          failover == null ? undefined : failover * 1000,
      };
    }
  }
}

type Word = (zh: string, en: string) => string;
type EditorProps = {
  value: Draft;
  change: (value: Draft) => void;
  w: Word;
  focused?: boolean;
};
export function SiteConditionEditor({
  value,
  change,
  w,
  focused,
  section,
}: EditorProps & { section: Section }) {
  const [editing, setEditing] = useState<number>();
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const site = value.site_constraints ?? {};
  const rows: Row[] = site[section] ?? [];
  const rooms = new Map<string, string[]>();
  if (section === "facility_groups") {
    for (const rack of value.resources) {
      const room =
        [rack.site, rack.room].filter(Boolean).join(" / ") ||
        w("当前机房", "Current room");
      const racks = rooms.get(room);
      if (racks) racks.push(rack.resource_key);
      else rooms.set(room, [rack.resource_key]);
    }
  }
  const setRows = (next: Row[]) =>
    change({ ...value, site_constraints: { ...site, [section]: next } });
  const title = (column: string) =>
    labels[column] ? w(...labels[column]) : column;
  const reset = () => {
    setEditing(undefined);
    setError("");
  };
  return (
    <details
      id={siteInputAnchor(section)}
      tabIndex={-1}
      open={focused || undefined}
      className="scroll-mt-4 rounded-lg border p-3"
    >
      <summary className="cursor-pointer text-sm font-medium">
        {w(sections[section][0], sections[section][1])}
        {!!rows.length && (
          <span className="ml-2 text-muted-foreground">{rows.length}</span>
        )}
      </summary>
      <div className="mt-3 min-w-0 space-y-3">
        {rows.length > 0 && (
          <ul className="divide-y rounded-md border">
            {rows.map((row, i) => {
              const detail = fields(row);
              return (
                <li
                  key={i}
                  className="flex items-center justify-between gap-2 px-3 py-2 text-sm"
                >
                  <span className="min-w-0 break-words">
                    {"rack_keys" in row
                      ? [
                          row.label,
                          w(...names[row.kind]),
                          w(
                            `${row.rack_keys.length} 个柜位`,
                            `${row.rack_keys.length} racks`,
                          ),
                          row.available_w == null
                            ? ""
                            : `${row.available_w / 1000} kW`,
                          row.available_after_failure_w == null
                            ? ""
                            : w(
                                `故障后 ${row.available_after_failure_w / 1000} kW`,
                                `${row.available_after_failure_w / 1000} kW after failure`,
                              ),
                        ]
                          .filter(Boolean)
                          .join(" · ")
                      : Object.values(detail)
                          .filter(Boolean)
                          .map((item) =>
                            names[item] ? w(...names[item]) : item,
                          )
                          .join(" · ")}
                  </span>
                  <div className="flex shrink-0 gap-1">
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        reset();
                        setEditing(i);
                        setDraft(detail);
                      }}
                    >
                      {w("编辑", "Edit")}
                    </Button>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      onClick={() => {
                        reset();
                        setRows(rows.filter((_, n) => n !== i));
                      }}
                    >
                      {w("移除", "Remove")}
                    </Button>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
        <div className="flex gap-2">
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => {
              reset();
              setEditing(rows.length);
              setDraft(
                section === "facility_groups"
                  ? {
                      kind: "power",
                      ...(rooms.size === 1
                        ? {
                            rack_keys: value.resources
                              .map((rack) => rack.resource_key)
                              .join(", "),
                          }
                        : {}),
                    }
                  : { network: "management" },
              );
            }}
          >
            {w("添加", "Add")}
          </Button>
        </div>
        {editing != null && (
          <div className="space-y-3 rounded-md border p-3">
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {columns[section].map((key) => {
                const choices = options[key];
                const update = (v: string) =>
                  setDraft((prev) => ({ ...prev, [key]: v }));
                const Field = key === "rack_keys" ? "div" : "label";
                return (
                  <Field key={key} className="grid gap-1 text-sm">
                    {title(key)}
                    {key === "rack_keys" ? (
                      <>
                        {rooms.size > 1 && (
                          <select
                            className="h-9 rounded-md border bg-background px-2"
                            aria-label={w(
                              "按机房选择柜位",
                              "Select racks by room",
                            )}
                            value={
                              [...rooms].find(
                                ([, keys]) => keys.join(", ") === draft[key],
                              )?.[0] ?? ""
                            }
                            onChange={(event) =>
                              update(
                                rooms.get(event.target.value)?.join(", ") ?? "",
                              )
                            }
                          >
                            <option value="">
                              {w("选择机房", "Choose a room")}
                            </option>
                            {[...rooms].map(([room, racks]) => (
                              <option key={room} value={room}>
                                {room} · {racks.length}
                              </option>
                            ))}
                          </select>
                        )}
                        <details className="self-start text-xs">
                          <summary className="cursor-pointer">
                            {w("已选柜位", "Selected racks")}{" "}
                            {
                              (draft[key] ?? "")
                                .split(/[,，]\s*/)
                                .filter(Boolean).length
                            }{" "}
                            / {value.resources.length}
                          </summary>
                          <select
                            multiple
                            aria-label={w("适用柜位", "Covered racks")}
                            className="mt-2 min-h-24 w-full rounded-md border bg-background p-2"
                            value={(draft[key] ?? "")
                              .split(/[,，]\s*/)
                              .filter(Boolean)}
                            onChange={(event) =>
                              update(
                                Array.from(
                                  event.target.selectedOptions,
                                  (item) => item.value,
                                ).join(", "),
                              )
                            }
                          >
                            {value.resources.map((rack) => (
                              <option
                                key={rack.resource_key}
                                value={rack.resource_key}
                              >
                                {rack.display_name || rack.resource_key}
                              </option>
                            ))}
                          </select>
                        </details>
                      </>
                    ) : choices ? (
                      <select
                        className="h-9 rounded-md border bg-background px-2"
                        value={draft[key] ?? ""}
                        onChange={(event) => update(event.target.value)}
                      >
                        <option value="">{w("请选择", "Select")}</option>
                        {choices.map((choice) => (
                          <option value={choice} key={choice}>
                            {names[choice] ? w(...names[choice]) : choice}
                          </option>
                        ))}
                      </select>
                    ) : (
                      <Input
                        value={draft[key] ?? ""}
                        onChange={(event) => update(event.target.value)}
                      />
                    )}
                  </Field>
                );
              })}
            </div>
            <Button
              type="button"
              size="sm"
              onClick={() => {
                try {
                  const next = [...rows];
                  next[editing] = rowFrom(section, draft, value);
                  setRows(next);
                  reset();
                } catch (err) {
                  setError(title((err as Error).message));
                }
              }}
            >
              {w("应用到工程输入", "Apply to project input")}
            </Button>
          </div>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {w("请核对", "Check")} {error}
          </p>
        )}
      </div>
    </details>
  );
}

export function siteInputAnchor(section: string) {
  return "interactive-site-" + section;
}

export function StorageRequirements({
  value,
  change,
  w,
  focused,
}: EditorProps) {
  const groups = [
    ...new Set(value.device_groups.map((g) => g.network_group ?? "")),
  ];
  const [selected, setSelected] = useState(groups[0] ?? "");
  const key = groups.includes(selected) ? selected : (groups[0] ?? "");
  const site = value.site_constraints ?? {};
  const existing = site.storage_groups?.find(
    (item) => item.network_group === key,
  );
  const update = (patch: Partial<S["KickoffSiteStorageGroup"]>) => {
    const rows = (site.storage_groups ?? []).filter(
      (item) => item.network_group !== key,
    );
    const mode =
      existing?.mode ?? (value.include_storage ? "dedicated" : "none");
    change({
      ...value,
      site_constraints: {
        ...site,
        storage_groups: [
          ...rows,
          { network_group: key, mode, ...existing, ...patch },
        ],
      },
    });
  };
  return (
    <details
      id={siteInputAnchor("storage_groups")}
      tabIndex={-1}
      open={focused || undefined}
      className="scroll-mt-4 rounded-lg border p-3"
    >
      <summary className="cursor-pointer text-sm font-medium">
        {w("存储接入", "Storage access")}
        {existing && (
          <span className="ml-2 font-normal text-muted-foreground">
            {w(...names[existing.mode])}
          </span>
        )}
      </summary>
      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        {groups.length > 1 && (
          <label className="grid gap-1 text-sm">
            {w("网络组", "Network group")}
            <select
              className="h-9 rounded-md border bg-background px-2"
              value={key}
              onChange={(event) => setSelected(event.target.value)}
            >
              {groups.map((group) => (
                <option key={group} value={group}>
                  {group || w("默认网络组", "Default network group")}
                </option>
              ))}
            </select>
          </label>
        )}
        <label className="grid gap-1 text-sm">
          {w("组网方式", "Network mode")}
          <select
            className="h-9 rounded-md border bg-background px-2"
            value={
              existing?.mode ?? (value.include_storage ? "dedicated" : "none")
            }
            onChange={(event) =>
              update({
                mode: event.target
                  .value as S["KickoffSiteStorageGroup"]["mode"],
              })
            }
          >
            {(["none", "dedicated", "converged"] as const).map((mode) => (
              <option key={mode} value={mode}>
                {w(...names[mode])}
              </option>
            ))}
          </select>
        </label>
        {(existing?.mode ?? (value.include_storage ? "dedicated" : "none")) !==
          "none" && (
          <>
            <label className="grid gap-1 text-sm">
              {w("存储来源", "Storage source")}
              <select
                className="h-9 rounded-md border bg-background px-2"
                value={existing?.source ?? ""}
                onChange={(event) =>
                  update({
                    source:
                      (event.target
                        .value as S["KickoffSiteStorageGroup"]["source"]) ||
                      undefined,
                  })
                }
              >
                <option value="">{w("未指定", "Unspecified")}</option>
                <option value="existing">{w(...names.existing)}</option>
                <option value="project">{w(...names.project)}</option>
              </select>
            </label>
            <label className="grid gap-1 text-sm">
              {w(
                "主机存储链路总速率下限 Gbps",
                "Minimum aggregate link rate per host (Gbps)",
              )}
              <Input
                type="number"
                min={0}
                value={existing?.minimum_host_gbps ?? ""}
                onChange={(event) =>
                  update({
                    minimum_host_gbps: Number(event.target.value) || undefined,
                  })
                }
              />
            </label>
            <label className="grid gap-1 text-sm">
              {w("最少独立对端", "Minimum independent peers")}
              <Input
                type="number"
                min={1}
                value={existing?.minimum_member_count ?? ""}
                onChange={(event) =>
                  update({
                    minimum_member_count:
                      Number(event.target.value) || undefined,
                  })
                }
              />
            </label>
          </>
        )}
      </div>
    </details>
  );
}

export function ExpansionRequirements({
  value,
  change,
  w,
  focused,
}: EditorProps) {
  const groups = value.device_groups.filter((g) => g.asset_type !== "switch");
  const [selected, setSelected] = useState(groups[0]?.group_key);
  const group = groups.find((g) => g.group_key === selected) ?? groups[0];
  if (!group) return null;
  const site = value.site_constraints ?? {};
  const existing = site.expansion_groups?.find(
    (item) => item.group_key === group.group_key,
  );
  return (
    <details
      id={siteInputAnchor("expansion_groups")}
      tabIndex={-1}
      open={focused || undefined}
      className="scroll-mt-4 rounded-lg border p-3"
    >
      <summary className="cursor-pointer text-sm font-medium">
        {w("分期扩容", "Phased expansion")}
      </summary>
      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        <label className="grid gap-1 text-sm">
          {w("扩容设备组", "Expansion group")}
          <select
            className="h-9 rounded-md border bg-background px-2"
            value={group.group_key}
            onChange={(event) => setSelected(event.target.value)}
          >
            {groups.map((item) => (
              <option key={item.group_key} value={item.group_key}>
                {item.group_key} · {w("本期", "Current")} {item.quantity}
              </option>
            ))}
          </select>
        </label>
        <label className="grid gap-1 text-sm">
          {w("扩容后总数量", "Total quantity after expansion")}
          <Input
            type="number"
            min={group.quantity}
            value={existing?.target_quantity ?? ""}
            onChange={(event) => {
              const target = Number(event.target.value);
              const rows = (site.expansion_groups ?? []).filter(
                (item) => item.group_key !== group.group_key,
              );
              if (target)
                rows.push({
                  group_key: group.group_key,
                  target_quantity: target,
                });
              change({
                ...value,
                site_constraints: { ...site, expansion_groups: rows },
              });
            }}
          />
        </label>
      </div>
    </details>
  );
}

export function BootRequirements({
  value,
  change,
  w,
  groupKey,
  focused,
}: EditorProps & { groupKey: string }) {
  const site = value.site_constraints ?? {};
  const existing = site.boot_groups?.find(
    (item) => item.group_key === groupKey,
  );
  const update = (patch: Partial<S["KickoffSiteBootGroup"]>) => {
    const rows = (site.boot_groups ?? []).filter(
      (item) => item.group_key !== groupKey,
    );
    const next = { group_key: groupKey, network: "", ...existing, ...patch };
    if (next.network) rows.push(next);
    change({ ...value, site_constraints: { ...site, boot_groups: rows } });
  };
  return (
    <details open={focused || undefined} className="rounded-lg border p-3">
      <summary className="cursor-pointer text-sm font-medium">
        {w("装机网络", "Boot network")}
      </summary>
      <div className="mt-3 grid gap-3 sm:grid-cols-2">
        <label className="grid gap-1 text-sm">
          {w("启动网络", "Boot network")}
          <Input
            value={existing?.network ?? ""}
            onChange={(event) => update({ network: event.target.value })}
          />
        </label>
        {existing?.network &&
          (["dhcp", "dns", "ntp", "image_origin"] as const).map((key) => (
            <label key={key} className="grid gap-1 text-sm">
              {w(...labels[key])}
              <Input
                value={existing[key] ?? ""}
                onChange={(event) =>
                  update({ [key]: event.target.value || undefined })
                }
              />
            </label>
          ))}
      </div>
    </details>
  );
}

function PathCapacity({
  value,
  change,
  w,
}: {
  value: Draft;
  change: (value: Draft) => void;
  w: (zh: string, en: string) => string;
}) {
  const paths = value.path_segments ?? [];
  const [key, setKey] = useState(paths[0]?.segment_key ?? "");
  const path = paths.find((path) => path.segment_key === key);
  const update = (
    field: "available_cables" | "identified_passive_loss_db",
    raw: string,
  ) => {
    change({
      ...value,
      path_segments: paths.map((item) =>
        item.segment_key === key
          ? {
              ...item,
              [field]: raw === "" ? undefined : Number(raw),
            }
          : item,
      ),
    });
  };
  return !paths.length ? (
    <p className="text-sm text-muted-foreground">
      {w(
        "请先在机房资源导入已知走线路径。",
        "Import the known cable routes in Room resources first.",
      )}
    </p>
  ) : (
    <div className="grid gap-3 sm:grid-cols-3">
      <label className="grid gap-1 text-sm">
        {w("路径段", "Segment")}
        <select
          className="h-9 rounded-md border bg-background px-2"
          value={key}
          onChange={(event) => setKey(event.target.value)}
        >
          {paths.map((item) => (
            <option key={item.segment_key} value={item.segment_key}>
              {item.segment_key} · {item.from_node} ↔ {item.to_node}
            </option>
          ))}
        </select>
      </label>
      <label className="grid gap-1 text-sm">
        {w("剩余可容纳线缆数", "Remaining cable slots")}
        <Input
          type="number"
          min={0}
          value={path?.available_cables ?? ""}
          onChange={(event) => update("available_cables", event.target.value)}
        />
      </label>
      <label className="grid gap-1 text-sm">
        {w("已知无源损耗 dB", "Known passive loss dB")}
        <Input
          type="number"
          min={0}
          step="any"
          value={path?.identified_passive_loss_db ?? ""}
          onChange={(event) =>
            update("identified_passive_loss_db", event.target.value)
          }
        />
      </label>
    </div>
  );
}

export function RoomPathCapacity(props: EditorProps) {
  if (!props.value.path_segments?.length) return null;
  return (
    <details
      id={siteInputAnchor("paths")}
      tabIndex={-1}
      open={props.focused || undefined}
      className="scroll-mt-4 rounded-lg border p-3"
    >
      <summary className="cursor-pointer text-sm font-medium">
        {props.w("桥架容量", "Cable route capacity")}
      </summary>
      <div className="mt-3">
        <PathCapacity {...props} />
      </div>
    </details>
  );
}
