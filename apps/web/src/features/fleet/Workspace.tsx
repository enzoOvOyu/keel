import { useMemo } from "react";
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
  Cpu,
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
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { DateValue, ErrorNotice } from "../admin/common";
import { useSession } from "../auth/session";
import { ServerDetail } from "./ServerDetail";
import { useFleetScopes } from "./query";

type Schema = components["schemas"];
type View = "overview" | "servers" | "gpus" | "exceptions";
type Params = paths["/fleet/inventory"]["get"]["parameters"]["query"];
export type FleetServer = Schema["FleetServer"];

const views = ["overview", "servers", "gpus", "exceptions"] as const;

export function useFleetText() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}

function linkToServer(
  project: string,
  deployment: string | undefined,
  asset: string,
  back: string,
  gpu?: string,
  readAt?: string,
) {
  const query = new URLSearchParams({ project_id: project, return_to: back });
  if (deployment) query.set("deployment_id", deployment);
  if (readAt) query.set("read_at", readAt);
  if (gpu) {
    query.set("detail", "gpu");
    query.set("gpu_id", gpu);
  }
  return "/fleet/servers/" + asset + "?" + query;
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
    servers: text("服务器", "Servers"),
    gpus: text("GPU 清单", "GPU inventory"),
    exceptions: text("异常", "Exceptions"),
  };
  const project = params.get("project_id") ?? "";
  const deployment = params.get("deployment_id") ?? undefined;
  const scope = params.get("scope") as Params["scope"] | null;
  const selected = scopes.find((s) => s.project_id === project);
  const q = params.get("q") ?? "";
  const filter = params.get("filter") as Params["filter"];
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
        | "fact_state",
        string | undefined
      >
    >,
  ) =>
    setParams(
      (previous) => {
        const filtered = new URLSearchParams(previous);
        filtered.delete("read_at");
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
  const link = (page: View, selectedFilter?: Params["filter"]) => {
    const next = new URLSearchParams(params);
    if (selectedFilter) next.set("filter", selectedFilter);
    else next.delete("filter");
    if (data?.as_of) next.set("read_at", data.as_of);
    return "/fleet/" + page + (next.size ? "?" + next : "");
  };
  const returnTo = "/fleet/" + view + (params.size ? "?" + params : "");
  const [rows, gpus] = useMemo(
    () => [
      result.data?.pages.flatMap((page) => page.items) ?? [],
      result.data?.pages.flatMap((page) => page.gpus) ?? [],
    ],
    [result.data],
  );
  const columns: ColumnDef<FleetServer>[] = [
    {
      accessorKey: "display_name",
      header: text("设备", "Device"),
      cell: ({ row: { original: row } }) => (
        <div>
          <Link
            className="font-medium hover:underline"
            to={linkToServer(
              row.project_id,
              row.deployment_id,
              row.asset_id,
              returnTo,
              undefined,
              data?.as_of,
            )}
          >
            {row.display_name}
          </Link>
          <p className="mt-1 text-xs text-muted-foreground">
            {[row.model_name, row.serial].filter(Boolean).join(" · ") ||
              kindLabel(row.asset_type, text)}
          </p>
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
            {row.rack_name
              ? row.rack_name + (row.u_start ? " · U" + row.u_start : "")
              : text("未定位", "Unlocated")}
          </p>
        </div>
      ),
    },
    {
      accessorKey: "gpu_count",
      header: "GPU",
      cell: ({ row: { original: row } }) => row.gpu_count || "—",
    },
    {
      id: "software",
      header: text("软件基线", "Software baseline"),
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
                  aria-label={text("搜索服务器", "Search servers")}
                  placeholder={text(
                    "名称、型号、序列号或 CI ID",
                    "Name, model, serial or CI ID",
                  )}
                />
              </label>
              <SelectFilter
                label={text("设备类型", "Device type")}
                value={query.asset_type ?? "all"}
                items={[
                  ["all", text("全部设备类型", "All device types")],
                  ...["server", "management_server", "compute_tray"].map(
                    (v): [string, string] => [v, kindLabel(v, text)],
                  ),
                ]}
                onChange={(v) =>
                  update({ asset_type: v === "all" ? undefined : v })
                }
              />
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
            <FleetTable columns={columns} rows={rows} />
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
  link: (view: View, filter?: Params["filter"]) => string;
}) {
  const text = useFleetText();
  const max = Math.max(1, ...values.models.map((model) => model.count));
  const metrics = [
    [text("登记服务器", "Registered servers"), values.servers, link("servers")],
    [
      text("实际服务器", "Observed servers"),
      values.actual_servers,
      link("servers", "actual"),
    ],
    [text("物理 GPU", "Physical GPUs"), values.physical_gpus, link("gpus")],
    [
      text("有软件观测", "With software observation"),
      values.with_software,
      link("servers", "software"),
    ],
  ] as const;
  return (
    <div className="space-y-5">
      <section
        className="grid overflow-hidden rounded-xl border bg-card sm:grid-cols-2 xl:grid-cols-4"
        aria-label={text("资产与覆盖", "Inventory and coverage")}
      >
        {metrics.map(([label, value, to]) => (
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
        ))}
      </section>
      <div className="grid gap-5 lg:grid-cols-[1.8fr_1fr]">
        <section className="rounded-xl border bg-card p-5">
          <h2 className="flex items-center gap-2 text-base font-semibold">
            <Server className="size-4 text-muted-foreground" />
            {text("服务器型号分布", "Server model distribution")}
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
                  "此范围暂无登记服务器。",
                  "No registered servers in this scope.",
                )}
              </p>
            )}
          </div>
        </section>
        <section className="rounded-xl border bg-card p-5">
          <h2 className="flex items-center gap-2 text-base font-semibold">
            <Cpu className="size-4 text-muted-foreground" />
            {text("数据核查", "Data checks")}
          </h2>
          <div className="mt-4 divide-y">
            {(
              [
                [
                  text("位置未登记", "Location missing"),
                  values.unlocated,
                  "unlocated",
                ],
                [
                  text("身份冲突", "Identity conflicts"),
                  values.identity_conflicts,
                  "identity_conflict",
                ],
              ] as const
            ).map(([label, value, filter]) => (
              <Link
                className="flex items-center justify-between gap-3 py-3 text-sm hover:text-primary"
                key={filter}
                to={link("exceptions", filter)}
              >
                <span>{label}</span>
                <span className="inline-flex items-center gap-2 font-semibold tabular-nums">
                  {value}
                  <ArrowUpRight className="size-3.5" />
                </span>
              </Link>
            ))}
          </div>
        </section>
      </div>
    </div>
  );
}

function FleetTable<T>({
  columns,
  rows,
}: {
  columns: ColumnDef<T>[];
  rows: T[];
}) {
  const text = useFleetText();
  const table = useReactTable({
    columns,
    data: rows,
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
          {table.getRowModel().rows.map((row) => (
            <TableRow key={row.id}>
              {row.getVisibleCells().map((cell) => (
                <TableCell className="py-3" key={cell.id}>
                  {flexRender(cell.column.columnDef.cell, cell.getContext())}
                </TableCell>
              ))}
            </TableRow>
          ))}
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

function kindLabel(kind: string, text: (zh: string, en: string) => string) {
  switch (kind) {
    case "server":
      return text("服务器", "Server");
    case "management_server":
      return text("管理服务器", "Management server");
    case "compute_tray":
      return text("计算托盘", "Compute tray");
    default:
      return kind;
  }
}
