import { BulkModelMatch } from "./BulkModelMatch";
import { ReferenceCleanup } from "./ReferenceCleanup";
import {
  ArrowRight,
  Check,
  CircleAlert,
  Layers3,
  MapPin,
  Network,
  Server,
  Sparkles,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";

type S = components["schemas"];
export type ReviewLane = S["KickoffReviewLane"];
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
  const counts = job.review_summary;
  const recognized = (job.engineering_summary?.recognized_by_type ||
    {}) as Record<string, number>;
  const pending = counts?.processing ?? 0;
  const skillIssues = (job.engineering_summary?.skill_issues || []) as {
    step: string;
    code: string;
  }[];
  const incomplete = pending > 0 || skillIssues.length > 0;
  const failedRegions = skillIssues.filter(
    (issue) => issue.step === "understand",
  ).length;
  const budgetFailure = skillIssues.some(
    (issue) => issue.code === "AI_BUDGET_EXCEEDED",
  );
  const attention = groups.filter((g) => g.review_lane === "attention");
  const dependencies = groups.filter((g) => g.review_lane === "dependency");
  const connectionDependencyCount = dependencies
    .filter((g) => g.issue_type === "CONNECTION_ENDPOINTS_REQUIRED")
    .reduce((total, g) => total + g.count, 0);
  const onlyConnectionDependencies =
    !more &&
    connectionDependencyCount > 0 &&
    connectionDependencyCount === counts?.dependency;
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
        return g.review_lane === "dependency"
          ? [
              w(
                "端接已识别 · 待入库建立关联",
                "Connections recognized · association at commit",
              ),
              w(
                "两端设备名与端口已识别。确认候选 → 采用 → 入库后自动建立正式关联；只有真实缺失或歧义需要处理。",
                "Device names and ports at both ends are recognized. Confirm candidates → adopt → commit to establish canonical associations automatically. Only actual missing information or ambiguity needs attention.",
              ),
            ]
          : [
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
  return (
    <div className="space-y-6">
      <div className="rounded-xl border bg-card p-5 sm:p-6">
        <div className="flex items-start gap-3">
          <div className="rounded-lg bg-primary/10 p-2.5 text-primary">
            <Sparkles className="size-5" />
          </div>
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="font-semibold">
                {incomplete || ["failed", "cancelled"].includes(job.state)
                  ? w(
                      "部分资料尚未完成识别",
                      "Some source information is not yet interpreted.",
                    )
                  : w(
                      "实施对象与关系已整理",
                      "Implementation objects and relationships organized",
                    )}
              </h3>
              <Badge variant="outline">
                {w("候选结果", "Candidate results")}
              </Badge>
            </div>
            <p className="mt-2 text-sm leading-6 text-muted-foreground">
              {w(
                "来源明确的信息自动整理；型号规格用于补齐预期结构，冲突与推断按组确认。",
                "Explicit source information is organized automatically; model specifications enrich expected structures. Review conflicts and inferences by group.",
              )}
            </p>
            {!!job.equipment_profiles?.length && (
              <p className="mt-2 text-xs text-muted-foreground">
                {w("本批识别参考", "Recognition context")}:{" "}
                {job.equipment_profiles.map((p) => p.toUpperCase()).join(" · ")}
              </p>
            )}
          </div>
        </div>
        <div className="mt-6 grid gap-4 border-t pt-5 sm:grid-cols-3">
          {(
            [
              ["device", Server, w("设备候选", "Device candidates")],
              ["physical_connection", Network, w("端接关系", "Connections")],
              ["rack_placement", MapPin, w("位置与落位", "Placements")],
            ] as const
          ).map(([key, Icon, label]) => (
            <div key={key} className="flex items-center gap-3">
              <Icon className="size-4 text-muted-foreground" />
              <div>
                <p className="text-2xl font-semibold tabular-nums">
                  {recognized[key] == null
                    ? "—"
                    : recognized[key].toLocaleString()}
                </p>
                <p className="text-xs text-muted-foreground">{label}</p>
              </div>
            </div>
          ))}
        </div>
      </div>
      <div className="grid grid-cols-2 divide-x divide-y overflow-hidden rounded-xl border bg-card sm:grid-cols-4 sm:divide-y-0">
        {(
          [
            [
              "processing",
              w("系统待识别", "Awaiting recognition"),
              counts ? (counts.processing ?? 0) : undefined,
            ],
            [
              "attention",
              w("人工确认", "Human decisions"),
              counts ? (counts.attention ?? 0) : undefined,
            ],
            [
              "dependency",
              onlyConnectionDependencies
                ? w(
                    "端接已识别 · 待入库建立关联",
                    "Connections recognized · association at commit",
                  )
                : w("待入库或补齐", "Pending commit or enrichment"),
              counts ? (counts.dependency ?? 0) : undefined,
            ],
            [
              "ready",
              w("可采用", "Ready to adopt"),
              counts ? (counts.ready ?? 0) : undefined,
            ],
          ] as const
        ).map(([lane, label, count]) => (
          <button
            key={lane}
            onClick={() => inspect(lane)}
            className="p-4 text-left transition-colors hover:bg-muted/30 focus-visible:outline-2 focus-visible:outline-ring"
          >
            <span className="block text-xs text-muted-foreground">{label}</span>
            <span className="mt-1 block text-xl font-semibold tabular-nums">
              {count?.toLocaleString() ?? "—"}
            </span>
          </button>
        ))}
      </div>
      {incomplete && (
        <section
          className="space-y-3 rounded-xl border bg-card p-5"
          aria-label={w("识别未完成", "Recognition incomplete")}
        >
          <div className="flex items-start gap-3">
            <CircleAlert className="mt-0.5 size-4 shrink-0 text-warning" />
            <div className="min-w-0 flex-1 space-y-2">
              <h3 className="text-sm font-semibold">
                {w("系统识别尚未完成", "Recognition is incomplete")}
              </h3>
              <p className="text-sm text-muted-foreground">
                {pending.toLocaleString()}{" "}
                {w("条原文记录待识别", "source records await interpretation")}
                {failedRegions > 0 &&
                  ` · ${failedRegions} ${w("个资料区域未完成", "source regions unfinished")}`}
              </p>
              <p className="text-xs leading-5 text-muted-foreground">
                {skillIssues.some((issue) => issue.code === "AI_CONTEXT_LIMIT")
                  ? w(
                      "单次模型上下文超出配置窗口，部分识别尚未完成；已提取内容和证据均保留。",
                      "A model request exceeded the configured context window. Extracted content and evidence are retained.",
                    )
                  : skillIssues.some(
                        (issue) => issue.code === "AI_PROVIDER_BUSY",
                      )
                    ? w(
                        "模型服务并发已满，部分识别尚未完成；这不是额度或资料错误。",
                        "Provider concurrency was occupied; recognition is unfinished. This is not a budget or source-data error.",
                      )
                    : budgetFailure
                      ? w(
                          "模型调用受限，部分识别被中断。此历史错误可能涉及上下文或调用预算，不代表 Provider 余额不足，也不代表资料有误。",
                          "Model call limits interrupted recognition. This is a processing issue, not evidence of incorrect source data.",
                        )
                      : w(
                          "部分识别或工程角色分析尚未完成，已提取内容和来源证据均保留。",
                          "Some recognition or engineering-role analysis is unfinished. Extracted content and source evidence are retained.",
                        )}
              </p>
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            <Button
              size="sm"
              disabled={!canRecover || recovering}
              onClick={recover}
            >
              {recovering
                ? w("正在启动识别…", "Starting recognition…")
                : w("重新识别资料", "Rerun recognition")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => inspect("processing")}
            >
              {w("查看保留的原文记录", "View retained source records")}
            </Button>
          </div>
        </section>
      )}
      <section
        className="space-y-3"
        aria-label={w("需要你确认", "Your decisions")}
      >
        <div className="flex items-center gap-2">
          <CircleAlert className="size-4 text-muted-foreground" />
          <h3 className="text-sm font-semibold">
            {w("需要你确认", "Your decisions")}
          </h3>
          <Badge variant="secondary">
            {counts
              ? `${counts.attention ?? 0} ${w("条受影响记录", "affected records")}`
              : "—"}
          </Badge>
        </div>
        {loading ? (
          <Skeleton className="h-20" />
        ) : !counts ? (
          <p className="text-sm text-muted-foreground">
            {w(
              "正在获取问题分类，请刷新任务。",
              "Review classification is unavailable. Refresh the task.",
            )}
          </p>
        ) : !counts.attention ? (
          <div className="flex items-start gap-3 rounded-lg border px-4 py-4">
            <Check className="mt-0.5 size-4 text-success" />
            <div>
              <p className="text-sm font-medium">
                {w(
                  "当前没有待确认的工程例外",
                  "No identified ambiguities require your decision",
                )}
              </p>
              <p className="mt-1 text-xs text-muted-foreground">
                {w(
                  "可采用数据可整组处理；关联依赖与系统未识别资料分别保留。",
                  "Ready records can be adopted as a group. Association dependencies and unfinished recognition remain separate.",
                )}
              </p>
            </div>
          </div>
        ) : attention.length ? (
          attention.map((g) => {
            const [title, detail] = explain(g);
            return (
              <div
                key={g.group_id}
                className="flex flex-wrap items-center gap-4 rounded-lg border bg-card p-4"
              >
                <div className="min-w-0 flex-1">
                  <p className="text-sm font-medium">
                    {title}{" "}
                    <span className="ml-2 text-muted-foreground">
                      {g.count.toLocaleString()} {w("条", "records")}
                    </span>
                  </p>
                  <p className="mt-1 text-xs leading-5 text-muted-foreground">
                    {detail}
                  </p>
                </div>
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => inspect("attention", g.group_id)}
                >
                  {w("查看依据并确认", "Review evidence and decide")}
                  <ArrowRight />
                </Button>
              </div>
            );
          })
        ) : (
          <Button variant="outline" onClick={() => inspect("attention")}>
            {w("查看待确认的工程例外", "View engineering exceptions")}
          </Button>
        )}
      </section>
      <section className="space-y-3">
        <div className="flex items-center gap-2">
          <Layers3 className="size-4 text-muted-foreground" />
          <h3 className="text-sm font-semibold">
            {w("工程关联与型号补齐", "Associations and model enrichment")}
          </h3>
          <span className="text-xs text-muted-foreground">
            {w(
              "当前入库 · 后续场景配置",
              "Commit requirements · Scenario setup",
            )}
          </span>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4">
          <div className="min-w-0 flex-1">
            <p className="text-sm font-medium">
              {w(
                "按型号复用规格与预期结构",
                "Reuse model specifications and expected structures",
              )}
            </p>
            <p className="mt-1 text-xs leading-5 text-muted-foreground">
              {w(
                "来源字段优先；型号提供组件、端口、几何等补齐依据。未知型号可后续完善，已知设备与连接继续入库。",
                "Source fields take precedence. Models provide component, port and geometry specifications. Complete unknown models later while retaining known devices and connections.",
              )}
            </p>
          </div>
          <BulkModelMatch job={job} />
        </div>
        {!!dependencies.filter((g) => !g.issue_type.includes("MODEL"))
          .length && (
          <div className="divide-y rounded-xl border bg-card">
            {dependencies
              .filter((g) => !g.issue_type.includes("MODEL"))
              .map((g) => {
                const [title, detail] = explain(g);
                return (
                  <div
                    key={g.group_id}
                    className="flex flex-wrap items-start gap-4 p-4"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="break-words text-sm font-medium">{title}</p>
                      <p className="mt-1 max-w-3xl text-xs leading-5 text-muted-foreground">
                        {detail}
                      </p>
                      <p className="mt-2 text-xs text-muted-foreground">
                        {w("影响", "Affects")} {g.count.toLocaleString()}{" "}
                        {w("条记录", "records")}
                      </p>
                    </div>
                    <div className="flex gap-1">
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => inspect("dependency", g.group_id)}
                      >
                        {w("查看关联依据", "Inspect evidence")}
                        <ArrowRight />
                      </Button>
                    </div>
                  </div>
                );
              })}
          </div>
        )}
      </section>
      {!!counts?.reference && (
        <section className="flex flex-wrap items-center gap-3 rounded-xl border bg-muted/10 p-4">
          <div className="min-w-0 flex-1">
            <h3 className="text-sm font-medium">
              {w("辅助与参考资料", "Supporting and reference material")} ·{" "}
              {counts.reference.toLocaleString()}
            </h3>
            <p className="mt-1 text-xs leading-5 text-muted-foreground">
              {w(
                "保留物料汇总、说明与上下文；按需查看来源或批量忽略。",
                "Retain material summaries, notes and context; inspect evidence or ignore the group as needed.",
              )}
            </p>
          </div>
          <Button
            size="sm"
            variant="ghost"
            onClick={() => inspect("reference")}
          >
            {w("查看参考资料", "View reference material")}
          </Button>
          <ReferenceCleanup importId={job.import_id} count={counts.reference} />
        </section>
      )}
      <p className="text-xs text-muted-foreground">
        {w("本批已入库", "Committed in this batch")} ·{" "}
        {job.counts.committed.toLocaleString()}
      </p>
      {more && (
        <p className="text-xs text-muted-foreground">
          {w(
            "这里只展示前 200 组；可在识别结果中按分类查看全部记录。",
            "Showing the first 200 groups. Browse all records by category in extracted results.",
          )}
        </p>
      )}
    </div>
  );
}
