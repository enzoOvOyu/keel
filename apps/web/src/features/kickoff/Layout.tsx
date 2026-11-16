import type { ReactNode } from "react";
import { Link, Navigate, useLocation } from "@/routing";
import { useTranslation } from "react-i18next";
import { ArrowLeft, Layers3 } from "lucide-react";
import { useKickoffMode } from "./mode";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";

export function KickoffLayout({
  title,
  description,
  children,
}: {
  title: string;
  description: string;
  children: ReactNode;
}) {
  const { i18n, t } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const { pathname, search } = useLocation();
  const mode = useKickoffMode();
  const entry = pathname === "/kickoff";
  const sourcePage = /^\/kickoff\/(sources|imports|results)(\/|$)/.test(
    pathname,
  );
  if (!entry) {
    if (mode.scope.error || mode.query.error)
      return (
        <ErrorNotice
          error={mode.scope.error || mode.query.error}
          retry={() => void mode.query.refetch()}
        />
      );
    if (mode.scope.isPending || (mode.canRead && mode.query.isPending))
      return <Skeleton className="h-80 rounded-xl" />;
    if (!mode.canRead)
      return (
        <p className="text-sm text-muted-foreground">
          {t("kickoffEntry.noReadPermission")}
        </p>
      );
    const selected = mode.query.data?.mode;
    if (
      !selected ||
      (sourcePage && selected !== "source_import") ||
      (pathname.startsWith("/kickoff/interactive") &&
        selected !== "interactive_engineering")
    )
      return <Navigate to="/kickoff" replace />;
  }
  if (
    mode.query.data?.mode === "interactive_engineering" &&
    pathname.startsWith("/kickoff/scenarios")
  ) {
    const next = new URLSearchParams(search);
    next.set("step", "scenarios");
    if (pathname.endsWith("/topology")) next.set("scenario", "topology");
    return <Navigate to={`/kickoff/interactive?${next}`} replace />;
  }
  const interactive = pathname.startsWith("/kickoff/interactive");
  const links =
    mode.query.data?.mode === "interactive_engineering"
      ? [
          ["/kickoff/interactive", w("工程规划", "Engineering planning")],
          ["/kickoff/interactive?step=scenarios", w("场景准备", "Scenarios")],
          ["/kickoff/interactive?panel=tasks", w("任务记录", "Task history")],
        ]
      : [
          ["/kickoff/sources", w("资料开局概览", "Source kickoff overview")],
          ["/kickoff/imports", w("资料导入", "Source imports")],
          ["/kickoff/results", w("识别工作区", "Recognition workspace")],
          ["/kickoff/scenarios", w("场景准备", "Scenarios")],
          ["/kickoff/tasks", w("任务记录", "Task history")],
        ];
  return (
    <div className="mx-auto max-w-[1440px] space-y-7">
      {!entry && (
        <Link
          to="/kickoff"
          className="inline-flex items-center gap-2 rounded text-xs text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        >
          <ArrowLeft className="size-3.5" aria-hidden="true" />
          {t("kickoffEntry.changeMode")}
        </Link>
      )}
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="mb-2 flex items-center gap-2 text-xs font-medium uppercase tracking-widest text-muted-foreground">
            <Layers3 className="size-3.5" />
            Engineering kickoff
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          <p className="mt-2 text-sm text-muted-foreground">{description}</p>
        </div>
      </header>
      {!entry && !interactive && (
        <nav
          aria-label={w("开局导航", "Kickoff navigation")}
          className="flex gap-6 overflow-x-auto border-b text-sm"
        >
          {links.map(([to, label]) => {
            const active = pathname === to || pathname.startsWith(to + "/");
            return (
              <Link
                key={to}
                to={to}
                aria-current={active ? "page" : undefined}
                className={`whitespace-nowrap border-b-2 pb-3 ${active ? "border-primary font-medium" : "border-transparent text-muted-foreground hover:text-foreground"}`}
              >
                {label}
              </Link>
            );
          })}
        </nav>
      )}
      {children}
    </div>
  );
}
