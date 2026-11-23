import { RecognitionKnowledge } from "./RecognitionKnowledge";
import { useId, useState } from "react";
import { Link } from "@/routing";
import { ErrorNotice } from "../admin/common";
import {
  BulkModelMatch,
  pendingFactoryServerConfiguration,
  useModelGroups,
} from "./BulkModelMatch";
import {
  ArrowRight,
  Cable,
  Check,
  ChevronRight,
  CircleAlert,
  Layers3,
  Search,
  Sparkles,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { sourceEndpointGroup, type ReviewLane } from "./review-lanes";

type S = components["schemas"];
export const engineeringGroups = [
  ["gpu", "GPU 工程", "GPU infrastructure"],
  ["infrastructure", "管理／存储／CPU 工程", "Management, storage & CPU"],
  ["other", "其他工程资料", "Other engineering records"],
] as const;

export type EngineeringClasses = Partial<
  Record<
    (typeof engineeringGroups)[number][0],
    {
      count: number;
      devices: number;
      connections: number;
      placements: number;
      port_plans: number;
      materials: number;
      power?: number;
      layouts?: number;
      spares?: number;
      ready?: number;
      dependency?: number;
      attention?: number;
      source_reference: number;
      unresolved: number;
    }
  >
>;

// 识别快照和当前人工审核分开。关联中的端接可能有完整的原表双端。
type ConnectionRecognition = {
  candidates: number;
  source_complete: number;
  validated?: number;
  needs_review?: number;
  conflicting: number;
  repeated_source_pairs: number;
  same_source_endpoint: number;
  source_ports_with_multiple_peers_in_scope?: number;
  source_ports_with_peers_across_scopes?: number;
};

export function recognitionIssues(job: S["KickoffImport"]) {
  return (
    (job.engineering_summary?.skill_issues as
      { step: string; code: string }[] | undefined) ?? []
  ).filter(({ code }) => code !== "ROLE_REQUIRES_REVIEW");
}

const workbookLabels: Record<string, [string, string]> = {
  rack_elevation: ["机柜立面", "Rack elevations"],
  rack_grid: ["机柜点位", "Rack coordinates"],
  rack_layout: ["机房布局", "Room layouts"],
  rack_planning_scale: ["机柜规划", "Rack planning"],
  equipment_dimensions: ["设备尺寸", "Equipment dimensions"],
  grid_parameter: ["布局参数", "Layout parameters"],
  distance_diagram_labels: ["距离图标注", "Distance diagram labels"],
  cable_plan: ["线缆规格规划", "Cable specifications"],
  route_estimate: ["走线路径估算", "Route estimates"],
  special_route_estimates: ["特殊走线估算", "Special route estimates"],
  cable_workload: ["线缆用量", "Cable quantities"],
  spare_cable: ["备线", "Spare cabling"],
  material_bill: ["物料清单", "Bills of materials"],
  rack_power: ["单柜功率", "Rack power"],
  equipment_power: ["设备功率", "Equipment power"],
  power_summary: ["电力汇总", "Power summaries"],
  power_wiring: ["供电接线", "Power wiring"],
};

export function ImportOutcome({
  job,
  groups,
  loading,
  more,
  loadingMore,
  loadMore,
  search,
  onSearchChange,
  inspect,
  recover,
  recovering,
  canRecover,
}: {
  job: S["KickoffImport"];
  groups: S["KickoffReviewGroup"][];
  loading: boolean;
  more: boolean;
  loadingMore: boolean;
  loadMore: () => void;
  search: string;
  onSearchChange: (value: string) => void;
  inspect: (lane?: ReviewLane, group?: string) => void;
  recover: () => void;
  recovering: boolean;
  canRecover: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const issueDetailsId = useId();
  const [expandedImport, setExpandedImport] = useState<string>();
  const issuesExpanded = expandedImport === job.import_id;
  const modelGroups = useModelGroups(job.scope.project_id, job);
  const modelRows = modelGroups.data?.pages.flatMap((p) => p.items) || [];
  const pendingServerConfiguration = modelRows.reduce(
    (total, group) => total + pendingFactoryServerConfiguration(group),
    0,
  );
  const modelCountsKnown =
    !!modelGroups.data &&
    modelRows.every(
      (g) =>
        typeof g.model_matched === "number" &&
        typeof g.model_unmatched === "number",
    );
  const matched = modelCountsKnown
    ? modelRows.reduce((n, g) => n + g.model_matched!, 0)
    : undefined;
  const unmatched = modelCountsKnown
    ? modelRows.reduce((n, g) => n + g.model_unmatched!, 0)
    : undefined;
  const counts = job.review_summary;
  const rackMatches = (job.engineering_summary?.source_nvl72_racks || []) as {
    platform?: string;
    platform_basis?: "source" | "selected_profile";
    conflict?: boolean;
    compute_trays?: number;
    switch_trays?: number;
    power_shelves?: number;
    oob_devices?: number;
  }[];
  const summary = job.engineering_summary;
  const classes = summary?.engineering_classes as
    EngineeringClasses | undefined;
  const deviceGroups = (summary?.device_groups ?? {}) as Record<
    string,
    { count: number; matched: number }
  >;
  const sourceEndpointReview = summary?.source_endpoint_review as
    { count: number; names: string[] } | undefined;
  const endpointCount = sourceEndpointReview?.count ?? 0;
  const decisionCount = counts?.attention ?? 0;
  const decisionGroups =
    typeof summary?.attention_groups === "number"
      ? summary.attention_groups
      : undefined;
  const selectedRackPlatforms =
    job.equipment_profiles?.filter(
      (profile) => profile === "gb200" || profile === "gb300",
    ) ?? [];
  const rackSystemCount =
    deviceGroups.rack_scale_system?.count ?? rackMatches.length;
  const showRackScale = selectedRackPlatforms.length > 0 || rackSystemCount > 0;
  const count = (n: number) => n.toLocaleString(i18n.language);
  const deviceLine = [
    ["network_equipment", w("独立网络设备", "Standalone network devices")],
    ["server", w("计算服务器", "Compute servers")],
    ["management", w("管理与控制服务器", "Management and control servers")],
    ["storage", w("存储服务器", "Storage servers")],
    ["other", w("其他设备", "Other devices")],
  ] as const;
  const standaloneDevices = deviceLine.filter(
    ([key]) => deviceGroups[key]?.count > 0,
  );
  const rackMembers = [
    ["compute_trays", w("计算托盘", "Compute trays")],
    ["switch_trays", w("NVLink 交换托盘", "NVLink switch trays")],
    ["power_shelves", w("电源架", "Power shelves")],
    ["oob_devices", w("柜内管理设备", "In-rack management devices")],
  ] as const;
  const rackCounts = new Map<string, number>();
  for (const rack of rackMatches) {
    const label = rack.conflict
      ? w("平台待核对", "Platform conflict")
      : rack.platform_basis === "source"
        ? rack.platform?.toUpperCase()
        : rack.platform
          ? w(
              `参考 ${rack.platform.toUpperCase()}`,
              `${rack.platform.toUpperCase()} reference`,
            )
          : w("代际待确认", "Generation unconfirmed");
    if (label) rackCounts.set(label, (rackCounts.get(label) ?? 0) + 1);
  }
  const sourceMatchesSelection =
    selectedRackPlatforms.length === 1 &&
    rackMatches.length > 0 &&
    rackMatches.every(
      (rack) =>
        !rack.conflict &&
        rack.platform_basis === "source" &&
        rack.platform === selectedRackPlatforms[0],
    );
  const connections = summary?.recognition_connections as
    ConnectionRecognition | undefined;
  const workbook = summary?.workbook_engineering_results as
    Record<string, number> | undefined;
  const workbookRecords = Object.entries(workbookLabels).filter(
    ([key]) => (workbook?.[key] ?? 0) > 0,
  );
  const pending = counts?.processing ?? 0;
  const skillIssues = recognitionIssues(job);
  const incomplete = pending > 0 || skillIssues.length > 0;
  const issueGroups = new Map<
    string,
    { step: string; code: string; count: number }
  >();
  for (const { step, code } of skillIssues) {
    const key = JSON.stringify([step, code]);
    const group = issueGroups.get(key);
    if (group) group.count++;
    else issueGroups.set(key, { step, code, count: 1 });
  }
  const stepLabels: Record<string, string> = {
    understand: w("资料结构识别", "Source structure recognition"),
    understand_range: w("局部区域识别", "Source region recognition"),
    roles: w("跨表角色分析", "Cross-sheet role analysis"),
  };
  const reasonLabels: Record<string, string> = {
    "context deadline exceeded": w("处理超时", "Processing timed out"),
    AI_CONTEXT_LIMIT: w("超出模型上下文限制", "Model context limit exceeded"),
    AI_PROVIDER_BUSY: w("模型服务繁忙", "Model provider busy"),
    AI_BUDGET_EXCEEDED: w("模型调用额度不足", "Model call limit reached"),
    ROLE_REQUIRES_REVIEW: w("无法确定角色", "Role could not be determined"),
  };
  const budgetFailure = skillIssues.some(
    (issue) => issue.code === "AI_BUDGET_EXCEEDED",
  );
  const attention = groups.filter((g) => g.review_lane === "attention");
  const hasEndpointGroups = attention.some(
    (g) => g.issue_type === sourceEndpointGroup,
  );
  const explain = (g: S["KickoffReviewGroup"]) => {
    switch (g.issue_type) {
      case sourceEndpointGroup:
        return [
          g.subject_label ||
            w("端点设备待确认", "Endpoint device needs confirmation"),
          w(
            "端口已从原表保留。请核对这一组端接所指的设备。",
            "The source ports are preserved. Confirm the device referenced by these connections.",
          ),
        ];
      case "SOURCE_PORT_MULTIPLE_PEERS":
        return [
          g.subject_label ||
            w("同一端口有多个对端", "Multiple peers on one port"),
          w(
            "比较该端口的规划接线，保留正确的一条。",
            "Compare the planned peers and keep the intended connection.",
          ),
        ];
      case "NAMING_INFERENCE_CONFIRMATION_REQUIRED":
        return [
          w("设备名称中的位置规律", "Location inferred from device names"),
          w(
            "机柜与 U 位来自命名规律推断。查看同组示例并批量确认，无需逐台填写；明确来源字段不受影响。",
            "Review examples and confirm a naming convention for the cohort. No per-device re-entry; explicit source fields remain unchanged.",
          ),
        ];
      case "MODEL_REVISION_REQUIRED":
        return [
          g.subject_label || w("型号配置待关联", "Model configuration needed"),
          w(
            "来源型号已保留。选择或发布可复用的型号配置，再对同组设备统一应用。",
            "Source models are retained. Choose or publish a reusable configuration and apply it to compatible devices together.",
          ),
        ];
      case "EXPECTED_MODEL_TEMPLATE_REQUIRED":
        return [
          g.subject_label || w("组件模板待建立", "Component template needed"),
          w(
            "通过型号模板生成预期组件，不将物料清单逐条当作实际硬件入库。",
            "Use a model template for expected components; BOM rows are not observed hardware.",
          ),
        ];
      case "CONNECTION_ENDPOINTS_REQUIRED": {
        const fields: Record<string, string> = {
          endpoint_a_device: w("A 端设备", "A-side device"),
          endpoint_a_port: w("A 端端口", "A-side port"),
          endpoint_b_device: w("Z 端设备", "Z-side device"),
          endpoint_b_port: w("Z 端端口", "Z-side port"),
        };
        const missing = (g.subject_label ?? "")
          .split(",")
          .map((field) => fields[field])
          .filter(Boolean)
          .join(w("、", ", "));
        return [
          missing
            ? w(`缺少${missing}`, `Missing ${missing}`)
            : w("设备与端口信息待核对", "Device and port details need review"),
          w(
            "已识别的一端及原表证据已保留。核对缺失字段后补齐。",
            "The identified endpoint and original evidence are available. Review and fill the missing fields.",
          ),
        ];
      }
      case "SOURCE_ENDPOINT_IDENTITY_CONFLICT":
        return [
          w("设备标识指向不同对象", "Conflicting device identifiers"),
          w(
            "对照原表的设备名、资产编号或序列号，确认正确的端点对象。",
            "Compare the source device name, asset number, or serial number to select the endpoint.",
          ),
        ];
      case "SOURCE_CONNECTION_CABLE_CONFLICT":
      case "SOURCE_CONNECTION_SAME_ENDPOINT": {
        const sameEndpoint = g.issue_type === "SOURCE_CONNECTION_SAME_ENDPOINT";
        return [
          sameEndpoint
            ? w("两端指向同一个端口", "Both ends name the same port")
            : w(
                "同一端接的线缆信息不一致",
                "Cable details conflict for the same connection",
              ),
          sameEndpoint
            ? w(
                "查看端接原文，确认并更正对应端口。",
                "Check the original row and correct the endpoint.",
              )
            : w(
                "对照各条来源，确认要采用的线缆记录。",
                "Compare the sources and select the cable record to use.",
              ),
        ];
      }
      case "PLACEMENT_IDENTITIES_REQUIRED":
        return [
          w("设备与机柜关联", "Device and rack associations"),
          w(
            "先关联设备与机柜；型号几何在有匹配配置时复用。",
            "Establish devices, racks and model geometry before placement.",
          ),
        ];
      case "CONNECTION_ENDPOINT_AMBIGUOUS":
        return [
          w("端点身份有冲突", "Conflicting endpoint identities"),
          w(
            "同名端点对应多个对象，或两端指向同一个端口。查看来源并修正冲突对象。",
            "An endpoint matches multiple objects, or both ends refer to the same port. Inspect evidence and resolve the conflicting identity.",
          ),
        ];
      case "IDENTITY_REVIEW_REQUIRED":
        return [
          w("选择对应的工程对象", "Choose the matching object"),
          w(
            "系统发现多个身份候选。对照设备名称、型号和来源，选择实际对应的对象。",
            "Multiple identities match. Compare name, model and evidence to choose the intended object.",
          ),
        ];
      case "ASSET_FIELDS_REQUIRED":
        return [
          w("缺少设备名称或类型", "Missing device name or category"),
          w(
            "只补充来源中未能确定的名称或设备类型。",
            "Supply only the name or category that could not be determined from the source.",
          ),
        ];
      case "unmapped_fields":
        return [
          w("部分字段含义未确定", "Some fields need interpretation"),
          w(
            "检查来源样例；仅在识别含义错误时调整对应区域的映射。",
            "Inspect source examples. Adjust region mappings only where interpretation is incorrect.",
          ),
        ];
      case "source_review":
        return [
          w("来源解释有歧义", "Ambiguous source interpretation"),
          w(
            "查看原文和具体提示，修正有歧义的字段。其余已识别内容保留。",
            "Inspect the source and specific warning, and correct the ambiguous field. Other extracted information is retained.",
          ),
        ];
      default:
        return [
          w("需要工程判断", "Engineering decision needed"),
          w(
            "打开样例查看具体规则、原始值和可选处理方式。",
            "Inspect a sample for the specific rule, original value and available choices.",
          ),
        ];
    }
  };
  const issueReason = !skillIssues.length
    ? w("部分原文仍待映射", "Some source regions need mapping")
    : skillIssues.some((issue) => issue.code === "AI_CONTEXT_LIMIT")
      ? w(
          "部分资料超出模型上下文限制，已识别信息保留。",
          "Some sources exceeded the model context limit. Extracted data is retained.",
        )
      : skillIssues.some((issue) => issue.code === "AI_PROVIDER_BUSY")
        ? w(
            "模型服务繁忙，部分识别未完成，已识别信息保留。",
            "The model service was busy. Completed results are retained.",
          )
        : budgetFailure
          ? w(
              "模型调用受限，部分识别未完成，已识别信息保留。",
              "Model call limits interrupted recognition. Completed results are retained.",
            )
          : w(
              "部分资料或角色分析未完成，已识别信息保留。",
              "Some sources or role analysis remain unfinished. Completed results are retained.",
            );
  return (
    <div className="space-y-5">
      <section
        aria-label={w("工程成果", "Engineering results")}
        className="rounded-xl border bg-card px-5 py-4"
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-2.5">
            <Sparkles className="size-4 text-primary" />
            <h3 className="text-sm font-semibold">
              {showRackScale
                ? w("NVL72 识别成果", "NVL72 recognition results")
                : w("本批资料识别成果", "Results from this import")}
            </h3>
            {!showRackScale && !!job.equipment_profiles?.length && (
              <span className="text-xs uppercase text-muted-foreground">
                {w("识别参考", "Recognition reference")} ·{" "}
                {job.equipment_profiles.join(" / ")}
              </span>
            )}
          </div>
          <Button variant="ghost" size="sm" onClick={() => inspect()}>
            {w("浏览工程数据", "Browse engineering data")}
            <ArrowRight className="size-3.5" />
          </Button>
        </div>
        {showRackScale && (
          <div className="mt-3 rounded-lg bg-muted/40 px-4 py-3">
            <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
              <div className="flex items-baseline gap-2">
                <strong className="text-2xl font-semibold tabular-nums">
                  {summary ? count(rackSystemCount) : "—"}
                </strong>
                <span className="text-sm font-medium">
                  {w("已识别整柜", "Identified rack systems")}
                </span>
              </div>
              {(selectedRackPlatforms.length > 0 || rackCounts.size === 1) && (
                <span className="text-xs text-muted-foreground">
                  {sourceMatchesSelection ||
                  selectedRackPlatforms.length === 0 ? (
                    [...rackCounts.keys()][0]
                  ) : (
                    <>
                      {w("所选参考方案", "Selected reference")} ·{" "}
                      {selectedRackPlatforms
                        .map((profile) => `${profile.toUpperCase()} NVL72`)
                        .join(" / ")}
                    </>
                  )}
                </span>
              )}
            </div>
            {rackMatches.length > 0 ? (
              <>
                {(rackCounts.size > 1 ||
                  (selectedRackPlatforms.length > 0 &&
                    !sourceMatchesSelection)) && (
                  <p className="mt-1 text-xs text-muted-foreground">
                    {[...rackCounts]
                      .map(([label, count]) =>
                        w(
                          `${count} 柜 · ${label}`,
                          `${count} racks · ${label}`,
                        ),
                      )
                      .join(" / ")}
                  </p>
                )}
                <dl className="mt-3 grid grid-cols-2 gap-3 border-t pt-3 sm:grid-cols-4">
                  {rackMembers.map(([key, label]) => {
                    const total = rackMatches.reduce(
                      (sum, rack) => sum + (rack[key] ?? 0),
                      0,
                    );
                    return (
                      <div key={key}>
                        <dt className="text-xs text-muted-foreground">
                          {label}
                        </dt>
                        <dd className="mt-0.5 text-base font-semibold tabular-nums">
                          {count(total)}
                        </dd>
                      </div>
                    );
                  })}
                </dl>
              </>
            ) : (
              summary &&
              rackSystemCount === 0 && (
                <p className="mt-1 text-xs text-muted-foreground">
                  {w(
                    "本批资料暂无可确认的整柜结构。",
                    "No rack-scale structure has been established from these sources.",
                  )}
                </p>
              )
            )}
          </div>
        )}
        {showRackScale && standaloneDevices.length > 0 && (
          <section className="mt-4 px-1">
            <h4 className="text-sm font-medium">
              {w("整柜外设备", "Standalone equipment")}
            </h4>
            <dl className="mt-2 grid grid-cols-2 gap-3 sm:grid-cols-4 xl:grid-cols-5">
              {standaloneDevices.map(([key, label]) => (
                <div key={key} className="flex flex-col">
                  <dt className="order-2 mt-1 text-sm text-muted-foreground">
                    {label}
                  </dt>
                  <dd className="text-xl font-semibold tabular-nums">
                    {count(deviceGroups[key].count)}
                  </dd>
                </div>
              ))}
            </dl>
          </section>
        )}
        {classes && (
          <div className="mt-4 grid gap-1 border-t pt-3 md:grid-cols-3">
            {engineeringGroups.map(([key, zh, en]) => {
              const totals = classes[key];
              if (!totals?.count) return null;
              const metrics = [
                [totals.devices, w("项设备", "devices")],
                [totals.connections, w("条端接", "connections")],
                [totals.placements, w("项落位", "placements")],
                [
                  totals.port_plans,
                  w("条端口／接口记录", "port & interface records"),
                ],
                [totals.materials, w("条物料记录", "material records")],
              ] as const;
              const breakdown = metrics
                .flatMap(([value, label]) =>
                  value ? [`${count(value)} ${label}`] : [],
                )
                .join(" · ");
              return (
                <Button
                  key={key}
                  type="button"
                  variant="ghost"
                  className="h-auto min-w-0 items-start justify-between whitespace-normal px-3 py-2.5 text-left"
                  onClick={() => inspect(undefined, `engineering:${key}`)}
                >
                  <span className="grid gap-1">
                    <span className="font-semibold">{w(zh, en)}</span>
                    <span className="text-xs font-normal text-muted-foreground">
                      {breakdown ||
                        w(
                          `${count(totals.count)} 条记录`,
                          `${count(totals.count)} records`,
                        )}
                    </span>
                  </span>
                  <ArrowRight className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />
                </Button>
              );
            })}
          </div>
        )}
        {connections && connections.candidates > 0 && (
          <div className="mt-3 space-y-2 rounded-lg bg-muted/35 px-3 py-3 sm:px-4">
            <h4 className="flex items-center gap-2 text-sm font-medium">
              <Cable className="size-4 text-muted-foreground" />
              {w("识别时的端接校验", "Connection checks at recognition")}
            </h4>
            <dl className="flex flex-wrap gap-x-6 gap-y-1 text-xs">
              {(
                [
                  [w("候选端接", "Candidates"), connections.candidates],
                  [
                    w("读出双端", "Both endpoints read"),
                    connections.source_complete,
                  ],
                  [w("通过端接校验", "Passed checks"), connections.validated],
                  [
                    w("待关联或核对", "Pending association or review"),
                    connections.needs_review,
                  ],
                  [w("冲突", "Conflicts"), connections.conflicting],
                ] as const
              ).map(([label, value]) =>
                value !== undefined ? (
                  <div key={label} className="flex items-baseline gap-1.5">
                    <dt className="text-muted-foreground">{label}</dt>
                    <dd className="font-semibold tabular-nums">
                      {count(value)}
                    </dd>
                  </div>
                ) : null,
              )}
            </dl>
            <details className="text-xs text-muted-foreground">
              <summary className="w-fit cursor-pointer rounded-sm focus-visible:outline-ring">
                {w("端口校验明细", "Port check details")}
              </summary>
              <dl className="mt-2 flex flex-wrap gap-x-5 gap-y-1">
                {(
                  [
                    [
                      w("重复来源", "Repeated source pairs"),
                      connections.repeated_source_pairs,
                    ],
                    [
                      w("两端指向同一端口", "Both ends on the same port"),
                      connections.same_source_endpoint,
                    ],
                    [
                      w("同一规划内有多个对端", "Multiple peers in one plan"),
                      connections.source_ports_with_multiple_peers_in_scope,
                    ],
                    [
                      w("跨规划范围有多个对端", "Multiple peers across plans"),
                      connections.source_ports_with_peers_across_scopes,
                    ],
                  ] as const
                ).map(([label, value]) =>
                  value !== undefined ? (
                    <div key={label} className="flex items-baseline gap-1.5">
                      <dt>{label}</dt>
                      <dd className="font-medium tabular-nums text-foreground">
                        {count(value)}
                      </dd>
                    </div>
                  ) : null,
                )}
              </dl>
            </details>
          </div>
        )}
        {workbookRecords.length > 0 && (
          <details className="group/workbook mt-3 border-t">
            <summary className="flex w-fit cursor-pointer list-none items-center gap-1.5 rounded-sm py-2.5 text-sm font-medium hover:text-primary focus-visible:outline-ring [&::-webkit-details-marker]:hidden">
              <ChevronRight className="size-4 text-muted-foreground group-open/workbook:rotate-90" />
              {w("工作簿中的规划资料", "Planning records in the workbook")}
            </summary>
            <dl className="flex flex-wrap gap-x-5 gap-y-2 pb-2 pl-5 text-xs">
              {workbookRecords.map(([key, names]) => (
                <div key={key} className="flex items-baseline gap-1.5">
                  <dt className="text-muted-foreground">{w(...names)}</dt>
                  <dd className="font-semibold tabular-nums">
                    {count(workbook![key])}
                  </dd>
                </div>
              ))}
            </dl>
          </details>
        )}
      </section>

      {incomplete && (
        <section
          className="flex flex-wrap items-start gap-3 rounded-lg border border-warning/30 bg-warning/5 p-4"
          aria-label={w("识别未完成", "Recognition incomplete")}
        >
          <CircleAlert className="mt-0.5 size-4 shrink-0 text-warning" />
          <div className="min-w-0 flex-1">
            <p className="text-sm font-medium">{issueReason}</p>
            <p className="mt-1 text-xs text-muted-foreground">
              {pending > 0 &&
                `${pending.toLocaleString()} ${w("条原文待映射", "source records need mapping")}`}
              {pending > 0 && skillIssues.length > 0 && " · "}
              {skillIssues.length > 0 &&
                `${skillIssues.length.toLocaleString()} ${w("项系统处理未完成", "unfinished processing items")}`}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={!canRecover || recovering}
              onClick={recover}
            >
              {recovering
                ? w("正在启动…", "Starting…")
                : w("重新识别本批资料", "Reprocess this import")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              aria-expanded={skillIssues.length ? issuesExpanded : undefined}
              aria-controls={skillIssues.length ? issueDetailsId : undefined}
              onClick={() =>
                skillIssues.length
                  ? setExpandedImport(
                      issuesExpanded ? undefined : job.import_id,
                    )
                  : inspect("processing")
              }
            >
              {issuesExpanded && skillIssues.length
                ? w("收起未完成内容", "Hide unfinished details")
                : w("查看未完成内容", "View unfinished details")}
            </Button>
            <Button size="sm" variant="ghost" asChild>
              <Link
                to={`/kickoff/tasks?type=recognition&import=${job.import_id}`}
              >
                {w("处理记录", "Processing history")}
              </Link>
            </Button>
          </div>
          {skillIssues.length > 0 && (
            <div
              id={issueDetailsId}
              hidden={!issuesExpanded}
              className="basis-full border-t border-warning/20 pt-3"
            >
              <ul className="divide-y divide-warning/20 text-sm">
                {[...issueGroups].map(([key, { step, code, count }]) => (
                  <li
                    key={key}
                    className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 py-2"
                  >
                    <div className="min-w-0">
                      <p className="font-medium">{stepLabels[step] ?? step}</p>
                      <p className="break-words text-xs text-muted-foreground">
                        {reasonLabels[code] ?? code}
                      </p>
                    </div>
                    <span className="text-xs tabular-nums text-muted-foreground">
                      {count.toLocaleString()}{" "}
                      {w("项", count === 1 ? "item" : "items")}
                    </span>
                  </li>
                ))}
              </ul>
              {pending > 0 && (
                <Button
                  variant="link"
                  size="sm"
                  className="px-0"
                  onClick={() => inspect("processing")}
                >
                  {w("查看待映射原文", "View unmapped source records")}
                </Button>
              )}
            </div>
          )}
        </section>
      )}

      {loading && !counts && !endpointCount ? (
        <Skeleton className="h-12" />
      ) : !counts && !endpointCount ? (
        <p className="text-sm text-muted-foreground">
          {w("暂未获取问题分类。", "Decision summary is unavailable.")}
        </p>
      ) : !decisionCount ? (
        <p className="flex items-center gap-2 px-1 text-sm text-muted-foreground">
          <Check className="size-4 text-success" />
          {w(
            "当前没有需要你判断的问题。",
            "No identified issues require your decision.",
          )}
        </p>
      ) : (
        <section
          className="space-y-3"
          aria-label={w("需要你判断", "Your decisions")}
        >
          <div className="flex flex-wrap items-center gap-2">
            <CircleAlert className="size-4 text-warning" />
            <h3 className="text-sm font-semibold">
              {w("需要你判断", "Your decisions")}
            </h3>
            <Badge variant="secondary">
              {decisionGroups !== undefined && (
                <>
                  {count(decisionGroups)} {w("组", "groups")} ·{" "}
                </>
              )}
              {count(decisionCount)} {w("条相关记录", "affected records")}
            </Badge>
            <div className="relative w-full sm:ml-auto sm:w-auto">
              <Search className="pointer-events-none absolute left-2.5 top-2.5 size-4 text-muted-foreground" />
              <Input
                className="h-9 pl-8"
                aria-label={w("搜索待判断事项", "Search decisions")}
                placeholder={w("设备、端口或来源", "Device, port or source")}
                value={search}
                onChange={(event) => onSearchChange(event.target.value)}
              />
            </div>
          </div>
          <div className="divide-y overflow-hidden rounded-xl border bg-card">
            {endpointCount > 0 && !hasEndpointGroups && !search.trim() && (
              <div className="flex flex-wrap items-center gap-4 px-4 py-3">
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium">
                    {w("端点设备待确认", "Endpoint devices need confirmation")}
                    <span className="ml-2 font-normal text-muted-foreground">
                      {count(endpointCount)} {w("条端接", "connections")}
                    </span>
                  </p>
                  <p className="mt-1 break-words text-xs leading-5 text-muted-foreground">
                    {sourceEndpointReview?.names.length
                      ? `${sourceEndpointReview.names.join(" · ")} · `
                      : ""}
                    {w(
                      "按设备核对影响的端接。",
                      "Review affected connections by device.",
                    )}
                  </p>
                </div>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => inspect("attention", sourceEndpointGroup)}
                >
                  {w("查看待确认端接", "Review affected connections")}
                  <ArrowRight className="size-3.5" />
                </Button>
              </div>
            )}
            {attention.map((g) => {
              const [title, detail] = explain(g);
              return (
                <div
                  key={g.group_id}
                  className="flex flex-wrap items-center gap-4 px-4 py-3"
                >
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-medium">
                      {title}
                      <span className="ml-2 font-normal text-muted-foreground">
                        {g.count.toLocaleString()} {w("条", "records")}
                      </span>
                    </p>
                    <p className="mt-1 text-xs leading-5 text-muted-foreground">
                      {[g.source_context, detail].filter(Boolean).join(" · ")}
                    </p>
                  </div>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => inspect("attention", g.group_id)}
                  >
                    {w("查看并判断", "Review and decide")}
                    <ArrowRight className="size-3.5" />
                  </Button>
                </div>
              );
            })}
            {!attention.length && search.trim() && (
              <p className="p-4 text-sm text-muted-foreground">
                {loading
                  ? w("正在查找…", "Searching…")
                  : w("没有匹配的待判断事项。", "No matching decisions.")}
              </p>
            )}
            {!attention.length &&
              !search.trim() &&
              (counts?.attention ?? 0) > 0 && (
                <Button
                  variant="ghost"
                  className="m-2"
                  onClick={() => inspect("attention")}
                >
                  {w("查看需要判断的信息", "View decisions")}
                </Button>
              )}
            {more && (
              <Button
                variant="ghost"
                className="m-2"
                disabled={loadingMore}
                onClick={loadMore}
              >
                {loadingMore
                  ? w("正在加载…", "Loading…")
                  : w("更多待判断事项", "More decisions")}
              </Button>
            )}
          </div>
        </section>
      )}

      <section className="rounded-xl border bg-card p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <h3 className="flex items-center gap-2 text-sm font-semibold">
              <Layers3 className="size-4 text-muted-foreground" />
              {w("型号配置", "Model configurations")}
            </h3>
            <p className="mt-1 text-xs text-muted-foreground">
              {w(
                "复用已发布配置，补齐预期组件、端口与几何规格。",
                "Reuse published configurations for expected components, ports and geometry.",
              )}
            </p>
          </div>
          <BulkModelMatch
            job={job}
            reprocess={canRecover ? recover : undefined}
            reprocessing={recovering}
          />
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-x-6 gap-y-2 border-t pt-3 text-sm">
          <span className="text-muted-foreground">
            {w("已关联配置", "Configuration linked")}{" "}
            <strong className="ml-1 font-semibold tabular-nums text-foreground">
              {matched?.toLocaleString() ?? "—"}
            </strong>
          </span>
          <span className="text-muted-foreground">
            {w("未关联配置", "Not yet linked")}{" "}
            <strong className="ml-1 font-semibold tabular-nums text-foreground">
              {unmatched?.toLocaleString() ?? "—"}
            </strong>
          </span>
        </div>
        {pendingServerConfiguration > 0 && (
          <p className="mt-3 flex items-center gap-2 text-sm">
            <CircleAlert
              aria-hidden="true"
              className="size-4 shrink-0 text-warning"
            />
            {w(
              `${count(pendingServerConfiguration)} 台 H3C 服务器需录入实际配置，型号配置中可查看对应设备组。`,
              `Enter actual configurations for ${count(pendingServerConfiguration)} H3C servers. Affected groups are listed in Model configurations.`,
            )}
          </p>
        )}
        {modelGroups.hasNextPage && (
          <p className="mt-2 text-xs text-muted-foreground">
            {w(
              `以上为已加载 ${modelRows.length} 个型号组的统计，其余在型号窗口查看。`,
              `Counts cover ${modelRows.length} loaded model groups; browse remaining groups in the model window.`,
            )}
          </p>
        )}
        <ErrorNotice
          error={modelGroups.error}
          retry={() => void modelGroups.refetch()}
        />
      </section>
      <RecognitionKnowledge job={job} w={w} />
    </div>
  );
}
