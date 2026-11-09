import { UserSecurity } from "./UserSecurity";
import { RemoteChoice } from "./RemoteChoice";
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { FormProvider, useForm, useWatch } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { Link, useParams } from "react-router-dom";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Label } from "@keel/ui/components/label";
import { PageHeader } from "@keel/ui/app-shell";
import { useSession, usePermission } from "../auth/session";
import {
  DataGrid,
  Editor,
  TextField,
  Choice,
  Confirm,
  errorKey,
} from "./common";
type Tenant = components["schemas"]["Tenant"];
type User = components["schemas"]["User"];
type Role = components["schemas"]["Role"];
export function Tenants() {
  const { t } = useTranslation();
  const [cursor, setCursor] = useState<string>();
  const [q, setQ] = useState("");
  const [editing, setEditing] = useState<Tenant | null | undefined>();
  const canManage = usePermission("platform.tenants.manage");
  const query = useQuery({
    queryKey: ["tenants", cursor, q],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/tenants", { params: { query: { cursor, q } } }),
      ),
  });
  return (
    <>
      <PageHeader
        title={t("tenants")}
        action={
          canManage && (
            <Button onClick={() => setEditing(null)}>{t("create")}</Button>
          )
        }
      />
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
            accessorKey: "name",
            header: t("name"),
            cell: ({ row }) => (
              <Link
                className="text-primary"
                to={`/admin/tenants/${row.original.tenant_id}`}
              >
                {row.original.name}
              </Link>
            ),
          },
          { accessorKey: "code", header: t("code") },
          {
            accessorKey: "status",
            header: t("status"),
            cell: ({ row }) => t(row.original.status),
          },
          { accessorKey: "revision", header: t("revision") },
          {
            id: "actions",
            header: t("actions"),
            cell: ({ row }) =>
              canManage && (
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => setEditing(row.original)}
                  >
                    {t("edit")}
                  </Button>
                  <Confirm
                    label={
                      row.original.status === "active" ? "suspend" : "activate"
                    }
                    run={async () => {
                      const params = {
                        path: { tenant_id: row.original.tenant_id },
                        header: csrfHeaders(),
                      };
                      unwrap(
                        await (row.original.status === "active"
                          ? api.POST("/admin/tenants/{tenant_id}/suspend", {
                              params,
                            })
                          : api.POST("/admin/tenants/{tenant_id}/activate", {
                              params,
                            })),
                      );
                      await query.refetch();
                    }}
                  />
                </div>
              ),
          },
        ]}
      />
      {editing !== undefined && (
        <TenantEditor
          tenant={editing}
          close={() => {
            setEditing(undefined);
            void query.refetch();
          }}
        />
      )}
    </>
  );
}
function TenantEditor({
  tenant,
  close,
}: {
  tenant: Tenant | null;
  close: () => void;
}) {
  const { t } = useTranslation();
  const { session } = useSession();
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      name: tenant?.name || "",
      code: tenant?.code || "",
      admin_user_id: session?.user.user_id || "",
    },
  });
  return (
    <Editor title={tenant ? "edit" : "create"} onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (body) => {
            try {
              if (tenant)
                unwrap(
                  await api.PATCH("/admin/tenants/{tenant_id}", {
                    params: {
                      path: { tenant_id: tenant.tenant_id },
                      header: {
                        ...csrfHeaders(),
                        "If-Match": String(tenant.revision),
                      },
                    },
                    body,
                  }),
                );
              else
                unwrap(
                  await api.POST("/admin/tenants", {
                    params: { header: csrfHeaders() },
                    body,
                  }),
                );
              close();
            } catch (e) {
              setError(t(errorKey(e)));
            }
          })}
        >
          <TextField name="name" label="name" required />
          <TextField name="code" label="code" required />
          {!tenant && (
            <RemoteChoice
              name="admin_user_id"
              label="adminUser"
              source="users"
            />
          )}
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
export function ErrorText({ text }: { text: string }) {
  return text ? (
    <p role="alert" className="text-destructive">
      {text}
    </p>
  ) : null;
}
export function Users() {
  const { t } = useTranslation();
  const [cursor, setCursor] = useState<string>();
  const [q, setQ] = useState("");
  const [invite, setInvite] = useState(false);
  const [link, setLink] = useState("");
  const canManage = usePermission("platform.users.manage");
  const query = useQuery({
    queryKey: ["users", cursor, q],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users", { params: { query: { cursor, q } } }),
      ),
  });
  return (
    <>
      <PageHeader
        title={t("users")}
        action={
          canManage && (
            <Button onClick={() => setInvite(true)}>{t("invite")}</Button>
          )
        }
      />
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
            accessorKey: "display_name",
            header: t("displayName"),
            cell: ({ row }) => (
              <Link
                className="text-primary"
                to={`/admin/users/${row.original.user_id}`}
              >
                {row.original.display_name}
              </Link>
            ),
          },
          { accessorKey: "username", header: t("username") },
          { accessorKey: "email", header: t("email") },
          {
            accessorKey: "status",
            header: t("status"),
            cell: ({ row }) => t(row.original.status),
          },
          {
            id: "actions",
            header: t("actions"),
            cell: ({ row }) =>
              canManage && (
                <div className="flex gap-2">
                  <Confirm
                    label={
                      row.original.status === "active"
                        ? "deactivate"
                        : "activate"
                    }
                    disabled={row.original.status === "invited"}
                    run={async () => {
                      const params = {
                        path: { user_id: row.original.user_id },
                        header: csrfHeaders(),
                      };
                      unwrap(
                        await (row.original.status === "active"
                          ? api.POST("/admin/users/{user_id}/deactivate", {
                              params,
                            })
                          : api.POST("/admin/users/{user_id}/activate", {
                              params,
                            })),
                      );
                      await query.refetch();
                    }}
                  />
                  <Confirm
                    label="revokeSessions"
                    run={async () => {
                      unwrap(
                        await api.POST(
                          "/admin/users/{user_id}/sessions/revoke",
                          {
                            params: {
                              path: { user_id: row.original.user_id },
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
      {invite && (
        <InviteEditor
          close={() => setInvite(false)}
          saved={(value) => {
            setLink(value);
            setInvite(false);
            void query.refetch();
          }}
        />
      )}
      {link && (
        <Editor title="invitationOnce" onClose={() => setLink("")}>
          <Input aria-label={t("invitationOnce")} readOnly value={link} />
        </Editor>
      )}
    </>
  );
}
function InviteEditor({
  close,
  saved,
}: {
  close: () => void;
  saved: (link: string) => void;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      username: "",
      display_name: "",
      email: "",
      tenant_id: "",
      role_id: "",
    },
  });
  return (
    <Editor title="invite" onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (values) => {
            try {
              const data = unwrap(
                await api.POST("/admin/users/invitations", {
                  params: { header: csrfHeaders() },
                  body: {
                    ...values,
                    tenant_id: values.tenant_id || null,
                    role_id: values.role_id || null,
                  },
                }),
              );
              saved(data.invitation_url);
            } catch (e) {
              setError(t(errorKey(e)));
            }
          })}
        >
          <TextField name="username" label="username" required />
          <TextField name="display_name" label="displayName" required />
          <TextField name="email" label="email" type="email" required />
          <RemoteChoice name="tenant_id" label="tenants" source="tenants" />
          <RemoteChoice name="role_id" label="roles" source="roles" />
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("invite")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
export function Roles({ tenantId }: { tenantId?: string }) {
  const { t } = useTranslation();
  const [cursor, setCursor] = useState<string>();
  const [editing, setEditing] = useState<Role | null | undefined>();
  const [grant, setGrant] = useState<Role>();
  const platformManage = usePermission("platform.tenants.manage");
  const roleManage = usePermission(
    tenantId ? "tenant.roles.manage" : "platform.roles.manage",
  );
  const canManage = roleManage || (!!tenantId && platformManage);
  const [bindings, setBindings] = useState<Role>();
  const query = useQuery({
    queryKey: ["roles", tenantId, cursor],
    queryFn: async () =>
      unwrap(
        tenantId
          ? await api.GET("/tenants/{tenant_id}/roles", {
              params: { path: { tenant_id: tenantId }, query: { cursor } },
            })
          : await api.GET("/admin/roles", { params: { query: { cursor } } }),
      ),
  });
  return (
    <>
      <PageHeader
        title={t("roles")}
        action={
          canManage && (
            <Button onClick={() => setEditing(null)}>{t("create")}</Button>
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
          { accessorKey: "name", header: t("name") },
          { accessorKey: "scope", header: t("scope") },
          {
            id: "permissions",
            header: t("permissions"),
            cell: ({ row }) => (
              <details>
                <summary>{row.original.permissions.length}</summary>
                <ul className="text-xs">
                  {row.original.permissions.map((p) => (
                    <li key={p}>{p}</li>
                  ))}
                </ul>
              </details>
            ),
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
                    disabled={row.original.protected}
                    onClick={() => setEditing(row.original)}
                  >
                    {t(row.original.protected ? "protectedRole" : "edit")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => setGrant(row.original)}
                  >
                    {t("grantRole")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => setBindings(row.original)}
                  >
                    {t("bindings")}
                  </Button>
                </div>
              ),
          },
        ]}
      />
      {editing !== undefined && (
        <RoleEditor
          role={editing}
          tenantId={tenantId}
          close={() => {
            setEditing(undefined);
            void query.refetch();
          }}
        />
      )}
      {bindings && (
        <RoleBindings
          tenantId={tenantId}
          role={bindings}
          close={() => setBindings(undefined)}
        />
      )}
      {grant && (
        <GrantEditor
          tenantId={tenantId}
          role={grant}
          close={() => setGrant(undefined)}
        />
      )}
    </>
  );
}
function RoleEditor({
  role,
  close,
  tenantId,
}: {
  role: Role | null;
  close: () => void;
  tenantId?: string;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const [selected, setSelected] = useState(role?.permissions || []);
  const form = useForm({
    defaultValues: { name: role?.name || "", scope: role?.scope || "tenant" },
  });
  const catalog = useQuery({
    queryKey: ["permissions", tenantId],
    queryFn: async () =>
      unwrap(
        tenantId
          ? await api.GET("/tenants/{tenant_id}/permissions", {
              params: { path: { tenant_id: tenantId }, query: { limit: 200 } },
            })
          : await api.GET("/admin/permissions", {
              params: { query: { limit: 200 } },
            }),
      ),
  });
  const scope = useWatch({ control: form.control, name: "scope" });
  return (
    <Editor title="roles" onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (values) => {
            try {
              const body = {
                name: values.name,
                scope: values.scope as Role["scope"],
                permissions: selected.filter((code) =>
                  catalog.data?.items.some(
                    (permission) =>
                      permission.code === code &&
                      permission.scope === values.scope,
                  ),
                ),
              };
              if (role)
                unwrap(
                  tenantId
                    ? await api.PATCH("/tenants/{tenant_id}/roles/{role_id}", {
                        params: {
                          path: { tenant_id: tenantId, role_id: role.role_id },
                          header: {
                            ...csrfHeaders(),
                            "If-Match": String(role.revision),
                          },
                        },
                        body,
                      })
                    : await api.PATCH("/admin/roles/{role_id}", {
                        params: {
                          path: { role_id: role.role_id },
                          header: {
                            ...csrfHeaders(),
                            "If-Match": String(role.revision),
                          },
                        },
                        body,
                      }),
                );
              else
                unwrap(
                  tenantId
                    ? await api.POST("/tenants/{tenant_id}/roles", {
                        params: {
                          path: { tenant_id: tenantId },
                          header: csrfHeaders(),
                        },
                        body,
                      })
                    : await api.POST("/admin/roles", {
                        params: { header: csrfHeaders() },
                        body,
                      }),
                );
              close();
            } catch (e) {
              setError(t(errorKey(e)));
            }
          })}
        >
          <TextField name="name" label="name" required />
          <Choice
            name="scope"
            label="scope"
            options={(tenantId
              ? ["tenant"]
              : ["platform", "tenant", "project", "deployment"]
            ).map((value) => ({ value, label: value }))}
          />
          <div className="max-h-60 space-y-2 overflow-y-auto">
            {catalog.data?.items
              .filter((p) => p.scope === scope)
              .map((p) => (
                <Label key={p.code} className="flex gap-2">
                  <Checkbox
                    checked={selected.includes(p.code)}
                    onCheckedChange={(v) =>
                      setSelected((current) =>
                        v === true
                          ? [...current, p.code]
                          : current.filter((c) => c !== p.code),
                      )
                    }
                  />
                  {p.code}
                </Label>
              ))}
          </div>
          <p className="text-xs text-muted-foreground">
            +{" "}
            {selected.filter((p) => !role?.permissions.includes(p)).join(", ")}
            <br />−{" "}
            {role?.permissions.filter((p) => !selected.includes(p)).join(", ")}
          </p>
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
function GrantEditor({
  role,
  close,
  tenantId,
}: {
  role: Role;
  close: () => void;
  tenantId?: string;
}) {
  const { t } = useTranslation();
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      user_id: "",
      tenant_id: tenantId || "",
      project_id: "",
      deployment_id: "",
    },
  });
  return (
    <Editor title="grantRole" onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (values) => {
            try {
              unwrap(
                tenantId
                  ? await api.POST(
                      "/tenants/{tenant_id}/roles/{role_id}/bindings",
                      {
                        params: {
                          path: { tenant_id: tenantId, role_id: role.role_id },
                          header: csrfHeaders(),
                        },
                        body: {
                          user_id: values.user_id,
                          tenant_id: tenantId,
                          project_id: null,
                          deployment_id: null,
                        },
                      },
                    )
                  : await api.POST("/admin/roles/{role_id}/bindings", {
                      params: {
                        path: { role_id: role.role_id },
                        header: csrfHeaders(),
                      },
                      body: {
                        user_id: values.user_id,
                        tenant_id: values.tenant_id || null,
                        project_id: values.project_id || null,
                        deployment_id: values.deployment_id || null,
                      },
                    }),
              );
              close();
            } catch (e) {
              setError(t(errorKey(e)));
            }
          })}
        >
          <p>{role.name}</p>
          <RemoteChoice
            name="user_id"
            label="users"
            source="users"
            tenantId={tenantId}
          />
          {!tenantId && role.scope !== "platform" && (
            <RemoteChoice name="tenant_id" label="tenants" source="tenants" />
          )}
          <ErrorText text={error} />
          {role.scope === "project" || role.scope === "deployment" ? (
            <p>{t("plannedHelp")}</p>
          ) : (
            <Button disabled={form.formState.isSubmitting}>
              {t("confirm")}
            </Button>
          )}
        </form>
      </FormProvider>
    </Editor>
  );
}
export function TenantDetail() {
  const { tenantId = "" } = useParams();
  const { t } = useTranslation();
  const { session } = useSession();
  const [cursor, setCursor] = useState<string>();
  const [add, setAdd] = useState(false);
  const [userId, setUserId] = useState("");
  const query = useQuery({
    queryKey: ["tenant", tenantId],
    queryFn: async () =>
      unwrap(
        await api.GET("/tenants/{tenant_id}", {
          params: { path: { tenant_id: tenantId } },
        }),
      ),
  });
  const members = useQuery({
    queryKey: ["members", tenantId, cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/tenants/{tenant_id}/members", {
          params: { path: { tenant_id: tenantId }, query: { cursor } },
        }),
      ),
  });
  const canManage =
    session?.permissions.includes("platform.tenants.manage") ||
    session?.permissions.includes("tenant.members.manage");
  return (
    <>
      <PageHeader
        title={query.data?.name || t("tenants")}
        description={query.data?.code}
      />
      {query.error && <p role="alert">{t(errorKey(query.error))}</p>}
      <h2 className="mb-4">{t("members")}</h2>
      {canManage && (
        <Button className="mb-4" onClick={() => setAdd(true)}>
          {t("addMember")}
        </Button>
      )}
      <DataGrid
        items={members.data?.items || []}
        loading={members.isPending}
        error={members.error}
        next={members.data?.has_more}
        onNext={() => setCursor(members.data?.next_cursor || undefined)}
        onRefresh={() => {
          setCursor(undefined);
          void members.refetch();
        }}
        columns={[
          { accessorKey: "display_name", header: t("displayName") },
          { accessorKey: "username", header: t("username") },
          {
            id: "roles",
            header: t("roles"),
            cell: ({ row }) => row.original.roles.join(", "),
          },
          {
            id: "actions",
            header: t("actions"),
            cell: ({ row }) =>
              canManage && (
                <Confirm
                  label="removeMember"
                  run={async () => {
                    unwrap(
                      await api.DELETE(
                        "/tenants/{tenant_id}/members/{user_id}",
                        {
                          params: {
                            path: {
                              tenant_id: tenantId,
                              user_id: row.original.user_id,
                            },
                            header: csrfHeaders(),
                          },
                        },
                      ),
                    );
                    await members.refetch();
                  }}
                />
              ),
          },
        ]}
      />
      {add && (
        <Editor title="addMember" onClose={() => setAdd(false)}>
          <Label htmlFor="member-id">{t("userId")}</Label>
          <Input
            id="member-id"
            value={userId}
            onChange={(e) => setUserId(e.target.value)}
          />
          <Confirm
            label="addMember"
            run={async () => {
              unwrap(
                await api.POST("/tenants/{tenant_id}/members", {
                  params: {
                    path: { tenant_id: tenantId },
                    header: csrfHeaders(),
                  },
                  body: {
                    user_id: userId,
                    tenant_id: tenantId,
                    project_id: null,
                    deployment_id: null,
                  },
                }),
              );
              setAdd(false);
              await members.refetch();
            }}
          />
        </Editor>
      )}
      {(session?.permissions.includes("tenant.roles.read") ||
        session?.permissions.includes("platform.tenants.manage")) && (
        <Roles tenantId={tenantId} />
      )}
      {(session?.permissions.includes("tenant.ai.policy.read") ||
        session?.permissions.includes("platform.tenants.manage")) && (
        <TenantPolicy tenantId={tenantId} />
      )}
    </>
  );
}
function TenantPolicy({ tenantId }: { tenantId: string }) {
  const { t } = useTranslation();
  const tenantManage = usePermission("tenant.ai.policy.manage");
  const platformManage = usePermission("platform.tenants.manage");
  const canManage = tenantManage || platformManage;
  const query = useQuery({
    queryKey: ["ai-policy", tenantId],
    queryFn: async () =>
      unwrap(
        await api.GET("/tenants/{tenant_id}/ai-policy", {
          params: { path: { tenant_id: tenantId } },
        }),
      ),
  });
  const [edit, setEdit] = useState(false);
  return (
    <section className="mt-6 rounded-lg border bg-surface p-5">
      <h2>{t("aiPolicy")}</h2>
      {query.data && (
        <>
          <p className="my-3">
            {t(query.data.ai_processing_enabled ? "enabled" : "aiUnavailable")}
          </p>
          {canManage && (
            <Button variant="outline" onClick={() => setEdit(true)}>
              {t("edit")}
            </Button>
          )}
        </>
      )}
      {query.error && <p role="alert">{t(errorKey(query.error))}</p>}
      {edit && query.data && (
        <PolicyEditor
          value={query.data}
          close={() => {
            setEdit(false);
            void query.refetch();
          }}
        />
      )}
    </section>
  );
}
function PolicyEditor({
  value,
  close,
}: {
  value: components["schemas"]["AIPolicy"];
  close: () => void;
}) {
  const { t } = useTranslation();
  const { session } = useSession();
  const canEnable =
    session?.tenant_id === value.tenant_id &&
    session.permissions.includes("tenant.ai.policy.manage");
  const [error, setError] = useState("");
  const form = useForm({
    defaultValues: {
      ai_processing_enabled: value.ai_processing_enabled,
      allowed_data_classes: value.allowed_data_classes.join(","),
      per_import_budget: value.per_import_budget,
    },
  });
  return (
    <Editor title="aiPolicy" onClose={close}>
      <FormProvider {...form}>
        <form
          className="space-y-4"
          onSubmit={form.handleSubmit(async (v) => {
            try {
              unwrap(
                await api.PUT("/tenants/{tenant_id}/ai-policy", {
                  params: {
                    path: { tenant_id: value.tenant_id },
                    header: {
                      ...csrfHeaders(),
                      "If-Match": String(value.revision),
                    },
                  },
                  body: {
                    ...v,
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
          <Label className="flex gap-2">
            <Checkbox
              defaultChecked={value.ai_processing_enabled}
              disabled={!canEnable && !value.ai_processing_enabled}
              onCheckedChange={(v) =>
                form.setValue("ai_processing_enabled", v === true)
              }
            />
            {t("aiConsent")}
          </Label>
          <TextField name="allowed_data_classes" label="dataClasses" />
          <TextField name="per_import_budget" label="budget" type="number" />
          <ErrorText text={error} />
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        </form>
      </FormProvider>
    </Editor>
  );
}
export function UserDetail() {
  const { userId = "" } = useParams();
  const { t } = useTranslation();
  const query = useQuery({
    queryKey: ["user", userId],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}", {
          params: { path: { user_id: userId } },
        }),
      ),
  });
  return (
    <>
      <PageHeader title={query.data?.display_name || t("users")} />
      {query.data && <UserProfile user={query.data} />}
      <IdentityLinks userId={userId} />
      <UserSecurity userId={userId} />
    </>
  );
}
function UserProfile({ user }: { user: User }) {
  const { t } = useTranslation();
  const canManage = usePermission("platform.users.manage");
  const [error, setError] = useState("");
  const client = useQueryClient();
  const form = useForm({
    defaultValues: { display_name: user.display_name, email: user.email },
  });
  return (
    <FormProvider {...form}>
      <form
        className="max-w-lg space-y-4 rounded-lg border bg-surface p-5"
        onSubmit={form.handleSubmit(async (body) => {
          try {
            unwrap(
              await api.PATCH("/admin/users/{user_id}", {
                params: {
                  path: { user_id: user.user_id },
                  header: {
                    ...csrfHeaders(),
                    "If-Match": String(user.revision),
                  },
                },
                body,
              }),
            );
            await client.invalidateQueries({
              queryKey: ["user", user.user_id],
            });
            setError("");
          } catch (e) {
            setError(t(errorKey(e)));
          }
        })}
      >
        <TextField name="display_name" label="displayName" />
        <TextField name="email" label="email" type="email" />
        <ErrorText text={error} />
        {canManage && (
          <Button disabled={form.formState.isSubmitting}>{t("save")}</Button>
        )}
      </form>
    </FormProvider>
  );
}
function IdentityLinks({ userId }: { userId: string }) {
  const { t } = useTranslation();
  const canManage = usePermission("platform.users.manage");
  const [cursor, setCursor] = useState<string>();
  const [provider, setProvider] = useState("");
  const [subject, setSubject] = useState("");
  const query = useQuery({
    queryKey: ["identities", userId, cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}/identities", {
          params: { path: { user_id: userId }, query: { cursor } },
        }),
      ),
  });
  return (
    <section className="mt-6">
      <h2>{t("authProviders")}</h2>
      {canManage && (
        <div className="my-4 flex gap-2">
          <Input
            aria-label={t("providerId")}
            placeholder={t("providerId")}
            value={provider}
            onChange={(e) => setProvider(e.target.value)}
          />
          <Input
            aria-label={t("oidcSubject")}
            placeholder={t("oidcSubject")}
            value={subject}
            onChange={(e) => setSubject(e.target.value)}
          />
          <Confirm
            label="linkIdentity"
            run={async () => {
              unwrap(
                await api.POST("/admin/users/{user_id}/identities/link", {
                  params: { path: { user_id: userId }, header: csrfHeaders() },
                  body: { provider_id: provider, subject },
                }),
              );
              await query.refetch();
            }}
          />
        </div>
      )}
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
          { accessorKey: "provider_id", header: t("providerId") },
          { accessorKey: "subject", header: t("oidcSubject") },
          {
            id: "remove",
            header: t("actions"),
            cell: ({ row }) =>
              canManage && (
                <Confirm
                  label="unlinkIdentity"
                  run={async () => {
                    unwrap(
                      await api.DELETE(
                        "/admin/users/{user_id}/identities/{identity_id}",
                        {
                          params: {
                            path: {
                              user_id: userId,
                              identity_id: row.original.identity_id,
                            },
                            header: csrfHeaders(),
                          },
                        },
                      ),
                    );
                    await query.refetch();
                  }}
                />
              ),
          },
        ]}
      />
    </section>
  );
}

