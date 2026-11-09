import { useState } from "react";
import {
  Link,
  useNavigate,
  useParams,
  useSearchParams,
} from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { Plus, ArrowLeft, ShieldCheck } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Badge } from "@keel/ui/components/badge";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { useCan } from "../auth/session";
import {
  Collection,
  useList,
  DateValue,
  RowMenu,
  Field,
  Section,
  SaveBar,
  ErrorNotice,
  useSave,
  Confirm,
} from "./common";
import { Choice } from "./Choice";
type Role = components["schemas"]["Role"];
type Binding = components["schemas"]["Binding"];
function roleName(role: Role, t: (key: string) => string) {
  return /^UI role /i.test(role.name) ? t("p1.unclassified") : role.name;
}
export function Roles({ tenant }: { tenant?: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const filter = useList();
  const navigate = useNavigate();
  const prefix = tenant ? `/admin/tenants/${tenant}/roles` : "/admin/roles";
  const query = useQuery({
    queryKey: ["admin", "roles", tenant, filter.q, filter.cursor],
    queryFn: async () =>
      tenant
        ? unwrap(
            await api.GET("/tenants/{tenant_id}/roles", {
              params: {
                path: { tenant_id: tenant },
                query: { q: filter.q, cursor: filter.cursor },
              },
            }),
          )
        : unwrap(
            await api.GET("/admin/roles", {
              params: { query: { q: filter.q, cursor: filter.cursor } },
            }),
          ),
  });
  return (
    <>
      <PageHeader
        title={t("p1.roles")}
        description={t("p1.rolesHelp")}
        action={
          can(tenant ? "tenant.roles.manage" : "platform.roles.manage") && (
            <Button asChild>
              <Link to={prefix + "/new"}>
                <Plus />
                {t("p1.create")}
              </Link>
            </Button>
          )
        }
      />
      <Tabs defaultValue="definitions">
        <TabsList className="mb-5">
          <TabsTrigger value="definitions">
            {t("p1.roleDefinitions")}
          </TabsTrigger>
          <TabsTrigger value="permissions">{t("p1.permissions")}</TabsTrigger>
        </TabsList>
        <TabsContent value="definitions">
          <Collection
            query={query}
            filter={filter}
            columns={[
              {
                header: t("p1.roleName"),
                cell: ({ row }) => (
                  <Link
                    to={prefix + "/" + row.original.role_id}
                    className="flex items-center gap-3 font-medium hover:text-primary"
                  >
                    <ShieldCheck className="size-4 text-muted-foreground" />
                    {roleName(row.original, t)}
                  </Link>
                ),
              },
              {
                header: t("p1.description"),
                cell: ({ row }) => (
                  <span className="block max-w-sm truncate text-muted-foreground">
                    {row.original.description || "—"}
                  </span>
                ),
              },
              {
                header: t("p1.scope"),
                cell: ({ row }) => t("p1." + row.original.scope),
              },
              {
                header: t("p1.status"),
                cell: ({ row }) => (
                  <Badge variant="secondary">
                    {t(row.original.protected ? "p1.builtIn" : "p1.custom")}
                  </Badge>
                ),
              },
              {
                header: t("p1.permissionSummary"),
                accessorKey: "permissions",
                cell: ({ row }) => row.original.permissions.length,
              },
              { header: t("p1.bindings"), accessorKey: "binding_count" },
              {
                id: "actions",
                cell: ({ row }) => (
                  <RowMenu
                    items={[
                      {
                        label: t("p1.details"),
                        onSelect: () =>
                          navigate(prefix + "/" + row.original.role_id),
                      },
                      {
                        label: t("p1.clone"),
                        disabled: !can(
                          tenant
                            ? "tenant.roles.manage"
                            : "platform.roles.manage",
                        ),
                        onSelect: () =>
                          navigate(
                            prefix + "/new?clone=" + row.original.role_id,
                          ),
                      },
                    ]}
                  />
                ),
              },
            ]}
          />
        </TabsContent>
        <TabsContent value="permissions">
          <PermissionCatalog tenant={tenant} />
        </TabsContent>
      </Tabs>
    </>
  );
}
export function PermissionCatalog({ tenant }: { tenant?: string }) {
  const { t } = useTranslation();
  const filter = useList();
  const query = useQuery({
    queryKey: ["admin", "permissions", tenant, filter.q, filter.cursor],
    queryFn: async () =>
      tenant
        ? unwrap(
            await api.GET("/tenants/{tenant_id}/permissions", {
              params: {
                path: { tenant_id: tenant },
                query: { q: filter.q, cursor: filter.cursor, limit: 200 },
              },
            }),
          )
        : unwrap(
            await api.GET("/admin/permissions", {
              params: {
                query: { q: filter.q, cursor: filter.cursor, limit: 200 },
              },
            }),
          ),
  });
  return (
    <Collection
      query={query}
      filter={filter}
      columns={[
        {
          header: t("p1.permissionSummary"),
          cell: ({ row }) => <PermissionLabel code={row.original.code} />,
        },
        {
          header: t("p1.scope"),
          cell: ({ row }) => t("p1." + row.original.scope),
        },
      ]}
    />
  );
}
export function PermissionLabel({ code }: { code: string }) {
  const { t } = useTranslation();
  const parts = code.split(".");
  if (code === "project.create")
    return (
      <span>
        <span className="block text-sm">{t("p2.create")}</span>
        <code className="mt-1 block text-xs text-muted-foreground">{code}</code>
      </span>
    );
  const domains: Record<string, string> = {
    tenants: "tenants",
    users: "users",
    roles: "roles",
    members: "members",
    settings: "settings",
    permissions: "permissions",
    audit: "audit",
    logs: "logs",
    storage: "storage",
    auth: "sso",
    ai: "providers",
  };
  const actions: Record<string, string> = {
    read: "readOnly",
    manage: "edit",
    publish: "publish",
  };
  return (
    <span>
      <span className="block text-sm">
        {t("p1." + (domains[parts[1]] || "scope"))} ·{" "}
        {t("p1." + (actions[parts.at(-1)!] || "actions"))}
      </span>
      <code className="mt-1 block text-xs text-muted-foreground">{code}</code>
    </span>
  );
}
export function RoleEditor() {
  const { roleId, tenantId } = useParams();
  const [params] = useSearchParams();
  const clone = params.get("clone");
  const source = roleId === "new" ? clone : roleId;
  const query = useQuery({
    queryKey: ["admin", "role", tenantId, source],
    enabled: !!source,
    queryFn: async () =>
      tenantId
        ? unwrap(
            await api.GET("/tenants/{tenant_id}/roles/{role_id}", {
              params: { path: { tenant_id: tenantId, role_id: source! } },
            }),
          )
        : unwrap(
            await api.GET("/admin/roles/{role_id}", {
              params: { path: { role_id: source! } },
            }),
          ),
  });
  if (source && query.isPending) return <Skeleton className="h-96" />;
  if (query.isError) return <ErrorNotice error={query.error} />;
  return (
    <RoleForm
      key={source + "-" + query.data?.revision}
      tenant={tenantId}
      current={query.data}
      create={roleId === "new"}
    />
  );
}
function RoleForm({
  tenant,
  current,
  create,
}: {
  tenant?: string;
  current?: Role;
  create: boolean;
}) {
  const { t } = useTranslation();
  const can = useCan();
  const navigate = useNavigate();
  const prefix = tenant ? `/admin/tenants/${tenant}` : "/admin/roles";
  const scope = current?.scope || (tenant ? "tenant" : "platform");
  const editable =
    can(tenant ? "tenant.roles.manage" : "platform.roles.manage") &&
    (create || !current?.protected);
  const form = useForm({
    defaultValues: {
      name: create ? "" : current?.name || "",
      description: current?.description || "",
    },
  });
  const [selected, setSelected] = useState(current?.permissions || []);
  const permissions = useQuery({
    queryKey: ["admin", "role-permissions", tenant],
    queryFn: async () =>
      tenant
        ? unwrap(
            await api.GET("/tenants/{tenant_id}/permissions", {
              params: { path: { tenant_id: tenant }, query: { limit: 200 } },
            }),
          )
        : unwrap(
            await api.GET("/admin/permissions", {
              params: { query: { limit: 200 } },
            }),
          ),
  });
  const groups = (permissions.data?.items || [])
    .filter((x) =>
      current?.protected && !create
        ? selected.includes(x.code)
        : x.scope === scope,
    )
    .reduce<Record<string, components["schemas"]["Permission"][]>>((all, x) => {
      const group = x.code.split(".").slice(0, 2).join(".");
      (all[group] ||= []).push(x);
      return all;
    }, {});
  const mutation = useSave(
    async (v: { name: string; description: string }) => {
      const body = { ...v, scope, permissions: selected };
      const header = {
        ...csrfHeaders(),
        "If-Match": String(current?.revision || 1),
      };
      if (tenant)
        return create
          ? unwrap(
              await api.POST("/tenants/{tenant_id}/roles", {
                params: { path: { tenant_id: tenant }, header },
                body,
              }),
            )
          : unwrap(
              await api.PATCH("/tenants/{tenant_id}/roles/{role_id}", {
                params: {
                  path: { tenant_id: tenant, role_id: current!.role_id },
                  header,
                },
                body,
              }),
            );
      return create
        ? unwrap(await api.POST("/admin/roles", { params: { header }, body }))
        : unwrap(
            await api.PATCH("/admin/roles/{role_id}", {
              params: { path: { role_id: current!.role_id }, header },
              body,
            }),
          );
    },
    () => navigate(prefix),
  );
  const added = selected.filter((x) => !current?.permissions.includes(x));
  const removed = (current?.permissions || []).filter(
    (x) => !selected.includes(x),
  );
  return (
    <>
      <Button variant="ghost" asChild className="mb-4 -ml-2">
        <Link to={prefix}>
          <ArrowLeft />
          {t("p1.back")}
        </Link>
      </Button>
      <PageHeader
        title={
          create
            ? t("p1.create")
            : current
              ? roleName(current, t)
              : t("p1.roles")
        }
        description={t("p1.rolesHelp")}
        action={
          current?.protected && !create ? (
            <Badge variant="secondary">{t("p1.builtIn")}</Badge>
          ) : undefined
        }
      />
      <form
        className="rounded-xl border bg-surface px-6 md:px-8"
        onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
      >
        <fieldset disabled={!editable || mutation.isPending}>
          <Section
            title={t("p1.roleDefinitions")}
            description={
              current?.protected && !create
                ? t("p1.protectedRole")
                : t("p1.permissionsHelp")
            }
          >
            <Field label={t("p1.roleName")}>
              <Input required maxLength={120} {...form.register("name")} />
            </Field>
            <Field label={t("p1.roleDescription")}>
              <Textarea {...form.register("description")} />
            </Field>
            <Field label={t("p1.scope")}>
              <Input readOnly value={t("p1." + scope)} />
            </Field>
          </Section>
          <Section title={t("p1.permissionSummary")}>
            <ErrorNotice error={permissions.error} />
            {permissions.isPending && <Skeleton className="h-32" />}
            {Object.entries(groups).map(([name, items]) => (
              <div key={name} className="rounded-lg border">
                <h3 className="border-b bg-muted/30 px-4 py-3 text-xs font-medium">
                  {name}
                </h3>
                <div className="grid gap-4 p-4 sm:grid-cols-2">
                  {items?.map((p) => (
                    <label key={p.code} className="flex items-start gap-3">
                      <Checkbox
                        className="mt-1"
                        checked={selected.includes(p.code)}
                        onCheckedChange={(v) =>
                          setSelected((x) =>
                            v === true
                              ? [...x, p.code]
                              : x.filter((k) => k !== p.code),
                          )
                        }
                      />
                      <PermissionLabel code={p.code} />
                    </label>
                  ))}
                </div>
              </div>
            ))}
          </Section>
          {editable && added.length + removed.length > 0 && (
            <Section title={t("p1.permissionChanges")}>
              <p className="text-sm">
                {t("p1.added")}: {added.length} · {t("p1.removed")}:{" "}
                {removed.length}
              </p>
              <div className="space-y-2 text-xs">
                {added.map((x) => (
                  <p key={x} className="text-success">
                    + {x}
                  </p>
                ))}
                {removed.map((x) => (
                  <p key={x} className="text-destructive">
                    − {x}
                  </p>
                ))}
              </div>
            </Section>
          )}
          <ErrorNotice error={mutation.error} />
          {editable && (
            <SaveBar
              pending={mutation.isPending}
              dirty={
                create ||
                form.formState.isDirty ||
                added.length + removed.length > 0
              }
              onCancel={() => navigate(prefix)}
            />
          )}
        </fieldset>
      </form>
    </>
  );
}
export function MemberAccess({
  userId,
  userName,
  tenant,
}: {
  userId: string;
  userName: string;
  tenant?: string;
}) {
  const { t } = useTranslation();
  const can = useCan();
  const filter = useList();
  const [grant, setGrant] = useState(false);
  const [role, setRole] = useState({ id: "", name: "" });
  const [remove, setRemove] = useState<Binding>();
  const query = useQuery({
    queryKey: ["admin", "user-bindings", userId, tenant, filter.cursor],
    queryFn: async () =>
      tenant
        ? unwrap(
            await api.GET(
              "/tenants/{tenant_id}/members/{user_id}/role-bindings",
              {
                params: {
                  path: { tenant_id: tenant, user_id: userId },
                  query: { cursor: filter.cursor },
                },
              },
            ),
          )
        : unwrap(
            await api.GET("/admin/users/{user_id}/role-bindings", {
              params: {
                path: { user_id: userId },
                query: { cursor: filter.cursor },
              },
            }),
          ),
  });
  const assign = useSave(
    async () => {
      const body = {
        user_id: userId,
        tenant_id: tenant || null,
        project_id: null,
        deployment_id: null,
      };
      return tenant
        ? unwrap(
            await api.POST("/tenants/{tenant_id}/roles/{role_id}/bindings", {
              params: {
                path: { tenant_id: tenant, role_id: role.id },
                header: csrfHeaders(),
              },
              body,
            }),
          )
        : unwrap(
            await api.POST("/admin/roles/{role_id}/bindings", {
              params: { path: { role_id: role.id }, header: csrfHeaders() },
              body,
            }),
          );
    },
    () => {
      setGrant(false);
      setRole({ id: "", name: "" });
    },
  );
  const revoke = useSave(
    async () => {
      if (!remove) return;
      return tenant
        ? unwrap(
            await api.DELETE(
              "/tenants/{tenant_id}/roles/{role_id}/bindings/{binding_id}",
              {
                params: {
                  path: {
                    tenant_id: tenant,
                    role_id: remove.role_id,
                    binding_id: remove.binding_id,
                  },
                  header: csrfHeaders(),
                },
              },
            ),
          )
        : unwrap(
            await api.DELETE("/admin/roles/{role_id}/bindings/{binding_id}", {
              params: {
                path: {
                  role_id: remove.role_id,
                  binding_id: remove.binding_id,
                },
                header: csrfHeaders(),
              },
            }),
          );
    },
    () => setRemove(undefined),
  );
  return (
    <>
      <div className="mb-5 flex items-center justify-between gap-4">
        <div>
          <h2>{userName}</h2>
          <p className="mt-1 text-xs text-muted-foreground">
            {t("p1.memberAccess")} · {t(tenant ? "p1.tenant" : "p1.platform")}
          </p>
        </div>
        {can(tenant ? "tenant.roles.manage" : "platform.roles.manage") && (
          <Button onClick={() => setGrant(true)}>
            <Plus />
            {t("p1.grant")}
          </Button>
        )}
      </div>
      <Collection
        query={query}
        filter={filter}
        columns={[
          {
            header: t("p1.roleName"),
            cell: ({ row }) => row.original.role_name || t("p1.unknown"),
          },
          {
            header: t("p1.scope"),
            cell: ({ row }) => row.original.tenant_name || t("p1.platform"),
          },
          {
            header: t("p1.created"),
            cell: ({ row }) => <DateValue value={row.original.created_at} />,
          },
          {
            id: "actions",
            cell: ({ row }) =>
              can(tenant ? "tenant.roles.manage" : "platform.roles.manage") ? (
                <RowMenu
                  items={[
                    {
                      label: t("p1.revoke"),
                      danger: true,
                      onSelect: () => setRemove(row.original),
                    },
                  ]}
                />
              ) : null,
          },
        ]}
      />
      <Dialog open={grant} onOpenChange={setGrant}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("p1.grant")}</DialogTitle>
            <DialogDescription>
              {userName} · {t(tenant ? "p1.tenant" : "p1.platform")}
            </DialogDescription>
          </DialogHeader>
          <Field label={t("p1.chooseRole")}>
            <Choice
              kind="roles"
              tenant={tenant}
              value={role.id}
              label={role.name}
              onChange={(id, name) => setRole({ id, name })}
            />
          </Field>
          <ErrorNotice error={assign.error} />
          <Button
            disabled={!role.id || assign.isPending}
            onClick={() => assign.mutate()}
          >
            {t("p1.grant")}
          </Button>
        </DialogContent>
      </Dialog>
      <Confirm
        open={!!remove}
        title={t("p1.revoke")}
        description={t("p1.revokeImpact")}
        pending={revoke.isPending}
        error={revoke.error}
        onConfirm={() => revoke.mutate()}
        onClose={() => setRemove(undefined)}
      />
    </>
  );
}
