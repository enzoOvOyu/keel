import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Building2, ClipboardPaste } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import type { components } from "@keel/api-client/schema";

type S = components["schemas"];
type Site = S["KickoffSitePlanningConstraints"];
type Draft = S["KickoffInteractiveInput"];
const sections = {
  external_links: ["客户外联", "External handoffs"],
  storage_groups: ["存储接入", "Storage"],
  expansion_groups: ["分期扩容", "Expansion"],
  facility_groups: ["共享供电与液冷", "Shared power and cooling"],
  boot_groups: ["装机网络", "Boot network"],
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
  storage_groups: [
    "network_group",
    "mode",
    "source",
    "minimum_host_gbps",
    "minimum_member_count",
  ],
  expansion_groups: ["group_key", "target_quantity"],
  facility_groups: [
    "label",
    "kind",
    "rack_keys",
    "available_kw",
    "available_after_failure_kw",
  ],
  boot_groups: ["group_key", "network", "dhcp", "dns", "ntp", "image_origin"],
};

const labels: Record<string, [string, string]> = {
  label: ["名称", "Name"],
  network: ["网络", "Network"],
  local_device: ["本端设备", "Local device"],
  local_port: ["本端型号端口路径", "Local port template path"],
  remote_device: ["对端设备", "Peer device"],
  remote_port: ["对端型号端口路径", "Peer port template path"],
  minimum_gbps: ["最低速率 Gbps", "Minimum Gbps"],
  network_group: ["网络组", "Network group"],
  mode: ["组网方式", "Network mode"],
  source: ["存储来源", "Storage source"],
  minimum_host_gbps: ["主机最低带宽 Gbps", "Minimum host Gbps"],
  minimum_member_count: ["最少独立对端", "Minimum independent peers"],
  group_key: ["设备组", "Device group"],
  target_quantity: ["目标总数量", "Target total"],
  kind: ["资源类型", "Resource type"],
  rack_keys: ["柜位编号（逗号分隔）", "Rack keys (comma separated)"],
  available_kw: ["项目可用 kW", "Available kW"],
  available_after_failure_kw: ["故障后可用 kW", "Failover kW"],
  dhcp: ["DHCP", "DHCP"],
  dns: ["DNS", "DNS"],
  ntp: ["NTP", "NTP"],
  image_origin: ["镜像服务编号或名称", "Image service reference"],
};
const options: Record<string, string[]> = {
  mode: ["dedicated", "converged", "none"],
  source: ["project", "existing"],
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
  if ("rack_keys" in row)
    return {
      label: row.label,
      kind: row.kind,
      rack_keys: row.rack_keys.join(", "),
      available_kw:
        row.available_w == null ? "" : String(row.available_w / 1000),
      available_after_failure_kw:
        row.available_after_failure_w == null
          ? ""
          : String(row.available_after_failure_w / 1000),
    };
  return Object.fromEntries(
    Object.entries(row).map(([k, v]) => [k, String(v ?? "")]),
  );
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
  const group = () => {
    const v = require("group_key");
    if (!value.device_groups.some((item) => item.group_key === v))
      throw Error("group_key");
    return v;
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
    case "storage_groups": {
      const mode = require("mode");
      if (mode !== "dedicated" && mode !== "converged" && mode !== "none")
        throw Error("mode");
      const source = cell("source");
      if (source && source !== "existing" && source !== "project")
        throw Error("source");
      return {
        mode,
        source: source === "existing" || source === "project" ? source : undefined,
        network_group: cell("network_group"),
        minimum_host_gbps: number("minimum_host_gbps", 0.000001),
        minimum_member_count: number("minimum_member_count", 1, true),
      };
    }
    case "expansion_groups": {
      const group_key = group();
      const target_quantity = number(
        "target_quantity",
        value.device_groups.find((item) => item.group_key === group_key)!
          .quantity,
        true,
      );
      if (target_quantity == null || target_quantity > 100000)
        throw Error("target_quantity");
      return { group_key, target_quantity };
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
    case "boot_groups":
      return {
        group_key: group(),
        network: require("network"),
        dhcp: cell("dhcp") || undefined,
        dns: cell("dns") || undefined,
        ntp: cell("ntp") || undefined,
        image_origin: cell("image_origin") || undefined,
      };
  }
}

export function SitePlanningInputs({
  value,
  change,
  initialSection,
  disabled,
}: {
  value: Draft;
  change: (value: Draft) => void;
  initialSection?: string;
  disabled?: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [section, setSection] = useState<Section>(
    initialSection && Object.hasOwn(sections, initialSection)
      ? (initialSection as Section)
      : "external_links",
  );
  const [paths, setPaths] = useState(initialSection === "paths");
  const [editing, setEditing] = useState<number>();
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const [paste, setPaste] = useState(false);
  const [pasted, setPasted] = useState("");
  const site = value.site_constraints ?? {};
  const rows: Row[] = site[section] ?? [];
  const setRows = (next: Row[]) =>
    change({ ...value, site_constraints: { ...site, [section]: next } });
  const title = (column: string) =>
    labels[column] ? w(...labels[column]) : column;
  const reset = () => {
    setEditing(undefined);
    setPaste(false);
    setError("");
  };
  const importRows = () => {
    try {
      const next = pasted
        .trim()
        .split(/\r?\n/)
        .filter(Boolean)
        .map((line) => {
          const cells = line.split("\t");
          return rowFrom(
            section,
            Object.fromEntries(
              columns[section].map((k, i) => [k, cells[i] ?? ""]),
            ),
            value,
          );
        });
      setRows([...rows, ...next]);
      setPasted("");
      reset();
    } catch (err) {
      setError(title((err as Error).message));
    }
  };
  return (
    <details
      id="interactive-site-conditions"
      tabIndex={-1}
      open={!!initialSection || undefined}
      className="scroll-mt-4 rounded-xl border bg-card p-4"
    >
      <summary className="cursor-pointer font-medium">
        <Building2 className="mr-2 inline size-4 text-primary" />
        {w("项目交接与现场条件", "Site conditions and handoffs")}
      </summary>
      <fieldset disabled={disabled} className="mt-4 min-w-0 space-y-3">
        <div
          className="flex flex-wrap gap-2"
          aria-label={w("现场条件类型", "Site condition categories")}
        >
          {Object.entries(sections).map(([key, caption]) => (
            <Button
              key={key}
              type="button"
              size="sm"
              variant={!paths && section === key ? "secondary" : "ghost"}
              aria-pressed={!paths && section === key}
              onClick={() => {
                reset();
                setPaths(false);
                setSection(key as Section);
              }}
            >
              {w(caption[0], caption[1])}{" "}
              {(site[key as Section]?.length ?? 0) > 0 &&
                site[key as Section]?.length}
            </Button>
          ))}
          <Button
            type="button"
            size="sm"
            variant={paths ? "secondary" : "ghost"}
            aria-pressed={paths}
            onClick={() => {
              reset();
              setPaths(true);
            }}
          >
            {w("桥架容量", "Cable route capacity")}
          </Button>
        </div>
        {paths ? (
          <PathCapacity value={value} change={change} w={w} />
        ) : (
          <>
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
                        {Object.values(detail)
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
                  setDraft({});
                }}
              >
                {w("添加", "Add")}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => {
                  reset();
                  setPaste(true);
                }}
              >
                <ClipboardPaste />
                {w("从表格粘贴", "Paste spreadsheet rows")}
              </Button>
            </div>
            {editing != null && (
              <div className="space-y-3 rounded-md border p-3">
                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                  {columns[section].map((key) => {
                    const choices =
                      key === "group_key"
                        ? value.device_groups.map((item) => item.group_key)
                        : key === "network_group"
                          ? [
                              ...new Set(
                                value.device_groups.map(
                                  (item) => item.network_group ?? "",
                                ),
                              ),
                            ].filter(Boolean)
                          : key === "network" && section === "boot_groups"
                            ? undefined
                            : options[key];
                    const update = (v: string) =>
                      setDraft((prev) => ({ ...prev, [key]: v }));
                    return (
                      <label key={key} className="grid gap-1 text-sm">
                        {title(key)}
                        {choices ? (
                          <select
                            className="h-9 rounded-md border bg-background px-2"
                            value={draft[key] ?? ""}
                            onChange={(event) => update(event.target.value)}
                          >
                            <option value="">
                              {key === "network_group"
                                ? w("默认网络组", "Default network group")
                                : w("请选择", "Select")}
                            </option>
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
                      </label>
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
            {paste && (
              <div className="space-y-3 rounded-md border p-3">
                <p className="text-xs text-muted-foreground">
                  {w(
                    "按以下列顺序粘贴数据行",
                    "Paste data rows in this column order",
                  )}{" "}
                  · {columns[section].join(" · ")}
                </p>
                <Textarea
                  aria-label={w("粘贴现场条件", "Paste site conditions")}
                  value={pasted}
                  onChange={(event) => setPasted(event.target.value)}
                />
                <Button
                  type="button"
                  size="sm"
                  disabled={!pasted.trim()}
                  onClick={importRows}
                >
                  {w("应用到工程输入", "Apply to project input")}
                </Button>
              </div>
            )}
          </>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {w("请核对", "Check")} {error}
          </p>
        )}
      </fieldset>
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
