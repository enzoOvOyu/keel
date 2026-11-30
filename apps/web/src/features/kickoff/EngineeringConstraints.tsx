import { useState } from "react";
import { ShieldCheck, Zap } from "lucide-react";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Sheet,
  SheetClose,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@keel/ui/components/sheet";
import { Field } from "./InteractiveFields";
import {
  networkGroupLabel,
  storageSolutions,
  storageTransports,
  type NetworkWords,
} from "./network-demand";
import { RoomSettingsSheet } from "./RoomSettingsSheet";

type InputModel = components["schemas"]["KickoffInteractiveInput"];
export type NetworkRequirement =
  components["schemas"]["KickoffSiteNetworkRequirement"];

export function requirementFor(
  input: InputModel,
  network_group: string,
  plane: NetworkRequirement["plane"],
): NetworkRequirement {
  return (
    input.site_constraints?.network_requirements?.find(
      (item) => item.network_group === network_group && item.plane === plane,
    ) ?? { network_group, plane }
  );
}
export function setRequirement(
  input: InputModel,
  requirement: NetworkRequirement,
): InputModel {
  const {
    network_group,
    plane,
    compute_cluster,
    compute_technology,
    compute_pattern,
    compute_reference,
    compute_pod,
    max_inter_su_oversubscription,
    independent_failure_domains,
    compact_reference_su,
    minimum_node_access_gbps,
    minimum_surviving_gbps,
    minimum_uplink_peers,
    existing_switches_only,
  } = requirement;
  const site = input.site_constraints ?? {};
  const next = (site.network_requirements ?? []).filter(
    (item) => item.network_group !== network_group || item.plane !== plane,
  );
  if (
    compute_cluster ||
    compute_technology ||
    compute_pattern ||
    compute_reference ||
    compute_pod ||
    max_inter_su_oversubscription ||
    independent_failure_domains !== undefined ||
    compact_reference_su !== undefined ||
    minimum_node_access_gbps ||
    minimum_surviving_gbps ||
    minimum_uplink_peers ||
    existing_switches_only !== undefined
  )
    next.push(requirement);
  return {
    ...input,
    site_constraints: {
      ...site,
      network_requirements: next.length ? next : undefined,
    },
  };
}

export function PowerPlanningSettings({
  value,
  change,
  disabled,
  initialOpen,
  w,
}: {
  value: InputModel;
  change: (input: InputModel) => void;
  w: NetworkWords;
  disabled: boolean;
  initialOpen: boolean;
}) {
  const policy = value.policy!;
  const reserve = Number(
    ((policy.power_reserve_ratio ?? 0.3) * 100).toFixed(2),
  );
  const [open, setOpen] = useState(initialOpen && !disabled);
  const [reserveText, setReserveText] = useState(String(reserve));
  const [factorText, setFactorText] = useState(
    String(policy.design_power_factor ?? 1.25),
  );
  const reserveValid = Number(reserveText) >= 25 && Number(reserveText) < 100;
  const factor = Number(factorText);
  const factorValid = factor >= 1 && factor <= 2;
  return (
    <div
      id="interactive-power-reserve"
      tabIndex={-1}
      className="scroll-mt-20 border-b px-5"
    >
      <RoomSettingsSheet
        icon={Zap}
        title={w("供电规划约束", "Power planning requirements")}
        summary={
          w(`预留 ${reserve}%`, `${reserve}% reserve`) +
          (policy.require_n_minus_one
            ? w(" · 核算供电单路失效", " · Check single-feed loss")
            : "")
        }
        action={w("设置供电约束", "Set power requirements")}
        description={w(
          "预留比例作用于单柜可用功率；单路失效沿用已登记的独立回路及故障后容量。",
          "The reserve applies to per-rack power. A feed-loss check uses declared independent feeds and failover capacity.",
        )}
        disabled={disabled}
        open={!disabled && open}
        onOpenChange={(next) => {
          if (next) {
            setReserveText(String(reserve));
            setFactorText(String(policy.design_power_factor ?? 1.25));
          }
          setOpen(next);
        }}
      >
        <div className="space-y-4">
          <Field
            label={w(
              "电力预留（%，25 至低于 100）",
              "Power reserve (%, 25 to below 100)",
            )}
          >
            <Input
              type="number"
              min="25"
              max="99.99"
              step="0.01"
              value={reserveText}
              onChange={(event) => {
                const val = Number(event.target.value);
                setReserveText(event.target.value);
                if (val >= 25 && val < 100)
                  change({
                    ...value,
                    policy: { ...policy, power_reserve_ratio: val / 100 },
                  });
              }}
              aria-invalid={!reserveValid}
            />
          </Field>
          <Field label={w("典型功耗估算系数", "Typical power multiplier")}>
            <Input
              type="number"
              min="1"
              max="2"
              step="0.01"
              value={factorText}
              aria-invalid={!factorValid}
              onChange={(event) => {
                setFactorText(event.target.value);
                const multiplier = Number(event.target.value);
                if (multiplier >= 1 && multiplier <= 2)
                  change({
                    ...value,
                    policy: { ...policy, design_power_factor: multiplier },
                  });
              }}
            />
          </Field>
          <label className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={policy.require_n_minus_one}
              onCheckedChange={(v) =>
                change({
                  ...value,
                  policy: { ...policy, require_n_minus_one: v === true },
                })
              }
            />
            {w("核算供电单路失效", "Check single-feed loss")}
          </label>
          <div className="flex justify-end border-t pt-3">
            <SheetClose asChild>
              <Button type="button" disabled={!reserveValid || !factorValid}>
                {w("完成设置", "Done")}
              </Button>
            </SheetClose>
          </div>
        </div>
      </RoomSettingsSheet>
    </div>
  );
}

