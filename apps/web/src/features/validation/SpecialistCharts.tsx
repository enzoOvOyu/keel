import { useEffect, useRef } from "react";
import * as echarts from "echarts/core";
import { LineChart, type LineSeriesOption } from "echarts/charts";
import {
  AriaComponent,
  DataZoomComponent,
  GridComponent,
  LegendComponent,
  MarkLineComponent,
  TooltipComponent,
  type GridComponentOption,
  type LegendComponentOption,
  type TooltipComponentOption,
  type DataZoomComponentOption,
} from "echarts/components";
import { SVGRenderer } from "echarts/renderers";

echarts.use([
  LineChart,
  AriaComponent,
  DataZoomComponent,
  GridComponent,
  LegendComponent,
  MarkLineComponent,
  TooltipComponent,
  SVGRenderer,
]);

export type SpecialistTrace = {
  name: string;
  points: readonly (readonly [number, number])[];
  reference?: boolean;
};

export function shortBytes(size: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  const magnitude = Math.min(
    Math.max(0, Math.floor(Math.log2(Math.max(1, size)) / 10)),
    units.length - 1,
  );
  return `${Number((size / 1024 ** magnitude).toFixed(2))} ${units[magnitude]}`;
}

export function SpecialistChart({
  name,
  unit,
  domain,
  traces,
  cursor,
}: {
  name: string;
  unit: string;
  domain: "bytes" | "time";
  traces: SpecialistTrace[];
  cursor?: number;
}) {
  const node = useRef<HTMLDivElement>(null);
  const instance = useRef<echarts.EChartsType>(undefined);

  useEffect(() => {
    const element = node.current;
    if (!element) return;
    const chart = echarts.init(element, undefined, { renderer: "svg" });
    instance.current = chart;
    const observer = new ResizeObserver(() => chart.resize());
    observer.observe(element);
    return () => {
      observer.disconnect();
      chart.dispose();
      instance.current = undefined;
    };
  }, []);

  useEffect(() => {
    const chart = instance.current;
    const element = node.current;
    if (!chart || !element) return;
    const style = getComputedStyle(element);
    const token = (key: string) => style.getPropertyValue(key).trim();
    const secondary = token("--muted-foreground");
    const border = token("--border");
    const palette = Array.from({ length: 6 }, (_, i) =>
      token(`--chart-${i + 1}`),
    );
    const scrollable =
      domain === "time" && traces.some((trace) => trace.points.length > 48);

    const option: echarts.ComposeOption<
      | LineSeriesOption
      | GridComponentOption
      | TooltipComponentOption
      | LegendComponentOption
      | DataZoomComponentOption
    > = {
      animation: false,
      aria: { enabled: true },
      color: palette,
      grid: { left: 56, right: 22, top: 18, bottom: scrollable ? 74 : 54 },
      legend: {
        type: "scroll",
        bottom: 5,
        textStyle: { color: secondary },
      },
      tooltip: { trigger: "axis", renderMode: "richText" },
      dataZoom: scrollable
        ? [
            {
              type: "inside",
              xAxisIndex: 0,
              zoomOnMouseWheel: "ctrl",
              moveOnMouseWheel: false,
            },
            {
              type: "slider",
              xAxisIndex: 0,
              height: 18,
              bottom: 34,
              borderColor: border,
              showDetail: false,
            },
          ]
        : undefined,
      xAxis:
        domain === "bytes"
          ? {
              type: "log",
              logBase: 2,
              splitNumber: 6,
              axisLabel: {
                hideOverlap: true,
                color: secondary,
                formatter: shortBytes,
              },
              axisLine: { lineStyle: { color: border } },
              splitLine: { show: false },
            }
          : {
              type: "time",
              axisLabel: { hideOverlap: true, color: secondary },
              axisLine: { lineStyle: { color: border } },
              splitLine: { show: false },
            },
      yAxis: {
        type: "value",
        name: unit,
        nameLocation: "middle",
        nameGap: 43,
        nameTextStyle: { color: secondary },
        axisLabel: { color: secondary, hideOverlap: true },
        splitLine: { lineStyle: { color: border } },
        scale: true,
      },
      series: traces.map(({ name, points, reference }, i) => ({
        type: "line",
        name,
        data: points.map(([x, y]) => [x, y]),
        showSymbol: domain === "bytes",
        symbolSize: 6,
        lineStyle: {
          width: reference ? 1 : 2,
          type: reference ? "dashed" : "solid",
          color: reference ? token("--warning") : undefined,
        },
        itemStyle: reference ? { color: token("--warning") } : undefined,
        markLine:
          i === 0 && cursor !== undefined
            ? {
                symbol: "none",
                data: [{ xAxis: cursor }],
                label: { show: false },
                lineStyle: { color: token("--warning"), type: "dashed" },
              }
            : undefined,
      })),
    };
    chart.setOption(option, { notMerge: true });
  }, [unit, domain, traces, cursor]);

  return (
    <div aria-label={name} role="img" className="h-72 min-w-0 sm:h-80">
      <div ref={node} aria-hidden="true" className="h-full w-full" />
    </div>
  );
}
