import {
  computeProfiles,
  computePlatforms,
  platformName,
  rackScale,
  computeSummary,
  type ComputePlatform,
} from "./compute-platform";
import "./interactive-i18n";
import {
  useReactTable,
  getCoreRowModel,
  getSortedRowModel,
  getFilteredRowModel,
  type SortingState,
  type RowSelectionState,
  type ColumnDef,
} from "@tanstack/react-table";
import {
  defaultPlanningPolicy,
  newPlanningID,
  planningHeaders,
} from "./interactive-api";
import { useState, useRef, useMemo } from "react";
import { useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useMutation, type UseMutationResult } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import {
  Plus,
  Upload,
  Database,
  Copy,
  Undo2,
  Trash2,
  Settings2,
  Server,
  FileSpreadsheet,
  Loader2,
  Sparkles,
  MapPin,
  LayoutGrid,
  Cable,
  Plug,
} from "lucide-react";
import { DeviceBOM } from "./DeviceBOM";
import { DeviceMaterialEditor } from "./DeviceMaterialEditor";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@keel/ui/components/dropdown-menu";
import { DemandConfigurationPicker } from "./DemandConfigurationPicker";
import { ErrorNotice } from "../admin/common";
import { Field, Choice } from "./InteractiveFields";
import {
  syncRoomPowerMembership,
  updateRoomPowerGroups,
} from "./RoomPowerSettings";
import { NetworkPlanningInputs, hasStorageDemand } from "./InteractiveNetwork";
import { reconcileNetworkScopes, storageMode } from "./network-demand";
import {
  inputAction,
  type PlanningInputTarget,
} from "./planning-review-findings";
import { RoomSettingsSheet } from "./RoomSettingsSheet";
import { RoomResourceWorkspace } from "./RoomResourceWorkspace";
import { RoomDrawingImport } from "./RoomDrawingImport";
export { Field, Choice } from "./InteractiveFields";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { ProjectRackReuse } from "./ProjectRackReuse";
import {
  mergeReusedRacks,
  mergeImportedRacks,
  applyRoomDraft,
  roomDraft,
  mergeDrawingRoom,
} from "./planning-resource-merge";
type S = components["schemas"];
export type PlanningInput = S["KickoffInteractiveInput"];
type Rack = S["KickoffInteractiveRackResource"];
type Group = S["KickoffInteractiveDeviceGroup"];
export const initialPlanningInput = (): PlanningInput => ({
  display_name: "",
  equipment_profiles: [],
  device_groups: [],
  resources: [],
  constraints: [],
  objectives: [],
  network_technology: "recommend",
  include_oob: true,
  include_storage: false,
  policy: { ...defaultPlanningPolicy },
  path_segments: [],
  room_layouts: [],
});
function intervals(text: string) {
  return text
    .split(/[;；,，\n]/)
    .map((x) => x.trim())
    .filter(Boolean)
    .map((x) => {
      const [a, b] = x.split(/[-–]/).map(Number);
      if (!Number.isFinite(a) || !Number.isFinite(b) || a < 1 || b < a)
        throw Error("U: " + x);
      return { start: a, height: b - a + 1 };
    });
}
const intervalText = (v: { start: number; height: number }[] | undefined) =>
  (v || []).map((x) => `${x.start}-${x.start + x.height - 1}`).join(";");
