import { useCommandHeaders } from "./api";
import "./observation-i18n";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useForm } from "react-hook-form";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { Plus, ClipboardCheck, Loader2, ShieldCheck } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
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
import { ErrorNotice, Field, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { CatalogRows } from "./CatalogTables";
type Observation = components["schemas"]["CmdbAssetObservation"];
type Producer = components["schemas"]["CmdbObservationProducer"];
type Key = components["schemas"]["CmdbIdentityKey"];
function isPastObservation(value: string) {
  return new Date(value).getTime() <= Date.now();
}

export function ObservationReview({ assetId }: { assetId: string }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [mode, setMode] = useState<"register" | "observe" | null>(null);
  const [review, setReview] = useState<Observation>();
  const [cursor, setCursor] = useState<string>();
  const canEdit = engineering.data?.permissions.includes("cmdb.assets.update");
  const canRegister = engineering.data?.permissions.includes(
    "cmdb.sources.manage",
  );
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "observations", assetId, cursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/observations", {
          params: { path: { assetId }, query: { cursor, limit: 25 } },
        }),
      ),
  });
  const refresh = async () => {
    await cache.invalidateQueries({ queryKey: ["cmdb"] });
  };
  return (
    <section className="space-y-4 border-t pt-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 font-semibold">
            <ClipboardCheck className="size-4 text-muted-foreground" />
            {t("obs.title")}
          </h2>
          <p className="mt-1 max-w-3xl text-sm text-muted-foreground">
            {t("obs.help")}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            disabled={!canRegister}
            onClick={() => setMode("register")}
          >
            <ShieldCheck />
            {t("obs.register")}
          </Button>
          <Button
            variant="outline"
            disabled={!canEdit || !scope[1]}
            onClick={() => setMode("observe")}
          >
            <Plus />
            {t("obs.record")}
          </Button>
        </div>
      </div>
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-24" />
      ) : query.data?.items.length ? (
        <CatalogRows
          items={query.data.items}
          columns={[
            {
              id: "identity",
              header: t("cm.identity"),
              cell: ({ row }) => (
                <div className="min-w-48 max-w-56 whitespace-normal">
                  <div className="font-medium">
                    {row.original.inventory?.component_type.toUpperCase() ||
                      t("catalog.unknown")}
                  </div>
                  <code className="break-all text-xs text-muted-foreground">
                    {row.original.inventory?.external_refs[0]
                      ?.identifier_value || t("catalog.unknown")}
                  </code>
                </div>
              ),
            },
            {
              id: "source",
              header: t("cm.source"),
              cell: ({ row }) => (
                <div>
                  <p>{row.original.provenance.collector_id}</p>
                  <DateValue value={row.original.provenance.observed_at} />
                </div>
              ),
            },
            {
              id: "status",
              header: t("cm.fact"),
              cell: ({ row }) => (
                <Badge variant="outline">
                  {t(
                    "obs." +
                      (row.original.resolution === "pending"
                        ? row.original.status === "candidate" &&
                          row.original.assertion.value_state !== "VALUE"
                          ? row.original.assertion.value_state
                          : row.original.status
                        : row.original.resolution),
                  )}
                </Badge>
              ),
            },
            {
              id: "evidence",
              header: t("hw.evidence"),
              cell: ({ row }) => (
                <span className="block min-w-48 max-w-64 whitespace-normal break-all text-xs">
                  {row.original.provenance.evidence_ref}
                </span>
              ),
            },
            {
              id: "action",
              header: t("obs.review"),
              cell: ({ row }) =>
                row.original.resolution === "pending" &&
                row.original.conflict_id ? (
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={!canEdit}
                    onClick={() => setReview(row.original)}
                  >
                    {t("obs.review")}
                  </Button>
                ) : (
                  <span className="block min-w-40 max-w-56 whitespace-normal text-xs text-muted-foreground">
                    {row.original.review_reason ||
                      (row.original.error_code
                        ? t("obs." + row.original.status)
                        : "—")}
                  </span>
                ),
            },
          ]}
        />
      ) : (
        !query.isError && (
          <p className="rounded-lg border border-dashed p-5 text-sm text-muted-foreground">
            {t("obs.empty")}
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
      <Sheet
        open={mode !== null}
        onOpenChange={(v) => {
          if (!v) setMode(null);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {t(mode === "register" ? "obs.register" : "obs.record")}
            </SheetTitle>
            <SheetDescription>
              {t(mode === "register" ? "obs.registerHelp" : "obs.recordHelp")}
            </SheetDescription>
          </SheetHeader>
          <div className="p-6">
            {mode === "register" ? (
              <RegisterProducer
                project={scope[1]!}
                deployment={scope[2] || null}
                done={async () => {
                  await refresh();
                  setMode(null);
                }}
              />
            ) : mode === "observe" ? (
              <RecordObservation
                assetId={assetId}
                project={scope[1]!}
                deployment={scope[2] || null}
                done={async () => {
                  await refresh();
                  setMode(null);
                }}
              />
            ) : null}
          </div>
        </SheetContent>
      </Sheet>
      <Sheet
        open={!!review}
        onOpenChange={(v) => {
          if (!v) setReview(undefined);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>{t("obs.review")}</SheetTitle>
            <SheetDescription>{t("obs.reviewHelp")}</SheetDescription>
          </SheetHeader>
          {review && (
            <ReviewIdentity
              assetId={assetId}
              observation={review}
              done={async () => {
                await refresh();
                setReview(undefined);
              }}
            />
          )}
        </SheetContent>
      </Sheet>
    </section>
  );
}
export function RegisterProducer({
  project,
  deployment,
  done,
  fieldPaths = ["hardware.inventory"],
}: {
  project: string;
  deployment: string | null;
  fieldPaths?: (
    "hardware.inventory" | "gpu.mig_hierarchy" | "topology.relationship"
  )[];
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const commandHeaders = useCommandHeaders();
  const form = useForm({ defaultValues: { collector: "", evidence: "" } });
  const mutation = useMutation({
    mutationFn: async (v: { collector: string; evidence: string }) =>
      unwrap(
        await api.POST("/cmdb/observation-producers", {
          params: {
            header: commandHeaders({ v, project, deployment, fieldPaths }),
          },
          body: {
            project_id: project,
            deployment_id: deployment,
            collector_id: v.collector.trim(),
            approved_evidence_refs: [v.evidence.trim()],
            field_paths: fieldPaths,
          },
        }),
      ),
    onSuccess: async () => {
      toast.success(t("obs.registered"));
      await done();
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <Field
        label={t("obs.collector")}
        error={!!form.formState.errors.collector}
      >
        <Input
          {...form.register("collector", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      <Field label={t("hw.evidence")} error={!!form.formState.errors.evidence}>
        <Input
          {...form.register("evidence", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
          placeholder={t("obs.evidencePlaceholder")}
        />
      </Field>
      <p className="text-xs text-muted-foreground">
        {t(
          fieldPaths.includes("topology.relationship")
            ? "rel.sourceApproval"
            : fieldPaths.includes("gpu.mig_hierarchy")
              ? "mig.sourceApproval"
              : "obs.approval",
        )}
      </p>
      <ErrorNotice error={mutation.error} />
      <Button disabled={mutation.isPending || !project}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("obs.approveSource")}
      </Button>
    </form>
  );
}
function RecordObservation({
  assetId,
  project,
  deployment,
  done,
}: {
  assetId: string;
  project: string;
  deployment: string | null;
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const commandHeaders = useCommandHeaders();
  const scope = useCatalogScope();
  const [ids] = useState(() => ({
    item: crypto.randomUUID(),
    ci: crypto.randomUUID(),
    source: crypto.randomUUID(),
  }));
  const [producer, setProducer] = useState<Producer>();
  const [evidence, setEvidence] = useState("");
  const [gpuIdentityKind, setGPUIdentityKind] = useState<
    "gpu_uuid" | "serial_number"
  >("gpu_uuid");
  const [type, setType] = useState<
    | "gpu"
    | "cpu"
    | "memory"
    | "nic"
    | "hca"
    | "dpu"
    | "nvswitch"
    | "drive"
    | "psu"
    | "fan"
  >("gpu");
  const form = useForm({
    defaultValues: {
      identity: "",
      observed_at: "",
      bdf: "",
      generation: "",
      dcgm: "",
      instance: "",
    },
  });
  const sources = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "producers"],
    initialPageParam: undefined as string | undefined,
    enabled: !!project,
    retry: false,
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
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const producers =
    sources.data?.pages
      .flatMap((p) => p.items)
      .filter(
        (p) =>
          p.enabled &&
          p.source_system === "manual" &&
          p.field_paths.includes("hardware.inventory"),
      ) || [];
  const mutation = useMutation({
    mutationFn: async (v: {
      identity: string;
      observed_at: string;
      bdf: string;
      generation: string;
      dcgm: string;
      instance: string;
    }) => {
      const at = new Date(v.observed_at).toISOString();
      const refs: Key[] = [];
      const base = {
        provider: "manual",
        provider_instance: null,
        entity_family: type,
        scope_ci_id: null,
        generation: null,
        parent_external_ref_id: null,
      };
      refs.push({
        ...base,
        identifier_type: type === "gpu" ? gpuIdentityKind : "serial_number",
        scope_ci_id:
          type === "gpu" && gpuIdentityKind === "gpu_uuid" ? null : assetId,
        identifier_value: v.identity.trim(),
      });
      if (v.bdf.trim())
        refs.push({
          ...base,
          identifier_type: "pci_bdf",
          identifier_value: v.bdf.trim(),
          scope_ci_id: assetId,
          generation: v.generation.trim(),
        });
      if (v.dcgm.trim())
        refs.push({
          ...base,
          provider: "dcgm",
          provider_instance: v.instance.trim(),
          identifier_type: "dcgm_entity_id",
          identifier_value: v.dcgm.trim(),
          scope_ci_id: assetId,
          generation: v.generation.trim(),
        });
      const item = {
        item_id: ids.item,
        ci_id: ids.ci,
        field_path: "hardware.inventory" as const,
        value_state: "VALUE" as const,
        fact_state: "observed" as const,
        observed_at: at,
        evidence_ref: evidence,
        value: {
          component_type: type,
          parent_ci_id: assetId,
          model_revision_id: null,
          slot_id: null,
          external_refs: refs,
        },
      };
      const bytes = new TextEncoder().encode(JSON.stringify([item]));
      const hash = Array.from(
        new Uint8Array(await crypto.subtle.digest("SHA-256", bytes)),
      )
        .map((x) => x.toString(16).padStart(2, "0"))
        .join("");
      const policy = unwrap(await api.GET("/cmdb/authority-policy"));
      return unwrap(
        await api.POST("/cmdb/observations/bulk", {
          params: {
            header: commandHeaders({
              v,
              project,
              deployment,
              producer,
              evidence,
              type,
              gpuIdentityKind,
              assetId,
              policy,
            }),
          },
          body: {
            source_system: "manual",
            collector_id: producer!.collector_id,
            collector_version: "manual.v1",
            observed_at: at,
            source_revision_id: ids.source,
            source_sequence: null,
            evidence_ref: evidence,
            items: [item],
            payload_hash: hash,
            schema_version: "cmdb.observation.v1",
            project_id: project,
            deployment_id: deployment,
            authority_policy_revision: policy.authority_policy_revision,
          },
        }),
      );
    },
    onSuccess: async (result) => {
      if (result.items.every((i) => i.status === "candidate"))
        toast.success(t("obs.recorded"));
      else toast.info(t("obs.retained"));
      await done();
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <ErrorNotice error={sources.error} retry={() => void sources.refetch()} />
      <Field label={t("obs.collector")}>
        <Select
          value={producer?.producer_id || ""}
          onValueChange={(id) => {
            const p = producers.find((p) => p.producer_id === id);
            setProducer(p);
            setEvidence(p?.approved_evidence_refs[0] || "");
          }}
        >
          <SelectTrigger aria-label={t("obs.collector")}>
            <SelectValue placeholder={t("obs.selectSource")} />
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
      {sources.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          disabled={sources.isFetchingNextPage}
          onClick={() => void sources.fetchNextPage()}
        >
          {t("cm.next")}
        </Button>
      )}
      {!sources.isPending && !sources.isError && !producers.length && (
        <p className="text-sm text-muted-foreground">{t("obs.noSource")}</p>
      )}
      <Field label={t("hw.evidence")}>
        <Select
          value={evidence}
          onValueChange={setEvidence}
          disabled={!producer}
        >
          <SelectTrigger aria-label={t("hw.evidence")}>
            <SelectValue placeholder={t("hw.evidence")} />
          </SelectTrigger>
          <SelectContent>
            {producer?.approved_evidence_refs.map((v) => (
              <SelectItem key={v} value={v}>
                {v}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <Field label={t("cm.type")}>
        <Select
          value={type}
          onValueChange={(v) => {
            setType(v as typeof type);
            form.setValue("identity", "");
          }}
        >
          <SelectTrigger aria-label={t("cm.type")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {[
              "gpu",
              "cpu",
              "memory",
              "nic",
              "hca",
              "dpu",
              "nvswitch",
              "drive",
              "psu",
              "fan",
            ].map((v) => (
              <SelectItem key={v} value={v}>
                {v.toUpperCase()}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      {type === "gpu" && (
        <Field label={t("obs.identityEvidence")}>
          <Select
            value={gpuIdentityKind}
            onValueChange={(v) => {
              setGPUIdentityKind(v as typeof gpuIdentityKind);
              form.setValue("identity", "");
            }}
          >
            <SelectTrigger aria-label={t("obs.identityEvidence")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="gpu_uuid">GPU UUID</SelectItem>
              <SelectItem value="serial_number">
                {t("obs.boardSerial")}
              </SelectItem>
            </SelectContent>
          </Select>
        </Field>
      )}
      <Field
        label={
          type === "gpu" && gpuIdentityKind === "gpu_uuid"
            ? "GPU UUID"
            : t("obs.serial")
        }
        error={!!form.formState.errors.identity}
      >
        <Input
          {...form.register("identity", {
            required: true,
            validate: (v) =>
              type !== "gpu" ||
              gpuIdentityKind !== "gpu_uuid" ||
              /^GPU-[\da-f]{8}-[\da-f]{4}-[\da-f]{4}-[\da-f]{4}-[\da-f]{12}$/i.test(
                v,
              ),
          })}
          placeholder={
            type === "gpu" && gpuIdentityKind === "gpu_uuid"
              ? "GPU-…"
              : undefined
          }
        />
      </Field>
      <Field
        label={t("hw.validAt")}
        error={!!form.formState.errors.observed_at}
      >
        <Input
          type="datetime-local"
          {...form.register("observed_at", {
            required: true,
            validate: isPastObservation,
          })}
        />
      </Field>
      <details className="rounded-lg border p-3">
        <summary className="cursor-pointer text-sm font-medium">
          {t("obs.runtime")}
        </summary>
        <div className="mt-4 space-y-4">
          <p className="text-xs text-muted-foreground">
            {t("obs.runtimeHelp")}
          </p>
          <Field label="PCI BDF">
            <Input {...form.register("bdf")} />
          </Field>
          <Field
            label={t("hw.epoch")}
            error={!!form.formState.errors.generation}
          >
            <Input
              {...form.register("generation", {
                validate: (v, all) => (!all.bdf && !all.dcgm) || !!v.trim(),
              })}
            />
          </Field>
          <Field label="DCGM entity ID">
            <Input
              inputMode="numeric"
              {...form.register("dcgm", {
                validate: (v) => !v || /^\d+$/.test(v),
              })}
            />
          </Field>
          <Field
            label="Hostengine instance"
            error={!!form.formState.errors.instance}
          >
            <Input
              {...form.register("instance", {
                validate: (v, all) => !all.dcgm || !!v.trim(),
              })}
            />
          </Field>
        </div>
      </details>
      <p className="text-xs text-muted-foreground">{t("obs.unknownModel")}</p>
      <ErrorNotice error={mutation.error} />
      <Button disabled={mutation.isPending || !producer || !evidence}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("obs.submit")}
      </Button>
    </form>
  );
}
export function ReviewIdentity({
  assetId,
  observation,
  done,
}: {
  assetId: string;
  observation: Observation;
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const commandHeaders = useCommandHeaders();
  const scope = useCatalogScope();
  const form = useForm({ defaultValues: { reason: "" } });
  const assetIdentity =
    observation.assertion.field_path === "identity.external_ref";
  const [target, setTarget] = useState(assetIdentity ? assetId : "new");
  const query = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "identity-conflicts", assetId],
    initialPageParam: undefined as string | undefined,
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/identity/conflicts", {
          params: {
            query: {
              asset_id: assetId,
              status: "open",
              cursor: pageParam,
              limit: 50,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const conflict = query.data?.pages
    .flatMap((p) => p.items)
    .find((c) => c.conflict_id === observation.conflict_id);
  const mutation = useMutation({
    mutationFn: async ({
      reason,
      reject,
    }: {
      reason: string;
      reject: boolean;
    }) =>
      unwrap(
        await api.POST("/cmdb/identity/conflicts/{conflictId}/decision", {
          params: {
            path: { conflictId: observation.conflict_id! },
            header: {
              ...commandHeaders({
                reason,
                reject,
                target,
                observation,
                revision: conflict!.revision,
              }),
              "If-Match": String(conflict!.revision),
            },
          },
          body: {
            decision: reject
              ? "reject_candidate"
              : target === "new"
                ? "separate_ci"
                : "same_ci",
            ...(!reject && target !== "new" ? { target_ci_id: target } : {}),
            reason: reason.trim(),
            evidence_refs: [observation.provenance.evidence_ref],
          },
        }),
      ),
    onSuccess: async () => {
      toast.success(t("obs.reviewed"));
      await done();
    },
  });
  return (
    <div className="space-y-5 p-6">
      <div className="rounded-lg border bg-surface p-4 text-sm">
        <p className="font-medium">
          {assetIdentity
            ? t("activity.assetIdentity")
            : observation.inventory?.component_type.toUpperCase()}{" "}
          · {observation.provenance.collector_id}
        </p>
        <p className="mt-2 break-words text-muted-foreground">
          {observation.provenance.evidence_ref}
        </p>
        <DateValue value={observation.provenance.observed_at} />
        {assetIdentity && (
          <p className="mt-2">
            {t("catalog.manufacturer")}:{" "}
            {conflict?.manufacturer_name || t("activity.unknown")}
          </p>
        )}
      </div>
      <div className="divide-y rounded-lg border">
        {(assetIdentity
          ? [conflict?.identifier].filter(
              (v): v is NonNullable<typeof v> => !!v,
            )
          : observation.inventory?.external_refs
        )?.map((v, i) => (
          <div key={i} className="space-y-1 p-3">
            <p className="text-xs text-muted-foreground">
              {v.identifier_type} · {v.provider}
              {v.generation ? " · " + v.generation : ""}
            </p>
            <code className="break-all text-sm">{v.identifier_value}</code>
          </div>
        ))}
      </div>
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-24" />
      ) : conflict ? (
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit((v) =>
            mutation.mutate({ ...v, reject: false }),
          )}
        >
          <Field label={t("obs.match")}>
            <Select value={target} onValueChange={setTarget}>
              <SelectTrigger aria-label={t("obs.match")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {assetIdentity && (
                  <SelectItem value={assetId}>
                    {t("activity.currentIdentity")}
                  </SelectItem>
                )}
                {!assetIdentity && (
                  <SelectItem
                    value="new"
                    disabled={conflict.candidates.length > 0}
                  >
                    {t("obs.newCI")}
                  </SelectItem>
                )}
                {(!assetIdentity ? conflict.candidates : []).map((c) => (
                  <SelectItem key={c.ci_id} value={c.ci_id}>
                    {c.display_name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </Field>
          <p className="text-xs text-muted-foreground">
            {assetIdentity
              ? t("activity.assetIdentityHelp")
              : conflict.candidates.length
                ? t("obs.existingHelp")
                : t("obs.newHelp")}
          </p>
          <Field label={t("obs.reason")} error={!!form.formState.errors.reason}>
            <Input
              {...form.register("reason", {
                required: true,
                validate: (v) => !!v.trim(),
              })}
            />
          </Field>
          <ErrorNotice error={mutation.error} />
          <div className="flex flex-wrap gap-2">
            <Button
              disabled={
                mutation.isPending ||
                (target === "new" && conflict.candidates.length > 0)
              }
            >
              {mutation.isPending && <Loader2 className="animate-spin" />}
              {t("obs.accept")}
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={mutation.isPending}
              onClick={() =>
                void form.handleSubmit((v) =>
                  mutation.mutate({ ...v, reject: true }),
                )()
              }
            >
              {t("obs.reject")}
            </Button>
          </div>
        </form>
      ) : (
        <div className="space-y-3">
          <p className="text-sm text-muted-foreground">{t("obs.notLoaded")}</p>
          {query.hasNextPage && (
            <Button
              variant="outline"
              disabled={query.isFetchingNextPage}
              onClick={() => void query.fetchNextPage()}
            >
              {t("cm.next")}
            </Button>
          )}
        </div>
      )}
    </div>
  );
}
