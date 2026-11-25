import { useId, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  ArrowUpRight,
  ChevronRight,
  ClipboardPlus,
  Layers3,
  Server,
  Zap,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@keel/ui/components/dialog";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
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
import { Textarea } from "@keel/ui/components/textarea";
import { cn } from "@keel/ui/lib/utils";
import { Link } from "@/routing";
import { DateValue } from "../admin/common";
import { useEngineeringCopy } from "./EngineeringCopy";
import { type DeliveryScope, type Phase, type Schema } from "./delivery-api";
import {
  EmptyState,
  newRequestKey,
  QueryMessage,
  Surface,
  useCopy,
  useFilters,
  useLabel,
  useValidationScope,
  writeHeaders,
} from "./shared";

type RackSummary = Schema["TopologyRackSummary"];
type Source = Schema["LifecycleSource"];
type ObservationInput = Schema["LifecycleFacilityObservationInput"];

type FacilitySubject = Pick<
  Schema["CmdbAsset"],
  "asset_id" | "asset_type" | "display_name"
>;

const metrics = [
  ["available_power_kw", "kW", "power", ""],
  ["measured_power_kw", "kW", "power", ""],
  ["feed_a_available", "count", "power", ""],
  ["feed_b_available", "count", "power", ""],
  ["inlet_temp_c", "C", "cooling", ""],
  ["coolant_supply_temp_c", "C", "cooling", ""],
  ["coolant_return_temp_c", "C", "cooling", ""],
  ["coolant_flow_lpm", "L/min", "cooling", ""],
  ["leak_alarm", "count", "cooling", ""],
  ["bmc_reachable", "count", "power", "oob"],
  ["device_power_on", "count", "power", "oob"],
  ["power_shelf_online", "count", "power", "power_shelf"],
  ["power_shelf_redundant", "count", "power", "power_shelf"],
  ["pdu_online", "count", "power", "pdu"],
  ["pdu_measured_power_kw", "kW", "power", "pdu"],
  ["cdu_supply_temp_c", "C", "cooling", "cdu"],
  ["cdu_return_temp_c", "C", "cooling", "cdu"],
  ["cdu_flow_lpm", "L/min", "cooling", "cdu"],
] as const;

function subjectOffersMetric(type: string, applies: string) {
  if (applies === "oob")
    return [
      "server",
      "compute_tray",
      "switch_tray",
      "storage",
      "storage_appliance",
      "management_server",
    ].includes(type);
  return (
    type === applies ||
    (applies === "cdu" && type === "cooling_distribution_unit")
  );
}

export function useRackFacts({
  enabled,
  scope,
  phase,
  planned,
  actual,
  previewRack,
}: {
  enabled: boolean;
  scope: DeliveryScope;
  phase: Phase;
  planned?: Source;
  actual?: Source;
  previewRack?: string;
}) {
  const auth = useValidationScope();
  const [params, update] = useFilters();
  const canRead =
    enabled &&
    auth.permissions.includes("topology.read") &&
    auth.permissions.includes("cmdb.assets.read");
  const activeSource = actual?.revision_id ? actual : planned;
  const stage: Phase =
    activeSource?.kind === "fabric_delivery"
      ? "network_implementation"
      : activeSource?.kind === "provision_delivery"
        ? "installed"
        : "planning";
  const rootRack = scope.type === "rack" ? scope.id : previewRack;
  const revision = activeSource?.revision_id;
  const fixed = revision
    ? {
        project_id: auth.project,
        cmdb_revision_id: revision,
        scope_type: auth.deployment
          ? ("deployment" as const)
          : ("project" as const),
        deployment_id: auth.deployment,
        stage,
        release_id:
          stage === "planning" && planned?.kind === "kickoff_release"
            ? planned.release_id
            : undefined,
        fabric_delivery_id:
          stage === "network_implementation" ? activeSource?.id : undefined,
        provision_delivery_id:
          stage === "installed" ? activeSource?.id : undefined,
        detail: "summary" as const,
      }
    : undefined;
  const gallery = useInfiniteQuery({
    queryKey: [...auth.key, "assessment-racks", fixed],
    enabled: canRead && !!fixed,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/topology/subgraph", {
          params: {
            query: { ...fixed!, view: "racks", limit: 32, cursor: pageParam },
          },
          signal,
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const rackCursor = params.get("rack_facts_cursor") || undefined;
  const rack = useQuery({
    queryKey: [
      ...auth.key,
      "assessment-rack-facts",
      fixed,
      rootRack,
      rackCursor,
    ],
    enabled: canRead && !!fixed && !!rootRack,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/racks/{rack_id}/detail", {
          params: {
            path: { rack_id: rootRack! },
            query: {
              ...fixed!,
              view: "placements",
              limit: 24,
              cursor: rackCursor,
            },
          },
          signal,
        }),
      ),
  });
  return {
    gallery,
    rack,
    canRead,
    stage,
    requestedPhase: phase,
    rootRack,
    actualRevision: stage !== "planning" ? revision : undefined,
    fixed,
    rackCursor,
    setRackCursor: (value?: string) =>
      update({ rack_facts_cursor: value }, false),
  };
}

