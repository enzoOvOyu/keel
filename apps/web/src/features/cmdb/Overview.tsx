import "./workspace-i18n";
import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { Link, useNavigate, useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import {
  Archive,
  ArrowUpRight,
  Box,
  Cable,
  FolderOpen,
  Layers3,
  RefreshCw,
  Search,
  GitBranch,
  Library,
  List,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";

import { useCatalogScope } from "./catalog-api";
import { FactRevision } from "./FactRevision";
import { AssetTypeIcon } from "./AssetOverview";
import { ErrorNotice, DateValue } from "../admin/common";
const OverviewCharts = lazy(() => import("./OverviewCharts"));

export function CMDBOverview() {
  const scope = useCatalogScope();
  return <ProjectOverview key={`${scope[1]}:${scope[2]}`} />;
}
function ProjectOverview() {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useCatalogScope();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const [versions, setVersions] = useState(
    () => !!params.get("cmdb_revision_id"),
  );
  const [search, setSearch] = useState("");
  const versionRegion = useRef<HTMLElement>(null);
  useEffect(() => {
    if (versions)
      versionRegion.current?.scrollIntoView({
        behavior: "smooth",
        block: "start",
      });
  }, [versions]);
  const overview = useQuery({
    queryKey: ["cmdb", ...scope, "project-overview"],
    enabled: !!scope[1],
    staleTime: 30_000,
    retry: false,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/overview", {
          signal,
          params: {
            query: {
              project_id: scope[1]!,
              deployment_id: scope[2] || undefined,
            },
          },
        }),
      ),
  });
  const recent = useQuery({
    queryKey: ["cmdb", ...scope, "overview-recent"],
    enabled: !!scope[1],
    retry: false,
    staleTime: 30_000,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          signal,
          params: {
            query: {
              project_id: scope[1]!,
              sort: "updated_at",
              order: "desc",
              limit: 8,
            },
          },
        }),
      ),
  });
  const data = overview.data;
  const featured =
    data?.type_counts
      .filter((item) => item.asset_type !== "cable")
      .slice(0, 2) || [];
  const metrics = data
    ? [
        ...(data.equipment_assets > 0 &&
        data.type_counts.filter((item) => item.asset_type !== "cable").length >
          1
          ? [
              {
                key: "equipment",
                label: w("设备与设施", "Equipment & facilities"),
                count: data.equipment_assets,
                icon: Box,
              },
            ]
          : []),
        ...(data.cable_assets > 0
          ? [
              {
                key: "cable",
                label: w("线缆资产", "Cable assets"),
                count: data.cable_assets,
                icon: Cable,
              },
            ]
          : []),
        ...(data.physical_gpu_count > 0
          ? [
              {
                key: "gpu",
                label: w("已登记物理 GPU", "Recorded physical GPUs"),
                count: data.physical_gpu_count,
                icon: Layers3,
              },
            ]
          : featured.map((item) => ({
              key: item.asset_type,
              label: t("cm." + item.asset_type, {
                defaultValue: item.asset_type,
              }),
              count: item.count,
              icon: Layers3,
            }))),
      ].slice(0, 3)
    : [];
  const coverage = data
    ? [
        {
          key: "model",
          label: w("型号配置", "Model configurations"),
          note: w("设备与设施", "Equipment & facilities"),
          recorded: data.coverage.model_bound,
          total: data.coverage.model_eligible,
        },
        {
          key: "placement",
          label: w("机柜落位", "Rack placements"),
          note: w(
            "服务器、网络及存储设备",
            "Compute, network and storage equipment",
          ),
          recorded: data.coverage.location_recorded,
          total: data.coverage.location_eligible,
        },
        {
          key: "serial",
          label: w("序列号", "Serial numbers"),
          note: w("设备与设施", "Equipment & facilities"),
          recorded: data.coverage.serial_recorded,
          total: data.coverage.serial_eligible,
        },
      ]
    : [];
  return (
    <div className="space-y-5">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <p className="mb-1.5 text-xs font-medium uppercase tracking-widest text-primary">
            CMDB
          </p>
          <h1 className="text-2xl font-semibold tracking-tight">
            {t("cmw.overview")}
          </h1>
          <p className="mt-2 text-sm text-muted-foreground">
            {w(
              "看清项目资产构成，连接规划与实际工程事实。",
              "Understand project assets, from planning to recorded engineering facts.",
            )}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            aria-expanded={versions}
            aria-controls="cmdb-fact-versions"
            onClick={() => setVersions((v) => !v)}
          >
            <Archive className="size-4" />
            {w("工程事实版本", "Fact versions")}
          </Button>
          <Button asChild>
            <Link to="/cmdb/assets">
              {w("查看资产", "View assets")}
              <ArrowUpRight className="size-4" />
            </Link>
          </Button>
        </div>
      </header>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <form
          className="relative w-full sm:max-w-md"
          onSubmit={(e) => {
            e.preventDefault();
            if (search.trim())
              navigate(`/cmdb/assets?q=${encodeURIComponent(search.trim())}`);
          }}
        >
          <Search className="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
          <Input
            aria-label={w("搜索项目资产", "Search project assets")}
            placeholder={w(
              "搜索设备名称、SN、CI ID、型号…",
              "Search hostname, serial, CI ID, model…",
            )}
            className="bg-card pl-9"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            disabled={!scope[1]}
          />
        </form>
        {data && (
          <div className="flex items-center gap-2 text-xs text-muted-foreground">
            <span>
              {w("更新于", "Updated")} <DateValue value={data.generated_at} />
            </span>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={w("刷新资产总览", "Refresh overview")}
              disabled={overview.isFetching || recent.isFetching}
              onClick={() => {
                void overview.refetch();
                void recent.refetch();
              }}
            >
              <RefreshCw
                className={`size-3.5 ${overview.isFetching ? "animate-spin" : ""}`}
              />
            </Button>
          </div>
        )}
      </div>
      {!scope[1] ? (
        <section className="rounded-xl border border-dashed bg-card p-10">
          <FolderOpen className="mb-4 size-8 text-muted-foreground" />
          <h2 className="font-semibold">{t("cm.needProject")}</h2>
          <Button asChild variant="outline" className="mt-4">
            <Link to="/projects">{t("cm.projects")}</Link>
          </Button>
        </section>
      ) : (
        <>
          <ErrorNotice
            error={overview.error}
            retry={() => void overview.refetch()}
          />
          {overview.isPending ? (
            <div className="space-y-5">
              <Skeleton className="h-44 rounded-xl" />
              <div className="grid gap-5 lg:grid-cols-2">
                <Skeleton className="h-80 rounded-xl" />
                <Skeleton className="h-80 rounded-xl" />
              </div>
            </div>
          ) : data && data.total_assets === 0 ? (
            <section className="flex min-h-80 flex-col items-center justify-center rounded-xl border bg-card p-8 text-center">
              <Box className="mb-4 size-10 text-primary/60" />
              <h2 className="text-lg font-semibold">
                {w("当前项目尚未登记资产", "No recorded project assets yet")}
              </h2>
              <p className="mt-2 max-w-md text-sm text-muted-foreground">
                {w(
                  "从工程开局生成或导入规划，资产入库后这里会自动呈现项目画像。",
                  "Generate or import a project plan in Kickoff. This overview fills from committed CMDB assets.",
                )}
              </p>
              <div className="mt-5 flex gap-2">
                <Button asChild>
                  <Link to="/kickoff">{w("进入工程开局", "Open Kickoff")}</Link>
                </Button>
                <Button asChild variant="outline">
                  <Link to="/cmdb/assets">
                    {w("资产清单", "Asset inventory")}
                  </Link>
                </Button>
              </div>
            </section>
          ) : (
            data && (
              <>
                <section className="overflow-hidden rounded-xl border border-t-2 border-t-primary bg-card">
                  <div className="grid gap-6 p-5 sm:p-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
                    <div className="border-border lg:border-r lg:pr-8">
                      <div className="flex items-center gap-2 text-sm text-muted-foreground">
                        <span className="size-2 rounded-full bg-primary" />
                        {w("项目登记资产", "Project inventory")}
                      </div>
                      <div className="mt-3 flex items-baseline gap-3">
                        <strong className="text-4xl font-semibold tracking-tight tabular-nums">
                          {data.total_assets.toLocaleString()}
                        </strong>
                        <span className="text-sm text-muted-foreground">
                          {w("项资产", "assets")}
                        </span>
                      </div>
                      <p className="mt-3 text-xs text-muted-foreground">
                        {data.type_counts.length}{" "}
                        {w(
                          "类资产 · 当前授权范围",
                          "asset types · authorized scope",
                        )}
                      </p>
                    </div>
                    <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
                      {metrics.map(({ key, label, count, icon: Icon }) => (
                        <div key={key} className="rounded-lg bg-muted/50 p-4">
                          <Icon className="mb-3 size-4 text-primary" />
                          <span className="block text-xs text-muted-foreground">
                            {label}
                          </span>
                          <strong className="mt-1 block text-2xl font-semibold tracking-tight tabular-nums">
                            {count.toLocaleString()}
                          </strong>
                        </div>
                      ))}
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-x-6 gap-y-2 border-t bg-muted/20 px-5 py-3 text-xs sm:px-6">
                    <span className="text-muted-foreground">
                      {w("资产事实", "Asset facts")}
                    </span>
                    {data.fact_counts.map((fact) => (
                      <Link
                        className="flex items-center gap-2 font-medium hover:text-primary"
                        key={fact.fact_state}
                        to={`/cmdb/assets?fact_state=${fact.fact_state}`}
                      >
                        <span>
                          {t(
                            fact.fact_state === "observed"
                              ? "cm.observedFact"
                              : "cm." + fact.fact_state,
                          )}
                        </span>
                        <span className="tabular-nums">
                          {fact.count.toLocaleString()}
                        </span>
                      </Link>
                    ))}
                  </div>
                </section>
                <Suspense fallback={<Skeleton className="h-80 rounded-xl" />}>
                  <OverviewCharts data={data} />
                </Suspense>
                <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)]">
                  <section className="rounded-xl border bg-card p-5 sm:p-6">
                    <div className="flex items-start justify-between gap-3">
                      <div>
                        <h2 className="font-semibold">
                          {w("工程信息登记", "Engineering information")}
                        </h2>
                        <p className="mt-1 text-xs text-muted-foreground">
                          {w(
                            "按适用范围登记，不代表验收进度",
                            "Registration within the applicable scope, not acceptance progress",
                          )}
                        </p>
                      </div>
                      <Box className="size-4 text-muted-foreground" />
                    </div>
                    <div className="mt-6 space-y-6">
                      {coverage.map((item) => (
                        <div key={item.key}>
                          <div className="flex items-center justify-between gap-3 text-sm">
                            <span className="font-medium">{item.label}</span>
                            <span className="tabular-nums">
                              {item.total
                                ? `${item.recorded.toLocaleString()} / ${item.total.toLocaleString()}`
                                : w("不适用", "Not applicable")}
                            </span>
                          </div>
                          <div
                            className="mt-2 h-1.5 overflow-hidden rounded-full bg-muted"
                            role="progressbar"
                            aria-label={item.label}
                            aria-valuemin={0}
                            aria-valuemax={item.total || 1}
                            aria-valuenow={item.recorded}
                          >
                            <div
                              className="h-full rounded-full bg-primary/75"
                              style={{
                                width: `${item.total ? (item.recorded / item.total) * 100 : 0}%`,
                              }}
                            />
                          </div>
                          <p className="mt-1.5 text-xs text-muted-foreground">
                            {item.note}
                          </p>
                        </div>
                      ))}
                    </div>
                  </section>
                  <section className="rounded-xl border bg-card p-5 sm:p-6">
                    <div className="mb-3 flex items-center justify-between gap-3">
                      <h2 className="font-semibold">
                        {w("最近资产动态", "Recent asset activity")}
                      </h2>
                      <Button asChild size="sm" variant="ghost">
                        <Link to="/cmdb/assets?sort=updated_at">
                          {w("全部动态", "All updates")}
                          <ArrowUpRight className="size-3.5" />
                        </Link>
                      </Button>
                    </div>
                    <ErrorNotice
                      error={recent.error}
                      retry={() => void recent.refetch()}
                    />
                    {recent.isPending ? (
                      <Skeleton className="h-56" />
                    ) : (
                      <div className="divide-y">
                        {recent.data?.items.map((asset) => (
                          <Link
                            key={asset.ci_id}
                            to={`/cmdb/assets/${asset.ci_id}`}
                            className="group flex items-center gap-3 rounded-md py-3 transition-colors hover:bg-muted/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                          >
                            <span className="rounded-lg border bg-muted/30 p-2 text-muted-foreground">
                              <AssetTypeIcon
                                type={asset.asset_type}
                                className="size-4"
                              />
                            </span>
                            <div className="min-w-0 flex-1">
                              <span className="block truncate text-sm font-medium group-hover:text-primary">
                                {asset.display_name}
                              </span>
                              <span className="mt-0.5 block truncate text-xs text-muted-foreground">
                                {t("cm." + asset.asset_type, {
                                  defaultValue: asset.asset_type,
                                })}
                                {asset.model_name && ` · ${asset.model_name}`}
                                {(recent.data?.items.filter(
                                  (item) =>
                                    item.display_name === asset.display_name,
                                ).length || 0) > 1 && (
                                  <span className="ml-2 font-mono">
                                    {asset.ci_id.slice(0, 8)}
                                  </span>
                                )}
                              </span>
                            </div>
                            <div className="shrink-0 text-right">
                              <Badge
                                variant="outline"
                                className="mb-1 text-[11px]"
                              >
                                {t(
                                  asset.fact_state === "observed"
                                    ? "cm.observedFact"
                                    : "cm." + asset.fact_state,
                                )}
                              </Badge>
                              <div className="text-[11px] text-muted-foreground">
                                <DateValue value={asset.updated_at} />
                              </div>
                            </div>
                          </Link>
                        ))}
                      </div>
                    )}
                  </section>
                </div>
              </>
            )
          )}
        </>
      )}
      <nav
        aria-label={w("工程工作入口", "Engineering shortcuts")}
        className="flex flex-wrap gap-2 border-t pt-4"
      >
        {[
          {
            path: "/cmdb/assets",
            label: w("资产清单", "Asset inventory"),
            icon: List,
          },
          {
            path: "/cmdb/models",
            label: w("型号目录", "Model catalog"),
            icon: Library,
          },
          { path: "/topology/global", label: "Topology", icon: GitBranch },
        ].map(({ path, label, icon: Icon }) => (
          <Button key={path} asChild variant="ghost" size="sm">
            <Link to={path}>
              <Icon className="size-4" />
              {label}
              <ArrowUpRight className="size-3" />
            </Link>
          </Button>
        ))}
      </nav>
      {versions && (
        <section
          id="cmdb-fact-versions"
          ref={versionRegion}
          className="scroll-mt-24"
        >
          <FactRevision />
        </section>
      )}
    </div>
  );
}