function RoleBindings({
  role,
  tenantId,
  close,
}: {
  role: Role;
  tenantId?: string;
  close: () => void;
}) {
  const { t } = useTranslation();
  const [cursor, setCursor] = useState<string>();
  const query = useQuery({
    queryKey: ["bindings", role.role_id, tenantId, cursor],
    queryFn: async () =>
      unwrap(
        tenantId
          ? await api.GET("/tenants/{tenant_id}/roles/{role_id}/bindings", {
              params: {
                path: { tenant_id: tenantId, role_id: role.role_id },
                query: { cursor },
              },
            })
          : await api.GET("/admin/roles/{role_id}/bindings", {
              params: { path: { role_id: role.role_id }, query: { cursor } },
            }),
      ),
  });
  return (
    <Editor title="bindings" onClose={close}>
      <p>{role.name}</p>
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
          { accessorKey: "user_id", header: t("userId") },
          { accessorKey: "tenant_id", header: t("tenants") },
          {
            id: "actions",
            header: t("actions"),
            cell: ({ row }) => (
              <Confirm
                label="revokeRole"
                run={async () => {
                  unwrap(
                    tenantId
                      ? await api.DELETE(
                          "/tenants/{tenant_id}/roles/{role_id}/bindings/{binding_id}",
                          {
                            params: {
                              path: {
                                tenant_id: tenantId,
                                role_id: role.role_id,
                                binding_id: row.original.binding_id,
                              },
                              header: csrfHeaders(),
                            },
                          },
                        )
                      : await api.DELETE(
                          "/admin/roles/{role_id}/bindings/{binding_id}",
                          {
                            params: {
                              path: {
                                role_id: role.role_id,
                                binding_id: row.original.binding_id,
                              },
                              header: csrfHeaders(),
                            },
                          },
                        ),
                  );
                  await query.refetch();
                }}
              />
            ),
          },
        ]}
      />
    </Editor>
  );
}