type Facts = ReturnType<typeof useRackFacts>;

function rackGroups(items: RackSummary[]) {
  const grouped = new Map<string, { label?: string; racks: RackSummary[] }>();
  for (const item of items) {
    const { site, room, layout_id } = item.spatial ?? {};
    const key = JSON.stringify([site, room, layout_id]);
    const existing = grouped.get(key);
    if (existing) existing.racks.push(item);
    else
      grouped.set(key, {
        label: [site, room].filter(Boolean).join(" · ") || undefined,
        racks: [item],
      });
  }
  return [...grouped];
}

export function RackScopeIndex({
  context,
  selection,
  onSelect,
}: {
  context: Facts;
  selection: DeliveryScope;
  onSelect: (scope: DeliveryScope) => void;
}) {
  const t = useEngineeringCopy();
  const copy = useCopy();
  const items =
    context.gallery.data?.pages.flatMap((page) => page.rack_summaries ?? []) ??
    [];
  const groups = rackGroups(items);
  return (
    <Surface
      title={
        <span className="flex items-center gap-2">
          <Layers3 className="size-4 text-primary" aria-hidden />
          {t("facilitiesScope")}
        </span>
      }
      className="overflow-hidden"
    >
      {!context.canRead ? (
        <EmptyState title={copy("deliveryOwnerDenied")} />
      ) : !context.fixed ? (
        <EmptyState title={t("sourcePending")} />
      ) : (
        <>
          <QueryMessage
            pending={context.gallery.isPending}
            error={context.gallery.error}
            retry={() => void context.gallery.refetch()}
          />
          {context.gallery.data && !groups.length && (
            <EmptyState title={t("noRack")} />
          )}
          <div className="max-h-[38rem] overflow-auto">
            {groups.map(([key, group]) => (
              <div key={key} className="border-b last:border-b-0">
                <h3 className="px-3 pt-3 pb-1.5 text-xs font-medium text-muted-foreground">
                  {group.label ?? t("room")}
                </h3>
                <ul className="space-y-0.5 p-1.5 pt-0">
                  {group.racks.map((item) => {
                    const chosen =
                      selection.type === "rack" &&
                      item.rack_id === selection.id;
                    const total = item.rack_height_u;
                    const used = item.occupied_u;
                    const occupies =
                      used !== null && total !== null && total > 0;
                    return (
                      <li key={item.rack_id}>
                        <button
                          type="button"
                          className={cn(
                            "grid w-full grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-2 gap-y-1.5 rounded-md border border-transparent px-2 py-2 text-left outline-none hover:bg-muted/55 focus-visible:ring-2 focus-visible:ring-ring",
                            chosen && "border-primary/20 bg-primary/5",
                          )}
                          aria-pressed={chosen}
                          onClick={() =>
                            onSelect({
                              type: "rack",
                              id: item.rack_id,
                              label: item.name,
                            })
                          }
                        >
                          <Server
                            className="size-4 text-muted-foreground"
                            aria-hidden
                          />
                          <span
                            className="truncate text-sm font-medium"
                            title={item.name}
                          >
                            {item.name}
                          </span>
                          <ChevronRight
                            className={cn(
                              "size-3.5 text-muted-foreground",
                              chosen && "text-primary",
                            )}
                            aria-hidden
                          />
                          {occupies && (
                            <div className="col-start-2 col-end-4 flex items-center gap-2">
                              <progress
                                aria-label={t("uUsage")}
                                className="h-1.5 w-full min-w-4 overflow-hidden rounded-full [&::-moz-progress-bar]:bg-primary/75 [&::-webkit-progress-bar]:bg-muted [&::-webkit-progress-value]:bg-primary/75"
                                max={total}
                                value={used}
                              />
                              <span className="shrink-0 font-mono text-xs tabular-nums text-muted-foreground">
                                {used}/{total}U
                              </span>
                            </div>
                          )}
                        </button>
                      </li>
                    );
                  })}
                </ul>
              </div>
            ))}
          </div>
          {context.gallery.hasNextPage && (
            <div className="border-t p-2">
              <Button
                variant="ghost"
                size="sm"
                className="w-full"
                disabled={context.gallery.isFetchingNextPage}
                onClick={() => void context.gallery.fetchNextPage()}
              >
                {copy("nextPage")}
              </Button>
            </div>
          )}
        </>
      )}
    </Surface>
  );
}

