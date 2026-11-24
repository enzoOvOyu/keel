import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Archive, ArrowUpRight, Check, Loader2 } from "lucide-react";
import { Link } from "@/routing";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { ErrorNotice } from "../admin/common";

type Report = components["schemas"]["KickoffFabricGapReport"];

export function FabricSpareReview({
  report,
  deployment,
  canPrepare,
  busy,
  error,
  confirm,
}: {
  report: Report;
  deployment?: string;
  canPrepare: boolean;
  busy: boolean;
  error: Error | null;
  confirm: (ids: string[]) => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState<string[]>([]);
  const candidates = report.spare_candidates ?? [];
  const confirmed = report.confirmed_spare_count ?? 0;
  const total = report.spare_candidate_count ?? candidates.length;
  const fabric = new URLSearchParams({
    input_revision: report.cmdb_revision_id,
  });
  const stock = new URLSearchParams();
  if (deployment) {
    fabric.set("deployment_id", deployment);
    stock.set("deployment_id", deployment);
  }
  const hasNetworkDevices = !report.items.some(
    (item) => item.code === "network_devices",
  );

  return (
    <>
      {total > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
          <div className="flex items-start gap-3">
            <Archive className="mt-0.5 size-4 text-muted-foreground" />
            <div>
              <h3 className="text-sm font-medium">
                {w(
                  `${total} 台交换机没有业务端接`,
                  `${total} switches without service links`,
                )}
              </h3>
              <p className="mt-1 text-sm text-muted-foreground">
                {w(
                  "确定留作备件的设备可在这里批量确认。",
                  "Review and select the switches purchased as spares.",
                )}
              </p>
            </div>
          </div>
          {canPrepare && (
            <Button
              variant="outline"
              size="sm"
              onClick={() => setOpen(true)}
              disabled={busy}
            >
              {w("核对备件", "Review spares")}
            </Button>
          )}
        </div>
      )}
      {confirmed > 0 && (
        <div className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
          <div className="flex items-center gap-2 text-sm font-medium">
            <Check className="size-4 text-success" />
            {w(
              `${confirmed} 台已登记为项目备件`,
              `${confirmed} registered project spares`,
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button variant="ghost" size="sm" asChild>
              <Link to={`/cmdb/spares${stock.size ? "?" + stock : ""}`}>
                {w("查看备件库", "Spare inventory")}
              </Link>
            </Button>
            {hasNetworkDevices && (
              <Button variant="outline" size="sm" asChild>
                <Link to={`/fabric/devices?${fabric}`}>
                  {w("交接到 Fabric", "Hand off to Fabric")}
                  <ArrowUpRight />
                </Link>
              </Button>
            )}
          </div>
        </div>
      )}
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="flex flex-col sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {w("确认项目备件", "Confirm project spares")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "勾选确认为备件的交换机。它们将进入备件库，新版 Fabric 输入只带上实施设备。",
                "Select the spare switches. They go into the inventory and the new Fabric input carries implementation targets.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="min-h-0 flex-1 overflow-y-auto px-5">
            <ErrorNotice error={error} />
            <label className="flex items-center gap-3 border-b py-3 text-sm font-medium">
              <Checkbox
                checked={
                  selected.length > 0 &&
                  (selected.length === candidates.length || "indeterminate")
                }
                onCheckedChange={(checked) =>
                  setSelected(
                    checked === true
                      ? candidates.map((item) => item.asset_id)
                      : [],
                  )
                }
              />
              {w("全选当前列表", "Select all shown")}
            </label>
            <div className="divide-y">
              {candidates.map((item) => (
                <label
                  key={item.asset_id}
                  className="flex cursor-pointer items-start gap-3 rounded px-1 py-3 hover:bg-muted/50"
                >
                  <Checkbox
                    className="mt-0.5"
                    checked={selected.includes(item.asset_id)}
                    onCheckedChange={(checked) =>
                      setSelected((ids) =>
                        checked
                          ? [...ids, item.asset_id]
                          : ids.filter((id) => id !== item.asset_id),
                      )
                    }
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block break-all text-sm font-medium">
                      {item.display_name}
                    </span>
                    <span className="block text-xs text-muted-foreground">
                      {[item.model_name, item.device_role]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </span>
                  <span className="max-w-36 text-right text-xs text-muted-foreground">
                    {item.management_connections
                      ? w("仅有带外管理端接", "Management links only")
                      : w("暂无端接", "No links")}
                  </span>
                </label>
              ))}
            </div>
            {total > candidates.length && (
              <p className="py-3 text-xs text-muted-foreground">
                {w(
                  "确认当前选择后可继续处理其余设备。",
                  "Confirm this selection before reviewing more switches.",
                )}
              </p>
            )}
          </div>
          <SheetFooter className="border-t">
            <Button
              disabled={!selected.length || busy}
              onClick={() => confirm(selected)}
            >
              {busy && <Loader2 className="animate-spin" />}
              {w(
                `确认 ${selected.length} 台为备件`,
                `Confirm ${selected.length} spares`,
              )}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>
    </>
  );
}
