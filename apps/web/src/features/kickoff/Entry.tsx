import { useState } from "react";
import {
  ArrowRight,
  FileSpreadsheet,
  LockKeyhole,
  Loader2,
  Workflow,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import {
  Link,
  Navigate,
  useNavigate,
  useParams,
  useSearchParams,
} from "@/routing";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";
import { ErrorNotice } from "../admin/common";
import { KickoffLayout } from "./Layout";
import { useKickoffMode } from "./mode";

type Mode = components["schemas"]["KickoffProjectModeValue"];
const options = [
  {
    id: "sources",
    mode: "source_import",
    to: "/kickoff/sources",
    Icon: FileSpreadsheet,
  },
  {
    id: "interactive",
    mode: "interactive_engineering",
    to: "/kickoff/interactive",
    Icon: Workflow,
  },
] as const;

export function KickoffEntry({
  interactive = false,
}: {
  interactive?: boolean;
}) {
  const { workspaceProjectId } = useParams();
  return (
    <ProjectKickoffEntry key={workspaceProjectId} interactive={interactive} />
  );
}

function ProjectKickoffEntry({
  interactive = false,
}: {
  interactive?: boolean;
}) {
  const { t } = useTranslation();
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const client = useQueryClient();
  const state = useKickoffMode();
  const [choice, setChoice] = useState<Mode | null>(null);
  const selection = useMutation({
    mutationFn: async (mode: Mode) =>
      unwrap(
        await api.PUT("/kickoff/mode", {
          params: {
            header: {
              "X-Project-ID": state.scope.data!.project_id!,
              "X-CSRF-Token": csrfHeaders()["X-CSRF-Token"],
            },
          },
          body: { mode },
        }),
      ),
    onSuccess: (data) => {
      client.setQueryData(state.queryKey, data);
      setChoice(null);
      navigate(options.find((o) => o.mode === data.mode)!.to);
    },
    onError: () => {
      void state.query.refetch();
    },
  });
  const legacyImport = params.get("import");
  if (legacyImport && !interactive) {
    const view = params.get("view");
    return (
      <Navigate
        replace
        to={`/kickoff/results/${encodeURIComponent(legacyImport)}${view ? `?view=${encodeURIComponent(view)}` : ""}`}
      />
    );
  }
  const selected = state.query.data?.mode;
  const selectedLabel = selected
    ? t(
        selected === "source_import"
          ? "kickoffEntry.sourcesTitle"
          : "kickoffEntry.interactiveTitle",
      )
    : "";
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
      ) : state.scope.error || state.query.error ? (
        <ErrorNotice
          error={state.scope.error || state.query.error}
          retry={() => void state.query.refetch()}
        />
      ) : state.scope.isPending || (state.canRead && state.query.isPending) ? (
        <Skeleton className="h-80 rounded-xl" />
      ) : !state.canRead ? (
        <p className="text-sm text-muted-foreground">
          {t("kickoffEntry.noReadPermission")}
        </p>
      ) : (
        <>
          {selected && (
            <p className="flex items-center gap-2 rounded-lg border bg-muted/20 px-4 py-3 text-sm">
              <LockKeyhole
                className="size-4 shrink-0 text-muted-foreground"
                aria-hidden="true"
              />
              {t("kickoffEntry.selectedProject", { mode: selectedLabel })}
            </p>
          )}
          <div className="grid gap-5 lg:grid-cols-2">
            {options.map(({ id, mode, to, Icon }) => {
              const locked = !!selected && selected !== mode;
              const disabled = locked || (!selected && !state.canSelect);
              return (
                <button
                  key={id}
                  type="button"
                  disabled={disabled}
                  onClick={() => {
                    if (selected === mode) navigate(to);
                    else {
                      selection.reset();
                      setChoice(mode);
                    }
                  }}
                  className={`group flex min-h-80 flex-col rounded-xl border bg-card p-6 text-left transition-[border-color,box-shadow,background-color] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 sm:p-8 ${disabled ? "cursor-not-allowed bg-muted/20" : "hover:border-primary/50 hover:bg-accent/20 hover:shadow-sm"} ${selected === mode ? "border-primary/50" : ""}`}
                >
                  <div className="flex w-full items-start justify-between gap-4">
                    <span
                      className={`flex size-12 items-center justify-center rounded-xl ${locked ? "bg-muted text-muted-foreground" : "bg-primary/10 text-primary"}`}
                    >
                      <Icon className="size-6" aria-hidden="true" />
                    </span>
                    {locked ? (
                      <Badge variant="secondary" className="gap-1">
                        <LockKeyhole className="size-3" />
                        {t("kickoffEntry.locked")}
                      </Badge>
                    ) : selected === mode ? (
                      <Badge>{t("kickoffEntry.selected")}</Badge>
                    ) : id === "interactive" ? (
                      <Badge variant="secondary">
                        {t("kickoffEntry.pending")}
                      </Badge>
                    ) : null}
                  </div>
                  <h2 className="mt-6 text-xl font-semibold tracking-tight">
                    {t(`kickoffEntry.${id}Title`)}
                  </h2>
                  <p className="mt-3 max-w-lg text-sm leading-6 text-muted-foreground">
                    {locked
                      ? t("kickoffEntry.lockedDescription", {
                          mode: selectedLabel,
                        })
                      : t(`kickoffEntry.${id}Description`)}
                  </p>
                  <div
                    className={`mt-auto flex w-full items-center justify-between gap-4 pt-8 text-sm font-medium ${disabled ? "text-muted-foreground" : "text-primary"}`}
                  >
                    <span>
                      {t(
                        locked
                          ? "kickoffEntry.unavailable"
                          : !state.canSelect && !selected
                            ? "kickoffEntry.noSelectPermission"
                            : selected === mode
                              ? "kickoffEntry.continue"
                              : "kickoffEntry.select",
                      )}
                    </span>
                    {!disabled && (
                      <ArrowRight
                        className="size-4 transition-transform group-hover:translate-x-1"
                        aria-hidden="true"
                      />
                    )}
                  </div>
                </button>
              );
            })}
            <p className="text-xs leading-5 text-muted-foreground lg:col-span-2">
              {t("kickoffEntry.switchHint")}
            </p>
          </div>
        </>
      )}
      <Dialog
        open={!!choice}
        onOpenChange={(open) => {
          if (!open && !selection.isPending) setChoice(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("kickoffEntry.confirmTitle")}</DialogTitle>
            <DialogDescription>
              {t("kickoffEntry.confirmDescription", {
                mode: t(
                  choice === "source_import"
                    ? "kickoffEntry.sourcesTitle"
                    : "kickoffEntry.interactiveTitle",
                ),
              })}
            </DialogDescription>
          </DialogHeader>
          {choice === "interactive_engineering" && (
            <p className="text-sm text-muted-foreground">
              {t("kickoffEntry.pendingWarning")}
            </p>
          )}
          <ErrorNotice error={selection.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={selection.isPending}
              onClick={() => setChoice(null)}
            >
              {t("kickoffEntry.cancel")}
            </Button>
            <Button
              disabled={selection.isPending || !!selected}
              onClick={() => choice && selection.mutate(choice)}
            >
              {selection.isPending && (
                <Loader2 className="size-4 animate-spin" />
              )}
              {t("kickoffEntry.confirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </KickoffLayout>
  );
}
