import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Field, Choice } from "./InteractiveFields";

type Rack = components["schemas"]["KickoffInteractiveRackResource"];
export type RackPower = Pick<
  Rack,
  "available_power_w" | "power_supply_type" | "input_voltage_v" | "dual_feed"
>;
export function RoomPowerSettings({
  resources,
  onApply,
  rackLabel = (key) => key,
  initiallyOpen = false,
}: {
  resources: Rack[];
  onApply: (keys: string[], patch: RackPower) => void;
  rackLabel?: (key: string) => string;
  initiallyOpen?: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [target, setTarget] = useState("all");
  const [open, setOpen] = useState(initiallyOpen);
  const scope = resources.some((r) => r.resource_key === target)
    ? target
    : "all";
  const selected =
    scope === "all"
      ? resources
      : resources.filter((r) => r.resource_key === scope);
  const missing = resources.filter(
    (r) => !(r.available_power_w && r.available_power_w > 0),
  ).length;
  return (
    <details
      open={open}
      onToggle={(e) => setOpen(e.currentTarget.open)}
      className="rounded-lg border p-3 text-sm"
    >
      <summary className="cursor-pointer font-medium">
        {w("电力信息", "Power information")}
        <span className="ml-2 text-xs font-normal text-muted-foreground">
          {missing
            ? w(`${missing}柜待填写`, `${missing} racks need power limits`)
            : resources.length
              ? w("已填写", "Configured")
              : w("必填", "Required")}
        </span>
      </summary>
      {!resources.length ? (
        <p className="mt-3 text-xs text-muted-foreground">
          {w(
            "先应用机柜布局，再填写各柜电力信息。",
            "Apply the rack layout first, then enter its power information.",
          )}
        </p>
      ) : (
        <div className="mt-3 space-y-4">
          <Field label={w("应用范围", "Apply to")}>
            <Choice
              label={w("电力信息应用范围", "Power information scope")}
              value={scope}
              onChange={setTarget}
              options={[
                [
                  "all",
                  w(
                    `本机房全部${resources.length}个机柜`,
                    `All ${resources.length} racks in this room`,
                  ),
                ],
                ...resources.map(
                  (r) =>
                    [r.resource_key, rackLabel(r.resource_key)] as [
                      string,
                      string,
                    ],
                ),
              ]}
            />
          </Field>
          <PowerForm
            key={JSON.stringify([scope, selected.map((r) => r.resource_key)])}
            resources={selected}
            onApply={(patch) =>
              onApply(
                selected.map((r) => r.resource_key),
                patch,
              )
            }
          />
        </div>
      )}
    </details>
  );
}
function PowerForm({
  resources,
  onApply,
}: {
  resources: Rack[];
  onApply: (patch: RackPower) => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [patch, setPatch] = useState<RackPower>({});
  const [applied, setApplied] = useState(false);
  const common = <K extends keyof RackPower>(key: K): RackPower[K] => {
    const first = resources[0]?.[key];
    return resources.every((r) => r[key] === first) ? first : undefined;
  };
  const current = <K extends keyof RackPower>(key: K): RackPower[K] =>
    key in patch ? patch[key] : common(key);
  const update = (values: RackPower) => {
    setPatch((p) => ({ ...p, ...values }));
    setApplied(false);
  };
  const power = current("available_power_w");
  const voltage = current("input_voltage_v");
  const valid =
    power !== undefined && power > 0 && (voltage === undefined || voltage > 0);
  return (
    <div className="space-y-4">
      <Field
        label={w(
          "单柜可用功率上限（kW）*",
          "Available power limit per rack (kW) *",
        )}
      >
        <Input
          type="number"
          min="0.001"
          step="any"
          aria-required="true"
          aria-label={w("单柜可用功率上限", "Available power limit per rack")}
          placeholder={w("填写现场可用上限", "Enter the site-declared limit")}
          value={power === undefined ? "" : power / 1000}
          onChange={(e) =>
            update({
              available_power_w:
                e.target.value === ""
                  ? undefined
                  : Number(e.target.value) * 1000,
            })
          }
        />
      </Field>
      <p className="text-xs leading-5 text-muted-foreground">
        {w(
          "填写预留前、可供本项目使用的功率上限。批量填写会统一所选机柜的上限；供电信息只更新你修改的项。",
          "Enter capacity available to this project before the planning reserve. Bulk entry sets the selected racks' limit; other supply details change only when edited.",
        )}
      </p>
      <Field label={w("供电方式（选填）", "Supply type (optional)")}>
        <Choice
          label={w("供电方式", "Supply type")}
          value={current("power_supply_type") || "unknown"}
          onChange={(v) =>
            update({
              power_supply_type:
                v === "unknown"
                  ? undefined
                  : (v as RackPower["power_supply_type"]),
            })
          }
          options={[
            ["unknown", w("未指定 / 各柜不同", "Unspecified / varies")],
            ["single_phase_ac", w("单相交流", "Single-phase AC")],
            ["three_phase_ac", w("三相交流", "Three-phase AC")],
            ["dc", w("直流", "DC")],
          ]}
        />
      </Field>
      <Field
        label={w(
          "输入电压（V，选填；三相填线电压）",
          "Input voltage (V, optional; line-to-line for 3-phase)",
        )}
      >
        <Input
          type="number"
          min="0.001"
          step="any"
          aria-label={w("输入电压", "Input voltage")}
          value={voltage ?? ""}
          onChange={(e) =>
            update({
              input_voltage_v:
                e.target.value === "" ? undefined : Number(e.target.value),
            })
          }
        />
      </Field>
      <Field label={w("A/B路供电（选填）", "A/B feeds (optional)")}>
        <Choice
          label={w("A/B路供电", "A/B feeds")}
          value={
            current("dual_feed") === undefined
              ? "unknown"
              : current("dual_feed")
                ? "dual"
                : "single"
          }
          onChange={(v) =>
            update({ dual_feed: v === "unknown" ? undefined : v === "dual" })
          }
          options={[
            ["unknown", w("未确认 / 各柜不同", "Unknown / varies")],
            ["dual", w("A/B双路", "A/B feeds")],
            ["single", w("单路", "Single feed")],
          ]}
        />
      </Field>
      <Button
        type="button"
        variant="outline"
        className="w-full"
        disabled={!resources.length || !valid || applied}
        onClick={() => {
          onApply({ ...patch, available_power_w: power });
          setApplied(true);
        }}
      >
        {applied
          ? w("已应用电力信息", "Power information applied")
          : w(
              `应用到${resources.length}个机柜`,
              `Apply to ${resources.length} racks`,
            )}
      </Button>
    </div>
  );
}
