import { ArrowRight, FileSpreadsheet, Route, Workflow } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, Navigate, useSearchParams } from "@/routing";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { KickoffLayout } from "./Layout";

export function KickoffEntry({
  interactive = false,
}: {
  interactive?: boolean;
}) {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const legacyImport = params.get("import");
  // 旧书签仍定位到同一导入任务；入口选择不改变任务或项目状态。
  if (legacyImport && !interactive) {
    const view = params.get("view");
    return (
      <Navigate
        replace
        to={`/kickoff/results/${encodeURIComponent(legacyImport)}${view ? `?view=${encodeURIComponent(view)}` : ""}`}
      />
    );
  }

  return (
    <KickoffLayout
      title={t(
        interactive ? "kickoffEntry.interactiveTitle" : "kickoffEntry.title",
      )}
      description={t(
        interactive
          ? "kickoffEntry.pendingDescription"
          : "kickoffEntry.description",
      )}
    >
      {interactive ? (
        <section className="flex min-h-80 flex-col items-center justify-center rounded-xl border bg-card px-6 py-12 text-center">
          <div className="mb-5 flex size-14 items-center justify-center rounded-2xl bg-primary/10 text-primary">
            <Workflow className="size-7" aria-hidden="true" />
          </div>
          <Badge variant="secondary">{t("kickoffEntry.pending")}</Badge>
          <h2 className="mt-4 text-xl font-semibold tracking-tight">
            {t("kickoffEntry.reservedTitle")}
          </h2>
          <p className="mt-3 max-w-md text-sm leading-6 text-muted-foreground">
            {t("kickoffEntry.reservedDescription")}
          </p>
          <Button asChild variant="outline" className="mt-6">
            <Link to="/kickoff">{t("kickoffEntry.back")}</Link>
          </Button>
        </section>
      ) : (
        <div className="grid gap-5 lg:grid-cols-2">
          {(
            [
              { id: "sources", to: "/kickoff/sources", Icon: FileSpreadsheet },
              { id: "interactive", to: "/kickoff/interactive", Icon: Workflow },
            ] as const
          ).map(({ id, to, Icon }) => (
            <Link
              key={id}
              to={to}
              className="group relative flex min-h-80 flex-col rounded-xl border bg-card p-6 transition-[border-color,box-shadow,background-color] hover:border-primary/50 hover:bg-accent/20 hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 sm:p-8"
            >
              <div className="flex items-start justify-between gap-4">
                <span className="flex size-12 items-center justify-center rounded-xl bg-primary/10 text-primary">
                  <Icon className="size-6" aria-hidden="true" />
                </span>
                {id === "interactive" && (
                  <Badge variant="secondary">{t("kickoffEntry.pending")}</Badge>
                )}
              </div>
              <h2 className="mt-6 text-xl font-semibold tracking-tight">
                {t(`kickoffEntry.${id}Title`)}
              </h2>
              <p className="mt-3 max-w-lg text-sm leading-6 text-muted-foreground">
                {t(`kickoffEntry.${id}Description`)}
              </p>
              <div className="mt-auto flex items-center justify-between gap-4 pt-8 text-sm font-medium text-primary">
                <span>
                  {t(
                    id === "sources"
                      ? "kickoffEntry.enterSources"
                      : "kickoffEntry.enterInteractive",
                  )}
                </span>
                <ArrowRight
                  className="size-4 transition-transform group-hover:translate-x-1 group-focus-visible:translate-x-1"
                  aria-hidden="true"
                />
              </div>
            </Link>
          ))}
          <p className="flex items-center gap-2 text-xs leading-5 text-muted-foreground lg:col-span-2">
            <Route className="size-3.5 shrink-0" aria-hidden="true" />
            {t("kickoffEntry.switchHint")}
          </p>
        </div>
      )}
    </KickoffLayout>
  );
}
