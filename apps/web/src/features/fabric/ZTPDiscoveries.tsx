import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  getCoreRowModel,
  getPaginationRowModel,
  useReactTable,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { ErrorNotice, DateValue } from "../admin/common";
type Lease = components["schemas"]["FabricZTPLease"];
const emptyLeases: Lease[] = [];
export function useZTPDiscoveries(queryKey: unknown[]) {
  return useQuery({
    queryKey: [...queryKey, "ztp-discoveries"],
    queryFn: ({ signal }) =>
      api.GET("/fabric/ztp/discoveries", { signal }).then(unwrap),
    refetchInterval: 10000,
    retry: false,
  });
}
export function ZTPDiscoveries({
  queryKey,
  names,
}: {
  queryKey: unknown[];
  names: Map<string, string>;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("en") ? en : zh;
  const query = useZTPDiscoveries(queryKey);
  const columns: ColumnDef<Lease>[] = [
    {
      accessorKey: "address",
      header: w("管理 IP", "Management IP"),
      cell: (c) => <span className="font-mono">{c.row.original.address}</span>,
    },
    {
      accessorKey: "management_mac",
      header: "MAC",
      cell: (c) => (
        <span className="font-mono text-xs">
          {c.row.original.management_mac}
        </span>
      ),
    },
    {
      id: "asset",
      header: w("关联设备", "Device"),
      cell: (c) =>
        c.row.original.asset_id ? (
          names.get(c.row.original.asset_id) ||
          w("已关联规划设备", "Linked planned device")
        ) : (
          <Badge variant="outline">{w("待关联", "Unmatched")}</Badge>
        ),
    },
    {
      accessorKey: "hostname",
      header: w("DHCP 主机名", "DHCP hostname"),
      cell: (c) => c.row.original.hostname || "—",
    },
    {
      accessorKey: "leased_at",
      header: w("租约时间", "Lease time"),
      cell: (c) => <DateValue value={c.row.original.leased_at} />,
    },
  ];
  const table = useReactTable({
    data: query.data?.items ?? emptyLeases,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    initialState: { pagination: { pageSize: 10 } },
  });
  return (
    <section className="rounded-xl border bg-card">
      <div className="flex items-center justify-between border-b px-4 py-3">
        <div className="flex items-center gap-2">
          <h3 className="font-medium">
            {w("DHCP 已发现设备", "DHCP-discovered devices")}
          </h3>
          <Badge variant="secondary">{query.data?.items.length ?? "—"}</Badge>
        </div>
        <Button
          size="sm"
          variant="ghost"
          disabled={query.isFetching}
          onClick={() => void query.refetch()}
        >
          {w("刷新发现", "Refresh discovery")}
        </Button>
      </div>
      <ErrorNotice error={query.error} />
      <div className="overflow-x-auto">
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
              <TableRow key={r.id}>
                {r.getVisibleCells().map((c) => (
                  <TableCell key={c.id}>
                    {flexRender(c.column.columnDef.cell, c.getContext())}
                  </TableCell>
                ))}
              </TableRow>
            ))}
            {!query.isPending && !query.error && !query.data?.items.length && (
              <TableRow>
                <TableCell
                  colSpan={5}
                  className="h-16 text-center text-muted-foreground"
                >
                  {w(
                    "尚未发现管理网租约。设备接入并启动 DHCP 后会自动出现。",
                    "No management leases yet. Devices appear after obtaining DHCP leases.",
                  )}
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </div>
      {table.getPageCount() > 1 && (
        <div className="flex justify-end gap-2 border-t p-2">
          <Button
            size="sm"
            variant="ghost"
            disabled={!table.getCanPreviousPage()}
            onClick={() => table.previousPage()}
          >
            {w("上一页", "Previous")}
          </Button>
          <span className="self-center text-xs">
            {table.getState().pagination.pageIndex + 1}/{table.getPageCount()}
          </span>
          <Button
            size="sm"
            variant="ghost"
            disabled={!table.getCanNextPage()}
            onClick={() => table.nextPage()}
          >
            {w("下一页", "Next")}
          </Button>
        </div>
      )}
    </section>
  );
}
