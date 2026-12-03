import { useFleetScopes } from "../fleet/query";
import { ProvisionNavigation } from "../provision/Navigation";
import { ValidationNavigation } from "../validation/Navigation";
import { FabricNavigation } from "../fabric/Navigation";
import { FlowsNavigation } from "../flows/Navigation";
import { TopologyNavigation } from "../topology/Navigation";
import { CMDBNavigation } from "../cmdb/Navigation";
import { EngineeringSelectors } from "../project/context";
import { useState } from "react";
import {
  Link,
  ProjectSelection,
  projectOverviewPath,
  useLocation,
  useNavigate,
  useWorkspaceLocation,
} from "@/routing";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import {
  Gauge,
  Server,
  Users,
  ShieldCheck,
  KeyRound,
  ScrollText,
  Logs,
  Settings,
  FolderCog,
  HardDrive,
  BrainCircuit,
  Folder,
  Waypoints,
  Workflow,
  EthernetPort,
  HardDriveDownload,
  Sparkles,
  Clock3,
  Search,
  Bell,
  LogOut,
  ArrowRight,
  Database,
  RefreshCw,
} from "lucide-react";
import { api, unwrap, csrfHeaders, APIError } from "@keel/api-client/index";
import { AppShell, PageHeader } from "@keel/ui/app-shell";
import { Brand } from "@keel/ui/brand";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Card } from "@keel/ui/components/card";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
  SidebarTrigger,
  useSidebar,
} from "@keel/ui/components/sidebar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@keel/ui/components/dropdown-menu";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { useSession, useCan } from "../auth/session";
import { Language } from "../auth/Login";
import { ErrorNotice, Status } from "./common";
export const adminPages = [
  ["users", "/admin/users", "platform.users.read", Users],
  [
    "userPermissions",
    "/admin/user-permissions",
    "platform.users.read",
    ShieldCheck,
  ],
  ["sso", "/admin/auth/providers", "platform.auth.providers.read", KeyRound],
  [
    "providers",
    "/admin/ai/providers",
    "platform.ai.providers.read",
    BrainCircuit,
  ],
  ["storage", "/admin/storage", "platform.storage.read", HardDrive],
  ["projectSettings", "/admin/projects", "platform.projects.delete", FolderCog],
  ["settings", "/admin/settings", "platform.settings.read", Settings],
  ["audit", "/admin/audit", "platform.audit.read", ScrollText],
  ["logs", "/admin/logs", "platform.logs.read", Logs],
] as const;
const planned = [
  ["projects", "/projects", Folder],
  ["cmdb", "/cmdb", Database],
  ["kickoff", "/kickoff", Sparkles],
  ["topology", "/topology", Waypoints],
  ["flows", "/flows", Workflow],
  ["fabric", "/fabric", EthernetPort],
  ["provision", "/provision", HardDriveDownload],
] as const;
function Navigation() {
  const { t } = useTranslation();
  const { pathname, search } = useLocation();
  const can = useCan();
  const { state, isMobile, setOpenMobile } = useSidebar();
  const { projectId, deploymentId } = useWorkspaceLocation();
  const { i18n } = useTranslation();
  const dashboardLabel = i18n.language.startsWith("zh")
    ? "工程驾驶舱"
    : "Engineering cockpit";
  const links = adminPages.filter((x) => can(x[2]));
  const fleetScopes = useFleetScopes().data?.items ?? [];
  const canReadFleet = fleetScopes.length > 0;
  const fleetProject = fleetScopes.find(
    (item) => item.project_id === projectId,
  );
  const fleetQuery =
    deploymentId &&
    fleetProject?.deployments.some(
      (item) => item.deployment_id === deploymentId,
    )
      ? new URLSearchParams({
          scope: "deployment",
          project_id: fleetProject.project_id,
          deployment_id: deploymentId,
        })
      : fleetProject?.project_wide
        ? new URLSearchParams({
            scope: "project",
            project_id: fleetProject.project_id,
          })
        : new URLSearchParams();
  if (pathname === "/fleet" || pathname.startsWith("/fleet/")) {
    const active = new URLSearchParams(search);
    for (const name of ["scope", "project_id", "deployment_id"]) {
      const value = active.get(name);
      if (value) fleetQuery.set(name, value);
      else fleetQuery.delete(name);
    }
  }
  if (projectId) {
    fleetQuery.set("workspace_project_id", projectId);
    if (deploymentId) fleetQuery.set("workspace_deployment_id", deploymentId);
  }
  const fleetLabel = i18n.language.startsWith("zh")
    ? "服务器舰队"
    : "Server Fleet";
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader className="h-16 justify-center border-b border-sidebar-border px-5 group-data-[collapsible=icon]:px-3">
        <Brand dark compact={state === "collapsed" && !isMobile} />
      </SidebarHeader>
      <SidebarContent className="gap-1 px-2 py-4">
        <SidebarGroup>
          <SidebarGroupLabel>{t("p1.workspace")}</SidebarGroupLabel>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                asChild
                isActive={
                  pathname === "/" ||
                  pathname === `/projects/${projectId}/overview`
                }
                tooltip={dashboardLabel}
              >
                <Link
                  to={projectOverviewPath(projectId, deploymentId)}
                  onClick={() => setOpenMobile(false)}
                >
                  <Gauge />
                  <span>{dashboardLabel}</span>
                </Link>
              </SidebarMenuButton>
            </SidebarMenuItem>
            {canReadFleet && (
              <SidebarMenuItem>
                <SidebarMenuButton
                  asChild
                  isActive={pathname.startsWith("/fleet")}
                  tooltip={fleetLabel}
                >
                  <Link
                    to={
                      fleetQuery.size
                        ? `/fleet/overview?${fleetQuery}`
                        : "/fleet/overview"
                    }
                    onClick={() => setOpenMobile(false)}
                  >
                    <Server />
                    <span>{fleetLabel}</span>
                  </Link>
                </SidebarMenuButton>
              </SidebarMenuItem>
            )}
            {planned
              .filter(([key]) => key !== "projects")
              .map(([key, path, Icon]) =>
                key === "cmdb" ? (
                  <CMDBNavigation key={path} />
                ) : key === "flows" ? (
                  <FlowsNavigation key={path} />
                ) : key === "fabric" ? (
                  <FabricNavigation key={path} />
                ) : key === "provision" ? (
                  <ProvisionNavigation key={path} />
                ) : key === "topology" ? (
                  <TopologyNavigation key={path} />
                ) : (
                  <SidebarMenuItem key={path}>
                    <SidebarMenuButton
                      asChild
                      isActive={
                        pathname === path ||
                        (["/kickoff", "/topology", "/fabric"].includes(path) &&
                          pathname.startsWith(path + "/"))
                      }
                      tooltip={{
                        children: [
                          "/projects",
                          "/kickoff",
                          "/topology",
                          "/fabric",
                        ].includes(path)
                          ? t(key)
                          : t(key) + " · " + t("p1.phaseLater"),
                        hidden: isMobile,
                      }}
                    >
                      <Link to={path} onClick={() => setOpenMobile(false)}>
                        <Icon />
                        <span>{t(key)}</span>
                        {![
                          "/projects",
                          "/kickoff",
                          "/topology",
                          "/fabric",
                        ].includes(path) && (
                          <Clock3 className="ml-auto size-3! text-sidebar-muted group-data-[collapsible=icon]:hidden" />
                        )}
                      </Link>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ),
              )}
            <ValidationNavigation />
          </SidebarMenu>
        </SidebarGroup>
        {[
          [
            "organization",
            links.filter((x) => ["users", "userPermissions"].includes(x[0])),
          ],
          [
            "connections",
            links.filter((x) =>
              [
                "sso",
                "providers",
                "storage",
                "settings",
                "projectSettings",
              ].includes(x[0]),
            ),
          ],
          ["activity", links.filter((x) => ["audit", "logs"].includes(x[0]))],
        ].map(([group, items]) => {
          const rows = items as typeof links;
          return rows.length ? (
            <SidebarGroup key={String(group)}>
              <SidebarGroupLabel>{t("p1." + String(group))}</SidebarGroupLabel>
              <SidebarMenu>
                {rows.map(([key, path, , Icon]) => (
                  <SidebarMenuItem key={path}>
                    <SidebarMenuButton
                      asChild
                      isActive={
                        pathname === path ||
                        pathname.startsWith(path + "/") ||
                        (key === "userPermissions" &&
                          (pathname === "/admin/roles" ||
                            pathname.startsWith("/admin/roles/")))
                      }
                      tooltip={t("p1." + key)}
                    >
                      <Link
                        to={
                          key === "projectSettings" && projectId
                            ? `${path}?project=${projectId}`
                            : path
                        }
                        onClick={() => setOpenMobile(false)}
                      >
                        <Icon />
                        <span>{t("p1." + key)}</span>
                      </Link>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </SidebarGroup>
          ) : null;
        })}
      </SidebarContent>
      <SidebarFooter className="border-t border-sidebar-border p-4 text-xs text-sidebar-muted">
        <div className="flex items-center gap-2">
          <span className="size-1.5 rounded-full bg-current" />
          <span className="group-data-[collapsible=icon]:hidden">
            {t("environment")}
          </span>
          <span className="ml-auto group-data-[collapsible=icon]:hidden">
            V2
          </span>
        </div>
      </SidebarFooter>
    </Sidebar>
  );
}
function Topbar({
  selection,
  onProjectSelectorOpenChange,
}: {
  selection: React.ComponentProps<typeof EngineeringSelectors>["selection"];
  onProjectSelectorOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslation();
  const { session, replace } = useSession();
  const can = useCan();
  const navigate = useNavigate();
  const [search, setSearch] = useState(false);
  const [notice, setNotice] = useState(false);
  const [q, setQ] = useState("");
  const [error, setError] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  return (
    <>
      <header className="sticky top-0 z-20 flex h-16 items-center justify-between gap-2 border-b bg-surface px-3 md:px-6">
        <div className="flex min-w-0 items-center gap-2 md:gap-4">
          <SidebarTrigger aria-label={t("navigation")} />
          <div className="min-w-0 md:border-l md:pl-4">
            <EngineeringSelectors
              selection={selection}
              onOpenChange={onProjectSelectorOpenChange}
            />
          </div>
        </div>
        <div className="flex shrink-0 items-center gap-1">
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("p1.findPage")}
            onClick={() => setSearch(true)}
          >
            <Search className="size-4" />
          </Button>
          <Language compact />
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t("p1.notification")}
            onClick={() => setNotice(true)}
          >
            <Bell className="size-4" />
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                className="ml-1 size-9 rounded-full bg-primary/10 p-0 text-xs text-primary"
                aria-label={t("p1.account")}
              >
                {session?.user.display_name.slice(0, 2).toUpperCase()}
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-56">
              <DropdownMenuLabel>
                <p>{session?.user.display_name}</p>
                <p className="mt-1 text-xs font-normal text-muted-foreground">
                  {session?.user.username}
                </p>
              </DropdownMenuLabel>
              <DropdownMenuSeparator />
              <DropdownMenuItem asChild>
                <Link to="/change-password">
                  <KeyRound />
                  {t("p1.changePassword")}
                </Link>
              </DropdownMenuItem>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                disabled={busy}
                onSelect={() => {
                  setBusy(true);
                  setError(undefined);
                  void api
                    .POST("/auth/logout", { params: { header: csrfHeaders() } })
                    .then(unwrap)
                    .then(() => replace(null))
                    .catch((e) => {
                      if (
                        e instanceof APIError &&
                        e.code === "INVALID_CREDENTIALS"
                      )
                        replace(null);
                      else setError(e);
                    })
                    .finally(() => setBusy(false));
                }}
              >
                <LogOut />
                {t("p1.logout")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </header>
      <ErrorNotice error={error} />
      <Dialog open={search} onOpenChange={setSearch}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("p1.findPage")}</DialogTitle>
            <DialogDescription>{t("p1.administration")}</DialogDescription>
          </DialogHeader>
          <Input
            aria-label={t("p1.search")}
            placeholder={t("p1.search")}
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
          <div className="max-h-80 overflow-auto">
            {t("p2.projects").toLowerCase().includes(q.toLowerCase()) && (
              <Button
                variant="ghost"
                className="w-full justify-start"
                onClick={() => {
                  setSearch(false);
                  navigate("/projects");
                }}
              >
                <Folder />
                {t("p2.projects")}
              </Button>
            )}
            {adminPages
              .filter(
                (x) =>
                  can(x[2]) &&
                  t("p1." + x[0])
                    .toLowerCase()
                    .includes(q.toLowerCase()),
              )
              .map(([key, path, , Icon]) => (
                <Button
                  key={path}
                  variant="ghost"
                  className="w-full justify-start"
                  onClick={() => {
                    navigate(path);
                    setSearch(false);
                  }}
                >
                  <Icon />
                  {t("p1." + key)}
                </Button>
              ))}
          </div>
        </DialogContent>
      </Dialog>
      <Dialog open={notice} onOpenChange={setNotice}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("p1.notification")}</DialogTitle>
            <DialogDescription>{t("p1.notificationHelp")}</DialogDescription>
          </DialogHeader>
        </DialogContent>
      </Dialog>
    </>
  );
}
export function Workspace({ children }: { children: React.ReactNode }) {
  const [selection, setSelection] =
    useState<React.ComponentProps<typeof EngineeringSelectors>["selection"]>(
      null,
    );
  return (
    <AppShell
      sidebar={
        <ProjectSelection.Provider
          value={(destination) => setSelection({ destination })}
        >
          <Navigation />
        </ProjectSelection.Provider>
      }
      topbar={
        <Topbar
          selection={selection}
          onProjectSelectorOpenChange={(open) =>
            setSelection((current) => (open ? (current ?? {}) : null))
          }
        />
      }
    >
      {children}
    </AppShell>
  );
}
export function Overview() {
  const { t, i18n } = useTranslation();
  const can = useCan();
  const query = useQuery({
    queryKey: ["readiness"],
    queryFn: async () => unwrap(await api.GET("/readiness")),
    refetchInterval: 30000,
    retry: 1,
  });
  const services = [
    ["database", Database],
    ["storage", HardDrive],
    ["secrets", KeyRound],
    ["logs", ScrollText],
  ] as const;
  return (
    <div className="mx-auto max-w-[1440px]">
      <PageHeader
        title={t("p1.overview")}
        description={t("p1.overviewHelp")}
        action={
          <Button
            variant="outline"
            disabled={query.isFetching}
            onClick={() => void query.refetch()}
          >
            <RefreshCw className={query.isFetching ? "animate-spin" : ""} />
            {t("p1.retry")}
          </Button>
        }
      />
      <section>
        <h2 className="mb-4">{t("p1.services")}</h2>
        <ErrorNotice error={query.error} />
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          {services.map(([key, Icon]) => (
            <Card key={key} className="gap-4 p-5">
              <div className="flex items-center gap-3">
                <Icon className="size-5 text-muted-foreground" />
                <h3 className="text-sm font-medium">{t(key)}</h3>
              </div>
              {query.isPending ? (
                <Skeleton className="h-5 w-20" />
              ) : (
                <div>
                  <Status
                    value={
                      query.isError
                        ? "unknown"
                        : query.data?.capabilities[key] || "unknown"
                    }
                  />
                </div>
              )}
              <p className="mt-auto border-t pt-3 text-xs text-muted-foreground">
                {t("p1.lastCheck")} ·{" "}
                {query.dataUpdatedAt
                  ? new Date(query.dataUpdatedAt).toLocaleTimeString(
                      i18n.language,
                    )
                  : "—"}
              </p>
            </Card>
          ))}
        </div>
      </section>
      <section className="mt-9">
        <h2>{t("p1.nextSteps")}</h2>
        <p className="mt-2 text-sm text-muted-foreground">
          {t("p1.nextStepsHelp")}
        </p>
        <div className="mt-5 divide-y rounded-xl border bg-surface">
          {adminPages
            .filter((x) => can(x[2]))
            .slice(0, 3)
            .map(([key, path, , Icon]) => (
              <Link
                key={path}
                to={path}
                className="flex items-center gap-4 px-5 py-5 transition-colors hover:bg-muted/40"
              >
                <span className="flex size-10 items-center justify-center rounded-lg border bg-background">
                  <Icon className="size-5 text-muted-foreground" />
                </span>
                <div className="flex-1">
                  <p className="text-sm font-medium">{t("p1." + key)}</p>
                  <p className="mt-1 text-xs text-muted-foreground">
                    {t(
                      "p1." +
                        ((
                          {
                            tenants: "tenantHelp",
                            users: "usersHelp",
                            userPermissions: "userPermissionsHelp",
                          } as Record<string, string>
                        )[key] || "overviewHelp"),
                    )}
                  </p>
                </div>
                <ArrowRight className="size-4 text-muted-foreground" />
              </Link>
            ))}
        </div>
      </section>
      <Button asChild variant="outline" className="mt-8">
        <Link to="/projects">
          <Folder />
          {t("p2.projects")}
          <ArrowRight />
        </Link>
      </Button>
    </div>
  );
}
export function Planned() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const item = planned.find((x) => x[1] === pathname);
  return (
    <>
      <PageHeader
        title={item ? t(item[0]) : t("p1.notFound")}
        action={<Badge variant="secondary">{t("p1.phaseLater")}</Badge>}
      />
      <p className="text-sm text-muted-foreground">{t("plannedHelp")}</p>
      <Button asChild variant="outline" className="mt-6">
        <Link to="/">{t("home")}</Link>
      </Button>
    </>
  );
}
