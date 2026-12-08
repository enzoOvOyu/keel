import { ModelProfileEditor } from "./ModelProfile";
import { publicationLabel, revisionChoiceOrder } from "./catalog-version";
import {
  modelTypes,
  infrastructureCategory,
  modelScope,
  modelTypeLabel,
  type ModelType,
} from "./model-types";
import { ModelExtensions } from "./ModelExtensions";
import "./infrastructure-i18n";
import { BreakoutEditor, type Infrastructure } from "./InfrastructureProfile";
import { Checkbox } from "@keel/ui/components/checkbox";
import { useRef, useState } from "react";
import { useForm, Controller, useFieldArray } from "react-hook-form";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  useMutation,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowLeft, Plus, Trash2, Loader2 } from "lucide-react";
import { api, unwrap, csrfHeaders, APIError } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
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
import {
  useCatalogScope,
  useRevisions,
  useVariants,
  type Revision,
} from "./catalog-api";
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
  model_type: z.enum(modelTypes),
  name: z.string().trim().min(1),
  family: z.string(),
  manufacturer: z.string(),
  entity_scope: z.string(),
  form_factor: z.string(),
  configuration_key: z.string(),
  configuration_name: z.string().trim().min(1),
});
type Identity = z.infer<typeof identitySchema>;
export function CatalogIdentityForm({
  modelId,
  modelType,
  initialName,
  catalogScope,
  onClose,
  onCreated,
}: {
  modelId?: string;
  modelType?: ModelType;
  initialName?: string;
  catalogScope: "global" | "tenant";
  onClose: () => void;
  onCreated: (id: string, variantId?: string) => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const cache = useQueryClient();
  const headers = useCommandKey();
  const form = useForm<Identity>({
    resolver: zodResolver(identitySchema),
    defaultValues: {
      model_type: modelType,
      name: initialName || "",
      family: "",
      manufacturer: "",
      entity_scope: "server_system",
      form_factor: "",
      configuration_key: "",
      configuration_name: t("modelProfile.basic"),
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
          entity_scope: modelScope(v.model_type),
          ...(v.form_factor ? { form_factor: v.form_factor } : {}),
          configuration_key: v.configuration_key,
        };
        return {
          id: unwrap(
            await api.POST("/cmdb/models/{modelId}/variants", {
              params: { path: { modelId }, header: headers(body) },
              body,
            }),
          ).data.variant_id,
          variantId: undefined,
        };
      }
      if (!v.manufacturer) {
        form.setError("manufacturer", { message: t("catalog.required") });
        throw new Error(t("catalog.required"));
      }
      const body = {
        model_name: v.name,
        model_type: v.model_type,
        manufacturer_id: v.manufacturer,
        catalog_scope: catalogScope,
        initial_configuration: {
          configuration_key: "",
          name: v.configuration_name,
          entity_scope: modelScope(v.model_type),
        },
        ...(v.family ? { product_family: v.family } : {}),
      };
      const result = unwrap(
        await api.POST("/cmdb/models", {
          params: { header: headers(body) },
          body,
        }),
      );
      return { id: result.data.model_id, variantId: result.initial_variant_id };
    },
    onSuccess: async (result) => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      onClose();
      onCreated(result.id, result.variantId);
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
          onSubmit={form.handleSubmit(
            (v) => save.mutate(v),
            () => form.setError("root", { message: t("catalog.required") }),
          )}
        >
          <Field
            label={t("catalog.modelType")}
            error={!!form.formState.errors.model_type}
          >
            <Controller
              control={form.control}
              name="model_type"
              render={({ field }) => (
                <Select
                  value={field.value}
                  onValueChange={field.onChange}
                  disabled={!!modelId}
                >
                  <SelectTrigger aria-label={t("catalog.modelType")}>
                    <SelectValue placeholder={t("catalog.chooseType")} />
                  </SelectTrigger>
                  <SelectContent>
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
              )}
            />
          </Field>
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
              <Field
                label={t("modelProfile.configurationName")}
                error={!!form.formState.errors.configuration_name}
              >
                <Input {...form.register("configuration_name")} />
              </Field>
              <Field label={t("catalog.family")}>
                <Input {...form.register("family")} />
              </Field>
            </>
          ) : (
            <>
              <Field label={t("catalog.formFactor")}>
                <Input {...form.register("form_factor")} />
              </Field>
              <Field label={t("catalog.configuration")}>
                <Input {...form.register("configuration_key")} />
              </Field>
            </>
          )}
          <ErrorNotice error={save.error} />
          {form.formState.errors.root && (
            <p role="alert" className="text-sm text-destructive">
              {form.formState.errors.root.message}
            </p>
          )}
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
const numericFields = [
  "u_height",
  "width_mm",
  "height_mm",
  "depth_mm",
  "weight_kg",
  "power_w",
  "gpu_memory_bytes",
] as const;
const componentTypes = [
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
] as const;
const uri = z.string().refine((v) => {
  try {
    return !!new URL(v).protocol;
  } catch {
    return false;
  }
}, "Source URI required");
const revisionSchema = z.object({
  variant_id: z.string().uuid(),
  revision_label: z.string().trim().min(1),
  u_height: numeric.refine((v) => v === "" || Number(v) % 0.5 === 0),
  width_mm: numeric,
  height_mm: numeric,
  depth_mm: numeric,
  weight_kg: numeric,
  power_w: numeric,
  gpu_memory_bytes: numeric.refine(
    (v) => v === "" || Number.isSafeInteger(Number(v)),
  ),
  gpu_form_factor: z.enum(["", "sxm", "pcie", "other"]),
  mig_capable: z.enum(["", "true", "false"]),
  source_url: z.string(),
  source_title: z.string(),
  source_revision: z.string(),
  confirmed: z.boolean(),
  components: z.array(
    z.object({
      path: z.string().trim().min(1),
      type: z.enum(componentTypes),
      quantity: z.number().int().positive(),
      model: z.string(),
      slot: z.string(),
    }),
  ),
  slots: z.array(
    z.object({
      path: z.string().trim().min(1),
      name: z.string().trim().min(1),
      type: z.string().trim().min(1),
      capacity: z.number().int().positive(),
      supported: z.array(z.string()).min(1),
    }),
  ),
  interfaces: z.array(
    z.object({
      path: z.string().trim().min(1),
      name: z.string().trim().min(1),
      kind: z.string().trim().min(1),
      purpose: z.string().trim().min(1),
      parent: z.string(),
    }),
  ),
  ports: z.array(
    z.object({
      connector: z.string().optional(),
      breakouts: z
        .array(
          z.object({
            mode_name: z.string().min(1),
            child_count: z.number().int().min(2).max(16),
            child_speed_bps: z.number().int().positive(),
            source_software: z.string().min(1),
            requires_disabled_template_paths: z.array(z.string()),
          }),
        )
        .optional(),
      path: z.string().trim().min(1),
      name: z.string().trim().min(1),
      kind: z.string().trim().min(1),
      parent: z.string(),
      speeds: z
        .string()
        .refine(
          (v) =>
            v === "" ||
            v
              .split(",")
              .every(
                (n) =>
                  n.trim() !== "" &&
                  Number.isSafeInteger(Number(n) * 1e9) &&
                  Number(n) >= 0,
              ),
        ),
    }),
  ),
  sources: z.array(
    z.object({
      field_path: z.string().trim().min(1),
      source_url: uri,
      source_title: z.string().trim().min(1),
      source_revision: z.string().trim().min(1),
      unit: z.string(),
    }),
  ),
});
type RevisionValues = z.infer<typeof revisionSchema>;

