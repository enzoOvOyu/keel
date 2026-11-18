import "./i18n";
import "../cmdb/i18n";
import "./dashboard.css";
import { useState } from "react";
import { useIsFetching, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link, Navigate, useParams, useSearchParams } from "@/routing";
import { api, unwrap } from "@keel/api-client/index";
import {
  ArrowRight,
  ArrowUpRight,
  Layers3,
  Sparkles,
  Network,
  Server,
  Activity,
  Folder,
  Plus,
  Search,
  RefreshCw,
  CircleAlert,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { useSession } from "../auth/session";
import { ProjectForm, ProjectSettings } from "./Projects";
import { useCan } from "../auth/session";
import { Input } from "@keel/ui/components/input";
import {
  Sheet,
  SheetContent,
  SheetTrigger,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import type { components } from "@keel/api-client/schema";
import { useCockpit } from "./cockpit-data";
import {
  ActionRow,
  EngineeringActivity,
  EngineeringBatches,
  EngineeringOutputs,
} from "./CockpitPanels";

type Project = components["schemas"]["EngineeringProject"];
const stages = [
  { key: "kickoff", zh: "智能开局", en: "Engineering kickoff", Icon: Sparkles },
  {
    key: "fabric",
    zh: "网络实施",
    en: "Network implementation",
    Icon: Network,
  },
  { key: "provision", zh: "装机交付", en: "Provision & deliver", Icon: Server },
  { key: "operations", zh: "持续运维", en: "Operations", Icon: Activity },
] as const;
function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
function ProjectState({ status }: { status: Project["status"] }) {
  const { t } = useTranslation();
  return (
    <Badge variant="secondary" className="gap-1.5 font-normal">
      <span
        className={`size-1.5 rounded-full ${status === "active" ? "bg-primary" : "bg-muted-foreground/50"}`}
      />
      {t("p2." + status, { defaultValue: status })}
    </Badge>
  );
}
export function ProjectLanding() {
  const { projectId } = useParams();
  const [params] = useSearchParams();
  const next = new URLSearchParams(window.location.search);
  if (params.has("tab") && params.get("tab") !== "overview")
    next.set("project_settings", "1");
  next.delete("tab");
  return (
    <Navigate
      to={`/projects/${projectId}/overview${next.size ? `?${next}` : ""}`}
      replace
    />
  );
}

function ProjectDrawer({ selected }: { selected?: Project }) {
  const w = useWords();
  const can = useCan();
  const { session } = useSession();
  const [params, setParams] = useSearchParams();
  const [open, setOpen] = useState(params.has("project_settings"));
  const [creating, setCreating] = useState(false);
  const [settings, setSettings] = useState(params.has("project_settings"));
  const [q, setQ] = useState("");
  const [cursor, setCursor] = useState<string>();
  const [history, setHistory] = useState<(string | undefined)[]>([]);
  const projects = useQuery({
    queryKey: ["project", "drawer", session?.user.user_id, q, cursor],
    enabled: open && !creating && !settings,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/projects", {
          signal,
          params: { query: { q, limit: 8, sort: "updated_desc", cursor } },
        }),
      ),
    staleTime: 30000,
  });
  return (
    <>
      <Sheet
        open={open}
        onOpenChange={(value) => {
          setOpen(value);
          if (!value) {
            setCreating(false);
            setSettings(false);
            if (params.has("project_settings"))
              setParams(
                (p) => {
                  const next = new URLSearchParams(p);
                  next.delete("project_settings");
                  return next;
                },
                { replace: true },
              );
          }
        }}
      >
        <SheetTrigger asChild>
          <Button variant="outline">
            <Folder className="size-4" />
            {w("项目", "Projects")}
          </Button>
        </SheetTrigger>
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {creating
                ? w("创建项目", "Create project")
                : settings
                  ? w("项目设置", "Project settings")
                  : w("项目", "Projects")}
            </SheetTitle>
            <SheetDescription>
              {settings
                ? selected?.name
                : creating
                  ? w(
                      "填写基本信息即可开始工程。",
                      "Start with the essential project details.",
                    )
                  : w(
                      "切换工程范围，或开始一个新项目。",
                      "Switch your engineering scope or start a new project.",
                    )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-5 p-6 pt-2">
            {settings && selected ? (
              <>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setSettings(false)}
                >
                  {w("返回项目", "Back to projects")}
                </Button>
                <ProjectSettings project={selected} />
              </>
            ) : creating ? (
              <>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setCreating(false)}
                >
                  {w("返回项目", "Back to projects")}
                </Button>
                <ProjectForm
                  close={() => {
                    setCreating(false);
                    setOpen(false);
                  }}
                />
              </>
            ) : (
              <>
                <div className="flex gap-2">
                  <div className="relative min-w-0 flex-1">
                    <Search className="absolute left-3 top-3 size-4 text-muted-foreground" />
                    <Input
                      className="pl-9"
                      value={q}
                      aria-label={w("搜索项目", "Search projects")}
                      placeholder={w(
                        "搜索名称、编码或客户…",
                        "Search name, code or customer…",
                      )}
                      onChange={(e) => {
                        setQ(e.target.value);
                        setCursor(undefined);
                        setHistory([]);
                      }}
                    />
                  </div>
                  {can("project.create") && (
                    <Button onClick={() => setCreating(true)}>
                      <Plus className="size-4" />
                      {w("创建", "Create")}
                    </Button>
                  )}
                </div>
                <ErrorNotice
                  error={projects.error}
                  retry={() => void projects.refetch()}
                />
                {projects.isPending ? (
                  <Skeleton className="h-64" />
                ) : projects.data?.items.length ? (
                  <div className="divide-y rounded-xl border">
                    {projects.data.items.map((project) => (
                      <Link
                        key={project.project_id}
                        to={`/projects/${project.project_id}/overview`}
                        onClick={() => setOpen(false)}
                        className={`group flex items-center gap-3 px-4 py-4 transition-colors hover:bg-primary/5 ${selected?.project_id === project.project_id ? "bg-primary/5" : ""}`}
                      >
                        <span className="dashboard-module-icon shrink-0">
                          <Layers3 className="size-4" />
                        </span>
                        <div className="min-w-0 flex-1">
                          <p className="truncate text-sm font-medium group-hover:text-primary">
                            {project.name}
                          </p>
                          <p className="mt-1 truncate text-xs text-muted-foreground">
                            {project.customer_name || project.code} ·{" "}
                            {project.owner_name}
                          </p>
                        </div>
                        <ProjectState status={project.status} />
                        <ArrowUpRight className="size-3.5 shrink-0 text-muted-foreground" />
                      </Link>
                    ))}
                  </div>
                ) : (
                  <p className="py-8 text-center text-sm text-muted-foreground">
                    {w("没有匹配的项目", "No matching projects")}
                  </p>
                )}
                {(history.length > 0 || projects.data?.has_more) && (
                  <div className="flex justify-end gap-2">
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={!history.length}
                      onClick={() => {
                        setCursor(history[history.length - 1]);
                        setHistory((h) => h.slice(0, -1));
                      }}
                    >
                      {w("上一页", "Previous")}
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={!projects.data?.has_more}
                      onClick={() => {
                        setHistory((h) => [...h, cursor]);
                        setCursor(projects.data?.next_cursor || undefined);
                      }}
                    >
                      {w("下一页", "Next")}
                    </Button>
                  </div>
                )}
                {selected && (
                  <div className="border-t pt-4">
                    <Button
                      variant="ghost"
                      asChild
                      className="w-full justify-between"
                    >
                      <button type="button" onClick={() => setSettings(true)}>
                        {w("当前项目设置", "Current project settings")}
                        <ArrowUpRight className="size-4" />
                      </button>
                    </Button>
                  </div>
                )}
              </>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
export function EngineeringHome() {
  const w = useWords();
  const { session } = useSession();
  const [params] = useSearchParams();
  const selected = params.get("project_id");
  const query = useQuery({
    queryKey: ["engineering-home", session?.user.user_id, "recent-project"],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/projects", {
          signal,
          params: {
            query: { limit: 1, sort: "updated_desc", membership: "all" },
          },
        }),
      ),
    enabled: !selected,
    staleTime: 30000,
    retry: false,
  });
  const projectId = selected || query.data?.items[0]?.project_id;
  if (!projectId)
    return (
      <div className="engineering-dashboard space-y-6">
        <h1 className="text-[28px] font-semibold">
          {w("工程驾驶舱", "Engineering cockpit")}
        </h1>
        {query.isPending ? (
          <Skeleton className="h-64 rounded-xl" />
        ) : query.error ? (
          <ErrorNotice error={query.error} retry={() => void query.refetch()} />
        ) : (
          <div className="dashboard-module py-16 text-center">
            <Layers3 className="mx-auto mb-4 size-9 text-primary" />
            <h2>{w("准备开始第一个工程", "Ready for your first project")}</h2>
            <div className="mt-6">
              <ProjectDrawer />
            </div>
          </div>
        )}
      </div>
    );
  return <Navigate to={`/projects/${projectId}/overview`} replace />;
}