export function EngineeringConstraints({
  value,
  effectiveSolution,
  w,
}: {
  value: InputModel;
  effectiveSolution?: Pick<
    components["schemas"]["KickoffPlanningSolution"],
    | "effective_network_requirements"
    | "effective_storage_requirements"
    | "power_estimates"
  >;
  w: NetworkWords;
}) {
  const site = value.site_constraints;
  const requirements =
    effectiveSolution?.effective_network_requirements ??
    site?.network_requirements ??
    [];
  const auto = w("由规划安排", "Automatic planning");
  const reserve = Number(
    ((value.policy?.power_reserve_ratio ?? 0.3) * 100).toFixed(2),
  );
  const rackLabels = new Map(
    value.resources.map((rack) => [
      rack.resource_key,
      rack.display_name || rack.resource_key,
    ]),
  );
  const rackLabel = (key: string) => rackLabels.get(key) ?? key;
  const power = (watts: number) =>
    watts >= 1000
      ? `${Number((watts / 1000).toFixed(3))} kW`
      : `${Number(watts.toFixed(2))} W`;
  const powerEstimates = (effectiveSolution?.power_estimates ?? []).map(
    (item) => {
      const perDevice = w(
        `${power(item.planning_w)}/台 · ${item.quantity} 台`,
        `${power(item.planning_w)} per unit · ${item.quantity} units`,
      );
      return {
        label: item.group_key,
        details:
          item.basis === "scaled_typical"
            ? `${w("典型功耗", "Typical power")} ${power(item.reference_w)} × ${Number(item.factor.toFixed(3))} = ${perDevice}`
            : `${w("厂商参考预算", "Vendor reference budget")} · ${perDevice}`,
      };
    },
  );
  const rowLabel = (row: string) => row.split("/").filter(Boolean).join(" / ");
  const mountingFace = {
    front: w("正面", "Front"),
    rear: w("背面", "Rear"),
    both: w("占用两面", "Both faces"),
  };
  const placements = value.device_groups.flatMap((group) => {
    const details = [
      group.fixed_rack &&
        w("指定机柜 ", "Fixed rack ") + rackLabel(group.fixed_rack),
      group.fixed_row && w("指定排 ", "Fixed row ") + rowLabel(group.fixed_row),
      group.fixed_u_start != null &&
        w("连续起始 U 位 ", "Contiguous start U ") + group.fixed_u_start,
      !!group.fixed_u_positions?.length &&
        w("逐台 U 位 ", "Exact U positions ") +
          group.fixed_u_positions?.join("、"),
      !!group.excluded_racks?.length &&
        w("禁放机柜 ", "Excluded racks ") +
          group.excluded_racks?.map(rackLabel).join("、"),
      !!group.excluded_rows?.length &&
        w("禁放排 ", "Excluded rows ") +
          group.excluded_rows?.map(rowLabel).join("、"),
      group.same_rack && w("整组同柜", "One rack for the group"),
      group.separate_racks && w("每台分柜", "One device per rack"),
      group.max_devices_per_rack != null &&
        w(
          `每柜最多 ${group.max_devices_per_rack} 台`,
          `Max ${group.max_devices_per_rack} per rack`,
        ),
      group.mounting_face &&
        w("安装面 ", "Mounting face ") + mountingFace[group.mounting_face],
      !!group.psu_feeds?.length &&
        w("PSU 回路 ", "PSU feeds ") + group.psu_feeds?.join("、"),
    ].filter(Boolean);
    return details.length
      ? [{ label: group.group_key, details: details.join(" · ") }]
      : [];
  });
  const planeLabels: Record<NetworkRequirement["plane"], string> = {
    compute: w("GPU 计算", "GPU compute"),
    management: w("带内管理", "In-band management"),
    storage: w("独立存储", "Dedicated storage"),
    oob: w("带外", "OOB"),
  };
  const visibleRequirements = requirements.filter(
    (item) => item.plane !== "oob" || value.include_oob !== false,
  );
  const network = visibleRequirements.flatMap((item) => {
    const details = [
      item.compact_reference_su === true &&
        w("不足一个 SU 时按本期定容", "Size for this phase below one SU"),
      item.compact_reference_su === false &&
        w("预留完整 SU 布线", "Reserve full SU wiring"),
      item.compute_technology &&
        { ethernet: "Ethernet", roce: "RoCE", infiniband: "InfiniBand" }[
          item.compute_technology
        ],
      item.compute_cluster && w("集群 ", "Cluster ") + item.compute_cluster,
      item.compute_pod && `Pod ${item.compute_pod}`,
      item.max_inter_su_oversubscription &&
        w(
          `跨 SU 超售目标 ≤ ${item.max_inter_su_oversubscription}:1`,
          `Cross-SU oversubscription target ≤ ${item.max_inter_su_oversubscription}:1`,
        ),
      item.independent_failure_domains &&
        w("A/B 故障域独立", "Disjoint A/B failure domains"),
      item.independent_failure_domains === false &&
        w("允许共用故障域", "Shared failure domains allowed"),
      item.existing_switches_only &&
        w("仅用已有交换机", "Selected switches only"),
      item.minimum_node_access_gbps != null &&
        w(
          `节点或托盘单向接入 ≥ ${item.minimum_node_access_gbps} Gbps`,
          `One-way access ≥ ${item.minimum_node_access_gbps} Gbps per server or tray`,
        ),
      item.minimum_surviving_gbps != null &&
        w(
          `单台交换机失效后每节点 ≥ ${item.minimum_surviving_gbps} Gbps`,
          `≥ ${item.minimum_surviving_gbps} Gbps per node after one switch fails`,
        ),
      item.minimum_uplink_peers != null &&
        w(
          `每台接入交换机至少 ${item.minimum_uplink_peers} 个汇聚对端`,
          `At least ${item.minimum_uplink_peers} aggregation peers per access switch`,
        ),
    ].filter(Boolean);
    return details.length
      ? [
          {
            label:
              networkGroupLabel(item.network_group, w) +
              " · " +
              planeLabels[item.plane],
            details: details.join(" · "),
          },
        ]
      : [];
  });
  for (const group of effectiveSolution?.effective_storage_requirements ??
    site?.storage_groups ??
    []) {
    if (group.mode === "none") continue;
    const intent = group.mode === "dedicated" ? group.intent : undefined;
    const details = [
      intent &&
        w(
          storageSolutions[intent.solution].label,
          storageSolutions[intent.solution].english,
        ),
      intent && storageTransports[intent.transport],
      intent?.link_gbps &&
        w(
          `${intent.link_gbps} Gbps / 链路`,
          `${intent.link_gbps} Gbps per link`,
        ),
      group.minimum_host_gbps != null &&
        w(
          `每台主机至少 ${group.minimum_host_gbps} Gbps`,
          `At least ${group.minimum_host_gbps} Gbps per host`,
        ),
      group.intent?.host_link_gbps &&
        w(
          `主机接入 ${group.intent.host_link_gbps} Gbps`,
          `Host access ${group.intent.host_link_gbps} Gbps`,
        ),
      group.intent?.backend_link_gbps &&
        w(
          `独立后端 ${group.intent.backend_link_gbps} Gbps`,
          `Private backend ${group.intent.backend_link_gbps} Gbps`,
        ),
      group.aggregate_read_gbps != null &&
        w(
          `聚合读 ${group.aggregate_read_gbps} Gbps`,
          `Aggregate read ${group.aggregate_read_gbps} Gbps`,
        ),
      group.aggregate_write_gbps != null &&
        w(
          `聚合写 ${group.aggregate_write_gbps} Gbps`,
          `Aggregate write ${group.aggregate_write_gbps} Gbps`,
        ),
      group.minimum_member_count != null &&
        w(
          `至少 ${group.minimum_member_count} 个独立接入对端`,
          `At least ${group.minimum_member_count} distinct access peers`,
        ),
    ].filter(Boolean);
    if (details.length) {
      network.push({
        label:
          networkGroupLabel(group.network_group, w) +
          " · " +
          (group.mode === "converged"
            ? w("存储与带内共网", "Converged storage")
            : planeLabels.storage),
        details: details.join(" · "),
      });
    }
  }
  if (value.include_oob === false) {
    network.push({
      label: planeLabels.oob,
      details: w("本期不规划", "Omitted from this plan"),
    });
  }

  const cablingLabels = {
    aoc: "AOC",
    apc: w("光模块＋APC 光纤", "Transceivers + APC fiber"),
    dac: "DAC",
    optical_transceiver: w("光模块＋光纤", "Transceivers + fiber"),
  };
  const medium = site?.allowed_cable_media?.map((m) =>
    m === "fiber" ? w("光纤", "Fiber") : w("铜缆", "Copper"),
  );
  const method = value.cabling_method;
  const preference = site?.preferred_cabling;
  const materials =
    method && method !== "recommend"
      ? w("指定方案 ", "Required method ") + cablingLabels[method]
      : preference
        ? w("优先方案 ", "Preferred method ") + cablingLabels[preference]
        : w("按端口和距离选型", "Match ports and distance");
  const reuse = visibleRequirements
    .filter((item) => item.existing_switches_only)
    .map(
      (item) =>
        networkGroupLabel(item.network_group, w) +
        " · " +
        planeLabels[item.plane],
    );

  const scopedValues = (entries: { label: string; details: string }[]) =>
    entries.length > 0 ? (
      <ul className="min-w-0 space-y-2">
        {entries.map(({ label, details }) => (
          <li
            key={label + details}
            className="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 break-words"
          >
            <span className="font-medium">{label}</span>
            <span className="text-muted-foreground">{details}</span>
          </li>
        ))}
      </ul>
    ) : (
      <p className="text-muted-foreground">{auto}</p>
    );
  const titleStyle = "shrink-0 font-medium sm:w-32";
  const rowStyle =
    "flex flex-col items-start gap-1.5 py-3 sm:flex-row sm:gap-4";

  return (
    <section
      id="interactive-resilience"
      tabIndex={-1}
      className="overflow-hidden rounded-xl border bg-card focus-visible:ring-2 focus-visible:ring-ring"
    >
      <h2 className="flex items-center gap-2 border-b px-5 py-4 font-semibold">
        <ShieldCheck className="size-5 text-primary" aria-hidden="true" />
        {w("工程约束", "Engineering requirements")}
      </h2>
      <div className="divide-y px-5 text-sm">
        <div className={rowStyle}>
          <h3 className={titleStyle}>{w("供电", "Power")}</h3>
          <p className="text-muted-foreground">
            {w(`电力预留 ${reserve}%`, `${reserve}% power reserve`)}
            {" · "}
            {value.policy?.require_n_minus_one
              ? w("核算单路失效", "Check single-feed loss")
              : w("未启用单路失效核算", "Single-feed loss check off")}
          </p>
        </div>
        {powerEstimates.length > 0 && (
          <div className={rowStyle}>
            <h3 className={titleStyle}>
              {w("规划功耗估算", "Planning power estimates")}
            </h3>
            {scopedValues(powerEstimates)}
          </div>
        )}
        <div className={rowStyle}>
          <h3 className={titleStyle}>{w("设备落位", "Device placement")}</h3>
          {scopedValues(placements)}
        </div>
        <div className={rowStyle}>
          <h3 className={titleStyle}>
            {w("网络约束", "Network requirements")}
          </h3>
          {scopedValues(network)}
        </div>
        <div className={rowStyle}>
          <h3 className={titleStyle}>
            {w("线缆与交换机范围", "Cabling and switch scope")}
          </h3>
          <div className="min-w-0 space-y-1 break-words text-muted-foreground">
            <p>
              {medium?.length
                ? w("允许介质 ", "Allowed media ") + medium.join("、")
                : w("不限介质", "Any compatible medium")}
              {" · "}
              {materials}
            </p>
            {reuse.length > 0 && (
              <p>
                {w("仅使用已选交换机", "Selected switches only")} ·{" "}
                {reuse.join("；")}
              </p>
            )}
          </div>
        </div>
      </div>
    </section>
  );
}

