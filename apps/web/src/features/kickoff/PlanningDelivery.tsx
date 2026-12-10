import type { components } from "@keel/api-client/schema";
import type { NetworkWords } from "./network-demand";
import { issueReason } from "./planning-review-findings";

type Schema = components["schemas"];
type Assessment = Schema["KickoffDeliveryAssessment"];
type Solution = Schema["KickoffPlanningSolution"];

export function PlanningDelivery({ assessment, solution, w }: {
  assessment?: Assessment;
  solution?: Solution;
  w: NetworkWords;
}) {
  if (!assessment && !solution) return null;
  const reference = assessment?.reference_lanes ?? solution?.reference_connection_count ?? 0;
  const findings = (assessment?.findings ?? solution?.issues ?? []).filter(f => f.severity !== "info");
  const counts = [
    [w("物理端接段", "Physical segments"), assessment?.physical_segments ?? solution?.connection_count],
    [w("规划线缆件数", "Cable units"), assessment?.cable_units ?? solution?.cable_count],
    [w("文档要求的主机接入 Lane", "Host access lanes in the reference design"), assessment?.expected_host_lanes],
    [w("待落实参考 Lane", "Reference lanes awaiting wiring"), reference],
    [w("未接端点", "Unconnected endpoints"), assessment?.missing_endpoints ?? solution?.unconnected_endpoints],
    [w("未选线缆的端接", "Segments without a cable SKU"), assessment?.unmatched_cables ?? solution?.unselected_cables],
    [w("未落位设备", "Unplaced devices"), assessment?.unplaced_devices ?? solution?.unplaced_count],
  ] as const;
  return <section className="border-y bg-muted/20 px-5 py-4">
    <h3 className="text-sm font-semibold">{assessment ? w("本方案可交付的规划", "Projected project deliverables") : w("本次实际生成", "Generated deliverables")}</h3>
    <dl className="mt-3 grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
      {counts.filter(([, count], i) => i < 2 || !!count).map(([label, count]) =>
        <div key={label}><dt className="text-xs text-muted-foreground">{label}</dt><dd className="mt-1 font-mono text-lg">{count?.toLocaleString() ?? "—"}</dd></div>)}
    </dl>
    {solution?.delivery_comparison && <p className="mt-3 text-sm">{solution.delivery_comparison === "verified"
      ? w("设备、落位、端接和物料与确认时一致。", "Devices, placements, links and materials match the confirmed forecast.")
      : w("输入或求解器版本已更新，以上为重新核算的结果。", "Inputs or solver version changed. The totals reflect the current calculation.")}</p>}
    {assessment && findings.length > 0 && <ul className="mt-3 space-y-1 border-t pt-3 text-sm">
      {findings.map((f, i) => <li key={i}>{w(...issueReason(f.message))}{f.subject && <span className="ml-2 text-muted-foreground">{f.subject}</span>}</li>)}
    </ul>}
  </section>;
}
