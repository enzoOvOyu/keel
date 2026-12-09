import { useState } from "react";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";

type Sizing = components["schemas"]["KickoffComputeReferenceSizing"];
const pageLabels: Record<string, string> = { "Tray network exits": "托盘网络出口", "Rack external connections": "柜外接线示例", "NIC and DPU capabilities": "网卡与 DPU 能力" };
type Words = (zh: string, en: string) => string;

export function RubinReferenceParameters({
  sizing,
  evidence,
  w,
}: {
  sizing: Sizing;
  evidence?: components["schemas"]["KickoffArchitectureEvidence"][];
  w: Words;
}) {
  const [showPorts, setShowPorts] = useState(false);
  const scaleUp = sizing.nvlink_domain;
  const southbound = sizing.southbound;
  const pages = (numbers: number[]) =>
    w(`第 ${numbers.join("、")} 页`, `pp. ${numbers.join(", ")}`);
  return (
    <section
      className="border-t px-4 py-3"
      aria-label={w("Rubin 参考参数", "Rubin reference parameters")}
    >
      <div className="flex flex-wrap items-center justify-between gap-2 pb-2">
        <h4 className="text-sm font-semibold">
          NVIDIA NVOnline #{sizing.document_id} · {sizing.document_revision}
        </h4>
        {!!sizing.tray_lanes?.length && (
          <Button
            size="sm"
            variant="outline"
            type="button"
            aria-expanded={showPorts}
            onClick={() => setShowPorts((open) => !open)}
          >
            {showPorts
              ? w("收起端口映射", "Hide port map")
              : w("查看端口映射", "View port map")}
          </Button>
        )}
      </div>
      <dl className="divide-y text-sm">
        {scaleUp && (
          <div className="grid gap-1 py-2 sm:grid-cols-[9rem_minmax(0,1fr)]">
            <dt className="font-medium">
              {w(
                `柜内 NVLink ${scaleUp.generation}`,
                `In-rack NVLink ${scaleUp.generation}`,
              )}
            </dt>
            <dd>
              {w(
                `每柜一个 L1 域 · ${scaleUp.gpu_packages} GPU · ${scaleUp.compute_trays} 计算托盘 · ${scaleUp.vera_cpus} Vera CPU · ${scaleUp.switch_trays} 个交换托盘／${scaleUp.nvswitch_asics} 个 NVSwitch ASIC`,
                `One L1 domain per rack · ${scaleUp.gpu_packages} GPUs · ${scaleUp.compute_trays} compute trays · ${scaleUp.vera_cpus} Vera CPUs · ${scaleUp.switch_trays} switch trays / ${scaleUp.nvswitch_asics} NVSwitch ASICs`,
              )}
              <span className="ml-2 text-xs text-muted-foreground">
                {pages(scaleUp.source_pages)}
              </span>
            </dd>
          </div>
        )}
        <div className="grid gap-1 py-2 sm:grid-cols-[9rem_minmax(0,1fr)]">
          <dt className="font-medium">
            {w("柜间 Spectrum-X", "Spectrum-X scale-out")}
          </dt>
          <dd>
            {[
              w(
                `${sizing.racks_per_su} 柜／SU`,
                `${sizing.racks_per_su} racks per SU`,
              ),
              `${sizing.access_lane_gbps} Gb/s / Lane`,
              sizing.nominal_tray_access_gbps &&
                w(
                  `${sizing.nominal_tray_access_gbps / 1000} Tb/s 每托盘单向`,
                  `${sizing.nominal_tray_access_gbps / 1000} Tb/s one-way per tray`,
                ),
              w(
                `每 Leaf ASIC 上联 ${sizing.uplinks_per_leaf} Lane`,
                `${sizing.uplinks_per_leaf} uplink lanes per Leaf ASIC`,
              ),
              sizing.access_shuffle &&
                w("接入需外部 Shuffle", "External access shuffle"),
              sizing.uplink_shuffle &&
                w("上联需外部 Shuffle", "External uplink shuffle"),
            ]
              .filter(Boolean)
              .join(" · ")}
            <span className="ml-2 text-xs text-muted-foreground">
              {pages(sizing.source_pages)}
            </span>
          </dd>
        </div>
        {southbound && (
          <div className="grid gap-1 py-2 sm:grid-cols-[9rem_minmax(0,1fr)]">
            <dt className="font-medium">
              {w("南北向参考", "Southbound reference")}
            </dt>
            <dd>
              {`${southbound.dpu} · ${southbound.ports_per_tray} × ${southbound.port_gbps}G`}
              {" · "}
              {w(
                "带内／HPS／控制面，CMX 按需",
                "In-band / HPS / control plane, optional CMX",
              )}
              {sizing.converged_two_tier_max_su &&
                sizing.converged_reference_max_su && (
                  <>
                    {" · "}
                    {w(
                      `两层至 ${sizing.converged_two_tier_max_su} SU，参考至 ${sizing.converged_reference_max_su} SU`,
                      `Two-tier up to ${sizing.converged_two_tier_max_su} SU, reference up to ${sizing.converged_reference_max_su} SU`,
                    )}
                  </>
                )}
              <span className="ml-2 text-xs text-muted-foreground">
                {pages(southbound.source_pages)}
              </span>
            </dd>
          </div>
        )}
        {evidence?.filter((item) => item.page && item.section && item.original_chunk_id).map((item) => (
          <div key={item.section} className="grid gap-1 py-2 sm:grid-cols-[9rem_minmax(0,1fr)]">
            <dt className="font-medium">{w(
              (pageLabels)[item.section!] ?? item.section!,
              item.section!,
            )}</dt>
            <dd>{item.excerpt} <span className="ml-2 text-xs text-muted-foreground">{w(`第 ${item.page} 页`, `p. ${item.page}`)}</span></dd>
          </div>
        ))}
      </dl>
      {showPorts && sizing.tray_optic_part_number && (
        <p className="py-2 text-xs text-muted-foreground">
          {w("托盘参考光模块", "Reference tray optic")}{" "}
          {sizing.tray_optic_part_number}
          {sizing.tray_optic_count && ` × ${sizing.tray_optic_count}`}
        </p>
      )}
      {showPorts && sizing.tray_lanes && (
        <div className="max-h-64 overflow-auto rounded-md border">
          <table className="w-full text-left text-xs tabular-nums">
            <thead className="sticky top-0 bg-card">
              <tr>
                {["GPU", "Plane", "Rail", "CX9", "OSFP", "MPO", "Lane"].map(
                  (label) => (
                    <th key={label} scope="col" className="px-2 py-2">
                      {label}
                    </th>
                  ),
                )}
              </tr>
            </thead>
            <tbody>
              {sizing.tray_lanes.map((lane) => (
                <tr key={`${lane.plane}/${lane.rail}`} className="border-t">
                  {[
                    lane.gpu,
                    lane.plane,
                    lane.rail,
                    lane.cx9,
                    lane.cage,
                    lane.mpo,
                    lane.lane,
                  ].map((value, i) => (
                    <td key={i} className="px-2 py-1.5">
                      {value}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
