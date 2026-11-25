import { createContext, useContext, type ReactNode } from "react";
import { ArrowLeft, ArrowRight, Inbox } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { cn } from "@keel/ui/lib/utils";
import { Link, useSearchParams } from "@/routing";
import { csrfHeaders } from "@keel/api-client/index";
import { CopyValue, ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";

export const lifecyclePath = "/validation/lifecycle";
export const acceptancePath = "/validation/acceptance";
export const runPath = (id: string) => `${lifecyclePath}/runs/${id}`;
export const findingPath = (id: string) => `${lifecyclePath}/findings/${id}`;

type Scope = {
  project: string;
  deployment?: string;
  permissions: string[];
  key: readonly unknown[];
};

export const ValidationScope = createContext<Scope | null>(null);
export function useValidationScope() {
  const scope = useContext(ValidationScope);
  if (!scope) throw new Error("Missing validation scope");
  return scope;
}

export function useCopy() {
  const { t } = useTranslation();
  return (key: string, values?: Record<string, unknown>) =>
    t(`validation.${key}`, values ?? {});
}

export function useLabel() {
  const { t } = useTranslation();
  return (group: string, value?: string | null) =>
    value
      ? t(`validation.${group}Map.${value.toLowerCase()}`, {
          defaultValue: value,
        })
      : t("validation.noValue");
}

export function headingValue(value: string | undefined) {
  return value ? value.slice(0, 8) : "—";
}

export function Identifier({ value }: { value: string }) {
  return (
    <span className="inline-flex max-w-full flex-wrap items-center gap-x-1.5">
      <code className="min-w-0 break-all text-xs">{value}</code>
      {navigator.clipboard && <CopyValue value={value} />}
    </span>
  );
}

export function newRequestKey() {
  return newPlanningID();
}

export const writeHeaders = (key: string) => ({
  ...csrfHeaders(),
  "Idempotency-Key": key,
});

export function Surface({
  id,
  title,
  action,
  children,
  className,
}: {
  id?: string;
  title?: ReactNode;
  action?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section
      id={id}
      className={cn("min-w-0 rounded-xl border bg-card", className)}
    >
      {title && (
        <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
          <h2 className="text-base font-semibold">{title}</h2>
          {action}
        </div>
      )}
      {children}
    </section>
  );
}

export function EmptyState({
  title,
  children,
}: {
  title: string;
  children?: ReactNode;
}) {
  return (
    <div className="flex min-h-28 flex-col items-start justify-center gap-3 p-5">
      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <Inbox className="size-4 shrink-0" aria-hidden />
        <span>{title}</span>
      </div>
      {children}
    </div>
  );
}

export function QueryMessage({
  pending,
  error,
  retry,
}: {
  pending?: boolean;
  error?: unknown;
  retry?: () => void;
}) {
  const t = useCopy();
  return pending ? (
    <div className="space-y-3" role="status" aria-label={t("loading")}>
      <Skeleton className="h-14 w-full rounded-xl" />
      <Skeleton className="h-56 w-full rounded-xl" />
    </div>
  ) : (
    <ErrorNotice error={error} retry={retry} />
  );
}

export function PageHeading({
  title,
  description,
  action,
}: {
  title: string;
  description?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0 space-y-1">
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        {description && (
          <div className="text-sm text-muted-foreground">{description}</div>
        )}
      </div>
      {action}
    </header>
  );
}

const tone = {
  success: "border-success/30 bg-success/5 text-success",
  warning: "border-warning/30 bg-warning/5 text-warning",
  error: "border-destructive/30 bg-destructive/5 text-destructive",
  info: "border-primary/20 bg-primary/5 text-primary",
} as const;

export function statusTone(value: string): keyof typeof tone | undefined {
  switch (value.toLowerCase()) {
    case "matched":
    case "resolved":
    case "accepted":
    case "passed":
    case "attached":
    case "ready":
    case "complete":
    case "completed":
      return "success";
    case "insufficient":
    case "evidence_insufficient":
    case "missing_evidence":
    case "insufficient_evidence":
    case "source_unavailable":
    case "source_stale":
    case "stale":
    case "partial":
    case "accepted_risk":
    case "accepted_with_risk":
    case "passed_with_risk":
      return "warning";
    case "blocking":
    case "blocked":
    case "critical":
    case "high":
    case "failed":
    case "comparison_error":
    case "identity_conflict":
      return "error";
    case "queued":
    case "running":
    case "difference":
    case "differences":
      return "info";
  }
}

export function StatusBadge({
  value,
  group = "states",
}: {
  value: string;
  group?: string;
}) {
  const label = useLabel();
  const style =
    group === "deliveryStates" && value === "ready"
      ? undefined
      : statusTone(value);
  return (
    <Badge variant="outline" className={style ? tone[style] : undefined}>
      {label(group, value)}
    </Badge>
  );
}

export function LinkButton({
  to,
  children,
  primary,
}: {
  to: string;
  children: ReactNode;
  primary?: boolean;
}) {
  return (
    <Button variant={primary ? "default" : "outline"} asChild>
      <Link to={to}>{children}</Link>
    </Button>
  );
}

export function useFilters() {
  const [params, setParams] = useSearchParams();
  function update(values: Record<string, string | undefined>, replace = true) {
    setParams(
      (previous) => {
        const next = new URLSearchParams(previous);
        for (const [name, value] of Object.entries(values)) {
          if (value) next.set(name, value);
          else next.delete(name);
        }
        return next;
      },
      { replace },
    );
  }
  return [params, update] as const;
}

export function Pagination({
  size,
  next,
}: {
  size: number;
  next?: string | null;
}) {
  const [params, update] = useFilters();
  const t = useCopy();
  if (!next && !params.has("cursor")) return null;
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-t px-4 py-3 text-sm">
      <span className="tabular-nums text-muted-foreground">{size}</span>
      <div className="flex gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={!params.has("cursor")}
          onClick={() => update({ cursor: undefined }, false)}
        >
          <ArrowLeft className="size-3.5" />
          {t("firstPage")}
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={!next}
          onClick={() => update({ cursor: next ?? undefined }, false)}
        >
          {t("nextPage")}
          <ArrowRight className="size-3.5" />
        </Button>
      </div>
    </div>
  );
}

export function downloadFile(name: string, data: string, type: string) {
  const href = URL.createObjectURL(new Blob([data], { type }));
  const link = document.createElement("a");
  link.href = href;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(href), 1000);
}

export function formatField(value: unknown) {
  if (value === null || value === undefined) return "—";
  if (typeof value === "string") return value;
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}
