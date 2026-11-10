import "./relation-i18n";
import { useState } from "react";
import { useForm } from "react-hook-form";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { GitBranch, X, Loader2 } from "lucide-react";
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
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { Field, ErrorNotice, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useCommandHeaders } from "./api";
import { RegisterProducer } from "./ObservationReview";
import { CatalogRows } from "./CatalogTables";
import { AssetPicker, CIName } from "./RelationshipControls";
type Candidate = components["schemas"]["CmdbRelationCandidate"];
type Relation = components["schemas"]["CmdbRelationObservation"];
function localNow() {
  return new Date(Date.now() - new Date().getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 19);
}
export function HardwareRelations({
  ciId,
  assetId,
  name,
  onClose,
}: {
  ciId: string;
  assetId: string;
  name: string;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [mode, setMode] = useState<"capture" | "source">();
  const [review, setReview] = useState<Candidate>();
  const [cursor, setCursor] = useState<string>();
  const [obsCursor, setObsCursor] = useState<string>();
  const [times, setTimes] = useState<{ valid_at?: string; known_at?: string }>(
    {},
  );
  const form = useForm({ defaultValues: { valid_at: "", known_at: "" } });
  const canEdit = engineering.data?.permissions.includes("cmdb.assets.update");
  const canSource = engineering.data?.permissions.includes(
    "cmdb.sources.manage",
  );
  const facts = useQuery({
    queryKey: ["cmdb", ...scope, "interconnect", ciId, times, cursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/ci/{ciId}/relationships", {
          params: { path: { ciId }, query: { ...times, cursor, limit: 50 } },
        }),
      ),
  });
  const observations = useQuery({
    queryKey: ["cmdb", ...scope, "relation-observations", ciId, obsCursor],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/ci/{ciId}/relation-observations", {
          params: { path: { ciId }, query: { cursor: obsCursor, limit: 20 } },
        }),
      ),
  });
  const done = async () => {
    setMode(undefined);
    setReview(undefined);
    await cache.invalidateQueries({ queryKey: ["cmdb"] });
  };
  const rows =
    facts.data?.items.filter((x) => x.relationship_type !== "component_of") ||
    [];
  return (
    <section
      className="space-y-4 rounded-xl border bg-surface p-4 sm:p-5"
      aria-label={t("rel.title")}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="flex items-center gap-2 font-semibold">
            <GitBranch className="size-4" />
            {t("rel.title")}
          </h2>
          <p className="mt-1 break-all text-sm">{name}</p>
          <p className="mt-2 max-w-3xl text-sm text-muted-foreground">
            {t("rel.help")}
          </p>
        </div>
        <Button
          variant="ghost"
          size="icon"
          aria-label={t("rel.close")}
          onClick={onClose}
        >
          <X />
        </Button>
      </div>
      <Tabs defaultValue="facts">
        <TabsList>
          <TabsTrigger value="facts">{t("rel.relations")}</TabsTrigger>
          <TabsTrigger value="observations">
            {t("mig.observations")}
          </TabsTrigger>
        </TabsList>
        <TabsContent value="facts" className="space-y-4 pt-3">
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
                <Input
                  type="datetime-local"
                  step="1"
                  {...form.register("valid_at")}
                />
              </Field>
              <Field label={t("hw.knownAt")}>
                <Input
                  type="datetime-local"
                  step="1"
                  {...form.register("known_at")}
                />
              </Field>
              <Button type="submit" variant="outline">
                {t("mig.queryHistory")}
              </Button>
              <Button
                type="button"
                variant="ghost"
                onClick={() => {
                  setTimes({});
                  setCursor(undefined);
                  form.reset();
                }}
              >
                {t("real.current")}
              </Button>
            </form>
          </details>
          <ErrorNotice error={facts.error} retry={() => void facts.refetch()} />
          {facts.isPending ? (
            <Skeleton className="h-24" />
          ) : rows.length ? (
            <CatalogRows
              items={rows}
              columns={[
                {
                  id: "type",
                  header: t("rel.type"),
                  cell: ({ row }) => (
                    <span className="min-w-40">
                      {t("rel." + row.original.relationship_type)}
                    </span>
                  ),
                },
                {
                  id: "from",
                  header: t("rel.from"),
                  cell: ({ row }) => (
                    <span className="block min-w-40 max-w-56 whitespace-normal break-words">
                      {row.original.from_display_name || (
                        <CIName id={row.original.from_ci_id} />
                      )}
                    </span>
                  ),
                },
                {
                  id: "to",
                  header: t("rel.to"),
                  cell: ({ row }) => (
                    <span className="block min-w-40 max-w-56 whitespace-normal break-words">
                      {row.original.to_display_name || (
                        <CIName id={row.original.to_ci_id} />
                      )}
                    </span>
                  ),
                },
                {
                  id: "bandwidth",
                  header: t("rel.bandwidthColumn"),
                  cell: ({ row }) =>
                    row.original.attributes.bandwidth_bps == null
                      ? t("catalog.unknown")
                      : `${Number(row.original.attributes.bandwidth_bps).toLocaleString()} bit/s`,
                },
                {
                  id: "fact",
                  header: t("cm.fact"),
                  cell: ({ row }) => (
                    <Badge variant="outline">
                      {t("hw." + row.original.fact_state)}
                    </Badge>
                  ),
                },
                {
                  id: "valid",
                  header: t("rel.validFrom"),
                  cell: ({ row }) => (
                    <DateValue value={row.original.valid_from} />
                  ),
                },
                {
                  id: "source",
                  header: t("hw.evidence"),
                  cell: ({ row }) => (
                    <div className="min-w-48 max-w-64 whitespace-normal break-all text-xs">
                      <p>{row.original.provenance[0]?.evidence_ref}</p>
                      <DateValue
                        value={row.original.provenance[0]?.observed_at}
                      />
                    </div>
                  ),
                },
              ]}
            />
          ) : (
            !facts.isError && (
              <p className="rounded-lg border border-dashed p-5 text-sm text-muted-foreground">
                {t("rel.empty")}
              </p>
            )
          )}
          <div className="flex gap-2">
            {cursor && (
              <Button variant="ghost" onClick={() => setCursor(undefined)}>
                {t("cm.first")}
              </Button>
            )}
            {facts.data?.has_more && (
              <Button
                variant="outline"
                onClick={() => setCursor(facts.data?.next_cursor || undefined)}
              >
                {t("cm.next")}
              </Button>
            )}
          </div>
        </TabsContent>
        <TabsContent value="observations" className="space-y-4 pt-3">
          <div className="flex flex-wrap gap-2">
            <Button disabled={!canEdit} onClick={() => setMode("capture")}>
              {t("rel.capture")}
            </Button>
            <Button
              variant="outline"
              disabled={!canSource}
              onClick={() => setMode("source")}
            >
              {t("rel.source")}
            </Button>
          </div>
          <p className="text-sm text-muted-foreground">{t("rel.factHelp")}</p>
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
                  id: "relation",
                  header: t("rel.type"),
                  cell: ({ row }) =>
                    row.original.relation
                      ? t("rel." + row.original.relation.relation_type)
                      : row.original.assertion.value_state,
                },
                {
                  id: "peer",
                  header: t("rel.peer"),
                  cell: ({ row }) =>
                    row.original.relation ? (
                      <CIName id={row.original.relation.to_ci_id} />
                    ) : (
                      t("catalog.unknown")
                    ),
                },
                {
                  id: "time",
                  header: t("rel.observed"),
                  cell: ({ row }) => (
                    <DateValue value={row.original.assertion.observed_at} />
                  ),
                },
                {
                  id: "state",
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
                    row.original.status === "candidate" &&
                    row.original.resolution === "pending" &&
                    row.original.relation ? (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={!canEdit}
                        onClick={() => setReview(row.original)}
                      >
                        {t("rel.review")}
                      </Button>
                    ) : (
                      <span className="block max-w-48 whitespace-normal text-xs">
                        {row.original.review_reason || row.original.status}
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
            {obsCursor && (
              <Button variant="ghost" onClick={() => setObsCursor(undefined)}>
                {t("cm.first")}
              </Button>
            )}
            {observations.data?.has_more && (
              <Button
                variant="outline"
                onClick={() =>
                  setObsCursor(observations.data?.next_cursor || undefined)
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
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {t(
                review
                  ? "rel.review"
                  : mode === "source"
                    ? "rel.source"
                    : "rel.capture",
              )}
            </SheetTitle>
            <SheetDescription>{t("rel.factHelp")}</SheetDescription>
          </SheetHeader>
          <div className="p-6">
            {mode === "source" && engineering.data?.project_id && (
              <RegisterProducer
                project={engineering.data.project_id}
                deployment={engineering.data.deployment_id}
                fieldPaths={["topology.relationship"]}
                done={done}
              />
            )}
            {mode === "capture" && engineering.data?.project_id && (
              <CaptureRelation
                ciId={ciId}
                assetId={assetId}
                project={engineering.data.project_id}
                deployment={engineering.data.deployment_id}
                done={done}
              />
            )}
            {review && (
              <ReviewRelation ciId={ciId} candidate={review} done={done} />
            )}
          </div>
        </SheetContent>
      </Sheet>
    </section>
  );
}
function ReviewRelation({
  ciId,
  candidate,
  done,
}: {
  ciId: string;
  candidate: Candidate;
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const headers = useCommandHeaders();
  const form = useForm({ defaultValues: { reason: "" } });
  const [decision, setDecision] = useState<"accept" | "reject">("accept");
  const current = useQuery({
    queryKey: ["cmdb", ...scope, "relation-review-revision", ciId],
    retry: false,
    queryFn: async () =>
      unwrap(await api.GET("/cmdb/ci/{ciId}", { params: { path: { ciId } } }))
        .data,
  });
  const mutation = useMutation({
    mutationFn: async (v: { reason: string }) => {
      const body = {
        ...v,
        decision,
        evidence_ref: candidate.provenance.evidence_ref,
      };
      const revision = current.data!.revision;
      return unwrap(
        await api.POST(
          "/cmdb/ci/{ciId}/relation-observations/{observationId}/review",
          {
            params: {
              path: { ciId, observationId: candidate.observation_id },
              header: {
                ...headers({ body, revision }),
                "If-Match": String(revision),
              },
            },
            body,
          },
        ),
      );
    },
    onSuccess: async () => {
      toast.success(t("rel.updated"));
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
          {t("rel." + candidate.relation?.relation_type)}
        </p>
        <CIName id={ciId} />
        <p>↓</p>
        <CIName id={candidate.relation!.to_ci_id} />
        <p className="break-all">{candidate.provenance.evidence_ref}</p>
        <p>
          {t("rel.validFrom")}:{" "}
          <DateValue value={candidate.relation!.valid_from} />
        </p>
        {candidate.relation!.valid_to && (
          <p>
            {t("rel.validTo")}:{" "}
            <DateValue value={candidate.relation!.valid_to} />
          </p>
        )}
      </div>
      <ErrorNotice error={current.error} retry={() => void current.refetch()} />
      <Field label={t("mig.decision")}>
        <Select
          value={decision}
          onValueChange={(v) => setDecision(v as "accept" | "reject")}
        >
          <SelectTrigger aria-label={t("mig.decision")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="accept">{t("rel.accept")}</SelectItem>
            <SelectItem value="reject">{t("rel.reject")}</SelectItem>
          </SelectContent>
        </Select>
      </Field>
      <Field label={t("mig.reviewReason")}>
        <Input
          {...form.register("reason", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
          aria-invalid={!!form.formState.errors.reason}
        />
      </Field>
      <ErrorNotice
        error={mutation.error}
        retry={() => void current.refetch()}
      />
      <Button disabled={!current.data || mutation.isPending}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t(decision === "accept" ? "rel.accept" : "rel.reject")}
      </Button>
    </form>
  );
}
function CaptureRelation({
  ciId,
  assetId,
  project,
  deployment,
  done,
}: {
  ciId: string;
  assetId: string;
  project: string;
  deployment: string | null;
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const headers = useCommandHeaders();
  const [peerAsset, setPeerAsset] = useState(assetId);
  const [peer, setPeer] = useState("");
  const [type, setType] = useState<"pcie_parent" | "nvlink_connected_to">(
    "pcie_parent",
  );
  const [producerId, setProducer] = useState("");
  const [evidence, setEvidence] = useState("");
  const [ids] = useState(() => ({
    item: crypto.randomUUID(),
    source: crypto.randomUUID(),
  }));
  const [at] = useState(localNow);
  const form = useForm({
    defaultValues: {
      valid_from: at,
      valid_to: "",
      observed_at: at,
      bandwidth: "",
    },
  });
  const sources = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "relation-producers", project, deployment],
    initialPageParam: undefined as string | undefined,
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
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const hardware = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "relation-peers", peerAsset],
    initialPageParam: undefined as string | undefined,
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/components", {
          params: {
            path: { assetId: peerAsset },
            query: { cursor: pageParam, limit: 50 },
          },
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
          p.field_paths.includes("topology.relationship"),
      ) || [];
  const producer = producers.find((p) => p.producer_id === producerId);
  const mutation = useMutation({
    mutationFn: async (v: {
      valid_from: string;
      valid_to: string;
      observed_at: string;
      bandwidth: string;
    }) => {
      const observed = new Date(v.observed_at).toISOString();
      const value: Relation = {
        from_ci_id: ciId,
        to_ci_id: peer,
        relation_type: type,
        direction: type === "pcie_parent" ? "directed" : "bidirectional",
        technology: type === "pcie_parent" ? "pcie" : "nvlink",
        bandwidth_bps: v.bandwidth === "" ? null : Number(v.bandwidth),
        valid_from: new Date(v.valid_from).toISOString(),
        valid_to: v.valid_to ? new Date(v.valid_to).toISOString() : null,
      };
      const items = [
        {
          item_id: ids.item,
          ci_id: ciId,
          field_path: "topology.relationship" as const,
          value_state: "VALUE" as const,
          fact_state: "observed" as const,
          observed_at: observed,
          evidence_ref: evidence,
          value,
        },
      ];
      const hash = await crypto.subtle.digest(
        "SHA-256",
        new TextEncoder().encode(JSON.stringify(items)),
      );
      const policy = unwrap(await api.GET("/cmdb/authority-policy"));
      const body = {
        source_system: "manual" as const,
        collector_id: producer!.collector_id,
        collector_version: "manual-relation.v1",
        source_revision_id: ids.source,
        source_sequence: null,
        observed_at: observed,
        evidence_ref: evidence,
        project_id: project,
        deployment_id: deployment,
        schema_version: "cmdb.observation.v1" as const,
        authority_policy_revision: policy.authority_policy_revision,
        payload_hash: Array.from(new Uint8Array(hash), (b) =>
          b.toString(16).padStart(2, "0"),
        ).join(""),
        items,
      };
      const result = unwrap(
        await api.POST("/cmdb/observations/bulk", {
          params: { header: headers(body) },
          body,
        }),
      );
      if (result.items[0].status !== "candidate")
        throw new Error(result.items[0].message || t("mig.notCandidate"));
      return result;
    },
    onSuccess: async () => {
      toast.success(t("rel.captured"));
      await done();
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <Field label={t("rel.type")}>
        <Select
          value={type}
          onValueChange={(v) => {
            setType(v as typeof type);
            setPeer("");
          }}
        >
          <SelectTrigger aria-label={t("rel.type")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="pcie_parent">{t("rel.pcie_parent")}</SelectItem>
            <SelectItem value="nvlink_connected_to">
              {t("rel.nvlink_connected_to")}
            </SelectItem>
          </SelectContent>
        </Select>
      </Field>
      <Field label={t("rel.scope")}>
        <AssetPicker
          value={peerAsset}
          onChange={(id) => {
            setPeerAsset(id);
            setPeer("");
          }}
        />
      </Field>
      <p className="text-xs text-muted-foreground">{t("rel.peerEmpty")}</p>
      <ErrorNotice
        error={hardware.error}
        retry={() => void hardware.refetch()}
      />
      <Field label={t("rel.peer")}>
        <Select value={peer} onValueChange={setPeer}>
          <SelectTrigger aria-label={t("rel.peer")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {hardware.data?.pages
              .flatMap((p) => p.items)
              .filter(
                (p) =>
                  p.ci_id !== ciId &&
                  (type === "pcie_parent" ||
                    ["gpu", "nvswitch"].includes(p.component_type)),
              )
              .map((p) => (
                <SelectItem key={p.ci_id} value={p.ci_id}>
                  {p.display_name} · {p.component_type.toUpperCase()}
                </SelectItem>
              ))}
          </SelectContent>
        </Select>
      </Field>
      {hardware.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          onClick={() => void hardware.fetchNextPage()}
        >
          {t("cm.next")}
        </Button>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={t("rel.validFrom")}>
          <Input
            type="datetime-local"
            step="1"
            {...form.register("valid_from", { required: true })}
          />
        </Field>
        <Field label={t("rel.observed")}>
          <Input
            type="datetime-local"
            step="1"
            {...form.register("observed_at", { required: true })}
          />
        </Field>
      </div>
      <Field label={t("rel.validTo")}>
        <Input type="datetime-local" step="1" {...form.register("valid_to")} />
      </Field>
      <p className="text-xs text-muted-foreground">{t("rel.closeHint")}</p>
      <Field label={t("rel.bandwidth")}>
        <Input type="number" min="0" step="1" {...form.register("bandwidth")} />
      </Field>
      <ErrorNotice error={sources.error} retry={() => void sources.refetch()} />
      <Field label={t("obs.collector")}>
        <Select
          value={producerId}
          onValueChange={(id) => {
            setProducer(id);
            setEvidence("");
          }}
        >
          <SelectTrigger aria-label={t("obs.collector")}>
            <SelectValue />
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
        <p className="text-sm text-muted-foreground">{t("rel.sourceEmpty")}</p>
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
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {producer?.approved_evidence_refs.map((e) => (
              <SelectItem key={e} value={e}>
                {e}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </Field>
      <ErrorNotice error={mutation.error} />
      <Button disabled={!peer || !producer || !evidence || mutation.isPending}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("rel.capture")}
      </Button>
    </form>
  );
}
