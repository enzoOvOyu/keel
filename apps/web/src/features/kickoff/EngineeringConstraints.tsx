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
import { networkGroupLabel, type NetworkWords } from "./network-demand";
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
    independent_failure_domains,
    minimum_surviving_gbps,
    minimum_uplink_peers,
    existing_switches_only,
  } = requirement;
  const site = input.site_constraints ?? {};
  const next = (site.network_requirements ?? []).filter(
    (item) => item.network_group !== network_group || item.plane !== plane,
  );
  if (
    independent_failure_domains ||
    minimum_surviving_gbps ||
    minimum_uplink_peers ||
    existing_switches_only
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
  const reserveValid = Number(reserveText) >= 25 && Number(reserveText) < 100;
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
          if (next) setReserveText(String(reserve));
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
              <Button type="button" disabled={!reserveValid}>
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
  change,
  editGroup,
  disabled,
  w,
}: {
  value: InputModel;
  change: (value: InputModel) => void;
  editGroup: (index: number) => void;
  disabled: boolean;
  w: NetworkWords;
}) {
  const requirements = value.site_constraints?.network_requirements ?? [];
  const notes = value.customer_notes ?? [];
  const cablePreference = value.site_constraints?.preferred_cabling;
  const cablePreferenceLabels = {
    aoc: "AOC",
    dac: "DAC",
    optical_transceiver: w("光模块＋光纤", "Transceivers + fiber"),
  };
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
  const groups = value.device_groups.flatMap((g, i) =>
    g.fixed_rack ||
    g.fixed_row ||
    g.excluded_racks?.length ||
    g.excluded_rows?.length ||
    g.same_rack ||
    g.separate_racks ||
    g.fixed_u_start ||
    g.fixed_u_positions?.length ||
    g.max_devices_per_rack
      ? [{ group: g, index: i }]
      : [],
  );
  const planeLabels: Record<NetworkRequirement["plane"], string> = {
    compute: w("GPU 计算", "GPU compute"),
    management: w("带内管理", "In-band management"),
    storage: w("存储", "Storage"),
    oob: w("带外", "OOB"),
  };
  const reserve = Number(
    ((value.policy?.power_reserve_ratio ?? 0.3) * 100).toFixed(2),
  );
  return (
    <section
      id="interactive-resilience"
      tabIndex={-1}
      className="overflow-hidden rounded-xl border bg-card focus-visible:ring-2 focus-visible:ring-ring"
    >
      <h2 className="flex items-center gap-2 border-b px-5 py-4 font-semibold">
        <ShieldCheck className="size-5 text-primary" aria-hidden="true" />{" "}
        {w("工程约束", "Engineering requirements")}
      </h2>
      <div className="divide-y px-5">
        <div className="flex flex-wrap items-start justify-between gap-2 py-3 text-sm">
          <div>
            <p className="font-medium">
              {w("供电与落位", "Power and placement")}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {w(
                `电力预留 ${reserve}% · ${groups.length} 个设备组有落位限制`,
                `${reserve}% power reserve · ${groups.length} groups have placement limits`,
              )}
              {value.policy?.require_n_minus_one
                ? w(" · 核算供电单路失效", " · Check single-feed loss")
                : ""}
            </p>
            {groups.length > 0 && (
              <ul className="mt-1 flex flex-wrap gap-2">
                {groups.map(({ group, index }) => (
                  <li key={group.group_key}>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={disabled}
                      onClick={() => editGroup(index)}
                    >
                      {group.group_key}
                      {group.max_devices_per_rack
                        ? w(
                            ` · 最多 ${group.max_devices_per_rack} 台/柜`,
                            ` · max ${group.max_devices_per_rack}/rack`,
                          )
                        : ""}
                    </Button>
                  </li>
                ))}
              </ul>
            )}
          </div>
          <div className="flex gap-3 text-xs text-primary">
            <a className="hover:underline" href="#interactive-power-reserve">
              {w("供电设置", "Power settings")}
            </a>
            <a className="hover:underline" href="#interactive-device-demand">
              {w("设备落位", "Device placement")}
            </a>
          </div>
        </div>
        <div className="flex flex-wrap items-start justify-between gap-2 py-3 text-sm">
          <div>
            <p className="font-medium">
              {w("网络与物料", "Network and materials")}
            </p>
            {requirements.length ? (
              <ul className="mt-1 space-y-0.5 text-xs text-muted-foreground">
                {requirements.map((item) => (
                  <li key={JSON.stringify([item.network_group, item.plane])}>
                    {[
                      networkGroupLabel(item.network_group, w),
                      planeLabels[item.plane],
                      item.independent_failure_domains &&
                        w("A/B 故障域独立", "Disjoint A/B domains"),
                      item.minimum_surviving_gbps &&
                        w(
                          `失效后 ≥ ${item.minimum_surviving_gbps} Gbps`,
                          `≥ ${item.minimum_surviving_gbps} Gbps after failure`,
                        ),
                      item.minimum_uplink_peers &&
                        w(
                          `${item.minimum_uplink_peers} 个独立上联对端`,
                          `${item.minimum_uplink_peers} independent upstream peers`,
                        ),
                      item.existing_switches_only &&
                        w("仅利旧", "Existing switches only"),
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </li>
                ))}
              </ul>
            ) : (
              <p className="mt-1 text-xs text-muted-foreground">
                {w("沿用所选网络方案", "Use the selected network design")}
              </p>
            )}
            {value.site_constraints?.allowed_cable_media?.length ? (
              <p className="mt-1 text-xs text-muted-foreground">
                {w("允许介质", "Allowed media")} ·{" "}
                {value.site_constraints.allowed_cable_media
                  .map((m) =>
                    m === "fiber" ? w("光纤", "Fiber") : w("铜缆", "Copper"),
                  )
                  .join(" / ")}
              </p>
            ) : null}
            {cablePreference &&
              (!value.cabling_method ||
                value.cabling_method === "recommend") && (
                <p className="mt-1 text-xs text-muted-foreground">
                  {w("方案偏好", "Cabling preference")} ·{" "}
                  {cablePreferenceLabels[cablePreference]}
                </p>
              )}
          </div>
          <a
            className="text-xs text-primary hover:underline"
            href="#interactive-network"
          >
            {w("网络设置", "Network settings")}
          </a>
        </div>
        <div className="py-3">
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
            <Sheet>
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
      </div>
    </section>
  );
}
