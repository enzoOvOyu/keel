import { useState } from "react";
import { ChevronRight, Server } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@keel/ui/components/popover";
import { useEngineeringCopy } from "./CablingTraceShared";
import { useSubgraph, type S, type useTopologySource } from "./query";
import { QueryState } from "./QueryShared";
import type { SetView } from "./shared";

export function installedAssetType(
  value: S["CmdbAsset"]["asset_type"],
  c: ReturnType<typeof useEngineeringCopy>,
) {
  switch (value) {
    case "server":
      return c("服务器", "Server");
    case "compute_tray":
      return c("计算托盘", "Compute tray");
    case "rack_scale_system":
      return c("整柜系统", "Rack-scale system");
    case "management_server":
      return c("管理服务器", "Management server");
    case "storage":
      return c("存储设备", "Storage device");
    default:
      return value;
  }
}

export function InstalledDevices({
  source,
  delivery,
  observedCount,
  rackView,
  set,
}: {
  source: ReturnType<typeof useTopologySource>;
  delivery?: S["ProvisionDelivery"];
  observedCount?: number;
  rackView: boolean;
  set: SetView;
}) {
  const c = useEngineeringCopy();
  const [open, setOpen] = useState(false);
  const [input, setInput] = useState("");
  const [search, setSearch] = useState("");
  const [cursor, setCursor] = useState<string>();
  // The delivery remains discoverable even if its snapshot has no surveyed racks.
  const directory = useSubgraph(
    source,
    {
      view: "assets",
      root_id: undefined,
      network_scope: undefined,
      q: search || undefined,
      cursor,
      limit: 12,
    },
    open,
  );
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <Button size="sm" variant="outline">
          <Server className="size-4" />
          {delivery
            ? c("已交付设备", "Delivered devices")
            : c("已回写设备", "Observed devices")}
          <span className="tabular-nums text-muted-foreground">
            {delivery
              ? delivery.asset_ids.length + "/" + delivery.planned_target_count
              : observedCount}
          </span>
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-[min(25rem,90vw)] p-3">
        <form
          className="mb-2 flex gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            setSearch(input.trim());
            setCursor(undefined);
          }}
        >
          <Input
            value={input}
            onChange={(event) => setInput(event.target.value)}
            aria-label={c("设备名、序列号或 CI", "Device name, serial or CI")}
            placeholder={c("设备名、序列号或 CI", "Device name, serial or CI")}
          />
          <Button type="submit" size="sm" variant="outline">
            {c("搜索", "Search")}
          </Button>
        </form>
        <QueryState query={directory} />
        {directory.data && (
          <>
            <div className="max-h-[48vh] divide-y overflow-y-auto">
              {directory.data.nodes.map((node) => (
                <Button
                  key={node.asset.ci_id}
                  type="button"
                  variant="ghost"
                  className="h-auto w-full justify-between gap-3 px-2 py-2 text-left"
                  onClick={() => {
                    setOpen(false);
                    set({
                      ...(rackView ? { view: "global" } : {}),
                      selected: node.asset.ci_id,
                      selected_kind: "asset",
                    });
                  }}
                >
                  <span className="min-w-0">
                    <span className="block truncate">
                      {node.asset.display_name}
                    </span>
                    <span className="block truncate text-xs font-normal text-muted-foreground">
                      {installedAssetType(node.asset.asset_type, c)}
                      {node.asset.model_name && ` · ${node.asset.model_name}`}
                    </span>
                  </span>
                  <ChevronRight className="size-4 shrink-0 text-muted-foreground" />
                </Button>
              ))}
              {!directory.data.nodes.length && (
                <p className="px-2 py-4 text-sm text-muted-foreground">
                  {c(
                    "当前范围没有匹配设备",
                    "No matching devices in this scope",
                  )}
                </p>
              )}
            </div>
            {(cursor || directory.data.has_more) && (
              <div className="flex items-center justify-end gap-2 border-t pt-2">
                <span className="mr-auto text-xs tabular-nums text-muted-foreground">
                  {directory.data.coverage.total} {c("个匹配", "matches")}
                </span>
                <Button
                  size="sm"
                  variant="ghost"
                  disabled={!cursor}
                  onClick={() => setCursor(undefined)}
                >
                  {c("首页", "First page")}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!directory.data.next_cursor}
                  onClick={() =>
                    setCursor(directory.data.next_cursor ?? undefined)
                  }
                >
                  {c("下一页", "Next page")}
                </Button>
              </div>
            )}
          </>
        )}
      </PopoverContent>
    </Popover>
  );
}
