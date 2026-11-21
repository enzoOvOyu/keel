import {
  useState,
  useId,
  isValidElement,
  cloneElement,
  type ReactElement,
  type ReactNode,
} from "react";
import { useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import {
  useMutation,
  useQueryClient,
  type UseQueryResult,
} from "@tanstack/react-query";
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import {
  Search,
  MoreHorizontal,
  Loader2,
  AlertCircle,
  Inbox,
  Copy,
} from "lucide-react";
import { toast } from "sonner";
import { APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Alert, AlertDescription } from "@keel/ui/components/alert";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@keel/ui/components/dropdown-menu";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
export type Page<T> = {
  items: T[];
  has_more: boolean;
  next_cursor: string | null;
};
export function useList(prefix = "") {
  const qKey = `${prefix}q`;
  const cursorKey = `${prefix}cursor`;
  const [params, set] = useSearchParams();
  return {
    q: params.get(qKey) || "",
    cursor: params.get(cursorKey) || undefined,
    setQ: (q: string) =>
      set((p) => {
        p.set(qKey, q);
        p.delete(cursorKey);
        return p;
      }),
    setCursor: (cursor?: string | null) =>
      set((p) => {
        if (cursor) p.set(cursorKey, cursor);
        else p.delete(cursorKey);
        return p;
      }),
  };
}
export function ErrorNotice({
  error,
  retry,
}: {
  error: unknown;
  retry?: () => void;
}) {
  const { t, i18n } = useTranslation();
  if (!error) return null;
  const code = error instanceof APIError ? error.code : "";
  const keys: Record<string, string> = {
    CONFLICT: "conflict",
    LAST_ADMIN: "lastAdmin",
    INVALID_CREDENTIALS: "invalidCredentials",
    FORBIDDEN: "forbidden",
    RATE_LIMITED: "rateLimited",
    DEPENDENCY_UNAVAILABLE: "dependency",
    VALIDATION_ERROR: "formError",
    LOGIN_METHOD_REQUIRED: "loginMethod",
    TEST_REQUIRED: "testFirst",
    RAGFLOW_UNAVAILABLE: "ragEmbeddingServiceError",
    RAGFLOW_AUTHENTICATION_FAILED: "ragEmbeddingAuthError",
    RAGFLOW_REQUEST_REJECTED: "ragEmbeddingRequestError",
    RAGFLOW_EMBEDDING_ENDPOINT_INVALID: "ragEmbeddingEndpointError",
    RAGFLOW_EMBEDDING_UNAVAILABLE: "ragEmbeddingModelError",
    RAGFLOW_EMBEDDING_MODEL_NOT_ALLOWED: "ragEmbeddingModelDenied",
  };
  return (
    <Alert variant="destructive">
      <AlertCircle />
      <AlertDescription className="flex flex-wrap items-center justify-between gap-3">
        <span>
          {code && i18n.exists("errors." + code)
            ? t("errors." + code)
            : code === "PROJECT_OWNER_REQUIRED"
              ? t("p2.ownerConflict")
              : keys[code]
                ? t("p1." + keys[code])
                : error instanceof APIError && error.message !== error.code
                  ? error.message
                  : t("p1.failed")}
        </span>
        {retry && (
          <Button variant="outline" size="sm" onClick={retry}>
            {t("p1.retry")}
          </Button>
        )}
      </AlertDescription>
    </Alert>
  );
}
export function Status({ value }: { value: string }) {
  const { t } = useTranslation();
  const good = ["active", "available", "passed", "success", "enabled"].includes(
    value,
  );
  const bad = [
    "inactive",
    "suspended",
    "failed",
    "unavailable",
    "expired",
  ].includes(value);
  return (
    <Badge
      variant="outline"
      className={
        good
          ? "gap-1.5 border-success/20 bg-success-subtle text-success"
          : bad
            ? "gap-1.5 border-destructive/20 bg-destructive/5 text-destructive"
            : "gap-1.5 bg-muted text-muted-foreground"
      }
    >
      <span className="size-1.5 rounded-full bg-current" />
      {t("p1." + (value === "failed" ? "failedStatus" : value), {
        defaultValue: value,
      })}
    </Badge>
  );
}
export function DateValue({ value }: { value?: string | null }) {
  const { i18n, t } = useTranslation();
  return (
    <span className="whitespace-nowrap text-xs text-muted-foreground">
      {value ? new Date(value).toLocaleString(i18n.language) : t("p1.unknown")}
    </span>
  );
}
export function Field({
  label,
  help,
  children,
  error,
}: {
  label: string;
  help?: string;
  children: ReactNode;
  error?: boolean;
}) {
  const generated = useId();
  const child = isValidElement(children)
    ? (children as ReactElement<{ id?: string }>)
    : null;
  const id = child?.props.id || generated;
  return (
    <div className="space-y-2">
      <Label className="block" htmlFor={id}>
        {label}
      </Label>
      {child ? cloneElement(child, { id }) : children}
      {help && (
        <p className="text-xs leading-5 text-muted-foreground">{help}</p>
      )}
      {error && (
        <p className="text-xs text-destructive" role="alert">
          {label}
        </p>
      )}
    </div>
  );
}
export function Section({
  title,
  description,
  children,
}: {
  title?: string;
  description?: string;
  children: ReactNode;
}) {
  return (
    <section
      className={
        title
          ? "grid gap-6 border-b py-7 last:border-0 lg:grid-cols-[240px_minmax(0,1fr)]"
          : "border-b py-7 last:border-0"
      }
    >
      {title && (
        <div>
          <h2 className="text-sm font-semibold">{title}</h2>
          {description && (
            <p className="mt-2 text-xs leading-6 text-muted-foreground">
              {description}
            </p>
          )}
        </div>
      )}
      <div className="max-w-2xl space-y-5">{children}</div>
    </section>
  );
}
export function SaveBar({
  pending,
  dirty,
  onCancel,
}: {
  pending: boolean;
  dirty: boolean;
  onCancel: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="sticky bottom-0 z-10 mt-6 flex flex-wrap items-center justify-between gap-3 border-t bg-surface py-4">
      <p className="text-xs text-muted-foreground">
        {t(dirty ? "p1.dirty" : "p1.noChanges")}
      </p>
      <div className="flex gap-2">
        <Button type="button" variant="outline" onClick={onCancel}>
          {t("p1.cancel")}
        </Button>
        <Button type="submit" disabled={pending || !dirty}>
          {pending && <Loader2 className="animate-spin" />}
          {t(pending ? "p1.saving" : "p1.save")}
        </Button>
      </div>
    </div>
  );
}
export function useSave<T>(
  save: (value: T) => Promise<unknown>,
  done?: () => void,
) {
  const cache = useQueryClient();
  const { t } = useTranslation();
  return useMutation({
    mutationFn: save,
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["admin"] });
      await cache.invalidateQueries({ queryKey: ["my-tenants"] });
      toast.success(t("p1.saved"));
      done?.();
    },
  });
}
export function RowMenu({
  items,
}: {
  items: {
    label: string;
    onSelect: () => void;
    disabled?: boolean;
    danger?: boolean;
  }[];
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button size="icon-sm" variant="ghost" aria-label={t("p1.actions")}>
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {items.map((item) => (
          <DropdownMenuItem
            key={item.label}
            disabled={item.disabled}
            className={item.danger ? "text-destructive" : ""}
            onSelect={item.onSelect}
          >
            {item.label}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
export function Confirm({
  open,
  title,
  description,
  pending,
  error,
  onConfirm,
  onClose,
}: {
  open: boolean;
  title: string;
  description: string;
  pending: boolean;
  error?: unknown;
  onConfirm: () => void;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog
      open={open}
      onOpenChange={(v) => {
        if (!v && !pending) onClose();
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <ErrorNotice error={error} />
        <DialogFooter>
          <Button variant="outline" disabled={pending} onClick={onClose}>
            {t("p1.cancel")}
          </Button>
          <Button variant="destructive" disabled={pending} onClick={onConfirm}>
            {pending && <Loader2 className="animate-spin" />}
            {title}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
export function CopyValue({ value }: { value: string }) {
  const { t } = useTranslation();
  return (
    <Button
      variant="ghost"
      size="sm"
      onClick={() =>
        void navigator.clipboard.writeText(value).then(
          () => toast.success(t("p1.copied")),
          () => toast.error(t("p1.failed")),
        )
      }
    >
      <Copy className="size-3.5" />
      {t("p1.copy")}
    </Button>
  );
}
export function Collection<T>({
  query,
  columns,
  filter,
  emptyAction,
}: {
  query: UseQueryResult<Page<T>, Error>;
  columns: ColumnDef<T>[];
  filter?: ReturnType<typeof useList>;
  emptyAction?: ReactNode;
}) {
  const { t } = useTranslation();
  const table = useReactTable({
    data: query.data?.items || [],
    columns,
    getCoreRowModel: getCoreRowModel(),
  });
  const [search, setSearch] = useState(filter?.q || "");
  return (
    <div className="space-y-4">
      {filter && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            filter.setQ(search);
          }}
          className="flex gap-2"
        >
          <div className="relative max-w-sm flex-1">
            <Search className="absolute top-3 left-3 size-4 text-muted-foreground" />
            <Input
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t("p1.search")}
              aria-label={t("p1.search")}
              className="pl-9"
            />
          </div>
          <Button variant="outline" type="submit">
            {t("p1.searchAction")}
          </Button>
        </form>
      )}
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <div
          className="space-y-3 rounded-lg border bg-surface p-5"
          role="status"
          aria-label={t("p1.loading")}
        >
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-9 w-full" />
          ))}
        </div>
      ) : query.data?.items.length ? (
        <div className="overflow-hidden rounded-lg border bg-surface">
          <Table>
            <TableHeader>
              {table.getHeaderGroups().map((g) => (
                <TableRow key={g.id}>
                  {g.headers.map((h) => (
                    <TableHead
                      key={h.id}
                      className="h-11 whitespace-nowrap bg-muted/40 text-xs"
                    >
                      {h.isPlaceholder
                        ? null
                        : flexRender(h.column.columnDef.header, h.getContext())}
                    </TableHead>
                  ))}
                </TableRow>
              ))}
            </TableHeader>
            <TableBody>
              {table.getRowModel().rows.map((row) => (
                <TableRow key={row.id}>
                  {row.getVisibleCells().map((cell) => (
                    <TableCell key={cell.id} className="py-3 text-[13px]">
                      {flexRender(
                        cell.column.columnDef.cell,
                        cell.getContext(),
                      )}
                    </TableCell>
                  ))}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : !query.isError ? (
        <div className="flex min-h-56 flex-col items-center justify-center rounded-lg border border-dashed bg-surface px-5 py-10 text-center">
          <Inbox className="mb-3 size-7 text-muted-foreground" />
          <h3 className="font-medium">
            {t(filter?.q ? "p1.noResults" : "p1.empty")}
          </h3>
          <p className="mt-2 mb-4 text-sm text-muted-foreground">
            {t(filter?.q ? "p1.noResultsHelp" : "p1.emptyHelp")}
          </p>
          {emptyAction}
        </div>
      ) : null}
      {filter && query.data && (
        <div className="flex justify-end gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={!filter.cursor || query.isFetching}
            onClick={() => filter.setCursor()}
          >
            {t("p1.first")}
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={!query.data.has_more || query.isFetching}
            onClick={() => filter.setCursor(query.data?.next_cursor)}
          >
            {t("p1.next")}
          </Button>
        </div>
      )}
    </div>
  );
}
