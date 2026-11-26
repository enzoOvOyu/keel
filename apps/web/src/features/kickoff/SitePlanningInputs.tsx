import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import type { components } from "@keel/api-client/schema";

type S = components["schemas"];
type Draft = S["KickoffInteractiveInput"];
const columns = [
  "label",
  "network",
  "local_device",
  "local_port",
  "remote_device",
  "remote_port",
  "minimum_gbps",
];
const labels: Record<string, [string, string]> = {
  label: ["名称", "Name"],
  network: ["网络", "Network"],
  local_device: ["本端设备", "Local device"],
  local_port: ["本端型号端口路径", "Local port template path"],
  remote_device: ["对端设备", "Peer device"],
  remote_port: ["对端型号端口路径", "Peer port template path"],
  minimum_gbps: ["最低速率 Gbps", "Minimum Gbps"],
  dhcp: ["DHCP", "DHCP"],
  dns: ["DNS", "DNS"],
  ntp: ["NTP", "NTP"],
  image_origin: ["镜像服务编号或名称", "Image service reference"],
};
type Row = S["KickoffSiteExternalLink"];

const names: Record<string, [string, string]> = {
  dedicated: ["独立存储网", "Dedicated"],
  converged: ["与带内共网", "Converged"],
  existing: ["接入已有存储", "Existing storage"],
  project: ["项目内存储", "Project storage"],
  management: ["带内管理", "In-band management"],
  storage: ["存储", "Storage"],
  oob: ["带外管理", "OOB management"],
};

function fields(row: Row): Record<string, string> {
  return {
    label: row.label,
    network: row.network,
    local_device: row.local.device,
    local_port: row.local.port,
    remote_device: row.remote?.device ?? "",
    remote_port: row.remote?.port ?? "",
    minimum_gbps: row.minimum_gbps?.toString() ?? "",
  };
}

function rowFrom(vals: Record<string, string>): Row {
  const cell = (key: string) => vals[key]?.trim() ?? "";
  const require = (key: string) => {
    const v = cell(key);
    if (!v) throw Error(key);
    return v;
  };
  const network = require("network");
  if (network !== "management" && network !== "storage" && network !== "oob")
    throw Error("network");
  const minimum = cell("minimum_gbps");
  const minimumGbps = Number(minimum);
  if (minimum && (!Number.isFinite(minimumGbps) || minimumGbps <= 0))
    throw Error("minimum_gbps");
  return {
    label: require("label"),
    network,
    local: { device: require("local_device"), port: require("local_port") },
    remote:
      cell("remote_device") || cell("remote_port")
        ? { device: require("remote_device"), port: require("remote_port") }
        : undefined,
    minimum_gbps: minimum ? minimumGbps : undefined,
  };
}

