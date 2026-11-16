import { DeliveryBadge } from "./DeliveryProgress";
import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "@/routing";
import {
  ArrowUpRight,
  Box,
  Cable,
  MapPin,
  Server,
  Network,
  Layers3,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { DateValue, CopyValue, ErrorNotice } from "../admin/common";
import { useCatalogScope } from "./catalog-api";
import { type Asset } from "./api";
import { ModelSpecification } from "./ModelProfile";
import { AssetMetrics } from "./AssetMetrics";
import { CableProfile } from "./CableProfile";

export function AssetTypeIcon({
  type,
  className,
}: {
  type: string;
  className?: string;
}) {
  const Icon =
    type === "cable"
      ? Cable
      : type === "rack" || type === "rack_scale_system"
        ? Layers3
        : ["switch", "router", "switch_tray"].includes(type)
          ? Network
          : type === "server" || type === "compute_tray"
            ? Server
            : Box;
  return <Icon className={className} />;
}

// The existing list projection supplies readable identity/location fields that
// the single-asset response may omit. Match CI and object revision exactly.
export function useAssetPresentation(asset?: Asset) {
  const scope = useCatalogScope();
  const projection = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "asset-presentation",
      asset?.ci_id,
      asset?.revision,
    ],
    enabled: !!asset,
    staleTime: 30_000,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          signal,
          params: { query: { q: asset!.ci_id, limit: 1 } },
        }),
      ),
  });
  const row = projection.data?.items.find(
    (v) => v.ci_id === asset?.ci_id && v.revision === asset?.revision,
  );
  return { asset: row ? { ...asset!, ...row } : asset, projection };
}

function Value({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="mt-1.5 break-words text-sm font-medium leading-6">
        {children}
      </dd>
    </div>
  );
}

