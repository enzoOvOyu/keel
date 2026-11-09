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
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
} from "@tanstack/react-table";
import { ArrowLeft, ArrowUpRight, Layers, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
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
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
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
export function CatalogRows<T>({
  items,
  columns,
}: {
  items: T[];
  columns: ColumnDef<T>[];
}) {
  const { t } = useTranslation();
  const table = useReactTable({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
  });
  return (
    <div className="overflow-hidden rounded-lg border bg-surface">
      <Table>
        <TableHeader>
          {table.getHeaderGroups().map((g) => (
            <TableRow key={g.id}>
              {g.headers.map((h) => (
                <TableHead key={h.id}>
                  {flexRender(h.column.columnDef.header, h.getContext())}
                </TableHead>
              ))}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {table.getRowModel().rows.map((row) => (
            <TableRow key={row.id}>
              {row.getVisibleCells().map((c) => (
                <TableCell key={c.id}>
                  {flexRender(c.column.columnDef.cell, c.getContext())}
                </TableCell>
              ))}
            </TableRow>
          ))}
          {!items.length && (
            <TableRow>
              <TableCell
                colSpan={columns.length}
                className="h-28 text-center text-muted-foreground"
              >
                {t("catalog.empty")}
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>
    </div>
  );
}
export function CatalogStatus({ state }: { state: string }) {
  const { t } = useTranslation();
  return (
    <Badge
      variant="outline"
      className={
        state === "published"
          ? "border-success/20 bg-success-subtle text-success"
          : "text-muted-foreground"
      }
    >
      {t("catalog." + state, { defaultValue: state })}
    </Badge>
  );
}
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
    queryKey: ["cmdb", ...scope, "models", catalog, list.q, list.cursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/models", {
          params: {
            query: {
              catalog_scope: catalog,
              q: list.q,
              cursor: list.cursor,
              limit: 50,
            },
          },
        }),
      ),
  });
  const columns: ColumnDef<Model>[] = [
    {
      accessorKey: "model_name",
      header: t("catalog.model"),
      cell: ({ row }) =>
        onSelect ? (
          <Button
            variant="link"
            className="h-auto p-0 text-left"
            onClick={() => onSelect(row.original)}
          >
            {row.original.model_name}
            <ArrowUpRight className="size-3.5" />
          </Button>
        ) : (
          <Link
            className="font-medium text-primary hover:underline"
            to={`/cmdb/models/${row.original.model_id}`}
          >
            {row.original.model_name}
          </Link>
        ),
    },
    {
      accessorKey: "product_family",
      header: t("catalog.family"),
      cell: ({ row }) => row.original.product_family || t("catalog.unknown"),
    },
    {
      accessorKey: "catalog_scope",
      header: t("catalog.scope"),
      cell: ({ row }) => (
        <Badge variant="outline">
          {t("catalog." + row.original.catalog_scope)}
        </Badge>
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
  const [confirmation, setConfirmation] = useState<{
    action: "publish" | "deprecate";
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
  const blocked = preview.data?.pages[0].issues.some(
    (i) => i.code === "EVIDENCE_REJECTED",
  );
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
              <Link to={`/cmdb/assets?model_id=${modelId}`}>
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
        <div className="flex-1" />
        {data && allowed && data.state !== "deprecated" && (
          <Button
            variant={data.state === "published" ? "outline" : "default"}
            disabled={!revision.data?.etag || blocked}
            onClick={() => {
              transition.reset();
              setConfirmation({
                action: data.state === "published" ? "deprecate" : "publish",
                key: crypto.randomUUID(),
                etag: revision.data!.etag,
              });
            }}
          >
            {t(
              data.state === "published"
                ? "catalog.deprecate"
                : "catalog.publish",
            )}
          </Button>
        )}
      </div>
      <ErrorNotice
        error={revision.error || revisions.error || variants.error}
        retry={() => void revision.refetch()}
      />
      {revision.isFetching && <Skeleton className="h-12" />}
      {data && (
        <Tabs defaultValue="specs">
          <TabsList>
            <TabsTrigger value="specs">{t("catalog.specs")}</TabsTrigger>
            <TabsTrigger value="templates">
              {t("catalog.templates")}
            </TabsTrigger>
            <TabsTrigger value="sources">{t("catalog.sources")}</TabsTrigger>
          </TabsList>
          <TabsContent value="specs" className="mt-6">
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
              ).map((k) => (
                <div key={k}>
                  <dt className="text-xs text-muted-foreground">
                    {t("catalog." + k)}
                  </dt>
                  <dd className="mt-1.5 text-sm font-medium tabular-nums">
                    {data.specification[k] === undefined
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
            <PreviewTable modelId={modelId!} revisionId={revisionId!} />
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
              {t(
                confirmation?.action === "deprecate"
                  ? "catalog.deprecate"
                  : "catalog.publish",
              )}
            </DialogTitle>
            <DialogDescription>
              {t(
                confirmation?.action === "deprecate"
                  ? "catalog.deprecateHelp"
                  : "catalog.publishHelp",
              )}
            </DialogDescription>
          </DialogHeader>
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
              {t(
                confirmation?.action === "deprecate"
                  ? "catalog.deprecate"
                  : "catalog.publish",
              )}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