type Word = (zh: string, en: string) => string;
type EditorProps = {
  value: Draft;
  change: (value: Draft) => void;
  w: Word;
};
export function ExternalHandoffs({ value, change, w }: EditorProps) {
  const [editing, setEditing] = useState<number>();
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const site = value.site_constraints ?? {};
  const rows = site.external_links ?? [];
  const setRows = (next: Row[]) =>
    change({ ...value, site_constraints: { ...site, external_links: next } });
  const title = (column: string) =>
    labels[column] ? w(...labels[column]) : column;
  const reset = () => {
    setEditing(undefined);
    setError("");
  };
  return (
    <section
      id={siteInputAnchor("external_links")}
      tabIndex={-1}
      className="scroll-mt-4 space-y-3 border-t pt-4"
    >
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-sm font-medium">
          {w("客户外联", "External handoffs")}
        </h3>
        {editing == null && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => {
              setEditing(rows.length);
              setDraft({ network: "management" });
            }}
          >
            {w("添加外联", "Add handoff")}
          </Button>
        )}
      </div>
      {rows.length > 0 && (
        <ul className="divide-y">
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
                    .map((item) => (names[item] ? w(...names[item]) : item))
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
      {editing != null && (
        <div className="space-y-3 border-l-2 pl-3">
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {columns.map((key) => {
              const update = (v: string) =>
                setDraft((prev) => ({ ...prev, [key]: v }));
              return (
                <label key={key} className="grid gap-1 text-sm">
                  {title(key)}
                  {key === "network" ? (
                    <select
                      className="h-9 rounded-md border bg-background px-2"
                      value={draft[key] ?? ""}
                      onChange={(event) => update(event.target.value)}
                    >
                      {["management", "storage", "oob"].map((choice) => (
                        <option value={choice} key={choice}>
                          {w(...names[choice])}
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
          <div className="flex justify-end gap-2">
            <Button type="button" size="sm" variant="ghost" onClick={reset}>
              {w("取消", "Cancel")}
            </Button>
            <Button
              type="button"
              size="sm"
              onClick={() => {
                try {
                  const next = [...rows];
                  next[editing] = rowFrom(draft);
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
        </div>
      )}
      {error && (
        <p role="alert" className="text-sm text-destructive">
          {w("请核对", "Check")} {error}
        </p>
      )}
    </section>
  );
}

export function siteInputAnchor(section: string) {
  return "interactive-site-" + section;
}

export function StorageRequirements({ value, change, w }: EditorProps) {
  const groups = [
    ...new Set(value.device_groups.map((g) => g.network_group ?? "")),
  ];
  const [selected, setSelected] = useState(groups[0] ?? "");
  const key = groups.includes(selected) ? selected : (groups[0] ?? "");
  const site = value.site_constraints ?? {};
  const existing = site.storage_groups?.find(
    (item) => item.network_group === key,
  );
  const mode = existing?.mode ?? (value.include_storage ? "dedicated" : "none");
  const update = (patch: Partial<S["KickoffSiteStorageGroup"]>) => {
    const rows = (site.storage_groups ?? []).filter(
      (item) => item.network_group !== key,
    );
    change({
      ...value,
      site_constraints: {
        ...site,
        storage_groups: [
          ...rows,
          { ...existing, network_group: key, mode, ...patch },
        ],
      },
    });
  };

  return (
    <section
      id={siteInputAnchor("storage_groups")}
      tabIndex={-1}
      className="scroll-mt-4 space-y-3 border-t pt-4"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-medium">
          {w("存储接入", "Storage access")}
        </h3>
        {groups.length > 1 && (
          <div
            className="flex flex-wrap gap-1"
            role="group"
            aria-label={w("网络组", "Network group")}
          >
            {groups.map((group) => (
              <Button
                key={group}
                type="button"
                size="sm"
                variant={group === key ? "secondary" : "ghost"}
                aria-pressed={group === key}
                onClick={() => setSelected(group)}
              >
                {group || w("默认网络组", "Default network group")}
              </Button>
            ))}
          </div>
        )}
      </div>
      <div
        className="flex flex-wrap items-center gap-2"
        role="group"
        aria-label={w("存储组网", "Storage network mode")}
      >
        {(["dedicated", "converged"] as const).map((choice) => (
          <Button
            key={choice}
            type="button"
            size="sm"
            variant={mode === choice ? "secondary" : "outline"}
            aria-pressed={mode === choice}
            onClick={() => update({ mode: choice })}
          >
            {w(...names[choice])}
          </Button>
        ))}
        {mode !== "none" && (
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => update({ mode: "none" })}
          >
            {w("取消接入", "Clear storage access")}
          </Button>
        )}
      </div>
      {mode !== "none" && (
        <div className="flex flex-wrap items-end gap-x-5 gap-y-3">
          <div className="space-y-1">
            <div className="text-xs text-muted-foreground">
              {w("存储来源", "Storage source")}
            </div>
            <div
              className="flex flex-wrap gap-1"
              role="group"
              aria-label={w("存储来源", "Storage source")}
            >
              {(["existing", "project"] as const).map((source) => (
                <Button
                  key={source}
                  type="button"
                  size="sm"
                  variant={existing?.source === source ? "secondary" : "ghost"}
                  aria-pressed={existing?.source === source}
                  onClick={() =>
                    update({
                      source: existing?.source === source ? undefined : source,
                    })
                  }
                >
                  {w(...names[source])}
                </Button>
              ))}
            </div>
          </div>
          <label className="grid gap-1 text-xs text-muted-foreground">
            {w("主机链路速率下限（Gbps）", "Minimum link rate per host (Gbps)")}
            <Input
              className="w-28"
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
          <label className="grid gap-1 text-xs text-muted-foreground">
            {w("最少独立对端", "Minimum independent peers")}
            <Input
              className="w-24"
              type="number"
              min={1}
              value={existing?.minimum_member_count ?? ""}
              onChange={(event) =>
                update({
                  minimum_member_count: Number(event.target.value) || undefined,
                })
              }
            />
          </label>
        </div>
      )}
    </section>
  );
}

export function BootRequirements({
  value,
  change,
  w,
  groupKey,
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
    <section className="border-t pt-4">
      <h3 className="text-sm font-medium">{w("装机网络", "Boot network")}</h3>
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
    </section>
  );
}
