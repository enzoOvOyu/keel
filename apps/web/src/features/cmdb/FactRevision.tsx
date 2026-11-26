import { RevisionCompute } from "./RevisionCompute";
import { RevisionAssets } from "./RevisionAssets";
import "./revision-i18n";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Archive, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Field, ErrorNotice, DateValue, CopyValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useCommandHeaders } from "./api";

export function FactRevision() {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const [params, setParams] = useSearchParams();
  const id = params.get("cmdb_revision_id");
  const [open, setOpen] = useState(false);
  const form = useForm<{ valid: string }>({ defaultValues: { valid: "" } });
  const [captureTime, setCaptureTime] = useState("");
  const headers = useCommandHeaders();
  const canWrite = engineering.data?.permissions.includes("cmdb.assets.update");
  const revision = useQuery({
    queryKey: ["cmdb", ...scope, "revision", id],
    enabled: !!id && !!scope[1],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/revisions/{revisionId}", {
          params: { path: { revisionId: id! } },
        }),
      ).data,
  });
  const capture = useMutation({
    mutationFn: async ({ valid }: { valid: string }) => {
      const body = {
        project_id: scope[1]!,
        deployment_id: scope[2] || null,
        valid_at: valid ? new Date(valid).toISOString() : captureTime,
        source_revision_ids: [] as string[],
      };
      return unwrap(
        await api.POST("/cmdb/revisions", {
          body,
          params: { header: headers(body) },
        }),
      ).data;
    },
    onSuccess: (data) => {
      setParams((prev) => {
        const next = new URLSearchParams(prev);
        next.set("cmdb_revision_id", data.cmdb_revision.revision_id);
        return next;
      });
      setOpen(false);
    },
  });
  const data = revision.data;
  const matches =
    !!data &&
    data.project_id === scope[1] &&
    (!scope[2] || data.deployment_id === scope[2]);
  return (
    <section className="space-y-4 rounded-xl border bg-surface p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 className="flex items-center gap-2 font-semibold">
            <Archive className="size-4 text-primary" />
            {t("cmr.title")}
          </h2>
          <p className="mt-1 max-w-3xl text-sm text-muted-foreground">
            {t("cmr.help")}
          </p>
        </div>
        <Button
          variant="outline"
          disabled={!scope[1] || !canWrite}
          title={
            !scope[1]
              ? t("cm.needProject")
              : !canWrite
                ? t("cmr.noPermission")
                : undefined
          }
          onClick={() => {
            capture.reset();
            setCaptureTime(new Date().toISOString());
            setOpen(true);
          }}
        >
          {t("cmr.capture")}
        </Button>
      </div>
      {!id && <p className="text-sm text-muted-foreground">{t("cmr.empty")}</p>}
      {revision.isLoading && <Skeleton className="h-24" />}
      {revision.error && (
        <ErrorNotice error={revision.error} retry={() => revision.refetch()} />
      )}
      {data && !matches && (
        <p className="text-sm text-destructive">{t("cmr.scopeMismatch")}</p>
      )}
      {data && matches && (
        <div className="space-y-4">
          <div className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
            <Badge variant="secondary">{t("cmr.immutable")}</Badge>
            <span>
              {t("cmr.valid")}: <DateValue value={data.valid_at} />
            </span>
            <span>
              {t("cmr.known")}: <DateValue value={data.known_at} />
            </span>
          </div>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
            {data.sections
              .filter((section) =>
                [
                  "assets",
                  "components",
                  "ports",
                  "connections",
                  "placements",
                ].includes(section.section),
              )
              .map((section) => (
                <div
                  key={section.section}
                  className="border-l-2 border-muted pl-3"
                >
                  <div className="text-xs text-muted-foreground">
                    {t("cmr.sections." + section.section)}
                  </div>
                  <div className="mt-1 font-mono text-lg tabular-nums">
                    {section.count}
                  </div>
                </div>
              ))}
          </div>
          <RevisionCompute key={`compute:${id}`} revisionId={id!} />
          <RevisionAssets key={id!} revisionId={id!} />
          <details className="text-sm">
            <summary className="cursor-pointer text-muted-foreground">
              {t("cmr.reference")}
            </summary>
            <div className="mt-3 space-y-2">
              {data.sections.map((section) => (
                <p key={section.section} className="flex justify-between gap-4">
                  <span>{t("cmr.sections." + section.section)}</span>
                  <span className="font-mono">{section.count}</span>
                </p>
              ))}
              <p className="flex items-center gap-2">
                <span className="min-w-0 break-all font-mono text-xs">
                  {data.cmdb_revision.snapshot_hash}
                </span>
                <CopyValue value={data.cmdb_revision.snapshot_hash} />
              </p>
              <Button
                variant="outline"
                size="sm"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(window.location.href);
                    toast.success(t("cmr.copied"));
                  } catch {
                    toast.error(t("cmr.copyFailed"));
                  }
                }}
              >
                {t("cmr.copyLink")}
              </Button>
            </div>
          </details>
        </div>
      )}
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="overflow-y-auto">
          <SheetHeader>
            <SheetTitle>{t("cmr.capture")}</SheetTitle>
            <SheetDescription>{t("cmr.description")}</SheetDescription>
          </SheetHeader>
          <form
            className="space-y-5 p-6"
            onSubmit={form.handleSubmit((values) => capture.mutate(values))}
          >
            <Field label={t("cmr.validOptional")}>
              <Input type="datetime-local" {...form.register("valid")} />
            </Field>
            <p className="text-sm text-muted-foreground">{t("cmr.boundary")}</p>
            {capture.error && <ErrorNotice error={capture.error} />}
            <Button disabled={capture.isPending || !canWrite} type="submit">
              {capture.isPending && <Loader2 className="animate-spin" />}
              {t("cmr.capture")}
            </Button>
          </form>
        </SheetContent>
      </Sheet>
    </section>
  );
}
