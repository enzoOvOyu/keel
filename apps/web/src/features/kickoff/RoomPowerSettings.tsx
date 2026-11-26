import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Field, Choice } from "./InteractiveFields";
import { Zap } from "lucide-react";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@keel/ui/components/sheet";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@keel/ui/components/tabs";

type Schemas = components["schemas"];
type Rack = Schemas["KickoffInteractiveRackResource"];
type FacilityGroup = Schemas["KickoffSiteFacilityGroup"];
type PlanningInput = Schemas["KickoffInteractiveInput"];
type SharedCapacity = Pick<
  FacilityGroup,
  "available_w" | "available_after_failure_w"
>;
export type RoomSharedPowerUpdate = (
  racks: Rack[],
  power?: SharedCapacity,
) => void;

function roomPowerLabel(racks: Rack[]) {
  return ["Room supply", racks[0]?.site, racks[0]?.room]
    .filter(Boolean)
    .join(" / ");
}

function roomPowerGroup(groups: FacilityGroup[], racks: Rack[]) {
  const keys = new Set(racks.map((rack) => rack.resource_key));
  return (
    groups.find(
      (group) =>
        group.kind === "power" && group.label === roomPowerLabel(racks),
    ) ??
    groups.find(
      (group) =>
        group.kind === "power" &&
        group.rack_keys.length === keys.size &&
        group.rack_keys.every((key) => keys.has(key)),
    )
  );
}

export function updateRoomPowerGroups(
  input: PlanningInput,
  racks: Rack[],
  power?: SharedCapacity,
): PlanningInput {
  const site = input.site_constraints ?? {};
  const groups = site.facility_groups ?? [];
  const current = roomPowerGroup(groups, racks);
  const next = groups.filter((group) => group !== current);
  if (power && racks.length) {
    next.push({
      label: current?.label ?? roomPowerLabel(racks),
      kind: "power",
      rack_keys: racks.map((rack) => rack.resource_key),
      ...power,
    });
  }
  return { ...input, site_constraints: { ...site, facility_groups: next } };
}
export type RackPower = Pick<
  Rack,
  "available_power_w" | "power_supply_type" | "input_voltage_v" | "dual_feed"
