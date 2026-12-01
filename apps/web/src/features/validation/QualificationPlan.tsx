import { useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  useFieldArray,
  useForm,
  useWatch,
  type Control,
} from "react-hook-form";
import {
  Check,
  CircleAlert,
  ClipboardList,
  FlaskConical,
  LoaderCircle,
  Plus,
  Trash2,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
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
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@keel/ui/components/tabs";
import { cn } from "@keel/ui/lib/utils";
import { DateValue } from "../admin/common";
import { phases } from "./delivery-api";
import { useQualificationCopy } from "./QualificationCopy";
import {
  newRequestKey,
  QueryMessage,
  Surface,
  useCopy,
  useValidationScope,
  writeHeaders,
} from "./shared";

type Schema = components["schemas"];
type Plan = Schema["LifecycleQualificationPlan"];
type InputPlan = Schema["LifecycleQualificationPlanInput"];
type CheckOption = Schema["LifecycleQualificationCheckOption"];
type Requirement = Schema["LifecycleQualificationRequirement"];
type Profile = Schema["LifecycleProfessionalProfileInput"];
type Kind = Profile["kind"];
type Criterion = Profile["criteria"][number];
type FacilityRule = Schema["LifecycleFacilityCriterion"];
type Preset = Schema["LifecycleQualificationPreset"];
const handoverKinds = [
  "operations",
  "user_acceptance",
  "delivery_documents",
  "management",
] as const;
type Copy = ReturnType<typeof useQualificationCopy>;

const tools = {
  nccl: "NCCL",
  nvbandwidth: "NVBandwidth",
  rdma: "RDMA",
  dcgm: "DCGM",
  hpl: "HPL",
  hpl_mxp: "HPL-MxP",
  fio: "fio",
  workload: "Workload",
  cpu: "CPU",
  memory_bandwidth: "STREAM",
  cuda_functional: "CUDA",
  software_packages: "Software inventory",
  network_failover: "Network failover",
} as const satisfies Record<Kind, string>;

const workspaces: Record<Kind, readonly Profile["workspace"][]> = {
  nccl: ["gpu_communication", "stability"],
  nvbandwidth: ["gpu_communication"],
  rdma: ["network"],
  dcgm: ["baseline", "stability"],
  hpl: ["stability"],
  hpl_mxp: ["stability"],
  fio: ["stability"],
  workload: ["stability"],
  cpu: ["baseline"],
  memory_bandwidth: ["baseline"],
  cuda_functional: ["baseline"],
  software_packages: ["baseline"],
  network_failover: ["network"],
};

const units = {
  node: "singleNode",
  rack: "singleRack",
  multi_node: "manyNodes",
  multi_rack: "manyRacks",
  asset: "singleAsset",
} as const satisfies Record<Profile["unit"], string>;

const collectives = [
  "all_reduce",
  "all_gather",
  "reduce_scatter",
  "all_to_all",
  "broadcast",
  "reduce",
  "send_recv",
] as const;
const transports = ["nvlink", "roce", "ib", "rdma", "socket"] as const;

const metrics: Record<Kind, readonly (readonly [string, string])[]> = {
  nccl: [
    ["bus_bandwidth", "GB/s"],
    ["algorithm_bandwidth", "GB/s"],
    ["latency", "us"],
    ["wrong_elements", "count"],
  ],
  nvbandwidth: [
    ["bandwidth", "GB/s"],
    ["latency", "us"],
    ["latency", "ns"],
  ],
  rdma: [
    ["bandwidth", "Gbit/s"],
    ["message_rate", "Mpps"],
  ],
  dcgm: [["diagnostic_failures", "count"]],
  hpl: [
    ["compute_performance", "GFLOP/s"],
    ["correctness_errors", "count"],
    ["gpu_temperature", "C"],
    ["gpu_power", "W"],
    ["gpu_sm_clock", "MHz"],
    ["gpu_utilization", "%"],
    ["gpu_uncorrected_ecc_errors", "count"],
  ],
  hpl_mxp: [
    ["compute_performance", "GFLOP/s"],
    ["correctness_errors", "count"],
    ["gpu_temperature", "C"],
    ["gpu_power", "W"],
    ["gpu_sm_clock", "MHz"],
    ["gpu_utilization", "%"],
    ["gpu_uncorrected_ecc_errors", "count"],
  ],
  fio: [
    ["read_bandwidth", "MiB/s"],
    ["read_iops", "IOPS"],
    ["io_errors", "count"],
  ],
  workload: [],
  cpu: [["cpu_operations_per_second", "ops/s"]],
  memory_bandwidth: [["memory_bandwidth", "MB/s"]],
  cuda_functional: [["cuda_failures", "count"]],
  software_packages: [["package_mismatches", "count"]],
  network_failover: [
    ["network_failover_interruption_ms", "ms"],
    ["network_failover_lost_packets", "count"],
    ["network_failover_recovery_failures", "count"],
  ],
};
const facilityMetrics = {
  power: [
    ["available_power_kw", "kW", "powerAvailable"],
    ["measured_power_kw", "kW", "powerMeasured"],
    ["feed_a_available", "count", "feedA"],
    ["feed_b_available", "count", "feedB"],
    ["tray_bmc_reachable", "count", "trayBMC"],
    ["tray_power_on", "count", "trayPower"],
    ["power_shelf_online", "count", "shelfOnline"],
    ["power_shelf_redundant", "count", "shelfRedundant"],
    ["pdu_online", "count", "pduOnline"],
    ["pdu_measured_power_kw", "kW", "pduMeasuredPower"],
  ],
  cooling: [
    ["inlet_temp_c", "C", "inletTemp"],
    ["coolant_supply_temp_c", "C", "coolingTemp"],
    ["leak_alarm", "count", "leakAlarm"],
    ["coolant_flow_lpm", "L/min", "coolantFlow"],
    ["coolant_return_temp_c", "C", "coolantReturn"],
    ["cdu_supply_temp_c", "C", "cduSupply"],
    ["cdu_return_temp_c", "C", "cduReturn"],
    ["cdu_flow_lpm", "L/min", "cduFlow"],
  ],
} as const;

const matchRequirement = (a: Requirement, b: Requirement) =>
  a.workspace === b.workspace &&
  a.phase === b.phase &&
  a.check_key === b.check_key;
const optionalNumber = (value: string) =>
  value.trim() === "" ? undefined : Number(value);
const numericValue = (value: unknown): number | "" =>
  typeof value === "number" && Number.isFinite(value) ? value : "";

function usePlanTargets(
  revision: string | undefined,
  enabled: boolean,
  provisionOnly: boolean,
) {
  const scope = useValidationScope();
  return useInfiniteQuery({
    queryKey: [
      ...scope.key,
      "qualification-plan-targets",
      revision,
      provisionOnly,
    ],
    enabled:
      enabled && !!revision && scope.permissions.includes("cmdb.assets.read"),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/assets", {
          signal,
          params: {
            path: { revisionId: revision! },
            query: {
              limit: 100,
              cursor: pageParam,
              provision_targets: provisionOnly,
            },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor,
  });
}

export function QualificationPlanEditor({
  planningRevision,
  onApproved,
}: {
  planningRevision?: string;
  onApproved: () => void;
}) {
  const scope = useValidationScope();
  const canApprove = scope.permissions.includes("validation.signoff");
  const query = useQuery({
    queryKey: [...scope.key, "qualification-plan"],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/validation/delivery/plan", { signal })),
    refetchOnWindowFocus: false,
  });
  if (!query.data)
    return (
      <QueryMessage
        pending={query.isPending}
        error={query.error}
        retry={() => void query.refetch()}
      />
    );
  const activePlan = query.data.plan;
  return (
    <PlanForm
      key={activePlan?.id ?? "new"}
      activePlan={activePlan}
      options={query.data.check_options}
      presets={query.data.presets ?? []}
      canApprove={canApprove}
      planningRevision={planningRevision}
      onApproved={onApproved}
      refresh={() => void query.refetch()}
    />
  );
}

function fromPlan(plan: Plan | undefined): InputPlan {
  return {
    title: plan?.title ?? "",
    requirements: plan?.requirements ?? [],
    profiles: (plan?.profiles ?? []).map(({ id, ...fields }) => {
      void id;
      return fields;
    }),
    facility_criteria: plan?.facility_criteria ?? [],
    handover_kinds: plan?.handover_kinds ?? [],
    previous_plan_id: plan?.id,
  };
}

function freshCriterion(kind: Kind): Criterion {
  const [metric, unit] = metrics[kind][0] ?? ["", ""];
  const zero = [
    "diagnostic_failures",
    "package_mismatches",
    "cuda_failures",
    "io_errors",
    "correctness_errors",
  ].includes(metric);
  return {
    metric,
    unit,
    operator: zero ? "eq" : "gte",
    threshold: zero ? 0 : Number.NaN,
  };
}

function freshProfile(kind: Kind): Profile {
  return {
    label: "",
    workspace: workspaces[kind][0]!,
    kind,
    unit:
      kind === "rdma" || kind === "network_failover" ? "multi_node" : "node",
    required: true,
    configuration:
      kind === "nccl"
        ? { collective: "all_reduce" }
        : kind === "network_failover"
          ? { failover_mode: "bond", duration_seconds: 30 }
          : {},
    criteria: [freshCriterion(kind)],
    target_groups: [],
  };
}

function profileValid(profile: Profile) {
  if (
    !profile.label.trim() ||
    !profile.criteria.length ||
    profile.criteria.some(
      (item) =>
        !item.metric.trim() ||
        !item.unit.trim() ||
        !Number.isFinite(item.threshold),
    )
  )
    return false;
  const groups = profile.target_groups ?? [];
  const requiredGroup =
    profile.required &&
    (profile.kind === "rdma" ||
      profile.unit === "multi_node" ||
      profile.unit === "multi_rack");
  const minimumTargets =
    profile.unit === "multi_node" || profile.unit === "multi_rack" ? 2 : 1;
  const maximumTargets =
    profile.kind === "rdma" || profile.kind === "network_failover"
      ? 2
      : profile.unit === "node" || profile.unit === "asset"
        ? 1
        : 2000;
  if (
    (requiredGroup && groups.length === 0) ||
    groups.some(
      (group) => group.length < minimumTargets || group.length > maximumTargets,
    )
  )
    return false;
  const config = profile.configuration;
  const integer = (value: unknown, min = 1) =>
    typeof value === "number" && Number.isSafeInteger(value) && value >= min;
  if (profile.workspace === "stability" && !integer(config.duration_seconds))
    return false;
  if (profile.kind === "nccl")
    return (
      typeof config.collective === "string" &&
      Array.isArray(config.message_sizes) &&
      config.message_sizes.length > 0 &&
      config.message_sizes.every((item: unknown) => integer(item)) &&
      profile.criteria.some((item) => item.metric !== "wrong_elements") &&
      integer(config.gpus_per_node) &&
      integer(config.iterations) &&
      integer(config.warmup_iterations, 0)
    );
  if (profile.kind === "nvbandwidth")
    return (
      typeof config.test_case === "string" &&
      !!config.test_case.trim() &&
      integer(config.gpus_per_node)
    );
  return true;
}

function PlanForm({
  activePlan,
  options,
  presets,
  canApprove,
  planningRevision,
  onApproved,
  refresh,
}: {
  activePlan?: Plan;
  options: CheckOption[];
  presets: Preset[];
  canApprove: boolean;
  planningRevision?: string;
  onApproved: () => void;
  refresh: () => void;
}) {
  const t = useQualificationCopy();
  const checkLabel = useCopy();
  const scope = useValidationScope();
  const cache = useQueryClient();
  const { control, register, setValue, getValues, handleSubmit } =
    useForm<InputPlan>({
      defaultValues: fromPlan(activePlan),
    });
  const profiles = useFieldArray({ control, name: "profiles" });
  const facilities = useFieldArray({ control, name: "facility_criteria" });
  const requirements = useWatch({ control, name: "requirements" });
  const facilityPolicy = useWatch({ control, name: "facility_criteria" }) ?? [];
  const handovers = useWatch({ control, name: "handover_kinds" }) ?? [];
  const [editing, setEditing] = useState(canApprove && !activePlan);
  const [newTool, setTool] = useState<Kind>("nccl");
  const [checkPhase, setPhase] =
    useState<Schema["LifecycleDeliveryPhase"]>("planning");
  const [snapshot, setSnapshot] = useState<InputPlan>();
  const [inputError, setInputError] = useState(false);
  const request = useRef<{ body: string; key: string }>(undefined);
  const targets = usePlanTargets(
    planningRevision,
    editing && profiles.fields.length > 0,
    true,
  );
  const rackQuery = useQuery({
    queryKey: [...scope.key, "qualification-plan-racks", planningRevision],
    enabled:
      !!planningRevision &&
      facilities.fields.length > 0 &&
      scope.permissions.includes("cmdb.assets.read"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/delivery", {
          signal,
          params: {
            query: {
              scope_type: "project",
              workspace: "facilities",
              phase: "planning",
            },
          },
        }),
      ),
  });
  const racks = (rackQuery.data?.scope_options ?? []).filter(
    (item) => item.type === "rack" && item.id,
  );
  const targetItems = targets.data?.pages.flatMap((page) => page.items) ?? [];
  const publish = useMutation({
    mutationFn: async (body: InputPlan) => {
      const json = JSON.stringify(body);
      if (request.current?.body !== json)
        request.current = { body: json, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/delivery/plan", {
          params: { header: writeHeaders(request.current.key) },
          body,
        }),
      );
    },
    onSuccess: (plan) => {
      request.current = undefined;
      setSnapshot(undefined);
      cache.setQueryData([...scope.key, "qualification-plan"], {
        plan,
        check_options: options,
        presets,
      });
      void cache.invalidateQueries({ queryKey: scope.key });
      onApproved();
    },
  });
  const changeProfile = (index: number, value: Profile) =>
    setValue(`profiles.${index}`, value, { shouldDirty: true });
  const changeFacility = (index: number, value: FacilityRule) =>
    setValue(`facility_criteria.${index}`, value, { shouldDirty: true });
  const updateRequirement = (value: Requirement, checked: boolean) => {
    setValue(
      "requirements",
      checked
        ? [
            ...requirements.filter((item) => !matchRequirement(item, value)),
            value,
          ]
        : requirements.filter((item) => !matchRequirement(item, value)),
      { shouldDirty: true },
    );
    setInputError(false);
  };
  const applyPreset = (preset: Preset) => {
    const current = getValues();
    const additions = preset.input.requirements.filter(
      (item) =>
        !current.requirements.some((req) => matchRequirement(req, item)),
    );
    setValue("requirements", [...current.requirements, ...additions], {
      shouldDirty: true,
    });
    profiles.replace([
      ...current.profiles.filter((item) => item.suite_key !== preset.key),
      ...preset.input.profiles.map((item) => ({
        ...item,
        label:
          tools[item.kind] +
          " · " +
          preset.model_family +
          (item.kind === "nccl" ? " · " + t(units[item.unit]) : ""),
        criteria: item.criteria.length
          ? item.criteria
          : [freshCriterion(item.kind)],
      })),
    ]);
    if (!current.title.trim())
      setValue("title", preset.label, { shouldDirty: true });
    setInputError(false);
  };
  const prepare = handleSubmit((value) => {
    const title = value.title.trim();
    if (
      !title ||
      value.requirements.length === 0 ||
      !value.profiles.every(profileValid) ||
      (value.facility_criteria ?? []).some(
        (item) => !Number.isFinite(item.criterion.threshold),
      )
    ) {
      setInputError(true);
      return;
    }
    publish.reset();
    setInputError(false);
    setSnapshot({ ...value, title });
  });

  return (
    <form className="space-y-4" onSubmit={(event) => void prepare(event)}>
      <Surface>
        <div className="flex flex-wrap items-end justify-between gap-3 px-4 py-4">
          <div className="min-w-0">
            <h2 className="text-base font-semibold">{t("planView")}</h2>
            {activePlan && (
              <p className="mt-1 text-xs text-muted-foreground">
                {t("approved")} ·{" "}
                {t("version", { revision: activePlan.revision })} ·{" "}
                <DateValue value={activePlan.approved_at} />
              </p>
            )}
            {!activePlan && !canApprove && (
              <p className="mt-1 text-sm text-muted-foreground">
                {t("noPlan")}
              </p>
            )}
          </div>
          {canApprove &&
            (editing ? (
              <Button type="submit" size="sm">
                <Check aria-hidden />
                {t("approve")}
              </Button>
            ) : (
              <Button type="button" size="sm" onClick={() => setEditing(true)}>
                {t("editPlan")}
              </Button>
            ))}
        </div>
        <div className="max-w-xl space-y-1.5 border-t px-4 py-3">
          <Label htmlFor="qualification-plan-name">{t("planName")}</Label>
          <Input
            id="qualification-plan-name"
            maxLength={120}
            placeholder={t("planNameHint")}
            {...register("title")}
            readOnly={!editing}
          />
        </div>
        {inputError && (
          <p
            className="flex items-start gap-2 border-t px-4 py-3 text-sm text-destructive"
            role="alert"
          >
            <CircleAlert className="size-4 shrink-0" aria-hidden />
            {t("inputError")} {t("profileValidation")}
          </p>
        )}
      </Surface>

      {editing && presets.length > 0 && (
        <Surface title={t("modelSuites")}>
          <div className="grid gap-px overflow-hidden rounded-b-xl bg-border sm:grid-cols-2 xl:grid-cols-4">
            {presets.map((preset) => (
              <div
                className="flex items-center justify-between gap-3 bg-card px-4 py-3"
                key={preset.key}
              >
                <div>
                  <p className="text-sm font-semibold">{preset.model_family}</p>
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {t("profileCount", { count: preset.input.profiles.length })}
                  </p>
                </div>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  onClick={() => applyPreset(preset)}
                >
                  {t("addPreset")}
                </Button>
              </div>
            ))}
          </div>
        </Surface>
      )}

      <Surface
        title={
          <span className="inline-flex items-center gap-2">
            <ClipboardList className="size-4 text-primary" aria-hidden />
            {t("requirements")}
          </span>
        }
        action={
          <span className="font-mono text-xs text-muted-foreground">
            {t("requirementCount", { count: requirements.length })}
          </span>
        }
      >
        <Tabs
          value={checkPhase}
          onValueChange={(value) => {
            const next = phases.find((phase) => phase === value);
            if (next) setPhase(next);
          }}
          className="gap-3 px-4 pb-4 pt-2"
        >
          <TabsList variant="line">
            {phases.map((phase) => (
              <TabsTrigger key={phase} value={phase}>
                {t(phase)} ·{" "}
                {
                  requirements.filter(
                    (requirement) => requirement.phase === phase,
                  ).length
                }
              </TabsTrigger>
            ))}
          </TabsList>
          {phases.map((phase) => (
            <TabsContent key={phase} value={phase}>
              <div className="grid gap-3 lg:grid-cols-3">
                {(["facilities", "network", "baseline"] as const).map(
                  (workspace) => {
                    const list = options.filter(
                      (item) =>
                        item.workspace === workspace && item.phase === phase,
                    );
                    if (!list.length) return null;
                    return (
                      <section key={workspace} className="rounded-lg border">
                        <h3 className="border-b bg-muted/35 px-3 py-2.5 text-sm font-semibold">
                          {t(workspace)}
                        </h3>
                        <ul className="divide-y">
                          {list.map((item) => (
                            <li key={item.check_key}>
                              <label className="flex items-start gap-2 px-3 py-2.5 text-[13px] hover:bg-muted/40">
                                <Checkbox
                                  className="mt-0.5"
                                  disabled={!editing}
                                  checked={requirements.some((chosen) =>
                                    matchRequirement(chosen, item),
                                  )}
                                  onCheckedChange={(checked) =>
                                    updateRequirement(
                                      {
                                        workspace: item.workspace,
                                        phase: item.phase,
                                        check_key: item.check_key,
                                      },
                                      checked === true,
                                    )
                                  }
                                />
                                <span>
                                  {checkLabel(
                                    "deliveryCheckMap." + item.check_key,
                                    { defaultValue: item.label },
                                  )}
                                </span>
                              </label>
                            </li>
                          ))}
                        </ul>
                      </section>
                    );
                  },
                )}
              </div>
            </TabsContent>
          ))}
        </Tabs>
      </Surface>

      <Surface
        title={
          <span className="inline-flex items-center gap-2">
            <FlaskConical className="size-4 text-primary" aria-hidden />
            {t("protocol")}
          </span>
        }
        action={
          editing && (
            <div className="flex flex-wrap gap-2">
              <OptionSelect
                value={newTool}
                label={t("tool")}
                options={Object.entries(tools) as [Kind, string][]}
                onChange={setTool}
              />
              <Button
                type="button"
                size="sm"
                variant="outline"
                disabled={profiles.fields.length >= 24}
                onClick={() => profiles.append(freshProfile(newTool))}
              >
                <Plus aria-hidden />
                {t("addProtocol")}
              </Button>
            </div>
          )
        }
      >
        {!profiles.fields.length ? (
          <p className="px-4 py-3 text-sm text-muted-foreground">
            {t("profileCount", { count: 0 })}
          </p>
        ) : (
          <div className="divide-y">
            {profiles.fields.map((field, index) => (
              <ProfileCard
                key={field.id}
                control={control}
                index={index}
                editable={editing}
                setProfile={(value) => changeProfile(index, value)}
                onRemove={() => profiles.remove(index)}
                targets={targetItems}
                targetMore={targets.hasNextPage}
                loading={targets.isPending && targets.isEnabled}
                fetching={targets.isFetchingNextPage}
                targetError={targets.error}
                loadTargets={() => void targets.fetchNextPage()}
              />
            ))}
          </div>
        )}
      </Surface>

      <Surface title={t("handover")}>
        <div className="flex flex-wrap gap-4 px-4 py-3">
          {handoverKinds.map((kind) => (
            <label
              className="inline-flex items-center gap-2 text-sm"
              key={kind}
            >
              <Checkbox
                disabled={!editing}
                checked={handovers.includes(kind)}
                onCheckedChange={(checked) =>
                  setValue(
                    "handover_kinds",
                    checked
                      ? [...handovers, kind]
                      : handovers.filter((value) => value !== kind),
                    { shouldDirty: true },
                  )
                }
              />
              {t(kind)}
            </label>
          ))}
        </div>
      </Surface>

      <Surface
        title={t("facility")}
        action={
          editing && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() =>
                facilities.append({
                  system: "power",
                  criterion: {
                    metric: "available_power_kw",
                    unit: "kW",
                    operator: "gte",
                    threshold: Number.NaN,
                  },
                })
              }
            >
              <Plus aria-hidden />
              {t("addFacility")}
            </Button>
          )
        }
      >
        {!facilities.fields.length ? (
          <p className="px-4 py-3 text-sm text-muted-foreground">
            {t("facilityCount", { count: 0 })}
          </p>
        ) : (
          <div className="divide-y">
            {facilities.fields.map((field, index) => {
              const item = facilityPolicy[index];
              if (!item) return null;
              const choices = facilityMetrics[item.system];
              const currentRack = racks.find(
                (rack) => rack.id === item.rack_id,
              );
              const rackChoices: [string, string][] = [
                ["all", t("allRacks")],
                ...racks.map((rack): [string, string] => [
                  rack.id!,
                  rack.label ?? rack.id!,
                ]),
              ];
              if (item.rack_id && !currentRack)
                rackChoices.push([item.rack_id, item.rack_id]);
              return (
                <div
                  className="grid gap-3 px-4 py-3 md:grid-cols-[8rem_1fr_1fr_5rem_8rem_auto]"
                  key={field.id}
                >
                  <EditorField label={t("facilityType")}>
                    <OptionSelect
                      disabled={!editing}
                      label={t("facilityType")}
                      options={[
                        ["power", t("power")],
                        ["cooling", t("cooling")],
                      ]}
                      value={item.system}
                      onChange={(system: FacilityRule["system"]) => {
                        const [metric, unit] = facilityMetrics[system][0];
                        changeFacility(index, {
                          ...item,
                          system,
                          criterion: { ...item.criterion, metric, unit },
                        });
                      }}
                    />
                  </EditorField>
                  <EditorField label={t("rack")}>
                    <OptionSelect
                      disabled={!editing}
                      value={item.rack_id ?? "all"}
                      label={t("rack")}
                      options={rackChoices}
                      onChange={(id) =>
                        changeFacility(index, {
                          ...item,
                          rack_id: id === "all" ? undefined : id,
                        })
                      }
                    />
                  </EditorField>
                  <EditorField label={t("metric")}>
                    <OptionSelect
                      disabled={!editing}
                      label={t("metric")}
                      value={item.criterion.metric}
                      options={choices.map(([metric, unit, label]) => [
                        metric,
                        t(label) + " · " + unit,
                      ])}
                      onChange={(metric) => {
                        const match = choices.find(([key]) => key === metric);
                        if (match)
                          changeFacility(index, {
                            ...item,
                            criterion: {
                              ...item.criterion,
                              metric,
                              unit: match[1],
                            },
                          });
                      }}
                    />
                  </EditorField>
                  <EditorField label={t("operator")}>
                    <Operator
                      value={item.criterion.operator}
                      disabled={!editing}
                      onChange={(operator) =>
                        changeFacility(index, {
                          ...item,
                          criterion: { ...item.criterion, operator },
                        })
                      }
                    />
                  </EditorField>
                  <EditorField
                    label={t("threshold") + " · " + item.criterion.unit}
                  >
                    <NumberControl
                      aria-label={t("threshold")}
                      readOnly={!editing}
                      value={item.criterion.threshold}
                      update={(threshold) =>
                        changeFacility(index, {
                          ...item,
                          criterion: {
                            ...item.criterion,
                            threshold: threshold ?? Number.NaN,
                          },
                        })
                      }
                    />
                  </EditorField>
                  {editing && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="self-end"
                      aria-label={t("removeFacility")}
                      title={t("removeFacility")}
                      onClick={() => facilities.remove(index)}
                    >
                      <Trash2 aria-hidden />
                    </Button>
                  )}
                </div>
              );
            })}
          </div>
        )}
        {rackQuery.error && (
          <QueryMessage
            error={rackQuery.error}
            retry={() => void rackQuery.refetch()}
          />
        )}
      </Surface>

      <Dialog
        open={!!snapshot}
        onOpenChange={(open) => {
          if (!open && !publish.isPending) setSnapshot(undefined);
        }}
      >
        {snapshot && (
          <DialogContent>
            <DialogHeader>
              <DialogTitle>{t("approve")}</DialogTitle>
              <DialogDescription>{t("planConfirm")}</DialogDescription>
            </DialogHeader>
            <div className="rounded-lg border bg-muted/25 px-4 py-3 text-sm">
              <p className="font-medium">{snapshot.title}</p>
              <p className="mt-1 text-xs text-muted-foreground">
                {t("requirementCount", { count: snapshot.requirements.length })}{" "}
                · {t("profileCount", { count: snapshot.profiles.length })} ·{" "}
                {t("facilityCount", {
                  count: snapshot.facility_criteria?.length ?? 0,
                })}
              </p>
            </div>
            <QueryMessage
              error={publish.error}
              retry={() => {
                setSnapshot(undefined);
                refresh();
              }}
            />
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                disabled={publish.isPending}
                onClick={() => setSnapshot(undefined)}
              >
                {t("close")}
              </Button>
              <Button
                type="button"
                disabled={publish.isPending}
                onClick={() => publish.mutate(snapshot)}
              >
                {publish.isPending && (
                  <LoaderCircle className="animate-spin" aria-hidden />
                )}
                {t("approve")}
              </Button>
            </DialogFooter>
          </DialogContent>
        )}
      </Dialog>
    </form>
  );
}

