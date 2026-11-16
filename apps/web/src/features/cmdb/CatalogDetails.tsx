import { Link } from "@/routing";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { useSession } from "../auth/session";
import { useEngineering } from "../project/context";
import { Collection, useList } from "../admin/common";
import { CatalogRows } from "./CatalogTables";
import { useCatalogScope, type Revision } from "./catalog-api";
export function TemplateDetails({ data }: { data: Revision }) {
  const { t } = useTranslation();
  const count = new Map(
    data.component_templates?.map((c) => [c.template_path, c.quantity]),
  );
  const parent = (ref: string | null) => ref || t("catalog.unassigned");
  return (
    <div className="space-y-7">
      <p className="text-sm text-muted-foreground">
        {t("catalog.expectedHelp")}
      </p>
      <section className="space-y-3">
        <h3 className="font-semibold">{t("catalog.component")}</h3>
        <CatalogRows
          items={data.component_templates || []}
          columns={[
            { accessorKey: "template_path", header: t("catalog.path") },
            {
              accessorKey: "component_type",
              header: t("catalog.componentKind"),
              cell: ({ row }) => row.original.component_type.toUpperCase(),
            },
            { accessorKey: "quantity", header: t("catalog.quantity") },
            {
              accessorKey: "slot_template_ref",
              header: t("catalog.slotRef"),
              cell: ({ row }) => parent(row.original.slot_template_ref),
            },
            {
              accessorKey: "model_revision_id",
              header: t("catalog.componentModel"),
              cell: ({ row }) =>
                row.original.model_revision_id ? (
                  <code className="break-all text-xs">
                    {row.original.model_revision_id}
                  </code>
                ) : (
                  t("catalog.unknown")
                ),
            },
          ]}
        />
      </section>
      <section className="space-y-3">
        <h3 className="font-semibold">{t("catalog.slot")}</h3>
        <CatalogRows
          items={data.slot_templates || []}
          columns={[
            { accessorKey: "template_path", header: t("catalog.path") },
            { accessorKey: "slot_name", header: t("catalog.name") },
            { accessorKey: "slot_type", header: t("catalog.type") },
            { accessorKey: "capacity", header: t("catalog.capacity") },
            {
              accessorKey: "supported_component_types",
              header: t("catalog.supportedTypes"),
              cell: ({ row }) => (
                <div className="flex flex-wrap gap-1">
                  {row.original.supported_component_types.map((v) => (
                    <Badge variant="outline" key={v}>
                      {v.toUpperCase()}
                    </Badge>
                  ))}
                </div>
              ),
            },
          ]}
        />
      </section>
      <section className="space-y-3">
        <h3 className="font-semibold">{t("catalog.interface")}</h3>
        <CatalogRows
          items={data.interface_templates || []}
          columns={[
            { accessorKey: "template_path", header: t("catalog.path") },
            { accessorKey: "name", header: t("catalog.name") },
            { accessorKey: "interface_kind", header: t("catalog.kindDetail") },
            { accessorKey: "network_purpose", header: t("catalog.purpose") },
            {
              accessorKey: "component_template_ref",
              header: t("catalog.parentComponent"),
              cell: ({ row }) => parent(row.original.component_template_ref),
            },
            {
              id: "quantity",
              header: t("catalog.quantity"),
              cell: ({ row }) =>
                row.original.component_template_ref
                  ? count.get(row.original.component_template_ref) ||
                    t("catalog.unknown")
                  : 1,
            },
          ]}
        />
      </section>
      <section className="space-y-3">
        <h3 className="font-semibold">{t("catalog.port")}</h3>
        <CatalogRows
          items={data.port_templates || []}
          columns={[
            { accessorKey: "template_path", header: t("catalog.path") },
            { accessorKey: "name", header: t("catalog.name") },
            { accessorKey: "port_kind", header: t("catalog.kindDetail") },
            {
              accessorKey: "supported_speed_bps",
              header: t("catalog.bps"),
              cell: ({ row }) =>
                row.original.supported_speed_bps.length
                  ? row.original.supported_speed_bps
                      .map((n) => n / 1e9)
                      .join(" / ")
                  : t("catalog.unknown"),
            },
            {
              accessorKey: "component_template_ref",
              header: t("catalog.parentComponent"),
              cell: ({ row }) => parent(row.original.component_template_ref),
            },
            {
              id: "quantity",
              header: t("catalog.quantity"),
              cell: ({ row }) =>
                row.original.component_template_ref
                  ? count.get(row.original.component_template_ref) ||
                    t("catalog.unknown")
                  : 1,
            },
          ]}
        />
      </section>
    </div>
  );
}
export function CapabilityDetails({ data }: { data: Revision }) {
  const { t } = useTranslation();
  const counts = new Map<string, number>();
  for (const c of data.component_templates || [])
    counts.set(
      c.component_type,
      (counts.get(c.component_type) || 0) + c.quantity,
    );
  return (
    <section className="space-y-4">
      <p className="text-sm text-muted-foreground">
        {t("catalog.capabilityHelp")}
      </p>
      <CatalogRows
        items={[...counts].map(([kind, quantity]) => ({ kind, quantity }))}
        columns={[
          {
            accessorKey: "kind",
            header: t("catalog.componentKind"),
            cell: ({ row }) => row.original.kind.toUpperCase(),
          },
          { accessorKey: "quantity", header: t("catalog.quantity") },
        ]}
      />
      {["gpu_memory_bytes", "gpu_form_factor", "mig_capable"].some(
        (k) => data.specification[k as keyof typeof data.specification] != null,
      ) && (
        <dl className="grid gap-4 rounded-lg border bg-surface p-5 sm:grid-cols-3">
          {(["gpu_memory_bytes", "gpu_form_factor", "mig_capable"] as const)
            .filter((k) => data.specification[k] != null)
            .map((k) => (
              <div key={k}>
                <dt className="text-xs text-muted-foreground">
                  {t("catalog." + k)}
                </dt>
                <dd className="mt-2 text-sm">
                  {data.specification[k] == null
                    ? t("catalog.unknown")
                    : typeof data.specification[k] === "boolean"
                      ? t(data.specification[k] ? "catalog.yes" : "catalog.no")
                      : String(data.specification[k])}
                </dd>
              </div>
            ))}
        </dl>
      )}
    </section>
  );
}
export function CompatibilityDetails({ data }: { data: Revision }) {
  const { t } = useTranslation();
  const qualified = data.specification.extensions?.qualified_compatibility;
  const qualifications = Array.isArray(qualified)
    ? qualified.filter(
        (v): v is Record<string, unknown> =>
          !!v && typeof v === "object" && !Array.isArray(v),
      )
    : [];
  const refs = data.source_evidence.filter((e) =>
    e.field_path.startsWith("compatibility."),
  );
  return (
    <section className="space-y-4">
      <p className="text-sm text-muted-foreground">
        {t("catalog.compatibilityHelp")}
      </p>
      {qualifications.length > 0 && (
        <CatalogRows
          items={qualifications}
          columns={[
            { accessorKey: "device_family", header: t("catalog.model") },
            {
              accessorKey: "software_context",
              header: t("catalog.compatibility"),
            },
            { accessorKey: "restriction", header: t("catalog.specs") },
            {
              accessorKey: "source_url",
              header: t("catalog.sources"),
              cell: ({ row }) => (
                <span className="break-all text-xs">
                  {String(row.original.source_url || "")}
                </span>
              ),
            },
          ]}
        />
      )}
      {!refs.length && !qualifications.length ? (
        <p className="rounded-lg border bg-surface p-5 text-sm text-muted-foreground">
          {t("catalog.noCompatibility")}
        </p>
      ) : (
        <CatalogRows
          items={refs}
          columns={[
            { accessorKey: "field_path", header: t("catalog.sourceField") },
            { accessorKey: "source_title", header: t("catalog.sources") },
            {
              accessorKey: "source_url",
              header: t("catalog.source_url"),
              cell: ({ row }) => (
                <span className="break-all text-xs">
                  {row.original.source_url}
                </span>
              ),
            },
            {
              accessorKey: "source_revision",
              header: t("catalog.source_revision"),
            },
          ]}
        />
      )}
    </section>
  );
}
export function BoundModelAssets({ modelId }: { modelId: string }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const { session } = useSession();
  const engineering = useEngineering();
  const list = useList("bound_");
  const query = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "bound-model-assets",
      modelId,
      list.q,
      list.cursor,
    ],
    enabled: !!(session?.tenant_id || engineering.data?.project_id),
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets", {
          params: {
            query: {
              model_id: modelId,
              project_id: engineering.data?.project_id || undefined,
              q: list.q,
              cursor: list.cursor,
              limit: 50,
            },
          },
        }),
      ),
  });
  if (!session?.tenant_id && !engineering.data?.project_id)
    return (
      <p className="text-sm text-muted-foreground">
        {t("catalog.selectTenant")}
      </p>
    );
  return (
    <section className="space-y-4">
      <p className="text-sm text-muted-foreground">
        {t("catalog.allVersionsAssets")}
      </p>
      <Collection
        query={query}
        filter={list}
        columns={[
          {
            accessorKey: "display_name",
            header: t("cm.name"),
            cell: ({ row }) => (
              <Link
                className="font-medium text-primary hover:underline"
                to={`/cmdb/assets/${row.original.asset_id}`}
              >
                {row.original.display_name}
              </Link>
            ),
          },
          { accessorKey: "asset_type", header: t("cm.type") },
          {
            accessorKey: "fact_state",
            header: t("cm.assetFact"),
            cell: ({ row }) => t("cm.fact_" + row.original.fact_state),
          },
          {
            id: "model",
            header: t("catalog.revision"),
            cell: ({ row }) => (
              <Button variant="link" asChild className="h-auto p-0">
                <Link
                  to={`/cmdb/models/${modelId}?revision=${row.original.model_revision_id}`}
                >
                  {t("catalog.viewBoundRevision")}
                </Link>
              </Button>
            ),
          },
        ]}
      />
    </section>
  );
}
