import { usePreparationTasks } from "./PreparationTasks";
import { KickoffLayout } from "./Layout";
import { newPlanningID } from "./interactive-api";
import { RackConfigurationGroup } from "./RackConfigurationGroup";
import { AdoptPlacementGroup } from "./AdoptPlacementGroup";
import { TopologyGapTask } from "./TopologyGapTask";
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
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
function issueGroup(issue: S["KickoffRuleResult"]) {
  if (
    issue.rule_id === "PLACEMENT_REQUIRED" &&
    issue.preparation_context?.input_state === "source_available"
  )
    return "PLACEMENT_REVIEW";
  return issue.rule_id === "RACK_GEOMETRY_REQUIRED" ||
    (issue.rule_id === "MODEL_REQUIRED" &&
      issue.preparation_context?.asset_type === "rack")
    ? "RACK_CONFIGURATION"
    : issue.rule_id;
}
type BatchGroup =
  "PLACEMENT_REVIEW" | "PLACEMENT_REQUIRED" | "RACK_CONFIGURATION";
function isBatchGroup(group: string): group is BatchGroup {
  return (
    group === "PLACEMENT_REVIEW" ||
    group === "PLACEMENT_REQUIRED" ||
    group === "RACK_CONFIGURATION"
  );
}
const views = [
  ["global", "全局拓扑", "Global topology"],
  ["network_architecture", "网络架构", "Network architecture"],
  ["physical_cabling", "物理布线", "Physical cabling"],
  ["link_tracing", "链路追踪", "Link tracing"],
  ["rack_detail", "机柜详情", "Rack detail"],
] as const;
function EmbeddedPreparation({
  children,
}: {
  children: ReactNode;
  title: string;
  description: string;
}) {
  return <div className="space-y-5">{children}</div>;
}
export function TopologyPreparation({
  navigation,
  committedInput,
  embedded = false,
}: {
  committedInput?: { import_id?: string; generation_id?: string };
  navigation?: {
    scenarios: string;
    review: string;
    tasks: string;
    layout?: string;
  };
  embedded?: boolean;
} = {}) {
  const Shell = embedded ? EmbeddedPreparation : KickoffLayout;
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const cache = useQueryClient();
  const [task, setTask] = useState<S["KickoffRuleResult"][]>();
  const [batchTask, setBatchTask] = useState<{
    group: BatchGroup;
    items: S["KickoffRuleResult"][];
    initialItem?: string;
    readinessId: string;
    project?: string;
    deployment?: string;
  }>();
  const [changed, setChanged] = useState(false);
  const [recalculateQueued, setRecalculateQueued] = useState(false);
  const tenant = scope.data?.tenant_id;
  const project = scope.data?.project_id ?? undefined;
  const deployment = scope.data?.deployment_id || undefined;
  const key = ["kickoff", "topology-preparation", tenant, project, deployment];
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
  const savedViews =
    firstSaved && "view_scope" in firstSaved
      ? firstSaved.view_scope
      : views.map((v) => v[0]);
  const chosen = editedViews ?? savedViews;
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
  const outdatedCheck =
    !!readiness.data &&
    readiness.data.rule_revision !== "topology-preparation-v6";
  const issuePage = async (readinessId: string, cursor?: string) =>
    unwrap(
      await api.GET("/kickoff/scenarios/{scenarioKey}/readiness/results", {
        params: {
          path: { scenarioKey: "topology" },
          query: {
            ...query,
            readiness_id: readinessId,
            cursor,
            limit: 200,
          },
        },
      }),
    );
  const issues = useInfiniteQuery({
    queryKey: [...key, "issues", readiness.data?.readiness_id],
    enabled: !!readiness.data && !outdatedCheck,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam }) =>
      issuePage(readiness.data!.readiness_id, pageParam),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const openBatch = useMutation({
    mutationFn: async ({
      group,
      initialItem,
    }: {
      group: BatchGroup;
      initialItem?: string;
    }) => {
      const readinessId = readiness.data!.readiness_id;
      const pages = issues.data?.pages ?? [];
      const items = new Map<string, S["KickoffRuleResult"]>();
      const add = (page: S["KickoffRuleResult"][]) => {
        for (const item of page) {
          if (
            issueGroup(item) === group &&
            item.preparation_context?.input_state !== "contract_unavailable"
          )
            items.set(item.entity_ref, item);
        }
      };
      for (const page of pages) add(page.items);
      let cursor = pages.at(-1)?.next_cursor;
      while (cursor) {
        const page = await issuePage(readinessId, cursor);
        add(page.items);
        cursor = page.next_cursor;
      }
      return {
        group,
        items: [...items.values()],
        initialItem,
        readinessId,
        project,
        deployment,
      };
    },
    onSuccess: setBatchTask,
  });
  const background = usePreparationTasks();
  const latest = background.data?.pages[0].items[0];
  const active = latest && ["queued", "running"].includes(latest.state);
  useEffect(() => {
    if (latest?.state !== "succeeded") return;
    void cache.invalidateQueries({
      queryKey: [
        "kickoff",
        "topology-preparation",
        tenant,
        project,
        deployment,
      ],
    });
    void cache.invalidateQueries({
      predicate: ({ queryKey: [kind, , owner, p, d] }) =>
        kind === "topology-source" &&
        owner === tenant &&
        p === project &&
        (d ?? undefined) === deployment,
    });
  }, [latest?.task_id, latest?.state, cache, tenant, project, deployment]);
  const starting = useRef(false);
  const prepare = useMutation({
    mutationFn: async (action: "calculate" | "refresh") => {
      const explicitInput =
        committedInput?.import_id || committedInput?.generation_id;
      const refresh =
        action === "refresh" ||
        changed ||
        outdatedCheck ||
        (!explicitInput && !!scenario.data?.readiness_id);
      const currentReadiness = refresh
        ? (await scenario.refetch({ throwOnError: true })).data?.readiness_id
        : undefined;
      if (refresh && !currentReadiness)
        throw new Error(
          w(
            "当前没有可更新的差额检查，请先计算补充信息。",
            "Calculate the required inputs before refreshing this snapshot.",
          ),
        );
      return unwrap(
        await api.POST("/kickoff/scenarios/{scenarioKey}/preparation-tasks", {
          params: {
            path: { scenarioKey: "topology" },
            query,
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": newPlanningID(),
            },
          },
          body: {
            view_scope: (action === "refresh"
              ? savedViews
              : chosen) as S["KickoffTopologyPreparation"]["view_scope"],
            ...(currentReadiness
              ? { refresh_readiness_id: currentReadiness }
              : {
                  ...committedInput,
                  use_committed_input: committedInput ? true : undefined,
                }),
          },
        }),
      );
    },
    onSettled: () => {
      starting.current = false;
    },
    onSuccess: () => {
      setChanged(false);
      void background.refetch();
    },
  });
  const submitted = prepare.data;
  const waitingForTask =
    submitted &&
    ["queued", "running"].includes(submitted.state) &&
    (!latest || latest.task_id < submitted.task_id);
  const busy = prepare.isPending || !!active || !!waitingForTask;
  const startCalculation = prepare.mutate;
  const calculate = useCallback(
    (action: "calculate" | "refresh" = "calculate") => {
      if (starting.current || busy || !can) return false;
      starting.current = true;
      startCalculation(action);
      return true;
    },
    [busy, can, startCalculation],
  );
  const markUpdated = () => {
    setChanged(true);
    void cache.invalidateQueries({ queryKey: ["cmdb"] });
    void cache.invalidateQueries({ queryKey: [...key, "assets"] });
    if (can && !calculate("refresh")) setRecalculateQueued(true);
  };
  useEffect(() => {
    if (recalculateQueued && calculate("refresh")) setRecalculateQueued(false);
  }, [recalculateQueued, calculate]);
  const names = new Map(
    assets.data?.pages
      .flatMap((p) => p.items)
      .map((a) => [a.asset_id, a.display_name]),
  );
  const groups = new Map<string, S["KickoffRuleResult"][]>();
  const unavailable: S["KickoffRuleResult"][] = [];
  for (const issue of outdatedCheck
    ? []
    : issues.data?.pages.flatMap((p) => p.items) || []) {
    if (issue.rule_id === "PORT_SPECIFICATIONS_UNKNOWN") continue;
    if (issue.preparation_context?.input_state === "contract_unavailable") {
      unavailable.push(issue);
      continue;
    }
    const code = issueGroup(issue);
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
      SOURCE_RECORDS_PENDING: w(
        "完成已确认资料入库",
        "Commit confirmed source records",
      ),
      SOURCE_RECORDS_OUTSIDE_REVISION: w(
        "更新入库后的固定版本",
        "Refresh the committed revision",
      ),
      SOURCE_ASSEMBLY_PENDING: w("采用整柜装配", "Adopt rack assemblies"),
      SOURCE_ENDPOINTS_UNRESOLVED: w(
        "确认外联对端",
        "Confirm remote endpoints",
      ),
      RACK_GEOMETRY_CONFLICT: w(
        "核对机柜几何版本",
        "Review rack geometry versions",
      ),
      PLACEMENT_REVIEW: w("确认已识别落位", "Confirm recorded positions"),
      PLACEMENT_REQUIRED: w("补填落位缺项", "Fill missing placement values"),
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
    <Shell
      title={w("拓扑场景准备", "Topology preparation")}
      description={w(
        "复用已有工程信息和型号配置，只处理选定拓扑视图缺少的内容。",
        "Reuse engineering facts and model configurations; complete the gaps for your selected topology views.",
      )}
    >
      {batchTask &&
        batchTask.project === project &&
        batchTask.deployment === deployment &&
        (batchTask.group !== "RACK_CONFIGURATION" ? (
          <AdoptPlacementGroup
            key={batchTask.readinessId}
            review={batchTask.group === "PLACEMENT_REVIEW"}
            items={batchTask.items}
            initialItem={batchTask.initialItem}
            sourceReviewPath={navigation?.review}
            close={() => setBatchTask(undefined)}
            updated={markUpdated}
          />
        ) : (
          <RackConfigurationGroup
            key={batchTask.readinessId}
            items={batchTask.items}
            initialItem={batchTask.initialItem}
            close={() => setBatchTask(undefined)}
            updated={markUpdated}
            refresh={
              can && batchTask.readinessId === readiness.data?.readiness_id
                ? markUpdated
                : undefined
            }
            refreshing={busy || recalculateQueued}
          />
        ))}
      <ErrorNotice error={openBatch.error} />
      {task && readiness.data && (
        <TopologyGapTask
          sourceReviewPath={navigation?.review}
          revisionId={readiness.data.cmdb_revision_id}
          items={task}
          assets={assets.data?.pages.flatMap((p) => p.items) || []}
          close={() => setTask(undefined)}
          refresh={() => {
            setTask(undefined);
            markUpdated();
          }}
          updated={markUpdated}
        />
      )}

      {!embedded && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <nav
            aria-label={w("场景位置", "Scenario breadcrumb")}
            className="flex items-center gap-2 text-sm"
          >
            <Link
              className="text-muted-foreground hover:text-foreground"
              to={navigation?.scenarios || "/kickoff/scenarios"}
            >
              {w("场景准备", "Scenarios")}
            </Link>
            <span className="text-muted-foreground">/</span>
            <span>Topology</span>
          </nav>
          <Button variant="outline" size="sm" asChild>
            <Link to={navigation?.review || "/kickoff/results"}>
              {navigation
                ? w("集中核查", "Engineering review")
                : w("识别工作区", "Recognition workspace")}
              <ArrowRight className="size-4" />
            </Link>
          </Button>
        </div>
      )}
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
                "仍有未入库的识别记录",
                "Recognition records remain outside CMDB",
              )}
            </p>
            <p className="mt-1 text-xs text-muted-foreground">
              {scenario.data?.input_summary?.pending_devices || 0}{" "}
              {w("台设备", "devices")} ·{" "}
              {scenario.data?.input_summary?.pending_connections || 0}{" "}
              {navigation
                ? w(
                    "条规划连接尚未完整入库，请返回集中核查查看入库结果。",
                    "planned connections are not fully committed. Review the engineering commit.",
                  )
                : w(
                    "条端接候选尚未入库；在识别工作区继续确认、采用或入库，不作为当前版本的已确认事实。",
                    "connection candidates remain uncommitted. Continue confirmation, adoption or commit in the recognition workspace; they are not confirmed facts in this revision.",
                  )}
            </p>
          </div>
          <Button variant="outline" size="sm" asChild>
            <Link to={navigation?.review || "/kickoff/results"}>
              {navigation
                ? w("查看规划入库结果", "Review engineering commit")
                : w("处理识别记录", "Review recognition records")}
              <ArrowRight />
            </Link>
          </Button>
        </div>
      )}
      {outdatedCheck && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4 text-sm"
        >
          <p>
            {w(
              "准备规则已更新；旧检查保留用于追溯，需要重新计算当前补录清单。",
              "Preparation rules changed. The previous check remains historical; recalculate the current input tasks.",
            )}
          </p>
          <Button size="sm" disabled={!can || busy} onClick={() => calculate()}>
            {w("按当前规则重新计算", "Recalculate with current rules")}
          </Button>
        </div>
      )}
      {changed && !busy && !recalculateQueued && (
        <div
          role="status"
          className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-primary/20 bg-primary/5 p-4 text-sm"
        >
          {w(
            "补录已保存，更新工程快照后可在 Topology 查看。",
            "Inputs saved. Refresh the engineering snapshot to see them in Topology.",
          )}
          {can && (
            <Button size="sm" onClick={() => calculate("refresh")}>
              {w("更新拓扑快照", "Refresh Topology snapshot")}
            </Button>
          )}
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
            onClick={() => calculate()}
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
            <Link to={navigation?.tasks || "/kickoff/tasks?type=preparation"}>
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
            {navigation
              ? w(
                  "当前项目还没有正式入库的工程设备。请在集中核查完成方案确认入库，再准备消费场景。",
                  "This project has no committed engineering devices. Confirm the plan in engineering review first.",
                )
              : w(
                  "当前项目还没有正式关联的设备。到识别工作区采用型号并审阅入库，之后这里会直接复用已有数据。",
                  "This project has no associated devices yet. Adopt models and commit reviewed candidates in the recognition workspace; preparation will reuse those facts.",
                )}
          </p>
          <Button className="mt-4" asChild>
            <Link to={navigation?.review || "/kickoff/results"}>
              {navigation
                ? w("返回规划核查与入库", "Review and commit engineering plan")
                : w("继续处理识别结果", "Continue with recognized results")}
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
          <div className="space-y-2 rounded-lg border bg-muted/20 p-4">
            <p className="text-sm font-medium">
              {w(
                "规划输入与能力边界",
                "Planning inputs and capability boundaries",
              )}
            </p>
            <p className="text-sm text-muted-foreground">
              {w(
                "已登记的来源端接可用于规划拓扑；型号模板独立提供预期端口能力。实际网卡、物理笼位和分拆映射等待 Fabric/Provision 实施证据，不计为当前人工补录任务。资料明确提供的规划技术和速率继续保留。",
                "Registered source connections support planned topology; model templates separately provide expected port capabilities. NIC, cage and breakout mappings await Fabric/Provision implementation evidence and are not manual preparation tasks. Source-declared planned technology and speeds remain preserved.",
              )}
            </p>
            <Button variant="outline" size="sm" asChild>
              <Link
                to={`/topology?cmdb_revision=${readiness.data.cmdb_revision_id}`}
              >
                {w(
                  "查看已登记端接与型号能力",
                  "Inspect connections and model capabilities",
                )}
              </Link>
            </Button>
          </div>
          {chosen.includes("rack_detail") && (
            <details className="rounded-lg border px-4 py-3 text-sm">
              <summary className="cursor-pointer font-medium">
                {w("补充机房布局资料", "Supply room layout data")}
              </summary>
              <div className="mt-2 flex flex-wrap items-center justify-between gap-3">
                <p className="text-muted-foreground">
                  {w(
                    "已有规划坐标直接绘制。缺资料时使用示意布局，补充后再刷新当前版本。",
                    "Recorded coordinates drive the planned layout. A schematic remains available while layout data is collected.",
                  )}
                </p>
                <Button variant="outline" size="sm" asChild>
                  <Link to={navigation?.layout ?? "/kickoff/imports"}>
                    {navigation?.layout
                      ? w("编辑机房与资源", "Edit room resources")
                      : w("导入包含布局的资料", "Import layout source data")}
                  </Link>
                </Button>
              </div>
            </details>
          )}
          {unavailable.length > 0 && (
            <div className="rounded-lg border p-4 text-sm text-muted-foreground">
              {w(
                "消费或写入能力待交付，不属于人工补录：",
                "Consumer or write capability pending; no manual input required: ",
              )}
              {unavailable.map((item) => item.message).join(" · ")}
            </div>
          )}
          {[...groups].map(([code, items]) => (
            <details key={code} className="rounded-xl border bg-card p-4">
              <summary className="cursor-pointer text-sm font-medium">
                {label(code)}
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
                      "缺少容量仅影响精确机柜立面与 U 容量（R01/R04），不阻塞其他规划视图。未绑定的机柜可整组关联适用的已发布型号；已有型号保留原绑定并核对规格。",
                      "Missing capacity affects exact rack elevation and U capacity (R01/R04). Bind published configurations in groups for unbound racks; inspect existing bindings and specifications separately.",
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
              <Button
                className="mt-3"
                size="sm"
                disabled={isBatchGroup(code) && openBatch.isPending}
                onClick={() =>
                  isBatchGroup(code)
                    ? openBatch.mutate({ group: code })
                    : setTask(items)
                }
              >
                {isBatchGroup(code)
                  ? openBatch.isPending
                    ? w("正在读取缺口…", "Loading gaps…")
                    : code === "RACK_CONFIGURATION"
                      ? w("配置机柜", "Configure racks")
                      : label(code)
                  : `${w("处理这一组", "Complete this group")} · ${items.length}`}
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
                            ? code === "PLACEMENT_REVIEW"
                              ? w(
                                  "已预填柜号和 U 位",
                                  "Rack and U position prefilled",
                                )
                              : w("已有来源资料", "Source values available")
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
                        disabled={isBatchGroup(code) && openBatch.isPending}
                        onClick={() =>
                          isBatchGroup(code)
                            ? openBatch.mutate({
                                group: code,
                                initialItem: item.entity_ref,
                              })
                            : setTask([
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
          {!outdatedCheck && !groups.size && !issues.hasNextPage && (
            <div className="flex items-center gap-3 rounded-xl border p-5">
              <Check className="size-5 text-success" />
              <p className="text-sm">
                {w(
                  "当前准备检查未发现需要人工补录的项目事实；能力依赖另列，尚未发布。",
                  "No project facts require manual input under the current checks. Capability dependencies remain separate. This revision is not published.",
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
    </Shell>
  );
}