export function CustomerPlanningNotes({
  value,
  change,
  disabled,
  showPrior = false,
  w,
}: {
  value: InputModel;
  change: (input: InputModel) => void;
  disabled: boolean;
  showPrior?: boolean;
  w: NetworkWords;
}) {
  const notes = value.customer_notes ?? [];
  const legacy = [
    ...value.objectives.map((note, index) => ({
      field: "objectives" as const,
      note,
      index,
    })),
    ...value.constraints.map((note, index) => ({
      field: "constraints" as const,
      note,
      index,
    })),
  ].filter(({ note }) => note.trim());
  return (
    <div
      id="interactive-customer-notes"
      tabIndex={-1}
      className="scroll-mt-20 rounded-xl border bg-card px-5 py-3 focus-visible:ring-2 focus-visible:ring-ring"
    >
      <Field label={w("客户说明（选填）", "Customer notes (optional)")}>
        <Textarea
          disabled={disabled}
          value={notes.join("\n")}
          rows={2}
          onChange={(event) =>
            change({
              ...value,
              customer_notes: event.target.value.split("\n"),
            })
          }
        />
      </Field>
      {legacy.length > 0 && (
        <Sheet defaultOpen={showPrior && !disabled}>
          <div className="mt-2 flex items-center justify-between gap-2 text-xs text-muted-foreground">
            <p>
              {w(
                `保留 ${legacy.length} 条历史要求`,
                `${legacy.length} prior requirements retained`,
              )}
            </p>
            <SheetTrigger asChild>
              <Button type="button" size="sm" variant="ghost">
                {w("查看历史要求", "View prior requirements")}
              </Button>
            </SheetTrigger>
          </div>
          <SheetContent
            aria-describedby={undefined}
            className="overflow-y-auto sm:max-w-xl"
          >
            <SheetHeader>
              <SheetTitle>{w("历史要求", "Prior requirements")}</SheetTitle>
            </SheetHeader>
            <div className="divide-y px-5 pb-5 text-sm [&>div]:py-3">
              {legacy.map(({ field, note, index }) => (
                <div
                  key={field + ":" + index}
                  className="flex items-center justify-between gap-3"
                >
                  <p>{note}</p>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    disabled={disabled}
                    onClick={() =>
                      change({
                        ...value,
                        [field]: value[field].map((text, i) =>
                          i === index ? "" : text,
                        ),
                        customer_notes: [
                          ...notes.filter((text) => text.trim()),
                          note,
                        ],
                      })
                    }
                  >
                    {w("转为客户说明", "Move to customer notes")}
                  </Button>
                </div>
              ))}
            </div>
          </SheetContent>
        </Sheet>
      )}
    </div>
  );
}
