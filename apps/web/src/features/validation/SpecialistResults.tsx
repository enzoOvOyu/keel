import { useState } from "react";
import {
  ArrowUpRight,
  CalendarClock,
  CircuitBoard,
  Download,
  Gauge,
} from "lucide-react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components, paths } from "@keel/api-client/schema";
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
  useLabel,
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
type Target = Schema["LifecycleProfessionalTarget"];
type Diagnostic = Schema["LifecycleProfessionalDiagnostic"];
type MeasurementQuery = NonNullable<
  paths["/validation/professional-tests/{test_id}/measurements"]["get"]["parameters"]["query"]
>;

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
  cpuoperationspersecond: "cpuOperations",
  cpuerrors: "cpuErrors",
  memorybandwidth: "memoryBandwidth",
  memoryerrors: "memoryErrors",
  cudaerrors: "cudaErrors",
  packagemismatches: "packageMismatches",
  diagnosticfailures: "diagnosticFailures",
  networkfailoverinterruptionms: "failoverInterruption",
  networkfailoverlostpackets: "failoverLostPackets",
  networkfailoverrecoveryfailures: "failoverRecoveryFailures",
} as const;

function metricLabel(metric: string, t: Copy) {
  const key =
    labels[metric.toLowerCase().replace(/[^a-z]/g, "") as keyof typeof labels];
  return key ? t(key) : metric;
}

function bufferLabel(mode: string | undefined, t: Copy) {
  if (!mode) return t("modeUnknown");
  if (mode === "bond") return t("failoverBond");
  if (mode === "redundant_path") return t("failoverRedundant");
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
    skipped: ["skipped", "bg-muted text-muted-foreground"],
    partial: ["partial", "bg-warning/10 text-warning"],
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

function useMeasurements(
  runId: string,
  query: MeasurementQuery,
  enabled: boolean,
) {
  const scope = useValidationScope();
  return useQuery({
    queryKey: [...scope.key, "qualification-measurements", runId, query],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/professional-tests/{test_id}/measurements", {
          signal,
          params: { path: { test_id: runId }, query },
        }),
      ),
  });
}

const firstPage = [undefined] as (string | undefined)[];

function useMeasurePages() {
  const [pages, setPages] = useState(firstPage);
  const [position, setPosition] = useState(0);
  return {
    cursor: pages[position],
    canGoBack: position > 0,
    back: () => setPosition(Math.max(0, position - 1)),
    next: (cursor: string) => {
      setPages([...pages.slice(0, position + 1), cursor]);
      setPosition(position + 1);
    },
    reset: () => {
      setPages(firstPage);
      setPosition(0);
    },
  };
}

