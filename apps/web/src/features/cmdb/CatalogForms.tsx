import { useRef } from "react";
import { useForm, Controller, useFieldArray } from "react-hook-form";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  useMutation,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Plus, Trash2, Loader2 } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Field, ErrorNotice } from "../admin/common";
import { useCatalogScope, type Revision } from "./catalog-api";
function useCommandKey() {
  const attempt = useRef<{ body: string; key: string } | null>(null);
  return (body: unknown) => {
    const encoded = JSON.stringify(body);
    if (attempt.current?.body !== encoded)
      attempt.current = { body: encoded, key: crypto.randomUUID() };
    return { ...csrfHeaders(), "Idempotency-Key": attempt.current.key };
  };
}
const identitySchema = z.object({
  name: z.string().trim().min(1),
  family: z.string(),
  manufacturer: z.string(),
  entity_scope: z.string(),
  form_factor: z.string(),
  configuration_key: z.string(),
});
type Identity = z.infer<typeof identitySchema>;
export function CatalogIdentityForm({
  modelId,
  catalogScope,
  onClose,
  onCreated,
}: {
  modelId?: string;
  catalogScope: "global" | "tenant";
  onClose: () => void;
  onCreated: (id: string) => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const cache = useQueryClient();
  const headers = useCommandKey();
  const form = useForm<Identity>({
    resolver: zodResolver(identitySchema),
    defaultValues: {
      name: "",
      family: "",
      manufacturer: "",
      entity_scope: "server_system",
      form_factor: "",
      configuration_key: "",
    },
  });
  const manufacturers = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "manufacturers"],
    enabled: !modelId,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/manufacturers", {
          params: { query: { cursor: pageParam, limit: 100 } },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const save = useMutation({
    mutationFn: async (v: Identity) => {
      if (modelId) {
        const body = {
          name: v.name,
          entity_scope: v.entity_scope,
          ...(v.form_factor ? { form_factor: v.form_factor } : {}),
          configuration_key: v.configuration_key,
        };
        return unwrap(
          await api.POST("/cmdb/models/{modelId}/variants", {
            params: { path: { modelId }, header: headers(body) },
            body,
          }),
        ).data.variant_id;
      }
      if (!v.manufacturer) {
        form.setError("manufacturer", { message: t("catalog.required") });
        throw new Error(t("catalog.required"));
      }
      const body = {
        model_name: v.name,
        manufacturer_id: v.manufacturer,
        catalog_scope: catalogScope,
        ...(v.family ? { product_family: v.family } : {}),
      };
      return unwrap(
        await api.POST("/cmdb/models", {
          params: { header: headers(body) },
          body,
        }),
      ).data.model_id;
    },
    onSuccess: async (id) => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      onCreated(id);
      onClose();
    },
  });
  const title = t(modelId ? "catalog.newVariant" : "catalog.newModel");
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v && !save.isPending) onClose();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{title}</SheetTitle>
          <SheetDescription>{t("catalog.manualHelp")}</SheetDescription>
        </SheetHeader>
        <form
          className="space-y-5 p-6"
          onSubmit={form.handleSubmit((v) => save.mutate(v))}
        >
          <Field
            label={t(modelId ? "catalog.variant" : "catalog.model")}
            error={!!form.formState.errors.name}
          >
            <Input {...form.register("name")} autoFocus />
          </Field>
          {!modelId ? (
            <>
              <Field
                label={t("catalog.manufacturer")}
                error={!!form.formState.errors.manufacturer}
              >
                <Controller
                  control={form.control}
                  name="manufacturer"
                  render={({ field }) => (
                    <Select value={field.value} onValueChange={field.onChange}>
                      <SelectTrigger aria-label={t("catalog.manufacturer")}>
                        <SelectValue
                          placeholder={t("catalog.chooseManufacturer")}
                        />
                      </SelectTrigger>
                      <SelectContent>
                        {manufacturers.data?.pages
                          .flatMap((p) => p.items)
                          .map((m) => (
                            <SelectItem
                              key={m.manufacturer_id}
                              value={m.manufacturer_id}
                            >
                              {m.name}
                            </SelectItem>
                          ))}
                      </SelectContent>
                    </Select>
                  )}
                />
              </Field>
              <ErrorNotice error={manufacturers.error} />
              {manufacturers.hasNextPage && (
                <Button
                  type="button"
                  variant="ghost"
                  onClick={() => void manufacturers.fetchNextPage()}
                >
                  {t("catalog.loadMore")}
                </Button>
              )}
              <Field label={t("catalog.family")}>
                <Input {...form.register("family")} />
              </Field>
            </>
          ) : (
            <>
              <Field label={t("catalog.templateScope")}>
                <Controller
                  control={form.control}
                  name="entity_scope"
                  render={({ field }) => (
                    <Select value={field.value} onValueChange={field.onChange}>
                      <SelectTrigger aria-label={t("catalog.templateScope")}>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        {[
                          "gpu_component",
                          "baseboard",
                          "server_system",
                          "rack_scale_system",
                        ].map((v) => (
                          <SelectItem key={v} value={v}>
                            {t("catalog." + v)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                />
              </Field>
              <Field label={t("catalog.formFactor")}>
                <Input {...form.register("form_factor")} />
              </Field>
              <Field label={t("catalog.configuration")}>
                <Input {...form.register("configuration_key")} />
              </Field>
            </>
          )}
          <ErrorNotice error={save.error} />
          <div className="flex justify-end gap-3 border-t pt-5">
            <Button
              type="button"
              variant="outline"
              disabled={save.isPending}
              onClick={onClose}
            >
              {t("catalog.cancel")}
            </Button>
            <Button disabled={save.isPending}>
              {save.isPending && <Loader2 className="animate-spin" />}
              {title}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
const numeric = z
  .string()
  .refine(
    (v) => v === "" || (Number.isFinite(Number(v)) && Number(v) >= 0),
    "Non-negative number required",
  );
const revisionSchema = z.object({
  variant_id: z.string().uuid(),
  revision_label: z.string().trim().min(1),
  u_height: numeric.refine(
    (v) => v === "" || Number(v) % 0.5 === 0,
    "Use 0.5 U increments",
  ),
  power_w: numeric,
  source_url: z
    .string()
    .trim()
    .min(1)
    .refine((v) => {
      try {
        return !!new URL(v).protocol;
      } catch {
        return false;
      }
    }, "Source URI required"),
  source_title: z.string().trim().min(1),
  source_revision: z.string().trim().min(1),
  components: z.array(
    z.object({
      path: z.string().trim().min(1),
      type: z.enum([
        "cpu",
        "gpu",
        "memory",
        "nic",
        "hca",
        "dpu",
        "nvswitch",
        "pcie_switch",
        "drive",
        "storage_controller",
        "psu",
        "fan",
        "optic",
        "board",
        "tray_module",
        "other",
      ]),
      quantity: z.number().int().positive(),
    }),
  ),
});
type RevisionValues = z.infer<typeof revisionSchema>;
export function CatalogRevisionForm({
  modelId,
  base,
  onClose,
  onCreated,
}: {
  modelId: string;
  base?: Revision;
  onClose: () => void;
  onCreated: (id: string) => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const cache = useQueryClient();
  const headers = useCommandKey();
  const captured = useRef(new Date().toISOString());
  const variants = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "variants", modelId],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/models/{modelId}/variants", {
          params: {
            path: { modelId },
            query: { cursor: pageParam, limit: 100 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const form = useForm<RevisionValues>({
    resolver: zodResolver(revisionSchema),
    defaultValues: {
      variant_id: base?.variant_id || "",
      revision_label: "",
      u_height: base?.specification.u_height?.toString() || "",
      power_w: base?.specification.power_w?.toString() || "",
      source_url: "",
      source_title: "",
      source_revision: "",
      components:
        base?.component_templates?.map((c) => ({
          path: c.template_path,
          type: c.component_type,
          quantity: c.quantity,
        })) || [],
    },
  });
  const components = useFieldArray({
    control: form.control,
    name: "components",
  });
  const save = useMutation({
    mutationFn: async (v: RevisionValues) => {
      const specification = {
        ...(base?.specification || {}),
        ...(v.u_height !== "" ? { u_height: Number(v.u_height) } : {}),
        ...(v.power_w !== "" ? { power_w: Number(v.power_w) } : {}),
      };
      if (v.u_height === "") delete specification.u_height;
      if (v.power_w === "") delete specification.power_w;
      const templates = v.components.map((c) => ({
        ...base?.component_templates?.find(
          (old) => old.template_path === c.path,
        ),
        template_path: c.path,
        component_type: c.type,
        quantity: c.quantity,
        model_revision_id:
          base?.component_templates?.find((old) => old.template_path === c.path)
            ?.model_revision_id || null,
        slot_template_ref:
          base?.component_templates?.find((old) => old.template_path === c.path)
            ?.slot_template_ref || null,
      }));
      const paths = [
        ...Object.keys(specification)
          .filter((k) => k !== "extensions")
          .map((k) => "specification." + k),
        ...templates.map((c) => "component_templates." + c.template_path),
        ...(base?.slot_templates || []).map(
          (c) => "slot_templates." + c.template_path,
        ),
        ...(base?.interface_templates || []).map(
          (c) => "interface_templates." + c.template_path,
        ),
        ...(base?.port_templates || []).map(
          (c) => "port_templates." + c.template_path,
        ),
      ];
      if (!paths.length) paths.push("identity.variant");
      const body: components["schemas"]["CmdbModelRevisionCreate"] = {
        variant_id: v.variant_id,
        revision_label: v.revision_label,
        specification,
        component_templates: templates,
        slot_templates: base?.slot_templates || [],
        interface_templates: base?.interface_templates || [],
        port_templates: base?.port_templates || [],
        source_evidence: paths.map((field_path) => ({
          field_path,
          source_url: v.source_url,
          source_title: v.source_title,
          source_revision: v.source_revision,
          applicable_variant_id: v.variant_id,
          captured_at: captured.current,
          review_state: "pending_review",
          unit:
            field_path === "specification.u_height"
              ? "U"
              : field_path === "specification.power_w"
                ? "W"
                : null,
        })),
      };
      return unwrap(
        await api.POST("/cmdb/models/{modelId}/revisions", {
          params: { path: { modelId }, header: headers(body) },
          body,
        }),
      ).data.model_revision_id;
    },
    onSuccess: async (id) => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      onCreated(id);
      onClose();
    },
  });
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v && !save.isPending) onClose();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle>
            {t(base ? "catalog.copyRevision" : "catalog.newRevision")}
          </SheetTitle>
          <SheetDescription>{t("catalog.revisionHelp")}</SheetDescription>
        </SheetHeader>
        <form
          className="space-y-6 p-6"
          onSubmit={form.handleSubmit((v) => save.mutate(v))}
        >
          <div className="grid gap-5 sm:grid-cols-2">
            <Field
              label={t("catalog.variant")}
              error={!!form.formState.errors.variant_id}
            >
              <Controller
                name="variant_id"
                control={form.control}
                render={({ field }) => (
                  <Select value={field.value} onValueChange={field.onChange}>
                    <SelectTrigger aria-label={t("catalog.variant")}>
                      <SelectValue placeholder={t("catalog.variant")} />
                    </SelectTrigger>
                    <SelectContent>
                      {variants.data?.pages
                        .flatMap((p) => p.items)
                        .map((v) => (
                          <SelectItem value={v.variant_id} key={v.variant_id}>
                            {v.name}
                          </SelectItem>
                        ))}
                    </SelectContent>
                  </Select>
                )}
              />
            </Field>
            <Field
              label={t("catalog.revision")}
              error={!!form.formState.errors.revision_label}
            >
              <Input {...form.register("revision_label")} />
            </Field>
          </div>
          <ErrorNotice error={variants.error} />
          {variants.hasNextPage && (
            <Button
              type="button"
              variant="ghost"
              onClick={() => void variants.fetchNextPage()}
            >
              {t("catalog.loadMore")}
            </Button>
          )}
          <div className="grid gap-5 border-t pt-5 sm:grid-cols-2">
            {(["u_height", "power_w"] as const).map((k) => (
              <Field
                key={k}
                label={t("catalog." + k)}
                error={!!form.formState.errors[k]}
              >
                <Input
                  type="number"
                  min="0"
                  step={k === "u_height" ? "0.5" : "any"}
                  placeholder={t("catalog.unknown")}
                  {...form.register(k)}
                />
              </Field>
            ))}
          </div>
          <div className="space-y-4 border-t pt-5">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold">
                {t("catalog.templates")}
              </h3>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() =>
                  components.append({ path: "", type: "gpu", quantity: 1 })
                }
              >
                <Plus />
                {t("catalog.addComponent")}
              </Button>
            </div>
            {components.fields.map((item, index) => (
              <div
                key={item.id}
                className="grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_80px_auto] items-end gap-2"
              >
                <Field
                  label={t("catalog.path")}
                  error={!!form.formState.errors.components?.[index]?.path}
                >
                  <Input {...form.register(`components.${index}.path`)} />
                </Field>
                <Field label={t("catalog.kind")}>
                  <Controller
                    name={`components.${index}.type`}
                    control={form.control}
                    render={({ field }) => (
                      <Select
                        value={field.value}
                        onValueChange={field.onChange}
                      >
                        <SelectTrigger aria-label={t("catalog.kind")}>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {revisionSchema.shape.components.element.shape.type.options.map(
                            (v) => (
                              <SelectItem value={v} key={v}>
                                {t("cm." + v, {
                                  defaultValue: v.toUpperCase(),
                                })}
                              </SelectItem>
                            ),
                          )}
                        </SelectContent>
                      </Select>
                    )}
                  />
                </Field>
                <Field
                  label={t("catalog.quantity")}
                  error={!!form.formState.errors.components?.[index]?.quantity}
                >
                  <Input
                    type="number"
                    min="1"
                    {...form.register(`components.${index}.quantity`, {
                      valueAsNumber: true,
                    })}
                  />
                </Field>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={t("catalog.deleteComponent")}
                  onClick={() => components.remove(index)}
                >
                  <Trash2 />
                </Button>
              </div>
            ))}
          </div>
          <div className="space-y-4 border-t pt-5">
            <h3 className="text-sm font-semibold">{t("catalog.sources")}</h3>
            <p className="text-xs text-muted-foreground">
              {t("catalog.sourceHelp")}
            </p>
            {(["source_title", "source_url", "source_revision"] as const).map(
              (k) => (
                <Field
                  key={k}
                  label={t("catalog." + k)}
                  error={!!form.formState.errors[k]}
                >
                  <Input {...form.register(k)} />
                </Field>
              ),
            )}
          </div>
          <ErrorNotice error={save.error} />
          <div className="flex justify-end gap-3 border-t pt-5">
            <Button
              type="button"
              variant="outline"
              onClick={onClose}
              disabled={save.isPending}
            >
              {t("catalog.cancel")}
            </Button>
            <Button disabled={save.isPending}>
              {save.isPending && <Loader2 className="animate-spin" />}
              {t("catalog.saveDraft")}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
