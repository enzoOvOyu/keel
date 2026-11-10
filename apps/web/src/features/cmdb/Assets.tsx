import { GPUIdentitySearch } from "./Hardware";
import "./catalog-i18n";
import "./cable-i18n";
import { useEffect, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import {
  Search,
  Plus,
  Server,
  ArrowUpRight,
  SlidersHorizontal,
  Inbox,
  FolderOpen,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableHeader,
  TableRow,
  TableHead,
  TableBody,
  TableCell,
} from "@keel/ui/components/table";
import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectItem,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { assetTypes, type Asset } from "./api";
import { AssetForm } from "./AssetForm";
import { AssetSummary } from "./Detail";
export function Assets() {
  const { t } = useTranslation();
  const scope = useEngineering();
  const { session } = useSession();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const [create, setCreate] = useState(false);
  const [preview, setPreview] = useState<Asset | null>(null);
  const project = scope.data?.project_id;
  const permitted = scope.data?.permissions.includes("cmdb.assets.create");
  const queryText = params.get("q") || "";
  const [draft, setDraft] = useState({ query: queryText, value: queryText });
  const search = draft.query === queryText ? draft.value : queryText;
  const setSearch = (value: string) => setDraft({ query: queryText, value });
  const type = params.get("asset_type") || "";
  const state = params.get("lifecycle_state") || "";
  const update = (key: string, value: string) =>
    setParams((p) => {
      const next = new URLSearchParams(p);
      if (value) next.set(key, value);
      else next.delete(key);
      if (key !== "cursor") next.delete("cursor");
      return next;
    });
  useEffect(() => {
    if (search === queryText) return;
    const timer = setTimeout(
      () =>
        setParams(
          (p) => {
            const next = new URLSearchParams(p);
            if (search) next.set("q", search);
            else next.delete("q");
            next.delete("cursor");
            return next;
          },
          { replace: true },
        ),
      300,
    );
    return () => clearTimeout(timer);
  }, [search, queryText, setParams]);
  const sort =
    params.get("sort") === "updated_at" ? "updated_at" : "display_name";
  const query = useQuery({
    queryKey: [
      "cmdb",
      session?.tenant_id,
      project,
      scope.data?.deployment_id,
      "assets",
      params.toString(),
    ],
    enabled: !!project,
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets", {
          params: {
            query: {
              project_id: project!,
              q: queryText || undefined,
              asset_type: type || undefined,
              model_id: params.get("model_id") || undefined,
              lifecycle_state: state || undefined,
              sort,
              order: sort === "updated_at" ? "desc" : "asc",
              cursor: params.get("cursor") || undefined,
              limit: 50,
            },
          },
        }),
      ),
  });
  const columns: ColumnDef<Asset>[] = [
    {
      accessorKey: "display_name",
      header: t("cm.name"),
      cell: ({ row }) => (
        <Link
          onClick={(e) => e.stopPropagation()}
          to={"/cmdb/assets/" + row.original.asset_id}
          className="inline-flex items-center gap-3 font-medium hover:text-primary"
        >
          <span className="rounded-md border bg-muted/40 p-2 text-muted-foreground">
            <Server className="size-4" />
          </span>
          <span className="max-w-64 truncate">{row.original.display_name}</span>
        </Link>
      ),
    },
    {
      accessorKey: "asset_type",
      header: t("cm.type"),
      cell: ({ row }) => (
        <span className="text-muted-foreground">
          {t("cm." + row.original.asset_type, {
            defaultValue: row.original.asset_type,
          })}
        </span>
      ),
    },
    {
      accessorKey: "lifecycle_state",
      header: t("cm.lifecycle"),
      cell: ({ row }) => (
        <Badge variant="outline">
          {t("cm." + row.original.lifecycle_state)}
        </Badge>
      ),
    },
    {
      accessorKey: "fact_state",
      header: t("cm.fact"),
      cell: ({ row }) => (
        <span className="text-xs text-muted-foreground">
          {t(
            "cm." +
              (row.original.fact_state === "observed"
                ? "observedFact"
                : row.original.fact_state),
          )}
        </span>
      ),
    },
    {
      accessorKey: "updated_at",
      header: t("cm.updated"),
      cell: ({ row }) => <DateValue value={row.original.updated_at} />,
    },
    {
      id: "preview",
      header: () => null,
      cell: ({ row }) => (
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("cm.preview")}
          onClick={(e) => {
            e.stopPropagation();
            setPreview(row.original);
          }}
        >
          <ArrowUpRight className="size-4" />
        </Button>
      ),
    },
  ];
  const table = useReactTable({
    data: query.data?.items || [],
    columns,
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
    manualSorting: true,
    manualFiltering: true,
  });
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap justify-end gap-2">
        <GPUIdentitySearch />
        <Button variant="ghost" asChild>
          <Link to="/cmdb/models">
            {t("catalog.title")}
            <ArrowUpRight />
          </Link>
        </Button>
      </div>
      <PageHeader
        title={t("cm.assets")}
        description={t("cm.subtitle")}
        action={
          <Button
            disabled={!project || !permitted}
            title={!permitted ? t("cm.createDenied") : undefined}
            onClick={() => setCreate(true)}
          >
            <Plus />
            {t("cm.create")}
          </Button>
        }
      />
      {!project ? (
        <div className="rounded-xl border bg-surface p-8">
          <FolderOpen className="mb-4 size-7 text-muted-foreground" />
          <h2 className="font-semibold">{t("cm.needProject")}</h2>
          <p className="mt-2 mb-5 text-sm text-muted-foreground">
            {t("cm.projectHelp")}
          </p>
          <Button asChild variant="outline">
            <Link to="/projects">{t("cm.projects")}</Link>
          </Button>
          <ErrorNotice error={scope.error} />
        </div>
      ) : (
        <>
          <div className="flex flex-wrap items-center gap-3">
            <div className="relative min-w-56 flex-1 sm:max-w-md">
              <Search className="absolute top-3 left-3 size-4 text-muted-foreground" />
              <Input
                className="pl-9"
                aria-label={t("cm.search")}
                placeholder={t("cm.search")}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </div>
            <Select
              value={type || "all"}
              onValueChange={(v) => update("asset_type", v === "all" ? "" : v)}
            >
              <SelectTrigger className="w-44" aria-label={t("cm.type")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">{t("cm.allTypes")}</SelectItem>
                {assetTypes.map((v) => (
                  <SelectItem value={v} key={v}>
                    {t("cm." + v)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select value={sort} onValueChange={(v) => update("sort", v)}>
              <SelectTrigger className="w-44" aria-label={t("cm.updated")}>
                <SlidersHorizontal className="size-4" />
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="display_name">{t("cm.nameAsc")}</SelectItem>
                <SelectItem value="updated_at">{t("cm.recent")}</SelectItem>
              </SelectContent>
            </Select>
            {(queryText || type || state) && (
              <Button
                variant="ghost"
                onClick={() => {
                  setSearch("");
                  setParams({});
                }}
              >
                {t("cm.clear")}
              </Button>
            )}
          </div>
          <ErrorNotice error={query.error} retry={() => void query.refetch()} />
          {query.isPending ? (
            <div className="space-y-3 rounded-xl border bg-surface p-5">
              {[0, 1, 2, 3, 4].map((i) => (
                <Skeleton key={i} className="h-10" />
              ))}
            </div>
          ) : query.data?.items.length ? (
            <div className="overflow-hidden rounded-xl border bg-surface">
              <Table>
                <TableHeader>
                  {table.getHeaderGroups().map((g) => (
                    <TableRow key={g.id}>
                      {g.headers.map((h) => (
                        <TableHead
                          key={h.id}
                          className="h-11 whitespace-nowrap bg-muted/40 text-xs first:sticky first:left-0 first:z-10 first:bg-surface"
                        >
                          {flexRender(
                            h.column.columnDef.header,
                            h.getContext(),
                          )}
                        </TableHead>
                      ))}
                    </TableRow>
                  ))}
                </TableHeader>
                <TableBody>
                  {table.getRowModel().rows.map((row) => (
                    <TableRow
                      key={row.original.ci_id}
                      onClick={() => setPreview(row.original)}
                      className="cursor-pointer"
                    >
                      {row.getVisibleCells().map((cell) => (
                        <TableCell
                          key={cell.id}
                          className="whitespace-nowrap py-2.5 text-[13px] first:sticky first:left-0 first:z-10 first:bg-surface"
                        >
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
            <div className="flex min-h-64 flex-col items-center justify-center rounded-xl border border-dashed bg-surface p-8 text-center">
              <Inbox className="mb-4 size-7 text-muted-foreground" />
              <h2 className="font-semibold">
                {t(queryText || type || state ? "cm.noResults" : "cm.empty")}
              </h2>
              <p className="mt-2 max-w-lg text-sm leading-6 text-muted-foreground">
                {t("cm.emptyHelp")}
              </p>
            </div>
          ) : null}
          {query.data && (
            <div className="flex items-center justify-between gap-3">
              <span className="text-xs text-muted-foreground">
                {t("cm.count", { count: query.data.items.length })}
              </span>
              <div className="flex gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!params.get("cursor") || query.isFetching}
                  onClick={() => update("cursor", "")}
                >
                  {t("cm.first")}
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  disabled={!query.data.has_more || query.isFetching}
                  onClick={() =>
                    update("cursor", query.data?.next_cursor || "")
                  }
                >
                  {t("cm.next")}
                </Button>
              </div>
            </div>
          )}
        </>
      )}
      {create && project && (
        <AssetForm
          key={project + scope.data?.deployment_id}
          project={project}
          deployment={scope.data?.deployment_id}
          open
          onClose={() => setCreate(false)}
          onCreated={(id) => {
            setCreate(false);
            navigate("/cmdb/assets/" + id);
          }}
        />
      )}
      <Sheet
        open={!!preview}
        onOpenChange={(v) => {
          if (!v) setPreview(null);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-lg">
          <SheetHeader>
            <SheetTitle>{preview?.display_name}</SheetTitle>
            <SheetDescription>{t("cm.preview")}</SheetDescription>
          </SheetHeader>
          {preview && (
            <div className="space-y-6 p-6">
              <AssetSummary asset={preview} />
              <Button asChild variant="outline">
                <Link
                  to={"/cmdb/assets/" + preview.asset_id}
                  onClick={() => setPreview(null)}
                >
                  {t("cm.detail")}
                  <ArrowUpRight />
                </Link>
              </Button>
            </div>
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
