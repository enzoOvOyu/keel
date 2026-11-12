import type { ReactNode } from "react";
import { Link, useLocation } from "@/routing";
import { useTranslation } from "react-i18next";
import { Layers3 } from "lucide-react";
import { Badge } from "@keel/ui/components/badge";
export function KickoffLayout({
  title,
  description,
  children,
}: {
  title: string;
  description: string;
  children: ReactNode;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const { pathname } = useLocation();
  const links = [
    ["/kickoff", w("工程开局", "Overview")],
    ["/kickoff/imports", w("资料导入", "Source imports")],
    ["/kickoff/results", w("识别工作区", "Recognition workspace")],
    ["/kickoff/scenarios", w("场景准备", "Scenarios")],
    ["/kickoff/tasks", w("任务记录", "Task history")],
  ];
  return (
    <div className="mx-auto max-w-[1440px] space-y-7">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="mb-2 flex items-center gap-2 text-xs font-medium uppercase tracking-widest text-muted-foreground">
            <Layers3 className="size-3.5" />
            Engineering kickoff
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
          <p className="mt-2 text-sm text-muted-foreground">{description}</p>
        </div>
        <Badge variant="secondary" className="font-normal">
          {w("项目资料 · 私有空间", "Project sources · Private workspace")}
        </Badge>
      </header>
      <nav
        aria-label={w("开局导航", "Kickoff navigation")}
        className="flex gap-6 overflow-x-auto border-b text-sm"
      >
        {links.map(([to, label]) => {
          const active =
            pathname === to ||
            (to !== "/kickoff" && pathname.startsWith(to + "/"));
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
        <span
          title={w(
            "后续实施步骤开放",
            "Available in a later implementation step",
          )}
          aria-disabled="true"
          className="whitespace-nowrap pb-3 text-muted-foreground/50"
        >
          {w("发布记录", "Releases")}
        </span>
      </nav>
      {children}
    </div>
  );
}
