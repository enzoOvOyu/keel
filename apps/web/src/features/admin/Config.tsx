import { useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { useQuery, useMutation } from "@tanstack/react-query";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import { Plus, ArrowLeft, Eye, EyeOff, Loader2 } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Skeleton } from "@keel/ui/components/skeleton";
import { useCan } from "../auth/session";
import {
  Collection,
  useList,
  Status,
  DateValue,
  RowMenu,
  Field,
  Section,
  SaveBar,
  ErrorNotice,
  useSave,
} from "./common";
import { ProviderModels } from "./ProviderModels";
import { KnowledgeSources } from "./Knowledge";
import { RAGFlowEmbedding } from "./RAGFlowEmbedding";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import { Choice } from "./Choice";
type Schemas = components["schemas"];
export function SecretInput({
  id,
  value,
  onChange,
  required = false,
}: {
  id?: string;
  value: string;
  onChange: (value: string) => void;
  required?: boolean;
}) {
  const { t } = useTranslation();
  const [visible, setVisible] = useState(false);
  return (
    <div className="relative">
      <Input
        id={id}
        type={visible ? "text" : "password"}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        required={required}
        autoComplete="new-password"
        className="pr-12"
      />
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        className="absolute top-1 right-1"
        aria-label={t(visible ? "p1.hidePassword" : "p1.showPassword")}
        onClick={() => setVisible(!visible)}
      >
        {visible ? <EyeOff /> : <Eye />}
      </Button>
    </div>
  );
}
export function Providers({ oidc = false }: { oidc?: boolean }) {
  const { t, i18n } = useTranslation();
  const can = useCan();
  const [search, setSearch] = useSearchParams();
  const knowledge =
    !oidc &&
    search.get("tab") === "knowledge" &&
    can("platform.ai.knowledge.read");
  const embeddingAllowed = !oidc && can("platform.ai.providers.manage");
  const embedding = embeddingAllowed && search.get("tab") === "embedding";
  const embeddingProvider = search.get("provider_id") ?? "";
  const filter = useList();
  const navigate = useNavigate();
  const base = oidc ? "/admin/auth/providers" : "/admin/ai/providers";
  const permission = oidc
    ? "platform.auth.providers.manage"
    : "platform.ai.providers.manage";
  const query = useQuery({
    queryKey: ["admin", "provider-list", oidc, filter.q, filter.cursor],
    enabled: !knowledge && !embedding,
    queryFn: async () => {
      const params = { query: { q: filter.q, cursor: filter.cursor } };
      return oidc
        ? unwrap(await api.GET("/admin/auth/providers", { params }))
        : unwrap(await api.GET("/admin/ai/providers", { params }));
    },
  });
  return (
    <>
      <PageHeader
        title={t(oidc ? "p1.sso" : "p1.providers")}
        description={t(oidc ? "p1.ssoHelp" : "p1.providersHelp")}
        action={
          !knowledge &&
          !embedding &&
          can(permission) && (
            <Button asChild>
              <Link to={base + "/new"}>
                <Plus />
                {t("p1.create")}
              </Link>
            </Button>
          )
        }
      />
      {!oidc && (can("platform.ai.knowledge.read") || embeddingAllowed) && (
        <Tabs
          value={
            embedding ? "embedding" : knowledge ? "knowledge" : "providers"
          }
          onValueChange={(v) => setSearch(v === "providers" ? {} : { tab: v })}
          className="mb-6"
        >
          <TabsList>
            <TabsTrigger value="providers">{t("p1.providers")}</TabsTrigger>
            {can("platform.ai.knowledge.read") && (
              <TabsTrigger value="knowledge">
                {i18n.language.startsWith("zh")
                  ? "知识来源"
                  : "Knowledge Sources"}
              </TabsTrigger>
            )}
            {embeddingAllowed && (
              <TabsTrigger value="embedding">
                {t("p1.ragEmbeddingTab")}
              </TabsTrigger>
            )}
          </TabsList>
        </Tabs>
      )}
      {embedding ? (
        <RAGFlowEmbedding
          key={embeddingProvider}
          providerId={embeddingProvider}
        />
      ) : knowledge ? (
        <KnowledgeSources />
      ) : (
        <>
          {!oidc && (
            <p className="mb-6 border-l-2 border-primary/40 pl-4 text-sm leading-6 text-muted-foreground">
              {t("p1.aiDeferred")}
            </p>
          )}
          <Collection<Schemas["Provider"] | Schemas["OIDCProvider"]>
            query={query}
            filter={filter}
            columns={[
              {
                header: t("p1.name"),
                cell: ({ row }) => (
                  <Link
                    className="font-medium hover:text-primary"
                    to={base + "/" + row.original.provider_id}
                  >
                    {row.original.display_name}
                  </Link>
                ),
              },
              {
                header: t("p1.endpoint"),
                cell: ({ row }) => (
                  <span className="block max-w-sm truncate text-muted-foreground">
                    {"base_url" in row.original
                      ? row.original.base_url
                      : row.original.issuer_url}
                  </span>
                ),
              },
              {
                header: t("p1.status"),
                cell: ({ row }) => (
                  <Status
                    value={row.original.enabled ? "enabled" : "configured"}
                  />
                ),
              },
              {
                header: t("p1.lastTest"),
                cell: ({ row }) => (
                  <DateValue value={row.original.last_test_at} />
                ),
              },
              {
                id: "actions",
                cell: ({ row }) => (
                  <RowMenu
                    items={[
                      {
                        label: t("p1.details"),
                        onSelect: () =>
                          navigate(base + "/" + row.original.provider_id),
                      },
                    ]}
                  />
                ),
              },
            ]}
          />
        </>
      )}
    </>
  );
}
const providerSchema = z.object({
  model_name: z.string(),
  context_limit: z.number().min(256).max(1000000),
  output_limit: z.number().min(16).max(32768),
  protocol: z.enum(["openai_chat_completions", "openai_responses"]),
  display_name: z.string().min(1).max(120),
  endpoint: z.string().url(),
  key: z.string(),
  client_id: z.string(),
});
export function ProviderEditor({ oidc = false }: { oidc?: boolean }) {
  const { providerId } = useParams();
  const create = providerId === "new";
  const query = useQuery({
    queryKey: ["admin", "provider", oidc, providerId],
    enabled: !create,
    queryFn: async () =>
      oidc
        ? unwrap(
            await api.GET("/admin/auth/providers/{provider_id}", {
              params: { path: { provider_id: providerId! } },
            }),
          )
        : unwrap(
            await api.GET("/admin/ai/providers/{provider_id}", {
              params: { path: { provider_id: providerId! } },
            }),
          ),
  });
  if (!create && query.isPending) return <Skeleton className="h-96" />;
  if (query.isError)
    return (
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
    );
  return (
    <ProviderForm
      key={`${providerId}-${query.data?.revision}`}
      oidc={oidc}
      current={query.data}
    />
  );
}
function ProviderForm({
  oidc,
  current,
}: {
  oidc: boolean;
  current?: Schemas["Provider"] | Schemas["OIDCProvider"];
}) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const can = useCan();
  const base = oidc ? "/admin/auth/providers" : "/admin/ai/providers";
  const editable = can(
    oidc ? "platform.auth.providers.manage" : "platform.ai.providers.manage",
  );
  const form = useForm({
    resolver: zodResolver(providerSchema),
    defaultValues: {
      model_name: "",
      context_limit: 8192,
      output_limit: 2048,
      display_name: current?.display_name || "",
      endpoint: current
        ? "base_url" in current
          ? current.base_url
          : current.issuer_url
        : "",
      protocol:
        current &&
        "protocol" in current &&
        current.protocol === "openai_responses"
          ? ("openai_responses" as const)
          : ("openai_chat_completions" as const),
      key: "",
      client_id: current && "client_id" in current ? current.client_id : "",
    },
  });
  const initialModel = useWatch({ control: form.control, name: "model_name" });
  const [tenants, setTenants] = useState<{ id: string; name: string }[]>(
    (current?.allowed_tenants || []).map((id) => ({ id, name: "" })),
  );
  const tenantIDs = tenants.map((tenant) => tenant.id);
  const tenantScopeValid =
    tenantIDs.every(Boolean) && new Set(tenantIDs).size === tenantIDs.length;
  const dirty =
    form.formState.isDirty ||
    (oidc &&
      JSON.stringify([...tenantIDs].sort()) !==
        JSON.stringify([...(current?.allowed_tenants || [])].sort()));
  const mutation = useSave(
    async (v: z.infer<typeof providerSchema>) => {
      const header = {
        ...csrfHeaders(),
        "If-Match": String(current?.revision || 1),
      };
      if (oidc) {
        const body = {
          display_name: v.display_name,
          issuer_url: v.endpoint,
          client_id: v.client_id,
          client_secret: v.key,
          allowed_tenants: tenants.map((x) => x.id),
        };
        return current
          ? unwrap(
              await api.PATCH("/admin/auth/providers/{provider_id}", {
                params: { path: { provider_id: current.provider_id }, header },
                body,
              }),
            )
          : unwrap(
              await api.POST("/admin/auth/providers", {
                params: { header },
                body,
              }),
            );
      }
      const body = {
        display_name: v.display_name,
        base_url: v.endpoint,
        api_key: v.key,
        protocol: v.protocol,
        initial_model:
          !current && v.model_name.trim()
            ? {
                provider_model_name: v.model_name.trim(),
                context_limit: v.context_limit,
                output_limit: v.output_limit,
              }
            : undefined,
      };
      const saved = current
        ? unwrap(
            await api.PATCH("/admin/ai/providers/{provider_id}", {
              params: { path: { provider_id: current.provider_id }, header },
              body,
            }),
          )
        : unwrap(
            await api.POST("/admin/ai/providers", { params: { header }, body }),
          );
      navigate(base + "/" + saved.provider_id);
      return saved;
    },
    () => {
      if (oidc) navigate(base);
    },
  );
  const connectionTest = useMutation({
    mutationFn: async () => {
      const values = form.getValues();
      return unwrap(
        await api.POST("/admin/ai/providers/test", {
          params: { header: csrfHeaders() },
          body: {
            base_url: values.endpoint,
            api_key: values.key,
            protocol: values.protocol,
          },
        }),
      );
    },
  });
  const action = useSave(async (kind: "test" | "enable" | "disable") => {
    if (!current) return;
    const params = {
      path: { provider_id: current.provider_id },
      header: csrfHeaders(),
    };
    if (kind === "test")
      return unwrap(
        await api.POST("/admin/auth/providers/{provider_id}/test", { params }),
      );
    if (kind === "enable")
      return unwrap(
        await api.POST("/admin/auth/providers/{provider_id}/enable", {
          params,
        }),
      );
    return unwrap(
      await api.POST("/admin/auth/providers/{provider_id}/disable", { params }),
    );
  });
  return (
    <>
      <Button variant="ghost" size="sm" asChild className="mb-4 -ml-2">
        <Link to={base}>
          <ArrowLeft />
          {t("p1.back")}
        </Link>
      </Button>
      <PageHeader
        title={current?.display_name || t(oidc ? "p1.sso" : "p1.providers")}
        description={t(oidc ? "p1.ssoHelp" : "p1.providersHelp")}
        action={
          current && (
            <Status value={current.enabled ? "enabled" : "configured"} />
          )
        }
      />
      <div className="rounded-xl border bg-surface px-6 md:px-8">
        <form
          onChange={() => connectionTest.reset()}
          onSubmit={form.handleSubmit((v) => {
            if (tenantScopeValid) mutation.mutate(v);
          })}
        >
          <fieldset
            disabled={
              !editable || mutation.isPending || connectionTest.isPending
            }
          >
            <Section
              title={oidc ? t("p1.connection") : undefined}
              description={oidc ? t("p1.ssoHelp") : undefined}
            >
              <Field label={t("p1.name")}>
                <Input required {...form.register("display_name")} />
              </Field>
              <Field label={t("p1.protocol")}>
                {oidc ? (
                  <Input readOnly value="OpenID Connect" />
                ) : (
                  <Select
                    value={form.watch("protocol")}
                    onValueChange={(
                      value: "openai_chat_completions" | "openai_responses",
                    ) => {
                      form.setValue("protocol", value, { shouldDirty: true });
                      connectionTest.reset();
                    }}
                  >
                    <SelectTrigger className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="openai_chat_completions">
                        OpenAI Chat Completions
                      </SelectItem>
                      <SelectItem value="openai_responses">
                        OpenAI Responses
                      </SelectItem>
                    </SelectContent>
                  </Select>
                )}
              </Field>
              <Field
                label={t(oidc ? "p1.issuer" : "p1.endpoint")}
                help={
                  oidc ? "https://identity.example.com" : t("p1.endpointHelp")
                }
              >
                <Input
                  type="url"
                  required
                  placeholder={
                    oidc
                      ? "https://identity.example.com"
                      : "https://api.example.com/v1"
                  }
                  {...form.register("endpoint")}
                />
              </Field>
              {oidc && (
                <Field label={t("p1.clientId")}>
                  <Input required {...form.register("client_id")} />
                </Field>
              )}
              <Field
                label={t(oidc ? "p1.clientSecret" : "p1.apiKey")}
                help={t("p1.secretHelp")}
              >
                <SecretInput
                  value={form.watch("key")}
                  onChange={(v) =>
                    form.setValue("key", v, { shouldDirty: true })
                  }
                  required={!current}
                />
              </Field>
            </Section>
            {oidc && (
              <Section
                title={t("p1.tenantScope")}
                description={t("p1.scopeAll")}
              >
                {tenants.map((tenant, i) => (
                  <div key={i} className="flex gap-2">
                    <Choice
                      kind="tenants"
                      value={tenant.id}
                      label={tenant.name || t("p1.tenant")}
                      onChange={(id, name) =>
                        setTenants((v) =>
                          v.map((x, n) => (n === i ? { id, name } : x)),
                        )
                      }
                    />
                    <Button
                      variant="ghost"
                      type="button"
                      onClick={() =>
                        setTenants((v) => v.filter((_, n) => n !== i))
                      }
                    >
                      {t("p1.removed")}
                    </Button>
                  </div>
                ))}
                <Button
                  variant="outline"
                  type="button"
                  onClick={() =>
                    setTenants((v) => [...v, { id: "", name: "" }])
                  }
                >
                  <Plus />
                  {t("p1.chooseTenant")}
                </Button>
              </Section>
            )}
            {!oidc && !current && (
              <Section>
                <Field
                  label={t("p1.initialInferenceModel")}
                  help={t("p1.initialInferenceModelHelp")}
                >
                  <Input
                    {...form.register("model_name", {
                      onChange: (event) => {
                        if (!event.target.value.trim()) {
                          form.resetField("context_limit");
                          form.resetField("output_limit");
                        }
                      },
                    })}
                    placeholder="provider-model-id"
                  />
                </Field>
                {initialModel.trim() && (
                  <div className="grid gap-4 sm:grid-cols-2">
                    <Field label={t("p1.contextBudget")}>
                      <Input
                        type="number"
                        min={256}
                        {...form.register("context_limit", {
                          valueAsNumber: true,
                        })}
                      />
                    </Field>
                    <Field label={t("p1.outputBudget")}>
                      <Input
                        type="number"
                        min={16}
                        {...form.register("output_limit", {
                          valueAsNumber: true,
                        })}
                      />
                    </Field>
                  </div>
                )}
              </Section>
            )}
            {!oidc && !current && (
              <div className="space-y-3 py-5">
                <Button
                  type="button"
                  variant="outline"
                  disabled={
                    connectionTest.isPending ||
                    !form.watch("endpoint") ||
                    !form.watch("key")
                  }
                  onClick={() => connectionTest.mutate()}
                >
                  {connectionTest.isPending && (
                    <Loader2 className="animate-spin" />
                  )}
                  {t(
                    connectionTest.isPending
                      ? "p1.testingConnection"
                      : "p1.testConnection",
                  )}
                </Button>
                <ErrorNotice error={connectionTest.error} />
                {connectionTest.isSuccess && (
                  <p role="status" className="text-sm text-success">
                    {t("p1.connectionPassed")}
                  </p>
                )}
              </div>
            )}
            <ErrorNotice error={mutation.error} />
            {Object.keys(form.formState.errors).length > 0 && (
              <p role="alert" className="text-sm text-destructive">
                {t("p1.formError")}
              </p>
            )}
            {editable && (
              <SaveBar
                pending={mutation.isPending}
                dirty={tenantScopeValid && (!current || dirty)}
                onCancel={() => navigate(base)}
              />
            )}
          </fieldset>
        </form>
        {!oidc && current && (
          <ProviderModels
            providerId={current.provider_id}
            providerEnabled={current.enabled}
          />
        )}
        {oidc && current && (
          <section className="border-t py-6">
            <div className="mb-4 flex items-center gap-3">
              <h2>{t("p1.status")}</h2>
              <Status value={current.test_status} />
              <DateValue value={current.last_test_at} />
            </div>
            <ErrorNotice error={action.error} />
            {editable && (
              <div className="mt-4 flex flex-wrap gap-3">
                <Button
                  variant="outline"
                  disabled={action.isPending || dirty}
                  onClick={() => action.mutate("test")}
                >
                  {action.isPending && <Loader2 className="animate-spin" />}
                  {t("p1.testDiscovery")}
                </Button>
                <Button
                  disabled={
                    action.isPending ||
                    (!current.enabled && current.test_status !== "passed") ||
                    dirty
                  }
                  onClick={() =>
                    action.mutate(current.enabled ? "disable" : "enable")
                  }
                >
                  {t(current.enabled ? "p1.disable" : "p1.enable")}
                </Button>
                {current.test_status !== "passed" && (
                  <p className="self-center text-xs text-muted-foreground">
                    {t("p1.testFirst")}
                  </p>
                )}
              </div>
            )}
          </section>
        )}
      </div>
    </>
  );
}
export function Settings() {
  const query = useQuery({
    queryKey: ["admin", "settings"],
    queryFn: async () => unwrap(await api.GET("/admin/settings")),
  });
  if (query.isPending) return <Skeleton className="h-96" />;
  if (!query.data) return <ErrorNotice error={query.error} />;
  return <SettingsForm key={query.data.revision} current={query.data} />;
}
function SettingsForm({ current }: { current: Schemas["Settings"] }) {
  const { t } = useTranslation();
  const can = useCan();
  const form = useForm({ defaultValues: current });
  const mutation = useSave(async (v: Schemas["Settings"]) =>
    unwrap(
      await api.PATCH("/admin/settings", {
        params: {
          header: { ...csrfHeaders(), "If-Match": String(current.revision) },
        },
        body: v,
      }),
    ),
  );
  return (
    <>
      <PageHeader title={t("p1.settings")} description={t("p1.settingsHelp")} />
      <form
        className="rounded-xl border bg-surface px-6 md:px-8"
        onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
      >
        <fieldset
          disabled={!can("platform.settings.manage") || mutation.isPending}
        >
          <Section title={t("p1.general")}>
            <Field label={t("p1.platformName")}>
              <Input required {...form.register("platform_name")} />
            </Field>
            <Field label={t("p1.locale")}>
              <div className="flex gap-2">
                {(["zh-CN", "en-US"] as const).map((v) => (
                  <Button
                    type="button"
                    key={v}
                    variant={
                      form.watch("default_locale") === v
                        ? "secondary"
                        : "outline"
                    }
                    onClick={() =>
                      form.setValue("default_locale", v, { shouldDirty: true })
                    }
                  >
                    {v === "zh-CN" ? "简体中文" : "English"}
                  </Button>
                ))}
              </div>
            </Field>
            <Field label={t("p1.timezone")}>
              <Input value="UTC" readOnly />
            </Field>
          </Section>
          <Section title={t("p1.sessionPolicy")}>
            <Field label={t("p1.sessionHours")}>
              <Input
                type="number"
                required
                min={1}
                max={24}
                {...form.register("session_hours", { valueAsNumber: true })}
              />
            </Field>
            <Field label={t("p1.uploadLimit")}>
              <Input
                type="number"
                required
                min={1024}
                max={1073741824}
                {...form.register("upload_max_bytes", { valueAsNumber: true })}
              />
            </Field>
          </Section>
          <Section
            title={t("p1.retention")}
            description={t("p1.retentionHelp")}
          >
            <Field label={t("p1.auditRetention")}>
              <Input {...form.register("audit_retention_reference")} />
            </Field>
            <Field label={t("p1.logRetention")}>
              <Input {...form.register("log_retention_reference")} />
            </Field>
          </Section>
          <Section title={t("p1.maintenance")}>
            <Textarea
              aria-label={t("p1.maintenance")}
              {...form.register("maintenance_message")}
            />
          </Section>
          <ErrorNotice error={mutation.error} />
          {can("platform.settings.manage") && (
            <SaveBar
              pending={mutation.isPending}
              dirty={form.formState.isDirty}
              onCancel={() => form.reset(current)}
            />
          )}
        </fieldset>
      </form>
    </>
  );
}
export function Storage() {
  const query = useQuery({
    queryKey: ["admin", "storage"],
    queryFn: async () => unwrap(await api.GET("/admin/storage")),
  });
  if (query.isPending) return <Skeleton className="h-96" />;
  if (!query.data) return <ErrorNotice error={query.error} />;
  return <StorageForm key={query.data.revision} current={query.data} />;
}
function StorageForm({ current }: { current: Schemas["StorageConfig"] }) {
  const { t } = useTranslation();
  const can = useCan();
  const form = useForm({
    defaultValues: {
      endpoint: current.endpoint,
      region: current.region,
      bucket: current.bucket,
      path_style: current.path_style,
      max_bytes: current.max_bytes,
      access_key: "",
      secret_key: "",
    },
  });
  const mutation = useSave(async (v: Schemas["StorageWrite"]) =>
    unwrap(
      await api.PUT("/admin/storage/config", {
        params: {
          header: { ...csrfHeaders(), "If-Match": String(current.revision) },
        },
        body: v,
      }),
    ),
  );
  const test = useSave(async () =>
    unwrap(
      await api.POST("/admin/storage/test", {
        params: { header: csrfHeaders() },
      }),
    ),
  );
  return (
    <>
      <PageHeader
        title={t("p1.storage")}
        description={t("p1.storageHelp")}
        action={
          can("platform.storage.manage") && (
            <Button
              variant="outline"
              disabled={test.isPending || form.formState.isDirty}
              onClick={() => test.mutate()}
            >
              {test.isPending && <Loader2 className="animate-spin" />}
              {t("p1.testConnection")}
            </Button>
          )
        }
      />
      <ErrorNotice error={test.error} />
      <form
        className="rounded-xl border bg-surface px-6 md:px-8"
        onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
      >
        <fieldset
          disabled={!can("platform.storage.manage") || mutation.isPending}
        >
          <Section
            title={t("p1.connection")}
            description={t("p1.storageTestHelp")}
          >
            <Field label={t("p1.endpoint")}>
              <Input required type="url" {...form.register("endpoint")} />
            </Field>
            <div className="grid gap-5 sm:grid-cols-2">
              <Field label={t("p1.bucket")}>
                <Input required {...form.register("bucket")} />
              </Field>
              <Field label={t("p1.region")}>
                <Input required {...form.register("region")} />
              </Field>
            </div>
            <label className="flex items-center gap-3 text-sm">
              <Checkbox
                checked={form.watch("path_style")}
                onCheckedChange={(v) =>
                  form.setValue("path_style", v === true, { shouldDirty: true })
                }
              />
              {t("p1.pathStyle")}
            </label>
            <Field label={t("p1.uploadLimit")}>
              <Input
                required
                type="number"
                min={1024}
                max={1073741824}
                {...form.register("max_bytes", { valueAsNumber: true })}
              />
            </Field>
          </Section>
          <Section
            title={t("p1.configuration")}
            description={t("p1.secretHelp")}
          >
            <Field label={t("p1.accessKey")}>
              <SecretInput
                value={form.watch("access_key")}
                onChange={(v) =>
                  form.setValue("access_key", v, { shouldDirty: true })
                }
              />
            </Field>
            <Field label={t("p1.secretKey")}>
              <SecretInput
                value={form.watch("secret_key")}
                onChange={(v) =>
                  form.setValue("secret_key", v, { shouldDirty: true })
                }
              />
            </Field>
          </Section>
          <ErrorNotice error={mutation.error} />
          {can("platform.storage.manage") && (
            <SaveBar
              pending={mutation.isPending}
              dirty={form.formState.isDirty}
              onCancel={() => form.reset()}
            />
          )}
        </fieldset>
      </form>
    </>
  );
}
