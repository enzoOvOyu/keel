import { TopologyGapTask } from "./TopologyGapTask";
import { useState } from "react";
import { Link } from "react-router-dom";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowRight, Check, Layers3, Loader2, ScanLine } from "lucide-react";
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
  const prepare = useMutation({
    mutationFn: async () => {
      let current = scenario.data!;
      const targets: S["CmdbAsset"][] = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/cmdb/assets", {
            params: { query: { project_id: project!, limit: 200, cursor } },
          }),
        );
        targets.push(...page.items);
        cursor = page.next_cursor || undefined;
      } while (cursor);
      if (!targets.length)
        throw Error(
          w(
            "请先将识别并确认的设备关联到当前项目。",
            "First associate the reviewed devices with this project.",
          ),
        );
      const ids = targets.map((a) => a.asset_id);
      for (let n = 0; n < ids.length; n += 200) {
        current = unwrap(
          await api.PATCH("/kickoff/scenarios/{scenarioKey}", {
            params: {
              path: { scenarioKey: "topology" },
              query,
              header: {
                ...csrfHeaders(),
                "Idempotency-Key": crypto.randomUUID(),
              },
            },
            body: {
              expected_revision: current.revision,
              preparation: {
                scenario_key: "topology",
                asset_ids: ids.slice(n, n + 200),
                view_scope:
                  chosen as S["KickoffTopologyPreparation"]["view_scope"],
              },
            },
          }),
        );
      }
      const pinned = unwrap(
        await api.POST("/cmdb/revisions", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            project_id: project!,
            deployment_id: deployment,
            asset_ids: ids,
            source_revision_ids: [current.scenario_revision_id],
            valid_at: new Date().toISOString(),
          },
        }),
      );
      return unwrap(
        await api.POST("/kickoff/scenarios/{scenarioKey}/validate", {
          params: {
            path: { scenarioKey: "topology" },
            query,
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            expected_revision: current.revision,
            cmdb_revision_id: pinned.data.cmdb_revision.revision_id,
          },
        }),
      );
    },
    onSuccess: () => setChanged(false),
    onSettled: () => {
      void cache.invalidateQueries({ queryKey: key });
    },
  });
  const names = new Map(
    assets.data?.pages
      .flatMap((p) => p.items)
      .map((a) => [a.asset_id, a.display_name]),
  );
  const groups = new Map<string, S["KickoffRuleResult"][]>();
  for (const issue of issues.data?.pages.flatMap((p) => p.items) || []) {
    groups.set(issue.rule_id, [...(groups.get(issue.rule_id) || []), issue]);
  }
  const label = (code: string) =>
    ({
      MODEL_REQUIRED: w("关联型号配置", "Associate model configurations"),
      PLACEMENT_REQUIRED: w("补充机柜落位", "Complete rack placements"),
      RACK_GEOMETRY_REQUIRED: w(
        "补充机柜型号几何",
        "Complete rack model geometry",
      ),
      NETWORK_ROLE_UNKNOWN: w("确认网络角色", "Confirm network roles"),
      PORTS_REQUIRED: w("补充端口结构", "Complete port structures"),
      REVISION_MEMBER_MISSING: w("更新工程范围", "Update engineering scope"),
    })[code] || w("需要工程判断", "Engineering decision needed");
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
    <div className="space-y-6">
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

      <nav className="flex items-center gap-2 text-sm text-muted-foreground">
        <Link to="/kickoff">{w("工程开局", "Kickoff")}</Link>
        <span>/</span>
        <span>{w("场景准备", "Scenario preparation")}</span>
        <span>/</span>
        <span className="text-foreground">Topology</span>
      </nav>
      <div className="flex items-start justify-between gap-4">
        <div>
          <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
            <Layers3 className="size-4" />
            Topology · Planning
          </div>
          <h1 className="text-2xl font-semibold">
            {w("让拓扑数据就绪", "Prepare topology data")}
          </h1>
          <p className="mt-2 text-sm text-muted-foreground">
            {w(
              "复用已入库信息和型号，只处理选定视图真正缺少的内容。",
              "Reuse recorded information and models. Focus on what your selected views still need.",
            )}
          </p>
        </div>
        <Button variant="outline" asChild>
          <Link to="/kickoff/results">
            {w("识别工作区", "Recognition workspace")}
            <ArrowRight />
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
          <Button
            size="sm"
            onClick={() => prepare.mutate()}
            disabled={prepare.isPending}
          >
            {w("更新补录清单", "Refresh remaining inputs")}
          </Button>
        </div>
      )}
      <section className="rounded-xl border bg-card p-5">
        <h2 className="text-sm font-semibold">
          {w("本次准备哪些视图", "Views to prepare")}
        </h2>
        <div className="mt-4 flex flex-wrap gap-x-6 gap-y-3">
          {views.map(([id, zh, en]) => (
            <label key={id} className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={chosen.includes(id)}
                disabled={prepare.isPending}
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
              prepare.isPending ||
              !assets.data?.pages[0].items.length
            }
            onClick={() => prepare.mutate()}
          >
            {prepare.isPending ? (
              <Loader2 className="animate-spin" />
            ) : (
              <ScanLine />
            )}
            {prepare.isPending
              ? w("正在整理差额", "Calculating gaps")
              : w("计算需要补充的信息", "Find missing information")}
          </Button>
        </div>
      </section>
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
            <Badge variant="secondary">
              {readiness.data.gap_summary
                ? (readiness.data.gap_summary.missing || 0) +
                  (readiness.data.gap_summary.conflict || 0)
                : readiness.data.blocking_count}{" "}
              {w("项需补充或判断", "inputs or decisions")}
            </Badge>
            <Badge variant="outline">
              {(readiness.data.gap_summary?.source_available || 0) +
                (readiness.data.gap_summary?.template_available || 0)}{" "}
              {w("项已有资料可采用", "inputs available to adopt")}
            </Badge>
            {!!readiness.data.gap_summary?.contract_unavailable && (
              <Badge variant="outline">
                {readiness.data.gap_summary.contract_unavailable}{" "}
                {w("项能力边界", "capability boundaries")}
              </Badge>
            )}
            <span className="text-xs text-muted-foreground">
              {new Date(readiness.data.calculated_at).toLocaleString()}
            </span>
          </div>
          {[...groups].map(([code, items]) => (
            <details key={code} className="rounded-xl border bg-card p-4">
              <summary className="cursor-pointer text-sm font-medium">
                {label(code)}{" "}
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
              <p className="mt-3 text-xs text-muted-foreground">
                {w(
                  "影响对象与检查依据；进入已有工程页面补齐后，重新计算差额。",
                  "Affected objects and check details. Complete the input in the existing engineering page, then recalculate gaps.",
                )}
              </p>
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
                        setTask(items.filter((x) => x.rule_id === item.rule_id))
                      }
                    >
                      {w("在此处理", "Resolve here")}
                      <ArrowRight />
                    </Button>
                  </div>
                ))}
              </div>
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
    </div>
  );
}
