import { useQuery } from "@tanstack/react-query";
import { Cable, Copy, Download } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { useState } from "react";
import { DateValue, ErrorNotice } from "../admin/common";
import { short } from "./ExecutionShared";
import { supportsNetworkBoot } from "./TargetKind";
import type { Target, Words } from "./ExecutionShared";

export function normalizeBootMAC(value: string) {
  return value.trim().replaceAll("-", ":").toLowerCase();
}

export function isBootMAC(value: string) {
  const mac = normalizeBootMAC(value);
  return (
    /^(?:[\da-f]{2}:){5}[\da-f]{2}$/i.test(mac) &&
    Number.parseInt(mac.slice(0, 2), 16) % 2 === 0 &&
    mac !== "00:00:00:00:00:00"
  );
}

export function hasImageDigest(value?: string) {
  return !!value && /^[a-f0-9]{64}$/.test(value);
}

export function expiredBoot(target: Target, now: number) {
  return (
    target.state === "armed" &&
    !!target.boot_expires_at &&
    Date.parse(target.boot_expires_at) <= now
  );
}

export const pxeStatusLabels = {
  missing_mac: ["缺启动 MAC", "Missing boot MAC"],
  ready: ["引导参数齐全", "Boot inputs complete"],
  onsite: ["由现场启动", "On-site boot"],
  unknown: ["缺启动方式", "Missing boot method"],
  missing_disk: ["缺目标盘", "Missing target disk"],
  missing_image: ["镜像校验信息缺失", "Missing image checksum"],
  queued: ["准备排队中", "Queued for preparation"],
  preparing: ["正在准备引导", "Preparing boot"],
  preparation_failed: ["引导准备失败", "Boot preparation failed"],
  expired: ["引导许可已到期", "Boot authorization expired"],
  waiting: ["引导待现场启动", "Boot prepared, awaiting site start"],
  installing: ["安装中", "Installing"],
  installed: ["已安装", "Installed"],
  failed: ["安装失败", "Installation failed"],
  cancelled: ["已撤销", "Withdrawn"],
} as const;

export function pxeStatus(
  target: Target,
  now: number,
  method = target.boot_method,
  mac = target.boot_mac,
  disk = target.target_disk,
  image = target.image_digest,
): keyof typeof pxeStatusLabels {
  if (target.boot_preparation_state === "queued") return "queued";
  if (target.boot_preparation_state === "running") return "preparing";
  if (target.boot_preparation_state === "failed") return "preparation_failed";
  if (expiredBoot(target, now)) return "expired";
  if (target.state === "armed") return "waiting";
  if (target.state !== "prepared") return target.state;
  if (!method) return "unknown";
  if (!supportsNetworkBoot(method)) return "onsite";
  if (!disk) return "missing_disk";
  if (!hasImageDigest(image)) return "missing_image";
  return isBootMAC(mac ?? "") ? "ready" : "missing_mac";
}

export function BootState({
  status,
  w,
}: {
  status: keyof typeof pxeStatusLabels;
  w: Words;
}) {
  const [zh, en] = pxeStatusLabels[status];
  return (
    <Badge
      variant={
        status === "failed" || status === "preparation_failed"
          ? "destructive"
          : status === "installed"
            ? "secondary"
            : "outline"
      }
    >
      {w(zh, en)}
    </Badge>
  );
}

function download(content: string, contentType: string, filename: string) {
  const url = URL.createObjectURL(new Blob([content], { type: contentType }));
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}

const csvCell = (value: string) => {
  const safe = /^[\s\uFEFF]*[=+@-]/.test(value) ? "'" + value : value;
  return '"' + safe.replaceAll('"', '""') + '"';
};

export function downloadBootReport(
  batchID: string,
  targets: Target[],
  now: number,
  w: Words,
) {
  const rows = [
    [
      w("设备", "Device"),
      w("资产 ID", "Asset ID"),
      w("状态", "State"),
      w("启动网卡 MAC", "Boot NIC MAC"),
      w("尝试", "Attempt"),
      w("引导到期时间", "Boot expiration"),
      w("最后更新", "Last update"),
      w("回报", "Report"),
    ],
    ...targets.map((target) => [
      target.display_name,
      target.asset_id,
      w(
        pxeStatusLabels[pxeStatus(target, now)][0],
        pxeStatusLabels[pxeStatus(target, now)][1],
      ),
      target.boot_mac ?? "",
      String(target.attempt),
      target.boot_expires_at ?? "",
      target.updated_at,
      target.boot_preparation_message ?? target.message ?? "",
    ]),
  ];
  download(
    "\uFEFF" + rows.map((row) => row.map(csvCell).join(",")).join("\r\n"),
    "text/csv;charset=utf-8",
    "keel-pxe-" + short(batchID) + ".csv",
  );
}

