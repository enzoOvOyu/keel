import { useState, type ComponentProps, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Cable,
  Check,
  Cpu,
  Database,
  Network,
  Server,
  Waypoints,
  type LucideIcon,
} from "lucide-react";
import { Choice, Field, PlanningChoices } from "./InteractiveFields";
import {
  ExternalHandoffs,
  StorageRequirements,
  siteInputAnchor,
} from "./SitePlanningInputs";

import {
  CustomerPlanningNotes,
  EngineeringConstraints,
  requirementFor,
  setRequirement,
  type NetworkRequirement,
} from "./EngineeringConstraints";
import { RoomSettingsSheet } from "./RoomSettingsSheet";
import { NetworkPortCapabilities } from "./NetworkPortCapabilities";
import { NetworkIntentCanvas } from "./NetworkIntentCanvas";
import {
  deviceCount,
  computeReferences,
  networkDemand,
  networkGroupLabel,
  storageMode,
  storageSolutions,
  storageTransports,
  type NetworkArea,
} from "./network-demand";
import { SheetClose } from "@keel/ui/components/sheet";
import { planningHeaders } from "./interactive-api";
import { useEngineering } from "../project/context";
import type { PlanningInputTarget } from "./planning-review-findings";

type InputModel = components["schemas"]["KickoffInteractiveInput"];
type PreviewInput = components["schemas"]["KickoffNetworkPreviewInput"];
export function hasStorageDemand(value: InputModel) {
  return (
    !!value.site_constraints?.storage_groups?.some(
      (group) => group.mode !== "none",
    ) ||
    value.device_groups.some(
      (g) =>
        ["storage", "storage_appliance"].includes(g.asset_type) ||
        g.purpose === "storage" ||
        g.role === "storage_server" ||
        g.role === "storage_switch",
    )
  );
}
function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
export function NetworkPlanningInputs({
  value,
  patterns,
  references,
  computeModels,
  effectiveSolution,
  review,
  opticProfiles,
  change: updateInput,
  focus,
  disabled,
}: {
  value: InputModel;
  patterns?: components["schemas"]["KickoffEngineeringPattern"][];
  references?: components["schemas"]["KickoffEngineeringReference"][];
  computeModels?: components["schemas"]["CmdbModelRevision"][];
  effectiveSolution?: components["schemas"]["KickoffPlanningSolution"];
  review?: components["schemas"]["KickoffDeviceDemandCheck"];
  opticProfiles?: components["schemas"]["KickoffDeviceDemandCheck"]["optic_profiles"];
  change: (value: InputModel) => void;
  focus?: PlanningInputTarget;
  disabled: boolean;
}) {
  const w = useWords();
  const [showOptics, setShowOptics] = useState(() => focus?.focus === "cabling" && !!focus.subject);
  const groupKeys = [
    ...new Set(value.device_groups.map((g) => g.network_group ?? "")),
  ];
  const requirementFocus =
    focus?.focus === "site"
      ? focus.subject?.match(/^network_requirements:([^:]+):(.*)$/)
      : undefined;
  const [requestedGroup, setGroup] = useState(requirementFocus?.[2] ?? "");
  const activeGroup = groupKeys.includes(requestedGroup)
    ? requestedGroup
    : (groupKeys[0] ?? "");
  const selectedRequirement = requirementFor(value, activeGroup, "compute");
  const hasScopedArchitecture = !!(
    selectedRequirement.compute_technology ||
    selectedRequirement.compute_reference ||
    selectedRequirement.compute_pattern
  );
  const selectedTechnology =
    selectedRequirement.compute_technology ??
    (hasScopedArchitecture ? "recommend" : value.network_technology);
  const selectedPatternId =
    selectedRequirement.compute_pattern ??
    (hasScopedArchitecture ? undefined : value.compute_pattern);
  const checkedCompute = review?.compute_networks?.find(
    (item) => item.network_group === activeGroup,
  );
  const effective = review ?? effectiveSolution;
  const effectiveCompute = effective?.compute_networks?.find(
    (item) => item.network_group === activeGroup,
  );
  const effectiveRequirement = (plane: NetworkRequirement["plane"]) =>
    effective?.effective_network_requirements?.find(
      (item) => item.network_group === activeGroup && item.plane === plane,
    );
  const demand = networkDemand(
    value.device_groups.filter((g) => (g.network_group ?? "") === activeGroup),
  );
  const projectDemand = networkDemand(value.device_groups);
  const allowInfiniBand = !demand.compute.some(
    (group) => group.platform === "b300",
  );
  const scopeReferences = computeReferences(
    demand.compute,
    references ?? [],
    computeModels ?? [],
    selectedPatternId,
  );
  const modelIdsByRevision = new Map(
    computeModels?.map((model) => [model.model_revision_id, model.model_id]),
  );
  const scopedReferences = (references ?? []).filter(
    (candidate) =>
      demand.compute.length > 0 &&
      demand.compute.every((group) => {
        const modelId = modelIdsByRevision.get(group.model_revision_id ?? "");
        return (
          modelId != null &&
          candidate.form_factor === group.asset_type &&
          candidate.platforms.includes(group.platform ?? "") &&
          (candidate.preferred_model_ids?.includes(modelId) ||
            (!candidate.preferred_model_ids?.length &&
              !references?.some((ref) =>
                ref.preferred_model_ids?.includes(modelId),
              )))
        );
      }),
  );
  const activeReference =
    selectedRequirement.compute_reference ?? effectiveCompute?.reference_id;
  const reference = activeReference
    ? references?.find((item) => item.reference_id === activeReference)
    : scopeReferences.length === 1 &&
        scopedReferences.some(
          (candidate) =>
            candidate.reference_id ===
            scopeReferences[0].reference.reference_id,
        )
      ? scopeReferences[0].reference
      : undefined;
  const referencePattern = [
    reference?.recommended_compute_pattern,
    ...(reference?.pattern_ids ?? []),
  ].find((id) =>
    patterns?.some(
      (pattern) =>
        pattern.pattern_id === id &&
        pattern.network_plane === "compute" &&
        (selectedTechnology === "recommend" ||
          pattern.technologies.includes(selectedTechnology) ||
          (selectedTechnology === "ethernet" &&
            pattern.technologies.includes("roce"))),
    ),
  );
  const computePattern =
    selectedPatternId ||
    effectiveCompute?.pattern_id ||
    (!review ? referencePattern : undefined);
  const specified = !!(
    selectedTechnology !== "recommend" ||
    selectedPatternId ||
    selectedRequirement.compute_reference
  );
  const recommendationState = specified
    ? w("项目指定", "Project setting")
    : effectiveCompute || computePattern
      ? w("系统推荐", "Recommended")
      : w("待确认", "Needs review");
  const dualPlane = computePattern === "ethernet-dual-plane";
  const recommendedTechnology =
    effectiveCompute?.technology ??
    (computePattern &&
      (computePattern === "ib-rail-leaf-spine" ? "infiniband" : "roce"));
  const separateRacks =
    selectedRequirement.independent_failure_domains ??
    effectiveRequirement("compute")?.independent_failure_domains ??
    dualPlane;
  const defaultSurvivingRate =
    effectiveRequirement("compute")?.minimum_surviving_gbps ??
    (!review &&
    dualPlane &&
    computePattern === reference?.recommended_compute_pattern
      ? reference?.minimum_surviving_gbps
      : undefined);
  const defaultNodeRate =
    effectiveRequirement("compute")?.minimum_node_access_gbps ??
    (defaultSurvivingRate == null ? undefined : 2 * defaultSurvivingRate);
  const [editing, setEditing] = useState<NetworkArea | undefined>(() => {
    if (focus?.focus === "cabling") return "cabling";
    if (requirementFocus) {
      const plane = requirementFocus[1];
      return plane === "compute"
        ? "compute"
        : plane === "oob"
          ? "oob"
          : plane === "storage"
            ? "storage"
            : "access";
    }
    if (focus?.focus === "site" && focus.subject === "external_links_oob")
      return "oob";
    if (focus?.focus === "site" && focus.subject === "storage_groups")
      return "storage";
    if (focus?.focus === "site" && focus.subject === "external_links")
      return "access";
    return undefined;
  });
  const computePatterns = (patterns || []).filter(
    (pattern) =>
      pattern.network_plane === "compute" &&
      (!selectedRequirement.compute_reference ||
        !reference ||
        reference.pattern_ids.includes(pattern.pattern_id)) &&
      (allowInfiniBand || !pattern.technologies.includes("infiniband")) &&
      (selectedTechnology === "recommend" ||
        pattern.technologies.includes(selectedTechnology) ||
        (selectedTechnology === "ethernet" &&
          pattern.technologies.includes("roce"))),
  );
  const patternLabels: Record<string, [string, string]> = {
    "roce-rail-leaf-spine": ["RoCE 分 Rail", "RoCE rail leaf–spine"],
    "ib-rail-leaf-spine": ["InfiniBand 分 Rail", "InfiniBand rail leaf–spine"],
    "ethernet-dual-plane": ["以太网双平面", "Ethernet dual plane"],
  };
  const externalLinks = value.site_constraints?.external_links ?? [];
  const hasStorage =
    projectDemand.hosts.length > 0 ||
    projectDemand.storage.length > 0 ||
    hasStorageDemand(value) ||
    externalLinks.some((link) => link.network === "storage");
  const hasOobHandoffs =
    projectDemand.oob.length > 0 ||
    projectDemand.oobAggregation.length > 0 ||
    externalLinks.some((link) => link.network === "oob");
  const includeOob = value.include_oob;
  const architectures = computePatterns.flatMap((pattern) => {
    const label = patternLabels[pattern.pattern_id];
    return label ? [[pattern.pattern_id, w(...label)] as const] : [];
  });
  const selectedPattern = patternLabels[computePattern ?? ""];
  const technology = {
    recommend:
      recommendedTechnology === "infiniband"
        ? "InfiniBand"
        : recommendedTechnology === "roce"
          ? "Ethernet / RoCEv2"
          : w("自动推荐", "Automatic recommendation"),
    roce: "Ethernet / RoCEv2",
    ethernet: "Ethernet",
    infiniband: "InfiniBand",
  }[selectedTechnology];
  const req = (plane: NetworkRequirement["plane"]) =>
    requirementFor(value, activeGroup, plane);
  const update = (
    plane: NetworkRequirement["plane"],
    patch: Partial<NetworkRequirement>,
  ) => change(setRequirement(value, { ...req(plane), ...patch }));
  const reuse = (plane: NetworkRequirement["plane"], label: string) => (
    <label className="flex items-center gap-2 text-sm">
      <Checkbox
        checked={req(plane).existing_switches_only ?? false}
        onCheckedChange={(checked) =>
          update(plane, { existing_switches_only: checked === true })
        }
      />
      {label}
    </label>
  );
  const computeSettings = (
    <>
      <PlanningChoices
        label={w("网络技术", "Network technology")}
        value={selectedTechnology}
        options={[
          ["recommend", w("自动推荐", "Recommend")],
          ["roce", "Ethernet / RoCEv2"],
          ...(allowInfiniBand ? ([["infiniband", "InfiniBand"]] as const) : []),
          ["ethernet", "Ethernet"],
        ]}
        onChange={(technology) =>
          update("compute", {
            compute_technology:
              technology === "recommend" ? undefined : technology,
            compute_pattern: undefined,
            ...(selectedRequirement.compute_reference &&
            !patterns?.some(
              (pattern) =>
                reference?.pattern_ids.includes(pattern.pattern_id) &&
                pattern.network_plane === "compute" &&
                (technology === "recommend" ||
                  pattern.technologies.includes(technology) ||
                  (technology === "ethernet" &&
                    pattern.technologies.includes("roce"))),
            )
              ? { compute_reference: undefined }
              : {}),
          })
        }
      />
      <div className="flex flex-wrap items-baseline gap-x-2 text-sm">
        <span className="font-medium">{recommendationState}</span>
        <span className="text-muted-foreground">
          {selectedTechnology !== "recommend" || recommendedTechnology
            ? technology
            : w(
                "请选择型号或核对本组组网要求",
                "Select a model or review this group's requirements",
              )}
          {selectedPattern && ` · ${w(...selectedPattern)}`}
        </span>
        {checkedCompute?.source_url && (
          <a
            className="text-xs font-medium text-primary hover:underline"
            href={checkedCompute.source_url}
            target="_blank"
            rel="noreferrer"
          >
            {w("参考架构", "Reference architecture")}
          </a>
        )}
      </div>
      {(scopedReferences.length > 1 ||
        selectedRequirement.compute_reference) && (
        <Field label={w("本组参考架构", "Reference for this group")}>
          <Choice
            label={w("本组参考架构", "Reference for this group")}
            value={selectedRequirement.compute_reference ?? "__auto__"}
            options={[
              ["__auto__", w("按型号推荐", "Recommend from model")],
              ...scopedReferences.map((candidate): [string, string] => [
                candidate.reference_id,
                candidate.reference_id,
              ]),
            ]}
            onChange={(id) =>
              update("compute", {
                compute_reference: id === "__auto__" ? undefined : id,
                ...(id !== "__auto__" &&
                selectedRequirement.compute_pattern &&
                !scopedReferences
                  .find((candidate) => candidate.reference_id === id)
                  ?.pattern_ids.includes(selectedRequirement.compute_pattern)
                  ? { compute_pattern: undefined }
                  : {}),
              })
            }
          />
        </Field>
      )}
      {architectures.length > 0 && (
        <PlanningChoices
          label={w("计算网架构", "Compute fabric architecture")}
          value={selectedPatternId || ""}
          options={[["", w("自动推荐", "Recommend")], ...architectures]}
          onChange={(v) =>
            update("compute", {
              compute_pattern: (v ||
                undefined) as NetworkRequirement["compute_pattern"],
              ...(v !== "ethernet-dual-plane" &&
              selectedRequirement.compact_reference_su !== undefined
                ? {
                    compute_reference: undefined,
                    compact_reference_su: undefined,
                  }
                : {}),
            })
          }
        />
      )}
      {(reference?.reference_id ?? effectiveCompute?.reference_id) ===
        "dgx-b300-spectrum" &&
        dualPlane && (
          <p className="text-sm text-muted-foreground">
            {demand.compute.reduce(
              (total, group) => total + group.quantity,
              0,
            ) < (reference?.scalable_unit_size ?? 64)
              ? w(
                  "按本期节点定容 · 64 台起按完整 SU 定容",
                  "Sized for this phase · full SU sizing from 64 servers",
                )
              : w("按 64 台／SU 定容", "Sized at 64 servers per SU")}
          </p>
        )}
      {demand.compute.length > 0 && (
        <div className="space-y-3 border-t pt-3">
          <p className="text-sm font-medium">
            {networkGroupLabel(activeGroup, w)}
          </p>
          <Field
            label={w("计算集群名称（选填）", "Compute cluster name (optional)")}
          >
            <Input
              maxLength={100}
              value={req("compute").compute_cluster ?? ""}
              onChange={(event) =>
                update("compute", {
                  compute_cluster: event.target.value || undefined,
                })
              }
            />
          </Field>
          <Field
            label={w("计算 Pod 名称（选填）", "Compute Pod name (optional)")}
          >
            <Input
              maxLength={100}
              value={req("compute").compute_pod ?? ""}
              onChange={(event) =>
                update("compute", {
                  compute_pod: event.target.value || undefined,
                })
              }
            />
          </Field>
          {dualPlane && (
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={separateRacks}
                onCheckedChange={(checked) =>
                  update("compute", {
                    independent_failure_domains: checked === true,
                  })
                }
              />
              {w("A/B 交换机分柜", "Place A/B switches in separate racks")}
            </label>
          )}
          <Field
            label={w(
              "每节点／托盘单向计算接入下限（Gbps）",
              "Minimum one-way compute access per server or tray (Gbps)",
            )}
          >
            <Input
              type="number"
              min={1}
              step={1}
              placeholder={
                defaultNodeRate != null
                  ? String(defaultNodeRate)
                  : w(
                      "按所选型号端口能力核算",
                      "Use the selected model's port budget",
                    )
              }
              value={req("compute").minimum_node_access_gbps ?? ""}
              onChange={(event) => {
                const n = event.target.valueAsNumber;
                update("compute", {
                  minimum_node_access_gbps:
                    Number.isSafeInteger(n) && n > 0 ? n : undefined,
                });
              }}
            />
          </Field>
          <Field
            label={
              reference?.form_factor === "rack_scale_system"
                ? w(
                    "单台计算交换机失效后，每计算托盘最低接入线速（Gbps）",
                    "Minimum per-tray access rate after one compute switch fails (Gbps)",
                  )
                : w(
                    "单台计算交换机失效后，每节点最低接入线速（Gbps）",
                    "Minimum per-node access rate after one compute switch fails (Gbps)",
                  )
            }
          >
            <Input
              type="number"
              min={1}
              step={1}
              placeholder={
                defaultSurvivingRate?.toString() ??
                w(
                  "按型号及故障条件核算",
                  "Calculated from model and failure conditions",
                )
              }
              value={req("compute").minimum_surviving_gbps ?? ""}
              onChange={(event) => {
                const n = event.target.valueAsNumber;
                update("compute", {
                  minimum_surviving_gbps:
                    Number.isSafeInteger(n) && n > 0 ? n : undefined,
                });
              }}
            />
          </Field>
          <Field
            label={w(
              "跨 SU 最大超售比（:1）",
              "Maximum cross-SU oversubscription (:1)",
            )}
          >
            <Input
              type="number"
              min={1}
              max={64}
              step={0.1}
              placeholder={
                effectiveRequirement(
                  "compute",
                )?.max_inter_su_oversubscription?.toString() ??
                (reference ? "1" : undefined)
              }
              value={req("compute").max_inter_su_oversubscription ?? ""}
              onChange={(event) => {
                const rate = event.target.valueAsNumber;
                update("compute", {
                  max_inter_su_oversubscription: Number.isFinite(rate)
                    ? rate
                    : undefined,
                });
              }}
            />
          </Field>
          {reuse(
            "compute",
            w("计算网仅使用已选交换机", "Use selected compute switches only"),
          )}
        </div>
      )}
    </>
  );
  const cablingOptions: [NonNullable<InputModel["cabling_method"]>, string][] =
    [
      ["recommend", w("按端口和距离匹配", "Match ports and distance")],
      ["aoc", w("AOC 一体式有源光缆", "AOC active optical cable")],
      ["apc", w("光模块＋APC 光纤", "Transceivers + APC fiber")],
    ];
  cablingOptions.push(["dac", "DAC"]);
  cablingOptions.push([
    "optical_transceiver",
    w("光模块＋光纤", "Transceivers + fiber"),
  ]);
  const media = value.site_constraints?.allowed_cable_media ?? [];
  const preference = value.site_constraints?.preferred_cabling;
  const mediaLabel =
    media.length === 1
      ? media[0] === "fiber"
        ? w("仅光纤", "Fiber only")
        : w("仅铜缆", "Copper only")
      : undefined;
  const selectedMethod = value.cabling_method ?? "recommend";
  const cableLabel = [
    mediaLabel,
    cablingOptions.find(
      ([key]) =>
        key ===
        (selectedMethod !== "recommend"
          ? selectedMethod
          : (preference ?? "recommend")),
    )?.[1],
  ]
    .filter(Boolean)
    .join(" · ");
  const mode = storageMode(value, activeGroup);
  const storageLabel = {
    none: w("未规划存储接入", "No storage access"),
    dedicated: w("独立存储网", "Dedicated storage"),
    converged: w("存储与带内共网", "Converged storage"),
  }[mode];
  const storageIntent = value.site_constraints?.storage_groups?.find(
    (row) => row.network_group === activeGroup && row.mode === "dedicated",
  )?.intent;
  const storageSummary = storageIntent
    ? [
        w(
          storageSolutions[storageIntent.solution].label,
          storageSolutions[storageIntent.solution].english,
        ),
        storageTransports[storageIntent.transport],
        storageIntent.link_gbps ? `${storageIntent.link_gbps} Gbps` : "",
      ]
        .filter(Boolean)
        .join(" · ")
    : storageLabel;
  const capabilityGroups = {
    compute: [...demand.compute, ...demand.computeSwitches],
    access: [...demand.hosts, ...demand.management],
    storage: [...demand.hosts, ...demand.storage],
    oob: [
      ...demand.hosts,
      ...demand.oob,
      ...demand.oobAggregation,
      ...demand.oobClients,
    ],
  };
  const scope = useEngineering().data;
  const previewInput = {
    device_groups: value.device_groups
      .filter((g) => (g.network_group ?? "") === activeGroup && g.quantity > 0)
      .map((g) => ({
        group_key: g.group_key,
        model_description: "",
        quantity: 1,
        asset_type: g.asset_type,
        purpose: g.purpose,
        role: g.role,
        platform: g.platform,
        network_group: g.network_group,
        model_revision_id: g.model_revision_id,
        port_modes: g.port_modes,
        storage_bond_ports: g.storage_bond_ports,
      })),
    network_technology: value.network_technology,
    compute_pattern: value.compute_pattern,
    network_requirements: value.site_constraints?.network_requirements?.filter(
      (group) => group.network_group === activeGroup,
    ),
    include_oob: value.include_oob,
    include_storage:
      !value.site_constraints?.storage_groups?.length && value.include_storage,
    storage_groups: value.site_constraints?.storage_groups
      ?.filter((g) => g.network_group === activeGroup)
      .map((group) => ({
        ...group,
        intent: group.intent?.link_gbps ? group.intent : undefined,
      })),
  } satisfies PreviewInput;
  const canvas = {
    input: value,
    group: activeGroup,
    demand,
    computePattern: selectedPattern ? w(...selectedPattern) : "",
    computeTechnology: technology,
    dualPlane,
    separateRacks,
    pod: req("compute").compute_pod,
    references: scopeReferences,
    cabling: cableLabel,
  } satisfies Omit<
    ComponentProps<typeof NetworkIntentCanvas>,
    "linkRates" | "ratesStatus" | "w" | "onEdit"
  >;
  const [unconfirmed, setUnconfirmed] = useState<{
    canvas: typeof canvas;
    input: PreviewInput;
  }>();
  const [canvasRevision, setCanvasRevision] = useState(0);
  const staged =
    unconfirmed?.canvas.group === activeGroup ? unconfirmed : undefined;
  const change = (next: InputModel) => {
    setUnconfirmed((previous) =>
      previous?.canvas.group === activeGroup
        ? previous
        : { canvas, input: previewInput },
    );
    updateInput(next);
  };
  const drawn = staged?.canvas ?? canvas;
  const drawingInput = staged?.input ?? previewInput;
  const previewKey = JSON.stringify({
    group: activeGroup,
    input: drawingInput,
  });
  const rates = useQuery({
    queryKey: [
      "interactive",
      scope?.project_id,
      scope?.deployment_id,
      "network-link-preview",
      previewKey,
    ],
    enabled: !!scope?.project_id && drawingInput.device_groups.length > 0,
    staleTime: 60_000,
    queryFn: async ({ signal }) => {
      const draft = JSON.parse(previewKey) as {
        group: string;
        input: PreviewInput;
      };
      return unwrap(
        await api.POST("/kickoff/interactive/network-preview", {
          signal,
          params: {
            header: planningHeaders(),
            query: { network_group: draft.group },
          },
          body: draft.input,
        }),
      );
    },
  });
  const updatingRates =
    rates.isPending && drawingInput.device_groups.length > 0;
  const capabilityRevisions =
    editing && editing !== "cabling"
      ? [
          ...new Set(
            capabilityGroups[editing].flatMap((group) =>
              group.model_revision_id ? [group.model_revision_id] : [],
            ),
          ),
        ].sort()
      : [];
  const capabilities = useQuery({
    queryKey: [
      "interactive",
      scope?.project_id,
      scope?.deployment_id,
      "model-capabilities",
      capabilityRevisions,
    ],
    enabled: !disabled && !!scope?.project_id && capabilityRevisions.length > 0,
    staleTime: 300_000,
    queryFn: async ({ signal }) => {
      const readModels = async (ids: string[]) => {
        const models: components["schemas"]["CmdbModelRevision"][] = [];
        for (let start = 0; start < ids.length; start += 200) {
          const batch = unwrap(
            await api.GET("/kickoff/interactive/patterns", {
              signal,
              params: {
                header: planningHeaders(),
                query: { model_revision_id: ids.slice(start, start + 200) },
              },
            }),
          );
          models.push(...(batch.model_capabilities ?? []));
        }
        return models;
      };
      const roots = await readModels(capabilityRevisions);
      const childIds = [
        ...new Set(
          roots.flatMap((model) =>
            (model.assembly_templates ?? []).flatMap((member) =>
              member.model_revision_id &&
              member.external_network_purposes?.length &&
              !capabilityRevisions.includes(member.model_revision_id)
                ? [member.model_revision_id]
                : [],
            ),
          ),
        ),
      ];
      return [...roots, ...(await readModels(childIds))];
    },
  });
  const networkName = networkGroupLabel(activeGroup, w);
  const settings: {
    area: NetworkArea;
    icon: LucideIcon;
    title: string;
    summary: string;
    description: string;
    content: ReactNode;
    anchor?: string;
  }[] = [
    {
      area: "compute",
      icon: Cpu,
      title: w("GPU 东西向", "GPU east–west"),
      summary: demand.compute.length
        ? `${technology} · ${recommendationState}`
        : w("尚无 GPU 计算设备组", "No GPU compute group"),
      description: w(
        "为当前网络组的 GPU 服务器和整柜系统设置计算网。",
        "Set the compute fabric for GPU servers and rack-scale systems in this network group.",
      ),
      content: demand.compute.length ? (
        computeSettings
      ) : (
        <a
          className="text-sm font-medium text-primary hover:underline"
          href="#interactive-device-demand"
        >
          {w("前往设备需求", "Go to device requirements")}
        </a>
      ),
    },
    {
      area: "access",
      icon: Server,
      title: w("CPU 与带内管理", "CPU and in-band management"),
      summary: demand.management.length
        ? w(
            `${deviceCount(demand.management)} 台带内交换机`,
            `${deviceCount(demand.management)} in-band switches`,
          )
        : w("尚无带内交换机", "No in-band switches"),
      description: w(
        `当前网络组：${networkName}。主机和交换机沿用设备需求中的用途及数量。`,
        `Scope: ${networkName}. Host and switch roles and quantities come from device requirements.`,
      ),
      content: (
        <>
          {demand.management.length > 0 &&
            reuse(
              "management",
              w("带内网仅使用已选交换机", "Use selected in-band switches only"),
            )}
          <ExternalHandoffs
            value={value}
            change={change}
            w={w}
            network="management"
          />
        </>
      ),
    },
    ...(hasStorage
      ? [
          {
            area: "storage" as const,
            icon: Database,
            title: w("存储网络", "Storage network"),
            summary: storageSummary,
            anchor: siteInputAnchor("storage_groups"),
            description: w(
              "按存储方案设置网络技术和单链路线速。实际端口和线缆按设备需求中的型号配置匹配。",
              "Set the storage transport and per-link rate. Ports and cables are matched to the selected hardware configurations.",
            ),
            content: (
              <>
                <StorageRequirements
                  value={value}
                  change={change}
                  w={w}
                  networkGroup={activeGroup}
                  linkRates={updatingRates ? undefined : rates.data}
                  effective={effective?.effective_storage_requirements?.find(
                    (item) => item.network_group === activeGroup,
                  )}
                  hasHosts={
                    demand.hosts.length > 0 || demand.storage.length > 0
                  }
                />
                {mode === "dedicated" &&
                  reuse(
                    "storage",
                    w(
                      "独立存储网仅使用已选交换机",
                      "Use selected dedicated storage switches only",
                    ),
                  )}
                {(mode === "dedicated" ||
                  externalLinks.some((link) => link.network === "storage")) && (
                  <ExternalHandoffs
                    value={value}
                    change={change}
                    w={w}
                    network="storage"
                  />
                )}
              </>
            ),
          },
        ]
      : []),
    {
      area: "oob",
      icon: Waypoints,
      title: w("独立带外 OOB", "Independent OOB"),
      summary:
        includeOob === false
          ? w("本期不规划", "Omitted from this plan")
          : demand.oob.length
            ? w(
                `${deviceCount(demand.oob)} 台带外交换机`,
                `${deviceCount(demand.oob)} OOB switches`,
              )
            : includeOob
              ? w(
                  "需要带外接入 · 待补交换机",
                  "OOB requested · switches pending",
                )
              : w("由规划确认带外接入", "OOB access to be determined"),
      description: w(
        "设置服务器 BMC 与交换机管理口的带外接入。带外交换机来自设备需求。",
        "Set out-of-band access for BMCs and switch management ports. Switches come from device requirements.",
      ),
      content: (
        <>
          <PlanningChoices
            label={w("带外接入", "OOB access")}
            value={
              includeOob === undefined
                ? "recommend"
                : includeOob
                  ? "required"
                  : "omitted"
            }
            options={[
              ["recommend", w("由规划推荐", "Recommend during planning")],
              [
                "required",
                w("规划独立带外网络", "Plan independent OOB network"),
              ],
              ["omitted", w("本期不规划", "Omit from this plan")],
            ]}
            onChange={(v) =>
              change({
                ...value,
                include_oob: v === "recommend" ? undefined : v === "required",
              })
            }
          />
          {includeOob !== false &&
            (demand.oob.length > 0 ||
              demand.oobAggregation.length > 0 ||
              includeOob) && (
              <div className="space-y-3 border-t pt-3">
                <p className="text-sm font-medium">{networkName}</p>
                <Field
                  label={w(
                    "每台 OOB 接入交换机的独立汇聚对端数",
                    "Distinct aggregation peers per OOB access switch",
                  )}
                >
                  <Input
                    type="number"
                    min={1}
                    step={1}
                    value={
                      req("oob").minimum_uplink_peers ??
                      effectiveRequirement("oob")?.minimum_uplink_peers ??
                      ""
                    }
                    onChange={(event) => {
                      const n = event.target.valueAsNumber;
                      update("oob", {
                        minimum_uplink_peers:
                          Number.isSafeInteger(n) && n > 0 ? n : undefined,
                      });
                    }}
                  />
                </Field>
                {reuse(
                  "oob",
                  w("带外网仅使用已选交换机", "Use selected OOB switches only"),
                )}
              </div>
            )}
          {hasOobHandoffs && (
            <ExternalHandoffs
              value={value}
              change={change}
              w={w}
              network="oob"
            />
          )}
        </>
      ),
    },
    {
      area: "cabling",
      icon: Cable,
      title: w("线缆方案", "Cabling method"),
      anchor: "interactive-cabling",
      summary: cableLabel,
      description: w(
        "用于计算网与独立存储网。规划生成按端口和路径匹配型号库规格。",
        "For compute and dedicated storage. Planning matches catalog options to ports and routes.",
      ),
      content: (
        <>
          <PlanningChoices
            label={w("允许介质", "Allowed media")}
            value={media.length === 1 ? media[0] : ""}
            options={[
              ["", w("光纤或铜缆", "Fiber or copper")],
              ["fiber", w("仅光纤", "Fiber only")],
              ["copper", w("仅铜缆", "Copper only")],
            ]}
            onChange={(medium) =>
              change({
                ...value,
                cable_choices: undefined,
                optic_choices: medium === "copper" ? undefined : value.optic_choices,
                site_constraints: {
                  ...value.site_constraints,
                  allowed_cable_media: medium ? [medium] : undefined,
                  preferred_cabling:
                    (medium === "copper" && preference !== "dac") ||
                    (medium === "fiber" && preference === "dac")
                      ? undefined
                      : preference,
                },
                cabling_method:
                  medium &&
                  selectedMethod !== "recommend" &&
                  (medium === "copper") !== (selectedMethod === "dac")
                    ? "recommend"
                    : value.cabling_method,
              })
            }
          />
          <PlanningChoices
            label={w("方案要求", "Cabling requirement")}
            value={selectedMethod}
            options={cablingOptions.filter(
              ([method]) =>
                method === "recommend" ||
                !mediaLabel ||
                (media[0] === "copper") === (method === "dac"),
            )}
            onChange={(cabling_method) =>
              change({ ...value, cabling_method, cable_choices: undefined, optic_choices: undefined })
            }
          />
          {selectedMethod === "recommend" && (
            <PlanningChoices
              label={w("方案偏好", "Cabling preference")}
              value={preference ?? ""}
              options={[
                ["", w("按端口和距离匹配", "Match ports and distance")],
                ...(mediaLabel && media[0] === "copper"
                  ? []
                  : ([
                      ["aoc", "AOC"],
                      [
                        "optical_transceiver",
                        w("光模块＋光纤", "Transceivers + fiber"),
                      ],
                    ] as const)),
                ...(mediaLabel && media[0] === "fiber"
                  ? []
                  : ([["dac", "DAC"]] as const)),
              ]}
              onChange={(v) =>
                change({
                  ...value,
                  site_constraints: {
                    ...value.site_constraints,
                    preferred_cabling: v || undefined,
                  },
                  cable_choices: undefined,
                })
              }
            />
          )}
          {!!opticProfiles?.length && (
            <div className="space-y-2 border-t pt-3">
              <Button type="button" variant="outline" size="sm"
                aria-expanded={showOptics}
                onClick={() => setShowOptics(!showOptics)}>
                {showOptics ? w("收起光模块选型", "Hide optic choices") : w("指定光模块", "Choose optics")}
              </Button>
              {showOptics && opticProfiles.map((profile) => {
                const selected = value.optic_choices?.[profile.key] ?? "";
                return (
                  <label key={profile.key} className="grid gap-1 text-sm">
                    <span>{profile.group_key} · {profile.label}</span>
                    <select className="h-9 rounded-md border bg-background px-2" disabled={disabled}
                      value={selected} onChange={(event) => {
                        const choices = { ...value.optic_choices };
                        if (event.target.value) choices[profile.key] = event.target.value;
                        else delete choices[profile.key];
                        change({ ...value, optic_choices: Object.keys(choices).length ? choices : undefined });
                      }}>
                      <option value="">{w("自动匹配", "Automatic")}</option>
                      {selected && !profile.candidates.some((option) => option.model_revision_id === selected) &&
                        <option value={selected} disabled>{w("当前选型不兼容", "Current choice is incompatible")}</option>}
                      {profile.candidates.map((option) => <option key={option.model_revision_id}
                        value={option.model_revision_id}>{option.label}</option>)}
                    </select>
                  </label>
                );
              })}
            </div>
          )}
          {Object.keys(value.optic_choices ?? {}).length > 0 && (
            <Button type="button" variant="ghost" size="sm" disabled={disabled}
              onClick={() => change({ ...value, optic_choices: undefined })}>
              {w("恢复全部自动选型", "Restore automatic optic selection")}
            </Button>
          )}
        </>
      ),
    },
  ];
  return (
    <>
      <section
        id="interactive-network"
        tabIndex={-1}
        className="scroll-mt-20 overflow-hidden rounded-xl border bg-card focus-visible:ring-2 focus-visible:ring-ring"
      >
        <header className="flex items-center gap-2 border-b px-5 py-4">
          <Network className="size-5 text-primary" aria-hidden="true" />
          <h2 className="font-semibold">
            {w("网络连接要求", "Network requirements")}
          </h2>
        </header>
        <div className="grid items-start gap-5 p-5 xl:grid-cols-[300px_minmax(0,1fr)]">
          <div className="divide-y border-y">
            {settings.map(
              ({
                area,
                icon,
                title,
                summary,
                description,
                content,
                anchor,
              }) => (
                <div
                  key={area}
                  id={
                    anchor ||
                    (area === "access"
                      ? siteInputAnchor("external_links")
                      : area === "oob"
                        ? siteInputAnchor("external_links_oob")
                        : undefined)
                  }
                  tabIndex={-1}
                  className="scroll-mt-20"
                >
                  <RoomSettingsSheet
                    icon={icon}
                    title={title}
                    summary={summary}
                    action={
                      {
                        compute: w("设置计算网", "Set compute fabric"),
                        access: w("设置带内网络", "Set in-band network"),
                        storage: w("设置存储网络", "Set storage network"),
                        oob: w("设置带外", "Set OOB"),
                        cabling: w("设置线缆", "Set cabling"),
                      }[area]
                    }
                    description={description}
                    disabled={disabled}
                    open={!disabled && editing === area}
                    onOpenChange={(open) => setEditing(open ? area : undefined)}
                  >
                    <div className="space-y-4">
                      {area !== "cabling" && groupKeys.length > 1 && (
                        <Choice
                          label={w("当前网络组", "Current network group")}
                          value={activeGroup}
                          options={groupKeys.map((key) => [
                            key,
                            networkGroupLabel(key, w),
                          ])}
                          onChange={setGroup}
                        />
                      )}
                      {content}
                      {area === "cabling" ? (
                        <p className="text-xs leading-5 text-muted-foreground">
                          {w(
                            "AOC 自带光模块。分体光方案按两端接口、速率和介质匹配模块，再按布线路径选择标准长度。",
                            "AOCs have integrated optics. Separate optics are matched to both endpoints by connector, speed and media. The route determines the standard fiber length.",
                          )}
                        </p>
                      ) : (
                        <NetworkPortCapabilities
                          area={area}
                          groups={capabilityGroups[area]}
                          models={capabilities.data ?? []}
                          pending={capabilities.isFetching}
                          w={w}
                        />
                      )}
                      <div className="flex justify-end border-t pt-3">
                        <SheetClose asChild>
                          <Button type="button">{w("完成设置", "Done")}</Button>
                        </SheetClose>
                      </div>
                    </div>
                  </RoomSettingsSheet>
                </div>
              ),
            )}
            <div className="space-y-2 py-3">
              <Button
                type="button"
                className="w-full"
                disabled={disabled || !previewInput.device_groups.length}
                onClick={() => {
                  setUnconfirmed(undefined);
                  setCanvasRevision((revision) => revision + 1);
                }}
              >
                <Check className="size-4" />
                {w("确认网络设置", "Confirm network settings")}
              </Button>
              {staged && (
                <p className="text-xs text-muted-foreground" aria-live="polite">
                  {w(
                    "有待应用到画布的修改。",
                    "Changes are ready to apply to the canvas.",
                  )}
                </p>
              )}
            </div>
          </div>
          <div className="min-w-0 overflow-hidden rounded-xl border bg-surface">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
              <div>
                <h3 className="text-sm font-semibold">
                  {w("网络规划示意", "Network intent preview")}
                </h3>
                <p className="mt-1 text-xs text-muted-foreground">
                  {w(
                    "线旁显示两端共同支持的单链路线速。",
                    "Labels show compatible catalog rates per link.",
                  )}
                </p>
              </div>
              {groupKeys.length > 1 && (
                <Choice
                  label={w("预览网络组", "Preview network group")}
                  value={activeGroup}
                  options={groupKeys.map((key) => [
                    key,
                    networkGroupLabel(key, w),
                  ])}
                  onChange={setGroup}
                />
              )}
            </div>
            <NetworkIntentCanvas
              key={canvasRevision}
              {...drawn}
              linkRates={updatingRates ? undefined : rates.data}
              ratesStatus={
                updatingRates ? "loading" : rates.isError ? "error" : "ready"
              }
              w={w}
              onEdit={(area) => {
                if (!disabled) setEditing(area);
              }}
            />
          </div>
        </div>
      </section>
      <EngineeringConstraints
        value={value}
        effectiveSolution={effective}
        change={change}
        disabled={disabled}
        w={w}
      />
      <CustomerPlanningNotes
        value={value}
        change={change}
        disabled={disabled}
        showPrior={focus?.focus === "customer-notes"}
        w={w}
      />
    </>
  );
}