function topologyRackLink(context: Facts) {
  if (!context.fixed || !context.rootRack) return undefined;
  const params = new URLSearchParams({
    revision: context.fixed.cmdb_revision_id,
    stage: context.fixed.stage,
    rack: context.rootRack,
    mode: "spatial",
    return_to: window.location.pathname + window.location.search,
  });
  for (const key of [
    "release_id",
    "fabric_delivery_id",
    "provision_delivery_id",
  ] as const) {
    const value = context.fixed[key];
    if (value) params.set(key, value);
  }
  return "/topology/racks?" + params;
}

export function RackFacts({ context }: { context: Facts }) {
  const t = useEngineeringCopy();
  const copy = useCopy();
  const label = useLabel();
  const { rack, rootRack } = context;
  if (!rootRack) return null;
  const href = topologyRackLink(context);
  const summary = rack.data?.summary;
  const spec = rack.data?.rack.model?.specification;
  const rated = spec?.infrastructure?.maximum_power_w ?? spec?.power_w;
  const fallback =
    context.requestedPhase !== "planning" && context.stage === "planning";
  const factLabel =
    context.stage === "planning" ? "planningRack" : "observedRack";
  return (
    <div className="min-w-0 space-y-4">
      <Surface
        title={
          summary?.name ??
          rack.data?.rack.asset.display_name ??
          t("structuralFact")
        }
        action={
          href && (
            <Button variant="ghost" size="sm" asChild>
              <Link to={href}>
                {t("rackOpen")} <ArrowUpRight aria-hidden />
              </Link>
            </Button>
          )
        }
      >
        <QueryMessage
          pending={rack.isPending && rack.isEnabled}
          error={rack.error}
          retry={() => void rack.refetch()}
        />
        {fallback && (
          <div className="border-b bg-warning/5 px-4 py-2 text-xs text-warning">
            {t("planningOnly")}
          </div>
        )}
        {rack.data && (
          <>
            <div className="grid grid-cols-2 divide-x border-b sm:grid-cols-3">
              <FactScalar
                label={t("height")}
                value={
                  summary?.rack_height_u == null
                    ? null
                    : summary.rack_height_u + "U"
                }
              />
              <FactScalar
                label={t("deviceCount")}
                value={summary?.device_count ?? null}
              />
              <FactScalar
                label={t("ratedPower")}
                value={rated == null ? null : rated.toLocaleString() + " W"}
              />
            </div>
            <div className="flex items-center justify-between gap-2 px-4 py-2.5">
              <h3 className="text-sm font-semibold">{t("parts")}</h3>
              <span className="text-xs text-muted-foreground">
                {t(factLabel)}
              </span>
            </div>
            {rack.data.devices.length ? (
              <Table>
                <TableHeader className="bg-muted/30">
                  <TableRow>
                    <TableHead scope="col" className="pl-4">
                      {copy("subject")}
                    </TableHead>
                    <TableHead scope="col">{t("unitPosition")}</TableHead>
                    <TableHead scope="col">{t("factLayer")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rack.data.devices.map((item) => (
                    <TableRow key={item.asset.asset_id}>
                      <TableCell className="whitespace-normal pl-4">
                        <p className="font-medium">{item.asset.display_name}</p>
                        <span className="text-xs text-muted-foreground">
                          {label("asset", item.asset.asset_type)}
                        </span>
                      </TableCell>
                      <TableCell className="font-mono">
                        {item.placement ? (
                          <>
                            U{item.placement.u_start}
                            <span className="ml-1 text-xs text-muted-foreground">
                              · {item.placement.u_height}U
                            </span>
                          </>
                        ) : (
                          "—"
                        )}
                      </TableCell>
                      <TableCell className="text-xs">
                        {t(
                          "facts_" +
                            (item.placement?.fact_state ??
                              item.asset.fact_state),
                        )}
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            ) : (
              <EmptyState title={t("noMembers")} />
            )}
            {(rack.data.next_cursor || context.rackCursor) && (
              <div className="flex justify-end gap-2 border-t p-2">
                {context.rackCursor && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => context.setRackCursor()}
                  >
                    {copy("firstPage")}
                  </Button>
                )}
                {rack.data.next_cursor && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      context.setRackCursor(rack.data?.next_cursor ?? undefined)
                    }
                  >
                    {copy("nextPage")}
                  </Button>
                )}
              </div>
            )}
          </>
        )}
      </Surface>
      {context.actualRevision && rack.data && (
        <FacilityObservations
          rackId={rootRack}
          revision={context.actualRevision}
          subjects={rack.data.devices.map((item) => item.asset)}
        />
      )}
    </div>
  );
}

