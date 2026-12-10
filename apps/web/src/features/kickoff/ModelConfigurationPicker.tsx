import { ConvergedPortAssignments, type PortAssignments } from "./ConvergedPortAssignments";
import { useState } from "react";
import { Link } from "@/routing";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectItem,
  SelectValue,
} from "@keel/ui/components/select";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { publicationLabel, revisionChoiceOrder } from "../cmdb/catalog-version";

// Browse the existing authorized catalog, not just the import-time suggestion
// snapshot. The backend still validates exact revision state and device type.
export type ConfigurationPickerProps = {
  modelType: string;
  computePlatform?: components["schemas"]["KickoffInteractiveDeviceGroup"]["platform"];
  platformModels?: components["schemas"]["KickoffEngineeringCatalog"]["platform_model_ids"];
  outOfBand?: boolean;
  compact?: boolean;
  planningCheck?: boolean;
  onOpenNetworkDesign?: () => void;
  convergedPorts?: PortAssignments;
  storagePorts?: { value: string[]; change: (paths: string[]) => void };
  onSelect?: (
    revision: string,
    label: string,
    configuration?: components["schemas"]["CmdbModelRevision"],
  ) => void;
  initialSearch?: string;
  standardLengthM?: number;
  value: string;
  onChange: (revision: string) => void;
};

