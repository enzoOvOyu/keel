import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Check } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Input } from "@keel/ui/components/input";
import { Button } from "@keel/ui/components/button";
import { Link } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { publicationLabel } from "../cmdb/catalog-version";
import {
  ConfigurationDetails,
  type ConfigurationPickerProps,
} from "./ModelConfigurationPicker";

type S = components["schemas"];
type Entry = S["CmdbCatalogEntry"];
const searchable = (text: string) =>
  text.toLowerCase().replace(/[\s·_-]+/g, "");

export function DemandConfigurationPicker(props: ConfigurationPickerProps) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [search, setSearch] = useState(props.initialSearch ?? "");
  const scope = useEngineering().data;
  const cache = useQueryClient();
  const key = [
    "kickoff",
    "demand-configurations",
    scope?.tenant_id,
    scope?.project_id,
    scope?.deployment_id,
  ];
  const catalog = useQuery({
    queryKey: [...key, props.modelType],
    enabled: !!scope?.project_id,
    queryFn: async ({ signal }) => {
      const entries: Entry[] = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/cmdb/catalog", {
            signal,
            params: {
              query: {
                model_type: props.modelType as S["CmdbModelType"],
                state: "published",
                limit: 100,
                cursor,
              },
            },
          }),
        );
        entries.push(...page.items);
        cursor = page.next_cursor ?? undefined;
      } while (cursor);
      return entries;
    },
  });
  const edition = (modelId: string, revisionId: string) => ({
    queryKey: [...key, "revision", modelId, revisionId],
    queryFn: async ({ signal }: { signal: AbortSignal }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}/revisions/{revisionId}", {
          signal,
          params: { path: { modelId, revisionId } },
        }),
      ).data,
    staleTime: Infinity,
  });
  const current = catalog.data?.find(
    (row) => row.revision?.model_revision_id === props.value,
  );
  const detail = useQuery({
    ...edition(current?.model.model_id ?? "", props.value),
    enabled: !!current,
  });
  const choose = useMutation({
    mutationFn: async (entry: Entry) => {
      const revision = await cache.fetchQuery(
        edition(entry.model.model_id, entry.revision!.model_revision_id),
      );
      const label = [
        entry.model.model_name,
        entry.variant?.name,
        publicationLabel(revision, i18n.language),
      ]
        .filter(Boolean)
        .join(" · ");
      if (props.onSelect)
        props.onSelect(revision.model_revision_id, label, revision);
      else props.onChange(revision.model_revision_id);
    },
  });
  const platform = props.computePlatform;
  const query = searchable(search);
  const entries = (catalog.data ?? []).filter((row) => {
    if (!row.revision || !row.variant) return false;
    if (props.standardLengthM && Number(row.revision.specification.extensions?.length_m) !== props.standardLengthM) return false;
    if (
      platform &&
      row.revision.specification.infrastructure?.compute_platform !==
        platform &&
      !props.platformModels?.[platform]?.includes(row.model.model_id)
    )
      return false;
    if (
      !query ||
      (props.outOfBand && ["oob", "带外", "带外交换机"].includes(query))
    )
      return true;
    return [
      row.model.model_name,
      row.variant.name,
      row.variant.configuration_key,
      row.revision.revision_label,
      row.revision.specification.extensions?.manufacturer_part_number,
    ].some((v) => typeof v === "string" && searchable(v).includes(query));
  });
  return (
    <div className="space-y-3">
      <Input
        aria-label={w("搜索型号或料号", "Search model or part number")}
        placeholder={w(
          "搜索型号、配置或料号",
          "Search model, configuration or part number",
        )}
        value={search}
        onChange={(e) => setSearch(e.target.value)}
      />
      <ErrorNotice error={catalog.error || choose.error || detail.error} />
      <div
        className="max-h-64 overflow-y-auto divide-y rounded-md border"
        aria-label={w("已发布配置", "Published configurations")}
        aria-busy={catalog.isLoading || choose.isPending}
      >
        {entries.map((entry) => (
          <button
            key={entry.revision!.model_revision_id}
            type="button"
            aria-pressed={entry.revision!.model_revision_id === props.value}
            disabled={choose.isPending}
            onClick={() => choose.mutate(entry)}
            className="flex w-full items-center justify-between gap-3 px-3 py-2 text-left text-sm hover:bg-accent focus-visible:ring-2 aria-pressed:bg-accent"
          >
            <span>
              <strong className="block">{entry.model.model_name}</strong>
              <span className="text-muted-foreground">
                {entry.variant!.name} ·{" "}
                {publicationLabel(entry.revision!, i18n.language)}
              </span>
            </span>
            {entry.revision!.model_revision_id === props.value && (
              <Check className="size-4 shrink-0" />
            )}
          </button>
        ))}
        {!entries.length && (
          <p className="p-3 text-sm text-muted-foreground">
            {catalog.isLoading
              ? w("正在读取型号", "Loading configurations")
              : w(
                  "没有匹配的已发布配置",
                  "No matching published configuration",
                )}
          </p>
        )}
      </div>
      {detail.data && (
        <ConfigurationDetails {...props} selectedRevision={detail.data} />
      )}
      {!catalog.isLoading && !entries.length && (
        <Button variant="link" size="sm" asChild>
          <Link
            to={`/cmdb/models?catalog=tenant&create=1&source_model=${encodeURIComponent(search)}&source_type=${encodeURIComponent(props.modelType)}`}
          >
            {w("在型号库录入", "Add to catalog")}
          </Link>
        </Button>
      )}
    </div>
  );
}
