import { HgxNetworkParameters } from "./HgxNetworkParameters";
import { AssemblyWiringTable } from "./AssemblyWiringTable";
import { useEffect, useState, type ReactNode } from "react";
import { ArchitectureSources } from "./ArchitectureSources";
import { RubinArchitectureCanvas } from "./RubinArchitectureCanvas";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Input } from "@keel/ui/components/input";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";
import {
  Sheet,
  SheetTrigger,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import {
  Download,
  ArrowRight,
  Check,
  Loader2,
  CheckCircle2,
  AlertCircle,
  Info,
  SlidersHorizontal,
  LayoutGrid,
  Server,
  Cable,
  Package,
  Warehouse,
} from "lucide-react";
import { Choice } from "./InteractiveFields";
import { planningHeaders } from "./interactive-api";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import {
  usePlanningRecords,
  recordRows,
  useReviewText,
  type PlanningRecord,
  type PlanningRun,
} from "./planning-review-data";
import { ComputeWiringChoice, solutionTitle } from "./ComputeAccessComparison";
import { PlanningNetworkCanvas } from "./PlanningNetworkCanvas";
import { PlanningDelivery } from "./PlanningDelivery";
import { PlanningSummary } from "./PlanningSummary";
import { PlanningNamingRule } from "./PlanningNamingRule";
import { PlanningPlacementCanvas } from "./PlanningPlacementCanvas";
import { computeQuantityConflict } from "./planning-review-input";
import {
  inputAction,
  reviewFindings,
  engineeringRequirementFindings,
  type PlanningInputTarget,
  issueReason,
} from "./planning-review-findings";
type S = components["schemas"];
function Table({
  data,
  columns,
}: {
  data: PlanningRecord[];
  columns: ColumnDef<PlanningRecord>[];
}) {
  const table = useReactTable({
    data,
    columns,
    getCoreRowModel: getCoreRowModel(),
  });
  return (
    <div className="overflow-auto">
      <table className="w-full text-left text-sm">
        <thead className="border-b bg-muted/35 text-xs text-muted-foreground">
          <tr>
            {table.getHeaderGroups()[0]?.headers.map((h) => (
              <th
                key={h.id}
                className="whitespace-nowrap px-5 py-3 font-medium"
              >
                {flexRender(h.column.columnDef.header, h.getContext())}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {table.getRowModel().rows.map((r) => (
            <tr
              key={r.original.record_key}
              className="border-b last:border-0 hover:bg-muted/30"
            >
              {r.getVisibleCells().map((c) => (
                <td key={c.id} className="px-5 py-3.5 align-top">
                  {flexRender(c.column.columnDef.cell, c.getContext())}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
export function PlanningReview({
  planId,
  generation,
  selectedSolution,
  choices,
  savedInput,
  onAdjust,
  onStage,
  canStage,
  currentInputVersion,
  staging,
}: {
  planId: string;
  generation: PlanningRun;
  selectedSolution: string;
  choices: PlanningRun["solutions"];
  savedInput?: S["KickoffInteractiveInput"];
  onAdjust: (target?: PlanningInputTarget) => void;
  onStage: (extras: Record<string, number>) => void;
  canStage: boolean;
  currentInputVersion?: number;
  staging: boolean;
  queryKey: unknown[];
}) {
  const { w, name } = useReviewText();
  const scope = useEngineering();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const tab = ["room", "devices", "connections", "cables", "spares"].includes(
    params.get("review_tab") || "",
  )
    ? params.get("review_tab")!
    : "room";
  const url = (changes: Record<string, string>) =>
    setParams(
      (old) => {
        const next = new URLSearchParams(old);
        if (changes.review_group !== undefined && changes.review_group !== old.get("review_group")) {
          for (const key of ["review_arch", "review_rail", "review_logical_plane"]) next.delete(key);
        }
        next.set("generation", generation.generation_id);
        if (selectedSolution) next.set("solution", selectedSolution);
        for (const [k, v] of Object.entries(changes)) {
          if (v) next.set(k, v);
          else next.delete(k);
        }
        return next;
      },
      { replace: true },
    );
  const query = params.get("review_q") || "";
  const [search, setSearch] = useState(query);
  useEffect(() => {
    const t = setTimeout(() => setSearch(query), 300);
    return () => clearTimeout(t);
  }, [query]);
  const [confirm, setConfirm] = useState(""),
    [checked, setChecked] = useState(false),
    [exporting, setExporting] = useState(false),
    [exportError, setExportError] = useState<unknown>(null),
    [exported, setExported] = useState("");
  const solution = generation.solutions.find(
    (s) => s.solution_key === selectedSolution,
  );
  const [showReference, setShowReference] = useState(false);
  const referenceLaneCount = solution?.reference_connection_count ?? 0;
  const pendingReferenceWiring = solution?.physical_wiring_pending;
  const spareDraftKey = `planning-spares:${planId}:${generation.generation_id}:${selectedSolution}`;
  const [extraSpares, setExtraSpares] = useState<Record<string, number>>(() =>
    JSON.parse(sessionStorage.getItem(spareDraftKey) || "{}"),
  );
  const locked = !!generation.staged_solution;
  const previewOnly = locked && selectedSolution !== generation.staged_solution;
  const spareRows = usePlanningRecords(
    planId,
    generation.generation_id,
    selectedSolution,
    "spare_sku",
    {},
    tab === "spares",
  );
  useEffect(() => {
    if (locked) {
      sessionStorage.removeItem(spareDraftKey);
      void cache.invalidateQueries({
        queryKey: [
          "planning-review",
          planId,
          generation.generation_id,
          selectedSolution,
          "spare_sku",
        ],
      });
    }
  }, [
    locked,
    cache,
    planId,
    generation.generation_id,
    selectedSolution,
    spareDraftKey,
  ]);
  const deviceGroup = params.get("review_device_group") || "";
  const groupDevices = usePlanningRecords(
    planId,
    generation.generation_id,
    selectedSolution,
    "device",
    { group: deviceGroup },
    tab === "devices" && !!deviceGroup,
  );
  const resources = usePlanningRecords(
    planId,
    generation.generation_id,
    selectedSolution,
    "resource",
    {},
    tab === "room",
  );
  const demands = usePlanningRecords(
    planId,
    generation.generation_id,
    selectedSolution,
    "demand",
    {},
    tab === "devices",
  );
  const bom = usePlanningRecords(
    planId,
    generation.generation_id,
    selectedSolution,
    "bom",
  );
  const memberGroup = params.get("review_group") || "";
  const groups = usePlanningRecords(
    planId,
    generation.generation_id,
    selectedSolution,
    "connection_group",
    { q: search, plane: params.get("review_plane") || "" },
    tab === "connections" && !memberGroup,
  );
  const groupRows = recordRows(groups.data?.pages);
  const connections = usePlanningRecords(
    planId,
    generation.generation_id,
    selectedSolution,
    "connection",
    {
      q: search,
      plane: params.get("review_plane") || "",
      logical_plane: params.get("review_logical_plane") || "",
      rail: params.get("review_rail") || "",
      architecture_id: params.get("review_arch") || "",
      group: memberGroup === "all" ? "" : memberGroup,
    },
    tab === "connections" && !!memberGroup,
  );
  const resourceRows = recordRows(resources.data?.pages),
    demandRows = recordRows(demands.data?.pages),
    bomRows = recordRows(bom.data?.pages),
    connectionRows = recordRows(connections.data?.pages);
  const labels = new Map(
    bomRows
      .filter((r) => r.model_revision_id)
      .map((r) => [r.model_revision_id!, r.label]),
  );
  const importId = previewOnly ? undefined : generation.staging_import_id;
  const job = useQuery({
    queryKey: ["planning-commit", scope.data?.project_id, importId],
    enabled: !!importId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}", {
          signal,
          headers: planningHeaders(),
          params: { path: { importId: importId! } },
        }),
      ),
    refetchInterval: (q) =>
      q.state.data?.state === "completed" ? false : 2000,
  });
  const tasks = useQuery({
    queryKey: ["planning-commit-tasks", scope.data?.project_id, importId],
    enabled: !!importId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/review-tasks", {
          signal,
          headers: planningHeaders(),
          params: {
            path: { importId: importId! },
            query: { category: "adoption", limit: 20 },
          },
        }),
      ),
    refetchInterval: (q) =>
      job.data?.state === "completed" &&
      q.state.data?.items[0]?.state === "succeeded"
        ? false
        : 2000,
  });
  const task = tasks.data?.items[0];
  const done = job.data?.state === "completed";
  const working =
    staging ||
    (!previewOnly && ["queued", "running"].includes(generation.staging_state || "")) ||
    (!!task && ["preparing", "running", "committing"].includes(task.state));
  useEffect(() => {
    if (done) {
      void cache.invalidateQueries({ queryKey: ["cmdb"] });
      void cache.invalidateQueries({ queryKey: ["interactive"] });
    }
  }, [done, cache]); // 完成时只刷新相关读模型，不重复提交。
  async function download() {
    setExporting(true);
    setExportError(null);
    try {
      const res = await fetch(
        `/api/v1/kickoff/interactive/plans/${planId}/generations/${generation.generation_id}/export?solution=${encodeURIComponent(selectedSolution)}`,
        { headers: planningHeaders() },
      );
      if (!res.ok)
        throw new Error(
          w("导出未完成，请重试。", "Export failed. Please retry."),
        );
      const object = URL.createObjectURL(await res.blob());
      const a = document.createElement("a");
      a.href = object;
      a.download = `engineering-plan-${selectedSolution}.xlsx`;
      a.click();
      URL.revokeObjectURL(object);
      setExported(`${generation.generation_id}:${selectedSolution}`);
    } catch (e) {
      setExportError(e);
    } finally {
      setExporting(false);
    }
  }
  const text = (value?: string | null) => value || "—";
  const col = (
    header: string,
    body: (r: PlanningRecord) => ReactNode,
  ): ColumnDef<PlanningRecord> => ({
    id: header,
    header,
    cell: ({ row }) => body(row.original),
  });
  const status = (r: PlanningRecord) => (
    <Badge variant="outline">
      {r.status === "planned_spare"
        ? w("计划备件", "Planned spare")
        : name(r.status)}
    </Badge>
  );
  const model = (r: PlanningRecord) => r.model_label || r.label;
  const demandColumns = [
    col(w("设备组 / 角色", "Group / role"), (r) => (
      <>
        <div className="font-medium">{r.label}</div>
        <div className="mt-1 text-xs text-muted-foreground">
          {name(r.device_role || r.asset_type)}
        </div>
      </>
    )),
    col(w("型号配置", "Model configuration"), model),
    col(
      w("需求数量", "Requested"),
      (r) =>
        `${r.quantity ?? 0} ${r.asset_type === "rack_scale_system" ? w("柜 / 套", "systems") : w("台", "devices")}`,
    ),
    col(w("已落位", "Placed"), (r) => r.placed_quantity),
    col(w("待落位", "Unplaced"), (r) => (
      <span
        className={
          r.unplaced_quantity
            ? "font-medium text-warning"
            : "text-muted-foreground"
        }
      >
        {r.unplaced_quantity ?? 0}
      </span>
    )),
    col(w("状态", "Status"), status),
  ];
  function endpoint(r: PlanningRecord, side: "a" | "b") {
    const a = r.item?.attributes;
    const ref = r.reference_circuit;
    const device = side === "a" ? a?.endpoint_a_device ?? ref?.device_a : a?.endpoint_b_device ?? ref?.device_b;
    const socket = side === "a" ? ref?.connector_path_a : ref?.connector_path_b;
    const port = side === "a" ? a?.endpoint_a_port ?? ref?.port_path_a : a?.endpoint_b_port ?? ref?.port_path_b;
    return (
      <div className="min-w-48">
        <div className="font-medium">
          {device || text(side === "a" ? r.endpoint_a : r.endpoint_b)}
        </div>
        {device &&
          a?.engineering?.["network.planning_bond_owner"] === device && (
            <span className="text-xs text-muted-foreground">
              {w("计划 Bond 成员", "Planned Bond member")}
            </span>
          )}
        {r.material_uses?.[0] && <div className="text-xs text-muted-foreground">{name(side === "a" ? r.material_uses[0].endpoint_a_role : r.material_uses[0].endpoint_b_role)}</div>}
        {port && (
          <div className="mt-1 text-xs text-muted-foreground">{socket ? `${socket} · ${port}` : port}</div>
        )}
      </div>
    );
  }
  const connectionColumns = [
    col(w("A端设备 / 端口", "Endpoint A"), (r) => endpoint(r, "a")),
    col(w("B端设备 / 端口", "Endpoint B"), (r) => endpoint(r, "b")),
    col(w("网络", "Network"), (r) => (
      <>
        <div>{name(r.material_uses?.[0]?.application ?? r.plane)}</div>
        <div className="mt-1 text-xs text-muted-foreground">
          {name(r.technology)}
          {r.target_speed_bps ? ` · ${r.target_speed_bps / 1e9}G` : ""}
          {r.reference_circuit && [`Plane ${r.reference_circuit.logical_plane}`, r.reference_circuit.rail && `Rail ${r.reference_circuit.rail}`, r.reference_circuit.scalable_unit?.split("/").at(-1)].filter(Boolean).map(v => ` · ${v}`).join("")}
          {r.item?.attributes.engineering?.["network.planning_plane"] &&
            ` · ${w("平面", "Plane")} ${r.item.attributes.engineering["network.planning_plane"]}`}
          {r.item?.attributes.engineering?.["network.planning_unit"] &&
            ` · SU ${r.item.attributes.engineering["network.planning_unit"]}`}
          {r.item?.attributes.engineering?.["network.planning_rail"] &&
            ` · Rail ${r.item.attributes.engineering["network.planning_rail"]}`}
        </div>
      </>
    )),
    col(w("选中线缆 / 标准长度", "Selected cable / length"), (r) => (
      <>
        <div className="font-medium">
          {r.item?.attributes.engineering?.["cable.model"] ||
            (r.status === "assembly_sku" && r.cable_candidates?.[0]?.label) ||
            w("待匹配规格", "Specification to match")}
        </div>
        <div className="mt-1 text-xs text-muted-foreground">
          {r.length_m != null ? `${r.length_m} m` : r.status === "assembly_sku" && r.cable_candidates?.[0]?.nominal_length_m ? `${r.cable_candidates[0].nominal_length_m} m` : "—"}
        </div>
        {r.status === "assembly_required" && r.message && <div className="mt-1 text-xs text-warning">{w(...issueReason(r.message))}</div>}
        {r.length_min_m != null && r.length_max_m != null && (
          <div className="mt-1 text-xs text-muted-foreground">
            {w("路径估算", "Route estimate")} {r.length_min_m.toFixed(2)}–
            {r.length_max_m.toFixed(2)} m
          </div>
        )}
      </>
    )),
    col(w("两端模块", "Endpoint modules"), (r) => {
      const e = r.item?.attributes.engineering;
      const a = e?.["optics.a.model_revision_id"],
        b = e?.["optics.b.model_revision_id"];
      return a || b ? (
        <div className="min-w-36 text-xs">
          <div>
            A ·{" "}
            {a
              ? labels.get(a) || w("已选目录型号", "Catalog model selected")
              : "—"}
          </div>
          <div className="mt-1">
            B ·{" "}
            {b
              ? labels.get(b) || w("已选目录型号", "Catalog model selected")
              : "—"}
          </div>
        </div>
      ) : (
        <span className="text-xs text-muted-foreground">
          {r.reference_circuit ? w("参考接线", "Reference circuit") : r.status === "specification_required" || r.status === "choose_catalog_sku" ? w("待匹配", "Pending selection") : w("此段未单列模块", "No separate optic on this segment")}
        </span>
      );
    }),
    col(w("状态", "Status"), (r) => r.reference_circuit
      ? <span className="text-xs text-warning">{r.reference_circuit.optical_path === "shuffle" ? w("经 Shuffle · 待核配线通道","Via shuffle · channel assignment pending") : r.reference_circuit.optical_path === "direct" ? w("直连 · 待核施工线缆","Direct · installation cable pending") : w("待匹配施工光路", "Optical path pending")}</span>
      : status(r)),
  ];
  const materialUse = (r: PlanningRecord) => r.material_uses?.length ? r.material_uses.map((u,i) =>
    <div key={i} className="min-w-40 text-xs leading-5"><strong>{name(u.application)}</strong>{u.service && ` · ${name(u.service)}`}
      <div>{name(u.endpoint_a_role)} → {name(u.endpoint_b_role)}{u.installed_side && ` · ${w("模块装于","Installed on")} ${name(u.installed_side === "a" ? u.endpoint_a_role : u.endpoint_b_role)}`}</div>
    </div>) : r.plane ? name(r.plane) : "—";
  const cableColumns = [
    col(w("线缆型号", "Cable model"), (r) => (
      <div className="font-medium">{r.label}</div>
    )),
    col(w("业务与连接用途", "Service and endpoints"), materialUse),
    col(w("线缆两端 / 传输介质", "Cable ends / medium"), (r) => (
      <>
        <div>
          {[r.connector_a, r.connector_b].filter(Boolean).join(" ↔ ") || "—"}
        </div>
        <div className="mt-1 text-xs text-muted-foreground">
          {name(r.medium)}
        </div>
      </>
    )),
    col(w("标准长度", "Nominal length"), (r) =>
      r.length_m != null ? `${r.length_m} m` : "—",
    ),
    col(
      w("数量", "Quantity"),
      (r) => `${r.quantity ?? 0} ${r.status === "reference_requirement" || r.procurement_kind === "connection_requirement" ? w("条连接需求", "required links") : w("根", "cables")}`,
    ),
    col(w("选型状态", "Selection"), status),
  ];
  const opticColumns = [
    col(w("模块 / 组件型号", "Optic / assembly model"), (r) => (
      <div className="font-medium">{r.label}</div>
    )),
    col(w("业务与安装位置", "Service and installation point"), materialUse),
    col(w("设备侧 / 光纤侧", "Equipment / fiber interface"), (r) =>
      [r.connector_a, r.connector_b].filter(Boolean).join(" → ") || "—"),
    col(
      w("规划数量", "Planned quantity"),
      (r) => `${r.quantity ?? 0} ${w("个", "units")}`,
    ),
    col(w("数量含义", "Counting basis"), (r) =>
      r.quantity_basis === "physical_endpoint_requirement"
        ? w("按独立物理笼口计数", "Per physical cage")
        : w("连接组件需求", "Connection assembly demand"),
    ),
    col(w("选型状态", "Selection"), status),
  ];
  const nonCable = bomRows.filter(
    (r) =>
      r.procurement_kind === "optic_requirement" ||
      (r.procurement_kind === "connection_requirement" &&
        r.quantity_basis === "physical_endpoint_requirement"),
  );
  const cables = bomRows.filter((r) => !nonCable.includes(r));
  if (!solution)
    return (
      <div className="rounded-xl border bg-card p-10 text-center text-muted-foreground">
        {w("当前没有可查看的方案。", "No solution available.")}
      </div>
    );
  const openTab = (id: string) => {
    url({
      review_tab: id, review_arch: "", review_logical_plane: "", review_rail: "",
      review_q: "",
      review_group: "",
      review_plane: "",
      review_device_group: "",
    });
    document
      .getElementById("planning-review-results")
      ?.scrollIntoView({ block: "start" });
  };
  const sections = [
    ["room", w("机房与落位", "Room & placement"), LayoutGrid],
    ["devices", w("设备汇总", "Device summary"), Server],
    ["connections", w("端接规划", "Connection plan"), Cable],
    ["cables", w("线缆规划", "Cable plan"), Package],
    ["spares", w("备件规划", "Spare planning"), Warehouse],
  ] as const;
  const findings = reviewFindings(
    solution.issues,
    savedInput?.device_groups,
    savedInput?.resources.map((rack) => rack.resource_key),
  );
  const engineeringChecks = engineeringRequirementFindings(solution.issues);
  const siteSuggestions = (generation.proposal?.site_suggestions ?? []).flatMap(
    (suggestion) => {
      if (suggestion.category === "expansion" || suggestion.category === "boot")
        return [];
      const section = {
        external_handoff: "external_links",
        storage: "storage_groups",
        facilities: "facility_groups",
        cabling: "paths",
      }[suggestion.category];
      return [{ ...suggestion, section }];
    },
  );
  const pending = findings.filter((finding) => !finding.advisory);
  const pendingConstraints = engineeringChecks.filter(
    (check) => !check.satisfied && !check.optional,
  );
  const historical =
    currentInputVersion != null &&
    currentInputVersion !== generation.input_version;
  const quantityConflict = computeQuantityConflict(savedInput);
  const inputGroups = savedInput?.device_groups;
  const matched = solution.effective_device_groups ?? generation.matched_groups ?? [];
  // The run returns effective groups after Go has validated and applied the proposal.
  const constrainedGroups = matched.filter(
    (g) =>
      g.fixed_rack ||
      g.fixed_row ||
      g.fixed_u_start != null ||
      g.fixed_u_positions?.length ||
      g.excluded_racks?.length ||
      g.excluded_rows?.length ||
      g.same_rack ||
      g.separate_racks,
  );
  const inputKeys = new Set(inputGroups?.map((group) => group.group_key));
  const splitGroups = (inputGroups ?? []).flatMap((input) => {
    if (
      input.asset_type !== "switch" ||
      (input.role && input.role !== "unassigned")
    )
      return [];
    const parts = matched.filter(
      (g) =>
        g.asset_type === "switch" &&
        g.model_revision_id === input.model_revision_id &&
        (g.group_key === input.group_key ||
          (!inputKeys.has(g.group_key) &&
            ((g.role === "leaf" && g.group_key === input.group_key + "-leaf") ||
              (g.role === "spine" &&
                g.group_key === input.group_key + "-spine")))),
    );
    return parts.length > 1 &&
      parts.reduce((sum, g) => sum + g.quantity, 0) === input.quantity
      ? [{ input, parts }]
      : [];
  });
  return (
    <div className="space-y-5">
      <section className="overflow-hidden rounded-xl border bg-card">
        <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
          <div>
            <h2 className="font-semibold">
              {w("本期工程方案", "Current engineering plan")}
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {historical ? w(`历史生成结果 · 基于输入 v${generation.input_version}，当前草稿 v${currentInputVersion}`, `Historical result · input v${generation.input_version}, current draft v${currentInputVersion}`) : `${w("输入版本","Input version")} ${generation.input_version}`} ·{" "}
              {new Date(generation.created_at).toLocaleString()}
            </p>
          </div>
          <PlanningNamingRule w={w} />
        </div>
        <PlanningDelivery solution={solution} w={w} />
        {solution && <div className="grid border-t xl:grid-cols-[minmax(16rem,20rem)_minmax(0,1fr)]">
          <div className="border-b bg-card xl:border-b-0 xl:border-r">
            <ComputeWiringChoice solutions={choices} selected={selectedSolution} staged={generation.staged_solution}
              onChoose={(key) => url({
                generation: generation.generation_id, solution: key, review_q: "",
                review_device_group: "", review_group: "", review_plane: "", review_arch:"", review_logical_plane:"", review_rail:"", review_placement_group: "", rack: "", review_room: "",
              })} w={w} />
            {solution.compute_reference_choices?.some(g => g.choices.some(c => c.reference_layout || c.reference_sizing)) && <Button type="button" size="sm" variant="ghost" className="mb-3 ml-4"
              aria-expanded={showReference} onClick={() => setShowReference(current => !current)}>
              {showReference ? w("收起参考定容", "Hide reference sizing") : w("查看参考定容", "View reference sizing")}
            </Button>}
          </div>
          <PlanningNetworkCanvas deviceGroups={matched} plan={planId} generation={generation.generation_id} solution={solution}
            onOpen={(group, plane) => {
              url({ review_tab: "connections", review_group: group, review_plane: plane, review_q: "", review_arch:"", review_logical_plane:"", review_rail:"" });
              document.getElementById("planning-review-results")?.scrollIntoView({ block: "start" });
            }} />
        </div>}
        <AssemblyWiringTable rows={solution?.assembly_wiring} w={w} />
        {solution?.compute_reference_choices?.map(({ network_group, choices: referenceOptions }) => {
          const applied = solution.effective_network_requirements?.find(
            requirement => requirement.plane === "compute" && requirement.network_group === network_group,
          )?.compute_architecture_id;
          const choice = referenceOptions.find(item => item.architecture_id === applied);
          if (choice?.hgx_ncp_sizing) return <HgxNetworkParameters key={network_group} platforms={choice.reference.platforms} sizing={choice.hgx_ncp_sizing} w={w} inspect={(plane, rail) => {
            url({review_tab:"connections",review_group:"all",review_plane:"compute",review_q:"",review_arch:applied ?? "",review_logical_plane:plane,review_rail:rail});
            document.getElementById("planning-review-results")?.scrollIntoView({block:"start"});
          }} />;
          if (!showReference) return null;
          if (choice?.reference_layout) {
            const layout = choice.reference_layout;
            return <section key={network_group} className="border-t px-5 py-3 text-sm">
              <h3 className="font-semibold">{w("Spectrum-X 双平面计算网", "Spectrum-X dual-plane compute fabric")}</h3>
              <p className="mt-1">{w(`${layout.tiers} 层 · ${layout.planes} 平面 · 最多 ${layout.maximum_racks} 柜`, `${layout.tiers} tiers · ${layout.planes} planes · up to ${layout.maximum_racks} racks`)}</p>
              <ArchitectureSources reference={choice.reference} groups={choice.device_groups} evidence={choice.evidence} layout={layout} w={w} />
              {choice.findings?.map(finding => <p key={finding.code} className="mt-1 text-muted-foreground">{w(...issueReason(finding.message))}</p>)}
            </section>;
          }
          return choice?.reference_sizing ? <section key={network_group} className="border-t">
            <h3 className="px-5 py-3 text-sm font-semibold">
              {w("本候选计算网参考定容", "Selected design compute sizing")}{network_group && ` · ${network_group}`}
            </h3>
            <RubinArchitectureCanvas sizing={choice.reference_sizing} evidence={choice.evidence} w={w} />
          </section> : null;
        })}
        <PlanningSummary solution={solution} groups={matched.length ? matched : (inputGroups ?? [])} w={w} />
        {quantityConflict && (
          <div className="flex flex-wrap items-start justify-between gap-3 border-t bg-warning/5 px-5 py-4">
            <div className="flex min-w-0 gap-3">
              <AlertCircle className="mt-0.5 size-4 shrink-0 text-warning" />
              <div className="min-w-0 text-sm">
                <p className="font-medium">
                  {w("计算服务器数量不一致", "Compute server quantity differs")}
                </p>
                <p className="mt-1 text-muted-foreground">
                  {w("目标描述", "Project objective")}{" "}
                  <strong>{quantityConflict.target}</strong>
                  {" · "}
                  {w(
                    "设备需求（方案按此生成）",
                    "Device demand used for this plan",
                  )}{" "}
                  <strong>{quantityConflict.demand}</strong>
                </p>
                <p className="mt-2 break-words text-xs text-muted-foreground">
                  {quantityConflict.objective}
                </p>
              </div>
            </div>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="ghost"
                onClick={() => onAdjust({ focus: "customer-notes" })}
              >
                {w(...inputAction["customer-notes"])}
              </Button>
              <Button
                size="sm"
                variant="outline"
                onClick={() => onAdjust({ focus: "devices" })}
              >
                {w("核对设备需求", "Review device demand")}
                <ArrowRight className="size-3.5" />
              </Button>
            </div>
          </div>
        )}
        {(pending.length > 0 || pendingConstraints.length > 0) && (
          <div className="flex flex-wrap items-center gap-2 border-t px-5 py-3">
            <span className="text-sm font-medium">
              {w("确认前需要处理", "Before confirming")}
            </span>
            {sections.map(([id, label]) => {
              const count = pending.filter(
                (finding) => finding.tab === id,
              ).length;
              return count ? (
                <Button
                  key={id}
                  size="sm"
                  variant="outline"
                  onClick={() => openTab(id)}
                >
                  {label} · {count}
                  <ArrowRight className="size-3.5" />
                </Button>
              ) : null;
            })}
            {pendingConstraints.length > 0 && (
              <Button size="sm" variant="outline" asChild>
                <a href="#planning-review-requirements">
                  {w("工程约束", "Engineering requirements")} ·{" "}
                  {pendingConstraints.length}
                  <ArrowRight className="size-3.5" />
                </a>
              </Button>
            )}
          </div>
        )}
      </section>
      {engineeringChecks.length > 0 && (
        <section
          id="planning-review-requirements"
          className="scroll-mt-20 overflow-hidden rounded-xl border bg-card"
        >
          <h3 className="border-b px-5 py-3 text-sm font-semibold">
            {w("工程约束核查", "Engineering requirements check")}
          </h3>
          <ul className="divide-y px-5">
            {engineeringChecks.map((check, index) => {
              const Status = check.satisfied ? CheckCircle2 : AlertCircle;
              const tone = check.satisfied
                ? "text-success"
                : check.optional
                  ? "text-info"
                  : check.critical
                    ? "text-destructive"
                    : "text-warning";
              return (
                <li
                  key={check.code + ":" + check.scope + ":" + index}
                  className="flex flex-wrap items-center gap-3 py-3 text-sm"
                >
                  <Status className={`size-4 ${tone}`} aria-hidden="true" />
                  <div className="min-w-0 flex-1">
                    <p>{w(...check.reason)}</p>
                    <p className={`mt-1 text-xs ${tone}`}>
                      {check.optional
                        ? w("资料待补（选填）", "Optional data pending")
                        : check.satisfied
                          ? w("满足", "Met")
                          : check.critical
                            ? w("未通过", "Failed")
                            : w("待处理", "Needs action")}
                      {check.scope && " · " + check.scope}
                    </p>
                  </div>
                  {!check.satisfied && (
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      onClick={() => onAdjust(check.target)}
                    >
                      {w(
                        ...(check.actionLabel ??
                          inputAction[check.target.focus]),
                      )}
                    </Button>
                  )}
                </li>
              );
            })}
          </ul>
        </section>
      )}
      <section
        id="planning-review-results"
        className="scroll-mt-4 overflow-hidden rounded-xl border bg-card"
      >
        <div className="flex flex-wrap items-center justify-between gap-3 border-b p-3">
          <div className="flex flex-wrap gap-1">
            {sections.map(([id, label, Icon]) => (
              <Button
                key={id}
                size="sm"
                variant={tab === id ? "secondary" : "ghost"}
                onClick={() => url({ review_tab: id })}
              >
                <Icon className="size-3.5" />
                {label}
              </Button>
            ))}
          </div>
        </div>
        {findings
          .filter((finding) => finding.tab === tab)
          .map(({ issue, reason, impact, advisory, target }, index) => {
            const Icon = advisory ? Info : AlertCircle;
            return (
              <div
                key={`${issue.code}:${issue.subject}:${index}`}
                className="flex flex-wrap items-start gap-3 border-b px-5 py-3 text-sm"
              >
                <Icon
                  className={`mt-0.5 size-4 shrink-0 ${advisory ? "text-muted-foreground" : "text-warning"}`}
                />
                <div className="min-w-0 flex-1">
                  <div className="font-medium">{w(...reason)}</div>
                  {issue.subject && (
                    <div className="mt-1 break-words text-xs text-muted-foreground">
                      {issue.subject}
                      {issue.code !== "RACK_EXPANSION_RECOMMENDED" &&
                        ` · ${issue.count}`}
                      {issue.code === "POWER_UNKNOWN" && w(" 台", " devices")}
                    </div>
                  )}
                  {impact && (
                    <div className="mt-1 text-xs text-muted-foreground">
                      {advisory && (
                        <span className="mr-2 font-medium">
                          {w("说明", "Note")}
                        </span>
                      )}
                      {w(...impact)}
                    </div>
                  )}
                </div>
                {target && (
                  <Button
                    variant="outline"
                    size="sm"
                    className="ml-auto shrink-0"
                    onClick={() => onAdjust(target)}
                  >
                    {w(...inputAction[target.focus])}
                    <ArrowRight className="size-3.5" />
                  </Button>
                )}
              </div>
            );
          })}
        <ErrorNotice
          error={
            groups.error ||
            resources.error ||
            demands.error ||
            bom.error ||
            connections.error ||
            groupDevices.error
          }
        />
        {tab === "room" &&
          (resources.isPending ? (
            <Skeleton className="m-5 h-96" />
          ) : (
            <PlanningPlacementCanvas
              planId={planId}
              runId={generation.generation_id}
              solution={solution}
              resources={resourceRows}
              roomLayouts={savedInput?.room_layouts}
              constrainedGroups={constrainedGroups}
              group={params.get("review_placement_group") || ""}
              onGroup={(v) => url({ review_placement_group: v })}
              rackId={params.get("rack") || ""}
              onRack={(v) => url({ rack: v, review_room: "" })}
              room={params.get("review_room") || ""}
              onRoom={(v) => url({ review_room: v, rack: "" })}
              hasMore={!!resources.hasNextPage}
              onMore={() => void resources.fetchNextPage()}
            />
          ))}
        {tab === "devices" && (
          <>
            <div className="flex items-center justify-between px-5 py-4">
              <h3 className="font-medium">
                {w("本方案设备汇总", "Solution device totals")}
              </h3>
              <span className="text-xs text-muted-foreground">
                {solution.device_count}{" "}
                {w(
                  "个规划资产（含整柜成员）",
                  "planned assets including assembly members",
                )}{" "}
                · {solution.unplaced_count} {w("台待落位", "unplaced")}
              </span>
            </div>
            {splitGroups.map(({ input, parts }) => (
              <div
                key={input.group_key}
                className="flex flex-wrap items-center gap-2 border-y bg-muted/25 px-5 py-3 text-sm"
              >
                <span className="font-medium">
                  {input.group_key} · {w("录入", "Input")} {input.quantity}{" "}
                  {w("台", "devices")}
                </span>
                <ArrowRight className="size-4 text-muted-foreground" />
                {parts.map((g) => (
                  <Button
                    key={g.group_key}
                    variant="outline"
                    size="sm"
                    aria-pressed={deviceGroup === g.group_key}
                    onClick={() =>
                      url({
                        review_device_group:
                          deviceGroup === g.group_key ? "" : g.group_key,
                      })
                    }
                  >
                    {g.quantity}{" "}
                    {g.role && g.role !== "unassigned"
                      ? name(g.role)
                      : w("台未参与配线", "unwired")}
                  </Button>
                ))}
              </div>
            ))}
            {deviceGroup && (
              <div className="border-b p-4">
                <div className="mb-2 flex items-center justify-between">
                  <h4 className="text-sm font-medium">{deviceGroup}</h4>
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => url({ review_device_group: "" })}
                  >
                    {w("收起", "Close")}
                  </Button>
                </div>
                {groupDevices.isPending ? (
                  <Skeleton className="h-16" />
                ) : (
                  <Table
                    data={recordRows(groupDevices.data?.pages)}
                    columns={[
                      col(w("设备", "Device"), (r) => r.label),
                      col(w("角色", "Role"), (r) =>
                        r.device_role
                          ? name(r.device_role)
                          : w("未分配", "Unassigned"),
                      ),
                      col(w("机柜", "Rack"), (r) => r.rack_key || "—"),
                    ]}
                  />
                )}
                {groupDevices.hasNextPage && (
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => void groupDevices.fetchNextPage()}
                  >
                    {w("更多设备", "More devices")}
                  </Button>
                )}
              </div>
            )}
            {demands.isPending ? (
              <Skeleton className="m-5 h-40" />
            ) : (
              <Table data={demandRows} columns={demandColumns} />
            )}{" "}
            {demands.hasNextPage && (
              <Button
                variant="outline"
                className="m-4"
                onClick={() => void demands.fetchNextPage()}
              >
                {w("更多设备组", "More groups")}
              </Button>
            )}
          </>
        )}
        {tab === "connections" && (
          <>
            {!!solution.compute_units?.length && (
              <section className="border-b">
                <h3 className="px-5 py-3 text-sm font-semibold">
                  {w("SU 与网络容量", "SU and network capacity")}
                </h3>
                <div className="max-h-80 overflow-auto">
                  <table className="w-full text-left text-sm">
                    <thead className="sticky top-0 bg-card text-xs text-muted-foreground">
                      <tr>
                        <th className="px-5 py-2">SU</th>
                        <th className="px-3 py-2">
                          {w("节点 / GPU", "Nodes / GPUs")}
                        </th>
                        <th className="px-3 py-2">
                          {w("机柜 / IT 功耗", "Racks / IT load")}
                        </th>
                        <th className="px-3 py-2">
                          {w(
                            "接入 / Leaf 上联 / 跨 SU 容量上界",
                            "Access / leaf uplinks / cross-SU upper bound",
                          )}
                        </th>
                      </tr>
                    </thead>
                    <tbody className="divide-y">
                      {solution.compute_units.map((unit) => (
                        <tr
                          key={`${unit.network_group}/${unit.unit_key}`}
                          className="hover:bg-accent/30"
                        >
                          <td className="px-5 py-2">
                            <div className="font-medium">
                              {unit.unit_key.split("/").at(-1)}
                            </div>
                            <div className="text-xs text-muted-foreground">
                              {[
                                unit.compute_pod,
                                unit.network_group,
                                unit.reference_id,
                              ]
                                .filter(Boolean)
                                .join(" · ")}
                            </div>
                          </td>
                          <td className="px-3 py-2 tabular-nums">
                            {unit.planned_nodes}/{unit.reference_nodes} ·{" "}
                            {unit.gpu_count ?? "—"}
                          </td>
                          <td className="px-3 py-2 tabular-nums">
                            {unit.rack_count} ·{" "}
                            {unit.power_w == null
                              ? "—"
                              : `${(unit.power_w / 1000).toFixed(1)} kW`}
                            {unit.missing_power_nodes > 0 && (
                              <span className="ml-1 text-xs text-muted-foreground">
                                {w(
                                  `缺 ${unit.missing_power_nodes} 台功耗`,
                                  `${unit.missing_power_nodes} load values missing`,
                                )}
                              </span>
                            )}
                            {unit.registered_pdu_count != null && (
                              <div className="text-xs text-muted-foreground">
                                {unit.registered_pdu_count} PDU
                              </div>
                            )}
                            {!!unit.power_zones?.length && (
                              <div className="text-xs text-muted-foreground">
                                {w("供电", "Power")} ·{" "}
                                {unit.power_zones.join(" · ")}
                              </div>
                            )}
                            {!!unit.cooling_zones?.length && (
                              <div className="text-xs text-muted-foreground">
                                {w("液冷", "Liquid cooling")} ·{" "}
                                {unit.cooling_zones.join(" · ")}
                              </div>
                            )}
                          </td>
                          <td className="px-3 py-2 tabular-nums">
                            {unit.planes.map((lane) => (
                              <div key={lane.plane}>
                                {lane.plane} ·{" "}
                                {[
                                  lane.access_gbps,
                                  lane.leaf_uplink_gbps,
                                  lane.cross_su_upper_bound_gbps ?? "—",
                                ].join(" / ")}{" "}
                                Gbps
                                {lane.cross_su_peer_access_gbps != null && (
                                  <span className="ml-1 text-xs text-muted-foreground">
                                    {w(
                                      "跨 SU 网络／对端接入",
                                      "Cross-SU network / peer access",
                                    )}{" "}
                                    {lane.cross_su_network_upper_bound_gbps ??
                                      "—"}{" "}
                                    / {lane.cross_su_peer_access_gbps} Gbps
                                  </span>
                                )}
                                {lane.cross_su_oversubscription_lower_bound && (
                                  <span className="ml-1 text-xs text-muted-foreground">
                                    ≥{" "}
                                    {lane.cross_su_oversubscription_lower_bound.toFixed(
                                      2,
                                    )}
                                    :1
                                  </span>
                                )}
                              </div>
                            ))}
                            {!unit.planes.length && (
                              <span className="text-muted-foreground">
                                {w("待分配端接", "No assigned links")}
                              </span>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </section>
            )}
            <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
              <div>
                <h3 className="font-medium">
                  {w("规划端接明细", "Planned terminations")}
                </h3>
                <p className="mt-1 text-xs text-muted-foreground">
                  {w("已生成端接", "Planned connections")} {solution.connection_count}{" "}
                  {!!solution.reference_connection_count && <>· {w("参考 Lane", "Reference lanes")} {solution.reference_connection_count}{" "}</>}
                  ·{" "}
                  {memberGroup
                    ? w("当前查询已加载", "Loaded for this query")
                    : w("已加载分组", "Groups loaded")}{" "}
                  {memberGroup ? connectionRows.length : groupRows.length}
                  {(memberGroup ? connections.hasNextPage : groups.hasNextPage)
                    ? "+"
                    : ""}
                </p>
              </div>
              <div className="flex gap-2">
                <Input
                  className="w-60"
                  aria-label={w("搜索设备或端口", "Search device or port")}
                  placeholder={w("搜索设备或端口…", "Search device or port…")}
                  value={query}
                  onChange={(e) => {
                    url({ review_q: e.target.value, review_group: "all" });
                  }}
                />
                <Choice
                  label={w("网络范围", "Network scope")}
                  value={params.get("review_plane") || "all"}
                  onChange={(v) => url({ review_plane: v === "all" ? "" : v, review_arch:"", review_logical_plane:"", review_rail:"", review_group:"all" })}
                  options={[
                    ["all", w("全部网络", "All networks")],
                    ["compute", w("计算网络", "Compute")],
                    ["management", w("带内管理", "In-band management")],
                    ["oob", w("带外管理", "OOB")],
                    ["storage", w("存储网络", "Storage")],
                  ]}
                />
                {(params.get("review_rail") || params.get("review_logical_plane")) && <Button type="button" variant="outline" size="sm" onClick={() => url({review_arch:"",review_logical_plane:"",review_rail:""})}>
                  Plane {params.get("review_logical_plane")} · Rail {params.get("review_rail")} · {w("清除筛选","Clear filter")}
                </Button>}
              </div>
            </div>
            {!memberGroup ? (
              <div className="space-y-3 border-t bg-muted/15 p-5">
                <div className="flex items-center justify-between">
                  <p className="text-xs text-muted-foreground">
                    {w(
                      "按网络与设备组查看，点击展开真实端接。",
                      "Grouped by network and device group. Open a group to inspect its connections.",
                    )}
                  </p>
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => url({ review_group: "all" })}
                  >
                    {w("查看全部端接", "All connections")}
                  </Button>
                </div>
                {groups.isPending ? (
                  <Skeleton className="h-32" />
                ) : (
                  <div className="divide-y">
                    {groupRows.map((g) => (
                      <button
                        key={g.record_key}
                        onClick={() => url({ review_group: g.group_key || "" })}
                        className="flex w-full flex-wrap items-center justify-between gap-x-4 gap-y-2 px-2 py-3 text-left transition-colors hover:bg-accent/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        <div className="order-2 flex items-center gap-4 text-xs text-muted-foreground">
                          <span>
                            {name(g.plane)} · {name(g.technology)}
                          </span>
                          <span className="font-medium text-primary">
                            {g.quantity} {w("条连接", "connections")}
                          </span>
                        </div>
                        <div className="flex items-center gap-3 text-sm font-medium">
                          <span>
                            {g.endpoint_a_group || w("未分组", "Ungrouped")}
                          </span>
                          <ArrowRight className="size-4 shrink-0 text-muted-foreground" />
                          <span>
                            {g.endpoint_b_group || w("未分组", "Ungrouped")}
                          </span>
                        </div>
                      </button>
                    ))}
                  </div>
                )}
                {groups.hasNextPage && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => void groups.fetchNextPage()}
                  >
                    {w("更多网络分组", "More groups")}
                  </Button>
                )}
              </div>
            ) : (
              <>
                <div className="border-y px-5 py-2">
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => url({ review_group: "" })}
                  >
                    {w("返回分组概览", "Back to groups")}
                  </Button>
                </div>
                {connections.isPending ? (
                  <Skeleton className="m-5 h-40" />
                ) : connectionRows.length ? (
                  <Table data={connectionRows} columns={connectionColumns} />
                ) : (
                  <p className="p-10 text-center text-sm text-muted-foreground">
                    {w(
                      "没有符合当前条件的端接记录。",
                      "No matching connections.",
                    )}
                  </p>
                )}
                {connections.hasNextPage && (
                  <div className="border-t p-4 text-center">
                    <Button
                      variant="outline"
                      disabled={connections.isFetchingNextPage}
                      onClick={() => void connections.fetchNextPage()}
                    >
                      {w("加载更多端接", "More connections")}
                    </Button>
                  </div>
                )}
              </>
            )}
          </>
        )}
        {tab === "spares" && (
          <div className="space-y-3 p-4">
            <p className="text-sm text-muted-foreground">
              {w(
                "按型号填写额外备件，与方案一起入库。本期实施数量保持不变。",
                "Additional spares are committed with the plan. The deployment quantity stays the same.",
              )}
            </p>
            {spareRows.error ? (
              <ErrorNotice error={spareRows.error} />
            ) : spareRows.isPending ? (
              <Skeleton className="h-24" />
            ) : (
              <div className="overflow-x-auto">
                <table className="w-full text-sm">
                  <thead className="border-b text-left text-muted-foreground">
                    <tr>
                      {[
                        w("型号 / SKU", "Model / SKU"),
                        w("录入需求", "Entered demand"),
                        w("本期使用", "In use"),
                        w("方案备件", "Planned spares"),
                        w("额外备件", "Additional spares"),
                        w("计划总量", "Total"),
                      ].map((h) => (
                        <th className="px-3 py-2" key={h}>
                          {h}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {recordRows(spareRows.data?.pages).map((r) => {
                      const sku = r.record_key,
                        used = r.quantity ?? 0,
                        planned = r.planned_spare_quantity ?? 0;
                      const material =
                        r.asset_type === "cable" || r.asset_type === "optic";
                      const extra = locked
                        ? (r.additional_spare_quantity ?? 0)
                        : material
                          ? 0
                          : (extraSpares[sku] ?? 0);
                      return (
                        <tr key={sku} className="border-b last:border-0">
                          <td className="px-3 py-2 font-medium">
                            {r.label}
                            {r.length_m != null && (
                              <span className="ml-2 text-muted-foreground">
                                {r.length_m} m
                              </span>
                            )}
                          </td>
                          <td className="px-3 tabular-nums">{r.requested_material_quantity ?? "—"}</td>
                          <td className="px-3">{used}</td>
                          <td className="px-3">{planned}</td>
                          <td className="px-3">
                            {locked || !canStage || material ? (
                              extra
                            ) : (
                              <Input
                                className="w-24"
                                type="number"
                                min={0}
                                max={100000}
                                step={1}
                                placeholder="0"
                                aria-label={
                                  r.label +
                                  " " +
                                  w("额外备件", "additional spares")
                                }
                                value={extra || ""}
                                onChange={(e) => {
                                  const n = e.target.valueAsNumber;
                                  if (
                                    e.target.value &&
                                    (!Number.isSafeInteger(n) ||
                                      n < 0 ||
                                      n > 100000)
                                  )
                                    return;
                                  const next = { ...extraSpares };
                                  if (n > 0) next[sku] = n;
                                  else delete next[sku];
                                  setExtraSpares(next);
                                  sessionStorage.setItem(
                                    spareDraftKey,
                                    JSON.stringify(next),
                                  );
                                }}
                              />
                            )}
                          </td>
                          <td className="px-3 tabular-nums">
                            {used + planned + extra}{" "}
                            {r.asset_type === "cable"
                              ? w("根", "cables")
                              : r.asset_type === "optic" ||
                                  r.asset_type === "adapter"
                                ? w("件", "pcs")
                                : w("台", "units")}
                          </td>
                        </tr>
                      );
                    })}
                  </tbody>
                </table>
                {!spareRows.data?.pages[0]?.items.length && (
                  <p className="p-3">
                    {w(
                      "本方案暂无已选定型号。",
                      "No resolved SKUs in this plan.",
                    )}
                  </p>
                )}
              </div>
            )}
            {spareRows.hasNextPage && (
              <Button
                variant="outline"
                disabled={spareRows.isFetchingNextPage}
                onClick={() => void spareRows.fetchNextPage()}
              >
                {w("更多型号", "More SKUs")}
              </Button>
            )}
          </div>
        )}
        {tab === "cables" && (
          <>
            <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
              <div>
                <h3 className="font-medium">
                  {w("线缆与模块选型", "Cable & optic plan")}
                </h3>
                <p className="mt-1 text-xs text-muted-foreground">
                  {w(
                    "线缆使用目录标准长度，光模块按物理笼口计数。",
                    "Cables use catalog lengths; optics are counted per physical cage.",
                  )}
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="outline">
                  {w("已匹配", "Matched")} {solution.cable_count} ·{" "}
                  {solution.sku_count} SKU
                </Badge>
                {!!solution.unselected_cables && (
                  <Badge variant="outline">
                    {w("待选", "To select")} {solution.unselected_cables}
                  </Badge>
                )}
                {solution.procurement_length_m != null && (
                  <Badge variant="outline">
                    {Math.round(solution.procurement_length_m).toLocaleString()}{" "}
                    m
                  </Badge>
                )}
              </div>
            </div>
            {bom.isPending ? (
              <Skeleton className="m-5 h-40" />
            ) : (
              <>
                <Table data={cables} columns={cableColumns} />
                {nonCable.length > 0 && (
                  <>
                    <div className="border-y bg-muted/30 px-5 py-3 text-sm font-medium">
                      {w("光模块与连接组件", "Optics & connection assemblies")}
                    </div>
                    <Table data={nonCable} columns={opticColumns} />
                  </>
                )}
                {bom.hasNextPage && (
                  <Button
                    variant="outline"
                    className="m-4"
                    onClick={() => void bom.fetchNextPage()}
                  >
                    {w("更多规格", "More specifications")}
                  </Button>
                )}
              </>
            )}
          </>
        )}
      </section>
      <Sheet>
        <div className="flex items-center justify-between gap-3 border-y py-3 text-sm">
          <div className="flex items-baseline gap-3">
            <h3 className="font-medium">
              {w("型号与架构方案", "Models & architecture")}
            </h3>
            <span className="text-xs text-muted-foreground">
              {matched.length} {w("组", "groups")}
            </span>
          </div>
          <SheetTrigger asChild>
            <Button type="button" size="sm" variant="ghost">
              {w("查看方案依据", "View design details")}
            </Button>
          </SheetTrigger>
        </div>
        <SheetContent
          aria-describedby={undefined}
          className="overflow-y-auto sm:max-w-xl"
        >
          <SheetHeader>
            <SheetTitle>
              {w("型号与架构方案", "Models & architecture")}
            </SheetTitle>
          </SheetHeader>
          <div className="px-5 pb-5">
            <p className="mt-4 max-w-5xl text-sm leading-6 text-muted-foreground">
              {generation.proposal?.rationale}
            </p>
            {siteSuggestions.length > 0 && (
              <ul className="mt-4 divide-y border-y">
                {siteSuggestions.map((suggestion) => {
                  return (
                    <li
                      key={suggestion.category + ":" + suggestion.source_index}
                      className="flex flex-wrap items-center justify-between gap-2 p-3 text-sm"
                    >
                      <div>
                        <p>{suggestion.action}</p>
                        <p className="text-xs text-muted-foreground">
                          {suggestion.source_excerpt}
                        </p>
                      </div>
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        onClick={() =>
                          onAdjust({
                            focus: "site",
                            subject: suggestion.section,
                          })
                        }
                      >
                        {w("打开对应输入", "Open relevant input")}
                      </Button>
                    </li>
                  );
                })}
              </ul>
            )}
            <div className="mt-4 divide-y border-y">
              {matched.map((g) => (
                <div className="py-2 text-sm" key={g.group_key}>
                  <b>{g.model_description}</b>
                  <span className="ml-2 text-muted-foreground">
                    × {g.quantity}
                  </span>
                  <div className="mt-1 text-xs text-muted-foreground">
                    {g.group_key} · {name(g.role)}
                  </div>
                </div>
              ))}
            </div>
          </div>
        </SheetContent>
      </Sheet>
      <section
        className={`rounded-xl border bg-card p-5 ${done ? "border-success/30" : "border-primary/25"}`}
      >
        <div className="flex flex-wrap items-start justify-between gap-5">
          <div className="max-w-2xl">
            <div className="flex items-center gap-2">
              {done ? (
                <CheckCircle2 className="size-5 text-success" />
              ) : (
                <Download className="size-5 text-primary" />
              )}
              <h3 className="font-semibold">
                {previewOnly ? w("备选方案预览", "Alternative plan preview") : done
                  ? w("本方案已入库", "Solution committed")
                  : w("确认当前结果", "Confirm current result")}
              </h3>
            </div>
            <p className="mt-2 text-sm leading-6 text-muted-foreground">
              {previewOnly ? w("已采用的方案可在上方查看。", "The adopted design is available above.") : done
                ? w(
                    "规划设备、落位和连接已写入CMDB，可继续准备消费场景。",
                    "Planned devices, placements and connections are in CMDB.",
                  )
                : pendingReferenceWiring && referenceLaneCount > 50_000 ? w("当前参考通道超过单份配线表导出范围，施工光路尚未核定。","Reference channels exceed the wiring workbook limit; installation wiring remains unqualified.") : pendingReferenceWiring && referenceLaneCount === 0 ? w("当前设备配置与已选架构不匹配，请返回工程输入核对方案。","Current equipment does not qualify for the selected architecture. Review the inputs.") : pendingReferenceWiring && referenceLaneCount > 0
                  ? w(
                      "导出本方案，在 Links／Patch 中补齐已核定的线缆和配线通道，再从网络连接要求的「工程接线表」导入并重新生成。",
                      "Export this plan, complete the approved cable and patch assignments in Links and Patch, then import the engineering wiring schedule in Network Requirements and regenerate.",
                    )
                  : w(
                    "确认后将当前版本的结果写入 CMDB 规划。",
                    "Confirmation writes this version to CMDB as planning facts.",
                  )}
            </p>
            {exported === `${generation.generation_id}:${selectedSolution}` && (
              <p className="mt-2 flex items-center gap-1 text-xs text-success">
                <Check className="size-3" />
                {w("当前方案表格已导出", "Current solution exported")}
              </p>
            )}
            {!previewOnly && !done && historical && (
              <p className="mt-2 text-sm text-warning">
                {w(
                  `此方案基于输入版本 ${generation.input_version}，当前为版本 ${currentInputVersion}。请查看或重新生成当前输入版本的方案后入库。`,
                  `This solution uses input version ${generation.input_version}. The current version is ${currentInputVersion}. Open or regenerate a current solution to commit it.`,
                )}
              </p>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {!previewOnly && !done && (
              <Button
                variant="ghost"
                onClick={() => onAdjust()}
                disabled={working}
              >
                <SlidersHorizontal className="size-4" />
                {w("返回调整", "Adjust inputs")}
              </Button>
            )}
            <Button
              variant="outline"
              onClick={() => void download()}
              disabled={exporting}
            >
              {exporting ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Download className="size-4" />
              )}
              {w("导出工程表格", "Export workbook")}
            </Button>
            {done ? (
              <Button asChild>
                <Link
                  to={`/kickoff/interactive?plan=${planId}&generation=${generation.generation_id}&step=scenarios&scenario=topology`}
                >
                  {w("进入场景准备", "Scenario preparation")}
                  <ArrowRight className="size-4" />
                </Link>
              </Button>
            ) : !previewOnly && (
              <Button
                disabled={!canStage || working || pendingReferenceWiring !== false}
                onClick={() => {
                  setChecked(false);
                  setConfirm(generation.generation_id);
                }}
              >
                {working && <Loader2 className="size-4 animate-spin" />}
                {working
                  ? w("后台入库中", "Committing in background")
                  : task?.state === "failed" ||
                      job.data?.state === "partially_committed"
                    ? w("继续确认入库", "Resume commit")
                    : w("确认入库", "Confirm commit")}
              </Button>
            )}
          </div>
        </div>
        <ErrorNotice error={exportError || job.error || tasks.error} />
        {!previewOnly && generation.stage_error && (
          <p className="mt-3 text-sm text-destructive">
            {generation.stage_error}
          </p>
        )}
        {task?.error_code && (
          <p className="mt-3 text-sm text-destructive">
            {w(
              "入库未完成，请查看任务记录中的具体原因。",
              "Commit did not complete. See task history for details.",
            )}
          </p>
        )}
        {(working || task) && (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 border-t pt-4 text-xs">
            <span className="text-muted-foreground">
              {done
                ? w("已入库", "Committed")
                : working
                  ? w(
                      "系统正在准备并写入工程数据，可离开页面。",
                      "Preparing and writing records. You may leave this page.",
                    )
                  : name(task?.state)}
              {task ? ` · ${task.committed}/${task.total}` : ""}
            </span>
            <Button
              size="sm"
              variant="link"
              onClick={() => {
                url({ panel: "tasks", task_kind: "" });
                window.scrollTo({ top: 0, behavior: "instant" });
              }}
            >
              {done
                ? w("查看入库记录", "View commit record")
                : w("查看入库进度", "View execution")}
            </Button>
          </div>
        )}
      </section>
      <Dialog
        open={confirm === generation.generation_id}
        onOpenChange={(open) => {
          if (!open) setConfirm("");
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {w("确认当前版本入库", "Confirm current revision")}
            </DialogTitle>
            <DialogDescription>
              {w(
                "确认后，后台将提交下方所列的规划结果。",
                "Confirmation submits the planning result shown below.",
              )}
            </DialogDescription>
          </DialogHeader>
          <div className="rounded-lg bg-muted/40 p-4 text-sm">
            <b>{solutionTitle(solution, w)}</b>
            <p className="mt-2 text-muted-foreground">
              {solution.device_count} {w("个规划资产", "planned assets")} ·{" "}
              {solution.rack_count} {w("个使用机柜", "racks used")} ·{" "}
              {solution.connection_count} {w("条规划端接", "planned connections")}{!!referenceLaneCount && ` · ${referenceLaneCount} ${w("条参考 Lane","reference lanes")}`}
            </p>
            <p className="mt-2 text-xs text-muted-foreground">
              {w("输入版本", "Input version")} {generation.input_version} ·{" "}
              {new Date(generation.created_at).toLocaleString()}
            </p>
            {quantityConflict && (
              <p className="mt-2 text-sm text-warning">
                {w("计算服务器数量不一致", "Compute server quantity differs")} ·{" "}
                {quantityConflict.target} / {quantityConflict.demand}
              </p>
            )}
            {(pending.length > 0 || pendingConstraints.length > 0) && (
              <p className="mt-2 text-sm text-warning">
                {w("仍有待核对项", "Items still need review")} ·{" "}
                {[
                  ...(pendingConstraints.length > 0
                    ? [w("工程约束", "Engineering requirements")]
                    : []),
                  ...sections
                    .filter(([id]) =>
                      pending.some((finding) => finding.tab === id),
                    )
                    .map(([, label]) => label),
                ].join(" · ")}
              </p>
            )}
          </div>
          <label className="flex items-start gap-3 text-sm">
            <Checkbox
              checked={checked}
              onCheckedChange={(v) => setChecked(v === true)}
            />
            {w(
              "我已核对本方案，同意将规划结果录入CMDB。",
              "I have reviewed this solution and approve writing its planning facts to CMDB.",
            )}
          </label>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirm("")}>
              {w("返回核对", "Back to review")}
            </Button>
            <Button
              disabled={!checked || !canStage || staging || pendingReferenceWiring !== false}
              onClick={() => {
                setConfirm("");
                onStage(locked ? {} : extraSpares);
              }}
            >
              {w("确认入库", "Confirm commit")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