function FactScalar({
  label,
  value,
}: {
  label: string;
  value: string | number | null;
}) {
  return (
    <div className="px-4 py-3">
      <p className="text-xs text-muted-foreground">{label}</p>
      <p className="pt-1 font-mono text-base font-semibold tabular-nums">
        {value ?? "—"}
      </p>
    </div>
  );
}

function unitSymbol(unit: string) {
  return unit === "C" ? "°C" : unit === "count" ? "" : unit;
}

function FacilityObservations({
  rackId,
  revision,
  subjects,
}: {
  rackId: string;
  revision: string;
  subjects: FacilitySubject[];
}) {
  const scope = useValidationScope();
  const t = useEngineeringCopy();
  const copy = useCopy();
  const client = useQueryClient();
  const canRecord = scope.permissions.includes("validation.signoff");
  const canImport =
    canRecord && scope.permissions.includes("provision.oob.read");
  const canImportTest =
    canRecord && scope.permissions.includes("autojobs.execution.read");
  const keys = [...scope.key, "facility-observations", rackId, revision];
  const importReadings = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/validation/delivery/facility-observations", {
          body: {
            rack_id: rackId,
            actual_revision_id: revision,
            source: "provision_oob",
            observed_at: new Date().toISOString(),
            record: "Provision Redfish",
            measurements: [],
          },
          params: { header: writeHeaders(newRequestKey()) },
        }),
      ),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: keys });
      void client.invalidateQueries({ queryKey: [...scope.key, "delivery"] });
    },
  });
  const subjectLabels = new Map(
    subjects.map((item) => [item.asset_id, item.display_name]),
  );
  const query = useInfiniteQuery({
    queryKey: keys,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/validation/delivery/facility-observations", {
          params: {
            query: {
              rack_id: rackId,
              actual_revision_id: revision,
              cursor: pageParam,
            },
          },
          signal,
        }),
      ),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const items = query.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <Surface
      title={
        <span className="inline-flex items-center gap-2">
          <Zap className="size-4 text-muted-foreground" aria-hidden />
          {t("fieldRecords")}
        </span>
      }
      action={
        canRecord ? (
          <div className="flex flex-wrap justify-end gap-2">
            {canImport && (
              <Button
                variant="ghost"
                size="sm"
                disabled={importReadings.isPending}
                onClick={() => importReadings.mutate()}
              >
                {t(importReadings.isPending ? "importingOOB" : "importOOB")}
              </Button>
            )}
            {canImportTest && (
              <FacilityTestImport
                key={rackId + "/" + revision}
                rackId={rackId}
                revision={revision}
              />
            )}
            <FacilityObservationForm
              key={rackId + "/" + revision}
              rackId={rackId}
              revision={revision}
              subjects={subjects}
            />
          </div>
        ) : undefined
      }
    >
      <QueryMessage
        pending={query.isPending}
        error={query.error}
        retry={() => void query.refetch()}
      />
      {importReadings.error && <QueryMessage error={importReadings.error} />}
      {query.data && !items.length && <EmptyState title={t("noFieldRecord")} />}
      <ul className="divide-y">
        {items.map((item) => (
          <li className="space-y-2 px-4 py-3" key={item.id}>
            <p className="flex flex-wrap items-center gap-2 text-sm font-medium">
              <DateValue value={item.observed_at} />
              <span className="text-xs font-normal text-muted-foreground">
                {t(
                  item.source === "provision_oob"
                    ? "sourceOOB"
                    : item.source === "professional_test"
                      ? "sourceTest"
                      : "sourceManual",
                )}
              </span>
            </p>
            <dl className="flex flex-wrap gap-x-6 gap-y-2">
              {item.measurements.map((measure) => (
                <div key={measure.metric + "/" + (measure.asset_id ?? rackId)}>
                  <dt className="text-xs text-muted-foreground">
                    {measure.asset_id && (
                      <span
                        title={measure.asset_id}
                        className="font-medium text-foreground"
                      >
                        {subjectLabels.get(measure.asset_id) ??
                          measure.asset_id.slice(0, 8)}{" "}
                        ·{" "}
                      </span>
                    )}
                    {t(measure.metric, measure.metric)}
                  </dt>
                  <dd className="mt-0.5 font-mono text-sm tabular-nums">
                    {measure.unit === "count" &&
                    metrics.some(
                      ([metric, unit]) =>
                        metric === measure.metric && unit === "count",
                    )
                      ? t(measure.value ? "observedYes" : "observedNo")
                      : [measure.value, unitSymbol(measure.unit)].join(" ")}
                  </dd>
                </div>
              ))}
            </dl>
            {item.test_id && (
              <Link
                to={
                  "/validation/stability?test_workspace=stability&test_id=" +
                  item.test_id
                }
                className="inline-flex items-center gap-1.5 text-xs font-medium text-primary hover:underline"
              >
                {t("openSourceTest")}{" "}
                <ArrowUpRight className="size-3" aria-hidden />
              </Link>
            )}
            {(!item.source || item.source === "manual") && (
              <p className="whitespace-pre-wrap break-words text-xs leading-relaxed text-muted-foreground">
                {item.record}
              </p>
            )}
          </li>
        ))}
      </ul>
      {query.hasNextPage && (
        <div className="flex justify-end border-t p-2">
          <Button
            variant="outline"
            size="sm"
            disabled={query.isFetchingNextPage}
            onClick={() => void query.fetchNextPage()}
          >
            {copy("nextPage")}
          </Button>
        </div>
      )}
    </Surface>
  );
}

