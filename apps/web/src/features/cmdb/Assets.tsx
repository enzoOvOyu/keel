import { DeliveryBadge } from "./DeliveryProgress";
import { AssetModelFilter, AssetQuickPreview } from "./AssetListControls";
import { AssetTypeIcon } from "./AssetOverview";
import { useCatalogScope } from "./catalog-api";
import "./asset-workbench-i18n";
import { AssetPicker } from "./RelationshipControls";
import { AssetBatchEdit } from "./AssetBatchEdit";
import "./bulk-i18n";
import { ModelBinding } from "./ModelBinding";
import { Checkbox } from "@keel/ui/components/checkbox";
import { GPUIdentitySearch } from "./Hardware";
import "./catalog-i18n";
import "./cable-i18n";
import { useEffect, useRef, useState } from "react";
import { Link, useNavigate, useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { useQuery, useInfiniteQuery } from "@tanstack/react-query";
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import {
  Search,
  Plus,
  MoreHorizontal,
  X,
  ArrowUpRight,
  SlidersHorizontal,
  Inbox,
  FolderOpen,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { PageHeader } from "@keel/ui/app-shell";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "@keel/ui/components/dropdown-menu";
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
import { ErrorNotice, DateValue, CopyValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { assetTypes, type Asset } from "./api";
import { AssetForm } from "./AssetForm";

export function Assets() {
  const scope = useEngineering();
  return (
    <AssetList
      key={`${scope.data?.project_id || ""}:${scope.data?.deployment_id || ""}`}
    />
  );
}
function AssetList() {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const catalogScope = useCatalogScope();
  const scope = useEngineering();
  const { session } = useSession();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const [create, setCreate] = useState(false);
  const [advanced, setAdvanced] = useState(false);
  const [showLifecycle, setShowLifecycle] = useState(false);
  const [filterModel, setFilterModel] = useState(false);
  const [batchEdit, setBatchEdit] = useState<Asset[]>();
  const [batchRetire, setBatchRetire] = useState<Asset[]>();
  const [batchAssign, setBatchAssign] = useState<Asset[]>();
  const [preview, setPreview] = useState<Asset | null>(null);
  const previewTrigger = useRef<HTMLElement | null>(null);
  const project = scope.data?.project_id;
  const selectionScope = [
    session?.tenant_id,
    project,
    scope.data?.deployment_id,
  ].join(":");
  const [selection, setSelection] = useState<{
    scope: string;
    assets: Record<string, Asset>;
  }>({ scope: selectionScope, assets: {} });
  const selected = selection.scope === selectionScope ? selection.assets : {};
  const chosen = Object.values(selected);
  const [binding, setBinding] = useState<Asset[]>();
  const canBind = scope.data?.permissions.includes("cmdb.assets.update");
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
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          signal,
          params: {
            query: {
              project_id: project!,
              q: queryText || undefined,
              asset_type: type || undefined,
              model_id: params.get("model_id") || undefined,
              manufacturer_id: params.get("manufacturer_id") || undefined,
              rack_id: params.get("rack_id") || undefined,
              fact_state: (params.get("fact_state") || undefined) as
                Asset["fact_state"] | undefined,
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
  const manufacturers = useInfiniteQuery({
    queryKey: ["cmdb", ...catalogScope, "catalog-manufacturers"],
    enabled: !!project && (advanced || !!params.get("manufacturer_id")),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/cmdb/manufacturers", {
          signal,
          params: { query: { limit: 100, cursor: pageParam } },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const modelLabel = useQuery({
    queryKey: [
      "cmdb",
      ...catalogScope,
      "asset-filter-model",
      params.get("model_id"),
    ],
    enabled: !!project && !!params.get("model_id"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}", {
          signal,
          params: { path: { modelId: params.get("model_id")! } },
        }),
      ).data.model_name,
  });
  const rackLabel = useQuery({
    queryKey: [
      "cmdb",
      ...catalogScope,
      "asset-filter-rack",
      params.get("rack_id"),
    ],
    enabled: !!project && !!params.get("rack_id"),
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}", {
          signal,
          params: { path: { assetId: params.get("rack_id")! } },
        }),
      ).data.display_name,
  });
  const vendorItems =
    manufacturers.data?.pages.flatMap((page) => page.items) || [];
  const filters = [
    ["q", queryText],
    ["asset_type", type ? t("cm." + type, { defaultValue: type }) : ""],
    ["lifecycle_state", state ? t("cm." + state, { defaultValue: state }) : ""],
    [
      "fact_state",
      params.get("fact_state") ? t("cm.fact_" + params.get("fact_state")) : "",
    ],
    [
      "model_id",
      params.get("model_id")
        ? modelLabel.data || w("已选型号", "Selected model")
        : "",
    ],
    [
      "rack_id",
      params.get("rack_id")
        ? rackLabel.data || w("已选机柜", "Selected rack")
        : "",
    ],
    [
      "manufacturer_id",
      params.get("manufacturer_id")
        ? vendorItems.find(
            (v) => v.manufacturer_id === params.get("manufacturer_id"),
          )?.name || w("已选厂商", "Selected manufacturer")
        : "",
    ],
  ].filter(([, label]) => !!label);
  const visibleChosen = (query.data?.items || []).filter(
    (a) => !!selected[a.asset_id],
  ).length;
  const columns: ColumnDef<Asset>[] = [
    {
      id: "selection",
      header: ({ table }) => (
        <Checkbox
          aria-label={w("选择本页资产", "Select assets on this page")}
          checked={
            table.getIsAllPageRowsSelected()
              ? true
              : table.getIsSomePageRowsSelected()
                ? "indeterminate"
                : false
          }
          onCheckedChange={(v) => table.toggleAllPageRowsSelected(!!v)}
        />
      ),
      cell: ({ row }) => (
        <Checkbox
          aria-label={t("bulk.select", { name: row.original.display_name })}
          checked={row.getIsSelected()}
          onClick={(e) => e.stopPropagation()}
          onCheckedChange={(v) => row.toggleSelected(!!v)}
        />
      ),
    },
    {
      accessorKey: "display_name",
      header: t("cm.name"),
      cell: ({ row }) => (
        <Link
          onClick={(e) => e.stopPropagation()}
          to={
            "/cmdb/assets/" +
            row.original.asset_id +
            "?" +
            new URLSearchParams({
              return_to: window.location.pathname + window.location.search,
            })
          }
          className="inline-flex items-center gap-3 font-medium hover:text-primary"
        >
          <span className="rounded-md border bg-muted/40 p-2 text-muted-foreground">
            <AssetTypeIcon type={row.original.asset_type} className="size-4" />
          </span>
          <span className="min-w-0">
            <span
              className="block max-w-64 truncate"
              title={row.original.display_name}
            >
              {row.original.display_name}
            </span>
            <span className="mt-1 block text-xs font-normal text-muted-foreground">
              {t("cm." + row.original.asset_type, {
                defaultValue: row.original.asset_type,
              })}
              {row.original.device_role &&
                ` · ${row.original.device_role.replaceAll("_", " ")}`}
              <span className="ml-2 font-mono">
                {row.original.ci_id.slice(0, 8)}
              </span>
            </span>
          </span>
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
      id: "model",
      header: t("assetWork.model"),
      cell: ({ row }) => (
        <div className="max-w-52 whitespace-normal">
          <div>{row.original.model_name || t("assetWork.unknown")}</div>
          <div className="text-xs text-muted-foreground">
            {row.original.variant_name}
          </div>
        </div>
      ),
    },
    {
      id: "serial",
      header: t("assetWork.serial"),
      cell: ({ row }) => (
        <div onClick={(e) => e.stopPropagation()}>
          {row.original.primary_serial ? (
            <span className="inline-flex items-center gap-1">
              <code className="text-xs">{row.original.primary_serial}</code>
              <CopyValue value={row.original.primary_serial} />
            </span>
          ) : row.original.asset_type === "cable" ? (
            "—"
          ) : (
            t("assetWork.unknown")
          )}
          {row.original.asset_type !== "cable" && (
            <div className="mt-1 text-xs text-muted-foreground">
              {t(
                "assetWork.identity_" +
                  (row.original.identity_status || "unknown"),
              )}
            </div>
          )}
        </div>
      ),
    },
    {
      id: "components",
      header: t("assetWork.composition"),
      cell: ({ row }) =>
        [
          "server",
          "compute_tray",
          "rack_scale_system",
          "switch",
          "storage_appliance",
        ].includes(row.original.asset_type) ? (
          <span className="text-xs">
            {t("assetWork.registeredExpected", {
              registered:
                row.original.registered_component_count ??
                t("assetWork.unknown"),
              expected:
                row.original.expected_component_count ?? t("assetWork.unknown"),
            })}
          </span>
        ) : (
          "—"
        ),
    },
    {
      id: "location",
      header: t("assetWork.location"),
      cell: ({ row }) => (
        <div className="space-y-1 text-xs">
          {row.original.locations?.length
            ? row.original.locations.map((p) => (
                <div key={p.rack_id + p.fact_state}>
                  {p.rack_name} · U{p.u_start} · {t("cm.fact_" + p.fact_state)}
                </div>
              ))
            : ["cable", "rack"].includes(row.original.asset_type)
              ? "—"
              : t("assetWork.unknown")}
        </div>
      ),
    },
    {
      id: "sourceSpecs",
      header: w("来源规格", "Source specifications"),
      cell: ({ row }) => {
        const source = row.original.source_details;
        const fields = source?.engineering || {};
        const values = [
          fields["cable.type"],
          fields["cable.length"]
            ? fields["cable.length"] +
              (source?.units?.["cable.length"]
                ? " " + source.units["cable.length"]
                : "")
            : "",
        ].filter(Boolean);
        return <span className="text-sm">{values.join(" · ") || "—"}</span>;
      },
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
      id: "delivery_progress",
      header: w("实施进度", "Implementation progress"),
      cell: ({ row }) => (
        <DeliveryBadge progress={row.original.delivery_progress} />
      ),
    },
    {
      accessorKey: "fact_state",
      header: t("cm.assetFact"),
      cell: ({ row }) => (
        <span
          className="text-xs text-muted-foreground"
          title={t("cm.assetFactHelp")}
        >
          {t("cm.fact_" + row.original.fact_state)}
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
            previewTrigger.current = e.currentTarget;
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
    getRowId: (row) => row.asset_id,
    state: {
      columnVisibility: {
        asset_type: false,
        lifecycle_state: showLifecycle || !!state,
        components: [
          "server",
          "compute_tray",
          "rack_scale_system",
          "switch",
          "storage_appliance",
        ].includes(type),
        serial: type !== "cable",
        location: type !== "cable" && type !== "rack",
        sourceSpecs: type === "cable",
      },
      rowSelection: Object.fromEntries(
        Object.keys(selected).map((id) => [id, true]),
      ),
    },
    onRowSelectionChange: (updater) =>
      setSelection((previous) => {
        const old = previous.scope === selectionScope ? previous.assets : {};
        const previousFlags = Object.fromEntries(
          Object.keys(old).map((id) => [id, true]),
        );
        const flags =
          typeof updater === "function" ? updater(previousFlags) : updater;
        const current = Object.fromEntries(
          (query.data?.items || []).map((a) => [a.asset_id, a]),
        );
        return {
          scope: selectionScope,
          assets: Object.fromEntries(
            Object.keys(flags)
              .filter((id) => flags[id] && (old[id] || current[id]))
              .map((id) => [id, old[id] || current[id]]),
          ),
        };
      }),
    getCoreRowModel: getCoreRowModel(),
    manualPagination: true,
    manualSorting: true,
    manualFiltering: true,
  });
  return (
    <div className="space-y-6">
      <PageHeader
        title={t("cm.assets")}
        description={t("cm.subtitle")}
        action={
          <div className="flex flex-wrap items-center gap-2">
            <GPUIdentitySearch />
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={w("资产工具", "Asset tools")}
                >
                  <MoreHorizontal className="size-4" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem asChild>
                  <Link to="/cmdb/models">{t("catalog.title")}</Link>
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
            <Button
              disabled={!project || !permitted}
              title={!permitted ? t("cm.createDenied") : undefined}
              onClick={() => setCreate(true)}
            >
              <Plus />
              {t("cm.create")}
            </Button>
          </div>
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
                placeholder={w(
                  "搜索名称、CI ID、SN、MAC 或型号",
                  "Search name, CI ID, serial, MAC or model",
                )}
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
            <Button
              variant="outline"
              onClick={() => setAdvanced(!advanced)}
              aria-expanded={advanced}
            >
              {t("assetWork.filters")}
            </Button>
            {(queryText ||
              type ||
              state ||
              params.get("rack_id") ||
              params.get("fact_state") ||
              params.get("model_id") ||
              params.get("manufacturer_id")) && (
              <Button
                variant="ghost"
                onClick={() => {
                  setSearch("");
                  setParams((p) => {
                    const next = new URLSearchParams(p);
                    [
                      "q",
                      "asset_type",
                      "lifecycle_state",
                      "fact_state",
                      "model_id",
                      "manufacturer_id",
                      "rack_id",
                      "cursor",
                    ].forEach((key) => next.delete(key));
                    return next;
                  });
                }}
              >
                {t("cm.clear")}
              </Button>
            )}
          </div>
          {filters.length > 0 && (
            <div
              className="flex flex-wrap gap-2"
              aria-label={w("已应用筛选", "Applied filters")}
            >
              {filters.map(([key, label]) => (
                <Button
                  key={key}
                  variant="secondary"
                  size="sm"
                  className="h-7 gap-2 text-xs"
                  aria-label={w(
                    `移除筛选：${label}`,
                    `Remove filter: ${label}`,
                  )}
                  onClick={() => {
                    if (key === "q") setSearch("");
                    update(key, "");
                  }}
                >
                  {
                    (
                      {
                        q: w("搜索", "Search"),
                        asset_type: w("类型", "Type"),
                        lifecycle_state: w("生命周期", "Lifecycle"),
                        fact_state: t("cm.assetFact"),
                        model_id: w("型号", "Model"),
                        rack_id: w("机柜", "Rack"),
                        manufacturer_id: w("厂商", "Manufacturer"),
                      } as Record<string, string>
                    )[key]
                  }
                  : {label}
                  <X className="size-3" />
                </Button>
              ))}
            </div>
          )}
          <Sheet open={filterModel} onOpenChange={setFilterModel}>
            <SheetContent className="w-full overflow-y-auto sm:max-w-lg">
              <SheetHeader>
                <SheetTitle>{t("assetWork.modelFilter")}</SheetTitle>
                <SheetDescription>
                  {t("assetWork.modelFilterHelp")}
                </SheetDescription>
              </SheetHeader>
              <div className="p-4">
                <AssetModelFilter
                  assetType={type}
                  manufacturer={params.get("manufacturer_id") || undefined}
                  onSelect={(m) => {
                    update("model_id", m.model_id);
                    setFilterModel(false);
                  }}
                />
              </div>
            </SheetContent>
          </Sheet>
          {advanced && (
            <div className="grid gap-4 rounded-lg border p-4 sm:grid-cols-2 xl:grid-cols-4">
              <div className="space-y-2">
                <label className="text-sm">{t("assetWork.model")}</label>
                <div className="flex gap-2">
                  <Button
                    variant="outline"
                    onClick={() => setFilterModel(true)}
                  >
                    {t(
                      params.get("model_id")
                        ? "assetWork.modelSelected"
                        : "assetWork.modelFilter",
                    )}
                  </Button>
                  {params.get("model_id") && (
                    <Button
                      variant="ghost"
                      onClick={() => update("model_id", "")}
                    >
                      {t("cm.clear")}
                    </Button>
                  )}
                </div>
              </div>
              <div className="space-y-2">
                <label className="text-sm">{w("厂商", "Manufacturer")}</label>
                <Select
                  value={params.get("manufacturer_id") || "all"}
                  onValueChange={(v) =>
                    update("manufacturer_id", v === "all" ? "" : v)
                  }
                >
                  <SelectTrigger aria-label={w("厂商", "Manufacturer")}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all">
                      {w("全部厂商", "All manufacturers")}
                    </SelectItem>
                    {params.get("manufacturer_id") &&
                      !vendorItems.some(
                        (v) =>
                          v.manufacturer_id === params.get("manufacturer_id"),
                      ) && (
                        <SelectItem value={params.get("manufacturer_id")!}>
                          {w("已选厂商", "Selected manufacturer")}
                        </SelectItem>
                      )}
                    {vendorItems.map((v) => (
                      <SelectItem
                        value={v.manufacturer_id}
                        key={v.manufacturer_id}
                      >
                        {v.name}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <ErrorNotice
                  error={manufacturers.error}
                  retry={() => void manufacturers.refetch()}
                />
                {manufacturers.hasNextPage && (
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={manufacturers.isFetchingNextPage}
                    onClick={() => void manufacturers.fetchNextPage()}
                  >
                    {w("加载更多厂商", "Load more manufacturers")}
                  </Button>
                )}
              </div>
              <div className="space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <label className="text-sm">{t("cm.lifecycle")}</label>
                  <label className="flex items-center gap-2 text-xs text-muted-foreground">
                    <Checkbox
                      checked={showLifecycle || !!state}
                      disabled={!!state}
                      onCheckedChange={(checked) =>
                        setShowLifecycle(checked === true)
                      }
                    />
                    {t("cm.showLifecycle")}
                  </label>
                </div>
                <Select
                  value={state || "all"}
                  onValueChange={(v) =>
                    update("lifecycle_state", v === "all" ? "" : v)
                  }
                >
                  <SelectTrigger aria-label={t("cm.lifecycle")}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all">{t("assetWork.all")}</SelectItem>
                    {[
                      "planned",
                      "ordered",
                      "received",
                      "inventoried",
                      "installed",
                      "commissioned",
                      "operational",
                      "maintenance",
                      "retired",
                      "replaced",
                    ].map((v) => (
                      <SelectItem value={v} key={v}>
                        {t("cm." + v, { defaultValue: v })}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-2">
                <label className="text-sm">{t("cm.assetFact")}</label>
                <Select
                  value={params.get("fact_state") || "all"}
                  onValueChange={(v) =>
                    update("fact_state", v === "all" ? "" : v)
                  }
                >
                  <SelectTrigger aria-label={t("cm.fact")}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="all">{t("assetWork.all")}</SelectItem>
                    {["planned", "expected", "observed", "verified"].map(
                      (v) => (
                        <SelectItem value={v} key={v}>
                          {t("cm.fact_" + v)}
                        </SelectItem>
                      ),
                    )}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-2">
                <label className="text-sm">{t("assetWork.location")}</label>
                <AssetPicker
                  value={params.get("rack_id") || ""}
                  onChange={(v) => update("rack_id", v)}
                  assetType="rack"
                />
              </div>
            </div>
          )}
          <ErrorNotice error={query.error} retry={() => void query.refetch()} />
          {chosen.length > 0 && (
            <div className="flex flex-wrap items-center gap-3 rounded-lg border bg-surface p-3">
              <span className="mr-auto text-sm font-medium">
                {t("bulk.selected", { count: chosen.length })}
                <span className="mt-1 block text-xs font-normal text-muted-foreground">
                  {w(
                    `本页 ${visibleChosen} 项，其余 ${chosen.length - visibleChosen} 项来自其他页或筛选范围`,
                    `${visibleChosen} on this page; ${chosen.length - visibleChosen} from other pages or filters`,
                  )}
                </span>
              </span>
              <Button
                size="sm"
                variant="outline"
                disabled={
                  !canBind ||
                  chosen.length > 200 ||
                  new Set(chosen.map((a) => a.asset_type)).size > 1
                }
                title={
                  chosen.length > 200
                    ? t("bulk.limit")
                    : new Set(chosen.map((a) => a.asset_type)).size > 1
                      ? t("bulk.sameType")
                      : undefined
                }
                onClick={() => setBinding(chosen)}
              >
                {t("bulk.bind")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={
                  !scope.data?.permissions.includes("cmdb.assets.update") ||
                  chosen.length > 1000
                }
                onClick={() => setBatchEdit(chosen)}
              >
                {t("assetWork.batchEdit")}
              </Button>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button size="sm" variant="outline">
                    {w("更多操作", "More actions")}
                    <MoreHorizontal className="size-3.5" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem
                    disabled={
                      !scope.data?.permissions.includes("cmdb.assets.update") ||
                      chosen.length > 200
                    }
                    onSelect={() => setBatchAssign(chosen)}
                  >
                    {t("retirement.assignTitle")}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    disabled={
                      !scope.data?.permissions.includes("cmdb.assets.retire") ||
                      chosen.length > 200
                    }
                    onSelect={() => setBatchRetire(chosen)}
                  >
                    {t("retirement.batchTitle")}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
              <Button
                size="sm"
                variant="outline"
                onClick={() => {
                  const fields = [
                    "asset_id",
                    "display_name",
                    "asset_type",
                    "fact_state",
                    "lifecycle_state",
                    "model_name",
                    "variant_name",
                    "primary_serial",
                    "device_role",
                    "model_revision_id",
                    "revision",
                    "location",
                  ] as const;
                  const escape = (v: unknown) => {
                    let value = String(v ?? "");
                    if (/^[=+@-]/.test(value)) value = "'" + value;
                    return '"' + value.replaceAll('"', '""') + '"';
                  };
                  const csv =
                    "\uFEFF" +
                    [
                      fields.join(","),
                      ...chosen.map((a) =>
                        fields
                          .map((k) =>
                            escape(
                              k === "location"
                                ? a.locations
                                    ?.map(
                                      (p) =>
                                        `${p.rack_name} / U${p.u_start} / ${p.fact_state}`,
                                    )
                                    .join("; ")
                                : a[k],
                            ),
                          )
                          .join(","),
                      ),
                    ].join("\r\n");
                  const url = URL.createObjectURL(
                    new Blob([csv], { type: "text/csv;charset=utf-8" }),
                  );
                  const a = document.createElement("a");
                  a.href = url;
                  a.download = "keel-assets.csv";
                  a.click();
                  URL.revokeObjectURL(url);
                }}
              >
                {t("bulk.export")}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                onClick={() =>
                  setSelection({ scope: selectionScope, assets: {} })
                }
              >
                {t("bulk.clear")}
              </Button>
            </div>
          )}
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
                          style={
                            h.column.id === "selection"
                              ? { width: 40, minWidth: 40, maxWidth: 40 }
                              : undefined
                          }
                          className="h-11 whitespace-nowrap bg-muted/40 text-xs first:sticky first:left-0 first:z-10 first:bg-surface group-hover:first:bg-muted group-data-[state=selected]:first:bg-muted [&:nth-child(2)]:sticky [&:nth-child(2)]:left-10 [&:nth-child(2)]:z-10 [&:nth-child(2)]:bg-surface group-hover:[&:nth-child(2)]:bg-muted group-data-[state=selected]:[&:nth-child(2)]:bg-muted"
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
                      onClick={(e) => {
                        previewTrigger.current = e.currentTarget;
                        setPreview(row.original);
                      }}
                      tabIndex={0}
                      aria-label={w(
                        `预览资产：${row.original.display_name}`,
                        `Preview asset: ${row.original.display_name}`,
                      )}
                      data-state={row.getIsSelected() ? "selected" : undefined}
                      onKeyDown={(e) => {
                        if (
                          e.target === e.currentTarget &&
                          (e.key === "Enter" || e.key === " ")
                        ) {
                          e.preventDefault();
                          previewTrigger.current = e.currentTarget;
                          setPreview(row.original);
                        }
                      }}
                      className="group cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
                    >
                      {row.getVisibleCells().map((cell) => (
                        <TableCell
                          key={cell.id}
                          style={
                            cell.column.id === "selection"
                              ? { width: 40, minWidth: 40, maxWidth: 40 }
                              : undefined
                          }
                          className="whitespace-nowrap py-2.5 text-[13px] first:sticky first:left-0 first:z-10 first:bg-surface group-hover:first:bg-muted group-data-[state=selected]:first:bg-muted [&:nth-child(2)]:sticky [&:nth-child(2)]:left-10 [&:nth-child(2)]:z-10 [&:nth-child(2)]:bg-surface group-hover:[&:nth-child(2)]:bg-muted group-data-[state=selected]:[&:nth-child(2)]:bg-muted"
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
                {t(filters.length ? "cm.noResults" : "cm.empty")}
              </h2>
              <p className="mt-2 max-w-lg text-sm leading-6 text-muted-foreground">
                {filters.length
                  ? w(
                      "调整或清除筛选，查看当前项目中的其他资产。",
                      "Adjust or clear filters to view other project assets.",
                    )
                  : t("cm.emptyHelp")}
              </p>
              <div className="mt-4 flex gap-2">
                <Button
                  variant="outline"
                  disabled={!permitted}
                  onClick={() => setCreate(true)}
                >
                  {t("cm.create")}
                </Button>
                <Button asChild variant="ghost">
                  <Link to="/kickoff">
                    {w("从工程开局导入", "Open Kickoff")}
                  </Link>
                </Button>
              </div>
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
      {binding && binding.length > 0 && selection.scope === selectionScope && (
        <ModelBinding
          asset={binding[0]}
          assets={binding}
          onClose={() => {
            setBinding(undefined);
            setSelection({ scope: selectionScope, assets: {} });
          }}
        />
      )}
      {batchAssign && selection.scope === selectionScope && (
        <AssetBatchEdit
          mode="assign"
          assets={batchAssign}
          onClose={() => {
            setBatchAssign(undefined);
            setSelection({ scope: selectionScope, assets: {} });
          }}
        />
      )}
      {batchRetire && selection.scope === selectionScope && (
        <AssetBatchEdit
          mode="retire"
          assets={batchRetire}
          onClose={() => {
            setBatchRetire(undefined);
            setSelection({ scope: selectionScope, assets: {} });
          }}
        />
      )}
      {batchEdit && selection.scope === selectionScope && (
        <AssetBatchEdit
          assets={batchEdit}
          onClose={() => {
            setBatchEdit(undefined);
            setSelection({ scope: selectionScope, assets: {} });
          }}
        />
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
        <SheetContent
          className="w-full overflow-y-auto sm:max-w-lg"
          onCloseAutoFocus={(e) => {
            e.preventDefault();
            previewTrigger.current?.focus();
          }}
        >
          <SheetHeader>
            <SheetTitle>{preview?.display_name}</SheetTitle>
            <SheetDescription>{t("cm.preview")}</SheetDescription>
          </SheetHeader>
          {preview && (
            <div className="space-y-6 p-6">
              <AssetQuickPreview asset={preview} />
              <Button asChild variant="outline">
                <Link
                  to={
                    "/cmdb/assets/" +
                    preview.asset_id +
                    "?" +
                    new URLSearchParams({
                      return_to:
                        window.location.pathname + window.location.search,
                    })
                  }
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
