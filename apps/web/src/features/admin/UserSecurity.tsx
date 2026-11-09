import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useQuery } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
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
  ErrorNotice,
  useSave,
  Confirm,
} from "./common";
import { Choice } from "./Choice";
export function UserSecurity({ userId }: { userId: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const [link, setLink] = useState(false);
  const [revoke, setRevoke] = useState(false);
  const [unlink, setUnlink] = useState<string>();
  const [provider, setProvider] = useState({ id: "", name: "" });
  const form = useForm({ defaultValues: { subject: "" } });
  const sessionFilter = useList("sessions_");
  const identityFilter = useList("identities_");
  const sessions = useQuery({
    queryKey: [
      "admin",
      "sessions",
      userId,
      sessionFilter.q,
      sessionFilter.cursor,
    ],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}/sessions", {
          params: {
            path: { user_id: userId },
            query: { q: sessionFilter.q, cursor: sessionFilter.cursor },
          },
        }),
      ),
  });
  const identities = useQuery({
    queryKey: [
      "admin",
      "identities",
      userId,
      identityFilter.q,
      identityFilter.cursor,
    ],
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}/identities", {
          params: {
            path: { user_id: userId },
            query: { q: identityFilter.q, cursor: identityFilter.cursor },
          },
        }),
      ),
  });
  const providers = useQuery({
    queryKey: ["admin", "identity-provider-labels"],
    enabled: can("platform.auth.providers.read"),
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/auth/providers", {
          params: { query: { limit: 200 } },
        }),
      ),
  });
  const revokeAll = useSave(
    async () =>
      unwrap(
        await api.POST("/admin/users/{user_id}/sessions/revoke", {
          params: { path: { user_id: userId }, header: csrfHeaders() },
        }),
      ),
    () => setRevoke(false),
  );
  const remove = useSave(
    async () =>
      unwrap(
        await api.DELETE("/admin/users/{user_id}/identities/{identity_id}", {
          params: {
            path: { user_id: userId, identity_id: unlink! },
            header: csrfHeaders(),
          },
        }),
      ),
    () => setUnlink(undefined),
  );
  const add = useSave(
    async (v: { subject: string }) =>
      unwrap(
        await api.POST("/admin/users/{user_id}/identities/link", {
          params: { path: { user_id: userId }, header: csrfHeaders() },
          body: { subject: v.subject, provider_id: provider.id },
        }),
      ),
    () => {
      setLink(false);
      form.reset();
    },
  );
  return (
    <div className="space-y-9">
      <section>
        <div className="mb-4 flex items-center justify-between">
          <h2>{t("p1.sessions")}</h2>
          {can("platform.users.manage") && (
            <Button variant="outline" onClick={() => setRevoke(true)}>
              {t("p1.revokeSessions")}
            </Button>
          )}
        </div>
        <Collection
          query={sessions}
          filter={sessionFilter}
          columns={[
            {
              header: t("p1.created"),
              cell: ({ row }) => <DateValue value={row.original.created_at} />,
            },
            {
              header: t("p1.expires"),
              cell: ({ row }) => <DateValue value={row.original.expires_at} />,
            },
            {
              header: t("p1.status"),
              cell: ({ row }) =>
                row.original.current ? t("p1.currentSession") : t("p1.active"),
            },
          ]}
        />
      </section>
      <section>
        <div className="mb-4 flex items-center justify-between">
          <h2>{t("p1.identities")}</h2>
          {can("platform.users.manage") &&
            can("platform.auth.providers.read") && (
              <Button variant="outline" onClick={() => setLink(true)}>
                {t("p1.linkIdentity")}
              </Button>
            )}
        </div>
        <Collection
          query={identities}
          filter={identityFilter}
          columns={[
            {
              header: t("p1.sso"),
              cell: ({ row }) =>
                providers.data?.items.find(
                  (p) => p.provider_id === row.original.provider_id,
                )?.display_name || t("p1.sso"),
            },
            {
              header: t("p1.subject"),
              cell: ({ row }) => (
                <code className="text-xs">{row.original.subject}</code>
              ),
            },
            {
              id: "actions",
              cell: ({ row }) =>
                can("platform.users.manage") ? (
                  <RowMenu
                    items={[
                      {
                        label: t("p1.unlinkIdentity"),
                        danger: true,
                        onSelect: () => setUnlink(row.original.identity_id),
                      },
                    ]}
                  />
                ) : null,
            },
          ]}
        />
      </section>
      <Dialog open={link} onOpenChange={setLink}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t("p1.linkIdentity")}</DialogTitle>
            <DialogDescription>{t("p1.subjectHelp")}</DialogDescription>
          </DialogHeader>
          <form
            className="space-y-5"
            onSubmit={form.handleSubmit((v) => {
              if (provider.id) add.mutate(v);
            })}
          >
            <Field label={t("p1.sso")}>
              <Choice
                kind="oidc"
                value={provider.id}
                label={provider.name}
                onChange={(id, name) => setProvider({ id, name })}
              />
            </Field>
            <Field label={t("p1.subject")}>
              <Input required {...form.register("subject")} />
            </Field>
            <ErrorNotice error={add.error} />
            <Button disabled={!provider.id || add.isPending} type="submit">
              {t("p1.linkIdentity")}
            </Button>
          </form>
        </DialogContent>
      </Dialog>
      <Confirm
        open={revoke}
        title={t("p1.revokeSessions")}
        description={t("p1.deactivateImpact")}
        pending={revokeAll.isPending}
        error={revokeAll.error}
        onConfirm={() => revokeAll.mutate()}
        onClose={() => setRevoke(false)}
      />
      <Confirm
        open={!!unlink}
        title={t("p1.unlinkIdentity")}
        description={t("p1.loginMethod")}
        pending={remove.isPending}
        error={remove.error}
        onConfirm={() => remove.mutate()}
        onClose={() => setUnlink(undefined)}
      />
    </div>
  );
}
