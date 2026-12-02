import { Fragment, useState } from "react";
import { Button } from "@keel/ui/components/button";
import { ErrorNotice } from "../admin/common";
import { differenceGroup, settingLabel } from "./AlignmentModel";
import {
  AlignmentNetworkPlan,
  useAlignmentLinks,
} from "./AlignmentNetworkPlan";
import type { Target, Words } from "./ExecutionShared";

type Finding = {
  id: string;
  group: string;
  name: string;
  goal?: string;
  actual?: string;
  state: string;
  attention: boolean;
  note?: string;
  linkKey?: string;
};

const fields: Record<string, [string, string]> = {
  os: ["操作系统", "Operating system"],
  kernel: ["内核", "Kernel"],
  gpu_driver: ["GPU 驱动", "GPU driver"],
  gpu_inventory: ["GPU 数量", "GPU count"],
  bmc_firmware: ["BMC 固件", "BMC firmware"],
  bios: ["BIOS", "BIOS"],
  cuda: ["CUDA", "CUDA"],
  nccl: ["NCCL", "NCCL"],
  ofed: ["OFED / RDMA", "OFED / RDMA"],
  doca: ["DOCA", "DOCA"],
};

export function AlignmentComparison({
  target,
  observed,
  cacheKey,
  w,
}: {
  target: Target;
  observed: Record<string, string>;
  cacheKey: unknown[];
  w: Words;
}) {
  const [all, setAll] = useState(true);
  const [expanded, setExpanded] = useState<string>();
  const links = useAlignmentLinks(target, cacheKey);
  const names = new Map<string, Set<string>>();
  for (const link of links.data ?? [])
    for (const id of [link.local_port_id, link.bond_id, link.connection_id]) {
      if (!id || !link.local_port_name) continue;
      const entries = names.get(id) ?? new Set<string>();
      entries.add(link.local_port_name);
      names.set(id, entries);
    }
  const base = target.baseline;
  const differences = base?.differences ?? {};
  const results = new Map(
    base?.alignment_results?.map((r) => [
      r.setting.kind + "/" + r.setting.name,
      r,
    ]),
  );
  const settings = new Map(
    target.approved_settings?.map((s) => [s.kind + "/" + s.name, s]),
  );
  for (const [key, r] of results) settings.set(key, r.setting);
  const rows: Finding[] = [];
  const states = {
    aligned: w("已一致", "Aligned"),
    drift: w("有差异", "Different"),
    failed: w("失败", "Failed"),
    unavailable: w("无法核对", "Unavailable"),
  };
  for (const [id, s] of settings) {
    const r = results.get(id);
    const [label, goal] = settingLabel(s, w);
    const ports = names.get(s.name);
    rows.push({
      id,
      group: differenceGroup("alignment/" + id, w),
      linkKey: ports ? s.name : undefined,
      name: ports ? Array.from(ports).join(" / ") + " · " + label : label,
      goal,
      actual: r?.after || r?.before,
      state: r ? states[r.status] : w("待核对", "Pending"),
      attention: r?.status !== "aligned",
      note:
        r?.status === "unavailable" || r?.status === "failed"
          ? r.detail
          : undefined,
    });
  }
  const desired = target.desired_software ?? {};
  for (const key of new Set([
    ...Object.keys(desired),
    ...Object.keys(observed),
    ...Object.keys(differences),
    ...(base?.expected_gpu_count != null ? ["gpu_inventory"] : []),
  ])) {
    if (key.startsWith("alignment/") && settings.has(key.slice(10))) continue;
    const gpu = key === "gpu_inventory";
    const goal = gpu ? base?.expected_gpu_count?.toString() : desired[key];
    const actual = gpu
      ? base?.gpu_inventory_state === "not_collected" ||
        base?.gpu_inventory_state === "not_applicable"
        ? undefined
        : base?.observed_gpu_count?.toString()
      : observed[key];
    const missing = actual == null || actual === "not_observed";
    const diff = key in differences;
    rows.push({
      id: key,
      group: differenceGroup(key, w),
      name: fields[key]
        ? w(...fields[key])
        : key.startsWith("alignment/")
          ? differenceGroup(key, w)
          : key,
      goal,
      actual: missing ? undefined : actual,
      state: missing
        ? w("未采到", "Not collected")
        : diff
          ? states.drift
          : goal == null
            ? w("已采集", "Observed")
            : actual === goal ||
                (base?.collected_at &&
                  goal.includes("..") &&
                  !(key in differences))
              ? states.aligned
              : w("待核对", "Pending"),
      attention: diff || (missing && goal != null),
      note:
        diff && missing && differences[key] !== "not_observed"
          ? differences[key]
          : undefined,
    });
  }
  for (const [key, reason] of Object.entries(base?.probe_issues ?? {})) {
    const existing = rows.find((row) => row.id === key);
    if (existing) {
      existing.note = reason;
      existing.attention = true;
      existing.state = states.unavailable;
    } else
      rows.push({
        id: "probe/" + key,
        group: differenceGroup(key, w),
        name: fields[key] ? w(...fields[key]) : key,
        state: states.unavailable,
        attention: true,
        note: reason,
      });
  }
  const issues = rows.filter((r) => r.attention);
  const visible = all || !issues.length ? rows : issues;
  const groups = Array.from(new Set(visible.map((r) => r.group)));
  return (
    <section className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="font-semibold">
          {issues.length && !all
            ? w("待核对项目", "Items to review") + " · " + issues.length
            : w("配置项目", "Configuration items")}
        </h3>
        {issues.length > 0 && issues.length < rows.length && (
          <Button
            size="sm"
            variant="ghost"
            aria-pressed={all}
            onClick={() => setAll(!all)}
          >
            {all
              ? w("只看待核对", "Review only")
              : w("查看全部", "View all") + " · " + rows.length}
          </Button>
        )}
      </div>
      <ErrorNotice error={links.error} retry={() => links.refetch()} />
      {!rows.length ? (
        <p className="text-sm text-muted-foreground">
          {w("暂无可对照的配置项。", "No configuration items to compare.")}
        </p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[26rem] text-left text-sm">
            <thead className="text-xs text-muted-foreground">
              <tr>
                {[
                  w("配置项", "Setting"),
                  w("规划目标", "Planned"),
                  w("当前实测", "Observed"),
                  w("结果", "Result"),
                ].map((s) => (
                  <th className="px-2 pb-2" key={s}>
                    {s}
                  </th>
                ))}
              </tr>
            </thead>
            {groups.map((group) => (
              <tbody className="divide-y" key={group}>
                <tr>
                  <th
                    colSpan={4}
                    className="bg-muted/50 px-2 py-1.5 text-xs font-semibold"
                  >
                    {group}
                  </th>
                </tr>
                {visible
                  .filter((r) => r.group === group)
                  .map((row) => (
                    <Fragment key={row.id}>
                      <tr className="align-top">
                        <th
                          scope="row"
                          className="max-w-56 break-words px-2 py-2 font-medium"
                        >
                          {row.linkKey ? (
                            <button
                              className="text-left text-primary underline-offset-2 hover:underline"
                              aria-expanded={expanded === row.id}
                              onClick={() =>
                                setExpanded(
                                  expanded === row.id ? undefined : row.id,
                                )
                              }
                            >
                              {row.name}
                            </button>
                          ) : (
                            row.name
                          )}
                        </th>
                        <td className="max-w-52 break-words px-2 py-2">
                          {row.goal ?? "—"}
                        </td>
                        <td className="max-w-52 break-words px-2 py-2">
                          {row.actual ?? "—"}
                        </td>
                        <td className="px-2 py-2">
                          <span
                            className={
                              row.attention
                                ? "font-medium"
                                : "text-muted-foreground"
                            }
                          >
                            {row.state}
                          </span>
                          {row.note && (
                            <p className="mt-1 max-w-52 break-words text-xs text-muted-foreground">
                              {row.note}
                            </p>
                          )}
                        </td>
                      </tr>
                      {expanded === row.id && row.linkKey && (
                        <tr>
                          <td colSpan={4} className="bg-muted/20 p-3">
                            <AlignmentNetworkPlan
                              match={row.linkKey}
                              target={target}
                              cacheKey={cacheKey}
                              w={w}
                            />
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  ))}
              </tbody>
            ))}
          </table>
        </div>
      )}
    </section>
  );
}
