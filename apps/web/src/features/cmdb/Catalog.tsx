import { CatalogKeySpecs, ModelSpecification } from "./ModelProfile";
import { modelTypes, modelTypeLabel, modelScope } from "./model-types";
import { Input } from "@keel/ui/components/input";
import "./infrastructure-i18n";
import { BreakoutDetails } from "./InfrastructureProfile";
import { CatalogRows, CatalogStatus } from "./CatalogTables";
import { publicationLabel, revisionChoiceOrder } from "./catalog-version";
import {
  TemplateDetails,
  CapabilityDetails,
  CompatibilityDetails,
  BoundModelAssets,
} from "./CatalogDetails";
import { CatalogIdentityForm, CatalogRevisionForm } from "./CatalogForms";
import "./catalog-i18n";
import { useState, useRef } from "react";
import { Link, useParams, useSearchParams, useNavigate } from "@/routing";
import { useTranslation } from "react-i18next";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import type { ColumnDef } from "@tanstack/react-table";
import { ArrowLeft, ArrowUpRight, Layers, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";

import { Collection, useList, ErrorNotice, DateValue } from "../admin/common";
import { useCan } from "../auth/session";
import { useEngineering } from "../project/context";
import {
  useCatalogScope,
  useRevision,
  useRevisions,
  usePreview,
  useVariants,
  type Model,
} from "./catalog-api";
export function ModelCatalog({
  onSelect,
}: {
  onSelect?: (model: Model) => void;
}) {
  const { t, i18n } = useTranslation();
  const scope = useCatalogScope();
  const list = useList("models_");
  const navigate = useNavigate();
  const can = useCan();
  const engineering = useEngineering();
  const [creating, setCreating] = useState(
    () => new URLSearchParams(window.location.search).get("create") === "1",
  );
  const [params, setParams] = useSearchParams();
  const catalog = params.get("catalog") === "tenant" ? "tenant" : "global";
  const activeState = onSelect
    ? "published"
    : params.get("state") || (catalog === "global" ? "published" : "all");
  const mayCreate =
    catalog === "global"
      ? can("platform.cmdb.models.manage")
      : can("cmdb.models.manage") ||
        engineering.data?.permissions.includes("cmdb.models.manage");
  const query = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "catalog",
      catalog,
      list.q,
      list.cursor,
      activeState,
      params.get("model_type"),
      params.get("manufacturer_id"),
    ],
    retry: false,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/catalog", {
          signal,
          params: {
            query: {
              catalog_scope: catalog,
              model_type: (params.get("model_type") || undefined) as
                components["schemas"]["CmdbModelType"] | undefined,
              manufacturer_id: params.get("manufacturer_id") || undefined,
              q: list.q,
              cursor: list.cursor,
              limit: 50,
              state: (activeState === "all" ? undefined : activeState) as
                | "draft"
                | "candidate"
                | "pending_review"
                | "published"
                | "deprecated"
                | undefined,
            },
          },
        }),
      ),
  });
  const manufacturers = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "catalog-manufacturers"],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/cmdb/manufacturers", {
          signal,
          params: { query: { limit: 100, cursor: pageParam } },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const setFilter = (key: string, value: string) =>
    setParams((p) => {
      if (value === "all") p.delete(key);
      else p.set(key, value);
      p.delete("models_cursor");
      return p;
    });
  type Entry = components["schemas"]["CmdbCatalogEntry"];
  const columns: ColumnDef<Entry>[] = [
    {
      id: "model",
      header: t("catalog.model"),
      cell: ({ row }) =>
        onSelect ? (
          <Button
            variant="link"
            className="h-auto p-0 text-left"
            onClick={() => onSelect(row.original.model)}
          >
            {row.original.model.model_name}
            <ArrowUpRight className="size-3.5" />
          </Button>
        ) : (
          <Link
            className="font-medium text-primary hover:underline"
            to={`/cmdb/models/${row.original.model.model_id}?${new URLSearchParams({ ...(row.original.revision ? { revision: row.original.revision.model_revision_id } : {}), return_to: "/cmdb/models?" + params.toString() })}`}
          >
            {row.original.model.model_name}
          </Link>
        ),
    },
    {
      id: "model_type",
      header: t("catalog.modelType"),
      cell: ({ row }) =>
        modelTypeLabel[row.original.model.model_type]?.[
          t("catalog.languageIndex") === "en" ? 1 : 0
        ],
    },
    { accessorKey: "manufacturer_name", header: t("catalog.manufacturer") },
    {
      id: "specs",
      header: t("modelProfile.specifications"),
      cell: ({ row }) => (
        <CatalogKeySpecs
          type={row.original.model.model_type}
          spec={row.original.revision?.specification}
        />
      ),
    },
    {
      id: "variant",
      header: t("catalog.variant"),
      cell: ({ row }) => (
        <div>
          <span>{row.original.variant?.name || t("catalog.noVariant")}</span>
          {(row.original.revision?.publication_number ||
            row.original.variant?.form_factor) && (
            <div className="mt-1 text-xs text-muted-foreground">
              {[
                row.original.variant?.form_factor,
                row.original.revision?.publication_number &&
                  publicationLabel(row.original.revision, i18n.language),
              ]
                .filter(Boolean)
                .join(" · ")}
            </div>
          )}
        </div>
      ),
    },
    {
      id: "assets",
      header: t("catalog.assetCount"),
      cell: ({ row }) =>
        row.original.asset_count === null ? (
          t("catalog.unknown")
        ) : (
          <Link
            className="font-mono text-primary hover:underline"
            to={`/cmdb/models/${row.original.model.model_id}?tab=assets`}
          >
            {row.original.asset_count}
          </Link>
        ),
    },
    {
      id: "state",
      header: t("catalog.status"),
      cell: ({ row }) =>
        row.original.revision ? (
          <CatalogStatus state={row.original.revision.state} />
        ) : (
          <span className="text-muted-foreground">
            {t("catalog.noRevision")}
          </span>
        ),
    },
  ];
  return (
    <div className="space-y-5">
      {!onSelect && (
        <PageHeader
          title={t("catalog.title")}
          description={t("catalog.subtitle")}
          action={
            <div className="flex gap-2">
              {mayCreate && (
                <Button onClick={() => setCreating(true)}>
                  {t("catalog.newModel")}
                </Button>
              )}
              <Button variant="outline" asChild>
                <Link to="/cmdb/assets">
                  {t("cm.assets")}
                  <ArrowUpRight />
                </Link>
              </Button>
            </div>
          }
        />
      )}
      <Tabs
        value={catalog}
        onValueChange={(v) =>
          setParams((p) => {
            p.set("catalog", v);
            p.delete("models_cursor");
            return p;
          })
        }
      >
        <TabsList>
          <TabsTrigger value="global">{t("catalog.global")}</TabsTrigger>
          <TabsTrigger value="tenant">{t("catalog.tenant")}</TabsTrigger>
        </TabsList>
      </Tabs>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-xs text-muted-foreground">
          {t(
            "catalog.countScope." +
              (query.data?.asset_count_scope || "no_tenant_context"),
          )}
        </p>
        <div className="flex flex-wrap gap-2">
          <Select
            value={params.get("model_type") || "all"}
            onValueChange={(v) => setFilter("model_type", v)}
          >
            <SelectTrigger className="w-44" aria-label={t("catalog.modelType")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t("modelProfile.allTypes")}</SelectItem>
              {modelTypes.map((type) => (
                <SelectItem key={type} value={type}>
                  {
                    modelTypeLabel[type][
                      t("catalog.languageIndex") === "en" ? 1 : 0
                    ]
                  }
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <Select
            value={params.get("manufacturer_id") || "all"}
            onValueChange={(v) => setFilter("manufacturer_id", v)}
          >
            <SelectTrigger
              className="w-40"
              aria-label={t("catalog.manufacturer")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">
                {t("modelProfile.allManufacturers")}
              </SelectItem>
              {manufacturers.data?.pages
                .flatMap((p) => p.items)
                .map((v) => (
                  <SelectItem key={v.manufacturer_id} value={v.manufacturer_id}>
                    {v.name}
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
          {manufacturers.hasNextPage && (
            <Button
              variant="ghost"
              size="sm"
              disabled={manufacturers.isFetchingNextPage}
              onClick={() => void manufacturers.fetchNextPage()}
            >
              {t("catalog.loadMore")} · {t("catalog.manufacturer")}
            </Button>
          )}
          {!onSelect && (
            <Select
              value={activeState}
              onValueChange={(v) =>
                setParams((p) => {
                  p.set("state", v);
                  p.delete("models_cursor");
                  return p;
                })
              }
            >
              <SelectTrigger className="w-40" aria-label={t("catalog.status")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {[
                  "all",
                  "draft",
                  "candidate",
                  "pending_review",
                  "published",
                  "deprecated",
                ].map((v) => (
                  <SelectItem value={v} key={v}>
                    {t("catalog." + v)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
        </div>
      </div>
      <Collection query={query} columns={columns} filter={list} />
      {creating && mayCreate && (
        <CatalogIdentityForm
          catalogScope={catalog}
          initialName={params.get("source_model") || undefined}
          modelType={
            modelTypes.includes(
              (params.get("model_type") ||
                params.get("source_type") ||
                "") as components["schemas"]["CmdbModelType"],
            )
              ? (params.get(
                  params.has("model_type") ? "model_type" : "source_type",
                ) as components["schemas"]["CmdbModelType"])
              : undefined
          }
          onClose={() => setCreating(false)}
          onCreated={(id, variantId) =>
            navigate(
              `/cmdb/models/${id}?edit=1${variantId ? "&variant=" + variantId : ""}&return_to=${encodeURIComponent("/cmdb/models?" + params.toString())}`,
            )
          }
        />
      )}
    </div>
  );
}
export function PreviewTable({
  modelId,
  revisionId,
  assetId,
  assetRevision,
}: {
  modelId: string;
  revisionId: string;
  assetId?: string;
  assetRevision?: number;
}) {
  const { t } = useTranslation();
  const preview = usePreview(modelId, revisionId, assetId, assetRevision);
  type Item = components["schemas"]["CmdbModelPreviewItem"];
  const columns: ColumnDef<Item>[] = [
    {
      accessorKey: "template_path",
      header: t("catalog.path"),
      cell: ({ row }) => (
        <code className="text-xs">{row.original.template_path}</code>
      ),
    },
    {
      accessorKey: "template_kind",
      header: t("catalog.kind"),
      cell: ({ row }) => t("catalog." + row.original.template_kind),
    },
    {
      accessorKey: "quantity",
      header: t("catalog.quantity"),
      cell: ({ row }) => (
        <span className="tabular-nums">{row.original.quantity}</span>
      ),
    },
    ...(assetId
      ? [
          { accessorKey: "previous_quantity", header: t("catalog.previous") },
          {
            accessorKey: "action",
            header: t("catalog.action"),
            cell: ({ row }: { row: { original: Item } }) =>
              t("catalog." + row.original.action),
          },
        ]
      : []),
  ];
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        {t("catalog.expectedHelp")}
      </p>
      <ErrorNotice error={preview.error} retry={() => void preview.refetch()} />
      {preview.isPending ? (
        <Skeleton className="h-40" />
      ) : (
        <CatalogRows
          items={preview.data?.pages.flatMap((p) => p.items) || []}
          columns={columns}
        />
      )}{" "}
      {preview.hasNextPage && (
        <Button
          variant="outline"
          disabled={preview.isFetchingNextPage}
          onClick={() => void preview.fetchNextPage()}
        >
          {t("catalog.loadMore")}
        </Button>
      )}
    </div>
  );
}
export function ModelDetail() {
  const navigate = useNavigate();
  const forkKeys = useRef(new Map<string, string>());
  const { t, i18n } = useTranslation();
  const { modelId } = useParams();
  const scope = useCatalogScope();
  const can = useCan();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const [showReviewIssues, setShowReviewIssues] = useState(false);
  const [reviewReason, setReviewReason] = useState("");
  const [confirmation, setConfirmation] = useState<{
    action: "publish" | "deprecate" | "submit_review" | "return_to_draft";
    key: string;
    etag: string;
  } | null>(null);
  const [form, setForm] = useState<"variant" | "revision" | null>(
    params.get("edit") === "1"
      ? "revision"
      : params.get("configure") === "1"
        ? "variant"
        : null,
  );
  const [newVariantId, setNewVariantId] = useState<string | undefined>(
    params.get("variant") || undefined,
  );
  const model = useQuery({
    queryKey: ["cmdb", ...scope, "model", modelId],
    enabled: !!modelId,
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}", {
          params: { path: { modelId: modelId! } },
        }),
      ).data,
  });
  const metadata = useQuery({
    queryKey: ["cmdb", ...scope, "catalog-model-meta", modelId],
    enabled: !!modelId,
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/catalog", {
          params: { query: { model_id: modelId!, limit: 1 } },
        }),
      ).items[0],
  });
  const revisions = useRevisions(modelId);
  const variants = useVariants(modelId);
  const variantNames = new Map(
    variants.data?.pages
      .flatMap((p) => p.items)
      .map((v) => [v.variant_id, v.name]),
  );
  const revisionId = params.get("revision") || model.data?.latest_revision_id;
  const revision = useRevision(modelId, revisionId);
  const preview = usePreview(modelId, revisionId);
  const allowed =
    model.data?.catalog_scope === "global"
      ? can("platform.cmdb.models.manage")
      : can("cmdb.models.manage") ||
        engineering.data?.permissions.includes("cmdb.models.manage");
  const transition = useMutation({
    mutationFn: async () => {
      if (!confirmation || !revisionId) throw new Error("Missing selection");
      return unwrap(
        await api.POST(
          "/cmdb/models/{modelId}/revisions/{revisionId}/transitions",
          {
            params: {
              path: { modelId: modelId!, revisionId },
              header: {
                ...csrfHeaders(),
                "If-Match": confirmation.etag,
                "Idempotency-Key": confirmation.key,
              },
            },
            body: {
              action: confirmation.action,
              confirmed: true,
              approve_evidence: confirmation.action === "publish",
              reason: reviewReason.trim() || undefined,
            },
          },
        ),
      );
    },
    onSuccess: async () => {
      setConfirmation(null);
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      toast.success(t("catalog.saved"));
    },
  });
  const fork = useMutation({
    mutationFn: async () => {
      const source = revision.data?.data;
      const original = model.data;
      if (!source || !original)
        throw new Error("Select a source configuration");
      const identity = source.model_revision_id;
      if (!forkKeys.current.has(identity))
        forkKeys.current.set(identity, crypto.randomUUID());
      const header = {
        ...csrfHeaders(),
        "Idempotency-Key": forkKeys.current.get(identity)!,
      };
      const targetName = original.model_name + " · " + source.revision_label;
      let target: components["schemas"]["CmdbModel"] | undefined;
      let cursor: string | undefined;
      do {
        const found = unwrap(
          await api.GET("/cmdb/models", {
            params: {
              query: {
                catalog_scope: "tenant",
                q: targetName,
                limit: 100,
                cursor,
              },
            },
          }),
        );
        target = found.items.find(
          (m) =>
            m.model_name === targetName &&
            m.manufacturer_id === original.manufacturer_id &&
            m.model_type === original.model_type,
        );
        cursor = found.next_cursor || undefined;
      } while (!target && cursor);
      target ||= unwrap(
        await api.POST("/cmdb/models", {
          params: { header },
          body: {
            manufacturer_id: original.manufacturer_id,
            model_name: original.model_name + " · " + source.revision_label,
            model_type: original.model_type,
            catalog_scope: "tenant",
            product_family: original.product_family,
          },
        }),
      ).data;
      cursor = undefined;
      do {
        const existing: components["schemas"]["CmdbModelRevisionListResponse"] =
          unwrap(
            await api.GET("/cmdb/models/{modelId}/revisions", {
              params: {
                path: { modelId: target.model_id },
                query: { limit: 100, cursor },
              },
            }),
          );
        const reused = existing.items.find(
          (r) => r.based_on_revision_id === source.model_revision_id,
        );
        if (reused)
          return { model: target.model_id, revision: reused.model_revision_id };
        cursor = existing.next_cursor || undefined;
      } while (cursor);
      let config: components["schemas"]["CmdbModelVariant"] | undefined;
      cursor = undefined;
      do {
        const existing: components["schemas"]["CmdbModelVariantListResponse"] =
          unwrap(
            await api.GET("/cmdb/models/{modelId}/variants", {
              params: {
                path: { modelId: target.model_id },
                query: { limit: 100, cursor },
              },
            }),
          );
        config = existing.items.find(
          (v) => v.configuration_key === source.variant_id,
        );
        cursor = existing.next_cursor || undefined;
      } while (!config && cursor);
      config ||= unwrap(
        await api.POST("/cmdb/models/{modelId}/variants", {
          params: { path: { modelId: target.model_id }, header },
          body: {
            name: variantNames.get(source.variant_id) || original.model_name,
            entity_scope: modelScope(original.model_type),
            configuration_key: source.variant_id,
          },
        }),
      ).data;
      const configID = config.variant_id;
      const copied = unwrap(
        await api.POST("/cmdb/models/{modelId}/revisions", {
          params: { path: { modelId: target.model_id }, header },
          body: {
            variant_id: config.variant_id,
            revision_label: "R1",
            initial_state: "candidate",
            based_on_revision_id: source.model_revision_id,
            specification: source.specification,
            component_templates: source.component_templates,
            assembly_templates: source.assembly_templates,
            slot_templates: source.slot_templates,
            interface_templates: source.interface_templates,
            port_templates: source.port_templates,
            source_evidence: source.source_evidence.map((e) => ({
              ...e,
              applicable_variant_id: configID,
              review_state: "draft" as const,
            })),
          },
        }),
      ).data;
      return { model: target.model_id, revision: copied.model_revision_id };
    },
    onSuccess: async (v) => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      navigate(`/cmdb/models/${v.model}?revision=${v.revision}`);
      toast.success(t("catalog.saved"));
    },
  });
  const data = revision.data?.data;
  const blocked = preview.data?.pages[0].issues.some((i) => i.blocking);
  if (model.data && allowed && form === "revision")
    return (
      <CatalogRevisionForm
        key={newVariantId || revisionId || "new"}
        modelId={modelId!}
        modelType={model.data.model_type}
        variantId={newVariantId}
        editETag={
          !newVariantId &&
          (data?.state === "draft" || data?.state === "candidate")
            ? revision.data?.etag
            : undefined
        }
        base={newVariantId ? undefined : revision.data?.data}
        onClose={() => {
          setForm(null);
          setParams((p) => {
            p.delete("edit");
            p.delete("variant");
            p.delete("configure");
            return p;
          });
        }}
        onCreated={(id) =>
          setParams((p) => {
            p.delete("edit");
            p.delete("variant");
            p.delete("configure");
            p.set("revision", id);
            return p;
          })
        }
      />
    );
  return (
    <div className="space-y-6">
      <Link
        to={
          params.get("return_to")?.startsWith("/cmdb/models?")
            ? params.get("return_to")!
            : "/cmdb/models"
        }
        className="inline-flex items-center gap-2 text-sm text-muted-foreground"
      >
        <ArrowLeft className="size-4" />
        {t("catalog.back")}
      </Link>
      <ErrorNotice error={model.error} retry={() => void model.refetch()} />
      {model.isPending ? (
        <Skeleton className="h-20" />
      ) : (
        <PageHeader
          title={model.data?.model_name || t("catalog.model")}
          description={
            model.data
              ? [
                  model.data.model_type === "switch" && model.data.product_family === data?.specification.infrastructure?.switch_asic
                    ? model.data.product_family ?? metadata.data?.manufacturer_name
                    : metadata.data?.manufacturer_name,
                  modelTypeLabel[model.data.model_type][
                    t("catalog.languageIndex") === "en" ? 1 : 0
                  ],
                ]
                  .filter(Boolean)
                  .join(" · ")
              : undefined
          }
          action={
            <div className="flex flex-wrap gap-2">
              {allowed && (
                <>
                  {" "}
                  <Button
                    variant="outline"
                    onClick={() => {
                      setNewVariantId(undefined);
                      setForm("variant");
                    }}
                  >
                    {t("catalog.newVariant")}
                  </Button>
                  <Button
                    variant="outline"
                    onClick={() => {
                      setNewVariantId(undefined);
                      setForm("revision");
                      setParams((p) => {
                        p.set("edit", "1");
                        p.delete("variant");
                        return p;
                      });
                    }}
                  >
                    {t(
                      !data
                        ? "catalog.newRevision"
                        : data.state === "draft" || data.state === "candidate"
                          ? "catalog.editConfiguration"
                          : "catalog.copyRevision",
                    )}
                  </Button>
                </>
              )}
              <Button variant="outline" asChild>
                <Link
                  to={`/cmdb/models/${modelId}?${new URLSearchParams({ ...Object.fromEntries(params), tab: "assets" })}`}
                >
                  {t("catalog.assets")}
                  <ArrowUpRight />
                </Link>
              </Button>
            </div>
          }
        />
      )}
      {model.data && allowed && form === "variant" && (
        <CatalogIdentityForm
          modelId={modelId!}
          catalogScope={model.data.catalog_scope}
          modelType={model.data.model_type}
          onClose={() => setForm(null)}
          onCreated={(id) => {
            setNewVariantId(id);
            setForm("revision");
            setParams((p) => {
              p.set("edit", "1");
              p.set("variant", id);
              return p;
            });
          }}
        />
      )}
      {!allowed && model.data && (
        <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border p-4">
          <p className="text-sm text-muted-foreground">
            {t("catalog.readonlyCatalog")}
          </p>
          {revision.data &&
            (can("cmdb.models.manage") ||
              engineering.data?.permissions.includes("cmdb.models.manage")) && (
              <Button
                variant="outline"
                disabled={fork.isPending}
                onClick={() => fork.mutate()}
              >
                {fork.isPending && <Loader2 className="animate-spin" />}
                {t("catalog.forkConfiguration")}
              </Button>
            )}
          <ErrorNotice error={fork.error} />
        </div>
      )}

      {model.data && (
        <dl className="grid gap-x-8 gap-y-3 border-b pb-5 text-sm sm:grid-cols-3 lg:grid-cols-5">
          {[
            ["manufacturer", metadata.data?.manufacturer_name],
            [
              "modelType",
              modelTypeLabel[model.data.model_type][
                t("catalog.languageIndex") === "en" ? 1 : 0
              ],
            ],
            [
              "variant",
              variants.data?.pages
                .flatMap((p) => p.items)
                .find((v) => v.variant_id === data?.variant_id)?.name,
            ],
            [
              "formFactor",
              variants.data?.pages
                .flatMap((p) => p.items)
                .find((v) => v.variant_id === data?.variant_id)?.form_factor,
            ],
            ["scope", t("catalog." + model.data.catalog_scope)],
          ]
            .filter(([label, value]) => label !== "formFactor" || !!value)
            .map(([label, value]) => (
              <div key={label}>
                <dt className="text-xs text-muted-foreground">
                  {t("catalog." + label)}
                </dt>
                <dd className="mt-1 font-medium">
                  {value || t("catalog.unknown")}
                </dd>
              </div>
            ))}
        </dl>
      )}
      <div className="flex flex-wrap items-center gap-3 border-b pb-5">
        <Layers className="size-5 text-muted-foreground" />
        <Select
          value={revisionId || ""}
          onValueChange={(v) =>
            setParams((p) => {
              p.set("revision", v);
              return p;
            })
          }
        >
          <SelectTrigger
            className="w-64"
            aria-label={t("catalog.selectRevision")}
          >
            <SelectValue placeholder={t("catalog.selectRevision")} />
          </SelectTrigger>
          <SelectContent>
            {data &&
              !revisions.data?.pages.some((p) =>
                p.items.some(
                  (r) => r.model_revision_id === data.model_revision_id,
                ),
              ) && (
                <SelectItem
                  value={data.model_revision_id}
                  title={data.revision_label}
                >
                  {variantNames.get(data.variant_id) || t("catalog.unknown")} ·{" "}
                  {publicationLabel(data, i18n.language)} ·{" "}
                  {t("catalog." + data.state)}
                </SelectItem>
              )}
            {revisions.data?.pages
              .flatMap((p) => p.items)
              .sort(revisionChoiceOrder)
              .map((r) => (
                <SelectItem
                  key={r.model_revision_id}
                  value={r.model_revision_id}
                  title={r.revision_label}
                >
                  {variantNames.get(r.variant_id) || t("catalog.unknown")} ·{" "}
                  {publicationLabel(r, i18n.language)} ·{" "}
                  {t("catalog." + r.state)}
                </SelectItem>
              ))}
          </SelectContent>
        </Select>
        {revisions.hasNextPage && (
          <Button
            variant="ghost"
            onClick={() => void revisions.fetchNextPage()}
          >
            {t("catalog.loadMore")}
          </Button>
        )}
        {data && <CatalogStatus state={data.state} />}
        {variants.hasNextPage && (
          <Button variant="ghost" onClick={() => void variants.fetchNextPage()}>
            {t("catalog.loadMore")} · {t("catalog.variant")}
          </Button>
        )}
        {data?.state === "pending_review" && allowed && (
          <Button
            variant="outline"
            onClick={() => {
              transition.reset();
              setReviewReason("");
              setConfirmation({
                action: "return_to_draft",
                key: crypto.randomUUID(),
                etag: revision.data!.etag,
              });
            }}
          >
            {t("infra.return_to_draft")}
          </Button>
        )}
        {data?.state === "draft" &&
          !data.specification.infrastructure &&
          allowed && (
            <Button
              variant="outline"
              disabled={blocked || preview.isPending || preview.isError}
              onClick={() => {
                transition.reset();
                setReviewReason("");
                setConfirmation({
                  action: "submit_review",
                  key: crypto.randomUUID(),
                  etag: revision.data!.etag,
                });
              }}
            >
              {t("infra.submit_review")}
            </Button>
          )}
        <div className="flex-1" />
        {data && allowed && data.state !== "deprecated" && (
          <Button
            variant={data.state === "published" ? "outline" : "default"}
            disabled={
              !revision.data?.etag ||
              blocked ||
              preview.isPending ||
              preview.isError
            }
            onClick={() => {
              transition.reset();
              setReviewReason("");
              setConfirmation({
                action:
                  data.state === "published"
                    ? "deprecate"
                    : data.state === "pending_review"
                      ? "publish"
                      : data.state === "candidate" ||
                          data.specification.infrastructure
                        ? "submit_review"
                        : "publish",
                key: crypto.randomUUID(),
                etag: revision.data!.etag,
              });
            }}
          >
            {t(
              data.state === "published"
                ? "catalog.deprecate"
                : data.state !== "pending_review" &&
                    (data.state === "candidate" ||
                      data.specification.infrastructure)
                  ? "infra.submit_review"
                  : "catalog.publish",
            )}
          </Button>
        )}
      </div>
      <ErrorNotice
        error={metadata.error || preview.error}
        retry={() => void preview.refetch()}
      />
      {data &&
        data.state !== "published" &&
        data.state !== "deprecated" &&
        !!preview.data?.pages[0].issues.length && (
          <section className="rounded-lg border border-warning/30 bg-warning/5 p-4 text-sm">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 className="font-medium">{t("catalog.reviewIssues")}</h3>
                <p className="mt-1 text-muted-foreground">
                  {t("catalog.reviewSummary", {
                    count: preview.data.pages[0].issues.length,
                    blocking: preview.data.pages[0].issues.filter(
                      (i) => i.blocking,
                    ).length,
                  })}
                </p>
              </div>
              <Button
                variant="ghost"
                size="sm"
                aria-expanded={showReviewIssues}
                onClick={() => setShowReviewIssues((v) => !v)}
              >
                {t(
                  showReviewIssues
                    ? "catalog.collapseIssues"
                    : "catalog.expandIssues",
                )}
              </Button>
            </div>
            {showReviewIssues && (
              <ul className="mt-3 max-h-64 space-y-2 overflow-y-auto">
                {preview.data.pages[0].issues.map((issue, i) => (
                  <li key={i}>
                    <code className="break-all text-xs">
                      {issue.field_path}
                    </code>{" "}
                    ·{" "}
                    {t("errors." + issue.code, { defaultValue: issue.message })}
                  </li>
                ))}
              </ul>
            )}
          </section>
        )}
      <ErrorNotice
        error={revision.error || revisions.error || variants.error}
        retry={() => void revision.refetch()}
      />
      {revision.isFetching && <Skeleton className="h-12" />}
      {data && (
        <Tabs
          value={params.get("tab") || "specs"}
          onValueChange={(v) =>
            setParams((p) => {
              p.set("tab", v);
              return p;
            })
          }
        >
          <TabsList className="h-auto max-w-full flex-wrap justify-start">
            <TabsTrigger value="specs">{t("catalog.specs")}</TabsTrigger>
            {(!!data.component_templates?.length ||
              !!data.slot_templates?.length ||
              !!data.interface_templates?.length ||
              !!data.port_templates?.length) && (
              <TabsTrigger value="templates">
                {t("catalog.templates")}
              </TabsTrigger>
            )}
            <TabsTrigger value="sources">{t("catalog.sources")}</TabsTrigger>
            {["server", "gpu", "baseboard", "rack_scale_system"].includes(
              model.data?.model_type || "",
            ) && (
              <TabsTrigger value="capabilities">
                {t("catalog.capabilities")}
              </TabsTrigger>
            )}
            <TabsTrigger value="compatibility">
              {t("catalog.compatibility")}
            </TabsTrigger>
            <TabsTrigger value="assets">{t("catalog.assets")}</TabsTrigger>
          </TabsList>
          <TabsContent value="specs" className="mt-6">
            <ModelSpecification type={model.data!.model_type} data={data} />
          </TabsContent>
          <TabsContent value="templates" className="mt-6">
            <TemplateDetails data={data} />
            <BreakoutDetails ports={data.port_templates || []} />
          </TabsContent>
          <TabsContent value="capabilities" className="mt-6">
            <CapabilityDetails data={data} />
          </TabsContent>
          <TabsContent value="compatibility" className="mt-6">
            <CompatibilityDetails data={data} />
          </TabsContent>
          <TabsContent value="assets" className="mt-6">
            <BoundModelAssets modelId={modelId!} />
          </TabsContent>
          <TabsContent value="sources" className="mt-6">
            <CatalogRows
              items={data.source_evidence}
              columns={[
                {
                  accessorKey: "field_path",
                  header: t("catalog.sourceField"),
                  cell: ({ row }) => (
                    <code className="break-all text-xs">
                      {row.original.field_path}
                    </code>
                  ),
                },
                {
                  accessorKey: "source_title",
                  header: t("catalog.sources"),
                  cell: ({ row }) => (
                    <div className="max-w-sm">
                      <span className="font-medium">
                        {row.original.source_title}
                      </span>
                      <p className="mt-1 break-all text-xs text-muted-foreground">
                        {row.original.source_url}
                      </p>
                      <span className="text-xs text-muted-foreground">
                        {row.original.source_revision}
                      </span>
                    </div>
                  ),
                },
                {
                  accessorKey: "review_state",
                  header: t("catalog.sourceReview"),
                  cell: ({ row }) => (
                    <CatalogStatus state={row.original.review_state} />
                  ),
                },
                {
                  accessorKey: "captured_at",
                  header: t("cm.createdAt"),
                  cell: ({ row }) => (
                    <DateValue value={row.original.captured_at} />
                  ),
                },
              ]}
            />
          </TabsContent>
        </Tabs>
      )}
      <Dialog
        open={!!confirmation}
        onOpenChange={(v) => {
          if (!v && !transition.isPending) setConfirmation(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {t("infra." + (confirmation?.action || "publish"))}
            </DialogTitle>
            <DialogDescription>
              {t("infra." + (confirmation?.action || "publish") + "Help")}
            </DialogDescription>
          </DialogHeader>
          <Input
            aria-label={t("infra.reviewReason")}
            placeholder={t("infra.reviewReason")}
            value={reviewReason}
            onChange={(e) => setReviewReason(e.target.value)}
          />
          <ErrorNotice error={transition.error} />
          {transition.isError && (
            <Button
              variant="outline"
              onClick={async () => {
                await revision.refetch();
                setConfirmation(null);
              }}
            >
              {t("catalog.reload")}
            </Button>
          )}
          <DialogFooter>
            <Button
              variant="outline"
              disabled={transition.isPending}
              onClick={() => setConfirmation(null)}
            >
              {t("catalog.cancel")}
            </Button>
            <Button
              disabled={transition.isPending || transition.isError}
              onClick={() => transition.mutate()}
            >
              {transition.isPending && <Loader2 className="animate-spin" />}
              {t("infra." + (confirmation?.action || "publish"))}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
