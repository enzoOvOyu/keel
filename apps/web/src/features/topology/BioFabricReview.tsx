import { ArrowLeft, ArrowRight, X } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { useEngineeringCopy } from "./CablingTraceShared";
import type { BioWindow } from "./biofabric-model";

export const bioLenses = ["all", "tor", "ab", "storage"] as const;
export type BioLens = (typeof bioLenses)[number];

const names = {
  a: ["A 面", "Plane A"],
  b: ["B 面", "Plane B"],
  storage: ["独立存储", "Dedicated storage"],
  storage_shared: ["存储与带内共网", "Shared storage / in-band"],
  inband: ["带内管理", "In-band management"],
  oob: ["带外管理", "OOB management"],
  other: ["其他端接", "Other terminations"],
} as const;

export function BioNetworkLegend({
  counts,
}: {
  counts: BioWindow["network_counts"];
}) {
  const c = useEngineeringCopy();
  return counts?.map(({ key, cable_count }) => (
    <span key={key}>
      <i className={`network-${key}`} />
      {c(names[key][0], names[key][1])} <b>{cable_count.toLocaleString()}</b>
    </span>
  ));
}

export function BioFabricReview({
  graph,
  lens,
  rack,
  onRack,
  onRackCable,
  previous,
  onPrevious,
  onNext,
  pending,
  singlePlane,
}: {
  graph: BioWindow;
  lens: BioLens;
  rack?: string;
  onRack: (id?: string) => void;
  onRackCable: (cable: string, device: string) => void;
  previous: boolean;
  onPrevious: () => void;
  onNext: (cursor: string) => void;
  pending: boolean;
  singlePlane: boolean;
}) {
  const c = useEngineeringCopy();
  const racks = graph.racks ?? [];
  const planes = graph.planes ?? [];
  if (pending && !graph.layout_id) return null;
  if (lens !== "tor" && lens !== "ab") return null;
  return (
    <section
      className="bio2-review"
      aria-label={
        lens === "tor"
          ? c("ToR 机柜接入", "ToR rack access")
          : c("A/B 平面对账", "A/B plane comparison")
      }
    >
      {lens === "tor" && (
        <>
          <div className="bio2-review-head">
            <strong>{c("机柜接入", "Rack access")}</strong>
            {rack && (
              <Button size="sm" variant="ghost" onClick={() => onRack()}>
                <X />
                {c("全部机柜", "All racks")}
              </Button>
            )}
          </div>
          {racks.length ? (
            <div className="bio2-review-table">
              <table>
                <thead>
                  <tr>
                    <th>{c("机柜", "Rack")}</th>
                    <th>{c("接入交换机", "Access switches")}</th>
                    <th>{c("单接入设备", "Single-attached devices")}</th>
                    <th>{c("双接入设备", "Dual-attached devices")}</th>
                    <th>
                      {c("同柜交换机互连", "Same-rack inter-switch cables")}
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {racks.map((item) => (
                    <tr key={item.rack_id}>
                      <th>
                        <button
                          type="button"
                          onClick={() => onRack(item.rack_id)}
                          aria-pressed={item.rack_id === rack}
                        >
                          {item.label}
                        </button>
                      </th>
                      <td>{item.switches}</td>
                      <td>{item.single_access}</td>
                      <td>{item.dual_access}</td>
                      <td>{item.interswitch_cables}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <p>
              {c(
                "当前范围未登记可核对的同柜接入。",
                "No rack-local access recorded in this scope.",
              )}
            </p>
          )}
          {rack && !!graph.rack_links?.length && (
            <div className="bio2-review-table">
              <table aria-label={c("机柜内交换机互连", "In-rack switch links")}>
                <thead>
                  <tr>
                    <th colSpan={2}>{c("设备两端", "Switch endpoints")}</th>
                    <th>{c("互连线缆", "Inter-switch cables")}</th>
                    <th>{c("已登记 Peer Link", "Recorded peer links")}</th>
                  </tr>
                </thead>
                <tbody>
                  {graph.rack_links.map((pair) => (
                    <tr key={pair.key}>
                      <th>
                        <button
                          type="button"
                          onClick={() =>
                            onRackCable(
                              pair.focus_cable_id,
                              pair.first_device_id,
                            )
                          }
                        >
                          {pair.first_label}
                        </button>
                      </th>
                      <th>
                        <button
                          type="button"
                          onClick={() =>
                            onRackCable(
                              pair.focus_cable_id,
                              pair.last_device_id,
                            )
                          }
                        >
                          {pair.last_label}
                        </button>
                      </th>
                      <td>{pair.cable_count}</td>
                      <td>{pair.peer_cable_count || "—"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <p>
            {c(
              "双接入按同一网络的不同交换机计数。逻辑 MLAG／vPC 配对需要独立的配置事实。",
              "Dual attachment counts distinct switches in the same network. Logical MLAG / vPC pairing requires configuration facts.",
            )}
          </p>
        </>
      )}
      {lens === "ab" && (
        <>
          <div className="bio2-review-head">
            <strong>{c("A/B 平面对账", "A/B plane comparison")}</strong>
          </div>
          {planes.length ? (
            <div className="bio2-review-table">
              <table>
                <thead>
                  <tr>
                    <th>{c("网络组", "Network group")}</th>
                    <th>{c("A 面线缆", "A cables")}</th>
                    <th>{c("B 面线缆", "B cables")}</th>
                    <th>{c("双面接入", "Both planes")}</th>
                    <th>{c("仅 A / 仅 B", "A only / B only")}</th>
                    <th>{c("端口数差异", "Port count differences")}</th>
                    <th>{c("Rail 差异", "Rail differences")}</th>
                    <th>{c("共用交换机", "Shared switches")}</th>
                  </tr>
                </thead>
                <tbody>
                  {planes.map((item) => (
                    <tr key={item.key}>
                      <th>
                        {item.label ||
                          c("未登记网络组", "Network group unavailable")}
                      </th>
                      <td>{item.a_cables}</td>
                      <td>{item.b_cables}</td>
                      <td>{item.label && !singlePlane ? item.both : "—"}</td>
                      <td>
                        {item.label && !singlePlane
                          ? `${item.a_only} / ${item.b_only}`
                          : "—"}
                      </td>
                      <td>
                        {item.label && !singlePlane
                          ? item.port_count_mismatch
                          : "—"}
                      </td>
                      <td>
                        {item.label && !singlePlane
                          ? item.rail_count_mismatch
                          : "—"}
                      </td>
                      <td>
                        {item.label && !singlePlane
                          ? item.shared_switches
                          : "—"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <p>
              {c(
                "当前范围没有已登记的 A/B 完整端接。",
                "No complete A/B terminations in this scope.",
              )}
            </p>
          )}
          <p>
            {singlePlane
              ? c(
                  "当前范围仅含一个平面。切换至包含两面的范围后可对账。",
                  "The current scope contains one plane. Select a scope with both planes to compare.",
                )
              : c(
                  "按当前范围的完整端接核对。Rail 比较仅涵盖两面均已登记 Rail 的设备。",
                  "Compares complete terminations in this scope. Rail checks cover devices with Rails recorded on both planes.",
                )}
          </p>
        </>
      )}
      {(previous || graph.review_next_cursor) && (
        <div className="bio2-review-pages">
          <Button
            size="sm"
            variant="ghost"
            disabled={!previous || pending}
            onClick={onPrevious}
          >
            <ArrowLeft />
            {c("上一页", "Previous")}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            disabled={!graph.review_next_cursor || pending}
            onClick={() =>
              graph.review_next_cursor && onNext(graph.review_next_cursor)
            }
          >
            {c("下一页", "Next")}
            <ArrowRight />
          </Button>
        </div>
      )}
    </section>
  );
}
