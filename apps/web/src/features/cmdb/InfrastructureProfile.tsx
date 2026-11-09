import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Input } from "@keel/ui/components/input";
import { Button } from "@keel/ui/components/button";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { Field } from "../admin/common";
import { CatalogRows } from "./CatalogTables";
export type Infrastructure = components["schemas"]["CmdbInfrastructureProfile"];
export type Breakout = components["schemas"]["CmdbBreakoutMode"];
const labels: Record<string, [string, string]> = {
  category: ["设备类别", "Device category"],
  switch_asic: ["交换芯片", "Switch ASIC"],
  switch_capacity_bps: ["交换容量 (bps)", "Switch capacity (bps)"],
  rack_height_u: ["可用机架高度 (U)", "Usable rack capacity (U)"],
  mounting_width_inches: ["安装宽度 (inch)", "Mounting width (inch)"],
  usable_depth_mm: ["可用安装深度 (mm)", "Usable depth (mm)"],
  rail_depth_min_mm: ["导轨最小深度 (mm)", "Minimum rail depth (mm)"],
  rail_depth_max_mm: ["导轨最大深度 (mm)", "Maximum rail depth (mm)"],
  static_load_kg: ["静态承重 (kg)", "Static load (kg)"],
  dynamic_load_kg: ["动态承重 (kg)", "Dynamic load (kg)"],
  airflow: ["气流方向", "Airflow"],
  input_voltage_min_v: ["最小输入电压 (V)", "Minimum input voltage (V)"],
  input_voltage_max_v: ["最大输入电压 (V)", "Maximum input voltage (V)"],
  phase_count: ["相数", "Phase count"],
  rated_power_va: ["额定视在功率 (VA)", "Rated apparent power (VA)"],
  output_power_w: ["输出功率 (W)", "Output power (W)"],
  outlet_count: ["输出插座数", "Outlet count"],
  outlet_type: ["插座类型", "Outlet type"],
  typical_power_w: ["典型功耗 (W)", "Typical power (W)"],
  maximum_power_w: ["最大功耗 (W)", "Maximum power (W)"],
  power_condition: ["功耗适用条件", "Power conditions"],
};
const groups: Record<string, string[]> = {
  switch: ["switch_asic", "switch_capacity_bps"],
  rack: [
    "rack_height_u",
    "mounting_width_inches",
    "usable_depth_mm",
    "rail_depth_min_mm",
    "rail_depth_max_mm",
    "static_load_kg",
    "dynamic_load_kg",
  ],
  pdu: [
    "phase_count",
    "rated_power_va",
    "output_power_w",
    "outlet_count",
    "outlet_type",
  ],
  ups: [
    "phase_count",
    "rated_power_va",
    "output_power_w",
    "outlet_count",
    "outlet_type",
  ],
};
const common = [
  "airflow",
  "input_voltage_min_v",
  "input_voltage_max_v",
  "typical_power_w",
  "maximum_power_w",
  "power_condition",
];
const textFields = ["switch_asic", "airflow", "power_condition", "outlet_type"];
export function InfrastructureProfile({
  value,
  onChange,
  lockedCategory,
}: {
  value?: Infrastructure;
  lockedCategory?: Infrastructure["category"];
  onChange?: (p: Infrastructure | undefined) => void;
}) {
  const { i18n, t } = useTranslation();
  const en = i18n.language.startsWith("en");
  const label = (k: string) => labels[k]?.[en ? 1 : 0] || k;
  if (!onChange)
    return value ? (
      <dl className="mb-6 grid gap-4 sm:grid-cols-3">
        {Object.entries(value)
          .filter(([k]) => k !== "schema_version")
          .map(([k, v]) => (
            <div key={k}>
              <dt className="text-xs text-muted-foreground">{label(k)}</dt>
              <dd className="mt-1 break-words text-sm">
                {k === "category"
                  ? t("cm." + String(v), {
                      defaultValue: String(v).toUpperCase(),
                    })
                  : k === "switch_capacity_bps"
                    ? Number(v).toLocaleString()
                    : String(v)}
              </dd>
            </div>
          ))}
      </dl>
    ) : null;
  return (
    <section className="space-y-4 border-t pt-5">
      <h3 className="font-semibold">
        {en ? "Typed infrastructure profile" : "类型化基础设施规格"}
      </h3>
      <Field label={label("category")}>
        <Select
          value={value?.category || "unknown"}
          disabled={!!lockedCategory}
          onValueChange={(v) =>
            onChange(
              v === "unknown"
                ? undefined
                : {
                    schema_version: "cmdb.infrastructure.v1",
                    category: v as Infrastructure["category"],
                  },
            )
          }
        >
          <SelectTrigger>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {[
              "unknown",
              "server",
              "gpu",
              "baseboard",
              "rack_scale_system",
              "switch",
              "rack",
              "pdu",
              "ups",
              "other",
            ].map((k) => (
              <SelectItem key={k} value={k}>
                {t("cm." + k, { defaultValue: k.toUpperCase() })}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      {value && (
        <div className="grid gap-3 sm:grid-cols-2">
          {[
            ...(groups[value.category] || []),
            ...(value.category === "rack" ? [] : common),
          ].map((k) => (
            <Field key={k} label={label(k)}>
              <Input
                type={textFields.includes(k) ? "text" : "number"}
                min="0"
                step="any"
                value={String(value[k as keyof Infrastructure] ?? "")}
                onChange={(e) => {
                  const next = { ...value };
                  if (e.target.value === "")
                    delete next[k as keyof Infrastructure];
                  else
                    Object.assign(next, {
                      [k]: textFields.includes(k)
                        ? e.target.value
                        : Number(e.target.value),
                    });
                  onChange(next);
                }}
              />
            </Field>
          ))}
        </div>
      )}
      <p className="text-xs text-muted-foreground">
        {en
          ? "Unknown stays blank. Model capabilities only; no observed state or project configuration."
          : "未知留空。这里只记录型号能力，不记录设备实测状态或项目配置。"}
      </p>
    </section>
  );
}
export function BreakoutEditor({
  value,
  onChange,
}: {
  value: Breakout[];
  onChange: (v: Breakout[]) => void;
}) {
  const { i18n } = useTranslation();
  const en = i18n.language.startsWith("en");
  const update = (i: number, v: Partial<Breakout>) =>
    onChange(value.map((r, j) => (i === j ? { ...r, ...v } : r)));
  return (
    <div className="space-y-3">
      <p className="text-xs text-muted-foreground">
        {en
          ? "Breakout capability alternatives (not active configuration)"
          : "Breakout 能力备选（非生效配置）"}
      </p>
      {value.map((v, i) => (
        <div
          key={i}
          className="grid gap-2 rounded-md border p-3 sm:grid-cols-2"
        >
          <Field label={en ? "Mode name" : "模式名称"}>
            <Input
              value={v.mode_name}
              onChange={(e) => update(i, { mode_name: e.target.value })}
            />
          </Field>
          <Field label={en ? "Child count" : "子端口数"}>
            <Input
              type="number"
              min={2}
              max={16}
              value={v.child_count}
              onChange={(e) =>
                update(i, { child_count: Number(e.target.value) })
              }
            />
          </Field>
          <Field label={en ? "Child speed (Gbps)" : "子端口速率 (Gbps)"}>
            <Input
              type="number"
              min={0.001}
              step="any"
              value={v.child_speed_bps / 1e9}
              onChange={(e) =>
                update(i, { child_speed_bps: Number(e.target.value) * 1e9 })
              }
            />
          </Field>
          <Field
            label={en ? "Applicable software / evidence" : "适用软件 / 证据"}
          >
            <Input
              value={v.source_software}
              onChange={(e) => update(i, { source_software: e.target.value })}
            />
          </Field>
          <Field
            label={
              en
                ? "Required disabled peer paths (comma separated)"
                : "要求禁用的相邻模板路径（逗号分隔）"
            }
          >
            <Input
              value={v.requires_disabled_template_paths.join(",")}
              onChange={(e) =>
                update(i, {
                  requires_disabled_template_paths: e.target.value
                    .split(",")
                    .map((s) => s.trim())
                    .filter(Boolean),
                })
              }
            />
          </Field>
          <Button
            type="button"
            variant="ghost"
            onClick={() => onChange(value.filter((_, j) => j !== i))}
          >
            {en ? "Remove mode" : "删除模式"}
          </Button>
        </div>
      ))}
      <Button
        type="button"
        variant="outline"
        onClick={() =>
          onChange([
            ...value,
            {
              mode_name: "",
              child_count: 2,
              child_speed_bps: 400000000000,
              source_software: "",
              requires_disabled_template_paths: [],
            },
          ])
        }
      >
        {en ? "Add breakout mode" : "添加 Breakout 模式"}
      </Button>
    </div>
  );
}
export function BreakoutDetails({
  ports,
}: {
  ports: components["schemas"]["CmdbPortTemplate"][];
}) {
  const rows = ports.flatMap((p) =>
    (p.breakout_modes || []).map((m) => ({
      ...m,
      port: p.name,
      connector: p.connector,
    })),
  );
  const { i18n } = useTranslation();
  const en = i18n.language.startsWith("en");
  return rows.length ? (
    <CatalogRows
      items={rows}
      columns={[
        { accessorKey: "port", header: en ? "Physical cage" : "物理端口" },
        { accessorKey: "mode_name", header: "Breakout" },
        { accessorKey: "child_count", header: en ? "Children" : "子端口数" },
        {
          accessorKey: "child_speed_bps",
          header: "Gbps",
          cell: ({ row }) => row.original.child_speed_bps / 1e9,
        },
        {
          accessorKey: "source_software",
          header: en ? "Software / evidence" : "软件 / 证据",
        },
        {
          id: "peers",
          header: en ? "Disabled peers" : "要求禁用端口",
          cell: ({ row }) =>
            row.original.requires_disabled_template_paths.join(", ") || "—",
        },
      ]}
    />
  ) : null;
}
