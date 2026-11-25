import { useState } from "react";
import {
  ArrowUpRight,
  CalendarClock,
  CircuitBoard,
  Download,
  Gauge,
} from "lucide-react";
import { useMutation } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { cn } from "@keel/ui/lib/utils";
import { Link } from "@/routing";
import { DateValue } from "../admin/common";
import {
  Identifier,
  QueryMessage,
  Surface,
  useValidationScope,
} from "./shared";
import {
  shortBytes,
  SpecialistChart,
  type SpecialistTrace,
} from "./SpecialistCharts";
import { useSpecialistCopy } from "./SpecialistCopy";

type Schema = components["schemas"];
export type ProfessionalTest = Schema["LifecycleProfessionalTest"];
type Result = NonNullable<ProfessionalTest["result"]>;
type Measurement = Result["measurements"][number];
type Criterion = ProfessionalTest["profile"]["criteria"][number];
type Evaluation = NonNullable<ProfessionalTest["evaluations"]>[number];
type Copy = ReturnType<typeof useSpecialistCopy>;

const operatorSymbol: Record<string, string> = { gte: "≥", lte: "≤", eq: "=" };

const labels = {
  busbw: "averageBus",
  busbandwidth: "averageBus",
  busbandwidthgbps: "averageBus",
  busbwgbps: "averageBus",
  algbw: "algorithmBandwidth",
  algbandwidth: "algorithmBandwidth",
  algbandwidthgbps: "algorithmBandwidth",
  algbwgbps: "algorithmBandwidth",
  algorithmbandwidth: "algorithmBandwidth",
  latency: "latency",
  latencyus: "latency",
  timeus: "latency",
  durationus: "latency",
  wrong: "errors",
  wrongcount: "errors",
  errors: "errors",
  incorrectelements: "errors",
  wrongelements: "errors",
  correctnesserrors: "errors",
  computeperformance: "computePerformance",
  gputemperature: "gpuTemperature",
  gpupower: "gpuPower",
  gpusmclock: "gpuClock",
  gpuutilization: "gpuUtilization",
  gpuuncorrectedeccerrors: "eccErrors",
  readbandwidth: "readBandwidth",
  readiops: "readIOPS",
  ioerrors: "ioErrors",
} as const;

function metricLabel(metric: string, t: Copy) {
  const key =
    labels[metric.toLowerCase().replace(/[^a-z]/g, "") as keyof typeof labels];
  return key ? t(key) : metric;
}

function bufferLabel(mode: string | undefined, t: Copy) {
  if (!mode) return t("modeUnknown");
  const compact = mode.toLowerCase().replace(/[^a-z]/g, "");
  return compact === "inplace"
    ? t("inPlace")
    : compact === "outofplace"
      ? t("outOfPlace")
      : mode;
}

function compactNumber(value: number) {
  return new Intl.NumberFormat(undefined, { maximumFractionDigits: 3 }).format(
    value,
  );
}

export function writeDuration(seconds: number) {
  const duration = Math.max(0, Math.floor(seconds));
  if (duration < 60) return `${duration} s`;
  const clock = [
    Math.floor(duration / 3600),
    Math.floor((duration % 3600) / 60),
    duration % 60,
  ];
  return clock.map((item) => String(item).padStart(2, "0")).join(":");
}

function metricKey(item: Pick<Measurement, "metric" | "unit">) {
  return item.metric + "\0" + item.unit;
}

function dimensionLabel(
  item: Pick<Measurement, "collective" | "size_bytes" | "mode">,
  t: Copy,
) {
  return [
    item.collective,
    item.size_bytes !== undefined ? shortBytes(item.size_bytes) : undefined,
    item.mode ? bufferLabel(item.mode, t) : undefined,
  ]
    .filter(Boolean)
    .join(" · ");
}

