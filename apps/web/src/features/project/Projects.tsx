import "./i18n";
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Link,
  Navigate,
  useNavigate,
  useParams,
  useSearchParams,
} from "@/routing";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { PageHeader } from "@keel/ui/app-shell";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Trash2 } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Confirm, ErrorNotice, Field } from "../admin/common";
import { useSession } from "../auth/session";
import { Choice } from "../admin/Choice";

type Project = components["schemas"]["EngineeringProject"];
export function Projects() {
  return <Navigate to="/" replace />;
}
export function LegacyProjectDetail() {
  const { projectId } = useParams();
  return <Navigate to={`/admin/projects?project=${projectId}`} replace />;
}
export function ProjectDetail() {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const projectId = params.get("project");
  const selected = useQuery({
    queryKey: ["project", "selected", projectId],
    enabled: !!projectId,
    queryFn: ({ signal }) =>
      api
        .GET("/projects/{project_id}", {
          signal,
          headers: { "X-Project-ID": projectId! },
          params: { path: { project_id: projectId! } },
        })
        .then(unwrap),
    retry: false,
  });
  return (
    <div className="max-w-4xl space-y-6">
      <PageHeader title={t("p2.settings")} />
      <div className="max-w-80">
        <Choice
          kind="projects"
          value={projectId ?? ""}
          label={selected.data?.name || t("p2.selectProject")}
          onChange={(id) => setParams({ project: id })}
        />
      </div>
      <ErrorNotice error={selected.error} />
      {projectId && selected.isPending && <Skeleton className="h-40" />}
      {selected.data && (
        <SelectedProjectSettings
          key={selected.data.project_id}
          project={selected.data}
        />
      )}
    </div>
  );
}
function SelectedProjectSettings({ project }: { project: Project }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const cache = useQueryClient();
  const [confirm, setConfirm] = useState(false);
  const path = { project_id: project.project_id };
  const headers = { "X-Project-ID": project.project_id };
  const context = useQuery({
    queryKey: ["admin", "project-permissions", project.project_id],
    queryFn: ({ signal }) =>
      api
        .GET("/projects/{project_id}/context", {
          signal,
          headers,
          params: { path },
        })
        .then(unwrap),
    retry: false,
  });
  const canDelete =
    context.data?.permissions.includes("project.archive") === true;
  const deletionKey = ["project", "deletion", project.project_id];
  const deletion = useQuery({
    queryKey: deletionKey,
    enabled: canDelete,
    queryFn: async ({ signal }) => {
      const result = await api.GET("/projects/{project_id}/deletion", {
        params: { path },
        signal,
      });
      return result.response.status === 404 ? null : unwrap(result);
    },
    refetchInterval: (query) =>
      query.state.data?.status === "pending" ? 2000 : false,
    retry: false,
  });
  const remove = useMutation({
    mutationFn: async () => {
      const result = await api.DELETE("/projects/{project_id}", {
        headers,
        params: {
          path,
          header: { ...csrfHeaders(), "If-Match": String(project.revision) },
        },
      });
      if (!result.response.ok) unwrap(result);
    },
    onSuccess: () => {
      cache.setQueryData(deletionKey, { status: "pending" });
      setConfirm(false);
      void deletion.refetch();
    },
  });
  const deletionStatus = deletion.data?.status;
  useEffect(() => {
    if (deletionStatus !== "succeeded") return;
    cache.removeQueries({ queryKey: ["engineering-home"] });
    void cache.invalidateQueries({
      queryKey: ["project"],
      refetchType: "none",
    });
    void cache.invalidateQueries({
      queryKey: ["admin", "choices", "projects"],
    });
    navigate("/admin/projects", { replace: true });
  }, [cache, deletionStatus, navigate]);
  const permissions = context.data?.permissions ?? [];
  return (
    <div className="space-y-6">
      <ErrorNotice error={context.error} />
      <div className="rounded-xl border bg-card p-5">
        <ProjectSettings project={project} permissions={permissions} />
      </div>
      {canDelete && (
        <section className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-destructive/35 bg-card p-5">
          <div>
            <h2 className="font-semibold">{t("p2.deleteProject")}</h2>
            <p className="mt-1 text-sm text-muted-foreground">
              {t("p2.deleteProjectImpact")}
            </p>
            {deletionStatus === "failed" && (
              <p role="alert" className="mt-2 text-sm text-destructive">
                {t("p2.deleteProjectFailed")}
              </p>
            )}
            <ErrorNotice error={deletion.error} />
          </div>
          <Button
            variant="destructive"
            disabled={deletionStatus === "pending"}
            onClick={() => setConfirm(true)}
          >
            <Trash2 />
            {deletionStatus === "pending"
              ? t("p2.deleteProjectPending")
              : t("p2.deleteProject")}
          </Button>
        </section>
      )}
      <Confirm
        open={confirm}
        title={t("p2.deleteProject")}
        description={t("p2.deleteProjectConfirm", { name: project.name })}
        pending={remove.isPending}
        error={remove.error}
        onConfirm={() => remove.mutate()}
        onClose={() => {
          remove.reset();
          setConfirm(false);
        }}
      />
    </div>
  );
}
export function ProjectForm({ close }: { close: () => void }) {
  const { t } = useTranslation();
  const { session } = useSession();
  const navigate = useNavigate();
  const cache = useQueryClient();
  const [name, setName] = useState("");
  const [code, setCode] = useState("");
  const create = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/projects", {
          params: { header: csrfHeaders() },
          body: { name, code, owner_user_id: session!.user.user_id },
        }),
      ),
    onSuccess: async (project) => {
      await cache.invalidateQueries({ queryKey: ["project"] });
      close();
      navigate(`/projects/${project.project_id}/overview`);
    },
  });
  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <Field label={t("p2.name")}>
        <Input
          required
          autoFocus
          maxLength={120}
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </Field>
      <Field label={t("p2.code")} help={t("p1.codeHelp")}>
        <Input
          required
          pattern="[a-z][a-z0-9_-]{1,62}"
          value={code}
          onChange={(e) => setCode(e.target.value)}
        />
      </Field>
      <ErrorNotice error={create.error} />
      <div className="flex justify-end gap-2 border-t pt-5">
        <Button type="button" variant="outline" onClick={close}>
          {t("cancel")}
        </Button>
        <Button type="submit" disabled={create.isPending}>
          {t("p2.create")}
        </Button>
      </div>
    </form>
  );
}
export function ProjectSettings({
  project,
  permissions,
}: {
  project: Project;
  permissions: string[];
}) {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const { session } = useSession();
  const can = (code: string) =>
    !!session?.permissions.includes(code) || permissions.includes(code);
  const cache = useQueryClient();
  const [name, setName] = useState(project.name);
  const [selectedStatus, setSelectedStatus] = useState(project.status);
  const save = useMutation({
    mutationFn: async ({
      status = project.status,
      rename = false,
    }: {
      status?: Project["status"];
      rename?: boolean;
    }) =>
      status === "archived" && project.status !== "archived"
        ? unwrap(
            await api.POST("/projects/{project_id}/archive", {
              headers: { "X-Project-ID": project.project_id },
              params: {
                path: { project_id: project.project_id },
                header: csrfHeaders(),
              },
            }),
          )
        : unwrap(
            await api.PATCH("/projects/{project_id}", {
              headers: { "X-Project-ID": project.project_id },
              params: {
                path: { project_id: project.project_id },
                header: {
                  ...csrfHeaders(),
                  "If-Match": String(project.revision),
                },
              },
              body: {
                name: rename ? name : project.name,
                status,
                owner_user_id: project.owner_user_id,
                customer_name: project.customer_name,
                customer_reference: project.customer_reference,
                description: project.description,
              },
            }),
          ),
    onSuccess: async (result) => {
      cache.setQueriesData<Project>(
        {
          predicate: (q) =>
            q.queryKey[0] === "engineering-cockpit" &&
            q.queryKey[2] === project.project_id &&
            q.queryKey[q.queryKey.length - 1] === "project",
        },
        () => result,
      );
      await cache.invalidateQueries({ queryKey: ["project"] });
      await cache.invalidateQueries({ queryKey: ["engineering-context"] });
    },
  });
  return (
    <div className="space-y-7">
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate({ rename: true });
        }}
      >
        <Field label={t("p2.name")}>
          <Input
            required
            maxLength={120}
            value={name}
            onChange={(e) => setName(e.target.value)}
            disabled={!can("project.update") || save.isPending}
          />
        </Field>
        <div className="flex justify-end">
          <Button
            size="sm"
            type="submit"
            disabled={
              !can("project.update") || save.isPending || name === project.name
            }
          >
            {w("保存名称", "Save name")}
          </Button>
        </div>
      </form>
      <section className="border-t pt-6">
        <h3 className="mb-4 text-sm font-medium">
          {w("项目状态", "Project status")}
        </h3>
        <div className="flex flex-wrap gap-2">
          {(
            ["draft", "active", "on_hold", "completed", "archived"] as const
          ).map((status) => (
            <Button
              key={status}
              size="sm"
              variant={selectedStatus === status ? "default" : "outline"}
              aria-pressed={selectedStatus === status}
              disabled={
                save.isPending ||
                (status === "archived"
                  ? !can("project.archive")
                  : !can("project.update"))
              }
              onClick={() => setSelectedStatus(status)}
            >
              {t("p2." + status)}
            </Button>
          ))}
        </div>
        <div className="mt-4 flex justify-end">
          <Button
            size="sm"
            disabled={
              save.isPending ||
              selectedStatus === project.status ||
              (selectedStatus === "archived"
                ? !can("project.archive")
                : !can("project.update"))
            }
            onClick={() => save.mutate({ status: selectedStatus })}
          >
            {w("保存状态", "Save status")}
          </Button>
        </div>
        {project.status === "archived" && (
          <p className="mt-4 text-xs leading-5 text-muted-foreground">
            {w(
              "历史数据保留，切换为进行中可恢复工程。",
              "History is preserved. Switch to Active to resume engineering.",
            )}
          </p>
        )}
      </section>
      <ErrorNotice error={save.error} />
      <Link to={`/projects/${project.project_id}/overview`} className="sr-only">
        {w("返回驾驶舱", "Return to cockpit")}
      </Link>
    </div>
  );
}
