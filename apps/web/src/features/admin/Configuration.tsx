import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useForm, FormProvider } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  DataGrid,
  Editor,
  TextField,
  CheckField,
  Choice,
  Confirm,
  errorKey,
} from "./common";
import { usePermission } from "../auth/session";
import { ErrorText } from "./Identity";
export function Settings() {
  const { t } = useTranslation();
  const query = useQuery({
    queryKey: ["settings"],
    queryFn: async () => unwrap(await api.GET("/admin/settings")),
  });
  return (
    <>
      <PageHeader title={t("settings")} />
      {query.data && (
        <SettingsForm
          key={query.data.revision}
          value={query.data}
          saved={() => void query.refetch()}
        />
      )}
      <ErrorText text={query.error ? t(errorKey(query.error)) : ""} />
    </>
  );
}
function SettingsForm({
  value,
  saved,
}: {
  value: components["schemas"]["Settings"];
  saved: () => void;
}) {
  const { t } = useTranslation();
  const canManage = usePermission("platform.settings.manage");
  const form = useForm({ defaultValues: value });
  const [error, setError] = useState("");
  return (
    <FormProvider {...form}>
      <form
        className="grid max-w-3xl grid-cols-2 gap-4 rounded-lg border bg-surface p-5"
        onSubmit={form.handleSubmit(async (body) => {
          try {
            unwrap(
              await api.PATCH("/admin/settings", {
                body,
                params: {
                  header: {
                    ...csrfHeaders(),
                    "If-Match": String(value.revision),
                  },
                },
              }),
            );
            saved();
          } catch (e) {
            setError(t(errorKey(e)));
          }
        })}
      >
        <TextField name="platform_name" label="platformName" required />
        <Choice
          name="default_locale"
          label="locale"
          options={[
            { value: "zh-CN", label: "简体中文" },
            { value: "en-US", label: "English" },
          ]}
        />
        <Choice
          name="timezone"
          label="timezone"
          options={[{ value: "UTC", label: "UTC" }]}
        />
        <TextField name="session_hours" label="sessionHours" type="number" />
        <TextField name="upload_max_bytes" label="maxBytes" type="number" />
        <TextField name="audit_retention_reference" label="auditRetention" />
        <TextField name="log_retention_reference" label="logRetention" />
        <TextField name="maintenance_message" label="maintenanceMessage" />
        <ErrorText text={error} />
        {canManage && (
          <div className="col-span-2 flex gap-2">
            <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
            <Button
              variant="outline"
              type="button"
              onClick={() => form.reset(value)}
            >
              {t("cancel")}
            </Button>
          </div>
        )}
      </form>
    </FormProvider>
  );
}
export function Storage() {
  const { t } = useTranslation();
  const canManage = usePermission("platform.storage.manage");
  const query = useQuery({
    queryKey: ["storage"],
    queryFn: async () => unwrap(await api.GET("/admin/storage")),
  });
  const [edit, setEdit] = useState(false);
  return (
    <>
      <PageHeader
        title={t("objectStorage")}
        action={
          canManage && (
            <div className="flex gap-2">
              <Button onClick={() => setEdit(true)}>{t("edit")}</Button>
              <Confirm
                label="test"
                run={async () =>
                  unwrap(
                    await api.POST("/admin/storage/test", {
                      params: { header: csrfHeaders() },
                    }),
                  )
                }
              />
            </div>
          )
        }
      />
      {query.data && (
        <dl className="grid grid-cols-2 gap-4 rounded-lg border bg-surface p-5">
          {(
            ["endpoint", "bucket", "region", "path_style", "max_bytes"] as const
          ).map((key) => (
            <div key={key}>
              <dt className="text-muted-foreground">
                {t(
                  {
                    path_style: "pathStyle",
                    max_bytes: "maxBytes",
                    endpoint: "endpoint",
                    bucket: "bucket",
                    region: "region",
                  }[key],
                )}
              </dt>
              <dd className="mt-1 font-mono">{String(query.data[key])}</dd>
            </div>
          ))}
          <p>{t("credentialsConfigured")}</p>
        </dl>
      )}
      <ErrorText text={query.error ? t(errorKey(query.error)) : ""} />
      {edit && (
        <StorageEditor
          value={query.data}
          close={() => {
            setEdit(false);
            void query.refetch();
          }}
        />
      )}
    </>
  );
}
function StorageEditor({
  value,
  close,
}: {
  value: components["schemas"]["StorageConfig"] | undefined;
  close: () => void;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      endpoint: value?.endpoint || "",
      bucket: value?.bucket || "",
      region: value?.region || "us-east-1",
      path_style: value?.path_style ?? true,
      max_bytes: value?.max_bytes || 67108864,
      access_key: "",
      secret_key: "",
    },
  });
  return (
    <Editor title="objectStorage" onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (body) => {
            try {
              unwrap(
                await api.PUT("/admin/storage/config", {
                  body,
                  params: {
                    header: {
                      ...csrfHeaders(),
                      "If-Match": String(value?.revision || 1),
                    },
                  },
                }),
              );
              close();
            } catch (e) {
              setError(t(errorKey(e)));
            }
          })}
        >
          <TextField name="endpoint" label="endpoint" required />
          <TextField name="region" label="region" required />
          <TextField name="bucket" label="bucket" required />
          <CheckField name="path_style" label="pathStyle" />
          <TextField name="max_bytes" label="maxBytes" type="number" />
          <TextField name="access_key" label="accessKey" type="password" />
          <TextField name="secret_key" label="secretKey" type="password" />
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
export function OIDCProviders() {
  const { t } = useTranslation();
  const canManage = usePermission("platform.auth.providers.manage");
  const [cursor, setCursor] = useState<string>();
  const [edit, setEdit] = useState<
    components["schemas"]["OIDCProvider"] | null | undefined
  >();
  const query = useQuery({
    queryKey: ["oidc", cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/auth/providers", {
          params: { query: { cursor } },
        }),
      ),
  });
  return (
    <>
      <PageHeader
        title={t("authProviders")}
        action={
          canManage && (
            <Button onClick={() => setEdit(null)}>{t("create")}</Button>
          )
        }
      />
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
          { accessorKey: "issuer_url", header: t("issuer") },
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
                          "/admin/auth/providers/{provider_id}/test",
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
                              "/admin/auth/providers/{provider_id}/disable",
                              { params },
                            )
                          : api.POST(
                              "/admin/auth/providers/{provider_id}/enable",
                              { params },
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
        <OIDCEditor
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
function OIDCEditor({
  value,
  close,
}: {
  value: components["schemas"]["OIDCProvider"] | null;
  close: () => void;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      display_name: value?.display_name || "",
      issuer_url: value?.issuer_url || "",
      client_id: value?.client_id || "",
      client_secret: "",
      allowed_tenants: value?.allowed_tenants.join(",") || "",
    },
  });
  return (
    <Editor title="authProviders" onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (v) => {
            try {
              const body = {
                ...v,
                allowed_tenants: v.allowed_tenants
                  .split(",")
                  .map((s) => s.trim())
                  .filter(Boolean),
              };
              if (value)
                unwrap(
                  await api.PATCH("/admin/auth/providers/{provider_id}", {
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
                  await api.POST("/admin/auth/providers", {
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
          <TextField name="issuer_url" label="issuer" required />
          <TextField name="client_id" label="clientId" required />
          <TextField
            name="client_secret"
            label="clientSecret"
            type="password"
          />
          <TextField name="allowed_tenants" label="allowedTenants" />
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
export function Audit({ actorId }: { actorId?: string } = {}) {
  const { t } = useTranslation();
  const [q, setQ] = useState("");
  const [filters, setFilters] = useState<Record<string, string>>({
    actor_user_id: actorId || "",
  });
  const filterForm = useForm({
    defaultValues: {
      actor_user_id: actorId || "",
      tenant_id: "",
      action: "",
      outcome: "",
      target_type: "",
      target_id: "",
      request_id: "",
      from: "",
      to: "",
    },
  });
  const [cursor, setCursor] = useState<string>();
  const [detail, setDetail] = useState<components["schemas"]["AuditEvent"]>();
  const query = useQuery({
    queryKey: ["audit", q, cursor, filters],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/audit-events", {
          params: { query: { q, cursor, ...filters } },
        }),
      ),
  });
  return (
    <>
      {actorId ? <h2>{t("audit")}</h2> : <PageHeader title={t("audit")} />}
      <Input
        className="mb-4 max-w-sm"
        aria-label={t("search")}
        placeholder={t("search")}
        value={q}
        onChange={(e) => {
          setQ(e.target.value);
          setCursor(undefined);
        }}
      />
      <details className="my-4">
        <summary>{t("filters")}</summary>
        <FormProvider {...filterForm}>
          <form
            className="grid grid-cols-2 gap-3 p-3"
            onSubmit={filterForm.handleSubmit((values) => {
              setFilters(values);
              setCursor(undefined);
            })}
          >
            {(
              [
                ["actor_user_id", "actor"],
                ["tenant_id", "tenantId"],
                ["action", "action"],
                ["outcome", "outcome"],
                ["target_type", "target"],
                ["target_id", "targetId"],
                ["request_id", "request"],
                ["from", "fromUTC"],
                ["to", "toUTC"],
              ] as const
            ).map(([name, label]) => (
              <TextField key={name} name={name} label={label} />
            ))}
            <Button>{t("search")}</Button>
          </form>
        </FormProvider>
      </details>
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
          {
            accessorKey: "occurred_at",
            header: t("createdAt"),
            cell: ({ row }) =>
              new Date(row.original.occurred_at).toLocaleString(),
          },
          { accessorKey: "action", header: t("action") },
          { accessorKey: "target_type", header: t("target") },
          { accessorKey: "scope", header: t("scope") },
          { accessorKey: "outcome", header: t("outcome") },
          {
            id: "detail",
            header: t("details"),
            cell: ({ row }) => (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => setDetail(row.original)}
              >
                {t("view")}
              </Button>
            ),
          },
        ]}
      />
      {detail && (
        <Editor title="details" onClose={() => setDetail(undefined)}>
          <dl className="space-y-3">
            <dt>{t("actor")}</dt>
            <dd className="font-mono text-xs">{detail.actor_user_id}</dd>
            <dt>{t("target")}</dt>
            <dd className="font-mono text-xs">{detail.target_id}</dd>
            <dt>{t("request")}</dt>
            <dd className="font-mono text-xs">{detail.request_id}</dd>
          </dl>
          <pre className="overflow-auto text-xs">
            {JSON.stringify(
              { before: detail.before_summary, after: detail.after_summary },
              null,
              2,
            )}
          </pre>
        </Editor>
      )}
    </>
  );
}
export function Logs() {
  const { t } = useTranslation();
  const [q, setQ] = useState("");
  const [cursor, setCursor] = useState<string>();
  const query = useQuery({
    queryKey: ["logs", q, cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/platform-logs", {
          params: { query: { q, cursor } },
        }),
      ),
    retry: false,
  });
  return (
    <>
      <PageHeader title={t("platformLogs")} />
      <Input
        className="mb-4 max-w-sm"
        aria-label={t("request")}
        placeholder={t("request")}
        value={q}
        onChange={(e) => {
          setQ(e.target.value);
          setCursor(undefined);
        }}
      />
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
          {
            accessorKey: "timestamp",
            header: t("createdAt"),
            cell: ({ row }) =>
              new Date(row.original.timestamp).toLocaleString(),
          },
          { accessorKey: "severity", header: t("severity") },
          { accessorKey: "message", header: t("message") },
          {
            accessorKey: "request_id",
            header: t("request"),
            cell: ({ row }) => (
              <span className="font-mono text-xs">
                {row.original.request_id}
              </span>
            ),
          },
          { accessorKey: "trace_id", header: "Trace ID" },
        ]}
      />
    </>
  );
}
