import { Fragment, useMemo, useRef, useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import {
  flexRender,
  getCoreRowModel,
  useReactTable,
  type ColumnDef,
} from "@tanstack/react-table";
import {
  ArrowDownRight,
  ArrowLeft,
  ArrowUpRight,
  Layers3,
  Search,
  Server,
} from "lucide-react";
import { Link, Navigate, useParams, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { api, APIError, unwrap } from "@keel/api-client/index";
import type { components, paths } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { DateValue, ErrorNotice } from "../admin/common";
import { useSession } from "../auth/session";
import {
  deviceLocation,
  deviceTypeLabel,
  fleetKindLabel,
  fleetKinds,
  FleetMeasures,
  linkToServer,
  ProvisionEvidence,
  provisionStateLabel,
  provisionTargetHref,
  type FleetServer,
} from "./presentation";
import { ServerDetail } from "./ServerDetail";
import { useFleetScopes } from "./query";

type Schema = components["schemas"];
type View = "overview" | "servers" | "gpus" | "exceptions";
type Params = paths["/fleet/inventory"]["get"]["parameters"]["query"];
type FleetKind = (typeof fleetKinds)[number];

const views = ["overview", "servers", "gpus", "exceptions"] as const;

export function useFleetText() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}

function SelectFilter({
  label,
  value,
  onChange,
  items,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  items: [string, string][];
}) {
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger
        aria-label={label}
        className="w-full sm:w-auto sm:min-w-36"
      >
        <SelectValue placeholder={label} />
      </SelectTrigger>
      <SelectContent>
        {items.map(([key, text]) => (
          <SelectItem key={key} value={key}>
            {text}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

export function FleetWorkspace() {
  const { view, assetId } = useParams();
  const [params] = useSearchParams();
  const text = useFleetText();
  const scopes = useFleetScopes();
  if (scopes.error)
    return <ErrorNotice error={scopes.error} retry={() => scopes.refetch()} />;
  if (scopes.isPending) return <Skeleton className="h-72" />;
  if (!scopes.data.items.length)
    return (
      <p className="py-12 text-center text-muted-foreground" role="alert">
        {text(
          "你没有可访问的服务器舰队范围。",
          "You have no authorized fleet scopes.",
        )}
      </p>
    );
  if (assetId)
    return (
      <ServerDetail
        key={assetId + params.get("project_id") + params.get("deployment_id")}
        assetId={assetId}
      />
    );
  if (!view)
    return (
      <Navigate
        to={"/fleet/overview" + (params.size ? "?" + params : "")}
        replace
      />
    );
  if (!(views as readonly string[]).includes(view))
    return <Navigate to="/fleet/overview" replace />;
  return <FleetInventory view={view as View} scopes={scopes.data.items} />;
}

function FleetInventory({
  view,
  scopes,
}: {
  view: View;
  scopes: Schema["FleetScope"][];
}) {
  const text = useFleetText();
  const { session } = useSession();
  const [params, setParams] = useSearchParams();
  const labels = {
    overview: text("舰队总览", "Fleet overview"),
    servers: text("设备清单", "Device inventory"),
    gpus: text("GPU 清单", "GPU inventory"),
    exceptions: text("异常", "Exceptions"),
  };
  const project = params.get("project_id") ?? "";
  const deployment = params.get("deployment_id") ?? undefined;
  const scope = params.get("scope") as Params["scope"] | null;
  const selected = scopes.find((s) => s.project_id === project);
  const q = params.get("q") ?? "";
  const filter = params.get("filter") as Params["filter"];
  const fleetKind = (params.get("fleet_kind") ||
    undefined) as Params["fleet_kind"];
  const parent = params.get("parent_asset_ci_id") || undefined;
  const valid =
    (scope === "authorized" && !project && !deployment) ||
    (scope === "project" && !!selected && !deployment) ||
    (scope === "deployment" &&
      !!selected?.deployments.some((d) => d.deployment_id === deployment));
  const query: Params = {
    scope: scope ?? "authorized",
    view,
    project_id: project || undefined,
    deployment_id: deployment,
    q: q || undefined,
    asset_type: (params.get("asset_type") || undefined) as Params["asset_type"],
    fleet_kind: view === "overview" ? undefined : fleetKind,
    parent_asset_ci_id: view === "overview" ? undefined : parent,
    fact_state: (params.get("fact_state") || undefined) as Params["fact_state"],
    filter: view !== "overview" && filter ? filter : undefined,
    read_at: params.get("read_at") || undefined,
    limit: 30,
  };
  const result = useInfiniteQuery({
    queryKey: ["fleet", "inventory", session?.user.user_id, scopes, query],
    enabled: valid,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fleet/inventory", {
          signal,
          params: { query: { ...query, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (page) => page.next_cursor,
    retry: false,
  });
  const update = (
    next: Partial<
      Record<
        | "scope"
        | "project_id"
        | "deployment_id"
        | "q"
        | "filter"
        | "asset_type"
        | "fleet_kind"
        | "parent_asset_ci_id"
        | "fact_state",
        string | undefined
      >
    >,
  ) =>
    setParams(
      (previous) => {
        const filtered = new URLSearchParams(previous);
        filtered.delete("read_at");
        if (next.scope !== undefined && project) {
          filtered.set("workspace_project_id", project);
          if (deployment) filtered.set("workspace_deployment_id", deployment);
          else filtered.delete("workspace_deployment_id");
        }
        for (const [key, val] of Object.entries(next)) {
          if (val) filtered.set(key, val);
          else filtered.delete(key);
        }
        return filtered;
      },
      { replace: true },
    );
  const rejected =
    result.error instanceof APIError &&
    [401, 403, 409].includes(result.error.status ?? 0);
  const data = rejected ? undefined : result.data?.pages[0];
  const link = (
    page: View,
    selectedFilter?: Params["filter"],
    kind?: FleetKind,
  ) => {
    const next = new URLSearchParams(params);
    if (selectedFilter) next.set("filter", selectedFilter);
    else next.delete("filter");
    if (kind) next.set("fleet_kind", kind);
    else if (page !== view) next.delete("fleet_kind");
    if (page === "overview" || page === "exceptions")
      next.delete("parent_asset_ci_id");
    if (page === "overview") {
      next.delete("q");
      next.delete("asset_type");
      next.delete("fact_state");
    }
    if (data?.as_of) next.set("read_at", data.as_of);
    return "/fleet/" + page + (next.size ? "?" + next : "");
  };
  const inventoryRoute = "/fleet/" + view + (params.size ? "?" + params : "");
  const returnParams = new URLSearchParams(params);
  if (data?.as_of) returnParams.set("read_at", data.as_of);
  const returnTo =
    "/fleet/" + view + (returnParams.size ? "?" + returnParams : "");
  const [rows, gpus] = useMemo(
    () => [
      result.data?.pages.flatMap((page) => page.items) ?? [],
      result.data?.pages.flatMap((page) => page.gpus) ?? [],
    ],
    [result.data],
  );
  const groupedRows = useMemo(() => {
    const rank = (row: FleetServer) =>
      row.fleet_kind ? fleetKinds.indexOf(row.fleet_kind) : fleetKinds.length;
    return [...rows].sort((a, b) => rank(a) - rank(b));
  }, [rows]);
  const [inspection, setInspection] = useState<{
    route: string;
    asset: FleetServer;
  }>();
  const inspectTrigger = useRef<string | null>(null);
  const inspected =
    data && inspection?.route === inventoryRoute
      ? rows.find(
          (row) =>
            row.asset_id === inspection.asset.asset_id &&
            row.project_id === inspection.asset.project_id &&
            row.deployment_id === inspection.asset.deployment_id,
        )
      : undefined;
  const detailHref = (asset: FleetServer) =>
    linkToServer(
      asset.project_id,
      asset.deployment_id,
      asset.asset_id,
      returnTo,
      undefined,
      data?.as_of,
    );
  const columns: ColumnDef<FleetServer>[] = [
    {
      accessorKey: "display_name",
      header: text("设备", "Device"),
      cell: ({ row: { original: row } }) => (
        <div>
          <Link className="font-medium hover:underline" to={detailHref(row)}>
            {row.display_name}
          </Link>
          <p className="mt-1 text-xs text-muted-foreground">
            {[row.model_name, row.serial].filter(Boolean).join(" · ") ||
              deviceTypeLabel(row, text)}
          </p>
          {row.parent_asset_name && (
            <p className="mt-1 text-xs text-muted-foreground">
              {row.parent_asset_name}
              {row.assembly_template_path && " · " + row.assembly_template_path}
            </p>
          )}
        </div>
      ),
    },
    {
      accessorKey: "project_name",
      header: text("项目 / 位置", "Project / location"),
      cell: ({ row: { original: row } }) => (
        <div>
          {row.project_name}
          {row.deployment_name ? " / " + row.deployment_name : ""}
          <p className="mt-1 text-xs text-muted-foreground">
            {deviceLocation(row, text)}
          </p>
        </div>
      ),
    },
    {
      id: "inventory",
      header: text("登记与预期", "Registered and expected"),
      cell: ({ row: { original: row } }) => (
        <FleetMeasures asset={row} text={text} compact />
      ),
    },
    {
      id: "software",
      header: text("软件观测", "Software observation"),
      cell: ({ row: { original: row } }) => (
        <div>
          {[row.software?.os, row.software?.gpu_driver]
            .filter(Boolean)
            .join(" · ") || "—"}
          {row.observed_at && (
            <p className="mt-1 text-xs text-muted-foreground">
              <DateValue value={row.observed_at} />
            </p>
          )}
        </div>
      ),
    },
    {
      id: "provision",
      header: "Provision",
      cell: ({ row: { original: row } }) => {
        const href = provisionTargetHref(row);
        const provision = row.permissions.provision ? row.provision : undefined;
        const stage = provision?.state || provision?.last_operation_state;
        if (!stage) return <span className="text-muted-foreground">—</span>;
        const label = provisionStateLabel(stage, text);
        return href ? (
          <Link className="text-sm text-primary hover:underline" to={href}>
            {label}
          </Link>
        ) : (
          label
        );
      },
    },
    {
      accessorKey: "fact_state",
      header: text("事实状态", "Fact state"),
      cell: ({ row: { original: row } }) => (
        <div className="flex flex-wrap items-center gap-2">
          <Badge variant="secondary">{factLabel(row.fact_state, text)}</Badge>
          {row.identity_conflict && (
            <Badge variant="outline">
              {text("身份冲突", "Identity conflict")}
            </Badge>
          )}
        </div>
      ),
    },
    {
      id: "inspect",
      header: () => (
        <span className="sr-only">{text("详情操作", "Detail actions")}</span>
      ),
      cell: ({ row: { original: row } }) => (
        <Button
          variant="ghost"
          size="sm"
          id={"fleet-inspect-" + row.asset_id}
          aria-label={text("快速查看 ", "Quick inspect ") + row.display_name}
          onClick={(event) => {
            inspectTrigger.current = event.currentTarget.id;
            setInspection({
              route: inventoryRoute,
              asset: row,
            });
          }}
        >
          {text("快速查看", "Quick inspect")}
          <ArrowUpRight />
        </Button>
      ),
    },
  ];
  const gpuCols: ColumnDef<Schema["FleetGpu"]>[] = [
    {
      accessorKey: "display_name",
      header: "GPU",
      cell: ({ row: { original: row } }) => (
        <div className="font-medium">
          {row.display_name}
          <p className="text-xs text-muted-foreground">{row.model_name}</p>
        </div>
      ),
    },
    {
      accessorKey: "gpu_uuid",
      header: "GPU UUID",
      cell: ({ row: { original: row } }) => (
        <code className="text-xs">{row.gpu_uuid || "—"}</code>
      ),
    },
    {
      accessorKey: "server_name",
      header: text("服务器", "Server"),
      cell: ({ row: { original: row } }) => (
        <Link
          className="hover:underline"
          to={linkToServer(
            row.project_id,
            row.deployment_id,
            row.asset_id,
            returnTo,
            row.ci_id,
            data?.as_of,
          )}
        >
          {row.server_name}
        </Link>
      ),
    },
    { accessorKey: "project_name", header: text("项目", "Project") },
    {
      accessorKey: "pci_bdf",
      header: "PCI BDF",
      cell: ({ row: { original: row } }) => row.pci_bdf || "—",
    },
    {
      accessorKey: "fact_state",
      header: text("事实状态", "Fact state"),
      cell: ({ row: { original: row } }) => factLabel(row.fact_state, text),
    },
  ];
  return (
    <div className="min-w-0 space-y-5">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="mb-1 flex items-center gap-2 text-sm text-muted-foreground">
            <Layers3 className="size-4" />
            {text("服务器舰队", "Server Fleet")}
          </p>
          <h1>{labels[view]}</h1>
        </div>
        <div className="flex flex-wrap gap-2">
          <SelectFilter
            label={text("查询范围", "Scope")}
            value={scope === "authorized" ? "authorized" : project || "none"}
            items={[
              ["none", text("选择项目范围", "Choose scope")],
              ["authorized", text("全部授权项目", "All authorized projects")],
              ...scopes.map((s): [string, string] => [
                s.project_id,
                s.project_name,
              ]),
            ]}
            onChange={(value) => {
              const next = scopes.find((item) => item.project_id === value);
              update({
                scope:
                  value === "authorized"
                    ? "authorized"
                    : next
                      ? "project"
                      : undefined,
                project_id: next?.project_id,
                deployment_id: undefined,
                filter: undefined,
                parent_asset_ci_id: undefined,
              });
            }}
          />
          {selected && !!selected.deployments.length && (
            <SelectFilter
              label={text("部署范围", "Deployment")}
              value={deployment || "project"}
              items={[
                ["project", text("项目汇总", "Authorized project totals")],
                ...selected.deployments.map((d): [string, string] => [
                  d.deployment_id,
                  d.name,
                ]),
              ]}
              onChange={(value) =>
                update({
                  scope: value === "project" ? "project" : "deployment",
                  deployment_id: value === "project" ? undefined : value,
                  parent_asset_ci_id: undefined,
                })
              }
            />
          )}
        </div>
      </header>
      <nav
        className="flex gap-1 border-b"
        aria-label={text("舰队视图", "Fleet views")}
      >
        {views.map((page) => (
          <Link
            key={page}
            aria-current={page === view ? "page" : undefined}
            className={
              "border-b-2 px-3 py-2.5 text-sm font-medium focus-visible:outline-ring " +
              (view === page
                ? "border-primary text-foreground"
                : "border-transparent text-muted-foreground hover:text-foreground")
            }
            to={link(page)}
          >
            {labels[page]}
          </Link>
        ))}
      </nav>
      {!valid ? (
        <div className="rounded-xl border border-dashed p-12 text-center text-sm text-muted-foreground">
          {text(
            "选择项目范围以查看服务器、GPU 和异常。",
            "Choose a scope to view servers, GPUs and exceptions.",
          )}
        </div>
      ) : (
        <>
          {view !== "overview" && (
            <div className="flex flex-wrap gap-2">
              <label className="relative block min-w-64 flex-1">
                <Search className="absolute left-3 top-2.5 size-4 text-muted-foreground" />
                <Input
                  className="pl-9"
                  type="search"
                  value={q}
                  maxLength={160}
                  onChange={(e) => update({ q: e.target.value })}
                  aria-label={text("搜索设备", "Search devices")}
                  placeholder={text(
                    "名称、型号、序列号或 CI ID",
                    "Name, model, serial or CI ID",
                  )}
                />
              </label>
              {view !== "gpus" && (
                <SelectFilter
                  label={text("设备类型", "Device type")}
                  value={fleetKind ?? "all"}
                  items={[
                    ["all", text("全部设备类型", "All device types")],
                    ...fleetKinds
                      .filter((kind) => kind !== "rack_member" || !!parent)
                      .map((kind): [string, string] => [
                        kind,
                        fleetKindLabel(kind, text),
                      ]),
                  ]}
                  onChange={(v) =>
                    update({
                      fleet_kind: v === "all" ? undefined : v,
                      asset_type: undefined,
                    })
                  }
                />
              )}
              {parent && (
                <Button
                  variant="outline"
                  onClick={() =>
                    update({
                      parent_asset_ci_id: undefined,
                      fleet_kind: undefined,
                    })
                  }
                >
                  {text("清除整柜成员范围", "Clear rack member scope")}
                </Button>
              )}
              {view === "servers" && (
                <SelectFilter
                  label={text("事实状态", "Fact state")}
                  value={query.fact_state ?? "all"}
                  items={[
                    ["all", text("全部事实状态", "All fact states")],
                    ...["planned", "observed", "verified"].map(
                      (v): [string, string] => [v, factLabel(v, text)],
                    ),
                  ]}
                  onChange={(v) =>
                    update({ fact_state: v === "all" ? undefined : v })
                  }
                />
              )}
              {filter && (
                <Button
                  variant="outline"
                  onClick={() => update({ filter: undefined })}
                >
                  {text("清除下钻筛选", "Clear drill-down filter")}
                </Button>
              )}
            </div>
          )}
          {result.error && (
            <ErrorNotice
              error={result.error}
              retry={() => {
                if (rejected && params.has("read_at")) update({});
                else void result.refetch();
              }}
            />
          )}
          {result.isPending && <Skeleton className="h-60" />}
          {view === "overview" && data?.summary && (
            <FleetSummary values={data.summary} link={link} />
          )}
          {(view === "servers" || view === "exceptions") && data && (
            <FleetTable
              columns={columns}
              rows={groupedRows}
              getRowId={(row) =>
                [row.project_id, row.deployment_id, row.asset_id].join(":")
              }
              group={(row) => fleetKindLabel(row.fleet_kind ?? "", text)}
            />
          )}
          {view === "gpus" && data && (
            <FleetTable columns={gpuCols} rows={gpus} />
          )}
          {data && (
            <footer className="flex items-center justify-between gap-3 text-xs text-muted-foreground">
              <span>
                {text("读取时间", "Read time")} <DateValue value={data.as_of} />
              </span>
              {result.hasNextPage && (
                <Button
                  variant="outline"
                  size="sm"
                  disabled={result.isFetchingNextPage}
                  onClick={() => void result.fetchNextPage()}
                >
                  {text("加载更多", "Load more")}
                </Button>
              )}
            </footer>
          )}
          <Sheet
            open={!!inspected}
            onOpenChange={(open) => {
              if (!open) setInspection(undefined);
            }}
          >
            {inspected && (
              <SheetContent
                className="w-full overflow-y-auto sm:max-w-lg"
                onCloseAutoFocus={(event) => {
                  const id = inspectTrigger.current;
                  inspectTrigger.current = null;
                  if (!id) return;
                  event.preventDefault();
                  document.getElementById(id)?.focus();
                }}
              >
                <SheetHeader>
                  <SheetTitle className="break-words pr-6">
                    {inspected.display_name}
                  </SheetTitle>
                  <SheetDescription>
                    {[
                      deviceTypeLabel(inspected, text),
                      inspected.project_name,
                      inspected.deployment_name,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </SheetDescription>
                </SheetHeader>
                <div className="space-y-4 px-4">
                  <div className="space-y-2 text-sm">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge variant="outline">
                        {factLabel(inspected.fact_state, text)}
                      </Badge>
                      {inspected.identity_conflict && (
                        <Badge variant="destructive">
                          {text("身份冲突", "Identity conflict")}
                        </Badge>
                      )}
                    </div>
                    <p>
                      {[
                        inspected.model_name,
                        inspected.serial,
                        deviceLocation(inspected, text),
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </p>
                    {inspected.parent_asset_name && (
                      <p className="text-muted-foreground">
                        {inspected.parent_asset_name}
                      </p>
                    )}
                    {inspected.observed_at && (
                      <p className="text-muted-foreground">
                        {text("软件观测时间", "Software observed at")} ·{" "}
                        <DateValue value={inspected.observed_at} />
                      </p>
                    )}
                  </div>
                  <FleetMeasures asset={inspected} text={text} />
                  <ProvisionEvidence asset={inspected} text={text} />
                </div>
                <SheetFooter>
                  <Button asChild>
                    <Link to={detailHref(inspected)}>
                      {text("打开完整详情", "Open full details")}{" "}
                      <ArrowUpRight />
                    </Link>
                  </Button>
                </SheetFooter>
              </SheetContent>
            )}
          </Sheet>
        </>
      )}
    </div>
  );
}

function FleetSummary({
  values,
  link,
}: {
  values: Schema["FleetSummary"];
  link: (view: View, filter?: Params["filter"], kind?: FleetKind) => string;
}) {
  const text = useFleetText();
  const max = Math.max(1, ...values.models.map((model) => model.count));
  const metrics = [
    [text("登记设备", "Registered devices"), values.devices, link("servers")],
    [
      text("有现场事实", "With field facts"),
      values.actual_devices,
      link("servers", "actual"),
    ],
    [text("物理 GPU", "Physical GPUs"), values.physical_gpus, link("gpus")],
    [
      text("有软件观测", "With software observation"),
      values.with_software,
      link("servers", "software"),
    ],
  ] as const;
  const counts = [
    ["gpu_server", values.gpu_servers],
    ["rack_scale", values.rack_scale_systems],
    ["cpu_server", values.cpu_servers],
    ["storage", values.storage_devices],
    ["compute_tray", values.compute_trays],
  ] as const;
  const checks = [
    [text("位置未登记", "Location missing"), values.unlocated, "unlocated"],
    [
      text("身份冲突", "Identity conflicts"),
      values.identity_conflicts,
      "identity_conflict",
    ],
    [
      text("GPU 登记与型号预期有差异", "GPU inventory differs from model"),
      values.gpu_inventory_gaps,
      "gpu_inventory_gap",
    ],
  ] as const;
  return (
    <div className="space-y-5">
      <section className="rounded-xl border bg-card p-5">
        <h2 className="text-base font-semibold">
          {text("待核查", "Needs review")}
        </h2>
        <div className="mt-2 grid gap-x-6 sm:grid-cols-2 xl:grid-cols-3">
          {checks.map(
            ([label, value, filter]) =>
              value !== undefined && (
                <Link
                  className="flex items-center justify-between gap-3 border-b py-3 text-sm hover:text-primary"
                  key={filter}
                  to={link("exceptions", filter)}
                >
                  <span>{label}</span>
                  <span className="inline-flex items-center gap-2 font-semibold tabular-nums">
                    {value.toLocaleString()}
                    <ArrowUpRight className="size-3.5" />
                  </span>
                </Link>
              ),
          )}
        </div>
      </section>
      <section
        className="grid overflow-hidden rounded-xl border bg-card sm:grid-cols-2 xl:grid-cols-4"
        aria-label={text("资产与覆盖", "Inventory and coverage")}
      >
        {metrics.map(
          ([label, value, to]) =>
            value !== undefined && (
              <Link
                className="group border-b p-5 transition-colors hover:bg-muted/60 sm:border-r xl:border-b-0"
                to={to}
                key={label}
              >
                <div className="flex items-center justify-between gap-2 text-sm text-muted-foreground">
                  {label}
                  <ArrowDownRight className="size-4 transition-transform group-hover:translate-x-0.5" />
                </div>
                <div className="mt-3 text-3xl font-semibold tabular-nums">
                  {value.toLocaleString()}
                </div>
              </Link>
            ),
        )}
      </section>
      <div className="grid gap-5 lg:grid-cols-[1fr_1.5fr]">
        <section className="rounded-xl border bg-card p-5">
          <h2 className="text-base font-semibold">
            {text("设备类型", "Device types")}
          </h2>
          <div className="mt-2 divide-y">
            {counts.map(
              ([kind, count]) =>
                count !== undefined && (
                  <Link
                    key={kind}
                    className="flex items-center justify-between gap-3 py-3 text-sm hover:text-primary"
                    to={link("servers", undefined, kind)}
                  >
                    <span>{fleetKindLabel(kind, text)}</span>
                    <span className="inline-flex items-center gap-2 font-semibold tabular-nums">
                      {count.toLocaleString()}{" "}
                      <ArrowUpRight className="size-3.5" />
                    </span>
                  </Link>
                ),
            )}
          </div>
        </section>
        <section className="rounded-xl border bg-card p-5">
          <h2 className="flex items-center gap-2 text-base font-semibold">
            <Server className="size-4 text-muted-foreground" />
            {text("设备型号分布", "Device model distribution")}
          </h2>
          <div className="mt-5 space-y-3">
            {values.models.map(({ name, count }) => (
              <div key={name}>
                <div className="mb-1 flex justify-between gap-3 text-sm">
                  <span className="truncate">
                    {name || text("未登记型号", "Model not recorded")}
                  </span>
                  <span className="tabular-nums">{count}</span>
                </div>
                <div className="h-1.5 rounded bg-muted">
                  <div
                    className="h-full rounded bg-primary"
                    style={{ width: (count / max) * 100 + "%" }}
                  />
                </div>
              </div>
            ))}
            {!values.models.length && (
              <p className="text-sm text-muted-foreground">
                {text(
                  "此范围暂无登记设备。",
                  "No registered devices in this scope.",
                )}
              </p>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}

function FleetTable<T>({
  columns,
  rows,
  getRowId,
  group,
}: {
  columns: ColumnDef<T>[];
  rows: T[];
  getRowId?: (row: T) => string;
  group?: (row: T) => string;
}) {
  const text = useFleetText();
  const table = useReactTable({
    columns,
    data: rows,
    getRowId,
    getCoreRowModel: getCoreRowModel(),
  });
  return (
    <div className="overflow-auto rounded-xl border bg-card">
      <Table>
        <TableHeader>
          {table.getHeaderGroups().map((header) => (
            <TableRow key={header.id}>
              {header.headers.map((cell) => (
                <TableHead key={cell.id}>
                  {flexRender(cell.column.columnDef.header, cell.getContext())}
                </TableHead>
              ))}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {table.getRowModel().rows.map((row, index) => {
            const label = group?.(row.original);
            return (
              <Fragment key={row.id}>
                {label &&
                  (index === 0 || label !== group?.(rows[index - 1])) && (
                    <TableRow className="bg-muted/50">
                      <TableHead
                        colSpan={columns.length}
                        className="h-8 text-xs"
                      >
                        {label}
                      </TableHead>
                    </TableRow>
                  )}
                <TableRow>
                  {row.getVisibleCells().map((cell) => (
                    <TableCell className="py-3" key={cell.id}>
                      {flexRender(
                        cell.column.columnDef.cell,
                        cell.getContext(),
                      )}
                    </TableCell>
                  ))}
                </TableRow>
              </Fragment>
            );
          })}
          {!rows.length && (
            <TableRow>
              <TableCell
                colSpan={columns.length}
                className="h-24 text-center text-muted-foreground"
              >
                {text(
                  "此范围没有匹配记录。",
                  "No matching records in this scope.",
                )}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </div>
  );
}

export function FleetBackLink({ to }: { to: string }) {
  const text = useFleetText();
  return (
    <Button asChild variant="ghost" size="sm" className="-ml-2">
      <Link to={to}>
        <ArrowLeft />
        {text("返回舰队", "Back to Fleet")}
      </Link>
    </Button>
  );
}

export function factLabel(
  value: string,
  text: (zh: string, en: string) => string,
) {
  switch (value) {
    case "planned":
      return text("规划", "Planned");
    case "observed":
      return text("观测", "Observed");
    case "verified":
      return text("已核验", "Verified");
    case "expected":
      return text("型号预期", "Expected");
    default:
      return value || text("未知", "Unknown");
  }
}
