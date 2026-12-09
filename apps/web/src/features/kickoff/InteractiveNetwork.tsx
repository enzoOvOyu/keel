import { useEffect, useState, type ComponentProps, type ReactNode } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useSearchParams } from "react-router-dom";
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
import { ErrorNotice } from "../admin/common";
import { NetworkPortCapabilities } from "./NetworkPortCapabilities";
import { NetworkIntentCanvas } from "./NetworkIntentCanvas";
import { AssemblyWiringTable } from "./AssemblyWiringTable";
import { RubinReferenceParameters } from "./RubinReferenceParameters";
import {
  deviceCount,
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
import { computeReferenceName } from "./compute-reference";
import type { PlanningInputTarget } from "./planning-review-findings";

type InputModel = components["schemas"]["KickoffInteractiveInput"];
type PreviewInput = components["schemas"]["KickoffNetworkPreviewInput"];
type ShuffleRoute = components["schemas"]["KickoffOpticalShuffleRoute"];

function isShuffleRoute(value: unknown): value is ShuffleRoute {
  if (typeof value !== "object" || value === null) return false;
  const route = value as Partial<ShuffleRoute>;
  const compute = route.planned_compute;
  return (
    [route.source_device, route.source_port, route.destination_device, route.destination_port]
      .every((key) => typeof key === "string" && !!key.trim()) &&
    (!compute || (typeof compute.plane === "string" && !!compute.plane.trim() &&
      Number.isSafeInteger(compute.line_rate_bps) && compute.line_rate_bps > 0)) &&
    Array.isArray(route.panels) && (route.panels.length >= 1 || !!compute) && route.panels.length <= 4 &&
    route.panels.every((panel) =>
      typeof panel?.device_key === "string" &&
      typeof panel.ingress?.port_template_path === "string" &&
      Number.isSafeInteger(panel.ingress.channel) && panel.ingress.channel > 0,
    ) &&
    Array.isArray(route.cable_model_revision_ids) &&
    route.cable_model_revision_ids.length === route.panels.length + 1 &&
    route.cable_model_revision_ids.every((id) =>
      typeof id === "string" && /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(id),
    )
  );
}

function ShuffleRouteInput({ value, change, disabled }: {
  value: InputModel;
  change: (value: InputModel) => void;
  disabled: boolean;
}) {
  const w = useWords();
  const routes = value.site_constraints?.optical_shuffle_routes;
  const upload = useMutation({
    mutationFn: async (file: File) => {
      let rows: unknown;
      if (file.name.toLowerCase().endsWith(".xlsx")) {
        const form = new FormData();
        form.append("file", file);
        form.append("purpose", "cvt_optical_schedule");
        const reply = await fetch("/api/v1/kickoff/interactive/resources", {
          method: "POST",
          credentials: "same-origin",
          headers: planningHeaders(),
          body: form,
        });
        const data = await reply.json();
        if (!reply.ok) throw new Error(data.message || w("工作簿读取失败", "Workbook import failed"));
        rows = (data as components["schemas"]["KickoffPlanningUpload"]).optical_schedule;
      } else {
        rows = JSON.parse(await file.text());
      }
      if (!Array.isArray(rows) || !rows.length || rows.length > 50000 || !rows.every(isShuffleRoute)) {
        throw new Error(w("核对双端端口、线缆型号修订及适用的平面、Rail 和面板通道。", "Check both endpoints, cable revisions, and the applicable plane, rail and panel channels."));
      }
      return { name: file.name, routes: rows };
    },
  });
  const preview = upload.data;
  const planes = preview && [...new Set(preview.routes.flatMap((route) =>
    route.planned_compute ? [route.planned_compute.plane] : [],
  ))].sort();
  return (
    <div className="space-y-2 border-t pt-3">
      <Field label={w("工程接线表", "Engineering wiring schedule")}>
        <Input type="file" accept=".xlsx,.json" disabled={disabled || upload.isPending}
          aria-describedby="optical-schedule-formats"
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = "";
            if (file) upload.mutate(file);
          }} />
        <p id="optical-schedule-formats" className="text-xs text-muted-foreground">
          {w("CVT XLSX 或 JSON。XLSX 的计算链接需标记 Keel-Purpose，并填写单向线速。", "CVT XLSX or JSON. Mark compute links with Keel-Purpose and supply the one-way line rate.")}
        </p>
      </Field>
      {upload.isPending && <p role="status" className="text-sm text-muted-foreground">
        {w("读取接线表…", "Reading wiring schedule…")}
      </p>}
      {upload.error && <p role="alert" className="break-words text-sm text-destructive">{upload.error.message}</p>}
      {preview && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-y py-2 text-sm">
          <span className="min-w-0 break-words">
            {preview.name} · {w(`${preview.routes.length} 条待应用路径`, `${preview.routes.length} routes to apply`)}
            {!!planes?.length && (
              <span className="block text-muted-foreground">{planes.join(" · ")}</span>
            )}
          </span>
          <Button type="button" size="sm" disabled={disabled}
            onClick={() => {
              change({ ...value, site_constraints: { ...value.site_constraints, optical_shuffle_routes: preview.routes } });
              upload.reset();
            }}>
            {routes?.length ? w("替换接线表", "Replace schedule") : w("应用接线表", "Apply schedule")}
          </Button>
        </div>
      )}
      {routes?.length ? (
        <div className="flex items-center justify-between gap-2 text-sm">
          <span aria-live="polite">{w(`已录入 ${routes.length} 条路径`, `${routes.length} routes loaded`)}</span>
          <Button type="button" variant="ghost" size="sm" disabled={disabled}
            onClick={() => {
              change({ ...value, site_constraints: { ...value.site_constraints, optical_shuffle_routes: undefined } });
              upload.reset();
            }}>
            {w("移除接线表", "Remove schedule")}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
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
  references,
  effectiveSolution,
  review,
  opticProfiles,
  change,
  focus,
  disabled,
}: {
  value: InputModel;
  references?: components["schemas"]["KickoffEngineeringReference"][];
  effectiveSolution?: components["schemas"]["KickoffPlanningSolution"];
  review?: components["schemas"]["KickoffDeviceDemandCheck"];
  opticProfiles?: components["schemas"]["KickoffDeviceDemandCheck"]["optic_profiles"];
  change: (value: InputModel) => void;
  focus?: PlanningInputTarget;
  disabled: boolean;
}) {
  const w = useWords();
  const [showOverrides, setShowOverrides] = useState(
    () =>
      focus?.focus === "cabling" ||
      (focus?.focus === "site" && focus.subject?.includes("compute:") !== true),
  );
  const [showOptics, setShowOptics] = useState(
    () => focus?.focus === "cabling" && !!focus.subject,
  );
  const groupKeys = [
    ...new Set(
      value.device_groups
        .filter((g) => g.quantity > 0)
        .map((g) => g.network_group ?? ""),
    ),
  ];
  const requirementFocus =
    focus?.focus === "site"
      ? focus.subject?.match(/^network_requirements:([^:]+):(.*)$/)
      : undefined;
  const [requestedGroup, setGroup] = useState(requirementFocus?.[2] ?? "");
  const [showComputeConstraints, setShowComputeConstraints] = useState(
    requirementFocus?.[1] === "compute",
  );
  const activeGroup = groupKeys.includes(requestedGroup)
    ? requestedGroup
    : (groupKeys[0] ?? "");
  const scope = useEngineering().data;
  const [params] = useSearchParams();
  const planId = params.get("plan") || undefined;
  const previewInput = {
    device_groups: value.device_groups,
    network_technology: value.network_technology,
    planning_input: {
      ...value,
      display_name: "Network design",
      resource_source_ids: undefined,
    },
  } satisfies PreviewInput;
  const hasInputs = value.resources.length > 0 && value.device_groups.some(
    (group) => group.quantity > 0 && !!group.model_revision_id,
  );
  const [settledInput, setSettledInput] = useState(value);
  useEffect(() => {
    const timer = window.setTimeout(() => setSettledInput(value), 450);
    return () => window.clearTimeout(timer);
  }, [value]);
  const rates = useQuery({
    queryKey: [
      "interactive", scope?.project_id, scope?.deployment_id, planId,
      "network-link-preview", activeGroup, previewInput.planning_input,
    ],
    enabled: hasInputs && value === settledInput && !!scope?.project_id,
    staleTime: 60_000,
    queryFn: async ({ signal }) =>
      unwrap(await api.POST("/kickoff/interactive/network-preview", {
        signal,
        params: {
          header: planningHeaders(),
          query: { network_group: activeGroup, plan_id: planId },
        },
        body: previewInput,
      })),
  });
  const updatingRates = hasInputs && !rates.data && (rates.isFetching || value !== settledInput);
  const previewCompute = rates.data?.find((link) => link.link === "compute_access");
  const choices = previewCompute?.compute_architectures ?? [];
  const [pendingSelections, setPendingSelections] = useState<
    Record<string, string>
  >({});
  const pendingReference = pendingSelections[activeGroup];
  const selectedRequirement = requirementFor(value, activeGroup, "compute");
  const selectedReference = selectedRequirement.compute_architecture_id ?? "";
  const recommendedId = previewCompute?.recommended_architecture_id;
  const activeChoice = choices.find((choice) => choice.architecture_id === pendingReference)
    ?? choices.find((choice) => choice.architecture_id === selectedReference && selectedReference)
    ?? choices.find((choice) => choice.architecture_id === recommendedId && recommendedId);
  const visibleRates = activeChoice?.preview ?? rates.data;
  const diagnosticChoice =
    !activeChoice && !recommendedId ? choices[0] : undefined;
  const visibleCompute = visibleRates?.find(
    (link) => link.link === "compute_access",
  );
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
  const effective = review ?? effectiveSolution;
  const effectiveCompute = visibleCompute?.effective_compute;
  const effectiveRequirement = (plane: NetworkRequirement["plane"]) =>
    effective?.effective_network_requirements?.find(
      (item) => item.network_group === activeGroup && item.plane === plane,
    );
  const demand = networkDemand(
    value.device_groups.filter((g) => (g.network_group ?? "") === activeGroup),
  );
  const canvasDemand = activeChoice?.device_groups
    ? networkDemand(activeChoice.device_groups)
    : demand;
  const projectDemand = networkDemand(value.device_groups);
  const activeReference =
    activeChoice?.reference.reference_id ??
    effectiveCompute?.reference_id ??
    selectedRequirement.compute_reference;
  const reference =
    activeChoice?.reference ??
    references?.find((item) => item.reference_id === activeReference);
  const computePattern =
    activeChoice?.pattern_id ??
    effectiveCompute?.pattern_id ??
    selectedPatternId;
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
    activeChoice?.technology ?? effectiveCompute?.technology ??
    (computePattern &&
      (computePattern === "ib-rail-leaf-spine" ? "infiniband" : "roce"));
  const separateRacks =
    selectedRequirement.independent_failure_domains ??
    visibleCompute?.effective_compute_requirement
      ?.independent_failure_domains ??
    dualPlane;
  const defaultSurvivingRate =
    visibleCompute?.effective_compute_requirement?.minimum_surviving_gbps;
  const defaultNodeRate =
    visibleCompute?.effective_compute_requirement?.minimum_node_access_gbps;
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
  const patternLabels: Record<string, [string, string]> = {
    "roce-rail-leaf-spine": ["RoCE 分 Rail", "RoCE rail leaf–spine"],
    "ib-rail-leaf-spine": ["InfiniBand 分 Rail", "InfiniBand rail leaf–spine"],
    "ethernet-dual-plane": ["以太网双平面", "Ethernet dual plane"],
  };
  const externalLinks = value.site_constraints?.external_links ?? [];
  const hasStorage =
    projectDemand.storage.length > 0 ||
    projectDemand.storageSystems.length > 0 ||
    hasStorageDemand(value) ||
    externalLinks.some((link) => link.network === "storage");
  const hasOobHandoffs =
    projectDemand.oob.length > 0 ||
    projectDemand.oobAggregation.length > 0 ||
    externalLinks.some((link) => link.network === "oob");
  const includeOob = value.include_oob;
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
  }[activeChoice?.technology ?? selectedTechnology];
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
  const selectable = (choice?: (typeof choices)[number]) =>
    !!choice &&
    (choice.feasible ||
      ((!!choice.reference_sizing || !!choice.reference_layout) &&
        choice.findings?.length === 1 &&
        choice.findings[0].code === "RUBIN_NCP_PHYSICAL_WIRING_REQUIRED"));
  const canApply =
    !disabled &&
    !rates.isFetching &&
    selectable(activeChoice) &&
    activeChoice?.architecture_id !== selectedReference;
  const confirmArchitecture = () => {
    if (!canApply) return;
    const chosen = activeChoice;
    update("compute", {
      compute_architecture_id: chosen?.architecture_id,
      compute_reference: chosen?.reference.reference_id,
      compute_pattern: chosen?.pattern_id as NetworkRequirement["compute_pattern"],
      compute_technology: chosen?.technology,
      access_wiring: chosen?.access_wiring,
      compact_reference_su: undefined,
    });
    setPendingSelections((previous) => {
      const remaining = { ...previous };
      delete remaining[activeGroup];
      return remaining;
    });
  };
  const displayReference = (ref: NonNullable<typeof reference>) =>
    ref.scalable_unit_size === 0 ? w("网络 SU 待核对", "Network SU pending") : w(
      `${ref.scalable_unit_size} ${ref.form_factor === "rack_scale_system" ? "柜" : "台"}／SU`,
      `${ref.scalable_unit_size} ${ref.form_factor === "rack_scale_system" ? "racks" : "servers"} per SU`,
    );
  const computeSettings = (
    <>
      <div
        className="space-y-2"
        role="group"
        aria-label={w("计算网选型", "Compute fabric selection")}
      >
        {choices.map((choice) => {
          const id = choice.architecture_id;
          if (!id) return null;
          const chosen = activeChoice?.architecture_id === id;
          const wiring = choice.access_wiring === "paired_rails"
            ? w("同面双 Rail · 32 台接线块", "Paired rails · 32-node wiring blocks")
            : choice.access_wiring === "basepod_ndr"
              ? w("双 QM9700 互联", "Dual QM9700 with inter-switch links")
              : w("参考接线", "Reference wiring");
          return (
            <Button
              key={id}
              type="button"
              variant={chosen ? "secondary" : "outline"}
              aria-pressed={chosen}
              className="h-auto w-full flex-col items-start gap-1 px-3 py-2 text-left whitespace-normal"
              onClick={() =>
                setPendingSelections((previous) => ({
                  ...previous,
                  [activeGroup]: id,
                }))
              }
            >
              <span>
                {choice.reference_sizing
                  ? `Spectrum-X · ${choice.reference_sizing.implementation}`
                  : choice.reference_layout ? w("Spectrum-X · 双平面", "Spectrum-X · Dual plane") : computeReferenceName(choice.reference.reference_id)}
                {!choice.reference_sizing && !choice.reference_layout ? ` · ${wiring}` : ""}
                <span className="ml-2 text-xs font-normal text-muted-foreground">
                  {id === selectedReference ? w("已选定", "Selected")
                    : !choice.feasible ? selectable(choice)
                      ? id === recommendedId ? w("推荐 · 光路待核", "Recommended · Optical paths pending") : w("备选 · 光路待核", "Alternative · Optical paths pending")
                      : w("待补条件", "Needs input")
                    : id === recommendedId ? w("推荐", "Recommended") : w("备选", "Alternative")}
                </span>
              </span>
              <span className="text-xs font-normal text-muted-foreground">
                {[
                  (
                    {
                      nvl72: "NVL72",
                      hgx_nvl8: "HGX NVL8",
                      other: w("其他", "Other"),
                    } as Record<string, string>
                  )[choice.reference.hardware_family ?? ""],
                  (
                    {
                      enterprise: "Enterprise RA",
                      dgx: "DGX RA",
                      ncp: "NCP RD",
                      partner: w("伙伴参考", "Partner RA"),
                    } as Record<string, string>
                  )[choice.reference.reference_track ?? ""],
                  choice.reference_sizing
                    ? [choice.reference_sizing.optical_technology==="pluggable" ? w("可插拔光模块","Pluggable optics") : choice.reference_sizing.optical_technology==="single_asic_cpo" ? w("单 ASIC CPO","Single-ASIC CPO") : choice.reference_sizing.optical_technology==="multi_asic_cpo" ? w("多 ASIC CPO","Multi-ASIC CPO") : choice.reference_sizing.implementation,
                       choice.reference_sizing.access_shuffle ? w("经 Shuffle 接入","Access via shuffle") : w("直连接入","Direct access"),
                       `${choice.reference_sizing.leaf_count} Leaf / ${choice.reference_sizing.spine_count} Spine`,
                       w(`每 ASIC 上联 ${choice.reference_sizing.uplinks_per_leaf} Lane`, `${choice.reference_sizing.uplinks_per_leaf} uplink lanes per ASIC`)].join(" · ")
                    : choice.reference_layout ? w(`${choice.reference_layout.tiers} 层 · 最多 ${choice.reference_layout.maximum_racks} 柜 · 第 ${choice.reference_layout.page} 页`, `${choice.reference_layout.tiers} tiers · up to ${choice.reference_layout.maximum_racks} racks · p. ${choice.reference_layout.page}`) : displayReference(choice.reference),
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
            </Button>
          );
        })}
        {selectedReference &&
          !choices.some(
            (choice) =>
              choice.architecture_id === selectedReference &&
              selectable(choice),
          ) &&
          !updatingRates && (
            <p role="status" className="text-sm text-muted-foreground">
              {w(
                "工程输入已变化，请重新确认本组选型。",
                "Engineering inputs have changed. Confirm this group again.",
              )}
            </p>
          )}
        {activeChoice?.recommendation && (
          <p className="text-sm text-foreground">
            {w(activeChoice.recommendation.reason, activeChoice.recommendation.reason_en)}
          </p>
        )}
        {canApply && (
          <Button type="button" onClick={confirmArchitecture}>
            <Check className="size-4" />
            {w("选用此方案", "Use this design")}
          </Button>
        )}
      </div>
      <div className="space-y-1 text-sm" aria-live="polite">
        {!activeChoice && !diagnosticChoice && !choices.length && (
          <p className="font-medium">
            {reference && effectiveCompute
              ? computeReferenceName(reference.reference_id)
              : recommendationState}
          </p>
        )}
        <p className="text-muted-foreground">
          {rates.isError
            ? null
            : updatingRates
              ? w("正在匹配已选型号…", "Matching selected hardware…")
              : activeChoice
                ? null
                : effectiveCompute
                  ? [
                      technology,
                      selectedPattern && w(...selectedPattern),
                      reference && displayReference(reference),
                    ]
                      .filter(Boolean)
                      .join(" · ")
                  : previewCompute?.architecture_missing
                    ? w(previewCompute.architecture_missing.split(" / ")[0], previewCompute.architecture_missing.split(" / ").at(-1) ?? "")
                    : undefined}
        </p>
      </div>
      {showOverrides && (
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={disabled}
          aria-expanded={showComputeConstraints}
          aria-controls="compute-selection-constraints"
          onClick={() => setShowComputeConstraints((current) => !current)}
        >
          {showComputeConstraints
            ? w("收起计算网约束", "Hide compute constraints")
            : w("调整计算网约束", "Edit compute constraints")}
        </Button>
      )}
      {showOverrides && showComputeConstraints && (
        <div
          id="compute-selection-constraints"
          className="space-y-3 border-t pt-3"
        >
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
  const explicitStorage = value.site_constraints?.storage_groups?.find(
    (row) => row.network_group === activeGroup,
  );
  const storagePreview = visibleRates?.find(
    (link) => link.effective_storage_requirement,
  );
  const storagePlan =
    explicitStorage ?? storagePreview?.effective_storage_requirement;
  const storageInput =
    storagePlan && !explicitStorage
      ? {
          ...value,
          site_constraints: {
            ...value.site_constraints,
            storage_groups: [
              ...(value.site_constraints?.storage_groups ?? []),
              storagePlan,
            ],
          },
        }
      : value;
  const mode = storageMode(storageInput, activeGroup);
  const storageLabel = {
    none: w("未规划存储接入", "No storage access"),
    dedicated: w("独立存储网", "Dedicated storage"),
    converged: w("存储与带内共网", "Converged storage"),
  }[mode];
  const storageIntent = storagePlan?.intent;
  const accessPreview = visibleRates?.find(
    (link) => link.link === "management_access",
  );
  const oobPreview = visibleRates?.find((link) => link.link === "oob_access");
  const accessSpeeds = accessPreview?.speeds_bps
    .map((rate) => `${rate / 1e9} Gbps`)
    .join(" / ");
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
  const canvas = {
    input: storageInput,
    group: activeGroup,
    demand: canvasDemand,
    computePattern: computePattern === "ethernet-octal-plane"
      ? w("八平面参考 · 待核对", "Octal-plane reference pending review")
      : [
          selectedPattern ? w(...selectedPattern) : "",
          activeChoice?.access_wiring === "paired_rails"
            ? w("同面双 Rail", "Paired rails")
            : activeChoice?.access_wiring === "basepod_ndr"
              ? w("双 QM9700 互联", "Dual QM9700")
              : "",
        ].filter(Boolean).join(" · "),
    computeTechnology: technology,
    dualPlane,
    separateRacks,
    pod: req("compute").compute_pod,
    sizing: activeChoice?.reference_sizing,
    referenceLayout: activeChoice?.feasible ? undefined : activeChoice?.reference_layout,
  } satisfies Omit<
    ComponentProps<typeof NetworkIntentCanvas>,
    "linkRates" | "w"
  >;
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
      anchor: "interactive-compute-architecture",
      summary: demand.compute.length
        ? [
            reference && effectiveCompute
              ? computeReferenceName(reference.reference_id)
              : recommendationState,
            technology,
          ].join(" · ")
        : w("尚无 GPU 计算设备组", "No GPU compute group"),
      description: w(
        "为当前网络组的 GPU 服务器和整柜系统设置计算网。",
        "Set the compute fabric for GPU servers and rack-scale systems in this network group.",
      ),
      content: demand.compute.length ? computeSettings : null,
    },
    {
      area: "access",
      icon: Server,
      title: w("CPU 与带内管理", "CPU and in-band management"),
      summary: demand.management.length
        ? [w(
            `${deviceCount(demand.management)} 台带内交换机`,
            `${deviceCount(demand.management)} in-band switches`,
          ), accessSpeeds].filter(Boolean).join(" · ")
        : w("尚无带内交换机", "No in-band switches"),
      description: w(
        `当前网络组：${networkName}。主机和交换机沿用设备需求中的用途及数量。`,
        `Scope: ${networkName}. Host and switch roles and quantities come from device requirements.`,
      ),
      content: (
        <>
          {demand.access.length > 0 &&
            accessPreview &&
            accessPreview.state !== "compatible" && (
              <p className="text-sm text-warning">
                {accessPreview.state === "endpoint_missing"
                  ? w(
                      "请在设备需求补充带内交换机。",
                      "Add an in-band switch in Device Demand.",
                    )
                  : w(
                      "请核对服务器和带内交换机型号的端口、介质及线速。",
                      "Check the ports, media and rates of the server and in-band switch models.",
                    )}
              </p>
            )}
          {[
            ...new Set(
              accessPreview?.architecture_evidence?.map((item) => item.title),
            ),
          ].map((title) => (
            <p key={title} className="text-xs text-muted-foreground">
              {title}
            </p>
          ))}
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
                  linkRates={updatingRates ? undefined : visibleRates}
                  effective={storagePreview?.effective_storage_requirement ??
                    (explicitStorage ? effective?.effective_storage_requirements?.find((item) => item.network_group === activeGroup) : undefined)}
                  hasHosts={
                    demand.hosts.length > 0 || demand.storage.length > 0
                  }
                />
                {storagePlan?.mode === "dedicated" && !storagePlan.intent && (
                  <p className="text-sm text-warning">
                    {w("本组尚未找到兼容的存储端点及线速，请核对已选设备和端口模式。", "No compatible storage endpoints and rates were found for this group. Check the selected devices and port modes.")}
                  </p>
                )}
                {storagePreview && (storageIntent?.solution === "ddn_ai400x3" || storageIntent?.solution === "vast_dase") &&
                  !storagePreview.architecture_evidence?.length && (
                    <p className="text-sm text-warning">
                      {w(
                        "知识包缺少该存储产品的部署参考，当前速率依据已登记端口。",
                        "The knowledge pack has no reference for this storage product. Rates use registered ports.",
                      )}
                    </p>
                  )}
                {[
                  ...new Set(
                    storagePreview?.architecture_evidence?.map(
                      (item) => item.title,
                    ),
                  ),
                ].map((title) => (
                  <p key={title} className="text-xs text-muted-foreground">
                    {title}
                  </p>
                ))}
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
          {[...new Set(oobPreview?.architecture_evidence?.map((item) => item.title))].map((title) => (
            <p key={title} className="text-xs text-muted-foreground">{title}</p>
          ))}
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
                optic_choices:
                  medium === "copper" ? undefined : value.optic_choices,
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
              change({
                ...value,
                cabling_method,
                cable_choices: undefined,
                optic_choices: undefined,
              })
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
          {(value.site_constraints?.optical_shuffle_routes?.length ||
            value.device_groups.some((group) =>
              group.asset_type === "patch_panel" ||
              ["compute", "training", "inference"].includes(group.purpose),
            )) ? (
            <ShuffleRouteInput value={value} change={change} disabled={disabled} />
          ) : null}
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
        <header className="flex flex-wrap items-center gap-2 border-b px-5 py-4">
          <Network className="size-5 text-primary" aria-hidden="true" />
          <h2 className="font-semibold">
            {w("网络连接要求", "Network requirements")}
          </h2>
          {hasInputs && (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="ml-auto"
              aria-expanded={showOverrides}
              onClick={() => setShowOverrides((show) => !show)}
            >
              {showOverrides
                ? w("收起可选调整", "Hide optional adjustments")
                : w("可选调整", "Optional adjustments")}
            </Button>
          )}
          {hasInputs && rates.isFetching && (
            <span role="status" className="text-sm text-muted-foreground">
              {w("正在匹配网络方案…", "Matching network designs…")}
            </span>
          )}
          {rates.isError && (
            <Button type="button" variant="outline" size="sm" onClick={() => void rates.refetch()}>
              {w("重试", "Retry")}
            </Button>
          )}
        </header>
        {rates.error && (
          <div className="px-5 pt-3">
            <ErrorNotice error={rates.error} />
          </div>
        )}
        {!hasInputs ? (
          <p className="px-5 py-4 text-sm text-muted-foreground">
            {w(
              "录入机房和设备后，按本期型号与工程约束计算网络候选。",
              "Add the room and equipment to calculate designs from their models and constraints.",
            )}
          </p>
        ) : (
          <div
            className={`grid items-start gap-5 p-5 ${demand.compute.length || groupKeys.length > 1 || showOverrides ? "xl:grid-cols-[minmax(230px,270px)_minmax(0,1fr)]" : ""}`}
          >
            {(demand.compute.length > 0 ||
              groupKeys.length > 1 ||
              showOverrides) && (
              <div className="divide-y border-y">
                {groupKeys.length > 1 && (
                  <div className="py-3">
                    <Choice
                      label={w("当前网络组", "Current network group")}
                      value={activeGroup}
                      options={groupKeys.map((key) => [
                        key,
                        networkGroupLabel(key, w),
                      ])}
                      onChange={setGroup}
                    />
                  </div>
                )}

                {settings.map(
                  ({
                    area,
                    icon: Icon,
                    title,
                    summary,
                    description,
                    content,
                    anchor,
                  }) =>
                    area === "compute" &&
                    !content &&
                    !showOverrides ? null : area === "compute" ? (
                      <section
                        key={area}
                        id={anchor}
                        tabIndex={-1}
                        className="space-y-3 px-1 py-4 focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        <h3 className="flex items-center gap-2 text-sm font-semibold">
                          <Cpu
                            className="size-4 text-primary"
                            aria-hidden="true"
                          />
                          {w("计算网架构", "Compute fabric architecture")}
                        </h3>
                        <div className="space-y-3">{content}</div>
                      </section>
                    ) : !showOverrides ? null : (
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
                          icon={Icon}
                          title={title}
                          summary={summary}
                          action={
                            {
                              access: w("设置带内网络", "Set in-band network"),
                              storage: w("设置存储网络", "Set storage network"),
                              oob: w("设置带外", "Set OOB"),
                              cabling: w("设置线缆", "Set cabling"),
                            }[area]
                          }
                          description={description}
                          disabled={disabled}
                          open={!disabled && editing === area}
                          onOpenChange={(open) =>
                            setEditing(open ? area : undefined)
                          }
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
                                <Button type="button">
                                  {w("完成设置", "Done")}
                                </Button>
                              </SheetClose>
                            </div>
                          </div>
                        </RoomSettingsSheet>
                      </div>
                    ),
                )}
              </div>
            )}
            <div className="min-w-0 overflow-hidden rounded-xl border bg-surface">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
                <div>
                  <h3 className="text-sm font-semibold">
                    {w("网络规划示意", "Network intent preview")}
                  </h3>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {activeChoice?.access_wiring === "paired_rails"
                      ? w(
                          "同面双 Rail。单台 Leaf 影响的节点较少，受影响节点损失同面两条 Rail。",
                          "Paired rails affect fewer nodes per leaf failure. Affected nodes lose two rails on that plane.",
                        )
                      : activeChoice?.access_wiring === "basepod_ndr"
                        ? w(
                            "节点分接两台互联交换机，互联和 UFM 共用交换机端口预算。",
                            "Nodes connect to both interconnected switches. UFM and inter-switch links share the port budget.",
                          )
                        : w(
                            "线旁标注兼容线速，具体端口随规划生成。",
                            "Labels show compatible link rates. Planning assigns individual ports.",
                          )}
                  </p>
                </div>
              </div>
              {(activeChoice ?? diagnosticChoice)?.findings?.length ? (
                <ul className="space-y-1 border-b bg-muted/30 px-4 py-3 text-sm">
                  {(activeChoice ?? diagnosticChoice)?.findings?.map(
                    (finding, index) => {
                      const [zh, en = zh] = finding.message.split(" / ", 2);
                      return (
                        <li key={`${finding.code}-${index}`}>{w(zh, en)}</li>
                      );
                    },
                  )}
                </ul>
              ) : null}
              {rates.data ? (
                <NetworkIntentCanvas
                  {...canvas}
                  linkRates={visibleRates}
                  w={w}
                />
              ) : updatingRates ? (
                <p role="status" className="px-4 py-6 text-sm text-muted-foreground">
                  {w("正在读取网络方案…", "Loading network designs…")}
                </p>
              ) : null}

              <AssemblyWiringTable rows={oobPreview?.assembly_wiring} w={w} />
              {activeChoice?.reference_sizing && (
                <RubinReferenceParameters key={activeChoice.architecture_id} sizing={activeChoice.reference_sizing} evidence={activeChoice.evidence} w={w} />
              )}
              {((!activeChoice?.reference_sizing && activeChoice?.evidence?.[0]) ||
                (storageIntent && storagePreview?.architecture_evidence?.[0])) && (
                <div className="flex flex-wrap gap-x-4 gap-y-1 border-t px-4 py-2 text-xs text-muted-foreground">
                  {!activeChoice?.reference_sizing && activeChoice?.evidence?.[0] && (
                    <span>{activeChoice.reference_layout ? w(`NVIDIA NCP #${activeChoice.reference_layout.document_id} · 第 ${activeChoice.reference_layout.page} 页`, `NVIDIA NCP #${activeChoice.reference_layout.document_id} · p. ${activeChoice.reference_layout.page}`) : activeChoice.evidence[0].title}</span>
                  )}
                  {storageIntent && storagePreview?.architecture_evidence?.[0] && (
                    <span>{storagePreview.architecture_evidence[0].title}</span>
                  )}
                </div>
              )}
            </div>
          </div>
        )}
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
