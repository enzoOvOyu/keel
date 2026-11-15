import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate } from "@/routing";
import * as echarts from "echarts/core";
import {
  PieChart,
  BarChart,
  type PieSeriesOption,
  type BarSeriesOption,
} from "echarts/charts";
import {
  TooltipComponent,
  GridComponent,
  AriaComponent,
  type TooltipComponentOption,
  type GridComponentOption,
} from "echarts/components";
import { SVGRenderer } from "echarts/renderers";
import { Box, ArrowUpRight } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { components } from "@keel/api-client/schema";
echarts.use([
  PieChart,
  BarChart,
  TooltipComponent,
  GridComponent,
  AriaComponent,
  SVGRenderer,
]);
type Option = echarts.ComposeOption<
  | PieSeriesOption
  | BarSeriesOption
  | TooltipComponentOption
  | GridComponentOption
>;
type Overview = components["schemas"]["CmdbProjectOverview"];
function Chart({
  option,
  label,
  onSelect,
}: {
  option: Option;
  label: string;
  onSelect: (id: string) => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const node = ref.current!;
    const chart = echarts.init(node, undefined, { renderer: "svg" });
    chart.setOption(option);
    chart.on("click", (params) => {
      const datum = params.data as { id?: string } | undefined;
      if (datum?.id) onSelect(datum.id);
    });
    const observer = new ResizeObserver(() => chart.resize());
    observer.observe(node);
    return () => {
      observer.disconnect();
      chart.dispose();
    };
  }, [option, onSelect]);
  return (
    <div role="img" aria-label={label} className="h-64 w-full min-w-0">
      <div ref={ref} className="h-full w-full" aria-hidden="true" />
    </div>
  );
}
export default function OverviewCharts({ data }: { data: Overview }) {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const navigate = useNavigate();
  const selectType = useCallback(
    (id: string) =>
      navigate(`/cmdb/assets?asset_type=${encodeURIComponent(id)}`),
    [navigate],
  );
  const selectModel = useCallback(
    (id: string) => navigate(`/cmdb/assets?model_id=${id}`),
    [navigate],
  );
  const [requested, setRequested] = useState<"equipment" | "all">("equipment");
  const mode = data.equipment_assets === 0 ? "all" : requested;
  const counts = useMemo(
    () =>
      data.type_counts.filter(
        (item) => mode === "all" || item.asset_type !== "cable",
      ),
    [data.type_counts, mode],
  );
  const total = counts.reduce((sum, item) => sum + item.count, 0);
  const palette = useMemo(() => {
    const css = getComputedStyle(document.documentElement);
    return Array.from({ length: 6 }, (_, i) =>
      css.getPropertyValue(`--chart-${i + 1}`).trim(),
    );
  }, []);
  const colors = useMemo(
    () =>
      new Map(
        [...data.type_counts]
          .sort((a, b) => a.asset_type.localeCompare(b.asset_type))
          .map((item, i) => [item.asset_type, palette[i % palette.length]]),
      ),
    [data.type_counts, palette],
  );
  const pie = useMemo<Option>(
    () => ({
      animationDuration: 450,
      tooltip: {
        trigger: "item",
        renderMode: "richText",
        formatter: "{b}: {c} ({d}%)",
      },
      aria: { enabled: true },
      series: [
        {
          type: "pie",
          radius: ["65%", "89%"],
          center: ["50%", "50%"],
          avoidLabelOverlap: true,
          label: { show: false },
          emphasis: { scaleSize: 5 },
          itemStyle: { borderColor: "#fff", borderWidth: 4, borderRadius: 5 },
          data: counts.map((item) => ({
            id: item.asset_type,
            name: t("cm." + item.asset_type, { defaultValue: item.asset_type }),
            value: item.count,
            itemStyle: { color: colors.get(item.asset_type) },
          })),
        },
      ],
    }),
    [counts, colors, t],
  );
  const bars = useMemo<Option>(
    () => ({
      animationDuration: 450,
      grid: { left: 0, right: 40, top: 8, bottom: 10, containLabel: true },
      tooltip: { trigger: "item", renderMode: "richText" },
      aria: { enabled: true },
      xAxis: { type: "value", show: false },
      yAxis: {
        type: "category",
        inverse: true,
        data: data.model_counts.map((m) => m.model_name),
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: {
          color: "#667085",
          width: 165,
          overflow: "truncate",
          fontSize: 12,
          margin: 14,
        },
      },
      series: [
        {
          type: "bar",
          barWidth: 17,
          showBackground: true,
          backgroundStyle: { color: "#f2f4f7", borderRadius: 4 },
          itemStyle: { color: palette[0], borderRadius: 4 },
          label: {
            show: true,
            position: "right",
            color: "#101828",
            fontSize: 13,
            fontWeight: 600,
          },
          data: data.model_counts.map((m) => ({
            id: m.model_id,
            value: m.count,
            name: m.model_name,
          })),
        },
      ],
    }),
    [data.model_counts, palette],
  );
  return (
    <div className="grid gap-5 xl:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)]">
      <section className="min-w-0 rounded-xl border bg-card p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="font-semibold">
              {w("资产构成", "Asset composition")}
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {mode === "equipment"
                ? w(
                    "设备与设施 · 不含线缆",
                    "Equipment & facilities · cables excluded",
                  )
                : w("全部已登记资产", "All recorded assets")}
            </p>
          </div>
          <div className="flex rounded-lg bg-muted p-1">
            {(["equipment", "all"] as const).map((value) => (
              <Button
                key={value}
                size="sm"
                variant={mode === value ? "outline" : "ghost"}
                className="h-7 text-xs"
                aria-pressed={mode === value}
                disabled={value === "equipment" && data.equipment_assets === 0}
                onClick={() => setRequested(value)}
              >
                {value === "equipment"
                  ? w("设备与设施", "Equipment")
                  : w("全部资产", "All assets")}
              </Button>
            ))}
          </div>
        </div>
        <div className="mt-3 grid items-center gap-4 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <div className="relative min-w-0">
            <Chart
              option={pie}
              label={w("资产类型数量占比", "Asset counts by type")}
              onSelect={selectType}
            />
            <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
              <span className="text-3xl font-semibold tracking-tight tabular-nums">
                {total.toLocaleString()}
              </span>
              <span className="mt-1 text-xs text-muted-foreground">
                {w("登记资产", "Recorded assets")}
              </span>
            </div>
          </div>
          <div className="max-h-64 space-y-1 overflow-y-auto">
            {counts.map((item) => (
              <Link
                key={item.asset_type}
                to={`/cmdb/assets?asset_type=${encodeURIComponent(item.asset_type)}`}
                className="flex items-center gap-2 rounded-lg px-2 py-2.5 text-sm transition-colors hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <span
                  className="size-2.5 shrink-0 rounded-full"
                  style={{ background: colors.get(item.asset_type) }}
                />
                <span className="min-w-0 flex-1 truncate">
                  {t("cm." + item.asset_type, {
                    defaultValue: item.asset_type,
                  })}
                </span>
                <span className="font-semibold tabular-nums">
                  {item.count.toLocaleString()}
                </span>
                <span className="w-12 text-right text-xs text-muted-foreground tabular-nums">
                  {total ? Math.round((item.count / total) * 100) : 0}%
                </span>
              </Link>
            ))}
          </div>
        </div>
      </section>
      <section className="min-w-0 rounded-xl border bg-card p-5 sm:p-6">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 className="font-semibold">
              {w("主力型号", "Model footprint")}
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {w(
                "设备与设施 · 按型号归并所有配置",
                "Equipment & facilities · configurations grouped by model",
              )}
            </p>
          </div>
          <Button asChild variant="ghost" size="sm">
            <Link to="/cmdb/models">
              {w("型号目录", "Catalog")}
              <ArrowUpRight className="size-3.5" />
            </Link>
          </Button>
        </div>
        {data.model_counts.length ? (
          <>
            <Chart
              option={bars}
              label={w("已绑定型号资产数量排名", "Assets by bound model")}
              onSelect={selectModel}
            />
            <ul className="sr-only focus-within:not-sr-only">
              {data.model_counts.map((model) => (
                <li key={model.model_id}>
                  <Link
                    className="block rounded px-2 py-1 text-sm focus-visible:ring-2 focus-visible:ring-ring"
                    to={`/cmdb/assets?model_id=${model.model_id}`}
                  >
                    {model.model_name}: {model.count}
                  </Link>
                </li>
              ))}
            </ul>
            <div className="mt-3 flex flex-wrap gap-x-5 gap-y-2 border-t pt-4 text-xs text-muted-foreground">
              <span>
                {w("已关联配置", "Model bound")}{" "}
                <strong className="ml-1 text-foreground tabular-nums">
                  {data.coverage.model_bound.toLocaleString()}
                </strong>
              </span>
              <span>
                {w("其他型号", "Other models")}{" "}
                <strong className="ml-1 text-foreground tabular-nums">
                  {data.model_other_count.toLocaleString()}
                </strong>
              </span>
              <span>
                {w("尚未关联", "Unbound")}{" "}
                <strong className="ml-1 text-foreground tabular-nums">
                  {(
                    data.equipment_assets - data.coverage.model_bound
                  ).toLocaleString()}
                </strong>
              </span>
            </div>
          </>
        ) : (
          <div className="flex min-h-64 flex-col items-center justify-center gap-3 text-center">
            <Box className="size-8 text-muted-foreground/60" />
            <p className="text-sm text-muted-foreground">
              {w(
                "当前没有已关联型号的设备与设施",
                "No model-bound equipment yet",
              )}
            </p>
            <Button asChild size="sm" variant="outline">
              <Link to="/cmdb/assets">{w("查看资产", "View assets")}</Link>
            </Button>
          </div>
        )}
      </section>
    </div>
  );
}
