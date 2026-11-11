import { useState, useEffect } from "react";
import {
  Link,
  useNavigate,
  useParams,
  useSearchParams,
} from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  FolderPlus,
  Plus,
  ArrowLeft,
  ArrowUpRight,
  Clock,
  Layers,
  Database,
  Network,
  Server,
  Upload,
  GitBranch,
  Archive,
  ShieldCheck,
} from "lucide-react";
import { PageHeader } from "@keel/ui/app-shell";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Badge } from "@keel/ui/components/badge";
import { Card } from "@keel/ui/components/card";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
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
import {
  Collection,
  useList,
  Field,
  Section,
  SaveBar,
  ErrorNotice,
  Confirm,
  DateValue,
  RowMenu,
} from "../admin/common";
import { Choice } from "../admin/Choice";
import { useSession } from "../auth/session";
import {
  useEngineering,
  useSwitchEngineering,
  EngineeringSelectors,
} from "./context";
type S = components["schemas"];
type Project = S["EngineeringProject"];
type Deployment = S["EngineeringDeployment"];
type Member = S["ProjectMember"];
function useProjectSave<T>(fn: (v: T) => Promise<unknown>, done?: () => void) {
  const cache = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["project"] });
      await cache.invalidateQueries({ queryKey: ["engineering-context"] });
      await cache.invalidateQueries({ queryKey: ["admin", "choices"] });
      done?.();
    },
  });
}
function State({ value }: { value: string }) {
  const { t } = useTranslation();
  return (
    <Badge
      variant="outline"
      className={
        value === "active" || value === "completed"
          ? "border-success/20 bg-success/5 text-success"
          : value === "on_hold"
            ? "border-warning/20 bg-warning/5 text-warning"
            : "text-muted-foreground"
      }
    >
      {t("p2." + value, { defaultValue: value })}
    </Badge>
  );
}
function Pick({
  value,
  onChange,
  options,
  label,
}: {
  value: string;
  onChange: (v: string) => void;
  options: string[];
  label: string;
}) {
  const { t } = useTranslation();
  return (
    <Select value={value} onValueChange={onChange}>
      <SelectTrigger aria-label={label} className="min-w-36">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {options.map((v) => (
          <SelectItem key={v} value={v}>
            {t("p2." + v, { defaultValue: v })}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
export function Projects() {
  const { t } = useTranslation();
  const { session } = useSession();
  const context = useEngineering();
  const filter = useList();
  const [params, setParams] = useSearchParams();
  const [creating, setCreating] = useState(false);
  const status = params.get("status") || "";
  const membership = params.get("membership") || "all";
  const sort = params.get("sort") || "updated_desc";
  const owner = params.get("owner_user_id") || "";
  const query = useQuery({
    queryKey: [
      "project",
      "list",
      session?.tenant_id,
      filter.q,
      filter.cursor,
      status,
      membership,
      sort,
      owner,
    ],
    enabled: !!session?.tenant_id,
    queryFn: async () =>
      unwrap(
        await api.GET("/projects", {
          params: {
            query: {
              q: filter.q,
              cursor: filter.cursor,
              status,
              owner_user_id: owner || undefined,
              membership: membership as "all" | "owner",
              sort: sort as "updated_desc" | "name_asc",
            },
          },
        }),
      ),
  });
  const update = (key: string, value: string) =>
    setParams((p) => {
      if (value) p.set(key, value);
      else p.delete(key);
      p.delete("cursor");
      return p;
    });
  if (!session?.tenant_id)
    return (
      <>
        <PageHeader
          title={t("p2.projects")}
          description={t("p2.projectHelp")}
        />
        <Card className="items-center px-6 py-16 text-center">
          <FolderPlus className="size-10 text-muted-foreground" />
          <h2>{t("p2.tenantRequired")}</h2>
          <p className="max-w-md text-sm text-muted-foreground">
            {t("p2.tenantHelp")}
          </p>
        </Card>
      </>
    );
  return (
    <>
      <PageHeader
        title={t("p2.projects")}
        description={t("p2.projectHelp")}
        action={
          context.data?.can_create_project && (
            <Button onClick={() => setCreating(true)}>
              <Plus />
              {t("p2.create")}
            </Button>
          )
        }
      />
      <div className="mb-5 flex flex-wrap gap-3">
        <Pick
          label={t("p2.status")}
          value={status || "all"}
          onChange={(v) => update("status", v === "all" ? "" : v)}
          options={[
            "all",
            "draft",
            "active",
            "on_hold",
            "completed",
            "archived",
          ]}
        />
        <Pick
          label={t("p2.members")}
          value={membership === "owner" ? "owned" : "allMembers"}
          options={["allMembers", "owned"]}
          onChange={(v) =>
            update("membership", v === "owned" ? "owner" : "all")
          }
        />
        <Pick
          label={t("p2.updated")}
          value={sort === "name_asc" ? "nameSort" : "updatedSort"}
          options={["updatedSort", "nameSort"]}
          onChange={(v) =>
            update("sort", v === "nameSort" ? "name_asc" : "updated_desc")
          }
        />
        {context.data?.can_create_project && (
          <div className="w-52">
            <Choice
              kind="project-owners"
              value={owner}
              label={t("p2.clearOwner")}
              onChange={(id) => update("owner_user_id", id)}
            />
          </div>
        )}
        {owner && (
          <Button variant="ghost" onClick={() => update("owner_user_id", "")}>
            {t("p2.clearOwner")}
          </Button>
        )}
      </div>
      <Collection
        query={query}
        filter={filter}
        emptyAction={
          context.data?.can_create_project && (
            <Button onClick={() => setCreating(true)}>
              <FolderPlus />
              {t("p2.create")}
            </Button>
          )
        }
        columns={[
          {
            header: t("p2.name"),
            cell: ({ row }) => (
              <Link
                className="font-medium hover:text-primary"
                to={"/projects/" + row.original.project_id}
              >
                {row.original.name}
                <span className="mt-1 block font-mono text-xs font-normal text-muted-foreground">
                  {row.original.code}
                </span>
              </Link>
            ),
          },
          {
            header: t("p2.customer"),
            cell: ({ row }) => row.original.customer_name || "—",
          },
          { header: t("p2.owner"), accessorKey: "owner_name" },
          { header: t("p2.members"), accessorKey: "member_count" },
          {
            header: t("p2.status"),
            cell: ({ row }) => <State value={row.original.status} />,
          },
          {
            header: t("p2.updated"),
            cell: ({ row }) => <DateValue value={row.original.updated_at} />,
          },
        ]}
      />
      <Dialog open={creating} onOpenChange={setCreating}>
        <DialogContent className="max-h-[90svh] overflow-auto sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>{t("p2.create")}</DialogTitle>
            <DialogDescription>{t("p2.scopeHelp")}</DialogDescription>
          </DialogHeader>
          <ProjectForm close={() => setCreating(false)} />
        </DialogContent>
      </Dialog>
    </>
  );
}
function ProjectForm({
  project,
  close,
}: {
  project?: Project;
  close: () => void;
}) {
  const { t } = useTranslation();
  const { session } = useSession();
  const navigate = useNavigate();
  const form = useForm({
    defaultValues: {
      name: project?.name || "",
      code: "",
      customer_name: project?.customer_name || "",
      customer_reference: project?.customer_reference || "",
      description: project?.description || "",
    },
  });
  const [owner, setOwner] = useState({
    id: project?.owner_user_id || session!.user.user_id,
    name: project?.owner_name || session!.user.display_name,
  });
  const [status, setStatus] = useState(project?.status || "draft");
  const save = useProjectSave(
    async (v: typeof form.formState.defaultValues) => {
      const body = {
        name: v!.name!,
        customer_name: v!.customer_name!,
        customer_reference: v!.customer_reference!,
        description: v!.description!,
        owner_user_id: owner.id,
        status: status as S["ProjectUpdate"]["status"],
      };
      const result = project
        ? unwrap(
            await api.PATCH("/projects/{project_id}", {
              params: {
                path: { project_id: project.project_id },
                header: {
                  ...csrfHeaders(),
                  "If-Match": String(project.revision),
                },
              },
              body,
            }),
          )
        : unwrap(
            await api.POST("/projects", {
              params: { header: csrfHeaders() },
              body: { ...body, code: v!.code! },
            }),
          );
      if (!project)
        navigate(
          result.owner_user_id === session!.user.user_id
            ? "/projects/" + result.project_id
            : "/projects",
        );
      return result;
    },
    close,
  );
  return (
    <form
      className="space-y-5"
      onSubmit={form.handleSubmit((v) => save.mutate(v))}
    >
      <Field label={t("p2.name")}>
        <Input required maxLength={120} {...form.register("name")} />
      </Field>
      {!project && (
        <Field label={t("p2.code")} help={t("p1.codeHelp")}>
          <Input
            required
            pattern="[a-z][a-z0-9_-]{1,62}"
            {...form.register("code")}
          />
        </Field>
      )}
      <div className="grid gap-5 sm:grid-cols-2">
        <Field label={t("p2.customer")}>
          <Input {...form.register("customer_name")} />
        </Field>
        <Field label={t("p2.customerReference")}>
          <Input {...form.register("customer_reference")} />
        </Field>
      </div>
      <Field
        label={t("p2.owner")}
        help={project ? t("p2.transferHelp") : undefined}
      >
        <Choice
          kind={project ? "project-users" : "project-owners"}
          project={project?.project_id}
          value={owner.id}
          label={owner.name}
          onChange={(id, name) => setOwner({ id, name })}
        />
      </Field>
      <Field label={t("p2.status")}>
        <Pick
          label={t("p2.status")}
          value={status}
          options={
            project?.status === "archived"
              ? ["archived"]
              : ["draft", "active", "on_hold", "completed"]
          }
          onChange={(v) => setStatus(v as Project["status"])}
        />
      </Field>
      <Field label={t("p2.description")}>
        <Textarea {...form.register("description")} />
      </Field>
      <ErrorNotice error={save.error} />
      <SaveBar
        pending={save.isPending}
        dirty={
          !project ||
          form.formState.isDirty ||
          owner.id !== project.owner_user_id ||
          status !== project.status
        }
        onCancel={close}
      />
    </form>
  );
}
export function ProjectDetail() {
  const { projectId } = useParams();
  const { t } = useTranslation();
  const { session } = useSession();
  const global = useEngineering();
  const change = useSwitchEngineering();
  const [params, setParams] = useSearchParams();
  const tab = params.get("tab") || "overview";
  const query = useQuery({
    queryKey: ["project", "detail", session?.tenant_id, projectId],
    queryFn: async () =>
      unwrap(
        await api.GET("/projects/{project_id}", {
          params: { path: { project_id: projectId! } },
        }),
      ),
    retry: false,
  });
  const permission = useQuery({
    queryKey: [
      "project",
      "permissions",
      session?.tenant_id,
      projectId,
      query.data?.revision,
    ],
    enabled: !!query.data,
    queryFn: async () =>
      unwrap(
        await api.GET("/projects/{project_id}/context", {
          params: { path: { project_id: projectId! } },
        }),
      ),
  });
  const selected = global.data?.project_id === projectId;
  const switchMutate = change.mutate;
  useEffect(() => {
    if (
      query.data &&
      global.isSuccess &&
      !selected &&
      !change.isPending &&
      !change.isError
    )
      switchMutate({ project_id: projectId!, deployment_id: null });
  }, [
    query.data,
    global.isSuccess,
    selected,
    change.isPending,
    change.isError,
    projectId,
    switchMutate,
  ]);
  const can = (code: string) => !!permission.data?.permissions.includes(code);
  const [archive, setArchive] = useState(false);
  const archiveAction = useProjectSave(
    async () =>
      unwrap(
        await api.POST("/projects/{project_id}/archive", {
          params: { path: { project_id: projectId! }, header: csrfHeaders() },
        }),
      ),
    () => setArchive(false),
  );
  const restoreAction = useProjectSave(async () => {
    const p = query.data!;
    return unwrap(
      await api.PATCH("/projects/{project_id}", {
        params: {
          path: { project_id: p.project_id },
          header: { ...csrfHeaders(), "If-Match": String(p.revision) },
        },
        body: {
          name: p.name,
          description: p.description,
          customer_name: p.customer_name,
          customer_reference: p.customer_reference,
          owner_user_id: p.owner_user_id,
          status: "active",
        },
      }),
    );
  });
  if (query.isPending) return <Skeleton className="h-80" />;
  if (!query.data)
    return (
      <>
        <PageHeader title={t("p2.projects")} description={t("p2.notAllowed")} />
        <ErrorNotice error={query.error} />
        <Button asChild variant="outline">
          <Link to="/projects">{t("p2.back")}</Link>
        </Button>
      </>
    );
  const p = query.data;
  return (
    <>
      <Button asChild variant="ghost" size="sm" className="mb-4 -ml-2">
        <Link to="/projects">
          <ArrowLeft />
          {t("p2.back")}
        </Link>
      </Button>
      <PageHeader
        title={p.name}
        description={p.code + " · " + p.owner_name}
        action={
          <div className="flex items-center gap-3">
            <State value={p.status} />
            {can("project.update") && p.status === "archived" && (
              <Button
                variant="outline"
                disabled={restoreAction.isPending}
                onClick={() => restoreAction.mutate(undefined)}
              >
                {t("p2.restore")}
              </Button>
            )}
            {can("project.archive") && p.status !== "archived" && (
              <Button variant="outline" onClick={() => setArchive(true)}>
                <Archive />
                {t("p2.archive")}
              </Button>
            )}
          </div>
        }
      />
      {p.status === "archived" && (
        <p className="mb-6 rounded-lg border bg-muted/50 px-4 py-3 text-sm text-muted-foreground">
          {t("p2.readOnly")}
        </p>
      )}
      <div className="mb-5 xl:hidden">
        <EngineeringSelectors />
      </div>
      <ErrorNotice error={change.error || restoreAction.error} />
      <Tabs value={tab} onValueChange={(v) => setParams({ tab: v })}>
        <TabsList className="mb-6 max-w-full overflow-x-auto">
          <TabsTrigger value="overview">{t("p2.overview")}</TabsTrigger>
          <TabsTrigger value="deployments">{t("p2.deployments")}</TabsTrigger>
          {can("project.members.read") && (
            <TabsTrigger value="members">{t("p2.members")}</TabsTrigger>
          )}
          <TabsTrigger value="settings">{t("p2.settings")}</TabsTrigger>
        </TabsList>
        <TabsContent value="overview">
          <DeliveryOverview
            project={p}
            deployment={selected ? global.data?.deployment_id : null}
          />
        </TabsContent>
        <TabsContent value="deployments">
          <Deployments
            project={p}
            canManage={can("project.update") && p.status !== "archived"}
            canArchive={can("project.archive") && p.status !== "archived"}
          />
        </TabsContent>
        <TabsContent value="members">
          <Members
            project={p}
            editable={can("project.members.manage") && p.status !== "archived"}
          />
        </TabsContent>
        <TabsContent value="settings">
          <div className="rounded-xl border bg-surface px-6 md:px-8">
            <Section title={t("p2.scope")} description={t("p2.scopeHelp")}>
              <fieldset
                disabled={!can("project.update") || p.status === "archived"}
              >
                <ProjectForm
                  key={p.revision}
                  project={p}
                  close={() => setParams({ tab: "overview" })}
                />
              </fieldset>
            </Section>
          </div>
        </TabsContent>
      </Tabs>
      <Confirm
        open={archive}
        title={t("p2.archive")}
        description={t("p2.archiveImpact")}
        pending={archiveAction.isPending}
        error={archiveAction.error}
        onConfirm={() => archiveAction.mutate()}
        onClose={() => setArchive(false)}
      />
    </>
  );
}
function SourceIcon({ source }: { source: string }) {
  const Icon =
    (
      {
        cmdb: Database,
        kickoff: Upload,
        topology: Network,
        fabric: GitBranch,
        provision: Server,
      } as Record<string, typeof Layers>
    )[source] || Layers;
  return <Icon className="size-5 text-muted-foreground" />;
}
function DeliveryOverview({
  project,
  deployment,
}: {
  project: Project;
  deployment?: string | null;
}) {
  const { t } = useTranslation();
  const query = useQuery({
    queryKey: [
      "project",
      "overview",
      project.project_id,
      deployment,
      project.revision,
    ],
    queryFn: async () =>
      unwrap(
        await api.GET("/projects/{project_id}/delivery-overview", {
          params: {
            path: { project_id: project.project_id },
            query: { deployment_id: deployment || undefined },
          },
        }),
      ),
  });
  if (query.isPending) return <Skeleton className="h-72" />;
  if (!query.data) return <ErrorNotice error={query.error} />;
  return (
    <div className="grid gap-8 xl:grid-cols-[minmax(0,1fr)_300px]">
      <section>
        <div className="mb-5">
          <h2>{t("p2.overview")}</h2>
          <p className="mt-2 max-w-2xl text-sm leading-6 text-muted-foreground">
            {t("p2.sourceHelp")}
          </p>
        </div>
        <div className="divide-y rounded-xl border bg-surface">
          {query.data.modules.map((m) => (
            <div key={m.source_module} className="flex items-center gap-4 p-5">
              <span className="rounded-lg border bg-background p-2">
                <SourceIcon source={m.source_module} />
              </span>
              <div className="min-w-0 flex-1">
                <div className="flex items-center justify-between gap-3">
                  <h3 className="font-medium">
                    {t(m.source_module, { defaultValue: m.source_module })}
                  </h3>
                  <Badge variant="outline" className="text-muted-foreground">
                    {t("p2.source." + m.status, { defaultValue: m.status })}
                  </Badge>
                </div>
                <div className="mt-3 flex gap-4 text-xs text-muted-foreground">
                  <span>
                    {t("p2.sourceRevision")} · {m.source_revision ?? "—"}
                  </span>
                  <span>
                    {t("p2.freshness")} ·{" "}
                    {m.updated_at ? <DateValue value={m.updated_at} /> : "—"}
                  </span>
                </div>
              </div>
              <Button asChild variant="ghost" size="icon-sm">
                <Link
                  to={m.action_route}
                  aria-label={t(m.source_module, {
                    defaultValue: m.source_module,
                  })}
                >
                  <ArrowUpRight className="size-4" />
                </Link>
              </Button>
            </div>
          ))}
        </div>
        <p className="mt-4 text-xs leading-6 text-muted-foreground">
          {t("p2.noReleases")}
        </p>
      </section>
      <aside>
        <div className="mb-7 rounded-xl border bg-surface p-5">
          <h2>{t("p2.scope")}</h2>
          <dl className="mt-5 space-y-4 text-sm">
            {[
              [t("p2.customer"), project.customer_name || "—"],
              [t("p2.owner"), project.owner_name],
              [t("p2.members"), project.member_count],
            ].map(([label, value]) => (
              <div key={label} className="flex justify-between gap-3">
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="text-right">{value}</dd>
              </div>
            ))}
          </dl>
        </div>
        <h2 className="mb-4">{t("p2.activity")}</h2>
        <div className="space-y-5">
          {query.data.recent_activity.length ? (
            query.data.recent_activity.map((a) => (
              <div key={a.event_id} className="flex gap-3">
                <Clock className="mt-1 size-4 shrink-0 text-muted-foreground" />
                <div>
                  <p className="text-sm">{a.actor_name || "—"}</p>
                  <p className="my-1 text-xs text-muted-foreground">
                    {t("p2.activityLabels." + a.action, {
                      defaultValue: a.action,
                    })}
                  </p>
                  <DateValue value={a.occurred_at} />
                </div>
              </div>
            ))
          ) : (
            <p className="text-sm text-muted-foreground">
              {t("p2.noActivity")}
            </p>
          )}
        </div>
      </aside>
    </div>
  );
}
function Deployments({
  project,
  canManage,
  canArchive,
}: {
  project: Project;
  canManage: boolean;
  canArchive: boolean;
}) {
  const { t } = useTranslation();
  const filter = useList("deployment_");
  const [editing, setEditing] = useState<Deployment | "new">();
  const [archive, setArchive] = useState<Deployment>();
  const change = useSwitchEngineering();
  const query = useQuery({
    queryKey: [
      "project",
      "deployments",
      project.project_id,
      filter.q,
      filter.cursor,
      project.revision,
    ],
    queryFn: async () =>
      unwrap(
        await api.GET("/projects/{project_id}/deployments", {
          params: {
            path: { project_id: project.project_id },
            query: { q: filter.q, cursor: filter.cursor },
          },
        }),
      ),
  });
  const action = useProjectSave(
    async () =>
      unwrap(
        await api.POST("/deployments/{deployment_id}/archive", {
          params: {
            path: { deployment_id: archive!.deployment_id },
            header: csrfHeaders(),
          },
        }),
      ),
    () => setArchive(undefined),
  );
  return (
    <>
      <PageHeader
        title={t("p2.deployments")}
        description={t("p2.deploymentHelp")}
        action={
          canManage && (
            <Button onClick={() => setEditing("new")}>
              <Plus />
              {t("p2.createDeployment")}
            </Button>
          )
        }
      />
      <ErrorNotice error={change.error} />
      <Collection
        query={query}
        filter={filter}
        emptyAction={
          canManage && (
            <Button onClick={() => setEditing("new")}>
              {t("p2.createDeployment")}
            </Button>
          )
        }
        columns={[
          {
            header: t("p2.deploymentName"),
            cell: ({ row }) => (
              <Button
                variant="link"
                className="h-auto p-0 text-foreground"
                onClick={() => setEditing(row.original)}
              >
                {row.original.name}
              </Button>
            ),
          },
          { header: t("p2.deploymentCode"), accessorKey: "code" },
          {
            header: t("p2.architecture"),
            cell: ({ row }) => row.original.target_architecture || "—",
          },
          {
            header: t("p2.status"),
            cell: ({ row }) => <State value={row.original.status} />,
          },
          {
            header: t("p2.start"),
            cell: ({ row }) => <DateValue value={row.original.start_at} />,
          },
          {
            header: t("p2.end"),
            cell: ({ row }) => <DateValue value={row.original.end_at} />,
          },
          {
            id: "actions",
            cell: ({ row }) => (
              <RowMenu
                items={[
                  {
                    label: t("p2.select"),
                    onSelect: () =>
                      change.mutate({
                        project_id: project.project_id,
                        deployment_id: row.original.deployment_id,
                      }),
                  },
                  {
                    label: t("p1.edit"),
                    disabled: !canManage || row.original.status === "archived",
                    onSelect: () => setEditing(row.original),
                  },
                  {
                    label: t("p2.archiveDeployment"),
                    danger: true,
                    disabled: !canArchive || row.original.status === "archived",
                    onSelect: () => setArchive(row.original),
                  },
                ]}
              />
            ),
          },
        ]}
      />
      <Dialog
        open={!!editing}
        onOpenChange={(v) => {
          if (!v) setEditing(undefined);
        }}
      >
        <DialogContent className="max-h-[90svh] overflow-y-auto sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>
              {editing === "new" ? t("p2.createDeployment") : editing?.name}
            </DialogTitle>
            <DialogDescription>{t("p2.deploymentHelp")}</DialogDescription>
          </DialogHeader>
          {editing && (
            <DeploymentForm
              project={project}
              current={editing === "new" ? undefined : editing}
              editable={
                canManage &&
                (editing === "new" || editing.status !== "archived")
              }
              close={() => setEditing(undefined)}
            />
          )}
        </DialogContent>
      </Dialog>
      <Confirm
        open={!!archive}
        title={t("p2.archiveDeployment")}
        description={t("p2.archiveDeploymentImpact")}
        pending={action.isPending}
        error={action.error}
        onConfirm={() => action.mutate()}
        onClose={() => setArchive(undefined)}
      />
    </>
  );
}
function DeploymentForm({
  project,
  current,
  editable,
  close,
}: {
  project: Project;
  current?: Deployment;
  editable: boolean;
  close: () => void;
}) {
  const { t } = useTranslation();
  const form = useForm({
    defaultValues: {
      name: current?.name || "",
      code: current?.code || "",
      deployment_type: current?.deployment_type || "",
      target_architecture: current?.target_architecture || "",
      start_at: current?.start_at?.slice(0, 16) || "",
      end_at: current?.end_at?.slice(0, 16) || "",
    },
  });
  const [status, setStatus] = useState(current?.status || "draft");
  const save = useProjectSave(
    async (v: typeof form.formState.defaultValues) => {
      const body = {
        name: v!.name!,
        deployment_type: v!.deployment_type!,
        target_architecture: v!.target_architecture!,
        site_id: current?.site_id || null,
        start_at: v!.start_at
          ? new Date(v!.start_at + "Z").toISOString()
          : null,
        end_at: v!.end_at ? new Date(v!.end_at + "Z").toISOString() : null,
        status: status as S["DeploymentUpdate"]["status"],
      };
      return current
        ? unwrap(
            await api.PATCH("/deployments/{deployment_id}", {
              params: {
                path: { deployment_id: current.deployment_id },
                header: {
                  ...csrfHeaders(),
                  "If-Match": String(current.revision),
                },
              },
              body,
            }),
          )
        : unwrap(
            await api.POST("/projects/{project_id}/deployments", {
              params: {
                path: { project_id: project.project_id },
                header: csrfHeaders(),
              },
              body: { ...body, code: v!.code! },
            }),
          );
    },
    close,
  );
  return (
    <form onSubmit={form.handleSubmit((v) => save.mutate(v))}>
      <fieldset disabled={!editable || save.isPending} className="space-y-5">
        <Field label={t("p2.deploymentName")}>
          <Input required {...form.register("name")} />
        </Field>
        <Field label={t("p2.deploymentCode")}>
          <Input
            required
            readOnly={!!current}
            pattern="[a-z][a-z0-9_-]{1,62}"
            {...form.register("code")}
          />
        </Field>
        <Field label={t("p2.type")}>
          <Input {...form.register("deployment_type")} />
        </Field>
        <Field label={t("p2.architecture")}>
          <Input
            placeholder="HGX B200 / GB200 NVL72 / Mixed GPU Cluster"
            {...form.register("target_architecture")}
          />
        </Field>
        <Field label={t("p2.status")}>
          <Pick
            label={t("p2.status")}
            value={status}
            options={
              current?.status === "archived"
                ? ["archived"]
                : ["draft", "active", "on_hold", "completed"]
            }
            onChange={(v) => setStatus(v as Deployment["status"])}
          />
        </Field>
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label={t("p2.start") + " (UTC)"}>
            <Input type="datetime-local" {...form.register("start_at")} />
          </Field>
          <Field label={t("p2.end") + " (UTC)"}>
            <Input type="datetime-local" {...form.register("end_at")} />
          </Field>
        </div>
        <p className="text-xs leading-6 text-muted-foreground">
          {t("p2.sitePending")}
        </p>
        <ErrorNotice error={save.error} />
        {editable && (
          <SaveBar
            pending={save.isPending}
            dirty={
              !current || form.formState.isDirty || status !== current.status
            }
            onCancel={close}
          />
        )}
      </fieldset>
    </form>
  );
}
function Members({
  project,
  editable,
}: {
  project: Project;
  editable: boolean;
}) {
  const { t } = useTranslation();
  const filter = useList("member_");
  const [editing, setEditing] = useState<Member | "new">();
  const [remove, setRemove] = useState<Member>();
  const query = useQuery({
    queryKey: [
      "project",
      "members",
      project.project_id,
      project.revision,
      filter.q,
      filter.cursor,
    ],
    queryFn: async () =>
      unwrap(
        await api.GET("/projects/{project_id}/members", {
          params: {
            path: { project_id: project.project_id },
            query: { q: filter.q, cursor: filter.cursor },
          },
        }),
      ),
  });
  const action = useProjectSave(
    async () =>
      unwrap(
        await api.DELETE("/projects/{project_id}/members/{member_id}", {
          params: {
            path: {
              project_id: project.project_id,
              member_id: remove!.member_id,
            },
            header: csrfHeaders(),
          },
        }),
      ),
    () => setRemove(undefined),
  );
  return (
    <>
      <PageHeader
        title={t("p2.members")}
        description={t("p2.memberHelp")}
        action={
          editable && (
            <Button onClick={() => setEditing("new")}>
              <Plus />
              {t("p2.addMember")}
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
              <div className="flex items-center gap-3">
                <span className="flex size-9 items-center justify-center rounded-full bg-primary/10 text-xs text-primary">
                  {row.original.display_name.slice(0, 2)}
                </span>
                <div className="font-medium">
                  {row.original.display_name}
                  <p className="text-xs font-normal text-muted-foreground">
                    {row.original.username}
                  </p>
                </div>
                {row.original.owner && (
                  <Badge variant="secondary">{t("p2.owner")}</Badge>
                )}
              </div>
            ),
          },
          { header: t("p2.role"), accessorKey: "role_name" },
          {
            header: t("p2.status"),
            cell: ({ row }) => (
              <span className="text-sm">
                {t(
                  "p1." +
                    (row.original.user_status !== "active"
                      ? row.original.user_status
                      : row.original.status),
                )}
              </span>
            ),
          },
          {
            header: t("p1.created"),
            cell: ({ row }) => <DateValue value={row.original.joined_at} />,
          },
          {
            id: "actions",
            cell: ({ row }) =>
              editable && (
                <RowMenu
                  items={[
                    {
                      label: t("p1.edit"),
                      disabled: row.original.owner,
                      onSelect: () => setEditing(row.original),
                    },
                    {
                      label: t("p2.removeMember"),
                      danger: true,
                      disabled: row.original.owner,
                      onSelect: () => setRemove(row.original),
                    },
                  ]}
                />
              ),
          },
        ]}
      />
      <Dialog
        open={!!editing}
        onOpenChange={(v) => {
          if (!v) setEditing(undefined);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {t(editing === "new" ? "p2.addMember" : "p1.edit")}
            </DialogTitle>
            <DialogDescription>{t("p2.memberHelp")}</DialogDescription>
          </DialogHeader>
          {editing && (
            <MemberForm
              project={project}
              member={editing === "new" ? undefined : editing}
              close={() => setEditing(undefined)}
            />
          )}
        </DialogContent>
      </Dialog>
      <Confirm
        open={!!remove}
        title={t("p2.removeMember")}
        description={t("p2.removeImpact")}
        pending={action.isPending}
        error={action.error}
        onConfirm={() => action.mutate()}
        onClose={() => setRemove(undefined)}
      />
    </>
  );
}
function MemberForm({
  project,
  member,
  close,
}: {
  project: Project;
  member?: Member;
  close: () => void;
}) {
  const { t } = useTranslation();
  const [user, setUser] = useState({
    id: member?.user_id || "",
    name: member?.display_name || "",
  });
  const [role, setRole] = useState({
    id: member?.role_id || "",
    name: member?.role_name || "",
  });
  const [status, setStatus] = useState(member?.status || "active");
  const save = useProjectSave(async () => {
    const body = {
      user_id: user.id,
      role_id: role.id,
      status: status as "active" | "inactive",
    };
    return member
      ? unwrap(
          await api.PATCH("/projects/{project_id}/members/{member_id}", {
            params: {
              path: {
                project_id: project.project_id,
                member_id: member.member_id,
              },
              header: {
                ...csrfHeaders(),
                "If-Match": String(project.revision),
              },
            },
            body,
          }),
        )
      : unwrap(
          await api.POST("/projects/{project_id}/members", {
            params: {
              path: { project_id: project.project_id },
              header: csrfHeaders(),
            },
            body,
          }),
        );
  }, close);
  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("p2.members")}>
        <Choice
          kind="project-users"
          project={project.project_id}
          value={user.id}
          label={user.name}
          disabled={!!member}
          onChange={(id, name) => setUser({ id, name })}
        />
      </Field>
      <Field label={t("p2.role")}>
        <Choice
          kind="project-roles"
          project={project.project_id}
          value={role.id}
          label={role.name}
          onChange={(id, name) => setRole({ id, name })}
        />
      </Field>
      {member && (
        <Field label={t("p2.status")}>
          <Select
            value={status}
            onValueChange={(v) => setStatus(v as Member["status"])}
          >
            <SelectTrigger>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {["active", "inactive"].map((v) => (
                <SelectItem key={v} value={v}>
                  {t("p1." + v)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
      )}
      <ErrorNotice error={save.error} />
      <Button disabled={!user.id || !role.id || save.isPending} type="submit">
        <ShieldCheck />
        {t("p2.save")}
      </Button>
    </form>
  );
}
