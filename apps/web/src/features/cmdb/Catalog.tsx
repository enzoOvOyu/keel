import { Input } from "@keel/ui/components/input";
import "./infrastructure-i18n";
import {
  InfrastructureProfile,
  BreakoutDetails,
} from "./InfrastructureProfile";
import { CatalogRows, CatalogStatus } from "./CatalogTables";
import {
  TemplateDetails,
  CapabilityDetails,
  CompatibilityDetails,
  BoundModelAssets,
} from "./CatalogDetails";
import { CatalogIdentityForm, CatalogRevisionForm } from "./CatalogForms";
import "./catalog-i18n";
import { useState } from "react";
import {
  Link,
  useParams,
  useSearchParams,
  useNavigate,
} from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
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
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const list = useList("models_");
  const navigate = useNavigate();
  const can = useCan();
  const engineering = useEngineering();
  const [creating, setCreating] = useState(false);
  const [params, setParams] = useSearchParams();
  const catalog = params.get("catalog") === "tenant" ? "tenant" : "global";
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
      params.get("state"),
    ],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/catalog", {
          params: {
            query: {
              catalog_scope: catalog,
              q: list.q,
              cursor: list.cursor,
              limit: 50,
              state: (params.get("state") || undefined) as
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
            to={`/cmdb/models/${row.original.model.model_id}${row.original.revision ? "?revision=" + row.original.revision.model_revision_id : ""}`}
          >
            {row.original.model.model_name}
          </Link>
        ),
    },
    { accessorKey: "manufacturer_name", header: t("catalog.manufacturer") },
    {
      id: "family",
      header: t("catalog.family"),
      cell: ({ row }) =>
        row.original.model.product_family || t("catalog.unknown"),
    },
    {
      id: "variant",
      header: t("catalog.variant"),
      cell: ({ row }) => (
        <div>
          <span>{row.original.variant?.name || t("catalog.noVariant")}</span>
          {row.original.variant?.form_factor && (
            <div className="mt-1 text-xs text-muted-foreground">
              {row.original.variant.form_factor}
            </div>
          )}
        </div>
      ),
    },
    {
      id: "revision",
      header: t("catalog.revision"),
      cell: ({ row }) =>
        row.original.revision?.revision_label || t("catalog.noRevision"),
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
    {
      id: "source",
      header: t("catalog.sources"),
      cell: ({ row }) => (
        <div className="max-w-48">
          <span className="line-clamp-2 text-xs">
            {row.original.revision?.source_title || t("catalog.unknown")}
          </span>
          {!!row.original.revision?.source_count && (
            <span className="text-xs text-muted-foreground">
              {t("catalog.evidenceCount", {
                count: row.original.revision.source_count,
              })}
            </span>
          )}
        </div>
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
        <Select
          value={params.get("state") || "all"}
          onValueChange={(v) =>
            setParams((p) => {
              if (v === "all") p.delete("state");
              else p.set("state", v);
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
      </div>
      <Collection query={query} columns={columns} filter={list} />
      {creating && (
        <CatalogIdentityForm
          catalogScope={catalog}
          onClose={() => setCreating(false)}
          onCreated={(id) => navigate(`/cmdb/models/${id}`)}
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
  const { t } = useTranslation();
  const { modelId } = useParams();
  const scope = useCatalogScope();
  const can = useCan();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const [reviewReason, setReviewReason] = useState("");
  const [confirmation, setConfirmation] = useState<{
    action: "publish" | "deprecate" | "submit_review" | "return_to_draft";
    key: string;
    etag: string;
  } | null>(null);
  const [form, setForm] = useState<"variant" | "revision" | null>(null);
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
  const data = revision.data?.data;
  const blocked = preview.data?.pages[0].issues.some((i) => i.blocking);
  return (
    <div className="space-y-6">
      <Link
        to="/cmdb/models"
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
          description={model.data?.product_family}
          action={
            <Button variant="outline" asChild>
              <Link
                to={`/cmdb/models/${modelId}?${new URLSearchParams({ ...Object.fromEntries(params), tab: "assets" })}`}
              >
                {t("catalog.assets")}
                <ArrowUpRight />
              </Link>
            </Button>
          }
        />
      )}
      {model.data && form === "variant" && (
        <CatalogIdentityForm
          modelId={modelId!}
          catalogScope={model.data.catalog_scope}
          onClose={() => setForm(null)}
          onCreated={() => {}}
        />
      )}
      {model.data && form === "revision" && (
        <CatalogRevisionForm
          modelId={modelId!}
          base={revision.data?.data}
          onClose={() => setForm(null)}
          onCreated={(id) =>
            setParams((p) => {
              p.set("revision", id);
              return p;
            })
          }
        />
      )}
      {allowed && (
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" onClick={() => setForm("variant")}>
            {t("catalog.newVariant")}
          </Button>
          <Button variant="outline" onClick={() => setForm("revision")}>
            {t(data ? "catalog.copyRevision" : "catalog.newRevision")}
          </Button>
        </div>
      )}
      {model.data && (
        <dl className="grid gap-x-8 gap-y-3 border-b pb-5 text-sm sm:grid-cols-3 lg:grid-cols-5">
          {[
            ["manufacturer", metadata.data?.manufacturer_name],
            ["family", model.data.product_family],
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
          ].map(([label, value]) => (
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
                <SelectItem value={data.model_revision_id}>
                  {variantNames.get(data.variant_id) || t("catalog.unknown")} ·{" "}
                  {data.revision_label} · {t("catalog." + data.state)}
                </SelectItem>
              )}
            {revisions.data?.pages
              .flatMap((p) => p.items)
              .map((r) => (
                <SelectItem
                  key={r.model_revision_id}
                  value={r.model_revision_id}
                >
                  {variantNames.get(r.variant_id) || t("catalog.unknown")} ·{" "}
                  {r.revision_label} · {t("catalog." + r.state)}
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
            <h3 className="font-medium">{t("catalog.reviewIssues")}</h3>
            <ul className="mt-2 space-y-1">
              {preview.data.pages[0].issues.map((issue, i) => (
                <li key={i}>
                  <code className="break-all text-xs">{issue.field_path}</code>{" "}
                  · {t("errors." + issue.code, { defaultValue: issue.message })}
                </li>
              ))}
            </ul>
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
            <TabsTrigger value="templates">
              {t("catalog.templates")}
            </TabsTrigger>
            <TabsTrigger value="sources">{t("catalog.sources")}</TabsTrigger>
            <TabsTrigger value="capabilities">
              {t("catalog.capabilities")}
            </TabsTrigger>
            <TabsTrigger value="compatibility">
              {t("catalog.compatibility")}
            </TabsTrigger>
            <TabsTrigger value="assets">{t("catalog.assets")}</TabsTrigger>
          </TabsList>
          <TabsContent value="specs" className="mt-6">
            <InfrastructureProfile value={data.specification.infrastructure} />
            {data.specification.extensions &&
              Object.keys(data.specification.extensions).length > 0 && (
                <section className="my-5 space-y-3">
                  <h3 className="font-semibold">{t("infra.extensions")}</h3>
                  <pre className="overflow-x-auto rounded-lg border bg-surface p-4 text-sm">
                    {JSON.stringify(data.specification.extensions, null, 2)}
                  </pre>
                </section>
              )}

            <dl className="grid gap-x-12 gap-y-5 rounded-lg border bg-surface p-6 sm:grid-cols-2 lg:grid-cols-3">
              {(
                [
                  "u_height",
                  "width_mm",
                  "height_mm",
                  "depth_mm",
                  "weight_kg",
                  "power_w",
                  "gpu_memory_bytes",
                  "gpu_form_factor",
                  "mig_capable",
                ] as const
              )
                .filter(
                  (k) =>
                    !data.specification.infrastructure ||
                    ["gpu", "server", "other"].includes(
                      data.specification.infrastructure.category,
                    ) ||
                    (!k.startsWith("gpu_") &&
                      k !== "mig_capable" &&
                      (k !== "u_height" ||
                        data.specification.infrastructure.category !== "rack")),
                )
                .map((k) => (
                  <div key={k}>
                    <dt className="text-xs text-muted-foreground">
                      {t("catalog." + k)}
                    </dt>
                    <dd className="mt-1.5 text-sm font-medium tabular-nums">
                      {data.specification[k] == null
                        ? t("catalog.unknown")
                        : typeof data.specification[k] === "boolean"
                          ? t(
                              data.specification[k]
                                ? "catalog.yes"
                                : "catalog.no",
                            )
                          : String(data.specification[k])}
                    </dd>
                  </div>
                ))}
            </dl>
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
