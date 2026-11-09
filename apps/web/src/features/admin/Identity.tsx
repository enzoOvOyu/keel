import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { Plus, ArrowLeft, Building2, Users as UsersIcon } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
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
  Status,
  DateValue,
  RowMenu,
  Field,
  Section,
  SaveBar,
  ErrorNotice,
  useSave,
  Confirm,
  CopyValue,
} from "./common";
import { Choice } from "./Choice";
import { Roles, MemberAccess } from "./Roles";
import { UserSecurity } from "./UserSecurity";
type Schemas = components["schemas"];
export function Tenants() {
  const { t } = useTranslation();
  const can = useCan();
  const filter = useList();
  const navigate = useNavigate();
  const [change, setChange] = useState<Schemas["Tenant"]>();
  const query = useQuery({
    queryKey: ["admin", "tenants", filter.q, filter.cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/tenants", {
          params: { query: { q: filter.q, cursor: filter.cursor } },
        }),
      ),
  });
  const action = useSave(
    async () => {
      if (!change) return;
      const params = {
        path: { tenant_id: change.tenant_id },
        header: csrfHeaders(),
      };
      return change.status === "active"
        ? unwrap(
            await api.POST("/admin/tenants/{tenant_id}/suspend", { params }),
          )
        : unwrap(
            await api.POST("/admin/tenants/{tenant_id}/activate", { params }),
          );
    },
    () => setChange(undefined),
  );
  return (
    <>
      <PageHeader
        title={t("p1.tenants")}
        description={t("p1.tenantHelp")}
        action={
          can("platform.tenants.manage") && (
            <Button asChild>
              <Link to="/admin/tenants/new">
                <Plus />
                {t("p1.createTenant")}
              </Link>
            </Button>
          )
        }
      />
      <Collection
        query={query}
        filter={filter}
        columns={[
          {
            header: t("p1.name"),
            cell: ({ row }) => (
              <Link
                to={"/admin/tenants/" + row.original.tenant_id}
                className="flex items-center gap-3 font-medium hover:text-primary"
              >
                <span className="flex size-9 items-center justify-center rounded-lg border bg-muted/40">
                  <Building2 className="size-4 text-muted-foreground" />
                </span>
                <span>
                  {row.original.name}
                  <code className="mt-1 block text-xs font-normal text-muted-foreground">
                    {row.original.code}
                  </code>
                </span>
              </Link>
            ),
          },
          {
            header: t("p1.status"),
            cell: ({ row }) => <Status value={row.original.status} />,
          },
          { header: t("p1.members"), accessorKey: "member_count" },
          {
            header: t("p1.created"),
            cell: ({ row }) => <DateValue value={row.original.created_at} />,
          },
          {
            id: "actions",
            cell: ({ row }) => (
              <RowMenu
                items={[
                  {
                    label: t("p1.details"),
                    onSelect: () =>
                      navigate("/admin/tenants/" + row.original.tenant_id),
                  },
                  {
                    label: t(
                      row.original.status === "active"
                        ? "p1.suspend"
                        : "p1.activate",
                    ),
                    disabled: !can("platform.tenants.manage"),
                    danger: row.original.status === "active",
                    onSelect: () => setChange(row.original),
                  },
                ]}
              />
            ),
          },
        ]}
      />
      <Confirm
        open={!!change}
        title={t(change?.status === "active" ? "p1.suspend" : "p1.activate")}
        description={
          change?.status === "active" ? t("p1.suspendImpact") : t("p1.impact")
        }
        pending={action.isPending}
        error={action.error}
        onConfirm={() => action.mutate()}
        onClose={() => setChange(undefined)}
      />
    </>
  );
}
export function TenantCreate() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const form = useForm({ defaultValues: { name: "", code: "" } });
  const { isDirty } = form.formState;
  const [admin, setAdmin] = useState({ id: "", name: "" });
  const save = useSave(
    async (v: { name: string; code: string }) =>
      unwrap(
        await api.POST("/admin/tenants", {
          params: { header: csrfHeaders() },
          body: { ...v, admin_user_id: admin.id },
        }),
      ),
    () => navigate("/admin/tenants"),
  );
  return (
    <>
      <Button variant="ghost" asChild className="mb-4 -ml-2">
        <Link to="/admin/tenants">
          <ArrowLeft />
          {t("p1.back")}
        </Link>
      </Button>
      <PageHeader
        title={t("p1.createTenant")}
        description={t("p1.tenantHelp")}
      />
      <form
        className="rounded-xl border bg-surface px-6 md:px-8"
        onSubmit={form.handleSubmit((v) => {
          if (admin.id) save.mutate(v);
        })}
      >
        <Section title={t("p1.general")}>
          <Field label={t("p1.name")}>
            <Input required maxLength={120} {...form.register("name")} />
          </Field>
          <Field label={t("p1.code")} help={t("p1.codeHelp")}>
            <Input
              required
              pattern="[a-z][a-z0-9_-]{1,62}"
              {...form.register("code")}
            />
          </Field>
          <Field label={t("p1.tenantAdmin")}>
            <Choice
              kind="users"
              value={admin.id}
              label={admin.name}
              onChange={(id, name) => setAdmin({ id, name })}
            />
          </Field>
        </Section>
        <ErrorNotice error={save.error} />
        <SaveBar
          pending={save.isPending}
          dirty={!!admin.id && isDirty}
          onCancel={() => navigate("/admin/tenants")}
        />
      </form>
    </>
  );
}
export function TenantDetail() {
  const { tenantId } = useParams();
  const { t } = useTranslation();
  const can = useCan();
  const query = useQuery({
    queryKey: ["admin", "tenant", tenantId],
    queryFn: async () =>
      can("platform.tenants.read")
        ? unwrap(
            await api.GET("/admin/tenants/{tenant_id}", {
              params: { path: { tenant_id: tenantId! } },
            }),
          )
        : unwrap(
            await api.GET("/tenants/{tenant_id}", {
              params: { path: { tenant_id: tenantId! } },
            }),
          ),
  });
  if (query.isPending) return <Skeleton className="h-96" />;
  if (!query.data) return <ErrorNotice error={query.error} />;
  const tenant = query.data;
  return (
    <>
      <PageHeader
        title={tenant.name}
        description={t("p1.tenantHelp")}
        action={<Status value={tenant.status} />}
      />
      <Tabs defaultValue="members">
        <TabsList className="mb-6">
          <TabsTrigger value="members">{t("p1.members")}</TabsTrigger>
          {can("tenant.roles.read") && (
            <TabsTrigger value="roles">{t("p1.roleDefinitions")}</TabsTrigger>
          )}
          <TabsTrigger value="overview">{t("p1.general")}</TabsTrigger>
        </TabsList>
        <TabsContent value="members">
          <Members tenant={tenantId!} />
        </TabsContent>
        <TabsContent value="roles">
          <Roles tenant={tenantId} />
        </TabsContent>
        <TabsContent value="overview">
          <TenantSettings key={tenant.revision} tenant={tenant} />
        </TabsContent>
      </Tabs>
    </>
  );
}
function TenantSettings({ tenant }: { tenant: Schemas["Tenant"] }) {
  const { t } = useTranslation();
  const can = useCan();
  const form = useForm({
    defaultValues: { name: tenant.name, code: tenant.code },
  });
  const save = useSave(async (v: { name: string; code: string }) =>
    unwrap(
      await api.PATCH("/admin/tenants/{tenant_id}", {
        params: {
          path: { tenant_id: tenant.tenant_id },
          header: { ...csrfHeaders(), "If-Match": String(tenant.revision) },
        },
        body: v,
      }),
    ),
  );
  return (
    <form
      className="rounded-xl border bg-surface px-6 md:px-8"
      onSubmit={form.handleSubmit((v) => save.mutate(v))}
    >
      <fieldset disabled={!can("platform.tenants.manage")}>
        <Section title={t("p1.general")}>
          <Field label={t("p1.name")}>
            <Input required {...form.register("name")} />
          </Field>
          <Field label={t("p1.code")} help={t("p1.codeHelp")}>
            <Input
              required
              pattern="[a-z][a-z0-9_-]{1,62}"
              {...form.register("code")}
            />
          </Field>
          <p className="text-sm text-muted-foreground">
            {t("p1.project")} / {t("p1.deployment")}: {t("p1.phaseLater")}
          </p>
        </Section>
        <ErrorNotice error={save.error} />
        {can("platform.tenants.manage") && (
          <SaveBar
            pending={save.isPending}
            dirty={form.formState.isDirty}
            onCancel={() => form.reset()}
          />
        )}
      </fieldset>
      <details className="border-t py-4 text-xs text-muted-foreground">
        <summary className="cursor-pointer">{t("p1.technical")}</summary>
        <code>{tenant.tenant_id}</code>
        <CopyValue value={tenant.tenant_id} />
      </details>
    </form>
  );
}
function Members({ tenant }: { tenant: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const filter = useList();
  const [adding, setAdding] = useState(false);
  const [user, setUser] = useState({ id: "", name: "" });
  const [access, setAccess] = useState<Schemas["Member"]>();
  const [remove, setRemove] = useState<Schemas["Member"]>();
  const query = useQuery({
    queryKey: ["admin", "members", tenant, filter.q, filter.cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/tenants/{tenant_id}/members", {
          params: {
            path: { tenant_id: tenant },
            query: { q: filter.q, cursor: filter.cursor },
          },
        }),
      ),
  });
  const add = useSave(
    async () =>
      unwrap(
        await api.POST("/tenants/{tenant_id}/members", {
          params: { path: { tenant_id: tenant }, header: csrfHeaders() },
          body: {
            user_id: user.id,
            tenant_id: tenant,
            project_id: null,
            deployment_id: null,
          },
        }),
      ),
    () => {
      setAdding(false);
      setUser({ id: "", name: "" });
    },
  );
  const revoke = useSave(
    async () =>
      unwrap(
        await api.DELETE("/tenants/{tenant_id}/members/{user_id}", {
          params: {
            path: { tenant_id: tenant, user_id: remove!.user_id },
            header: csrfHeaders(),
          },
        }),
      ),
    () => setRemove(undefined),
  );
  if (access)
    return (
      <>
        <Button
          variant="ghost"
          className="mb-5"
          onClick={() => setAccess(undefined)}
        >
          <ArrowLeft />
          {t("p1.members")}
        </Button>
        <MemberAccess
          userId={access.user_id}
          userName={access.display_name}
          tenant={tenant}
        />
      </>
    );
  return (
    <>
      <div className="mb-5 flex items-center justify-between">
        <h2>{t("p1.members")}</h2>
        {can("tenant.members.manage") && can("platform.users.read") && (
          <Button onClick={() => setAdding(true)}>
            <Plus />
            {t("p1.addMember")}
          </Button>
        )}
      </div>
      <Collection
        query={query}
        filter={filter}
        columns={[
          {
            header: t("p1.name"),
            cell: ({ row }) => (
              <Button
                variant="link"
                className="h-auto p-0 text-foreground"
                onClick={() => setAccess(row.original)}
              >
                {row.original.display_name}
              </Button>
            ),
          },
          { header: t("p1.username"), accessorKey: "username" },
          {
            header: t("p1.status"),
            cell: ({ row }) => <Status value={row.original.status} />,
          },
          {
            header: t("p1.roles"),
            cell: ({ row }) => row.original.roles.join(" · ") || "—",
          },
          {
            id: "actions",
            cell: ({ row }) => (
              <RowMenu
                items={[
                  {
                    label: t("p1.memberAccess"),
                    onSelect: () => setAccess(row.original),
                  },
                  {
                    label: t("p1.removeMember"),
                    disabled: !can("tenant.members.manage"),
                    danger: true,
                    onSelect: () => setRemove(row.original),
                  },
                ]}
              />
            ),
          },
        ]}
      />
      <Dialog open={adding} onOpenChange={setAdding}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("p1.addMember")}</DialogTitle>
            <DialogDescription>{t("p1.tenantHelp")}</DialogDescription>
          </DialogHeader>
          <Field label={t("p1.chooseUser")}>
            <Choice
              kind="users"
              value={user.id}
              label={user.name}
              onChange={(id, name) => setUser({ id, name })}
            />
          </Field>
          <ErrorNotice error={add.error} />
          <Button
            disabled={!user.id || add.isPending}
            onClick={() => add.mutate()}
          >
            {t("p1.addMember")}
          </Button>
        </DialogContent>
      </Dialog>
      <Confirm
        open={!!remove}
        title={t("p1.removeMember")}
        description={t("p1.removeImpact")}
        pending={revoke.isPending}
        error={revoke.error}
        onConfirm={() => revoke.mutate()}
        onClose={() => setRemove(undefined)}
      />
    </>
  );
}
export function Users() {
  const { t } = useTranslation();
  const can = useCan();
  const filter = useList();
  const navigate = useNavigate();
  const [invite, setInvite] = useState(false);
  const [change, setChange] = useState<Schemas["User"]>();
  const query = useQuery({
    queryKey: ["admin", "users", filter.q, filter.cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users", {
          params: { query: { q: filter.q, cursor: filter.cursor } },
        }),
      ),
  });
  const action = useSave(
    async () => {
      if (!change) return;
      const params = {
        path: { user_id: change.user_id },
        header: csrfHeaders(),
      };
      return change.status === "active"
        ? unwrap(
            await api.POST("/admin/users/{user_id}/deactivate", { params }),
          )
        : unwrap(await api.POST("/admin/users/{user_id}/activate", { params }));
    },
    () => setChange(undefined),
  );
  return (
    <>
      <PageHeader
        title={t("p1.users")}
        description={t("p1.usersHelp")}
        action={
          can("platform.users.manage") && (
            <Button onClick={() => setInvite(true)}>
              <Plus />
              {t("p1.invite")}
            </Button>
          )
        }
      />
      <Collection
        query={query}
        filter={filter}
        columns={[
          {
            header: t("p1.name"),
            cell: ({ row }) => (
              <Link
                to={"/admin/users/" + row.original.user_id}
                className="flex items-center gap-3 font-medium hover:text-primary"
              >
                <span className="flex size-9 items-center justify-center rounded-full bg-muted">
                  <UsersIcon className="size-4 text-muted-foreground" />
                </span>
                <span>
                  {row.original.display_name}
                  <span className="mt-1 block text-xs font-normal text-muted-foreground">
                    {row.original.email || row.original.username}
                  </span>
                </span>
              </Link>
            ),
          },
          { header: t("p1.username"), accessorKey: "username" },
          {
            header: t("p1.status"),
            cell: ({ row }) => <Status value={row.original.status} />,
          },
          {
            header: t("p1.lastLogin"),
            cell: ({ row }) => <DateValue value={row.original.last_login_at} />,
          },
          {
            id: "actions",
            cell: ({ row }) => (
              <RowMenu
                items={[
                  {
                    label: t("p1.details"),
                    onSelect: () =>
                      navigate("/admin/users/" + row.original.user_id),
                  },
                  {
                    label: t(
                      row.original.status === "active"
                        ? "p1.deactivate"
                        : "p1.activate",
                    ),
                    disabled:
                      !can("platform.users.manage") ||
                      row.original.status === "invited",
                    danger: row.original.status === "active",
                    onSelect: () => setChange(row.original),
                  },
                ]}
              />
            ),
          },
        ]}
      />
      <InviteDialog open={invite} close={() => setInvite(false)} />
      <Confirm
        open={!!change}
        title={t(change?.status === "active" ? "p1.deactivate" : "p1.activate")}
        description={t(
          change?.status === "active" ? "p1.deactivateImpact" : "p1.impact",
        )}
        pending={action.isPending}
        error={action.error}
        onConfirm={() => action.mutate()}
        onClose={() => setChange(undefined)}
      />
    </>
  );
}
function InviteDialog({ open, close }: { open: boolean; close: () => void }) {
  const { t } = useTranslation();
  const form = useForm({
    defaultValues: { username: "", display_name: "", email: "" },
  });
  const [link, setLink] = useState("");
  const save = useSave(
    async (v: { username: string; display_name: string; email: string }) => {
      const result = unwrap(
        await api.POST("/admin/users/invitations", {
          params: { header: csrfHeaders() },
          body: { ...v, tenant_id: null, role_id: null },
        }),
      );
      setLink(new URL(result.invitation_url, window.location.origin).href);
      return result;
    },
  );
  return (
    <Dialog
      open={open}
      onOpenChange={(v) => {
        if (!v) {
          setLink("");
          form.reset();
          save.reset();
          close();
        }
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {t(link ? "p1.invitationLink" : "p1.inviteTitle")}
          </DialogTitle>
          <DialogDescription>
            {t(link ? "p1.invitationHelp" : "p1.usersHelp")}
          </DialogDescription>
        </DialogHeader>
        {link ? (
          <div className="space-y-4">
            <Input aria-label={t("p1.invitationLink")} readOnly value={link} />
            <CopyValue value={link} />
          </div>
        ) : (
          <form
            className="space-y-5"
            onSubmit={form.handleSubmit((v) => save.mutate(v))}
          >
            <Field label={t("p1.name")}>
              <Input required {...form.register("display_name")} />
            </Field>
            <Field label={t("p1.username")}>
              <Input required minLength={2} {...form.register("username")} />
            </Field>
            <Field label={t("p1.email")}>
              <Input required type="email" {...form.register("email")} />
            </Field>
            <ErrorNotice error={save.error} />
            <Button type="submit" disabled={save.isPending}>
              {t("p1.invite")}
            </Button>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
export function UserDetail() {
  const { userId } = useParams();
  const { t } = useTranslation();
  const query = useQuery({
    queryKey: ["admin", "user", userId],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}", {
          params: { path: { user_id: userId! } },
        }),
      ),
  });
  if (query.isPending) return <Skeleton className="h-96" />;
  if (!query.data) return <ErrorNotice error={query.error} />;
  const user = query.data;
  return (
    <>
      <PageHeader
        title={user.display_name}
        description={user.email || user.username}
        action={<Status value={user.status} />}
      />
      <Tabs defaultValue="profile">
        <TabsList className="mb-6">
          <TabsTrigger value="profile">{t("p1.profile")}</TabsTrigger>
          <TabsTrigger value="access">{t("p1.memberAccess")}</TabsTrigger>
          <TabsTrigger value="security">{t("p1.sessions")} / SSO</TabsTrigger>
        </TabsList>
        <TabsContent value="profile">
          <Profile key={user.revision} user={user} />
        </TabsContent>
        <TabsContent value="access">
          <MemberAccess userId={userId!} userName={user.display_name} />
          <UserTenants userId={userId!} />
        </TabsContent>
        <TabsContent value="security">
          <UserSecurity userId={userId!} />
        </TabsContent>
      </Tabs>
    </>
  );
}
function Profile({ user }: { user: Schemas["User"] }) {
  const { t } = useTranslation();
  const can = useCan();
  const form = useForm({
    defaultValues: { display_name: user.display_name, email: user.email },
  });
  const save = useSave(async (v: { display_name: string; email: string }) =>
    unwrap(
      await api.PATCH("/admin/users/{user_id}", {
        params: {
          path: { user_id: user.user_id },
          header: { ...csrfHeaders(), "If-Match": String(user.revision) },
        },
        body: v,
      }),
    ),
  );
  return (
    <form
      className="rounded-xl border bg-surface px-6 md:px-8"
      onSubmit={form.handleSubmit((v) => save.mutate(v))}
    >
      <fieldset disabled={!can("platform.users.manage")}>
        <Section title={t("p1.profile")}>
          <Field label={t("p1.username")}>
            <Input readOnly value={user.username} />
          </Field>
          <Field label={t("p1.name")}>
            <Input required {...form.register("display_name")} />
          </Field>
          <Field label={t("p1.email")}>
            <Input type="email" required {...form.register("email")} />
          </Field>
        </Section>
        <ErrorNotice error={save.error} />
        {can("platform.users.manage") && (
          <SaveBar
            pending={save.isPending}
            dirty={form.formState.isDirty}
            onCancel={() => form.reset()}
          />
        )}
      </fieldset>
      <details className="border-t py-4 text-xs text-muted-foreground">
        <summary>{t("p1.technical")}</summary>
        <code>{user.user_id}</code>
        <CopyValue value={user.user_id} />
      </details>
    </form>
  );
}
function UserTenants({ userId }: { userId: string }) {
  const { t } = useTranslation();
  const filter = useList("memberships_");
  const query = useQuery({
    queryKey: ["admin", "user-tenants", userId, filter.q, filter.cursor],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}/tenants", {
          params: {
            path: { user_id: userId },
            query: { q: filter.q, cursor: filter.cursor },
          },
        }),
      ),
  });
  return (
    <section className="mt-8">
      <h2 className="mb-4">{t("p1.tenantMemberships")}</h2>
      <Collection
        query={query}
        filter={filter}
        columns={[
          {
            header: t("p1.name"),
            cell: ({ row }) => (
              <Link to={"/admin/tenants/" + row.original.tenant_id}>
                {row.original.name}
              </Link>
            ),
          },
          {
            header: t("p1.status"),
            cell: ({ row }) => <Status value={row.original.status} />,
          },
        ]}
      />
    </section>
  );
}
