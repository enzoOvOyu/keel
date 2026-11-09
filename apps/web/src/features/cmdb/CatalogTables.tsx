import { useTranslation } from "react-i18next";
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import { Badge } from "@keel/ui/components/badge";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
export function CatalogRows<T>({
  items,
  columns,
}: {
  items: T[];
  columns: ColumnDef<T>[];
}) {
  const { t } = useTranslation();
  const table = useReactTable({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
  });
  return (
    <div className="overflow-hidden rounded-lg border bg-surface [&>[data-slot=table-container]]:max-h-[32rem]">
      <Table>
        <TableHeader className="sticky top-0 z-10 bg-surface">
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
              <TableCell
                colSpan={columns.length}
                className="h-28 text-center text-muted-foreground"
              >
                {t("catalog.empty")}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </div>
  );
}
export function CatalogStatus({ state }: { state: string }) {
  const { t } = useTranslation();
  return (
    <Badge
      variant="outline"
      className={
        state === "published"
          ? "border-success/20 bg-success-subtle text-success"
          : "text-muted-foreground"
      }
    >
      {t("catalog." + state, { defaultValue: state })}
    </Badge>
  );
}