export function ProjectDashboard() {
  const { projectId } = useParams();
  const [params] = useSearchParams();
  return (
    <ProjectCockpit
      key={`${projectId}:${params.get("deployment_id") || ""}`}
      projectId={projectId!}
      deployment={params.get("deployment_id") || undefined}
    />
  );
}
type Snapshot = ReturnType<typeof useCockpit>;
type Words = ReturnType<typeof useWords>;
type NextAction = { label: string; href: string; detail: string };

const topologyPreparationPath = (planId?: string) =>
  planId
    ? `/kickoff/interactive?plan=${planId}&step=scenarios`
    : "/kickoff/scenarios/topology";

function kickoffNext(data: Snapshot, w: Words): NextAction {
  const { plan, mode, planning, planImport, imports } = data;
  if (mode.error)
    return {
      label: w("打开工程开局", "Open kickoff"),
      href: "/kickoff",
      detail: w("开局状态暂不可用", "Kickoff status unavailable"),
    };
  if (mode.data?.mode === "interactive_engineering") {
    if (!plan)
      return {
        label: w("打开工程输入", "Open engineering inputs"),
        href: "/kickoff/interactive",
        detail: plansState(data, w),
      };
    const href = `/kickoff/interactive?plan=${plan.plan_id}`;
    if (
      planImport.data?.state === "completed" &&
      planImport.data.counts.committed > 0
    )
      return {
        label: w("准备消费场景", "Prepare scenarios"),
        href: topologyPreparationPath(plan.plan_id),
        detail: w("规划已写入 CMDB", "Plan committed to CMDB"),
      };
    if (plan.proposal)
      return {
        label: w("查看规划", "Review the plan"),
        href,
        detail: plan.input.display_name,
      };
    return {
      label: plan.latest_generation_id
        ? w("查看规划生成", "Open plan generation")
        : w("继续工程输入", "Continue engineering inputs"),
      href,
      detail: plan.input.display_name,
    };
  }

  const latest = imports.data?.items[0];
  if (!latest)
    return {
      label:
        mode.data?.mode === "source_import"
          ? w("打开资料导入", "Open source import")
          : w("选择开局方式", "Choose kickoff mode"),
      href:
        mode.data?.mode === "source_import" ? "/kickoff/imports" : "/kickoff",
      detail: imports.error
        ? w("识别状态暂不可用", "Recognition status unavailable")
        : w("工程输入尚待确认", "Engineering inputs awaiting confirmation"),
    };
  const href = `/kickoff/results/${latest.import_id}`;
  switch (latest.state) {
    case "failed":
    case "quarantined":
      return {
        label: w("查看资料处理异常", "Review source issue"),
        href: href + "?view=processing",
        detail: latest.display_name,
      };
    case "awaiting_review":
      return {
        label: w("核对识别结果", "Review recognized data"),
        href,
        detail: latest.display_name,
      };
    case "partially_committed":
      return {
        label: w("检查入库结果", "Review commit results"),
        href,
        detail: latest.display_name,
      };
    case "completed":
      return {
        label: w("准备消费场景", "Prepare scenarios"),
        href: topologyPreparationPath(),
        detail: planning.data?.cmdb_revision_id
          ? w("规划快照已可查看", "Planning snapshot available")
          : latest.display_name,
      };
    case "uploaded":
    case "cancelled":
      return {
        label: w("继续处理资料", "Continue processing sources"),
        href: href + "?view=processing",
        detail: latest.display_name,
      };
    default:
      return {
        label: w("查看处理进度", "View processing progress"),
        href,
        detail: latest.display_name,
      };
  }
}