>;
export function RoomPowerSettings({
  resources,
  onApply,
  rackLabel = (key) => key,
  appliedRoom,
  facilityGroups = [],
  onSharedPower,
  disabled,
}: {
  resources: Rack[];
  onApply: (keys: string[], patch: RackPower) => void;
  rackLabel?: (key: string) => string;
  appliedRoom?: Rack[];
  facilityGroups?: FacilityGroup[];
  onSharedPower?: RoomSharedPowerUpdate;
  disabled?: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [target, setTarget] = useState("all");
  const [open, setOpen] = useState(false);
  const shared =
    appliedRoom?.length && onSharedPower
      ? roomPowerGroup(facilityGroups, appliedRoom)
      : undefined;
  const hasSharedEditor = !!appliedRoom?.length && !!onSharedPower;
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
  const rackEditor = resources.length ? (
    <div className="space-y-4">
      {resources.length > 1 && (
        <Field label={w("应用范围", "Apply to")}>
          <Choice
            label={w("电力信息应用范围", "Power information scope")}
            value={scope}
            onChange={setTarget}
            options={[
              [
                "all",
                w(
                  `本机房全部 ${resources.length} 柜`,
                  `All ${resources.length} racks in this room`,
                ),
              ],
              ...resources.map(
                (rack) =>
                  [rack.resource_key, rackLabel(rack.resource_key)] as [
                    string,
                    string,
                  ],
              ),
            ]}
          />
        </Field>
      )}
      <PowerForm
        key={scope}
        resources={selected}
        onApply={(patch) => {
          onApply(
            selected.map((rack) => rack.resource_key),
            patch,
          );
          setOpen(false);
        }}
      />
    </div>
  ) : null;
  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <div className="flex flex-wrap items-center justify-between gap-3 border-y py-3 text-sm">
        <div className="flex min-w-0 items-center gap-3">
          <Zap className="size-4 shrink-0 text-primary" aria-hidden="true" />
          <div>
            <div className="font-medium">{w("机房电力", "Room power")}</div>
            <div className="text-xs text-muted-foreground">
              {resources.length
                ? w(
                    `单柜上限已填写 ${resources.length - missing}/${resources.length}`,
                    `Rack limits set for ${resources.length - missing}/${resources.length}`,
                  )
                : w(
                    "应用机柜布局后可设置",
                    "Available after applying the rack layout",
                  )}
              {shared?.available_w != null &&
                ` · ${w("共享容量", "Shared capacity")} ${shared.available_w / 1000} kW`}
            </div>
          </div>
        </div>
        <SheetTrigger asChild>
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={disabled || !resources.length}
          >
            {w("设置电力", "Set power")}
          </Button>
        </SheetTrigger>
      </div>
      <SheetContent className="overflow-y-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{w("机房电力", "Room power")}</SheetTitle>
          <SheetDescription>
            {w(
              "设备落位同时遵守单柜可用上限和已登记的机房共享容量。",
              "Device placement honors rack limits and any documented shared capacity.",
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="p-5">
          {hasSharedEditor && appliedRoom && onSharedPower ? (
            <Tabs defaultValue="rack">
              <TabsList>
                <TabsTrigger value="rack">
                  {w("单柜上限", "Rack limits")}
                </TabsTrigger>
                <TabsTrigger value="shared">
                  {w("共享容量", "Shared capacity")}
                </TabsTrigger>
              </TabsList>
              <TabsContent value="rack" className="mt-3">
                {rackEditor}
              </TabsContent>
              <TabsContent value="shared" className="mt-3">
                <SharedPowerForm
                  racks={appliedRoom}
                  current={shared}
                  w={w}
                  onApply={(patch) => {
                    onSharedPower(appliedRoom, patch);
                    setOpen(false);
                  }}
                />
              </TabsContent>
            </Tabs>
          ) : (
            rackEditor
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

function SharedPowerForm({
  racks,
  current,
  w,
  onApply,
}: {
  racks: Rack[];
  current?: SharedCapacity;
  w: (zh: string, en: string) => string;
  onApply: (power?: SharedCapacity) => void;
}) {
  const [limit, setLimit] = useState(
    current?.available_w == null ? "" : String(current.available_w / 1000),
  );
  const [failover, setFailover] = useState(
    current?.available_after_failure_w == null
      ? ""
      : String(current.available_after_failure_w / 1000),
  );
  const valid =
    limit !== "" && Number(limit) >= 0 && (!failover || Number(failover) >= 0);
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        {w(
          `本机房 ${racks.length} 柜共用。填写可分配给本项目的总容量。`,
          `Shared by ${racks.length} racks. Enter the total available to this project.`,
        )}
      </p>
      <label className="grid gap-1 text-sm">
        {w("共享可用功率（kW）", "Shared available power (kW)")}
        <Input
          type="number"
          min={0}
          step="any"
          value={limit}
          onChange={(event) => setLimit(event.target.value)}
        />
      </label>
      <label className="grid gap-1 text-sm">
        {w(
          "故障后可用功率（kW，选填）",
          "Available power after a failure (kW, optional)",
        )}
        <Input
          type="number"
          min={0}
          step="any"
          value={failover}
          onChange={(event) => setFailover(event.target.value)}
        />
      </label>
      <div className="flex justify-end gap-2">
        {current && (
          <Button type="button" variant="ghost" onClick={() => onApply()}>
            {w("移除共享上限", "Remove shared limit")}
          </Button>
        )}
        <Button
          type="button"
          disabled={!valid}
          onClick={() =>
            onApply({
              available_w: Number(limit) * 1000,
              available_after_failure_w:
                failover === "" ? undefined : Number(failover) * 1000,
            })
          }
        >
          {w("应用共享上限", "Apply shared limit")}
        </Button>
      </div>
    </div>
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
  const common = <K extends keyof RackPower>(key: K): RackPower[K] => {
    const first = resources[0]?.[key];
    return resources.every((r) => r[key] === first) ? first : undefined;
  };
  const current = <K extends keyof RackPower>(key: K): RackPower[K] =>
    key in patch ? patch[key] : common(key);
  const update = (values: RackPower) => {
    setPatch((p) => ({ ...p, ...values }));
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
        disabled={!resources.length || !valid}
        onClick={() => {
          onApply({ ...patch, available_power_w: power });
        }}
      >
        {w(
          `应用到 ${resources.length} 个机柜`,
          `Apply to ${resources.length} racks`,
        )}
      </Button>
    </div>
  );
}
