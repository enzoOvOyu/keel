import { useTranslation } from "react-i18next";
import { Zap, Box, PlugZap } from "lucide-react";
import { Badge } from "@keel/ui/components/badge";
import type { Rack } from "./model";
import { Heading } from "./shared";
export function RackConfiguration({ rack }: { rack: Rack }) {
  const { t } = useTranslation(),
    spec = rack.specification,
    geo = spec.infrastructure;
  const value = (n: number | undefined | null, unit: string) =>
    n == null ? t("topo.unknown") : `${n} ${unit}`;
  return (
    <div className="topo-surface overflow-hidden">
      <Heading
        title={t("topo.rackConfiguration")}
        detail={t("topo.configNotTelemetry")}
      />
      <div className="grid divide-y lg:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)] lg:divide-x lg:divide-y-0">
        <section className="p-5">
          <div className="mb-4 flex items-center gap-2">
            <Box className="size-4 text-primary" />
            <h3 className="text-sm font-semibold">{rack.model_name}</h3>
            <Badge variant="outline">{rack.live ? "CMDB" : "MOCK"}</Badge>
          </div>
          <dl className="grid grid-cols-2 gap-x-5 gap-y-4 text-sm">
            {[
              [t("topo.rackHeight"), value(geo?.rack_height_u, "U")],
              [t("topo.mountWidth"), value(geo?.mounting_width_inches, "in")],
              [t("topo.usableDepth"), value(geo?.usable_depth_mm, "mm")],
              [t("topo.staticLoad"), value(geo?.static_load_kg, "kg")],
              [t("topo.modelPower"), value(spec.power_w, "W")],
              [t("topo.rackPowerBudget"), t("topo.unknown")],
            ].map(([label, v]) => (
              <div key={label}>
                <dt className="mb-1 text-xs text-muted-foreground">{label}</dt>
                <dd className="font-mono text-xs">{v}</dd>
              </div>
            ))}
          </dl>
          <p className="mt-5 break-all text-xs text-muted-foreground">
            {t("topo.modelRevision")} ·{" "}
            <span className="font-mono">{rack.model_revision_id}</span>
          </p>
        </section>
        <section className="p-5">
          <div className="mb-4 flex items-center gap-2">
            <Zap className="size-4 text-primary" />
            <h3 className="text-sm font-semibold">{t("topo.expectedPower")}</h3>
            <Badge variant="outline">
              expected · {rack.live ? "CMDB" : "MOCK"}
            </Badge>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            {rack.expected_power_models.map((m) => (
              <div key={m.name} className="rounded-lg border bg-muted/25 p-4">
                <div className="mb-3 flex items-center gap-2 text-sm font-medium">
                  <PlugZap className="size-4 text-muted-foreground" />
                  {m.name}
                </div>
                <dl className="space-y-2 text-xs">
                  {[
                    [
                      t("topo.phaseCount"),
                      value(m.profile.phase_count, t("topo.phaseUnit")),
                    ],
                    [
                      t("topo.inputVoltage"),
                      m.profile.input_voltage_min_v != null &&
                      m.profile.input_voltage_max_v != null
                        ? `${m.profile.input_voltage_min_v}–${m.profile.input_voltage_max_v} V`
                        : t("topo.unknown"),
                    ],
                    [t("topo.outlets"), value(m.profile.outlet_count, "")],
                    [
                      t("topo.outletType"),
                      m.profile.outlet_type ?? t("topo.unknown"),
                    ],
                    [t("topo.ratedVA"), value(m.profile.rated_power_va, "VA")],
                    [
                      t("topo.outputPower"),
                      value(m.profile.output_power_w, "W"),
                    ],
                  ].map(([label, v]) => (
                    <div
                      key={label}
                      className="flex flex-wrap justify-between gap-2"
                    >
                      <dt className="text-muted-foreground">{label}</dt>
                      <dd className="font-mono">{v}</dd>
                    </div>
                  ))}
                </dl>
                <p className="mt-3 break-all font-mono text-xs text-muted-foreground">
                  {m.model_revision_id}
                </p>
              </div>
            ))}
          </div>
          <p className="mt-4 text-xs text-muted-foreground">
            {t("topo.powerEvidenceGap")}
          </p>
        </section>
      </div>
    </div>
  );
}