export function ModelConfigurationPicker({
  modelType,
  computePlatform,
  platformModels,
  outOfBand = false,
  initialSearch = "",
  value,
  onChange,
  compact = false,
  onSelect,
  planningCheck = false,
  storagePorts,
  convergedPorts,
  onOpenNetworkDesign,
}: ConfigurationPickerProps) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const context = useEngineering();
  const [search, setSearch] = useState(initialSearch);
  const [query, setQuery] = useState(initialSearch);
  const [model, setModel] = useState("");
  const keyword =
    outOfBand &&
    /^(oob|带外)(管理)?(设备|交换机)?$|^outofband(management)?(switch(es)?)?$/i.test(
      query.replace(/[\s-]+/g, ""),
    )
      ? ""
      : query;
  const key = [
    "kickoff",
    "catalog-picker",
    context.data?.tenant_id,
    context.data?.project_id,
  ];
  const boundModels = computePlatform && platformModels?.[computePlatform];
  const models = useInfiniteQuery({
    queryKey: [...key, modelType, computePlatform, boundModels, keyword],
    enabled: computePlatform !== "vera_rubin" || !!boundModels?.length,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) => {
      if (boundModels?.length) {
        const records = await Promise.all(boundModels.map(modelId =>
          api.GET("/cmdb/models/{modelId}", { params: { path: { modelId } } }).then(unwrap)));
        return {
          items: records.map(record => record.data).filter(model => model.model_type === modelType &&
            model.model_name.toLowerCase().includes(keyword.toLowerCase())),
          next_cursor: null,
        };
      }
      return unwrap(
        await api.GET("/cmdb/models", {
          params: {
            query: {
              q: keyword || undefined,
              compute_platform: computePlatform === "vera_rubin" ? undefined : computePlatform,
              model_type: modelType as components["schemas"]["CmdbModelType"],
              published_only: true,
              limit: 50,
              cursor: pageParam,
            },
          },
        }),
      );
    },
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const revisions = useInfiniteQuery({
    queryKey: [...key, model, "published"],
    enabled: !!model,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}/revisions", {
          params: {
            path: { modelId: model },
            query: { state: "published", limit: 50, cursor: pageParam },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const variants = useInfiniteQuery({
    queryKey: [...key, model, "variants"],
    enabled: !!model,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}/variants", {
          params: {
            path: { modelId: model },
            query: { limit: 200, cursor: pageParam },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const matching = models.data?.pages.flatMap((p) => p.items) || [];
  const publishedRevisions =
    revisions.data?.pages.flatMap((p) => p.items) ?? [];
  const selectedRevision = publishedRevisions.find(
    (r) => r.model_revision_id === value,
  );
  const eligibleRevisions = publishedRevisions
    .filter(
      (r) =>
        !computePlatform || boundModels?.includes(r.model_id) ||
        r.specification.infrastructure?.compute_platform === computePlatform,
    )
    .sort(revisionChoiceOrder);
  const latestByVariant = new Map<string, string>();
  for (const revision of eligibleRevisions) {
    if (!latestByVariant.has(revision.variant_id))
      latestByVariant.set(revision.variant_id, revision.model_revision_id);
  }
  const choices = planningCheck
    ? eligibleRevisions.filter(
        (revision) =>
          revision.model_revision_id === value ||
          revision.model_revision_id ===
            latestByVariant.get(revision.variant_id),
      )
    : eligibleRevisions;
  return (
    <div className={compact ? "space-y-3" : "space-y-3 rounded-lg border p-4"}>
      {!compact && (
        <>
          <p className="text-sm font-medium">
            {w(
              "从型号目录选择已发布配置",
              "Choose a published catalog configuration",
            )}
          </p>
          <p className="text-xs text-muted-foreground">
            {w(
              "仅选择与来源一致的型号及配置，模板将用于生成预期结构。",
              "Choose the model and configuration matching the source. Its templates define expected structures.",
            )}
          </p>
        </>
      )}
      <div className="flex gap-2">
        <Input
          aria-label={w("搜索型号", "Search models")}
          placeholder={
            modelType === "rack"
              ? w("搜索机柜型号", "Search cabinet models")
              : outOfBand
                ? w("搜索交换机型号，例如 SN2201", "Switch model, e.g. SN2201")
                : w("输入型号名称，例如 SN5610", "Model name, e.g. SN5610")
          }
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              setQuery(search.trim());
              setModel("");
            }
          }}
        />
        <Button
          type="button"
          variant="outline"
          onClick={() => {
            setQuery(search.trim());
            setModel("");
          }}
        >
          {w("搜索", "Search")}
        </Button>
      </div>
      {outOfBand && query && !keyword && (
        <p className="text-xs text-muted-foreground">
          {w(
            "带外管理是项目用途，以下为交换机目录。",
            "Out-of-band management is a project role. Showing the switch catalog.",
          )}
        </p>
      )}
      <ErrorNotice error={models.error || revisions.error || variants.error} />
      <Label>{w("型号", "Model")}</Label>
      <Select value={model} onValueChange={setModel}>
        <SelectTrigger aria-label={w("目录型号", "Catalog model")}>
          <SelectValue
            placeholder={
              models.isLoading
                ? w("正在读取型号", "Loading models")
                : w("选择同类型号", "Choose a matching model")
            }
          />
        </SelectTrigger>
        <SelectContent>
          {matching.map((m) => (
            <SelectItem key={m.model_id} value={m.model_id}>
              {m.model_name} ·{" "}
              {m.catalog_scope === "global"
                ? w("平台", "Global")
                : w("租户", "Tenant")}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {!models.isLoading && !matching.length && (
        <p className="text-xs text-muted-foreground">
          {w(
            "当前结果没有相同设备类型的型号。可以调整搜索，或继续加载目录。",
            "No models of this device type in the current results. Adjust the search or load more catalog entries.",
          )}
        </p>
      )}
      {models.hasNextPage && (
        <Button
          variant="ghost"
          size="sm"
          disabled={models.isFetchingNextPage}
          onClick={() => void models.fetchNextPage()}
        >
          {w("加载更多型号", "More models")}
        </Button>
      )}
      {model && (
        <>
          <Label>
            {w("已发布配置版本", "Published configuration revision")}
          </Label>
          <Select
            value={selectedRevision?.model_revision_id ?? ""}
            onValueChange={(id) => {
              const revision = publishedRevisions.find(
                (r) => r.model_revision_id === id,
              );
              const variant = variants.data?.pages
                .flatMap((p) => p.items)
                .find((v) => v.variant_id === revision?.variant_id);
              const selected = matching.find((m) => m.model_id === model);
              if (onSelect && revision && selected)
                onSelect(
                  id,
                  [
                    selected.model_name,
                    variant?.name,
                    publicationLabel(revision, i18n.language),
                  ]
                    .filter(Boolean)
                    .join(" · "),
                  revision,
                );
              else onChange(id);
            }}
          >
            <SelectTrigger aria-label={w("配置版本", "Configuration revision")}>
              <SelectValue
                placeholder={
                  revisions.isLoading
                    ? w("正在读取配置", "Loading configurations")
                    : w("选择已发布版本", "Choose a published revision")
                }
              />
            </SelectTrigger>
            <SelectContent>
              {choices.map((r) => (
                <SelectItem
                  key={r.model_revision_id}
                  value={r.model_revision_id}
                >
                  {variants.data?.pages
                    .flatMap((p) => p.items)
                    .find((v) => v.variant_id === r.variant_id)?.name ||
                    w("配置", "Configuration")}{" "}
                  · {publicationLabel(r, i18n.language)}
                  {planningCheck &&
                    r.model_revision_id !== latestByVariant.get(r.variant_id) &&
                    w(" · 当前绑定", " · Current binding")}
                  {planningCheck &&
                    modelType === "rack_scale_system" &&
                    !r.assembly_templates?.length &&
                    w(" · 缺装配清单", " · No assembly templates")}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <ConfigurationDetails {...{ selectedRevision, modelType, planningCheck, storagePorts, convergedPorts, onOpenNetworkDesign }} />
          {!revisions.isLoading && !revisions.data?.pages[0].items.length && (
            <p className="text-xs text-muted-foreground">
              {w(
                "此型号尚无已发布配置。先在型号目录完成审核发布，再返回选择。",
                "This model has no published configuration. Review and publish it in the catalog, then return to select it.",
              )}
            </p>
          )}
          {variants.hasNextPage && (
            <Button
              variant="ghost"
              size="sm"
              disabled={variants.isFetchingNextPage}
              onClick={() => void variants.fetchNextPage()}
            >
              {w("加载更多配置名称", "Load more configuration names")}
            </Button>
          )}
          {revisions.hasNextPage && (
            <Button
              variant="ghost"
              size="sm"
              disabled={revisions.isFetchingNextPage}
              onClick={() => void revisions.fetchNextPage()}
            >
              {w("加载更多配置", "More configurations")}
            </Button>
          )}
        </>
      )}
      <Button variant="link" size="sm" asChild>
        <Link
          to={`/cmdb/models?catalog=tenant&create=1&source_model=${encodeURIComponent(search)}&source_type=${encodeURIComponent(modelType)}`}
          target="_blank"
          rel="noreferrer"
        >
          {w("目录没有？核验并新增此型号", "Missing model? Review and add it")}
        </Link>
      </Button>
    </div>
  );
}


export function ConfigurationDetails({selectedRevision, modelType, planningCheck, storagePorts, convergedPorts, onOpenNetworkDesign}: Pick<ConfigurationPickerProps, "modelType" | "planningCheck" | "storagePorts" | "convergedPorts" | "onOpenNetworkDesign"> & {selectedRevision?: components["schemas"]["CmdbModelRevision"]}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) => i18n.language.startsWith("zh") ? zh : en;
  const spec = selectedRevision?.specification;
  const profile = spec?.infrastructure;
  const partNumber = spec?.extensions?.manufacturer_part_number;
  const directRubinSwitch = onOpenNetworkDesign && partNumber === "920-9N67K-00LA-GC0";
  const powerProfiles = spec?.extensions?.power_profiles;
  const referencePower =
    profile &&
    ["switch", "server", "rack_scale_system", "other"].includes(
      profile.category,
    )
      ? Math.max(
          profile.typical_power_w ?? 0,
          ...(Array.isArray(powerProfiles)
            ? powerProfiles.flatMap((item) =>
                (item?.basis === "typical" || item?.basis === "approximate") &&
                typeof item.power_w === "number"
                  ? [item.power_w]
                  : [],
              )
            : []),
        )
      : 0;
  const maximumPower = profile?.maximum_power_w ?? 0;
  const shownPower = maximumPower || referencePower;
  const powerText = new Intl.NumberFormat(i18n.language, {
    maximumFractionDigits: shownPower >= 1000 ? 3 : 2,
  }).format(shownPower >= 1000 ? shownPower / 1000 : shownPower);
  const missing =
    spec && planningCheck
      ? [
          modelType === "rack" &&
            !spec.infrastructure?.rack_height_u &&
            w("柜高", "rack height"),
          modelType === "rack_scale_system" &&
            !selectedRevision?.assembly_templates?.length &&
            w("整柜装配清单", "rack assembly templates"),
          modelType === "rack_scale_system" &&
            !spec.infrastructure?.rack_height_u &&
            w("柜高", "rack height"),
          modelType !== "rack" &&
            modelType !== "rack_scale_system" &&
            !spec.u_height &&
            w("U 高", "U height"),
          modelType !== "rack" &&
            !shownPower &&
            w("规划核算功耗", "power for capacity planning"),
          ["server", "switch", "rack_scale_system", "storage"].includes(
            modelType,
          ) &&
            !selectedRevision?.port_templates?.length &&
            w("端口模板", "port templates"),
        ].filter(Boolean)
      : [];
  const bondPorts =
    storagePorts &&
    selectedRevision?.port_templates?.filter((p) =>
      /(?:^|\/)storage(?:-inband)?(?:\/|$)/i.test(p.template_path),
    );
  return (<>
          {directRubinSwitch && (
            <div className="space-y-2 border-t pt-3">
              <p className="text-sm font-medium">
                {w("计算网配线 · 光纤直连", "Compute cabling · Direct fiber")}
              </p>
              <p className="text-xs text-muted-foreground">
                {w(
                  "Vera Rubin NVL72 NCP 的 SN6800-LD 接入和上联均走光纤直连。经 Shuffle 配线使用其他交换机方案。",
                  "For Vera Rubin NVL72 NCP, SN6800-LD uses direct fiber for access and uplinks. Shuffle wiring uses other switch designs.",
                )}
              </p>
              <Button type="button" size="sm" variant="outline" onClick={onOpenNetworkDesign}>
                {w("查看本组网络方案", "View this group's network designs")}
              </Button>
            </div>
          )}
          {planningCheck && shownPower > 0 && (
            <p className="text-xs text-muted-foreground">
              {maximumPower
                ? w("整机最大功耗", "Maximum system power")
                : w("型号功耗参考", "Catalog power reference")}{" "}
              {powerText} {shownPower >= 1000 ? "kW" : "W"}
            </p>
          )}
          {missing.length ? (
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
              <p role="status" className="text-warning">
                {w("本配置待补", "Configuration gaps")} · {missing.join(" · ")}
              </p>
              {selectedRevision && (
                <Link
                  className="font-medium text-primary hover:underline"
                  to={`/cmdb/models/${selectedRevision.model_id}?revision=${selectedRevision.model_revision_id}`}
                >
                  {w("打开型号配置", "Open model configuration")}
                </Link>
              )}
            </div>
          ) : null}
          {selectedRevision && convergedPorts && <ConvergedPortAssignments ports={selectedRevision.port_templates ?? []} assignments={convergedPorts} w={w} />}
          {selectedRevision && storagePorts && (bondPorts?.length ?? 0) < 2 && (
            <p className="text-xs text-muted-foreground">
              {w(
                "本配置没有两个可指定的存储端口。需要 Bond 时请选择带实际网卡端口的已发布配置。",
                "Select a published adapter configuration with two storage ports to plan a Bond.",
              )}
            </p>
          )}
          {bondPorts && bondPorts.length > 1 && storagePorts && (
            <section className="border-t pt-3">
              <h3 className="text-sm font-medium">
                {w("计划存储 Bond 成员", "Planned storage Bond members")}
              </h3>
              <p className="mt-1 text-xs text-muted-foreground">
                {w(
                  "同组设备共用所选端口。留空按独立链路规划。",
                  "Selected ports apply to this device group. Leave empty for independent links.",
                )}
              </p>
              <div className="mt-2 grid gap-2 text-sm">
                {bondPorts.map((p) => (
                  <label
                    key={p.template_path}
                    className="flex items-center gap-2"
                  >
                    <input
                      type="checkbox"
                      className="accent-primary"
                      checked={storagePorts.value.includes(p.template_path)}
                      onChange={(e) =>
                        storagePorts.change(
                          e.target.checked
                            ? [...storagePorts.value, p.template_path]
                            : storagePorts.value.filter(
                                (path) => path !== p.template_path,
                              ),
                        )
                      }
                    />
                    {p.name}
                  </label>
                ))}
              </div>
            </section>
          )}
  </>);
}
