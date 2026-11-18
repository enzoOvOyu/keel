import { useState } from "react";
import { Link, useNavigate, useParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { Plus, ShieldCheck, Users as UsersIcon } from "lucide-react";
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
import { UserSecurity } from "./UserSecurity";
type Schemas = components["schemas"];
export function Users() {
  const { t } = useTranslation();
  const can = useCan();
  const filter = useList();
  const navigate = useNavigate();
  const [creating, setCreating] = useState(false);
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
            <Button onClick={() => setCreating(true)}>
              <Plus />
              {t("p1.createUser")}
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
                    label: t("p1.manageUserPermissions"),
                    onSelect: () =>
                      navigate(
                        `/admin/user-permissions?user=${row.original.user_id}`,
                      ),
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
      <CreateUserDialog open={creating} close={() => setCreating(false)} />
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
function CreateUserDialog({
  open,
  close,
}: {
  open: boolean;
  close: () => void;
}) {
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
            {t(link ? "p1.invitationLink" : "p1.createUser")}
          </DialogTitle>
          <DialogDescription>
            {t(link ? "p1.invitationHelp" : "p1.createUserHelp")}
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
              {t("p1.createUser")}
            </Button>
          </form>
        )}
      </DialogContent>
    </Dialog>
  );
}
export function UserDetail() {
  const { userId } = useParams();
  const can = useCan();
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
        action={
          <div className="flex items-center gap-3">
            <Status value={user.status} />
            {can("platform.users.read") && (
              <Button variant="outline" asChild>
                <Link to={`/admin/user-permissions?user=${user.user_id}`}>
                  <ShieldCheck />
                  {t("p1.manageUserPermissions")}
                </Link>
              </Button>
            )}
          </div>
        }
      />
      <Tabs defaultValue="profile">
        <TabsList className="mb-6">
          <TabsTrigger value="profile">{t("p1.profile")}</TabsTrigger>
          <TabsTrigger value="security">{t("p1.sessions")} / SSO</TabsTrigger>
        </TabsList>
        <TabsContent value="profile">
          <Profile key={user.revision} user={user} />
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