function shuffleDraft(
  profile?: components["schemas"]["CmdbOpticalShuffleProfile"],
) {
  return {
    rate: profile ? String(profile.line_rate_bps / 1e9) : "",
    rows: (profile?.mappings ?? [])
      .map(({ ingress, egress }) =>
        [
          ingress.port_template_path,
          ingress.channel,
          egress.port_template_path,
          egress.channel,
        ].join("\t"),
      )
      .join("\n"),
  };
}
export function CatalogRevisionForm({
  modelId,
  modelType,
  variantId,
  editETag,
  base,
  onClose,
  onCreated,
}: {
  modelId: string;
  modelType: ModelType;
  variantId?: string;
  editETag?: string;
  base?: Revision;
  onClose: () => void;
  onCreated: (id: string) => void;
}) {
  const { t, i18n } = useTranslation();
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
  const choices = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "component-model-choices"],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/models", {
          params: {
            query: { published_only: true, cursor: pageParam, limit: 100 },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const [shuffle, setShuffle] = useState(() =>
    shuffleDraft(base?.specification.optical_shuffle),
  );
  const zh = !i18n.language.startsWith("en");
  const [infrastructure, setInfrastructure] = useState<
    Infrastructure | undefined
  >(
    base?.specification.infrastructure || {
      schema_version: "cmdb.infrastructure.v1",
      category: infrastructureCategory(modelType),
    },
  );
  const [extensionSchema, setExtensionSchema] = useState(
    base?.specification.extension_schema_id || "",
  );
  const [extensionValues, setExtensionValues] = useState(
    JSON.stringify(base?.specification.extensions || {}, null, 2),
  );
  const extensionChoices = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "extension-schemas"],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/model-extension-schemas", {
          params: { query: { cursor: pageParam, limit: 50 } },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const [originProject, setOriginProject] = useState(false);
  const [portPage, setPortPage] = useState(0);
  const [sourceLimit, setSourceLimit] = useState(10);
  const form = useForm<RevisionValues>({
    resolver: zodResolver(revisionSchema),
    defaultValues: {
      variant_id: variantId || base?.variant_id || "",
      revision_label: editETag
        ? base?.revision_label || ""
        : base
          ? base.revision_label + "-draft"
          : "R1",
      u_height: base?.specification.u_height?.toString() || "",
      width_mm: base?.specification.width_mm?.toString() || "",
      height_mm: base?.specification.height_mm?.toString() || "",
      depth_mm: base?.specification.depth_mm?.toString() || "",
      weight_kg: base?.specification.weight_kg?.toString() || "",
      power_w: base?.specification.power_w?.toString() || "",
      gpu_memory_bytes: base?.specification.gpu_memory_bytes?.toString() || "",
      gpu_form_factor: base?.specification.gpu_form_factor || "",
      mig_capable:
        base?.specification.mig_capable === undefined ||
        base?.specification.mig_capable === null
          ? ""
          : (String(base.specification.mig_capable) as "true" | "false"),
      source_url: "",
      source_title: "",
      source_revision: "",
      confirmed: false,
      components:
        base?.component_templates?.map((c) => ({
          path: c.template_path,
          type: c.component_type,
          quantity: c.quantity,
          model: c.model_revision_id || "",
          slot: c.slot_template_ref || "",
        })) || [],
      slots:
        base?.slot_templates?.map((c) => ({
          path: c.template_path,
          name: c.slot_name,
          type: c.slot_type,
          capacity: c.capacity,
          supported: c.supported_component_types,
        })) || [],
      interfaces:
        base?.interface_templates?.map((c) => ({
          path: c.template_path,
          name: c.name,
          kind: c.interface_kind,
          purpose: c.network_purpose,
          parent: c.component_template_ref || "",
        })) || [],
      ports:
        base?.port_templates?.map((c) => ({
          path: c.template_path,
          name: c.name,
          kind: c.port_kind,
          parent: c.component_template_ref || "",
          connector: c.connector || "",
          breakouts: c.breakout_modes || [],
          speeds: c.supported_speed_bps.map((n) => n / 1e9).join(", "),
        })) || [],
      sources:
        base?.source_evidence.map((e) => ({ ...e, unit: e.unit || "" })) || [],
    },
  });
  const values = form.watch();
  let parsedExtensions: Record<string, unknown> = {};
  try {
    const parsed = JSON.parse(extensionValues);
    if (parsed && typeof parsed === "object" && !Array.isArray(parsed))
      parsedExtensions = parsed;
  } catch {
    /* The advanced editor reports invalid JSON at save. */
  }
  const profile: components["schemas"]["CmdbModelSpecification"] = {
    infrastructure,
    extensions: parsedExtensions,
  };
  for (const key of numericFields)
    if (values[key] !== "") profile[key] = Number(values[key]);
  if (values.gpu_form_factor) profile.gpu_form_factor = values.gpu_form_factor;
  if (values.mig_capable) profile.mig_capable = values.mig_capable === "true";
  const updateProfile = (
    next: components["schemas"]["CmdbModelSpecification"],
  ) => {
    for (const key of numericFields)
      form.setValue(key, String(next[key] ?? ""), { shouldDirty: true });
    form.setValue("gpu_form_factor", next.gpu_form_factor || "");
    form.setValue(
      "mig_capable",
      next.mig_capable == null
        ? ""
        : (String(next.mig_capable) as "true" | "false"),
    );
    setInfrastructure(
      next.infrastructure
        ? {
            ...next.infrastructure,
            schema_version: "cmdb.infrastructure.v1",
            category: infrastructureCategory(modelType),
          }
        : undefined,
    );
    setExtensionValues(JSON.stringify(next.extensions || {}, null, 2));
    if (Object.keys(next.extensions || {}).length) {
      const schema = extensionChoices.data?.pages
        .flatMap((p) => p.items)
        .find(
          (s) =>
            s.name === "Keel reviewed model planning facts" &&
            s.version === "1.1.0" &&
            s.catalog_scope === "global",
        );
      const current = extensionChoices.data?.pages
        .flatMap((p) => p.items)
        .find((s) => s.schema_id === extensionSchema);
      if (
        schema &&
        (!extensionSchema ||
          current?.name === schema.name ||
          current?.name === "NVIDIA exact product reference facts")
      )
        setExtensionSchema(schema.schema_id);
    }
  };
  const componentRows = useFieldArray({
    control: form.control,
    name: "components",
  });
  const slots = useFieldArray({ control: form.control, name: "slots" });
  const interfaces = useFieldArray({
    control: form.control,
    name: "interfaces",
  });
  const ports = useFieldArray({ control: form.control, name: "ports" });
  const sources = useFieldArray({ control: form.control, name: "sources" });
  const componentPaths = form
    .watch("components")
    .map((c) => c.path)
    .filter(Boolean);
  const slotPaths = form
    .watch("slots")
    .map((c) => c.path)
    .filter(Boolean);
  const [loadedRevision, setLoadedRevision] = useState<string>();
  const presets = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "published-configurations", modelType],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/cmdb/catalog", {
          signal,
          params: {
            query: {
              model_type: modelType,
              catalog_scope: "global",
              state: "published",
              limit: 50,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const presetRows = presets.data?.pages.flatMap((p) => p.items) || [];
  const loadPreset = useMutation({
    mutationFn: async (id: string) => {
      const row = presetRows.find((r) => r.revision?.model_revision_id === id);
      if (!row?.revision) throw new APIError("MODEL_REVISION_UNAVAILABLE");
      return unwrap(
        await api.GET("/cmdb/models/{modelId}/revisions/{revisionId}", {
          params: { path: { modelId: row.model.model_id, revisionId: id } },
        }),
      ).data;
    },
    onSuccess: (ex) => {
      const spec = ex.specification;
      setLoadedRevision(ex.model_revision_id);
      setInfrastructure(spec.infrastructure);
      setShuffle(shuffleDraft(spec.optical_shuffle));
      setExtensionSchema(spec.extension_schema_id || "");
      setExtensionValues(JSON.stringify(spec.extensions || {}, null, 2));
      for (const key of numericFields)
        form.setValue(key, String(spec[key] ?? ""));
      form.setValue("gpu_form_factor", spec.gpu_form_factor || "");
      form.setValue(
        "mig_capable",
        spec.mig_capable == null ? "" : spec.mig_capable ? "true" : "false",
      );
      componentRows.replace(
        (ex.component_templates || []).map((c) => ({
          path: c.template_path,
          type: c.component_type,
          quantity: c.quantity,
          model: c.model_revision_id || "",
          slot: c.slot_template_ref || "",
        })),
      );
      slots.replace(
        (ex.slot_templates || []).map((c) => ({
          path: c.template_path,
          name: c.slot_name,
          type: c.slot_type,
          capacity: c.capacity,
          supported: c.supported_component_types,
        })),
      );
      interfaces.replace(
        (ex.interface_templates || []).map((c) => ({
          path: c.template_path,
          name: c.name,
          kind: c.interface_kind,
          purpose: c.network_purpose,
          parent: c.component_template_ref || "",
        })),
      );
      ports.replace(
        (ex.port_templates || []).map((c) => ({
          path: c.template_path,
          name: c.name,
          kind: c.port_kind,
          parent: c.component_template_ref || "",
          connector: c.connector || "",
          breakouts: c.breakout_modes || [],
          speeds: c.supported_speed_bps.map((n) => n / 1e9).join(", "),
        })),
      );
      setPortPage(0);
      sources.replace(
        ex.source_evidence.map((e) => ({ ...e, unit: e.unit || "" })),
      );
      form.setValue("source_url", "");
      form.setValue("source_title", "");
      form.setValue("source_revision", "");
    },
  });
  const save = useMutation({
    mutationFn: async (v: RevisionValues) => {
      const specification: components["schemas"]["CmdbModelSpecification"] = {};
      for (const k of numericFields) {
        if (v[k] !== "") specification[k] = Number(v[k]);
      }
      if (v.gpu_form_factor) specification.gpu_form_factor = v.gpu_form_factor;
      if (v.mig_capable) specification.mig_capable = v.mig_capable === "true";
      if (infrastructure) specification.infrastructure = infrastructure;
      const resolvedSchema =
        extensionSchema ||
        extensionChoices.data?.pages
          .flatMap((p) => p.items)
          .find(
            (s) =>
              s.name === "Keel reviewed model planning facts" &&
              s.version === "1.1.0" &&
              s.catalog_scope === "global",
          )?.schema_id;
      if (!resolvedSchema && Object.keys(parsedExtensions).length)
        throw new APIError("EXTENSION_SCHEMA_REQUIRED");
      if (
        resolvedSchema &&
        (extensionSchema || Object.keys(parsedExtensions).length)
      ) {
        specification.extension_schema_id = resolvedSchema;
        try {
          specification.extensions = JSON.parse(extensionValues);
        } catch {
          throw new APIError("EXTENSION_VALUE_INVALID");
        }
      }
      const components = v.components.map((c) => ({
        template_path: c.path,
        component_type: c.type,
        quantity: c.quantity,
        model_revision_id: c.model || null,
        slot_template_ref: c.slot || null,
      }));
      const slot_templates = v.slots.map((c) => ({
        template_path: c.path,
        slot_name: c.name,
        slot_type: c.type,
        capacity: c.capacity,
        supported_component_types: c.supported,
      }));
      const interface_templates = v.interfaces.map((c) => ({
        template_path: c.path,
        name: c.name,
        interface_kind: c.kind,
        network_purpose: c.purpose,
        component_template_ref: c.parent || null,
      }));
      const port_templates = v.ports.map((c) => ({
        template_path: c.path,
        name: c.name,
        port_kind: c.kind,
        component_template_ref: c.parent || null,
        connector: c.connector || undefined,
        breakout_modes: c.breakouts || [],
        supported_speed_bps: c.speeds
          ? c.speeds.split(",").map((n) => Number(n) * 1e9)
          : [],
      }));
      if (
        modelType === "patch_panel" &&
        (shuffle.rows.trim() || shuffle.rate)
      ) {
        const rate = Number(shuffle.rate) * 1e9;
        const channels = new Set<string>();
        const portPaths = new Set(
          port_templates
            .filter((port) => port.connector)
            .map((port) => port.template_path),
        );
        const rows = shuffle.rows.split(/\r?\n/).filter((row) => row.trim());
        const invalid = (line: number) => {
          const message = zh
            ? `通道映射第 ${line} 行无效。请使用已声明的端口路径和未重复的通道号。`
            : `Invalid mapping on row ${line}. Use declared connector paths and unique channel numbers.`;
          form.setError("root", { message });
          return new Error(message);
        };
        const mappings = rows.map((row, index) => {
          const cells = row.split("\t").map((cell) => cell.trim());
          const [pathA, chA, pathB, chB] = cells;
          if (cells.length !== 4 || pathA === pathB) throw invalid(index + 1);
          const [ingress, egress] = [
            [pathA, chA],
            [pathB, chB],
          ].map(([path, raw]) => {
            const n = Number(raw);
            const id = JSON.stringify([path, n]);
            if (
              !portPaths.has(path) ||
              !Number.isInteger(n) ||
              n < 1 ||
              n > 64 ||
              channels.has(id)
            )
              throw invalid(index + 1);
            channels.add(id);
            return { port_template_path: path, channel: n };
          });
          return { ingress, egress };
        });
        if (!Number.isSafeInteger(rate) || rate <= 0 || mappings.length === 0) {
          const message = zh
            ? "请填写单通道线速和至少一条映射。"
            : "Enter a per-channel line rate and at least one mapping.";
          form.setError("root", { message });
          throw new Error(message);
        }
        specification.optical_shuffle = { line_rate_bps: rate, mappings };
      }
      const paths = [
        ...Object.keys(specification).flatMap((k) =>
          k === "extension_schema_id"
            ? []
            : k === "infrastructure"
              ? Object.keys(infrastructure || {})
                  .filter((k) => k !== "schema_version")
                  .map((k) => "specification.infrastructure." + k)
              : k === "extensions"
                ? Object.keys(specification.extensions || {}).map(
                    (k) => "specification.extensions." + k,
                  )
                : ["specification." + k],
        ),
        ...components.map((c) => "component_templates." + c.template_path),
        ...slot_templates.map((c) => "slot_templates." + c.template_path),
        ...interface_templates.map(
          (c) => "interface_templates." + c.template_path,
        ),
        ...port_templates.map((c) => "port_templates." + c.template_path),
      ];
      if (!paths.length) paths.push("identity.variant");
      const source_evidence = v.sources.map((e) => ({
        ...e,
        unit: e.unit || null,
        applicable_variant_id: v.variant_id,
        captured_at: captured.current,
        review_state: "pending_review" as const,
      }));
      const missing = paths.filter(
        (path) => !source_evidence.some((e) => e.field_path === path),
      );
      if (
        missing.length &&
        (v.source_title || v.source_revision || v.source_url)
      ) {
        if (
          !v.source_title ||
          !v.source_revision ||
          !uri.safeParse(v.source_url).success
        ) {
          form.setError("source_url", {
            message: t("errors.SOURCE_EVIDENCE_REQUIRED"),
          });
          throw new APIError("SOURCE_EVIDENCE_REQUIRED");
        }
        for (const field_path of missing)
          source_evidence.push({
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
                : field_path.endsWith("_mm")
                  ? "mm"
                  : field_path.endsWith("_kg")
                    ? "kg"
                    : field_path === "specification.power_w"
                      ? "W"
                      : null,
          });
      }
      const body = {
        initial_state:
          editETag && base?.state === "candidate"
            ? ("candidate" as const)
            : ("draft" as const),
        origin_project_id: editETag
          ? base?.origin_project_id
          : originProject
            ? scope[1] || undefined
            : undefined,
        based_on_revision_id: editETag
          ? base?.based_on_revision_id || undefined
          : loadedRevision || base?.model_revision_id,
        variant_id: v.variant_id,
        revision_label: v.revision_label,
        specification,
        component_templates: components,
        assembly_templates: base?.assembly_templates,
        slot_templates,
        interface_templates,
        port_templates,
        source_evidence,
      };
      if (editETag && base)
        return unwrap(
          await api.PUT("/cmdb/models/{modelId}/revisions/{revisionId}", {
            params: {
              path: { modelId, revisionId: base.model_revision_id },
              header: { ...headers(body), "If-Match": editETag },
            },
            body,
          }),
        ).data.model_revision_id;
      return unwrap(
        await api.POST("/cmdb/models/{modelId}/revisions", {
          params: { path: { modelId }, header: headers(body) },
          body,
        }),
      ).data.model_revision_id;
    },
    onSuccess: async (id) => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      onClose();
      onCreated(id);
    },
  });
  const remove = (action: () => void) => (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      aria-label={t("catalog.removeRow")}
      onClick={action}
    >
      <Trash2 />
    </Button>
  );
  const reference = (
    name:
      | `components.${number}.slot`
      | `interfaces.${number}.parent`
      | `ports.${number}.parent`,
    options: string[],
    label: string,
  ) => (
    <Field label={label}>
      <Controller
        name={name}
        control={form.control}
        render={({ field }) => (
          <Select
            value={field.value || "none"}
            onValueChange={(v) => field.onChange(v === "none" ? "" : v)}
          >
            <SelectTrigger aria-label={label}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="none">{t("catalog.unassigned")}</SelectItem>
              {options.map((p) => (
                <SelectItem key={p} value={p}>
                  {p}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
      />
    </Field>
  );
  return (
    <section aria-label={t("modelProfile.editor")} className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button
          variant="ghost"
          type="button"
          onClick={onClose}
          disabled={save.isPending}
        >
          <ArrowLeft />
          {t("modelProfile.backToModel")}
        </Button>
        <span className="text-sm text-muted-foreground">
          {
            modelTypeLabel[modelType][
              t("catalog.languageIndex") === "en" ? 1 : 0
            ]
          }
        </span>
      </div>
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">
          {t(
            editETag
              ? "catalog.editConfiguration"
              : base
                ? "catalog.copyRevision"
                : "catalog.newRevision",
          )}
        </h1>
        <p className="mt-2 text-sm text-muted-foreground">
          {t("catalog.completeEditorHelp")}
        </p>
      </div>
      <div className="rounded-xl border bg-surface">
        <form
          className="space-y-7 p-6"
          onSubmit={form.handleSubmit(
            (v) => save.mutate(v),
            () => form.setError("root", { message: t("catalog.required") }),
          )}
        >
          <fieldset
            disabled={save.isPending || loadPreset.isPending}
            className="space-y-7"
          >
            {(presetRows.length > 0 ||
              presets.isPending ||
              presets.isError) && (
              <details className="space-y-3 rounded-lg border p-4">
                <summary className="cursor-pointer text-sm font-medium">
                  {t("modelProfile.preset")}
                </summary>
                <ErrorNotice error={presets.error || loadPreset.error} />
                <Select
                  value={loadedRevision || ""}
                  disabled={loadPreset.isPending}
                  onValueChange={(id) => loadPreset.mutate(id)}
                >
                  <SelectTrigger aria-label={t("modelProfile.preset")}>
                    <SelectValue placeholder={t("modelProfile.preset")} />
                  </SelectTrigger>
                  <SelectContent>
                    {presetRows
                      .filter((r) => r.revision)
                      .map((r) => (
                        <SelectItem
                          key={r.revision!.model_revision_id}
                          value={r.revision!.model_revision_id}
                        >
                          {r.model.model_name} · {r.variant?.name} ·{" "}
                          {publicationLabel(r.revision!, i18n.language)}
                        </SelectItem>
                      ))}
                  </SelectContent>
                </Select>
                {presets.hasNextPage && (
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() => void presets.fetchNextPage()}
                  >
                    {t("catalog.loadMore")}
                  </Button>
                )}
                {loadPreset.isPending && (
                  <Loader2
                    className="size-4 animate-spin"
                    aria-label={t("catalog.loadMore")}
                  />
                )}
              </details>
            )}
            <section className="grid gap-4 sm:grid-cols-2">
              <Field
                label={t("catalog.variant")}
                error={!!form.formState.errors.variant_id}
              >
                <Controller
                  name="variant_id"
                  control={form.control}
                  render={({ field }) => (
                    <Select
                      value={field.value}
                      onValueChange={field.onChange}
                      disabled={!!variantId || !!editETag}
                    >
                      <SelectTrigger aria-label={t("catalog.variant")}>
                        <SelectValue placeholder={t("catalog.variant")} />
                      </SelectTrigger>
                      <SelectContent>
                        {variants.data?.pages
                          .flatMap((p) => p.items)
                          .map((v) => (
                            <SelectItem key={v.variant_id} value={v.variant_id}>
                              {v.name} {v.form_factor}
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
            </section>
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
            <ModelProfileEditor
              type={modelType}
              value={profile}
              onChange={updateProfile}
            />
            {modelType === "patch_panel" && (
              <section className="space-y-3 border-t pt-5">
                <h2 className="font-semibold">
                  {zh ? "无源光通道映射" : "Passive optical channel mapping"}
                </h2>
                <Field
                  label={
                    zh ? "单通道线速（Gbps）" : "Line rate per channel (Gbps)"
                  }
                >
                  <Input
                    className="max-w-48"
                    type="number"
                    min={0}
                    step="any"
                    value={shuffle.rate}
                    onChange={(event) =>
                      setShuffle({ ...shuffle, rate: event.target.value })
                    }
                  />
                </Field>
                <Field label={zh ? "映射表" : "Channel mappings"}>
                  <Textarea
                    className="min-h-28 font-mono"
                    value={shuffle.rows}
                    onChange={(event) =>
                      setShuffle({ ...shuffle, rows: event.target.value })
                    }
                    aria-describedby="shuffle-mapping-format"
                  />
                </Field>
                <p
                  id="shuffle-mapping-format"
                  className="text-xs text-muted-foreground"
                >
                  {zh
                    ? "可从厂商表格粘贴四列（不含表头） 入口端口路径、入口通道、出口端口路径、出口通道。"
                    : "Paste four tab-separated columns without headers: ingress port path, ingress channel, egress port path, egress channel."}
                </p>
              </section>
            )}
            <details className="rounded-lg border p-4">
              <summary className="cursor-pointer text-sm font-medium">
                {t("modelProfile.advanced")}
              </summary>
              <ModelExtensions
                schemaId={extensionSchema}
                value={extensionValues}
                onSchema={setExtensionSchema}
                onValue={setExtensionValues}
              />
            </details>
            <details
              className="rounded-lg border p-4"
              open={[
                "server",
                "switch",
                "baseboard",
                "rack_scale_system",
                "storage",
              ].includes(modelType)}
            >
              <summary className="cursor-pointer text-sm font-semibold">
                {t("modelProfile.structure")}{" "}
                <span className="ml-2 text-muted-foreground">
                  {componentRows.fields.length} {t("catalog.component")} ·{" "}
                  {ports.fields.length} {t("catalog.port")}
                </span>
              </summary>
              <div className="mt-5 space-y-6">
                <section className="space-y-4 border-t pt-5">
                  <div className="flex items-center justify-between">
                    <h3 className="font-semibold">{t("catalog.component")}</h3>
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() =>
                        componentRows.append({
                          path: "",
                          type: ["switch", "rack", "pdu", "ups"].includes(
                            modelType,
                          )
                            ? "psu"
                            : "gpu",
                          quantity: 1,
                          slot: "",
                          model: "",
                        })
                      }
                    >
                      <Plus />
                      {t("catalog.addComponent")}
                    </Button>
                  </div>
                  <ErrorNotice error={choices.error} />
                  {choices.hasNextPage && (
                    <Button
                      type="button"
                      variant="ghost"
                      onClick={() => void choices.fetchNextPage()}
                    >
                      {t("catalog.loadMore")} · {t("catalog.model")}
                    </Button>
                  )}
                  {componentRows.fields.map((row, i) => (
                    <div
                      key={row.id}
                      className="space-y-3 rounded-lg border p-4"
                    >
                      <div className="grid gap-3 sm:grid-cols-[1fr_1fr_100px_auto]">
                        <Field
                          label={t("catalog.path")}
                          error={!!form.formState.errors.components?.[i]?.path}
                        >
                          <Input {...form.register(`components.${i}.path`)} />
                        </Field>
                        <Field label={t("catalog.kind")}>
                          <Controller
                            name={`components.${i}.type`}
                            control={form.control}
                            render={({ field }) => (
                              <Select
                                value={field.value}
                                onValueChange={(type) => {
                                  field.onChange(type);
                                  form.setValue(`components.${i}.model`, "");
                                }}
                              >
                                <SelectTrigger aria-label={t("catalog.kind")}>
                                  <SelectValue />
                                </SelectTrigger>
                                <SelectContent>
                                  {componentTypes.map((v) => (
                                    <SelectItem key={v} value={v}>
                                      {v.toUpperCase()}
                                    </SelectItem>
                                  ))}
                                </SelectContent>
                              </Select>
                            )}
                          />
                        </Field>
                        <Field
                          label={t("catalog.quantity")}
                          error={
                            !!form.formState.errors.components?.[i]?.quantity
                          }
                        >
                          <Input
                            type="number"
                            min="1"
                            {...form.register(`components.${i}.quantity`, {
                              valueAsNumber: true,
                            })}
                          />
                        </Field>
                        {remove(() => componentRows.remove(i))}
                      </div>
                      <div className="grid gap-3 sm:grid-cols-2">
                        {reference(
                          `components.${i}.slot`,
                          slotPaths,
                          t("catalog.slotRef"),
                        )}
                        <Field label={t("catalog.componentModel")}>
                          <Controller
                            name={`components.${i}.model`}
                            control={form.control}
                            render={({ field }) => (
                              <ComponentRevisionPicker
                                value={field.value}
                                onChange={field.onChange}
                                models={(
                                  choices.data?.pages.flatMap((p) => p.items) ||
                                  []
                                ).filter(
                                  (m) =>
                                    m.model_type === "other" ||
                                    m.model_type ===
                                      form.watch(`components.${i}.type`) ||
                                    (form.watch(`components.${i}.type`) ===
                                      "board" &&
                                      m.model_type === "baseboard") ||
                                    (form.watch(`components.${i}.type`) ===
                                      "tray_module" &&
                                      m.model_type === "server"),
                                )}
                              />
                            )}
                          />
                        </Field>
                      </div>
                    </div>
                  ))}
                </section>
                <section className="space-y-4 border-t pt-5">
                  <div className="flex justify-between">
                    <h3 className="font-semibold">{t("catalog.slot")}</h3>
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() =>
                        slots.append({
                          path: "",
                          name: "",
                          type: "",
                          capacity: 1,
                          supported: [],
                        })
                      }
                    >
                      <Plus />
                      {t("catalog.addSlot")}
                    </Button>
                  </div>
                  {slots.fields.map((row, i) => (
                    <div
                      key={row.id}
                      className="space-y-3 rounded-lg border p-4"
                    >
                      <div className="grid gap-3 sm:grid-cols-2">
                        {(["path", "name", "type"] as const).map((k) => (
                          <Field
                            key={k}
                            label={t("catalog." + k)}
                            error={!!form.formState.errors.slots?.[i]?.[k]}
                          >
                            <Input {...form.register(`slots.${i}.${k}`)} />
                          </Field>
                        ))}
                        <Field label={t("catalog.capacity")}>
                          <Input
                            type="number"
                            min="1"
                            {...form.register(`slots.${i}.capacity`, {
                              valueAsNumber: true,
                            })}
                          />
                        </Field>
                      </div>
                      <Controller
                        name={`slots.${i}.supported`}
                        control={form.control}
                        render={({ field }) => (
                          <fieldset>
                            <legend className="mb-2 text-xs text-muted-foreground">
                              {t("catalog.supportedTypes")}
                            </legend>
                            <div className="grid grid-cols-3 gap-2 sm:grid-cols-4">
                              {componentTypes
                                .filter(
                                  (v) =>
                                    !["switch", "rack", "pdu", "ups"].includes(
                                      modelType,
                                    ) || !["gpu", "cpu", "memory"].includes(v),
                                )
                                .map((v) => (
                                  <label
                                    key={v}
                                    className="flex items-center gap-2 text-xs"
                                  >
                                    <Checkbox
                                      checked={field.value.includes(v)}
                                      onCheckedChange={(checked) =>
                                        field.onChange(
                                          checked
                                            ? [...field.value, v]
                                            : field.value.filter(
                                                (x) => x !== v,
                                              ),
                                        )
                                      }
                                    />
                                    {v.toUpperCase()}
                                  </label>
                                ))}
                            </div>
                          </fieldset>
                        )}
                      />
                      {remove(() => slots.remove(i))}
                    </div>
                  ))}
                </section>
                <section className="space-y-4 border-t pt-5">
                  <div className="flex justify-between">
                    <h3 className="font-semibold">{t("catalog.interface")}</h3>
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() =>
                        interfaces.append({
                          path: "",
                          name: "",
                          kind: "",
                          purpose: "",
                          parent: "",
                        })
                      }
                    >
                      <Plus />
                      {t("catalog.addInterface")}
                    </Button>
                  </div>
                  {interfaces.fields.map((row, i) => (
                    <div key={row.id} className="rounded-lg border p-4">
                      <div className="grid gap-3 sm:grid-cols-2">
                        {(["path", "name", "kind", "purpose"] as const).map(
                          (k) => (
                            <Field
                              key={k}
                              label={t("catalog." + k)}
                              error={
                                !!form.formState.errors.interfaces?.[i]?.[k]
                              }
                            >
                              <Input
                                {...form.register(`interfaces.${i}.${k}`)}
                              />
                            </Field>
                          ),
                        )}
                        {reference(
                          `interfaces.${i}.parent`,
                          componentPaths,
                          t("catalog.parentComponent"),
                        )}
                      </div>
                      {remove(() => interfaces.remove(i))}
                    </div>
                  ))}
                </section>
                <section className="space-y-4 border-t pt-5">
                  <div className="flex justify-between">
                    <h3 className="font-semibold">{t("catalog.port")}</h3>
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() =>
                        ports.append({
                          path: "",
                          name: "",
                          kind: "",
                          parent: "",
                          speeds: "",
                        })
                      }
                    >
                      <Plus />
                      {t("catalog.addPort")}
                    </Button>
                  </div>
                  {ports.fields
                    .slice(portPage * 10, portPage * 10 + 10)
                    .map((row, localIndex) => {
                      const i = portPage * 10 + localIndex;
                      return (
                        <div
                          key={row.id}
                          className="space-y-3 rounded-lg border p-4"
                        >
                          <div className="grid gap-3 sm:grid-cols-2">
                            {(["path", "name", "kind", "speeds"] as const).map(
                              (k) => (
                                <Field
                                  key={k}
                                  label={t("catalog." + k)}
                                  error={
                                    !!form.formState.errors.ports?.[i]?.[k]
                                  }
                                >
                                  <Input
                                    {...form.register(`ports.${i}.${k}`)}
                                  />
                                </Field>
                              ),
                            )}
                            {reference(
                              `ports.${i}.parent`,
                              componentPaths,
                              t("catalog.parentComponent"),
                            )}
                            <Field label={t("infra.connector")}>
                              <Input
                                {...form.register(`ports.${i}.connector`)}
                              />
                            </Field>
                          </div>
                          <Controller
                            name={`ports.${i}.breakouts`}
                            control={form.control}
                            render={({ field }) => (
                              <BreakoutEditor
                                value={field.value || []}
                                onChange={field.onChange}
                              />
                            )}
                          />
                          {remove(() => ports.remove(i))}
                        </div>
                      );
                    })}
                  <div className="flex gap-2">
                    <Button
                      type="button"
                      variant="ghost"
                      disabled={portPage === 0}
                      onClick={() => setPortPage((p) => p - 1)}
                    >
                      {t("cm.first")}
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      disabled={(portPage + 1) * 10 >= ports.fields.length}
                      onClick={() => setPortPage((p) => p + 1)}
                    >
                      {t("cm.next")}
                    </Button>
                  </div>
                </section>
              </div>
            </details>
            <section className="space-y-4 border-t pt-5">
              <h3 className="font-semibold">{t("modelProfile.evidence")}</h3>
              {scope[1] && (
                <label className="flex gap-2 text-sm">
                  <Checkbox
                    checked={originProject}
                    onCheckedChange={(v) => setOriginProject(v === true)}
                  />
                  {t("infra.projectOrigin")}
                </label>
              )}
              <p className="text-xs text-muted-foreground">
                {t("modelProfile.optionalEvidence")}
              </p>
              <p className="text-xs text-muted-foreground">
                {t("catalog.defaultEvidenceHelp")}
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
              <details className="rounded-lg border p-4">
                <summary className="cursor-pointer text-sm font-medium">
                  {t("catalog.addSource")}{" "}
                  <span className="ml-2 text-muted-foreground">
                    {sources.fields.length}
                  </span>
                </summary>
                <div className="mt-4 space-y-4">
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() =>
                      sources.append({
                        field_path: "",
                        source_title: "",
                        source_url: "",
                        source_revision: "",
                        unit: "",
                      })
                    }
                  >
                    <Plus />
                    {t("catalog.addSource")}
                  </Button>
                  <p className="text-xs text-muted-foreground">
                    {t("catalog.fieldEvidenceHelp")}
                  </p>
                  {sources.fields.slice(0, sourceLimit).map((row, i) => (
                    <div key={row.id} className="rounded-lg border p-4">
                      <div className="grid gap-3 sm:grid-cols-2">
                        {(
                          [
                            "field_path",
                            "source_title",
                            "source_url",
                            "source_revision",
                            "unit",
                          ] as const
                        ).map((k) => (
                          <Field
                            key={k}
                            label={t("catalog." + k)}
                            error={!!form.formState.errors.sources?.[i]?.[k]}
                          >
                            <Input {...form.register(`sources.${i}.${k}`)} />
                          </Field>
                        ))}
                      </div>
                      {remove(() => sources.remove(i))}
                    </div>
                  ))}
                  {sources.fields.length > sourceLimit && (
                    <Button
                      type="button"
                      variant="ghost"
                      onClick={() => setSourceLimit((n) => n + 10)}
                    >
                      {t("catalog.loadMore")} · {t("catalog.sources")} (
                      {sources.fields.length})
                    </Button>
                  )}
                </div>
              </details>
            </section>
          </fieldset>
          <ErrorNotice error={save.error} />
          {form.formState.errors.root && (
            <p role="alert" className="text-sm text-destructive">
              {form.formState.errors.root.message}
            </p>
          )}
          {Object.keys(form.formState.errors).length > 0 && (
            <p role="alert" className="text-sm text-destructive">
              {t("catalog.checkFields")}
            </p>
          )}
          <div className="sticky bottom-0 flex justify-end gap-3 border-t bg-surface py-4">
            <Button
              type="button"
              variant="outline"
              disabled={save.isPending}
              onClick={onClose}
            >
              {t("catalog.cancel")}
            </Button>
            <Button disabled={save.isPending || loadPreset.isPending}>
              {save.isPending && <Loader2 className="animate-spin" />}
              {t("catalog.saveDraft")}
            </Button>
          </div>
        </form>
      </div>
    </section>
  );
}

function ComponentRevisionPicker({
  value,
  onChange,
  models,
}: {
  value: string;
  onChange: (value: string) => void;
  models: components["schemas"]["CmdbModel"][];
}) {
  const { t, i18n } = useTranslation();
  const [modelId, setModelId] = useState("");
  const revisions = useRevisions(modelId || undefined, true);
  const variants = useVariants(modelId || undefined);
  const rows =
    revisions.data?.pages.flatMap((p) => p.items).sort(revisionChoiceOrder) ||
    [];
  const names = new Map(
    variants.data?.pages
      .flatMap((p) => p.items)
      .map((v) => [v.variant_id, v.name]),
  );
  return (
    <div className="space-y-2">
      <Select
        value={modelId || "none"}
        onValueChange={(v) => {
          setModelId(v === "none" ? "" : v);
          onChange("");
        }}
      >
        <SelectTrigger aria-label={t("catalog.componentModel")}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="none">{t("catalog.unknown")}</SelectItem>
          {models.map((m) => (
            <SelectItem key={m.model_id} value={m.model_id}>
              {m.model_name}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {(modelId || value) && (
        <Select
          value={value || "none"}
          onValueChange={(v) => onChange(v === "none" ? "" : v)}
        >
          <SelectTrigger aria-label={t("catalog.revision")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="none">{t("catalog.unknown")}</SelectItem>
            {value && !rows.some((r) => r.model_revision_id === value) && (
              <SelectItem value={value}>
                {t("catalog.retainedReference")}
              </SelectItem>
            )}
            {rows.map((r) => (
              <SelectItem key={r.model_revision_id} value={r.model_revision_id}>
                {names.get(r.variant_id) || t("catalog.variant")} ·{" "}
                {publicationLabel(r, i18n.language)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
      <ErrorNotice error={revisions.error || variants.error} />
      {revisions.isFetching && (
        <Loader2
          className="size-4 animate-spin"
          aria-label={t("catalog.revision")}
        />
      )}
      {revisions.hasNextPage && (
        <Button
          type="button"
          variant="ghost"
          disabled={revisions.isFetchingNextPage}
          onClick={() => void revisions.fetchNextPage()}
        >
          {t("catalog.loadMore")}
        </Button>
      )}
      {variants.hasNextPage && (
        <Button
          type="button"
          variant="ghost"
          disabled={variants.isFetchingNextPage}
          onClick={() => void variants.fetchNextPage()}
        >
          {t("catalog.loadMore")} · {t("catalog.variant")}
        </Button>
      )}
    </div>
  );
}