function IntervalInput({
  value,
  onChange,
  label,
}: {
  value: { start: number; height: number }[] | undefined;
  onChange: (v: { start: number; height: number }[]) => void;
  label: string;
}) {
  const [text, setText] = useState(intervalText(value));
  const [error, setError] = useState(false);
  return (
    <Input
      aria-label={label}
      value={text}
      aria-invalid={error}
      onChange={(e) => {
        setText(e.target.value);
        try {
          onChange(intervals(e.target.value));
          e.currentTarget.setCustomValidity("");
          setError(false);
        } catch {
          e.currentTarget.setCustomValidity(label + ": 1-8;15-42");
          setError(true);
        }
      }}
    />
  );
}
export function PlanningInputs({
  value,
  focus,
  references,
  computeModels,
  platformModels,
  effectiveSolution,
  demandCheck,
  onConfirmDesign,
  onReviewFocus,
  onChange,
  roomLayoutPending,
  setRoomLayoutPending,
  disabled,
}: {
  value: PlanningInput;
  focus?: PlanningInputTarget;
  references?: S["KickoffEngineeringReference"][];
  computeModels?: S["CmdbModelRevision"][];
  platformModels?: S["KickoffEngineeringCatalog"]["platform_model_ids"];
  effectiveSolution?: S["KickoffPlanningSolution"];
  demandCheck: UseMutationResult<
    S["KickoffDeviceDemandCheck"],
    Error,
    PlanningInput
  >;
  onConfirmDesign: (value: PlanningInput) => void;
  onReviewFocus: (target: PlanningInputTarget) => void;
  onChange: (v: PlanningInput) => void;
  roomLayoutPending: boolean;
  setRoomLayoutPending: (pending: boolean) => void;
  disabled: boolean;
}) {
  const { t, i18n } = useTranslation();
  const [inputParams, setInputParams] = useSearchParams();
  const [materialType, setMaterialType] = useState<"cable" | "optic">();
  const addGroupTrigger = useRef<HTMLButtonElement>(null);
  const requestedMode = inputParams.get("device_input");
  const deviceInputMode = requestedMode === "manual" ||
    (!requestedMode && focus && ["model", "devices", "placement"].includes(focus.focus)) ? "manual" : "bom";
  const setDeviceInputMode = (mode: string) => {
    setInputParams(prev => {
      const next = new URLSearchParams(prev);
      next.set("device_input", mode);
      return next;
    }, { replace: true });
  };
  const drawingApplied = !!value.room_layouts?.some((layout) => layout.drawing);
  const [roomMode, setRoomMode] = useState(() =>
    drawingApplied ||
    (focus?.focus !== "rack" &&
      new URLSearchParams(window.location.search).has("room_drawing"))
      ? "drawing"
      : "manual",
  );
  const [manualDraft, setManualDraft] =
    useState<ReturnType<typeof roomDraft>>();
  const [drawingDraft, setDrawingDraft] =
    useState<ReturnType<typeof roomDraft>>();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const boundPlatform = (revision?: S["CmdbModelRevision"]) =>
    revision?.specification.infrastructure?.compute_platform ??
    (revision && computePlatforms.find(p => platformModels?.[p]?.includes(revision.model_id)));
  const groupPlatform = (g: PlanningInput["device_groups"][number]) =>
    boundPlatform(computeModels?.find(m => m.model_revision_id === g.model_revision_id)) ?? g.platform;
  const currentDemandCheck = demandCheck.variables === value;
  const review =
    currentDemandCheck && demandCheck.isSuccess ? demandCheck.data : undefined;
  const reviewActions = new Map(
    review?.actions?.map((action) => [action.check, action]),
  );
  const demandAreas = {
    equipment: w("型号与数量", "Models and quantities"),
    compute: w("GPU 东西向", "GPU east–west"),
    access: w("CPU、管理与存储南北向", "CPU, management and storage"),
    oob: w("独立带外 OOB", "Independent OOB"),
    power: w("机房电力", "Room power"),
  };
  const purposes: [string, string][] = [
    ["compute", w("GPU计算", "GPU compute")],
    ["cpu_compute", w("CPU计算", "CPU compute")],
    ["storage", w("存储服务", "Storage service")],
    ["storage_backend", w("存储后端", "Storage backend")],
    ["management", w("管理服务", "Management service")],
    [
      "fabric_management",
      w("InfiniBand 管理（UFM）", "InfiniBand management (UFM)"),
    ],
    ["oob", w("带外管理", "Out-of-band management")],
  ];
  const allowedPurpose = (type: string, key: string) =>
    type === "switch"
      ? ["compute", "storage", "storage_backend", "management", "oob"].includes(
          key,
        )
      : type === "server"
        ? [
            "compute",
            "cpu_compute",
            "storage",
            "management",
            "fabric_management",
          ].includes(key)
        : type === "rack_scale_system"
          ? key === "compute"
          : type === "storage"
            ? key === "storage"
            : false;
  const purposeOptions = (type: string): [string, string][] =>
    purposes
      .filter(([key]) => allowedPurpose(type, key))
      .map(([key, label]) => [
        key,
        type === "switch"
          ? (
              {
                compute: w("计算网络", "Compute network"),
                storage: w("存储网络", "Storage network"),
                storage_backend: w("存储后端交换机", "Storage backend switch"),
                management: w("主机管理网络", "Host management network"),
                oob: w("带外管理", "Out-of-band management"),
              } as Record<string, string>
            )[key]
          : type === "storage"
            ? w("存储", "Storage")
            : label,
      ]);
  const displayPurpose = (purpose: string) =>
    ["training", "inference"].includes(purpose) ? "compute" : purpose;
  const purposePatch = (g: Group, purpose: string): Partial<Group> => ({
    purpose,
    converged_ports: purpose === g.purpose ? g.converged_ports : undefined,
    converged_service: purpose === g.purpose ? g.converged_service : undefined,
    ...(purpose === "cpu_compute" && g.platform
      ? {
          platform: undefined,
          model_revision_id: undefined,
          model_description: "",
        }
      : purpose !== "compute" && g.platform
        ? { platform: undefined }
        : {}),
    role:
      purpose === "fabric_management"
        ? "fabric_manager"
        : purpose === "cpu_compute"
          ? "cpu_compute"
          : purpose === "storage_backend"
            ? "storage_backend_switch"
            : purpose === "storage"
              ? g.asset_type === "switch"
                ? "storage_switch"
                : g.asset_type === "server"
                  ? "storage_server"
                  : undefined
              : purpose === "oob" && g.asset_type === "switch"
                ? "oob_switch"
                : purpose === "management"
                  ? g.asset_type === "switch"
                    ? "management_switch"
                    : g.asset_type === "server"
                      ? "management_server"
                      : undefined
                  : undefined,
  });
  const tr = (key: string) => t("interactive." + key);
  const [history, setHistory] = useState<PlanningInput[]>([]);
  const focusGroupIndex = value.device_groups.findIndex(
    (group) => group.group_key === focus?.subject,
  );
  const [edit, setEdit] = useState<{
    kind: "rack" | "group" | "constraints";
    index: number;
  } | null>(() => {
    if (disabled || !focus?.subject) return null;
    if (focus.focus === "rack") {
      const index = value.resources.findIndex(
        (rack) => rack.resource_key === focus.subject,
      );
      return index >= 0 ? { kind: "rack", index } : null;
    }
    if (focusGroupIndex < 0) return null;
    if (focus.focus === "model")
      return { kind: "group", index: focusGroupIndex };
    if (focus.focus === "placement")
      return { kind: "constraints", index: focusGroupIndex };
    return null;
  });
  const [exactUText, setExactUText] = useState(
    () =>
      value.device_groups[focusGroupIndex]?.fixed_u_positions?.join(", ") ?? "",
  );
  const [catalog, setCatalog] = useState(false);
  const [showRackExceptions, setShowRackExceptions] = useState(false);
  const [paste, setPaste] = useState("");
  const [importOpen, setImportOpen] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);
  const importTriggerRef = useRef<HTMLButtonElement>(null);
  const reuseTriggerRef = useRef<HTMLButtonElement>(null);
  const editorTriggerRef = useRef<HTMLElement | null>(null);
  const openEditor = (
    kind: "rack" | "group" | "constraints",
    index: number,
    trigger?: HTMLElement,
  ) => {
    editorTriggerRef.current =
      trigger || (document.activeElement as HTMLElement);
    if (kind === "constraints")
      setExactUText(
        value.device_groups[index]?.fixed_u_positions?.join(", ") ?? "",
      );
    setEdit({ kind, index });
  };
  const [groupFilter, setGroupFilter] = useState("");
  const [groupSorting, setGroupSorting] = useState<SortingState>([]);
  const [groupSelection, setGroupSelection] = useState<RowSelectionState>({});
  const [bulkPurpose, setBulkPurpose] = useState("");
  const groupColumns = useMemo<ColumnDef<Group & { index: number }>[]>(
    () =>
      [
        "group_key",
        "asset_type",
        "model_description",
        "quantity",
        "purpose",
      ].map((accessorKey) => ({ accessorKey })),
    [],
  );
  const groupData = useMemo(
    () => value.device_groups.map((g, index) => ({ ...g, index })),
    [value.device_groups],
  );
  const groupTable = useReactTable({
    data: groupData,
    autoResetPageIndex: false,
    columns: groupColumns,
    getRowId: (r) => String(r.index),
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    state: {
      sorting: groupSorting,
      globalFilter: groupFilter,
      rowSelection: groupSelection,
    },
    onSortingChange: setGroupSorting,
    onGlobalFilterChange: setGroupFilter,
    onRowSelectionChange: setGroupSelection,
  });
  const editedGroup =
    edit?.kind === "group" ? value.device_groups[edit.index] : undefined;
  const showStorageBond =
    editedGroup &&
    [
      "server",
      "management_server",
      "compute_tray",
      "rack_scale_system",
      "storage",
      "storage_appliance",
    ].includes(editedGroup.asset_type) &&
    (storageMode(value, editedGroup.network_group ?? "") !== "none" ||
      value.device_groups.some((group) =>
        (group.network_group ?? "") === (editedGroup.network_group ?? "") &&
        (group.role === "storage_switch" || group.purpose === "storage" || group.asset_type.startsWith("storage")),
      ));
  const change = (v: PlanningInput) => {
    setGroupSelection({});
    setHistory((h) => [...h.slice(-19), value]);
    if (
      v.resources !== value.resources ||
      v.room_layouts !== value.room_layouts
    )
      v = syncRoomPowerMembership(v, value);
    if ((v.device_groups !== value.device_groups || v.material_demands !== value.material_demands ||
      v.resources !== value.resources || v.room_layouts !== value.room_layouts) &&
      v.site_constraints?.network_requirements?.some(r => !!r.compute_architecture_id)) {
      v = { ...v, site_constraints: { ...v.site_constraints,
        network_requirements: v.site_constraints.network_requirements.map(r => r.compute_architecture_id ? {
          ...r, compute_architecture_id: undefined, compute_reference: undefined,
          compute_pattern: undefined, compute_technology: undefined, access_wiring: undefined,
          access_group_nodes: undefined, compact_reference_su: undefined,
        } : r),
      } };
    }
    v = computeProfiles(reconcileNetworkScopes(v, value));
    onChange(
      v.device_groups !== value.device_groups && !hasStorageDemand(v)
        ? { ...v, include_storage: false }
        : v,
    );
  };
  const planningPower = {
    policy: value.policy ?? defaultPlanningPolicy,
    onChange: (policy: NonNullable<PlanningInput["policy"]>) =>
      change({ ...value, policy }),
    initialOpen: focus?.focus === "power-reserve",
  };
  const rack = (n: number, patch: Partial<Rack>) =>
    change({
      ...value,
      resources: value.resources.map((r, i) =>
        i === n
          ? {
              ...r,
              ...patch,
            }
          : r,
      ),
    });
  const group = (n: number, patch: Partial<Group>) =>
    change({
      ...value,
      device_groups: value.device_groups.map((r, i) =>
        i === n
          ? {
              ...r,
              ...patch,
              ...("model_revision_id" in patch &&
              patch.model_revision_id !== r.model_revision_id
                ? {
                    port_modes: undefined,
                    storage_bond_ports: undefined,
                  }
                : {}),
            }
          : r,
      ),
    });
  const [mappings, setMappings] = useState<S["KickoffPlanningColumnMap"][]>([]);
  const upload = useMutation({
    mutationFn: async (file: File) => {
      const form = new FormData();
      form.append("file", file);
      const response = await fetch("/api/v1/kickoff/interactive/resources", {
        method: "POST",
        credentials: "same-origin",
        headers: planningHeaders(),
        body: form,
      });
      const data = await response.json();
      if (!response.ok) throw Error(data.message || data.code);
      return data as S["KickoffPlanningUpload"];
    },
    onSuccess: (data) => {
      setImportOpen(false);
      setMappings(
        data.sheets.map((s) => {
          const roomSheet = s.headers.some((h) =>
            ["row_counts", "row_count", "racks_per_row"].includes(h),
          );
          const pathSheet = [
            "segment_key",
            "from_node",
            "to_node",
            "length_m",
          ].every((h) => s.headers.includes(h));
          const feedSheet =
            s.headers.includes("feed_key") && s.headers.includes("capacity_w");
          const pduSheet =
            s.headers.includes("pdu_key") && s.headers.includes("feed_key");
          const occupancySheet =
            s.headers.includes("u_height") && s.headers.includes("state");
          const names = [
            "resource_key",
            "u_start",
            "u_end",
            "room",
            "row",
            "site",
            "available_power_w",
            "model_revision_id",
            "rack_ci_id",
            "path_node",
            "row_order",
            "cable_exit",
            "display_name",
            "failure_domain",
            "feed_key",
            "capacity_w",
            "existing_load_w",
            "reserved_w",
            "pdu_key",
            "available_outlets",
            "u_height",
            "state",
            "face",
            "segment_key",
            "from_node",
            "to_node",
            "length_m",
            "available_cables",
            "identified_passive_loss_db",
            "kind",
            "media",
            ...(roomSheet
              ? [
                  "row_counts",
                  "row_count",
                  "racks_per_row",
                  "rack_gap_m",
                  "cold_aisle_m",
                  "hot_aisle_m",
                  "service_aisle_m",
                  "arrangement",
                  "routing_kind",
                  "routing_offset_m",
                  "cross_row_at",
                  "room_width_m",
                  "room_depth_m",
                ]
              : []),
          ];
          return {
            sheet: s.sheet,
            dataset: roomSheet
              ? "rooms"
              : pathSheet
                ? "paths"
                : feedSheet
                  ? "feeds"
                  : pduSheet
                    ? "pdus"
                    : occupancySheet
                      ? "occupancy"
                      : "racks",
            columns: Object.fromEntries(
              s.headers.filter((h) => names.includes(h)).map((h) => [h, h]),
            ),
          };
        }),
      );
    },
  });
  const mapped = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/interactive/resources/map", {
          params: { header: planningHeaders() },
          headers: { "Idempotency-Key": newPlanningID() },
          body: {
            source_document_id: upload.data!.source_document_id,
            mappings,
          },
        }),
      ),
    onSuccess: (data) => {
      const appliedDrawing = value.room_layouts?.some((l) => l.drawing);
      const resourceKeys = new Set(value.resources.map((r) => r.resource_key));
      const rackIds = new Set(
        value.resources.flatMap((r) => (r.rack_ci_id ? [r.rack_ci_id] : [])),
      );
      const imported = appliedDrawing
        ? data.resources.filter(
            (r) =>
              resourceKeys.has(r.resource_key) ||
              (!!r.rack_ci_id && rackIds.has(r.rack_ci_id)),
          )
        : data.resources;
      if (appliedDrawing && imported.length !== data.resources.length) {
        data.issues.push({
          code: "RACK_REFERENCE_MISSING",
          severity: "warning",
          scope: "input",
          subject: "",
          count: data.resources.length - imported.length,
          message: w(
            "有补充行未匹配机柜，请使用本方案的机柜键或 CI ID。",
            "Some supplemental rows have no matching rack. Use the current plan's rack key or CI ID.",
          ),
        });
      }
      change({
        ...value,
        resources: mergeImportedRacks(value.resources, imported),
        device_groups: [
          ...new Map(
            [...value.device_groups, ...data.device_groups].map((g) => [
              g.group_key,
              g,
            ]),
          ).values(),
        ],
        path_segments: [
          ...new Map(
            [...(value.path_segments || []), ...data.path_segments].map((p) => [
              p.segment_key,
              p,
            ]),
          ).values(),
        ],
        room_layouts: [
          ...new Map(
            [
              ...(value.room_layouts || []),
              ...(!appliedDrawing ? data.room_layouts || [] : []).map(
                (layout) => ({
                  ...layout,
                  layout_id:
                    value.room_layouts?.find(
                      (old) =>
                        old.room === layout.room &&
                        (old.site || "") === (layout.site || ""),
                    )?.layout_id || layout.layout_id,
                }),
              ),
            ].map((layout) => [
              JSON.stringify([layout.site || "", layout.room]),
              layout,
            ]),
          ).values(),
        ],
        resource_source_ids: [
          ...(value.resource_source_ids || []),
          data.source_document_id,
        ],
      });
      upload.reset();
    },
  });
  const datasets = [
    "racks",
    "devices",
    "feeds",
    "paths",
    "pdus",
    "occupancy",
    "rooms",
  ] as const;
  const fields: Record<string, string[]> = {
    racks: [
      "resource_key",
      "rack_ci_id",
      "model_revision_id",
      "site",
      "room",
      "row",
      "u_start",
      "u_end",
      "available_power_w",
      "path_node",
      "row_order",
      "cable_exit",
      "display_name",
      "failure_domain",
    ],
    devices: [
      "group_key",
      "asset_type",
      "model_description",
      "model_revision_id",
      "quantity",
      "purpose",
      "role",
      "network_group",
      "psu_feeds",
      "storage_bond_ports",
    ],
    feeds: [
      "resource_key",
      "feed_key",
      "capacity_w",
      "existing_load_w",
      "reserved_w",
      "failure_domain",
    ],
    paths: [
      "segment_key",
      "from_node",
      "to_node",
      "length_m",
      "kind",
      "media",
      "available_cables",
      "identified_passive_loss_db",
    ],
    rooms: [
      "site",
      "room",
      "model_revision_id",
      "row_counts",
      "row_count",
      "racks_per_row",
      "rack_gap_m",
      "cold_aisle_m",
      "hot_aisle_m",
      "service_aisle_m",
      "arrangement",
      "routing_kind",
      "routing_offset_m",
      "cross_row_at",
      "room_width_m",
      "room_depth_m",
    ],
    pdus: [
      "resource_key",
      "pdu_key",
      "feed_key",
      "model_revision_id",
      "available_outlets",
    ],
    occupancy: ["resource_key", "u_start", "u_height", "state", "face"],
  };
  const fieldNames: Record<string, string> = {
    row_counts: t("roomLayout.counts"),
    row_count: t("roomLayout.rows"),
    racks_per_row: t("roomLayout.perRow"),
    rack_gap_m: t("roomLayout.rackGap"),
    cold_aisle_m: t("roomLayout.coldGap"),
    hot_aisle_m: t("roomLayout.hotGap"),
    service_aisle_m: t("roomLayout.serviceGap"),
    arrangement: t("roomLayout.arrangement"),
    routing_kind: t("roomLayout.routing"),
    routing_offset_m: t("roomLayout.routingOffset"),
    cross_row_at: t("roomLayout.crossing"),
    room_width_m: t("roomLayout.width"),
    room_depth_m: t("roomLayout.depth"),
    kind: tr("layoutKind"),
    media: tr("permittedMedia"),
    cable_exit: tr("cableExit"),
    resource_key: tr("rack"),
    rack_ci_id: "CI ID",
    model_revision_id: tr("model"),
    site: "Site",
    room: tr("room"),
    row: tr("row"),
    u_start: "U Start",
    u_end: "U End",
    available_power_w: tr("power"),
    path_node: tr("pathNode"),
    row_order: tr("rowOrder"),
    group_key: tr("group"),
    asset_type: tr("type"),
    model_description: tr("modelDescription"),
    quantity: tr("quantity"),
    purpose: tr("purpose"),
    role: tr("role"),
    feed_key: "Feed",
    capacity_w: "Capacity (W)",
    existing_load_w: "Existing load (W)",
    reserved_w: "Reserved (W)",
    segment_key: "Segment",
    from_node: "From",
    to_node: "To",
    length_m: "Length (m)",
    pdu_key: "PDU",
    u_height: "U Height",
    state: tr("status"),
  };
  return (
    <form id="interactive-input-form" onSubmit={(e) => e.preventDefault()}>
      <fieldset disabled={disabled} className="space-y-7">
        <div className="grid gap-5 md:grid-cols-[1fr_1fr]">
          <Field label={tr("name")}>
            <Input
              value={value.display_name}
              onChange={(e) =>
                change({ ...value, display_name: e.target.value })
              }
              disabled={disabled}
            />
          </Field>
          <Field label={w("计算平台", "Compute platforms")}>
            <div className="flex min-h-9 flex-wrap items-center gap-2">
              {[
                ...new Set(
                  value.device_groups.flatMap((g) =>
                    groupPlatform(g) ? [groupPlatform(g)!] : [],
                  ),
                ),
              ].map((p) => (
                <span
                  key={p}
                  className="rounded-md bg-primary/10 px-2 py-1 text-sm font-medium text-primary"
                >
                  {platformName(p)}
                </span>
              ))}
              {value.device_groups
                .filter((g) => g.asset_type === "rack_scale_system" && !groupPlatform(g) && g.model_revision_id)
                .map((g) => (
                  <span key={g.group_key}
                    className="rounded-md bg-primary/10 px-2 py-1 text-sm font-medium text-primary">
                    {g.model_description || w("已选整柜配置", "Rack-scale configuration selected")}
                  </span>
                ))}
              {!value.device_groups.some((g) => groupPlatform(g) ||
                (g.asset_type === "rack_scale_system" && g.model_revision_id)) && (
                <span className="text-sm text-muted-foreground">
                  {w(
                    "在设备需求中选择平台与型号",
                    "Choose a platform and configuration in equipment requirements",
                  )}
                </span>
              )}
            </div>
          </Field>
        </div>
        <section
          id="interactive-room-resources"
          tabIndex={-1}
          className="scroll-mt-4 overflow-hidden rounded-xl border bg-card focus-visible:ring-2 focus-visible:ring-ring"
        >
          <div className="flex flex-wrap items-center justify-between gap-3 border-b p-5">
            <div>
              <h2 className="flex items-center gap-2 font-semibold">
                <LayoutGrid
                  className="size-5 text-primary"
                  aria-hidden="true"
                />
                {tr("resources")}
                <span className="text-sm font-normal text-muted-foreground">
                  {value.resources.length} {tr("racks")}
                </span>
              </h2>
              <p className="mt-1.5 text-xs text-muted-foreground">
                {tr("resourceHint")}
              </p>
            </div>
          </div>
          <Tabs value={roomMode} onValueChange={setRoomMode} className="gap-0">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b px-5 py-3">
              <TabsList aria-label={tr("resources")}>
                <TabsTrigger value="manual">
                  {t("roomDrawing.manual")}
                </TabsTrigger>
                <TabsTrigger value="drawing" disabled={roomLayoutPending}>
                  {t("roomDrawing.import")}
                </TabsTrigger>
              </TabsList>
              <div
                className={
                  (roomMode === "manual" && !drawingApplied) ||
                  (roomMode === "drawing" && drawingApplied)
                    ? "flex flex-wrap gap-2"
                    : "hidden"
                }
              >
                <input
                  ref={fileRef}
                  type="file"
                  className="hidden"
                  accept=".xlsx,.csv"
                  onChange={(e) => {
                    const f = e.target.files?.[0];
                    if (f) upload.mutate(f);
                    e.target.value = "";
                  }}
                />
                {drawingApplied && (
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={upload.isPending || disabled}
                    ref={importTriggerRef}
                    onClick={() => setImportOpen(true)}
                  >
                    <Upload className="size-4" />
                    {w("导入机柜补充数据", "Import rack supplements")}
                  </Button>
                )}
                {!drawingApplied && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={disabled}
                    ref={reuseTriggerRef}
                    onClick={() => setCatalog(true)}
                  >
                    <Database className="size-4" />
                    {tr("reuseProjectRacks")}
                  </Button>
                )}
              </div>
            </div>
            <TabsContent
              value="drawing"
              forceMount
              className={roomMode === "drawing" ? "min-w-0" : "hidden"}
            >
              {mapped.data?.issues.length ? (
                <div
                  role="status"
                  className="space-y-1 border-b px-5 py-3 text-sm text-warning"
                >
                  {mapped.data.issues.map((i, n) => (
                    <p key={n}>{i.message}</p>
                  ))}
                </div>
              ) : null}
              <ErrorNotice error={upload.error || mapped.error} />
              <RoomDrawingImport
                active={roomMode === "drawing"}
                disabled={disabled}
                roomInputs={value}
                planningPower={{
                  ...planningPower,
                  initialOpen:
                    roomMode === "drawing" && planningPower.initialOpen,
                }}
                onPower={(keys, patch) => {
                  const target = new Set(keys);
                  change({
                    ...value,
                    resources: value.resources.map((r) =>
                      target.has(r.resource_key) ? { ...r, ...patch } : r,
                    ),
                  });
                }}
                onSharedPower={(room, patch) =>
                  change(updateRoomPowerGroups(value, room, patch))
                }
                onApply={(data, power) => {
                  const next = mergeDrawingRoom(
                    drawingApplied
                      ? value
                      : applyRoomDraft(value, drawingDraft),
                    data,
                    t("roomDrawing.sameRoom"),
                    power,
                  );
                  if (!drawingApplied) setManualDraft(roomDraft(value));
                  change(next);
                }}
              />
            </TabsContent>
            <TabsContent
              value="manual"
              forceMount
              className={roomMode === "manual" ? "min-w-0" : "hidden"}
            >
              {drawingApplied ? (
                <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
                  <p className="text-sm text-muted-foreground">
                    {t("roomDrawing.drawingActive")}
                  </p>
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    disabled={disabled}
                    onClick={() => {
                      setDrawingDraft(roomDraft(value));
                      change(applyRoomDraft(value, manualDraft));
                    }}
                  >
                    {t("roomDrawing.useManual")}
                  </Button>
                </div>
              ) : (
                <>
                  <ErrorNotice error={upload.error || mapped.error} />
                  {mapped.data && mapped.data.issues.length > 0 && (
                    <div className="border-b px-5 py-3 text-sm text-warning">
                      <h3 className="font-medium">
                        {tr("issues")} · {mapped.data.issues.length}
                      </h3>
                      {mapped.data.issues.map((issue, i) => (
                        <p key={i} className="mt-2 text-xs">
                          {issue.subject}: {issue.message}
                        </p>
                      ))}
                    </div>
                  )}
                  <RoomResourceWorkspace
                    key={(value.resource_source_ids || []).join(",")}
                    active={roomMode === "manual"}
                    planningPower={{
                      ...planningPower,
                      initialOpen:
                        roomMode === "manual" && planningPower.initialOpen,
                    }}
                    initialRackKey={
                      focus?.focus === "rack-layout" ? focus.subject : undefined
                    }
                    value={value}
                    onChange={change}
                    pending={roomLayoutPending}
                    onPendingChange={setRoomLayoutPending}
                    disabled={disabled}
                  >
                    <RoomSettingsSheet
                      icon={Server}
                      title={t("roomLayout.exceptions")}
                      summary={w(
                        `${value.resources.length} 个机柜可单独调整`,
                        `${value.resources.length} racks available for individual adjustment`,
                      )}
                      action={w("查看柜位清单", "View rack list")}
                      description={t("roomLayout.exceptionHint")}
                      triggerId="interactive-rack-settings"
                      disabled={disabled || !value.resources.length}
                      open={showRackExceptions}
                      onOpenChange={setShowRackExceptions}
                      wide
                    >
                      <div className="overflow-x-auto rounded-lg border">
                        <table className="w-full text-left text-sm">
                          <thead className="bg-muted/70 text-xs text-muted-foreground">
                            <tr>
                              {[
                                "rack",
                                "room",
                                "row",
                                "availableU",
                                "power",
                                "model",
                              ].map((k) => (
                                <th key={k} className="px-4 py-3 font-medium">
                                  {k === "modelDescription"
                                    ? w("型号配置", "Model configuration")
                                    : tr(k)}
                                </th>
                              ))}
                              <th />
                            </tr>
                          </thead>
                          <tbody>
                            {value.resources.map((r, n) => (
                              <tr
                                key={n}
                                id={"interactive-rack-" + r.resource_key}
                                tabIndex={-1}
                                className={`scroll-mt-4 border-t transition-colors hover:bg-accent/30 ${focus?.focus === "rack" && focus.subject === r.resource_key ? "bg-primary/5" : ""}`}
                              >
                                <td className="px-4 py-2">
                                  <Input
                                    aria-label={tr("rack")}
                                    className="h-9 w-28"
                                    value={r.resource_key}
                                    onChange={(e) =>
                                      rack(n, {
                                        resource_key: e.target.value,
                                      })
                                    }
                                  />
                                </td>
                                <td className="px-4 py-2">
                                  <Input
                                    className="h-9 w-28"
                                    value={r.room || ""}
                                    onChange={(e) =>
                                      rack(n, { room: e.target.value })
                                    }
                                  />
                                </td>
                                <td className="px-4 py-2">
                                  <Input
                                    className="h-9 w-24"
                                    value={r.row || ""}
                                    onChange={(e) =>
                                      rack(n, { row: e.target.value })
                                    }
                                  />
                                </td>
                                <td className="px-4 py-2">
                                  <IntervalInput
                                    key={"interval-" + n}
                                    value={r.available_u}
                                    onChange={(v) =>
                                      rack(n, { available_u: v })
                                    }
                                    label={tr("availableU")}
                                  />
                                </td>
                                <td className="px-4 py-2">
                                  <Input
                                    className="h-9 w-32"
                                    type="number"
                                    min="0"
                                    value={r.available_power_w ?? ""}
                                    onChange={(e) =>
                                      rack(n, {
                                        available_power_w:
                                          e.target.value === ""
                                            ? undefined
                                            : Number(e.target.value),
                                      })
                                    }
                                  />
                                </td>
                                <td className="px-4 py-2">
                                  <Button
                                    variant="ghost"
                                    size="sm"
                                    onClick={() => {
                                      setShowRackExceptions(false);
                                      openEditor(
                                        "rack",
                                        n,
                                        document.getElementById(
                                          "interactive-rack-settings",
                                        ) ?? undefined,
                                      );
                                    }}
                                  >
                                    {t("roomLayout.singleRackEdit")}
                                  </Button>
                                </td>
                                <td className="px-3">
                                  <Button
                                    variant="ghost"
                                    size="icon"
                                    aria-label={tr("remove")}
                                    onClick={() =>
                                      change({
                                        ...value,
                                        resources: value.resources.filter(
                                          (_, i) => i !== n,
                                        ),
                                      })
                                    }
                                  >
                                    <Trash2 className="size-3.5" />
                                  </Button>
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                      {!value.resources.length && (
                        <div className="flex flex-col items-center gap-3 p-10 text-muted-foreground">
                          <FileSpreadsheet className="size-7" />
                          <p className="text-sm">{tr("noResources")}</p>
                        </div>
                      )}
                    </RoomSettingsSheet>
                  </RoomResourceWorkspace>
                </>
              )}
            </TabsContent>
          </Tabs>
        </section>
        <section
          id="interactive-device-demand"
          tabIndex={-1}
          aria-labelledby="interactive-device-demand-title"
          className="scroll-mt-4 overflow-hidden rounded-xl border bg-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <div className="flex items-center justify-between border-b p-5">
            <h2 className="flex items-center gap-2 font-semibold">
              <Server className="size-5 text-primary" aria-hidden="true" />
              <span id="interactive-device-demand-title">{tr("devices")}</span>
              <span className="text-sm font-normal text-muted-foreground">
                {computeSummary(value, i18n.language.startsWith("zh"))}
              </span>
            </h2>
          </div>
          <Tabs value={deviceInputMode} onValueChange={setDeviceInputMode}>
            <div className="border-b px-5 py-3">
              <TabsList aria-label={w("设备需求录入方式", "Equipment input method")}>
                <TabsTrigger value="bom">
                  <FileSpreadsheet className="size-4" />
                  {w("客户 BOM 识别", "Customer BOM recognition")}
                </TabsTrigger>
                <TabsTrigger value="manual">
                  <Server className="size-4" />
                  {w("需求清单与手动录入", "Demand list & manual entry")}
                </TabsTrigger>
              </TabsList>
            </div>
            <TabsContent value="bom" className="m-0">
              <DeviceBOM value={value} change={change} disabled={disabled} w={w}
                onApplied={() => setDeviceInputMode("manual")} />
            </TabsContent>
            <TabsContent value="manual" className="m-0">
            <div className="flex flex-wrap justify-end gap-2 border-b px-5 py-3">
              <Button
                variant="outline"
                size="sm"
                onClick={() => demandCheck.mutate(value)}
                disabled={
                  disabled ||
                  !value.device_groups.length ||
                  demandCheck.isPending
                }
              >
                {demandCheck.isPending ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Sparkles className="size-4" />
                )}
                {w("核查设备需求", "Review device demand")}
              </Button>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  const last = history.at(-1);
                  if (last) {
                    onChange(last);
                    setHistory(history.slice(0, -1));
                  }
                }}
                disabled={!history.length}
              >
                <Undo2 className="size-4" />
                {tr("undo")}
              </Button>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button ref={addGroupTrigger} variant="outline" size="sm" disabled={disabled}>
                    <Plus className="size-4" />
                    {tr("addGroup")}
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" className="min-w-44">
                  <DropdownMenuItem
                    disabled={!value.resources.length}
                    onSelect={() => change({
                      ...value,
                      device_groups: [
                        ...value.device_groups,
                        {
                          group_key: `GROUP-${value.device_groups.length + 1}`,
                          asset_type: "server",
                          model_description: "",
                          quantity: 1,
                          purpose: "compute",
                        },
                      ],
                    })}
                  >
                    <Server className="size-4" />
                    {w("添加设备", "Add equipment")}
                  </DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => setMaterialType("cable")}>
                    <Cable className="size-4" />
                    {w("添加线缆", "Add cable")}
                  </DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => setMaterialType("optic")}>
                    <Plug className="size-4" />
                    {w("添加光模块", "Add optic")}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
            {materialType && (
              <DeviceMaterialEditor
                key={materialType} type={materialType} value={value} change={change}
                onClose={() => setMaterialType(undefined)}
                trigger={addGroupTrigger} disabled={disabled} w={w}
              />
            )}
          <div className="flex flex-wrap items-center gap-3 border-b px-4 py-3">
            <Input
              className="h-9 max-w-xs"
              aria-label={tr("filter")}
              placeholder={tr("filter")}
              value={groupFilter}
              onChange={(e) => setGroupFilter(e.target.value)}
            />
            {groupTable.getSelectedRowModel().rows.length > 0 && (
              <>
                <span className="text-xs text-muted-foreground">
                  {groupTable.getSelectedRowModel().rows.length} {tr("group")}
                </span>
                <Choice
                  label={tr("purpose")}
                  value={bulkPurpose}
                  onChange={setBulkPurpose}
                  options={purposes.filter(([key]) =>
                    groupTable
                      .getSelectedRowModel()
                      .rows.every((row) =>
                        allowedPurpose(row.original.asset_type, key),
                      ),
                  )}
                />
                <Button
                  variant="outline"
                  size="sm"
                  disabled={
                    !bulkPurpose ||
                    !groupTable
                      .getSelectedRowModel()
                      .rows.every((row) =>
                        allowedPurpose(row.original.asset_type, bulkPurpose),
                      )
                  }
                  onClick={() =>
                    change({
                      ...value,
                      device_groups: value.device_groups.map((g, index) =>
                        groupSelection[String(index)]
                          ? { ...g, ...purposePatch(g, bulkPurpose) }
                          : g,
                      ),
                    })
                  }
                >
                  {tr("apply")}
                </Button>
              </>
            )}
          </div>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-muted/40 text-xs text-muted-foreground">
                <tr>
                  <th className="px-3">
                    <Checkbox
                      aria-label={tr("all")}
                      checked={groupTable.getIsAllRowsSelected()}
                      onCheckedChange={(v) =>
                        groupTable.toggleAllRowsSelected(v === true)
                      }
                    />
                  </th>
                  {[
                    "group",
                    "type",
                    "modelDescription",
                    "quantity",
                    "purpose",
                  ].map((k) => (
                    <th key={k} className="px-4 py-3 font-medium">
                      <button
                        type="button"
                        onClick={() =>
                          groupTable
                            .getColumn(
                              (
                                {
                                  group: "group_key",
                                  type: "asset_type",
                                  modelDescription: "model_description",
                                  quantity: "quantity",
                                  purpose: "purpose",
                                } as Record<string, string>
                              )[k],
                            )
                            ?.toggleSorting()
                        }
                      >
                        {k === "modelDescription"
                          ? w("型号配置", "Model configuration")
                          : tr(k)}
                      </button>
                    </th>
                  ))}
                  <th />
                </tr>
              </thead>
              <tbody>
                {groupTable.getRowModel().rows.map((tableRow) => {
                  const g = tableRow.original;
                  const n = g.index;
                  return (
                    <tr
                      key={n}
                      id={"interactive-group-" + g.group_key}
                      tabIndex={-1}
                      className={`scroll-mt-4 border-t hover:bg-accent/30 ${focus?.subject === g.group_key ? "bg-primary/5" : ""}`}
                    >
                      <td className="px-3">
                        <Checkbox
                          aria-label={tr("group") + " " + g.group_key}
                          checked={tableRow.getIsSelected()}
                          onCheckedChange={(v) =>
                            tableRow.toggleSelected(v === true)
                          }
                        />
                      </td>
                      <td className="px-4 py-2">
                        <Input
                          className="h-9 w-32"
                          value={g.group_key}
                          onChange={(e) =>
                            group(n, { group_key: e.target.value })
                          }
                        />
                      </td>
                      <td className="px-4 py-2">
                        <Choice
                          value={g.asset_type}
                          onChange={(v) =>
                            group(n, {
                              asset_type: v,
                              converged_service: undefined,
                              platform: undefined,
                              max_devices_per_rack: undefined,
                              model_revision_id: undefined,
                              model_description: "",
                              role: undefined,
                              purpose:
                                v === "storage"
                                  ? "storage"
                                  : ["pdu", "ups"].includes(v)
                                    ? "power"
                                    : v === "patch_panel" ? "passive_cabling" : "compute",
                            })
                          }
                          label={tr("type")}
                          options={[
                            "server",
                            "switch",
                            "storage",
                            "rack_scale_system",
                            "pdu",
                            "ups",
                            "patch_panel",
                            "other",
                          ].map((v) => [
                            v,
                            (
                              {
                                server: w("服务器", "Server"),
                                switch: w("交换机", "Switch"),
                                storage: w("存储设备", "Storage"),
                                rack_scale_system: w(
                                  "整柜系统",
                                  "Rack-scale system",
                                ),
                                pdu: "PDU",
                                ups: "UPS",
                                patch_panel: w("无源配线面板", "Passive patch panel"),
                                other: w("其他", "Other"),
                              } as Record<string, string>
                            )[v],
                          ])}
                        />
                      </td>
                      <td className="px-4 py-2">
                        {["server", "rack_scale_system"].includes(
                          g.asset_type,
                        ) &&
                          ["compute", "training", "inference"].includes(
                            g.purpose,
                          ) && (
                            <div className="mb-2">
                              <Choice
                                label={w("计算平台", "Compute platform")}
                                value={groupPlatform(g) || "unselected"}
                                options={[
                                  [
                                    "unselected",
                                    w(
                                      "选择计算平台",
                                      "Choose compute platform",
                                    ),
                                  ],
                                  ...computePlatforms.map(
                                    (p) =>
                                      [p, platformName(p)] as [string, string],
                                  ),
                                ]}
                                onChange={(v) =>
                                  group(n, {
                                    platform:
                                      v === "unselected"
                                        ? undefined
                                        : (v as ComputePlatform),
                                    asset_type: rackScale(v) ||
                                      (v === "unselected" && g.asset_type === "rack_scale_system")
                                      ? "rack_scale_system"
                                      : "server",
                                    model_revision_id: undefined,
                                    model_description: "",
                                    port_modes: undefined,
                                    fixed_u_start: undefined,
                                    fixed_u_positions: undefined,
                                    same_rack: undefined,
                                    separate_racks: undefined,
                                  })
                                }
                              />
                            </div>
                          )}
                        <Button
                          variant="outline"
                          className="h-auto min-h-9 max-w-80 justify-start whitespace-normal text-left"
                          onClick={(event) =>
                            openEditor("group", n, event.currentTarget)
                          }
                        >
                          <Settings2 className="size-4 shrink-0" />
                          {g.model_revision_id
                            ? g.model_description ||
                              w("已选配置", "Selected configuration")
                            : w("从型号库选择", "Choose from catalog")}
                        </Button>
                      </td>
                      <td className="px-4 py-2">
                        <Input
                          type="number"
                          min="1"
                          max="100000"
                          className="h-9 w-24"
                          aria-label={
                            g.asset_type === "rack_scale_system"
                              ? w("整柜数量", "Rack-scale quantity")
                              : w("设备数量", "Device quantity")
                          }
                          value={g.quantity}
                          onChange={(e) =>
                            group(n, { quantity: Number(e.target.value) })
                          }
                        />
                        <span className="mt-1 block text-xs text-muted-foreground">
                          {g.asset_type === "rack_scale_system"
                            ? w("柜 / 套", "systems")
                            : w("台", "devices")}
                        </span>
                      </td>
                      <td className="px-4 py-2">
                        {g.asset_type === "patch_panel" ? (
                          <span className="text-muted-foreground">
                            {w("无源布线", "Passive cabling")}
                          </span>
                        ) : ["pdu", "ups"].includes(g.asset_type) ? (
                          <span className="text-muted-foreground">—</span>
                        ) : (
                          <Choice
                            label={tr("purpose")}
                            value={displayPurpose(g.purpose)}
                            onChange={(v) => group(n, purposePatch(g, v))}
                            options={[
                              ...purposeOptions(g.asset_type),
                              ...(!allowedPurpose(
                                g.asset_type,
                                displayPurpose(g.purpose),
                              )
                                ? [
                                    [
                                      g.purpose,
                                      w("请选择用途", "Choose purpose"),
                                    ] as [string, string],
                                  ]
                                : []),
                            ]}
                          />
                        )}
                        {(g.asset_type === "storage" || g.asset_type === "management_server" || (g.asset_type === "server" && g.purpose !== "compute")) &&
                          value.device_groups.some((rack) => groupPlatform(rack) === "vera_rubin" && (rack.network_group ?? "") === (g.network_group ?? "")) && (
                          <Choice
                            label={w("融合网用途", "Converged fabric service")}
                            value={g.converged_service ?? ""}
                            options={[
                              ["", w("未指定", "Unspecified")],
                              ["hps", w("高性能存储（HPS）", "High-performance storage")],
                              ["cmx", w("上下文存储（CMX）", "Context memory storage")],
                              ["data_lake", w("数据湖", "Data lake")],
                              ["control", w("控制面节点", "Control-plane node")],
                              ["misc", w("其他业务节点", "Miscellaneous service node")],
                            ]}
                            onChange={(v) => group(n, { converged_ports: undefined, converged_service: v ? v as Group["converged_service"] : undefined })}
                          />
                        )}
                        {g.asset_type === "switch" &&
                          displayPurpose(g.purpose) === "compute" && (
                            <div className="mt-2">
                              <Choice
                                label={w(
                                  "计算交换机角色",
                                  "Compute switch role",
                                )}
                                value={
                                  g.role === "leaf" || g.role === "compute_leaf"
                                    ? "leaf"
                                    : g.role === "spine" ||
                                        g.role === "compute_spine"
                                      ? "spine"
                                      : g.role === "super_spine"
                                        ? "super_spine"
                                        : "auto"
                                }
                                onChange={(role) =>
                                  group(n, {
                                    role: role === "auto" ? undefined : role,
                                  })
                                }
                                options={[
                                  [
                                    "auto",
                                    w(
                                      "由规划分配角色",
                                      "Assign role during planning",
                                    ),
                                  ],
                                  ["leaf", "Leaf"],
                                  ["spine", "Spine"],
                                  ["super_spine", "Super Spine"],
                                ]}
                              />
                            </div>
                          )}
                        {g.asset_type === "switch" && g.purpose === "oob" && (
                          <div className="mt-2">
                            <Choice
                              label={w("带外交换机角色", "OOB switch role")}
                              value={
                                g.role === "oob_aggregation"
                                  ? "oob_aggregation"
                                  : "oob_switch"
                              }
                              onChange={(role) => group(n, { role })}
                              options={[
                                [
                                  "oob_switch",
                                  w("管理接入", "Management access"),
                                ],
                                [
                                  "oob_aggregation",
                                  w("管理汇聚", "Management aggregation"),
                                ],
                              ]}
                            />
                          </div>
                        )}
                      </td>
                      <td className="px-3">
                        <div className="flex">
                          <Button
                            type="button"
                            variant="ghost"
                            size="sm"
                            title={w(
                              "修改落位限制",
                              "Edit placement constraints",
                            )}
                            onClick={(event) =>
                              openEditor("constraints", n, event.currentTarget)
                            }
                          >
                            <MapPin className="size-4" aria-hidden="true" />{" "}
                            {w("落位", "Placement")}
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={tr("duplicate")}
                            onClick={() =>
                              change({
                                ...value,
                                device_groups: [
                                  ...value.device_groups,
                                  { ...g, group_key: g.group_key + "-copy" },
                                ],
                              })
                            }
                          >
                            <Copy className="size-3.5" />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={tr("remove")}
                            onClick={() =>
                              change({
                                ...value,
                                device_groups: value.device_groups.filter(
                                  (_, i) => i !== n,
                                ),
                              })
                            }
                          >
                            <Trash2 className="size-3.5" />
                          </Button>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
          {!!value.material_demands?.length && (
            <div className="grid gap-x-6 gap-y-2 border-t px-5 py-3 text-sm sm:grid-cols-2">
              {value.material_demands.map(material => (
                <button key={material.model_revision_id} type="button" disabled={disabled}
                  className="flex items-center gap-2 rounded px-2 py-1 text-left hover:bg-accent focus-visible:outline-2"
                  onClick={() => setMaterialType(material.material_type)}>
                  {material.material_type === "cable" ? <Cable className="size-4 shrink-0 text-muted-foreground" /> : <Plug className="size-4 shrink-0 text-muted-foreground" />}
                  <span className="min-w-0 truncate">{material.label ?? material.model_revision_id}</span>
                  <span className="ml-auto shrink-0 tabular-nums text-muted-foreground">× {material.quantity}</span>
                </button>
              ))}
            </div>
          )}
          {demandCheck.variables && (
            <div
              id="interactive-device-demand-check"
              className="scroll-mt-20 space-y-3 border-t px-5 py-4 text-sm"
              aria-live="polite"
              tabIndex={-1}
            >
              <h3 className="font-semibold">
                {w("设备需求核查", "Device demand review")}
              </h3>
              {!currentDemandCheck ? (
                <p className="text-muted-foreground">
                  {w(
                    "工程输入已更新，请重新核查。",
                    "Engineering inputs changed. Run the review again.",
                  )}
                </p>
              ) : demandCheck.isPending ? (
                <p className="text-muted-foreground">
                  {w(
                    "正在核对型号、网络和电力…",
                    "Checking models, networks and power…",
                  )}
                </p>
              ) : demandCheck.isError ? (
                <ErrorNotice error={demandCheck.error} />
              ) : (
                demandCheck.data && (
                  <>
                    <dl className="divide-y">
                      {(
                        demandCheck.data.sections ?? [
                          {
                            area: "equipment" as const,
                            checks: demandCheck.data.checks,
                          },
                        ]
                      ).map(({ area, checks }) => (
                        <div
                          key={area}
                          className="grid gap-1 py-2.5 md:grid-cols-[11.5rem_minmax(0,1fr)]"
                        >
                          <dt className="font-medium">{demandAreas[area]}</dt>
                          <dd>
                            <ul className="space-y-1 text-muted-foreground">
                              {checks.map((check) => {
                                const action = reviewActions.get(check);
                                return (
                                  <li
                                    key={check}
                                    className="flex flex-wrap items-baseline justify-between gap-x-3"
                                  >
                                    <span className="inline-flex items-baseline gap-1.5">
                                      {demandCheck.data.advice === check && (
                                        <Sparkles
                                          className="size-3.5 shrink-0 self-center text-primary"
                                          aria-label={w(
                                            "AI 建议优先处理",
                                            "AI-prioritized action",
                                          )}
                                        />
                                      )}
                                      {check}
                                    </span>
                                    {action && (
                                      <button
                                        type="button"
                                        className="rounded text-xs font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-2"
                                        onClick={() => onReviewFocus(action)}
                                      >
                                        {action.focus === "site"
                                          ? w(
                                              "核对网络设置",
                                              "Review network settings",
                                            )
                                          : w(...inputAction[action.focus])}
                                      </button>
                                    )}
                                  </li>
                                );
                              })}
                            </ul>
                          </dd>
                        </div>
                      ))}
                    </dl>
                  </>
                )
              )}
            </div>
          )}
            </TabsContent>
          </Tabs>
        </section>
        <NetworkPlanningInputs
          value={value}
          references={references}
          effectiveSolution={effectiveSolution}
          review={review}
          opticProfiles={
            demandCheck.variables?.device_groups === value.device_groups &&
            demandCheck.variables?.site_constraints === value.site_constraints &&
            demandCheck.variables?.network_technology === value.network_technology &&
            demandCheck.variables?.cabling_method === value.cabling_method
              ? demandCheck.data?.optic_profiles
              : undefined
          }
          focus={focus}
          disabled={disabled}
          change={change}
          onConfirmDesign={onConfirmDesign}
        />
        <Sheet
          open={!!edit}
          onOpenChange={(v) => {
            if (!v) setEdit(null);
          }}
        >
          <SheetContent
            className="overflow-auto sm:max-w-lg"
            onCloseAutoFocus={(event) => {
              event.preventDefault();
              (
                editorTriggerRef.current ||
                (focus?.subject &&
                  document.getElementById(
                    (focus.focus === "rack"
                      ? "interactive-rack-"
                      : "interactive-group-") + focus.subject,
                  )) ||
                document.getElementById(
                  focus?.focus === "rack"
                    ? "interactive-rack-settings"
                    : "interactive-device-demand",
                )
              )?.focus();
            }}
          >
            <SheetHeader>
              <SheetTitle>
                {edit?.kind === "rack"
                  ? tr("details")
                  : edit?.kind === "constraints"
                    ? w("已知落位限制", "Known placement constraints")
                    : tr("model")}
              </SheetTitle>
              <SheetDescription>
                {edit?.kind === "rack"
                  ? tr("fullDepthNotice")
                  : edit?.kind === "constraints"
                    ? w(
                        "仅填写客户已经确定的限制；留空由规划生成安排落位。",
                        "Enter only confirmed customer constraints; leave blank for automatic placement.",
                      )
                    : w(
                        "从型号库选择型号及已发布配置版本。",
                        "Choose a catalog model and published configuration revision.",
                      )}
              </SheetDescription>
            </SheetHeader>
            {edit && (
              <div className="space-y-5 p-5">
                {edit.kind !== "constraints" && (
                  <DemandConfigurationPicker
                    planningCheck
                    onOpenNetworkDesign={
                      edit.kind === "group" &&
                      editedGroup?.asset_type === "switch" &&
                      displayPurpose(editedGroup.purpose) === "compute"
                        ? () => {
                            setEdit(null);
                            onReviewFocus({
                              focus: "site",
                              subject: `network_requirements:compute:${editedGroup.network_group ?? ""}`,
                            });
                          }
                        : undefined
                    }
                    convergedPorts={edit.kind === "group" && editedGroup && (editedGroup.asset_type === "storage" || (editedGroup.asset_type === "server" && editedGroup.purpose !== "compute") || editedGroup.asset_type === "management_server") && value.device_groups.some(rack => groupPlatform(rack) === "vera_rubin" && (rack.network_group ?? "") === (editedGroup.network_group ?? "")) ? {
                      value: editedGroup.converged_ports ?? [],
                      change: ports => group(edit.index, {converged_ports: ports.length ? ports : undefined}),
                    } : undefined}
                    storagePorts={
                      edit.kind === "group" && showStorageBond
                        ? {
                            value:
                              value.device_groups[edit.index]
                                .storage_bond_ports || [],
                            change: (paths) =>
                              group(edit.index, {
                                storage_bond_ports: paths.length
                                  ? paths
                                  : undefined,
                              }),
                          }
                        : undefined
                    }
                    key={
                      edit.kind +
                      edit.index +
                      (edit.kind === "group"
                        ? value.device_groups[edit.index].platform || ""
                        : "")
                    }
                    platformModels={platformModels}
                    computePlatform={
                      edit.kind === "group" &&
                      ["server", "rack_scale_system"].includes(
                        value.device_groups[edit.index].asset_type,
                      )
                        ? groupPlatform(value.device_groups[edit.index])
                        : undefined
                    }
                    outOfBand={
                      edit.kind === "group" &&
                      value.device_groups[edit.index].asset_type === "switch" &&
                      value.device_groups[edit.index].purpose === "oob"
                    }
                    modelType={
                      edit.kind === "rack"
                        ? "rack"
                        : value.device_groups[edit.index].asset_type
                    }
                    initialSearch={
                      edit.kind === "group" &&
                      !value.device_groups[edit.index].model_revision_id
                        ? value.device_groups[edit.index].model_description
                        : ""
                    }
                    value={
                      (edit.kind === "rack"
                        ? value.resources[edit.index]
                        : value.device_groups[edit.index]
                      ).model_revision_id || ""
                    }
                    onSelect={(id, label, revision) => {
                      if (edit.kind === "rack")
                        rack(edit.index, { model_revision_id: id });
                      else
                        group(edit.index, {
                          converged_ports: editedGroup?.model_revision_id === id ? editedGroup.converged_ports : undefined,
                          model_revision_id: id,
                          model_description: label,
                          platform:
                            boundPlatform(revision) ||
                            value.device_groups[edit.index].platform,
                        });
                    }}
                    onChange={(v) => {
                      if (edit.kind === "rack")
                        rack(edit.index, { model_revision_id: v || undefined });
                      else
                        group(edit.index, {
                          converged_ports: editedGroup?.model_revision_id === v ? editedGroup?.converged_ports : undefined,
                          model_revision_id: v || undefined,
                        });
                    }}
                  />
                )}
                {edit.kind === "rack"
                  ? (() => {
                      const r = value.resources[edit.index];
                      return (
                        <>
                          <Field label={tr("occupiedHint")}>
                            <IntervalInput
                              label={tr("occupiedHint")}
                              value={r.occupied_u}
                              onChange={(v) =>
                                rack(edit.index, { occupied_u: v })
                              }
                            />
                          </Field>
                          <Field label={tr("reservedHint")}>
                            <IntervalInput
                              label={tr("reservedHint")}
                              value={r.reserved_u}
                              onChange={(v) =>
                                rack(edit.index, { reserved_u: v })
                              }
                            />
                          </Field>
                          <Field label={tr("cableExit")}>
                            <Choice
                              label={tr("cableExit")}
                              value={r.cable_exit || ""}
                              onChange={(v) =>
                                rack(edit.index, {
                                  cable_exit: v
                                    ? (v as "top" | "bottom")
                                    : undefined,
                                })
                              }
                              options={[
                                ["", tr("unknown")],
                                ["top", tr("top")],
                                ["bottom", tr("bottom")],
                              ]}
                            />
                          </Field>
                          <Field label={tr("pathNode")}>
                            <Input
                              value={r.path_node || ""}
                              onChange={(e) =>
                                rack(edit.index, { path_node: e.target.value })
                              }
                            />
                          </Field>
                          <Field label={tr("rowOrder")}>
                            <Input
                              type="number"
                              value={r.row_order ?? ""}
                              onChange={(e) =>
                                rack(edit.index, {
                                  row_order: Number(e.target.value),
                                })
                              }
                            />
                          </Field>
                          <Field label={w("现场故障域", "Site failure domain")}>
                            <Input
                              value={r.failure_domain || ""}
                              onChange={(e) =>
                                rack(edit.index, {
                                  failure_domain: e.target.value || undefined,
                                })
                              }
                            />
                          </Field>
                          <Field label={tr("feedHint")}>
                            <Textarea
                              defaultValue={(r.feeds || [])
                                .map((f) =>
                                  [
                                    f.feed_key,
                                    f.capacity_w,
                                    f.existing_load_w,
                                    f.reserved_w,
                                    f.failure_domain,
                                  ].join(","),
                                )
                                .join("\n")}
                              onBlur={(e) => {
                                const feeds = e.target.value
                                  .split("\n")
                                  .filter(Boolean)
                                  .map((line) => {
                                    const [feed_key, a, b, c, domain] = line
                                      .split(",")
                                      .map((part) => part.trim());
                                    return {
                                      feed_key,
                                      capacity_w: Number(a),
                                      existing_load_w:
                                        b === undefined || b === ""
                                          ? null
                                          : Number(b),
                                      reserved_w:
                                        c === undefined || c === ""
                                          ? null
                                          : Number(c),
                                      failure_domain: domain || undefined,
                                    };
                                  });
                                rack(edit.index, { feeds });
                              }}
                            />
                          </Field>
                          <Field
                            label={w(
                              "PDU（名称、回路、可用插座数；每行一项）",
                              "PDUs (name, feed, available outlets; one per line)",
                            )}
                          >
                            <Textarea
                              defaultValue={(r.pdus || [])
                                .map((p) =>
                                  [
                                    p.resource_key,
                                    p.feed_key,
                                    p.available_outlets,
                                  ].join(","),
                                )
                                .join("\n")}
                              onBlur={(e) => {
                                const pdus = e.target.value
                                  .split("\n")
                                  .map((line) =>
                                    line
                                      .split(",")
                                      .map((value) => value.trim()),
                                  )
                                  .filter(([name, feed]) => !!name && !!feed)
                                  .map(([resource_key, feed_key, outlets]) => ({
                                    ...r.pdus?.find(
                                      (p) => p.resource_key === resource_key,
                                    ),
                                    resource_key,
                                    feed_key,
                                    available_outlets: outlets
                                      ? Number(outlets)
                                      : undefined,
                                  }));
                                rack(edit.index, { pdus });
                              }}
                            />
                          </Field>
                        </>
                      );
                    })()
                  : edit.kind === "constraints"
                    ? (() => {
                        const g = value.device_groups[edit.index];
                        return (
                          <>
                            {g.asset_type !== "rack_scale_system" && (
                              <Field
                                label={w(
                                  "同组设备每柜上限（台，可留空）",
                                  "Maximum devices from this group per rack (optional)",
                                )}
                              >
                                <Input
                                  type="number"
                                  min={1}
                                  max={100000}
                                  step={1}
                                  value={g.max_devices_per_rack ?? ""}
                                  onChange={(event) => {
                                    const n = event.target.valueAsNumber;
                                    group(edit.index, {
                                      max_devices_per_rack:
                                        Number.isInteger(n) &&
                                        n >= 1 &&
                                        n <= 100000
                                          ? n
                                          : undefined,
                                    });
                                  }}
                                />
                              </Field>
                            )}
                            <Field label={tr("fixedRack")}>
                              <Choice
                                value={g.fixed_rack || "any"}
                                onChange={(v) => {
                                  if (v === "any") setExactUText("");
                                  const selected = value.resources.find(
                                    (r) => r.resource_key === v,
                                  );
                                  group(edit.index, {
                                    fixed_rack: selected?.resource_key,
                                    separate_racks: selected
                                      ? undefined
                                      : g.separate_racks,
                                    fixed_row: selected
                                      ? undefined
                                      : g.fixed_row,
                                    ...(selected
                                      ? {}
                                      : {
                                          fixed_u_start: undefined,
                                          fixed_u_positions: undefined,
                                        }),
                                  });
                                }}
                                options={[
                                  [
                                    "any",
                                    w("由规划安排", "Automatic placement"),
                                  ],
                                  ...value.resources.map(
                                    (r): [string, string] => [
                                      r.resource_key,
                                      r.display_name || r.resource_key,
                                    ],
                                  ),
                                ]}
                                label={tr("fixedRack")}
                              />
                            </Field>
                            <Field label={tr("fixedRow")}>
                              <Choice
                                label={tr("fixedRow")}
                                value={g.fixed_row || "any"}
                                onChange={(v) =>
                                  group(edit.index, {
                                    fixed_row: v === "any" ? undefined : v,
                                  })
                                }
                                options={[
                                  ["any", w("任意排", "Any row")],
                                  ...[
                                    ...new Set(
                                      value.resources.flatMap((r) =>
                                        r.row &&
                                        (!g.fixed_rack ||
                                          r.resource_key === g.fixed_rack)
                                          ? [
                                              [
                                                r.site || "",
                                                r.room || "",
                                                r.row,
                                              ].join("/"),
                                            ]
                                          : [],
                                      ),
                                    ),
                                  ]
                                    .concat(g.fixed_row ? [g.fixed_row] : [])
                                    .filter(
                                      (row, index, rows) =>
                                        rows.indexOf(row) === index,
                                    )
                                    .map((row): [string, string] => [
                                      row,
                                      row
                                        .split("/")
                                        .filter(Boolean)
                                        .join(" · "),
                                    ]),
                                ]}
                              />
                            </Field>
                            {value.resources.some((r) => r.feeds?.length) && (
                              <Field
                                label={w(
                                  "已确认 PSU 接入回路",
                                  "Confirmed PSU feeds",
                                )}
                              >
                                <Input
                                  defaultValue={g.psu_feeds?.join(", ") || ""}
                                  onBlur={(e) => {
                                    const feeds = e.target.value
                                      .split(/[,，]/)
                                      .map((name) => name.trim())
                                      .filter(Boolean);
                                    group(edit.index, {
                                      psu_feeds: feeds.length
                                        ? feeds
                                        : undefined,
                                    });
                                  }}
                                />
                              </Field>
                            )}
                            {g.asset_type !== "rack_scale_system" && (
                              <>
                                <Field label={w("机柜分配", "Rack assignment")}>
                                  <Choice
                                    label={w("机柜分配", "Rack assignment")}
                                    value={
                                      g.same_rack
                                        ? "same"
                                        : g.separate_racks
                                          ? "separate"
                                          : "auto"
                                    }
                                    onChange={(v) =>
                                      group(edit.index, {
                                        same_rack:
                                          v === "same" ? true : undefined,
                                        separate_racks:
                                          v === "separate" ? true : undefined,
                                      })
                                    }
                                    options={[
                                      [
                                        "auto",
                                        w("由规划安排", "Automatic placement"),
                                      ],
                                      [
                                        "same",
                                        w(
                                          "整组同柜",
                                          "One rack for this group",
                                        ),
                                      ],
                                      ...(!g.fixed_rack
                                        ? [
                                            [
                                              "separate",
                                              w(
                                                "每台使用不同机柜",
                                                "One device per rack",
                                              ),
                                            ] as [string, string],
                                          ]
                                        : []),
                                    ]}
                                  />
                                </Field>
                                {g.fixed_rack && (
                                  <>
                                    <Field
                                      label={w(
                                        "连续起始 U 位",
                                        "Start of contiguous U positions",
                                      )}
                                    >
                                      <Input
                                        aria-label={w(
                                          "连续起始 U 位",
                                          "Start of contiguous U positions",
                                        )}
                                        type="number"
                                        min={1}
                                        step={0.5}
                                        value={g.fixed_u_start ?? ""}
                                        disabled={!!g.fixed_u_positions?.length}
                                        onChange={(e) =>
                                          group(edit.index, {
                                            fixed_u_start: e.target.value
                                              ? Number(e.target.value)
                                              : undefined,
                                          })
                                        }
                                      />
                                      <span className="text-xs font-normal text-muted-foreground">
                                        {w(
                                          "设置后按型号高度依次落位。",
                                          "Devices are placed in order by their model height.",
                                        )}
                                      </span>
                                    </Field>
                                    {g.quantity > 1 && (
                                      <Field
                                        label={w(
                                          "逐台指定 U 位",
                                          "Exact U for each device",
                                        )}
                                      >
                                        <Input
                                          aria-label={w(
                                            "逐台指定 U 位",
                                            "Exact U for each device",
                                          )}
                                          placeholder={w(
                                            "用逗号分隔，例如 1, 25",
                                            "Comma-separated, e.g. 1, 25",
                                          )}
                                          disabled={g.fixed_u_start != null}
                                          value={exactUText}
                                          onChange={(e) => {
                                            const raw = e.target.value;
                                            setExactUText(raw);
                                            group(edit.index, {
                                              fixed_u_positions: raw.trim()
                                                ? raw
                                                    .trim()
                                                    .split(/[,，\s]+/)
                                                    .map((u) => Number(u) || 0)
                                                : undefined,
                                            });
                                          }}
                                        />
                                        <span className="text-xs font-normal text-muted-foreground">
                                          {w(
                                            `按设备顺序填写 ${g.quantity} 个不同的 U 位。`,
                                            `Enter ${g.quantity} distinct U positions in device order.`,
                                          )}
                                        </span>
                                      </Field>
                                    )}
                                  </>
                                )}
                                <Field label={w("安装面", "Mounting face")}>
                                  <Choice
                                    label={w("安装面", "Mounting face")}
                                    value={g.mounting_face || "both"}
                                    onChange={(v) =>
                                      group(edit.index, {
                                        mounting_face:
                                          v as Group["mounting_face"],
                                      })
                                    }
                                    options={[
                                      ["both", w("占用两面", "Both")],
                                      ["front", w("正面", "Front")],
                                      ["rear", w("背面", "Rear")],
                                    ]}
                                  />
                                </Field>
                              </>
                            )}
                          </>
                        );
                      })()
                    : null}
              </div>
            )}
          </SheetContent>
        </Sheet>
        <Dialog open={importOpen} onOpenChange={setImportOpen}>
          <DialogContent
            className="sm:max-w-lg"
            onCloseAutoFocus={(event) => {
              event.preventDefault();
              importTriggerRef.current?.focus();
            }}
          >
            <DialogHeader>
              <DialogTitle>
                {w("导入机柜补充数据", "Import rack supplements")}
              </DialogTitle>
              <DialogDescription>{tr("importRoomHint")}</DialogDescription>
            </DialogHeader>
            <Tabs defaultValue="file">
              <TabsList className="w-full">
                <TabsTrigger value="file" className="flex-1">
                  {tr("fromFile")}
                </TabsTrigger>
                <TabsTrigger value="paste" className="flex-1">
                  {tr("paste")}
                </TabsTrigger>
              </TabsList>
              <TabsContent value="file">
                <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed bg-muted/20 px-5 py-8">
                  <FileSpreadsheet className="size-8 text-muted-foreground" />
                  <p className="text-sm font-medium">XLSX / CSV</p>
                  <p className="text-center text-xs text-muted-foreground">
                    {tr("resourceFileHint")}
                  </p>
                  <Button
                    type="button"
                    variant="outline"
                    disabled={upload.isPending}
                    onClick={() => fileRef.current?.click()}
                  >
                    {upload.isPending ? (
                      <Loader2 className="size-4 animate-spin" />
                    ) : (
                      <Upload className="size-4" />
                    )}
                    {tr("chooseFile")}
                  </Button>
                </div>
              </TabsContent>
              <TabsContent value="paste" className="space-y-3">
                <Textarea
                  aria-label={tr("paste")}
                  className="min-h-48 font-mono text-xs"
                  value={paste}
                  onChange={(e) => setPaste(e.target.value)}
                  placeholder={tr("pasteHint")}
                />
                <Button
                  type="button"
                  className="w-full"
                  disabled={!paste.trim() || upload.isPending}
                  onClick={() =>
                    upload.mutate(
                      new File([paste], "pasted-resources.csv", {
                        type: "text/csv",
                      }),
                    )
                  }
                >
                  {upload.isPending && (
                    <Loader2 className="size-4 animate-spin" />
                  )}
                  {tr("readPastedData")}
                </Button>
              </TabsContent>
            </Tabs>
            <ErrorNotice error={upload.error} />
          </DialogContent>
        </Dialog>
        <Dialog
          open={!!upload.data}
          onOpenChange={(v) => {
            if (!v) upload.reset();
          }}
        >
          <DialogContent
            className="max-h-[85vh] overflow-auto sm:max-w-3xl"
            onCloseAutoFocus={(event) => {
              event.preventDefault();
              importTriggerRef.current?.focus();
            }}
          >
            <DialogHeader>
              <DialogTitle>{tr("mapping")}</DialogTitle>
              <DialogDescription>{upload.data?.filename}</DialogDescription>
            </DialogHeader>
            {upload.data?.sheets.map((sheet, n) => (
              <section
                key={sheet.sheet}
                className="space-y-3 rounded-lg border p-4"
              >
                <div className="flex items-center justify-between gap-4">
                  <b className="text-sm">
                    {sheet.sheet} · {sheet.row_count}
                  </b>
                  <Choice
                    label={tr("dataset")}
                    value={mappings[n]?.dataset || "racks"}
                    onChange={(v) =>
                      setMappings((m) =>
                        m.map((x, i) =>
                          i === n
                            ? {
                                ...x,
                                dataset: v as typeof x.dataset,
                                columns: {},
                              }
                            : x,
                        ),
                      )
                    }
                    options={datasets.map((d) => [d, tr(d)])}
                  />
                </div>
                <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
                  {(fields[mappings[n]?.dataset || "racks"] || []).map(
                    (target) => (
                      <Field key={target} label={fieldNames[target]}>
                        <Choice
                          label={fieldNames[target]}
                          value={mappings[n]?.columns[target] || "_"}
                          options={[
                            ["_", tr("ignore")],
                            ...sheet.headers
                              .filter(Boolean)
                              .map((h) => [h, h] as [string, string]),
                          ]}
                          onChange={(v) =>
                            setMappings((m) =>
                              m.map((x, i) =>
                                i === n
                                  ? {
                                      ...x,
                                      columns: {
                                        ...x.columns,
                                        [target]: v === "_" ? "" : v,
                                      },
                                    }
                                  : x,
                              ),
                            )
                          }
                        />
                      </Field>
                    ),
                  )}
                </div>
                <section className="border-t pt-3 text-xs text-muted-foreground">
                  <h3 className="font-medium">{tr("source")}</h3>
                  <div className="mt-2 overflow-auto">
                    <table>
                      <thead>
                        <tr>
                          {sheet.headers.map((h, i) => (
                            <th className="border p-2" key={i}>
                              {h}
                            </th>
                          ))}
                        </tr>
                      </thead>
                      <tbody>
                        {sheet.sample.slice(0, 3).map((r, i) => (
                          <tr key={i}>
                            {r.map((c, j) => (
                              <td
                                className="whitespace-nowrap border p-2"
                                key={j}
                              >
                                {c}
                              </td>
                            ))}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </section>
              </section>
            ))}
            {mapped.data?.issues.map((i, n) => (
              <p key={n} className="text-sm text-destructive">
                {i.subject}: {i.message}
              </p>
            ))}
            <ErrorNotice error={mapped.error} />
            <Button disabled={mapped.isPending} onClick={() => mapped.mutate()}>
              {tr("apply")}
            </Button>
          </DialogContent>
        </Dialog>
        <ProjectRackReuse
          open={catalog}
          onCloseFocus={() => reuseTriggerRef.current?.focus()}
          onOpenChange={setCatalog}
          current={value.resources}
          onApply={(resources) =>
            change({
              ...value,
              resources: mergeReusedRacks(value.resources, resources),
            })
          }
        />
      </fieldset>
    </form>
  );
}
