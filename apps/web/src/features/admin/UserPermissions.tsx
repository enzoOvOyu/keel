import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link, useSearchParams } from "@/routing";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { PageHeader } from "@keel/ui/app-shell";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { useCan } from "../auth/session";
import { Choice } from "./Choice";
import { Confirm, ErrorNotice, Field, useSave } from "./common";
import { MemberAccess } from "./Roles";

export function UserPermissions() {
  const { t } = useTranslation();
  const can = useCan();
  const [params, setParams] = useSearchParams();
  const userId = params.get("user") || "";
  const user = useQuery({
    queryKey: ["admin", "user", userId],
    enabled: !!userId,
    queryFn: async () =>
      unwrap(
        await api.GET("/admin/users/{user_id}", {
          params: { path: { user_id: userId } },
        }),
      ),
  });
  return (
    <div className="space-y-6">
      <PageHeader
        title={t("p1.userPermissions")}
        description={t("p1.userPermissionsHelp")}
        action={
          can("platform.roles.read") && (
            <Button variant="outline" asChild>
              <Link to="/admin/roles">{t("p1.roleDefinitions")}</Link>
            </Button>
          )
        }
      />
      <div className="max-w-sm">
        <Field label={t("p1.chooseAccessUser")}>
          <Choice
            kind="users"
            value={userId}
            label={user.data?.display_name}
            onChange={(id) => setParams({ user: id })}
          />
        </Field>
      </div>
      <ErrorNotice error={user.error} />
      {userId && user.isPending && <Skeleton className="h-24" />}
      {user.data && (
        <div key={userId} className="space-y-6">
          <section className="rounded-xl border bg-card p-5">
            <MemberAccess userId={userId} userName={t("p1.platformAccess")} />
          </section>
          <ProjectAccess userId={userId} username={user.data.username} />
        </div>
      )}
    </div>
  );
}

function ProjectAccess({
  userId,
  username,
}: {
  userId: string;
  username: string;
}) {
  const { t } = useTranslation();
  const [project, setProject] = useState({ id: "", name: "" });
  return (
    <section className="space-y-4 rounded-xl border bg-card p-5">
      <h2 className="font-semibold">{t("p1.projectAccess")}</h2>
      <div className="max-w-sm">
        <Field label={t("p1.chooseAccessProject")}>
          <Choice
            kind="projects"
            value={project.id}
            label={project.name}
            onChange={(id, name) => setProject({ id, name })}
          />
        </Field>
      </div>
      {project.id && (
        <ProjectGrant
          key={project.id}
          projectId={project.id}
          userId={userId}
          username={username}
        />
      )}
    </section>
  );
}

function ProjectGrant({
  projectId,
  userId,
  username,
}: {
  projectId: string;
  userId: string;
  username: string;
}) {
  const { t } = useTranslation();
  const [role, setRole] = useState({ id: "", name: "" });
  const [removing, setRemoving] = useState(false);
  const path = { project_id: projectId };
  const scope = { "X-Project-ID": projectId };
  const query = useQuery({
    queryKey: ["admin", "project-grant", projectId, userId, username],
    queryFn: async ({ signal }) => {
      const [context, project] = await Promise.all([
        api
          .GET("/projects/{project_id}/context", {
            params: { path },
            headers: scope,
            signal,
          })
          .then(unwrap),
        api
          .GET("/projects/{project_id}", {
            params: { path },
            headers: scope,
            signal,
          })
          .then(unwrap),
      ]);
      if (!context.permissions.includes("project.members.read")) {
        return { member: null, project, canRead: false, canManage: false };
      }
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/projects/{project_id}/members", {
            params: { path, query: { q: username, cursor, limit: 50 } },
            headers: scope,
            signal,
          }),
        );
        const member = page.items.find((item) => item.user_id === userId);
        if (member)
          return {
            member,
            project,
            canRead: true,
            canManage:
              context.permissions.includes("project.members.manage") &&
              project.status !== "archived" &&
              !member.owner,
          };
        cursor = page.next_cursor || undefined;
      } while (cursor);
      return {
        member: null,
        project,
        canRead: true,
        canManage:
          context.permissions.includes("project.members.manage") &&
          project.status !== "archived",
      };
    },
  });
  const member = query.data?.member;
  const save = useSave(
    async () => {
      const body = {
        role_id: role.id,
        user_id: userId,
        status: "active" as const,
      };
      if (!member)
        return unwrap(
          await api.POST("/projects/{project_id}/members", {
            params: { path, header: csrfHeaders() },
            headers: scope,
            body,
          }),
        );
      return unwrap(
        await api.PATCH("/projects/{project_id}/members/{member_id}", {
          params: {
            path: { ...path, member_id: member.member_id },
            header: {
              ...csrfHeaders(),
              "If-Match": String(query.data?.project.revision),
            },
          },
          headers: scope,
          body,
        }),
      );
    },
    () => setRole({ id: "", name: "" }),
  );
  const revoke = useSave(
    async () => {
      if (!member) return;
      return unwrap(
        await api.DELETE("/projects/{project_id}/members/{member_id}", {
          params: {
            path: { ...path, member_id: member.member_id },
            header: csrfHeaders(),
          },
          headers: scope,
        }),
      );
    },
    () => setRemoving(false),
  );
  if (query.isPending) return <Skeleton className="h-12" />;
  if (query.isError) return <ErrorNotice error={query.error} />;
  if (!query.data.canRead)
    return (
      <p className="text-sm text-muted-foreground">
        {t("p1.projectGrantReadDenied")}
      </p>
    );
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        {member ? (
          <>
            <span className="font-medium">{member.role_name}</span>
            <Badge variant="outline">
              {t(
                member.owner
                  ? "p1.projectOwnerGrant"
                  : member.status === "active"
                    ? "p1.active"
                    : "p1.inactive",
              )}
            </Badge>
          </>
        ) : (
          <span className="text-muted-foreground">
            {t("p1.noProjectGrant")}
          </span>
        )}
        {member && query.data.canManage && (
          <Button
            variant="ghost"
            size="sm"
            className="ml-auto"
            onClick={() => setRemoving(true)}
          >
            {t("p1.revoke")}
          </Button>
        )}
      </div>
      {query.data.canManage && (
        <div className="flex flex-wrap items-center gap-2">
          <Choice
            kind="project-roles"
            project={projectId}
            value={role.id}
            label={role.name}
            onChange={(id, name) => setRole({ id, name })}
          />
          <Button
            disabled={
              !role.id ||
              save.isPending ||
              (member?.status === "active" && member.role_id === role.id)
            }
            onClick={() => save.mutate()}
          >
            {t(member ? "p1.editProjectGrant" : "p1.grant")}
          </Button>
        </div>
      )}
      <ErrorNotice error={save.error} />
      <Confirm
        open={removing && !!member}
        title={t("p1.revoke")}
        description={t("p1.revokeImpact")}
        pending={revoke.isPending}
        error={revoke.error}
        onConfirm={() => revoke.mutate()}
        onClose={() => {
          revoke.reset();
          setRemoving(false);
        }}
      />
    </div>
  );
}
