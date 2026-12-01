import { useState } from "react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Field, Choice } from "./InteractiveFields";
import { Zap } from "lucide-react";
import { RoomSettingsSheet } from "./RoomSettingsSheet";
import type { NetworkWords } from "./network-demand";
import { Checkbox } from "@keel/ui/components/checkbox";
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

function roomPowerLabel(room?: Pick<Rack, "site" | "room">) {
  return ["Room supply", room?.site, room?.room].filter(Boolean).join(" / ");
}

function roomKey(room: Pick<Rack, "site" | "room">) {
  return JSON.stringify([room.site || "", room.room || ""]);
}

function roomPowerGroup(groups: FacilityGroup[], racks: Rack[]) {
  const keys = new Set(racks.map((rack) => rack.resource_key));
  return (
    groups.find(
      (group) =>
        group.kind === "power" &&
        group.label === roomPowerLabel(racks[0]) &&
        group.rack_keys.some((key) => keys.has(key)),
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
      label: roomPowerLabel(racks[0]),
      kind: "power",
      rack_keys: racks.map((rack) => rack.resource_key),
      ...power,
    });
  }
  return { ...input, site_constraints: { ...site, facility_groups: next } };
}

export function syncRoomPowerMembership(
  input: PlanningInput,
  previous: PlanningInput,
): PlanningInput {
  const groups = input.site_constraints?.facility_groups;
  if (!groups?.some((group) => group.kind === "power")) return input;

  const keysByRoom = new Map<string, string[]>();
  for (const rack of input.resources) {
    const room = roomKey(rack);
    const members = keysByRoom.get(room) ?? [];
    members.push(rack.resource_key);
    keysByRoom.set(room, members);
  }
  const racks = new Map(
    input.resources.map((rack) => [rack.resource_key, rack]),
  );
  const oldRacks =
    input.resources === previous.resources
      ? racks
      : new Map(previous.resources.map((rack) => [rack.resource_key, rack]));
  const layouts = new Map(
    input.room_layouts?.map((room) => [room.layout_id, room]),
  );
  const renamed = new Map(
    previous.room_layouts?.flatMap((room) => {
      const next = layouts.get(room.layout_id);
      return next ? [[roomKey(room), next] as const] : [];
    }),
  );
  let changed = false;
  const updated = groups.map((group) => {
    // 只有电力设置创建的全机房分区跟随布局。独立馈电分区沿用登记成员。
    if (group.kind !== "power") return group;
    const oldRoom = group.rack_keys
      .map((key) => oldRacks.get(key) ?? racks.get(key))
      .find((rack) => rack && roomPowerLabel(rack) === group.label);
    if (!oldRoom) return group;
    const room = renamed.get(roomKey(oldRoom)) ?? oldRoom;
    const label = roomPowerLabel(room);
    const keys = keysByRoom.get(roomKey(room));
    if (!keys) return group;
    const assigned = new Set(group.rack_keys);
    if (
      label === group.label &&
      keys.length === assigned.size &&
      keys.every((key) => assigned.has(key))
    ) {
      return group;
    }
    changed = true;
    return { ...group, label, rack_keys: keys };
  });
  return changed
    ? {
        ...input,
        site_constraints: {
          ...input.site_constraints,
          facility_groups: updated,
        },
      }
    : input;
}
export type RackPower = Pick<
  Rack,
  "available_power_w" | "power_supply_type" | "input_voltage_v" | "dual_feed"
>;
export type PlanningPowerSettings = {
  policy: NonNullable<PlanningInput["policy"]>;
  onChange: (policy: NonNullable<PlanningInput["policy"]>) => void;
  initialOpen?: boolean;
};