export function ProfessionalState({ value }: { value?: string }) {
  const t = useSpecialistCopy();
  const states = {
    queued: ["queued", "bg-muted text-muted-foreground"],
    timed_out: ["timedOut", "bg-destructive/10 text-destructive"],
    incomplete: ["incomplete", "bg-warning/10 text-warning"],
    completed: ["executionComplete", "bg-success/10 text-success"],
    running: ["running", "bg-primary/10 text-primary"],
    failed: ["failed", "bg-destructive/10 text-destructive"],
    cancelled: ["cancelled", "bg-muted text-muted-foreground"],
    canceled: ["cancelled", "bg-muted text-muted-foreground"],
    passed: ["passed", "bg-success/10 text-success"],
    difference: ["difference", "bg-destructive/10 text-destructive"],
    insufficient_evidence: ["insufficient", "bg-warning/10 text-warning"],
    success: ["executionComplete", "bg-success/10 text-success"],
    warning: ["executionWarning", "bg-warning/10 text-warning"],
  } as const;
  const state = states[value as keyof typeof states];
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium",
        state?.[1] ?? "bg-muted text-muted-foreground",
      )}
    >
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      {state ? t(state[0]) : value || t("unknown")}
    </span>
  );
}

function CriteriaTable({
  evaluations,
  criteria = [],
  names,
}: {
  evaluations?: Evaluation[];
  criteria?: Criterion[];
  names: Map<string, string>;
}) {
  const t = useSpecialistCopy();
  const rows: Array<{
    criterion: Criterion;
    measurement?: Measurement;
    status?: string;
  }> = evaluations?.length
    ? evaluations
    : criteria.map((criterion) => ({ criterion }));
  if (!rows.length)
    return (
      <p className="px-4 py-4 text-sm text-muted-foreground">
        {t("noCriteria")}
      </p>
    );
  return (
    <Table aria-label={t("evaluation")} className="text-[13px]">
      <TableHeader>
        <TableRow className="bg-muted/40">
          <TableHead>{t("criterion")}</TableHead>
          <TableHead className="text-right">{t("measurement")}</TableHead>
          <TableHead className="text-right">{t("result")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map(({ criterion, measurement, status }, index) => {
          const detail = dimensionLabel(criterion, t);
          const member =
            measurement?.asset_id && names.get(measurement.asset_id);
          return (
            <TableRow key={metricKey(criterion) + ":" + index}>
              <TableCell className="min-w-48 whitespace-normal py-2">
                <span className="font-medium">
                  {metricLabel(criterion.metric, t)}
                </span>
                <span className="ml-2 whitespace-nowrap font-mono tabular-nums text-muted-foreground">
                  {operatorSymbol[criterion.operator] ?? criterion.operator}{" "}
                  {compactNumber(criterion.threshold)} {criterion.unit}
                </span>
                {(detail || member) && (
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {[detail, member].filter(Boolean).join(" · ")}
                  </p>
                )}
              </TableCell>
              <TableCell className="text-right font-mono tabular-nums">
                {measurement
                  ? `${compactNumber(measurement.value)} ${measurement.unit}`
                  : "—"}
              </TableCell>
              <TableCell className="text-right">
                {status ? <ProfessionalState value={status} /> : "—"}
              </TableCell>
            </TableRow>
          );
        })}
      </TableBody>
    </Table>
  );
}

