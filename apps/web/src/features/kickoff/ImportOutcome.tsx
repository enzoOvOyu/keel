import { useId, useState } from "react";
import { Link } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { BulkModelMatch, useModelGroups } from "./BulkModelMatch";
import {
  ArrowRight,
  Check,
  CircleAlert,
  Layers3,
  Network,
  Server,
  MapPin,
  Cable,
  Zap,
  Sparkles,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";

type S = components["schemas"];
export type ReviewLane = S["KickoffReviewLane"];
export const sourceEndpointGroup = "source_endpoint_review";
export function ImportOutcome({
  job,
  groups,
  loading,
  more,
  inspect,
  recover,
  recovering,
  canRecover,
}: {
  job: S["KickoffImport"];
  groups: S["KickoffReviewGroup"][];
  loading: boolean;
  more: boolean;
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
  const recognized = (job.engineering_summary?.recognized_by_type ||
    {}) as Record<string, number>;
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
  const deviceGroups = (summary?.device_groups ?? {}) as Record<
    string,
    { count: number; matched: number }
  >;
  const workbook = (summary?.workbook_engineering_results ?? {}) as Record<
    string,
    number
  >;
  const connections = summary?.connection_results as
    { complete: number; lengths: number; cable_models: number } | undefined;
  const sourceEndpointReview = summary?.source_endpoint_review as
    { count: number; names: string[] } | undefined;
  const endpointCount = sourceEndpointReview?.count ?? 0;
  const decisionCount = (counts?.attention ?? 0) + endpointCount;
  const linkGroups = (summary?.source_connection_groups ?? []) as {
    name: string;
    count: number;
    speed?: string;
  }[];
  const connectionGroupCount = new Set(linkGroups.map(({ name }) => name)).size;
  const count = (n: number) => n.toLocaleString(i18n.language);
  const deviceLine = [
    ["network_equipment", w("独立网络设备", "Standalone network devices")],
    ["server", w("计算服务器", "Compute servers")],
    ["management", w("管理与控制服务器", "Management and control servers")],
    ["storage", w("存储服务器", "Storage servers")],
    ["other", w("其他设备", "Other devices")],
  ] as const;
  const rackMembers = [
    ["compute_trays", w("计算托盘", "Compute trays")],
    ["switch_trays", w("NVLink 交换托盘", "NVLink switch trays")],
    ["power_shelves", w("电源架", "Power shelves")],
    ["oob_devices", w("柜内管理设备", "In-rack management devices")],
  ] as const;
  const metric = (n: number | undefined, zh: string, en: string) =>
    n ? `${count(n)} ${w(zh, en)}` : "";
  const outcomes = [
    {
      label: w("组网与端接", "Network and connectivity"),
      icon: Network,
      facts: [
        metric(connectionGroupCount, "个来源分组", "source groups"),
        metric(
          connections?.complete ?? recognized.physical_connection,
          "条双端记录",
          "two-ended records",
        ),
        metric(
          connections?.lengths,
          "条已确认长度单位",
          "with normalized length",
        ),
      ],
    },
    {
      label: w("空间与落位", "Space and placement"),
      icon: MapPin,
      facts: [
        metric(workbook.rack_grid, "个机柜网格位置", "rack grid locations"),
        metric(
          workbook.rack_elevation,
          "条来源立面标记",
          "source elevation annotations",
        ),
        metric(workbook.route_estimate, "条路径估算", "route estimates"),
      ],
    },
    {
      label: w("线缆与物料", "Cabling and materials"),
      icon: Cable,
      facts: [
        metric(
          connections?.cable_models,
          "条已匹配精确线缆规格",
          "exact cable specifications matched",
        ),
        metric(workbook.material_bill, "行物料清单", "bill of materials rows"),
      ],
    },
    {
      label: w("电力与容量", "Power and capacity"),
      icon: Zap,
      facts: [
        metric(
          workbook.rack_power,
          "份机柜负载与容量记录",
          "rack load and capacity records",
        ),
        metric(
          workbook.equipment_power,
          "组设备规划功率",
          "equipment power groups",
        ),
      ],
    },
  ];
  const pending = counts?.processing ?? 0;
  const skillIssues = (job.engineering_summary?.skill_issues || []) as {
    step: string;
    code: string;
  }[];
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
  const explain = (g: S["KickoffReviewGroup"]) => {
    switch (g.issue_type) {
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
      case "CONNECTION_ENDPOINTS_REQUIRED":
        return [
          w("设备与端口信息待核对", "Device and port details need review"),
          w(
            "查看来源，补齐实际缺失的端点信息或解决歧义。",
            "Inspect the source to complete missing endpoint information or resolve ambiguity.",
          ),
        ];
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
  const issueReason = skillIssues.some(
    (issue) => issue.code === "AI_CONTEXT_LIMIT",
  )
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
        className="overflow-hidden rounded-xl border bg-card"
        aria-label={w("工程成果", "Engineering results")}
      >
        <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
          <h3 className="flex items-center gap-2.5 text-sm font-semibold">
            <Sparkles className="size-4 text-primary" />
            {w("工程成果", "Engineering results")}
          </h3>
          <Button variant="ghost" size="sm" onClick={() => inspect()}>
            {w("浏览工程数据", "Browse engineering data")}
            <ArrowRight className="size-3.5" />
          </Button>
        </div>
        <div className="divide-y border-t">
          <div className="flex items-start gap-3 px-5 py-3.5">
            <Server className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
            <div className="min-w-0 flex-1">
              <h4 className="text-sm font-medium">
                {w("设备与整柜", "Devices and rack systems")}
              </h4>
              {(rackMatches.length > 0 ||
                deviceGroups.rack_scale_system?.count > 0) && (
                <div className="mt-2 rounded-lg bg-muted/40 px-3 py-2.5">
                  <p className="text-sm font-medium tabular-nums">
                    {deviceGroups.rack_scale_system?.count
                      ? w(
                          `${count(deviceGroups.rack_scale_system.count)} 个整柜系统`,
                          `${count(deviceGroups.rack_scale_system.count)} rack systems`,
                        )
                      : w(
                          `${count(rackMatches.length)} 个柜位识别到整柜结构`,
                          `Rack-scale structure at ${count(rackMatches.length)} locations`,
                        )}
                    {rackMatches.length > 0 && (
                      <span className="ml-2 text-xs font-normal text-muted-foreground">
                        NVL72
                      </span>
                    )}
                  </p>
                  {rackMatches.length > 0 && (
                    <p className="mt-1 text-xs leading-5 text-muted-foreground">
                      {rackMembers
                        .map(([key, label]) => {
                          const n = rackMatches.reduce(
                            (total, rack) => total + (rack[key] ?? 0),
                            0,
                          );
                          return n ? `${count(n)} ${label}` : "";
                        })
                        .filter(Boolean)
                        .join(" · ")}
                    </p>
                  )}
                  {(rackMatches.some((rack) => rack.conflict) ||
                    rackMatches.some((rack) => !rack.platform)) && (
                    <p className="mt-1 text-xs text-warning">
                      {w(
                        "部分整柜代际需要核对",
                        "Confirm the platform generation for some racks",
                      )}
                    </p>
                  )}
                </div>
              )}
              <dl className="mt-2 flex flex-wrap gap-x-5 gap-y-1 text-xs leading-5">
                {deviceLine.map(([key, label]) => {
                  const item = deviceGroups[key];
                  return item?.count ? (
                    <div key={key} className="flex gap-1.5">
                      <dt className="text-muted-foreground">{label}</dt>
                      <dd className="font-medium tabular-nums">
                        {count(item.count)}
                      </dd>
                    </div>
                  ) : null;
                })}
              </dl>
              {!Object.keys(deviceGroups).length && recognized.device > 0 && (
                <p className="mt-1 text-xs text-muted-foreground">
                  {count(recognized.device)} {w("条设备记录", "device records")}
                </p>
              )}
            </div>
          </div>
          {outcomes.map(({ label, icon: Icon, facts }) => {
            const details = facts.filter(Boolean).join(" · ");
            return details ? (
              <div
                key={label}
                className="flex flex-wrap items-baseline gap-x-4 gap-y-1 px-5 py-3"
              >
                <h4 className="flex w-32 shrink-0 items-center gap-3 text-sm font-medium">
                  <Icon className="size-4 shrink-0 text-muted-foreground" />
                  {label}
                </h4>
                <p className="min-w-0 text-xs leading-5 text-muted-foreground">
                  {details}
                </p>
              </div>
            ) : null;
          })}
        </div>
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
                `${pending.toLocaleString()} ${w("条原文待识别", "source records pending")}`}
              {pending > 0 && skillIssues.length > 0 && " · "}
              {skillIssues.length > 0 &&
                `${skillIssues.length.toLocaleString()} ${w("项系统处理未完成", "unfinished processing items")}`}
            </p>
          </div>
          <div className="flex items-center gap-2">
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
                  {w("查看待识别原文", "View pending source records")}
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
          <div className="flex items-center gap-2">
            <CircleAlert className="size-4 text-warning" />
            <h3 className="text-sm font-semibold">
              {w("需要你判断", "Your decisions")}
            </h3>
            <Badge variant="secondary">
              {count(decisionCount)} {w("条相关记录", "affected records")}
            </Badge>
          </div>
          <div className="divide-y overflow-hidden rounded-xl border bg-card">
            {endpointCount > 0 && (
              <div className="flex flex-wrap items-center gap-4 px-4 py-3">
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium">
                    {w("外联对端身份待确认", "Confirm external endpoints")}
                    <span className="ml-2 font-normal text-muted-foreground">
                      {count(endpointCount)} {w("条端接", "connections")}
                    </span>
                  </p>
                  <p className="mt-1 break-words text-xs leading-5 text-muted-foreground">
                    {sourceEndpointReview?.names.length
                      ? `${sourceEndpointReview.names.join(" · ")} · `
                      : ""}
                    {w(
                      "对端未出现在本批设备清单，现有关系也未能解析。请核对并关联设备与端口。",
                      "These endpoints are absent from this import’s inventory and could not be resolved. Review the device and port associations.",
                    )}
                  </p>
                </div>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => inspect(undefined, sourceEndpointGroup)}
                >
                  {w("查看待确认外联", "Review external connections")}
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
                      {detail}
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
            {!attention.length && (counts?.attention ?? 0) > 0 && (
              <Button
                variant="ghost"
                className="m-2"
                onClick={() => inspect("attention")}
              >
                {w("查看需要判断的信息", "View decisions")}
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
                "补充组件、端口和几何规格；不覆盖来源信息，不阻止已知信息入库。",
                "Enrich expected components, ports and geometry without overwriting source fields or blocking known data.",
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
          <span className="text-xs text-muted-foreground">
            {w(
              "按未忽略的设备候选统计；多种配置在型号窗口选择。",
              "Counts include device candidates not ignored; choose between multiple configurations in the model window.",
            )}
          </span>
        </div>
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

      {more && (
        <p className="text-xs text-muted-foreground">
          {w(
            "部分问题组未展开，可进入工程数据查看完整分类。",
            "More groups are available in engineering data.",
          )}
        </p>
      )}
    </div>
  );
}
