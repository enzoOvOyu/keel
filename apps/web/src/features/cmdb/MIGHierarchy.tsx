import "./mig-i18n";
import { useState } from "react";
import { useForm, useFieldArray, useWatch } from "react-hook-form";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Plus, Layers3, Loader2, X, Trash2, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { ErrorNotice, Field, DateValue, CopyValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useCommandHeaders } from "./api";
import { RegisterProducer } from "./ObservationReview";
import { CatalogRows } from "./CatalogTables";
type Resource = components["schemas"]["CmdbMIGResource"];
type Observation = components["schemas"]["CmdbMIGObservation"];
type Producer = components["schemas"]["CmdbObservationProducer"];
function pastMIGObservation(value: string) {
  return new Date(value).getTime() <= Date.now();
}
function resourceName(r: Resource) {
  return r.entity_family === "instance"
    ? `GI ${r.gi_id}`
    : `GI ${r.gi_id} / CI ${r.compute_instance_id}`;
}
export function MIGHierarchy({
  gpuId,
  name,
  onClose,
}: {
  gpuId: string;
  name: string;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [cursor, setCursor] = useState<string>();
  const [observationCursor, setObservationCursor] = useState<string>();
  const [times, setTimes] = useState<{ valid_at?: string; known_at?: string }>(
    {},
  );
  const [mode, setMode] = useState<"capture" | "source">();
  const [review, setReview] = useState<Observation>();
  const form = useForm({ defaultValues: { valid_at: "", known_at: "" } });
  const canEdit = engineering.data?.permissions.includes("cmdb.assets.update");
  const canSource = engineering.data?.permissions.includes(
    "cmdb.sources.manage",
  );
  const resources = useQuery({
    queryKey: ["cmdb", ...scope, "mig-resources", gpuId, times, cursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/gpus/{gpuId}/mig-resources", {
          params: { path: { gpuId }, query: { ...times, cursor, limit: 50 } },
        }),
      ),
  });
  const observations = useQuery({
    queryKey: ["cmdb", ...scope, "mig-observations", gpuId, observationCursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/gpus/{gpuId}/mig-observations", {
          params: {
            path: { gpuId },
            query: { cursor: observationCursor, limit: 20 },
          },
        }),
      ),
  });
  const done = async () => {
    setMode(undefined);
    setReview(undefined);
    await cache.invalidateQueries({ queryKey: ["cmdb"] });
  };
  return (
    <section
      className="space-y-4 rounded-xl border bg-surface p-4 sm:p-5"
      aria-label={t("mig.title")}
    >
      <div className="flex items-start justify-between gap-4">
        <div className="min-w-0">
          <h2 className="flex items-center gap-2 font-semibold">
            <Layers3 className="size-4" />
            {t("mig.title")}
          </h2>
          <p className="mt-1 break-all text-sm">{name}</p>
          <p className="mt-2 max-w-3xl text-sm text-muted-foreground">
            {t("mig.help")}
          </p>
        </div>
        <Button
          variant="ghost"
          size="icon"
          aria-label={t("mig.close")}
          onClick={onClose}
        >
          <X />
        </Button>
      </div>
      <Tabs defaultValue="hierarchy">
        <TabsList>
          <TabsTrigger value="hierarchy">{t("mig.hierarchy")}</TabsTrigger>
          <TabsTrigger value="observations">
            {t("mig.observations")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="hierarchy" className="space-y-4 pt-3">
          <details className="rounded-lg border p-3">
            <summary className="cursor-pointer text-sm font-medium">
              {t("real.history")}
            </summary>
            <form
              className="mt-3 flex flex-wrap items-end gap-3"
              onSubmit={form.handleSubmit((v) => {
                setTimes({
                  valid_at: v.valid_at
                    ? new Date(v.valid_at).toISOString()
                    : undefined,
                  known_at: v.known_at
                    ? new Date(v.known_at).toISOString()
                    : undefined,
                });
                setCursor(undefined);
              })}
            >
              <Field label={t("hw.validAt")}>
                <Input type="datetime-local" {...form.register("valid_at")} />
              </Field>
              <Field label={t("hw.knownAt")}>
                <Input type="datetime-local" {...form.register("known_at")} />
              </Field>
              <Button variant="outline">{t("mig.queryHistory")}</Button>
              <Button
                type="button"
                variant="ghost"
                onClick={() => {
                  form.reset();
                  setTimes({});
                  setCursor(undefined);
                }}
              >
                {t("real.current")}
              </Button>
            </form>
          </details>
          <ErrorNotice
            error={resources.error}
            retry={() => void resources.refetch()}
          />
          {resources.isPending ? (
            <Skeleton className="h-28" />
          ) : (
            resources.data && (
              <>
                <div className="flex flex-wrap items-center gap-3 text-sm">
                  <Badge variant="outline">
                    {t("mig.generation")}:{" "}
                    {resources.data.generation || t("catalog.unknown")}
                  </Badge>
                  {resources.data.observed_at && (
                    <DateValue value={resources.data.observed_at} />
                  )}
                  <span className="text-xs text-muted-foreground">
                    {t("mig.sourceState")}
                  </span>
                </div>
                {resources.data.items.length ? (
                  <CatalogRows
                    items={[...resources.data.items].sort(
                      (a, b) =>
                        a.resource.gi_id - b.resource.gi_id ||
                        Number(
                          a.resource.entity_family === "compute_instance",
                        ) -
                          Number(
                            b.resource.entity_family === "compute_instance",
                          ) ||
                        (a.resource.compute_instance_id ?? 0) -
                          (b.resource.compute_instance_id ?? 0),
                    )}
                    columns={[
                      {
                        id: "hierarchy",
                        header: t("mig.hierarchy"),
                        cell: ({ row }) => (
                          <span
                            className={
                              row.original.resource.entity_family ===
                              "compute_instance"
                                ? "block min-w-32 pl-4 font-medium"
                                : "block min-w-32 font-semibold"
                            }
                          >
                            {resourceName(row.original.resource)}
                          </span>
                        ),
                      },
                      {
                        id: "profile",
                        header: t("mig.profile"),
                        cell: ({ row }) => (
                          <span className="block min-w-32 max-w-48 whitespace-normal break-all">
                            {row.original.resource.profile}
                          </span>
                        ),
                      },
                      {
                        id: "uuid",
                        header: "MIG UUID",
                        cell: ({ row }) => (
                          <span className="block min-w-40 max-w-56 whitespace-normal break-all font-mono text-xs">
                            {row.original.resource.mig_uuid ||
                              t("catalog.unknown")}
                          </span>
                        ),
                      },
                      {
                        id: "source",
                        header: t("hw.evidence"),
                        cell: ({ row }) => (
                          <div className="min-w-40 max-w-56 whitespace-normal break-all text-xs">
                            <p>{row.original.provenance[0]?.evidence_ref}</p>
                            <DateValue value={row.original.valid_from} />
                          </div>
                        ),
                      },
                      {
                        id: "identity",
                        header: t("cm.identity"),
                        cell: ({ row }) => (
                          <CopyValue
                            value={row.original.resource.resource_ci_id}
                          />
                        ),
                      },
                    ]}
                  />
                ) : (
                  <p className="rounded-lg border border-dashed p-5 text-sm text-muted-foreground">
                    {t(resources.data.generation ? "mig.empty" : "mig.unknown")}
                  </p>
                )}
              </>
            )
          )}
          <div className="flex gap-2">
            {cursor && (
              <Button variant="ghost" onClick={() => setCursor(undefined)}>
                {t("cm.first")}
              </Button>
            )}
            {resources.data?.has_more && (
              <Button
                variant="outline"
                onClick={() =>
                  setCursor(resources.data?.next_cursor || undefined)
                }
              >
                {t("cm.next")}
              </Button>
            )}
          </div>
        </TabsContent>
        <TabsContent value="observations" className="space-y-4 pt-3">
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              disabled={!canSource || !engineering.data?.project_id}
              title={!canSource ? t("real.readonly") : undefined}
              onClick={() => setMode("source")}
            >
              <ShieldCheck />
              {t("mig.source")}
            </Button>
            <Button
              disabled={!canEdit || !engineering.data?.project_id}
              title={!canEdit ? t("real.readonly") : undefined}
              onClick={() => setMode("capture")}
            >
              <Plus />
              {t("mig.capture")}
            </Button>
          </div>
          <p className="text-sm text-muted-foreground">
            {t("mig.observationHelp")}
          </p>
          <ErrorNotice
            error={observations.error}
            retry={() => void observations.refetch()}
          />
          {observations.isPending ? (
            <Skeleton className="h-24" />
          ) : observations.data?.items.length ? (
            <CatalogRows
              items={observations.data.items}
              columns={[
                {
                  id: "generation",
                  header: t("mig.generation"),
                  cell: ({ row }) => (
                    <span className="min-w-32">
                      {row.original.hierarchy?.generation ||
                        t("catalog.unknown")}
                    </span>
                  ),
                },
                {
                  id: "coverage",
                  header: t("mig.coverage"),
                  cell: ({ row }) =>
                    row.original.hierarchy
                      ? t(
                          row.original.hierarchy.complete_snapshot
                            ? "mig.complete"
                            : "mig.partial",
                        )
                      : row.original.assertion.value_state,
                },
                {
                  id: "time",
                  header: t("hw.validAt"),
                  cell: ({ row }) => (
                    <DateValue value={row.original.assertion.observed_at} />
                  ),
                },
                {
                  id: "status",
                  header: t("mig.reviewState"),
                  cell: ({ row }) => (
                    <Badge variant="outline">
                      {t("mig." + row.original.resolution)}
                    </Badge>
                  ),
                },
                {
                  id: "action",
                  header: t("real.action"),
                  cell: ({ row }) =>
                    row.original.resolution === "pending" &&
                    row.original.status === "candidate" &&
                    row.original.hierarchy ? (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={!canEdit}
                        onClick={() => setReview(row.original)}
                      >
                        {t("mig.review")}
                      </Button>
                    ) : (
                      <span className="block min-w-32 max-w-48 whitespace-normal text-xs text-muted-foreground">
                        {row.original.review_reason ||
                          t("obs." + row.original.status)}
                      </span>
                    ),
                },
              ]}
            />
          ) : (
            !observations.isError && (
              <p className="text-sm text-muted-foreground">
                {t("mig.noObservations")}
              </p>
            )
          )}
          <div className="flex gap-2">
            {observationCursor && (
              <Button
                variant="ghost"
                onClick={() => setObservationCursor(undefined)}
              >
                {t("cm.first")}
              </Button>
            )}
            {observations.data?.has_more && (
              <Button
                variant="outline"
                onClick={() =>
                  setObservationCursor(
                    observations.data?.next_cursor || undefined,
                  )
                }
              >
                {t("cm.next")}
              </Button>
            )}
          </div>
        </TabsContent>
      </Tabs>
      <Sheet
        open={!!mode || !!review}
        onOpenChange={(v) => {
          if (!v) {
            setMode(undefined);
            setReview(undefined);
          }
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle>
              {t(
                review
                  ? "mig.review"
                  : mode === "source"
                    ? "mig.source"
                    : "mig.capture",
              )}
            </SheetTitle>
            <SheetDescription>
              {t(mode === "source" ? "mig.sourceHelp" : "mig.captureHelp")}
            </SheetDescription>
          </SheetHeader>
          <div className="p-6">
            {mode === "source" && engineering.data?.project_id && (
              <RegisterProducer
                project={engineering.data.project_id}
                deployment={engineering.data.deployment_id}
                fieldPaths={["gpu.mig_hierarchy"]}
                done={done}
              />
            )}{" "}
            {mode === "capture" && engineering.data?.project_id && (
              <CaptureMIG
                gpuId={gpuId}
                project={engineering.data.project_id}
                deployment={engineering.data.deployment_id}
                done={done}
              />
            )}{" "}
            {review && (
              <ReviewMIG gpuId={gpuId} observation={review} done={done} />
            )}
          </div>
        </SheetContent>
      </Sheet>
    </section>
  );
}
function ReviewMIG({
  gpuId,
  observation,
  done,
}: {
  gpuId: string;
  observation: Observation;
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const headers = useCommandHeaders();
  const form = useForm({
    defaultValues: { reason: "", decision: "accept" as "accept" | "reject" },
  });
  const decision = useWatch({ control: form.control, name: "decision" });
  const current = useQuery({
    queryKey: ["cmdb", ...scope, "mig-review-revision", gpuId],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/gpus/{gpuId}/mig-resources", {
          params: { path: { gpuId }, query: { limit: 1 } },
        }),
      ),
  });
  const mutation = useMutation({
    mutationFn: async (v: {
      reason: string;
      decision: "accept" | "reject";
    }) => {
      const body = { ...v, evidence_ref: observation.provenance.evidence_ref };
      return unwrap(
        await api.POST(
          "/cmdb/gpus/{gpuId}/mig-observations/{observationId}/review",
          {
            params: {
              path: { gpuId, observationId: observation.observation_id },
              header: {
                ...headers({ body, revision: current.data!.gpu_revision }),
                "If-Match": String(current.data!.gpu_revision),
              },
            },
            body,
          },
        ),
      );
    },
    onSuccess: async () => {
      toast.success(t("mig.reviewed"));
      await done();
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <div className="space-y-2 rounded-lg border bg-muted/30 p-4 text-sm">
        <p className="font-medium">
          {observation.hierarchy?.generation} ·{" "}
          {t(
            observation.hierarchy?.complete_snapshot
              ? "mig.complete"
              : "mig.partial",
          )}
        </p>
        <p className="break-all">{observation.provenance.evidence_ref}</p>
        <DateValue value={observation.assertion.observed_at} />
        {observation.hierarchy?.complete_snapshot && (
          <p className="text-muted-foreground">{t("mig.completeImpact")}</p>
        )}
      </div>
      <ResourcePreview resources={observation.hierarchy?.resources || []} />
      <ErrorNotice error={current.error} retry={() => void current.refetch()} />
      <Field label={t("mig.decision")}>
        <Select
          value={decision}
          onValueChange={(v) =>
            form.setValue("decision", v as "accept" | "reject")
          }
        >
          <SelectTrigger aria-label={t("mig.decision")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="accept">{t("mig.accept")}</SelectItem>
            <SelectItem value="reject">{t("mig.reject")}</SelectItem>
          </SelectContent>
        </Select>
      </Field>
      <Field label={t("mig.reviewReason")}>
        <Input
          {...form.register("reason", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      <ErrorNotice error={mutation.error} />
      {mutation.isError && (
        <Button
          type="button"
          variant="ghost"
          onClick={() => void current.refetch()}
        >
          {t("real.refresh")}
        </Button>
      )}
      <Button disabled={mutation.isPending || !current.data}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("mig.confirmReview")}
      </Button>
    </form>
  );
}
function ResourcePreview({ resources }: { resources: Resource[] }) {
  const { t } = useTranslation();
  return resources.length ? (
    <CatalogRows
      items={resources}
      columns={[
        {
          id: "name",
          header: t("mig.hierarchy"),
          cell: ({ row }) => resourceName(row.original),
        },
        { accessorKey: "profile", header: t("mig.profile") },
        {
          accessorKey: "mig_uuid",
          header: "MIG UUID",
          cell: ({ row }) => (
            <span className="block max-w-64 whitespace-normal break-all">
              {row.original.mig_uuid || t("catalog.unknown")}
            </span>
          ),
        },
      ]}
    />
  ) : (
    <p className="text-sm text-muted-foreground">{t("mig.zeroSnapshot")}</p>
  );
}
type Entry = {
  resource_id: string;
  family: "instance" | "compute_instance";
  gi: number;
  ci: number;
  profile: string;
  mig_uuid: string;
};
type CaptureValues = {
  generation: string;
  observed_at: string;
  complete: boolean;
  entries: Entry[];
};
function CaptureMIG({
  gpuId,
  project,
  deployment,
  done,
}: {
  gpuId: string;
  project: string;
  deployment: string | null;
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const headers = useCommandHeaders();
  const [producer, setProducer] = useState<Producer>();
  const [evidence, setEvidence] = useState("");
  const [ids] = useState(() => ({
    source: crypto.randomUUID(),
    item: crypto.randomUUID(),
  }));
  const [initialObservedAt] = useState(() =>
    new Date(Date.now() - new Date().getTimezoneOffset() * 60000)
      .toISOString()
      .slice(0, 19),
  );
  const form = useForm<CaptureValues>({
    defaultValues: {
      generation: "",
      observed_at: initialObservedAt,
      complete: false,
      entries: [],
    },
  });
  const entries = useFieldArray({ control: form.control, name: "entries" });
  const values = useWatch({ control: form.control });
  const sources = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "mig-producers", project, deployment],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/observation-producers", {
          params: {
            query: {
              project_id: project,
              deployment_id: deployment || undefined,
              cursor: pageParam,
              limit: 50,
            },
          },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const current = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "mig-capture-current", gpuId],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/gpus/{gpuId}/mig-resources", {
          params: { path: { gpuId }, query: { cursor: pageParam, limit: 200 } },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const producers =
    sources.data?.pages
      .flatMap((p) => p.items)
      .filter(
        (p) =>
          p.enabled &&
          p.source_system === "manual" &&
          p.field_paths.includes("gpu.mig_hierarchy"),
      ) || [];
  const mutation = useMutation({
    mutationFn: async (v: CaptureValues) => {
      const existing =
        current.data?.pages
          .flatMap((p) => p.items.map((x) => x.resource))
          .filter((r) => r.generation === v.generation) || [];
      const resources: Resource[] = v.entries.map((entry) => {
        const old = existing.find(
          (r) =>
            r.entity_family === entry.family &&
            r.gi_id === entry.gi &&
            (entry.family === "instance" || r.compute_instance_id === entry.ci),
        );
        return {
          resource_ci_id: old?.resource_ci_id || entry.resource_id,
          parent_gpu_ci_id: gpuId,
          parent_gi_ci_id: null,
          entity_family: entry.family,
          gi_id: entry.gi,
          compute_instance_id: entry.family === "instance" ? null : entry.ci,
          generation: v.generation,
          profile: entry.profile,
          mig_uuid: entry.mig_uuid.trim() || null,
        };
      });
      for (const resource of resources) {
        if (resource.entity_family === "compute_instance") {
          const parent =
            resources.find(
              (p) =>
                p.entity_family === "instance" && p.gi_id === resource.gi_id,
            ) ||
            (!v.complete
              ? existing.find(
                  (p) =>
                    p.entity_family === "instance" &&
                    p.gi_id === resource.gi_id,
                )
              : undefined);
          if (!parent) throw new Error(t("mig.parentRequired"));
          resource.parent_gi_ci_id = parent.resource_ci_id;
        }
      }
      const at = new Date(v.observed_at).toISOString();
      const items = [
        {
          item_id: ids.item,
          ci_id: gpuId,
          field_path: "gpu.mig_hierarchy" as const,
          value_state: "VALUE" as const,
          fact_state: "observed" as const,
          observed_at: at,
          evidence_ref: evidence,
          value: {
            parent_gpu_ci_id: gpuId,
            generation: v.generation,
            complete_snapshot: v.complete,
            resources,
          },
        },
      ];
      const digest = await crypto.subtle.digest(
        "SHA-256",
        new TextEncoder().encode(JSON.stringify(items)),
      );
      const payload_hash = Array.from(new Uint8Array(digest), (b) =>
        b.toString(16).padStart(2, "0"),
      ).join("");
      const policy = unwrap(await api.GET("/cmdb/authority-policy"));
      const body = {
        source_system: "manual" as const,
        collector_id: producer!.collector_id,
        collector_version: "manual-captured-mig.v1",
        source_revision_id: ids.source,
        source_sequence: null,
        observed_at: at,
        evidence_ref: evidence,
        project_id: project,
        deployment_id: deployment,
        schema_version: "cmdb.observation.v1" as const,
        authority_policy_revision: policy.authority_policy_revision,
        payload_hash,
        items,
      };
      const result = unwrap(
        await api.POST("/cmdb/observations/bulk", {
          params: { header: headers(body) },
          body,
        }),
      );
      const receipt = result.items[0];
      if (receipt.status !== "candidate")
        throw new Error(receipt.message || t("mig.notCandidate"));
      return result;
    },
    onSuccess: async () => {
      toast.success(t("mig.captured"));
      await done();
    },
  });
  return (
    <form
      className="space-y-5"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <ErrorNotice error={sources.error} retry={() => void sources.refetch()} />
      <ErrorNotice error={current.error} retry={() => void current.refetch()} />
      <Field label={t("obs.collector")}>
        <Select
          value={producer?.producer_id || ""}
          onValueChange={(id) => {
            const selected = producers.find((p) => p.producer_id === id);
            setProducer(selected);
            setEvidence(
              selected?.approved_evidence_refs.length === 1
                ? selected.approved_evidence_refs[0]
                : "",
            );
          }}
        >
          <SelectTrigger aria-label={t("obs.collector")}>
            <SelectValue placeholder={t("mig.selectSource")} />
          </SelectTrigger>
          <SelectContent>
            {producers.map((p) => (
              <SelectItem key={p.producer_id} value={p.producer_id}>
                {p.collector_id}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      {!sources.isPending && !producers.length && (
        <p className="text-sm text-muted-foreground">{t("mig.noSource")}</p>
      )}
      {sources.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          onClick={() => void sources.fetchNextPage()}
        >
          {t("cm.next")}
        </Button>
      )}
      <Field label={t("hw.evidence")}>
        <Select value={evidence} onValueChange={setEvidence}>
          <SelectTrigger aria-label={t("hw.evidence")}>
            <SelectValue placeholder={t("mig.selectEvidence")} />
          </SelectTrigger>
          <SelectContent>
            {producer?.approved_evidence_refs.map((ref) => (
              <SelectItem key={ref} value={ref}>
                {ref}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          label={t("mig.generation")}
          error={!!form.formState.errors.generation}
        >
          <Input
            {...form.register("generation", {
              required: true,
              validate: (v) => !!v.trim(),
            })}
            placeholder={t("mig.generationPlaceholder")}
          />
        </Field>
        <Field
          label={t("mig.observedAt")}
          error={!!form.formState.errors.observed_at}
        >
          <Input
            type="datetime-local"
            step="1"
            {...form.register("observed_at", {
              required: true,
              validate: pastMIGObservation,
            })}
          />
        </Field>
      </div>
      <div className="space-y-2">
        <label className="flex items-center gap-2 text-sm font-medium">
          <Checkbox
            checked={values.complete}
            onCheckedChange={(v) => form.setValue("complete", v === true)}
          />
          {t("mig.complete")}
        </label>
        <p className="text-xs text-muted-foreground">
          {t("mig.completeImpact")}
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        {(["instance", "compute_instance"] as const).map((family) => (
          <Button
            key={family}
            type="button"
            variant="outline"
            disabled={entries.fields.length >= 200}
            onClick={() =>
              entries.append({
                resource_id: crypto.randomUUID(),
                family,
                gi: 0,
                ci: 0,
                profile: "",
                mig_uuid: "",
              })
            }
          >
            <Plus />
            {t(family === "instance" ? "mig.addGI" : "mig.addCI")}
          </Button>
        ))}
      </div>
      {entries.fields.map((entry, index) => (
        <fieldset key={entry.id} className="space-y-3 rounded-lg border p-3">
          <legend className="px-1 text-sm font-medium">
            {entry.family === "instance"
              ? "GPU Instance (GI)"
              : "Compute Instance (CI)"}
          </legend>
          <div className="grid grid-cols-2 gap-3">
            <Field label="GI ID">
              <Input
                type="number"
                min="0"
                step="1"
                {...form.register(`entries.${index}.gi`, {
                  required: true,
                  valueAsNumber: true,
                  min: 0,
                })}
              />
            </Field>
            {entry.family === "compute_instance" && (
              <Field label="CI ID">
                <Input
                  type="number"
                  min="0"
                  step="1"
                  {...form.register(`entries.${index}.ci`, {
                    required: true,
                    valueAsNumber: true,
                    min: 0,
                  })}
                />
              </Field>
            )}
            <Field
              label={t("mig.profile")}
              error={!!form.formState.errors.entries?.[index]?.profile}
            >
              <Input
                {...form.register(`entries.${index}.profile`, {
                  required: true,
                  validate: (v) => !!v.trim(),
                })}
              />
            </Field>
            <Field label="MIG UUID">
              <Input
                {...form.register(`entries.${index}.mig_uuid`)}
                placeholder={t("catalog.unknown")}
              />
            </Field>
          </div>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            aria-label={t("mig.removeRow")}
            onClick={() => entries.remove(index)}
          >
            <Trash2 />
            {t("mig.removeRow")}
          </Button>
        </fieldset>
      ))}
      {!entries.fields.length && (
        <p className="text-sm text-muted-foreground">{t("mig.zeroSnapshot")}</p>
      )}
      {current.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          onClick={() => void current.fetchNextPage()}
        >
          {t("mig.loadExisting")}
        </Button>
      )}
      <ErrorNotice error={mutation.error} />
      <Button
        disabled={
          mutation.isPending ||
          !producer ||
          !evidence ||
          current.isPending ||
          current.isError ||
          !!current.hasNextPage
        }
      >
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("mig.submit")}
      </Button>
    </form>
  );
}