export function AssetOverview({
  asset,
  onBind,
}: {
  asset: Asset;
  onBind?: () => void;
}) {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useCatalogScope();
  const source = asset.source_details;
  const unknown = w("未登记", "Not recorded");
  const model = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "asset-bound-model",
      asset.model_revision_id,
      asset.model_name,
      asset.manufacturer_id,
    ],
    enabled: !!asset.model_revision_id && !!asset.model_name,
    staleTime: 60_000,
    queryFn: async ({ signal }) => {
      // Resolve the directory identity by exact name AND canonical manufacturer;
      // never select a current/latest configuration in place of the bound revision.
      const result = unwrap(
        await api.GET("/cmdb/models", {
          signal,
          params: {
            query: {
              q: asset.model_name!,
              manufacturer_id: asset.manufacturer_id || undefined,
              limit: 50,
            },
          },
        }),
      );
      const exact = result.items.filter(
        (m) =>
          m.model_name === asset.model_name &&
          m.manufacturer_id === asset.manufacturer_id,
      );
      if (result.has_more || exact.length !== 1) return null;
      const identity = exact[0];
      const revision = unwrap(
        await api.GET("/cmdb/models/{modelId}/revisions/{revisionId}", {
          signal,
          params: {
            path: {
              modelId: identity.model_id,
              revisionId: asset.model_revision_id!,
            },
          },
        }),
      ).data;
      return { identity, revision };
    },
  });
  const geometry = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "asset-overview-geometry",
      asset.ci_id,
      asset.revision,
    ],
    enabled: asset.asset_type === "rack",
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/racks/{rackId}/geometry", {
          signal,
          params: { path: { rackId: asset.ci_id } },
        }),
      ).data,
  });
  const manufacturer = useQuery({
    queryKey: ["cmdb", ...scope, "asset-manufacturer", asset.manufacturer_id],
    enabled: !!asset.manufacturer_id,
    staleTime: 60_000,
    queryFn: async ({ signal }) => {
      // A displayed manufacturer must come from an exact canonical dictionary entry.
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/cmdb/manufacturers", {
            signal,
            params: { query: { limit: 100, cursor } },
          }),
        );
        const item = page.items.find(
          (v) => v.manufacturer_id === asset.manufacturer_id,
        );
        if (item) return item.name;
        cursor = page.next_cursor || undefined;
      } while (cursor);
      return null;
    },
  });
  const pairs = Object.entries(source?.engineering || {});
  const location = asset.locations || [];
  const rackId =
    asset.asset_type === "rack"
      ? asset.ci_id
      : location.length === 1
        ? location[0].rack_id
        : undefined;
  const topologyParams = new URLSearchParams({
    selected: asset.ci_id,
    selected_kind: "asset",
    return_to: window.location.pathname + window.location.search,
  });
  if (rackId) topologyParams.set("rack", rackId);
  if (asset.asset_type === "cable") topologyParams.set("cable", asset.ci_id);
  const topologyView =
    asset.asset_type === "cable" ? "cabling" : rackId ? "racks" : "global";

  return (
    <div className="space-y-5">
      <div className="grid gap-5 xl:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
        <section className="rounded-xl border bg-card p-5 sm:p-6">
          <div className="mb-5 flex items-center gap-2">
            <Box className="size-4 text-muted-foreground" />
            <h2 className="font-semibold">{w("设备身份", "Asset identity")}</h2>
          </div>
          <dl className="grid gap-x-8 gap-y-5 sm:grid-cols-2">
            <Value label={w("型号 / 配置", "Model / configuration")}>
              {asset.model_name || source?.model_name || unknown}
              {asset.variant_name && (
                <span className="mt-1 block text-xs text-muted-foreground">
                  {asset.variant_name}
                </span>
              )}
              {!asset.model_name && source?.model_name && (
                <Badge variant="outline" className="ml-2">
                  {asset.model_revision_id
                    ? w("来源型号文本", "Source model text")
                    : w("来源型号，未绑定配置", "Source model · unbound")}
                </Badge>
              )}
            </Value>
            <Value label={w("序列号", "Serial number")}>
              {asset.primary_serial || unknown}
              {asset.primary_serial && (
                <CopyValue value={asset.primary_serial} />
              )}
              {asset.identity_status &&
                asset.identity_status !== "verified" && (
                  <span className="mt-1 block text-xs text-muted-foreground">
                    {t("assetWork.identity_" + asset.identity_status)}
                  </span>
                )}
            </Value>
            <Value
              label={
                !manufacturer.data && source?.manufacturer
                  ? w("来源厂商", "Source manufacturer")
                  : w("厂商", "Manufacturer")
              }
            >
              {manufacturer.data || source?.manufacturer || unknown}
            </Value>
            <Value label={w("工程角色", "Engineering role")}>
              {asset.device_role
                ? t("cm." + asset.device_role, {
                    defaultValue: asset.device_role.replaceAll("_", " "),
                  })
                : source?.device_role || unknown}
            </Value>
            {asset.delivery_progress && (
              <Value label={w("实施进度", "Implementation progress")}>
                <DeliveryBadge progress={asset.delivery_progress} />
              </Value>
            )}
            <Value label={t("cm.assetFact")}>
              <Badge variant="outline" title={t("cm.assetFactHelp")}>
                {t("cm.fact_" + asset.fact_state)}
              </Badge>
            </Value>
            <Value label={w("最近更新", "Last updated")}>
              <DateValue value={asset.updated_at} />
            </Value>
          </dl>
          <details className="mt-5 border-t pt-4 text-xs">
            <summary className="cursor-pointer text-muted-foreground">
              {w("稳定身份与版本", "Stable identity and version")}
            </summary>
            <div className="mt-3 flex flex-wrap items-center gap-2">
              <span className="text-muted-foreground">
                {t("cm.lifecycle")}: {t("cm." + asset.lifecycle_state)}
              </span>
              <code className="break-all">{asset.ci_id}</code>
              <CopyValue value={asset.ci_id} />
              <span>
                · {w("对象版本", "Object revision")} {asset.revision}
              </span>
            </div>
          </details>
        </section>
        <section className="rounded-xl border bg-card p-5 sm:p-6">
          <div className="mb-5 flex items-center justify-between gap-3">
            <h2 className="flex items-center gap-2 font-semibold">
              <MapPin className="size-4 text-muted-foreground" />
              {asset.asset_type === "rack"
                ? w("机柜空间", "Rack geometry")
                : asset.asset_type === "cable"
                  ? w("端接与连接", "Terminations and connections")
                  : w("位置与落位", "Location and placement")}
            </h2>
            <Button asChild variant="ghost" size="sm">
              <Link to={`/topology/${topologyView}?${topologyParams}`}>
                {asset.asset_type === "cable"
                  ? w("查看端接", "View terminations")
                  : rackId
                    ? w("机柜视图", "Rack view")
                    : w("全局定位", "Locate in topology")}
                <ArrowUpRight className="size-3.5" />
              </Link>
            </Button>
          </div>
          {asset.asset_type === "rack" ? (
            <>
              <ErrorNotice
                error={geometry.error}
                retry={() => void geometry.refetch()}
              />
              {geometry.isPending ? (
                <Skeleton className="h-24" />
              ) : (
                <dl className="grid grid-cols-2 gap-5">
                  <Value label={w("容量", "Capacity")}>
                    {geometry.data?.rack_height_u != null
                      ? `${geometry.data.rack_height_u} U`
                      : unknown}
                  </Value>
                  <Value label={w("安装宽度", "Mounting width")}>
                    {geometry.data?.mounting_width_inches != null
                      ? `${geometry.data.mounting_width_inches}″`
                      : unknown}
                  </Value>
                  <Value label={w("可用深度", "Usable depth")}>
                    {geometry.data?.usable_depth_mm != null
                      ? `${geometry.data.usable_depth_mm} mm`
                      : unknown}
                  </Value>
                </dl>
              )}
            </>
          ) : asset.asset_type === "cable" ? (
            <div className="space-y-3 text-sm">
              <p>
                {w(
                  "按稳定线缆 ID 查看双端端接及远端对象。",
                  "Inspect both terminations and remote objects by stable cable ID.",
                )}
              </p>
              <p className="text-xs text-muted-foreground">
                {w(
                  "线缆不作为需要机柜落位的设备。",
                  "Cables do not require equipment rack placement.",
                )}
              </p>
            </div>
          ) : location.length ? (
            <div className="space-y-3">
              {location.map((p) => (
                <div
                  key={p.rack_id + p.fact_state + p.u_start}
                  className="flex items-center justify-between gap-3 rounded-lg bg-muted/40 p-3"
                >
                  <div>
                    <Link
                      className="font-medium hover:text-primary"
                      to={`/cmdb/assets/${p.rack_id}`}
                    >
                      {p.rack_name}
                    </Link>
                    <p className="mt-1 text-sm text-muted-foreground">
                      U {p.u_start} · {p.u_height} U
                    </p>
                  </div>
                  <Badge variant="outline">
                    {t("cm.fact_" + p.fact_state)}
                  </Badge>
                </div>
              ))}
            </div>
          ) : (
            <div className="rounded-lg border border-dashed p-4">
              <p className="text-sm text-muted-foreground">
                {w("尚无已登记落位", "No recorded placement")}
              </p>
              {source?.rack_name && (
                <p className="mt-3 text-sm">
                  {w("来源位置", "Source location")}: {source.rack_name}
                  {source.u_start != null && ` · U ${source.u_start}`}
                  <span className="mt-1 block text-xs text-muted-foreground">
                    {w(
                      "来源信息，不代表已确认占用",
                      "Source details, not validated occupancy",
                    )}
                  </span>
                </p>
              )}
            </div>
          )}
        </section>
      </div>
      {asset.asset_type !== "cable" && asset.asset_type !== "rack" && (
        <AssetMetrics id={asset.ci_id} />
      )}
      {asset.asset_type === "cable" && <CableProfile asset={asset} />}
      <section className="rounded-xl border bg-card p-5 sm:p-6">
        <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="font-semibold">
              {w("型号预期规格", "Model expectations")}
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {w(
                "来自精确绑定配置；不代表已发现或实装硬件",
                "From the exact bound configuration, not discovered or installed hardware",
              )}
            </p>
          </div>
          {model.data && (
            <Button asChild variant="outline" size="sm">
              <Link
                to={`/cmdb/models/${model.data.identity.model_id}?revision=${asset.model_revision_id}`}
              >
                {w("查看型号配置", "View model configuration")}
                <ArrowUpRight className="size-3.5" />
              </Link>
            </Button>
          )}
        </div>
        <ErrorNotice error={model.error} retry={() => void model.refetch()} />
        {model.isFetching ? (
          <Skeleton className="h-24" />
        ) : model.data ? (
          <ModelSpecification
            type={model.data.identity.model_type}
            data={model.data.revision}
          />
        ) : (
          !model.isError && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed p-4">
              <p className="text-sm text-muted-foreground">
                {asset.model_revision_id
                  ? w(
                      "配置已绑定，当前未取得可展示的精确型号资料。",
                      "A configuration is bound; exact model details are currently unavailable.",
                    )
                  : w(
                      "尚未绑定型号配置，已登记工程事实仍然有效。",
                      "No model configuration bound. Recorded engineering facts remain available.",
                    )}
              </p>
              {!asset.model_revision_id && onBind && (
                <Button variant="outline" size="sm" onClick={onBind}>
                  {w("关联型号配置", "Bind model configuration")}
                </Button>
              )}
            </div>
          )
        )}
      </section>
      {pairs.length > 0 && (
        <section className="rounded-xl border bg-card p-5 sm:p-6">
          <h2 className="font-semibold">
            {w("已登记工程信息", "Recorded engineering details")}
          </h2>
          <p className="mt-1 text-xs text-muted-foreground">
            {w(
              "保留来源中的规划信息，独立于型号预期规格。",
              "Source planning details remain separate from model expectations.",
            )}
          </p>
          <dl className="mt-5 grid gap-x-8 gap-y-5 sm:grid-cols-2 xl:grid-cols-3">
            {pairs.slice(0, 12).map(([key, val]) => (
              <Value key={key} label={engineeringLabel(key, w)}>
                {val}
                {source?.units?.[key] && ` ${source.units[key]}`}
              </Value>
            ))}
          </dl>
          {pairs.length > 12 && (
            <details className="mt-5 border-t pt-4 text-sm">
              <summary className="cursor-pointer text-muted-foreground">
                {w(
                  `其余 ${pairs.length - 12} 项`,
                  `${pairs.length - 12} more fields`,
                )}
              </summary>
              <dl className="mt-4 grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
                {pairs.slice(12).map(([key, val]) => (
                  <Value key={key} label={engineeringLabel(key, w)}>
                    {val}
                    {source?.units?.[key] && ` ${source.units[key]}`}
                  </Value>
                ))}
              </dl>
            </details>
          )}
        </section>
      )}
    </div>
  );
}