function FacilityTestImport({
  rackId,
  revision,
}: {
  rackId: string;
  revision: string;
}) {
  const scope = useValidationScope();
  const t = useEngineeringCopy();
  const copy = useCopy();
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const [testId, setTestId] = useState("");
  const request = useRef<{ testId: string; key: string }>(undefined);
  const inputId = useId();
  const history = useInfiniteQuery({
    queryKey: [...scope.key, "facility-stability-sources", revision],
    enabled: open,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/validation/professional-tests", {
          params: {
            query: {
              workspace: "stability",
              phase: "installed",
              cursor: pageParam,
            },
          },
          signal,
        }),
      ),
    getNextPageParam: (page) => page.next_cursor,
  });
  const tests =
    history.data?.pages.flatMap((page) =>
      page.runs.filter(
        (item) =>
          item.actual_revision_id === revision &&
          item.state !== "queued" &&
          item.state !== "running",
      ),
    ) ?? [];
  const save = useMutation({
    mutationFn: async (id: string) => {
      if (request.current?.testId !== id)
        request.current = { testId: id, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/delivery/facility-observations", {
          body: {
            rack_id: rackId,
            actual_revision_id: revision,
            source: "professional_test",
            test_id: id,
            observed_at: new Date().toISOString(),
            record: "",
            measurements: [],
          },
          params: { header: writeHeaders(request.current.key) },
        }),
      );
    },
    onSuccess: () => {
      void client.invalidateQueries({
        queryKey: [...scope.key, "facility-observations", rackId, revision],
      });
      void client.invalidateQueries({ queryKey: [...scope.key, "delivery"] });
      setTestId("");
      request.current = undefined;
      setOpen(false);
    },
  });
  const selected = tests.find((item) => item.id === testId);
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="ghost" size="sm">
          {t("importTest")}
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("importTest")}</DialogTitle>
          <DialogDescription>{t("importTestHint")}</DialogDescription>
        </DialogHeader>
        <QueryMessage
          pending={history.isPending}
          error={history.error || save.error}
        />
        {tests.length > 0 && (
          <div className="space-y-1.5">
            <Label htmlFor={inputId + "-from"}>{t("recentTests")}</Label>
            <Select value={selected?.id ?? ""} onValueChange={setTestId}>
              <SelectTrigger id={inputId + "-from"}>
                <SelectValue placeholder={t("pickTest")} />
              </SelectTrigger>
              <SelectContent>
                {tests.map((test) => (
                  <SelectItem key={test.id} value={test.id}>
                    {test.profile.label} · <DateValue value={test.created_at} />
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
        )}
        {history.hasNextPage && (
          <Button
            variant="ghost"
            size="sm"
            className="justify-self-start"
            disabled={history.isFetchingNextPage}
            onClick={() => void history.fetchNextPage()}
          >
            {copy("nextPage")}
          </Button>
        )}
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (testId.trim()) save.mutate(testId.trim());
          }}
        >
          <div className="space-y-1.5">
            <Label htmlFor={inputId + "-id"}>{t("sourceTestId")}</Label>
            <Input
              id={inputId + "-id"}
              value={testId}
              onChange={(e) => setTestId(e.currentTarget.value)}
            />
          </div>
          <DialogFooter>
            <Button type="submit" disabled={!testId.trim() || save.isPending}>
              {t("importMeasurements")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

const observationForm = z
  .object({
    observedAt: z.string().min(1, "requireTime"),
    record: z.string().trim().min(1, "requireRecord").max(8192),
    measurements: z.array(z.string()),
  })
  .refine((value) => value.measurements.some((item) => item.trim() !== ""), {
    path: ["measurements"],
    message: "requireMeasurement",
  });

type ObservationForm = z.infer<typeof observationForm>;

function FacilityObservationForm({
  rackId,
  revision,
  subjects,
}: {
  rackId: string;
  revision: string;
  subjects: FacilitySubject[];
}) {
  const scope = useValidationScope();
  const t = useEngineeringCopy();
  const copy = useCopy();
  const client = useQueryClient();
  const [open, setOpen] = useState(false);
  const domId = useId();
  const request = useRef<{ payload: string; key: string }>(undefined);
  const [subject, setSubject] = useState("rack");
  const eligible = subjects.filter((item) =>
    metrics.some(([, , , applies]) =>
      subjectOffersMetric(item.asset_type, applies),
    ),
  );
  const subjectKind =
    eligible.find((item) => item.asset_id === subject)?.asset_type ?? "";
  const inputs = metrics
    .filter(([, , , applies]) => subjectOffersMetric(subjectKind, applies))
    .map(([name, unit, system]) => ({
      name,
      unit,
      system,
      binary: unit === "count",
    }));
  const form = useForm<ObservationForm>({
    resolver: zodResolver(observationForm),
    defaultValues: { observedAt: "", record: "", measurements: [] },
  });
  const save = useMutation({
    mutationFn: async (body: ObservationInput) => {
      const payload = JSON.stringify(body);
      if (request.current?.payload !== payload)
        request.current = { payload, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/delivery/facility-observations", {
          body,
          params: { header: writeHeaders(request.current.key) },
        }),
      );
    },
    onSuccess: () => {
      void client.invalidateQueries({
        queryKey: [...scope.key, "facility-observations", rackId, revision],
      });
      void client.invalidateQueries({ queryKey: [...scope.key, "delivery"] });
      request.current = undefined;
      form.reset();
      setSubject("rack");
      setOpen(false);
    },
  });
  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          <ClipboardPlus aria-hidden />
          {t("recordObservation")}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-h-[85dvh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t("recordObservation")}</DialogTitle>
          <DialogDescription>{t("fieldRecordHint")}</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) =>
            void form.handleSubmit((value) => {
              const measured = new Date(value.observedAt);
              if (
                !Number.isFinite(measured.getTime()) ||
                measured.getTime() > Date.now()
              ) {
                form.setError("observedAt", {
                  message: "invalidObservationTime",
                });
                return;
              }
              const measurements = value.measurements.flatMap(
                (entry, index) => {
                  const item = inputs[index];
                  const trimmed = entry?.trim();
                  return item && trimmed && Number.isFinite(Number(trimmed))
                    ? [
                        {
                          metric: item.name,
                          unit: item.unit,
                          value: Number(trimmed),
                          ...(subject === "rack" ? {} : { asset_id: subject }),
                        },
                      ]
                    : [];
                },
              );
              if (!measurements.length) {
                form.setError("measurements", {
                  message: "requireMeasurement",
                });
                return;
              }
              save.mutate({
                rack_id: rackId,
                actual_revision_id: revision,
                observed_at: measured.toISOString(),
                record: value.record,
                measurements,
              });
            })(event)
          }
        >
          <QueryMessage error={save.error} />
          {eligible.length > 0 && (
            <div className="space-y-1.5">
              <Label htmlFor={domId + "-subject"}>
                {t("measurementSubject")}
              </Label>
              <Select
                value={subject}
                onValueChange={(value) => {
                  form.setValue("measurements", []);
                  setSubject(value);
                }}
              >
                <SelectTrigger id={domId + "-subject"}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="rack">{t("rackLevel")}</SelectItem>
                  {eligible.map((item) => (
                    <SelectItem key={item.asset_id} value={item.asset_id}>
                      {item.display_name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </div>
          )}
          <div className="space-y-1.5">
            <Label htmlFor={domId + "-observed"}>{t("observedAt")}</Label>
            <Input
              id={domId + "-observed"}
              type="datetime-local"
              {...form.register("observedAt")}
            />
            {form.formState.errors.observedAt?.message && (
              <p className="text-xs text-destructive">
                {t(form.formState.errors.observedAt.message)}
              </p>
            )}
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            {(["power", "cooling"] as const)
              .filter((system) => inputs.some((item) => item.system === system))
              .map((system) => (
                <fieldset
                  key={system}
                  className="min-w-0 space-y-2.5 rounded-lg border p-3"
                >
                  <legend className="px-1 text-sm font-medium">
                    {t(
                      system === "power"
                        ? "facility_power"
                        : "facility_cooling",
                    )}
                  </legend>
                  {inputs.map((item, index) => {
                    if (item.system !== system) return null;
                    const id = domId + "-" + index;
                    const label = t(item.name, item.name);
                    return (
                      <div
                        className="space-y-1.5"
                        key={item.name + "/" + item.unit}
                      >
                        <Label className="text-xs" htmlFor={id}>
                          {label}
                          {unitSymbol(item.unit)
                            ? " · " + unitSymbol(item.unit)
                            : ""}
                        </Label>
                        {item.binary ? (
                          <Controller
                            control={form.control}
                            name={`measurements.${index}`}
                            render={({ field }) => (
                              <Select
                                value={field.value || "unset"}
                                onValueChange={(value) =>
                                  field.onChange(value === "unset" ? "" : value)
                                }
                              >
                                <SelectTrigger id={id} className="h-9 w-full">
                                  <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                  <SelectItem value="unset">
                                    {t("notRecorded")}
                                  </SelectItem>
                                  <SelectItem value="1">
                                    {t("observedYes")}
                                  </SelectItem>
                                  <SelectItem value="0">
                                    {t("observedNo")}
                                  </SelectItem>
                                </SelectContent>
                              </Select>
                            )}
                          />
                        ) : (
                          <Input
                            id={id}
                            className="h-9"
                            type="number"
                            step="any"
                            {...form.register(`measurements.${index}`)}
                          />
                        )}
                      </div>
                    );
                  })}
                </fieldset>
              ))}
          </div>
          {form.formState.errors.measurements?.message && (
            <p className="text-xs text-destructive">
              {t(form.formState.errors.measurements.message)}
            </p>
          )}
          <div className="space-y-1.5">
            <Label htmlFor={domId + "-source"}>{t("observationRecord")}</Label>
            <Textarea
              id={domId + "-source"}
              maxLength={8192}
              rows={3}
              {...form.register("record")}
            />
            {form.formState.errors.record?.message && (
              <p className="text-xs text-destructive">
                {t(form.formState.errors.record.message)}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setOpen(false)}
            >
              {copy("cancel")}
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {t("saveObservation")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