function EditorField({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <label className="grid min-w-0 gap-1.5 text-xs font-medium text-muted-foreground">
      <span>{label}</span>
      {children}
    </label>
  );
}

function OptionSelect<T extends string>({
  options,
  value,
  disabled,
  label,
  onChange,
}: {
  options: readonly (readonly [T, string])[];
  value: T;
  disabled?: boolean;
  label: string;
  onChange: (value: T) => void;
}) {
  return (
    <Select
      value={value}
      disabled={disabled}
      onValueChange={(next) => {
        const option = options.find(([key]) => key === next);
        if (option) onChange(option[0]);
      }}
    >
      <SelectTrigger aria-label={label} className="w-full" size="sm">
        <SelectValue placeholder={label} />
      </SelectTrigger>
      <SelectContent>
        {options.map(([key, text]) => (
          <SelectItem key={key} value={key}>
            {text}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function NumberControl({
  value,
  update,
  min,
  max,
  step = "any",
  ...props
}: Omit<React.ComponentProps<typeof Input>, "value" | "onChange" | "type"> & {
  value: unknown;
  update: (value: number | undefined) => void;
}) {
  return (
    <Input
      {...props}
      type="number"
      min={min}
      max={max}
      step={step}
      value={numericValue(value)}
      onChange={(event) => update(optionalNumber(event.target.value))}
      className="h-8 w-full font-mono tabular-nums"
    />
  );
}

function Operator({
  value,
  disabled,
  onChange,
}: {
  value: Criterion["operator"];
  disabled?: boolean;
  onChange: (value: Criterion["operator"]) => void;
}) {
  const t = useQualificationCopy();
  return (
    <OptionSelect
      options={[
        ["gte", "≥"],
        ["lte", "≤"],
        ["eq", "="],
      ]}
      label={t("operator")}
      value={value}
      disabled={disabled}
      onChange={onChange}
    />
  );
}

type PlanTarget = Schema["CmdbRevisionAssetPage"]["items"][number];

function allowedUnits(
  kind: Kind,
  workspace: Profile["workspace"],
): Profile["unit"][] {
  if (kind === "rdma" || kind === "network_failover") return ["multi_node"];
  if (workspace === "baseline") return ["node", "asset"];
  if (kind === "nccl" || kind === "nvbandwidth")
    return ["node", "rack", "multi_node", "multi_rack"];
  return ["node", "rack", "multi_node", "multi_rack", "asset"];
}

type TargetSource = {
  targets: PlanTarget[];
  targetMore: boolean;
  loading: boolean;
  fetching: boolean;
  targetError: unknown;
  loadTargets: () => void;
};

function ProfileCard({
  control,
  index,
  editable,
  setProfile,
  onRemove,
  ...targetSource
}: TargetSource & {
  control: Control<InputPlan>;
  index: number;
  editable: boolean;
  setProfile: (value: Profile) => void;
  onRemove: () => void;
}) {
  const t = useQualificationCopy();
  const profile = useWatch({ control, name: `profiles.${index}` });
  const [opened, setOpened] = useState<number>();
  const [search, setSearch] = useState("");
  if (!profile) return null;
  const groups = profile.target_groups ?? [];
  const groupRequired =
    profile.required &&
    (profile.unit === "multi_node" || profile.unit === "multi_rack");
  const updateGroup = (index: number, members: string[]) =>
    setProfile({
      ...profile,
      target_groups: groups.map((group, position) =>
        position === index ? members : group,
      ),
    });
  const updateCriterion = (index: number, value: Criterion) =>
    setProfile({
      ...profile,
      criteria: profile.criteria.map((item, position) =>
        position === index ? value : item,
      ),
    });

  return (
    <article className="space-y-4 px-4 py-4">
      <div className="flex items-center justify-between">
        <h3 className="flex items-center gap-2 text-sm font-semibold">
          <FlaskConical className="size-4 text-primary" aria-hidden />
          {tools[profile.kind]}
        </h3>
        {editable && (
          <Button
            type="button"
            size="icon"
            variant="ghost"
            aria-label={t("removeProtocol")}
            title={t("removeProtocol")}
            onClick={onRemove}
          >
            <Trash2 aria-hidden />
          </Button>
        )}
      </div>
      <div className="grid gap-3 md:grid-cols-[minmax(12rem,1fr)_12rem_10rem_auto]">
        <EditorField label={t("protocolName")}>
          <Input
            className="h-8"
            maxLength={120}
            value={profile.label}
            readOnly={!editable}
            onChange={(event) =>
              setProfile({ ...profile, label: event.target.value })
            }
          />
        </EditorField>
        <EditorField label={t("workspace")}>
          <OptionSelect
            label={t("workspace")}
            disabled={!editable || workspaces[profile.kind].length === 1}
            value={profile.workspace}
            options={workspaces[profile.kind].map((key) => [key, t(key)])}
            onChange={(workspace) => {
              const available = allowedUnits(profile.kind, workspace);
              setProfile({
                ...profile,
                workspace,
                unit: available.includes(profile.unit)
                  ? profile.unit
                  : available[0]!,
              });
            }}
          />
        </EditorField>
        <EditorField label={t("unit")}>
          <OptionSelect
            label={t("unit")}
            disabled={!editable || profile.kind === "rdma"}
            value={profile.unit}
            options={allowedUnits(profile.kind, profile.workspace).map(
              (key) => [key, t(units[key])],
            )}
            onChange={(unit) => setProfile({ ...profile, unit })}
          />
        </EditorField>
        <label className="flex items-center gap-2 self-end pb-2 text-xs font-medium">
          <Checkbox
            checked={profile.required}
            disabled={!editable}
            onCheckedChange={(checked) =>
              setProfile({ ...profile, required: checked === true })
            }
          />
          {t("isRequired")}
        </label>
      </div>
      <div className="rounded-lg border bg-muted/20 p-3">
        <h4 className="mb-2.5 text-sm font-medium">
          {t("protocolConfiguration")}
        </h4>
        <ConfigFields
          profile={profile}
          editable={editable}
          setConfiguration={(configuration) =>
            setProfile({ ...profile, configuration })
          }
        />
      </div>
      <div>
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
          <h4 className="text-sm font-medium">{t("criteria")}</h4>
          {editable && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={profile.criteria.length >= 128}
              onClick={() =>
                setProfile({
                  ...profile,
                  criteria: [...profile.criteria, freshCriterion(profile.kind)],
                })
              }
            >
              <Plus aria-hidden />
              {t("addCriterion")}
            </Button>
          )}
        </div>
        <div className="divide-y rounded-lg border px-3">
          {profile.criteria.map((criterion, index) => (
            <CriterionEditor
              key={index}
              criterion={criterion}
              profile={profile}
              editable={editable}
              update={(value) => updateCriterion(index, value)}
              remove={
                profile.criteria.length > 1
                  ? () =>
                      setProfile({
                        ...profile,
                        criteria: profile.criteria.filter(
                          (_, position) => position !== index,
                        ),
                      })
                  : undefined
              }
            />
          ))}
        </div>
      </div>
      {(editable || groups.length > 0) && (
        <div>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <h4 className="text-sm font-medium">{t("groups")}</h4>
              <span
                className={cn(
                  "text-xs",
                  groupRequired && groups.length === 0
                    ? "text-warning"
                    : "text-muted-foreground",
                )}
              >
                {t(groupRequired ? "groupsRequired" : "groupCount", {
                  count: groups.length,
                })}
              </span>
            </div>
            {editable && (
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => {
                  setProfile({ ...profile, target_groups: [...groups, []] });
                  setOpened(groups.length);
                  setSearch("");
                }}
              >
                <Plus aria-hidden />
                {t("addGroup")}
              </Button>
            )}
          </div>
          {groups.length > 0 && (
            <div className="mt-2 divide-y rounded-lg border">
              {groups.map((members, position) => (
                <div key={position}>
                  <div className="flex items-center justify-between gap-2 px-3 py-1.5">
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      aria-expanded={opened === position}
                      onClick={() => {
                        setOpened(opened === position ? undefined : position);
                        setSearch("");
                      }}
                    >
                      {t("group", { index: position + 1 })} ·{" "}
                      <span className="text-muted-foreground">
                        {t("targetsSelected", { count: members.length })}
                      </span>
                    </Button>
                    {editable && (
                      <Button
                        type="button"
                        size="icon"
                        variant="ghost"
                        aria-label={t("removeGroup")}
                        title={t("removeGroup")}
                        onClick={() => {
                          setProfile({
                            ...profile,
                            target_groups: groups.filter(
                              (_, index) => index !== position,
                            ),
                          });
                          setOpened(undefined);
                        }}
                      >
                        <Trash2 aria-hidden />
                      </Button>
                    )}
                  </div>
                  {opened === position && (
                    <TargetGroup
                      source={targetSource}
                      members={members}
                      search={search}
                      onSearch={setSearch}
                      editable={editable}
                      update={(ids) => updateGroup(position, ids)}
                      kind={profile.kind}
                      max={
                        profile.kind === "rdma"
                          ? 2
                          : profile.unit === "node" || profile.unit === "asset"
                            ? 1
                            : 2000
                      }
                    />
                  )}
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </article>
  );
}

function ConfigFields({
  profile,
  editable,
  setConfiguration,
}: {
  profile: Profile;
  editable: boolean;
  setConfiguration: (configuration: Profile["configuration"]) => void;
}) {
  const t = useQualificationCopy();
  const config = profile.configuration;
  const [sizes, setSizes] = useState(() =>
    Array.isArray(config.message_sizes) ? config.message_sizes.join(", ") : "",
  );
  const update = (key: string, value: unknown) => {
    const changed = { ...config };
    if (value === undefined || value === "") delete changed[key];
    else changed[key] = value;
    setConfiguration(changed);
  };
  const numeric = (
    key: string,
    label: Parameters<Copy>[0],
    options: { min?: number; max?: number; required?: boolean } = {},
  ) => (
    <EditorField
      key={key}
      label={t(label) + (editable && options.required ? " *" : "")}
    >
      <NumberControl
        aria-label={t(label)}
        readOnly={!editable}
        value={config[key]}
        min={options.min ?? 1}
        max={options.max}
        step={1}
        update={(value) => update(key, value)}
      />
    </EditorField>
  );
  const stringField = (
    key: string,
    label: Parameters<Copy>[0],
    placeholder?: string,
  ) => (
    <EditorField label={t(label)}>
      <Input
        className="h-8"
        value={typeof config[key] === "string" ? config[key] : ""}
        readOnly={!editable}
        onChange={(event) => update(key, event.target.value)}
        placeholder={placeholder}
      />
    </EditorField>
  );
  const stability = profile.workspace === "stability";

  return (
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
      {profile.kind === "nccl" && (
        <>
          <EditorField label={t("collective")}>
            <OptionSelect
              label={t("collective")}
              disabled={!editable}
              value={String(config.collective ?? "")}
              options={collectives.map((item) => [item, item])}
              onChange={(value) => update("collective", value)}
            />
          </EditorField>
          <EditorField label={t("sizes") + (editable ? " *" : "")}>
            <Input
              className="h-8 font-mono"
              value={sizes}
              readOnly={!editable}
              onChange={(event) => {
                const value = event.target.value;
                setSizes(value);
                update(
                  "message_sizes",
                  value.trim()
                    ? [
                        ...new Set(
                          value
                            .trim()
                            .split(/[,，;；\s]+/)
                            .filter(Boolean)
                            .map(Number),
                        ),
                      ].sort((a, b) => a - b)
                    : undefined,
                );
              }}
              placeholder="1024, 1048576, 67108864"
            />
          </EditorField>
          {numeric("iterations", "iterations", { max: 100000, required: true })}
          {numeric("warmup_iterations", "warmup", {
            min: 0,
            max: 100000,
            required: true,
          })}
        </>
      )}
      {profile.kind === "nvbandwidth" &&
        stringField(
          "test_case",
          "testCase",
          "device_to_device_memcpy_write_ce",
        )}
      {(profile.kind === "nccl" ||
        profile.kind === "nvbandwidth" ||
        profile.kind === "hpl" ||
        profile.kind === "hpl_mxp") &&
        numeric("gpus_per_node", "gpuPerNode", {
          max: 128,
          required: profile.kind === "nccl" || profile.kind === "nvbandwidth",
        })}
      {(profile.kind === "nccl" || profile.kind === "nvbandwidth") && (
        <EditorField label={t("transport")}>
          <OptionSelect
            label={t("transport")}
            disabled={!editable}
            value={String(config.transport ?? "unset")}
            options={[
              ["unset", "—"],
              ...(profile.kind === "nvbandwidth" ? ["nvlink"] : transports).map(
                (item): [string, string] => [item, item === "roce" ? "RoCEv2" : item],
              ),
            ]}
            onChange={(value) =>
              update("transport", value === "unset" ? undefined : value)
            }
          />
        </EditorField>
      )}
      {(stability ||
        profile.kind === "rdma" ||
        profile.kind === "cpu" ||
        profile.kind === "network_failover") &&
        numeric("duration_seconds", "duration", {
          max: 86400,
          required: stability,
        })}
      {(stability || profile.kind === "nccl") &&
        numeric("min_duration_seconds", "minimumDuration", { max: 86400 })}
      {profile.kind === "rdma" && numeric("message_size", "size")}
      {profile.kind === "network_failover" && (
        <EditorField label={t("failoverMode")}>
          <OptionSelect
            disabled={!editable}
            label={t("failoverMode")}
            value={
              config.failover_mode === "redundant_path"
                ? "redundant_path"
                : "bond"
            }
            options={[
              ["bond", t("failoverBond")],
              ["redundant_path", t("failoverRedundantPath")],
            ]}
            onChange={(value) => update("failover_mode", value)}
          />
        </EditorField>
      )}
      {profile.kind === "cpu" && numeric("threads", "cpuThreads")}
      {profile.kind === "software_packages" && (
        <EditorField label={t("packageManifest")}>
          <textarea
            className="min-h-20 w-full rounded-md border bg-background px-2 py-1 font-mono text-xs"
            defaultValue={Object.entries(config.packages ?? {})
              .map(([name, version]) => name + "=" + String(version))
              .join("\n")}
            placeholder={t("packageExample")}
            readOnly={!editable}
            onChange={(event) =>
              update(
                "packages",
                Object.fromEntries(
                  event.target.value.split("\n").flatMap((line) => {
                    const separator = line.indexOf("=");
                    return separator > 0 && line.slice(separator + 1).trim()
                      ? [
                          [
                            line.slice(0, separator).trim(),
                            line.slice(separator + 1).trim(),
                          ],
                        ]
                      : [];
                  }),
                ),
              )
            }
          />
        </EditorField>
      )}
      {profile.kind === "dcgm" &&
        numeric("diagnostic_level", "diagnostic", { min: 1, max: 4 })}
      {stability &&
        numeric("sample_interval_seconds", "interval", { max: 300 })}
      {stability && numeric("min_samples", "samples")}
      {stability && numeric("max_sample_gap_seconds", "gap", { max: 86400 })}
      {stringField("tool_version", "toolVersion")}
    </div>
  );
}

function CriterionEditor({
  criterion,
  profile,
  editable,
  update,
  remove,
}: {
  criterion: Criterion;
  profile: Profile;
  editable: boolean;
  update: (criterion: Criterion) => void;
  remove?: () => void;
}) {
  const t = useQualificationCopy();
  const available = metrics[profile.kind];
  const current = `${criterion.metric}|${criterion.unit}`;
  const metricOptions = available.map(([metric, unit]): [string, string] => [
    `${metric}|${unit}`,
    `${metric.replaceAll("_", " ")} · ${unit}`,
  ]);
  if (current !== "|" && !metricOptions.some(([key]) => key === current))
    metricOptions.push([current, `${criterion.metric} · ${criterion.unit}`]);
  const modes =
    profile.kind === "nccl"
      ? ([
          ["in_place", t("inplace")],
          ["out_of_place", t("outplace")],
        ] as const)
      : profile.kind === "rdma"
        ? ([["average", t("average")]] as const)
        : profile.kind === "nvbandwidth" &&
            typeof profile.configuration.test_case === "string" &&
            profile.configuration.test_case
          ? [
              [
                profile.configuration.test_case,
                profile.configuration.test_case,
              ] as const,
            ]
          : [];
  const sizeOptions = (
    Array.isArray(profile.configuration.message_sizes)
      ? profile.configuration.message_sizes
      : []
  ).filter(
    (size): size is number => typeof size === "number" && Number.isFinite(size),
  );
  const zero = (metric: string) =>
    profile.kind !== "workload" &&
    [
      "wrong_elements",
      "correctness_errors",
      "io_errors",
      "diagnostic_failures",
    ].includes(metric);
  return (
    <div className="grid items-end gap-2 py-2.5 sm:grid-cols-[minmax(9rem,1fr)_repeat(auto-fit,6rem)]">
      {profile.kind === "workload" ? (
        <>
          <EditorField label={t("metric")}>
            <Input
              className="h-8 font-mono"
              value={criterion.metric}
              readOnly={!editable}
              onChange={(event) =>
                update({ ...criterion, metric: event.target.value })
              }
            />
          </EditorField>
          <EditorField label={t("metricUnit")}>
            <Input
              className="h-8 font-mono"
              value={criterion.unit}
              readOnly={!editable}
              onChange={(event) =>
                update({ ...criterion, unit: event.target.value })
              }
            />
          </EditorField>
        </>
      ) : (
        <EditorField label={t("metric")}>
          <OptionSelect
            label={t("metric")}
            disabled={!editable}
            value={current}
            options={metricOptions}
            onChange={(selected) => {
              const option = available.find(
                ([metric, unit]) => `${metric}|${unit}` === selected,
              );
              if (option)
                update({
                  ...criterion,
                  metric: option[0],
                  unit: option[1],
                  ...(zero(option[0]) ? { operator: "eq", threshold: 0 } : {}),
                });
            }}
          />
        </EditorField>
      )}
      <EditorField label={t("operator")}>
        <Operator
          disabled={!editable || zero(criterion.metric)}
          value={criterion.operator}
          onChange={(operator) => update({ ...criterion, operator })}
        />
      </EditorField>
      <EditorField label={t("threshold")}>
        <NumberControl
          aria-label={t("threshold")}
          readOnly={!editable || zero(criterion.metric)}
          value={criterion.threshold}
          update={(value) =>
            update({ ...criterion, threshold: value ?? Number.NaN })
          }
        />
      </EditorField>
      {profile.kind === "nccl" && (
        <EditorField label={t("size")}>
          <OptionSelect
            label={t("size")}
            disabled={!editable}
            value={criterion.size_bytes?.toString() ?? "all"}
            options={[
              ["all", t("allSizes")],
              ...[
                ...new Set([
                  ...sizeOptions,
                  ...(criterion.size_bytes === undefined
                    ? []
                    : [criterion.size_bytes]),
                ]),
              ].map((size): [string, string] => [String(size), String(size)]),
            ]}
            onChange={(size) =>
              update({
                ...criterion,
                size_bytes: size === "all" ? undefined : Number(size),
              })
            }
          />
        </EditorField>
      )}
      {(modes.length > 0 || criterion.mode) && (
        <EditorField label={t("mode")}>
          <OptionSelect
            label={t("mode")}
            disabled={!editable}
            value={criterion.mode ?? "any"}
            options={[
              ["any", t("allModes")],
              ...modes,
              ...(criterion.mode &&
              !modes.some(([key]) => key === criterion.mode)
                ? [[criterion.mode, criterion.mode] as const]
                : []),
            ]}
            onChange={(mode) =>
              update({ ...criterion, mode: mode === "any" ? undefined : mode })
            }
          />
        </EditorField>
      )}
      {editable && remove && (
        <Button
          type="button"
          size="icon"
          variant="ghost"
          aria-label={t("removeCriterion")}
          title={t("removeCriterion")}
          onClick={remove}
        >
          <Trash2 aria-hidden />
        </Button>
      )}
    </div>
  );
}

function TargetGroup({
  source,
  members,
  search,
  onSearch,
  editable,
  update,
  max,
  kind,
}: {
  source: TargetSource;
  members: string[];
  search: string;
  onSearch: (search: string) => void;
  editable: boolean;
  update: (members: string[]) => void;
  max: number;
  kind: Kind;
}) {
  const t = useQualificationCopy();
  const labels = new Map(
    source.targets.map((item) => [
      item.asset_id,
      item.display_name || item.asset_id,
    ]),
  );
  const query = search.trim().toLocaleLowerCase();
  const gpu = kind === "nccl" || kind === "dcgm" || kind === "nvbandwidth";
  const eligible = source.targets.filter(
    (target) =>
      !gpu ||
      target.asset_type === "compute_tray" ||
      (target.provision_expected_gpu_count ?? 0) > 0,
  );
  const available = eligible.filter(
    (target) =>
      !members.includes(target.asset_id) &&
      (!query ||
        [
          target.display_name,
          target.asset_id,
          target.primary_serial,
          ...(target.locations?.map((location) => location.rack_name) ?? []),
        ].some((value) => value?.toLocaleLowerCase().includes(query))),
  );
  return (
    <div className="space-y-2 border-t bg-muted/25 px-3 py-2.5">
      {!!members.length && (
        <div className="flex max-h-32 flex-wrap gap-1.5 overflow-auto">
          {members.map((id) =>
            editable ? (
              <Button
                type="button"
                key={id}
                size="xs"
                variant="outline"
                title={id}
                aria-label={t("removeTarget", { target: labels.get(id) ?? id })}
                onClick={() =>
                  update(members.filter((member) => member !== id))
                }
              >
                {labels.get(id) ?? id} <span aria-hidden>×</span>
              </Button>
            ) : (
              <span
                className="rounded border bg-card px-2 py-1 text-xs"
                key={id}
                title={id}
              >
                {labels.get(id) ?? id}
              </span>
            ),
          )}
        </div>
      )}
      {editable && (
        <>
          <div className="flex flex-wrap gap-2">
            <Input
              className="h-8 min-w-40 flex-1"
              aria-label={t("searchTargets")}
              value={search}
              onChange={(event) => onSearch(event.target.value)}
              placeholder={t("searchTargets")}
            />
            {available.length > 1 &&
              members.length + available.length <= max && (
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    update([
                      ...members,
                      ...available.map((target) => target.asset_id),
                    ])
                  }
                >
                  {t("addVisibleTargets", { count: available.length })}
                </Button>
              )}
          </div>
          <QueryMessage
            pending={source.loading}
            error={source.targetError}
            retry={source.loadTargets}
          />
          {!source.loading && !eligible.length && !source.targetError && (
            <p className="text-xs text-muted-foreground">{t("noTargets")}</p>
          )}
          {!!available.length && (
            <ul className="max-h-40 divide-y overflow-auto rounded-md border bg-card">
              {available.map((target) => (
                <li
                  key={target.asset_id}
                  className="flex min-w-0 items-center justify-between px-2.5 py-1 text-xs hover:bg-muted/35"
                >
                  <div className="min-w-0">
                    <div title={target.asset_id} className="truncate">
                      {target.display_name || target.asset_id}
                    </div>
                    {!!target.locations?.length && (
                      <div className="truncate text-muted-foreground">
                        {[
                          ...new Set(
                            target.locations.map(
                              (location) => location.rack_name,
                            ),
                          ),
                        ].join(" · ")}
                      </div>
                    )}
                  </div>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    disabled={members.length >= max}
                    aria-label={t("addTarget", {
                      target: target.display_name || target.asset_id,
                    })}
                    onClick={() => update([...members, target.asset_id])}
                  >
                    <Plus aria-hidden />
                  </Button>
                </li>
              ))}
            </ul>
          )}
          {source.targetMore && (
            <Button
              type="button"
              size="sm"
              variant="outline"
              disabled={source.fetching}
              onClick={source.loadTargets}
            >
              {source.fetching && (
                <LoaderCircle className="animate-spin" aria-hidden />
              )}
              {t("loadTargets")}
            </Button>
          )}
        </>
      )}
    </div>
  );
}
