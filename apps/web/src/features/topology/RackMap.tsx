import { Handle, Position, type Node, type NodeProps } from "@xyflow/react";
import { Server, Network, Box, Rows3, ArrowUpRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import type { S } from "./query";
import type { SetView } from "./shared";

type RackMapData = {
  rack: S["TopologyGroup"];
  summary?: S["TopologyRackSummary"];
  active: boolean;
  related: boolean;
  dimmed: boolean;
  selected: string | null;
  set: SetView;
};

// A schematic location index: rows are registered devices, never inferred room coordinates.
export function RackMapNode({ data }: NodeProps<Node<RackMapData>>) {
  const { t } = useTranslation();
  const { rack, summary, active, related, dimmed, selected, set } = data;
  const devices = [...(summary?.placement_preview ?? [])].sort(
    (a, b) => b.u_start - a.u_start || a.asset_id.localeCompare(b.asset_id),
  );
  const focus = () =>
    set({
      global_uplink_cursor: null,
      global_focus: rack.ci_id,
      rack: rack.ci_id,
      global_mode: null,
      global_directory: null,
      member: null,
      bundle: null,
      selected: null,
      selected_kind: null,
    });
  return (
    <section
      className={`relative w-[280px] transition-opacity ${dimmed ? "opacity-30" : "opacity-100"}`}
      data-rack-map={rack.ci_id}
      aria-label={rack.label}
    >
      <Handle
        type="target"
        position={Position.Left}
        id="in"
        className="!bg-primary"
      />
      <Handle
        type="source"
        position={Position.Right}
        id="out"
        className="!bg-primary"
      />
      <Button
        variant="ghost"
        className={`nodrag mb-2 h-9 w-full justify-between px-1 ${active ? "text-primary" : ""}`}
        onClick={focus}
        aria-pressed={active}
      >
        <span className="flex min-w-0 items-center gap-2">
          <Rows3 className="size-4 shrink-0" />
          <span className="truncate font-semibold">{rack.label}</span>
        </span>
        <span className="text-xs font-normal text-muted-foreground">
          {summary?.device_count ?? rack.asset_count} {t("globalTopo.devices")}
        </span>
      </Button>
      <div
        className={`relative border-x-[5px] border-y rounded-sm bg-surface p-2 ${active ? "border-primary ring-2 ring-primary/15" : related ? "border-primary/45" : "border-border-strong"}`}
      >
        <div className="nodrag nowheel h-[158px] space-y-1 overflow-y-auto pr-1">
          {devices.map((device) => {
            const Icon =
              device.asset_type === "server"
                ? Server
                : device.asset_type === "switch"
                  ? Network
                  : Box;
            return (
              <Button
                key={device.asset_id}
                size="sm"
                variant={selected === device.asset_id ? "secondary" : "ghost"}
                className="h-8 w-full justify-start gap-2 rounded-sm border border-border/70 bg-muted/20 px-2 text-xs font-normal"
                title={device.display_name}
                onClick={() =>
                  set({
                    selected: device.asset_id,
                    selected_kind: "asset",
                    rack: rack.ci_id,
                    global_focus: rack.ci_id,
                  })
                }
              >
                <span className="w-7 shrink-0 font-mono text-[10px] text-muted-foreground">
                  U{device.u_start}
                </span>
                <Icon
                  className={`size-3.5 shrink-0 ${device.asset_type === "switch" ? "text-primary" : "text-muted-foreground"}`}
                />
                <span className="truncate">{device.display_name}</span>
              </Button>
            );
          })}
          {!devices.length && (
            <p className="px-2 py-5 text-xs text-muted-foreground">
              {t("globalTopo.noDevicePreview")}
            </p>
          )}
        </div>
        <div className="mt-2 flex h-6 items-center justify-between border-t pt-2 text-[10px] text-muted-foreground">
          <span>
            {summary?.rack_height_u != null ? `${summary.rack_height_u}U` : ""}
          </span>
          <Button
            variant="ghost"
            size="sm"
            className="h-6 px-1 text-[11px]"
            onClick={() =>
              set({
                global_focus: rack.ci_id,
                rack: rack.ci_id,
                global_mode: "matrix",
                global_directory: summary?.preview_partial ? "1" : null,
                selected: null,
                member: null,
              })
            }
          >
            {t(
              summary?.preview_partial
                ? "globalTopo.moreDevices"
                : "globalTopo.inspectConnections",
            )}
            <ArrowUpRight className="size-3" />
          </Button>
        </div>
      </div>
    </section>
  );
}