export function PxeHandoff({
  batchID,
  cacheKey,
  activeCount,
  w,
  now,
}: {
  batchID: string;
  cacheKey: unknown[];
  activeCount: number;
  w: Words;
  now: number;
}) {
  const [open, setOpen] = useState(false);
  const [copied, setCopied] = useState("");
  const handoff = useQuery({
    queryKey: [...cacheKey, "boot-handoff", batchID, activeCount],
    enabled: open,
    retry: false,
    gcTime: 0,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/batches/{batch_id}/boot-reservations", {
          signal,
          params: { path: { batch_id: batchID } },
        })
        .then(unwrap),
  });
  const items =
    handoff.data?.items.filter((item) => Date.parse(item.expires_at) > now) ??
    [];
  const kea = items.flatMap((item) =>
    item.kea_reservation ? [item.kea_reservation] : [],
  );
  return (
    <section className="rounded-xl border bg-card">
      <div className="flex flex-wrap items-center justify-between gap-2 p-4">
        <div>
          <h2 className="font-semibold">
            {w("现场引导交接", "Site boot handoff")}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {w(
              "将 DHCP 预留应用到装机网络，从目标网口启动设备后在本批查看安装回报。",
              "Apply the DHCP reservations on the installation network, boot each device from its selected port, then track its installer reports here.",
            )}
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          <Cable />{" "}
          {open
            ? w("收起引导交接", "Hide boot handoff")
            : w("查看引导交接", "View boot handoff")}
        </Button>
      </div>
      {open && (
        <div className="space-y-3 border-t p-4">
          <ErrorNotice error={handoff.error} retry={() => handoff.refetch()} />
          {handoff.isPending && <Skeleton className="h-16" />}
          {handoff.isSuccess && !items.length && (
            <p className="text-sm text-muted-foreground">
              {w(
                "当前没有有效的引导许可。选取就绪目标准备引导后再查看。",
                "No active boot authorizations. Prepare boot for ready targets to view their handoff.",
              )}
            </p>
          )}
          {!!kea.length && (
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                download(
                  JSON.stringify(kea, null, 2) + "\n",
                  "application/json",
                  "keel-pxe-kea-" + short(batchID) + ".json",
                )
              }
            >
              <Download /> {w("下载 Kea 预留数据", "Download Kea reservations")}
            </Button>
          )}
          {!!items.length && kea.length < items.length && (
            <p className="text-xs text-muted-foreground">
              {w(
                "无 Kea 子网的设备使用现场 DHCP 配置中的启动地址。",
                "Use the boot address in site DHCP for devices without a Kea subnet.",
              )}
            </p>
          )}
          {!!items.length && (
            <ul className="max-h-80 divide-y overflow-auto rounded-md border">
              {items.map(({ target, boot_url, expires_at }) => (
                <li key={target.target_id} className="space-y-1 p-3 text-sm">
                  <div className="flex flex-wrap items-center justify-between gap-1">
                    <strong>{target.display_name}</strong>
                    <span className="text-xs text-muted-foreground">
                      {w("到期", "Expires")} · <DateValue value={expires_at} />
                    </span>
                  </div>
                  <div className="flex items-center gap-2">
                    <code className="min-w-0 flex-1 select-all break-all text-xs">
                      {boot_url}
                    </code>
                    {navigator.clipboard && (
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        title={w("复制地址", "Copy address")}
                        aria-label={w(
                          `复制 ${target.display_name} 的引导地址`,
                          `Copy boot address for ${target.display_name}`,
                        )}
                        onClick={() => {
                          void navigator.clipboard.writeText(boot_url).then(
                            () =>
                              setCopied(
                                w("已复制引导地址", "Boot address copied"),
                              ),
                            () =>
                              setCopied(
                                w(
                                  "可直接选中地址复制",
                                  "Select and copy the boot address",
                                ),
                              ),
                          );
                        }}
                      >
                        <Copy />
                      </Button>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          )}
          <p role="status" className="text-xs text-muted-foreground">
            {copied}
          </p>
        </div>
      )}
    </section>
  );
}
