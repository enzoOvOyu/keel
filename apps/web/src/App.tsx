import { useTranslation } from "react-i18next";
import { Link, Navigate, Route, Routes, useLocation } from "react-router-dom";
import {
  type LucideIcon,
  Activity,
  Box,
  Folder,
  Network,
  Settings,
  Upload,
  Server,
  Building2,
  Users,
  ShieldCheck,
  KeyRound,
  ScrollText,
  Terminal,
  HardDrive,
  BrainCircuit,
  Clock3,
} from "lucide-react";
import { AppShell, PageHeader } from "@keel/ui/app-shell";
import { Brand } from "@keel/ui/brand";
import { Badge } from "@keel/ui/components/badge";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarHeader,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarGroupContent,
  SidebarMenu,
  SidebarMenuItem,
  SidebarMenuButton,
  useSidebar,
} from "@keel/ui/components/sidebar";
import { useSession } from "./features/auth/session";
import { Login, CredentialPage } from "./features/auth/Login";
import { Admin, adminNavigation } from "./features/admin/Admin";
import { Topbar } from "./features/workspace/Topbar";
import { Overview } from "./features/workspace/Overview";
const groups: { title: string; items: [string, string, LucideIcon][] }[] = [
  {
    title: "workspace",
    items: [
      ["overview", "/", Activity],
      ["projects", "/projects", Folder],
    ],
  },
  {
    title: "data",
    items: [
      ["cmdb", "/cmdb", Box],
      ["kickoff", "/kickoff", Upload],
    ],
  },
  {
    title: "infrastructure",
    items: [
      ["topology", "/topology", Network],
      ["fabric", "/fabric", Network],
      ["provision", "/provision", Server],
    ],
  },
  { title: "administration", items: [["admin", "/admin", Settings]] },
];

const adminIcons: Record<string, LucideIcon> = {
  tenants: Building2,
  users: Users,
  roles: ShieldCheck,
  authProviders: KeyRound,
  audit: ScrollText,
  platformLogs: Terminal,
  settings: Settings,
  objectStorage: HardDrive,
  aiProviders: BrainCircuit,
};
function AppSidebar() {
  const { session } = useSession();
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const { state, setOpenMobile, isMobile } = useSidebar();
  const visibleGroups = groups.map((g) =>
    g.title !== "administration"
      ? g
      : {
          ...g,
          items: adminNavigation
            .filter((n) => session?.permissions.includes(n[2]))
            .map(
              (n) =>
                [n[0], n[1], adminIcons[n[0]] || Settings] as [
                  string,
                  string,
                  LucideIcon,
                ],
            ),
        },
  );
  if (
    session?.tenant_id &&
    session.permissions.includes("tenant.settings.read") &&
    !session.permissions.includes("platform.tenants.read")
  )
    visibleGroups[visibleGroups.length - 1].items.push([
      "tenants",
      `/admin/tenants/${session.tenant_id}`,
      Building2,
    ]);
  return (
    <Sidebar collapsible="icon" className="border-sidebar-border">
      <SidebarHeader className="h-16 justify-center border-b border-sidebar-border px-5 group-data-[collapsible=icon]:px-3">
        <Brand dark compact={state === "collapsed" && !isMobile} />
      </SidebarHeader>
      <SidebarContent className="gap-0 px-2 py-4">
        {visibleGroups
          .filter((g) => g.items.length)
          .map((g) => (
            <SidebarGroup key={g.title} className="px-1 pb-4">
              <SidebarGroupLabel className="mb-1 h-7 px-3">
                {t(g.title)}
              </SidebarGroupLabel>
              <SidebarGroupContent>
                <SidebarMenu className="gap-0.5">
                  {g.items.map(([key, path, Icon]) => {
                    const planned = path !== "/" && !path.startsWith("/admin");
                    return (
                      <SidebarMenuItem key={path}>
                        <SidebarMenuButton
                          asChild
                          isActive={
                            path === "/"
                              ? pathname === "/"
                              : pathname === path ||
                                pathname.startsWith(path + "/")
                          }
                          tooltip={
                            planned
                              ? {
                                  children: `${t(key)} · ${t("design.stageHint")}`,
                                  hidden: isMobile,
                                }
                              : t(key)
                          }
                          className="h-9 px-3 text-[13px]"
                        >
                          <Link to={path} onClick={() => setOpenMobile(false)}>
                            <Icon strokeWidth={1.6} />
                            <span>{t(key)}</span>
                            {planned && (
                              <Clock3
                                className="ml-auto size-3! text-sidebar-muted group-data-[collapsible=icon]:hidden"
                                aria-label={t("design.stageHint")}
                              />
                            )}
                          </Link>
                        </SidebarMenuButton>
                      </SidebarMenuItem>
                    );
                  })}
                </SidebarMenu>
              </SidebarGroupContent>
            </SidebarGroup>
          ))}
      </SidebarContent>
      <SidebarFooter className="border-t border-sidebar-border p-4 group-data-[collapsible=icon]:px-3">
        <div className="flex items-center gap-2 text-xs text-sidebar-foreground">
          <span className="size-2 shrink-0 rounded-full bg-sidebar-muted" />
          <span className="group-data-[collapsible=icon]:hidden">
            {t("environment")}
          </span>
          <span className="ml-auto font-mono text-[10px] text-sidebar-muted group-data-[collapsible=icon]:hidden">
            V2
          </span>
        </div>
        <p className="mt-2 text-[11px] text-sidebar-muted group-data-[collapsible=icon]:hidden">
          {t("design.navFoot")}
        </p>
      </SidebarFooter>
    </Sidebar>
  );
}
function Planned({ name }: { name: string }) {
  const { t } = useTranslation();
  return (
    <>
      <PageHeader
        title={t(name)}
        action={<Badge variant="secondary">{t("planned")}</Badge>}
      />
      <p className="text-muted-foreground">{t("plannedHelp")}</p>
    </>
  );
}
function Workspace() {
  const { t } = useTranslation();
  return (
    <AppShell sidebar={<AppSidebar />} topbar={<Topbar />}>
      <Routes>
        <Route path="/" element={<Overview />} />
        <Route path="/admin/*" element={<Admin />} />
        {groups
          .flatMap((g) => g.items)
          .filter((i) => i[1] !== "/" && i[1] !== "/admin")
          .map(([key, path]) => (
            <Route key={key} path={path} element={<Planned name={key} />} />
          ))}
        <Route
          path="*"
          element={
            <>
              <PageHeader title={t("notFound")} />
              <Link to="/">{t("home")}</Link>
            </>
          }
        />
      </Routes>
    </AppShell>
  );
}

export function App() {
  const { session, pending } = useSession();
  const location = useLocation();
  const { t } = useTranslation();
  if (pending)
    return (
      <p role="status" className="p-6">
        {t("loading")}
      </p>
    );
  if (location.pathname === "/accept-invitation")
    return <CredentialPage invitation />;
  if (location.pathname === "/login") return <Login />;
  if (!session) return <Navigate to="/login" replace />;
  if (
    session.user.must_change_password ||
    location.pathname === "/change-password"
  )
    return <CredentialPage />;
  return <Workspace />;
}
