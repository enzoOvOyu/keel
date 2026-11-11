import { useTranslation } from "react-i18next";
import { Button } from "@keel/ui/components/button";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { ArrowRight, ChevronLeft, ChevronRight, Database } from "lucide-react";
import type { Snapshot, Cable } from "./model";
import { endpoint } from "./model";
import {
  useReactTable,
  getCoreRowModel,
  getPaginationRowModel,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import { useMemo } from "react";
export type SetView = (values: Record<string, string | null>) => void;
export function Modes({
  value,
  items,
  onChange,
}: {
  value: string;
  items: string[];
  onChange: (v: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <Tabs value={value} onValueChange={onChange}>
      <TabsList>
        {items.map((k) => (
          <TabsTrigger value={k} key={k}>
            {t("topo." + k)}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  );
}
export function Choice({
  value,
  options,
  onChange,
  label,
}: {
  value: string;
  options: { id: string; label: string }[];
  onChange: (v: string) => void;
  label: string;
}) {
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger aria-label={label} className="h-9 max-w-full min-w-40">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {options.map((x) => (
          <SelectItem value={x.id} key={x.id}>
            {x.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
export function Empty() {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-64 flex-col items-center justify-center gap-3 text-muted-foreground">
      <Database className="size-7" />
      <p>{t("topo.empty")}</p>
    </div>
  );
}
export function EndpointName({ s, id }: { s: Snapshot; id: string | null }) {
  const { t } = useTranslation();
  const { device, port } = endpoint(s, id);
  return (
    <span className="block">
      <span className="font-medium">
        {device?.display_name ?? t("topo.missing")}
      </span>
      <span className="block font-mono text-xs text-muted-foreground">
        {port?.name ?? "—"}
        {device?.rack_id && (
          <span className="ml-2">
            {s.racks.find((r) => r.rack_id === device.rack_id)?.name ?? "—"} · U
            {device.placement?.u_start ?? "—"}
          </span>
        )}
      </span>
    </span>
  );
}
export function CableTable({
  s,
  rows,
  onSelect,
  selected,
}: {
  s: Snapshot;
  rows: Cable[];
  onSelect: (id: string) => void;
  selected?: string;
}) {
  const { t } = useTranslation();
  const columns = useMemo<ColumnDef<Cable>[]>(
    () => [
      {
        id: "cable",
        header: t("topo.connection"),
        cell: ({ row }) => (
          <Button
            variant="link"
            className="px-0 font-mono"
            onClick={() => onSelect(row.original.view_key)}
          >
            CN-{row.original.view_key.slice(-4)}
          </Button>
        ),
      },
      {
        id: "a",
        header: t("topo.endpointA"),
        cell: ({ row }) => <EndpointName s={s} id={row.original.a} />,
      },
      {
        id: "b",
        header: t("topo.endpointB"),
        cell: ({ row }) => <EndpointName s={s} id={row.original.b} />,
      },
      {
        id: "length",
        header: t("topo.length"),
        cell: ({ row }) => (
          <span className="font-mono">
            {row.original.length_mm === null
              ? "—"
              : row.original.length_mm / 1000 + " m"}
          </span>
        ),
      },
      {
        id: "status",
        header: t("topo.fact"),
        cell: ({ row }) => (
          <span
            className={
              row.original.b ? "text-muted-foreground" : "text-warning"
            }
          >
            {t("topo." + row.original.fact_state)}
            <span className="block text-xs">
              {t("topo." + (row.original.b ? "unverified" : "missing"))}
            </span>
          </span>
        ),
      },
    ],
    [s, onSelect, t],
  );
  const table = useReactTable({
    data: rows,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    initialState: { pagination: { pageSize: 8 } },
  });
  return (
    <div className="min-w-0">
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
          {table.getRowModel().rows.map((r) => (
            <TableRow
              key={r.id}
              data-state={
                r.original.view_key === selected ? "selected" : undefined
              }
            >
              {r.getVisibleCells().map((c) => (
                <TableCell key={c.id}>
                  {flexRender(c.column.columnDef.cell, c.getContext())}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {!rows.length && <Empty />}
      <div className="flex items-center justify-between gap-3 border-t px-4 py-3 text-xs text-muted-foreground">
        <span>
          {rows.length} {t("topo.members")} ·{" "}
          {table.getState().pagination.pageIndex + 1} /{" "}
          {Math.max(1, table.getPageCount())}
        </span>
        <div className="flex gap-1">
          <Button
            size="icon-sm"
            variant="outline"
            aria-label={t("topo.previous")}
            disabled={!table.getCanPreviousPage()}
            onClick={() => table.previousPage()}
          >
            <ChevronLeft />
          </Button>
          <Button
            size="icon-sm"
            variant="outline"
            aria-label={t("topo.next")}
            disabled={!table.getCanNextPage()}
            onClick={() => table.nextPage()}
          >
            <ChevronRight />
          </Button>
        </div>
      </div>
    </div>
  );
}
export function Heading({
  title,
  detail,
  action,
}: {
  title: string;
  detail?: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
      <div>
        <h2 className="text-sm font-semibold">{title}</h2>
        {detail && (
          <p className="mt-1 text-xs text-muted-foreground">{detail}</p>
        )}
      </div>
      {action}
    </div>
  );
}
export function Go({
  children,
  onClick,
}: {
  children: React.ReactNode;
  onClick: () => void;
}) {
  return (
    <Button variant="ghost" size="sm" onClick={onClick}>
      {children}
      <ArrowRight className="size-3.5" />
    </Button>
  );
}
