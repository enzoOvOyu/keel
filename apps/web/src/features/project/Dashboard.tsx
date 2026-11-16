import "./i18n";
import "../cmdb/i18n";
import "./dashboard.css";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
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
  Database,
  Workflow,
  Clock3,
  Folder,
  Plus,
  Search,
  RefreshCw,
  CircleCheck,
  Cable,
  Box,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice, DateValue } from "../admin/common";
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
function ProjectCockpit({
  projectId,
  deployment,
}: {
  projectId: string;
  deployment?: string;
}) {
  const w = useWords();
  const { t } = useTranslation();
  const { session } = useSession();
  const headers = { "X-Project-ID": projectId };
  const scope = [
    "engineering-cockpit",
    session?.user.user_id,
    projectId,
    deployment,
  ];
  const project = useQuery({
    queryKey: [...scope, "project"],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/projects/{project_id}", {
          signal,
          params: { path: { project_id: projectId } },
        }),
      ),
    retry: false,
  });
  const overview = useQuery({
    queryKey: [...scope, "delivery"],
    enabled: !!project.data,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/projects/{project_id}/delivery-overview", {
          signal,
          params: {
            path: { project_id: projectId },
            query: { deployment_id: deployment },
          },
        }),
      ),
    staleTime: 30000,
    retry: false,
  });
  const permissions = overview.data?.context.permissions;
  const can = (permission: string) => !!permissions?.includes(permission);
  const inventory = useQuery({
    queryKey: [...scope, "inventory"],
    enabled: can("cmdb.assets.read"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/overview", {
          signal,
          headers,
          params: {
            query: { project_id: projectId, deployment_id: deployment },
          },
        }),
      ),
    staleTime: 30000,
    retry: false,
  });
  const networkProgress = useQuery({
    queryKey: [...scope, "network-progress"],
    enabled: can("cmdb.assets.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/projects/{projectId}/delivery-progress", {
          signal,
          headers,
          params: { path: { projectId }, query: { deployment_id: deployment } },
        })
        .then(unwrap),
    staleTime: 10000,
    refetchInterval: 10000,
    retry: false,
  });
  const imports = useQuery({
    queryKey: [...scope, "imports"],
    enabled: can("kickoff.import.read"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/imports", {
          signal,
          headers,
          params: {
            query: {
              project_id: projectId,
              deployment_id: deployment,
              limit: 1,
            },
          },
        }),
      ),
    staleTime: 30000,
    retry: false,
  });
  const mode = useQuery({
    queryKey: [...scope, "mode"],
    enabled: can("kickoff.import.read"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/mode", { signal, params: { header: headers } }),
      ),
    staleTime: 30000,
    retry: false,
  });
  const planning = useQuery({
    queryKey: [...scope, "interactive-plan"],
    enabled:
      can("kickoff.import.read") &&
      mode.data?.mode === "interactive_engineering",
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/plans", {
          signal,
          headers: deployment ? { "X-Deployment-ID": deployment } : undefined,
          params: { header: headers, query: { limit: 1 } },
        }),
      ),
    staleTime: 30000,
    retry: false,
  });
  const executions = useQuery({
    queryKey: [...scope, "executions"],
    enabled: can("flows.read"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/executions", {
          signal,
          headers,
          params: { query: { limit: 3 } },
        }),
      ),
    staleTime: 30000,
    retry: false,
  });
  const number = (n: number) => n.toLocaleString();
  const latest = imports.data?.items[0];
  const plan = planning.data?.items[0];
  const p = project.data;
  const to = (path: string) =>
    `/projects/${projectId}${path}${deployment ? `${path.includes("?") ? "&" : "?"}deployment_id=${deployment}` : ""}`;
  const moduleStatus = (key: string) =>
    overview.data?.modules.find((m) => m.source_module === key)?.status;
  const statusLabel = (key: string) => {
    const state = moduleStatus(key);
    return state && state !== "UNKNOWN"
      ? t("p2.source." + state, { defaultValue: state })
      : w("进度待接入", "Progress not connected");
  };
  const activityNames: Record<string, [string, string]> = {
    "cmdb.revision.capture": ["保存工程事实版本", "Engineering facts captured"],
    "kickoff.review_task_run": [
      "执行候选处理任务",
      "Candidate processing task",
    ],
    "kickoff.review_task_create": [
      "创建候选处理任务",
      "Candidate task created",
    ],
    "kickoff.planning_select": [
      "确认工程规划方案",
      "Engineering proposal selected",
    ],
    "kickoff.planning_generate": ["生成工程规划", "Engineering plan generated"],
    "kickoff.import.create": ["导入工程资料", "Engineering sources imported"],
    "kickoff.commit": ["提交工程事实入库", "Engineering facts committed"],
  };
  const activity = (overview.data?.recent_activity.slice(0, 6) || []).reduce<
    Array<{ event: components["schemas"]["DeliveryActivity"]; count: number }>
  >((groups, event) => {
    const previous = groups[groups.length - 1];
    if (
      previous &&
      previous.event.action === event.action &&
      previous.event.actor_name === event.actor_name
    )
      previous.count += 1;
    else groups.push({ event, count: 1 });
    return groups;
  }, []);
  const refresh = () => {
    for (const q of [
      project,
      overview,
      inventory,
      imports,
      mode,
      planning,
      executions,
    ])
      if (q.data || q.error) void q.refetch();
  };
  if (project.isPending)
    return (
      <div className="space-y-5">
        <Skeleton className="h-12 w-64" />
        <Skeleton className="h-64 rounded-xl" />
        <Skeleton className="h-80 rounded-xl" />
      </div>
    );
  if (!p)
    return (
      <ErrorNotice error={project.error} retry={() => void project.refetch()} />
    );
  return (
    <div className="engineering-dashboard space-y-6">
      <header className="dashboard-enter flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="mb-2 text-xs font-medium tracking-widest text-primary">
            KEEL / ENGINEERING
          </p>
          <h1 className="text-[28px] font-semibold tracking-tight">
            {w("工程驾驶舱", "Engineering cockpit")}
          </h1>
          <div className="mt-2 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
            <span>{p.name}</span>
            <ProjectState status={p.status} />
            {deployment && (
              <span className="text-xs">
                {w("当前部署范围", "Selected deployment")}
              </span>
            )}
          </div>
        </div>
        <div className="flex items-center gap-2">
          <Button
            variant="ghost"
            size="icon"
            aria-label={w("刷新驾驶舱", "Refresh cockpit")}
            onClick={refresh}
          >
            <RefreshCw
              className={`size-4 ${overview.isFetching ? "animate-spin" : ""}`}
            />
          </Button>
          <ProjectDrawer selected={p} />
        </div>
      </header>
      <ErrorNotice
        error={overview.error}
        retry={() => void overview.refetch()}
      />
      <section
        className="dashboard-stage-board dashboard-enter"
        aria-label={w("工程阶段", "Engineering stages")}
      >
        {stages.map(({ key, zh, en, Icon }, i) => {
          const first = i === 0;
          return (
            <div
              key={key}
              className={`dashboard-stage ${first ? "dashboard-stage-current" : ""}`}
            >
              <div className="mb-5 flex items-center justify-between">
                <span className="dashboard-stage-icon">
                  <Icon className="size-5" />
                </span>
                <span className="font-mono text-xs opacity-40">0{i + 1}</span>
              </div>
              <h2 className="text-base font-semibold">{w(zh, en)}</h2>
              <div className="mt-2 min-h-10 text-xs leading-5 opacity-70">
                {first
                  ? mode.data?.mode === "source_import"
                    ? w("智能资料开局", "Intelligent source import")
                    : mode.data?.mode === "interactive_engineering"
                      ? w("交互式工程开局", "Interactive engineering")
                      : w("选择开局方式", "Choose how to begin")
                  : i === 1
                    ? w(
                        "接口 · 网络配置 · 现场实施",
                        "Interfaces · configuration · implementation",
                      )
                    : i === 2
                      ? w(
                          "硬件 · 系统 · 实际发现",
                          "Hardware · systems · discovery",
                        )
                      : w(
                          "运行反馈 · 持续富化",
                          "Operational feedback · enrichment",
                        )}
              </div>
              {first ? (
                <Button
                  asChild
                  size="sm"
                  className="mt-4 w-full border border-white/15 bg-white/10 text-sidebar-foreground hover:bg-white/20"
                >
                  <Link to={to("/kickoff")}>
                    {w("进入开局", "Open kickoff")}
                    <ArrowRight className="ml-auto size-3.5" />
                  </Link>
                </Button>
              ) : (
                <div className="mt-4 flex h-8 items-center gap-2 text-xs text-muted-foreground">
                  <Clock3 className="size-3.5" />
                  {w("尚未开放", "Coming later")}
                </div>
              )}
            </div>
          );
        })}
      </section>
      <div className="dashboard-enter grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_280px] 2xl:grid-cols-[minmax(0,1fr)_340px]">
        <div className="space-y-5">
          <div className="flex items-center justify-between">
            <h2 className="text-lg font-semibold">
              {w("工程工作台", "Engineering workspace")}
            </h2>
            <span className="text-xs text-muted-foreground">
              {deployment
                ? w("当前部署", "Selected deployment")
                : w("项目范围", "Project scope")}
            </span>
          </div>
          <div className="dashboard-foundation">
            <div className="flex items-center gap-3">
              <span className="dashboard-module-icon">
                <Database className="size-5" />
              </span>
              <div>
                <h3 className="font-semibold">
                  {w("工程事实底座", "Engineering inventory")}
                </h3>
                <p className="mt-1 text-xs text-muted-foreground">CMDB</p>
              </div>
              <Button asChild variant="ghost" size="sm" className="ml-auto">
                <Link to={to("/cmdb/overview")}>
                  {w("查看资产", "Open inventory")}
                  <ArrowUpRight className="size-4" />
                </Link>
              </Button>
            </div>
            <ErrorNotice
              error={inventory.error}
              retry={() => void inventory.refetch()}
            />
            <div className="mt-6 grid grid-cols-2 gap-x-5 gap-y-6 sm:grid-cols-4">
              {[
                [
                  w("登记资产", "Registered assets"),
                  inventory.data?.total_assets,
                ],
                [
                  w("设备与设施", "Equipment & facilities"),
                  inventory.data?.equipment_assets,
                ],
                [w("线缆", "Cables"), inventory.data?.cable_assets],
                [
                  w("资产类型", "Asset types"),
                  inventory.data?.type_counts.length,
                ],
              ].map(([label, count]) => (
                <div key={String(label)}>
                  <p className="text-xs text-muted-foreground">{label}</p>
                  {inventory.isFetching && !inventory.data ? (
                    <Skeleton className="mt-2 h-8 w-16" />
                  ) : (
                    <p className="mt-2 text-3xl font-semibold tabular-nums tracking-tight">
                      {typeof count === "number" ? number(count) : "—"}
                    </p>
                  )}
                </div>
              ))}
            </div>
            {inventory.data && (
              <div
                className="mt-6 flex h-1.5 overflow-hidden rounded-full bg-muted"
                aria-hidden="true"
              >
                {inventory.data.type_counts.map((item, i) => (
                  <div
                    key={item.asset_type}
                    style={{
                      width: `${inventory.data!.total_assets ? (item.count / inventory.data!.total_assets) * 100 : 0}%`,
                      background: `var(--chart-${(i % 6) + 1})`,
                    }}
                  />
                ))}
              </div>
            )}
            {inventory.data && (
              <div className="mt-3 flex flex-wrap gap-x-5 gap-y-2">
                {inventory.data.type_counts.map((item, i) => (
                  <Link
                    key={item.asset_type}
                    to={to(
                      `/cmdb/assets?asset_type=${encodeURIComponent(item.asset_type)}`,
                    )}
                    className="inline-flex items-center gap-2 text-xs text-muted-foreground hover:text-primary"
                  >
                    <span
                      className="size-1.5 rounded-full"
                      style={{ background: `var(--chart-${(i % 6) + 1})` }}
                    />
                    {t("cm." + item.asset_type, {
                      defaultValue:
                        item.asset_type === "cable"
                          ? w("线缆", "Cable")
                          : item.asset_type,
                    })}
                    <span className="font-medium tabular-nums text-foreground">
                      {number(item.count)}
                    </span>
                  </Link>
                ))}
              </div>
            )}
          </div>
          <div className="grid items-start gap-4 xl:grid-cols-2">
            <section className="dashboard-module">
              <div className="mb-5 flex items-center gap-3">
                <span className="dashboard-module-icon">
                  <Sparkles className="size-5" />
                </span>
                <h3 className="font-semibold">
                  {w("智能开局", "AI engineering kickoff")}
                </h3>
                <ArrowUpRight className="ml-auto size-4 text-muted-foreground" />
              </div>
              <ErrorNotice
                error={imports.error || mode.error || planning.error}
              />
              {plan ? (
                <>
                  <div className="mb-3 flex items-center gap-2">
                    {plan.input.equipment_profiles.map((profile) => (
                      <Badge
                        key={profile}
                        variant="secondary"
                        className="uppercase"
                      >
                        {profile}
                      </Badge>
                    ))}
                    <span className="text-xs text-muted-foreground">
                      {plan.proposal
                        ? w("方案已生成", "Proposal generated")
                        : w("规划草稿", "Planning draft")}
                    </span>
                  </div>
                  <p className="truncate text-sm font-medium">
                    {plan.input.display_name}
                  </p>
                  <div className="mt-5 grid grid-cols-3 gap-3">
                    {[
                      [
                        w("需求设备", "Requested devices"),
                        plan.input.device_groups.reduce(
                          (n, g) => n + g.quantity,
                          0,
                        ),
                      ],
                      [
                        w("设备组", "Device groups"),
                        plan.input.device_groups.length,
                      ],
                      [
                        w("机柜资源", "Rack resources"),
                        plan.input.resources.length,
                      ],
                    ].map(([label, n]) => (
                      <div key={String(label)}>
                        <p className="text-2xl font-semibold tabular-nums">
                          {number(Number(n))}
                        </p>
                        <p className="mt-1 text-xs text-muted-foreground">
                          {label}
                        </p>
                      </div>
                    ))}
                  </div>
                  <Button
                    asChild
                    variant="outline"
                    size="sm"
                    className="mt-5 w-full"
                  >
                    <Link to={to(`/kickoff/interactive?plan=${plan.plan_id}`)}>
                      {w("继续工程规划", "Continue engineering plan")}
                      <ArrowRight className="ml-auto size-4" />
                    </Link>
                  </Button>
                </>
              ) : latest ? (
                <>
                  <p className="truncate text-sm font-medium">
                    {latest.display_name}
                  </p>
                  <p className="mt-2 text-xs text-muted-foreground">
                    {(
                      {
                        uploaded: w("待开始", "Ready to start"),
                        scanning: w("扫描中", "Scanning"),
                        inspecting: w("结构识别中", "Inspecting"),
                        extracting: w("识别中", "Extracting"),
                        normalizing: w("标准化中", "Normalizing"),
                        awaiting_review: w(
                          "识别完成 · 待入库",
                          "Recognized · not committed",
                        ),
                        committing: w("入库中", "Committing"),
                        partially_committed: w(
                          "部分入库",
                          "Partially committed",
                        ),
                        completed: w("任务完成", "Task completed"),
                        failed: w("处理失败", "Failed"),
                        cancelled: w("已取消", "Cancelled"),
                        quarantined: w("已隔离", "Quarantined"),
                      } as Record<string, string>
                    )[latest.state] || w("处理中", "Processing")}
                  </p>
                  <div className="mt-5 grid grid-cols-2 gap-4">
                    <div>
                      <p className="text-2xl font-semibold tabular-nums">
                        {number(latest.counts.processed)}
                      </p>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {w("已处理记录", "Processed records")}
                      </p>
                    </div>
                    <div>
                      <p className="text-2xl font-semibold tabular-nums">
                        {latest.review_summary?.attention === undefined
                          ? "—"
                          : number(latest.review_summary.attention)}
                      </p>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {w("需要判断", "Needs a decision")}
                      </p>
                    </div>
                  </div>
                  <Button
                    asChild
                    variant="outline"
                    size="sm"
                    className="mt-5 w-full"
                  >
                    <Link to={to(`/kickoff/results/${latest.import_id}`)}>
                      {w("继续处理", "Continue review")}
                      <ArrowRight className="ml-auto size-4" />
                    </Link>
                  </Button>
                </>
              ) : (
                <>
                  <p className="text-sm text-muted-foreground">
                    {mode.data?.mode === "interactive_engineering"
                      ? w(
                          "从工程方案生成规划与端接。",
                          "Build plans and connections from engineering inputs.",
                        )
                      : w(
                          "识别资料，处理真正需要判断的内容。",
                          "Recognize source data. Review the decisions that matter.",
                        )}
                  </p>
                  <Button
                    asChild
                    variant="outline"
                    size="sm"
                    className="mt-7 w-full"
                  >
                    <Link to={to("/kickoff")}>
                      {w("打开开局工作台", "Open kickoff")}
                      <ArrowRight className="ml-auto size-4" />
                    </Link>
                  </Button>
                </>
              )}
            </section>
            <section className="dashboard-module">
              <div className="mb-5 flex items-center gap-3">
                <span className="dashboard-module-icon">
                  <Network className="size-5" />
                </span>
                <h3 className="font-semibold">Topology</h3>
                <span className="ml-auto text-xs text-muted-foreground">
                  {moduleStatus("topology") &&
                  moduleStatus("topology") !== "UNKNOWN"
                    ? statusLabel("topology")
                    : w("五个工程视图", "Five engineering views")}
                </span>
              </div>
              <div className="dashboard-view-index grid-cols-2">
                {[
                  { zh: "全局拓扑", en: "Global", to: "global", Icon: Box },
                  {
                    zh: "网络架构",
                    en: "Network",
                    to: "fabric",
                    Icon: Network,
                  },
                  { zh: "物理布线", en: "Cabling", to: "cabling", Icon: Cable },
                  { zh: "链路追踪", en: "Trace", to: "trace", Icon: Activity },
                  { zh: "机柜视图", en: "Racks", to: "racks", Icon: Server },
                ].map((v) => (
                  <Link
                    key={v.to}
                    to={to(`/topology/${v.to}`)}
                    className="group flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm transition-colors hover:bg-primary/5 hover:text-primary"
                  >
                    <v.Icon className="size-4 text-muted-foreground group-hover:text-primary" />
                    <span>{w(v.zh, v.en)}</span>
                    <ArrowUpRight className="ml-auto size-3.5 text-muted-foreground" />
                  </Link>
                ))}
              </div>
            </section>
          </div>
          <section className="dashboard-module">
            <div className="mb-5 flex items-center justify-between">
              <h3 className="font-semibold">Fabric</h3>
              <Button asChild size="sm" variant="ghost">
                <Link to={to("/fabric")}>
                  {w("设备实施", "Device implementation")}
                  <ArrowUpRight className="size-4" />
                </Link>
              </Button>
            </div>
            <ErrorNotice error={networkProgress.error} />
            {networkProgress.data ? (
              <div className="grid grid-cols-3 gap-5">
                {[
                  [w("规划中", "Planning"), networkProgress.data.planning],
                  [
                    w("网络实施中", "Implementing"),
                    networkProgress.data.network_implementing,
                  ],
                  [
                    w("网络实施完成", "Implemented"),
                    networkProgress.data.network_complete,
                  ],
                ].map(([label, count]) => (
                  <div key={String(label)}>
                    <p className="text-2xl font-semibold tabular-nums">
                      {count}
                    </p>
                    <p className="mt-2 text-xs text-muted-foreground">
                      {label}
                    </p>
                  </div>
                ))}
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">
                {w("暂无可用实施进度", "Implementation progress unavailable")}
              </p>
            )}
          </section>
          <section className="dashboard-module">
            <div className="mb-5 flex items-center justify-between gap-3">
              <div className="flex items-center gap-3">
                <span className="dashboard-module-icon">
                  <Workflow className="size-5" />
                </span>
                <div>
                  <h3 className="font-semibold">
                    {w("自动化执行", "Automation")}
                  </h3>
                  <p className="mt-1 text-xs text-muted-foreground">Flows</p>
                </div>
              </div>
              <Button asChild size="sm" variant="ghost">
                <Link to={to("/flows/executions")}>
                  {w("执行记录", "Executions")}
                  <ArrowUpRight className="size-4" />
                </Link>
              </Button>
            </div>
            <ErrorNotice
              error={executions.error}
              retry={() => void executions.refetch()}
            />
            {executions.data?.items.length ? (
              <div className="divide-y">
                {executions.data.items.map((e) => (
                  <Link
                    key={e.keel_execution_id}
                    to={to(`/flows/executions/${e.keel_execution_id}`)}
                    className="flex items-center gap-3 py-3 text-sm hover:text-primary"
                  >
                    <Workflow className="size-4 shrink-0 text-muted-foreground" />
                    <span className="min-w-0 flex-1 truncate font-medium">
                      {e.task_key}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {
                        (
                          {
                            queued: w("排队中", "Queued"),
                            running: w("执行中", "Running"),
                            paused: w("已暂停", "Paused"),
                            success: w("执行成功", "Succeeded"),
                            failed: w("执行失败", "Failed"),
                            cancelled: w("已取消", "Cancelled"),
                            warning: w("有提醒", "Warning"),
                            unknown: w("状态未知", "Unknown"),
                          } as Record<string, string>
                        )[e.status]
                      }
                    </span>
                    <ArrowUpRight className="size-3.5" />
                  </Link>
                ))}
              </div>
            ) : (
              <div className="flex flex-wrap items-center justify-between gap-4 rounded-lg bg-muted/35 px-4 py-5">
                <p className="text-sm text-muted-foreground">
                  {can("flows.read")
                    ? executions.isPending
                      ? w("读取执行记录…", "Loading executions…")
                      : w("暂无执行记录", "No executions yet")
                    : w(
                        "当前权限未开放执行记录",
                        "Execution access is unavailable",
                      )}
                </p>
                <Button asChild size="sm" variant="outline">
                  <Link to={to("/flows")}>
                    {w("进入 Flows", "Open Flows")}
                    <ArrowRight className="size-3.5" />
                  </Link>
                </Button>
              </div>
            )}
          </section>
        </div>
        <aside className="space-y-5">
          <section className="dashboard-module">
            <div className="mb-5 flex items-center gap-2">
              <CircleCheck className="size-4 text-primary" />
              <h2>{w("待处理", "Needs attention")}</h2>
            </div>
            {overview.data?.blockers.length ? (
              overview.data.blockers.map((b) => (
                <div key={b.code} className="border-b py-3 last:border-0">
                  <p className="text-sm">{b.reason}</p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {b.source_module}
                  </p>
                </div>
              ))
            ) : (
              <div className="py-3">
                <p className="text-sm text-muted-foreground">
                  {overview.isPending
                    ? w("读取待处理事项…", "Loading attention items…")
                    : overview.error
                      ? w("待处理事项暂不可用", "Attention items unavailable")
                      : w("暂无已登记的阻塞事项", "No recorded blockers")}
                </p>
                <p className="mt-2 text-xs leading-5 text-muted-foreground">
                  {w(
                    "各工作区保留自己的核对与确认。",
                    "Review and confirmation remain in each workspace.",
                  )}
                </p>
              </div>
            )}
          </section>
          <section className="dashboard-module">
            <div className="mb-5 flex items-center justify-between">
              <h2>{w("工程动态", "Engineering activity")}</h2>
              <Clock3 className="size-4 text-muted-foreground" />
            </div>
            {overview.data?.recent_activity.length ? (
              <ol className="dashboard-timeline">
                {activity.map(({ event: a, count }) => (
                  <li key={a.event_id}>
                    <p className="text-sm leading-5">
                      {activityNames[a.action]
                        ? w(...activityNames[a.action])
                        : t("p2.activityLabels." + a.action, {
                            defaultValue: a.action,
                          })}
                    </p>
                    {count > 1 && (
                      <span className="mt-1 inline-block rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">
                        {w("近期", "Recent")} × {count}
                      </span>
                    )}
                    <p className="mt-1 text-xs text-muted-foreground">
                      {a.actor_name}
                    </p>
                    <div className="mt-1 text-xs text-muted-foreground">
                      <DateValue value={a.occurred_at} />
                    </div>
                  </li>
                ))}
              </ol>
            ) : (
              <p className="py-4 text-sm text-muted-foreground">
                {w("暂无工程动态", "No activity yet")}
              </p>
            )}
          </section>
        </aside>
      </div>
    </div>
  );
}