function engineeringLabel(key: string, w: (zh: string, en: string) => string) {
  const labels: Record<string, [string, string]> = {
    device: ["设备", "Device"],
    role: ["角色", "Role"],
    model: ["型号", "Model"],
    manufacturer: ["厂商", "Manufacturer"],
    location: ["位置", "Location"],
    datacenter: ["数据中心", "Data center"],
    cage: ["区域", "Cage"],
    rack: ["机柜", "Rack"],
    rack_name: ["机柜名称", "Rack name"],
    endpoint_a: ["A端", "Endpoint A"],
    endpoint_b: ["B端", "Endpoint B"],
    module: ["模块", "Module"],
    cable: ["线缆", "Cable"],
    length: ["长度", "Length"],
    type: ["类型", "Type"],
    media_type: ["介质", "Medium"],
    connector_a_type: ["A端接头", "Connector A"],
    connector_b_type: ["B端接头", "Connector B"],
    fiber_core_count: ["光纤芯数", "Fiber count"],
    vendor: ["供应商", "Vendor"],
    label: ["标签", "Label"],
    speed: ["速率", "Speed"],
    port: ["端口", "Port"],
    name: ["名称", "Name"],
    mac: ["MAC", "MAC"],
    address: ["地址", "Address"],
    subnet: ["子网", "Subnet"],
    power: ["电力", "Power"],
    feed: ["供电回路", "Power feed"],
    capacity: ["容量", "Capacity"],
    u_start: ["起始U位", "Starting U"],
    u_height: ["占用U数", "Height U"],
  };
  return key
    .split(".")
    .map((part) =>
      labels[part] ? w(...labels[part]) : part.replaceAll("_", " "),
    )
    .join(" · ");
}