function PowerPlanningSettings({
  policy,
  onChange,
  w,
}: PlanningPowerSettings & {
  w: NetworkWords;
}) {
  const reserve = Number(
    ((policy?.power_reserve_ratio ?? 0.3) * 100).toFixed(2),
  );
  const [reserveText, setReserveText] = useState<string>();
  const reserveValid =
    reserveText === undefined ||
    (Number(reserveText) >= 25 && Number(reserveText) < 100);
  return (
    <section className="space-y-3 border-b pb-4">
      <h3 className="text-sm font-semibold">
        {w("供电规划约束", "Power planning requirements")}
      </h3>
      <Field label={w("电力预留（%）", "Power reserve (%)")}>
        <Input
          type="number"
          min="25"
          step="any"
          value={reserveText ?? reserve}
          onChange={(event) => {
            const text = event.target.value;
            const percentage = Number(text);
            setReserveText(text);
            if (percentage >= 25 && percentage < 100)
              onChange({ ...policy, power_reserve_ratio: percentage / 100 });
          }}
          onBlur={() => setReserveText(undefined)}
          aria-invalid={!reserveValid}
        />
      </Field>
      {!reserveValid && (
        <p role="alert" className="text-xs text-destructive">
          {w(
            "电力预留须大于或等于 25%，小于 100%。",
            "Enter a reserve of at least 25% and below 100%.",
          )}
        </p>
      )}
      <label className="flex items-center gap-2 text-sm">
        <Checkbox
          checked={policy?.require_n_minus_one ?? false}
          onCheckedChange={(enabled) =>
            onChange({ ...policy, require_n_minus_one: enabled === true })
          }
        />
        {w("核算供电单路失效", "Check single-feed loss")}
      </label>
    </section>
  );
}

export function RoomPowerSettings({
  resources,
  onApply,
  rackLabel = (key) => key,
  appliedRoom,
  facilityGroups = [],
  onSharedPower,
  disabled,
  planningPower,
}: {
  resources: Rack[];
  onApply: (keys: string[], patch: RackPower) => void;
  rackLabel?: (key: string) => string;
  appliedRoom?: Rack[];
  facilityGroups?: FacilityGroup[];
  onSharedPower?: RoomSharedPowerUpdate;
  disabled?: boolean;
  planningPower?: PlanningPowerSettings;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [target, setTarget] = useState("all");
  const [open, setOpen] = useState(!!planningPower?.initialOpen && !disabled);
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
    <RoomSettingsSheet
      icon={Zap}
      title={w("机房电力", "Room power")}
      action={w("设置电力", "Set power")}
      description={w(
        "单柜上限用于设备落位。已知上游配电总容量时可以一并登记。",
        "Rack limits guide placement. Enter the upstream supply limit when known.",
      )}
      open={open}
      onOpenChange={setOpen}
      disabled={disabled || !resources.length}
      summary={
        <>
          {resources.length
            ? w(
                `单柜上限已填写 ${resources.length - missing}/${resources.length}`,
                `Rack limits set for ${resources.length - missing}/${resources.length}`,
              )
            : w(
                "应用机柜布局后可设置",
                "Available after applying the rack layout",
              )}
          {hasSharedEditor &&
            (shared?.available_w != null
              ? ` · ${w("分区总容量", "Zone capacity")} ${shared.available_w / 1000} kW`
              : ` · ${w("分区总容量待确认", "Zone capacity unconfirmed")}`)}
        </>
      }
    >
      {planningPower && <PowerPlanningSettings {...planningPower} w={w} />}
      {hasSharedEditor && appliedRoom && onSharedPower ? (
        <Tabs defaultValue="rack">
          <TabsList>
            <TabsTrigger value="rack">
              {w("单柜上限", "Rack limits")}
            </TabsTrigger>
            <TabsTrigger value="shared">
              {w("分区总容量（选填）", "Zone capacity (optional)")}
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
    </RoomSettingsSheet>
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
          `本机房 ${racks.length} 柜共用同一供电额度时，填写上游配电确认的总容量。未知可留空，仍可按单柜上限规划。`,
          `If all ${racks.length} racks share a supply limit, enter the confirmed upstream capacity. Leave blank to plan with rack limits.`,
        )}
      </p>
      <label className="grid gap-1 text-sm">
        {w("分区可用总功率（kW）", "Total available zone power (kW)")}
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
