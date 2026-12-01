import { useEffect, useState } from "react";
import { Link } from "@/routing";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowUpRight,
  CheckCircle2,
  ClipboardCheck,
  Loader2,
  ScanLine,
} from "lucide-react";
import { api, APIError, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { KickoffLayout } from "./Layout";
import { usePreparationTasks } from "./PreparationTasks";
import { newPlanningID } from "./interactive-api";
import { RackConfigurationGroup } from "./RackConfigurationGroup";
import { AdoptPlacementGroup } from "./AdoptPlacementGroup";
import { TopologyGapTask } from "./TopologyGapTask";

type S = components["schemas"];
type Gap = S["KickoffRuleResult"];
const allViews: S["KickoffTopologyPreparation"]["view_scope"] = [
  "global",
  "network_architecture",
  "physical_cabling",
  "link_tracing",
  "rack_detail",
];
const scenarioPath = { scenarioKey: "topology" } as const;
const currentRule = "topology-preparation-v7";

function issueGroup(issue: Gap) {
  if (
    issue.rule_id === "PLACEMENT_REQUIRED" &&
    issue.preparation_context?.input_state === "source_available"
  )
    return "PLACEMENT_REVIEW";
  return issue.rule_id === "RACK_GEOMETRY_REQUIRED" ||
    (issue.rule_id === "MODEL_REQUIRED" &&
      issue.preparation_context?.asset_type === "rack")
    ? "RACK_CONFIGURATION"
    : issue.rule_id.split(":")[0];
}

export function TopologyPreparation({
  navigation,
  committedInput,
  planningImportId,
  embedded = false,
}: {
  committedInput?: { import_id?: string; generation_id?: string };
  planningImportId?: string;
  navigation?: {
    review: string;
    tasks: string;
    input?: string;
  };
  embedded?: boolean;
} = {}) {
  const { i18n } = useTranslation();
  const content = (
    <TopologyGapCheck
      navigation={navigation}
      committedInput={committedInput}
      planningImportId={planningImportId}
    />
  );
  return embedded ? (
    content
  ) : (
    <KickoffLayout
      title={
        i18n.language.startsWith("zh") ? "拓扑准备" : "Topology preparation"
      }
      description=""
    >
      {content}
    </KickoffLayout>
  );
}

function TopologyGapCheck({
  navigation,
  committedInput,
  planningImportId,
}: {
  committedInput?: { import_id?: string; generation_id?: string };
  planningImportId?: string;
  navigation?: {
    review: string;
    tasks: string;
    input?: string;
  };
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const cache = useQueryClient();
  const project = scope.data?.project_id ?? undefined;
  const deployment = scope.data?.deployment_id || undefined;
  const canPrepare = !!scope.data?.permissions.includes(
    "kickoff.scenario.prepare",
  );
  const canWrite =
    canPrepare && !!scope.data?.permissions.includes("cmdb.assets.update");
  const interactive = !!navigation;
  const requestedImport = planningImportId ?? committedInput?.import_id;
  const generation = committedInput?.generation_id;
  const query = { project_id: project!, deployment_id: deployment };
  const key = ["kickoff", "topology-preparation", project, deployment];
  const inputKey = [...key, "input", requestedImport, generation];
  const [target, setTarget] = useState<{
    code: string;
    issues: Gap[];
    readinessId: string;
  }>();
  const [refreshRequested, setRefreshRequested] = useState(false);
  const input = useQuery({
    queryKey: inputKey,
    enabled: !!project && (!!requestedImport || (canPrepare && !generation)),
    retry: false,
    queryFn: async ({ signal }) => {
      if (requestedImport) {
        const job = unwrap(
          await api.GET("/kickoff/imports/{importId}", {
            signal,
            params: { path: { importId: requestedImport } },
          }),
        );
        let revision = job.versions.committed_cmdb_revision_id;
        if (job.state === "completed" && !revision && canPrepare) {
          const input = unwrap(
            await api.POST("/kickoff/scenario-input", {
              signal,
              params: { query, header: csrfHeaders() },
              body: generation
                ? { generation_id: generation }
                : { import_id: job.import_id },
            }),
          );
          revision = input.cmdb_revision_id;
        }
        return {
          importId: job.import_id,
          revision,
          state: job.state,
          counts: job.counts,
        };
      }
      const response = await api.POST("/kickoff/scenario-input", {
        signal,
        params: { query, header: csrfHeaders() },
        body: {},
      });
      if (!interactive && response.response.status === 422) {
        const imports = unwrap(
          await api.GET("/kickoff/imports", {
            signal,
            params: { query: { ...query, limit: 20 } },
          }),
        );
        const partial = imports.items.find(
          (job) =>
            job.state === "partially_committed" && job.counts.committed > 0,
        );
        if (partial)
          return {
            importId: partial.import_id,
            revision: partial.versions.committed_cmdb_revision_id,
            state: partial.state,
            counts: partial.counts,
          };
      }
      const saved = unwrap(response);
      return {
        importId: undefined,
        revision: saved.cmdb_revision_id,
        state: "completed",
        counts: undefined,
      };
    },
    refetchInterval: (q) =>
      q.state.data?.state === "committing" && interactive ? 3000 : false,
  });
  const importId = input.data?.importId ?? requestedImport;
  const review =
    navigation?.review ||
    (importId ? `/kickoff/results?task=${importId}` : "/kickoff/results");
  const requiresCommit =
    input.error instanceof APIError &&
    input.error.code === "SCENARIO_PLANNING_COMMIT_REQUIRED";
  const scenario = useQuery({
    queryKey: key,
    enabled: !!project,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}", {
          signal,
          params: { path: scenarioPath, query },
        }),
      ),
  });
  const readiness = useQuery({
    queryKey: [...key, "readiness", scenario.data?.readiness_id],
    enabled: !!scenario.data?.readiness_id,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}/readiness", {
          signal,
          params: {
            path: scenarioPath,
            query: {
              ...query,
              scenario_revision_id: scenario.data!.scenario_revision_id,
            },
          },
        }),
      ),
  });
  const report = readiness.data;
  const initialRevision = input.data?.revision;
  const partial =
    !interactive &&
    input.data?.state === "partially_committed" &&
    !!input.data.counts?.committed;
  const directMatch =
    !!report &&
    (report.cmdb_revision_id === initialRevision ||
      (partial &&
        !initialRevision &&
        !!importId &&
        report.source_revision_ids.includes(importId)) ||
      (!!initialRevision &&
        report.source_revision_ids.includes(initialRevision)) ||
      (!interactive && !importId && !initialRevision && requiresCommit));
  // A supplement creates a descendant snapshot. Verify lineage before reusing a
  // project-level report after the operator switches the selected plan.
  const lineage = useQuery({
    queryKey: [...inputKey, "lineage", report?.readiness_id, initialRevision],
    enabled:
      !!report &&
      !directMatch &&
      (!!initialRevision || (partial && !!importId)) &&
      report.source_revision_ids.length === 1,
    queryFn: async ({ signal }) => {
      let parent = report!.source_revision_ids[0];
      const visited = new Set<string>();
      while (parent && !visited.has(parent)) {
        if (
          parent === initialRevision ||
          (!initialRevision && partial && parent === importId)
        )
          return true;
        visited.add(parent);
        const response = await api.GET("/cmdb/revisions/{revisionId}", {
          signal,
          params: { path: { revisionId: parent } },
        });
        if (response.response.status === 404) return false;
        const revision = unwrap(response).data;
        parent =
          revision.source_revision_ids.length === 1
            ? revision.source_revision_ids[0]
            : "";
      }
      return false;
    },
  });
  const checked = directMatch || lineage.data ? report : undefined;
  const current =
    checked &&
    (checked.rule_revision === currentRule ||
      (checked.rule_revision === "topology-preparation-v6" &&
        checked.unknown_count === 0))
      ? checked
      : undefined;
  const revision = checked?.cmdb_revision_id ?? initialRevision;
  const issues = useInfiniteQuery({
    queryKey: [...key, "issues", current?.readiness_id],
    enabled:
      !!current &&
      (current.unknown_count > 0 ||
        current.blocking_count > 0 ||
        current.warning_count > 0),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}/readiness/results", {
          signal,
          params: {
            path: scenarioPath,
            query: {
              ...query,
              readiness_id: current!.readiness_id,
              cursor: pageParam,
              limit: 200,
            },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const tasks = usePreparationTasks();
  const latest = tasks.data?.pages[0].items[0];
  const workerActive = latest && ["queued", "running"].includes(latest.state);
  useEffect(() => {
    if (latest?.state !== "succeeded") return;
    void cache.invalidateQueries({
      queryKey: ["kickoff", "topology-preparation", project, deployment],
    });
    void cache.invalidateQueries({
      predicate: ({ queryKey: [kind, , owner, p, d] }) =>
        kind === "topology-source" &&
        owner === scope.data?.tenant_id &&
        p === project &&
        (d ?? undefined) === deployment,
    });
  }, [
    latest?.task_id,
    latest?.state,
    cache,
    project,
    deployment,
    scope.data?.tenant_id,
  ]);
  const prepare = useMutation({
    mutationFn: async (refresh: boolean) =>
      unwrap(
        await api.POST("/kickoff/scenarios/{scenarioKey}/preparation-tasks", {
          params: {
            path: scenarioPath,
            query,
            header: { ...csrfHeaders(), "Idempotency-Key": newPlanningID() },
          },
          body: {
            view_scope: allViews,
            ...(refresh && current
              ? { refresh_readiness_id: current.readiness_id }
              : {
                  ...(interactive
                    ? { generation_id: generation }
                    : { import_id: importId }),
                  use_committed_input: true,
                }),
          },
        }),
      ),
    onSuccess: () => {
      setRefreshRequested(false);
      void tasks.refetch();
    },
  });
  const waitingForWorker =
    prepare.data && (!latest || latest.task_id < prepare.data.task_id);
  const busy = prepare.isPending || !!workerActive || !!waitingForWorker;
  const markUpdated = () => {
    setRefreshRequested(true);
    void cache.invalidateQueries({ queryKey: ["cmdb"] });
    if (canPrepare && !busy) prepare.mutate(true);
  };
  const activeTarget =
    target?.readinessId === current?.readiness_id ? target : undefined;
  const sourcePending =
    !interactive && !importId && requiresCommit
      ? (scenario.data?.input_summary?.pending_devices || 0) +
        (scenario.data?.input_summary?.pending_connections || 0)
      : 0;
  const remaining =
    !interactive && input.data?.counts
      ? Math.max(
          0,
          (input.data.counts.total ?? 0) -
            input.data.counts.committed -
            input.data.counts.skipped,
        )
      : sourcePending;
  const hasInput =
    !!initialRevision || partial || (!interactive && !importId && !!checked);
  const lacksCommit =
    !hasInput &&
    (requiresCommit ||
      (input.isSuccess && input.data.state !== "completed") ||
      (interactive && !!generation && !importId));
  const relatedFailure =
    latest?.state === "failed" &&
    ((!!latest.cmdb_revision_id &&
      (latest.cmdb_revision_id === initialRevision ||
        latest.cmdb_revision_id === revision)) ||
      latest.task_id === prepare.data?.task_id);
  const groups = new Map<string, Gap[]>();
  const grouped = new Set<string>();
  for (const item of issues.data?.pages.flatMap((p) => p.items) ?? []) {
    if (item.preparation_context?.input_state === "contract_unavailable")
      continue;
    const code = issueGroup(item);
    const objectKey = `${code}:${item.entity_ref}`;
    if (grouped.has(objectKey)) continue;
    grouped.add(objectKey);
    const entries = groups.get(code);
    if (entries) entries.push(item);
    else groups.set(code, [item]);
  }
  const actionByRule: Record<string, [string, string, string]> = {
    RACK_CONFIGURATION: [
      w("缺机柜配置或柜高", "Rack configuration or height missing"),
      w("影响精确机柜立面", "Affects exact rack elevation"),
      w("配置机柜", "Configure racks"),
    ],
    RACK_GEOMETRY_CONFLICT: [
      w("机柜几何不一致", "Conflicting rack geometry"),
      w("影响精确机柜立面", "Affects exact rack elevation"),
      w("核对配置", "Review configuration"),
    ],
    PLACEMENT_REVIEW: [
      w("已有落位，待确认", "Placement ready for review"),
      w("可采用已识别的柜号和 U 位", "Use recognized rack and U positions"),
      w("确认落位", "Confirm placements"),
    ],
    PLACEMENT_REQUIRED: [
      w("缺设备落位", "Device placements missing"),
      w("影响机柜空间与设备定位", "Affects rack and device location"),
      w("补录落位", "Complete placements"),
    ],
    MODEL_REQUIRED: [
      w("缺型号配置", "Model configuration missing"),
      w("影响设备结构展示", "Affects device structure"),
      w("关联型号", "Bind models"),
    ],
    NETWORK_ROLE_UNKNOWN: [
      w("缺网络设备角色", "Network roles missing"),
      w("影响网络架构分组", "Affects network grouping"),
      w("确认角色", "Confirm roles"),
    ],
    PORTS_REQUIRED: [
      w("缺已确认端口", "Confirmed ports missing"),
      w("影响物理布线与链路追踪", "Affects cabling and tracing"),
      w("核对端口", "Review ports"),
    ],
    SOURCE_RECORDS_PENDING: [
      w("已确认资料待入库", "Confirmed sources await commit"),
      w(
        "完成当前批次写入后重新计算",
        "Recalculate after committing the current batch",
      ),
      w("查看入库结果", "Review commit"),
    ],
    SOURCE_RECORDS_OUTSIDE_REVISION: [
      w("固定版本缺少已入库记录", "Committed records missing from revision"),
      w(
        "核对入库结果与固定版本",
        "Compare the commit with the pinned revision",
      ),
      w("查看入库结果", "Review commit"),
    ],
    SOURCE_ENDPOINTS_UNRESOLVED: [
      w("外联对端待确认", "Remote endpoints need review"),
      w("影响物理线缆双端与链路路径", "Affects cabling and path endpoints"),
      w("核对原资料", "Review source"),
    ],
    SOURCE_ASSEMBLY_PENDING: [
      w("整柜装配待采用", "Rack assembly awaits adoption"),
      w("影响柜内设备展示", "Affects in-rack devices"),
      w("核对原资料", "Review source"),
    ],
    REVISION_MEMBER_MISSING: [
      w("固定版本缺少对象", "Object absent from pinned revision"),
      w("影响核查范围", "Affects the checked scope"),
      w("查看入库结果", "Review commit"),
    ],
  };
  const sourceAction = (code: string) =>
    code.startsWith("SOURCE_") || code === "REVISION_MEMBER_MISSING";
  const isSetupGap = (code: string) =>
    [
      "RACK_CONFIGURATION",
      "RACK_GEOMETRY_CONFLICT",
      "PLACEMENT_REQUIRED",
      "PLACEMENT_REVIEW",
      "MODEL_REQUIRED",
      "NETWORK_ROLE_UNKNOWN",
    ].includes(code);
  const error =
    (requiresCommit ? undefined : input.error) ||
    scenario.error ||
    readiness.error ||
    lineage.error ||
    issues.error ||
    prepare.error ||
    tasks.error;
  const loading =
    (input.isFetching && !input.data) ||
    scenario.isPending ||
    (readiness.isFetching && !report) ||
    lineage.isFetching;
  const pendingReport =
    !!current && current.unknown_count > 0 && issues.isPending;
  const displayedCount = current?.unknown_count ?? 0;
  const topology = revision ? `/topology?cmdb_revision=${revision}` : undefined;
  return (
    <>
      {activeTarget?.code === "RACK_CONFIGURATION" && (
        <RackConfigurationGroup
          key={activeTarget.readinessId}
          items={activeTarget.issues}
          close={() => setTarget(undefined)}
          updated={markUpdated}
          refresh={canPrepare ? markUpdated : undefined}
          refreshing={busy || refreshRequested}
        />
      )}
      {activeTarget &&
        ["PLACEMENT_REVIEW", "PLACEMENT_REQUIRED"].includes(
          activeTarget.code,
        ) && (
          <AdoptPlacementGroup
            key={activeTarget.readinessId}
            review={activeTarget.code === "PLACEMENT_REVIEW"}
            items={activeTarget.issues}
            close={() => setTarget(undefined)}
            updated={markUpdated}
          />
        )}
      {activeTarget &&
        ![
          "RACK_CONFIGURATION",
          "PLACEMENT_REVIEW",
          "PLACEMENT_REQUIRED",
        ].includes(activeTarget.code) &&
        current && (
          <TopologyGapTask
            items={activeTarget.issues}
            assets={[]}
            revisionId={current.cmdb_revision_id}
            close={() => setTarget(undefined)}
            refresh={markUpdated}
            updated={markUpdated}
          />
        )}
      <section className="overflow-hidden rounded-xl border bg-card">
        <div className="flex flex-wrap items-center justify-between gap-4 border-b px-5 py-4">
          <div>
            <h2 className="font-semibold">
              {w("拓扑准备", "Topology preparation")}
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {w(
                "对照已入库规划，核查位置、机柜与网络端接。",
                "Check locations, racks and connections against the committed plan.",
              )}
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            {(!current || refreshRequested || busy) && (
              <Button
                variant={topology ? "outline" : "default"}
                onClick={() => prepare.mutate(refreshRequested)}
                disabled={
                  !canPrepare ||
                  !hasInput ||
                  loading ||
                  busy ||
                  (!!error && !prepare.error)
                }
              >
                {busy ? <Loader2 className="animate-spin" /> : <ScanLine />}
                {busy
                  ? w("计算中", "Calculating")
                  : refreshRequested
                    ? w("更新拓扑版本", "Refresh topology revision")
                    : w("计算差额", "Calculate gaps")}
              </Button>
            )}
            {topology && (
              <Button asChild>
                <Link to={topology}>
                  {w("打开拓扑", "Open topology")}
                  <ArrowUpRight />
                </Link>
              </Button>
            )}
          </div>
        </div>
        <div aria-live="polite">
          {!!error && (
            <div className="px-5 py-4">
              <ErrorNotice error={error} />
            </div>
          )}
          {relatedFailure && !busy && (
            <div className="flex flex-wrap items-center justify-between gap-2 px-5 py-4 text-sm">
              <p className="text-destructive">
                {latest.failure?.message ||
                  w("本次差额计算未完成", "Gap calculation failed")}
              </p>
              <Button variant="outline" size="sm" asChild>
                <Link
                  to={navigation?.tasks ?? "/kickoff/tasks?type=preparation"}
                >
                  {w("查看任务", "View task")}
                </Link>
              </Button>
            </div>
          )}
          {refreshRequested && !busy && (
            <p className="px-5 py-3 text-sm text-muted-foreground">
              {w(
                "补录已保存，请重新计算以更新拓扑版本。",
                "Inputs saved. Recalculate to refresh the topology revision.",
              )}
            </p>
          )}
          {loading || pendingReport ? (
            <p className="px-5 py-6 text-sm text-muted-foreground">
              {w(
                "正在读取当前工程版本…",
                "Reading the current engineering revision…",
              )}
            </p>
          ) : busy ? (
            <p className="px-5 py-6 text-sm text-muted-foreground">
              {w(
                "正在后台核查差额，可离开此页。",
                "Gap calculation continues in the background.",
              )}
            </p>
          ) : lacksCommit && !checked && !partial ? (
            <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-5">
              <p className="text-sm">
                {remaining > 0
                  ? w(
                      `本批仍有 ${remaining} 项待入库。`,
                      `${remaining} items in this batch remain uncommitted.`,
                    )
                  : w(
                      "完成入库后即可查看规划拓扑。",
                      "Open planning topology once the import is committed.",
                    )}
              </p>
              <Button variant="outline" size="sm" asChild>
                <Link to={review}>{w("查看入库结果", "Review commit")}</Link>
              </Button>
            </div>
          ) : current && checked && !error && !displayedCount ? (
            <div className="flex items-start gap-3 px-5 py-5">
              <CheckCircle2 className="mt-0.5 size-5 text-success" />
              <div>
                <p className="text-sm font-medium">
                  {partial
                    ? w("已入库范围无需补录", "No gaps in the committed scope")
                    : w("已入库 · 无需补录", "Committed · No gaps")}
                </p>
                {partial && remaining > 0 && (
                  <Link
                    to={review}
                    className="mt-1 inline-block text-sm text-primary"
                  >
                    {w(
                      `查看剩余 ${remaining} 项`,
                      `Review ${remaining} remaining items`,
                    )}
                  </Link>
                )}
              </div>
            </div>
          ) : current && displayedCount > 0 ? (
            <>
              <div className="flex flex-wrap justify-between gap-2 border-b px-5 py-3 text-sm">
                <span>
                  {w(
                    `差额检查 · ${displayedCount} 项`,
                    `Gap check · ${displayedCount} items`,
                  )}
                </span>
                {partial && remaining > 0 && (
                  <Link to={review} className="text-primary">
                    {w(
                      `查看仍待入库的 ${remaining} 项`,
                      `Review ${remaining} uncommitted items`,
                    )}
                  </Link>
                )}
              </div>
              <ul className="divide-y">
                {[...groups].map(([code, items]) => {
                  const first = items[0];
                  const [title, effect, action] = actionByRule[code] ?? [
                    first.message,
                    "",
                    w("核对详情", "Review details"),
                  ];
                  const affected = items
                    .slice(0, 3)
                    .map((i) => i.preparation_context?.display_name)
                    .filter(Boolean)
                    .join("、");
                  const resolution = interactive
                    ? isSetupGap(code)
                      ? navigation?.input
                      : review
                    : code === "REVISION_MEMBER_MISSING"
                      ? review
                      : undefined;
                  return (
                    <li
                      key={code}
                      className="flex flex-wrap items-center justify-between gap-3 px-5 py-4"
                    >
                      <div className="min-w-0">
                        <p className="text-sm font-medium">
                          {title}{" "}
                          <span className="ml-2 text-xs font-normal text-muted-foreground">
                            {w(
                              `已加载 ${items.length} 个对象`,
                              `${items.length} loaded`,
                            )}
                          </span>
                        </p>
                        <p className="mt-1 text-xs text-muted-foreground">
                          {[effect, affected].filter(Boolean).join(" · ")}
                        </p>
                      </div>
                      {resolution ? (
                        <Button size="sm" variant="outline" asChild>
                          <Link to={resolution}>
                            {isSetupGap(code)
                              ? w("核对工程输入", "Review engineering inputs")
                              : w("查看入库结果", "Review commit")}
                            <ArrowUpRight />
                          </Link>
                        </Button>
                      ) : (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={!sourceAction(code) && !canWrite}
                          onClick={() =>
                            setTarget({
                              code,
                              issues: items,
                              readinessId: current.readiness_id,
                            })
                          }
                        >
                          {action}
                        </Button>
                      )}
                    </li>
                  );
                })}
              </ul>
              {issues.hasNextPage && (
                <div className="border-t px-5 py-3">
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={issues.isFetchingNextPage}
                    onClick={() => void issues.fetchNextPage()}
                  >
                    {w("加载更多差额", "Load more gaps")}
                  </Button>
                </div>
              )}
            </>
          ) : (
            !error && (
              <div className="flex items-start gap-3 px-5 py-5">
                <ClipboardCheck className="mt-0.5 size-5 text-muted-foreground" />
                <div>
                  <p className="text-sm font-medium">
                    {partial
                      ? w(
                          "部分入库 · 待计算差额",
                          "Partially committed · Check pending",
                        )
                      : hasInput
                        ? w("已入库 · 待计算差额", "Committed · Check pending")
                        : w(
                            "暂无可核查的入库版本",
                            "No committed revision to check",
                          )}
                  </p>
                  {hasInput && (
                    <p className="mt-1 text-sm text-muted-foreground">
                      {checked
                        ? w(
                            "可按当前规则重新计算。",
                            "Recalculate with the current rules.",
                          )
                        : w(
                            "可先查看规划拓扑，也可以核查是否还有缺项。",
                            "Open the topology or check for outstanding gaps.",
                          )}
                    </p>
                  )}
                </div>
              </div>
            )
          )}
        </div>
      </section>
    </>
  );
}
