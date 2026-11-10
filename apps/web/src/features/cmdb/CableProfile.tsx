import "./cable-i18n";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useForm } from "react-hook-form";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { Cable, Loader2 } from "lucide-react";
import { api, unwrap, APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import {
  Select,
  SelectTrigger,
  SelectContent,
  SelectItem,
  SelectValue,
} from "@keel/ui/components/select";
import { Field, ErrorNotice, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useCommandHeaders, type Asset } from "./api";
const stringFields = [
  "cable_type",
  "media_type",
  "connector_a_type",
  "connector_b_type",
  "part_number",
] as const;
type Form = {
  cable_type: string;
  media_type: string;
  connector_a_type: string;
  connector_b_type: string;
  part_number: string;
  length_mm: string;
  rated_speed_bps: string;
  evidence_ref: string;
  valid_from: string;
};
export function CableProfile({ asset }: { asset: Asset }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const headers = useCommandHeaders();
  const [params, setParams] = useSearchParams();
  const factParam =
    params.get("cable_fact") === "observed" ? "observed" : "planned";
  const [selectedFact, setSelectedFact] = useState<{
    query: "planned" | "observed";
    value: "planned" | "observed";
  }>({
    query: factParam,
    value: factParam,
  });
  const state =
    selectedFact.query === factParam ? selectedFact.value : factParam;
  const valid = params.get("cable_valid_at") || "";
  const known = params.get("cable_known_at") || "";
  const [editing, setEditing] = useState(false);
  const form = useForm<Form>();
  const canWrite = engineering.data?.permissions.includes("cmdb.assets.update");
  const query = useQuery({
    queryKey: ["cmdb", ...scope, "cable", asset.ci_id, state, valid, known],
    retry: false,
    queryFn: async () => {
      try {
        return unwrap(
          await api.GET("/cmdb/cables/{id}", {
            params: {
              path: { id: asset.ci_id },
              query: {
                fact_state: state,
                valid_at: valid ? new Date(valid).toISOString() : undefined,
                known_at: known ? new Date(known).toISOString() : undefined,
              },
            },
          }),
        ).data;
      } catch (error) {
        if (
          error instanceof APIError &&
          error.code === "CABLE_PROFILE_NOT_FOUND"
        )
          return null;
        throw error;
      }
    },
  });
  const save = useMutation({
    mutationFn: async (values: Form) => {
      const body = {
        ...values,
        cable_type: values.cable_type.trim() || "unknown",
        media_type: values.media_type.trim() || "unknown",
        connector_a_type: values.connector_a_type.trim() || "unknown",
        connector_b_type: values.connector_b_type.trim() || "unknown",
        part_number: values.part_number || null,
        length_mm: values.length_mm === "" ? null : Number(values.length_mm),
        rated_speed_bps:
          values.rated_speed_bps === "" ? null : Number(values.rated_speed_bps),
        fact_state: state as "planned" | "observed",
        valid_from: new Date(values.valid_from).toISOString(),
      };
      return unwrap(
        await api.PUT("/cmdb/cables/{id}", {
          params: {
            path: { id: asset.ci_id },
            header: { ...headers(body), "If-Match": String(asset.revision) },
          },
          body,
        }),
      );
    },
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      setEditing(false);
    },
  });
  const update = (key: string, value: string) =>
    setParams((prev) => {
      const n = new URLSearchParams(prev);
      if (value) n.set(key, value);
      else n.delete(key);
      return n;
    });
  const startEdit = () => {
    const c = query.data?.fact_state === state ? query.data : null;
    const time = new Date();
    time.setMinutes(time.getMinutes() - time.getTimezoneOffset());
    form.reset({
      cable_type: c?.cable_type === "unknown" ? "" : c?.cable_type || "",
      media_type: c?.media_type === "unknown" ? "" : c?.media_type || "",
      connector_a_type:
        c?.connector_a_type === "unknown" ? "" : c?.connector_a_type || "",
      connector_b_type:
        c?.connector_b_type === "unknown" ? "" : c?.connector_b_type || "",
      part_number: c?.part_number || "",
      length_mm: c?.length_mm == null ? "" : String(c.length_mm),
      rated_speed_bps:
        c?.rated_speed_bps == null ? "" : String(c.rated_speed_bps),
      evidence_ref: "",
      valid_from: time.toISOString().slice(0, 19),
    });
    save.reset();
    setEditing(true);
  };
  return (
    <section
      className="space-y-4 rounded-xl border p-5"
      aria-label={t("cable.title")}
    >
      <div className="flex flex-wrap justify-between gap-3">
        <div>
          <h2 className="flex items-center gap-2 font-semibold">
            <Cable className="size-4" />
            {t("cable.title")}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {t("cable.help")}
          </p>
        </div>
        <Button
          variant="outline"
          disabled={!canWrite || !!valid || !!known || query.isFetching}
          onClick={startEdit}
        >
          {t("cable.record")}
        </Button>
      </div>
      <div className="flex flex-wrap items-end gap-4">
        <Field label={t("cable.fact")}>
          <Select
            value={state}
            onValueChange={(v) => {
              setSelectedFact({
                query: factParam,
                value: v as "planned" | "observed",
              });
              update("cable_fact", v);
            }}
          >
            <SelectTrigger className="w-40">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="planned">{t("cm.planned")}</SelectItem>
              <SelectItem value="observed">{t("cm.observedFact")}</SelectItem>
            </SelectContent>
          </Select>
        </Field>
        <details className="text-sm">
          <summary className="cursor-pointer text-muted-foreground">
            {t("cable.history")}
          </summary>
          <div className="mt-3 flex flex-wrap gap-3">
            <Field label={t("cable.valid_at")}>
              <Input
                type="datetime-local"
                step="1"
                value={valid}
                onChange={(e) => update("cable_valid_at", e.target.value)}
              />
            </Field>
            <Field label={t("cable.known_at")}>
              <Input
                type="datetime-local"
                step="1"
                value={known}
                onChange={(e) => update("cable_known_at", e.target.value)}
              />
            </Field>
            <Button
              variant="ghost"
              onClick={() =>
                setParams((prev) => {
                  const n = new URLSearchParams(prev);
                  n.delete("cable_valid_at");
                  n.delete("cable_known_at");
                  return n;
                })
              }
            >
              {t("cable.current")}
            </Button>
          </div>
        </details>
      </div>
      {query.isLoading && <Skeleton className="h-28" />}
      <ErrorNotice error={query.error} retry={() => query.refetch()} />
      {query.data === null && (
        <p className="text-sm text-muted-foreground">{t("cable.empty")}</p>
      )}
      {query.data && !query.isPlaceholderData && (
        <>
          <dl className="grid gap-x-8 gap-y-4 sm:grid-cols-2 lg:grid-cols-3">
            {[...stringFields, "length_mm", "rated_speed_bps" as const].map(
              (key) => (
                <div key={key}>
                  <dt className="text-xs text-muted-foreground">
                    {t("cable." + key)}
                  </dt>
                  <dd className="mt-1 break-words text-sm">
                    {query.data?.[key as keyof typeof query.data] == null ||
                    query.data?.[key as keyof typeof query.data] === "unknown"
                      ? t("cable.unknown")
                      : String(query.data?.[key as keyof typeof query.data])}
                  </dd>
                </div>
              ),
            )}
          </dl>
          <p className="text-xs text-muted-foreground">
            {t("cable.valid_at")}: <DateValue value={query.data.valid_from} />
          </p>
          <details className="text-sm">
            <summary className="cursor-pointer text-muted-foreground">
              {t("cable.evidence")}
            </summary>
            {query.data.provenance.map((p, i) => (
              <p className="mt-2 break-all" key={i}>
                {p.evidence_ref} · <DateValue value={p.received_at} />
              </p>
            ))}
          </details>
        </>
      )}
      <Sheet open={editing} onOpenChange={setEditing}>
        <SheetContent className="overflow-y-auto">
          <SheetHeader>
            <SheetTitle>{t("cable.record")}</SheetTitle>
            <SheetDescription>
              {asset.display_name} ·{" "}
              {t(state === "planned" ? "cm.planned" : "cm.observedFact")}
            </SheetDescription>
          </SheetHeader>
          <form
            className="space-y-5 p-6"
            onSubmit={form.handleSubmit((v) => save.mutate(v))}
          >
            {stringFields.map((key) => (
              <Field key={key} label={t("cable." + key)}>
                <Input
                  placeholder={t("cable.unknown")}
                  {...form.register(key)}
                />
              </Field>
            ))}
            {(["length_mm", "rated_speed_bps"] as const).map((key) => (
              <Field key={key} label={t("cable." + key)}>
                <Input type="number" min="0" step="1" {...form.register(key)} />
              </Field>
            ))}
            <Field label={t("cable.valid_at")}>
              <Input
                type="datetime-local"
                step="1"
                {...form.register("valid_from", { required: true })}
              />
            </Field>
            <Field label={t("cable.evidence")}>
              <Input
                {...form.register("evidence_ref", {
                  required: true,
                  validate: (v) => !!v.trim(),
                })}
              />
            </Field>
            <ErrorNotice error={save.error} />
            <Button type="submit" disabled={save.isPending}>
              {save.isPending && <Loader2 className="animate-spin" />}
              {t("cm.save")}
            </Button>
          </form>
        </SheetContent>
      </Sheet>
    </section>
  );
}
