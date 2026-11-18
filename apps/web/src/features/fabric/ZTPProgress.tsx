import { useTranslation } from "react-i18next";
import { Check, Circle, Loader2 } from "lucide-react";
import type { components } from "@keel/api-client/schema";
type S = components["schemas"];
export function ZTPProgress({
  batch,
  target,
}: {
  batch: S["FabricZTPBatch"];
  target: S["FabricZTPTarget"];
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("en") ? en : zh;
  const initialized = batch.events.some(
    (e) => e.asset_id === target.asset_id && e.kind === "initialized",
  );
  const steps: [string, boolean][] = [
    [w("DHCP 发现", "DHCP discovery"), !!target.lease_seen_at],
    [w("拉取引导脚本", "Fetch bootstrap"), target.downloads > 0],
    [
      batch.boot_mode === "onie"
        ? w("安装系统", "Install NOS")
        : w("已有系统", "Existing NOS"),
      batch.boot_mode !== "onie" || target.status === "reconciled",
    ],
    [
      w("初始化设备", "Initialize device"),
      initialized && target.status === "reconciled",
    ],
    [
      w("管理通道核查", "Management check"),
      target.management_check?.state === "ready",
    ],
    [w("确认纳管", "Confirm managed"), !!target.managed_at],
  ];
  const current = steps.findIndex(([, done]) => !done);
  return (
    <div className="grid grid-cols-2 gap-3 rounded-lg bg-muted/30 p-4 lg:grid-cols-6">
      {steps.map(([name, done], index) => (
        <div key={name} className="flex items-center gap-2 text-sm">
          {done ? (
            <Check className="size-4 shrink-0 text-primary" />
          ) : index === current &&
            target.status !== "failed" &&
            (["installing", "initializing", "downloading"].includes(
              target.workflow_stage || "",
            ) ||
              target.management_check?.state === "checking") ? (
            <Loader2 className="size-4 shrink-0 animate-spin text-primary" />
          ) : (
            <Circle className="size-4 shrink-0 text-muted-foreground" />
          )}
          <span className={done ? "font-medium" : "text-muted-foreground"}>
            {name}
          </span>
        </div>
      ))}
    </div>
  );
}