function plansState(data: Snapshot, w: Words) {
  return data.plans.error
    ? w("规划状态暂不可用", "Plan status unavailable")
    : w("尚无工程规划", "No engineering plan yet");
}

function ProjectCockpit({
  projectId,
  deployment,
}: {
  projectId: string;
  deployment?: string;
}) {
  const w = useWords();
  const data = useCockpit(projectId, deployment);
  const cache = useQueryClient();
  const fetching = useIsFetching({ queryKey: data.scope }) > 0;
  const { project, overview, network, fabricInput, deliveries, batches, can } =
    data;

  if (project.isPending)
    return (
      <div className="space-y-5">
        <Skeleton className="h-12 w-64" />
        <Skeleton className="h-72 rounded-xl" />
        <Skeleton className="h-52 rounded-xl" />
      </div>
    );
  if (!project.data)
    return (
      <ErrorNotice error={project.error} retry={() => void project.refetch()} />
    );

  const pinned = data.topologyContext.data;
  const delivery = pinned?.fabric_delivery ?? deliveries.data?.items[0];
  const progress = network.data;
  const plannedRevision = pinned?.cmdb_revision.revision_id;
  const networkRelease = fabricInput.data?.items.some(
    (r) => r.release_type === "network_input",
  );
  const started = !!(
    progress?.network_implementing || progress?.network_complete
  );
  const readyForFabric = !!(delivery || started || networkRelease);
  const waitingForMode = can("kickoff.import.read") && data.mode.isPending;
  const nextKickoff =
    can("kickoff.import.read") && !waitingForMode
      ? kickoffNext(data, w)
      : undefined;
  const actualTopology =
    delivery && can("topology.read") && can("cmdb.assets.read")
      ? `/topology/global?${new URLSearchParams({
          stage: "network_implementation",
          revision: delivery.cmdb_revision.revision_id,
          fabric_delivery_id: delivery.delivery_id,
        })}`
      : undefined;
  const planningTopology = plannedRevision
    ? `/topology/global?${new URLSearchParams({ stage: "planning", revision: plannedRevision })}`
    : undefined;
  const networkBatch = batches.data?.items.find(
    (task) => task.caller_module === "fabric",
  );
  const networkAction: NextAction | undefined = can("fabric.read")
    ? {
        label: delivery
          ? w("查看网络交付", "View network delivery")
          : networkBatch
            ? w("查看配置与回采", "Review configuration results")
            : started
              ? w("继续网络实施", "Continue implementation")
              : w("核查实施设备", "Review planned devices"),
        href: delivery
          ? actualTopology || "/fabric/workbench/results"
          : networkBatch
            ? "/fabric/workbench/results"
            : started
              ? "/fabric/workbench/plan"
              : "/fabric/devices",
        detail: delivery
          ? w(
              `本次交付覆盖 ${delivery.asset_ids.length.toLocaleString()} 台设备`,
              `${delivery.asset_ids.length.toLocaleString()} devices in this delivery`,
            )
          : progress?.network_implementing
            ? w(
                `${progress.network_implementing.toLocaleString()} 台设备实施中`,
                `${progress.network_implementing.toLocaleString()} devices in implementation`,
              )
            : networkRelease
              ? w("已发布网络实施输入", "Network input release available")
              : w("核对规划设备与地址", "Review planned devices and addresses"),
      }
    : undefined;
  const current = readyForFabric && can("fabric.read") ? "fabric" : "kickoff";
  const next = current === "fabric" ? networkAction : nextKickoff;
  const latestImport = data.plan
    ? data.planImport.data
    : data.imports.data?.items[0];
  const aiLabel = data.plan?.proposal?.knowledge_evidence_refs?.length
    ? w("规划已引用工程知识", "Plan grounded in engineering knowledge")
    : latestImport?.ai_state
      ? {
          available: w("AI 识别可用", "AI recognition available"),
          partial: w("部分识别使用 AI", "AI used for part of recognition"),
          unavailable: w("AI 识别不可用", "AI recognition unavailable"),
          disabled: w("规则识别", "Rule-based recognition"),
        }[latestImport.ai_state]
      : undefined;
  const attention = latestImport?.review_summary?.attention ?? 0;
  const pending =
    latestImport && attention > 0 && latestImport.state !== "completed"
      ? {
          label: w(
            `${attention.toLocaleString()} 条记录待判断`,
            `${attention.toLocaleString()} records need a decision`,
          ),
          href: `/kickoff/results/${latestImport.import_id}?view=records&lane=attention`,
        }
      : undefined;
  const failedImport =
    latestImport && ["failed", "quarantined"].includes(latestImport.state)
      ? {
          label: w("资料处理异常", "Source processing issue"),
          href: `/kickoff/results/${latestImport.import_id}?view=processing`,
        }
      : undefined;
  const failedBatches =
    batches.data?.items.filter(
      (task) =>
        task.dispatch_state === "failed" ||
        task.runtime?.status === "failed" ||
        (task.runtime?.failed_count ?? 0) > 0,
    ) ?? [];
  const stageStates = {
    kickoff: plannedRevision
      ? w("规划快照可查看", "Planning snapshot available")
      : latestImport?.counts.committed
        ? w("已有规划事实入库", "Planning facts committed")
        : data.plan?.proposal
          ? w("方案已生成", "Proposal generated")
          : nextKickoff?.detail ||
            w("等待开局信息", "Awaiting kickoff details"),
    fabric: delivery
      ? w("已登记网络交付", "Network delivery recorded")
      : started
        ? w("设备已进入网络实施", "Network implementation started")
        : networkRelease
          ? w("实施输入已发布", "Implementation inputs published")
          : fabricInput.error || network.error
            ? w("实施状态暂不可用", "Implementation status unavailable")
            : w("等待实施输入", "Awaiting implementation inputs"),
    provision: w("待接入", "Awaiting integration"),
    operations: w("待接入", "Awaiting integration"),
  };

  return (
    <div className="engineering-dashboard space-y-6">
      <header className="dashboard-enter flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="text-3xl font-semibold tracking-tight">
            {w("工程驾驶舱", "Engineering cockpit")}
          </h1>
          <div className="mt-2 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            <span className="font-medium">{project.data.name}</span>
            <ProjectState status={project.data.status} />
            {deployment && <span>{w("当前部署", "Selected deployment")}</span>}
          </div>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="ghost"
            size="icon"
            aria-label={w("刷新驾驶舱", "Refresh cockpit")}
            title={w("刷新驾驶舱", "Refresh cockpit")}
            disabled={fetching}
            onClick={() =>
              void cache.refetchQueries({
                queryKey: data.scope,
                type: "active",
              })
            }
          >
            <RefreshCw
              className={
                fetching ? "dashboard-refresh animate-spin" : undefined
              }
            />
          </Button>
          <ProjectDrawer selected={project.data} />
        </div>
      </header>
      <ErrorNotice
        error={overview.error}
        retry={() => void overview.refetch()}
      />
      <section
        className="dashboard-command dashboard-enter"
        aria-label={w("工程阶段", "Engineering stages")}
      >
        <div className="dashboard-command-main">
          <div className="min-w-0">
            <p className="dashboard-command-label">
              {w("当前工程行动", "Current engineering action")}
            </p>
            <h2 className="mt-2 text-2xl font-semibold tracking-tight sm:text-3xl">
              {next?.label ||
                (overview.isPending || waitingForMode
                  ? w("正在读取工程状态", "Loading engineering status")
                  : w("工程交付进度", "Engineering delivery progress"))}
            </h2>
            {(next?.detail || aiLabel) && (
              <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
                {next?.detail && (
                  <span className="break-words dashboard-command-muted">
                    {next.detail}
                  </span>
                )}
                {aiLabel && (
                  <span className="dashboard-ai">
                    <Sparkles className="size-3.5" />
                    {aiLabel}
                  </span>
                )}
              </div>
            )}
          </div>
          {next && (
            <Button variant="secondary" asChild className="dashboard-primary">
              <Link to={next.href}>
                {w("打开工作区", "Open workspace")}
                <ArrowRight />
              </Link>
            </Button>
          )}
        </div>
        <ol className="dashboard-rail">
          {stages.map(({ key, zh, en, Icon }) => {
            const action =
              key === "kickoff"
                ? nextKickoff
                : key === "fabric"
                  ? networkAction
                  : undefined;
            const future = key === "provision" || key === "operations";
            const active = !!next && key === current;
            const body = (
              <>
                <span className="dashboard-rail-node">
                  <Icon className="size-[17px]" />
                </span>
                <span className="min-w-0">
                  <span className="block text-sm font-semibold">
                    {w(zh, en)}
                  </span>
                  <span className="dashboard-command-muted mt-1 block text-xs break-words">
                    {stageStates[key]}
                  </span>
                </span>
                {action && (
                  <ArrowUpRight className="ml-auto size-3.5 shrink-0" />
                )}
              </>
            );
            return (
              <li key={key} data-active={active} data-future={future}>
                {action && !active ? (
                  <Link className="dashboard-rail-step" to={action.href}>
                    {body}
                  </Link>
                ) : (
                  <div
                    className="dashboard-rail-step"
                    aria-current={active ? "step" : undefined}
                  >
                    {body}
                  </div>
                )}
              </li>
            );
          })}
        </ol>
      </section>
      <div className="dashboard-content dashboard-enter">
        <div className="min-w-0 space-y-5">
          <EngineeringOutputs
            data={data}
            planningTopology={planningTopology}
            actualTopology={actualTopology}
            delivery={delivery}
            w={w}
          />
          {can("autojobs.execution.read") && (
            <EngineeringBatches query={batches} w={w} />
          )}
        </div>
        <aside className="min-w-0 space-y-5">
          <section className="dashboard-panel">
            <h2 className="dashboard-panel-title">
              <CircleAlert />
              {w("待处理", "Needs attention")}
            </h2>
            {failedImport || pending || failedBatches.length > 0 ? (
              <ul className="mt-3 divide-y">
                {[failedImport, pending]
                  .flatMap((item) => (item ? [item] : []))
                  .map((item) => (
                    <li key={item.href}>
                      <ActionRow href={item.href} label={item.label} />
                    </li>
                  ))}
                {failedBatches.map((task) => (
                  <li key={task.batch_id}>
                    <ActionRow
                      href={`/flows/jobs/${task.batch_id}`}
                      label={task.name}
                      detail={
                        task.runtime?.failed_count
                          ? w(
                              `${task.runtime.failed_count} 个目标执行失败`,
                              `${task.runtime.failed_count} failed targets`,
                            )
                          : w("任务出现异常", "Task needs review")
                      }
                    />
                  </li>
                ))}
              </ul>
            ) : (
              <p className="mt-3 text-sm text-muted-foreground">
                {data.imports.error || data.planImport.error || batches.error
                  ? w(
                      "部分待处理信息暂不可用",
                      "Some attention items are unavailable",
                    )
                  : fetching && !latestImport && !batches.data
                    ? w("正在读取工程记录", "Loading engineering records")
                    : w(
                        "近期记录暂无待处理事项",
                        "No actions in recent records",
                      )}
              </p>
            )}
          </section>
          <EngineeringActivity overview={overview} w={w} />
        </aside>
      </div>
    </div>
  );
}
