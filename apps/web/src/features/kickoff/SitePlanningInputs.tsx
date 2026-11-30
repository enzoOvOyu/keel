import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import type { components } from "@keel/api-client/schema";
import { PlanningChoices } from "./InteractiveFields";
import {
  defaultStorageIntent,
  storageMode,
  storageSolutions,
  storageTransports,
  type StorageIntent,
} from "./network-demand";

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
export function ExternalHandoffs({
  value,
  change,
  w,
  network,
}: EditorProps & { network: Row["network"] }) {
  const [editing, setEditing] = useState<Row | null>();
  const [draft, setDraft] = useState<Record<string, string>>({});
  const [error, setError] = useState("");
  const site = value.site_constraints ?? {};
  const rows = site.external_links ?? [];
  const visibleRows = rows.filter((row) => row.network === network);
  const setRows = (next: Row[]) =>
    change({ ...value, site_constraints: { ...site, external_links: next } });
  const title = (column: string) =>
    labels[column] ? w(...labels[column]) : column;
  const reset = () => {
    setEditing(undefined);
    setError("");
  };
  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-center gap-2">
        <h4 className="text-xs font-medium text-muted-foreground">
          {w(...names[network])} · {w("外联", "Handoffs")}
        </h4>
        {editing === undefined && (
          <Button
            type="button"
            size="sm"
            variant="outline"
            onClick={() => {
              setEditing(null);
              setDraft({ network });
            }}
          >
            {w("添加外联", "Add handoff")}
          </Button>
        )}
      </div>
      {visibleRows.length > 0 && (
        <ul className="divide-y rounded-md border">
          {visibleRows.map((row, i) => (
            <li
              key={i}
              className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-sm"
            >
              <div className="min-w-0 break-words">
                <p className="font-medium">{row.label}</p>
                <p className="text-xs text-muted-foreground">
                  {w(...names[row.network])} · {row.local.device} /{" "}
                  {row.local.port}
                  {row.remote && ` ↔ ${row.remote.device} / ${row.remote.port}`}
                  {row.minimum_gbps && ` · ≥ ${row.minimum_gbps} Gbps`}
                </p>
              </div>
              <div className="flex shrink-0 gap-1">
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    setError("");
                    setEditing(row);
                    setDraft(fields(row));
                  }}
                >
                  {w("编辑", "Edit")}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  onClick={() => {
                    if (editing === row) reset();
                    setRows(rows.filter((current) => current !== row));
                  }}
                >
                  {w("移除", "Remove")}
                </Button>
              </div>
            </li>
          ))}
        </ul>
      )}
      {editing !== undefined && (
        <div className="space-y-3 border-l-2 pl-3">
          <div className="grid gap-3 sm:grid-cols-2">
            {columns
              .filter((key) => key !== "network")
              .map((key) => (
                <label
                  key={key}
                  className="grid gap-1 text-xs text-muted-foreground"
                >
                  {title(key)}
                  <Input
                    value={draft[key] ?? ""}
                    type={key === "minimum_gbps" ? "number" : "text"}
                    min={key === "minimum_gbps" ? 0 : undefined}
                    step={key === "minimum_gbps" ? "any" : undefined}
                    onChange={(event) => {
                      const cell = event.target.value;
                      setDraft((prev) => ({ ...prev, [key]: cell }));
                    }}
                  />
                </label>
              ))}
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
                  const next = rowFrom(draft);
                  setRows(
                    editing
                      ? rows.map((row) => (row === editing ? next : row))
                      : [...rows, next],
                  );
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

export function StorageRequirements({
  value,
  change,
  w,
  networkGroup: key,
  hasHosts,
  effective,
  linkRates,
}: EditorProps & {
  networkGroup: string;
  hasHosts: boolean;
  linkRates?: S["KickoffNetworkLinkPreview"][];
  effective?: S["KickoffSiteStorageGroup"];
}) {
  const site = value.site_constraints ?? {};
  const existing = site.storage_groups?.find(
    (item) => item.network_group === key,
  );
  const mode = storageMode(value, key);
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

  const rateHint = (key: "storage_access" | "storage_appliance_access") => {
    const preview = linkRates?.find((item) => item.link === key);
    if (!preview) return null;
    const speeds = preview.compatible_speeds_bps ?? preview.speeds_bps;
    return (
      <span
        className={
          preview.state === "incompatible"
            ? "text-xs text-warning"
            : "text-xs text-muted-foreground"
        }
      >
        {speeds.length
          ? w(
              `所选端口共同支持 ${speeds.map((bps) => bps / 1e9).join(" / ")} Gbps`,
              `Selected ports share ${speeds.map((bps) => bps / 1e9).join(" / ")} Gbps`,
            )
          : w(
              "当前型号和端口模式没有可用的共同线速",
              "The selected models and port modes have no compatible rate",
            )}
      </span>
    );
  };

  if (!hasHosts && mode === "none")
    return (
      <p className="text-sm text-muted-foreground">
        {w(
          "先在设备需求添加接入存储的设备组。",
          "Add a host group in device requirements to plan storage access.",
        )}
      </p>
    );

  return (
    <section className="space-y-3">
      <PlanningChoices
        label={w("存储接入", "Storage access")}
        value={mode}
        options={[
          ["none", w("本期不规划", "Omit from this plan")],
          ["dedicated", w(...names.dedicated)],
          ["converged", w(...names.converged)],
        ]}
        onChange={(mode) =>
          update({
            mode,
            intent:
              mode === "dedicated"
                ? (existing?.intent ?? defaultStorageIntent())
                : undefined,
          })
        }
      />
      {mode === "dedicated" && (
        <div className="space-y-3">
          <PlanningChoices
            label={w("存储方案", "Storage solution")}
            value={existing?.intent?.solution ?? ""}
            options={Object.entries(storageSolutions).map(([key, entry]) => [
              key as StorageIntent["solution"],
              w(entry.label, entry.english),
            ])}
            onChange={(solution) =>
              update({ intent: defaultStorageIntent(solution || undefined) })
            }
          />
          <PlanningChoices
            label={w("存储网络技术", "Storage transport")}
            value={existing?.intent?.transport ?? ""}
            options={Object.entries(storageTransports).map(([key, label]) => [
              key as StorageIntent["transport"],
              label,
            ])}
            onChange={(transport) =>
              transport &&
              update({
                intent: {
                  ...(existing?.intent ?? defaultStorageIntent()),
                  transport,
                },
              })
            }
          />
          <label className="grid w-fit gap-1 text-sm">
            {w(
              "存储设备前端线速（Gbps）",
              "Storage appliance front-end link rate (Gbps)",
            )}
            <Input
              className="w-28"
              type="number"
              min={1}
              max={1600}
              step={1}
              placeholder={String(defaultStorageIntent().link_gbps)}
              value={existing?.intent?.link_gbps || ""}
              onChange={(event) =>
                update({
                  intent: {
                    ...(existing?.intent ?? defaultStorageIntent()),
                    link_gbps: Number(event.target.value),
                  },
                })
              }
              onBlur={() => {
                if (existing?.intent && !existing.intent.link_gbps)
                  update({
                    intent: {
                      ...existing.intent,
                      link_gbps: defaultStorageIntent(existing.intent.solution)
                        .link_gbps,
                    },
                  });
              }}
            />
            {rateHint("storage_appliance_access")}
          </label>
          <label className="grid w-fit gap-1 text-sm">
            {w("主机接入线速（Gbps）", "Host storage link rate (Gbps)")}
            <Input
              className="w-28"
              type="number"
              min={1}
              max={1600}
              step={1}
              value={existing?.intent?.host_link_gbps ?? ""}
              placeholder={String(
                existing?.intent?.link_gbps ?? defaultStorageIntent().link_gbps,
              )}
              onChange={(event) =>
                update({
                  intent: {
                    ...(existing?.intent ?? defaultStorageIntent()),
                    host_link_gbps: Number(event.target.value) || undefined,
                  },
                })
              }
            />
            {rateHint("storage_access")}
          </label>
          {existing?.source === "project" && (
            <label className="grid w-fit gap-1 text-sm">
              {w(
                "独立存储后端线速（Gbps）",
                "Private storage backend link rate (Gbps)",
              )}
              <Input
                className="w-28"
                type="number"
                min={1}
                max={1600}
                step={1}
                value={existing?.intent?.backend_link_gbps ?? ""}
                onChange={(event) =>
                  update({
                    intent: {
                      ...(existing?.intent ?? defaultStorageIntent()),
                      backend_link_gbps:
                        Number(event.target.value) || undefined,
                    },
                  })
                }
              />
            </label>
          )}
        </div>
      )}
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
            {w(
              "每台主机的存储链路合计速率下限（Gbps）",
              "Minimum total storage link rate per host (Gbps)",
            )}
            <Input
              className="w-28"
              type="number"
              min={0}
              value={
                existing?.minimum_host_gbps ??
                effective?.minimum_host_gbps ??
                ""
              }
              onChange={(event) =>
                update({
                  minimum_host_gbps: Number(event.target.value) || undefined,
                })
              }
            />
          </label>
          {(
            [
              [
                "aggregate_read_gbps",
                "全组聚合读需求（Gbps）",
                "Group aggregate read demand (Gbps)",
              ],
              [
                "aggregate_write_gbps",
                "全组聚合写需求（Gbps）",
                "Group aggregate write demand (Gbps)",
              ],
            ] as const
          ).map(([key, zh, en]) => (
            <label
              key={key}
              className="grid gap-1 text-xs text-muted-foreground"
            >
              {w(zh, en)}
              <Input
                className="w-28"
                type="number"
                min={0}
                step="any"
                value={existing?.[key] ?? ""}
                placeholder={w("选填", "Optional")}
                onChange={(event) =>
                  update({ [key]: Number(event.target.value) || undefined })
                }
              />
            </label>
          ))}
          <label className="grid gap-1 text-xs text-muted-foreground">
            {w("每台主机最少独立对端数", "Minimum independent peers per host")}
            <Input
              className="w-24"
              type="number"
              min={1}
              value={
                existing?.minimum_member_count ??
                effective?.minimum_member_count ??
                ""
              }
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
