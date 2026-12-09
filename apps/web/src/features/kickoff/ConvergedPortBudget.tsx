import { planningLineRate } from "./ComputeAccessComparison";
import { useState } from "react";
import type { components } from "@keel/api-client/schema";
import type { NetworkWords } from "./network-demand";

type Fabric = components["schemas"]["KickoffProjectFabric"];
type Group = components["schemas"]["KickoffInteractiveDeviceGroup"];

export function ConvergedPortBudget({
  fabric,
  groups,
  w,
}: {
  fabric: Fabric;
  groups: Group[];
  w: NetworkWords;
}) {
  const [selected, select] = useState("compute_inband");
  const labels: Record<string, string> = {
    compute_inband: fabric.demands.some(d => d.service === "cmx") ? w("计算带内／CMX", "Compute in-band / CMX") : w("计算带内", "Compute in-band"),
    hps: w("高速存储", "HPS"),
    control: fabric.demands.some(d => d.service === "data_lake") ? w("控制面／数据湖", "Control / data lake") : w("控制／业务节点", "Control / service nodes"),
    shared: w("共享交换层", "Shared tier"),
  };
  const partition =
    fabric.partitions.includes(selected) || selected === "shared"
      ? selected
      : fabric.partitions[0];
  const rows = new Map<
    string,
    { name: string; sockets: number; rate: number; peers: Set<string>; accesses: Set<string> }
  >();
  for (const port of fabric.demands.filter((p) => p.partition === partition)) {
    const key = [
      port.group_key,
      port.model_revision_id,
      port.service,
      port.speed_bps,
    ].join("/");
    const group = groups.find((g) => g.group_key === port.group_key);
    const model =
      group?.model_revision_id === port.model_revision_id &&
      group.model_description
        ? group.model_description
        : port.group_key;
    const name =
      port.service === "cmx"
        ? model + " · CMX"
        : port.service === "data_lake"
          ? model + " · Data Lake"
          : model;
    const row = rows.get(key) ?? {
      name,
      sockets: 0, peers: new Set<string>(), accesses: new Set<string>(),
      rate: port.speed_bps / 1e9,
    };
    for (const peer of port.peers ?? []) row.peers.add(peer.group_key + " #" + peer.device_ordinal);
    for (const service of port.accesses ?? []) row.accesses.add(service);
    row.sockets += port.count;
    rows.set(key, row);
  }
  return (
    <section
      className="border-t px-4 py-3"
      aria-label={w("融合网端口预算", "Converged port budget")}
    >
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
        <h4 className="text-sm font-semibold">
          {w("融合网端口预算", "Converged port budget")}
        </h4>
        <div
          className="flex flex-wrap gap-1"
          role="group"
          aria-label={w("分区", "Partition")}
        >
          {[...fabric.partitions, "shared"].map((key) => (
            <button
              type="button"
              key={key}
              aria-pressed={partition === key}
              onClick={() => select(key)}
              className="rounded-md px-2.5 py-1 text-xs text-muted-foreground hover:bg-muted focus-visible:outline-ring aria-pressed:bg-muted aria-pressed:font-medium aria-pressed:text-foreground"
            >
              {labels[key] ?? key}
            </button>
          ))}
        </div>
      </div>
      {partition === "shared" && fabric.tier_count > 0 && (
        <p className="mt-2 text-xs text-muted-foreground">
          {w(
            "上下联按单向带宽计。未指定负载时按端口线速定容；存储按项目读写目标或客户端与存储前端较小一侧定容。",
            "Each direction is budgeted separately. Unspecified loads use port line rate. Storage uses the project workload or the smaller endpoint capacity.",
          )}
        </p>
      )}
      {partition === "compute_inband" && fabric.cmx_required_usable_tb != null && <p className="mt-2 text-xs">
        CMX · {w("可用容量", "Usable capacity")} {fabric.cmx_confirmed_usable_tb ?? "—"} / {fabric.cmx_required_usable_tb} TB
        {" · "}{w("持续 I/O", "Sustained I/O")} {fabric.cmx_confirmed_io_gbps ?? "—"} / {fabric.cmx_required_io_gbps} Gb/s
      </p>}
      <ul className="mt-2 divide-y text-sm">
        {Array.from(rows, ([key, row]) => (
          <li
            key={key}
            className="flex items-baseline justify-between gap-3 py-1.5"
          >
            <span>{row.name}
              {row.peers.size > 0 && <span className="block text-xs text-muted-foreground">
                {w("接入 Leaf", "Access leaf")} · {Array.from(row.peers).slice(0, 3).join(", ")}
                {row.peers.size > 3 && w(` 等 ${row.peers.size} 台`, ` of ${row.peers.size}`)}
              </span>}
              {row.accesses.size > 0 && <span className="block text-xs text-muted-foreground">{w("可访问", "Access to")} · {Array.from(row.accesses).join(", ")}</span>}
            </span>
            <span className="shrink-0 tabular-nums">
              {row.sockets} × {row.rate} GbE
            </span>
          </li>
        ))}
        {fabric.pools
          .filter((p) => p.partition === partition)
          .map((p) => (
            <li
              key={[p.group_key, p.tier, p.core_group].join("/")}
              className="flex flex-wrap justify-between gap-2 py-1.5"
            >
              <span>
                {p.group_key} · {p.tier}
                {p.core_group && fabric.top_groups > 1
                  ? ` · G${p.core_group}`
                  : ""}
              </span>
              <span className="tabular-nums">
                {p.tier === fabric.shared_tier
                  ? w(
                      `${p.switches} 台 · 下联 ${p.access_ports}（${p.downlink_bps / 1e9}G）`,
                      `${p.switches} switches · ${p.access_ports} down (${p.downlink_bps / 1e9}G)`,
                    )
                  : w(
                      `${p.switches} 台 · 下联 ${p.access_ports} · 上联 ${p.uplinks}（${planningLineRate(p.uplink_bps / 1e9)}）`,
                      `${p.switches} switches · ${p.access_ports} down · ${p.uplinks} up (${planningLineRate(p.uplink_bps / 1e9)})`,
                    )}
              </span>
            </li>
          ))}
      </ul>
      {!!fabric.gaps?.length && (
        <ul className="mt-2 space-y-1 border-l-2 border-amber-500 pl-2 text-sm">
          {fabric.gaps.map((gap) => (
            <li key={gap}>{gap}</li>
          ))}
        </ul>
      )}
    </section>
  );
}
