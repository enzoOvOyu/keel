import { RemoteChoice } from "./RemoteChoice";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useForm, FormProvider } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import {
  DataGrid,
  Editor,
  TextField,
  CheckField,
  Confirm,
  errorKey,
} from "./common";
import { usePermission } from "../auth/session";
import { ErrorText } from "./Identity";
type Provider = components["schemas"]["Provider"];
type Model = components["schemas"]["Model"];
type Profile = components["schemas"]["TaskProfile"];
export function AI() {
  const { t } = useTranslation();
  return (
    <>
      <PageHeader title={t("aiProviders")} />
      <Tabs defaultValue="providers">
        <TabsList>
          <TabsTrigger value="providers">{t("aiProviders")}</TabsTrigger>
          <TabsTrigger value="routing">{t("taskRouting")}</TabsTrigger>
        </TabsList>
        <TabsContent value="providers">
          <Providers />
          <Models />
        </TabsContent>
        <TabsContent value="routing">
          <Routing />
        </TabsContent>
      </Tabs>
    </>
  );
}
function Providers() {
  const { t } = useTranslation();
  const canManage = usePermission("platform.ai.providers.manage");
  const [cursor, setCursor] = useState<string>();
  const [edit, setEdit] = useState<Provider | null | undefined>();
  const query = useQuery({
    queryKey: ["ai-providers", cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/ai/providers", { params: { query: { cursor } } }),
      ),
  });
  return (
    <section className="space-y-4">
      <div className="flex justify-between">
        {!query.data?.items.some((provider) => provider.enabled) && (
          <p className="text-muted-foreground">{t("aiUnavailable")}</p>
        )}
        {canManage && (
          <Button onClick={() => setEdit(null)}>{t("create")}</Button>
        )}
      </div>
      <DataGrid
        items={query.data?.items || []}
        loading={query.isPending}
        error={query.error}
        next={query.data?.has_more}
        onNext={() => setCursor(query.data?.next_cursor || undefined)}
        onRefresh={() => {
          setCursor(undefined);
          void query.refetch();
        }}
        columns={[
          { accessorKey: "display_name", header: t("name") },
          { accessorKey: "base_url", header: t("endpoint") },
          {
            accessorKey: "test_status",
            header: t("testStatus"),
            cell: ({ row }) => t(row.original.test_status),
          },
          {
            id: "enabled",
            header: t("enabled"),
            cell: ({ row }) => t(row.original.enabled ? "enabled" : "disable"),
          },
          {
            id: "actions",
            header: t("actions"),
            cell: ({ row }) =>
              canManage && (
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => setEdit(row.original)}
                  >
                    {t("edit")}
                  </Button>
                  <Confirm
                    label="test"
                    run={async () => {
                      unwrap(
                        await api.POST(
                          "/admin/ai/providers/{provider_id}/test",
                          {
                            params: {
                              path: { provider_id: row.original.provider_id },
                              header: csrfHeaders(),
                            },
                          },
                        ),
                      );
                      await query.refetch();
                    }}
                  />
                  <Confirm
                    label={row.original.enabled ? "disable" : "enable"}
                    run={async () => {
                      const params = {
                        path: { provider_id: row.original.provider_id },
                        header: csrfHeaders(),
                      };
                      unwrap(
                        await (row.original.enabled
                          ? api.POST(
                              "/admin/ai/providers/{provider_id}/disable",
                              { params },
                            )
                          : api.POST(
                              "/admin/ai/providers/{provider_id}/enable",
                              {
                                params,
                              },
                            )),
                      );
                      await query.refetch();
                    }}
                  />
                </div>
              ),
          },
        ]}
      />
      {edit !== undefined && (
        <ProviderEditor
          value={edit}
          close={() => {
            setEdit(undefined);
            void query.refetch();
          }}
        />
      )}
    </section>
  );
}
function ProviderEditor({
  value,
  close,
}: {
  value: Provider | null;
  close: () => void;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      display_name: value?.display_name || "",
      base_url: value?.base_url || "",
      api_key: "",
      allowed_tenants: value?.allowed_tenants.join(",") || "",
      policy_reviewed: value?.policy_reviewed || false,
      region: value?.region || "",
      policy_evidence: value?.policy_evidence || "",
      retention_terms: value?.retention_terms || "",
      training_terms: value?.training_terms || "",
      timeout_seconds: value?.timeout_seconds || 30,
      concurrency_limit: value?.concurrency_limit || 2,
    },
  });
  return (
    <Editor title="aiProviders" onClose={close}>
      <FormProvider {...form}>
        <form
          className="grid grid-cols-2 gap-4"
          onSubmit={form.handleSubmit(async (v) => {
            try {
              const body = {
                ...v,
                allowed_tenants: v.allowed_tenants
                  .split(",")
                  .map((v) => v.trim())
                  .filter(Boolean),
              };
              if (value)
                unwrap(
                  await api.PATCH("/admin/ai/providers/{provider_id}", {
                    body,
                    params: {
                      path: { provider_id: value.provider_id },
                      header: {
                        ...csrfHeaders(),
                        "If-Match": String(value.revision),
                      },
                    },
                  }),
                );
              else
                unwrap(
                  await api.POST("/admin/ai/providers", {
                    body,
                    params: { header: csrfHeaders() },
                  }),
                );
              close();
            } catch (e) {
              setError(t(errorKey(e)));
            }
          })}
        >
          <TextField name="display_name" label="displayName" required />
          <TextField name="base_url" label="endpoint" required />
          <TextField name="api_key" label="apiKey" type="password" />
          <TextField name="allowed_tenants" label="allowedTenants" />
          <TextField name="region" label="region" />
          <TextField name="policy_evidence" label="policyEvidence" />
          <TextField name="retention_terms" label="retentionTerms" />
          <TextField name="training_terms" label="trainingTerms" />
          <TextField name="timeout_seconds" label="timeout" type="number" />
          <TextField
            name="concurrency_limit"
            label="concurrency"
            type="number"
          />
          <CheckField name="policy_reviewed" label="policyReviewed" />
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
function Models() {
  const { t } = useTranslation();
  const canManage = usePermission("platform.ai.models.manage");
  const [cursor, setCursor] = useState<string>();
  const [edit, setEdit] = useState<Model | null | undefined>();
  const query = useQuery({
    queryKey: ["models", cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/ai/models", { params: { query: { cursor } } }),
      ),
  });
  return (
    <section className="mt-8 space-y-4">
      <div className="flex justify-between">
        <h2>{t("models")}</h2>
        {canManage && (
          <Button variant="outline" onClick={() => setEdit(null)}>
            {t("create")}
          </Button>
        )}
      </div>
      <DataGrid
        items={query.data?.items || []}
        loading={query.isPending}
        error={query.error}
        next={query.data?.has_more}
        onNext={() => setCursor(query.data?.next_cursor || undefined)}
        onRefresh={() => {
          setCursor(undefined);
          void query.refetch();
        }}
        columns={[
          { accessorKey: "provider_model_name", header: t("modelName") },
          { accessorKey: "model_id", header: t("primaryModel") },
          { accessorKey: "test_status", header: t("testStatus") },
          {
            id: "actions",
            header: t("actions"),
            cell: ({ row }) =>
              canManage && (
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => setEdit(row.original)}
                  >
                    {t("edit")}
                  </Button>
                  <Confirm
                    label="testModel"
                    run={async () => {
                      unwrap(
                        await api.POST(
                          "/admin/ai/providers/{provider_id}/models/test",
                          {
                            body: { model_id: row.original.model_id },
                            params: {
                              path: { provider_id: row.original.provider_id },
                              header: csrfHeaders(),
                            },
                          },
                        ),
                      );
                      await query.refetch();
                    }}
                  />
                </div>
              ),
          },
        ]}
      />
      {edit !== undefined && (
        <ModelEditor
          value={edit}
          close={() => {
            setEdit(undefined);
            void query.refetch();
          }}
        />
      )}
    </section>
  );
}
function ModelEditor({
  value,
  close,
}: {
  value: Model | null;
  close: () => void;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      provider_id: value?.provider_id || "",
      provider_model_name: value?.provider_model_name || "",
      context_limit: value?.context_limit || 8192,
      output_limit: value?.output_limit || 1024,
      enabled: value?.enabled || false,
    },
  });
  return (
    <Editor title="models" onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (body) => {
            try {
              if (value)
                unwrap(
                  await api.PATCH("/admin/ai/models/{model_id}", {
                    body,
                    params: {
                      path: { model_id: value.model_id },
                      header: {
                        ...csrfHeaders(),
                        "If-Match": String(value.revision),
                      },
                    },
                  }),
                );
              else
                unwrap(
                  await api.POST("/admin/ai/models", {
                    body,
                    params: { header: csrfHeaders() },
                  }),
                );
              close();
            } catch (e) {
              setError(t(errorKey(e)));
            }
          })}
        >
          <RemoteChoice
            name="provider_id"
            label="aiProviders"
            source="providers"
          />
          <TextField name="provider_model_name" label="modelName" required />
          <TextField name="context_limit" label="contextLimit" type="number" />
          <TextField name="output_limit" label="outputLimit" type="number" />
          <CheckField name="enabled" label="enabled" />
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
function Routing() {
  const { t } = useTranslation();
  const canManage = usePermission("platform.ai.routing.manage");
  const [edit, setEdit] = useState<Profile>();
  const query = useQuery({
    queryKey: ["task-profiles"],
    queryFn: async () => unwrap(await api.GET("/admin/ai/task-profiles")),
  });
  return (
    <>
      <DataGrid
        items={query.data?.items || []}
        loading={query.isPending}
        error={query.error}
        next={false}
        onNext={() => {}}
        onRefresh={() => void query.refetch()}
        columns={[
          { accessorKey: "task_profile", header: t("taskRouting") },
          {
            id: "knowledge",
            header: t("knowledgeRequired"),
            cell: ({ row }) =>
              t(row.original.requires_knowledge_pack ? "yes" : "no"),
          },
          { accessorKey: "primary_model_id", header: t("primaryModel") },
          { accessorKey: "fallback_model_id", header: t("fallbackModel") },
          {
            id: "actions",
            header: t("actions"),
            cell: ({ row }) =>
              canManage && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => setEdit(row.original)}
                >
                  {t("edit")}
                </Button>
              ),
          },
        ]}
      />
      {edit && (
        <ProfileEditor
          value={edit}
          close={() => {
            setEdit(undefined);
            void query.refetch();
          }}
        />
      )}
    </>
  );
}
function ProfileEditor({
  value,
  close,
}: {
  value: Profile;
  close: () => void;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      primary_model_id: value.primary_model_id || "",
      fallback_model_id: value.fallback_model_id || "",
      max_tokens: value.max_tokens,
      timeout_seconds: value.timeout_seconds,
      per_import_budget: value.per_import_budget,
      allowed_data_classes: value.allowed_data_classes.join(","),
    },
  });
  return (
    <Editor title="taskRouting" onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (v) => {
            try {
              unwrap(
                await api.PUT("/admin/ai/task-profiles/{task_profile}", {
                  params: {
                    path: { task_profile: value.task_profile },
                    header: {
                      ...csrfHeaders(),
                      "If-Match": String(value.revision),
                    },
                  },
                  body: {
                    ...v,
                    primary_model_id: v.primary_model_id || null,
                    fallback_model_id: v.fallback_model_id || null,
                    allowed_data_classes: v.allowed_data_classes
                      .split(",")
                      .map((s) => s.trim())
                      .filter(Boolean) as (
                      | "project_evidence"
                      | "canonical_rules"
                      | "approved_knowledge"
                    )[],
                  },
                }),
              );
              close();
            } catch (e) {
              setError(t(errorKey(e)));
            }
          })}
        >
          <p>{value.task_profile}</p>
          <RemoteChoice
            name="primary_model_id"
            label="primaryModel"
            source="models"
          />
          <RemoteChoice
            name="fallback_model_id"
            label="fallbackModel"
            source="models"
          />
          <TextField name="max_tokens" label="maxTokens" type="number" />
          <TextField name="timeout_seconds" label="timeout" type="number" />
          <TextField name="per_import_budget" label="budget" type="number" />
          <TextField name="allowed_data_classes" label="dataClasses" />
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
