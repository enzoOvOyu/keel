import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import {
  Database,
  HardDrive,
  KeyRound,
  ScrollText,
  RefreshCw,
  ArrowRight,
  FolderOpen,
  Building2,
  Layers,
  Check,
  Clock3,
  CircleAlert,
  Settings2,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Card } from "@keel/ui/components/card";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Alert, AlertDescription } from "@keel/ui/components/alert";
import { useSession } from "../auth/session";
const services = [
  ["database", Database],
  ["storage", HardDrive],
  ["secrets", KeyRound],
  ["logs", ScrollText],
] as const;
export function Overview() {
  const { t, i18n } = useTranslation();
  const { session } = useSession();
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
  const tenants = useQuery({
    queryKey: ["my-tenants", undefined],
    queryFn: async () =>
      unwrap(await api.GET("/auth/tenants", { params: { query: {} } })),
  });
  const tenant = tenants.data?.items.find(
    (v) => v.tenant_id === session?.tenant_id,
  );
  const manageTenants = session?.permissions.includes("platform.tenants.read");
  const checked = state.dataUpdatedAt
    ? new Intl.DateTimeFormat(i18n.language, {
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
      }).format(state.dataUpdatedAt)
    : t("design.notChecked");
  return (
    <div className="mx-auto max-w-[1440px] pt-2">
      <PageHeader
        title={t("overview")}
        description={t("design.overviewIntro")}
        action={
          <Button
            variant="outline"
            disabled={state.isFetching}
            onClick={() => void state.refetch()}
          >
            <RefreshCw className={state.isFetching ? "animate-spin" : ""} />
            {t("retry")}
          </Button>
        }
      />
      <section aria-labelledby="services">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 id="services">{t("health")}</h2>
          </div>
          <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
            <Clock3 className="size-3.5" />
            {t("design.autoRefresh")}
          </p>
        </div>
        {state.isError && (
          <Alert variant="destructive" className="mb-4">
            <CircleAlert />
            <AlertDescription>
              {t("error")}
              {state.data && ` · ${t("design.stale")}: ${checked}`}
            </AlertDescription>
          </Alert>
        )}
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
          {services.map(([key, Icon]) => (
            <Card key={key} className="gap-0 overflow-hidden p-5">
              <div className="mb-5 flex items-center gap-3">
                <span className="flex size-9 shrink-0 items-center justify-center rounded-lg border bg-background">
                  <Icon className="size-4 text-foreground" strokeWidth={1.6} />
                </span>
                <h3 className="text-sm font-medium">{t(key)}</h3>
              </div>
              <div className="flex items-center justify-between gap-2">
                {state.isPending ? (
                  <Skeleton className="h-5 w-16" />
                ) : (
                  <Badge
                    variant="outline"
                    className={
                      "border-0 px-0 text-[13px] font-medium " +
                      (state.isError
                        ? "bg-transparent text-muted-foreground"
                        : state.data?.capabilities[key] === "available"
                          ? "bg-transparent text-success"
                          : "bg-transparent text-warning")
                    }
                  >
                    {!state.isError &&
                    state.data?.capabilities[key] === "available" ? (
                      <span className="mr-1 size-1.5 rounded-full bg-current" />
                    ) : (
                      <CircleAlert className="size-3" />
                    )}
                    {t(
                      state.isError
                        ? "design.unknown"
                        : state.data?.capabilities[key] || "unavailable",
                    )}
                  </Badge>
                )}
              </div>
              <p className="mt-1 flex-1 text-xs text-muted-foreground">
                {t(`design.${key}Description`)}
              </p>
              <div className="mt-5 flex items-center justify-between gap-2 border-t pt-3 text-xs text-muted-foreground">
                <span>
                  {t(state.isError ? "design.stale" : "design.checked")}
                </span>
                {state.isPending ? (
                  <Skeleton className="h-3 w-12" />
                ) : (
                  <time className="font-mono tabular-nums">{checked}</time>
                )}
              </div>
            </Card>
          ))}
        </div>
        {state.data && (
          <details className="mt-3 text-xs text-muted-foreground">
            <summary className="w-fit cursor-pointer">{t("request")}</summary>
            <code className="mt-1 block break-all">
              {state.data.request_id}
            </code>
          </details>
        )}
      </section>
      <section className="mt-9" aria-labelledby="engineering-context">
        <div className="mb-4">
          <h2 id="engineering-context">{t("context")}</h2>
        </div>
        <Card className="gap-0 p-0">
          <div className="grid lg:grid-cols-[1.6fr_1fr]">
            <div className="flex flex-col items-center px-6 py-10 text-center lg:px-10 lg:py-12">
              <div className="workspace-illustration mb-7" aria-hidden="true">
                <span className="workspace-illustration-back" />
                <span className="workspace-illustration-front">
                  <FolderOpen
                    className="size-8 text-primary"
                    strokeWidth={1.3}
                  />
                  <span className="mt-3 h-1 w-9 rounded-full bg-border" />
                  <span className="mt-1.5 h-1 w-6 rounded-full bg-border/60" />
                </span>
                <span className="workspace-illustration-badge">
                  <Layers className="size-4 text-primary" strokeWidth={1.5} />
                </span>
              </div>
              <h3 className="text-xl font-semibold tracking-tight">
                {t("design.emptyTitle")}
              </h3>
              <p className="mt-3 max-w-sm text-[13px] leading-6 text-muted-foreground">
                {t("design.emptyDescription")}
              </p>
              <div className="mt-6 flex flex-wrap justify-center gap-2">
                {manageTenants ? (
                  <Button asChild>
                    <Link to="/admin/tenants">
                      {t("design.manageTenants")}
                      <ArrowRight />
                    </Link>
                  </Button>
                ) : (
                  <Button asChild>
                    <Link to="/projects">
                      {t("design.viewStages")}
                      <ArrowRight />
                    </Link>
                  </Button>
                )}
                {manageTenants && (
                  <Button variant="ghost" asChild>
                    <Link to="/projects">{t("design.viewStages")}</Link>
                  </Button>
                )}
              </div>
            </div>
            <div className="flex flex-col justify-center border-t bg-background/50 px-6 py-7 lg:border-t-0 lg:border-l lg:px-7">
              <p className="mb-2 text-[11px] font-medium text-muted-foreground">
                {t("design.contextIntro")}
              </p>
              {(
                [
                  ["tenantLabel", Building2, "tenantStep"],
                  ["projectLabel", FolderOpen, "projectStep"],
                  ["deploymentLabel", Layers, "deploymentStep"],
                ] as const
              ).map(([key, Icon, description], index) => (
                <div
                  key={key}
                  className="flex items-start gap-3 border-b py-5 last:border-0"
                >
                  <span className="flex size-8 shrink-0 items-center justify-center rounded-lg border bg-surface">
                    <Icon className="size-4 text-muted-foreground" />
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-medium">{t(`design.${key}`)}</p>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {t(`design.${description}`)}
                    </p>
                    <p className="mt-2 truncate text-xs text-muted-foreground">
                      {index === 0
                        ? tenant?.name ||
                          t(
                            session?.tenant_id
                              ? "design.currentTenant"
                              : "design.chooseTenant",
                          )
                        : t("design.nextAvailable")}
                    </p>
                  </div>
                  {index === 0 && tenant ? (
                    <Check className="mt-2 size-3.5 shrink-0 text-success" />
                  ) : (
                    <Clock3 className="mt-2 size-3.5 shrink-0 text-muted-foreground" />
                  )}
                </div>
              ))}
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3 border-t px-6 py-4 text-xs text-muted-foreground lg:px-8">
            <span>{t("design.workspaceReady")}</span>
            {session?.permissions.includes("platform.settings.read") && (
              <Button
                variant="link"
                size="sm"
                asChild
                className="h-auto p-0 text-xs"
              >
                <Link to="/admin/settings">
                  <Settings2 className="size-3.5" />
                  {t("design.viewSettings")}
                </Link>
              </Button>
            )}
          </div>
        </Card>
      </section>
    </div>
  );
}
