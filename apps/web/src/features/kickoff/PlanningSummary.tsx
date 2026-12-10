import { issueReason } from "./planning-review-findings";
import { computeReferenceName } from "./compute-reference";
import type { ReactNode } from "react";
import type { components } from "@keel/api-client/schema";
import { Cpu, Database, Network, Server, Zap } from "lucide-react";
import {
  ComputeAccessComparison,
  planningLineRate as rate,
} from "./ComputeAccessComparison";
import { storageSolutions, storageTransports } from "./network-demand";
import type { NetworkWords } from "./network-demand";

type S = components["schemas"];
type Solution = S["KickoffPlanningSolution"];
type Group = S["KickoffInteractiveDeviceGroup"];
type Network = S["KickoffEffectiveComputeNetwork"];

function FabricSummary({
  network,
  solution,
  groups,
  w,
}: {
  network: Network;
  solution: Solution;
  groups: Group[];
  w: NetworkWords;
}) {
  const scope = network.network_group;
  const requirements = solution.effective_network_requirements?.find(
    (r) => r.network_group === scope && r.plane === "compute",
  );
  const units = (solution.compute_units ?? []).filter(
    (u) => u.network_group === scope,
  );
  const match = (code: string) =>
    solution.issues.filter(
      (issue) => issue.code === code && issue.detail?.network_group === scope,
    );
  const measured = (code: string) => {
    const checks = match(code);
    return checks.length &&
      checks.every((check) => check.detail?.available != null)
      ? Math.min(...checks.map((check) => check.detail!.available!))
      : undefined;
  };
  const access = measured("SITE_REQUIREMENT_COMPUTE_ACCESS");
  const wiring = solution.compute_access_review?.find(
    (r) => r.network_group === scope,
  );
  const survives = measured("SITE_REQUIREMENT_COMPUTE_SURVIVAL");
  const media =
    network.technology === "infiniband"
      ? "InfiniBand"
      : network.technology === "roce"
        ? network.reference_id === "dgx-b300-spectrum"
          ? "Spectrum-X RoCEv2"
          : "Ethernet / RoCEv2"
        : "Ethernet";
  const dual = network.pattern_id === "ethernet-dual-plane";
  const scheduled = network.pattern_id === "project-optical-schedule";
  const networkGroups = groups.filter(g => g.network_group === scope);
  const hasSpine = network.spine_required ?? networkGroups.some(
    (group) => group.role === "spine" || group.role === "compute_spine",
  );
  const hasCore = networkGroups.some((group) => group.role === "super_spine");
  const rackScale = networkGroups.some(
    (group) => group.asset_type === "rack_scale_system",
  );
  const referenceSize = [
    ...new Set(units.map((unit) => unit.reference_nodes).filter(Boolean)),
  ];
  const partial = units.find(unit => unit.planned_nodes < unit.reference_nodes);
  const unitLabel = rackScale
    ? w("计算托盘", "compute tray")
    : w("节点", "node");
  const cross = units.flatMap((unit) =>
    unit.planes.flatMap(
      (plane) => plane.cross_su_oversubscription_lower_bound ?? [],
    ),
  );
  const details = [
    dual ? w("A/B 双平面", "A/B dual plane") : null,
    requirements?.independent_failure_domains && !scheduled
      ? w("A/B 交换机分柜", "Separate A/B switch racks")
      : null,
    scheduled
      ? w("双端、Plane 和 Rail 来自工程接线表", "Endpoints, planes and rails come from the engineering wiring schedule")
      : requirements?.access_wiring === "basepod_ndr"
      ? w("双 QM9700 互联，节点四口接入每台交换机", "Dual QM9700 with inter-switch links and four host ports per switch")
      : hasCore
        ? w("Rail 优化 · Leaf–Spine–Super Spine", "Rail-optimized · Leaf–Spine–Super Spine")
        : hasSpine
          ? w("Rail 优化 · Leaf–Spine", "Rail-optimized · Leaf–Spine")
          : w("Rail 优化 · Leaf 接入", "Rail-optimized · Leaf access"),
    referenceSize.length === 1
      ? w(
          `每 SU ${referenceSize[0]} ${rackScale ? "柜" : "台"}`,
          `${referenceSize[0]} ${rackScale ? "racks" : "nodes"} per SU`,
        )
      : null,
    partial ? w(`本期末 SU 已规划 ${partial.planned_nodes}/${partial.reference_nodes} ${rackScale ? "柜" : "台"}`, `Final SU contains ${partial.planned_nodes}/${partial.reference_nodes} ${rackScale ? "racks" : "nodes"}`) : null,
    access != null
      ? w(
          `单向接入 ${rate(access)} / ${unitLabel}`,
          `One-way access ${rate(access)} / ${unitLabel}`,
        )
      : null,
    survives != null && requirements?.minimum_surviving_gbps != null
      ? w(
          `单交换机失效后保留 ${rate(survives)}（目标 ${rate(requirements.minimum_surviving_gbps)}）`,
          `One-switch failure retains ${rate(survives)} (target ${rate(requirements.minimum_surviving_gbps)})`,
        )
      : null,
    cross.length && requirements?.max_inter_su_oversubscription != null
      ? w(
          `跨 SU 超售下界 ${Math.max(...cross).toFixed(2)}:1（目标 ≤ ${requirements.max_inter_su_oversubscription}:1）`,
          `Cross-SU oversubscription lower bound ${Math.max(...cross).toFixed(2)}:1 (target ≤ ${requirements.max_inter_su_oversubscription}:1)`,
        )
      : null,
  ].filter(Boolean);
  return (
    <div className="space-y-1">
      <p className="font-medium">
        {[scope, scheduled ? w("工程接线表", "Engineering wiring schedule") :
          computeReferenceName(network.reference_id), media].filter(Boolean).join(" · ")}
      </p>
      {details.length > 0 && (
        <p className="text-muted-foreground">{details.join(" · ")}</p>
      )}
      {wiring && <ComputeAccessComparison review={wiring} w={w} />}
      {match("BASEPOD_WIRING_CAPACITY").map(issue => {
        const [zh, en] = issueReason(issue.message);
        return <p key={issue.code} className="text-sm text-muted-foreground">{w(zh, en || zh)}</p>;
      })}
    </div>
  );
}

