import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import { selectStyle } from "./WorkbenchControls";
import {
  executeHeaders,
  type Scope,
  type S,
  type Target,
  type Words,
} from "./ExecutionShared";

type Source = S["ProvisionImplementationTargetInput"];
type Choice = S["ProvisionNICSelection"];

export function InstalledInterfaces({
  sources,
  targets,
  batch,
  scope,
  cacheKey,
  w,
}: {
  sources: Source[];
  targets: Target[];
  batch: string;
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
}) {
  const [id, setId] = useState("");
  const device = sources.find((s) => s.target_id === id) ?? sources[0];
  if (!device) return null;
  const needsCollection = new Set(
    sources
      .filter(
        (s) =>
          !s.discovered_nics?.length ||
          s.discovered_nics.some((n) => !n.permanent_mac) ||
          s.nic_bindings?.some(
            (b) => b.state === "conflict" || b.state === "unmatched",
          ),
      )
      .map((s) => s.target_id),
  );
  const eligible = targets.filter(
    (t) =>
      needsCollection.has(t.target_id) &&
      t.state === "installed" &&
      t.discovery_state !== "pending" &&
      t.baseline?.state !== "pending",
  );
  const target = targets.find((t) => t.target_id === device.target_id);
  return (
    <section className="space-y-3 border-b pb-4">
      <div className="flex flex-wrap items-center gap-3">
        <h3 className="text-sm font-semibold">
          {w("装机回采的物理网卡", "Installed physical NICs")}
        </h3>
        <select
          aria-label={w("查看服务器网卡", "Inspect server NICs")}
          className={selectStyle}
          value={device.target_id}
          onChange={(e) => setId(e.target.value)}
        >
          {sources.map((s) => (
            <option key={s.target_id} value={s.target_id}>
              {s.label || s.target_id}
            </option>
          ))}
        </select>
        <span className="text-xs text-muted-foreground">
          {device.discovered_nics?.length ?? "—"}{" "}
          {w("个物理口", "physical ports")}
        </span>
      </div>
      {scope.permissions.includes("provision.execute") &&
        eligible.length > 0 && (
          <CollectInterfaces
            key={batch + "/" + sources.map((s) => s.target_id).join("/")}
            targets={eligible}
            batch={batch}
            scope={scope}
            cacheKey={cacheKey}
            w={w}
          />
        )}
      {device.discovered_nics?.length ? (
        <div className="max-h-48 overflow-auto">
          <table className="w-full text-left text-sm">
            <thead className="sticky top-0 bg-card text-xs text-muted-foreground">
              <tr>
                {[
                  w("系统接口", "Interface"),
                  w("MAC 地址", "MAC address"),
                  "PCI / RDMA",
                  w("发现的邻居", "Observed neighbor"),
                ].map((v) => (
                  <th className="px-2 py-1 font-medium" key={v}>
                    {v}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y">
              {device.discovered_nics.map((n) => (
                <tr key={n.name}>
                  <td className="px-2 py-1 font-mono">{n.name}</td>
                  <td className="px-2">
                    {n.permanent_mac && (
                      <div>
                        <span className="font-mono">{n.permanent_mac}</span>{" "}
                        <span className="text-xs text-muted-foreground">
                          {w("永久", "permanent")}
                        </span>
                      </div>
                    )}
                    {n.mac_address && n.mac_address !== n.permanent_mac && (
                      <div>
                        <span className="font-mono">{n.mac_address}</span>{" "}
                        <span className="text-xs text-muted-foreground">
                          {w("当前", "current")}
                        </span>
                      </div>
                    )}
                    {!n.mac_address && !n.permanent_mac && "—"}
                  </td>
                  <td className="px-2 font-mono">
                    {[n.pci_bdf, n.rdma_device].filter(Boolean).join(" · ") ||
                      "—"}
                  </td>
                  <td className="px-2">
                    {n.neighbors
                      ?.map((p) => p.system + " / " + (p.description || p.port))
                      .join(", ") || "—"}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">
          {device.discovered_nics
            ? w(
                "本次回采未发现物理网口。",
                "This collection found no physical ports.",
              )
            : target?.discovery_state === "pending"
              ? w(
                  "正在采集该服务器的物理网卡。",
                  "Collecting physical NICs from this server.",
                )
              : target?.state === "installed"
                ? w(
                    "此台已装机，现有回执未包含物理网卡。",
                    "This installed server has no physical NIC inventory in its receipt.",
                  )
                : w(
                    "服务器首启后会回传物理网卡。",
                    "Physical NICs are reported on the first boot.",
                  )}
        </p>
      )}
      {target?.discovery_message && (
        <p className="text-sm text-muted-foreground">
          {target.discovery_message}
        </p>
      )}
    </section>
  );
}

function CollectInterfaces({
  targets,
  batch,
  scope,
  cacheKey,
  w,
}: {
  targets: Target[];
  batch: string;
  scope: Scope;
  cacheKey: unknown[];
  w: Words;
}) {
  const [open, setOpen] = useState(false);
  const [credential, setCredential] = useState("");
  const [username, setUsername] = useState<string>();
  const cache = useQueryClient();
  const request = useRef<{ body: string; key: string } | undefined>(undefined);
  const options = useQuery({
    queryKey: [...cacheKey, "ssh-options"],
    enabled: open,
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": scope.project } },
        })
        .then(unwrap),
  });
  const first = targets[0]?.ssh_access;
  const common =
    first &&
    targets.every(
      (t) =>
        t.ssh_access?.credential_ref === first.credential_ref &&
        t.ssh_access?.username === first.username,
    )
      ? first
      : undefined;
  const profiles = options.data?.profiles ?? [];
  const ref =
    credential ||
    common?.credential_ref ||
    (profiles.length === 1 ? profiles[0].credential_ref : "");
  const user = (username ?? common?.username ?? "").trim();
  const collect = useMutation({
    mutationFn: () => {
      const body = {
        target_ids: targets.map((t) => t.target_id).sort(),
        credential_ref: ref,
        username: user,
      };
      const hash = JSON.stringify(body);
      if (request.current?.body !== hash)
        request.current = { body: hash, key: newPlanningID() };
      return api
        .POST("/provision/batches/{batch_id}/baseline", {
          params: {
            path: { batch_id: batch },
            header: executeHeaders(request.current.key),
          },
          body,
        })
        .then(unwrap);
    },
    onSuccess: () => {
      setOpen(false);
      request.current = undefined;
      void cache.invalidateQueries({ queryKey: [...cacheKey, "batch", batch] });
    },
  });
  if (!open)
    return (
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        {w("采集本组网卡", "Collect group NICs")} · {targets.length}
      </Button>
    );
  return (
    <div className="flex flex-wrap items-end gap-2">
      <label className="grid gap-1 text-xs">
        {w("项目 SSH 密钥", "Project SSH key")}
        <select
          className={selectStyle}
          value={ref}
          onChange={(e) => setCredential(e.target.value)}
        >
          <option value="">{w("选择密钥", "Select a key")}</option>
          {profiles.map((p) => (
            <option value={p.credential_ref} key={p.credential_ref}>
              {p.name}
            </option>
          ))}
        </select>
      </label>
      <label className="grid gap-1 text-xs">
        {w("已安装系统的登录用户", "Installed OS login")}
        <Input
          className="w-36"
          value={username ?? common?.username ?? ""}
          onChange={(e) => setUsername(e.target.value)}
        />
      </label>
      <Button
        size="sm"
        disabled={!ref || !user || collect.isPending}
        onClick={() => collect.mutate()}
      >
        {w("开始只读采集", "Start read-only collection")} · {targets.length}
      </Button>
      <Button size="sm" variant="ghost" onClick={() => setOpen(false)}>
        {w("取消", "Cancel")}
      </Button>
      <ErrorNotice error={options.error || collect.error} />
    </div>
  );
}

export function PlanPortBinding({
  portId,
  source,
  choices,
  change,
  writable,
  w,
}: {
  portId: string;
  source: Source;
  choices: Choice[];
  change: (v: Choice[]) => void;
  writable: boolean;
  w: Words;
}) {
  const [editing, setEditing] = useState(false);
  const status = source.nic_bindings?.find((b) => b.port_id === portId);
  if (!status) return null;
  const chosen = choices.find(
    (v) => v.target_id === source.target_id && v.port_id === portId,
  );
  const remaining = choices.filter((v) => v !== chosen);
  const possible = (source.discovered_nics ?? []).filter(
    (n) =>
      n.permanent_mac &&
      !remaining.some(
        (v) =>
          v.target_id === source.target_id &&
          v.permanent_mac === n.permanent_mac,
      ) &&
      !(source.nic_bindings ?? []).some(
        (b) =>
          b.port_id !== portId &&
          b.state === "matched" &&
          b.permanent_mac === n.permanent_mac,
      ),
  );
  if (editing && writable)
    return (
      <select
        autoFocus
        aria-label={w("选择本机物理网口", "Choose local physical port")}
        className={selectStyle}
        value={chosen?.permanent_mac ?? ""}
        onBlur={() => setEditing(false)}
        onChange={(e) => {
          change(
            e.target.value
              ? [
                  ...remaining,
                  {
                    target_id: source.target_id,
                    port_id: portId,
                    permanent_mac: e.target.value,
                  },
                ]
              : remaining,
          );
          setEditing(false);
        }}
      >
        <option value="">{w("自动绑定", "Automatic binding")}</option>
        {possible.map((n) => (
          <option key={n.name} value={n.permanent_mac}>
            {n.name} · {n.permanent_mac} {n.pci_bdf}
          </option>
        ))}
      </select>
    );
  const text = chosen
    ? (source.discovered_nics?.find(
        (n) => n.permanent_mac === chosen.permanent_mac,
      )?.name ?? chosen.permanent_mac)
    : status.state === "matched"
      ? status.nic_name
      : status.state === "awaiting_inventory"
        ? w("待装机回采", "Awaiting inventory")
        : status.state === "conflict"
          ? w("接线或端口身份冲突", "Wiring or identity conflict")
          : w("已回采，待绑定", "Collected, binding needed");
  return (
    <span className="flex items-center gap-2 text-xs text-muted-foreground">
      {text}
      {writable &&
        (chosen || status.state === "unmatched") &&
        possible.length > 0 && (
          <Button
            type="button"
            variant="link"
            size="sm"
            className="h-6 px-0"
            onClick={() => setEditing(true)}
          >
            {w("选择网口", "Select NIC")}
          </Button>
        )}
    </span>
  );
}
