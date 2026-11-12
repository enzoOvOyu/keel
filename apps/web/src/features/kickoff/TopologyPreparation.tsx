import { usePreparationTasks } from "./PreparationTasks";
import { KickoffLayout } from "./Layout";
import { TopologyGapTask } from "./TopologyGapTask";
import { useEffect, useState } from "react";
import { Link } from "@/routing";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowRight, Check, Loader2, ScanLine } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Skeleton } from "@keel/ui/components/skeleton";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
type S = components["schemas"];
const views = [
  ["global", "全局拓扑", "Global topology"],
  ["network_architecture", "网络架构", "Network architecture"],
  ["physical_cabling", "物理布线", "Physical cabling"],
  ["link_tracing", "链路追踪", "Link tracing"],
  ["rack_detail", "机柜详情", "Rack detail"],
] as const;
export function TopologyPreparation() {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const cache = useQueryClient();
  const [task, setTask] = useState<S["KickoffRuleResult"][]>();
  const [changed, setChanged] = useState(false);
  const project = scope.data?.project_id;
  const deployment = scope.data?.deployment_id || undefined;
  const key = [
    "kickoff",
    "topology-preparation",
    scope.data?.tenant_id,
    project,
    deployment,
  ];
  const query = { project_id: project!, deployment_id: deployment };
  const can = !!scope.data?.permissions.includes("kickoff.scenario.prepare");
  const [editedViews, setEditedViews] = useState<string[] | null>(null);
  const scenario = useQuery({
    queryKey: key,
    enabled: !!project,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}", {
          params: { path: { scenarioKey: "topology" }, query },
        }),
      ),
  });
  const savedPreparation = useQuery({
    queryKey: [...key, "draft", scenario.data?.scenario_revision_id],
    enabled: !!scenario.data && scenario.data.state !== "not_started",
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}/preparation", {
          params: {
            path: { scenarioKey: "topology" },
            query: {
              ...query,
              scenario_revision_id: scenario.data!.scenario_revision_id,
              limit: 1,
            },
          },
        }),
      ),
  });
  const firstSaved = savedPreparation.data?.items[0];
  const chosen =
    editedViews ??
    (firstSaved && "view_scope" in firstSaved
      ? firstSaved.view_scope
      : views.map((v) => v[0]));
  const assets = useInfiniteQuery({
    queryKey: [...key, "assets"],
    enabled: !!project,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          params: {
            query: { project_id: project!, limit: 200, cursor: pageParam },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const readiness = useQuery({
    queryKey: [...key, scenario.data?.readiness_id],
    enabled: !!scenario.data?.readiness_id,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}/readiness", {
          params: {
            path: { scenarioKey: "topology" },
            query: {
              ...query,
              scenario_revision_id: scenario.data!.scenario_revision_id,
            },
          },
        }),
      ),
  });
  const issues = useInfiniteQuery({
    queryKey: [...key, "issues", readiness.data?.readiness_id],
    enabled: !!readiness.data,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}/readiness/results", {
          params: {
            path: { scenarioKey: "topology" },
            query: {
              ...query,
              readiness_id: readiness.data!.readiness_id,
              cursor: pageParam,
              limit: 200,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const background = usePreparationTasks();
  const latest = background.data?.pages[0].items[0];
  const active = latest && ["queued", "running"].includes(latest.state);
  useEffect(() => {
    if (latest?.state === "succeeded")
      void cache.invalidateQueries({
        queryKey: ["kickoff", "topology-preparation"],
      });
  }, [latest?.task_id, latest?.state, cache]);
  const prepare = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/scenarios/{scenarioKey}/preparation-tasks", {
          params: {
            path: { scenarioKey: "topology" },
            query,
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            view_scope: chosen as S["KickoffTopologyPreparation"]["view_scope"],
          },
        }),
      ),
    onSuccess: () => {
      setChanged(false);
      void background.refetch();
    },
  });
  const busy = prepare.isPending || !!active;
  const names = new Map(
    assets.data?.pages
      .flatMap((p) => p.items)
      .map((a) => [a.asset_id, a.display_name]),
  );
  const groups = new Map<string, S["KickoffRuleResult"][]>();
  for (const issue of issues.data?.pages.flatMap((p) => p.items) || []) {
    const rack =
      issue.rule_id === "RACK_GEOMETRY_REQUIRED" ||
      (issue.rule_id === "MODEL_REQUIRED" &&
        issue.preparation_context?.asset_type === "rack");
    const code = rack
      ? "RACK_CONFIGURATION"
      : issue.rule_id === "PORT_SPECIFICATIONS_UNKNOWN"
        ? `${issue.rule_id}:${issue.preparation_context?.model_revision_id || "unknown"}`
        : issue.rule_id;
    const group = groups.get(code) || [];
    if (!group.some((i) => i.entity_ref === issue.entity_ref))
      group.push(issue);
    groups.set(code, group);
  }
  const label = (code: string) =>
    ({
      RACK_CONFIGURATION: w(
        "选择机柜配置与 U 容量",
        "Choose rack configuration and U capacity",
      ),
      MODEL_REQUIRED: w("关联型号配置", "Associate model configurations"),
      PLACEMENT_REQUIRED: w("补充机柜落位", "Complete rack placements"),
      RACK_GEOMETRY_REQUIRED: w(
        "补充机柜型号几何",
        "Complete rack model geometry",
      ),
      NETWORK_ROLE_UNKNOWN: w("确认网络角色", "Confirm network roles"),
      PORT_SPECIFICATIONS_UNKNOWN: w(
        "端口规格待完善",
        "Complete port specifications",
      ),
      PORTS_REQUIRED: w("补充端口结构", "Complete port structures"),
      REVISION_MEMBER_MISSING: w("更新工程范围", "Update engineering scope"),
    })[code.split(":")[0]] || w("需要工程判断", "Engineering decision needed");
  if (!project)
    return (
      <div className="rounded-xl border p-8 text-center">
        {w(
          "先选择项目，再准备 Topology 数据。",
          "Choose a project to prepare topology data.",
        )}
      </div>
    );
  return (
    <KickoffLayout
      title={w("拓扑场景准备", "Topology preparation")}
      description={w(
        "复用已有工程信息和型号配置，只处理选定拓扑视图缺少的内容。",
        "Reuse engineering facts and model configurations; complete the gaps for your selected topology views.",
      )}
    >
      {task && (
        <TopologyGapTask
          revisionId={readiness.data!.cmdb_revision_id}
          items={task}
          assets={assets.data?.pages.flatMap((p) => p.items) || []}
          close={() => setTask(undefined)}
          updated={() => {
            setChanged(true);
            void cache.invalidateQueries({ queryKey: ["cmdb"] });
            void cache.invalidateQueries({ queryKey: [...key, "assets"] });
          }}
        />
      )}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <nav
          aria-label={w("场景位置", "Scenario breadcrumb")}
          className="flex items-center gap-2 text-sm"
        >
          <Link
            className="text-muted-foreground hover:text-foreground"
            to="/kickoff/scenarios"
          >
            {w("场景准备", "Scenarios")}
          </Link>
          <span className="text-muted-foreground">/</span>
          <span>Topology</span>
        </nav>
        <Button variant="outline" size="sm" asChild>
          <Link to="/kickoff/results">
            {w("识别工作区", "Recognition workspace")}
            <ArrowRight className="size-4" />
          </Link>
        </Button>
      </div>
      <ErrorNotice
        error={
          scenario.error ||
          savedPreparation.error ||
          assets.error ||
          readiness.error ||
          issues.error ||
          prepare.error
        }
      />
      {!!(
        (scenario.data?.input_summary?.pending_devices || 0) +
        (scenario.data?.input_summary?.pending_connections || 0)
      ) && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4">
          <div>
            <p className="text-sm font-medium">
              {w(
                "已识别的资料，继续采用即可",
                "Recognized information is ready to adopt",
              )}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {scenario.data?.input_summary?.pending_devices || 0}{" "}
              {w("台设备", "devices")} ·{" "}
              {scenario.data?.input_summary?.pending_connections || 0}{" "}
              {w(
                "条端接候选，已保留来源，不需要重新补填。",
                "connection candidates with source evidence; do not re-enter them.",
              )}
            </p>
          </div>
          <Button variant="outline" size="sm" asChild>
            <Link to="/kickoff/results">
              {w("采用识别结果", "Adopt recognized results")}
              <ArrowRight />
            </Link>
          </Button>
        </div>
      )}
      {changed && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-primary/20 bg-primary/5 p-4 text-sm"
        >
          {w(
            "工程信息已更新，重新计算后会从清单中移除已补齐项。",
            "Engineering information changed. Recalculate to remove resolved inputs.",
          )}
          <Button size="sm" onClick={() => prepare.mutate()} disabled={busy}>
            {w("更新补录清单", "Refresh remaining inputs")}
          </Button>
        </div>
      )}
      <section className="rounded-xl border bg-card p-5">
        <h2 className="text-sm font-semibold">
          {w("本次准备哪些视图", "Views to prepare")}
        </h2>
        <div className="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-5">
          {views.map(([id, zh, en]) => (
            <label
              key={id}
              className={`flex cursor-pointer items-center gap-3 rounded-lg border p-3 text-sm transition-colors ${chosen.includes(id) ? "border-primary/30 bg-primary/5" : "hover:bg-muted/30"}`}
            >
              <Checkbox
                checked={chosen.includes(id)}
                disabled={busy}
                onCheckedChange={(v) =>
                  setEditedViews((old) =>
                    v
                      ? [...(old ?? chosen), id]
                      : (old ?? chosen).filter((x) => x !== id),
                  )
                }
              />
              {w(zh, en)}
            </label>
          ))}
        </div>
        <div className="mt-5 flex flex-wrap items-center justify-between gap-3 border-t pt-4">
          <p className="text-xs text-muted-foreground">
            {w(
              "按当前项目已关联资产计算，采用固定版本保留检查结果。",
              "Uses assets associated with this project and preserves checks at an exact revision.",
            )}
          </p>
          <Button
            disabled={
              !can ||
              !chosen.length ||
              scenario.isLoading ||
              busy ||
              !assets.data?.pages[0].items.length
            }
            onClick={() => prepare.mutate()}
          >
            {busy ? <Loader2 className="animate-spin" /> : <ScanLine />}
            {busy
              ? w("正在整理差额", "Calculating gaps")
              : w("计算需要补充的信息", "Find missing information")}
          </Button>
        </div>
      </section>
      {(active || latest?.state === "failed") && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4 text-sm"
        >
          <div>
            <p className="font-medium">
              {active
                ? w(
                    "后台正在整理补充信息，可离开此页继续工作。",
                    "Calculation continues in the background.",
                  )
                : w("本次计算未完成", "Calculation failed")}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {latest?.failure?.message ||
                (latest?.stage === "capture"
                  ? w("正在固定工程数据版本", "Capturing revision")
                  : latest?.stage === "calculate"
                    ? w(
                        "正在对照五个视图整理真实缺口",
                        "Calculating view requirements",
                      )
                    : `${latest?.processed ?? 0} / ${latest?.total ?? 0}`)}
            </p>
          </div>
          <Button variant="ghost" size="sm" asChild>
            <Link to="/kickoff/tasks?type=preparation">
              {w("查看任务记录", "Task history")}
            </Link>
          </Button>
        </div>
      )}
      {assets.isLoading ? (
        <Skeleton className="h-36" />
      ) : !assets.data?.pages[0].items.length ? (
        <div className="rounded-xl border bg-card p-8">
          <h2 className="font-semibold">
            {w(
              "先采用已经识别的工程资料",
              "Start with the recognized engineering sources",
            )}
          </h2>
          <p className="mt-2 text-sm text-muted-foreground">
            {w(
              "当前项目还没有正式关联的设备。到识别工作区采用型号并审阅入库，之后这里会直接复用已有数据。",
              "This project has no associated devices yet. Adopt models and commit reviewed candidates in the recognition workspace; preparation will reuse those facts.",
            )}
          </p>
          <Button className="mt-4" asChild>
            <Link to="/kickoff/results">
              {w("继续处理识别结果", "Continue with recognized results")}
              <ArrowRight />
            </Link>
          </Button>
        </div>
      ) : !readiness.data ? (
        <div className="py-8 text-center text-sm text-muted-foreground">
          {w(
            "选择需要的视图，系统会集中整理待补充项。",
            "Choose the required views to organize the remaining inputs.",
          )}
        </div>
      ) : (
        <section className="space-y-4">
          <div className="flex flex-wrap items-center gap-3">
            <h2 className="text-sm font-semibold">
              {w("工程准备任务", "Engineering preparation tasks")}
            </h2>
            <Badge variant="outline">
              {groups.size} {w("组工程任务", "engineering task groups")}
              {issues.hasNextPage ? "+" : ""}
            </Badge>
            <span className="text-sm text-muted-foreground">
              {w(
                "同一对象的相关缺口合并处理；型号提供的配置无需逐台重填。",
                "Related gaps are combined. Reuse model settings across devices.",
              )}
            </span>
            <span className="text-xs text-muted-foreground">
              {new Date(readiness.data.calculated_at).toLocaleString()}
            </span>
          </div>
          {[...groups].map(([code, items]) => (
            <details key={code} className="rounded-xl border bg-card p-4">
              <summary className="cursor-pointer text-sm font-medium">
                {label(code)}
                {code.startsWith("PORT_SPECIFICATIONS_UNKNOWN:") &&
                  ` · ${items[0].preparation_context?.suggested_values?.model_name || w("未关联型号", "No model")}`}{" "}
                {items.every(
                  (i) => i.severity === "warning" || i.severity === "info",
                ) && (
                  <span className="ml-2 text-xs font-normal text-muted-foreground">
                    {w("建议完善", "Recommended")}
                  </span>
                )}
                <Badge className="ml-3" variant="outline">
                  {items.length}
                </Badge>
              </summary>
              <p className="mt-3 text-sm leading-6 text-muted-foreground">
                {code === "RACK_CONFIGURATION"
                  ? w(
                      "已知机柜名称及设备落位。选择 48U、52U 或实际厂商配置，即可复用 U 容量；同一批机柜一次关联。影响：机柜图与落位范围。",
                      "Rack names and placements are available. Associate a 48U, 52U or vendor configuration for a group to supply U capacity for rack views.",
                    )
                  : code.startsWith("PORT_SPECIFICATIONS_UNKNOWN")
                    ? w(
                        "已有端接关系和设备型号。将资料中的端口名称对应到型号模板，一次补齐同组设备的未知规划规格。影响：端口能力与链路说明。",
                        "Connections and models are available. Map source port names to model templates once for the group to fill missing planned capabilities.",
                      )
                    : code === "NETWORK_ROLE_UNKNOWN"
                      ? w(
                          "这些设备的网络用途尚未明确。为用途相同的设备选择带外管理、管理、Leaf、Spine 或存储网络，避免网络架构中落入未分类组。",
                          "Confirm shared network roles so these devices can be classified in the network architecture.",
                        )
                      : w(
                          "查看已有信息，只补充缺少的工程配置。",
                          "Reuse known information and complete missing engineering settings.",
                        )}
              </p>
              <Button className="mt-3" size="sm" onClick={() => setTask(items)}>
                {w("处理这一组", "Complete this group")} · {items.length}
                <ArrowRight />
              </Button>
              <details className="mt-4">
                <summary className="cursor-pointer text-xs text-muted-foreground">
                  {w("查看涉及的工程对象", "View affected objects")}
                </summary>
                <div className="mt-3 divide-y">
                  {items.map((item) => (
                    <div
                      key={item.result_id}
                      className="flex flex-wrap items-center justify-between gap-3 py-3"
                    >
                      <div>
                        <p className="text-sm">
                          {item.preparation_context?.display_name ||
                            names.get(item.entity_ref) ||
                            w("范围内对象", "Scoped object")}
                        </p>
                        <p className="mt-1 text-xs text-muted-foreground">
                          {item.preparation_context?.input_state ===
                          "source_available"
                            ? w(
                                "资料已识别，可直接采用",
                                "Source values available to adopt",
                              )
                            : item.preparation_context?.input_state ===
                                "template_available"
                              ? w(
                                  "型号模板已有结构，无需重新填写规格",
                                  "Model templates already supply specifications",
                                )
                              : item.preparation_context?.input_state ===
                                  "contract_unavailable"
                                ? w(
                                    "当前写入能力未开放，保留未知状态",
                                    "Write capability unavailable; retained as unknown",
                                  )
                                : item.preparation_context?.input_state ===
                                    "conflict"
                                  ? w(
                                      "来源值不一致，需要确认",
                                      "Conflicting source values need a decision",
                                    )
                                  : label(item.rule_id)}
                        </p>
                      </div>
                      <Button
                        size="sm"
                        variant="outline"
                        onClick={() =>
                          setTask([
                            item,
                            ...items.filter(
                              (x) => x.result_id !== item.result_id,
                            ),
                          ])
                        }
                      >
                        {w("在此处理", "Resolve here")}
                        <ArrowRight />
                      </Button>
                    </div>
                  ))}
                </div>
              </details>
            </details>
          ))}
          {issues.hasNextPage && (
            <Button
              variant="ghost"
              onClick={() => void issues.fetchNextPage()}
              disabled={issues.isFetchingNextPage}
            >
              {w("加载更多缺口", "More gaps")}
            </Button>
          )}
          {!readiness.data.unknown_count && (
            <div className="flex items-center gap-3 rounded-xl border p-5">
              <Check className="size-5 text-success" />
              <p className="text-sm">
                {w(
                  "当前已实现的准备检查没有发现缺项，尚未发布。",
                  "No gaps were found by the implemented preparation checks. This revision is not published.",
                )}
              </p>
            </div>
          )}
          <Button variant="outline" asChild>
            <Link
              to={`/topology?cmdb_revision=${readiness.data.cmdb_revision_id}`}
            >
              {w(
                "在五个工作区查看固定版本",
                "Inspect this revision in Topology",
              )}
              <ArrowRight />
            </Link>
          </Button>
        </section>
      )}
    </KickoffLayout>
  );
}