export function PlanningSummary({
  solution,
  groups,
  w,
}: {
  solution: Solution;
  groups: Group[];
  w: NetworkWords;
}) {
  const units = solution.compute_units ?? [];
  const gpuCount =
    units.length > 0 && units.every((unit) => unit.gpu_count != null)
      ? units.reduce((count, unit) => count + (unit.gpu_count ?? 0), 0)
      : undefined;
  const computeGroups = groups.filter(
    (group) =>
      group.asset_type === "rack_scale_system" ||
      (group.asset_type === "server" &&
        (group.platform ||
          group.role === "gpu_compute" ||
          group.role === "gpu_server" ||
          group.purpose === "compute")),
  );
  const rackSystems = computeGroups.filter(
    (group) => group.asset_type === "rack_scale_system",
  );
  const otherSystems = computeGroups.filter(
    (group) => group.asset_type !== "rack_scale_system",
  );
  const rackCount = rackSystems.reduce((sum, group) => sum + group.quantity, 0);
  const serverCount = otherSystems.reduce(
    (sum, group) => sum + group.quantity,
    0,
  );
  const trayBudgets = rackSystems.map((group) =>
    solution.issues.filter(
      (issue) =>
        issue.code === "COMPUTE_NODE_LINK_BUDGET" &&
        issue.severity === "info" &&
        (issue.detail?.plane === "total" ||
          issue.detail?.plane === "compute") &&
        issue.detail.group_keys?.includes(group.group_key),
    ),
  );
  const trays =
    trayBudgets.length > 0 && trayBudgets.every((checks) => checks.length === 1)
      ? trayBudgets.reduce((count, checks) => count + checks[0].count, 0)
      : undefined;
  const headline = [
    gpuCount != null &&
      w(
        `${gpuCount.toLocaleString()} 张 GPU`,
        `${gpuCount.toLocaleString()} GPUs`,
      ),
    serverCount > 0 &&
      w(
        `${serverCount.toLocaleString()} 台 GPU 服务器`,
        `${serverCount.toLocaleString()} GPU servers`,
      ),
    rackCount > 0 &&
      w(
        `${rackCount.toLocaleString()} 套整柜系统`,
        `${rackCount.toLocaleString()} rack-scale systems`,
      ),
    trays != null &&
      w(
        `${trays.toLocaleString()} 个计算托盘`,
        `${trays.toLocaleString()} compute trays`,
      ),
    units.length > 0 && `${units.length.toLocaleString()} SU`,
  ].filter(Boolean);
  const models = [
    ...new Set(
      computeGroups.map((group) => group.model_description).filter(Boolean),
    ),
  ];
  const storage =
    solution.effective_storage_requirements?.filter(
      (group) => group.mode !== "none",
    ) ?? [];
  const managed = groups.filter(
    (group) =>
      group.role === "management_switch" ||
      (group.asset_type === "switch" && group.purpose === "management"),
  );
  const oob = groups.filter(
    (group) =>
      group.role === "oob_switch" ||
      group.role === "oob_aggregation" ||
      (group.asset_type === "switch" && group.purpose === "oob"),
  );
  const cooling = [
    ...new Set(units.flatMap((unit) => unit.cooling_zones ?? [])),
  ];
  const rows: { label: string; icon: typeof Network; content: ReactNode }[] = [
    {
      label: w("计算网络", "Compute network"),
      icon: Network,
      content: solution.compute_networks?.map((network) => (
        <FabricSummary
          key={network.network_group}
          network={network}
          solution={solution}
          groups={groups.filter(
            (group) => (group.network_group ?? "") === network.network_group,
          )}
          w={w}
        />
      )),
    },
    {
      label: w("存储网络", "Storage network"),
      icon: Database,
      content: storage.map((group) => {
        const intent = group.intent;
        const details = [
          group.network_group,
          group.mode === "dedicated"
            ? w("独立存储网", "Dedicated storage")
            : w("存储与带内共网", "Converged storage and management"),
          intent &&
            w(
              storageSolutions[intent.solution].label,
              storageSolutions[intent.solution].english,
            ),
          intent && storageTransports[intent.transport],
          intent?.link_gbps != null &&
            w(
              `${rate(intent.link_gbps)} / 链路`,
              `${rate(intent.link_gbps)} / link`,
            ),
          group.aggregate_read_gbps != null &&
            w(
              `聚合读目标 ${rate(group.aggregate_read_gbps)}`,
              `Aggregate read target ${rate(group.aggregate_read_gbps)}`,
            ),
          group.aggregate_write_gbps != null &&
            w(
              `聚合写目标 ${rate(group.aggregate_write_gbps)}`,
              `Aggregate write target ${rate(group.aggregate_write_gbps)}`,
            ),
        ].filter(Boolean);
        return <p key={group.network_group}>{details.join(" · ")}</p>;
      }),
    },
    {
      label: w("管理网络", "Management"),
      icon: Server,
      content: [
        managed.length > 0 &&
          w(
            `带内管理 ${managed.reduce((n, g) => n + g.quantity, 0)} 台交换机`,
            `In-band management · ${managed.reduce((n, g) => n + g.quantity, 0)} switches`,
          ),
        oob.length > 0 &&
          w(
            `独立带外 ${oob.reduce((n, g) => n + g.quantity, 0)} 台交换机`,
            `Independent OOB · ${oob.reduce((n, g) => n + g.quantity, 0)} switches`,
          ),
      ]
        .filter(Boolean)
        .join(" · "),
    },
    {
      label: w("机房承载", "Facility capacity"),
      icon: Zap,
      content: [
        solution.unplaced_count
          ? w(
              `${solution.unplaced_count} 台设备待落位`,
              `${solution.unplaced_count} devices awaiting placement`,
            )
          : w("规划设备已落位", "Planned equipment placed"),
        solution.peak_rack_power_ratio != null &&
          w(
            `最紧张机柜使用预留后可用功率的 ${(solution.peak_rack_power_ratio * 100).toFixed(1)}%`,
            `Peak rack uses ${(solution.peak_rack_power_ratio * 100).toFixed(1)}% of post-reserve capacity`,
          ),
        cooling.length > 0 &&
          w(
            `冷却分区 ${cooling.join("、")}`,
            `Cooling zones ${cooling.join(", ")}`,
          ),
      ]
        .filter(Boolean)
        .join(" · "),
    },
  ];
  return (
    <div className="space-y-4 border-t px-5 py-4">
      {headline.length > 0 && (
        <div className="space-y-1">
          <div className="flex gap-2 text-xl font-semibold tabular-nums">
            <Cpu
              className="mt-1 size-5 shrink-0 text-primary"
              aria-hidden="true"
            />
            <span>{headline.join(" · ")}</span>
          </div>
          {models.length > 0 && (
            <p className="pl-7 text-xs text-muted-foreground">
              {models.join(" · ")}
            </p>
          )}
        </div>
      )}
      <dl className="divide-y text-sm">
        {rows
          .filter((row) =>
            Array.isArray(row.content) ? row.content.length > 0 : !!row.content,
          )
          .map(({ label, icon: Icon, content }) => (
            <div
              key={label}
              className="grid gap-1 py-2.5 sm:grid-cols-[8.5rem_minmax(0,1fr)] sm:gap-3"
            >
              <dt className="flex items-center gap-2 font-medium">
                <Icon
                  className="size-4 text-muted-foreground"
                  aria-hidden="true"
                />
                {label}
              </dt>
              <dd className="min-w-0 space-y-2">{content}</dd>
            </div>
          ))}
      </dl>
    </div>
  );
}
