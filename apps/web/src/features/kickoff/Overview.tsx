import { EquipmentProfiles, useEquipmentProfiles } from "./EquipmentProfiles";
import { BulkModelMatch } from "./BulkModelMatch";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import {
  ArrowRight,
  FileSpreadsheet,
  Network,
  Server,
  Sparkles,
  CircleAlert,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "@/routing";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";

export function KickoffOverview({
  imports,
  loading,
  canUpload,
  project,
}: {
  imports: components["schemas"]["KickoffImport"][];
  loading: boolean;
  canUpload: boolean;
  project: string;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [equipmentProfiles, setEquipmentProfiles] =
    useEquipmentProfiles(project);
  const latestId = imports[0]?.import_id;
  const detail = useQuery({
    queryKey: ["kickoff", project, "overview-import", latestId],
    enabled: !!latestId,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}", {
          params: { path: { importId: latestId! } },
        }),
      ),
  });
  const latest = detail.data || imports[0];
  const recognized = latest?.engineering_summary?.recognized_by_type as
    Record<string, number> | undefined;
  const attention = latest?.review_summary
    ? (latest.review_summary.attention ?? 0)
    : undefined;
  const working =
    latest &&
    [
      "scanning",
      "inspecting",
      "extracting",
      "normalizing",
      "resolving",
      "validating",
      "committing",
    ].includes(latest.state);
  const unfinished =
    latest &&
    (["uploaded", "failed", "cancelled"].includes(latest.state) ||
      !!latest.review_summary?.processing);
  const target = latest
    ? `/kickoff/results/${latest.import_id}${working || unfinished ? "?view=processing" : ""}`
    : "/kickoff/imports";
  if (loading) return <Skeleton className="h-80 rounded-xl" />;
  return (
    <div className="space-y-8">
      <section className="overflow-hidden rounded-xl border bg-card">
        <div className="grid lg:grid-cols-[1.5fr_1fr]">
          <div className="p-6 sm:p-8">
            <div className="mb-5 flex items-center gap-2 text-xs font-medium text-primary">
              <Sparkles className="size-4" />
              {w("从资料到工程事实", "From sources to engineering facts")}
            </div>
            <h2 className="max-w-xl text-2xl font-semibold tracking-tight sm:text-3xl">
              {latest
                ? working
                  ? w(
                      "资料正在整理，工程准备继续向前",
                      "Your sources are being organized",
                    )
                  : w(
                      "工程对象已整理，集中处理关键例外",
                      "Engineering objects organized. Resolve key exceptions.",
                    )
                : w(
                    "导入工程资料，建立实施对象与连接",
                    "Import sources to establish devices and connections",
                  )}
            </h2>
            <p className="mt-4 max-w-xl text-sm leading-6 text-muted-foreground">
              {w(
                "自动整理设备、位置与连接，保留每项信息的来源。按组确认真实冲突，采用并入库后继续场景准备。",
                "Organize devices, locations and connections with source evidence. Resolve genuine conflicts by group, then adopt, commit and prepare scenarios.",
              )}
            </p>
            {canUpload && (
              <div className="mt-5 max-w-xl rounded-lg border bg-muted/10 p-3">
                <EquipmentProfiles
                  value={equipmentProfiles}
                  onChange={setEquipmentProfiles}
                />
              </div>
            )}
            <div className="mt-6 flex flex-wrap items-center gap-3">
              {(latest || canUpload) && (
                <Button asChild>
                  <Link to={target}>
                    {latest
                      ? working
                        ? w("查看处理进度", "View progress")
                        : unfinished
                          ? w("继续处理资料", "Continue processing")
                          : w("继续核对与入库", "Continue review and commit")
                      : w("导入第一份资料", "Import your first source")}
                    <ArrowRight className="size-4" />
                  </Link>
                </Button>
              )}
              <BulkModelMatch />
              {latest && canUpload && (
                <Button variant="ghost" asChild>
                  <Link to="/kickoff/imports">
                    {w("添加资料", "Add sources")}
                  </Link>
                </Button>
              )}
            </div>
          </div>
          <div className="border-t bg-muted/20 p-6 sm:p-8 lg:border-l lg:border-t-0">
            <p className="text-xs font-medium text-muted-foreground">
              {w(
                "最近一批资料 · 非项目总量",
                "Latest batch · not project totals",
              )}
            </p>
            <h3 className="mt-2 break-words text-sm font-semibold">
              {latest?.display_name ||
                w("等待工程资料", "Waiting for engineering sources")}
            </h3>
            {latest ? (
              <>
                <div className="mt-6 grid grid-cols-2 gap-6">
                  {(
                    [
                      ["device", Server, w("设备候选", "Device candidates")],
                      [
                        "physical_connection",
                        Network,
                        w("端接候选", "Connection candidates"),
                      ],
                    ] as const
                  ).map(([key, Icon, label]) => (
                    <div key={key}>
                      <Icon className="mb-3 size-4 text-muted-foreground" />
                      <p className="text-3xl font-semibold tabular-nums">
                        {recognized?.[key]?.toLocaleString() ?? "—"}
                      </p>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {label}
                      </p>
                    </div>
                  ))}
                </div>
                <Link
                  to={target}
                  className="mt-6 flex items-center justify-between gap-3 border-t pt-4 text-sm hover:text-primary"
                >
                  <span className="flex items-center gap-2">
                    <CircleAlert className="size-4" />
                    {w("人工确认", "Human decisions")}
                  </span>
                  <span className="font-medium tabular-nums">
                    {attention?.toLocaleString() ?? "—"}
                    <span className="ml-2">→</span>
                  </span>
                </Link>
                {!!latest?.review_summary?.processing && (
                  <p className="mt-3 text-sm text-warning">
                    {latest.review_summary.processing.toLocaleString()}{" "}
                    {w(
                      "条原文尚未识别，需要恢复系统处理，不计入人工确认。",
                      "source records await recognition, not human confirmation.",
                    )}
                  </p>
                )}
                <p className="mt-3 text-xs leading-5 text-muted-foreground">
                  {w(
                    "候选数量不代表已入库；采用与写入状态在对应批次中查看。",
                    "Candidate counts do not mean committed facts. Review adoption and commit status in the batch.",
                  )}
                </p>
              </>
            ) : (
              <p className="mt-5 text-sm leading-6 text-muted-foreground">
                {w(
                  "设备清单、机柜落位或端接关系表，都可以从这里开始。",
                  "Begin with an inventory, rack placement plan or connection schedule.",
                )}
              </p>
            )}
          </div>
        </div>
        <ol className="grid grid-cols-2 border-t bg-muted/10 sm:grid-cols-4">
          {[
            [
              w("资料接入", "Sources"),
              w("保留文件与来源", "Preserve source evidence"),
            ],
            [
              w("识别与核对", "Recognition"),
              w("聚焦歧义与匹配", "Resolve ambiguity and matches"),
            ],
            [
              w("采用与入库", "Commit"),
              w("确认后写入 CMDB", "Confirm and write CMDB facts"),
            ],
            [
              w("场景准备", "Preparation"),
              w("按消费需求补齐", "Complete consumer-specific gaps"),
            ],
          ].map(([title, description], index) => (
            <li key={title} className="p-4 sm:px-6">
              <p className="text-sm font-medium">
                <span className="mr-2 text-xs text-muted-foreground">
                  0{index + 1}
                </span>
                {title}
              </p>
              <p className="mt-1 text-xs text-muted-foreground">
                {description}
              </p>
            </li>
          ))}
        </ol>
      </section>
      <div className="grid gap-8 lg:grid-cols-[1.5fr_1fr]">
        <section>
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-sm font-semibold">
              {w("最近资料", "Recent sources")}
            </h2>
            <Link
              className="text-xs text-muted-foreground hover:text-primary"
              to="/kickoff/results"
            >
              {w("全部批次", "All batches")} →
            </Link>
          </div>
          {imports.length ? (
            <div className="divide-y rounded-xl border bg-card">
              {imports.slice(0, 3).map((item) => (
                <Link
                  key={item.import_id}
                  to={`/kickoff/results/${item.import_id}`}
                  className="flex items-center gap-3 p-4 hover:bg-muted/30"
                >
                  <FileSpreadsheet className="size-5 shrink-0 text-muted-foreground" />
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium">
                      {item.display_name}
                    </p>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {new Date(item.created_at).toLocaleString(i18n.language)}{" "}
                      · {item.counts.processed.toLocaleString()}{" "}
                      {w("条已解析", "records extracted")}
                    </p>
                  </div>
                  <ArrowRight className="size-4 shrink-0 text-muted-foreground" />
                </Link>
              ))}
            </div>
          ) : (
            <p className="py-6 text-sm text-muted-foreground">
              {w(
                "导入后的资料与处理结果将保留在这里。",
                "Your imported sources and results will appear here.",
              )}
            </p>
          )}
        </section>
        <section>
          <h2 className="mb-4 text-sm font-semibold">
            {w("工程数据的下一站", "Where engineering data goes next")}
          </h2>
          <div className="rounded-xl border bg-card p-5">
            <div className="flex items-center justify-between">
              <Network className="size-5 text-primary" />
              <Badge variant="secondary">
                {w("场景准备", "Scenario preparation")}
              </Badge>
            </div>
            <h3 className="mt-4 font-semibold">Topology</h3>
            <p className="mt-2 text-sm leading-6 text-muted-foreground">
              {w(
                "基于已入库事实计算五个视图所需的差额信息，复用型号中的端口、几何与电力配置。",
                "Calculate remaining information for five views from committed facts, reusing model port, geometry and power configurations.",
              )}
            </p>
            <Button variant="outline" asChild className="mt-4">
              <Link to="/kickoff/scenarios">
                {w("查看消费场景", "View consumer scenarios")}
                <ArrowRight className="size-4" />
              </Link>
            </Button>
          </div>
        </section>
      </div>
    </div>
  );
}
