import type { S } from "./query";

export function rackPlanningPower(
  field: "capacity" | "planned_load" | "headroom",
  ...sources: (S["CmdbAsset"]["source_details"] | undefined)[]
) {
  const key = "location.rack_power." + field;
  for (const source of sources) {
    const value = source?.engineering?.[key];
    const unit = source?.units?.[key];
    if (value && unit) {
      const basis = source?.engineering?.[key + "_basis"];
      return unit === "W" && Number.isFinite(Number(value))
        ? { value: Number(value) / 1000, unit: "kW", basis }
        : { value, unit, basis };
    }
  }
  if (field === "capacity") {
    for (const source of sources) {
      const value = source?.engineering?.["power.available_power_w"];
      if (value && Number.isFinite(Number(value)) && Number(value) > 0) {
        return { value: Number(value) / 1000, unit: "kW", basis: undefined };
      }
    }
  }
}

export function rackPowerSettings(
  source: S["CmdbAsset"]["source_details"],
  w: (zh: string, en: string) => string,
): [string, string | undefined][] {
  const fields = source?.engineering;
  const supplyTypes: Record<string, string> = {
    single_phase_ac: w("单相交流", "Single-phase AC"),
    three_phase_ac: w("三相交流", "Three-phase AC"),
    dc: w("直流", "DC"),
  };
  const voltage = fields?.["power.input_voltage_v"];
  const dual = fields?.["power.dual_feed_declared"];
  return [
    [w("供电方式", "Supply"), supplyTypes[fields?.["power.supply_type"] ?? ""]],
    [w("输入电压", "Input voltage"), voltage ? `${voltage} V` : undefined],
    [
      w("A/B 路供电", "A/B feeds"),
      dual === "true"
        ? w("已规划", "Planned")
        : dual === "false"
          ? w("单路", "Single feed")
          : undefined,
    ],
    [w("供电故障域", "Power failure domain"), fields?.["power.failure_domain"]],
  ];
}
