import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { Link, Route, Routes, useLocation } from "react-router-dom";
import {
  type LucideIcon,
  Activity,
  Anchor,
  Box,
  Folder,
  Network,
  Settings,
  Upload,
  Languages,
  Building2,
  Server,
  RefreshCw,
} from "lucide-react";
import { api } from "@keel/api-client/index";
import { AppShell, PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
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
  SidebarTrigger,
} from "@keel/ui/components/sidebar";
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
function AppSidebar() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader className="h-14 justify-center border-b">
        <div className="flex items-center gap-3 px-2 font-semibold text-foreground">
          <Anchor className="size-5 shrink-0 text-primary" />
          <span className="group-data-[collapsible=icon]:hidden">
            {t("brand")}
          </span>
        </div>
      </SidebarHeader>
      <SidebarContent>
        {groups.map((g) => (
          <SidebarGroup key={g.title}>
            <SidebarGroupLabel>{t(g.title)}</SidebarGroupLabel>
            <SidebarGroupContent>
              <SidebarMenu>
                {g.items.map(([key, path, Icon]) => (
                  <SidebarMenuItem key={key}>
                    <SidebarMenuButton
                      asChild
                      isActive={pathname === path}
                      tooltip={t(key)}
                      className="h-9"
                    >
                      <Link to={path}>
                        <Icon />
                        <span>{t(key)}</span>
                        {path !== "/" && (
                          <span className="ml-auto text-xs text-muted-foreground group-data-[collapsible=icon]:hidden">
                            {t("planned")}
                          </span>
                        )}
                      </Link>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                ))}
              </SidebarMenu>
            </SidebarGroupContent>
          </SidebarGroup>
        ))}
      </SidebarContent>
      <SidebarFooter className="border-t p-4 text-xs text-muted-foreground group-data-[collapsible=icon]:hidden">
        {t("phase")} · {t("foundation")}
      </SidebarFooter>
    </Sidebar>
  );
}
function Topbar() {
  const { t, i18n } = useTranslation();
  return (
    <header className="flex h-14 shrink-0 items-center gap-3 border-b bg-surface px-4">
      <SidebarTrigger aria-label={t("navigation")} title={t("navigation")} />
      <Badge variant="outline">{t("environment")}</Badge>
      <div className="ml-auto flex items-center gap-4 text-xs text-muted-foreground">
        <span className="flex items-center gap-2">
          <Building2 className="size-4" />
          {t("tenant")}
        </span>
        <span>{t("project")}</span>
        <Button
          variant="ghost"
          size="sm"
          aria-label={t("language")}
          onClick={() =>
            void i18n.changeLanguage(
              i18n.language === "zh-CN" ? "en-US" : "zh-CN",
            )
          }
        >
          <Languages className="size-4" />
          {i18n.language === "zh-CN" ? "English" : "简体中文"}
        </Button>
      </div>
    </header>
  );
}
function Overview() {
  const { t } = useTranslation();
  const state = useQuery({
    queryKey: ["platform", "readiness"],
    queryFn: async () => {
      const { data, error } = await api.GET("/readiness");
      if (error || !data) throw new Error("unavailable");
      return data;
    },
    retry: 1,
    refetchInterval: 30000,
  });
  return (
    <>
      <PageHeader
        title={t("overview")}
        description={t("subtitle")}
        action={
          <Button
            variant="outline"
            disabled={state.isFetching}
            onClick={() => void state.refetch()}
          >
            <RefreshCw className="size-4" />
            {t("retry")}
          </Button>
        }
      />
      <section
        className="rounded-lg border bg-surface p-5"
        aria-labelledby="services"
      >
        <h2 id="services">{t("health")}</h2>
        {state.isPending ? (
          <div role="status" className="mt-4">
            <span>{t("loading")}</span>
            <Skeleton className="mt-2 h-16 w-full" />
          </div>
        ) : state.isError ? (
          <p role="alert" className="mt-4 text-destructive">
            {t("error")}
          </p>
        ) : (
          <>
            <dl className="mt-4 grid grid-cols-2 gap-4 lg:grid-cols-4">
              {Object.entries(state.data.capabilities).map(([key, value]) => (
                <div key={key} className="rounded-md bg-muted p-4">
                  <dt className="text-muted-foreground">{t(key)}</dt>
                  <dd className="mt-2">
                    <Badge
                      variant="outline"
                      className={
                        value === "available" ? "text-success" : "text-warning"
                      }
                    >
                      {t(value)}
                    </Badge>
                  </dd>
                </div>
              ))}
            </dl>
            <p className="mt-4 text-xs text-muted-foreground">
              {t("request")}:{" "}
              <span className="font-mono">{state.data.request_id}</span>
            </p>
          </>
        )}
      </section>
      <section className="mt-6 rounded-lg border bg-surface p-5">
        <h2>{t("context")}</h2>
        <p className="mt-2 text-muted-foreground">{t("contextHelp")}</p>
        <p className="mt-4 text-xs text-muted-foreground">
          {t("tenant")} / {t("project")} / {t("deployment")}
        </p>
      </section>
    </>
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
export function App() {
  const { t } = useTranslation();
  return (
    <AppShell sidebar={<AppSidebar />} topbar={<Topbar />}>
      <Routes>
        <Route path="/" element={<Overview />} />
        {groups
          .flatMap((g) => g.items)
          .filter((i) => i[1] !== "/")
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
