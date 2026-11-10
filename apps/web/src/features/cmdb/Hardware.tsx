import { HardwareRelations } from "./HardwareRelations";
import { MIGHierarchy } from "./MIGHierarchy";
import { Installations } from "./Installations";
import { ComponentExpectations } from "./ComponentExpectations";
import "./hardware-i18n";
import { ObservationReview } from "./ObservationReview";
import { useState } from "react";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { Search, Cpu, Loader2 } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Field, ErrorNotice, CopyValue, DateValue } from "../admin/common";
import { useCatalogScope } from "./catalog-api";
import { CatalogRows } from "./CatalogTables";
import { useAsset } from "./api";

export function HardwareInventory({ assetId }: { assetId: string }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const [cursor, setCursor] = useState<string>();
  const [relation, setRelation] = useState<{ id: string; name: string }>();
  const [gpu, setGPU] = useState<{ id: string; name: string }>();
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "hardware", assetId, cursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/components", {
          params: { path: { assetId }, query: { cursor, limit: 50 } },
        }),
      ),
  });
  return (
    <section className="space-y-4">
      <ComponentExpectations assetId={assetId} />
      <div className="flex items-center gap-2">
        <Cpu className="size-4 text-muted-foreground" />
        <h2 className="font-semibold">{t("hw.inventory")}</h2>
      </div>
      <p className="text-sm text-muted-foreground">{t("hw.distinction")}</p>
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-24" />
      ) : query.data?.items.length ? (
        <CatalogRows
          items={query.data.items}
          columns={[
            {
              accessorKey: "display_name",
              header: t("cm.name"),
              cell: ({ row }) => (
                <span className="block min-w-48 max-w-64 whitespace-normal break-all font-medium">
                  {row.original.display_name}
                </span>
              ),
            },
            {
              accessorKey: "component_type",
              header: t("cm.type"),
              cell: ({ row }) => row.original.component_type.toUpperCase(),
            },
            {
              id: "physical_parent",
              header: t("inst.parent"),
              cell: ({ row }) => (
                <div className="min-w-40 max-w-56 whitespace-normal break-all text-xs">
                  <p>{row.original.parent_display_name}</p>
                  {row.original.slot_name && (
                    <p className="text-muted-foreground">
                      {row.original.slot_name}
                    </p>
                  )}
                </div>
              ),
            },
            {
              accessorKey: "fact_state",
              header: t("cm.fact"),
              cell: ({ row }) => (
                <Badge variant="outline">
                  {t("hw." + row.original.fact_state)}
                </Badge>
              ),
            },
            {
              id: "source",
              header: t("cm.source"),
              cell: ({ row }) => (
                <span>
                  {row.original.provenance[0]?.source_system} ·{" "}
                  <DateValue value={row.original.provenance[0]?.observed_at} />
                </span>
              ),
            },
            {
              id: "evidence",
              header: t("hw.evidence"),
              cell: ({ row }) => (
                <span className="block min-w-48 max-w-64 whitespace-normal break-all text-xs">
                  {row.original.provenance[0]?.evidence_ref}
                </span>
              ),
            },
            {
              id: "mig",
              header: t("mig.open"),
              cell: ({ row }) =>
                row.original.component_type === "gpu" ? (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      setGPU({
                        id: row.original.ci_id,
                        name: row.original.display_name,
                      })
                    }
                  >
                    {t("mig.open")}
                  </Button>
                ) : null,
            },
            {
              id: "relations",
              header: t("rel.title"),
              cell: ({ row }) => (
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() =>
                    setRelation({
                      id: row.original.ci_id,
                      name: row.original.display_name,
                    })
                  }
                >
                  {t("rel.open")}
                </Button>
              ),
            },
            {
              id: "identity",
              header: t("cm.identity"),
              cell: ({ row }) => <CopyValue value={row.original.ci_id} />,
            },
          ]}
        />
      ) : (
        !query.isError && (
          <p className="rounded-lg border border-dashed p-5 text-sm text-muted-foreground">
            {t("hw.empty")}
          </p>
        )
      )}
      <div className="flex gap-2">
        {cursor && (
          <Button variant="outline" onClick={() => setCursor(undefined)}>
            {t("cm.first")}
          </Button>
        )}
        {query.data?.has_more && (
          <Button
            variant="outline"
            onClick={() => setCursor(query.data?.next_cursor || undefined)}
          >
            {t("cm.next")}
          </Button>
        )}
      </div>
      {gpu && (
        <MIGHierarchy
          key={gpu.id}
          gpuId={gpu.id}
          name={gpu.name}
          onClose={() => setGPU(undefined)}
        />
      )}
      {relation && (
        <HardwareRelations
          key={relation.id}
          ciId={relation.id}
          assetId={assetId}
          name={relation.name}
          onClose={() => setRelation(undefined)}
        />
      )}
      <Installations assetId={assetId} />
      <ObservationReview assetId={assetId} />
    </section>
  );
}
export function GPUIdentitySearch() {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const [open, setOpen] = useState(false);
  const [lookupSequence, setLookupSequence] = useState(0);
  const [submitted, setSubmitted] = useState<{
    value: string;
    valid_at?: string;
    known_at?: string;
  }>();
  const form = useForm({
    defaultValues: { value: "", valid_at: "", known_at: "" },
  });
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "gpu-lookup", submitted, lookupSequence],
    enabled: open && !!submitted,
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/identity/lookup", {
          params: { query: { identifier_type: "gpu_uuid", ...submitted! } },
        }),
      ),
  });
  const gpu = query.data?.gpu;
  const host = useAsset(gpu?.host_ci_id || undefined);
  return (
    <>
      <Button variant="outline" onClick={() => setOpen(true)}>
        <Search />
        {t("hw.lookup")}
      </Button>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>{t("hw.lookup")}</SheetTitle>
            <SheetDescription>{t("hw.lookupHelp")}</SheetDescription>
          </SheetHeader>
          <div className="space-y-6 p-6">
            <form
              className="space-y-4"
              onSubmit={form.handleSubmit((v) => {
                setLookupSequence((n) => n + 1);
                setSubmitted({
                  value: v.value.trim(),
                  ...(v.valid_at
                    ? { valid_at: new Date(v.valid_at).toISOString() }
                    : {}),
                  ...(v.known_at
                    ? { known_at: new Date(v.known_at).toISOString() }
                    : {}),
                });
              })}
            >
              <Field label="GPU UUID" error={!!form.formState.errors.value}>
                <Input
                  {...form.register("value", {
                    required: true,
                    pattern:
                      /^GPU-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i,
                  })}
                  placeholder="GPU-…"
                  autoComplete="off"
                />
              </Field>
              <div className="grid gap-4 sm:grid-cols-2">
                <Field label={t("hw.validAt")}>
                  <Input type="datetime-local" {...form.register("valid_at")} />
                </Field>
                <Field label={t("hw.knownAt")}>
                  <Input type="datetime-local" {...form.register("known_at")} />
                </Field>
              </div>
              <p className="text-xs text-muted-foreground">
                {t("hw.timeHelp")}
              </p>
              <Button disabled={query.isFetching}>
                {query.isFetching ? (
                  <Loader2 className="animate-spin" />
                ) : (
                  <Search />
                )}
                {t("hw.search")}
              </Button>
            </form>
            <ErrorNotice
              error={query.error}
              retry={() => void query.refetch()}
            />
            {query.isFetching ? (
              <Skeleton className="h-40" />
            ) : (
              query.data && (
                <div className="space-y-5" aria-live="polite">
                  <Badge variant="outline">
                    {t("hw." + query.data.outcome)}
                  </Badge>
                  {query.data.matched_ci && (
                    <>
                      <h3 className="text-lg font-semibold">
                        {query.data.matched_ci.display_name}
                      </h3>
                      <CopyValue value={query.data.matched_ci.ci_id} />
                    </>
                  )}
                  {gpu && (
                    <>
                      <ErrorNotice error={host.error} />
                      <div className="rounded-lg border bg-surface p-4">
                        <p className="mb-2 text-xs text-muted-foreground">
                          {t("hw.host")}
                        </p>
                        {host.isPending ? (
                          <Skeleton className="h-6" />
                        ) : (
                          host.data && (
                            <Button
                              variant="link"
                              className="h-auto p-0"
                              asChild
                            >
                              <Link
                                to={"/cmdb/assets/" + host.data.asset_id}
                                onClick={() => setOpen(false)}
                              >
                                {host.data.display_name}
                              </Link>
                            </Button>
                          )
                        )}
                        <p className="mt-3 text-xs text-muted-foreground">
                          {t("hw.exactModel")}
                        </p>
                        {gpu.model_revision_id ? (
                          <CopyValue value={gpu.model_revision_id} />
                        ) : (
                          <p className="mt-1 text-sm">{t("catalog.unknown")}</p>
                        )}
                      </div>
                      <h3 className="font-semibold">{t("cm.alias")}</h3>
                      <div className="divide-y rounded-lg border">
                        {gpu.external_refs.map((ref) => (
                          <div
                            key={ref.external_ref_id}
                            className="space-y-2 p-3"
                          >
                            <div className="text-xs text-muted-foreground">
                              {ref.identifier_type} · {ref.provider} ·{" "}
                              {ref.entity_family}
                            </div>
                            <code className="block break-all text-sm">
                              {ref.identifier_value}
                            </code>
                            {ref.generation && (
                              <p className="text-xs">
                                {t("hw.epoch")}: {ref.generation}
                              </p>
                            )}
                            <DateValue value={ref.valid_from} />
                          </div>
                        ))}
                      </div>
                      <p className="text-xs text-muted-foreground">
                        {t("hw.aliasHelp")}
                      </p>
                      <h3 className="font-semibold">{t("hw.relationship")}</h3>
                      {gpu.relationships.map((rel) => (
                        <div
                          key={rel.relationship_id}
                          className="space-y-2 rounded-lg border p-3 text-sm"
                        >
                          <Badge variant="outline">
                            {rel.relationship_type}
                          </Badge>
                          <div>
                            {t("hw.validAt")}:{" "}
                            <DateValue value={rel.valid_from} />
                          </div>
                          <div>
                            {t("hw.knownAt")}:{" "}
                            <DateValue value={rel.recorded_from} />
                          </div>
                          <p className="break-words text-muted-foreground">
                            {rel.provenance[0]?.evidence_ref}
                          </p>
                        </div>
                      ))}
                    </>
                  )}
                  {!query.data.matched_ci && (
                    <p className="text-sm text-muted-foreground">
                      {t("hw.unresolvedHelp")}
                    </p>
                  )}
                </div>
              )
            )}
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