function SamplePager({
  canGoBack,
  back,
  next,
  nextCursor,
  visible,
}: {
  canGoBack: boolean;
  back: () => void;
  next: (cursor: string) => void;
  nextCursor?: string;
  visible: number;
}) {
  const t = useSpecialistCopy();
  return (
    <div className="flex flex-wrap items-center justify-between gap-1 border-t px-4 py-1.5">
      <span className="text-xs tabular-nums text-muted-foreground">
        {t("samplesOnPage", { count: visible })}
      </span>
      {(canGoBack || nextCursor) && (
        <div className="flex gap-1">
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={!canGoBack}
            onClick={back}
          >
            {t("previous")}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            disabled={!nextCursor}
            onClick={() => nextCursor && next(nextCursor)}
          >
            {t("next")}
          </Button>
        </div>
      )}
    </div>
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
  runId,
  result,
  criteria,
}: {
  runId: string;
  result: Result;
  criteria: Criterion[];
}) {
  const t = useSpecialistCopy();
  const pages = useMeasurePages();
  const [metricChoice, setMetric] = useState<string>();
  const stored = typeof result.measurement_count === "number";
  const legacy = result.measurements.filter(
    (m) => m.size_bytes !== undefined && m.size_bytes > 0,
  );
  const metrics = result.measurement_metrics ?? [
    ...new Map(legacy.map((m) => [metricKey(m), m])).values(),
  ];
  const metric =
    metrics.find((m) => metricKey(m) === metricChoice) ??
    metrics.find((m) => m.metric === "bus_bandwidth") ??
    metrics[0];
  const measurements = useMeasurements(
    runId,
    {
      metric: metric?.metric,
      unit: metric?.unit,
      cursor: pages.cursor,
      limit: 180,
    },
    stored && !!metric,
  );
  const sized = stored
    ? (measurements.data?.items ?? []).filter((m) => !!m.size_bytes)
    : legacy;
  const collectives = [...new Set(sized.map((m) => m.collective ?? ""))];
  const [collectiveChoice, setCollective] = useState<string>();
  const collective =
    collectiveChoice !== undefined && collectives.includes(collectiveChoice)
      ? collectiveChoice
      : (collectives.find(Boolean) ?? collectives[0]);
  const group = sized.filter((m) => (m.collective ?? "") === collective);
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
  const visible = group
    .filter((item) => metric && metricKey(item) === metricKey(metric))
    .sort(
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
  if (!metrics.length)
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
            <Select
              value={metricKey(metric)}
              onValueChange={(value) => {
                pages.reset();
                setMetric(value);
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
          )}
        </div>
      </div>
      <QueryMessage
        pending={stored && !!metric && measurements.isPending}
        error={measurements.error}
        retry={() => void measurements.refetch()}
      />
      {metric && !!series.length && (
        <SpecialistChart
          name={metricLabel(metric.metric, t)}
          unit={metric.unit}
          domain="bytes"
          traces={[...series, ...limitSeries]}
        />
      )}
      {!!visible.length && (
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
      )}
      {stored && (
        <SamplePager
          {...pages}
          nextCursor={measurements.data?.next_cursor}
          visible={visible.length}
        />
      )}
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

const pairBatch = 8;

function StoredPairMatrix({
  runId,
  result,
  targets,
}: {
  runId: string;
  result: Result;
  targets: Target[];
}) {
  const t = useSpecialistCopy();
  const [metricChoice, setMetric] = useState<string>();
  const [rows, setRows] = useState({ group: "_", page: 0 });
  const [peers, setPeers] = useState({ group: "_", page: 0 });
  const groupTargets = new Map(targets.map((target) => [target.id, target]));
  const ranks = [...(result.ranks ?? [])].sort((a, b) => a.rank - b.rank);
  const groups = new Map<string, string>();
  for (const rank of ranks) {
    const target = groupTargets.get(rank.asset_id);
    if (target?.rack_id)
      groups.set("rack:" + target.rack_id, target.rack_label ?? target.rack_id);
    groups.set(
      "node:" + rank.asset_id,
      target?.label ?? rank.asset_id.slice(0, 8),
    );
  }
  const groupFilter = (group: string) =>
    ranks.filter(
      (rank) =>
        group === "_" ||
        group === "node:" + rank.asset_id ||
        group === "rack:" + groupTargets.get(rank.asset_id)?.rack_id,
    );
  const sourceGroup = groupFilter(rows.group);
  const peerGroup = groupFilter(peers.group);
  const sourceIDs = sourceGroup
    .slice(rows.page * pairBatch, (rows.page + 1) * pairBatch)
    .map((rank) => rank.gpu_uuid);
  const peerIDs = peerGroup
    .slice(peers.page * pairBatch, (peers.page + 1) * pairBatch)
    .map((rank) => rank.gpu_uuid);
  const metrics = (result.measurement_metrics ?? []).filter(
    (item) => item.metric === "bandwidth" || item.metric === "latency",
  );
  const metric =
    metrics.find((item) => metricKey(item) === metricChoice) ?? metrics[0];
  const query = useMeasurements(
    runId,
    {
      metric: metric?.metric,
      unit: metric?.unit,
      gpu_uuids: sourceIDs,
      peer_gpu_uuids: peerIDs,
      limit: 256,
    },
    !!metric && !!sourceIDs.length && !!peerIDs.length,
  );
  const axis = (
    label: "source" | "peer",
    state: typeof rows,
    count: number,
    choose: (next: typeof rows) => void,
  ) => (
    <div className="min-w-0 space-y-1">
      <p className="px-0.5 text-xs font-medium text-muted-foreground">
        {t(label)}
      </p>
      <div className="flex min-w-0 flex-wrap items-center gap-1">
        <Select
          value={state.group}
          onValueChange={(group) => choose({ group, page: 0 })}
        >
          <SelectTrigger size="sm" aria-label={t(label)} className="max-w-52">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="_">{t("allGpus")}</SelectItem>
            {Array.from(groups.entries()).map(([id, name]) => (
              <SelectItem key={id} value={id}>
                {t(id.startsWith("rack:") ? "scopeRack" : "scopeDevice")} ·{" "}
                {name}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {count > pairBatch && (
          <>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              disabled={!state.page}
              onClick={() => choose({ ...state, page: state.page - 1 })}
            >
              {t("previous")}
            </Button>
            <span className="text-xs tabular-nums text-muted-foreground">
              {state.page * pairBatch + 1}–
              {Math.min(count, (state.page + 1) * pairBatch)} / {count}
            </span>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              disabled={(state.page + 1) * pairBatch >= count}
              onClick={() => choose({ ...state, page: state.page + 1 })}
            >
              {t("next")}
            </Button>
          </>
        )}
      </div>
    </div>
  );
  if (!metric || !ranks.length)
    return (
      <p className="px-4 py-5 text-sm text-muted-foreground">
        {t("pairEmpty")}
      </p>
    );
  return (
    <>
      <div className="space-y-2 border-b px-4 py-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="font-semibold">{t("pairMatrix")}</h3>
          {metrics.length > 1 && (
            <Select value={metricKey(metric)} onValueChange={setMetric}>
              <SelectTrigger aria-label={t("measurement")} size="sm">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {metrics.map((item) => (
                  <SelectItem key={metricKey(item)} value={metricKey(item)}>
                    {metricLabel(item.metric, t)} · {item.unit}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
        </div>
        <div className="grid gap-x-4 gap-y-1 sm:grid-cols-2">
          {axis("source", rows, sourceGroup.length, setRows)}
          {axis("peer", peers, peerGroup.length, setPeers)}
        </div>
      </div>
      <QueryMessage
        pending={query.isPending}
        error={query.error}
        retry={() => void query.refetch()}
      />
      {query.data && (
        <PairGrid
          key={
            metricKey(metric) +
            "/" +
            rows.group +
            rows.page +
            "/" +
            peers.group +
            peers.page
          }
          items={query.data.items}
          ranks={result.ranks}
          fixedAxes={{ rows: sourceIDs, columns: peerIDs }}
        />
      )}
    </>
  );
}

function PairGrid({
  items,
  ranks,
  fixedAxes,
}: {
  items: Measurement[];
  ranks: Result["ranks"];
  fixedAxes?: { rows: string[]; columns: string[] };
}) {
  const t = useSpecialistCopy();
  const [page, setPage] = useState({ source: 0, peer: 0 });
  const [focus, setFocus] = useState<Measurement[]>();
  const batch = pairBatch;
  const rankMap = new Map(ranks?.map((entry) => [entry.gpu_uuid, entry.rank]));
  const sort = (ids: string[]) =>
    [...new Set(ids)].sort(
      (a, b) =>
        (rankMap.get(a) ?? Infinity) - (rankMap.get(b) ?? Infinity) ||
        a.localeCompare(b),
    );
  const rows =
    fixedAxes?.rows ??
    sort(items.flatMap((item) => (item.gpu_uuid ? [item.gpu_uuid] : [])));
  const columns =
    fixedAxes?.columns ??
    sort(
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
      {!!items.length && (
        <p className="border-t px-4 py-2 text-xs tabular-nums text-muted-foreground">
          {t("pairLegend", {
            from: compactNumber(least),
            to: compactNumber(most),
            unit: items[0]?.unit ?? "",
          })}
        </p>
      )}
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

function Diagnostics({
  runId,
  result,
  names,
  targetIds,
}: {
  runId: string;
  result: Result;
  names: Map<string, string>;
  targetIds: string[];
}) {
  const t = useSpecialistCopy();
  const [asset, setAsset] = useState<string>("_");
  const [status, setStatus] = useState<Diagnostic["status"] | "_">(
    result.diagnostics?.some((item) => item.status === "failed")
      ? "failed"
      : result.diagnostics?.some((item) => item.status === "warning")
        ? "warning"
        : "_",
  );
  const pages = useMeasurePages();
  const stored =
    result.measurement_metrics?.some(
      (metric) => metric.metric === "diagnostic_check",
    ) === true;
  const diagnostics = useMeasurements(
    runId,
    {
      metric: "diagnostic_check",
      asset_id: asset === "_" ? undefined : asset,
      diagnostic_status: status === "_" ? undefined : status,
      cursor: pages.cursor,
      limit: 100,
    },
    stored,
  );
  const preview = result.diagnostics ?? [];
  const rows: Diagnostic[] =
    stored && diagnostics.data
      ? diagnostics.data.items.flatMap((item) =>
          item.asset_id && item.tool_check && item.diagnostic_status
            ? [
                {
                  asset_id: item.asset_id,
                  tool_check: item.tool_check,
                  status: item.diagnostic_status,
                  gpu_uuid: item.gpu_uuid,
                  error_code: item.error_code,
                  message: item.message,
                },
              ]
            : [],
        )
      : preview;
  const targets = [
    ...new Set([...targetIds, ...preview.map((row) => row.asset_id)]),
  ];
  const visible = rows.filter(
    (row) =>
      (asset === "_" || row.asset_id === asset) &&
      (status === "_" || row.status === status),
  );
  return (
    <Surface>
      <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
        <h3 className="font-semibold">{t("diagnostics")}</h3>
        <div className="flex flex-wrap items-center gap-2">
          {targets.length > 1 && (
            <Select
              value={asset}
              onValueChange={(value) => {
                pages.reset();
                setAsset(value);
              }}
            >
              <SelectTrigger
                size="sm"
                aria-label={t("target")}
                className="max-w-64"
              >
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="_">{t("allTargets")}</SelectItem>
                {targets.map((id) => (
                  <SelectItem value={id} key={id}>
                    {names.get(id) ?? id}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          <Select
            value={status}
            onValueChange={(value: typeof status) => {
              pages.reset();
              setStatus(value);
            }}
          >
            <SelectTrigger size="sm" aria-label={t("result")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="_">{t("allDiagnostics")}</SelectItem>
              <SelectItem value="failed">{t("failed")}</SelectItem>
              <SelectItem value="warning">{t("executionWarning")}</SelectItem>
              <SelectItem value="skipped">{t("skipped")}</SelectItem>
              <SelectItem value="passed">{t("passed")}</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>
      <QueryMessage
        pending={stored && diagnostics.isPending}
        error={diagnostics.error}
        retry={() => void diagnostics.refetch()}
      />
      {visible.length > 0 ? (
        <div className="max-h-80 overflow-auto">
          <Table
            className="min-w-[38rem] text-[13px]"
            aria-label={t("diagnostics")}
          >
            <TableHeader className="sticky top-0 z-10 bg-card">
              <TableRow>
                <TableHead className="pl-4">{t("scopeDevice")}</TableHead>
                <TableHead>{t("measuredGpu")}</TableHead>
                <TableHead>{t("diagnosticCheck")}</TableHead>
                <TableHead>{t("result")}</TableHead>
                <TableHead>{t("diagnosticDetail")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {visible.map((row, index) => (
                <TableRow
                  key={[row.asset_id, row.gpu_uuid, row.tool_check, index].join(
                    "/",
                  )}
                >
                  <TableCell className="max-w-44 whitespace-normal pl-4 font-medium">
                    {names.get(row.asset_id) ?? row.asset_id}
                  </TableCell>
                  <TableCell className="font-mono text-xs" title={row.gpu_uuid}>
                    {row.gpu_uuid?.slice(-12) ?? "—"}
                  </TableCell>
                  <TableCell className="max-w-48 whitespace-normal">
                    {row.tool_check}
                  </TableCell>
                  <TableCell>
                    <ProfessionalState value={row.status} />
                  </TableCell>
                  <TableCell className="max-w-96 whitespace-normal break-words">
                    {row.error_code && (
                      <code
                        className="mr-2 text-xs text-muted-foreground"
                        title={t("diagnosticCode")}
                      >
                        {row.error_code}
                      </code>
                    )}
                    {row.message ?? (!row.error_code ? "—" : null)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        (!stored || !diagnostics.isPending) && (
          <p className="px-4 py-3 text-sm text-muted-foreground">
            {t("diagnosticNoMatches")}
          </p>
        )
      )}
      {stored && (
        <SamplePager
          {...pages}
          nextCursor={diagnostics.data?.next_cursor}
          visible={visible.length}
        />
      )}
    </Surface>
  );
}

const measurementWindows = [
  ["all", "fullTime", 0],
  ["5m", "shortTime", 5 * 60 * 1000],
  ["1h", "hourTime", 60 * 60 * 1000],
] as const;
type WindowSize = (typeof measurementWindows)[number][0];

function RunTimeline({
  runId,
  result,
  targetIds,
  names,
}: {
  runId: string;
  result: Result;
  targetIds: string[];
  names: Map<string, string>;
}) {
  const t = useSpecialistCopy();
  const pages = useMeasurePages();
  const [metricId, setMetricId] = useState<string>();
  const [asset, setAsset] = useState("_");
  const [gpu, setGpu] = useState("_");
  const [windowSize, setWindowSize] = useState<WindowSize>("all");
  const [windowIndex, setWindowIndex] = useState<number>();
  const [event, setEvent] = useState<number>();
  const stored = typeof result.measurement_count === "number";
  const samplePreview = result.measurements.filter((item) => !!item.timestamp);
  const metrics = [
    ...new Map(
      (result.measurement_metrics ?? samplePreview)
        .filter((item) => item.metric !== "diagnostic_check")
        .map((item) => [metricKey(item), item]),
    ).values(),
  ];
  const metric =
    metrics.find((item) => metricKey(item) === metricId) ?? metrics[0];
  const extentEnd = Date.parse(result.measurement_until ?? result.observed_at);
  const assumedStart = extentEnd - result.elapsed_seconds * 1000;
  const extentStart = result.measurement_from
    ? Date.parse(result.measurement_from)
    : samplePreview.reduce(
        (begin, item) => Math.min(begin, Date.parse(item.timestamp!)),
        assumedStart,
      );
  const span =
    measurementWindows.find(([value]) => value === windowSize)?.[2] ?? 0;
  const lastIndex = span
    ? Math.max(0, Math.ceil((extentEnd - extentStart) / span) - 1)
    : 0;
  const position = Math.min(lastIndex, Math.max(0, windowIndex ?? lastIndex));
  const from = span > 0 ? extentStart + position * span : undefined;
  const to = from === undefined ? undefined : Math.min(extentEnd, from + span);
  const asDate = (time?: number) =>
    time !== undefined && Number.isFinite(time)
      ? new Date(time).toISOString()
      : undefined;
  const measurements = useMeasurements(
    runId,
    {
      metric: metric?.metric,
      asset_id: asset === "_" ? undefined : asset,
      gpu_uuid: gpu === "_" ? undefined : gpu,
      from: asDate(from),
      to: asDate(to),
      cursor: pages.cursor,
      limit: 240,
    },
    stored && !!metric,
  );
  const displayRows = (
    stored ? (measurements.data?.items ?? []) : samplePreview
  ).flatMap((item) => {
    if (!metric || metricKey(item) !== metricKey(metric) || !item.timestamp)
      return [];
    if (
      (asset !== "_" && item.asset_id !== asset) ||
      (gpu !== "_" && item.gpu_uuid !== gpu)
    )
      return [];
    const time = Date.parse(item.timestamp);
    return Number.isFinite(time) &&
      (from === undefined || time >= from) &&
      (to === undefined || time <= to)
      ? [{ item, time }]
      : [];
  });
  const sourceLabel = (id: string | undefined) =>
    id ? (names.get(id) ?? id.slice(0, 8)) : t("context");
  const gpuIds = [
    ...new Set([
      ...(result.ranks ?? [])
        .filter((rank) => asset === "_" || rank.asset_id === asset)
        .map((rank) => rank.gpu_uuid),
      ...displayRows.flatMap(({ item }) =>
        item.gpu_uuid ? [item.gpu_uuid] : [],
      ),
    ]),
  ];
  const traces = new Map<string, SpecialistTrace>();
  for (const { item, time } of [...displayRows].sort(
    (a, b) => a.time - b.time,
  )) {
    // 每条曲线维持设备、GPU 与测量维度，不能将多 GPU 同时采样接成一条线。
    const key = [
      item.asset_id,
      item.gpu_uuid,
      item.peer_id,
      item.peer_gpu_uuid,
      item.collective,
      item.mode,
      item.size_bytes,
    ].join("\0");
    const trace = traces.get(key);
    const point: [number, number] = [time, item.value];
    if (trace) {
      (trace.points as [number, number][]).push(point);
    } else {
      traces.set(key, {
        name: [
          sourceLabel(item.asset_id),
          item.gpu_uuid?.slice(-8),
          item.peer_gpu_uuid?.slice(-8),
          dimensionLabel(item, t),
        ]
          .filter(Boolean)
          .join(" · "),
        points: [point],
      });
    }
  }
  const events = [...(result.events ?? [])].sort((a, b) =>
    a.timestamp.localeCompare(b.timestamp),
  );
  const setWindowPosition = (next: number) => {
    pages.reset();
    setWindowIndex(next);
  };
  const selectEvent = (next?: number) => {
    setEvent(next);
    if (next !== undefined && span > 0)
      setWindowPosition(Math.floor((next - extentStart) / span));
  };
  return (
    <div className="grid min-w-0 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,.45fr)]">
      <div className="min-w-0">
        <div className="space-y-2 border-b px-4 py-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="font-semibold">{t("timeline")}</h3>
            {metric && (
              <Select
                value={metricKey(metric)}
                onValueChange={(value) => {
                  pages.reset();
                  setMetricId(value);
                  setAsset("_");
                  setGpu("_");
                }}
              >
                <SelectTrigger
                  aria-label={t("measurement")}
                  size="sm"
                  className="max-w-[min(18rem,100%)]"
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {metrics.map((item) => (
                    <SelectItem key={metricKey(item)} value={metricKey(item)}>
                      {metricLabel(item.metric, t)} · {item.unit}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          </div>
          {!!metric && (
            <div className="flex flex-wrap items-center gap-2">
              {!!targetIds.length && (
                <Select
                  value={asset}
                  onValueChange={(value) => {
                    pages.reset();
                    setAsset(value);
                    setGpu("_");
                  }}
                >
                  <SelectTrigger
                    aria-label={t("target")}
                    size="sm"
                    className="max-w-[min(18rem,100%)]"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="_">{t("allTargets")}</SelectItem>
                    {targetIds.map((id) => (
                      <SelectItem value={id} key={id}>
                        {sourceLabel(id)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
              {!!gpuIds.length && (
                <Select
                  value={gpu}
                  onValueChange={(value) => {
                    pages.reset();
                    setGpu(value);
                  }}
                >
                  <SelectTrigger aria-label={t("measuredGpu")} size="sm">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="_">{t("allGpus")}</SelectItem>
                    {gpuIds.map((id) => (
                      <SelectItem value={id} key={id}>
                        {id.slice(-12)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
              <Select
                value={windowSize}
                onValueChange={(value: WindowSize) => {
                  setWindowSize(value);
                  pages.reset();
                  setWindowIndex(undefined);
                }}
              >
                <SelectTrigger aria-label={t("measurementWindow")} size="sm">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {measurementWindows.map(([id, label]) => (
                    <SelectItem value={id} key={id}>
                      {t(label)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}
          {asDate(from) && asDate(to) && (
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
              <span>
                <DateValue value={asDate(from)!} /> –{" "}
                <DateValue value={asDate(to)!} />
              </span>
              <div className="flex gap-1">
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={position === 0}
                  onClick={() => setWindowPosition(position - 1)}
                >
                  {t("earlierWindow")}
                </Button>
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  disabled={position === lastIndex}
                  onClick={() => setWindowPosition(position + 1)}
                >
                  {t("laterWindow")}
                </Button>
              </div>
            </div>
          )}
        </div>
        <QueryMessage
          pending={stored && !!metric && measurements.isPending}
          error={measurements.error}
          retry={() => void measurements.refetch()}
        />
        {metric && traces.size ? (
          <>
            <SpecialistChart
              name={t("timeline")}
              unit={metric.unit}
              domain="time"
              traces={Array.from(traces.values()).slice(0, 8)}
              cursor={event}
            />
            {traces.size > 8 && (
              <p className="px-4 pb-3 text-xs text-muted-foreground">
                {t("chartSeriesLimit", { visible: 8, total: traces.size })}
              </p>
            )}
            <details className="border-t">
              <summary className="cursor-pointer px-4 py-2 text-xs font-medium focus-visible:outline-2 focus-visible:outline-ring">
                {t("showSamples")}
              </summary>
              <div className="max-h-56 overflow-auto border-t">
                <Table aria-label={t("showSamples")} className="text-[13px]">
                  <TableHeader className="sticky top-0 bg-muted">
                    <TableRow>
                      <TableHead>{t("recordedAt")}</TableHead>
                      <TableHead>{t("scopeDevice")}</TableHead>
                      <TableHead>{t("measuredGpu")}</TableHead>
                      <TableHead className="text-right">
                        {t("measurement")} · {metric.unit}
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {displayRows.map(({ item, time }, index) => (
                      <TableRow key={time + ":" + index}>
                        <TableCell>
                          <DateValue value={new Date(time).toISOString()} />
                        </TableCell>
                        <TableCell>{sourceLabel(item.asset_id)}</TableCell>
                        <TableCell
                          className="font-mono text-xs"
                          title={item.gpu_uuid}
                        >
                          {item.gpu_uuid?.slice(-12) ?? "—"}
                        </TableCell>
                        <TableCell className="text-right font-mono tabular-nums">
                          {compactNumber(item.value)}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            </details>
          </>
        ) : (
          (!stored || !metric || !measurements.isPending) && (
            <p className="px-4 py-5 text-sm text-muted-foreground">
              {t("noTimeline")}
            </p>
          )
        )}
        {stored && !!metric && (
          <SamplePager
            {...pages}
            nextCursor={measurements.data?.next_cursor}
            visible={displayRows.length}
          />
        )}
      </div>
      <div className="border-t xl:border-t-0 xl:border-l">
        <EventEvidence
          events={events}
          names={names}
          selectedTime={event}
          onSelect={selectEvent}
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
            const label =
              entry.kind === "network_failover_path_failed"
                ? t("failoverPathFailed")
                : entry.kind === "network_failover_standby_active"
                  ? t("failoverPathRestored")
                  : entry.kind;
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
                    <span className="font-medium">{label}</span> ·{" "}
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
  targets,
  onSelectRun,
}: {
  run: ProfessionalTest;
  names: Map<string, string>;
  targets: Target[];
  onSelectRun: (id: string) => void;
}) {
  const t = useSpecialistCopy();
  const label = useLabel();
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
            <span>{label("deliveryPhases", run.phase ?? "installed")}</span>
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
                  {t(
                    result.measurement_count === undefined
                      ? "recordedSamples"
                      : "recordedMeasurements",
                  )}
                </div>
                <div className="mt-1 font-mono text-xl font-semibold tabular-nums">
                  {(result.measurement_count ?? sampleCount).toLocaleString()}
                </div>
              </div>
            </div>
          )}
          {byTime || result.kind === "nccl" || result.kind === "nvbandwidth" ? (
            <Surface>
              {byTime ? (
                <RunTimeline
                  runId={run.id}
                  result={result}
                  targetIds={run.target_ids}
                  names={names}
                />
              ) : result.kind === "nccl" ? (
                <CommunicationSweep
                  runId={run.id}
                  result={result}
                  criteria={run.profile.criteria}
                />
              ) : typeof result.measurement_count === "number" ? (
                <StoredPairMatrix
                  runId={run.id}
                  result={result}
                  targets={targets}
                />
              ) : (
                <PairMatrix result={result} />
              )}
            </Surface>
          ) : null}
          {(!!result.diagnostics?.length ||
            result.measurement_metrics?.some(
              (metric) => metric.metric === "diagnostic_check",
            )) && (
            <Diagnostics
              runId={run.id}
              result={result}
              names={names}
              targetIds={run.target_ids}
            />
          )}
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
                {run.target_ids.map((id) => {
                  const primary = run.network_port_ids?.[id];
                  const backup = run.backup_network_port_ids?.[id];
                  return (
                    <li
                      className="flex flex-wrap items-center gap-x-2"
                      key={id}
                    >
                      {names.has(id) && <span>{names.get(id)}</span>}
                      <Identifier value={id} />
                      {primary && (
                        <span className="text-xs text-muted-foreground">
                          {t(backup ? "primaryPort" : "measuredPort")}{" "}
                          <code title={primary}>{primary.slice(0, 8)}</code>
                        </span>
                      )}
                      {backup && (
                        <span className="text-xs text-muted-foreground">
                          {t("backupPort")}{" "}
                          <code title={backup}>{backup.slice(0, 8)}</code>
                        </span>
                      )}
                    </li>
                  );
                })}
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
                <dd className="flex flex-wrap items-center gap-2">
                  <Identifier value={result.artifact_sha256} />
                  <span
                    className={
                      result.artifact_verified
                        ? "text-success"
                        : "text-muted-foreground"
                    }
                  >
                    {t(
                      result.artifact_verified
                        ? "artifactVerified"
                        : "artifactUnverified",
                    )}
                  </span>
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
