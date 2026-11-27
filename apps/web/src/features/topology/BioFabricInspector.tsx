import { ArrowLeft, ArrowRight, Focus, X } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { useEngineeringCopy, type QuerySource } from "./CablingTraceShared";
import {
  MemberEndpoint,
  openMemberTrace,
  Pager,
  QueryState,
} from "./QueryShared";
import { useConnections, type MemberQuery } from "./query";
import type { SetView } from "./shared";
import type { BioWindow } from "./biofabric-model";

export function BioFabricInspector({
  collection,
  source,
  set,
  graph,
  graphPending,
  waitForCable,
  cable,
  device,
  exception,
  onLocate,
  onClose,
}: {
  collection: Partial<MemberQuery>;
  source: QuerySource;
  set: SetView;
  graph: BioWindow;
  graphPending: boolean;
  waitForCable: boolean;
  cable?: string;
  device?: string;
  exception?: { cable?: string; connection?: string };
  onLocate: (cable: string, device?: string) => void;
  onClose: () => void;
}) {
  const c = useEngineeringCopy();
  const detailCable = exception ? exception.cable : cable;
  const detail = useConnections(
    source,
    {
      ...collection,
      view: "connections",
      cable_id: detailCable ?? collection.cable_id,
      connection_id: exception?.connection ?? collection.connection_id,
      asset_id:
        collection.asset_id ??
        (!detailCable && !exception ? device : undefined),
      cursor: source.params.get("bio_member_cursor") || undefined,
      limit: 25,
    },
    !waitForCable || !!detailCable,
  );
  const title = detailCable
    ? c("线缆端接", "Cable terminations")
    : exception
      ? c("无绑定线缆的端接记录", "Termination without a cable")
      : (graph.rows.find((row) => row.device_id === device)?.label ??
        c("设备端接", "Device terminations"));
  const terminations = detail.data?.items ?? [];
  const owner =
    device || graph.rows.find((row) => row.row === graph.focus_row)?.device_id;
  return (
    <aside className="bio2-inspector" aria-label={title}>
      <div className="bio2-inspector-bar">
        <div>
          <h3>{title}</h3>
          {detailCable && <code>{detailCable}</code>}
        </div>
        <div className="flex gap-1">
          {!exception && cable && (
            <>
              <Button
                size="icon"
                variant="ghost"
                aria-label={c("同设备上一条线缆", "Previous cable for device")}
                disabled={graphPending || !graph.previous_cable_id}
                onClick={() =>
                  graph.previous_cable_id &&
                  onLocate(graph.previous_cable_id, owner)
                }
              >
                <ArrowLeft />
              </Button>
              <Button
                size="icon"
                variant="ghost"
                aria-label={c("同设备下一条线缆", "Next cable for device")}
                disabled={graphPending || !graph.next_cable_id}
                onClick={() =>
                  graph.next_cable_id && onLocate(graph.next_cable_id, owner)
                }
              >
                <ArrowRight />
              </Button>
            </>
          )}
          <Button
            size="icon"
            variant="ghost"
            aria-label={c("关闭端接明细", "Close termination details")}
            onClick={onClose}
          >
            <X />
          </Button>
        </div>
      </div>
      {waitForCable && !detailCable && !graphPending ? (
        <p className="p-4 text-sm text-muted-foreground">
          {c(
            "当前范围没有该设备的线缆。",
            "No cables for this device in the selected scope.",
          )}
        </p>
      ) : (
        <QueryState query={detail} />
      )}
      {detail.data && (
        <>
          <div
            className="bio2-detail-list"
            aria-label={c("原始端接", "Source terminations")}
          >
            {terminations.map((member) => {
              const wire = member.cable;
              const specs = [
                wire?.media_type !== "unknown" ? wire?.media_type : undefined,
                wire?.length_mm != null
                  ? `${wire.length_mm / 1000} m`
                  : undefined,
                member.integrity === "incomplete"
                  ? c("端点不完整", "Incomplete endpoint")
                  : undefined,
              ]
                .filter(Boolean)
                .join(" · ");
              return (
                <article key={member.connection.connection_id}>
                  <div className="bio2-detail-ends">
                    {(["a", "b"] as const).map((side) => {
                      const endpoint = member[`endpoint_${side}`];
                      return (
                        <div key={side}>
                          <div className="flex items-center justify-between">
                            <span className="text-xs text-muted-foreground">
                              {side.toUpperCase()}
                            </span>
                            {cable &&
                              !exception &&
                              endpoint &&
                              endpoint.owner_asset_id !== device && (
                                <Button
                                  size="icon"
                                  variant="ghost"
                                  className="size-6"
                                  aria-label={c(
                                    "在画布定位 " + side.toUpperCase() + " 端",
                                    "Locate end " + side.toUpperCase(),
                                  )}
                                  onClick={() =>
                                    onLocate(cable, endpoint.owner_asset_id)
                                  }
                                >
                                  <Focus className="size-3.5" />
                                </Button>
                              )}
                          </div>
                          <MemberEndpoint
                            member={member}
                            side={side}
                            set={set}
                          />
                        </div>
                      );
                    })}
                  </div>
                  <div className="bio2-detail-cable">
                    <div>
                      {wire?.part_number && <strong>{wire.part_number}</strong>}
                      <span>{specs}</span>
                    </div>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={!member.endpoint_a && !member.endpoint_b}
                      onClick={() =>
                        openMemberTrace(member, (patch) =>
                          set({
                            ...patch,
                            return_to: location.pathname + location.search,
                          }),
                        )
                      }
                    >
                      {c("追踪", "Trace")}
                      <ArrowRight className="size-3.5" />
                    </Button>
                  </div>
                </article>
              );
            })}
            {!terminations.length && (
              <p className="p-4 text-sm text-muted-foreground">
                {c(
                  "当前范围没有匹配的端接。",
                  "No matching terminations in this scope.",
                )}
              </p>
            )}
          </div>
          <Pager
            more={detail.data.has_more}
            cursor={detail.data.next_cursor ?? null}
            name="bio_member_cursor"
            set={set}
          />
        </>
      )}
    </aside>
  );
}