function CommunicationSweep({
  result,
  criteria,
}: {
  result: Result;
  criteria: Criterion[];
}) {
  const t = useSpecialistCopy();
  const sized = result.measurements.filter(
    (m) => m.size_bytes !== undefined && m.size_bytes > 0,
  );
  const collectives = [...new Set(sized.map((m) => m.collective ?? ""))];
  const [collectiveChoice, setCollective] = useState<string>();
  const collective =
    collectiveChoice !== undefined && collectives.includes(collectiveChoice)
      ? collectiveChoice
      : (collectives.find(Boolean) ?? collectives[0]);
  const group = sized.filter((m) => (m.collective ?? "") === collective);
  const metrics = [...new Map(group.map((m) => [metricKey(m), m])).values()];
  const [metricChoice, setMetric] = useState<string>();
  const metric =
    metrics.find((m) => metricKey(m) === metricChoice) ??
    metrics.find((m) => metricLabel(m.metric, t) === t("averageBus")) ??
    metrics[0];
  const series: SpecialistTrace[] = (() => {
    if (!metric) return [];
    const buckets = new Map<string, Array<[number, number]>>();
    for (const m of sized) {
      if (
        (m.collective ?? "") !== collective ||
        metricKey(m) !== metricKey(metric)
      )
        continue;
      const name = bufferLabel(m.mode, t);
      const trace = buckets.get(name) ?? [];
      trace.push([m.size_bytes!, m.value]);
      buckets.set(name, trace);
    }
    return [...buckets].map(([name, points]) => ({
      name,
      points: points.sort(([x], [y]) => x - y),
    }));
  })();
  const visible = group.sort(
    (a, b) =>
      a.size_bytes! - b.size_bytes! ||
      (a.mode ?? "").localeCompare(b.mode ?? "") ||
      a.metric.localeCompare(b.metric),
  );
  const limitSeries: SpecialistTrace[] = (() => {
    if (!metric || !series.length) return [];
    // 曲线标出已批准、适用于当前集合操作和缓冲区模式的采样点。
    const limits = new Map<string, [number, number][]>();
    const xValues = [
      ...new Set(series.flatMap((trace) => trace.points.map(([x]) => x))),
    ];
    for (const criterion of criteria) {
      if (
        metricKey(criterion) !== metricKey(metric) ||
        (criterion.collective && criterion.collective !== collective)
      )
        continue;
      const axis =
        criterion.size_bytes === undefined ? xValues : [criterion.size_bytes];
      const name = [
        t("criterion"),
        criterion.mode ? bufferLabel(criterion.mode, t) : undefined,
        operatorSymbol[criterion.operator],
      ]
        .filter(Boolean)
        .join(" · ");
      const points = limits.get(name) ?? [];
      points.push(
        ...axis
          .filter((x) => x > 0)
          .map((x): [number, number] => [x, criterion.threshold]),
      );
      limits.set(name, points);
    }
    return [...limits].map(([name, points]) => ({
      name,
      points: points.sort(([x], [y]) => x - y),
      reference: true,
    }));
  })();
  if (!sized.length)
    return (
      <p className="px-4 py-5 text-sm text-muted-foreground">
        {t("noSizedSamples")}
      </p>
    );
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3.5">
        <h3 className="font-semibold">{t("bySize")}</h3>
        <div className="flex flex-wrap gap-2">
          {collectives.length > 1 && (
            <Select
              value={collective || "_"}
              onValueChange={(value) =>
                setCollective(value === "_" ? "" : value)
              }
            >
              <SelectTrigger aria-label={t("collective")} size="sm">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {collectives.map((name) => (
                  <SelectItem key={name} value={name || "_"}>
                    {name || t("unknown")}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          {metric && (
            <Select value={metricKey(metric)} onValueChange={setMetric}>
              <SelectTrigger aria-label={t("measurement")} size="sm">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {metrics.map((m) => (
                  <SelectItem key={metricKey(m)} value={metricKey(m)}>
                    {metricLabel(m.metric, t)} · {m.unit}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
        </div>
      </div>
      {metric && (
        <SpecialistChart
          name={metricLabel(metric.metric, t)}
          unit={metric.unit}
          domain="bytes"
          traces={[...series, ...limitSeries]}
        />
      )}
      <div className="max-h-64 overflow-auto border-t">
        <Table aria-label={t("bySize")} className="text-[13px]">
          <TableHeader className="sticky top-0 z-10 bg-muted">
            <TableRow>
              <TableHead>{t("messageSize")}</TableHead>
              <TableHead>{t("mode")}</TableHead>
              <TableHead>{t("measurement")}</TableHead>
              <TableHead className="text-right">
                {t("availableResults")}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {visible.map((m, i) => (
              <TableRow key={i}>
                <TableCell
                  className="font-mono"
                  title={String(m.size_bytes) + " B"}
                >
                  {shortBytes(m.size_bytes!)}
                </TableCell>
                <TableCell>{bufferLabel(m.mode, t)}</TableCell>
                <TableCell>{metricLabel(m.metric, t)}</TableCell>
                <TableCell className="text-right font-mono tabular-nums">
                  {compactNumber(m.value)} {m.unit}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </>
  );
}

function PairMatrix({ result }: { result: Result }) {
  const t = useSpecialistCopy();
  const items = result.measurements.filter(
    (m) => m.gpu_uuid && m.peer_gpu_uuid,
  );
  const modes = [
    ...new Map(
      items.map((m) => [
        JSON.stringify([m.metric, m.unit, m.collective, m.size_bytes, m.mode]),
        m,
      ]),
    ),
  ];
  const [selectedMode, setMode] = useState<string>();
  const active = modes.find(([key]) => key === selectedMode) ?? modes[0];
  if (!active)
    return (
      <p className="px-4 py-5 text-sm text-muted-foreground">
        {t("pairEmpty")}
      </p>
    );
  return (
    <>
      <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3.5">
        <h3 className="font-semibold">{t("pairMatrix")}</h3>
        <Select value={active[0]} onValueChange={setMode}>
          <SelectTrigger aria-label={t("measurement")} size="sm">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {modes.map(([key, item]) => (
              <SelectItem key={key} value={key}>
                {[
                  metricLabel(item.metric, t),
                  dimensionLabel(item, t),
                  item.unit,
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <PairGrid
        key={active[0]}
        items={items.filter(
          (m) =>
            JSON.stringify([
              m.metric,
              m.unit,
              m.collective,
              m.size_bytes,
              m.mode,
            ]) === active[0],
        )}
        ranks={result.ranks}
      />
    </>
  );
}

function PairGrid({
  items,
  ranks,
}: {
  items: Measurement[];
  ranks: Result["ranks"];
}) {
  const t = useSpecialistCopy();
  const [page, setPage] = useState({ source: 0, peer: 0 });
  const [focus, setFocus] = useState<Measurement[]>();
  const batch = 8;
  const rankMap = new Map(ranks?.map((entry) => [entry.gpu_uuid, entry.rank]));
  const sort = (ids: string[]) =>
    [...new Set(ids)].sort(
      (a, b) =>
        (rankMap.get(a) ?? Infinity) - (rankMap.get(b) ?? Infinity) ||
        a.localeCompare(b),
    );
  const rows = sort(
    items.flatMap((item) => (item.gpu_uuid ? [item.gpu_uuid] : [])),
  );
  const columns = sort(
    items.flatMap((item) => (item.peer_gpu_uuid ? [item.peer_gpu_uuid] : [])),
  );
  const pairs = new Map<string, Measurement[]>();
  for (const item of items) {
    const key = item.gpu_uuid + "\0" + item.peer_gpu_uuid;
    const previous = pairs.get(key);
    if (previous) previous.push(item);
    else pairs.set(key, [item]);
  }
  const [least, most] = items.reduce(
    ([low, high], item) => [
      Math.min(low, item.value),
      Math.max(high, item.value),
    ],
    [Infinity, -Infinity],
  );
  const sourceStart = page.source * batch;
  const peerStart = page.peer * batch;
  const label = (id: string) =>
    rankMap.has(id) ? "R" + rankMap.get(id) : id.slice(-8);
  return (
    <>
      <div className="overflow-x-auto">
        <Table aria-label={t("pairMatrix")} className="text-[13px]">
          <TableHeader>
            <TableRow className="bg-muted/50">
              <TableHead className="sticky left-0 z-10 border-r bg-muted">
                {t("source")} ↘ {t("peer")}
              </TableHead>
              {columns.slice(peerStart, peerStart + batch).map((id) => (
                <TableHead
                  className="text-center font-mono"
                  key={id}
                  title={id}
                >
                  {label(id)}
                </TableHead>
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.slice(sourceStart, sourceStart + batch).map((source) => (
              <TableRow key={source}>
                <TableCell
                  className="sticky left-0 z-10 border-r bg-card font-mono"
                  title={source}
                >
                  {label(source)}
                </TableCell>
                {columns.slice(peerStart, peerStart + batch).map((peer) => {
                  const data = pairs.get(source + "\0" + peer);
                  const text =
                    data?.length === 1
                      ? `${compactNumber(data[0]!.value)} ${data[0]!.unit}`
                      : data?.length
                        ? t("sampleCount", { count: data.length })
                        : "—";
                  // 色阶只表达当前同单位实测值的相对大小；验收判定在依据表中给出。
                  const shade =
                    data?.length === 1
                      ? most > least
                        ? 6 + 28 * ((data[0]!.value - least) / (most - least))
                        : 10
                      : 0;
                  return (
                    <TableCell
                      className="p-1 text-center"
                      key={peer}
                      style={
                        shade > 0
                          ? {
                              backgroundColor: `color-mix(in oklab, var(--primary) ${shade}%, transparent)`,
                            }
                          : undefined
                      }
                    >
                      {data ? (
                        <Button
                          type="button"
                          variant={
                            focus?.[0]?.gpu_uuid === source &&
                            focus[0].peer_gpu_uuid === peer
                              ? "secondary"
                              : "ghost"
                          }
                          size="sm"
                          className="h-8 min-w-19 font-mono text-xs tabular-nums"
                          aria-label={`${source} → ${peer} · ${text}`}
                          onClick={() => setFocus(data)}
                        >
                          {text}
                        </Button>
                      ) : (
                        <span
                          className="text-muted-foreground"
                          aria-label={t("unknown")}
                        >
                          —
                        </span>
                      )}
                    </TableCell>
                  );
                })}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <p className="border-t px-4 py-2 text-xs tabular-nums text-muted-foreground">
        {t("pairLegend", {
          from: compactNumber(least),
          to: compactNumber(most),
          unit: items[0]?.unit ?? "",
        })}
      </p>
      {(rows.length > batch || columns.length > batch) && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t px-4 py-2">
          <p className="text-xs tabular-nums text-muted-foreground">
            {t("pairRange", {
              firstRow: sourceStart + 1,
              lastRow: Math.min(rows.length, sourceStart + batch),
              rows: rows.length,
              firstCol: peerStart + 1,
              lastCol: Math.min(columns.length, peerStart + batch),
              cols: columns.length,
            })}
          </p>
          <div className="flex flex-wrap gap-3">
            {(
              [
                ["source", rows.length, t("source")],
                ["peer", columns.length, t("peer")],
              ] as const
            )
              .filter(([, total]) => total > batch)
              .map(([side, total, sideLabel]) => (
                <div className="flex items-center gap-1" key={side}>
                  <span className="text-xs text-muted-foreground">
                    {sideLabel}
                  </span>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={page[side] === 0}
                    onClick={() => setPage({ ...page, [side]: page[side] - 1 })}
                  >
                    {t("previous")}
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={(page[side] + 1) * batch >= total}
                    onClick={() => setPage({ ...page, [side]: page[side] + 1 })}
                  >
                    {t("next")}
                  </Button>
                </div>
              ))}
          </div>
        </div>
      )}
      {focus?.[0] && (
        <div
          className="space-y-2 border-t bg-muted/25 px-4 py-3"
          aria-live="polite"
        >
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <strong>{t("pair")}</strong>
            <Identifier value={focus[0].gpu_uuid!} />
            <span aria-hidden>→</span>
            <Identifier value={focus[0].peer_gpu_uuid!} />
          </div>
          <p className="font-mono text-sm tabular-nums">
            {focus
              .map((m) => `${compactNumber(m.value)} ${m.unit}`)
              .join(" · ")}
          </p>
        </div>
      )}
    </>
  );
}

function RunTimeline({
  result,
  names,
}: {
  result: Result;
  names: Map<string, string>;
}) {
  const t = useSpecialistCopy();
  const [metricId, setMetricId] = useState<string>();
  const [assetChoice, setAssetChoice] = useState<string>();
  const [event, setEvent] = useState<number>();
  const stamped = result.measurements.flatMap((m) => {
    if (!m.timestamp) return [];
    const time = Date.parse(m.timestamp);
    return Number.isFinite(time) ? [{ measurement: m, time }] : [];
  });
  const metrics = [
    ...new Map(
      stamped.map(({ measurement }) => [metricKey(measurement), measurement]),
    ).values(),
  ];
  const metric = metrics.find((m) => metricKey(m) === metricId) ?? metrics[0];
  const series = metric
    ? stamped.filter(
        ({ measurement }) => metricKey(measurement) === metricKey(metric),
      )
    : [];
  const sources = [
    ...new Set(series.map(({ measurement }) => measurement.asset_id ?? "_")),
  ];
  const source = sources.includes(assetChoice ?? "") ? assetChoice : sources[0];
  const sourceLabel = (id: string | undefined) =>
    id && id !== "_" ? (names.get(id) ?? id.slice(0, 8)) : t("context");
  const points = series
    .filter(({ measurement }) => (measurement.asset_id ?? "_") === source)
    .sort((a, b) => a.time - b.time)
    .map(({ measurement, time }): [number, number] => [
      time,
      measurement.value,
    ]);
  const events = [...(result.events ?? [])].sort((a, b) =>
    a.timestamp.localeCompare(b.timestamp),
  );
  return (
    <div className="grid min-w-0 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,.45fr)]">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3.5">
          <h3 className="font-semibold">{t("timeline")}</h3>
          {metric && (
            <div className="flex flex-wrap gap-2">
              <Select
                value={metricKey(metric)}
                onValueChange={(item) => {
                  setMetricId(item);
                  setAssetChoice(undefined);
                }}
              >
                <SelectTrigger aria-label={t("measurement")} size="sm">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {metrics.map((m) => (
                    <SelectItem key={metricKey(m)} value={metricKey(m)}>
                      {metricLabel(m.metric, t)} · {m.unit}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {sources.length > 1 && (
                <Select value={source} onValueChange={setAssetChoice}>
                  <SelectTrigger aria-label={t("target")} size="sm">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {sources.map((id) => (
                      <SelectItem value={id} key={id}>
                        {sourceLabel(id)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </div>
          )}
        </div>
        {metric && points.length ? (
          <>
            <SpecialistChart
              name={t("timeline")}
              unit={metric.unit}
              domain="time"
              traces={[{ name: sourceLabel(source), points }]}
              cursor={event}
            />
            <details className="border-t">
              <summary className="cursor-pointer px-4 py-2 text-xs font-medium focus-visible:outline-2 focus-visible:outline-ring">
                {t("sampleCount", { count: points.length })} ·{" "}
                {t("showSamples")}
              </summary>
              <div className="max-h-56 overflow-auto border-t">
                <Table aria-label={t("showSamples")} className="text-[13px]">
                  <TableHeader className="sticky top-0 bg-muted">
                    <TableRow>
                      <TableHead>{t("recordedAt")}</TableHead>
                      <TableHead className="text-right">
                        {t("measurement")} · {metric.unit}
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {points.map(([time, value], index) => (
                      <TableRow key={time + ":" + index}>
                        <TableCell>
                          <DateValue value={new Date(time).toISOString()} />
                        </TableCell>
                        <TableCell className="text-right font-mono tabular-nums">
                          {compactNumber(value)}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            </details>
          </>
        ) : (
          <p className="px-4 py-5 text-sm text-muted-foreground">
            {t("noTimeline")}
          </p>
        )}
      </div>
      <div className="border-t xl:border-t-0 xl:border-l">
        <EventEvidence
          events={events}
          names={names}
          selectedTime={event}
          onSelect={setEvent}
        />
      </div>
    </div>
  );
}

function EventEvidence({
  events,
  names,
  selectedTime,
  onSelect,
}: {
  events?: Result["events"];
  names: Map<string, string>;
  selectedTime?: number;
  onSelect?: (time: number | undefined) => void;
}) {
  const t = useSpecialistCopy();
  return (
    <>
      <h3 className="border-b px-4 py-3.5 font-semibold">
        {t("eventEvidence")}
      </h3>
      {events?.length ? (
        <ol className="max-h-80 divide-y overflow-auto">
          {events.map((entry, index) => {
            const time = Date.parse(entry.timestamp);
            const name =
              entry.asset_id && (names.get(entry.asset_id) ?? entry.asset_id);
            const content = (
              <>
                <CalendarClock
                  className="mt-1 size-4 shrink-0 text-muted-foreground"
                  aria-hidden
                />
                <span className="min-w-0">
                  <span className="flex flex-wrap gap-2 text-xs text-muted-foreground">
                    <DateValue value={entry.timestamp} />
                    {name && <span>{name}</span>}
                  </span>
                  <span className="mt-0.5 block break-words text-[13px]">
                    <span className="font-medium">{entry.kind}</span> ·{" "}
                    {entry.message}
                  </span>
                </span>
              </>
            );
            return (
              <li key={entry.timestamp + ":" + index}>
                {onSelect && Number.isFinite(time) ? (
                  <button
                    type="button"
                    className={cn(
                      "flex w-full items-start gap-2 px-4 py-2.5 text-left hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                      time === selectedTime && "bg-primary/5",
                    )}
                    onClick={() => onSelect(time)}
                    aria-pressed={time === selectedTime}
                  >
                    {content}
                  </button>
                ) : (
                  <div className="flex items-start gap-2 px-4 py-2.5">
                    {content}
                  </div>
                )}
              </li>
            );
          })}
        </ol>
      ) : (
        <p className="px-4 py-5 text-sm text-muted-foreground">
          {t("noEvents")}
        </p>
      )}
    </>
  );
}

export function SpecialistResult({
  run,
  names,
  onSelectRun,
}: {
  run: ProfessionalTest;
  names: Map<string, string>;
  onSelectRun: (id: string) => void;
}) {
  const t = useSpecialistCopy();
  const scope = useValidationScope();
  const result = run.result;
  const executions = scope.permissions.includes("autojobs.execution.read");
  const canDownload = executions && scope.permissions.includes("flows.read");
  const downloadArtifact = useMutation({
    mutationFn: async (reference: string) => {
      const headers = new Headers({ "X-Project-ID": scope.project });
      if (scope.deployment) headers.set("X-Deployment-ID", scope.deployment);
      const execution = unwrap(
        await api.GET("/auto-jobs/executions/{execution_id}", {
          headers,
          params: { path: { execution_id: run.id } },
        }),
      );
      if (!execution.kestra_execution_id)
        throw new Error(t("artifactUnavailable"));
      const file = unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/file", {
          headers,
          params: {
            header: { "X-Project-ID": scope.project },
            path: { execution_id: execution.kestra_execution_id },
            query: { file_ref: reference },
          },
          parseAs: "blob",
        }),
      );
      const url = URL.createObjectURL(file);
      const link = document.createElement("a");
      link.href = url;
      link.download = run.profile.kind + "-" + run.id + ".log";
      link.click();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
    },
  });
  const installedDetail = run.actual_revision_id.slice(0, 8);
  const byTime = run.profile.workspace === "stability";
  const requiredSeconds = run.profile.configuration.duration_seconds;
  const sampleCount = new Set(
    result?.measurements.flatMap((m) => (m.timestamp ? [m.timestamp] : [])),
  ).size;
  return (
    <div className="min-w-0 space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3 rounded-xl border bg-card px-4 py-4">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="break-words text-base font-semibold">
              {run.profile.label}
            </h2>
            <ProfessionalState value={run.state} />
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs tabular-nums text-muted-foreground">
            <DateValue value={run.created_at} />
            <span>{t("members", { count: run.target_ids.length })}</span>
            <code title={run.actual_revision_id}>{installedDetail}</code>
            {(run.execution_status || result?.execution_state) && (
              <span className="inline-flex items-center gap-1.5">
                {t("execution")}{" "}
                <ProfessionalState
                  value={result?.execution_state ?? run.execution_status}
                />
              </span>
            )}
          </div>
          {run.message && (
            <p className="mt-2 text-sm text-muted-foreground">{run.message}</p>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          {run.previous_id && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => onSelectRun(run.previous_id!)}
            >
              {t("comparison")}
            </Button>
          )}
          {executions && (
            <Button asChild size="sm" variant="outline">
              <Link to={`/flows/executions/${run.id}`}>
                {t("rawExecution")}
                <ArrowUpRight aria-hidden />
              </Link>
            </Button>
          )}
        </div>
      </div>
      {result ? (
        <>
          {byTime && (
            <div className="grid min-w-0 grid-cols-2 divide-x rounded-xl border bg-card">
              <div className="px-4 py-3">
                <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                  <CalendarClock className="size-4" aria-hidden />
                  {t("duration")}
                </div>
                <div className="mt-1 font-mono text-xl font-semibold tabular-nums">
                  {writeDuration(result.elapsed_seconds)}
                </div>
                {typeof requiredSeconds === "number" && requiredSeconds > 0 && (
                  <p className="mt-1 text-xs text-muted-foreground">
                    {t("plannedDuration")} · {writeDuration(requiredSeconds)}
                  </p>
                )}
              </div>
              <div className="px-4 py-3">
                <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
                  <Gauge className="size-4" aria-hidden />
                  {t("recordedSamples")}
                </div>
                <div className="mt-1 font-mono text-xl font-semibold tabular-nums">
                  {sampleCount || "—"}
                </div>
              </div>
            </div>
          )}
          {byTime || result.kind === "nccl" || result.kind === "nvbandwidth" ? (
            <Surface>
              {byTime ? (
                <RunTimeline result={result} names={names} />
              ) : result.kind === "nccl" ? (
                <CommunicationSweep
                  result={result}
                  criteria={run.profile.criteria}
                />
              ) : (
                <PairMatrix result={result} />
              )}
            </Surface>
          ) : null}
        </>
      ) : (
        <p className="rounded-xl border border-dashed bg-card px-4 py-5 text-sm text-muted-foreground">
          {t("noRunResult")}
        </p>
      )}
      {!byTime && !!result?.events?.length && (
        <Surface>
          <EventEvidence events={result.events} names={names} />
        </Surface>
      )}
      <Surface title={t("evaluation")}>
        <CriteriaTable
          evaluations={run.evaluations}
          criteria={run.profile.criteria}
          names={names}
        />
      </Surface>
      <details className="rounded-xl border bg-card open:divide-y">
        <summary className="cursor-pointer rounded-xl px-4 py-3 text-sm font-semibold hover:bg-muted/40 focus-visible:outline-2 focus-visible:outline-ring">
          <CircuitBoard
            className="mr-2 inline size-4 text-muted-foreground"
            aria-hidden
          />
          {t("details")}
        </summary>
        <div className="space-y-3 px-4 py-3 text-[13px]">
          <dl className="grid gap-2 sm:grid-cols-[max-content_minmax(0,1fr)]">
            <dt className="text-muted-foreground">{t("target")}</dt>
            <dd>
              <ul className="max-h-40 space-y-1.5 overflow-auto">
                {run.target_ids.map((id) => (
                  <li className="flex flex-wrap items-center gap-x-2" key={id}>
                    {names.has(id) && <span>{names.get(id)}</span>}
                    <Identifier value={id} />
                  </li>
                ))}
              </ul>
            </dd>
            {result?.tool && (
              <>
                <dt className="text-muted-foreground">{t("tool")}</dt>
                <dd>
                  {result.tool} {result.tool_version}
                </dd>
              </>
            )}
            {result?.observed_at && (
              <>
                <dt className="text-muted-foreground">{t("recordedAt")}</dt>
                <dd>
                  <DateValue value={result.observed_at} />
                </dd>
              </>
            )}
            {result?.artifact_sha256 && (
              <>
                <dt className="text-muted-foreground">SHA-256</dt>
                <dd>
                  <Identifier value={result.artifact_sha256} />
                </dd>
              </>
            )}
            {result?.artifact_ref && canDownload && (
              <>
                <dt className="text-muted-foreground">{t("rawResult")}</dt>
                <dd className="space-y-2">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={downloadArtifact.isPending}
                    onClick={() =>
                      downloadArtifact.mutate(result.artifact_ref!)
                    }
                  >
                    <Download aria-hidden />
                    {t("downloadArtifact")}
                  </Button>
                  {downloadArtifact.error && (
                    <QueryMessage error={downloadArtifact.error} />
                  )}
                </dd>
              </>
            )}
          </dl>
          {!!result?.ranks?.length && (
            <div className="max-h-52 overflow-auto border-t">
              <Table aria-label={t("ranks")} className="text-xs">
                <TableHeader className="sticky top-0 bg-muted">
                  <TableRow>
                    <TableHead>{t("rank")}</TableHead>
                    <TableHead>{t("target")}</TableHead>
                    <TableHead>{t("measuredGpu")}</TableHead>
                    <TableHead>PCI BDF</TableHead>
                    <TableHead>NIC</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {result.ranks.map((entry) => (
                    <TableRow key={entry.rank}>
                      <TableCell className="font-mono">{entry.rank}</TableCell>
                      <TableCell>
                        {names.get(entry.asset_id) ?? entry.asset_id}
                      </TableCell>
                      <TableCell className="font-mono">
                        {entry.gpu_uuid}
                      </TableCell>
                      <TableCell className="font-mono">
                        {entry.pci_bdf ?? "—"}
                      </TableCell>
                      <TableCell className="font-mono">
                        {entry.nic_id ?? "—"}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </div>
      </details>
    </div>
  );
}
