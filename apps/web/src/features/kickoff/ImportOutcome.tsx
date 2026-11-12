import { useInfiniteQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { useState } from "react";
import { ModelGroupBinding } from "./ModelGroupBinding";
import {
  ArrowRight,
  Check,
  CircleAlert,
  Layers3,
  FileText,
  Network,
  Server,
  Sparkles,
} from "lucide-react";
import { Link } from "@/routing";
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
  const [binding, setBinding] = useState<S["KickoffReviewGroup"]>();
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
  const scope = useEngineering();
  const modelGroups = useInfiniteQuery({
    queryKey: [
      "kickoff",
      "source-model-groups",
      job.import_id,
      job.review_revision,
    ],
    enabled: !!scope.data?.project_id,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/review-queues", {
          params: {
            query: {
              project_id: job.scope.project_id,
              deployment_id: job.scope.deployment_id || undefined,
              import_id: job.import_id,
              group_by: "source_model",
              limit: 200,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const models = modelGroups.data?.pages.flatMap((p) => p.items) || [];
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
          w("设备与端口关联", "Device and port associations"),
          w(
            "两端名称与来源已保留。入库时自动解析设备与端口依赖；只有无法唯一关联的端点需要补充，不必逐条核查每根线。",
            "Endpoint names and evidence are retained. Commit resolves device and port dependencies; only endpoints without a unique match need attention, not every cable.",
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
      {binding && (
        <ModelGroupBinding
          key={binding.group_id}
          group={binding}
          close={() => setBinding(undefined)}
        />
      )}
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
                      "识别结果已整理，请确认真正有歧义的信息",
                      "Recognition results are organized. Review only genuine ambiguities.",
                    )}
              </h3>
              <Badge variant="outline">
                {w("候选结果", "Candidate results")}
              </Badge>
            </div>
            <p className="mt-2 max-w-3xl text-sm leading-6 text-muted-foreground">
              {w("可采用", "Ready for adoption")} {counts?.ready ?? 0} ·{" "}
              {w("已入库", "Committed")} {job.counts.committed ?? 0} ·{" "}
              {w("待自动关联", "Association pending")} {counts?.dependency ?? 0}
              <span className="mt-1 block">
                {w(
                  "明确来源信息由系统关联；仅推断或真实冲突需要你确认。",
                  "The system associates explicit source information. Only inferences or real conflicts need your decision.",
                )}
              </span>
            </p>
          </div>
        </div>
        <div className="mt-6 grid gap-4 border-t pt-5 sm:grid-cols-3">
          {(
            [
              ["device", Server, w("设备候选", "Device candidates")],
              ["physical_connection", Network, w("端接关系", "Connections")],
              [
                "material_summary",
                FileText,
                w("物料与汇总", "Material summaries"),
              ],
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
      {incomplete && (
        <section
          className="space-y-3 rounded-xl border bg-card p-5"
          aria-label={w("识别未完成", "Recognition incomplete")}
        >
          <div className="flex items-start gap-3">
            <CircleAlert className="mt-0.5 size-4 shrink-0 text-warning" />
            <div className="min-w-0 flex-1 space-y-2">
              <h3 className="text-sm font-semibold">
                {w(
                  "系统还有资料未识别，不需要你逐条判断",
                  "Some sources still need processing, not manual review",
                )}
              </h3>
              <p className="text-sm text-muted-foreground">
                {pending.toLocaleString()}{" "}
                {w("条原文记录待识别", "source records await interpretation")}
                {failedRegions > 0 &&
                  ` · ${failedRegions} ${w("个资料区域未完成", "source regions unfinished")}`}
              </p>
              <p className="text-xs leading-5 text-muted-foreground">
                {budgetFailure
                  ? w(
                      "模型调用额度不足，部分识别被中断。这是系统处理问题，不代表资料有误。",
                      "Model call limits interrupted recognition. This is a processing issue, not evidence of incorrect source data.",
                    )
                  : w(
                      "部分识别或工程角色分析尚未完成，已提取内容和来源证据均保留。",
                      "Some recognition or engineering-role analysis is unfinished. Extracted content and source evidence are retained.",
                    )}
              </p>
              <p className="text-xs leading-5 text-muted-foreground">
                {w(
                  "恢复调用条件后重新识别资料。系统创建新批次，保留当前结果和已入库信息；不需要重新上传文件。",
                  "Once model access is restored, rerun recognition in a new batch. Current results and committed facts remain; no re-upload is needed.",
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
                  "当前没有需要人工确认的歧义",
                  "No identified ambiguities require your decision",
                )}
              </p>
              <p className="mt-1 text-xs text-muted-foreground">
                {w(
                  "系统未完成的识别单独显示，不算作人工任务。已知信息会继续关联，后续场景配置在下方查看。",
                  "Unfinished recognition is shown separately, not as human work. Known information proceeds through association; scenario configuration is listed below.",
                )}
              </p>
            </div>
          </div>
        ) : (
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
        )}
      </section>
      {(!!counts?.dependency ||
        !!models.length ||
        modelGroups.isPending ||
        !!modelGroups.error) && (
        <section className="space-y-3">
          <div className="flex items-center gap-2">
            <Layers3 className="size-4 text-muted-foreground" />
            <h3 className="text-sm font-semibold">
              {w("入库前的依赖", "Before committing")}
            </h3>
            <span className="text-xs text-muted-foreground">
              {w(
                "当前入库 · 后续场景配置",
                "Commit requirements · Scenario setup",
              )}
            </span>
          </div>
          <div className="space-y-3 rounded-xl border bg-card p-4 text-xs leading-5">
            <div className="flex items-start gap-3">
              <Badge variant="secondary" className="shrink-0">
                {w("当前入库必需", "Required to commit")}
              </Badge>
              <p className="text-muted-foreground">
                {w(
                  "来源证据明确，设备身份和连接端点可唯一关联。真正的身份或关系冲突需要处理；未匹配型号不阻断已知信息入库。",
                  "Clear source evidence and uniquely resolved devices and endpoints. Resolve actual identity or relationship conflicts; unmatched models do not block known data.",
                )}
              </p>
            </div>
            <div className="flex items-start gap-3">
              <Badge variant="outline" className="shrink-0">
                {w("Topology 后续必需", "Required for Topology")}
              </Badge>
              <p className="text-muted-foreground">
                {w(
                  "完整机柜视图需要关联已发布的机柜型号与几何配置，并补齐设备高度、安装面和落位。已知机柜引用与 U 位可以先入库；这些设置用于后续场景准备，不是当前采用门禁。型号模板可复用已有规格，避免逐台重复填写。",
                  "A complete rack view needs a published rack model and geometry, device height, mounting face and placement. Known rack references and U positions can be stored first. Complete these settings during scenario preparation; they are not adoption gates. Reuse model specifications instead of entering them per device.",
                )}
              </p>
            </div>
          </div>
          <div className="divide-y rounded-xl border bg-card">
            {(!!models.length ||
              modelGroups.isPending ||
              !!modelGroups.error) && (
              <details className="p-4">
                <summary className="cursor-pointer text-sm font-medium">
                  {w("型号匹配与配置", "Model matching and configurations")}
                  <span className="ml-2 font-normal text-muted-foreground">
                    {models.length} {w("组型号", "model groups")} ·{" "}
                    {models.reduce((n, g) => n + g.count, 0).toLocaleString()}{" "}
                    {w("条记录", "records")}
                  </span>
                </summary>
                <p className="my-3 text-xs leading-5 text-muted-foreground">
                  {w(
                    "型号配置自动匹配并复用。这里只用于手工调整；未匹配型号不影响采用，可在后续补录时补充。",
                    "Model configurations are matched and reused automatically. This optional control adjusts a group manually; unmatched models can be completed later without blocking adoption.",
                  )}
                </p>
                <Button variant="outline" size="sm" asChild>
                  <Link to="/cmdb/models">
                    {w("打开型号目录", "Open model catalog")}
                    <ArrowRight />
                  </Link>
                </Button>
                <ErrorNotice
                  error={modelGroups.error}
                  retry={() => void modelGroups.refetch()}
                />
                {modelGroups.isPending && <Skeleton className="mt-3 h-12" />}
                <div className="mt-3 max-h-80 divide-y overflow-y-auto rounded-lg border">
                  {models.map((g) => (
                    <div
                      key={g.group_id}
                      className="flex flex-wrap items-center gap-2 p-3"
                    >
                      <span className="min-w-0 flex-1 break-words text-sm">
                        {g.subject_label ||
                          w("未确定型号", "Model unspecified")}
                      </span>
                      <Badge variant="secondary">{g.count}</Badge>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setBinding(g)}
                      >
                        {w("查看并关联", "Inspect & associate")}
                        <ArrowRight />
                      </Button>
                    </div>
                  ))}
                </div>
                {modelGroups.hasNextPage && (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={modelGroups.isFetchingNextPage}
                    onClick={() => void modelGroups.fetchNextPage()}
                  >
                    {w("加载更多型号", "More models")}
                  </Button>
                )}
              </details>
            )}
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
                      {g.issue_type.includes("MODEL") && (
                        <Button size="sm" variant="outline" asChild>
                          <Link to="/cmdb/models">
                            {w("型号目录", "Model catalog")}
                          </Link>
                        </Button>
                      )}
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => inspect("dependency", g.group_id)}
                      >
                        {g.issue_type.includes("MODEL")
                          ? w("查看并批量关联", "Inspect & bind in bulk")
                          : w("查看关联依据", "Inspect evidence")}
                        <ArrowRight />
                      </Button>
                    </div>
                  </div>
                );
              })}
          </div>
        </section>
      )}
      {more && (
        <p className="text-xs text-muted-foreground">
          {w(
            "这里只展示前 200 组；可在识别结果中按分类查看全部记录。",
            "Showing the first 200 groups. Browse all records by category in extracted results.",
          )}
        </p>
      )}
      <div className="flex flex-wrap gap-3">
        {!!counts?.ready && (
          <Button variant="outline" onClick={() => inspect("ready")}>
            {w("查看可采用数据", "View ready records")} · {counts.ready}
          </Button>
        )}
        {!!counts?.reference && (
          <Button variant="ghost" onClick={() => inspect("reference")}>
            {w("查看保留的场景参考资料", "View retained scenario references")} ·{" "}
            {counts.reference}
          </Button>
        )}
      </div>
    </div>
  );
}
