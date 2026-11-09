import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { useFormContext, useWatch } from "react-hook-form";
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import {
  Table,
  TableHeader,
  TableBody,
  TableHead,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { APIError } from "@keel/api-client/index";
export function errorKey(e: unknown) {
  return e instanceof APIError ? `errors.${e.code}` : "saveFailed";
}
export function TextField({
  name,
  label,
  type = "text",
  required = false,
}: {
  name: string;
  label: string;
  type?: string;
  required?: boolean;
}) {
  const { t } = useTranslation();
  const { register } = useFormContext();
  return (
    <div className="space-y-2">
      <Label htmlFor={name}>{t(label)}</Label>
      <Input
        id={name}
        type={type}
        {...register(name, { valueAsNumber: type === "number", required })}
        required={required}
        autoComplete={type === "password" ? "new-password" : undefined}
      />
    </div>
  );
}
export function CheckField({ name, label }: { name: string; label: string }) {
  const { t } = useTranslation();
  const { register, setValue, getValues } = useFormContext();
  register(name);
  return (
    <Label className="flex gap-2">
      <Checkbox
        defaultChecked={!!getValues(name)}
        onCheckedChange={(v) =>
          setValue(name, v === true, { shouldDirty: true })
        }
      />
      {t(label)}
    </Label>
  );
}
export function Editor({
  title,
  children,
  onClose,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t(title)}</DialogTitle>
          <DialogDescription>{t("changeImpact")}</DialogDescription>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  );
}
export function Confirm({
  label,
  run,
  disabled = false,
}: {
  label: string;
  run: () => Promise<unknown>;
  disabled?: boolean;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        disabled={disabled}
        onClick={() => setOpen(true)}
      >
        {t(label)}
      </Button>
      {open && (
        <Editor
          title={label}
          onClose={() => {
            if (!busy) setOpen(false);
          }}
        >
          <p>{t("securityImpact")}</p>
          {error && (
            <p role="alert" className="text-destructive">
              {error}
            </p>
          )}
          <Button
            disabled={busy}
            onClick={async () => {
              setBusy(true);
              try {
                await run();
                setOpen(false);
              } catch (e) {
                setError(t(errorKey(e)));
              } finally {
                setBusy(false);
              }
            }}
          >
            {t("confirm")}
          </Button>
        </Editor>
      )}
    </>
  );
}
export function DataGrid<T>({
  items,
  columns,
  loading,
  error,
  next,
  onNext,
  onRefresh,
}: {
  items: T[];
  columns: ColumnDef<T>[];
  loading: boolean;
  error: unknown;
  next?: boolean;
  onNext: () => void;
  onRefresh: () => void;
}) {
  const { t } = useTranslation();
  const table = useReactTable({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
  });
  if (loading) return <p role="status">{t("loading")}</p>;
  if (error)
    return (
      <div role="alert">
        <p>{t(errorKey(error))}</p>
        <Button onClick={onRefresh}>{t("retry")}</Button>
      </div>
    );
  return (
    <>
      <div className="overflow-x-auto rounded-lg border bg-surface">
        <Table>
          <TableHeader>
            {table.getHeaderGroups().map((g) => (
              <TableRow key={g.id}>
                {g.headers.map((h) => (
                  <TableHead key={h.id}>
                    {flexRender(h.column.columnDef.header, h.getContext())}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {table.getRowModel().rows.map((row) => (
              <TableRow key={row.id}>
                {row.getVisibleCells().map((c) => (
                  <TableCell key={c.id}>
                    {flexRender(c.column.columnDef.cell, c.getContext())}
                  </TableCell>
                ))}
              </TableRow>
            ))}
            {!items.length && (
              <TableRow>
                <TableCell colSpan={columns.length}>{t("empty")}</TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      <div className="mt-4 flex justify-end gap-2">
        <Button variant="outline" onClick={onRefresh}>
          {t("firstPage")}
        </Button>
        <Button disabled={!next} onClick={onNext}>
          {t("nextPage")}
        </Button>
      </div>
    </>
  );
}
export function Choice({
  name,
  label,
  options,
}: {
  name: string;
  label: string;
  options: { value: string; label: string }[];
}) {
  const { t } = useTranslation();
  const { setValue, control } = useFormContext();
  const value = String(useWatch({ control, name }) || "__none");
  return (
    <div className="space-y-2">
      <Label>{t(label)}</Label>
      <Select
        value={value}
        onValueChange={(v) =>
          setValue(name, v === "__none" ? "" : v, { shouldDirty: true })
        }
      >
        <SelectTrigger aria-label={t(label)}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="__none">—</SelectItem>
          {value !== "__none" && !options.some((o) => o.value === value) && (
            <SelectItem value={value}>{value}</SelectItem>
          )}
          {options.map((o) => (
            <SelectItem value={o.value} key={o.value}>
              {o.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}
